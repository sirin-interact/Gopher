package anvil

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// BlockEntityData is implemented by world.BlockEntity.Data that has to be saved. Save gets what is in Extra and changes it, but not the
// values in it.
type BlockEntityData interface{ Save(into *nbt.Compound) }

const (
	frozenOrder    = "order"    // int64
	frozenRest     = "rest"     // the entries of the chunk that do not come from the image, as raw NBT
	frozenSections = "sections" // unknown keys by section
	frozenHeights  = "heights"  // unknown height maps
	frozenEntities = "entities" // raw NBT
	frozenInterest = "interest" // raw NBT of what is under world.InterestKey
)

// Keys of a chunk that this package handles itself. Column.Extra holds under the same names what it could not make use of.
const (
	keyVersion       = "DataVersion"
	keyX             = "xPos"
	keyY             = "yPos"
	keyZ             = "zPos"
	keyUpdate        = "LastUpdate"
	keyInhabited     = "InhabitedTime"
	keyLit           = "isLightOn"
	keyHeights       = "Heightmaps"
	keySections      = "sections"
	keyBlockEntities = "block_entities"
	keyBlockTicks    = "block_ticks"
	keyFluidTicks    = "fluid_ticks"
	keyPaperLight    = "starlight.light_version"
	keyBlocks        = "block_states" // of a section
	keyBiomes        = "biomes"
	keyLegacy        = "entities"       // of chunks, before they had files of their own
	keyCounted       = "Gopher.Counted" // LastUpdate of the save that has also written who has which place
)

var heightNames = map[uint8]string{
	world.WorldSurface:           "WORLD_SURFACE",
	world.OceanFloor:             "OCEAN_FLOOR",
	world.MotionBlocking:         "MOTION_BLOCKING",
	world.MotionBlockingNoLeaves: "MOTION_BLOCKING_NO_LEAVES",
}

var heightKinds = [...]uint8{world.WorldSurface, world.OceanFloor, world.MotionBlocking, world.MotionBlockingNoLeaves}

// freeze copies a column. Everything a plugin or a block could change later is turned into bytes here.
func (c *dialect) freeze(col *world.Column, entities []*nbt.Compound, order int64) *world.Image {
	rest := make([]byte, 0, 512+128*(len(col.Entities)+len(col.BlockTicks)+len(col.FluidTicks)))
	rest = nbt.AppendLong(nbt.AppendHeader(rest, nbt.Long, keyInhabited), col.Inhabited)
	updated := col.Time()
	if updated == 0 {
		updated, _ = col.Extra.Int64(keyUpdate)
	}
	rest = nbt.AppendLong(nbt.AppendHeader(rest, nbt.Long, keyUpdate), updated)
	rest = c.appendTicks(rest, keyBlockTicks, c.blocks, col, col.BlockTicks)
	rest = c.appendTicks(rest, keyFluidTicks, c.fluids, col, col.FluidTicks)
	rest = c.appendBlockEntities(rest, col)
	data := nbt.NewCompound().Put(frozenOrder, order)
	for k, v := range col.Extra.All() {
		switch k {
		case keyCounted, keyUpdate, keyBlockEntities, keyBlockTicks, keyFluidTicks:
		case keySections:
			data.Put(frozenSections, nbt.Clone(v))
		case keyHeights:
			data.Put(frozenHeights, nbt.Clone(v))
		case world.InterestKey:
			taken, ok := v.(*nbt.Compound)
			if !ok {
				continue
			}
			data.Put(frozenInterest, nbt.Raw{Kind: nbt.CompoundKind, Data: nbt.AppendValue(nil, taken)})
			exact, _ := taken.Bool("Exact")
			if list, _ := taken.List("Records"); exact && list.Len() > 0 {
				rest = nbt.AppendLong(nbt.AppendHeader(rest, nbt.Long, keyCounted), updated)
			}
		default:
			rest = appendEntry(rest, k, v)
		}
	}
	data.Put(frozenRest, nbt.Raw{Kind: nbt.CompoundKind, Data: rest})
	if len(entities) > 0 {
		list := nbt.AppendListHeader(make([]byte, 0, 512*len(entities)), nbt.CompoundKind, len(entities))
		for _, e := range entities {
			list = nbt.AppendValue(list, e)
		}
		data.Put(frozenEntities, nbt.Raw{Kind: nbt.ListKind, Data: list})
	}
	return world.NewImage(col, data)
}

func appendEntry(b []byte, name string, v any) []byte {
	kind, _ := nbt.KindOf(v)
	return nbt.AppendValue(nbt.AppendHeader(b, kind, name), v)
}

func appendInt(b []byte, name string, v int32) []byte {
	return nbt.AppendInt(nbt.AppendHeader(b, nbt.Int, name), v)
}

// appendKept begins a list with the elements that were set aside. n more must follow.
func appendKept(b []byte, name string, col *world.Column, n int) []byte {
	kept, _ := col.Extra.List(name)
	b = nbt.AppendListHeader(nbt.AppendHeader(b, nbt.ListKind, name), nbt.CompoundKind, kept.Len()+n)
	for i := range kept.Len() {
		b = nbt.AppendValue(b, kept.Items[i])
	}
	return b
}

func (c *dialect) appendTicks(b []byte, name string, r *registry.Registry, col *world.Column, ticks []world.ScheduledTick) []byte {
	b = appendKept(b, name, col, len(ticks))
	now := col.Time()
	for _, t := range col.TicksForSave(ticks) {
		b = nbt.AppendString(nbt.AppendHeader(b, nbt.String, "i"), string(r.Key(t.Target)))
		b = appendInt(b, "x", t.Pos.X)
		b = appendInt(b, "y", t.Pos.Y)
		b = appendInt(b, "z", t.Pos.Z)
		b = appendInt(b, "t", int32(min(max(t.At-now, math.MinInt32), math.MaxInt32)))
		b = appendInt(b, "p", int32(t.Priority))
		b = append(b, byte(nbt.End))
	}
	return b
}

func (c *dialect) appendBlockEntities(b []byte, col *world.Column) []byte {
	b = appendKept(b, keyBlockEntities, col, len(col.Entities))
	keys := make([]uint32, 0, len(col.Entities))
	for k := range col.Entities {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		e := col.Entities[k]
		if name := c.blockEntities.Key(e.Type); name != "" {
			b = nbt.AppendString(nbt.AppendHeader(b, nbt.String, "id"), string(name))
		}
		b = appendInt(b, "x", e.Pos.X)
		b = appendInt(b, "y", e.Pos.Y)
		b = appendInt(b, "z", e.Pos.Z)
		all := e.Extra
		if d, ok := e.Data.(BlockEntityData); ok {
			all = e.Extra.Copy()
			d.Save(all)
		}
		for name, v := range all.All() {
			b = appendEntry(b, name, v)
		}
		b = append(b, byte(nbt.End))
	}
	return b
}

// packer finds the palette of a section. index is all zero between uses.
type packer struct {
	index   [1 << 16]uint16 // by value or by place in the palette in memory: 1 + place in the palette on disk
	palette []uint16
	cells   [world.Volume]uint16 // for appendData
	stored  world.Packed
	sorted  bool // cells already have the numbers they get on disk
}

var packers = sync.Pool{New: func() any { return &packer{palette: make([]uint16, 0, world.Volume)} }}

var identity = func() (p [256]uint16) {
	for i := range p {
		p[i] = uint16(i)
	}
	return p
}()

// open lists the values of the cells in the order in which they appear. It must be followed by close.
func (p *packer) open(stored world.Packed) {
	p.stored, p.sorted, p.palette = stored, false, p.palette[:0]
	if stored.Bits == 0 {
		p.palette = append(p.palette, stored.Single)
		return
	}
	width := uint(stored.Bits)
	mask := uint64(1)<<width - 1
	same := ^stored.Words[0]
	last := uint16(stored.Words[0]&mask) + 1
	for _, w := range stored.Words {
		if w == same { // as most words of a section of land, so that nothing new is in it
			continue
		}
		same = w
		for range 64 / width {
			v := uint16(w & mask)
			if w >>= width; v == last {
				continue
			}
			if last = v; p.index[v] == 0 {
				p.palette = append(p.palette, v)
				p.index[v] = uint16(len(p.palette))
			}
		}
	}
	if stored.Palette == nil {
		return
	}
	p.sorted = true
	for i, v := range p.palette {
		p.sorted = p.sorted && int(v) == i
	}
}

func (p *packer) value(i int) uint16 {
	v := p.palette[i]
	if p.stored.Palette != nil {
		return p.stored.Palette[v]
	}
	return v
}

func (p *packer) close() {
	if p.stored.Bits != 0 {
		for _, v := range p.palette {
			p.index[v] = 0
		}
	}
	p.stored = world.Packed{}
}

func (p *packer) appendData(b []byte, n, atLeast int) []byte {
	width := bitsFor(len(p.palette), atLeast)
	if width == 0 {
		return b
	}
	b = nbt.AppendHeader(b, nbt.LongArray, "data")
	if p.sorted && width == int(p.stored.Bits) {
		return nbt.AppendLongs(b, p.stored.Words)
	}
	view := p.stored
	if view.Palette != nil {
		view.Palette = identity[:]
	}
	view.Unpack(p.cells[:n])
	b = nbt.AppendInt(b, int32(wordsFor(n, width)))
	per, cells := 64/width, p.cells[:n]
	for len(cells) > 0 {
		part := cells[:min(per, len(cells))]
		cells = cells[len(part):]
		word := uint64(0)
		for i, v := range part {
			word |= uint64(p.index[v]-1) << (i * width)
		}
		b = binary.BigEndian.AppendUint64(b, word)
	}
	return b
}

func (c *dialect) appendBlocks(b []byte, p *packer, stored world.Packed) []byte {
	p.open(stored)
	defer p.close()
	b = nbt.AppendHeader(b, nbt.CompoundKind, keyBlocks)
	list := nbt.String
	for i := range p.palette {
		if !c.alone(registry.State(p.value(i))) {
			list = nbt.CompoundKind
			break
		}
	}
	b = nbt.AppendListHeader(nbt.AppendHeader(b, nbt.ListKind, "palette"), list, len(p.palette))
	for i := range p.palette {
		b = c.appendState(b, registry.State(p.value(i)), list)
	}
	return append(p.appendData(b, world.Volume, blockBits), byte(nbt.End))
}

func (c *dialect) appendBiomes(b []byte, p *packer, stored world.Packed) []byte {
	p.open(stored)
	defer p.close()
	b = nbt.AppendHeader(b, nbt.CompoundKind, keyBiomes)
	b = nbt.AppendListHeader(nbt.AppendHeader(b, nbt.ListKind, "palette"), nbt.String, len(p.palette))
	for i := range p.palette {
		b = nbt.AppendString(b, string(c.biomes.Key(registry.ID(p.value(i)))))
	}
	return append(p.appendData(b, c.data.BiomeSize, 1), byte(nbt.End))
}

func appendLight(b []byte, name string, l *world.Levels) []byte {
	b = nbt.AppendInt(nbt.AppendHeader(b, nbt.ByteArray, name), int32(len(l)))
	return append(b, l[:]...)
}

// Encode returns a chunk as it is in the files, not compressed, and without entities.
func Encode(d *registry.Data, c *world.Column) ([]byte, error) {
	to, err := newDialect(d)
	if err != nil {
		return nil, err
	}
	return to.appendChunk(nil, to.freeze(c, nil, 0)), nil
}

func (c *dialect) appendChunk(b []byte, im *world.Image) []byte {
	p := packers.Get().(*packer)
	defer packers.Put(p)
	lowest := im.Dim.MinY >> 4
	b = nbt.AppendHeader(b, nbt.CompoundKind, "")
	b = appendInt(b, keyVersion, c.version)
	b = appendInt(b, keyX, im.Pos.X)
	b = appendInt(b, keyY, lowest)
	b = appendInt(b, keyZ, im.Pos.Z)
	b = nbt.AppendString(nbt.AppendHeader(b, nbt.String, c.status), statusFull)
	if im.LightValid {
		b = append(nbt.AppendHeader(b, nbt.Byte, keyLit), 1)
	}
	b = nbt.AppendHeader(b, nbt.CompoundKind, keyHeights)
	for _, kind := range heightKinds {
		b = nbt.AppendLongs(nbt.AppendHeader(b, nbt.LongArray, heightNames[kind]), im.HeightWords(kind))
	}
	heights, _ := im.NBT.Compound(frozenHeights)
	for name, v := range heights.All() {
		b = appendEntry(b, name, v)
	}
	b = append(b, byte(nbt.End))
	b = c.appendSections(b, p, im, lowest)
	rest, _ := im.NBT.Get(frozenRest)
	b = append(b, rest.(nbt.Raw).Data...)
	return append(b, byte(nbt.End))
}

func (c *dialect) appendSections(b []byte, p *packer, im *world.Image, lowest int32) []byte {
	b = append(nbt.AppendHeader(b, nbt.ListKind, keySections), compoundTag)
	at, n := len(b), 0
	b = nbt.AppendInt(b, 0)
	unknown, _ := im.NBT.Compound(frozenSections)
	written := 0
	for i := range im.Sections() {
		y := strconv.Itoa(int(lowest) + i - 1)
		more, _ := unknown.Compound(y)
		s := im.Section(i)
		blocks := i > 0 && i < im.Sections()-1
		sky := im.LightValid && s.LightKind(world.Sky) != world.LightNone
		glow := im.LightValid && s.LightKind(world.Glow) != world.LightNone
		if more != nil {
			written++
		}
		if !blocks && !sky && !glow && more == nil {
			continue
		}
		n++
		b = append(nbt.AppendHeader(b, nbt.Byte, "Y"), byte(lowest+int32(i)-1))
		if blocks {
			if v, foreign := more.Get(keyBlocks); foreign && c.keeps(v, im.Blocks(i), world.Volume, c.blockCells) {
				b = appendEntry(b, keyBlocks, v)
			} else {
				b = c.appendBlocks(b, p, im.Blocks(i))
			}
			if v, foreign := more.Get(keyBiomes); foreign && c.keeps(v, im.Biomes(i), c.data.BiomeSize, c.biomeCells) {
				b = appendEntry(b, keyBiomes, v)
			} else {
				b = c.appendBiomes(b, p, im.Biomes(i))
			}
		}
		if sky {
			b = appendLight(b, "SkyLight", im.Levels(world.Sky, i))
		}
		if glow {
			b = appendLight(b, "BlockLight", im.Levels(world.Glow, i))
		}
		for name, v := range more.All() {
			if name != keyBlocks && name != keyBiomes || !blocks {
				b = appendEntry(b, name, v)
			}
		}
		b = append(b, byte(nbt.End))
	}
	if written < unknown.Len() {
		n += c.appendOutside(&b, unknown, lowest, im.Sections())
	}
	binary.BigEndian.PutUint32(b[at:], uint32(n))
	return b
}

// appendOutside writes the sections above and below the world, which are kept as they were.
func (c *dialect) appendOutside(b *[]byte, unknown *nbt.Compound, lowest int32, sections int) (n int) {
	for name, v := range unknown.All() {
		y, err := strconv.Atoi(name)
		if i := y - int(lowest) + 1; err != nil || i >= 0 && i < sections {
			continue
		}
		n++
		*b = append(nbt.AppendHeader(*b, nbt.Byte, "Y"), byte(y))
		*b = nbt.AppendValue(*b, v)
	}
	return n
}
