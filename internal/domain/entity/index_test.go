package entity

import (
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

// TestIndexModel compares the index with a plain list after random changes.
func TestIndexModel(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	x := NewIndex("minecraft:overworld")
	x.Common = 2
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
	if all != len(model) || seen != len(chunks) {
		t.Fatalf("%d entities in %d chunks, want %d in %d", all, seen, len(model), len(chunks))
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
