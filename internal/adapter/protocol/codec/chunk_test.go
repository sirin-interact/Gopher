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

var classSize = [world.Classes]int{world.Slot2: 1088, world.Slot4: 2112, world.Slot8: 5120, world.Slot16: 8192, world.SlotLight: 2048, world.SlotNoise: 128}

// arena stores section slots the way package world lays them out.
type arena struct{ mem []byte }

func (a *arena) alloc(c world.Class) world.Ref {
	at := max(len(a.mem), 64)
	a.mem = append(a.mem, make([]byte, at+classSize[c]-len(a.mem))...)
	return world.Ref(at / 64)
}

func (a *arena) slot(r world.Ref, c world.Class) []byte {
	return a.mem[int(r)*64 : int(r)*64+classSize[c]]
}

// store packs cells into the smallest class and returns its kind, 0 when all cells are equal.
func (a *arena) store(values []uint16, classes []world.Class) (kind uint8, ref world.Ref, n uint16) {
	var palette []uint16
	for _, v := range values {
		if !slices.Contains(palette, v) {
			palette = append(palette, v)
		}
	}
	slices.Sort(palette)
	if len(palette) == 1 {
		return 0, 0, palette[0]
	}
	for i, c := range classes {
		width := map[world.Class]int{world.Slot2: 2, world.Slot4: 4, world.Slot8: 8, world.Slot16: 16}[c]
		if width < 16 && len(palette) > 1<<width {
			continue
		}
		ref = a.alloc(c)
		slot := a.slot(ref, c)
		if width < 16 {
			for j, v := range palette {
				binary.LittleEndian.PutUint16(slot[cells*width/8+2*j:], v)
			}
		}
		for j, v := range values {
			if width < 16 {
				v = uint16(slices.Index(palette, v))
			}
			if width == 16 {
				binary.LittleEndian.PutUint16(slot[2*j:], v)
			} else {
				slot[j*width/8] |= byte(v) << (j * width % 8)
			}
		}
		return uint8(i + 1), ref, uint16(len(palette))
	}
	panic("too many values")
}

var (
	blockClasses = []world.Class{world.Slot4, world.Slot8, world.Slot16}
	biomeClasses = []world.Class{world.Slot2, world.Slot4, world.Slot8, world.Slot16}
)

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

func (a *arena) column(p *parsedChunk) *world.Column {
	c := &world.Column{Pos: geom.ChunkPos{X: p.x, Z: p.z}, Dim: &world.Dimension{MinY: -64, Sections: int32(len(p.sections))}, Sec: make([]world.Section, len(p.sections)+2)}
	for kind, words := range p.heights {
		copy(c.Heights[kind][:], words)
	}
	for i, s := range p.sections {
		into := &c.Sec[i+1]
		into.NonAir, into.WithFluid = s.nonAir, s.fluid
		into.Kind, into.Blocks, into.Single = a.store(s.blocks, blockClasses)
		var kind uint8
		kind, into.Biomes, into.Biome = a.store(s.biomes, biomeClasses)
		into.Light = kind << 4
	}
	bit := func(mask []byte, i int) bool { return i/8 < len(mask) && mask[i/8]>>(i%8)&1 != 0 }
	next := [2]int{}
	for i := range c.Sec {
		s := &c.Sec[i]
		for layer := range 2 {
			switch {
			case bit(p.masks[layer], i):
				data := p.light[layer][next[layer]]
				next[layer]++
				if bytes.Count(data, []byte{0xFF}) == len(data) {
					s.Light |= lightFull << (2 * layer)
					continue
				}
				ref := a.alloc(world.SlotLight)
				copy(a.slot(ref, world.SlotLight), data)
				s.Light |= lightArray << (2 * layer)
				if layer == 0 {
					s.Sky = ref
				} else {
					s.Glow = ref
				}
			case bit(p.masks[layer+2], i):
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
	for i, m := range masks {
		p.masks[i] = binary.LittleEndian.AppendUint64(nil, m)[:(bits.Len64(m)+7)/8]
	}
	return p
}

func chunkCodec(tb testing.TB, a *arena, stateBits uint8) *Codec {
	d, packets := smallData()
	d.StateBits = stateBits
	return newCodec(tb, d, packets, a.slot)
}

type signData struct{ text *nbt.Compound }

func (s signData) ClientData() *nbt.Compound { return s.text }

func TestChunkRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, sections := range []int{1, 8, 16, 24, 31} {
		for _, stateBits := range []uint8{15, 16} {
			want := randomChunk(r, sections, 1<<15)
			want.entities = nil
			a := &arena{}
			column := a.column(want)
			b, err := chunkCodec(t, a, stateBits).AppendChunk([]byte{1, 2}, column)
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
	a := &arena{}
	want := randomChunk(rand.New(rand.NewPCG(1, 2)), 1, 100)
	c := a.column(want)
	c.Entities = map[uint32]*world.BlockEntity{
		1: {Type: 1, Pos: geom.BlockPos{X: -45, Y: -64, Z: 122}, Data: struct{}{}},
		2: {Type: 7, Pos: geom.BlockPos{X: -48, Y: 65, Z: 112}, Data: signData{nbt.NewCompound().Put("a", "b")}},
		3: {Type: 7, Pos: geom.BlockPos{X: -33, Y: 0, Z: 127}, Data: signData{}},
	}
	b, err := chunkCodec(t, a, 16).AppendChunk(nil, c)
	if err != nil {
		t.Fatal(err)
	}
	got := readTestChunk(t, b, 1, 16).entities
	slices.Sort(got)
	if expected := []string{`0 65 7 {a:"b"}`, "255 0 7 none", "58 -64 1 none"}; !slices.Equal(got, expected) {
		t.Errorf("got %q", got)
	}
	c.Dim.Sections = 32
	if _, err := chunkCodec(t, a, 16).AppendChunk(nil, c); err == nil {
		t.Error("a world without room for its height maps was accepted")
	}
	c.Dim.Sections = 1
	c.Entities[1].Type = 99
	if b, err := chunkCodec(t, a, 16).AppendChunk([]byte{1}, c); err == nil || len(b) != 1 {
		t.Error("an unknown block entity type was accepted")
	}
}

func TestGoldenChunks(t *testing.T) {
	for _, v := range vectors(t, "core/chunks.json") {
		raw := unhex(t, v.Hex)
		a := &arena{}
		c := chunkCodec(t, a, 16)
		if v.Name == "level_chunk_with_light" {
			want := readTestChunk(t, raw, 24, 16)
			column := a.column(want)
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
		column := a.column(&parsedChunk{sections: []section{want}})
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
func terrain(a *arena) *world.Column {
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
	return a.column(p)
}

func TestChunkDoesNotAllocate(t *testing.T) {
	a := &arena{}
	c, column := chunkCodec(t, a, 16), terrain(a)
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
	a := &arena{}
	c, column := chunkCodec(b, a, 16), terrain(a)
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
