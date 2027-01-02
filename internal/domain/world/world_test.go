package world

import (
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// checkColumn compares counters and height maps with values computed from the blocks.
func checkColumn(t *testing.T, c *Column) {
	t.Helper()
	traits := &c.Dim.mem.states.traits
	for i := 1; i < len(c.Sec)-1; i++ {
		var nonAir, fluid, ticking, layers uint16
		for n := range Volume {
			tr := traits[c.StateAt(i, n)]
			layers |= uint16(tr>>2&1) << (n >> 8)
			nonAir += uint16(tr >> WorldSurface & 1)
			fluid += uint16(tr & hasFluid)
			ticking += uint16(tr >> 2 & 1)
		}
		if s := &c.Sec[i]; s.NonAir != nonAir || s.WithFluid != fluid || s.Ticking != ticking {
			t.Fatalf("section %d counts %d %d %d, want %d %d %d", i, s.NonAir, s.WithFluid, s.Ticking, nonAir, fluid, ticking)
		}
		if got := c.Ticking()[i]; layers&^got != 0 || ticking == 0 && got != 0 {
			t.Fatalf("section %d has something for random ticks in layers %b, but tells %b", i, layers, got)
		}
	}
	for _, kind := range kept {
		for x := range int32(16) {
			for z := range int32(16) {
				want := c.Dim.MinY
				for y := c.Dim.MinY + c.Dim.Height() - 1; y >= c.Dim.MinY; y-- {
					if traits[c.Get(x, y, z)]>>kind&1 != 0 {
						want = y + 1
						break
					}
				}
				if got := c.Height(kind, x, z); got != want {
					t.Fatalf("height %d at %d,%d is %d, want %d", kind, x, z, got, want)
				}
			}
		}
	}
}

func TestSetKeepsCountersAndHeights(t *testing.T) {
	for _, sections := range []int32{1, 8, 16, 24, 31, 32, 44, MaxSections} {
		w, slots := testWorld(t, sections)
		c := addColumn(t, w, -3, 5)
		r := seeded(5, uint64(sections))
		h := int(w.Dim.Height())
		for n := range 30_000 {
			x, z := int32(r.IntN(3)), int32(r.IntN(3))
			y := w.Dim.MinY + int32(min(r.IntN(h), r.IntN(h)))
			v := registry.State(r.IntN(named))
			if r.IntN(3) == 0 {
				v = air
			}
			p := geom.BlockPos{X: -48 + x, Y: y, Z: 80 + z}
			before, _ := w.Get(p)
			if old, ok := w.Set(p, v); !ok || old != before {
				t.Fatalf("set returned %d %v, want %d", old, ok, before)
			}
			if n%10_000 == 0 {
				checkColumn(t, c)
			}
			slots.Reclaim()
		}
		checkColumn(t, c)
		heights := c.Heights
		c.BuildHeights()
		if c.Heights != heights {
			t.Fatal("rebuilt height maps differ")
		}
		if got := len(c.HeightWords(WorldSurface)); sections == 24 && got != 37 || sections == 1 && got != 22 {
			t.Fatalf("%d sections give %d words", sections, got)
		}
	}
}

func TestHeightsFollowTheVersion(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	for v := range registry.State(named) {
		w.Set(geom.BlockPos{Y: -64}, v)
		for _, kind := range kept {
			if got, want := c.Height(kind, 0, 0)+64, int32(knownStates[v].Heightmaps>>kind&1); got != want {
				t.Errorf("state %d raises map %d by %d, want %d", v, kind, got, want)
			}
		}
	}
}

func TestFillCounts(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := w.Dim.NewColumn(geom.ChunkPos{})
	r := seeded(6, 6)
	for i := 1; i <= 24; i += 3 {
		var cells [Volume]uint16
		for n := range cells {
			cells[n] = uint16(r.IntN(1 + r.IntN(40*i)))
		}
		must(t, c.Fill(i, &cells))
	}
	c.BuildHeights()
	checkColumn(t, c)
}

// TestFilledLayers: a chunk whose section was filled at once knows exactly in which layers random ticks may have something to do.
func TestFilledLayers(t *testing.T) {
	w, _ := testWorld(t, 4)
	traits, r := &w.Dim.mem.states.traits, seeded(8, 9)
	for _, kinds := range []int{1, 2, 7, 16, 100, 256, 3000} {
		for round := range 40 {
			first, busy := 1+r.IntN(testStates-2*kinds), uint16(r.Uint32()&r.Uint32())
			var cells [Volume]uint16
			want := uint16(0)
			for i := range cells {
				if cells[i] = uint16(first + r.IntN(kinds)); busy>>(i>>8)&1 == 0 && traits[cells[i]]&ticks != 0 {
					cells[i] = stone
				}
				want |= uint16(traits[cells[i]]/ticks&1) << (i >> 8)
			}
			c := w.Dim.NewColumn(geom.ChunkPos{X: int32(kinds), Z: int32(round)})
			must(t, c.Fill(2, &cells))
			if got := c.Ticking()[2]; got != want {
				t.Fatalf("%d states: filled layers %016b, want %016b", kinds, got, want)
			}
			must(t, w.Add(c))
			if _, ok := c.Replace(3, &cells); !ok || c.Ticking()[3] != want {
				t.Fatalf("%d states: replaced layers %016b, want %016b", kinds, c.Ticking()[3], want)
			}
			checkColumn(t, c)
			w.Remove(c.Pos)
		}
	}
}

func TestOutsideTheWorld(t *testing.T) {
	w, _ := testWorld(t, 24)
	addColumn(t, w, 0, 0)
	for _, p := range []geom.BlockPos{{Y: -65}, {Y: 320}, {Y: -1 << 31}, {Y: 1<<31 - 1}} {
		if v, ok := w.Get(p); v != 0 || !ok {
			t.Errorf("get %v: %d %v", p, v, ok)
		}
		if _, ok := w.Set(p, stone); ok {
			t.Errorf("set %v worked", p)
		}
	}
	c := w.Column(geom.ChunkPos{})
	c.SetBiome(0, 319, 0, 7)
	if c.Biome(0, 1<<31-1, 0) != 7 || c.Biome(0, -1<<31, 0) != 0 || c.LightAt(Sky, 0, 1<<31-1, 0) != 15 || c.LightAt(Sky, 0, -1<<31, 0) != 0 {
		t.Error("biomes or light far outside")
	}
	if _, ok := w.Get(geom.BlockPos{X: 16}); ok {
		t.Error("read a chunk that is not loaded")
	}
	if _, ok := w.Set(geom.BlockPos{X: -1}, stone); ok {
		t.Error("wrote a chunk that is not loaded")
	}
	if _, ok := w.Set(geom.BlockPos{}, testStates); ok {
		t.Error("stored an unknown state")
	}
	w.Fixed = true
	if _, ok := w.Set(geom.BlockPos{}, stone); ok {
		t.Error("changed a fixed world")
	}
}

func TestBindRejectsBadDimensions(t *testing.T) {
	states := testStatesOf(t, Volume)
	for _, d := range []Dimension{{Sections: 0}, {Sections: MaxSections + 1}, {Sections: 4, MinY: 8}} {
		if err := d.Bind(newSlots(1<<20), states); err == nil {
			t.Errorf("accepted %+v", d)
		}
	}
	bad := testData(Volume)
	bad.States[0].Flags = 0
	if _, err := NewStates(bad); err == nil || !strings.Contains(err.Error(), "air") {
		t.Errorf("accepted a version without air: %v", err)
	}
	if _, err := NewStates(&registry.Data{States: make([]registry.StateInfo, maxStates+1)}); err == nil {
		t.Error("accepted too many states")
	}
	if _, err := NewStates(testData(65)); err == nil {
		t.Error("accepted 65 biomes per section")
	}
}

func TestColumnTableAgainstMap(t *testing.T) {
	w, slots := testWorld(t, 1)
	r := seeded(7, 7)
	model := map[geom.ChunkPos]*Column{}
	pick := func() geom.ChunkPos {
		return geom.ChunkPos{X: r.Int32N(40) - 20, Z: (r.Int32N(40) - 20) * (1 + r.Int32N(2)*50_000)}
	}
	for n := range 60_000 {
		p := pick()
		if r.IntN(100) < 50+n/3000 {
			if model[p] == nil {
				model[p] = addColumn(t, w, p.X, p.Z)
				w.Set(geom.BlockPos{X: p.X << 4, Z: p.Z << 4}, stone)
			} else if w.Add(w.Dim.NewColumn(p)) == nil {
				t.Fatal("added a chunk twice")
			}
		} else {
			if w.Remove(p) != (model[p] != nil) {
				t.Fatalf("remove %v", p)
			}
			delete(model, p)
		}
		for range 4 {
			if p := pick(); w.Column(p) != model[p] {
				t.Fatalf("lookup of %v", p)
			}
		}
		if n%256 == 0 {
			slots.Reclaim()
		}
	}
	if w.Len() != len(model) {
		t.Fatalf("%d columns, want %d", w.Len(), len(model))
	}
	n := 0
	for c := range w.All() {
		if model[c.Pos] != c {
			t.Fatalf("unexpected column %v", c.Pos)
		}
		n++
	}
	if n != len(model) || len(w.Changed()) != n {
		t.Fatalf("%d columns listed, %d changed, want %d", n, len(w.Changed()), len(model))
	}
	for p := range model {
		w.Remove(p)
	}
	if slots.inUse() != 0 || len(w.touched.cols) != 0 {
		t.Fatal("removed columns left something behind")
	}
}

func TestAddRejectsForeignColumns(t *testing.T) {
	w, _ := testWorld(t, 24)
	other, _ := testWorld(t, 24)
	short := w.Dim.NewColumn(geom.ChunkPos{})
	short.Sec = short.Sec[:10]
	for _, c := range []*Column{other.Dim.NewColumn(geom.ChunkPos{}), short, {}} {
		if w.Add(c) == nil {
			t.Errorf("added a column with %d sections", len(c.Sec))
		}
	}
	far := geom.ChunkPos{X: -1 << 31}
	if w.Add(w.Dim.NewColumn(far)) == nil || w.Column(far) != nil || w.Remove(far) || w.Remove(geom.ChunkPos{}) {
		t.Error("the position that marks free entries is usable")
	}
	c := addColumn(t, w, 0, 0)
	if c.Fill(3, new([Volume]uint16)) == nil || c.FillBiomes(3, make([]uint16, Volume)) == nil {
		t.Error("filled a section of a loaded chunk")
	}
}

func TestFillRejectsBadInput(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := w.Dim.NewColumn(geom.ChunkPos{})
	cells := new([Volume]uint16)
	for _, i := range []int{-1, 0, 25, 26} {
		if c.Fill(i, cells) == nil || c.FillBiomes(i, cells[:]) == nil {
			t.Errorf("filled section %d", i)
		}
	}
	cells[5] = testStates
	if c.Fill(3, cells) == nil || c.StateAt(3, 5) != air {
		t.Error("filled with an unknown state")
	}
}

func TestRemovedColumnCannotBeUsed(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	c.Relit()
	w.ClearChanges()
	w.Remove(c.Pos)
	c.Unlit()
	if len(w.Changed()) != 0 {
		t.Error("a removed column is listed as changed")
	}
	work.Roomy(func() {
		defer func() {
			if recover() == nil {
				t.Error("a removed column still answers")
			}
		}()
		c.Get(0, 0, 0)
	})
}

func TestChangesOfOneTick(t *testing.T) {
	w, _ := testWorld(t, 24)
	a, b := addColumn(t, w, 1, 2), addColumn(t, w, 0, 2)
	addColumn(t, w, 0, 0)
	for _, c := range w.Changed() {
		c.Relit()
	}
	w.ClearChanges()
	if len(w.Changed()) != 0 {
		t.Fatal("changes left after clearing")
	}
	rev := a.Rev
	w.Set(geom.BlockPos{X: 17, Y: 0, Z: 33}, crop)
	w.Set(geom.BlockPos{X: 18, Y: 0, Z: 33}, torch)
	w.Set(geom.BlockPos{X: 18, Y: 0, Z: 33}, water)
	w.Set(geom.BlockPos{X: 18, Y: 0, Z: 33}, water)
	w.Set(geom.BlockPos{X: 2, Y: 319, Z: 47}, crop)
	if got := w.Changed(); !slices.Equal(got, []*Column{b, a}) {
		t.Fatalf("%d columns changed", len(got))
	}
	if a.Rev != rev+3 || !a.Dirty || a.ChangedSections() != (Sections{1 << 5}) || b.ChangedSections() != (Sections{1 << 24}) {
		t.Fatalf("rev %d dirty %v sections %b %b", a.Rev, a.Dirty, a.ChangedSections(), b.ChangedSections())
	}
	var cells []int
	a.ChangedCells(5).Each(func(i int) { cells = append(cells, i) })
	if !slices.Equal(cells, []int{0x011, 0x012}) {
		t.Fatalf("cells %x", cells)
	}
	if a.RelightSections() != (Sections{1 << 5}) || !a.RelightCells(5).Has(0x012) || a.RelightCells(5).Has(0x011) || b.RelightSections() != (Sections{}) {
		t.Fatal("light marks")
	}
	w.ClearChanges()
	if got := w.Changed(); !slices.Equal(got, []*Column{a}) || a.ChangedSections() != (Sections{}) || !a.RelightCells(5).Has(0x012) {
		t.Fatal("work for light was lost")
	}
	a.Relit()
	w.ClearChanges()
	if len(w.Changed()) != 0 || a.changes.marks != nil || b.changes.marks != nil || len(w.touched.spare) != 2 || len(w.touched.lists) != 2 {
		t.Fatal("marks were not returned")
	}
	for _, list := range w.touched.lists {
		if slices.ContainsFunc(list, func(m *marks) bool { return m != nil }) {
			t.Fatal("the next column would get marks of another one")
		}
	}
}

func TestBeforeClear(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	p := geom.BlockPos{X: 1, Y: 20, Z: 1}
	var seen []bool
	w.BeforeClear(func() { seen = append(seen, c.Changed(p)) })
	w.Set(p, stone)
	w.ClearChanges()
	w.ClearChanges()
	if !slices.Equal(seen, []bool{true, false}) {
		t.Fatalf("the change was there: %v", seen)
	}
	w.BeforeClear(nil)
	if w.ClearChanges(); len(seen) != 2 {
		t.Fatal("called after the end")
	}
}

// TestUnfinishedKeepsMarks changes a chunk that nobody lights, so that what light would have to know stays.
func TestUnfinishedKeepsMarks(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	c.Status = Partial
	c.Set(1, 20, 1, stone)
	w.ClearChanges()
	if s := c.RelightSections(); !s.Any() || !c.RelightCells(s.Pop()).Has(cell(1, 20, 1)) {
		t.Fatal("the marks are gone")
	}
	w.Remove(c.Pos)
	if len(w.touched.lists) != 1 || w.touched.lists[0] == nil {
		t.Fatal("the list was not returned")
	}
}

func TestImageHasTheHeights(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	r := seeded(8, 8)
	for i := range c.Heights {
		for k := range c.Heights[i] {
			c.Heights[i][k] = r.Uint64()
		}
	}
	im, seen := NewImage(c, nil), map[uint64]bool{}
	for _, kind := range kept {
		if !slices.Equal(im.HeightWords(kind), c.HeightWords(kind)) {
			t.Errorf("the image has another map %d", kind)
		}
		seen[c.HeightWords(kind)[0]] = true
	}
	if len(seen) != len(kept) {
		t.Error("two types share a map")
	}
}

func TestLargeEditLeavesLittleBehind(t *testing.T) {
	w, _ := testWorld(t, 24)
	for x := range int32(60) {
		c := addColumn(t, w, x, 0)
		for s := range int32(24) {
			c.Set(0, s*16, 0, stone)
		}
	}
	for _, c := range w.Changed() {
		c.Relit()
	}
	w.ClearChanges()
	if n := len(w.touched.spare); n > maxSpare {
		t.Fatalf("%d marks are kept", n)
	}
}

func TestWatch(t *testing.T) {
	w, _ := testWorld(t, 24)
	addColumn(t, w, -2, 3)
	p := geom.BlockPos{X: -20, Y: -64, Z: 50}
	var seen [][3]int32
	w.Watch(func(x, y, z int32) {
		if v, _ := w.Get(p); v == air {
			t.Error("called before the write")
		}
		seen = append(seen, [3]int32{x, y, z})
	})
	w.Set(p, stone)
	w.Set(p, stone)
	w.Set(p, water)
	if want := [][3]int32{{-2, -4, 3}, {-2, -4, 3}}; !slices.Equal(seen, want) {
		t.Fatalf("called with %v, want %v", seen, want)
	}
	w.Watch(nil)
	w.Set(p, air)
	if len(seen) != 2 {
		t.Fatal("called after the end")
	}
}

func TestWatchChunks(t *testing.T) {
	w, _ := testWorld(t, 24)
	p := geom.ChunkPos{X: -2, Z: 3}
	var seen []bool
	w.WatchChunks(func(at geom.ChunkPos) {
		if at != p {
			t.Errorf("called with %v", at)
		}
		seen = append(seen, w.Column(at) != nil)
	})
	addColumn(t, w, p.X, p.Z)
	if w.Remove(geom.ChunkPos{X: 9, Z: 9}) || !w.Remove(p) {
		t.Fatal("the wrong chunk left")
	}
	if want := []bool{true, false}; !slices.Equal(seen, want) {
		t.Fatalf("the chunk was there: %v, want %v", seen, want)
	}
	w.WatchChunks(nil)
	addColumn(t, w, p.X, p.Z)
	if len(seen) != 2 {
		t.Fatal("called after the end")
	}
}

func TestMind(t *testing.T) {
	w, _ := testWorld(t, 24)
	addColumn(t, w, 0, 0)
	type change struct {
		p             geom.BlockPos
		before, after registry.State
	}
	var seen []change
	lost := 0
	w.Heed(Mindful{
		Changed: func(p geom.BlockPos, before, after registry.State) {
			if now, _ := w.Get(p); now != after {
				t.Error("called before the write")
			}
			seen = append(seen, change{p, before, after})
		},
		Lost: func(geom.ChunkPos) { lost++ },
	})
	near, far, edge := geom.BlockPos{X: 5, Y: 14, Z: 5}, geom.BlockPos{X: 5, Y: 40, Z: 5}, geom.BlockPos{X: 1, Y: 14, Z: 5}
	w.Set(near, water)
	w.Set(near, air)
	if w.Mind(edge, 2) || !w.Mind(near, 2) {
		t.Fatal("places that are not loaded cannot be minded, all others can")
	}
	w.Set(near, stone)
	w.Set(near, stone)
	w.Set(geom.BlockPos{X: 5, Y: 16, Z: 5}, stone) // in the next section
	w.Set(far, stone)
	if want := []change{{near, air, stone}, {geom.BlockPos{X: 5, Y: 16, Z: 5}, air, stone}}; !slices.Equal(seen, want) {
		t.Fatalf("called with %v, want %v", seen, want)
	}
	c, cells := w.Column(geom.ChunkPos{}), new([Volume]uint16)
	section := int(near.Y-c.Dim.MinY)>>4 + 1
	c.Blocks(section).Unpack(cells[:])
	seen = nil
	cells[cell(1, 3, 2)] = uint16(stone)
	c.Replace(section, cells)
	if y := c.Dim.MinY + int32(section-1)<<4 + 3; len(seen) != 1 || seen[0] != (change{geom.BlockPos{X: 1, Y: y, Z: 2}, air, stone}) || lost != 0 {
		t.Fatalf("called with %v after a small change of a section", seen)
	}
	for i := range cells {
		cells[i] = uint16(water)
	}
	c.Replace(section, cells)
	c.Replace(1, cells)
	if len(seen) != 1 || lost != 1 {
		t.Fatalf("called %d times, lost %d", len(seen), lost)
	}
	w.Mind(geom.BlockPos{X: 8, Y: c.Dim.MinY, Z: 8}, 2) // at the bottom of the world
	w.Mind(geom.BlockPos{X: 8, Y: c.Dim.MinY + c.Dim.Height(), Z: 8}, 2)
	w.Remove(geom.ChunkPos{})
	if lost != 2 {
		t.Fatal("nobody hears that the chunk has gone")
	}
	addColumn(t, w, 0, 0)
	w.Set(near, stone)
	if len(seen) != 1 {
		t.Fatal("a new chunk is minded")
	}
}

func TestBlockEntities(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, -1, 0)
	p := geom.BlockPos{X: -3, Y: -64, Z: 15}
	e := &BlockEntity{Type: 4, Pos: p}
	c.PutEntity(e)
	if c.Entity(p) != e || c.Entities[0xFD] != e || c.Entity(geom.BlockPos{X: -3, Y: -63, Z: 15}) != nil {
		t.Fatal("lookup")
	}
	if c.RemoveEntity(p) != e || c.RemoveEntity(p) != nil || len(c.Entities) != 0 {
		t.Fatal("remove")
	}
}

func TestLightStorage(t *testing.T) {
	w, slots := testWorld(t, 24)
	c := w.Dim.NewColumn(geom.ChunkPos{})
	var l Levels
	for y := range 16 {
		for n := range 256 {
			l.Set(y<<8|n, uint8(15-y))
		}
	}
	must(t, c.SetLevels(Sky, 10, &l))
	must(t, c.SetLevels(Sky, 4, Uniform(false)))
	c.LightValid = true
	must(t, w.Add(c))
	for _, want := range []struct {
		y     int32
		level uint8
	}{{400, 15}, {90, 5}, {80, 15}, {81, 14}, {95, 0}, {79, 15}, {0, 15}, {-32, 0}, {-70, 0}, {-90, 0}} {
		if got := c.LightAt(Sky, 3, want.y, 4); got != want.level {
			t.Errorf("sky at %d is %d, want %d", want.y, got, want.level)
		}
	}
	if c.Sec[10].LightKind(Sky) != LightArray || c.Sec[9].LightKind(Sky) != LightFull || c.Sec[2].LightKind(Sky) != LightZero || c.Sec[9].LightKind(Glow) != LightNone {
		t.Error("kinds")
	}
	near := w.Dim.NewColumn(geom.ChunkPos{X: 1})
	near.Set(0, 70, 0, stone)
	must(t, near.SetLevels(Sky, 10, &l))
	near.LightValid = true
	must(t, w.Add(near))
	if near.LightAt(Sky, 0, 79, 0) != 0 || near.LightAt(Sky, 0, -80, 0) != 0 || near.LightAt(Sky, 0, 96, 0) != 15 {
		t.Error("a section next to blocks that was not saved is not dark")
	}
	// Dark sections are not saved. The one that starts with a roof lies below one that is full of light.
	roofed := w.Dim.NewColumn(geom.ChunkPos{X: 2})
	for x := range int32(16) {
		for z := range int32(16) {
			roofed.Set(x, 79, z, stone)
		}
	}
	must(t, roofed.SetLevels(Sky, 10, Uniform(true)))
	roofed.LightValid = true
	must(t, w.Add(roofed))
	if roofed.LightAt(Sky, 0, 78, 0) != 0 || roofed.LightAt(Sky, 0, 80, 0) != 15 || roofed.LightAt(Sky, 0, 300, 0) != 15 {
		t.Error("light passes a closed roof")
	}
	used := slots.inUse()
	rev := c.Rev
	e, err := c.BeginLight(Sky, 9)
	must(t, err)
	c.Levels(Sky, 9).Set(7, 3)
	c.Levels(Sky, 9).Set(7, 15)
	if !c.Editing(Sky, 9) || c.EndLight(e) || c.Editing(Sky, 9) || c.Sec[9].LightKind(Sky) != LightFull || c.Rev != rev || slots.inUse() != used {
		t.Error("an edit without effect left traces")
	}
	e, err = c.BeginLight(Sky, 9)
	must(t, err)
	c.Levels(Sky, 9).Set(7, 3)
	if !c.EndLight(e) || c.ChangedLight(Sky) != (Sections{1 << 9}) || c.Rev != rev+1 || slots.inUse() != used+1 {
		t.Error("an edit was not recorded")
	}
	c.Relit()
	w.ClearChanges()
	c.Unlit()
	must(t, c.SetLevels(Sky, 9, Uniform(false)))
	c.Relit()
	if all := (Sections{1<<26 - 1}); c.ChangedLight(Sky) != all || c.ChangedLight(Glow) != all {
		t.Error("light computed from nothing was not recorded")
	}
}

func TestImage(t *testing.T) {
	w, slots := testWorld(t, 24)
	r := seeded(8, 8)
	c := w.Dim.NewColumn(geom.ChunkPos{X: 4, Z: -9})
	cells := new([Volume]uint16)
	var want [26][4][]uint16
	for i := 1; i <= 24; i++ {
		span := []int{1, 9, 100, 3000}[i%4]
		for n := range cells {
			cells[n] = uint16(r.IntN(span))
		}
		must(t, c.Fill(i, cells))
		want[i][0] = slices.Clone(cells[:])
		for n := range cells {
			cells[n] = uint16(r.IntN([]int{1, 3, 14, 90, 300}[i%5]))
		}
		must(t, c.FillBiomes(i, cells[:]))
		want[i][1] = slices.Clone(cells[:])
	}
	for i := range c.Sec {
		for l := Sky; l <= Glow; l++ {
			var levels Levels
			for n := range levels {
				levels[n] = uint8(r.Uint32())
			}
			must(t, c.SetLevels(l, i, &levels))
		}
	}
	c.BuildHeights()
	extra := nbt.NewCompound()
	im := NewImage(c, extra)
	must(t, w.Add(c))
	levels := make([][2]Levels, len(c.Sec))
	for i := range levels {
		levels[i] = [2]Levels{*c.Levels(Sky, i), *c.Levels(Glow, i)}
	}
	heights := slices.Clone(c.HeightWords(MotionBlocking))
	head := c.Sec[7]
	w.Remove(c.Pos)
	slots.Reclaim()
	if im.LightValid || im.Pos != (geom.ChunkPos{X: 4, Z: -9}) || im.NBT != extra || im.Sections() != 26 || im.Section(7).NonAir != head.NonAir {
		t.Fatal("image header")
	}
	if !slices.Equal(im.HeightWords(MotionBlocking), heights) {
		t.Fatal("height map")
	}
	for i := range im.Sections() {
		if *im.Levels(Sky, i) != levels[i][0] || *im.Levels(Glow, i) != levels[i][1] {
			t.Fatalf("light of section %d", i)
		}
		if want[i][0] == nil {
			continue
		}
		im.Blocks(i).Unpack(cells[:])
		if !slices.Equal(cells[:], want[i][0]) {
			t.Fatalf("blocks of section %d", i)
		}
		im.Biomes(i).Unpack(cells[:])
		if !slices.Equal(cells[:], want[i][1]) {
			t.Fatalf("biomes of section %d", i)
		}
	}
}

func TestImageWithUnfinishedLight(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	c.Relit()
	if !NewImage(c, nil).LightValid {
		t.Error("finished light is not valid")
	}
	c.Set(1, 2, 3, crop)
	if !NewImage(c, nil).LightValid {
		t.Error("a block without influence on light made it invalid")
	}
	c.Set(1, 2, 3, torch)
	if NewImage(c, nil).LightValid {
		t.Error("light is valid before a new torch shines")
	}
}

func TestHotPathsDoNotAllocate(t *testing.T) {
	w, slots := testWorld(t, 24)
	for x := range int32(4) {
		addColumn(t, w, x, 0)
	}
	r := seeded(9, 9)
	const n = 4096
	pos := make([]geom.BlockPos, n)
	states := make([]registry.State, n)
	for i := range pos {
		pos[i] = geom.BlockPos{X: r.Int32N(64), Y: r.Int32N(384) - 64, Z: r.Int32N(16)}
		states[i] = registry.State(r.IntN(400))
	}
	round := func() {
		for i, p := range pos {
			w.Set(p, states[i])
		}
		for i, p := range pos {
			if v, ok := w.Get(p); !ok || v > 400 {
				t.Fatal(i, v)
			}
		}
		for i, p := range pos {
			w.Set(p, states[n-1-i])
		}
		for _, c := range w.Changed() {
			c.Relit()
		}
		w.ClearChanges()
		slots.Reclaim()
	}
	round()
	round()
	if a := testing.AllocsPerRun(20, round); a != 0 {
		t.Fatalf("%v allocations for %d reads and %d writes", a, n, 2*n)
	}
	listed, err := NewDirectory(testFront(), slots)
	must(t, err)
	w.Publish(listed, 0)
	if a := testing.AllocsPerRun(20, round); a != 0 {
		t.Fatalf("%v allocations for %d writes that another process may see", a, 2*n)
	}
	if raceEnabled {
		return // sync.Pool drops entries at random then
	}
	c := w.Dim.NewColumn(geom.ChunkPos{})
	cells := new([Volume]uint16)
	for i := range cells {
		cells[i] = uint16(r.IntN(12))
	}
	if a := testing.AllocsPerRun(100, func() {
		must(t, c.Fill(3, cells))
		c.Compact()
		c.LightAt(Sky, 1, 2, 3)
		c.Biome(1, 2, 3)
		slots.Reclaim()
	}); a != 0 {
		t.Fatalf("%v allocations to fill a section", a)
	}
}

// TestParallelApply writes from several goroutines, each to its own columns, as the apply phase does.
func TestParallelApply(t *testing.T) {
	w, slots := testWorld(t, 24)
	const workers, side = 8, 4
	for x := range int32(workers * side) {
		for z := range int32(side) {
			addColumn(t, w, x, z)
		}
	}
	for tick := range 5 {
		var wg sync.WaitGroup
		for n := range workers {
			wg.Go(func() {
				r := rand.New(rand.NewPCG(uint64(tick), uint64(n)))
				for range 4000 {
					p := geom.BlockPos{X: int32(n*side*16 + r.IntN(side*16)), Y: r.Int32N(384) - 64, Z: r.Int32N(side * 16)}
					w.Set(p, registry.State(r.IntN(300)))
					if v, ok := w.Get(geom.BlockPos{X: p.X, Y: p.Y, Z: p.Z ^ 1}); !ok || v >= 300 {
						panic("bad read")
					}
				}
			})
		}
		wg.Wait()
		if n := len(w.Changed()); n != workers*side*side {
			t.Fatalf("%d columns changed", n)
		}
		w.ClearChanges()
		slots.Reclaim()
	}
	checkColumn(t, w.Column(geom.ChunkPos{X: 9, Z: 2}))
}

// TestFullArena checks that running out of memory fails the operation and changes nothing.
func TestFullArena(t *testing.T) {
	w, slots := testWorld(t, 24)
	c := w.Dim.NewColumn(geom.ChunkPos{})
	set := func(x, y, z int32, v registry.State) bool {
		before := c.Get(x, y, z)
		old, ok := c.Set(x, y, z, v)
		if old != before || !ok && c.Get(x, y, z) != before {
			t.Fatalf("set at %d,%d,%d returned %d %v", x, y, z, old, ok)
		}
		return ok
	}
	for i := range int32(16) {
		if !set(i, 0, 0, registry.State(i)) || !set(i&15, 16, i>>4, registry.State(i)) {
			t.Fatal("no memory at the start")
		}
	}
	for i := range int32(256) {
		if !set(i&15, 32, i>>4, registry.State(i)) {
			t.Fatal("no memory at the start")
		}
	}
	slots.Reclaim()
	slots.free = [Classes][]Ref{}
	slots.mem = slots.mem[:slots.next*8]
	c.Dirty = false
	rev := c.Rev
	if set(0, 1, 0, 16) || set(0, 33, 0, 256) || set(0, 48, 0, stone) || c.Dirty || c.Rev != rev {
		t.Fatal("wrote without memory")
	}
	if !set(0, 1, 0, 15) || !set(0, 33, 0, 255) || !set(0, 48, 0, air) {
		t.Fatal("a write that needs no memory failed")
	}
	cells := new([Volume]uint16)
	cells[0] = stone
	if c.Fill(5, cells) != ErrFull || c.FillBiomes(5, cells[:]) != ErrFull || c.SetLevels(Sky, 5, &Levels{1}) != ErrFull || c.SetBiome(0, 0, 0, 1) {
		t.Fatal("filled without memory")
	}
	if _, err := c.BeginLight(Glow, 5); err != ErrFull {
		t.Fatal("edited light without memory")
	}
	c.Compact()
	checkColumn(t, c)
	if c.FillBiomes(5, make([]uint16, 64)) == nil {
		t.Fatal("accepted biomes of another version")
	}
}

func benchWorld(b *testing.B) (*World, []geom.BlockPos) {
	w, _ := testWorld(b, 24)
	r := seeded(10, 10)
	cells := new([Volume]uint16)
	for x := range int32(8) {
		for z := range int32(8) {
			c := w.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			for i := 1; i <= 10; i++ {
				for n := range cells {
					cells[n] = uint16(r.IntN(9))
				}
				must(b, c.Fill(i, cells))
			}
			c.BuildHeights()
			must(b, w.Add(c))
		}
	}
	pos := make([]geom.BlockPos, 1<<10)
	at := geom.BlockPos{X: 60, Y: 40, Z: 60}
	for i := range pos {
		at.X += r.Int32N(3) - 1
		at.Y = min(max(at.Y+r.Int32N(3)-1, 32), 47)
		at.Z += r.Int32N(3) - 1
		pos[i] = at
	}
	return w, pos
}

func BenchmarkGet(b *testing.B) {
	w, pos := benchWorld(b)
	sum := registry.State(0)
	b.ReportAllocs()
	for b.Loop() {
		for _, p := range pos {
			v, _ := w.Get(p)
			sum += v
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(pos)), "ns/get")
}

func BenchmarkSet(b *testing.B) {
	w, pos := benchWorld(b)
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		for _, p := range pos {
			n++
			w.Set(p, registry.State(n%9))
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(pos)), "ns/set")
}

// BenchmarkSetListed is BenchmarkSet while another process may read the world.
func BenchmarkSetListed(b *testing.B) {
	w, pos := benchWorld(b)
	d, err := NewDirectory(testFront(), w.Dim.mem.slots)
	must(b, err)
	w.Publish(d, 0)
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		for _, p := range pos {
			n++
			w.Set(p, registry.State(n%9))
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(pos)), "ns/set")
}

func testFront() []byte {
	n := DirectorySize(1 << 20)
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(make([]uint64, n/8)))), n)
}

func BenchmarkSectionGet(b *testing.B) {
	w, pos := benchWorld(b)
	m := &w.Dim.mem
	s := &w.Column(geom.ChunkPos{X: 3, Z: 3}).Sec[7]
	sum := uint16(0)
	for b.Loop() {
		for _, p := range pos {
			sum += s.get(m, cell(p.X, p.Y, p.Z))
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(pos)), "ns/get")
}

func BenchmarkImage(b *testing.B) {
	w, _ := benchWorld(b)
	c := w.Column(geom.ChunkPos{})
	b.ReportAllocs()
	for b.Loop() {
		NewImage(c, nil)
	}
}

func BenchmarkBuildHeights(b *testing.B) {
	w, _ := benchWorld(b)
	c := w.Column(geom.ChunkPos{})
	b.ReportAllocs()
	for b.Loop() {
		c.BuildHeights()
	}
}

func TestReaderReadsTheSame(t *testing.T) {
	for _, kinds := range []int{1, 2, 9, 40, 300} {
		w, _ := testWorld(t, 24)
		r := seeded(3, uint64(kinds))
		for x := int32(-2); x < 2; x++ {
			for z := int32(-2); z < 2; z += 2 { // with gaps
				c := w.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})
				var cells [Volume]uint16
				for i := range cells {
					cells[i] = uint16(1 + r.IntN(kinds))
				}
				must(t, c.Fill(2, &cells)) // one without air
				must(t, w.Add(c))
			}
		}
		at := func() geom.BlockPos {
			return geom.BlockPos{X: r.Int32N(70) - 35, Y: w.Dim.MinY - 4 + r.Int32N(w.Dim.Height()+8), Z: r.Int32N(70) - 35}
		}
		for range 5000 {
			w.Set(at(), registry.State(r.IntN(kinds)))
		}
		reader, plain := ReaderOf(w), ReaderOf(struct{ Blocks }{w})
		for range 20_000 {
			p := at()
			want, there := w.Get(p)
			if got, ok := reader.Get(p); got != want || ok != there {
				t.Fatalf("read %d %v at %v, want %d %v", got, ok, p, want, there)
			}
			for _, reader := range []*Reader{&reader, &plain} {
				var row [16]registry.State
				most := 1 + r.Int32N(20)
				n, found := reader.Row(p, most, &row)
				if n < 1 || n > most {
					t.Fatalf("a row of %d blocks, want up to %d", n, most)
				}
				for i := range n {
					want, there := w.Get(geom.BlockPos{X: p.X + i, Y: p.Y, Z: p.Z})
					if there != (found != Missing) || found == Empty && want != 0 || found == Filled && row[i] != want {
						t.Fatalf("%d of the row at %v is %d and it is %d, want %d %v", i, p, row[i], found, want, there)
					}
				}
			}
		}
	}
}
