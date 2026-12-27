package codec

import (
	"bytes"
	"math/bits"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// memory stands in for the slots of package world.
type memory struct {
	blocks, biomes map[*world.Section]Cells
	sky, glow      map[*world.Section]*[lightSize]byte
}

func newMemory() *memory {
	return &memory{map[*world.Section]Cells{}, map[*world.Section]Cells{}, map[*world.Section]*[lightSize]byte{}, map[*world.Section]*[lightSize]byte{}}
}

func (m *memory) views() Views {
	return Views{
		Blocks: func(c *world.Column, i int) Cells { return m.blocks[&c.Sec[i]] },
		Biomes: func(c *world.Column, i int) Cells { return m.biomes[&c.Sec[i]] },
		Sky:    func(c *world.Column, i int) *[lightSize]byte { return m.sky[&c.Sec[i]] },
		Glow:   func(c *world.Column, i int) *[lightSize]byte { return m.glow[&c.Sec[i]] },
	}
}

// packed stores values the way package world does, with the smallest of the given widths that fits.
func packed(values []uint16, widths ...uint8) Cells {
	palette := slices.Compact(slices.Sorted(slices.Values(values)))
	if len(palette) == 1 {
		return Cells{Single: palette[0]}
	}
	width := widths[slices.IndexFunc(widths, func(w uint8) bool { return len(palette) <= 1<<w })]
	c := Cells{Bits: width, Words: make([]uint64, len(values)*int(width)/64)}
	if width < 16 {
		c.Palette = palette
	}
	for i, v := range values {
		if width < 16 {
			index, _ := slices.BinarySearch(palette, v)
			v = uint16(index)
		}
		c.Words[i*int(width)/64] |= uint64(v) << (i * int(width) % 64)
	}
	return c
}

// chunkForm is what a client of one version expects.
type chunkForm struct {
	name       string
	protocol   int32
	stateBits  uint8
	biomeCells int
}

var chunkForms = []chunkForm{{"1.21.11", 774, 15, 64}, {"26.1.2", 775, 15, 64}, {"26.2", 776, 15, 64}, {"26.3", 777, 16, 64}, {"26.4.1", 779, 16, 4096}}

func (f chunkForm) widestBiomePalette() int {
	if f.biomeCells == 64 {
		return 3
	}
	return 8
}

type section struct {
	nonAir, fluid  uint16
	blocks, biomes []uint16
}

type parsedEntity struct {
	column uint8
	y      int16
	kind   int32
	data   any
}

type parsedChunk struct {
	x, z     int32
	heights  map[int32][]uint64
	sections []section
	entities []parsedEntity
	masks    [4]uint64
	light    [2][][]byte
}

func (m *memory) column(p *parsedChunk) *world.Column {
	c := &world.Column{Pos: geom.ChunkPos{X: p.x, Z: p.z}, Dim: &world.Dimension{MinY: -64, Sections: int32(len(p.sections))}, Sec: make([]world.Section, len(p.sections)+2)}
	for kind, words := range p.heights {
		copy(c.Heights[kind][:], words)
	}
	for i, s := range p.sections {
		into := &c.Sec[i+1]
		into.NonAir, into.WithFluid = s.nonAir, s.fluid
		m.blocks[into], m.biomes[into] = packed(s.blocks, 4, 8, 16), packed(s.biomes, 2, 4, 8, 16)
		if len(s.biomes) == 64 {
			m.biomes[into] = packed(s.biomes, 16)
		}
	}
	has := func(mask uint64, i int) bool { return mask>>i&1 != 0 }
	for layer, light := range []map[*world.Section]*[lightSize]byte{m.sky, m.glow} {
		next := 0
		for i := range c.Sec {
			s := &c.Sec[i]
			switch {
			case has(p.masks[layer], i):
				light[s] = (*[lightSize]byte)(p.light[layer][next])
				next++
				if light[s][0] == 0xFF {
					s.Light |= lightFull << (2 * layer)
				} else {
					s.Light |= lightArray << (2 * layer)
				}
			case has(p.masks[layer+2], i):
				s.Light |= lightZero << (2 * layer)
			}
		}
	}
	return c
}

// readTestContainer follows the rules of the client, not those of the encoder.
func readTestContainer(r *wire.Reader, cells, smallest, largest, direct int) []uint16 {
	out := make([]uint16, cells)
	width := int(r.U8())
	if width == 0 {
		v := uint16(r.VarInt())
		for i := range out {
			out[i] = v
		}
		return out
	}
	var palette []uint16
	if width <= largest {
		width = max(width, smallest)
		for range r.VarInt() {
			palette = append(palette, uint16(r.VarInt()))
		}
	} else {
		width = direct
	}
	per := 64 / width
	var word uint64
	for i := range out {
		if i%per == 0 {
			word = uint64(r.I64())
		}
		v := uint16(word >> (i % per * width) & (1<<width - 1))
		if palette != nil {
			v = palette[v]
		}
		out[i] = v
	}
	return out
}

func readTestSection(r *wire.Reader, f chunkForm, biomeBits int) section {
	s := section{nonAir: r.U16()}
	if f.protocol >= 775 {
		s.fluid = r.U16()
	}
	s.blocks = readTestContainer(r, 4096, 4, 8, int(f.stateBits))
	s.biomes = readTestContainer(r, f.biomeCells, 1, f.widestBiomePalette(), biomeBits)
	return s
}

func readTestSet(r *wire.Reader, f chunkForm) (set uint64) {
	if f.protocol < 777 {
		for i := range r.VarInt() {
			set |= uint64(r.I64()) << (64 * i)
		}
		return set
	}
	for i, b := range r.Bytes(8) {
		set |= uint64(b) << (8 * i)
	}
	return set
}

func readTestChunk(t *testing.T, b []byte, sections int, f chunkForm, biomeBits int) *parsedChunk {
	t.Helper()
	r := wire.NewReader(b)
	r.VarInt()
	p := &parsedChunk{x: r.I32(), z: r.I32(), heights: map[int32][]uint64{}}
	for range r.VarInt() {
		kind := r.VarInt()
		for range r.VarInt() {
			p.heights[kind] = append(p.heights[kind], uint64(r.I64()))
		}
	}
	data := wire.NewReader(r.Bytes(1 << 21))
	for range sections {
		p.sections = append(p.sections, readTestSection(data, f, biomeBits))
	}
	if err := data.Close(); err != nil {
		t.Fatal("section data: ", err)
	}
	for range r.VarInt() {
		p.entities = append(p.entities, parsedEntity{r.U8(), r.I16(), r.VarInt(), r.NBT()})
	}
	for i := range p.masks {
		p.masks[i] = readTestSet(r, f)
	}
	for i := range p.light {
		for range r.VarInt() {
			p.light[i] = append(p.light[i], r.Bytes(2048))
		}
	}
	if err := r.Close(); err != nil {
		t.Fatal("chunk packet: ", err)
	}
	return p
}

func randomCells(r *rand.Rand, cells, distinct, limit int) []uint16 {
	values := make([]uint16, distinct)
	for i := range values {
		for {
			if v := uint16(r.IntN(limit)); !slices.Contains(values[:i], v) {
				values[i] = v
				break
			}
		}
	}
	out := make([]uint16, cells)
	for i := range out {
		out[i] = values[i%distinct]
	}
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func randomChunk(r *rand.Rand, sections, biomeCells, biomes int) *parsedChunk {
	p := &parsedChunk{x: -3, z: 7, heights: map[int32][]uint64{}}
	for _, kind := range sentHeightmaps {
		per := 64 / bits.Len(uint(sections*16))
		for range (256 + per - 1) / per {
			p.heights[int32(kind)] = append(p.heights[int32(kind)], r.Uint64())
		}
	}
	blockSizes, biomeSizes := []int{1, 2, 16, 17, 40, 256, 257, 1000}, []int{1, 1, 2, 4, 5, 16, 17, 60}
	for i := range sections {
		p.sections = append(p.sections, section{uint16(i), uint16(2 * i), randomCells(r, 4096, blockSizes[i%len(blockSizes)], 1<<15),
			randomCells(r, biomeCells, min(biomeSizes[(i/2)%len(biomeSizes)], biomes), biomes)})
	}
	for i := range sections + 2 {
		for layer := range 2 {
			switch i % 4 {
			case 1:
				p.masks[layer+2] |= 1 << i
			case 2, 3:
				p.masks[layer] |= 1 << i
				data := bytes.Repeat([]byte{0xFF}, 2048)
				if i%4 == 3 {
					for j := range data {
						data[j] = byte(r.Uint32())
					}
				}
				p.light[layer] = append(p.light[layer], data)
			}
		}
	}
	return p
}

// chunkCodec also makes codecs for versions that lack other layouts.
func chunkCodec(tb testing.TB, m *memory, f chunkForm, biomes int) *Codec {
	d, packets := smallData()
	c := newCodec(tb, d, packets, m.views())
	d.Version.Protocol, d.StateBits, d.BiomeSize, d.BiomeBits = f.protocol, f.stateBits, f.biomeCells, uint8(bits.Len(uint(biomes-1)))
	c.chunk = chunkLayoutOf(d)
	return c
}

var today = chunkForms[len(chunkForms)-1]

type signData struct{ text *nbt.Compound }

func (s signData) ClientData() *nbt.Compound { return s.text }

func TestChunkRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, f := range chunkForms {
		for _, sections := range []int{1, 8, 16, 24, 31} {
			for _, biomes := range []int{3, 68, 300} {
				want := randomChunk(r, sections, f.biomeCells, biomes)
				if f.protocol < 775 {
					for i := range want.sections {
						want.sections[i].fluid = 0
					}
				}
				m := newMemory()
				column := m.column(want)
				c := chunkCodec(t, m, f, biomes)
				b, err := c.AppendChunk([]byte{1, 2}, column)
				if err != nil {
					t.Fatal(err)
				}
				if got := readTestChunk(t, b[2:], sections, f, int(c.data.BiomeBits)); !reflect.DeepEqual(got, want) {
					t.Errorf("%s: %d sections with %d biomes differ", f.name, sections, biomes)
				}
			}
		}
	}
}

func TestChunkBlockEntities(t *testing.T) {
	m := newMemory()
	want := randomChunk(rand.New(rand.NewPCG(1, 2)), 1, 4096, 68)
	c := m.column(want)
	text := nbt.NewCompound().Put("a", "b")
	c.Entities = map[uint32]*world.BlockEntity{
		1: {Type: 1, Pos: geom.BlockPos{X: -45, Y: -64, Z: 122}, Data: struct{}{}},
		2: {Type: 7, Pos: geom.BlockPos{X: -48, Y: 65, Z: 112}, Data: signData{text}},
		3: {Type: 7, Pos: geom.BlockPos{X: -33, Y: 0, Z: 127}, Data: signData{}},
	}
	codec := chunkCodec(t, m, today, 68)
	b, err := codec.AppendChunk(nil, c)
	if err != nil {
		t.Fatal(err)
	}
	got := readTestChunk(t, b, 1, today, 7).entities
	slices.SortFunc(got, func(a, b parsedEntity) int { return int(a.y) - int(b.y) })
	if expected := []parsedEntity{{58, -64, 1, nil}, {255, 0, 7, nil}, {0, 65, 7, text}}; !reflect.DeepEqual(got, expected) {
		t.Errorf("got %v", got)
	}
	c.Dim.Sections = 32
	if _, err := codec.AppendChunk(nil, c); err == nil {
		t.Error("a world without room for its height maps was accepted")
	}
	c.Dim.Sections = 1
	c.Entities[1].Type = 99
	if b, err := codec.AppendChunk([]byte{1}, c); err == nil || len(b) != 1 {
		t.Error("an unknown block entity type was accepted")
	}
}

func TestCellsOfAnotherVersion(t *testing.T) {
	for name, v := range map[string]struct {
		form   chunkForm
		biomes bool
		cells  Cells
	}{
		"groups of blocks":     {today, true, Cells{Bits: 16, Words: make([]uint64, 16)}},
		"single blocks":        {chunkForms[0], true, Cells{Bits: 16, Words: make([]uint64, 1024)}},
		"wide biome palette":   {chunkForms[0], true, Cells{Bits: 4, Palette: []uint16{1, 2}, Words: make([]uint64, 4)}},
		"narrow block palette": {today, false, Cells{Bits: 2, Palette: []uint16{1, 2}, Words: make([]uint64, 128)}},
	} {
		c := chunkCodec(t, newMemory(), v.form, 68)
		as := &c.chunk.blocks
		if v.biomes {
			as = &c.chunk.biomes
		}
		if b, err := encoded(c, func(e *Encoder) { e.cells(v.cells, as) }); err == nil {
			t.Errorf("%s: got %.40x", name, b)
		}
	}
}

func TestGoldenChunks(t *testing.T) {
	for _, f := range chunkForms {
		sections := 0
		for _, v := range versionVectors(t, f.name, "core/chunks.json") {
			raw := unhex(t, v.Hex)
			m := newMemory()
			c := chunkCodec(t, m, f, 68)
			if v.Name == "level_chunk_with_light" {
				want := readTestChunk(t, raw, 24, f, 7)
				column := m.column(want)
				column.Entities = map[uint32]*world.BlockEntity{}
				for i, b := range want.entities {
					at := &world.BlockEntity{Type: registry.ID(b.kind), Pos: geom.BlockPos{X: int32(b.column >> 4), Y: int32(b.y), Z: int32(b.column & 15)}}
					if text, ok := b.data.(*nbt.Compound); ok {
						at.Data = signData{text}
					}
					column.Entities[uint32(i)] = at
				}
				c.chunkID = wire.NewReader(raw).VarInt()
				equal := false
				for range 100 { // the order of block entities is random
					b, err := c.AppendChunk(nil, column)
					if err != nil {
						t.Fatal(err)
					}
					equal = equal || bytes.Equal(b, raw)
				}
				if !equal {
					t.Errorf("%s: the packet differs from the official one", f.name)
				}
				sections++
				continue
			}
			if !strings.HasPrefix(v.Name, "section_") {
				continue
			}
			sections++
			want := readTestSection(wire.NewReader(raw), f, 7)
			column := m.column(&parsedChunk{sections: []section{want}})
			b, err := encoded(c, func(e *Encoder) { e.sections(column) })
			if err != nil {
				t.Fatal(f.name, v.Name, err)
			}
			r := wire.NewReader(b)
			size := int(r.VarInt())
			if got := readTestSection(r, f, 7); size != len(b)-wire.VarIntSize(int32(size)) || r.Close() != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %s differs", f.name, v.Name)
			}
		}
		if sections < 13 {
			t.Errorf("%s: only %d vectors", f.name, sections)
		}
	}
}

// terrain imitates a generated overworld chunk: uniform sections below and above, mixed ones around the surface.
func terrain(m *memory) *world.Column {
	r := rand.New(rand.NewPCG(3, 4))
	p := randomChunk(r, 24, 4096, 68)
	for i := range p.sections {
		s := &p.sections[i]
		s.biomes = randomCells(r, 4096, 1, 68)
		s.blocks = randomCells(r, 4096, 1, 30000)
		if i >= 2 && i < 9 {
			palette := make([]uint16, []int{14, 24, 30, 45, 24, 15, 12}[i-2])
			for j := range palette {
				palette[j] = uint16(r.IntN(30000))
			}
			for j := range s.blocks {
				s.blocks[j] = palette[0]
				if r.IntN(100) < 25 {
					s.blocks[j] = palette[r.IntN(len(palette))]
				}
			}
		}
	}
	return m.column(p)
}

func TestChunkDoesNotAllocate(t *testing.T) {
	m := newMemory()
	c, column := chunkCodec(t, m, today, 68), terrain(m)
	f, err := frame.NewFramer(1, 1, 256, func(int) *buf.Frame { return nil })
	if err != nil {
		t.Fatal(err)
	}
	packet, framed := make([]byte, 0, 1<<20), make([]byte, 0, 1<<20)
	expectNoAllocs(t, "chunk", func() {
		var err error
		if packet, err = c.AppendChunk(packet[:0], column); err != nil {
			t.Fatal(err)
		}
		if framed, err = f.Append(0, framed[:0], packet); err != nil {
			t.Fatal(err)
		}
	})
}

func BenchmarkChunk(b *testing.B) {
	m := newMemory()
	c, column := chunkCodec(b, m, today, 68), terrain(m)
	packet, err := c.AppendChunk(nil, column)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(len(packet)), "raw-bytes")
	b.Run("encode", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			packet, _ = c.AppendChunk(packet[:0], column)
		}
	})
	b.Run("encode and compress", func(b *testing.B) {
		f, err := frame.NewFramer(1, 1, 256, func(int) *buf.Frame { return nil })
		if err != nil {
			b.Fatal(err)
		}
		framed, _ := f.Append(0, nil, packet)
		b.ReportAllocs()
		for b.Loop() {
			packet, _ = c.AppendChunk(packet[:0], column)
			framed, _ = f.Append(0, framed[:0], packet)
		}
		b.ReportMetric(float64(len(framed)), "frame-bytes")
	})
}
