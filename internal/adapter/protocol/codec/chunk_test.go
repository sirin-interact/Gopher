package codec

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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

type section struct {
	nonAir, fluid  uint16
	blocks, biomes []uint16
}

type parsedChunk struct {
	x, z     int32
	heights  map[int32][]uint64
	sections []section
	entities []string
	masks    [4][]byte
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
	}
	has := func(mask []byte, i int) bool { return i/8 < len(mask) && mask[i/8]>>(i%8)&1 != 0 }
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
func readTestContainer(r *wire.Reader, smallest, largest, direct int) []uint16 {
	out := make([]uint16, 4096)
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

func readTestSection(r *wire.Reader, stateBits int) section {
	return section{r.U16(), r.U16(), readTestContainer(r, 4, 8, stateBits), readTestContainer(r, 1, 8, 9)}
}

func readTestChunk(t *testing.T, b []byte, sections, stateBits int) *parsedChunk {
	t.Helper()
	r := wire.NewReader(b)
	if id := r.VarInt(); id != 47 {
		t.Fatalf("packet %d", id)
	}
	p := &parsedChunk{x: r.I32(), z: r.I32(), heights: map[int32][]uint64{}}
	for range r.VarInt() {
		kind := r.VarInt()
		for range r.VarInt() {
			p.heights[kind] = append(p.heights[kind], uint64(r.I64()))
		}
	}
	data := wire.NewReader(r.Bytes(1 << 21))
	for range sections {
		p.sections = append(p.sections, readTestSection(data, stateBits))
	}
	if err := data.Close(); err != nil {
		t.Fatal("section data: ", err)
	}
	for range r.VarInt() {
		column, y, kind, data := r.U8(), r.I16(), r.VarInt(), "none"
		if v := r.NBT(); v != nil {
			data = nbt.Format(v)
		}
		p.entities = append(p.entities, fmt.Sprintf("%d %d %d %s", column, y, kind, data))
	}
	for i := range p.masks {
		p.masks[i] = r.Bytes(32)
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

func randomCells(r *rand.Rand, distinct, limit int) []uint16 {
	values := make([]uint16, distinct)
	for i := range values {
		for {
			if v := uint16(r.IntN(limit)); !slices.Contains(values[:i], v) {
				values[i] = v
				break
			}
		}
	}
	out := make([]uint16, 4096)
	for i := range out {
		out[i] = values[i%distinct]
	}
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func randomChunk(r *rand.Rand, sections, states int) *parsedChunk {
	p := &parsedChunk{x: -3, z: 7, heights: map[int32][]uint64{}}
	for _, kind := range sentHeightmaps {
		per := 64 / bits.Len(uint(sections*16))
		for range (256 + per - 1) / per {
			p.heights[int32(kind)] = append(p.heights[int32(kind)], r.Uint64())
		}
	}
	blockSizes, biomeSizes := []int{1, 2, 16, 17, 40, 256, 257, 1000}, []int{1, 1, 2, 4, 5, 16, 17, 60}
	for i := range sections {
		p.sections = append(p.sections, section{uint16(i), uint16(2 * i),
			randomCells(r, blockSizes[i%len(blockSizes)], states), randomCells(r, biomeSizes[(i/2)%len(biomeSizes)], 68)})
	}
	masks := [4]uint64{}
	for i := range sections + 2 {
		for layer := range 2 {
			switch i % 4 {
			case 1:
				masks[layer+2] |= 1 << i
			case 2, 3:
				masks[layer] |= 1 << i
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
	for i, mask := range masks {
		p.masks[i] = binary.LittleEndian.AppendUint64(nil, mask)[:(bits.Len64(mask)+7)/8]
	}
	return p
}

func chunkCodec(tb testing.TB, m *memory, stateBits uint8) *Codec {
	d, packets := smallData()
	d.StateBits = stateBits
	return newCodec(tb, d, packets, m.views())
}

type signData struct{ text *nbt.Compound }

func (s signData) ClientData() *nbt.Compound { return s.text }

func TestChunkRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, sections := range []int{1, 8, 16, 24, 31} {
		for _, stateBits := range []uint8{15, 16} {
			want := randomChunk(r, sections, 1<<15)
			want.entities = nil
			m := newMemory()
			column := m.column(want)
			b, err := chunkCodec(t, m, stateBits).AppendChunk([]byte{1, 2}, column)
			if err != nil {
				t.Fatal(err)
			}
			if got := readTestChunk(t, b[2:], sections, int(stateBits)); !reflect.DeepEqual(got, want) {
				t.Errorf("%d sections with %d bit states differ", sections, stateBits)
			}
		}
	}
}

func TestChunkBlockEntities(t *testing.T) {
	m := newMemory()
	want := randomChunk(rand.New(rand.NewPCG(1, 2)), 1, 100)
	c := m.column(want)
	c.Entities = map[uint32]*world.BlockEntity{
		1: {Type: 1, Pos: geom.BlockPos{X: -45, Y: -64, Z: 122}, Data: struct{}{}},
		2: {Type: 7, Pos: geom.BlockPos{X: -48, Y: 65, Z: 112}, Data: signData{nbt.NewCompound().Put("a", "b")}},
		3: {Type: 7, Pos: geom.BlockPos{X: -33, Y: 0, Z: 127}, Data: signData{}},
	}
	b, err := chunkCodec(t, m, 16).AppendChunk(nil, c)
	if err != nil {
		t.Fatal(err)
	}
	got := readTestChunk(t, b, 1, 16).entities
	slices.Sort(got)
	if expected := []string{`0 65 7 {a:"b"}`, "255 0 7 none", "58 -64 1 none"}; !slices.Equal(got, expected) {
		t.Errorf("got %q", got)
	}
	c.Dim.Sections = 32
	if _, err := chunkCodec(t, m, 16).AppendChunk(nil, c); err == nil {
		t.Error("a world without room for its height maps was accepted")
	}
	c.Dim.Sections = 1
	m.biomes[&c.Sec[1]] = Cells{Bits: 16, Words: make([]uint64, 16)}
	if _, err := chunkCodec(t, m, 16).AppendChunk(nil, c); err == nil {
		t.Error("biomes for groups of blocks were accepted")
	}
	delete(m.biomes, &c.Sec[1])
	c.Entities[1].Type = 99
	if b, err := chunkCodec(t, m, 16).AppendChunk([]byte{1}, c); err == nil || len(b) != 1 {
		t.Error("an unknown block entity type was accepted")
	}
}

func TestGoldenChunks(t *testing.T) {
	for _, v := range vectors(t, "core/chunks.json") {
		raw := unhex(t, v.Hex)
		m := newMemory()
		c := chunkCodec(t, m, 16)
		if v.Name == "level_chunk_with_light" {
			want := readTestChunk(t, raw, 24, 16)
			column := m.column(want)
			at := bytes.Index(raw, []byte("\xff\xc0\x07\x0a"))
			if at < 0 {
				t.Fatal("no sign in the golden chunk")
			}
			x, _, err := nbt.DecodeNetwork(raw[at+3:])
			if err != nil {
				t.Fatal(err)
			}
			column.Entities = map[uint32]*world.BlockEntity{
				1: {Type: 1, Pos: geom.BlockPos{X: 3, Y: 65, Z: 10}}, 2: {Type: 7, Pos: geom.BlockPos{Y: -64}, Data: signData{x.(*nbt.Compound)}}}
			equal := false
			for range 100 { // the order of block entities is random
				b, err := c.AppendChunk(nil, column)
				if err != nil {
					t.Fatal(err)
				}
				equal = equal || bytes.Equal(b, raw)
			}
			if !equal {
				t.Error("the packet differs from the official one")
			}
			continue
		}
		if len(v.Name) < 8 || v.Name[:8] != "section_" {
			continue
		}
		want := readTestSection(wire.NewReader(raw), 16)
		column := m.column(&parsedChunk{sections: []section{want}})
		b, err := encoded(c, func(e *Encoder) { e.Sections(column) })
		if err != nil {
			t.Fatal(v.Name, err)
		}
		r := wire.NewReader(b)
		size := int(r.VarInt())
		if got := readTestSection(r, 16); size != len(b)-wire.VarIntSize(int32(size)) || r.Close() != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s differs", v.Name)
		}
	}
}

// terrain imitates a generated overworld chunk: uniform sections below and above, mixed ones around the surface.
func terrain(m *memory) *world.Column {
	r := rand.New(rand.NewPCG(3, 4))
	p := randomChunk(r, 24, 1<<15)
	for i := range p.sections {
		s := &p.sections[i]
		s.biomes = randomCells(r, 1, 68)
		s.blocks = randomCells(r, 1, 30000)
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
	c, column := chunkCodec(t, m, 16), terrain(m)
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
	c, column := chunkCodec(b, m, 16), terrain(m)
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
