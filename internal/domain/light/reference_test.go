package light

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// packReader reads the few columns of a version pack that light depends on.
type packReader struct {
	raw     []byte
	strings []string
	cols    map[string]packColumn
}

type packColumn struct {
	kind    byte
	rows    int
	offsets []byte
	data    []byte
	count   int
}

func readPack(tb testing.TB, path string) *packReader {
	tb.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		tb.Fatal(err)
	}
	le := binary.LittleEndian
	p := &packReader{raw: b, cols: map[string]packColumn{}}
	at := le.Uint32(b[8:])
	n := le.Uint32(b[at:])
	chars := b[at+8+4*n:]
	for i := range n {
		p.strings = append(p.strings, string(chars[le.Uint32(b[at+4+4*i:]):le.Uint32(b[at+8+4*i:])]))
	}
	d := b[le.Uint32(b[12:]):]
	next := func(n int) []byte { v := d[:n]; d = d[n:]; return v }
	name := func() string { return string(next(int(next(1)[0]))) }
	for tables := le.Uint32(next(4)); tables > 0; tables-- {
		table := name()
		rows := int(le.Uint32(next(4)))
		for columns := le.Uint32(next(4)); columns > 0; columns-- {
			column := name()
			c := packColumn{kind: next(1)[0], rows: rows}
			lists, data := le.Uint64(next(8)), le.Uint64(next(8))
			c.count, c.data = int(le.Uint32(next(4))), b[data:]
			if c.kind&0x80 != 0 {
				c.offsets = b[lists:]
			}
			p.cols[table+"."+column] = c
		}
	}
	return p
}

func (p *packReader) uints(tb testing.TB, name string) []uint32 {
	tb.Helper()
	c, ok := p.cols[name]
	if !ok {
		tb.Fatalf("pack has no column %s", name)
	}
	out := make([]uint32, c.count)
	for i := range out {
		switch c.kind & 0x7F {
		case 1:
			out[i] = uint32(c.data[i])
		case 2:
			out[i] = uint32(binary.LittleEndian.Uint16(c.data[2*i:]))
		default:
			out[i] = binary.LittleEndian.Uint32(c.data[4*i:])
		}
	}
	return out
}

func (p *packReader) floats(name string) []float64 {
	c := p.cols[name]
	out := make([]float64, c.count)
	for i := range out {
		out[i] = math.Float64frombits(binary.LittleEndian.Uint64(c.data[8*i:]))
	}
	return out
}

func lists[T any](p *packReader, name string, flat []T) [][]T {
	c := p.cols[name]
	out := make([][]T, c.rows)
	for i := range out {
		out[i] = flat[binary.LittleEndian.Uint32(c.offsets[4*i:]):binary.LittleEndian.Uint32(c.offsets[4*i+4:])]
	}
	return out
}

func (p *packReader) texts(tb testing.TB, name string) []string {
	out := make([]string, p.cols[name].count)
	for i, v := range p.uints(tb, name) {
		out[i] = p.strings[v]
	}
	return out
}

type version struct {
	data   *registry.Data
	blocks map[string]int
}

func readVersion(tb testing.TB, path string, biomeSize int) *version {
	tb.Helper()
	p := readPack(tb, path)
	v := &version{data: &registry.Data{BiomeSize: biomeSize}, blocks: map[string]int{}}
	for _, b := range lists(p, "shape.boxes", p.floats("shape.boxes")) {
		var boxes []geom.AABB
		for ; len(b) > 0; b = b[6:] {
			boxes = append(boxes, geom.AABB{Min: geom.Vec3{X: b[0], Y: b[1], Z: b[2]}, Max: geom.Vec3{X: b[3], Y: b[4], Z: b[5]}})
		}
		v.data.Shapes = append(v.data.Shapes, boxes)
	}
	for _, n := range p.uints(tb, "fluid_state.amount") {
		v.data.Fluids = append(v.data.Fluids, registry.FluidState{Amount: uint8(n)})
	}
	propertyNames := p.texts(tb, "property.name")
	propertyValues := lists(p, "property.values", p.texts(tb, "property.values"))
	names, first, count, def := p.texts(tb, "block.name"), p.uints(tb, "block.first_state"), p.uints(tb, "block.state_count"), p.uints(tb, "block.default_state")
	classes := lists(p, "block.classes", p.texts(tb, "block.classes"))
	properties := lists(p, "block.properties", p.uints(tb, "block.properties"))
	light, dampening, fluid := p.uints(tb, "state.light"), p.uints(tb, "state.dampening"), p.uints(tb, "state.fluid")
	occlusion, flags, heights := p.uints(tb, "state.occlusion"), p.uints(tb, "state.flags"), p.uints(tb, "state.heightmaps")
	bit := map[string]uint32{}
	for i, n := range p.texts(tb, "state_flag.name") {
		bit[n] = 1 << i
	}
	v.data.States = make([]registry.StateInfo, len(light))
	for i, name := range names {
		b := registry.Block{Class: classes[i][0], First: registry.State(first[i]), Default: registry.State(def[i])}
		stride := int32(1)
		for k := len(properties[i]) - 1; k >= 0; k-- {
			id := properties[i][k]
			b.Props = append(b.Props, registry.Property{Name: propertyNames[id], Values: propertyValues[id], Stride: stride})
			stride *= int32(len(propertyValues[id]))
		}
		v.blocks["minecraft:"+name] = i
		v.data.Blocks = append(v.data.Blocks, b)
		for s := first[i]; s < first[i]+count[i]; s++ {
			info := registry.StateInfo{Block: registry.ID(i), Light: uint8(light[s]), Dampening: uint8(dampening[s]), Fluid: uint16(fluid[s]), Occlusion: uint16(occlusion[s]), Heightmaps: uint8(heights[s])}
			for n, f := range map[string]registry.StateFlag{"air": registry.Air, "solid": registry.Solid, "can_occlude": registry.Occludes, "shape_light_occlusion": registry.ShapesLight, "random_ticks": registry.TicksRandomly} {
				if flags[s]&bit[n] != 0 {
					info.Flags |= f
				}
			}
			v.data.States[s] = info
		}
	}
	return v
}

func (v *version) state(tb testing.TB, entry any) uint16 {
	var name string
	var props *nbt.Compound
	switch e := entry.(type) {
	case string:
		name = e
	case *nbt.Compound:
		for _, k := range []string{"", "id", "Name"} {
			if s, ok := e.String(k); ok {
				name = s
			}
		}
		for _, k := range []string{"properties", "Properties"} {
			if c, ok := e.Compound(k); ok {
				props = c
			}
		}
	}
	i, ok := v.blocks[name]
	if !ok {
		tb.Fatalf("unknown block %q", name)
	}
	b := &v.data.Blocks[i]
	id := int32(b.Default - b.First)
	for k, want := range props.All() {
		for _, p := range b.Props {
			if p.Name != k {
				continue
			}
			for n, value := range p.Values {
				if value == want {
					id += (int32(n) - id/p.Stride%int32(len(p.Values))) * p.Stride
				}
			}
		}
	}
	return uint16(b.First) + uint16(id)
}

type savedChunk struct {
	*world.Column
	status string
	lit    bool
}

// readRegions loads every chunk below dir that has blocks, with the light and height maps of the file.
func readRegions(tb testing.TB, v *version, d *world.Dimension, dir string) (out []savedChunk) {
	tb.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "r.*.mca"))
	if err != nil {
		tb.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			tb.Fatal(err)
		}
		for i := range 1024 {
			e := binary.BigEndian.Uint32(b[4*i:])
			if e == 0 {
				continue
			}
			record := b[e>>8<<12:]
			data := record[5 : 4+binary.BigEndian.Uint32(record)]
			if record[4]&0x80 != 0 {
				var rx, rz int
				if _, err := fmt.Sscanf(filepath.Base(f), "r.%d.%d.mca", &rx, &rz); err != nil {
					tb.Fatal(err)
				}
				if data, err = os.ReadFile(filepath.Join(dir, fmt.Sprintf("c.%d.%d.mcc", rx*32+i%32, rz*32+i/32))); err != nil {
					tb.Fatal(err)
				}
			}
			z, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				tb.Fatal(err)
			}
			raw, err := io.ReadAll(z)
			if err != nil {
				tb.Fatal(err)
			}
			_, root, err := nbt.Decode(raw)
			if err != nil {
				tb.Fatal(err)
			}
			out = append(out, readChunk(tb, v, d, root))
		}
	}
	return out
}

func readChunk(tb testing.TB, v *version, d *world.Dimension, root *nbt.Compound) savedChunk {
	x, _ := root.Int32("xPos")
	z, _ := root.Int32("zPos")
	c := savedChunk{Column: d.NewColumn(geom.ChunkPos{X: x, Z: z})}
	for _, k := range []string{"status", "Status"} {
		if s, ok := root.String(k); ok {
			c.status = s
		}
	}
	c.lit, _ = root.Bool("isLightOn")
	sections, _ := root.List("sections")
	var cells [world.Volume]uint16
	for _, item := range sections.Items {
		s := item.(*nbt.Compound)
		y, _ := s.Int32("Y")
		i := int(y-d.MinY>>4) + 1
		if blocks, ok := s.Compound("block_states"); ok && i > 0 && i <= int(d.Sections) {
			palette, _ := blocks.List("palette")
			states := make([]uint16, len(palette.Items))
			for k, e := range palette.Items {
				states[k] = v.state(tb, e)
			}
			words, _ := blocks.Get("data")
			unpack(&cells, states, words)
			must(tb, c.Fill(i, &cells))
		}
		for name, kind := range map[string]world.Light{"SkyLight": world.Sky, "BlockLight": world.Glow} {
			if l, ok := s.Get(name); ok {
				must(tb, c.SetLevels(kind, i, (*world.Levels)(l.([]byte))))
			}
		}
	}
	maps, _ := root.Compound("Heightmaps")
	for name, kind := range map[string]uint8{"WORLD_SURFACE": world.WorldSurface, "OCEAN_FLOOR": world.OceanFloor, "MOTION_BLOCKING": world.MotionBlocking, "MOTION_BLOCKING_NO_LEAVES": world.MotionBlockingNoLeaves} {
		if m, ok := maps.Get(name); ok {
			for i, w := range m.([]int64) {
				c.HeightMap(kind)[i] = uint64(w)
			}
		}
	}
	return c
}

func unpack(cells *[world.Volume]uint16, states []uint16, data any) {
	words, _ := data.([]int64)
	if len(words) == 0 {
		for i := range cells {
			cells[i] = states[0]
		}
		return
	}
	width := max(4, bits.Len(uint(len(states)-1)))
	per := 64 / width
	for i := range cells {
		cells[i] = states[uint64(words[i/per])>>(i%per*width)&(1<<width-1)]
	}
}

var references = []struct {
	version string
	world   string
	biomes  int
}{
	{"1.21.11", "world/region", 64},
	{"26.1.2", "world/dimensions/minecraft/overworld/region", 64},
	{"26.2", "world/dimensions/minecraft/overworld/region", 64},
	{"26.3", "world/dimensions/minecraft/overworld/region", 64},
	{"26.4.1", "world/dimensions/minecraft/overworld/region", 4096},
}

type savedLight struct {
	levels [2][]world.Levels
	known  [2][]bool // the file has data, the rest was completed by World.Add
}

func (c savedChunk) light(t *testing.T, w *world.World) (l savedLight) {
	for kind := world.Sky; kind <= world.Glow; kind++ {
		for i := range c.Sec {
			l.known[kind] = append(l.known[kind], c.Sec[i].LightKind(kind) != world.LightNone)
		}
	}
	c.LightValid = true
	must(t, w.Add(c.Column))
	for kind := world.Sky; kind <= world.Glow; kind++ {
		for i := range c.Sec {
			l.levels[kind] = append(l.levels[kind], *c.Levels(kind, i))
		}
	}
	return l
}

// silent is the lowest section of chunk 0,0 that the program behind the reference worlds filled without telling the light engine.
const silent = 19

// TestReferenceWorlds compares with light saved by vanilla. GOPHER_REFERENCE holds packs/<version>.gvp and world/<version>.
func TestReferenceWorlds(t *testing.T) {
	root := os.Getenv("GOPHER_REFERENCE")
	if root == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	for _, ref := range references {
		t.Run(ref.version, func(t *testing.T) {
			v := readVersion(t, filepath.Join(root, "packs", ref.version+".gvp"), ref.biomes)
			f := newFixture(t, v.data, -64, 24, true)
			dir := filepath.Join(root, "world", ref.version, "universe", ref.world)
			k := NewWorker(f.rules)
			stored := map[geom.ChunkPos]savedLight{}
			loaded := f.newWorld(t, -64, 24, true)
			for _, c := range readRegions(t, v, loaded.Dim, dir) {
				if c.status != "minecraft:full" || !c.lit {
					c.Release()
					continue
				}
				if c.Pos != (geom.ChunkPos{}) {
					heights := c.Heights
					if c.BuildHeights(); c.Heights != heights {
						t.Errorf("height maps of %v differ from vanilla", c.Pos)
					}
				}
				stored[c.Pos] = c.light(t, loaded)
			}
			if len(stored) == 0 {
				t.Fatal("no finished chunks")
			}
			// Vanilla lies between four results: with and without the unfinished chunks around, and with and without the silent blocks.
			var worlds []*world.World
			for variant := range 4 {
				w := f.newWorld(t, -64, 24, true)
				for _, c := range readRegions(t, v, w.Dim, dir) {
					if c.status != "minecraft:full" && (variant&1 == 0 || c.status != "minecraft:initialize_light") {
						c.Release()
						continue
					}
					if variant&2 != 0 && c.Pos == (geom.ChunkPos{}) {
						for i := silent; i <= 24; i++ {
							must(t, c.Fill(i, new([world.Volume]uint16)))
						}
					}
					k.Fill(c.Column)
					must(t, w.Add(c.Column))
				}
				settle(k, new(Islands), w)
				worlds = append(worlds, w)
			}
			for kind := world.Sky; kind <= world.Glow; kind++ {
				compareLight(t, kind, worlds, stored)
			}
		})
	}
}

func compareLight(t *testing.T, kind world.Light, worlds []*world.World, stored map[geom.ChunkPos]savedLight) {
	var exact, open, wrong [2]int
	for p, want := range stored {
		for i := range want.levels[kind] {
			if p == (geom.ChunkPos{}) && i >= silent {
				continue
			}
			completed := 0
			if !want.known[kind][i] {
				completed = 1
			}
			for n := range world.Volume {
				low, high := uint8(15), uint8(0)
				for _, w := range worlds {
					l := w.Column(p).Levels(kind, i).At(n)
					low, high = min(low, l), max(high, l)
				}
				switch got := want.levels[kind][i].At(n); {
				case got < low || got > high:
					if wrong[completed]++; wrong[completed] <= 10 {
						t.Errorf("light %d at %d,%d,%d is %d to %d, vanilla has %d", kind, p.X<<4+int32(n&15), i*16-80+n>>8, p.Z<<4+int32(n>>4&15), low, high, got)
					}
				case low == high:
					exact[completed]++
				default:
					open[completed]++
				}
			}
		}
	}
	for i, what := range []string{"stored", "completed"} {
		t.Logf("light %d in %d chunks, %s: %d levels equal, %d in an open range, %d wrong", kind, len(stored), what, exact[i], open[i], wrong[i])
	}
}

func BenchmarkFillVanillaTerrain(b *testing.B) {
	root := os.Getenv("GOPHER_REFERENCE")
	if root == "" {
		b.Skip("GOPHER_REFERENCE is not set")
	}
	ref := references[len(references)-1]
	v := readVersion(b, filepath.Join(root, "packs", ref.version+".gvp"), ref.biomes)
	f := newFixture(b, v.data, -64, 24, true)
	var chunks []savedChunk
	for _, c := range readRegions(b, v, f.world.Dim, filepath.Join(root, "world", ref.version, "universe", ref.world)) {
		if c.status == "minecraft:full" {
			chunks = append(chunks, c)
		}
	}
	if len(chunks) == 0 {
		b.Fatal("no finished chunks")
	}
	k := NewWorker(f.rules)
	b.ReportAllocs()
	for n := 0; b.Loop(); n++ {
		k.Fill(chunks[n%len(chunks)].Column)
		f.slots.Reclaim()
	}
}
