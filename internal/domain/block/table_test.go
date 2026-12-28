package block_test

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func newTable(t testing.TB) *block.Table {
	t.Helper()
	table, err := block.New(blocktest.New())
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// Whatever a state says is what it was told, for every property of every state.
func TestPropertiesAgreeWithTheirNames(t *testing.T) {
	table := newTable(t)
	d := table.Data
	for s := range registry.State(len(d.States)) {
		b := d.BlockOf(s)
		for name, p := range map[string]block.Property{"facing": block.Facing, "open": block.Open, "power": block.Power, "age": block.Age, "waterlogged": block.Waterlogged} {
			word, ok := b.Value(s, name)
			if ok != table.Has(s, p) {
				t.Fatalf("%s: has %s is %t", d.AppendState(nil, s), name, !ok)
			}
			if !ok {
				if table.Get(s, p) != 0 || table.With(s, p, 1) != s {
					t.Fatalf("%s: a missing %s has an effect", d.AppendState(nil, s), name)
				}
				continue
			}
			for v := range 16 {
				next := table.With(s, p, v)
				if got := table.Get(next, p); next != s && got != v {
					t.Fatalf("%s with %s %d says %d", d.AppendState(nil, s), name, v, got)
				}
			}
			if name == "facing" && [6]string{"down", "up", "north", "south", "west", "east"}[table.Facing(s)] != word {
				t.Fatalf("%s faces %d", d.AppendState(nil, s), table.Facing(s))
			}
			if name == "open" && table.Is(s, p) != (word == "true") {
				t.Fatalf("%s is open: %t", d.AppendState(nil, s), table.Is(s, p))
			}
		}
	}
}

func TestLookupsDoNotAllocate(t *testing.T) {
	table := newTable(t)
	s, _ := table.Find("minecraft:oak_stairs")
	set := table.Class("StairBlock")
	n := testing.AllocsPerRun(100, func() {
		s = table.Turn(s, block.Opposite(table.Facing(s)))
		s = table.Put(s, block.Waterlogged, !table.Is(s, block.Waterlogged))
		if !table.In(s, set) || table.Liquid(s) == block.Lava || table.Sealed(s, 1, geom.North) && table.Sturdy(s, geom.Up, block.Full) {
			t.Error("wrong answer")
		}
	})
	if n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestDirections(t *testing.T) {
	for _, f := range block.Sides {
		if block.Left(block.Right(f)) != f || block.Right(block.Right(f)) != block.Opposite(f) {
			t.Errorf("turning %d does not come back", f)
		}
		if at := block.Next(geom.BlockPos{}, f); block.AxisOf(f) == block.AxisX != (at.X != 0) {
			t.Errorf("%d leads to %v", f, at)
		}
	}
	if block.Right(geom.North) != geom.East {
		t.Error("clockwise from north is not east")
	}
	for yaw, want := range map[float32]geom.Face{0: geom.South, 89: geom.West, 180: geom.North, -90: geom.East, 270: geom.East, 44: geom.South, -46: geom.East, 3645: geom.West} {
		if got := block.Looking(yaw); got != want {
			t.Errorf("yaw %v looks to %d, want %d", yaw, got, want)
		}
	}
	for _, c := range []struct {
		yaw, pitch float32
		want       [3]geom.Face
	}{{0, 80, [3]geom.Face{geom.Down, geom.South, geom.West}}, {90, -10, [3]geom.Face{geom.West, geom.Up, geom.South}}, {200, 30, [3]geom.Face{geom.North, geom.Down, geom.East}}} {
		got := block.Gaze(geom.Rot{Yaw: c.yaw, Pitch: c.pitch})
		if got[0] != c.want[0] || got[1] != c.want[1] || got[5] != block.Opposite(got[0]) {
			t.Errorf("%v/%v looks to %v, want %v first", c.yaw, c.pitch, got, c.want)
		}
	}
}

func TestRays(t *testing.T) {
	at, face, hit := block.Clip(block.Cube, geom.Vec3{X: -1, Y: 0.5, Z: 0.5}, geom.Vec3{X: 3, Y: 0.5, Z: 0.5})
	if !hit || at != 0.25 || face != geom.West {
		t.Errorf("hit %t at %v on %d", hit, at, face)
	}
	if _, _, hit := block.Clip(block.Cube, geom.Vec3{X: -1, Y: 1.5, Z: 0.5}, geom.Vec3{X: 3, Y: 1.5, Z: 0.5}); hit {
		t.Error("a ray above the cube hits it")
	}
	var way []geom.BlockPos
	block.Walk(geom.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, geom.Vec3{X: 2.5, Y: 1.4, Z: 0.5}, func(p geom.BlockPos) bool {
		way = append(way, p)
		return true
	})
	want := []geom.BlockPos{{}, {X: 1}, {X: 1, Y: 1}, {X: 2, Y: 1}}
	if len(way) != len(want) {
		t.Fatalf("way %v", way)
	}
	for i := range want {
		if way[i] != want[i] {
			t.Errorf("step %d is %v, want %v", i, way[i], want[i])
		}
	}
	steps := 0
	block.Walk(geom.Vec3{}, geom.Vec3{X: math.NaN()}, func(geom.BlockPos) bool { steps++; return steps < 10 })
	if steps != 1 {
		t.Errorf("a way to nowhere has %d steps", steps)
	}
}

func TestCovers(t *testing.T) {
	half := func(x0, x1 float64) geom.AABB {
		return geom.AABB{Min: geom.Vec3{X: x0}, Max: geom.Vec3{X: x1, Y: 1, Z: 1}}
	}
	left, right := half(0, 0.5), half(0.5, 1)
	for _, c := range []struct {
		boxes, more []geom.AABB
		side        geom.Face
		want        bool
	}{
		{[]geom.AABB{left}, nil, geom.North, false}, {[]geom.AABB{left, right}, nil, geom.North, true}, {[]geom.AABB{left}, []geom.AABB{right}, geom.South, true},
		{[]geom.AABB{left}, nil, geom.West, true}, {[]geom.AABB{left}, nil, geom.East, false}, {nil, []geom.AABB{left}, geom.East, true}, {nil, nil, geom.Up, false},
	} {
		if got := block.Covers(block.Whole, c.side, c.boxes, c.more); got != c.want {
			t.Errorf("%v and %v cover side %d: %t", c.boxes, c.more, c.side, got)
		}
	}
}

func BenchmarkGet(b *testing.B) {
	table := newTable(b)
	s, _ := table.Find("minecraft:redstone_wire")
	for b.Loop() {
		s = table.With(s, block.Power, 15-table.Get(s, block.Power))
	}
}
