package anvil

import (
	"fmt"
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

func (e *entry) value() any {
	var r nbt.Reader
	r.Reset(e.raw.Data)
	return r.Value(e.raw.Kind)
}

func (e *entry) number() (int64, bool) {
	if e.raw.Kind < nbt.Byte || e.raw.Kind > nbt.Double {
		return 0, false
	}
	return nbt.AsInt64(e.value())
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

// status returns how far a chunk is, in full.
func (t *tree) status() string {
	for _, name := range [...]string{"status", "Status"} {
		if e := t.find(name); e != nil && e.raw.Kind == nbt.String {
			s, _ := e.value().(string)
			if !strings.Contains(s, ":") {
				s = "minecraft:" + s
			}
			return s
		}
	}
	return "minecraft:empty"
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
	if status := t.status(); status != statusFull {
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
			c.readBlockEntities(e.value(), col)
		case keyBlockTicks:
			col.BlockTicks = readTicks(e.value(), c.blocks, col.Pos)
		case keyFluidTicks:
			col.FluidTicks = readTicks(e.value(), c.fluids, col.Pos)
		case keyLegacy:
			legacy = compounds(e.value())
		default:
			name, ok := e.key()
			v := e.value()
			if !ok || v == nil {
				return nil, damaged("no value for %q", e.name)
			}
			col.Extra.Put(name, v)
		}
	}
	col.LightValid = lit || trusted
	if sections == nil || sections.raw.Kind != nbt.ListKind {
		return nil, damaged("no sections")
	}
	if err := c.readSections(sections.raw, col); err != nil {
		return nil, err
	}
	if heights == nil || !readHeights(heights.raw, col) {
		col.BuildHeights()
	}
	return legacy, nil
}

func compounds(v any) (out []*nbt.Compound) {
	if l, ok := v.(*nbt.List); ok && l.Kind == nbt.CompoundKind {
		for _, v := range l.Items {
			out = append(out, v.(*nbt.Compound))
		}
	}
	return out
}

func position(t *nbt.Compound) (p geom.BlockPos, ok bool) {
	x, okX := t.Int32("x")
	y, okY := t.Int32("y")
	z, okZ := t.Int32("z")
	return geom.BlockPos{X: x, Y: y, Z: z}, okX && okY && okZ
}

func (c *dialect) readBlockEntities(v any, col *world.Column) {
	for _, t := range compounds(v) {
		p, ok := position(t)
		if y := p.Y - col.Dim.MinY; !ok || p.Chunk() != col.Pos || y < 0 || y >= col.Dim.Height() {
			keep, _ := col.Extra.List(keyBlockEntities)
			if keep == nil {
				keep = nbt.NewList(nbt.CompoundKind)
				col.Extra.Put(keyBlockEntities, keep)
			}
			keep.Append(t)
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

func readTicks(v any, r *registry.Registry, p geom.ChunkPos) (out []world.ScheduledTick) {
	for _, t := range compounds(v) {
		name, _ := t.String("i")
		id := find(r, []byte(name))
		at, ok := position(t)
		if id == registry.None || !ok || at.Chunk() != p {
			continue
		}
		delay, _ := t.Int64("t")
		priority, _ := t.Int64("p")
		out = append(out, world.ScheduledTick{Pos: at, Target: id, At: delay, Priority: int8(priority), Seq: uint32(len(out))})
	}
	return out
}

func readHeights(raw nbt.Raw, col *world.Column) bool {
	if raw.Kind != nbt.CompoundKind {
		return false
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
			if kind != nbt.LongArray || string(name) != heightNames[k] {
				continue
			}
			known = true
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
	return found == len(heightKinds)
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
		case "block_states":
			blocks = r.Raw(kind)
		case "biomes":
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
	inside := i > 0 && i < len(col.Sec)-1
	if i < 0 || i >= len(col.Sec) || !inside && (blocks.Data != nil || biomes.Data != nil) {
		var whole nbt.Reader
		whole.Reset(data[start:])
		unknown = whole.Value(nbt.CompoundKind).(*nbt.Compound)
		unknown.Delete("Y")
	} else if col.LightValid {
		for l, levels := range light {
			if levels == nil || hidden[l] {
				continue
			}
			if err := col.SetLevels(world.Light(l), i, (*world.Levels)(levels)); err != nil {
				return err
			}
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
	if !inside {
		return nil
	}
	if blocks.Data != nil {
		if err := c.readBlocks(blocks, u, col, i); err != nil {
			return fmt.Errorf("section %d: %w", y, err)
		}
	}
	if biomes.Data != nil {
		if err := c.readBiomes(biomes, u, col, i); err != nil {
			return fmt.Errorf("section %d: %w", y, err)
		}
		hasBiomes[i] = true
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

func (c *dialect) readBlocks(raw nbt.Raw, u *unpacker, col *world.Column, i int) error {
	r, kind, n, data, err := containerOf(raw)
	if err != nil {
		return err
	}
	u.palette = u.palette[:0]
	for range n {
		s, err := c.readState(&r, kind)
		if err != nil {
			return err
		}
		u.palette = append(u.palette, uint16(s))
	}
	if r.Err() != nil {
		return damaged("%v", r.Err())
	}
	if n == 1 && u.palette[0] == 0 {
		return nil // sections of a new column are air
	}
	if err := u.unpack(data, blockBits, world.Volume); err != nil {
		return err
	}
	return col.Fill(i, &u.cells)
}

func (c *dialect) readBiomes(raw nbt.Raw, u *unpacker, col *world.Column, i int) error {
	r, kind, n, data, err := containerOf(raw)
	if err != nil {
		return err
	}
	if kind != nbt.String {
		return damaged("biomes of kind %v", kind)
	}
	u.palette = u.palette[:0]
	for range n {
		name := r.StringBytes()
		id := find(c.biomes, name)
		if id == registry.None {
			return damaged("unknown biome %q", name)
		}
		u.palette = append(u.palette, uint16(id))
	}
	if n == 1 {
		return u.fillBiomes(col, i, u.palette[0], c.data.BiomeSize)
	}
	if err := u.unpack(data, 1, c.data.BiomeSize); err != nil {
		return err
	}
	return col.FillBiomes(i, u.cells[:c.data.BiomeSize])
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
