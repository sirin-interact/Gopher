package anvil

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	statusFull  = "minecraft:full"
	paperPrefix = "starlight."
	paperHidden = 3 // the light array of the section is there but must not be used
)

// unfinished is the status of a chunk that a generator has only begun.
type unfinished string

func (u unfinished) Error() string { return "unfinished: " + string(u) }

type entry struct {
	name []byte
	raw  nbt.Raw
}

func (e *entry) key() (string, bool) {
	var r nbt.Reader
	name := r.Text(e.name)
	return name, r.Err() == nil
}

// value fails for text that is not valid, which is only found here.
func (e *entry) value() (any, error) {
	var r nbt.Reader
	r.Reset(e.raw.Data)
	v := r.Value(e.raw.Kind)
	if err := r.Err(); err != nil {
		return nil, damaged("%s: %v", e.name, err)
	}
	return v, nil
}

func (e *entry) number() (int64, bool) {
	if e.raw.Kind < nbt.Byte || e.raw.Kind > nbt.Double {
		return 0, false
	}
	v, _ := e.value()
	return nbt.AsInt64(v)
}

// tree is a root compound whose entries are not decoded yet. It refers to the bytes it was read from.
type tree struct {
	version int32
	entries []entry
}

func readTree(raw []byte) (*tree, error) {
	r := nbt.NewReader(raw)
	if kind, _ := r.NextKey(); kind != nbt.CompoundKind {
		return nil, damaged("no compound at the root")
	}
	t := &tree{version: -1, entries: make([]entry, 0, 24)}
	for {
		kind, name := r.NextKey()
		if kind == nbt.End {
			break
		}
		t.entries = append(t.entries, entry{name, r.Raw(kind)})
	}
	if err := r.Err(); err != nil {
		return nil, damaged("%v", err)
	}
	if v, ok := t.number(keyVersion); ok {
		t.version = int32(v)
	}
	return t, nil
}

func (t *tree) find(name string) *entry {
	for i := range t.entries {
		if string(t.entries[i].name) == name {
			return &t.entries[i]
		}
	}
	return nil
}

func (t *tree) number(name string) (int64, bool) {
	if e := t.find(name); e != nil {
		return e.number()
	}
	return 0, false
}

// status returns how far a chunk is, in full, or "" when it does not say so.
func (t *tree) status() string {
	for _, name := range [...]string{"status", "Status"} {
		if e := t.find(name); e != nil && e.raw.Kind == nbt.String {
			v, _ := e.value()
			s, _ := v.(string)
			if s != "" && !strings.Contains(s, ":") {
				s = "minecraft:" + s
			}
			return s
		}
	}
	return ""
}

type unpacker struct {
	palette []uint16
	words   []uint64
	cells   [world.Volume]uint16
}

var unpackers = sync.Pool{New: func() any { return new(unpacker) }}

// column builds a chunk from a tree of this version. Entities of worlds from before entity files come with it.
func (c *dialect) column(t *tree, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	x, _ := t.number(keyX)
	z, _ := t.number(keyZ)
	if x != int64(p.X) || z != int64(p.Z) {
		return nil, nil, damaged("the data belongs to chunk %d,%d", x, z)
	}
	switch status := t.status(); status {
	case statusFull:
	case "":
		return nil, nil, damaged("no status")
	default:
		return nil, nil, unfinished(status)
	}
	col := d.NewColumn(p)
	entities, err := c.fill(col, t)
	if err != nil {
		col.Release()
		return nil, nil, err
	}
	return col, entities, nil
}

func (c *dialect) fill(col *world.Column, t *tree) (legacy []*nbt.Compound, err error) {
	col.Extra = nbt.NewCompound()
	lit, trusted := false, false
	var heights, sections *entry
	for i := range t.entries {
		e := &t.entries[i]
		var v any
		switch string(e.name) {
		case keyVersion, keyX, keyY, keyZ, "status", "Status":
		case keyInhabited:
			col.Inhabited, _ = e.number()
		case keyLit:
			v, _ := e.number()
			lit = lit || v != 0
		case keyPaperLight:
			v, _ := e.number()
			trusted = v == c.paperLight && v != 0 && t.find(keyLit) != nil
		case keyHeights:
			heights = e
		case keySections:
			sections = e
		case keyBlockEntities:
			v, err = e.value()
			c.readBlockEntities(v, col)
		case keyBlockTicks:
			v, err = e.value()
			col.BlockTicks = readTicks(v, keyBlockTicks, c.blocks, col)
		case keyFluidTicks:
			v, err = e.value()
			col.FluidTicks = readTicks(v, keyFluidTicks, c.fluids, col)
		case keyLegacy:
			v, err = e.value()
			legacy = nbt.Compounds(v)
		default:
			name, ok := e.key()
			if !ok {
				return nil, damaged("the name %q", e.name)
			}
			if v, err = e.value(); err == nil {
				col.Extra.Put(name, v)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	col.LightValid = lit || trusted
	if sections == nil || sections.raw.Kind != nbt.ListKind {
		return nil, damaged("no sections")
	}
	if err := c.readSections(sections.raw, col); err != nil {
		return nil, err
	}
	complete := false
	if heights != nil {
		if complete, err = readHeights(heights.raw, col); err != nil {
			return nil, err
		}
	}
	extra, _ := col.Extra.Compound(keySections)
	if missingBlocks(extra) {
		// These blocks are air until their engine returns.
		complete, col.LightValid = false, false
	}
	if !complete {
		col.BuildHeights()
	}
	return legacy, nil
}

// readSection keeps an unresolved block palette as raw NBT. Sections outside
// the dimension are ordinary compounds and have no effect on the terrain.
func missingBlocks(sections *nbt.Compound) bool {
	for _, v := range sections.All() {
		s, _ := v.(*nbt.Compound)
		blocks, _ := s.Get(keyBlocks)
		if _, kept := blocks.(nbt.Raw); kept {
			return true
		}
	}
	return false
}

func position(t *nbt.Compound) (p geom.BlockPos, ok bool) {
	x, okX := t.Int32("x")
	y, okY := t.Int32("y")
	z, okZ := t.Int32("z")
	return geom.BlockPos{X: x, Y: y, Z: z}, okX && okY && okZ
}

// keep sets an element of a list aside, to be written back as it is.
func keep(col *world.Column, list string, t *nbt.Compound) {
	l, _ := col.Extra.List(list)
	if l == nil {
		l = nbt.NewList(nbt.CompoundKind)
		col.Extra.Put(list, l)
	}
	l.Append(t)
}

func (c *dialect) readBlockEntities(v any, col *world.Column) {
	for _, t := range nbt.Compounds(v) {
		p, ok := position(t)
		if y := p.Y - col.Dim.MinY; !ok || p.Chunk() != col.Pos || y < 0 || y >= col.Dim.Height() {
			keep(col, keyBlockEntities, t)
			continue
		}
		e := &world.BlockEntity{Type: registry.None, Pos: p, Extra: t}
		if name, ok := t.String("id"); ok {
			if e.Type = find(c.blockEntities, []byte(name)); e.Type != registry.None {
				t.Delete("id")
			}
		}
		t.Delete("x")
		t.Delete("y")
		t.Delete("z")
		col.PutEntity(e)
	}
	col.Dirty = false
}

func readTicks(v any, list string, r *registry.Registry, col *world.Column) (out []world.ScheduledTick) {
	for _, t := range nbt.Compounds(v) {
		name, _ := t.String("i")
		id := find(r, []byte(name))
		at, ok := position(t)
		if id == registry.None || !ok || at.Chunk() != col.Pos {
			keep(col, list, t)
			continue
		}
		delay, _ := t.Int64("t")
		priority, _ := t.Int64("p")
		out = append(out, world.ScheduledTick{Pos: at, Target: id, At: delay, Priority: int8(priority), Seq: uint32(len(out))})
	}
	return out
}

// readHeights reports whether every map was there.
func readHeights(raw nbt.Raw, col *world.Column) (bool, error) {
	if raw.Kind != nbt.CompoundKind {
		return false, nil
	}
	var r nbt.Reader
	r.Reset(raw.Data)
	found := 0
	var unknown *nbt.Compound
	for {
		kind, name := r.NextKey()
		if kind == nbt.End {
			break
		}
		known := false
		for _, k := range heightKinds {
			if string(name) != heightNames[k] {
				continue
			}
			known = true
			if kind != nbt.LongArray {
				r.Skip(kind)
				continue
			}
			words := col.HeightWords(k)
			if read := r.LongsInto(words[:0:len(words)]); len(read) == len(words) && fits(col, k) {
				found++
			}
		}
		if !known {
			if unknown == nil {
				unknown = nbt.NewCompound()
				col.Extra.Put(keyHeights, unknown)
			}
			key := r.Text(name)
			if v := r.Value(kind); v != nil {
				unknown.Put(key, v)
			}
		}
	}
	if err := r.Err(); err != nil {
		return false, damaged("%s: %v", keyHeights, err)
	}
	return found == len(heightKinds), nil
}

func fits(col *world.Column, kind uint8) bool {
	top := col.Dim.MinY + col.Dim.Height()
	for i := range int32(256) {
		if col.Height(kind, i&15, i>>4) > top {
			return false
		}
	}
	return true
}

func (c *dialect) readSections(raw nbt.Raw, col *world.Column) error {
	u := unpackers.Get().(*unpacker)
	defer unpackers.Put(u)
	var r nbt.Reader
	r.Reset(raw.Data)
	kind, n := r.ListHeader()
	if n > 0 && kind != nbt.CompoundKind {
		return damaged("sections of kind %v", kind)
	}
	hasBiomes := make([]bool, len(col.Sec))
	for range n {
		if err := c.readSection(&r, raw.Data, u, col, hasBiomes); err != nil {
			return err
		}
	}
	if err := r.Err(); err != nil {
		return damaged("%v", err)
	}
	for i := 1; i < len(col.Sec)-1; i++ {
		if !hasBiomes[i] {
			if err := u.fillBiomes(col, i, c.plains, c.data.BiomeSize); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *dialect) readSection(r *nbt.Reader, data []byte, u *unpacker, col *world.Column, hasBiomes []bool) error {
	var y int64
	var blocks, biomes nbt.Raw
	var light [2][]byte
	var hidden [2]bool
	var unknown *nbt.Compound
	start := r.Pos()
	for {
		kind, name := r.NextKey()
		if kind == nbt.End {
			break
		}
		switch string(name) {
		case "Y":
			y, _ = nbt.AsInt64(r.Value(kind))
		case keyBlocks:
			blocks = r.Raw(kind)
		case keyBiomes:
			biomes = r.Raw(kind)
		case "SkyLight", "BlockLight":
			l := world.Sky
			if name[0] == 'B' {
				l = world.Glow
			}
			if raw := r.Raw(kind); kind == nbt.ByteArray && len(raw.Data) == 4+len(world.Levels{}) {
				light[l] = raw.Data[4:]
			}
		case paperPrefix + "skylight_state", paperPrefix + "blocklight_state":
			l := world.Sky
			if name[len(paperPrefix)] == 'b' {
				l = world.Glow
			}
			v, _ := nbt.AsInt64(r.Value(kind))
			hidden[l] = v == paperHidden
		default:
			key := r.Text(name)
			if v := r.Value(kind); v != nil {
				if unknown == nil {
					unknown = nbt.NewCompound()
				}
				unknown.Put(key, v)
			}
		}
	}
	if r.Err() != nil {
		return nil // reported by the caller
	}
	if int64(int8(y)) != y {
		return damaged("a section at height %d", y)
	}
	i := int(y) - int(col.Dim.MinY>>4) + 1
	inside, outside := i > 0 && i < len(col.Sec)-1, i < 0 || i >= len(col.Sec)
	if outside || !inside && (blocks.Data != nil || biomes.Data != nil) {
		var whole nbt.Reader
		whole.Reset(data[start:])
		unknown, _ = whole.Value(nbt.CompoundKind).(*nbt.Compound)
		if err := whole.Err(); err != nil {
			return damaged("section %d: %v", y, err)
		}
		unknown.Delete("Y")
		if !outside {
			for _, name := range [...]string{"SkyLight", "BlockLight", paperPrefix + "skylight_state", paperPrefix + "blocklight_state"} {
				unknown.Delete(name)
			}
		}
	}
	if !outside && col.LightValid {
		for l, levels := range light {
			if levels == nil || hidden[l] {
				continue
			}
			if err := col.SetLevels(world.Light(l), i, (*world.Levels)(levels)); err != nil {
				return err
			}
		}
	}
	keep := func(name string, raw nbt.Raw) {
		if _, err := (&entry{[]byte(name), raw}).value(); err != nil {
			return // with names that are no text the game could not read the chunk any more
		}
		if unknown == nil {
			unknown = nbt.NewCompound()
		}
		unknown.Put(name, nbt.Raw{Kind: raw.Kind, Data: bytes.Clone(raw.Data)})
	}
	if inside && blocks.Data != nil {
		foreign, err := c.readBlocks(blocks, u, col, i)
		if err != nil {
			return fmt.Errorf("section %d: %w", y, err)
		}
		if foreign {
			keep(keyBlocks, blocks)
		}
	}
	if inside && biomes.Data != nil {
		foreign, err := c.readBiomes(biomes, u, col, i)
		if err != nil {
			return fmt.Errorf("section %d: %w", y, err)
		}
		if hasBiomes[i] = true; foreign {
			keep(keyBiomes, biomes)
		}
	}
	if unknown != nil {
		all, _ := col.Extra.Compound(keySections)
		if all == nil {
			all = nbt.NewCompound()
			col.Extra.Put(keySections, all)
		}
		all.Put(strconv.FormatInt(y, 10), unknown)
	}
	return nil
}

func containerOf(raw nbt.Raw) (palette nbt.Reader, kind nbt.Kind, entries int, data nbt.Raw, err error) {
	if raw.Kind != nbt.CompoundKind {
		return palette, 0, 0, data, damaged("a palette container of kind %v", raw.Kind)
	}
	var r nbt.Reader
	r.Reset(raw.Data)
	for {
		k, name := r.NextKey()
		if k == nbt.End {
			break
		}
		switch v := r.Raw(k); {
		case k == nbt.ListKind && string(name) == "palette":
			palette.Reset(v.Data)
			kind, entries = palette.ListHeader()
		case k == nbt.LongArray && string(name) == "data":
			data = v
		}
	}
	if entries < 1 || entries > world.Volume {
		err = damaged("a palette with %d entries", entries)
	}
	return palette, kind, entries, data, err
}

// readBlocks reports whether some are foreign: of a mod. Like in vanilla they turn into air.
func (c *dialect) readBlocks(raw nbt.Raw, u *unpacker, col *world.Column, i int) (foreign bool, err error) {
	if foreign, err = c.blockCells(raw, u); err != nil {
		return foreign, err
	}
	if len(u.palette) == 1 && u.palette[0] == 0 {
		return foreign, nil // sections of a new column are air
	}
	return foreign, col.Fill(i, &u.cells)
}

func (c *dialect) blockCells(raw nbt.Raw, u *unpacker) (foreign bool, err error) {
	r, kind, n, data, err := containerOf(raw)
	if err != nil {
		return false, err
	}
	u.palette = u.palette[:0]
	for range n {
		s, unknown, err := c.readState(&r, kind)
		if err != nil {
			return false, err
		}
		foreign = foreign || unknown
		u.palette = append(u.palette, uint16(s))
	}
	if r.Err() != nil {
		return false, damaged("%v", r.Err())
	}
	return foreign, u.unpack(data, blockBits, world.Volume)
}

// readBiomes reports whether some are foreign: of a datapack or plugin that is gone. Like in vanilla they turn into plains.
func (c *dialect) readBiomes(raw nbt.Raw, u *unpacker, col *world.Column, i int) (foreign bool, err error) {
	if foreign, err = c.biomeCells(raw, u); err != nil {
		return foreign, err
	}
	return foreign, col.FillBiomes(i, u.cells[:c.data.BiomeSize])
}

func (c *dialect) biomeCells(raw nbt.Raw, u *unpacker) (foreign bool, err error) {
	r, kind, n, data, err := containerOf(raw)
	if err != nil {
		return false, err
	}
	if kind != nbt.String {
		return false, damaged("biomes of kind %v", kind)
	}
	u.palette = u.palette[:0]
	for range n {
		name := r.StringBytes()
		id := find(c.biomes, name)
		if id == registry.None {
			c.miss("Nothing on this server brings the biome %q any more. Its land looks like plains, and the files keep its name", name)
			foreign, id = true, registry.ID(c.plains)
		}
		u.palette = append(u.palette, uint16(id))
	}
	if r.Err() != nil {
		return false, damaged("%v", r.Err())
	}
	return foreign, u.unpack(data, 1, c.data.BiomeSize)
}

// keeps reports whether a section still has what cells made of raw, so that raw can go back into the file.
func (c *dialect) keeps(raw any, stored world.Packed, size int, cells func(nbt.Raw, *unpacker) (bool, error)) bool {
	saved, ok := raw.(nbt.Raw)
	if !ok {
		return false
	}
	u := unpackers.Get().(*unpacker)
	defer unpackers.Put(u)
	if _, err := cells(saved, u); err != nil {
		return false
	}
	now := make([]uint16, size)
	stored.Unpack(now)
	return slices.Equal(now, u.cells[:size])
}

func (u *unpacker) fillBiomes(col *world.Column, i int, biome uint16, size int) error {
	cells := u.cells[:size]
	for k := range cells {
		cells[k] = biome
	}
	return col.FillBiomes(i, cells)
}

func (u *unpacker) unpack(data nbt.Raw, atLeast, n int) error {
	cells := u.cells[:n]
	width := bitsFor(len(u.palette), atLeast)
	if width == 0 {
		for i := range cells {
			cells[i] = u.palette[0]
		}
		return nil
	}
	var r nbt.Reader
	r.Reset(data.Data)
	if u.words = r.LongsInto(u.words); len(u.words) != wordsFor(n, width) {
		return damaged("%d words for %d cells of %d bits", len(u.words), n, width)
	}
	per, mask := 64/width, uint64(1)<<width-1
	for _, w := range u.words {
		part := cells[:min(per, len(cells))]
		cells = cells[len(part):]
		for i := range part {
			v := w & mask
			w >>= uint(width)
			if v >= uint64(len(u.palette)) {
				return damaged("entry %d of a palette of %d", v, len(u.palette))
			}
			part[i] = u.palette[v]
		}
	}
	return nil
}
