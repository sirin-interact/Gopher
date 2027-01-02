package anvil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"math/bits"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var background = context.Background()

// versions holds one data version for each of the four forms of chunks.
var versions = []int32{4671, 4903, 5023, 5141}

type fixture struct {
	*Store
	dim  *world.Dimension
	disk *logDisk
}

func newFixture(tb testing.TB, version int32, change func(*Options)) *fixture {
	tb.Helper()
	d := newLogDisk()
	return fixtureOn(tb, d, version, change)
}

func fixtureOn(tb testing.TB, d disk, version int32, change func(*Options)) *fixture {
	tb.Helper()
	data := testData(version)
	o := Options{Data: data, Folder: func(k key.Key) string { return string(k) }}
	if change != nil {
		change(&o)
	}
	s, err := newStore(o, d)
	must(tb, err)
	memory, _ := d.(*logDisk)
	return &fixture{Store: s, dim: boundDimension(tb, data), disk: memory}
}

func snbt(tb testing.TB, text string) *nbt.Compound {
	tb.Helper()
	v, err := nbt.Parse(text)
	must(tb, err)
	return v.(*nbt.Compound)
}

func (f *fixture) save(tb testing.TB, c *world.Column, entities ...*nbt.Compound) {
	tb.Helper()
	must(tb, f.Save(background, []*world.Image{f.Freeze(c, entities)}))
}

// tree reads what is on disk.
func (f *fixture) tree(tb testing.TB, folder string, p geom.ChunkPos) *nbt.Compound {
	tb.Helper()
	raw, err := f.read(f.region(f.dim.Key, folder, p), p, new(buffers))
	must(tb, err)
	if raw == nil {
		return nil
	}
	_, c, err := nbt.Decode(raw)
	must(tb, err)
	return c
}

func (f *fixture) write(tb testing.TB, folder string, p geom.ChunkPos, content *nbt.Compound) {
	tb.Helper()
	f.writeRaw(tb, folder, p, Deflate, Deflate.compress(make([]byte, recordHead), nbt.Encode(nil, "", content)))
}

func (f *fixture) writeRaw(tb testing.TB, folder string, p geom.ChunkPos, c Compression, data []byte) {
	tb.Helper()
	r, done, err := f.files.use(f.region(f.dim.Key, folder, p), true)
	must(tb, err)
	defer done()
	must(tb, r.put([]record{{indexOf(p), byte(c), data}}))
}

func (f *fixture) load(tb testing.TB, p geom.ChunkPos) (*world.Column, []*nbt.Compound) {
	tb.Helper()
	c, entities, err := f.Load(background, f.dim, p)
	must(tb, err)
	if c == nil {
		tb.Fatalf("chunk %v does not exist", p)
	}
	return c, entities
}

type sign struct{ line string }

func (s sign) Save(into *nbt.Compound) { into.Put("line", s.line) }

func sampleColumn(tb testing.TB, f *fixture, p geom.ChunkPos) *world.Column {
	tb.Helper()
	c := f.dim.NewColumn(p)
	rng := rand.New(rand.NewPCG(uint64(p.X), uint64(p.Z)))
	states := len(f.dialect.data.States)
	for i, n := range []int{1, 2, 16, 17, 33, 129, 256, 257, states} {
		cells := new([world.Volume]uint16)
		biomes := make([]uint16, f.dialect.data.BiomeSize)
		for k := range cells {
			cells[k] = uint16(rng.IntN(min(n, states)))
			if k < n {
				cells[k] = uint16(k)
			}
		}
		for k := range biomes {
			biomes[k] = uint16(rng.IntN(min(n, 42)))
		}
		must(tb, c.Fill(i+1, cells))
		must(tb, c.FillBiomes(i+1, biomes))
	}
	c.BuildHeights()
	levels := world.Uniform(true)
	mixed := *levels
	mixed.Set(77, 3)
	must(tb, c.SetLevels(world.Sky, 0, levels))
	must(tb, c.SetLevels(world.Sky, 5, &mixed))
	must(tb, c.SetLevels(world.Glow, 5, world.Uniform(false)))
	c.LightValid = true
	c.Inhabited = 12345
	corner := geom.BlockPos{X: p.X << 4, Y: -60, Z: p.Z << 4}
	c.PutEntity(&world.BlockEntity{Type: 0, Pos: corner, Extra: snbt(tb, `{Items:[{Slot:3b,id:"minecraft:stone"}],PublicBukkitValues:{"a:b":1L}}`)})
	corner.X++
	c.PutEntity(&world.BlockEntity{Type: 1, Pos: corner, Data: sign{"new"}, Extra: snbt(tb, `{line:"old",other:["",{x:1}]}`)})
	corner.X++
	c.PutEntity(&world.BlockEntity{Type: registry.None, Pos: corner, Extra: snbt(tb, `{id:"mod:thing"}`)})
	c.BlockTicks = []world.ScheduledTick{{Pos: corner, Target: 1, At: 5, Priority: -1}, {Pos: corner, Target: 2, At: 5, Seq: 1}}
	c.FluidTicks = []world.ScheduledTick{{Pos: corner, Target: 1, At: -2}}
	c.Extra = snbt(tb, `{structures:{References:{},starts:{}},ChunkBukkitValues:{"plugin:owner":"me"},LastUpdate:99L}`)
	return c
}

func TestChunksComeBackInEveryForm(t *testing.T) {
	for _, version := range versions {
		for _, how := range []Compression{Deflate, None, LZ4} {
			t.Run(fmt.Sprintf("%d/%d", version, how), func(t *testing.T) {
				f := newFixture(t, version, func(o *Options) { o.Compression = how })
				p := geom.ChunkPos{X: -33, Z: 64}
				want := sampleColumn(t, f, p)
				entity := snbt(t, `{id:"minecraft:pig",Pos:[1.0d,2.0d,3.0d],BukkitValues:{"a:b":[1,2]}}`)
				im := f.Freeze(want, []*nbt.Compound{entity})
				for _, from := range []string{"memory", "disk"} {
					got, entities := f.load(t, p)
					compareColumns(t, from, want, got)
					if len(entities) != 1 || !nbt.Equal(entities[0], entity) {
						t.Errorf("%s: entities are %v", from, entities)
					}
					got.Release()
					must(t, f.Save(background, []*world.Image{im}))
				}
				must(t, f.Close())
			})
		}
	}
}

// TestChunksAreEncodedAsInTheFiles for those who have no store.
func TestChunksAreEncodedAsInTheFiles(t *testing.T) {
	for _, version := range versions {
		f := newFixture(t, version, nil)
		c := sampleColumn(t, f, geom.ChunkPos{X: 3, Z: -2})
		raw, err := Encode(f.dialect.data, c)
		must(t, err)
		_, got, err := nbt.Decode(raw)
		must(t, err)
		f.save(t, c)
		if want := f.tree(t, regionDir, c.Pos); !nbt.Equal(got, want) {
			t.Errorf("%d: %.300s instead of %.300s", version, nbt.Format(got), nbt.Format(want))
		}
		must(t, f.Close())
	}
}

func compareColumns(t *testing.T, from string, want, got *world.Column) {
	t.Helper()
	if got.Status != world.Full || got.LightValid != want.LightValid || got.Inhabited != want.Inhabited || got.Heights != want.Heights || got.Dirty {
		t.Errorf("%s: status %v, light %v, inhabited %d, dirty %v", from, got.Status, got.LightValid, got.Inhabited, got.Dirty)
	}
	for i := range want.Sec {
		var a, b [world.Volume]uint16
		want.Blocks(i).Unpack(a[:])
		got.Blocks(i).Unpack(b[:])
		if a != b || want.Sec[i].NonAir != got.Sec[i].NonAir {
			t.Errorf("%s: blocks of section %d differ", from, i)
		}
		if i > 0 && i < 10 {
			n := 64
			if want.Biomes(i).Bits != 16 || len(want.Biomes(i).Words) != 16 {
				n = world.Volume
			}
			want.Biomes(i).Unpack(a[:n])
			got.Biomes(i).Unpack(b[:n])
			if a != b {
				t.Errorf("%s: biomes of section %d differ", from, i)
			}
		}
		for l := world.Sky; l <= world.Glow; l++ {
			if want.Sec[i].LightKind(l) != got.Sec[i].LightKind(l) || *want.Levels(l, i) != *got.Levels(l, i) {
				t.Errorf("%s: light %d of section %d differs", from, l, i)
			}
		}
	}
	if len(got.Entities) != len(want.Entities) {
		t.Errorf("%s: %d block entities", from, len(got.Entities))
	}
	for k, e := range want.Entities {
		g := got.Entities[k]
		if g == nil || g.Type != e.Type || g.Pos != e.Pos {
			t.Fatalf("%s: block entity %v became %v", from, e, g)
		}
		extra := e.Extra.Clone()
		if s, ok := e.Data.(sign); ok {
			s.Save(extra)
		}
		if !nbt.Equal(extra, g.Extra) {
			t.Errorf("%s: block entity has %s, want %s", from, nbt.Format(g.Extra), nbt.Format(extra))
		}
	}
	if fmt.Sprint(got.BlockTicks, got.FluidTicks) != fmt.Sprint(want.BlockTicks, want.FluidTicks) {
		t.Errorf("%s: ticks are %v %v", from, got.BlockTicks, got.FluidTicks)
	}
	if !nbt.Equal(want.Extra, got.Extra) {
		t.Errorf("%s: other data is %s", from, nbt.Format(got.Extra))
	}
}

func TestScheduledOrderSurvivesSave(t *testing.T) {
	for _, v := range versions {
		f := newFixture(t, v, nil)
		w := world.New(f.dim)
		c := f.dim.NewColumn(geom.ChunkPos{})
		w.Time = 1000
		must(t, w.Add(c))
		for i := range int32(96) {
			p := geom.BlockPos{X: i & 15, Y: i / 16}
			w.BlockTicks.Schedule(p, 1, (i*7)%5, int8(i%3-1))
			w.FluidTicks.Schedule(p, 1, (i*3)%7, int8(i%3-1))
		}
		f.save(t, c)
		readOrder := func(q *world.TickQueue) (order []world.ScheduledTick) {
			q.Run(100, func(*world.Column) bool { return true }, func(s world.ScheduledTick) {
				s.Seq = 0 // rebuilt on load from the order in the file
				order = append(order, s)
			})
			return order
		}
		w.Time += 10
		blocks, fluids := readOrder(&w.BlockTicks), readOrder(&w.FluidTicks)
		w.Remove(c.Pos)
		loaded, _ := f.load(t, c.Pos)
		w.Time -= 10
		must(t, w.Add(loaded))
		w.Time += 10
		if len(blocks) != 96 || len(fluids) != 96 || !slices.Equal(blocks, readOrder(&w.BlockTicks)) || !slices.Equal(fluids, readOrder(&w.FluidTicks)) {
			t.Fatalf("version %d changed tick order", v)
		}
		w.Remove(loaded.Pos)
	}
}

func TestPalettesHaveTheExactWidth(t *testing.T) {
	for _, version := range versions {
		f := newFixture(t, version, nil)
		c := sampleColumn(t, f, geom.ChunkPos{})
		f.save(t, c)
		sections, _ := f.tree(t, regionDir, geom.ChunkPos{}).List("sections")
		if len(sections.Items) != 25 { // one with light alone
			t.Errorf("%d sections", len(sections.Items))
		}
		for _, s := range sections.Items {
			for name, least := range map[string]int{"block_states": 4, "biomes": 1} {
				container, ok := s.(*nbt.Compound).Compound(name)
				if !ok {
					continue
				}
				palette, _ := container.List("palette")
				data, _ := container.Get("data")
				words, _ := data.([]int64)
				cells := world.Volume
				if name == "biomes" {
					cells = f.dialect.data.BiomeSize
				}
				want := 0
				if n := palette.Len(); n > 1 {
					per := 64 / max(least, bits.Len(uint(n-1)))
					want = (cells + per - 1) / per
				}
				if len(words) != want {
					t.Errorf("version %d: %s with %d entries has %d words, want %d", version, name, palette.Len(), len(words), want)
				}
			}
		}
	}
}

// TestPackerAgainstSlow has sections in every form that they have in memory: long stretches and blocks thrown by dice, palettes with entries that no block has any more and in another order than on the
// disk. What it writes is compared with a plain walk over all cells.
func TestPackerAgainstSlow(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 3))
	p := packers.Get().(*packer)
	defer packers.Put(p)
	for round := range 3000 {
		bits := []int{2, 4, 8, 16}[round%4]
		n := []int{world.Volume, 64}[rng.IntN(2)]
		kinds := 1 + rng.IntN(min(1<<bits, []int{3, 16, 40, 256, 5000}[rng.IntN(5)]))
		stored := world.Packed{Bits: uint8(bits), Words: make([]uint64, n*bits/64)}
		if bits < 16 {
			for _, v := range rng.Perm(1 << 15)[:kinds] {
				stored.Palette = append(stored.Palette, uint16(v))
			}
		}
		used := 1 + rng.IntN(kinds)
		long := []int{1, 5, 100, 2000}[rng.IntN(4)]
		for i, v, left := 0, 0, 0; i < n; i++ {
			if left == 0 {
				v, left = rng.IntN(used), 1+rng.IntN(long)
			}
			left--
			stored.Words[i*bits/64] |= uint64(v) << (i * bits % 64)
		}
		cells := make([]uint16, n)
		stored.Unpack(cells)
		var palette []uint16
		for _, v := range cells {
			if !slices.Contains(palette, v) {
				palette = append(palette, v)
			}
		}
		atLeast := 1 + rng.IntN(4)
		want := []byte{}
		if width := bitsFor(len(palette), atLeast); width > 0 {
			words := make([]int64, wordsFor(n, width))
			for i, v := range cells {
				words[i/(64/width)] |= int64(slices.Index(palette, v)) << (i % (64 / width) * width)
			}
			want = appendEntry(want, "data", words)
		}
		p.open(stored)
		got := p.appendData([]byte{}, n, atLeast)
		for i, v := range palette {
			if i >= len(p.palette) || p.value(i) != v {
				t.Fatalf("round %d: another palette than %v", round, palette)
			}
		}
		if len(p.palette) != len(palette) || !bytes.Equal(got, want) {
			t.Fatalf("round %d: %d kinds in %d bits are written in another way", round, len(palette), bits)
		}
		p.close()
		if slices.ContainsFunc(p.index[:], func(v uint16) bool { return v != 0 }) {
			t.Fatalf("round %d: the packer remembers something", round)
		}
	}
}

// TestUnpackerAgainstSlow reads the cells of sections with palettes of every size, in long stretches and thrown by dice, and some that refer to an entry that is not there.
func TestUnpackerAgainstSlow(t *testing.T) {
	rng := rand.New(rand.NewPCG(12, 3))
	u := new(unpacker)
	for round := range 3000 {
		n := []int{world.Volume, 64}[rng.IntN(2)]
		u.palette = u.palette[:0]
		for range 1 + rng.IntN([]int{1, 2, 16, 40, 300, 4096}[rng.IntN(6)]) {
			u.palette = append(u.palette, uint16(rng.Uint32()))
		}
		atLeast := 1 + rng.IntN(4)
		width := bitsFor(len(u.palette), atLeast)
		want, words := make([]uint16, n), make([]int64, wordsFor(n, width))
		long, broken := []int{1, 5, 100, 2000}[rng.IntN(4)], false
		for i, v, left := 0, 0, 0; i < n; i++ {
			if left == 0 {
				v, left = rng.IntN(len(u.palette)), 1+rng.IntN(long)
				if width > 0 && 1<<width > len(u.palette) && rng.IntN(20000) == 0 {
					v, broken = len(u.palette), true
				}
			}
			left--
			if v < len(u.palette) {
				want[i] = u.palette[v]
			}
			if width > 0 {
				words[i/(64/width)] |= int64(v) << (i % (64 / width) * width)
			}
		}
		for i := range u.cells {
			u.cells[i] = 0xABCD // of the section before
		}
		err := u.unpack(nbt.Raw{Kind: nbt.LongArray, Data: nbt.AppendValue(nil, words)}, atLeast, n)
		if (err != nil) != broken || err == nil && !slices.Equal(u.cells[:n], want) {
			t.Fatalf("round %d: %d cells of %d kinds come back as others, or the error %v", round, n, len(u.palette), err)
		}
		if n < world.Volume && u.cells[n] != 0xABCD {
			t.Fatalf("round %d: more than %d cells were written", round, n)
		}
	}
}

func TestStatesAreSpelledLikeVanilla(t *testing.T) {
	log := registry.State(1) // axis x, the default is y
	for _, c := range []struct {
		version int32
		cells   []registry.State
		want    string
	}{
		{4903, []registry.State{0}, `[{Name:"minecraft:air"}]`},
		{4903, []registry.State{0, log + 1}, `[{Name:"minecraft:air"},{Name:"minecraft:oak_log",Properties:{axis:"y"}}]`},
		{5023, []registry.State{0, log + 1}, `["minecraft:air","minecraft:oak_log"]`},
		{5023, []registry.State{0, log + 1, log}, `[{"":"minecraft:air"},{"":"minecraft:oak_log"},{id:"minecraft:oak_log",properties:{axis:"x"}}]`},
	} {
		f := newFixture(t, c.version, nil)
		col := f.dim.NewColumn(geom.ChunkPos{})
		for i, s := range c.cells {
			col.Set(int32(i), -64, 0, s)
		}
		f.save(t, col)
		sections, _ := f.tree(t, regionDir, geom.ChunkPos{}).List("sections")
		blocks, _ := sections.Items[0].(*nbt.Compound).Compound("block_states")
		palette, _ := blocks.Get("palette")
		if want, _ := nbt.Parse(c.want); !nbt.Equal(palette, want) {
			t.Errorf("version %d: palette is %s, want %s", c.version, nbt.Format(palette), c.want)
		}
	}
}

func TestStatesOfOtherToolsAreRead(t *testing.T) {
	f := newFixture(t, 5141, nil)
	log := registry.State(1)
	for text, want := range map[string]registry.State{
		`{id:"minecraft:oak_log",properties:{axis:"z"}}`:                  log + 2,
		`{properties:{axis:"x"},id:"oak_log"}`:                            log,
		`{id:"minecraft:oak_log",properties:{axis:"w",colour:"red"}}`:     log + 1,
		`{id:"minecraft:repeater",properties:{delay:"2"},unknown:{a:1b}}`: 4 + 2,
	} {
		var r nbt.Reader
		r.Reset(nbt.AppendValue(nil, snbt(t, text)))
		if got, foreign, err := f.dialect.readState(&r, nbt.CompoundKind); got != want || foreign || err != nil {
			t.Errorf("%s is %d, want %d, %v", text, got, want, err)
		}
	}
}

// edited returns a saved chunk after a change to its NBT.
func edited(tb testing.TB, f *fixture, change func(root, section *nbt.Compound)) *nbt.Compound {
	tb.Helper()
	p := geom.ChunkPos{}
	f.save(tb, sampleColumn(tb, f, p))
	root := f.tree(tb, regionDir, p)
	sections, _ := root.List("sections")
	change(root, sections.Items[1].(*nbt.Compound))
	f.write(tb, regionDir, p, root)
	return root
}

func TestUnknownDataIsWrittenBack(t *testing.T) {
	f := newFixture(t, 5141, nil)
	want := edited(t, f, func(root, section *nbt.Compound) {
		root.Put("mixed", snbt(t, `{l:["a",{b:1},{"":2}]}`))
		section.Put("mod:data", int32(7))
		sections, _ := root.List("sections")
		sections.Append(snbt(t, `{Y:60b,block_states:{palette:["mod:unknown"]}}`))
		entities, _ := root.List("block_entities")
		entities.Items = append([]any{snbt(t, `{id:"minecraft:chest",x:500,y:0,z:0}`)}, entities.Items...)
		heights, _ := root.Compound("Heightmaps")
		heights.Put("OTHER", []int64{1, 2})
		ticks, _ := root.List("block_ticks")
		ticks.Items = append([]any{snbt(t, `{i:"mod:unknown",x:0,y:0,z:0,t:4,p:0}`)}, ticks.Items...)
	})
	c, _ := f.load(t, geom.ChunkPos{})
	c.Set(1, 100, 1, 1)
	c.Set(1, 100, 1, 0)
	f.save(t, c)
	compareTrees(t, "chunk", want, f.tree(t, regionDir, geom.ChunkPos{}))
}

type emptied struct{}

func (emptied) Save(into *nbt.Compound) { into.Put("lid", int8(1)).Delete("item") }

func TestBlockEntitiesForgetWhatIsGone(t *testing.T) {
	f := newFixture(t, 5141, nil)
	at := geom.BlockPos{X: 1, Y: 100, Z: 1}
	c := f.dim.NewColumn(at.Chunk())
	c.Status = world.Full
	pot := &world.BlockEntity{Type: registry.None, Pos: at, Extra: nbt.NewCompound().Put("item", "diamond").Put("lid", int8(0)).Put("name", "pot"), Data: emptied{}}
	c.PutEntity(pot)
	f.save(t, c)
	list, _ := f.tree(t, regionDir, at.Chunk()).List("block_entities")
	saved, _ := list.Items[0].(*nbt.Compound)
	compareTrees(t, "pot", snbt(t, `{x:1,y:100,z:1,lid:1b,name:"pot"}`), saved)
	if lid, _ := pot.Extra.Int32("lid"); lid != 0 || !pot.Extra.Has("item") {
		t.Error("saving changed the block entity")
	}
}

func TestLightOfPaper(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(root *nbt.Compound)
		valid  bool
	}{
		{"vanilla", func(root *nbt.Compound) {}, true},
		{"none", func(root *nbt.Compound) { root.Delete("isLightOn") }, false},
		{"paper", func(root *nbt.Compound) { root.PutBool("isLightOn", false).Put(keyPaperLight, int32(11)) }, true},
		{"old paper", func(root *nbt.Compound) { root.PutBool("isLightOn", false).Put(keyPaperLight, int32(10)) }, false},
		{"unfinished paper", func(root *nbt.Compound) { root.Put(keyPaperLight, int32(11)).Delete("isLightOn") }, false},
	} {
		f := newFixture(t, 5141, nil)
		edited(t, f, func(root, section *nbt.Compound) {
			c.change(root)
			section.Put("starlight.skylight_state", int32(paperHidden))
		})
		col, _ := f.load(t, geom.ChunkPos{})
		if col.LightValid != c.valid {
			t.Errorf("%s: light is valid: %v", c.name, col.LightValid)
		}
		f.save(t, col)
		root := f.tree(t, regionDir, geom.ChunkPos{})
		if on, ok := root.Bool("isLightOn"); on != c.valid || ok != c.valid {
			t.Errorf("%s: isLightOn is %v, %v", c.name, on, ok)
		}
		if text := nbt.Format(root); strings.Contains(text, "starlight") {
			t.Errorf("%s: a mark of Paper is still there", c.name)
		}
	}
}

func TestChunksThatStayOnDisk(t *testing.T) {
	broken := func(name string, v any) func(root, section *nbt.Compound) {
		return func(root, _ *nbt.Compound) { root.Put(name, v) }
	}
	for name, change := range map[string]func(root, section *nbt.Compound){
		"unfinished":  broken("status", "noise"),
		"newer":       broken("DataVersion", int32(9000)),
		"older":       broken("DataVersion", int32(4000)),
		"elsewhere":   broken("xPos", int32(3)),
		"no sections": broken("sections", int32(3)),
		"no status":   func(root, _ *nbt.Compound) { root.Delete("status") },
		"no palette":  func(_, s *nbt.Compound) { s.Put("biomes", snbt(t, `{palette:[]}`)) },
		"wrong width": func(_, s *nbt.Compound) {
			s.Put("block_states", snbt(t, `{palette:["air","repeater"],data:[L;0L,0L]}`))
		},
		"outside of the palette": func(_, s *nbt.Compound) {
			data := make([]int64, 256)
			data[255] = -1
			s.Put("block_states", snbt(t, `{palette:["air","repeater"]}`).Put("data", data))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 5141, nil)
			want := edited(t, f, change)
			c, entities := f.load(t, geom.ChunkPos{})
			status, _ := c.Extra.String("status")
			if c.Status != world.Partial || entities != nil || (status == "minecraft:noise") != (name == "unfinished") {
				t.Fatalf("status is %v, %q", c.Status, status)
			}
			f.save(t, c)
			if !nbt.Equal(want, f.tree(t, regionDir, geom.ChunkPos{})) {
				t.Error("the chunk was written")
			}
			must(t, f.Close())
		})
	}
	f := newFixture(t, 5141, nil)
	f.writeRaw(t, regionDir, geom.ChunkPos{}, 77, make([]byte, 100))
	if c, _ := f.load(t, geom.ChunkPos{}); c.Status != world.Partial {
		t.Error("a chunk of an unknown compression was read")
	}
	if c, _, err := f.Load(background, f.dim, geom.ChunkPos{X: 1}); c != nil || err != nil {
		t.Errorf("a chunk that does not exist is %v, %v", c, err)
	}
}

// Owners remove datapacks and plugins that brought biomes, and some start without them for a while.
func TestBiomesOfMissingDatapacks(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		f := newFixture(t, version, nil)
		biomes := snbt(t, `{palette:["mod:swamp","minecraft:desert"]}`)
		data := make([]int64, wordsFor(f.dialect.data.BiomeSize, 1))
		data[0] = 6
		biomes.Put("data", data)
		want := edited(t, f, func(_, s *nbt.Compound) { s.Put("biomes", biomes) })
		c, _ := f.load(t, geom.ChunkPos{})
		if c.Status != world.Full {
			t.Fatalf("%d: status is %v", version, c.Status)
		}
		f.save(t, c)
		compareTrees(t, "chunk", want, f.tree(t, regionDir, geom.ChunkPos{}))

		c, _ = f.load(t, geom.ChunkPos{})
		const section = 1
		cells := make([]uint16, f.dialect.data.BiomeSize)
		c.Biomes(section).Unpack(cells)
		id := func(name key.Key) uint16 { return uint16(f.dialect.data.Reg["minecraft:worldgen/biome"].ID(name)) }
		if cells[0] != id("minecraft:plains") || cells[1] != id("minecraft:desert") {
			t.Errorf("%d: biomes are %v", version, cells[:4])
		}
		cells[0] = id("minecraft:desert")
		must(t, c.FillBiomes(section, cells))
		f.save(t, c)
		if text := nbt.Format(f.tree(t, regionDir, geom.ChunkPos{})); strings.Contains(text, "mod:swamp") || strings.Count(text, "biomes") != strings.Count(text, "block_states") {
			t.Errorf("%d: a changed section is saved with the old biomes", version)
		}
		must(t, f.Close())
	}
}

// Worlds from servers with mods have blocks that nobody knows here.
func TestBlocksOfMods(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		f := newFixture(t, version, nil)
		palette := `{palette:["minecraft:air","mod:ore"]}`
		if version == 4671 {
			palette = `{palette:[{Name:"minecraft:air"},{Name:"mod:ore",Properties:{lit:"true"}}]}`
		}
		data := make([]int64, 256)
		data[3] = 0x10
		blocks := snbt(t, palette).Put("data", data)
		want := edited(t, f, func(_, s *nbt.Compound) { s.Put("block_states", blocks) })
		c, _ := f.load(t, geom.ChunkPos{})
		if c.Status != world.Full {
			t.Fatalf("%d: status is %v", version, c.Status)
		}
		f.save(t, c)
		compareTrees(t, "chunk", want, f.tree(t, regionDir, geom.ChunkPos{}))

		c, _ = f.load(t, geom.ChunkPos{})
		y := c.Dim.MinY + 5
		c.Set(1, y, 1, 1)
		f.save(t, c)
		if text := nbt.Format(f.tree(t, regionDir, geom.ChunkPos{})); strings.Contains(text, "mod:ore") {
			t.Errorf("%d: a changed section is saved as it was", version)
		}
		if c, _ = f.load(t, geom.ChunkPos{}); c.Get(1, y, 1) != 1 {
			t.Errorf("%d: the new block is lost", version)
		}
		must(t, f.Close())
	}
}

// TestSectionWithBlocksAtTheBorder is about a world that had more height once. Light belongs to that section, blocks do not.
func TestSectionWithBlocksAtTheBorder(t *testing.T) {
	f := newFixture(t, 5141, nil)
	want := edited(t, f, func(root, _ *nbt.Compound) {
		sections, _ := root.List("sections")
		for _, s := range sections.Items {
			if y, _ := s.(*nbt.Compound).Int32("Y"); y == -5 {
				s.(*nbt.Compound).Put("block_states", snbt(t, `{palette:["minecraft:oak_log"]}`))
			}
		}
	})
	c, _ := f.load(t, geom.ChunkPos{})
	if c.Sec[0].LightKind(world.Sky) != world.LightFull {
		t.Error("the light is gone")
	}
	f.save(t, c)
	compareTrees(t, "chunk", want, f.tree(t, regionDir, geom.ChunkPos{}))
}

// TestMalformedTextIsDamage has text in plain UTF-8, as some tools write it. Vanilla refuses such chunks.
func TestMalformedTextIsDamage(t *testing.T) {
	bad := snbt(t, `{id:"minecraft:sign",x:3,y:3,z:3,text:"REPLACE!"}`)
	first := func(list string) func(root *nbt.Compound) {
		return func(root *nbt.Compound) {
			l, _ := root.List(list)
			l.Items = append([]any{bad}, l.Items...)
		}
	}
	for name, c := range map[string]struct {
		folder string
		change func(root *nbt.Compound)
	}{
		"block entity": {regionDir, first("block_entities")},
		"tick":         {regionDir, first("block_ticks")},
		"other data":   {regionDir, func(root *nbt.Compound) { root.Put("mod", bad) }},
		"old entity":   {regionDir, func(root *nbt.Compound) { root.Put("entities", nbt.NewList(nbt.CompoundKind, bad)) }},
		"height map": {regionDir, func(root *nbt.Compound) {
			heights, _ := root.Compound("Heightmaps")
			heights.Put("OTHER", bad)
		}},
		"section outside": {regionDir, func(root *nbt.Compound) {
			sections, _ := root.List("sections")
			sections.Append(nbt.NewCompound().Put("Y", int8(60)).Put("block_states", bad))
		}},
		"entity": {entityDir, first("Entities")},
	} {
		f := newFixture(t, 5141, nil)
		p := geom.ChunkPos{}
		f.save(t, sampleColumn(t, f, p), snbt(t, `{id:"minecraft:pig"}`))
		root := f.tree(t, c.folder, p)
		c.change(root)
		raw := bytes.ReplaceAll(nbt.Encode(nil, "", root), []byte("REPLACE!"), []byte("\U0001F600\U0001F600"))
		f.writeRaw(t, c.folder, p, Deflate, Deflate.compress(make([]byte, recordHead), raw))
		col, entities := f.load(t, p)
		if c.folder == entityDir {
			if col.Status != world.Full || entities != nil || len(f.copied) != 1 {
				t.Errorf("%s: status %v, %d entities, copies %v", name, col.Status, len(entities), f.copied)
			}
		} else if col.Status != world.Partial {
			t.Errorf("%s: the chunk is used, and what follows the text is lost", name)
		}
	}
}

// Names of blocks and biomes that nobody knows go back into the file, unless they would keep the game from reading it.
func TestNamesThatAreNoTextAreNotKept(t *testing.T) {
	for _, what := range []string{"block_states", "biomes"} {
		f := newFixture(t, 5141, nil)
		root := edited(t, f, func(root, section *nbt.Compound) { section.Put(what, snbt(t, `{palette:["REPLACE!"]}`)) })
		raw := bytes.ReplaceAll(nbt.Encode(nil, "", root), []byte("REPLACE!"), []byte("\U0001F600\U0001F600"))
		f.writeRaw(t, regionDir, geom.ChunkPos{}, Deflate, Deflate.compress(make([]byte, recordHead), raw))
		c, _ := f.load(t, geom.ChunkPos{})
		if c.Status != world.Full {
			t.Fatalf("%s: status %v", what, c.Status)
		}
		f.save(t, c)
		if again, _ := f.load(t, geom.ChunkPos{}); again.Status != world.Full || f.tree(t, regionDir, geom.ChunkPos{}) == nil {
			t.Errorf("%s: status %v after it was saved", what, again.Status)
		}
	}
}

func TestDamagedEntitiesAreCopied(t *testing.T) {
	f := newFixture(t, 5141, nil)
	p := geom.ChunkPos{X: 2, Z: 3}
	f.save(t, sampleColumn(t, f, p))
	f.writeRaw(t, entityDir, p, Deflate, append(make([]byte, recordHead), "garbage"...))
	name := filepath.Join(string(f.dim.Key), entityDir, "r.0.0.mca")
	want := bytes.Clone(f.disk.files[name])
	for range 2 {
		c, entities := f.load(t, p)
		if c.Status != world.Full || len(entities) != 0 {
			t.Fatalf("status %v, %d entities", c.Status, len(entities))
		}
		f.save(t, c)
	}
	copies := 0
	for other, content := range f.disk.files {
		if strings.HasPrefix(other, name+"_corrupted_") && bytes.Equal(content, want) {
			copies++
		}
	}
	if copies != 1 {
		t.Errorf("%d copies of the file", copies)
	}
}

func TestDamagedEntitiesInTheirOwnFileAreCopied(t *testing.T) {
	f := newFixture(t, 5141, nil)
	p := geom.ChunkPos{X: 2, Z: 3}
	f.save(t, sampleColumn(t, f, p))
	want := bytes.Repeat([]byte("garbage!"), mostParts*sector/8)
	f.writeRaw(t, entityDir, p, Deflate, append(make([]byte, recordHead), want...))
	c, _ := f.load(t, p)
	f.save(t, c)
	for name, content := range f.disk.files {
		if strings.HasPrefix(name, filepath.Join(string(f.dim.Key), entityDir, "c.2.3.mcc_corrupted_")) && bytes.Equal(content, want) {
			return
		}
	}
	t.Error("the damaged entities are gone")
}

func TestDamagedEntitiesLoadedAtOnce(t *testing.T) {
	dir := t.TempDir()
	f := fixtureOn(t, osDisk{}, 5141, func(o *Options) { o.Folder = func(key.Key) string { return dir } })
	const chunks = 16
	for x := range int32(chunks) {
		f.save(t, f.dim.NewColumn(geom.ChunkPos{X: x}))
		f.writeRaw(t, entityDir, geom.ChunkPos{X: x}, Deflate, bytes.Repeat([]byte("garbage"), 5000))
	}
	var wg sync.WaitGroup
	for x := range int32(chunks) {
		wg.Go(func() {
			if c, _, err := f.Load(background, f.dim, geom.ChunkPos{X: x}); err != nil || c.Status != world.Full {
				t.Errorf("chunk %d: %v", x, err)
			}
		})
	}
	wg.Wait()
	must(t, f.Close())
	if copies, _ := filepath.Glob(filepath.Join(dir, entityDir, "*_corrupted_*")); len(copies) != 1 {
		t.Errorf("copies are %v", copies)
	}
}

func TestEntitiesAreRemoved(t *testing.T) {
	f := newFixture(t, 5141, nil)
	c := sampleColumn(t, f, geom.ChunkPos{})
	f.save(t, c)
	if _, ok := f.disk.files[filepath.Join(string(f.dim.Key), entityDir, "r.0.0.mca")]; ok {
		t.Error("a chunk without entities got a file for them")
	}
	f.save(t, c, snbt(t, `{id:"minecraft:pig"}`))
	if f.tree(t, entityDir, c.Pos) == nil {
		t.Error("the entity was not saved")
	}
	f.save(t, c)
	if f.tree(t, entityDir, c.Pos) != nil {
		t.Error("the entity is still there")
	}
}

func TestLegacyEntitiesInChunks(t *testing.T) {
	f := newFixture(t, 5141, nil)
	edited(t, f, func(root, _ *nbt.Compound) {
		root.Put("entities", nbt.NewList(nbt.CompoundKind, snbt(t, `{id:"minecraft:pig"}`)))
	})
	c, entities := f.load(t, geom.ChunkPos{})
	if len(entities) != 1 || c.Extra.Has("entities") {
		t.Errorf("%d entities, other data %s", len(entities), nbt.Format(c.Extra))
	}
}

func TestPointsOfInterestAreMarked(t *testing.T) {
	f := newFixture(t, 5141, nil)
	p, other := geom.ChunkPos{X: 5}, geom.ChunkPos{X: 6}
	poi := snbt(t, `{DataVersion:5141,Sections:{"12":{Valid:1b,Records:[{pos:[I;1,2,3],type:"minecraft:home",free_tickets:0}]}}}`)
	f.write(t, poiDir, p, poi)
	f.write(t, poiDir, other, poi)
	f.save(t, sampleColumn(t, f, p))
	if got := f.tree(t, poiDir, other); !nbt.Equal(got, poi) {
		t.Error("points of interest of another chunk were changed")
	}
	sections, _ := poi.Compound("Sections")
	section, _ := sections.Compound("12")
	section.PutBool("Valid", false)
	if got := f.tree(t, poiDir, p); !nbt.Equal(got, poi) {
		t.Errorf("points of interest are %s", nbt.Format(got))
	}
}

func TestCrashNeverLeavesOutdatedPointsOfInterest(t *testing.T) {
	f := newFixture(t, 5141, nil)
	c := f.dim.NewColumn(geom.ChunkPos{})
	f.write(t, poiDir, c.Pos, snbt(t, `{DataVersion:5141,Sections:{"0":{Valid:1b,Records:[]}}}`))
	f.save(t, c)
	f.write(t, poiDir, c.Pos, snbt(t, `{DataVersion:5141,Sections:{"0":{Valid:1b,Records:[]}}}`))
	files, start := maps.Clone(f.disk.files), len(f.disk.log)
	c.Set(0, 0, 0, 5)
	f.save(t, c)
	for i, change := range f.disk.log[start:] {
		change.apply(files)
		after := fixtureOn(t, &logDisk{files: maps.Clone(files)}, 5141, nil)
		got, _ := after.load(t, c.Pos)
		sections, _ := after.tree(t, poiDir, c.Pos).Compound("Sections")
		section, _ := sections.Compound("0")
		if valid, _ := section.Bool("Valid"); valid && got.Get(0, 0, 0) == 5 {
			t.Errorf("after write %d the blocks are new and the points of interest count as good", i)
		}
	}
}

type upgrader struct {
	entities bool
	err      error
}

func (u upgrader) change(from int32, data []byte, f func(*nbt.Compound)) ([]byte, error) {
	_, c, err := nbt.Decode(data)
	if err != nil || u.err != nil {
		return nil, errors.Join(err, u.err)
	}
	c.Put("DataVersion", int32(5141))
	f(c)
	return nbt.Encode(nil, "", c), nil
}

func (u upgrader) Chunk(_ context.Context, dim key.Key, from int32, data []byte) ([]byte, error) {
	return u.change(from, data, func(c *nbt.Compound) { c.Put("upgraded", string(dim)+fmt.Sprint(from)) })
}

func (upgrader) Player(context.Context, int32, []byte) ([]byte, error) {
	return nil, errors.New("no player")
}
func (upgrader) Folder(context.Context, string) error { return errors.New("no folder") }

type entityUpgrader struct{ upgrader }

func (u entityUpgrader) Entities(_ context.Context, from int32, data []byte) ([]byte, error) {
	return u.change(from, data, func(c *nbt.Compound) {})
}

// forgetful drops what it does not know, as the generator does.
type forgetful struct{ entityUpgrader }

func (u forgetful) Chunk(_ context.Context, _ key.Key, from int32, data []byte) ([]byte, error) {
	return u.change(from, data, func(c *nbt.Compound) { c.Delete(keyPluginValues) })
}

func TestUpgrade(t *testing.T) {
	prepare := func(t *testing.T, f *fixture) {
		edited(t, f, func(root, _ *nbt.Compound) { root.Put("DataVersion", int32(4000)) })
		f.write(t, entityDir, geom.ChunkPos{}, snbt(t, `{DataVersion:4000,Position:[I;0,0],Entities:[{id:"a",ArmorItems:[],equipment:{},Passengers:[{id:"b",HandItems:[],Attributes:[],attributes:[]}]}]}`))
	}
	t.Run("all", func(t *testing.T) {
		f := newFixture(t, 5141, func(o *Options) { o.Upgrader = entityUpgrader{} })
		prepare(t, f)
		c, entities := f.load(t, geom.ChunkPos{})
		if v, _ := c.Extra.String("upgraded"); v != "minecraft:overworld4000" {
			t.Errorf("other data is %s", nbt.Format(c.Extra))
		}
		want := snbt(t, `{id:"a",equipment:{},Passengers:[{id:"b",attributes:[]}]}`)
		if len(entities) != 1 || !nbt.Equal(entities[0], want) {
			t.Errorf("entities are %v", entities)
		}
	})
	t.Run("data of plugins", func(t *testing.T) {
		const mine = `{"plugin:owner":"me","plugin:list":[I;1,2]}`
		for name, u := range map[string]port.Upgrader{"kept": entityUpgrader{}, "dropped": forgetful{}} {
			f := newFixture(t, 5141, func(o *Options) { o.Upgrader = u })
			edited(t, f, func(root, _ *nbt.Compound) { root.Put("DataVersion", int32(4000)).Put(keyPluginValues, snbt(t, mine)) })
			c, _ := f.load(t, geom.ChunkPos{})
			if v, _ := c.Extra.Compound(keyPluginValues); !nbt.Equal(v, snbt(t, mine)) {
				t.Errorf("%s: other data is %s", name, nbt.Format(c.Extra))
			}
			f.save(t, c)
			if v, _ := f.tree(t, regionDir, geom.ChunkPos{}).Compound(keyPluginValues); !nbt.Equal(v, snbt(t, mine)) {
				t.Errorf("%s: saved as %v", name, v)
			}
		}
	})
	t.Run("without entities", func(t *testing.T) {
		f := newFixture(t, 5141, func(o *Options) { o.Upgrader = upgrader{} })
		prepare(t, f)
		if c, _ := f.load(t, geom.ChunkPos{}); c.Status != world.Partial {
			t.Error("a chunk is used although its entities would be lost")
		}
	})
	t.Run("failure", func(t *testing.T) {
		stopped := errors.New("helper stopped")
		f := newFixture(t, 5141, func(o *Options) { o.Upgrader = entityUpgrader{upgrader{err: stopped}} })
		prepare(t, f)
		if _, _, err := f.Load(background, f.dim, geom.ChunkPos{}); !errors.Is(err, stopped) {
			t.Errorf("error is %v", err)
		}
	})
}

// finisher is a generator that finishes chunks and drops what it does not know.
type finisher struct{ entityUpgrader }

func (u finisher) Chunk(_ context.Context, _ key.Key, from int32, data []byte) ([]byte, error) {
	return u.change(from, data, func(c *nbt.Compound) {
		for _, name := range []string{"status", "Status", "retrogen", "below_zero_retrogen", keyPluginValues} {
			c.Delete(name)
		}
		c.Put("DataVersion", from).Put("status", statusFull)
	})
}

// TestHalfUpgradedChunks: Paper leaves finished chunks of older versions in the middle of their upgrade, with the number of its own version.
func TestHalfUpgradedChunks(t *testing.T) {
	const mine = `{"plugin:owner":"me"}`
	for name, c := range map[string]struct {
		version int32
		left    string
		whole   bool
	}{
		"finished":         {5141, `{status:"minecraft:noise_biomes",retrogen:{statuses_to_rerun:["minecraft:biomes"],target_status:"minecraft:full"}}`, true},
		"finished in 1.12": {5141, `{status:"minecraft:noise_biomes",retrogen:{target_status:"minecraft:spawn"}}`, true},
		"finished in 1.17": {4671, `{Status:"minecraft:noise",below_zero_retrogen:{target_status:"minecraft:full"}}`, true},
		"begun before":     {5141, `{status:"minecraft:noise_biomes",retrogen:{target_status:"minecraft:features"}}`, false},
		"begun":            {5141, `{status:"minecraft:noise_biomes"}`, false},
		"begun in 1.21":    {4671, `{Status:"minecraft:noise"}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			f, p := newFixture(t, c.version, func(o *Options) { o.Upgrader = finisher{} }), geom.ChunkPos{}
			edited(t, f, func(root, _ *nbt.Compound) {
				for name, v := range snbt(t, c.left).All() {
					root.Put(name, v)
				}
				root.Put(keyPluginValues, snbt(t, mine))
			})
			f.write(t, entityDir, p, snbt(t, fmt.Sprintf(`{DataVersion:%d,Position:[I;0,0],Entities:[{id:"minecraft:villager"}]}`, c.version)))
			got, entities := f.load(t, p)
			if !c.whole {
				if got.Status != world.Partial || !got.Extra.Has("status") || len(entities) != 0 {
					t.Errorf("nobody would finish the chunk: %+v with %d entities", got, len(entities))
				}
				return
			}
			if got.Status != world.Full || len(entities) != 1 || got.Inhabited != 12345 {
				t.Fatalf("%+v with %d entities", got, len(entities))
			}
			f.save(t, got, entities...)
			if v, _ := f.tree(t, regionDir, p).Compound(keyPluginValues); !nbt.Equal(v, snbt(t, mine)) {
				t.Errorf("data of plugins is saved as %v", v)
			}
			if list, _ := f.tree(t, entityDir, p).List("Entities"); list.Len() != 1 {
				t.Errorf("%d entities are saved", list.Len())
			}
		})
	}
}

// TestAStageAtATime: whoever begins does not wait, and whoever waits needs nothing that others could need.
func TestAStageAtATime(t *testing.T) {
	stopped := errors.New("helper stopped")
	u := &entityUpgrader{upgrader{err: stopped}}
	f := newFixture(t, 5141, func(o *Options) { o.Upgrader = u })
	here, there := geom.ChunkPos{}, geom.ChunkPos{X: 5}
	edited(t, f, func(root, _ *nbt.Compound) { root.Put("DataVersion", int32(4000)) })
	f.write(t, entityDir, here, snbt(t, `{DataVersion:4000,Position:[I;0,0],Entities:[{id:"old"}]}`))
	// The game writes the entities of a chunk at another time than its blocks.
	f.save(t, f.dim.NewColumn(there))
	f.write(t, entityDir, there, snbt(t, `{DataVersion:4000,Position:[I;5,0],Entities:[{id:"old"}]}`))
	for _, p := range []geom.ChunkPos{here, there} {
		c, _, later, err := f.Begin(background, f.dim, p)
		if c != nil || later == nil || err != nil {
			t.Fatalf("chunk %v: got %v, %v, %v", p, c, later, err)
		}
		if err := later.Wait(background); !errors.Is(err, stopped) {
			t.Errorf("chunk %v: error is %v", p, err)
		}
		u.err = nil
		must(t, later.Wait(background))
		c, entities, err := later.Finish()
		must(t, err)
		if c.Status != world.Full || !c.Dirty || len(entities) != 1 {
			t.Errorf("chunk %v: %+v with %d entities", p, c, len(entities))
		}
		must(t, f.Save(background, []*world.Image{f.Freeze(c, entities)}))
		c.Release()
		if c, _, later, err = f.Begin(background, f.dim, p); c == nil || later != nil || err != nil {
			t.Fatalf("chunk %v is still old: %v, %v, %v", p, c, later, err)
		}
		c.Release()
		u.err = stopped
	}
}

func TestOldImagesNeverWin(t *testing.T) {
	f := newFixture(t, 5141, nil)
	p := geom.ChunkPos{X: 1, Z: 1}
	c := f.dim.NewColumn(p)
	var images []*world.Image
	for i := range 4 {
		c.Set(0, 0, 0, registry.State(10+i))
		images = append(images, f.Freeze(c, nil))
	}
	check := func(when string, disk registry.State) {
		t.Helper()
		if got, _ := f.load(t, p); got.Get(0, 0, 0) != 13 {
			t.Errorf("%s: loaded %d", when, got.Get(0, 0, 0))
		}
		root, err := f.read(f.region(f.dim.Key, regionDir, p), p, new(buffers))
		must(t, err)
		if disk == 0 {
			if root != nil {
				t.Errorf("%s: there is something on disk", when)
			}
			return
		}
		tree, err := readTree(root)
		must(t, err)
		saved, _, err := f.dialect.column(tree, f.dim, p)
		must(t, err)
		if saved.Get(0, 0, 0) != disk {
			t.Errorf("%s: disk has %d, want %d", when, saved.Get(0, 0, 0), disk)
		}
	}
	check("before", 0)
	must(t, f.Save(background, images[1:2]))
	check("second", 11)
	must(t, f.Save(background, images[:1]))
	check("first after second", 11)
	if err := f.Close(); err == nil {
		t.Error("closing with unsaved chunks says nothing")
	}
	f.files.closed, f.files.open = false, map[regionKey]*openFile{}
	must(t, f.Save(background, images))
	check("all", 13)
	must(t, f.Save(background, images[2:3]))
	check("third after all", 13)
	must(t, f.Close())
}

func TestFailedSaveCanBeRepeated(t *testing.T) {
	f := newFixture(t, 5141, nil)
	c := f.dim.NewColumn(geom.ChunkPos{})
	c.Set(0, 0, 0, 5)
	im := f.Freeze(c, []*nbt.Compound{snbt(t, `{id:"minecraft:pig"}`)})
	for n := 1; ; n++ {
		f.disk.fail = n
		err := f.Save(background, []*world.Image{im})
		f.disk.fail = 0
		if err == nil {
			break
		}
		got, entities := f.load(t, c.Pos)
		if got.Get(0, 0, 0) != 5 || len(entities) != 1 {
			t.Fatalf("after %d writes the chunk is lost: %v", n, err)
		}
	}
	got, entities := f.load(t, c.Pos)
	if got.Get(0, 0, 0) != 5 || len(entities) != 1 {
		t.Error("the chunk is not on disk")
	}
}

func TestBrokenImageAmongMany(t *testing.T) {
	f := newFixture(t, 5141, nil)
	var images []*world.Image
	for x := range int32(20) {
		c := f.dim.NewColumn(geom.ChunkPos{X: x})
		c.Set(0, 0, 0, 5)
		images = append(images, f.Freeze(c, nil))
	}
	images[7].Data = images[7].Data[:8]
	if err := f.Save(background, images); err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("error %v", err)
	}
	for x := range int32(20) {
		if there := f.tree(t, regionDir, geom.ChunkPos{X: x}) != nil; there != (x != 7) {
			t.Errorf("chunk %d: on the disk %v", x, there)
		}
	}
}

// TestAlmostFullDisk has chunks that all change again and again.
func TestAlmostFullDisk(t *testing.T) {
	const chunks = 200
	for name, c := range map[string]struct {
		free  int64
		grows int // sectors for what is written before its old place is free
	}{"almost full": {scarce - 1, fewChunks}, "with room": {scarce, batch}} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 5141, nil)
			f.free = func(string) (int64, error) { return c.free, nil }
			for range 3 {
				var images []*world.Image
				for i := range chunks {
					images = append(images, f.Freeze(f.dim.NewColumn(geom.ChunkPos{X: int32(i % 32), Z: int32(i / 32)}), nil))
				}
				must(t, f.Save(background, images))
			}
			if n := len(f.disk.files[f.region(f.dim.Key, regionDir, geom.ChunkPos{}).name()]) / sector; n > tables+chunks+c.grows {
				t.Errorf("the file has %d sectors, want at most %d", n, tables+chunks+c.grows)
			}
		})
	}
}

// TestTheWorldComesBeforeItsChunks has a world whose own files cannot be written at first.
func TestTheWorldComesBeforeItsChunks(t *testing.T) {
	var asked []key.Key
	missing := errors.New("the seed is not on the disk")
	f := newFixture(t, 5141, func(o *Options) {
		o.Settle = func(d key.Key) error {
			asked = append(asked, d)
			return missing
		}
	})
	im := f.Freeze(f.dim.NewColumn(geom.ChunkPos{}), []*nbt.Compound{snbt(t, `{id:"minecraft:pig"}`)})
	if err := f.Save(background, []*world.Image{im}); !errors.Is(err, missing) || len(f.disk.files) > 0 || !slices.Equal(asked, []key.Key{f.dim.Key}) {
		t.Errorf("asked for %q, wrote %d files: %v", asked, len(f.disk.files), err)
	}
	missing = nil
	must(t, f.Save(background, []*world.Image{im}))
	if _, entities := f.load(t, im.Pos); len(entities) != 1 {
		t.Error("the chunk is not on disk")
	}
}

// heldDisk lets no write through until it is released.
type heldDisk struct {
	*logDisk
	begun, release chan struct{}
}

type heldFile struct {
	file
	disk *heldDisk
}

func (d *heldDisk) open(name string, create bool) (file, int64, error) {
	f, size, err := d.logDisk.open(name, create)
	return heldFile{f, d}, size, err
}

func (f heldFile) WriteAt(p []byte, at int64) (int, error) {
	select {
	case f.disk.begun <- struct{}{}:
	default:
	}
	<-f.disk.release
	return f.file.WriteAt(p, at)
}

func TestCloseWaitsForSave(t *testing.T) {
	d := &heldDisk{newLogDisk(), make(chan struct{}, 1), make(chan struct{})}
	f := fixtureOn(t, d, 5141, nil)
	im := f.Freeze(f.dim.NewColumn(geom.ChunkPos{}), []*nbt.Compound{snbt(t, `{id:"minecraft:pig"}`)})
	saved, closed := make(chan error, 1), make(chan error, 1)
	go func() { saved <- f.Save(background, []*world.Image{im}) }()
	<-d.begun
	go func() { closed <- f.Close() }()
	select {
	case err := <-closed:
		t.Errorf("closed while a chunk was written: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(d.release)
	must(t, <-saved)
	must(t, <-closed)
	if err := f.Save(background, []*world.Image{im}); !errors.Is(err, ErrClosed) {
		t.Errorf("saving after Close: %v", err)
	}
}

func TestForeignImagesAreRefused(t *testing.T) {
	f := newFixture(t, 5141, nil)
	if err := f.Save(background, []*world.Image{world.NewImage(f.dim.NewColumn(geom.ChunkPos{}), nil)}); err == nil {
		t.Error("an image without its data was accepted")
	}
}

// TestManyUsersAtOnce has every chunk changed, saved and loaded by one goroutine while the files are shared and few may stay open.
func TestManyUsersAtOnce(t *testing.T) {
	f := fixtureOn(t, osDisk{}, 5141, func(o *Options) {
		dir := t.TempDir()
		o.Folder = func(key.Key) string { return dir }
	})
	f.files.limit = 2
	var wg, saves sync.WaitGroup
	for worker := range int32(8) {
		wg.Go(func() {
			rng := rand.New(rand.NewPCG(uint64(worker), 1))
			latest := map[geom.ChunkPos]registry.State{}
			for round := range 40 {
				p := geom.ChunkPos{X: rng.Int32N(4)*32 + worker, Z: rng.Int32N(3)}
				c, _, err := f.Load(background, f.dim, p)
				if err != nil {
					t.Error(err)
					return
				}
				if c == nil {
					c = f.dim.NewColumn(p)
				}
				if got := c.Get(1, 1, 1); got != latest[p] {
					t.Errorf("chunk %v has %d, want %d", p, got, latest[p])
					return
				}
				latest[p] = registry.State(1 + round)
				c.Set(1, 1, 1, latest[p])
				im := f.Freeze(c, []*nbt.Compound{nbt.NewCompound().Put("id", "minecraft:pig")})
				c.Release()
				if round%3 == 0 {
					saves.Go(func() { _ = f.Save(background, []*world.Image{im}) })
				} else if err := f.Save(background, []*world.Image{im}); err != nil {
					t.Error(err)
					return
				}
				if round%10 == 0 {
					if err := f.Sync(background, f.dim); err != nil {
						t.Error(err)
					}
				}
			}
		})
	}
	wg.Wait()
	saves.Wait()
	for f.pending.len() > 0 {
		var rest []*world.Image
		f.pending.mu.Lock()
		for _, w := range f.pending.chunks {
			rest = append(rest, w.image)
		}
		f.pending.mu.Unlock()
		must(t, f.Save(background, rest))
	}
	if n := len(f.files.open); n > 2 {
		t.Errorf("%d files are open", n)
	}
	must(t, f.Close())
	if _, _, err := f.Load(background, f.dim, geom.ChunkPos{}); !errors.Is(err, ErrClosed) {
		t.Errorf("loading after Close: %v", err)
	}
}

func TestCompressionNames(t *testing.T) {
	for name, want := range map[string]Compression{"deflate": Deflate, "lz4": LZ4, "none": None} {
		if got, err := ParseCompression(name); got != want || err != nil {
			t.Errorf("%s is %d, %v", name, got, err)
		}
	}
	if got, err := ParseCompression("zstd"); got != Deflate || err == nil {
		t.Errorf("an unknown name gives %d, %v", got, err)
	}
}

func FuzzChunk(f *testing.F) {
	x := newFixture(f, 5141, nil)
	f.Add(nbt.Encode(nil, "", edited(f, x, func(root, section *nbt.Compound) {})))
	f.Add(nbt.Encode(nil, "", snbt(f, `{DataVersion:5141,xPos:0,zPos:0,status:"minecraft:full",sections:[{Y:0,block_states:{palette:["air"]}}]}`)))
	f.Fuzz(func(t *testing.T, raw []byte) {
		tree, err := readTree(raw)
		if err != nil {
			return
		}
		c, _, err := x.dialect.column(tree, x.dim, geom.ChunkPos{})
		if err != nil {
			return
		}
		written := x.dialect.appendChunk(nil, x.dialect.freeze(c, nil, 1))
		again, err := readTree(written)
		must(t, err)
		d, _, err := x.dialect.column(again, x.dim, geom.ChunkPos{})
		if err != nil {
			t.Fatalf("a chunk cannot be read after it was written: %v", err)
		}
		if !bytes.Equal(x.dialect.appendChunk(nil, x.dialect.freeze(d, nil, 1)), written) {
			t.Fatal("a chunk is written differently after it was read")
		}
		c.Release()
		d.Release()
		arena, err := sharedArena()
		must(t, err)
		arena.Reclaim()
	})
}

// Another world may get the name and the folder of one that could not be saved.
func TestAbandonedImagesDoNotComeBack(t *testing.T) {
	f := newFixture(t, 5141, nil)
	column := f.dim.NewColumn(geom.ChunkPos{})
	column.Status = world.Full
	f.Freeze(column, nil)
	if c, _, err := f.Load(background, f.dim, geom.ChunkPos{}); c == nil || err != nil {
		t.Fatalf("the image is not used: %v, %v", c, err)
	}
	f.Abandon(f.dim)
	if c, _, err := f.Load(background, f.dim, geom.ChunkPos{}); c != nil || err != nil {
		t.Errorf("got %v, %v", c, err)
	}
	must(t, f.Close())
}
