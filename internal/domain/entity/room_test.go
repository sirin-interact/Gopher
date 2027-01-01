package entity_test

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// The ways are those of cows without gravity on the official 1.21.11 and 26.4.1, which got twice as large with their feet at a height of 8.
func TestRoomOfWhatGrows(t *testing.T) {
	d := entitytest.New()
	shapes := entity.NewShapes(d)
	type fill struct {
		from, to [3]int32
		what     string
	}
	wall := func(x int32) fill { return fill{[3]int32{x, 0, -2}, [3]int32{x, 20, 2}, "stone"} }
	flat := func(y int32, what string) fill { return fill{[3]int32{-2, y, -2}, [3]int32{2, y, 2}, what} }
	ring := func(y int32) []fill {
		return []fill{{[3]int32{-1, y, -2}, [3]int32{-1, y, 2}, "stone"}, {[3]int32{1, y, -2}, [3]int32{1, y, 2}, "stone"}, {[3]int32{0, y, -2}, [3]int32{0, y, -1}, "stone"}, {[3]int32{0, y, 1}, [3]int32{0, y, 2}, "stone"}}
	}
	for _, c := range []struct {
		name   string
		x, y   float64
		blocks []fill
		way    geom.Vec3
		stays  bool
	}{
		{"in the air", 0.5, 8, nil, geom.Vec3{Y: -0.7}, false}, {"on the floor", 0.5, 8, []fill{flat(7, "stone")}, geom.Vec3{}, false},
		{"just above the floor", 0.5, 8.3, []fill{flat(7, "stone")}, geom.Vec3{Y: -0.3}, false}, {"above half a block", 0.5, 8, []fill{flat(7, "oak_slab")}, geom.Vec3{Y: -0.5}, false},
		{"below a roof", 0.5, 8.5, []fill{flat(10, "stone")}, geom.Vec3{Y: -1.3}, false}, {"between floor and roof", 0.5, 8, []fill{flat(7, "stone"), flat(10, "stone")}, geom.Vec3{}, true},
		{"at a wall", 0.5, 8, []fill{wall(1)}, geom.Vec3{X: -0.4, Y: -0.7}, false}, {"at a wall on the floor", 0.5, 8, []fill{wall(1), flat(7, "stone")}, geom.Vec3{X: -0.4}, false},
		{"at a fence", 0.5, 8, []fill{{[3]int32{1, 0, -2}, [3]int32{1, 20, 2}, "oak_fence"}}, geom.Vec3{X: -0.025, Y: -0.7}, false},
		{"in a corner", 0.5, 8, []fill{wall(1), {[3]int32{-2, 0, 1}, [3]int32{2, 20, 1}, "stone"}}, geom.Vec3{X: -0.4, Y: -0.7, Z: -0.4}, false},
		{"between walls", 0.5, 8, []fill{wall(-1), wall(1)}, geom.Vec3{}, true}, {"between walls farther apart", 0.5, 8, []fill{wall(-2), wall(1)}, geom.Vec3{X: -0.4, Y: -0.7}, false},
		{"beside the edge of a floor", 0.5, 8, []fill{{[3]int32{1, 7, -2}, [3]int32{2, 7, 2}, "stone"}}, geom.Vec3{X: -0.4, Y: -0.7}, false},
		{"beside the edge of a roof", 0.5, 8, []fill{{[3]int32{1, 10, -2}, [3]int32{2, 10, 2}, "stone"}}, geom.Vec3{Y: -0.8}, false},
		{"above a hole, 0.69 blocks away", 0.5, 7.59, ring(9), geom.Vec3{Y: -1.39}, false}, {"above a hole, 0.71 blocks away", 0.5, 7.61, ring(9), geom.Vec3{}, true},
		{"0.46 blocks beside a gap", 0.56, 8, []fill{{[3]int32{1, 7, -2}, [3]int32{3, 7, 2}, "stone"}, {[3]int32{1, 10, -2}, [3]int32{3, 10, 2}, "stone"}}, geom.Vec3{}, true},
		{"in a block", 0.5, 8, []fill{flat(8, "stone")}, geom.Vec3{}, true},
	} {
		blocks := entitytest.NewBlocks(d, 4)
		for _, f := range c.blocks {
			blocks.Fill(f.from[0], f.from[1], f.from[2], f.to[0], f.to[1], f.to[2], f.what)
		}
		at := geom.Vec3{X: c.x, Y: c.y, Z: 0.5}
		got, ok := shapes.Space(blocks).Room(at, entity.Size{Width: 0.9, Height: 1.4}, entity.Size{Width: 1.8, Height: 2.8}, entity.Stance{})
		if ok == c.stays || distance(got, at.Plus(c.way)) > 1e-6 {
			t.Errorf("a cow %s goes %v, %v, want %v", c.name, got.Minus(at), ok, c.way)
		}
	}
}
