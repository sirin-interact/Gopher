package entity_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func TestTrace(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 2)
	b.Put(3, 64, 0, "stone")
	b.Put(6, 64, 0, "oak_slab")
	b.Put(0, 64, 4, "oak_fence")
	b.Put(0, 64, 8, "water")
	b.Put(0, 64, 10, "short_grass")
	space := entity.NewShapes(d).Space(b)
	v := func(x, y, z float64) geom.Vec3 { return geom.Vec3{X: x, Y: y, Z: z} }
	for _, c := range []struct {
		name     string
		from, to geom.Vec3
		hit      bool
		want     entity.Strike
	}{
		{"a side", v(0.5, 64.5, 0.5), v(8, 64.5, 0.5), true, entity.Strike{At: v(3, 64.5, 0.5), Block: geom.BlockPos{X: 3, Y: 64}, Face: geom.West}},
		{"the other side", v(5.5, 64.5, 0.5), v(-8, 64.5, 0.5), true, entity.Strike{At: v(4, 64.5, 0.5), Block: geom.BlockPos{X: 3, Y: 64}, Face: geom.East}},
		{"from above", v(3.5, 70, 0.5), v(3.5, 60, 0.5), true, entity.Strike{At: v(3.5, 65, 0.5), Block: geom.BlockPos{X: 3, Y: 64}, Face: geom.Up}},
		{"over it", v(0.5, 65.5, 0.5), v(8, 65.5, 0.5), false, entity.Strike{}},
		{"over a slab", v(5.5, 64.75, 0.5), v(8, 64.75, 0.5), false, entity.Strike{}},
		{"into a slab", v(5.5, 64.25, 0.5), v(8, 64.25, 0.5), true, entity.Strike{At: v(6, 64.25, 0.5), Block: geom.BlockPos{X: 6, Y: 64}, Face: geom.West}},
		{"beside a fence", v(0.1, 64.5, 0.5), v(0.1, 64.5, 6), false, entity.Strike{}},
		{"a fence", v(0.5, 64.5, 0.5), v(0.5, 64.5, 6), true, entity.Strike{At: v(0.5, 64.5, 4.375), Block: geom.BlockPos{Y: 64, Z: 4}, Face: geom.North}},
		{"water and grass", v(0.5, 64.5, 7), v(0.5, 64.5, 12), false, entity.Strike{}},
		{"too short", v(0.5, 64.5, 0.5), v(2.9, 64.5, 0.5), false, entity.Strike{}},
		{"out of the loaded world", v(20, 64.5, 0.5), v(400, 64.5, 0.5), false, entity.Strike{}},
		{"nowhere", v(0.5, 64.5, 0.5), v(0.5, 64.5, 0.5), false, entity.Strike{}},
		{"no number", v(math.NaN(), 64.5, 0.5), v(0.5, math.Inf(1), 0.5), false, entity.Strike{}},
	} {
		got, hit := space.Trace(c.from, c.to)
		if hit != c.hit || got.Block != c.want.Block || got.Face != c.want.Face || distance(got.At, c.want.At) > 1e-9 {
			t.Errorf("%s: %+v %v, want %+v %v", c.name, got, hit, c.want, c.hit)
		}
	}
	if hit, ok := space.Trace(v(3.2, 64.5, 0.5), v(8, 64.5, 0.5)); !ok || hit.Block != (geom.BlockPos{X: 3, Y: 64}) || hit.Face != geom.West {
		t.Errorf("from inside of a block: %+v %v", hit, ok)
	}
}

// TestTraceFindsTheFirstBlock compares rays with small steps along the same way.
func TestTraceFindsTheFirstBlock(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 2)
	r := rand.New(rand.NewPCG(8, 9))
	for range 700 {
		b.Put(r.Int32N(20)-10, 60+r.Int32N(12), r.Int32N(20)-10, []string{"stone", "oak_slab", "chest", "oak_stairs[facing=west]"}[r.IntN(4)])
	}
	space := entity.NewShapes(d).Space(b)
	hits := 0
	for range 1500 {
		p := func() geom.Vec3 {
			return geom.Vec3{X: r.Float64()*20 - 10, Y: 60 + r.Float64()*12, Z: r.Float64()*20 - 10}
		}
		from, to := p(), p()
		point := entity.Size{Width: 1e-9, Height: 1e-9}
		if !space.Free(point.At(from), entity.Stance{}) {
			continue
		}
		hit, ok := space.Trace(from, to)
		const steps = 2000
		first := 1.0
		for i := range steps {
			share := float64(i) / steps
			at := geom.Vec3{X: from.X + (to.X-from.X)*share, Y: from.Y + (to.Y-from.Y)*share, Z: from.Z + (to.Z-from.Z)*share}
			if !space.Free(point.At(at), entity.Stance{}) {
				first = share
				break
			}
		}
		if !ok {
			// The steps may see an edge that the ray only touches, but never the other way round.
			if first < 1 {
				t.Fatalf("from %v to %v nothing is hit, steps find something after %v", from, to, first)
			}
			continue
		}
		hits++
		length := math.Hypot(math.Hypot(to.X-from.X, to.Y-from.Y), to.Z-from.Z)
		way := math.Hypot(math.Hypot(hit.At.X-from.X, hit.At.Y-from.Y), hit.At.Z-from.Z)
		if way/length > max(first, 0.001)+1e-9 {
			t.Fatalf("from %v to %v something is hit after %v, steps find it after %v", from, to, way/length, first)
		}
		if first < 1 && way/length < first-2.0/steps && space.Free(point.At(geom.Vec3{
			X: from.X + (to.X-from.X)*(way/length+1e-6), Y: from.Y + (to.Y-from.Y)*(way/length+1e-6), Z: from.Z + (to.Z-from.Z)*(way/length+1e-6),
		}), entity.Stance{}) {
			t.Fatalf("from %v to %v there is nothing at %v", from, to, hit)
		}
	}
	if hits < 300 {
		t.Errorf("only %d rays hit something", hits)
	}
}

func TestTraceDoesNotAllocate(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 2)
	b.Put(5, 64, 0, "oak_stairs[facing=west]")
	space := entity.NewShapes(d).Space(b)
	from, to := geom.Vec3{X: 0.5, Y: 64.2, Z: 0.5}, geom.Vec3{X: 9, Y: 64.4, Z: 0.6}
	space.Trace(from, to)
	if n := testing.AllocsPerRun(100, func() { space.Clear(from, to) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// plain hides from a space that its blocks are those of a world, so that it asks for every block on a way.
type plain struct{ world.Blocks }

func newWorld(t testing.TB, d *registry.Data, sections, radius int32) *world.World {
	t.Helper()
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	slots, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { slots.Close() })
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -16, Sections: sections}
	if err := dim.Bind(slots, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	for x := -radius; x < radius; x++ {
		for z := -radius; z < radius; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				t.Fatal(err)
			}
		}
	}
	return w
}

// A ray that knows which sections are nothing but air hits what one hits that looks at every block: through land, through the
// air above it, beyond the height of the world and where no chunk is loaded, and after blocks have changed.
func TestTraceThroughSections(t *testing.T) {
	d := entitytest.New()
	w := newWorld(t, d, 4, 2)
	shapes := entity.NewShapes(d)
	quick, slow := shapes.Space(w), shapes.Space(plain{w})
	r := rand.New(rand.NewPCG(11, 12))
	var states []registry.State
	for _, name := range []string{"stone", "oak_slab", "chest", "oak_stairs[facing=west]", "oak_fence", "water", "short_grass"} {
		s, err := d.ParseState(name)
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, s)
	}
	put := func(n int, low, high int32) {
		for range n {
			w.Set(geom.BlockPos{X: r.Int32N(64) - 32, Y: low + r.Int32N(high-low), Z: r.Int32N(64) - 32}, states[r.IntN(len(states))])
		}
	}
	put(6000, -16, 10) // land below, a few things in the air, and whole sections of nothing
	put(40, 10, 48)
	hits, misses := 0, 0
	for round := range 6000 {
		p := func() geom.Vec3 {
			return geom.Vec3{X: r.Float64()*90 - 45, Y: r.Float64()*90 - 30, Z: r.Float64()*90 - 45}
		}
		from, to := p(), p()
		if round%3 == 0 { // a short way, as most are
			to = geom.Vec3{X: from.X + r.Float64()*12 - 6, Y: from.Y + r.Float64()*12 - 6, Z: from.Z + r.Float64()*12 - 6}
		}
		got, hit := quick.Trace(from, to)
		want, there := slow.Trace(from, to)
		if hit != there || got != want {
			t.Fatalf("round %d: from %v to %v the ray hits %+v %v, block by block %+v %v", round, from, to, got, hit, want, there)
		}
		if hit {
			hits++
		} else {
			misses++
		}
		if round%50 == 0 {
			at := geom.BlockPos{X: r.Int32N(64) - 32, Y: r.Int32N(64) - 16, Z: r.Int32N(64) - 32}
			if w.Set(at, states[r.IntN(len(states))]); r.IntN(2) == 0 {
				w.Set(at, 0)
			}
		}
	}
	if hits < 1000 || misses < 1000 {
		t.Errorf("%d rays hit something and %d nothing, that is no good test", hits, misses)
	}
}

// BenchmarkSight is a look from one being at another over land, and one high above it.
func BenchmarkSight(b *testing.B) {
	d := entitytest.New()
	w := newWorld(b, d, 24, 4)
	stone, _ := d.ParseState("stone")
	for x := int32(-64); x < 64; x++ {
		for z := int32(-64); z < 64; z++ {
			for y := int32(0); y <= 3+(x/9+z/7)%2; y++ {
				w.Set(geom.BlockPos{X: x, Y: y, Z: z}, stone)
			}
		}
	}
	shapes := entity.NewShapes(d)
	for _, c := range []struct {
		name   string
		blocks world.Blocks
		height float64
	}{{"over land", w, 6.6}, {"over land, block by block", plain{w}, 6.6}, {"in the air", w, 80.6}, {"in the air, block by block", plain{w}, 80.6}} {
		b.Run(c.name, func(b *testing.B) {
			space := shapes.Space(c.blocks)
			from, to := geom.Vec3{X: -20.5, Y: c.height, Z: -11.5}, geom.Vec3{X: 9.5, Y: c.height + 1, Z: 14.5}
			for b.Loop() {
				if !space.Clear(from, to) {
					b.Fatal("something is in the way")
				}
			}
		})
	}
}
