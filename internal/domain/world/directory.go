package world

import (
	"errors"
	"fmt"
	"math/bits"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Directory tells another process, which can read the memory behind sections, where those of the loaded chunks are. That process
// runs all the time and cannot be asked to wait, so everything it finds has a version: it reads the version, then the blocks, and
// then the version again. Only when that is still the same, the blocks belong together. All this costs the one who writes very
// little, and the one who reads asks the core when it has no luck, or when a chunk is missing here because there was no room.
//
// A directory has places for chunks. Each leads to a slot with a row for every section of the chunk.
type Directory struct {
	slots  Slots
	places []place
	groups uint32 // of 16 by 16 chunks, a power of two

	mu sync.Mutex // for whoever adds and removes
}

const (
	directoryMagic   = 0x31444e414c504f47 // "GOPLAND1"
	directoryVersion = 1

	// The head has the magic number, the version, the number of groups and where the slots begin.
	headSize     = 1 << 13
	headVersion  = 8
	headGroups   = 12
	headSlots    = 16
	groupShift   = 4
	groupSize    = 1 << (2 * groupShift)
	placeTries   = 8 // groups that may have a chunk
	fewestGroups = 16
	mostGroups   = 1 << 19
)

// place is where the other process begins. Chunks that are close to each other have theirs in the same pages.
type place struct {
	turn   version // odd as long as no chunk is here, 0 when there never was one
	rows   Ref
	world  int32
	x, z   int32
	lowest int32 // y of the section that the first row is for, which only has light
	count  uint32
	_      uint32
}

// row describes a section like Section does.
type row struct {
	content version // of blocks and biomes
	blocks  Ref
	single  uint16 // the state of all blocks when the kind is uniform
	biome   uint16
	kind    uint8
	biomes  uint8 // kind of them
	_       uint16
	biomeAt Ref
	light   version
	sky     uint32 // the slot with the light, or LightNone to LightFull
	glow    uint32
}

// version is odd while that which it is for changes in a way that nobody may see. Only one goroutine at a time changes it.
type version struct{ n atomic.Uint32 }

// begin has to be seen before what follows, while the store alone only comes after what was before it. No later write gets ahead
// of the load, and the load not of the store.
func (v *version) begin() {
	if n := v.n.Load(); n&1 == 0 {
		v.n.Store(n + 1)
		v.n.Load()
	}
}

// end is also enough by itself after a single write. The load keeps the next one behind it, so that whoever sees a write has also
// seen all before it.
func (v *version) end() {
	v.n.Store((v.n.Load() | 1) + 1)
	v.n.Load()
}

// DirectorySize is how many bytes a directory needs in front of slots of so many bytes.
func DirectorySize(slots int64) int64 {
	// Ordinary chunks take far more than 2048 bytes. Of chunks with nothing in them there can be more than places.
	groups := min(max(slots/2048/groupSize, fewestGroups), mostGroups)
	return headSize + int64(1)<<bits.Len64(uint64(groups-1))*groupSize*int64(unsafe.Sizeof(place{}))
}

// NewDirectory makes a directory in memory that is zero. The other process must see it with the slots right behind.
func NewDirectory(front []byte, slots Slots) (*Directory, error) {
	const bytes = groupSize * int(unsafe.Sizeof(place{}))
	if len(front) < headSize+bytes {
		return nil, fmt.Errorf("world: %d bytes are too few for a directory", len(front))
	}
	head := unsafe.Pointer(unsafe.SliceData(front))
	if uintptr(head)%8 != 0 {
		return nil, errors.New("world: the memory of a directory is not aligned")
	}
	d := &Directory{slots: slots, groups: 1 << (bits.Len(uint((len(front)-headSize)/bytes)) - 1)}
	d.places = unsafe.Slice((*place)(unsafe.Add(head, headSize)), int(d.groups)*groupSize)
	*(*uint32)(unsafe.Add(head, headVersion)) = directoryVersion
	*(*uint32)(unsafe.Add(head, headGroups)) = d.groups
	*(*uint64)(unsafe.Add(head, headSlots)) = uint64(len(front))
	(*atomic.Uint64)(head).Store(directoryMagic)
	return d, nil
}

const mixX, mixZ, mixWorld = 0x9E3779B1, 0x85EBCA6B, 0xC2B2AE35

// groupOf returns the first group in which a chunk may be, and how far away the next ones are.
func groupOf(number int32, p geom.ChunkPos) (first, step uint32) {
	h := uint32(p.X>>groupShift)*mixX ^ uint32(p.Z>>groupShift)*mixZ ^ uint32(number)*mixWorld
	h = (h ^ h>>16) * mixZ
	h = (h ^ h>>13) * mixWorld
	return h ^ h>>16, h>>20 | 1
}

func (d *Directory) try(number int32, p geom.ChunkPos, n uint32) *place {
	first, step := groupOf(number, p)
	group := (first + n*step) & (d.groups - 1)
	return &d.places[int(group)*groupSize+int(p.Z&(1<<groupShift-1))<<groupShift+int(p.X&(1<<groupShift-1))]
}

const rowSize = int(unsafe.Sizeof(row{}))

// classFor is the smallest class with room for so many rows. There always is one, see MaxSections.
func classFor(rows int) Class {
	for _, class := range [...]Class{Slot2, Slot4, Slot8} {
		if rows*rowSize <= slotSize[class] {
			return class
		}
	}
	return Slot16
}

// add lists a chunk, unless there is no room. Then the other process has to ask for it until it is loaded again.
func (d *Directory) add(number int32, c *Column) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for n := range uint32(placeTries) {
		p := d.try(number, c.Pos, n)
		turn := p.turn.n.Load()
		if turn != 0 && turn&1 == 0 {
			continue
		}
		at := d.slots.Alloc(classFor(len(c.Sec)))
		if at == 0 {
			return
		}
		rows := unsafe.Slice((*row)(unsafe.Add(d.slots.Base(), uintptr(at)<<refShift)), len(c.Sec))
		for i := range rows {
			rows[i] = row{}
			rows[i].content.begin()
			rows[i].changed(&c.Sec[i])
			rows[i].light.begin()
			rows[i].lit(&c.Sec[i], Sky)
			rows[i].light.begin()
			rows[i].lit(&c.Sec[i], Glow)
		}
		p.rows, p.world, p.x, p.z = at, number, c.Pos.X, c.Pos.Z
		p.lowest, p.count = c.Dim.MinY>>4-1, uint32(len(rows))
		if p.turn.end(); p.turn.n.Load() == 0 {
			p.turn.n.Store(2) // after four billion times
		}
		c.place, c.rows = p, rows
		return
	}
}

// remove comes before the memory of the chunk is freed.
func (d *Directory) remove(c *Column) {
	if c.place == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	c.place.turn.begin()
	d.slots.Free(c.place.rows)
	c.place, c.rows = nil, nil
}

// row returns nil for a section that no other process reads.
func (c *Column) row(i int) *row {
	if c.rows == nil {
		return nil
	}
	return &c.rows[i]
}

// begin comes before every change of blocks or biomes that is more than a single write.
func (r *row) begin() {
	if r != nil {
		r.content.begin()
	}
}

// changed comes after every change of blocks or biomes. A single write leaves everything else in the section as it is.
func (r *row) changed(s *Section) {
	if r == nil {
		return
	}
	if r.content.n.Load()&1 != 0 {
		r.blocks, r.single, r.kind = s.Blocks, s.Single, s.Kind
		r.biomeAt, r.biome, r.biomes = s.Biomes, s.Biome, s.biomeKind()
	}
	r.content.end()
}

// beginLight comes before the slot with the light is freed.
func (r *row) beginLight() {
	if r != nil {
		r.light.begin()
	}
}

// lit comes when one kind of light is settled. The other kind may have an edit that is not, which stays out of sight.
func (r *row) lit(s *Section, l Light) {
	if r == nil {
		return
	}
	if word := s.lightWord(l); l == Sky {
		r.sky = word
	} else {
		r.glow = word
	}
	r.light.end()
}

// HideLight keeps the light of c from the other process, which has to ask meanwhile, until ShowLight. Light that is computed from
// nothing is wrong until the end.
func (c *Column) HideLight() {
	c.changes.hidden = true
	for i := range c.rows {
		c.rows[i].beginLight()
	}
}

// ShowLight ends HideLight. No edit of light may be left.
func (c *Column) ShowLight() {
	if !c.changes.hidden {
		return
	}
	c.changes.hidden = false
	for i := range c.rows {
		r, s := &c.rows[i], &c.Sec[i]
		r.sky, r.glow = s.lightWord(Sky), s.lightWord(Glow)
		r.light.end()
	}
}

// lightRow is row for changes of light, and also nil while they are hidden.
func (c *Column) lightRow(i int) *row {
	if c.changes.hidden {
		return nil
	}
	return c.row(i)
}

func (s *Section) lightWord(l Light) uint32 {
	if kind := s.LightKind(l); kind != LightArray {
		return uint32(kind) // no slot has such a low address
	}
	return uint32(*s.lightRef(l))
}

// Publish lists the chunks of w in a directory from now on, under a number that no other world has there. Nil ends that.
func (w *World) Publish(d *Directory, number int32) {
	if w.directory != nil {
		for _, c := range w.list {
			w.directory.remove(c)
		}
	}
	w.directory, w.number = d, number
	if d != nil {
		for _, c := range w.list {
			d.add(number, c)
		}
	}
}

// Constant is a number that the other process has to know.
type Constant struct {
	Name  string
	Value uint64
}

// DirectoryConstants describe the memory of a directory and of slots. tools/bridgegen makes a class of them.
func DirectoryConstants() []Constant {
	var p place
	var r row
	return []Constant{
		{"MAGIC", directoryMagic}, {"VERSION", directoryVersion}, {"OFF_VERSION", headVersion}, {"OFF_GROUPS", headGroups}, {"OFF_SLOTS", headSlots},
		{"HEAD", headSize}, {"MIX_X", mixX}, {"MIX_Z", mixZ}, {"MIX_WORLD", mixWorld},
		{"GROUP_SHIFT", groupShift}, {"TRIES", placeTries},
		{"PLACE", uint64(unsafe.Sizeof(p))}, {"PLACE_TURN", uint64(unsafe.Offsetof(p.turn))}, {"PLACE_ROWS", uint64(unsafe.Offsetof(p.rows))},
		{"PLACE_WORLD", uint64(unsafe.Offsetof(p.world))}, {"PLACE_X", uint64(unsafe.Offsetof(p.x))}, {"PLACE_Z", uint64(unsafe.Offsetof(p.z))},
		{"PLACE_LOWEST", uint64(unsafe.Offsetof(p.lowest))}, {"PLACE_COUNT", uint64(unsafe.Offsetof(p.count))},
		{"ROW", uint64(unsafe.Sizeof(r))}, {"ROW_CONTENT", uint64(unsafe.Offsetof(r.content))}, {"ROW_BLOCKS", uint64(unsafe.Offsetof(r.blocks))},
		{"ROW_SINGLE", uint64(unsafe.Offsetof(r.single))}, {"ROW_BIOME", uint64(unsafe.Offsetof(r.biome))}, {"ROW_KIND", uint64(unsafe.Offsetof(r.kind))},
		{"ROW_BIOMES", uint64(unsafe.Offsetof(r.biomes))}, {"ROW_BIOME_AT", uint64(unsafe.Offsetof(r.biomeAt))},
		{"ROW_LIGHT", uint64(unsafe.Offsetof(r.light))}, {"ROW_SKY", uint64(unsafe.Offsetof(r.sky))}, {"ROW_GLOW", uint64(unsafe.Offsetof(r.glow))},
		{"REF_SHIFT", refShift}, {"LARGEST_SLOT", uint64(slotSize[Slot16])},
		{"UNIFORM", uniform}, {"FOUR_BIT", fourBit}, {"EIGHT_BIT", eightBit}, {"DIRECT", direct},
		{"FOUR_BIT_PALETTE", uint64(unsafe.Offsetof(slot4{}.pal))}, {"EIGHT_BIT_PALETTE", uint64(unsafe.Offsetof(slot8{}.pal))},
		{"BIOME_UNIFORM", biomeUniform}, {"BIOME_TWO", biomeTwo}, {"BIOME_FOUR", biomeFour}, {"BIOME_EIGHT", biomeEight}, {"BIOME_DIRECT", biomeDirect}, {"BIOME_NOISE", biomeNoise},
		{"TWO_BIT_PALETTE", uint64(unsafe.Offsetof(slot2{}.pal))},
		{"LIGHT_FULL", uint64(LightFull)}, {"LIGHT_ARRAY", uint64(LightArray)},
	}
}
