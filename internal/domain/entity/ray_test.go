package entity_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
