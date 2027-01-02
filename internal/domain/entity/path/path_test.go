package path_test

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

type scene struct {
	*entitytest.Blocks
	finder *path.Finder
}

func newScene() scene {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 4)
	b.Fill(-20, 63, -20, 20, 63, 20, "stone")
	return scene{b, path.NewTerrain(d).Finder(b, -64)}
}

func at(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: y, Z: z} }

func TestWays(t *testing.T) {
	thin, wide := path.Walks(0.6, 1.95), path.Walks(1.4, 0.9)
	opener, railed := thin, thin
	costs := path.Plain
	costs[path.WoodenDoor], railed.Rails = 0, true
	opener.Costs = &costs
	for _, c := range []struct {
		name  string
		build func(scene)
		who   path.Walker
		to    geom.BlockPos
		found bool
		steps int // 0 for any number
	}{
		{"straight on", func(scene) {}, thin, at(5, 64, 0), true, 5},
		{"diagonal", func(scene) {}, thin, at(5, 64, 5), true, 5},
		{"around a wall", func(s scene) { s.Fill(2, 64, -3, 2, 66, 3, "stone") }, thin, at(4, 64, 0), true, 0},
		{"no way out", func(s scene) { s.Fill(2, 64, -20, 2, 66, 20, "stone") }, thin, at(4, 64, 0), false, 0},
		{"up one block", func(s scene) { s.Fill(2, 64, -20, 9, 64, 20, "stone") }, thin, at(4, 65, 0), true, 4},
		{"up two blocks", func(s scene) { s.Fill(2, 64, -20, 9, 65, 20, "stone") }, thin, at(4, 66, 0), false, 0},
		{"over a slab", func(s scene) { s.Fill(2, 64, -20, 2, 64, 20, "oak_slab") }, thin, at(4, 64, 0), true, 4},
		{"over a fence", func(s scene) { s.Fill(2, 64, -20, 2, 64, 20, "oak_fence") }, thin, at(4, 64, 0), false, 0},
		{"below a low ceiling", func(s scene) { s.Fill(2, 65, -20, 2, 66, 20, "stone") }, thin, at(4, 64, 0), false, 0},
		{"a flat one below a low ceiling", func(s scene) { s.Fill(2, 65, -20, 2, 66, 20, "stone") }, path.Walks(0.6, 0.9), at(4, 64, 0), true, 4},
		{"through a gap", func(s scene) { s.Fill(2, 64, -20, 2, 66, 20, "stone"); s.Fill(2, 64, 0, 2, 66, 0, "air") }, thin, at(4, 64, 0), true, 4},
		{"too wide for a gap", func(s scene) { s.Fill(2, 64, -20, 2, 66, 20, "stone"); s.Fill(2, 64, 0, 2, 66, 0, "air") }, wide, at(4, 64, 0), false, 0},
		{"a wide one through a wide gap", func(s scene) { s.Fill(2, 64, -20, 2, 66, 20, "stone"); s.Fill(2, 64, 0, 2, 66, 1, "air") }, wide, at(4, 64, 0), true, 4},
		{"across a hole", func(s scene) { s.Fill(2, 60, -20, 2, 63, 20, "air") }, thin, at(4, 64, 0), false, 0},
		{"down and up again", func(s scene) { s.Fill(2, 62, -20, 3, 62, 20, "stone"); s.Fill(2, 63, -20, 3, 63, 20, "air") }, thin, at(5, 64, 0), true, 5},
		{"through lava", func(s scene) { s.Fill(2, 63, -20, 3, 63, 20, "lava"); s.Fill(2, 62, -20, 3, 62, 20, "stone") }, thin, at(5, 64, 0), false, 0},
		{"around cacti", func(s scene) { s.Fill(2, 64, -4, 2, 64, 4, "cactus") }, thin, at(4, 64, 0), true, 0},
		{"through a closed door", func(s scene) {
			s.Fill(2, 64, -20, 2, 66, 20, "stone")
			s.Fill(2, 64, 0, 2, 65, 0, "oak_door[open=false]")
		}, thin, at(4, 64, 0), false, 0},
		{"opens doors", func(s scene) {
			s.Fill(2, 64, -20, 2, 66, 20, "stone")
			s.Fill(2, 64, 0, 2, 65, 0, "oak_door[open=false]")
		}, opener, at(4, 64, 0), true, 4},
		{"through an open door", func(s scene) {
			s.Fill(2, 64, -20, 2, 66, 20, "stone")
			s.Fill(2, 64, 0, 2, 65, 0, "oak_door[open=true]")
		}, thin, at(4, 64, 0), true, 4},
		{"over rails", func(s scene) { s.Fill(2, 64, -20, 2, 64, 20, "rail") }, thin, at(4, 64, 0), false, 0},
		{"around rails", func(s scene) { s.Fill(2, 64, -3, 2, 64, 3, "rail") }, thin, at(4, 64, 0), true, 10},
		{"over rails from other rails", func(s scene) { s.Fill(2, 64, -20, 2, 64, 20, "rail") }, railed, at(4, 64, 0), true, 4},
		{"over sunken rails", func(s scene) { s.Fill(2, 62, -20, 2, 62, 20, "stone"); s.Fill(2, 63, -20, 2, 63, 20, "rail") }, thin, at(4, 64, 0), true, 4},
		{"across water", func(s scene) { s.Fill(2, 63, -20, 3, 63, 20, "water"); s.Fill(2, 62, -20, 3, 62, 20, "stone") }, thin, at(5, 64, 0), true, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newScene()
			c.build(s)
			way, found := s.finder.Find(nil, &c.who, at(0, 64, 0), c.to, 0, 60, 4000)
			if found != c.found || c.steps > 0 && len(way) != c.steps {
				t.Fatalf("found %v in %d steps %v, want %v in %d", found, len(way), way, c.found, c.steps)
			}
			s.check(t, &c.who, at(0, 64, 0), way)
		})
	}
}

// TestSinking has the ways of an iron golem and a zombie on Paper through water that is two blocks deep, on stone and above a cave.
func TestSinking(t *testing.T) {
	for _, who := range []path.Walker{path.Walks(1.4, 2.7), path.Walks(0.6, 1.95)} {
		for _, below := range []string{"stone", "air"} {
			for _, swims := range []bool{true, false} {
				s := newScene()
				s.Fill(-20, 60, -20, 20, 62, 20, "stone")
				s.Fill(2, 62, -20, 8, 63, 20, "water")
				s.Fill(2, 61, -20, 8, 61, 20, below)
				deep, want := at(5, 62, 0), int32(62)
				if who.Swims = swims; swims {
					deep, want = at(5, 63, 0), 63
				}
				way, found := s.finder.Find(nil, &who, at(0, 64, 0), deep, 0, 60, 4000)
				if !found || len(way) != 5 || way[3].Y != want || way[4].Y != want {
					t.Errorf("one that swims %v, above %s: found %v %v", swims, below, found, way)
				}
				for from, to := range map[geom.BlockPos]geom.BlockPos{at(5, 63, 0): at(5, 62, 0), at(5, 62, 0): at(5, 62, 0), at(0, 64, 0): at(0, 64, 0)} {
					if bed := s.finder.Bed(from); bed != to {
						t.Errorf("below %v is %v", from, bed)
					}
				}
			}
		}
	}
}

// TestPowderSnow: most walk onto powder snow as onto any ground, but nobody climbs it, and some stay away.
func TestPowderSnow(t *testing.T) {
	who := path.Walks(0.6, 1.95)
	wary, costs := who, path.Plain
	costs[path.OnSnow] = -1
	wary.Costs = &costs
	for _, c := range []struct {
		name  string
		y     int32
		who   path.Walker
		found bool
	}{{"onto it", 63, who, true}, {"up onto it", 64, who, false}, {"with the fear of a goat", 63, wary, false}} {
		s := newScene()
		s.Fill(2, c.y, -20, 3, c.y, 20, "powder_snow")
		if way, found := s.finder.Find(nil, &c.who, at(0, 64, 0), at(5, 64, 0), 0, 60, 4000); found != c.found || found && len(way) != 5 {
			t.Errorf("%s: found %v in the steps %v, want %v", c.name, found, way, c.found)
		}
	}
}

// check looks whether a way has no step that somebody cannot take.
func (s scene) check(t *testing.T, who *path.Walker, from geom.BlockPos, way []geom.BlockPos) {
	t.Helper()
	for _, p := range way {
		dx, dy, dz := p.X-from.X, p.Y-from.Y, p.Z-from.Z
		if dx*dx > 1 || dz*dz > 1 || dy > 1 || dy < -who.Drop || p == from {
			t.Fatalf("a step from %v to %v in %v", from, p, way)
		}
		if state, _ := s.Get(p); who.Costs == &path.Plain && len(s.Data.Shapes[s.Data.States[state].Collision]) > 0 && s.Data.BlockOf(state).Class != "DoorBlock" {
			t.Fatalf("walks into the block at %v in %v", p, way)
		}
		from = p
	}
}

// TestSlants compares fliers that go up and to a side at once with those that cannot.
func TestSlants(t *testing.T) {
	for _, slants := range []bool{false, true} {
		s, who := newScene(), path.Walks(0.9, 3.5)
		who.Free, who.Slants, who.Costs = true, slants, &path.Airy
		way, found := s.finder.Find(nil, &who, at(0, 70, 0), at(6, 76, 6), 0, 60, 4000)
		want := 12
		if slants {
			want = 6
		}
		if !found || len(way) != want {
			t.Errorf("slants %t: found %t in %d steps %v, want %d", slants, found, len(way), way, want)
		}
	}
	s, who := newScene(), path.Walks(0.9, 0.9)
	who.Free, who.Slants, who.Costs = true, true, &path.Airy
	s.Fill(1, 64, 0, 1, 64, 0, "stone")
	s.Fill(0, 65, 1, 0, 65, 1, "stone")
	way, _ := s.finder.Find(nil, &who, at(0, 64, 0), at(1, 65, 1), 0, 60, 4000)
	if len(way) < 2 {
		t.Errorf("%v goes through a corner", way)
	}
}

func TestDetours(t *testing.T) {
	s := newScene()
	s.Fill(2, 63, -3, 2, 63, 20, "water")
	s.Fill(2, 62, -3, 2, 62, 20, "stone")
	who := path.Walks(0.6, 1.95)
	way, found := s.finder.Find(nil, &who, at(0, 64, 0), at(4, 64, 0), 0, 60, 4000)
	if !found || slices.ContainsFunc(way, func(p geom.BlockPos) bool { return p.Y == 63 }) {
		t.Errorf("does not walk around the water: %v", way)
	}
	s.Fill(-20, 63, -20, 20, 63, 20, "stone")
	s.Fill(1, 64, -1, 3, 64, 1, "fire")
	if way, found = s.finder.Find(nil, &who, at(0, 64, 0), at(5, 64, 0), 0, 60, 4000); !found {
		t.Error("no way around a fire")
	}
	for _, p := range way {
		if state, _ := s.Get(p); s.Data.BlockOf(state).Class == "FireBlock" {
			t.Errorf("walks through the fire: %v", way)
		}
	}
}

// TestDives has a goal four blocks higher and eight away. Straight ahead is better than up for four blocks, then both are as good.
func TestDives(t *testing.T) {
	s := newScene()
	s.Fill(-2, 70, -2, 12, 80, 2, "water")
	who := path.Walks(0.8, 0.9)
	who.Free, who.Costs = true, &path.Wet
	for _, dives := range []bool{false, true} {
		who.Dives = dives
		way, found := s.finder.Find(nil, &who, at(0, 72, 0), at(8, 76, 0), 0, 60, 4000)
		if !found || len(way) != 12 || way[3] != at(4, 72, 0) {
			t.Fatalf("the way is %v, %v", way, found)
		}
		want := at(5, 72, 0)
		if dives {
			want = at(4, 73, 0)
		}
		if way[4] != want {
			t.Errorf("one that dives: %v, goes on to %v, not %v", dives, way[4], want)
		}
	}
}

// TestSurfaces has a goal high above a shallow pool, for a dolphin and for a fish.
func TestSurfaces(t *testing.T) {
	s := newScene()
	s.Fill(-2, 64, -2, 8, 64, 2, "water")
	who := path.Walks(0.9, 0.6)
	who.Free, who.Costs = true, &path.Wet
	for _, surfaces := range []bool{false, true} {
		who.Surfaces = surfaces
		want := at(5, 64, 0)
		if surfaces {
			want = at(5, 65, 0)
		}
		way, found := s.finder.Find(nil, &who, at(0, 64, 0), at(5, 70, 0), 0, 60, 4000)
		if found || len(way) == 0 || way[len(way)-1] != want {
			t.Fatalf("a way below a goal in the air: %v, %v", way, found)
		}
		for _, p := range way[:len(way)-1] {
			if p.Y != 64 {
				t.Errorf("it leaves the water before the end: %v", way)
			}
		}
	}
}

func TestEndsClose(t *testing.T) {
	s := newScene()
	s.Fill(6, 64, -20, 6, 66, 20, "stone")
	who := path.Walks(0.6, 1.95)
	way, found := s.finder.Find(nil, &who, at(0, 64, 0), at(9, 64, 0), 1, 60, 4000)
	if found || len(way) == 0 || way[len(way)-1] != at(5, 64, 0) {
		t.Errorf("the way to a place behind a wall is %v, %v", way, found)
	}
	if way, found = s.finder.Find(way[:0], &who, at(0, 64, 0), at(5, 64, 0), 2, 60, 4000); !found || len(way) != 3 {
		t.Errorf("a way that may end 2 blocks before is %v, %v", way, found)
	}
	if way, _ = s.finder.Find(way[:0], &who, at(0, 64, 0), at(-9, 64, 0), 0, 4, 4000); len(way) != 3 {
		t.Errorf("a way below 4 blocks is %v", way)
	}
	if way, found = s.finder.Find(way[:0], &who, at(1000, 64, 0), at(1005, 64, 0), 0, 60, 4000); found || len(way) != 0 {
		t.Errorf("a way in unloaded chunks: %v", way)
	}
}

// TestFindsWhatThereIs compares the finder with plain floods over random ground: one that never cuts corners must not find
// more, and one that always does not less.
func TestFindsWhatThereIs(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	who := path.Walks(0.6, 1.95)
	reached := 0
	for range 150 {
		s := newScene()
		for range 520 {
			x, z := r.Int32N(24)-12, r.Int32N(24)-12
			s.Fill(x, 64, z, x, 64+r.Int32N(3), z, []string{"stone", "stone", "oak_slab", "oak_fence"}[r.IntN(4)])
		}
		s.Fill(-13, 64, -13, 13, 69, -13, "stone")
		s.Fill(-13, 64, 13, 13, 69, 13, "stone")
		s.Fill(-13, 64, -13, -13, 69, 13, "stone")
		s.Fill(13, 64, -13, 13, 69, 13, "stone")
		s.Fill(0, 64, 0, 0, 69, 0, "air")
		goal := at(9, 64, 9)
		s.Fill(9, 64, 9, 9, 69, 9, "air")
		way, found := s.finder.Find(nil, &who, at(0, 64, 0), goal, 0, 1000, 1<<20)
		s.check(t, &who, at(0, 64, 0), way)
		if least, most := s.flood(at(0, 64, 0), goal, ways[:4]), s.flood(at(0, 64, 0), goal, ways[:]); least && !found || found && !most {
			t.Fatalf("found %v, the floods say %v and %v", found, least, most)
		}
		if found {
			reached++
		}
	}
	if reached < 20 || reached > 145 {
		t.Errorf("%d of 150 goals were reached, that is no good test", reached)
	}
}

var ways = [8][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}

// flood walks everywhere with the given steps.
func (s scene) flood(from, to geom.BlockPos, steps [][2]int32) bool {
	top := func(p geom.BlockPos) float64 {
		state, _ := s.Get(p)
		h := 0.0
		for _, b := range s.Data.Shapes[s.Data.States[state].Collision] {
			h = max(h, b.Max.Y)
		}
		return h
	}
	free := func(p geom.BlockPos) bool { return top(p) == 0 && top(at(p.X, p.Y+1, p.Z)) == 0 }
	stands := func(p geom.BlockPos) bool { return free(p) && top(at(p.X, p.Y-1, p.Z)) > 0 }
	seen := map[geom.BlockPos]bool{from: true}
	for list := []geom.BlockPos{from}; len(list) > 0; list = list[1:] {
		p := list[0]
		if p == to {
			return true
		}
		floor := float64(p.Y-1) + top(at(p.X, p.Y-1, p.Z))
		for _, w := range steps {
			if w[0] != 0 && w[1] != 0 && !(free(at(p.X+w[0], p.Y, p.Z)) && free(at(p.X, p.Y, p.Z+w[1]))) {
				continue
			}
			for dy := int32(1); dy >= -3; dy-- {
				q := at(p.X+w[0], p.Y+dy, p.Z+w[1])
				if dy == 1 && !free(at(p.X, p.Y+1, p.Z)) {
					continue
				}
				if fence, _ := s.Get(at(q.X, q.Y-1, q.Z)); dy == 1 && s.Data.BlockOf(fence).Class == "FenceBlock" {
					break
				}
				if stands(q) {
					if h := float64(q.Y-1) + top(at(q.X, q.Y-1, q.Z)); h-floor <= 1.125 && !seen[q] {
						seen[q] = true
						list = append(list, q)
					}
					break
				}
				if dy <= 0 && !free(q) {
					break
				}
			}
		}
	}
	return false
}

func TestKinds(t *testing.T) {
	d := entitytest.New()
	terrain := path.NewTerrain(d)
	for name, want := range map[string]path.Kind{
		"air": path.Open, "stone": path.Blocked, "oak_fence": path.Fence, "water": path.Water, "water[level=3]": path.Water, "lava": path.Lava, "fire": path.Fire,
		"cactus": path.Thorns, "oak_door[open=true]": path.OpenDoor, "oak_door[open=false]": path.WoodenDoor, "rail": path.Rail, "powder_snow": path.Snow,
		"honey_block": path.Sticky, "oak_leaves": path.Leaves, "short_grass": path.Open, "ladder": path.Open, "magma_block": path.Fire,
	} {
		s, err := d.ParseState(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := terrain.Kind(s); got != want {
			t.Errorf("%s is %d, want %d", name, got, want)
		}
	}
	if top := terrain.Top(d.Blocks[d.ID("minecraft:block", "minecraft:oak_fence")].Default); top != 1.5 {
		t.Errorf("the top of a fence is at %v", top)
	}
}

func TestFindingDoesNotAllocate(t *testing.T) {
	s := newScene()
	s.Fill(2, 64, -6, 2, 66, 6, "stone")
	who := path.Walks(0.6, 1.95)
	var way []geom.BlockPos
	for range 3 {
		way, _ = s.finder.Find(way[:0], &who, at(0, 64, 0), at(5, 64, 0), 0, 60, 4000)
	}
	if n := testing.AllocsPerRun(50, func() { way, _ = s.finder.Find(way[:0], &who, at(0, 64, 0), at(5, 64, 0), 0, 60, 4000) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func benchFind(b *testing.B, to geom.BlockPos, visits int) {
	s := newScene()
	s.Fill(6, 64, -20, 6, 66, 12, "stone")
	who := path.Walks(0.6, 1.95)
	var way []geom.BlockPos
	for b.Loop() {
		way, _ = s.finder.Find(way[:0], &who, at(0, 64, 0), to, 0, 16, visits)
	}
	b.ReportMetric(float64(len(way)), "steps")
}

func BenchmarkStroll(b *testing.B)      { benchFind(b, at(-7, 64, 5), 256) }
func BenchmarkUnreachable(b *testing.B) { benchFind(b, at(10, 64, 0), 256) }

// unknown hides from a finder that its blocks are those of a world, so that it looks at every block.
type unknown struct{ world.Blocks }

// A finder that knows what the sections around hold says the same about every place as one that looks at each block,
// also right after blocks have changed.
func TestSectionsTellWhatIsAround(t *testing.T) {
	d := entitytest.New()
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	slots, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer slots.Close()
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -16, Sections: 3}
	if err := dim.Bind(slots, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	for x := int32(-1); x <= 0; x++ {
		for z := int32(-1); z <= 0; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				t.Fatal(err)
			}
		}
	}
	state := func(name string) registry.State {
		s, err := d.ParseState(name)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	var usual, minded, many []registry.State
	for _, name := range []string{"air", "air", "air", "stone", "stone", "oak_slab", "oak_fence"} {
		usual = append(usual, state(name))
	}
	for _, name := range []string{"water", "lava", "cactus", "fire", "magma_block", "sweet_berry_bush"} {
		minded = append(minded, state(name))
	}
	for s := range d.States {
		many = append(many, registry.State(s))
	}
	terrain := path.NewTerrain(d)
	quick, slow := terrain.Finder(w, dim.MinY), terrain.Finder(unknown{w}, dim.MinY)
	r := rand.New(rand.NewPCG(3, 4))
	spot := func() geom.BlockPos { return at(r.Int32N(40)-20, r.Int32N(56)-20, r.Int32N(40)-20) }
	kinds := map[path.Kind]int{}
	compare := func(round int, p geom.BlockPos) {
		got, want := quick.Kind(p), slow.Kind(p)
		if got != want {
			t.Fatalf("round %d: the place %v is of kind %d, a look at every block says %d", round, p, got, want)
		}
		kinds[got]++
	}
	const each = 20 // rounds in the same land
	for round := range 24 * each {
		harm := minded[round/each%len(minded)] // the only thing to mind in this land
		if round%each == 0 {
			for x := int32(-16); x < 16; x++ {
				for z := int32(-16); z < 16; z++ {
					for y := dim.MinY; y < dim.MinY+dim.Height(); y++ {
						s := usual[r.IntN(len(usual))]
						if y > 8 && r.IntN(3) > 0 {
							s = usual[0]
						}
						w.Set(at(x, y, z), s)
					}
				}
			}
			if round/each%8 == 5 { // more kinds of blocks in a section than its short list has room for
				for i, s := range many {
					w.Set(at(-16+int32(i&15), 20+int32(i>>8), -16+int32(i>>4&15)), s)
				}
			}
			for c := range w.All() {
				c.Compact() // or the sections would remember what the last land had
			}
		}
		for range 300 {
			compare(round, spot())
		}
		for range 1 + r.IntN(2) {
			p := spot()
			w.Set(p, harm)
			for dx := int32(-1); dx <= 1; dx++ {
				for dy := int32(-1); dy <= 2; dy++ {
					for dz := int32(-1); dz <= 1; dz++ {
						compare(round, at(p.X+dx, p.Y+dy, p.Z+dz))
					}
				}
			}
			if r.IntN(2) == 0 {
				w.Set(p, usual[0])
				compare(round, at(p.X, p.Y+1, p.Z))
			}
		}
		if round%7 == 0 {
			quick.Forget()
		}
	}
	for _, k := range []path.Kind{path.Open, path.Walkable, path.Blocked, path.NearWater, path.NearFire, path.NearThorns} {
		if kinds[k] < 50 {
			t.Errorf("only %d places of kind %d were looked at: %v", kinds[k], k, kinds)
		}
	}
}

func BenchmarkStrollOnLand(b *testing.B) {
	d := entitytest.New()
	states, err := world.NewStates(d)
	if err != nil {
		b.Fatal(err)
	}
	slots, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer slots.Close()
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24}
	if err := dim.Bind(slots, states); err != nil {
		b.Fatal(err)
	}
	w := world.New(dim)
	for x := int32(-2); x < 2; x++ {
		for z := int32(-2); z < 2; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				b.Fatal(err)
			}
		}
	}
	stone, _ := d.ParseState("stone")
	for x := int32(-32); x < 32; x++ {
		for z := int32(-32); z < 32; z++ {
			w.Set(at(x, 63, z), stone)
			if (x*7+z*13)%11 == 0 {
				w.Set(at(x, 64, z), stone)
			}
		}
	}
	water, _ := d.ParseState("water")
	for _, c := range []struct {
		name   string
		blocks world.Blocks
		pond   bool
	}{{"sections", w, false}, {"blocks", unknown{w}, false}, {"sections, with ponds", w, true}, {"blocks, with ponds", unknown{w}, true}} {
		if c.pond { // off the way, but in every section that it leads through
			for x := int32(-2); x < 2; x++ {
				for z := int32(-2); z < 2; z++ {
					w.Set(at(x*16+15, 70, z*16+15), water)
				}
			}
		}
		b.Run(c.name, func(b *testing.B) {
			finder := path.NewTerrain(d).Finder(c.blocks, dim.MinY)
			who := path.Walks(0.6, 1.95)
			var way []geom.BlockPos
			b.ReportAllocs()
			for b.Loop() {
				way, _ = finder.Find(way[:0], &who, at(1, 64, 1), at(-20, 64, 17), 0, 60, 256)
			}
		})
	}
}

// A finder remembers the sections of a few chunks only. Those of many chunks that have changed equally often, and of which
// every third one has water, must not be taken for each other.
func TestSectionsOfManyChunks(t *testing.T) {
	d := entitytest.New()
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	slots, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer slots.Close()
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: 0, Sections: 2}
	if err := dim.Bind(slots, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	stone, _ := d.ParseState("stone")
	water, _ := d.ParseState("water")
	const chunks = 400
	for x := int32(0); x < chunks; x++ {
		if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: x % 7})); err != nil {
			t.Fatal(err)
		}
		low := at(x*16, 0, x%7*16)
		for dx := int32(4); dx < 12; dx++ {
			for dz := int32(4); dz < 12; dz++ {
				w.Set(at(low.X+dx, 3, low.Z+dz), stone)
			}
		}
		if x%3 == 0 {
			w.Set(at(low.X+8, 4, low.Z+8), water)
		} else {
			w.Set(at(low.X+8, 4, low.Z+8), stone) // so that it has changed as often
		}
	}
	terrain := path.NewTerrain(d)
	quick, slow := terrain.Finder(w, dim.MinY), terrain.Finder(unknown{w}, dim.MinY)
	r := rand.New(rand.NewPCG(6, 7))
	wet, dry := 0, 0
	for range 20000 {
		x := r.Int32N(chunks)
		p := at(x*16+5+r.Int32N(6), 4, x%7*16+5+r.Int32N(6))
		got, want := quick.Kind(p), slow.Kind(p)
		if got != want {
			t.Fatalf("the place %v is of kind %d, a look at every block says %d", p, got, want)
		}
		switch got {
		case path.NearWater:
			wet++
		case path.Walkable:
			dry++
		}
	}
	if wet < 1000 || dry < 1000 {
		t.Errorf("%d places beside water and %d on dry land were looked at, that is no good test", wet, dry)
	}
}

// Measured with husks that had to choose between two holes in a wall.
func TestTagsTellKinds(t *testing.T) {
	d := entitytest.New()
	names := [...]key.Key{"powder_snow", "damaging", "sticky", "rails"}
	members := map[key.Key][]registry.ID{}
	for i, name := range []string{"oak_leaves", "short_grass", "stone", "ladder"} {
		id := d.ID("minecraft:block", key.MC(name))
		if id == registry.None {
			t.Fatal(name)
		}
		members["minecraft:pathfinding/"+names[i]] = []registry.ID{id}
	}
	for _, own := range []bool{true, false} {
		d := entitytest.New()
		all := maps.Clone(d.Tags)
		all["minecraft:block"] = maps.Clone(all["minecraft:block"])
		maps.Copy(all["minecraft:block"], members)
		if own {
			d.Tags = all
		}
		terrain := path.NewTerrain(d.With(&registry.Fresh{Tags: all}))
		for name, want := range map[string][2]path.Kind{
			"oak_leaves": {path.Leaves, path.Snow}, "short_grass": {path.Open, path.Thorns}, "stone": {path.Blocked, path.Sticky}, "ladder": {path.Open, path.Rail},
			"powder_snow": {path.Snow, path.Open}, "cactus": {path.Thorns, path.Blocked}, "honey_block": {path.Sticky, path.Open}, "rail": {path.Rail, path.Open},
		} {
			s, err := d.ParseState(name)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := terrain.Kind(s), want[map[bool]int{true: 1}[own]]; got != want {
				t.Errorf("the version has the tags: %v, %s is %d, want %d", own, name, got, want)
			}
		}
	}
}
