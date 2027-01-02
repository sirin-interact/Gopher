package plugapi

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/weather"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// chunk returns a chunk and waits for it when it is not loaded.
func (a *API) chunk(w int32, p geom.ChunkPos) (*tick.Level, *world.Column, error) {
	l, err := a.level(w)
	if err != nil {
		return nil, nil, err
	}
	if c := l.Blocks.Column(p); c != nil {
		return l, c, nil
	}
	if err := checkChunk(p); err != nil {
		return nil, nil, err
	}
	a.awaitLand(l)
	c, err := a.game.Chunks.Load(context.Background(), l, p, true)
	if err != nil {
		return nil, nil, missing(err)
	}
	return l, c, nil
}

// awaitLand gives the process that makes the land of a new world all the time that it takes to start.
func (a *API) awaitLand(l *tick.Level) { a.game.Worlds.Spawn(l) }

const farthestChunk = 30_000_000 >> 4

// checkChunk refuses chunks beyond the end of the world, where the game does not calculate right any more.
func checkChunk(p geom.ChunkPos) error {
	if p.X < -farthestChunk || p.X > farthestChunk || p.Z < -farthestChunk || p.Z > farthestChunk {
		return fmt.Errorf("%w: there is no chunk %d %d", ErrArgument, p.X, p.Z)
	}
	return nil
}

// missing is the failure to load a chunk. A world that is just being closed is as good as gone.
func missing(err error) error {
	if errors.Is(err, chunks.ErrClosed) {
		return ErrGone
	}
	return fmt.Errorf("%w: %w", ErrUnloaded, err)
}

// loaded also is true for what does not exist, because there is nothing to wait for.
func (a *API) loaded(w int32, p geom.ChunkPos) bool {
	l, err := a.level(w)
	return err != nil || l.Blocks.Column(p) != nil || checkChunk(p) != nil
}

func (o ops) BlockGet(w int32, p geom.BlockPos) (registry.State, error) {
	l, err := o.api.level(w)
	if err != nil {
		return 0, err
	}
	if s, ok := l.Blocks.Get(p); ok {
		return s, nil
	}
	_, c, err := o.api.chunk(w, p.Chunk())
	if err != nil {
		return 0, err
	}
	return c.Get(p.X, p.Y, p.Z), nil
}

func inside(d *world.Dimension, y int32) bool { return y >= d.MinY && y < d.MinY+d.Height() }

// viewIn returns everything but the block entity, which only the game can put into words.
func viewIn(c *world.Column, p geom.BlockPos) BlockView {
	v := BlockView{S: c.Get(p.X, p.Y, p.Z)}
	if inside(c.Dim, p.Y) {
		v.Biome = int32(c.Biome(p.X, p.Y, p.Z))
		v.Light = c.LightAt(world.Glow, p.X, p.Y, p.Z) | c.LightAt(world.Sky, p.X, p.Y, p.Z)<<4
	}
	return v
}

const signEditor = "allowed_editor" // who may write on a sign, which its data do not have

func (o ops) BlockView(w int32, p geom.BlockPos) (BlockView, error) {
	l, c, err := o.api.chunk(w, p.Chunk())
	if err != nil {
		return BlockView{}, err
	}
	v := viewIn(c, p)
	if b := o.api.game.Blocks; b != nil {
		if saved := b.Saved(l, p); saved != nil {
			if who := b.Writer(l, p); who != (entity.UUID{}) {
				saved = saved.Clone().Put(signEditor, who.String())
			}
			v.Data = saved
			if held := b.Held(l, p); held != nil {
				v.Held = o.api.shelfAt(l, p, held)
			}
		}
	}
	return v, nil
}

const stateBytes = 2

// section is a buffer for one section on its way to a plugin. Its methods return bytes that are valid until the next call.
type section struct {
	cells [world.Volume]uint16
	bytes [world.Volume * stateBytes]byte
}

// sectionAt returns the place of a section in its column. It is false outside of the world.
func sectionAt(c *world.Column, y int32) (int, bool) {
	i := int64(y) - int64(c.Dim.MinY>>4) + 1
	return int(i), i > 0 && i < int64(len(c.Sec)-1)
}

// put writes one value for a section that is the same everywhere, or n of them.
func (s *section) put(p world.Packed, n int) []byte {
	if p.Bits == 0 {
		binary.LittleEndian.PutUint16(s.bytes[:], p.Single)
		return s.bytes[:stateBytes]
	}
	p.Unpack(s.cells[:n])
	for i, v := range s.cells[:n] {
		binary.LittleEndian.PutUint16(s.bytes[stateBytes*i:], v)
	}
	return s.bytes[:stateBytes*n]
}

func (s *section) blocks(c *world.Column, y int32) []byte {
	i, ok := sectionAt(c, y)
	if !ok {
		return s.put(world.Packed{}, 0)
	}
	return s.put(c.Blocks(i), world.Volume)
}

// biomes returns those of the nearest section for a place outside of the world.
func (s *section) biomes(c *world.Column, y int32) []byte {
	i, _ := sectionAt(c, y)
	p := c.Biomes(min(max(i, 1), len(c.Sec)-2))
	return s.put(p, p.Cells())
}

// light puts both kinds of light into one byte for each block, that of the sky above that of the blocks.
func (s *section) light(c *world.Column, y int32) []byte {
	i, ok := sectionAt(c, y)
	if !ok {
		s.bytes[0] = c.LightAt(world.Glow, 0, y<<4, 0) | c.LightAt(world.Sky, 0, y<<4, 0)<<4
		return s.bytes[:1]
	}
	glow, sky := c.Levels(world.Glow, i), c.Levels(world.Sky, i)
	if c.Sec[i].LightKind(world.Glow) != world.LightArray && c.Sec[i].LightKind(world.Sky) != world.LightArray {
		s.bytes[0] = glow.At(0) | sky.At(0)<<4
		return s.bytes[:1]
	}
	for i, g := range glow { // two blocks each
		s.bytes[2*i], s.bytes[2*i+1] = g&15|sky[i]<<4, g>>4|sky[i]&0xF0
	}
	return s.bytes[:world.Volume]
}

func (o ops) BlockSection(w, x, y, z int32) ([]byte, error) {
	return o.section(w, x, y, z, (*section).blocks)
}
func (o ops) BlockLight(w, x, y, z int32) ([]byte, error) {
	return o.section(w, x, y, z, (*section).light)
}
func (o ops) BlockBiomes(w, x, y, z int32) ([]byte, error) {
	return o.section(w, x, y, z, (*section).biomes)
}

// BlockWarmth returns how warm it is at a place with its height, as Paper tells it. Places above and below the world have the biome of its last blocks.
func (o ops) BlockWarmth(w int32, p geom.BlockPos) (float32, error) {
	l, c, err := o.api.chunk(w, p.Chunk())
	if err != nil {
		return 0, err
	}
	var values *nbt.Compound
	biome := c.Biome(p.X, min(max(p.Y, l.Dim.MinY), l.Dim.MinY+l.Dim.Height()-1), p.Z)
	if r := o.api.data.Reg[biomeRegistry]; r != nil && biome >= 0 && int(biome) < len(r.Values) {
		values = r.Values[biome]
	}
	return weather.Of(values).At(p.X, p.Y, p.Z, o.api.game.Sea(l)), nil
}

func (o ops) section(w, x, y, z int32, part func(*section, *world.Column, int32) []byte) ([]byte, error) {
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return nil, err
	}
	return part(&o.api.section, c, y), nil
}

// WorldTiles returns where the block entities of a chunk are, from below to above.
func (o ops) WorldTiles(w, x, z int32) ([]geom.BlockPos, error) {
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return nil, err
	}
	return tilesOf(c), nil
}

func tilesOf(c *world.Column) []geom.BlockPos {
	list := make([]geom.BlockPos, 0, len(c.Entities))
	for _, e := range c.Entities {
		list = append(list, e.Pos)
	}
	slices.SortFunc(list, func(a, b geom.BlockPos) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X))
	})
	return list
}

// changing is the start of every op that changes a block. It is false for a place outside of the world, where nothing happens.
func (a *API) changing(w int32, p geom.BlockPos) (l *tick.Level, ok bool, err error) {
	if a.game.Blocks == nil {
		return nil, false, ErrUnsupported
	}
	l, c, err := a.chunk(w, p.Chunk())
	if err != nil {
		return nil, false, err
	}
	if c.Status != world.Full {
		return nil, false, unfinished(c)
	}
	return l, inside(l.Dim, p.Y), nil
}

func unfinished(c *world.Column) error {
	return fmt.Errorf("%w: chunk %d %d is not finished", ErrUnloaded, c.Pos.X, c.Pos.Z)
}

func (a *API) checkState(s registry.State) error {
	if int(s) >= len(a.data.States) {
		return fmt.Errorf("%w: no block state %d", ErrArgument, s)
	}
	return nil
}

// BlockSet returns the counter of the section after the change. It is only one higher than before when nothing but this block
// has changed, so that a copy of the section can be brought up to date.
func (o ops) BlockSet(w int32, p geom.BlockPos, s registry.State, physics bool) (uint32, error) {
	a := o.api
	if err := a.checkState(s); err != nil {
		return 0, err
	}
	l, ok, err := a.changing(w, p)
	if err != nil {
		return 0, err
	}
	at := sectionKey{w, p.X >> 4, p.Y >> 4, p.Z >> 4}
	if !ok {
		return a.unlike(at), nil
	}
	revision, writes := a.during(at, func() { a.game.Blocks.Set(l, p, s, physics) })
	if now, _ := l.Blocks.Get(p); writes == 0 || now != s {
		return a.unlike(at), nil
	}
	return revision, nil
}

func (o ops) BlockSetMany(w int32, list []BlockSet, physics bool) (int32, error) {
	a := o.api
	var l *tick.Level
	kept := list[:0]
	for _, b := range list {
		if err := a.checkState(b.S); err != nil {
			return 0, err
		}
		level, ok, err := a.changing(w, geom.BlockPos{X: b.X, Y: b.Y, Z: b.Z})
		if err != nil {
			return 0, err
		}
		if l = level; ok {
			kept = append(kept, b)
		}
	}
	if len(kept) == 0 {
		return 0, nil
	}
	return int32(a.game.Blocks.SetAll(l, kept, physics)), nil
}

// chosen reads the mask of the wire form of some blocks of a section. It fails when the states are not one for each of them or
// the same one for all.
func (e *Cells) chosen(cells *world.Cells) (n int, err error) {
	switch len(e.Mask) {
	case 0:
		n = world.Volume
		for i := range cells {
			cells[i] = math.MaxUint64
		}
	case len(cells) * 8:
		for i := range cells {
			cells[i] = binary.LittleEndian.Uint64(e.Mask[8*i:])
			n += bits.OnesCount64(cells[i])
		}
	default:
		return 0, fmt.Errorf("%w: a mask of %d bytes", ErrArgument, len(e.Mask))
	}
	if len(e.States) != stateBytes && len(e.States) != n*stateBytes {
		return 0, fmt.Errorf("%w: %d bytes of states for %d blocks", ErrArgument, len(e.States), n)
	}
	return n, nil
}

// spread turns the wire form into the cells and their states.
func (e *Cells) spread(cells *world.Cells, states *[world.Volume]uint16) error {
	if _, err := e.chosen(cells); err != nil {
		return err
	}
	step := stateBytes
	if len(e.States) == stateBytes {
		step = 0
	}
	at := 0
	cells.Each(func(i int) {
		states[i] = binary.LittleEndian.Uint16(e.States[at:])
		at += step
	})
	return nil
}

func (o ops) BlockEdit(w int32, list []Cells) ([]int32, error) {
	a := o.api
	if a.game.Blocks == nil {
		return nil, ErrUnsupported
	}
	var mask world.Cells
	for i := range list {
		n, err := list[i].chosen(&mask)
		if err != nil {
			return nil, err
		}
		for at := 0; n > 0 && at < len(list[i].States); at += stateBytes { // which has one state when it is the same for all
			if err := a.checkState(registry.State(binary.LittleEndian.Uint16(list[i].States[at:]))); err != nil {
				return nil, err
			}
		}
		if _, c, err := a.chunk(w, geom.ChunkPos{X: list[i].X, Z: list[i].Z}); err != nil {
			return nil, err
		} else if c.Status != world.Full {
			return nil, unfinished(c)
		}
	}
	revisions := make([]int32, len(list))
	for i := range list {
		e := &list[i]
		at := sectionKey{w, e.X, e.Y, e.Z}
		l, c, err := a.chunk(w, geom.ChunkPos{X: e.X, Z: e.Z})
		if err != nil {
			return nil, err
		}
		revisions[i] = int32(a.editSection(l, c, at, e))
	}
	return revisions, nil
}

func (a *API) editSection(l *tick.Level, c *world.Column, at sectionKey, e *Cells) uint32 {
	i, ok := sectionAt(c, e.Y)
	if !ok {
		return a.unlike(at)
	}
	var mask world.Cells
	c.Blocks(i).Unpack(a.section.cells[:])
	_ = e.spread(&mask, &a.section.cells)
	a.wanted = a.section.cells
	done := false
	revision, writes := a.during(at, func() { done = a.game.Blocks.Edit(l, c, i, &a.wanted) })
	if !done || writes != 1 { // blocks that were taken back for lack of memory have been written as well
		return a.unlike(at)
	}
	return revision
}

// BlockReact leaves out what is not loaded any more.
func (o ops) BlockReact(w int32, list []Cells, placed, neighbours bool) error {
	a := o.api
	if a.game.Blocks == nil {
		return ErrUnsupported
	}
	l, err := a.level(w)
	if err != nil {
		return err
	}
	var mask world.Cells
	var olds [world.Volume]uint16 // of its own, because reactions may lead to further edits
	for i := range list {
		e := &list[i]
		if err := e.spread(&mask, &olds); err != nil {
			return err
		}
		c := l.Blocks.Column(geom.ChunkPos{X: e.X, Z: e.Z})
		if c == nil || c.Status != world.Full {
			continue
		}
		if section, ok := sectionAt(c, e.Y); ok {
			a.game.Blocks.React(l, c, section, &mask, &olds, placed, neighbours)
		}
	}
	return nil
}

func (o ops) BlockFit(w int32, p geom.BlockPos, s registry.State) (registry.State, error) {
	a := o.api
	if err := a.checkState(s); err != nil {
		return 0, err
	}
	l, ok, err := a.changing(w, p)
	if err != nil || !ok {
		return s, err
	}
	return a.game.Blocks.Fit(l, p, s), nil
}

func (o ops) BlockSetEntity(w int32, p geom.BlockPos, data any) error {
	c, ok := data.(*nbt.Compound)
	if !ok {
		return fmt.Errorf("%w: a block entity takes a compound, not a %T", ErrArgument, data)
	}
	l, ok, err := o.api.changing(w, p)
	if err != nil {
		return err
	}
	if !ok || !o.api.game.Blocks.SetSaved(l, p, c) {
		return fmt.Errorf("%w: no block entity at %d %d %d", ErrState, p.X, p.Y, p.Z)
	}
	if !c.Has(signEditor) {
		o.api.game.Blocks.Lend(l, p, entity.UUID{})
	}
	return nil
}

// BlockSetBiome does not tell the clients, like the plugin API.
func (o ops) BlockSetBiome(w int32, p geom.BlockPos, biome int32) error {
	if r := o.api.data.Reg["minecraft:worldgen/biome"]; r == nil || biome < 0 || int(biome) >= len(r.Keys) {
		return fmt.Errorf("%w: no biome %d", ErrArgument, biome)
	}
	l, c, err := o.api.chunk(w, p.Chunk())
	if err != nil {
		return err
	}
	if c.Status != world.Full {
		return unfinished(c)
	}
	if inside(l.Dim, p.Y) && c.SetBiome(p.X, p.Y, p.Z, registry.ID(biome)) {
		c.Dirty = true
	}
	return nil
}

// BlockSetBiomes takes one biome for a whole section, or one for each of its cells or blocks.
func (o ops) BlockSetBiomes(w, x, y, z int32, biomes []byte) error {
	const keep, perCell = 0xFFFF, 64
	n := len(biomes) / 2
	if len(biomes)%2 != 0 || n != 1 && n != perCell && n != world.Volume {
		return fmt.Errorf("%w: %d bytes of biomes", ErrArgument, len(biomes))
	}
	known := o.api.data.Reg["minecraft:worldgen/biome"]
	for i := range n {
		if id := binary.LittleEndian.Uint16(biomes[2*i:]); id != keep && (known == nil || int(id) >= len(known.Keys)) {
			return fmt.Errorf("%w: no biome %d", ErrArgument, id)
		}
	}
	l, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return err
	}
	if c.Status != world.Full {
		return unfinished(c)
	}
	if !inside(l.Dim, y<<4) {
		return nil
	}
	for i := range int32(world.Volume) {
		at := i
		switch n {
		case 1:
			at = 0
		case perCell:
			at = i>>10<<4 | i>>6&3<<2 | i>>2&3
		}
		if id := binary.LittleEndian.Uint16(biomes[2*at:]); id != keep && c.SetBiome(i&15, y<<4|i>>8, i>>4&15, registry.ID(id)) {
			c.Dirty = true
		}
	}
	return nil
}

func (o ops) BlockBreakNaturally(w int32, p geom.BlockPos, tool item.Stack, suits bool) (bool, error) {
	l, ok, err := o.api.changing(w, p)
	return ok && err == nil && o.api.game.Blocks.Break(l, p, tool, suits), err
}

func (o ops) BlockDrops(w int32, p geom.BlockPos, tool item.Stack, suits bool, by int32) ([]item.Stack, error) {
	e, err := o.api.optional(by)
	if err != nil {
		return nil, err
	}
	l, ok, err := o.api.changing(w, p)
	if err != nil || !ok {
		return nil, err
	}
	return o.api.game.Blocks.Drops(l, p, tool, suits, e), nil
}
