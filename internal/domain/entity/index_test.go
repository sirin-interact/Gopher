package entity

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func at(id ID, x, y, z float64, width float32) *Entity {
	e := &Entity{ID: id, UUID: UUID{byte(id), byte(id >> 8), byte(id >> 16)}}
	e.Body.Pos, e.Body.Size = geom.Vec3{X: x, Y: y, Z: z}, Size{width, width}
	return e
}

func ids(list []*Entity) []ID {
	var out []ID
	for _, e := range list {
		out = append(out, e.ID)
	}
	return out
}

func inBox(x Store, box geom.AABB) []ID {
	var out []ID
	x.InBox(box, func(e *Entity) bool {
		out = append(out, e.ID)
		return true
	})
	slices.Sort(out)
	return out
}

func TestPositionVersion(t *testing.T) {
	x := NewIndex("minecraft:overworld")
	e := at(1, 0, 1, 0, 1)
	last := x.PositionVersion()
	check := func() {
		t.Helper()
		if v := x.PositionVersion(); v == last || v != x.PositionVersion() {
			t.Fatal("missing or unstable position change")
		} else {
			last = v
		}
	}
	x.Add(e)
	check()
	e.Body.Pos.X++
	x.Moved(e)
	check()
	e.Body.Pos.X++
	if !x.Shifted(e) {
		t.Fatal("did not shift within the chunk")
	}
	check()
	e.Body.Pos.X++
	x.Stir()
	check()
	e.Body.Pos.X += 16
	x.Moved(e)
	check()
	x.Remove(e.ID, Killed)
	if x.PositionVersion() != last {
		t.Fatal("who leaves is nowhere else")
	}
}

// TestIndexModel compares the index with a plain list after random changes.
func TestIndexModel(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	x := NewIndex("minecraft:overworld")
	x.Common = 2
	group := x.Track([]registry.ID{1, 3})
	model := map[ID]*Entity{}
	random := func() geom.Vec3 {
		return geom.Vec3{X: r.Float64()*200 - 100, Y: r.Float64()*20 + 60, Z: r.Float64()*200 - 100}
	}
	pick := func() *Entity {
		list := make([]ID, 0, len(model))
		for id := range model {
			list = append(list, id)
		}
		if len(list) == 0 {
			return nil
		}
		slices.Sort(list)
		return model[list[r.IntN(len(list))]]
	}
	next, gone := ID(0), 0
	for step := range 20_000 {
		switch n := r.IntN(10); {
		case n < 4:
			next++
			p := random()
			e := at(next, p.X, p.Y, p.Z, float32(r.IntN(4)))
			e.Type = registry.ID(r.IntN(5))
			x.Add(e)
			model[next] = e
		case n < 7:
			if e := pick(); e != nil {
				e.Body.Pos = random()
				if n == 4 {
					e.Body.Size = Size{float32(r.IntN(8)), 1}
				}
				x.Moved(e)
			}
		default:
			if e := pick(); e != nil {
				x.Remove(e.ID, Killed)
				delete(model, e.ID)
				gone++
				if e.Removed != Killed || x.ByID(e.ID) != nil || x.ByUUID(e.UUID) != nil {
					t.Fatalf("step %d: entity %d is still there", step, e.ID)
				}
			}
		}
		if step%50 != 0 {
			continue
		}
		var members []*Entity
		for e := range x.All() {
			if e.Type == 1 || e.Type == 3 {
				members = append(members, e)
			}
		}
		if got := group.InOrder(nil); !slices.Equal(got, members) {
			t.Fatalf("step %d: group in store order %v, want %v", step, ids(got), ids(members))
		}
		slices.SortFunc(members, func(a, b *Entity) int { return byID(a, b.ID) })
		if got := group.Members(); !slices.Equal(got, members) {
			t.Fatalf("step %d: group by ID %v, want %v", step, ids(got), ids(members))
		}
		p := random()
		box := Grow(geom.AABB{Min: p, Max: p}, r.Float64()*30, r.Float64()*5, r.Float64()*30)
		var want []ID
		for id, e := range model {
			if Overlap(e.Body.Box(), box) {
				want = append(want, id)
			}
		}
		slices.Sort(want)
		if got := inBox(x, box); !slices.Equal(got, want) {
			t.Fatalf("step %d: box %v has %v, want %v", step, box, got, want)
		}
		want = slices.DeleteFunc(want, func(id ID) bool { return model[id].Type == x.Common })
		var got []ID
		x.Others(box, func(e *Entity) bool { got = append(got, e.ID); return true })
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Fatalf("step %d: box %v has the others %v, want %v", step, box, got, want)
		}
	}
	if x.Len() != len(model) || len(x.Gone()) != gone {
		t.Fatalf("%d entities and %d gone, want %d and %d", x.Len(), len(x.Gone()), len(model), gone)
	}
	chunks, all, kinds := map[geom.ChunkPos][]ID{}, 0, map[registry.ID]int{}
	for id, e := range model {
		kinds[e.Type]++
		if x.ByID(id) != e || x.ByUUID(e.UUID) != e {
			t.Fatalf("entity %d is missing", id)
		}
		chunks[ChunkAt(e.Body.Pos)] = append(chunks[ChunkAt(e.Body.Pos)], id)
	}
	for range x.All() {
		all++
	}
	for kind := registry.None; kind < 7; kind++ {
		if x.Count(kind) != kinds[kind] {
			t.Errorf("%d entities of type %d, want %d", x.Count(kind), kind, kinds[kind])
		}
	}
	seen := 0
	for p := range x.Chunks() {
		seen++
		want := chunks[p]
		slices.Sort(want)
		if got := ids(x.InChunk(p)); !slices.Equal(got, want) {
			t.Fatalf("chunk %v has %v, want %v", p, got, want)
		}
	}
	if all != len(model) || seen != len(chunks) || x.Occupied() != seen {
		t.Fatalf("%d entities in %d chunks, want %d in %d", all, seen, len(model), len(chunks))
	}
	for _, of := range []int{1, 3, 1000} {
		var got []geom.ChunkPos
		for n := range of {
			for p, list := range x.Part(n, of) {
				if got = append(got, p); !slices.Equal(list, x.InChunk(p)) {
					t.Fatalf("part %d of %d has %v in %v", n, of, ids(list), p)
				}
			}
		}
		if want := slices.Collect(x.Chunks()); !slices.Equal(got, want) {
			t.Fatalf("%d parts have the chunks %v, want %v", of, got, want)
		}
	}
	x.Sweep()
	if len(x.Gone()) != 0 {
		t.Error("Sweep kept something")
	}
}

// TestAroundFindsTheSame compares Around with InBox while a crowd comes, moves and goes.
func TestAroundFindsTheSame(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 2))
	x := NewIndex("a")
	random := func() geom.Vec3 {
		return geom.Vec3{X: r.NormFloat64()*12 - 8, Y: r.Float64() * 4, Z: r.NormFloat64()*12 - 8}
	}
	around := func(box geom.AABB) (out []ID) {
		x.Around(box, func(e *Entity) bool { out = append(out, e.ID); return true })
		slices.Sort(out)
		return out
	}
	aroundOf := func(kinds []registry.ID, box geom.AABB) (out []ID) {
		set := KindsOf(kinds)
		x.AroundOf(&set, box, func(e *Entity) bool { out = append(out, e.ID); return true })
		slices.Sort(out)
		return out
	}
	var list []*Entity
	most, some := 0, 0
	for step := range 600 {
		if step%200 < 120 {
			for range 5 {
				p := random()
				e := at(ID(step*5+len(list)*4000+1), p.X, p.Y, p.Z, float32(r.IntN(30))/10)
				if e.Type = 100; r.IntN(20) == 0 {
					e.Type = registry.ID(r.IntN(3) * 64)
				}
				x.Add(e)
				list = append(list, e)
			}
		}
		for range min(len(list), step%200/20) {
			i := r.IntN(len(list))
			x.Remove(list[i].ID, Killed)
			list = slices.Delete(list, i, i+1)
		}
		if step > 0 {
			for _, e := range list {
				e.Body.Pos = random()
				x.Moved(e)
			}
			x.Arrange()
			// Whoever comes and goes after that has to be found as well.
			for _, e := range list[:min(len(list), step%7)] {
				e.Body.Pos = random()
				e.Body.Pos.X += 16
				x.Moved(e)
			}
		}
		for range 20 {
			p := random()
			box := Grow(geom.AABB{Min: p, Max: p}, r.Float64()*8, r.Float64()*2, r.Float64()*8)
			want := inBox(x, box)
			if got := around(box); !slices.Equal(got, want) {
				t.Fatalf("step %d: %v has %v, want %v", step, box, got, want)
			}
			kinds := [][]registry.ID{nil, {0}, {64, 128}, {100}, {5, 70}}[r.IntN(5)]
			want = slices.DeleteFunc(want, func(id ID) bool { return !slices.Contains(kinds, x.ByID(id).Type) })
			if got := aroundOf(kinds, box); !slices.Equal(got, want) {
				t.Fatalf("step %d: %v has %v of the types %v, want %v", step, box, got, kinds, want)
			}
			some += len(want)
		}
		most = max(most, len(list))
	}
	if most < 300 {
		t.Errorf("only %d entities are no crowd", most)
	}
	if some == 0 {
		t.Error("nobody was found by type")
	}
	inf := math.Inf(1)
	for _, d := range []float64{1e9, 1e12, inf} {
		if got := around(geom.AABB{Min: geom.Vec3{X: -d, Y: -d, Z: -d}, Max: geom.Vec3{X: d, Y: d, Z: d}}); len(got) != len(list) {
			t.Errorf("%d of %d entities within %g blocks", len(got), len(list), d)
		}
		if got := aroundOf([]registry.ID{5}, geom.AABB{Min: geom.Vec3{X: -d, Y: -d, Z: -d}, Max: geom.Vec3{X: d, Y: d, Z: d}}); len(got) != 0 {
			t.Errorf("found %v of a type that nobody has", got)
		}
		around(geom.AABB{Min: geom.Vec3{X: d}, Max: geom.Vec3{X: d}})
	}
}

// TestObstaclesFindsTheSame compares what is in the way with a search among all, while things come, move, grow and go.
func TestObstaclesFindsTheSame(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 3))
	x := NewIndex("a")
	const boat, whale, cow, cart = 70, 3, 1, 65
	x.Firm, x.Blunt = KindsOf([]registry.ID{boat, whale}), KindsOf([]registry.ID{boat, cart})
	x.Stops = func(by, o *Entity) (geom.AABB, bool) { return o.Body.Box(), o != by && o.ID%5 != 0 }
	x.Solid = []geom.AABB{{Min: geom.Vec3{X: 3, Z: 3}, Max: geom.Vec3{X: 7, Y: 4, Z: 7}}}
	x.Lids = []geom.AABB{{Min: geom.Vec3{X: -3, Y: 1, Z: 3}, Max: geom.Vec3{X: -2, Y: 1.5, Z: 4}}}
	random := func() geom.Vec3 { return geom.Vec3{X: r.Float64()*80 - 40, Y: r.Float64() * 4, Z: r.Float64()*80 - 40} }
	var list []*Entity
	found := 0
	for step := range 800 {
		if step < 400 {
			p := random()
			e := at(ID(step+1), p.X, p.Y, p.Z, float32(r.IntN(30))/10)
			e.Type = []registry.ID{boat, cow, cart, cow, cow, whale}[r.IntN(6)]
			if x.Add(e); e.Type == whale {
				e.Body.Size.Width = 20
				x.Moved(e)
			}
			list = append(list, e)
		} else if step%4 == 0 {
			i := r.IntN(len(list))
			x.Remove(list[i].ID, Killed)
			list = slices.Delete(list, i, i+1)
		}
		for range 5 {
			e := list[r.IntN(len(list))]
			if e.Body.Pos = random(); !x.Shifted(e) {
				x.Moved(e)
			}
		}
		if step%50 == 0 {
			x.Arrange()
		}
		for range 10 {
			p, by := random(), list[r.IntN(len(list))]
			if r.IntN(4) == 0 {
				by = nil
			}
			box := Grow(geom.AABB{Min: p, Max: p}, r.Float64()*8, r.Float64()*2, r.Float64()*8)
			if r.IntN(50) == 0 {
				box = Grow(box, 1e9, 1e9, 1e9)
			}
			want, got := map[geom.AABB]int{}, map[geom.AABB]int{}
			for _, b := range append(x.Solid[:1:1], x.Lids...) {
				if collide(box, b) {
					want[b]++
				}
			}
			for _, o := range list {
				if o != by && o.ID%5 != 0 && collide(box, o.Body.Box()) && (o.Type == boat || o.Type == whale || by != nil && (by.Type == boat || by.Type == cart)) {
					want[o.Body.Box()]++
				}
			}
			x.obstacles(box, by, func(b geom.AABB) bool { got[b]++; return true })
			if !maps.Equal(got, want) {
				t.Fatalf("step %d: %d are in the way in %v, want %d", step, len(got), box, len(want))
			}
			found += len(got)
		}
	}
	if found < 1000 {
		t.Errorf("only %d were in the way", found)
	}
}

// TestHeapsAskFew: in a heap a vessel is not asked about everybody.
func TestHeapsAskFew(t *testing.T) {
	x := NewIndex("a")
	x.Blunt = KindsOf([]registry.ID{1})
	asked := 0
	x.Stops = func(_, o *Entity) (geom.AABB, bool) { asked++; return o.Body.Box(), true }
	for i := range ID(300) {
		e := at(i+1, 0.5, 64, 0.5, 1)
		e.Type = 1
		x.Add(e)
	}
	by := x.ByID(7)
	if x.obstacles(by.Body.Box(), by, func(geom.AABB) bool { return true }); asked == 0 || asked > mostInside {
		t.Errorf("asked about %d of 300", asked)
	}
}

func TestInBoxStops(t *testing.T) {
	x := NewIndex("a")
	for i := range ID(5) {
		x.Add(at(i+1, 1, 1, 1, 1))
	}
	visited := 0
	x.InBox(geom.AABB{Max: geom.Vec3{X: 2, Y: 2, Z: 2}}, func(*Entity) bool {
		visited++
		return visited < 2
	})
	if visited != 2 {
		t.Errorf("visited %d entities, want 2", visited)
	}
}

func TestInBoxTakesAnyBox(t *testing.T) {
	x := NewIndex("a")
	x.Add(at(1, 5, 5, 5, 1))
	inf := math.Inf(1)
	for _, box := range []geom.AABB{
		{Min: geom.Vec3{X: -inf, Y: -inf, Z: -inf}, Max: geom.Vec3{X: inf, Y: inf, Z: inf}},
		{Min: geom.Vec3{X: 1e300, Y: 1e300, Z: 1e300}, Max: geom.Vec3{X: 1e301, Y: 1e301, Z: 1e301}},
		{Min: geom.Vec3{X: math.NaN()}, Max: geom.Vec3{X: math.NaN()}},
		{Min: geom.Vec3{X: 10}, Max: geom.Vec3{X: -10}},
		{Min: geom.Vec3{X: math.MaxInt32 * 16.0}, Max: geom.Vec3{X: math.MaxInt32*16.0 + 20}},
	} {
		x.InBox(box, func(*Entity) bool { return true })
	}
	for _, r := range []float64{1e10, 1e11, 1e300, inf} {
		if got := inBox(x, geom.AABB{Min: geom.Vec3{X: -r, Y: -r, Z: -r}, Max: geom.Vec3{X: r, Y: r, Z: r}}); len(got) != 1 {
			t.Errorf("%g blocks around the middle there is %v", r, got)
		}
	}
}

func TestAddRevives(t *testing.T) {
	x, y := NewIndex("a"), NewIndex("b")
	e := at(7, 1, 1, 1, 1)
	x.Add(e)
	x.Remove(7, ChangedWorld)
	y.Add(e)
	if e.Removed != Alive || e.Dim != "b" || y.ByID(7) != e {
		t.Errorf("the entity is %+v", e)
	}
}

func TestHotStoreCallsDoNotAllocate(t *testing.T) {
	x := NewIndex("a")
	var list []*Entity
	for i := range ID(200) {
		e := at(i+1, float64(i%20)*8, 64, float64(i/20)*8, 1)
		x.Add(e)
		list = append(list, e)
	}
	count := 0
	visit := func(*Entity) bool { count++; return true }
	box := geom.AABB{Min: geom.Vec3{X: 10, Y: 60, Z: 10}, Max: geom.Vec3{X: 60, Y: 70, Z: 60}}
	n := testing.AllocsPerRun(100, func() {
		x.InBox(box, visit)
		x.ByID(5)
		for _, e := range list[:20] {
			e.Body.Pos.X += 16
			x.Moved(e)
			e.Body.Pos.X -= 16
			x.Moved(e)
		}
	})
	if n != 0 {
		t.Errorf("%v allocations", n)
	}
	if count == 0 {
		t.Error("the box is empty")
	}
}

func BenchmarkGroup(b *testing.B) {
	x := NewIndex("a")
	g := x.Track([]registry.ID{1})
	r := rand.New(rand.NewPCG(1, 1))
	for i := range ID(10000) {
		e := at(i+1, r.Float64()*512, 64, r.Float64()*512, 0.6)
		if i%200 == 0 {
			e.Type = 1
		}
		x.Add(e)
	}
	var list []*Entity
	b.Run("all", func(b *testing.B) {
		for b.Loop() {
			list = list[:0]
			for e := range x.All() {
				if e.Type == 1 {
					list = append(list, e)
				}
			}
		}
	})
	b.Run("indexed", func(b *testing.B) {
		for b.Loop() {
			list = g.InOrder(list[:0])
		}
	})
}

func BenchmarkInBox(b *testing.B) {
	x := NewIndex("a")
	r := rand.New(rand.NewPCG(1, 1))
	for i := range ID(1000) {
		x.Add(at(i+1, r.Float64()*96, 64, r.Float64()*96, 0.6))
	}
	visit := func(*Entity) bool { return true }
	b.ReportAllocs()
	for i := range b.N {
		p := geom.Vec3{X: float64(i % 96), Y: 64, Z: 48}
		x.InBox(Grow(geom.AABB{Min: p, Max: p}, 1.3, 2, 1.3), visit)
	}
}

// TestWideEntitiesAreForgotten is about the search around a place, which takes longer the wider the widest entity is.
func TestWideEntitiesAreForgotten(t *testing.T) {
	x := NewIndex("minecraft:overworld")
	x.Add(at(1, 0, 64, 0, 1))
	x.Add(at(2, 40, 64, 0, 64))
	for range measureEvery {
		x.Arrange()
	}
	if got := inBox(x, blockBox(10, 64, 0)); !slices.Equal(got, []ID{2}) {
		t.Errorf("found %v next to a wide entity", got)
	}
	x.Remove(2, Discarded)
	for range measureEvery {
		x.Arrange()
	}
	if x.reach != 0.5 {
		t.Errorf("the search still goes %v blocks too far", x.reach)
	}
}

// blockBox is the box of one block.
func blockBox(px, py, pz float64) geom.AABB {
	return geom.AABB{Min: geom.Vec3{X: px, Y: py, Z: pz}, Max: geom.Vec3{X: px + 1, Y: py + 1, Z: pz + 1}}
}

// TestWithinVisitsTheSame compares Within with InBox, entity by entity and in their order, while things come, move and go between
// the questions as they do in the second half of a tick. Around has to stay right through all of that as well.
func TestWithinVisitsTheSame(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 8))
	x := NewIndex("a")
	x.Common = 3
	random := func() geom.Vec3 {
		return geom.Vec3{X: r.NormFloat64()*10 - 8, Y: r.Float64() * 4, Z: r.NormFloat64()*10 - 8}
	}
	visited := func(search func(geom.AABB, func(*Entity) bool), box geom.AABB, most int) (out []ID) {
		search(box, func(e *Entity) bool {
			out = append(out, e.ID)
			return len(out) < most
		})
		return out
	}
	var list []*Entity
	next := ID(1)
	add := func() {
		p := random()
		e := at(next, p.X, p.Y, p.Z, float32(r.IntN(30))/10)
		if next%6 == 0 {
			e.Type = x.Common
		}
		next++
		x.Add(e)
		list = append(list, e)
	}
	remove := func() {
		i := r.IntN(len(list))
		x.Remove(list[i].ID, Killed)
		list = slices.Delete(list, i, i+1)
	}
	found, stopped, crowded, stirred := 0, 0, 0, 0
	for step := range 400 {
		silent := false // somebody has moved as workers move them, which Around does not see
		for range 40 * (1 - step%100/60) {
			add()
		}
		if step%100 >= 80 {
			for range len(list) / 12 {
				remove()
			}
		}
		for _, e := range list {
			e.Body.Pos = random()
			if !x.Shifted(e) {
				x.Moved(e)
			}
		}
		if step%3 > 0 {
			x.Arrange()
		}
		for ask := range 60 {
			switch r.IntN(8) { // what hoppers, pistons and beings do between two looks
			case 0:
				remove()
			case 1:
				add()
			case 2:
				e := list[r.IntN(len(list))]
				if e.Body.Pos = random(); r.IntN(2) == 0 {
					e.Body.Size = Size{float32(r.IntN(40)) / 10, 1}
				}
				x.Moved(e)
			case 3:
				e := list[r.IntN(len(list))]
				e.Body.Pos.X += r.Float64() - 0.5
				if !x.Shifted(e) {
					x.Moved(e)
				}
			case 4: // what workers do with the beings of their regions: they stay in their chunks, and the store hears of it once
				for range 1 + r.IntN(30) {
					e := list[r.IntN(len(list))]
					was := e.Body.Pos
					e.Body.Pos.X += r.Float64()*6 - 3
					e.Body.Pos.Z += r.Float64()*6 - 3
					if ChunkAt(e.Body.Pos) != ChunkAt(was) {
						e.Body.Pos = was
					}
				}
				x.Stir()
				silent = true
				stirred++
			}
			p := random()
			box := Grow(geom.AABB{Min: p, Max: p}, r.Float64()*6, r.Float64()*2, r.Float64()*6)
			if ask%20 == 0 {
				box = Grow(box, 200, 0, 200)
			}
			most := 1 << 20
			if r.IntN(3) == 0 {
				most = 1 + r.IntN(4)
			}
			want := visited(x.InBox, box, most)
			if got := visited(x.Within, box, most); !slices.Equal(got, want) {
				t.Fatalf("step %d: Within visits %v in %v, InBox %v", step, got, box, want)
			}
			if got, want := visited(x.OthersWithin, box, most), visited(x.Others, box, most); !slices.Equal(got, want) {
				t.Fatalf("step %d: OthersWithin visits %v in %v, Others %v", step, got, box, want)
			}
			if len(want) == most {
				stopped++
			}
			found += len(want)
			all := visited(x.InBox, box, 1<<20)
			slices.Sort(all)
			near := visited(x.Around, box, 1<<20)
			if slices.Sort(near); !slices.Equal(near, all) && !silent {
				t.Fatalf("step %d: Around finds %v in %v, InBox %v", step, near, box, all)
			}
		}
		for c := range x.Chunks() {
			if len(x.InChunk(c)) >= crowd {
				crowded++
			}
		}
	}
	if found < 10000 || stopped < 1000 || crowded < 1000 || stirred < 1000 {
		t.Errorf("%d entities were found, %d searches were stopped, %d chunks had a crowd and %d times workers moved some: that is no good test", found, stopped, crowded, stirred)
	}
	// A visit may look around itself.
	var inner, outer []ID
	whole := geom.AABB{Min: geom.Vec3{X: -16, Y: -9, Z: -16}, Max: geom.Vec3{X: 0, Y: 9, Z: 0}}
	x.Within(whole, func(e *Entity) bool {
		outer = append(outer, e.ID)
		if len(outer) == 3 {
			inner = visited(x.Within, e.Body.Box(), 1<<20)
		}
		return true
	})
	if want := visited(x.InBox, whole, 1<<20); !slices.Equal(outer, want) || len(inner) == 0 {
		t.Errorf("with a look around in between Within visits %d entities and %d around one, InBox %d", len(outer), len(inner), len(want))
	}
}

// Where a search may reach more chunks than there are, it takes them in the order of the list and not from the north-west to the south-east.
func TestWithinInTheOrderOfFewChunks(t *testing.T) {
	x := NewIndex("a")
	for i := range ID(3 * crowd) {
		side := []float64{1, -1, 2}[i%3]
		x.Add(at(i+1, side, 64, side, 0.25))
	}
	ids := func(search func(geom.AABB, func(*Entity) bool)) (out []ID) {
		box := Grow(geom.AABB{Min: geom.Vec3{Y: 64}, Max: geom.Vec3{Y: 64}}, 3, 3, 3)
		search(box, func(e *Entity) bool { out = append(out, e.ID); return true })
		return out
	}
	for range 2 * patience {
		if got, want := ids(x.Within), ids(x.InBox); !slices.Equal(got, want) || len(got) != x.Len() {
			t.Fatalf("Within visits %v, InBox %v", got, want)
		}
		if got, want := ids(x.OthersWithin), ids(x.Others); !slices.Equal(got, want) || len(got) != x.Len() {
			t.Fatalf("OthersWithin visits %v, Others %v", got, want)
		}
	}
}

// Whoever asks for the turnover can keep a copy of all chunks without looking at the others.
func TestTurnoverKeepsACopyUpToDate(t *testing.T) {
	x := NewIndex("minecraft:overworld")
	r := rand.New(rand.NewPCG(11, 12))
	copied := map[geom.ChunkPos][]*Entity{}
	var all []*Entity
	place := func() geom.Vec3 { return geom.Vec3{X: r.Float64() * 64, Y: 64, Z: r.Float64() * 64} }
	x.Add(&Entity{ID: 1, UUID: UUID{1}, Body: Body{Pos: place()}})
	if x.Turnover(func(geom.ChunkPos) { t.Error("nobody can know what has changed") }) {
		t.Error("the first call knows what has changed")
	}
	for p := range x.Chunks() {
		copied[p] = slices.Clone(x.InChunk(p))
	}
	all = append(all, x.ByID(1))
	for round := range 3000 {
		for range r.IntN(4) {
			i := r.IntN(len(all))
			switch action := r.IntN(10); {
			case action < 3 || len(all) < 20:
				e := &Entity{ID: ID(round*4 + len(all) + 2), UUID: UUID{byte(round), byte(round >> 8), byte(len(all))}, Body: Body{Pos: place()}}
				if x.ByID(e.ID) == nil {
					x.Add(e)
					all = append(all, e)
				}
			case action < 5:
				x.Remove(all[i].ID, Killed)
				all = slices.Delete(all, i, i+1)
			default:
				all[i].Body.Pos = place()
				x.Moved(all[i])
			}
		}
		if !x.Turnover(func(p geom.ChunkPos) { copied[p] = slices.Clone(x.InChunk(p)) }) {
			t.Fatal("a later call does not know what has changed")
		}
		for cx := range int32(4) {
			for cz := range int32(4) {
				if p := (geom.ChunkPos{X: cx, Z: cz}); !slices.Equal(copied[p], x.InChunk(p)) {
					t.Fatalf("round %d: the copy of chunk %v is old", round, p)
				}
			}
		}
	}
	if x.Turnover(func(p geom.ChunkPos) { t.Errorf("nothing has changed in %v", p) }); len(all) < 20 {
		t.Errorf("only %d entities were there", len(all))
	}
}

// Near finds the same as InBox, whether its chunk is prepared, somebody has moved since or has left.
func TestNearFindsWhatInBoxFinds(t *testing.T) {
	x := NewIndex("minecraft:overworld")
	x.Common = 1
	r := rand.New(rand.NewPCG(21, 22))
	place := func() geom.Vec3 {
		return geom.Vec3{X: r.Float64()*40 - 4, Y: 64 + r.Float64()*3, Z: r.Float64()*40 - 4}
	}
	var all []*Entity
	for i := range ID(400) {
		e := at(i+1, 0, 0, 0, 0.3+r.Float32())
		e.Body.Pos, e.Type = place(), registry.ID(i%3)
		x.Add(e)
		all = append(all, e)
	}
	prepared := 0
	for round := range 2000 {
		if round%5 == 0 {
			for _, e := range all {
				x.Ready(e.ID)
			}
		}
		for range r.IntN(3) {
			i := r.IntN(len(all))
			switch e := all[i]; r.IntN(8) {
			case 0:
				e.Body.Pos.Y = 64 + r.Float64()*3 // in the same chunk, as workers move them
				x.Stir()
			case 1:
				x.Remove(e.ID, Killed)
				e.Body.Pos = place()
				x.Add(e)
			case 2:
				e.Body.Pos = place()
				x.Moved(e)
			}
		}
		for _, c := range x.list {
			if c.stamp == x.stamp && !x.stirred.Load() {
				prepared++
			}
		}
		for range 8 {
			middle := place()
			box := Grow(geom.AABB{Min: middle, Max: middle}, r.Float64()*3, 1, r.Float64()*3)
			for rest, search := range map[bool][2]func(geom.AABB, func(*Entity) bool){false: {x.InBox, x.Near}, true: {x.Others, x.OthersNear}} {
				var found [2][]ID
				for i := range search {
					search[i](box, func(e *Entity) bool { found[i] = append(found[i], e.ID); return true })
					slices.Sort(found[i])
				}
				if !slices.Equal(found[0], found[1]) {
					t.Fatalf("round %d, without the common type %t: %v are in the box, but %v are found", round, rest, found[0], found[1])
				}
			}
		}
	}
	if prepared < 1000 {
		t.Errorf("chunks were prepared only %d times", prepared)
	}
}

// The closest ones of a type are found in a wide box, too, which Around does not search by tiles.
func TestAroundOfInAWideBox(t *testing.T) {
	x := NewIndex("minecraft:overworld")
	r := rand.New(rand.NewPCG(31, 32))
	for i := range ID(600) {
		e := at(i+1, r.Float64()*400-200, 64, r.Float64()*400-200, 1)
		e.Type = registry.ID(i % 4)
		if e.Type == 3 && e.Body.Pos.X < 0 {
			e.Type = 0
		}
		x.Add(e)
	}
	x.Arrange()
	wanted := KindsOf([]registry.ID{3})
	for range 200 {
		box := Grow(geom.AABB{}, 70+r.Float64()*100, 100, r.Float64()*150)
		var want, got []ID
		x.InBox(box, func(e *Entity) bool {
			if e.Type == 3 {
				want = append(want, e.ID)
			}
			return true
		})
		x.AroundOf(&wanted, box, func(e *Entity) bool { got = append(got, e.ID); return true })
		slices.Sort(want)
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Fatalf("%v are found in %v, want %v", got, box, want)
		}
	}
}

// BenchmarkHeap has every thing of a heap look for others once, as items do that are equally old, and lets every eighth one go.
func BenchmarkHeap(b *testing.B) {
	type search = func(*Index, geom.AABB, func(*Entity) bool)
	for _, where := range []struct {
		name string
		wide float64
	}{{"over a chunk", 16}, {"on one block", 0.7}} {
		for _, how := range []struct {
			name string
			search
			stir bool // somebody moves before each search
		}{{"others", (*Index).Others, false}, {"within", (*Index).OthersWithin, false}, {"others, moving", (*Index).Others, true}, {"within, moving", (*Index).OthersWithin, true}} {
			for _, n := range []int{100, 5000} {
				b.Run(fmt.Sprintf("%s/%s/%d", where.name, how.name, n), func(b *testing.B) {
					for b.Loop() {
						b.StopTimer()
						r := rand.New(rand.NewPCG(1, 1))
						x := NewIndex("a")
						var all []*Entity
						for i := range n {
							all = append(all, at(ID(i+1), 8+(r.Float64()-0.5)*where.wide, 64, 8+(r.Float64()-0.5)*where.wide, 0.25))
							x.Add(all[i])
						}
						b.StartTimer()
						for i, e := range all {
							if how.stir {
								x.Moved(all[n-1])
							}
							left := 32 // one in ten is of the same kind
							how.search(x, Grow(e.Body.Box(), 0.5, 0, 0.5), func(o *Entity) bool {
								if o.ID%10 == e.ID%10 {
									left--
								}
								return left > 0
							})
							if i%8 == 0 && i < n-1 {
								x.Remove(e.ID, Discarded)
							}
						}
					}
				})
			}
		}
	}
}

// A look into one corner of a full chunk does not take longer with everybody else in it, also after a few have gone.
func BenchmarkWithin(b *testing.B) {
	for name, search := range map[string]func(*Index, geom.AABB, func(*Entity) bool){"within": (*Index).Within, "in box": (*Index).InBox} {
		b.Run(name, func(b *testing.B) {
			r := rand.New(rand.NewPCG(1, 1))
			x := NewIndex("a")
			for i := range 2000 {
				x.Add(at(ID(i+1), r.Float64()*16, 64, r.Float64()*16, 0.25))
			}
			box := geom.AABB{Min: geom.Vec3{X: 3, Y: 64, Z: 3}, Max: geom.Vec3{X: 4, Y: 65, Z: 4}}
			n := 0
			visit := func(*Entity) bool { n++; return true }
			gone := ID(1)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if search(x, box, visit); i%8 == 0 && gone < 1500 {
					x.Remove(gone, Discarded)
					gone++
				}
			}
		})
	}
}
