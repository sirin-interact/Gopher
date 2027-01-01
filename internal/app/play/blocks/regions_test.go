package blocks

import (
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type dam struct {
	Quiet
	want Frequent
	flow func(Place, face)
}

func (d *dam) Wants() Frequent { return d.want }
func (d *dam) Flowing(from Place, _ pos, side face) bool {
	d.flow(from, side)
	return false
}

func TestRegionalFluidListenerChangesNextDimension(t *testing.T) {
	// A listener may also be installed by the game without advertising a
	// plugin subscription. Exercise both the guarded and unguarded paths.
	for _, want := range []Frequent{Flows, 0} {
		d := &dam{want: want}
		s := newScene(t, func(e *Env) { e.Listener = d })
		next := anotherLevel(s)
		e := s.engine(4)
		e.AddLevel(next.Level)
		e.AddEnd(&counter{1, e.Stop})
		source, extra := p3(30, 5, 30), p3(-30, 5, -30)
		water, stone := s.state("water"), s.state("stone")
		id := s.b.table.Fluid(water).Fluid
		for _, l := range s.b.levels {
			l.world.Set(source, water)
			l.world.FluidTicks.Schedule(source, id, 0, 0)
		}
		var seen []face
		d.flow = func(from Place, side face) {
			if !e.OnTick() || e.InParallel() {
				t.Error("listener ran outside the tick goroutine")
			}
			if from.Level == s.l.Level {
				if len(seen) != 0 || s.b.plan.live != (want == 0) {
					t.Errorf("wrong dimension order or listener fallback, wants %d", want)
				}
				q := &next.world.FluidTicks
				if !q.Waiting(source, id) || q.Running(source, id) {
					t.Error("the next dimension's queue was consumed early")
				}
				next.world.Set(block.Next(source, geom.Down), stone)
				next.world.Set(extra, water)
				if !q.Schedule(extra, id, 0, 0) {
					t.Error("could not add a tick in the next dimension")
				}
			}
			seen = append(seen, side)
		}
		if err := e.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		expect := append([]face{geom.Down}, block.Sides[:]...)
		expect = append(expect, geom.Down)
		if !slices.Equal(seen, expect) {
			t.Fatalf("wants %d: flows %v, want %v", want, seen, expect)
		}
	}
}

func anotherLevel(s *scene) *level {
	w := world.New(s.l.Dim)
	for c := range s.l.world.All() {
		if err := w.Add(w.Dim.NewColumn(c.Pos)); err != nil {
			s.t.Fatal(err)
		}
	}
	l := &tick.Level{Index: int16(len(s.b.levels)), Dim: w.Dim, Blocks: w, Ents: entity.NewIndex(w.Dim.Key)}
	s.b.AddLevel(l, w)
	return s.b.of(l)
}

func TestIndependentTickComponents(t *testing.T) {
	s := newScene(t)
	other := anotherLevel(s)
	s.b.Install(testSystems{}, 4)
	p := &s.b.plan
	state := s.state("oak_leaves")
	add := func(l *level, x, z int32) {
		if p.add(l, p3(x, 1, z), state, leafState) == nil {
			t.Fatal("interior job rejected")
		}
	}
	// The first two regions touch diagonally. The next contacts are
	// horizontal, and the last region is separated by a gap.
	add(s.l, -3, -3)
	add(s.l, 3, 3)
	add(s.l, 61, 3)
	add(s.l, 66, 3)
	add(s.l, 162, 3)
	add(other, 3, 3)
	if p.add(s.l, p3(-1, 1, -1), state, leafState) != nil {
		t.Fatal("a boundary job must run at commit")
	}
	s.b.hot = Currents | Flows | Pistons | Growths | Beacons | Hearings
	for _, op := range []operation{lampInput, fluidPath, pistonStroke, cropChance, beaconLayersAt, vibrationStep} {
		if p.add(s.l, p3(32, 1, 32), state, op) != nil {
			t.Fatalf("planned a listened-to operation %d", op)
		}
	}
	add(s.l, 4, 4) // unrelated listeners do not disable it
	if got := p.components(); got != 3 {
		t.Fatalf("%d components, want 3", got)
	}
	p.clear()
}

// Compare the bit masks with the chunk coordinates, including the
// diagonals, without making any assumption about the order of the areas.
func TestRegionalContact(t *testing.T) {
	for _, d := range []geom.ChunkPos{{X: -1}, {X: -1, Z: -1}, {Z: -1}, {X: 1, Z: -1}} {
		a, b := area{}, area{key: tick.RegionKey{X: d.X, Z: d.Z}}
		for i := range 16 {
			for j := range 16 {
				x, y := a.chunk(i), b.chunk(j)
				dx, dz := x.X-y.X, x.Z-y.Z
				want := dx >= -1 && dx <= 1 && dz >= -1 && dz <= 1
				if touching(1<<i, 1<<j, d) != want {
					t.Fatalf("contact between %v and %v, want %t", x, y, want)
				}
			}
		}
	}
}

type visitors struct {
	*crowd
	east bool
}

func (v *visitors) PlayerNear(_ *tick.Level, at geom.Vec3, _ float64) bool {
	return (at.X > 0) == v.east
}

func (v *visitors) FindPlayerNear(l *tick.Level, at geom.Vec3, d float64) int {
	if v.PlayerNear(l, at, d) {
		return 0
	}
	return -1
}

func (v *visitors) StillNear(l *tick.Level, at geom.Vec3, d float64, i int) bool {
	return i == 0 && v.PlayerNear(l, at, d)
}

func TestRegionalSpawnersRecheckPlayers(t *testing.T) {
	s := newScene(t)
	v := &visitors{crowd: s.crowd}
	s.b.env.Beings = v
	s.l.settings.CageEvery = 1
	systems := testSystems{}
	s.b.Install(systems, 4)
	sys := systems["block entities"]
	where := []pos{p3(-32, 1, -32), p3(32, 1, 32)}
	for _, p := range where {
		s.put(p, "spawner")
		s.l.entity(p).Data.(*spawner).Put("minecraft:zombie")
	}
	if n := calculate(t, sys, &tick.Tick{}, 4); n != 2 {
		t.Fatalf("got %d components", n)
	}
	for i, p := range where {
		if j := s.l.result(p, s.l.get(p), cagePlayer); j == nil || (j.value >= 0) != (i == 0) {
			t.Fatal("worker missed the player in the west")
		}
	}
	v.east = true // an earlier turn teleported the player
	sys.Run(&tick.Tick{})
	for i, p := range where {
		if c := s.l.entity(p).Data.(*spawner); !c.looked || c.somebody != (i == 1) {
			t.Fatalf("spawner at %v used an outdated location", p)
		}
	}
}

func TestRegionalHoppersRecheckVisitors(t *testing.T) {
	for _, moves := range []bool{false, true} {
		s := newScene(t)
		systems := testSystems{}
		s.b.Install(systems, 4)
		sys := systems["block entities"]
		left, right := p3(-40, 15, -40), p3(40, 15, 40)
		s.put(left, "hopper")
		s.put(right, "hopper")
		s.run(2)
		s.l.world.Time++
		above := func(p pos) geom.Vec3 {
			return geom.Vec3{X: float64(p.X) + 0.5, Y: 16, Z: float64(p.Z) + 0.5}
		}
		spawn := func(p pos) being {
			return s.crowd.Spawn(nil, s.data.ID("minecraft:entity_type", "minecraft:item"), above(p), geom.Vec3{}, &lying{s.item("stone", 1)})
		}
		item := spawn(left)
		if n := calculate(t, sys, &tick.Tick{}, 4); n != 2 {
			t.Fatalf("got %d hopper components", n)
		}
		j := s.l.result(middleOfSection(sectionOf(left)), 0, hopperVisitors)
		if j == nil || len(s.b.plan.found[j.value].near) == 0 {
			t.Fatal("the search missed the item above the left hopper")
		}
		if moves {
			item.Body.Pos = above(right)
			s.l.Ents.Moved(item)
		} else {
			spawn(right)
		}
		sys.Run(&tick.Tick{})
		if s.count(right) != 1 || (s.count(left) == 0) != moves {
			t.Fatalf("moves %v: hoppers have %d and %d", moves, s.count(left), s.count(right))
		}
		if s.l.turns.visits.watching || len(s.b.plan.found) != 0 {
			t.Fatal("hopper search survived its phase")
		}
	}
}

// Split the real Ahead hook across goroutines in reverse order. Both the
// single-worker and parallel runs must still apply effects in tick order.
func calculate(t *testing.T, sys tick.Serial, tk *tick.Tick, workers int) int {
	t.Helper()
	a, ok := sys.(tick.Ahead)
	if !ok {
		t.Fatalf("%s has no worker phase", sys.Name())
	}
	n := a.Items(tk)
	var group sync.WaitGroup
	for w := range min(n, workers) {
		group.Go(func() {
			for i := n - 1 - w; i >= 0; i -= workers {
				a.Ahead(tk, w, i)
			}
		})
	}
	group.Wait()
	return n
}

func TestPreparedTickChecksNeighbourAndReload(t *testing.T) {
	s := newScene(t)
	systems := testSystems{}
	s.b.Install(systems, 4)
	first, second := p3(-33, 1, -33), p3(31, 1, 31)
	st := s.state("oak_leaves[distance=1]")
	for _, p := range []pos{first, second} {
		s.raw(p, "oak_leaves[distance=1]")
		s.l.schedule(p, st, 0)
	}
	sys := systems["block ticks"]
	if n := calculate(t, sys, &tick.Tick{Still: true}, 4); n != 0 {
		t.Fatal("frozen tick started a worker")
	}
	sys.Run(&tick.Tick{Still: true})
	if n := calculate(t, sys, &tick.Tick{}, 4); n != 2 {
		t.Fatalf("%d components, want 2", n)
	}
	if r := s.l.result(first, st, leafState); r == nil || s.b.table.Get(state(r.value), block.Distance) != 7 {
		t.Fatal("worker did not evaluate the leaf tick")
	}
	// A neighbouring chunk changes after the worker returns.
	s.raw(block.Add(first, 1, 0, 0), "oak_log")
	if s.l.result(first, st, leafState) != nil || s.l.result(second, st, leafState) == nil {
		t.Fatal("invalidated the wrong calculation")
	}
	c := block.Add(second, 1, 0, 0).Chunk()
	s.l.world.Remove(c)
	if err := s.l.world.Add(s.l.Dim.NewColumn(c)); err != nil {
		t.Fatal(err)
	}
	if s.l.result(second, st, leafState) != nil {
		t.Fatal("a reloaded column passed validation")
	}
	sys.Run(&tick.Tick{})
	s.expect(first, "oak_leaves[distance=1]")
	s.expect(second, "oak_leaves[distance=7]")
	if s.b.plan.live || len(s.b.plan.jobs) != 0 {
		t.Fatal("worker results survived the barrier")
	}
}

func TestRegionalComparatorMeasuresAtCommit(t *testing.T) {
	s := newScene(t).floor()
	systems := testSystems{}
	s.b.Install(systems, 4)
	sys := systems["block ticks"]
	wire, chest := p3(-28, 1, -28), p3(28, 1, 28)
	for _, p := range []pos{wire, chest} {
		s.put(p, "comparator[facing=north]")
		s.l.schedule(p, s.l.get(p), 0)
	}
	s.raw(block.Next(wire, geom.North), "redstone_block")
	store := block.Next(chest, geom.North)
	s.put(store, "chest")
	s.l.world.Time += 3
	if n := calculate(t, sys, &tick.Tick{}, 4); n != 2 {
		t.Fatalf("got %d components", n)
	}
	if j := s.l.result(wire, s.l.get(wire), comparatorInput); j == nil || j.value != fullPower {
		t.Fatal("the worker missed a steady input")
	}
	if s.l.result(chest, s.l.get(chest), comparatorInput) != nil {
		t.Fatal("worker measured the contents of a container")
	}
	s.stock(store, 0, "stone", 1)
	sys.Run(&tick.Tick{})
	if s.l.comparatorOutput(wire) != fullPower || s.l.comparatorOutput(chest) != 1 {
		t.Fatalf("outputs %d, %d", s.l.comparatorOutput(wire), s.l.comparatorOutput(chest))
	}
}

func TestRegionalPistonReturnRechecksPower(t *testing.T) {
	s := newScene(t).floor()
	all := testSystems{}
	s.b.Install(all, 4)
	sys := all["block events"]
	a, b := p3(-24, 1, -24), p3(24, 1, 24)
	for _, p := range []pos{a, b} {
		s.raw(p, "piston[facing=east,extended=true]")
		s.raw(block.Next(p, geom.East), "piston_head[facing=east]")
		s.l.announce(p, s.l.get(p), pistonPulls, uint8(geom.East))
	}
	if n := calculate(t, sys, &tick.Tick{}, 4); n != 2 {
		t.Fatalf("got %d components", n)
	}
	s.raw(block.Next(b, geom.West), "redstone_block")
	sys.Run(&tick.Tick{})
	if !s.l.kind(s.l.get(a)).is(movingPiston) {
		t.Fatal("first piston did not retract")
	}
	s.expect(b, "piston[facing=east,extended=true]")
}

func regionalScene(t *testing.T, workers int) (*scene, testSystems) {
	s := newScene(t)
	anotherLevel(s)
	systems := testSystems{}
	s.b.Install(systems, workers)
	for _, l := range s.b.levels {
		s.l = l
		s.floor()
		l.world.Time = 79
		for _, x := range []int32{-28, 28} {
			at := func(dx, z int32) pos { return p3(x+dx, 1, x+z) }
			for i, name := range []string{"oak_leaves[distance=1]", "repeater[facing=north]", "redstone_lamp[lit=true]", "redstone_torch"} {
				p := at(int32(i)*2, -6)
				s.raw(p, name)
				l.schedule(p, l.get(p), 1)
			}
			s.raw(at(2, -7), "redstone_block")
			s.raw(at(0, 0), "water")
			l.world.FluidTicks.Schedule(at(0, 0), s.b.table.Fluid(l.get(at(0, 0))).Fluid, 1, 0)
			s.raw(at(0, 1), "water[level=1]")
			l.world.FluidTicks.Schedule(at(0, 1), s.b.table.Fluid(l.get(at(0, 1))).Fluid, 1, 0)
			s.put(at(-6, 0), "sticky_piston[facing=east]")
			s.raw(block.Add(at(-5, 0), 0, -1, 0), "air")
			s.put(at(-5, 0), "slime_block")
			s.put(at(-5, 1), "stone")
			s.put(at(-7, 0), "redstone_block")
			s.put(at(7, 0), "beacon")
			s.put(at(7, 3), "conduit")
			s.put(at(-5, 6), "hopper")
			s.put(block.Add(at(-5, 6), 0, 1, 0), "chest")
			s.stock(block.Add(at(-5, 6), 0, 1, 0), 0, "stone", 32)
			var e *ear
			if _, err := s.data.ParseState("sculk_sensor"); err == nil {
				s.put(at(4, 6), "sculk_sensor")
				e = l.ears[at(4, 6).Chunk()][0]
			} else {
				// The small hand-built version has no sensor. Let a shrieker
				// hear a vibration from nobody so it only tracks the travel.
				p := at(4, 6)
				e = &ear{at: p, entity: l.attach(p, 0, &sculk{})}
			}
			d := e.entity.Data.(*sculk)
			d.heard = &vibration{tick: 78, far: 2, frequency: 1}
			if !e.listed {
				l.stirred = append(l.stirred, e)
				e.listed = true
			}
			crop := at(-1, 3)
			s.raw(crop, "farmland[moisture=0]")
			s.raw(block.Add(crop, 0, 1, 0), "wheat")
		}
	}
	s.l = s.b.levels[0]
	return s, systems
}

func plantPicks(s *scene) {
	m := &s.b.picks[0]
	for _, l := range s.b.levels {
		for _, x := range []int32{-28, 28} {
			farm := p3(x-1, 1, x+3)
			first := len(m.list)
			for _, p := range []pos{farm, block.Add(farm, 0, 1, 0)} {
				if l.kind(l.get(p)).random != nil {
					m.list = append(m.list, pick{pickBlock, p, l.get(p)})
				}
			}
			m.chunks = append(m.chunks, picked{level: l.Index, chunk: farm.Chunk(), from: first, to: len(m.list)})
		}
	}
}

func compareScenes(t *testing.T, a, b *scene, step int) {
	t.Helper()
	if a.b.rand.Uint64() != b.b.rand.Uint64() || !reflect.DeepEqual(a.news, b.news) {
		t.Fatalf("tick %d changed RNG or outgoing event order", step)
	}
	for i, l := range a.b.levels {
		other := b.b.levels[i]
		if !slices.Equal(l.events, other.events) || len(l.stirred) != len(other.stirred) {
			t.Fatalf("tick %d dimension %d: different pending effects", step, i)
		}
		for c := range l.world.All() {
			d := other.world.Column(c.Pos)
			if len(c.Entities) != len(d.Entities) || !slices.Equal(c.TicksForSave(c.BlockTicks), d.TicksForSave(d.BlockTicks)) || !slices.Equal(c.TicksForSave(c.FluidTicks), d.TicksForSave(d.FluidTicks)) {
				t.Fatalf("tick %d dimension %d chunk %v: different queues or block entities", step, i, c.Pos)
			}
			for _, e := range c.Entities {
				if d.Entity(e.Pos) == nil || !nbt.Equal(a.b.EntityData(l.Level, e.Pos), b.b.EntityData(other.Level, e.Pos)) {
					t.Fatalf("tick %d dimension %d: different data at %v", step, i, e.Pos)
				}
			}
			for section := 1; section <= int(l.Dim.Sections); section++ {
				if c.Sec[section].NonAir == 0 && d.Sec[section].NonAir == 0 {
					continue
				}
				var x, y [world.Volume]uint16
				c.Blocks(section).Unpack(x[:])
				d.Blocks(section).Unpack(y[:])
				if x != y {
					t.Fatalf("tick %d dimension %d chunk %v: different section %d", step, i, c.Pos, section)
				}
			}
		}
	}
}

func TestRegionalTicksMatchSerial(t *testing.T) {
	a, one := regionalScene(t, 1)
	b, many := regionalScene(t, 4)
	for step := range 16 {
		tk := &tick.Tick{Number: uint64(step + 1)}
		for _, s := range []*scene{a, b} {
			for _, l := range s.b.levels {
				l.world.Time++
			}
			plantPicks(s)
		}
		for _, name := range []string{"block ticks", "fluid ticks", "random ticks", "block events", "block entities", "vibrations"} {
			one[name].Run(tk)
			if n := calculate(t, many[name], tk, 4); step == 0 && n != 4 {
				t.Fatalf("%s: got %d components, want four across two dimensions", name, n)
			}
			many[name].Run(tk)
		}
		compareScenes(t, a, b, step)
	}
}
