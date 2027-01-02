package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

func otherLevel(s *scene) *level {
	other := sceneOf(s.t, s.data, "minecraft:the_nether")
	other.l.Index = 1
	s.b.AddLevel(other.l.Level, other.l.world)
	return s.b.of(other.l.Level)
}

func TestFireSources(t *testing.T) {
	// In the spread box a block can feed several spots. Also check
	// sources outside the box and those directly above or below it.
	masks := map[pos]uint64{}
	for _, src := range fireSources {
		if _, ok := masks[src.at]; ok {
			t.Fatal("duplicate fuel location", src.at)
		}
		masks[src.at] = src.spots
	}
	for i, at := range &fireSpots {
		for side := geom.Down; side <= geom.East; side++ {
			p := block.Next(at, side)
			bit := uint64(1) << i
			if masks[p]&bit == 0 {
				t.Fatal("missing neighbour of", at, p)
			}
			masks[p] &^= bit
		}
	}
	for p, extra := range masks {
		if extra != 0 {
			t.Fatal("unrelated fuel at", p)
		}
	}
}

func TestRegionComponents(t *testing.T) {
	s := newScene(t)
	l, other := s.l, otherLevel(s)
	a := &s.b.survey
	for _, x := range []int32{8, 24, 40, -8, 0, 47} {
		l.askRegion(p3(x, 1, 8), 0, checkCoral, 1)
	}
	other.askRegion(p3(8, 1, 8), 0, checkCoral, 1)
	if len(a.jobs) != 5 {
		t.Fatal("a job crossed the region boundary or read an unloaded chunk")
	}
	// Join two existing components with a read across a chunk edge.
	bridge := p3(15, 1, 8)
	l.askRegion(bridge, 0, checkCoral, 1)
	a.split()
	if len(a.parts) != 4 || a.parts[0].chunks != 3 {
		t.Fatalf("wrong components %v", a.parts)
	}
	if l.surveyed(bridge, 0, checkCoral) == nil {
		t.Fatal("no result for the bridge")
	}
	l.world.Set(p3(16, 1, 8), s.state("stone"))
	if l.surveyed(bridge, 0, checkCoral) != nil || l.surveyed(p3(8, 1, 8), 0, checkCoral) == nil {
		t.Fatal("did not invalidate exactly the jobs reading the changed column")
	}
	at := p3(8, 1, 8)
	l.world.Remove(at.Chunk())
	if err := l.world.Add(l.Dim.NewColumn(at.Chunk())); err != nil {
		t.Fatal(err)
	}
	if l.surveyed(at, 0, checkCoral) != nil || other.surveyed(at, 0, checkCoral) == nil {
		t.Fatal("results survived a reload or affected the other dimension")
	}
	a.clear()
	if other.surveyed(at, 0, checkCoral) != nil {
		t.Fatal("retained a result across turns")
	}
}

func TestBoundedSearches(t *testing.T) {
	a := survey{flows: make([]flow, 32), parts: make([]component, 40), jobs: make([]job, 2048)}
	if got := a.batches(); got != 8 {
		t.Errorf("got %d concurrent searches for a burst", got)
	}
	a.jobs = a.jobs[:192]
	if got := a.batches(); got != 3 {
		t.Errorf("got %d concurrent searches for a smaller set", got)
	}
	a.flows = a.flows[:2]
	if got := a.batches(); got != 2 {
		t.Errorf("exceeded the available workers with %d batches", got)
	}
}

func TestChangingLayers(t *testing.T) {
	s := newScene(t)
	l := s.l
	p := p3(-17, -1, -17)
	plot, beam := block.Add(p, 0, 8, 0), block.Add(p, 0, 16, 0)
	l.askRegion(p, 0, checkFluid, 5)
	l.askRegion(plot, 0, checkWater, waterReach)
	l.askRegion(beam, 0, checkBeacon, beaconLayers)
	if l.planned.len != 3 {
		t.Fatal("missing searches")
	}
	stone := s.state("stone")
	// The change is across a chunk boundary and crosses from bit 63 to 0.
	l.set(block.Add(p, 1, 1, 0), stone, rigid)
	if l.plannedAt(p) != nil || l.plannedAt(plot) == nil || l.plannedAt(beam) != nil {
		t.Fatal("missed a neighbouring layer or invalidated an independent one")
	}
	l.world.Set(block.Add(p, 1, 4, 0), stone)
	l.set(block.Add(p, 1, 3, 0), stone, rigid)
	if l.plannedAt(plot) != nil {
		t.Fatal("an ordinary block change concealed a direct world edit")
	}
}

func TestStructureTurns(t *testing.T) {
	s := newScene(t)
	l := s.l
	for i := range int32(160) {
		p := p3(4+i%8-32*(i/64%2), 5+2*(i/128), 4+i/8%8)
		s.put(p, [...]string{"conduit", "beacon", "furnace"}[i%3])
	}
	// Remove slots from two groups while the first group stays put.
	for _, i := range []int{66, 88, 100, 125, 145} {
		s.put(l.tickers[i].at, "air")
	}
	l.world.Time++
	l.runTickers()
	if len(l.tickers) != 155 {
		t.Fatal("did not compact the ticker list")
	}
	for now := int64(-40); now <= 40; now++ {
		l.world.Time = now
		l.surveyEntities()
		for _, x := range l.tickers {
			want := false
			switch x.entity.Data.(type) {
			case *beacon:
				want = now%beaconEvery == 0
			case *conduit:
				want = (now+int64(x.at.X)+int64(x.at.Z))%conduitEvery == 0
			}
			if (l.plannedAt(x.at) != nil) != want {
				t.Fatalf("wrong turn for %v at %d", x.at, now)
			}
		}
		s.b.survey.clear()
	}
}

func TestRegionalWater(t *testing.T) {
	s := newScene(t)
	l, a := s.l, &s.b.survey
	p := p3(14, 1, 6) // the search spans two columns
	q := block.Add(p, 4, 1, 4)
	s.raw(p, "farmland")
	plan := func() {
		a.clear()
		l.askRegion(p, l.get(p), checkWater, waterReach)
		if len(a.jobs) != 1 {
			t.Fatal("missing search")
		}
		a.jobs[0].compute(l, nil)
	}
	plan()
	if l.irrigated(p) {
		t.Fatal("dry plot reported wet")
	}
	s.raw(q, "water")
	if !l.irrigated(p) {
		t.Fatal("a neighbouring column gained water")
	}
	plan()
	s.raw(block.Next(p, geom.North), "farmland")
	if !l.irrigated(p) {
		t.Fatal("a different plot changed")
	}
	s.raw(q, "stone")
	if l.irrigated(p) {
		t.Fatal("the water was removed")
	}
	s.raw(block.Next(q, geom.West), "water")
	if !l.irrigated(p) {
		t.Fatal("lost a second source")
	}
	plan()
	l.world.Remove(q.Chunk())
	if l.irrigated(p) {
		t.Fatal("the wet column was unloaded")
	}
}

type flowCall struct {
	level    int16
	from, to pos
}

type divert struct {
	Quiet
	calls []flowCall
	other *level
	water state
}

func (d *divert) Flowing(at Place, to pos, _ geom.Face) bool {
	if len(d.calls) == 0 {
		// Change the route of an existing source in a later dimension
		// and schedule one more tick there.
		d.other.world.Set(p3(8, 0, 8), block.Air)
		p := p3(10, 2, 10)
		d.other.world.Set(p, d.water)
		d.other.world.FluidTicks.Schedule(p, d.other.b.table.Fluid(d.water).Fluid, 0, -1)
	}
	d.calls = append(d.calls, flowCall{at.Level.Index, at.Pos, to})
	return false
}

func TestSurveyedFlowOrder(t *testing.T) {
	run := func(workers int) []flowCall {
		d := &divert{}
		s := newScene(t, func(e *Env) { e.Listener = d })
		d.water, d.other = s.state("water"), otherLevel(s)
		for _, l := range []*level{s.l, d.other} {
			for x := int32(-size); x < size; x++ {
				for z := int32(-size); z < size; z++ {
					p := p3(x*16+8, 1, z*16+8)
					l.world.Set(block.Next(p, geom.Down), s.state("stone"))
					l.world.Set(p, d.water)
					l.world.FluidTicks.Schedule(p, l.b.table.Fluid(d.water).Fluid, 0, 0)
				}
			}
		}
		b := s.b
		b.survey.flows = make([]flow, workers)
		sys := surveyed{system{"fluid ticks", b.runFluidTicks}, b, perLevel((*level).surveyFluids)}
		step := &tick.Tick{}
		b.hot = Levels
		if sys.Items(step) != 0 {
			t.Fatal("ran with listeners")
		}
		b.hot = 0
		if sys.Items(&tick.Tick{Still: true}) != 0 {
			t.Fatal("ran while frozen")
		}
		n := sys.Items(step)
		if workers > 1 {
			if parts := len(b.survey.parts); parts != 2*size*size*4 || n != 2 {
				t.Fatalf("got %d independent components in %d batches", parts, n)
			}
			pool := work.NewPool(workers)
			defer pool.Close()
			pool.Do(n, workers, func(w, i int) { sys.Ahead(step, w, i) })
		}
		if len(d.calls) != 0 {
			t.Fatal("a worker fired a listener")
		}
		sys.Run(step)
		return d.calls
	}
	want := run(1)
	for _, c := range []flowCall{{1, p3(8, 1, 8), p3(8, 0, 8)}, {1, p3(10, 2, 10), p3(10, 1, 10)}} {
		if !slices.Contains(want, c) {
			t.Fatal("missing change in the later dimension", c)
		}
	}
	for _, workers := range []int{2, 4, 8} {
		if got := run(workers); !slices.Equal(got, want) {
			t.Fatalf("flow events changed with %d workers, got %d, want %d", workers, len(got), len(want))
		}
	}
}

type addFuel struct {
	Quiet
	s     *scene
	calls []pos
}

func (f *addFuel) Igniting(at Place, _ Spark, _ *entity.Entity, from pos) bool {
	// Cancel the first ignition but put fuel beside a later candidate.
	if len(f.calls) == 0 {
		f.s.raw(block.Add(from, 2, -1, 1), "oak_planks")
	}
	f.calls = append(f.calls, at.Pos)
	return false
}

func TestIgnitionChangesLaterFuel(t *testing.T) {
	run := func(plan bool) ([]pos, uint64) {
		f := &addFuel{}
		s := newScene(t, func(e *Env) { e.Listener = f })
		f.s = s
		p, fire := p3(8, 4, 8), s.state("fire")
		s.raw(p, "fire")
		s.raw(block.Add(p, -2, -1, -1), "oak_planks")
		s.l.askRegion(p, fire, checkFire, 2)
		j := &s.b.survey.jobs[0]
		if plan {
			j.compute(s.l, nil)
			if j.spots != 1 {
				t.Fatalf("expected only the first spot to have fuel, got %b", j.spots)
			}
		} else {
			j.spots = ^uint64(0) // compare with checking every spot
		}
		for i := 0; i < 2000 && len(f.calls) == 0; i++ {
			s.l.spreadFire(p, fire, 0, false)
		}
		if len(f.calls) == 0 {
			t.Fatal("no ignition")
		}
		return f.calls, s.b.rand.Uint64()
	}
	calls, next := run(false)
	if got, draw := run(true); !slices.Equal(calls, got) || draw != next {
		t.Fatal("skipped the fuel added by a listener")
	}
}

type jamFirst struct {
	Quiet
	s       *scene
	strokes []pos
}

func (x *jamFirst) Moving(at Place, facing geom.Face, extend bool, _ []pos) bool {
	if extend {
		if len(x.strokes) == 0 {
			x.s.raw(block.Next(at.Pos, facing), "obsidian")
		}
		x.strokes = append(x.strokes, at.Pos)
	}
	return true
}

// Run the installed systems as a whole, including the worker budget and
// the barriers between fluids, redstone, random ticks and hopper transfers.
func TestRegionalEngine(t *testing.T) {
	type result struct {
		world, next           uint64
		items, blocks, fluids int
	}
	var want result
	for _, workers := range []int{1, 2, 4, 8} {
		s := newScene(t).busy()
		w := s.l.world
		s.rules["minecraft:random_tick_speed"] = 30
		for c := range w.All() {
			p := p3(c.Pos.X*16+8, 24, c.Pos.Z*16+8)
			if c.Pos.X&1 == 0 {
				s.raw(block.Next(p, geom.Down), "stone")
			}
			for i, name := range []string{"water", "lava", "water[level=8]", "lava[level=2]"} {
				at := block.Add(p, int32(i)-1, 0, 0)
				st := s.state(name)
				w.Set(at, st)
				w.FluidTicks.Schedule(at, s.b.table.Fluid(st).Fluid, 1, int8(i%3)-1)
			}
		}
		s.put(p3(5, 1, 5), "redstone_block")
		s.put(p3(6, 1, 5), "piston[facing=east]")
		e := s.engine(workers)
		e.AddEnd(&counter{10, e.Stop})
		if err := e.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if workers > 1 && cap(s.b.survey.parts) == 0 {
			t.Fatal("engine did not prepare independent turns")
		}
		s.expect(p3(7, 1, 5), "piston_head")
		got := result{s.hash(), s.b.rand.Uint64(), int(s.count(p3(1, 2, 10))), w.BlockTicks.Len(), w.FluidTicks.Len()}
		if workers == 1 {
			if got.items == 0 || got.fluids == 0 {
				t.Fatal("inactive test world", got)
			}
			want = got
		} else if got != want {
			t.Errorf("%d workers got %+v, want %+v", workers, got, want)
		}
	}
}

// Run the same changing world with and without workers. Check the end
// result, listener order and the number of draws from the shared RNG.
func TestRegionalTurnsMatchSerial(t *testing.T) {
	eachVersion(t, regionalTurns)
}

func regionalTurns(t *testing.T, data *registry.Data) {
	type outcome struct {
		hash, next uint64
		strokes    []pos
		sounds     []registry.ID
	}
	run := func(workers int) outcome {
		x := &jamFirst{}
		s := sceneOf(t, data, "minecraft:overworld", func(e *Env) { e.Listener = x })
		x.s = s
		b, l := s.b, s.l
		w := l.world
		pool := work.NewPool(workers)
		defer pool.Close()
		b.survey.flows = make([]flow, workers)
		step := &tick.Tick{}
		var computed [checkSculk + 1]bool
		phase := func(name string, run func(*tick.Tick), prepare func(*Blocks)) {
			sys := surveyed{system{name, run}, b, prepare}
			n := sys.Items(step)
			if workers > 1 && n < 2 {
				t.Fatalf("%s did not run on independent components", name)
			}
			pool.Do(n, workers, func(w, i int) { sys.Ahead(step, w, i) })
			for _, j := range b.survey.jobs {
				computed[j.kind] = true
			}
			sys.Run(step)
			if l.planned.len != 0 {
				t.Fatalf("%s retained results", name)
			}
		}
		leaf := s.state("oak_leaves[distance=7]")
		mine := &b.picks[0]
		_, catalysts := b.table.Find("minecraft:sculk_catalyst")
		_, scaffolds := b.table.Find("minecraft:scaffolding")
		_, corals := b.table.Find("minecraft:fire_coral_block")
		_, conduits := b.table.Find("minecraft:conduit")
		w.Time = beaconEvery
		for c := range w.All() {
			p := p3(c.Pos.X*16+8, 1, c.Pos.Z*16+8)
			// Schedule these first, before the leaves change their column.
			at := block.Add(p, 4, 31, 4)
			if c.Pos.X < 0 && scaffolds {
				s.raw(block.Next(at, geom.Down), "stone")
				s.raw(at, "scaffolding[distance=7]")
				w.BlockTicks.Schedule(at, b.table.Block(l.get(at)), 0, 0)
			}
			if c.Pos.X >= 0 && corals {
				s.raw(at, "fire_coral_block")
				w.BlockTicks.Schedule(at, b.table.Block(l.get(at)), 0, 0)
			}
			flame := block.Add(p, -2, 67, 0)
			s.raw(block.Next(flame, geom.Down), "netherrack")
			s.raw(flame, "fire[age=15]")
			w.BlockTicks.Schedule(flame, b.table.Block(l.get(flame)), 0, -1)
			for y := int32(0); y < 8; y++ {
				for x := int32(-6); x <= 3; x += 3 {
					at := block.Add(p, x, y*3, 0)
					w.Set(at, leaf)
					s.raw(block.Next(at, geom.East), "oak_log")
					w.BlockTicks.Schedule(at, b.table.Block(leaf), 0, 0)
				}
			}
			soil := block.Add(p, 0, 25, 0)
			wheat := block.Next(soil, geom.Up)
			s.raw(soil, "farmland[moisture=0]")
			s.raw(wheat, "wheat")
			s.raw(block.Add(soil, 4, 0, 4), "water")
			from := len(mine.list)
			mine.list = append(mine.list, pick{kind: pickBlock, at: wheat, state: l.get(wheat)}, pick{kind: pickBlock, at: soil, state: l.get(soil)})
			mine.chunks = append(mine.chunks, picked{0, c.Pos, 0, from, len(mine.list)})
			if conduits && (int64(p.X)+int64(p.Z))%conduitEvery == 0 {
				at = block.Add(p, 0, 32, 0)
				s.fill(block.Add(at, -2, -2, -2), block.Add(at, 2, 2, 2), "prismarine")
				s.fill(block.Add(at, -1, -1, -1), block.Add(at, 1, 1, 1), "water")
				s.put(at, "conduit[waterlogged=true]")
			}
			at = block.Add(p, 0, 38, 0)
			s.fill(block.Add(at, -1, -1, -1), block.Add(at, 1, -1, 1), "iron_block")
			s.put(at, "beacon")
			if !catalysts {
				continue // absent from the small hand-built registry
			}
			at = block.Add(p, 3, 58, 0)
			s.put(at, "sculk_catalyst")
			e := l.entity(at)
			d := e.Data.(*catalyst)
			origin := block.Next(at, geom.East)
			s.raw(origin, "sculk")
			s.raw(block.Next(origin, geom.East), "sculk")
			d.charges = []charge{{at: origin, points: 5}}
			l.seethe(at, e, d)
		}
		phase("scheduled", b.runBlockTicks, perLevel((*level).surveyBlocks))
		phase("growth", b.runRandomTicks, (*Blocks).surveyPlants)
		phase("structures", b.runBlockEntities, perLevel((*level).surveyEntities))
		if catalysts {
			phase("charges", b.runVibrations, perLevel((*level).surveyCharges))
		}
		for _, a := range []int32{-30, -18, 18, 30} {
			for _, z := range []int32{-30, -18, 18, 30} {
				p := p3(a, 50, z)
				s.raw(p, "piston[facing=east]")
				s.raw(block.Next(p, geom.Down), "redstone_block")
				s.raw(block.Next(p, geom.East), "stone")
				l.announce(p, l.get(p), pistonExtends, uint8(geom.East))
			}
		}
		phase("pistons", b.runBlockEvents, perLevel((*level).surveyPistons))
		if len(x.strokes) != 16 || l.extended(l.get(x.strokes[0])) {
			t.Fatal("did not recheck the obstruction after the listener")
		}
		if b.table.Get(l.get(p3(8, 1, 8)), block.Distance) != 1 || b.table.Get(l.get(p3(8, 26, 8)), block.Moisture) != 7 {
			t.Fatal("missed a leaf or farmland change")
		}
		if scaffolds && b.table.Get(l.get(p3(-4, 32, 12)), block.Distance) != 0 {
			t.Fatal("scaffold did not find its support")
		}
		if corals && s.name(p3(12, 32, 12)) != "dead_fire_coral_block" {
			t.Fatal("dry reef did not die")
		}
		if conduits && !l.entity(p3(8, 33, -8)).Data.(*conduit).awake {
			t.Fatal("conduit did not find its frame")
		}
		if workers > 1 {
			for kind, present := range map[query]bool{
				checkScaffold: scaffolds, checkCoral: corals, checkConduit: conduits, checkSculk: catalysts,
				checkPiston: true, checkBeacon: true, checkWater: true, checkCrop: true, checkFire: true,
			} {
				if present && !computed[kind] {
					t.Errorf("missing worker query %d", kind)
				}
			}
		}
		return outcome{s.hash(), b.rand.Uint64(), x.strokes, s.news.sounds}
	}
	want := run(1)
	for _, workers := range []int{2, 4, 8} {
		got := run(workers)
		if got.hash != want.hash || got.next != want.next || !slices.Equal(got.strokes, want.strokes) || !slices.Equal(got.sounds, want.sounds) {
			t.Errorf("world, RNG or events changed with %d workers", workers)
		}
	}
}
