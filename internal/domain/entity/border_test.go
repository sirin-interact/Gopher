package entity_test

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// crooked is the border of all recordings: 40.5 wide around 0.3 0.7. In whole blocks it goes from -20 to 21.
var crooked = entity.Border{West: -19.95, North: -19.55, East: 20.55, South: 20.95}

// Every line is one tick on the official server, in the air and without weight.
func TestBorderStopsAsMeasured(t *testing.T) {
	thing, pig, boat, ghast, giant := entity.Size{Width: 0.25, Height: 0.25}, entity.Size{Width: 0.9, Height: 0.9}, entity.Size{Width: 1.375, Height: 0.5625}, entity.Size{Width: 4, Height: 4}, entity.Size{Width: 3.6, Height: 12}
	space := entity.NewShapes(entitytest.New()).Space(entitytest.NewBlocks(entitytest.New(), 8))
	for _, c := range []struct {
		name         string
		size         entity.Size
		x, z         float64
		dx, dz       float64
		wantX, wantZ float64
	}{
		{name: "not there yet", size: thing, x: 19.65, dx: 1, wantX: 20.65},
		{name: "beyond the line, in the last block", size: thing, x: 20.5, dx: 0.3, wantX: 20.8},
		{name: "east", size: thing, x: 20.15, dx: 1, wantX: 20.875},
		{name: "fast and from afar", size: thing, x: 14.55, dx: 9, wantX: 20.875},
		{name: "west", size: thing, x: -19.7, dx: -0.3, wantX: -19.875},
		{name: "north", size: thing, x: 1.5, z: -17.5, dz: -3, wantX: 1.5, wantZ: -19.875},
		{name: "south", size: thing, x: 1.5, z: 19.5, dz: 3, wantX: 1.5, wantZ: 20.875},
		{name: "corner", size: thing, x: 19.5, z: 19.5, dx: 3, dz: 3, wantX: 20.875, wantZ: 20.875},
		{name: "away from it", size: thing, x: 20.6, dx: -3, wantX: 17.6},
		{name: "back from outside", size: thing, x: 23.5, dx: -3, wantX: 20.5},
		{name: "on outside", size: thing, x: 21.6, dx: 3, wantX: 24.6},
		{name: "pig", size: pig, x: 12.45, dx: 9, wantX: 20.55},
		{name: "boat", size: boat, x: 13.55, dx: 9, wantX: 20.3125},
		{name: "ghast", size: ghast, x: 12.45, dx: 9, wantX: 19},
		{name: "giant that is in the wall already", size: giant, x: 19.55, dx: 9, wantX: 28.55},
		{name: "one way through, the other not", size: pig, x: 20.7, z: 18.5, dx: 3, dz: 3, wantX: 23.7, wantZ: 20.55},
		{name: "along outside", size: pig, x: 23.5, z: 19.5, dz: 3, wantX: 23.5, wantZ: 20.55},
		{name: "along farther outside", size: pig, x: 26.5, z: 19.5, dz: 3, wantX: 26.5, wantZ: 22.5},
		{name: "a thing along outside", size: thing, x: 22.6, z: 20.5, dz: 3, wantX: 22.6, wantZ: 20.875},
		{name: "a thing along farther outside", size: thing, x: 26.5, z: 20.5, dz: 3, wantX: 26.5, wantZ: 23.5},
		{name: "around the corner", size: pig, x: 26.5, z: 24.5, dx: -9, wantX: 21.45, wantZ: 24.5},
		{name: "a pig where the walls end", size: pig, x: 24.4, z: 19.5, dz: 3, wantX: 24.4, wantZ: 20.55},
		{name: "a pig behind their end", size: pig, x: 24.5, z: 19.5, dz: 3, wantX: 24.5, wantZ: 22.5},
		{name: "a thing where the walls end", size: thing, x: 23.75, z: 20.5, dz: 3, wantX: 23.75, wantZ: 20.875},
		{name: "a thing behind their end", size: thing, x: 23.85, z: 20.5, dz: 3, wantX: 23.85, wantZ: 23.5},
		{name: "corner from outside", size: pig, x: 21.7, z: 21.8, dx: -3, dz: -3, wantX: 21.45, wantZ: 21.45},
		{name: "past the corner", size: pig, x: 24.5, z: 24.5, dx: -3, dz: -4, wantX: 21.5, wantZ: 21.45},
		{name: "along another side", size: pig, x: 19, z: -22.5, dx: 3, wantX: 20.55, wantZ: -22.5},
	} {
		body := entity.Body{Pos: geom.Vec3{X: c.x, Y: 80, Z: c.z}, Vel: geom.Vec3{X: c.dx, Z: c.dz}, Size: c.size}
		space.Border = &crooked
		hit, ok := space.Move(&body, &entity.Traits{Drag: 0.98, Step: 0.6})
		if want := (geom.Vec3{X: c.wantX, Y: 80, Z: c.wantZ}); !ok || distance(body.Pos, want) > closeToWall {
			t.Errorf("%s: at %v, want %v", c.name, body.Pos, want)
		}
		if x, z := math.Abs(c.wantX-c.x-c.dx) > closeToWall, math.Abs(c.wantZ-c.z-c.dz) > closeToWall; hit.X != x || hit.Z != z {
			t.Errorf("%s: it hit %+v", c.name, hit)
		}
	}
}

const closeToWall = 1e-6

func TestBorderDoesNotLiftWhoWalks(t *testing.T) {
	d := entitytest.New()
	blocks := entitytest.NewBlocks(d, 8)
	blocks.Fill(-30, 63, -30, 30, 63, 30, "stone")
	space := entity.NewShapes(d).Space(blocks)
	space.Border = &crooked
	body := entity.Body{Pos: geom.Vec3{X: 20.3, Y: 64, Z: 0.5}, Size: entity.Size{Width: 0.6, Height: 1.95}, OnGround: true}
	for range 10 {
		body.Vel = geom.Vec3{X: 0.3, Y: -0.08, Z: 0.1}
		if _, ok := space.Move(&body, &entity.Traits{Gravity: 0.08, Drag: 0.98, Step: 1, Living: true}); !ok || !body.OnGround || body.Pos.Y != 64 {
			t.Fatalf("at %v, on the ground %v", body.Pos, body.OnGround)
		}
	}
	if math.Abs(body.Pos.X-20.7) > closeToWall || math.Abs(body.Pos.Z-1.5) > closeToWall {
		t.Errorf("slid to %v", body.Pos)
	}
}

func TestBorderReaches(t *testing.T) {
	size := entity.Size{Width: 0.25, Height: 0.25}
	for x, want := range map[float64]bool{
		0: false, 20.8: false, 20.86: false, 20.88: true, 20.95: true, 21.2: true, 21.5: true, 21.54: true, 21.56: false, 21.6: false, 30: false,
		-19.8: false, -19.93: true, -20.2: true, -20.94: true, -20.96: false, -21.5: false,
	} {
		if got := crooked.Reaches(size.At(geom.Vec3{X: x, Y: 64, Z: 0.5})); got != want {
			t.Errorf("a thing at %v: %v", x, got)
		}
	}
	for p, want := range map[geom.BlockPos]bool{
		{X: 20}: true, {X: 21}: false, {X: -19}: true, {X: -20}: false, {Z: 20}: true, {Z: 21}: false, {Z: -19}: true, {Z: -20}: false,
	} {
		if crooked.Holds(p) != want {
			t.Errorf("block %v: %v", p, !want)
		}
	}
	if b := entity.NoBorder; !b.Holds(geom.BlockPos{X: 30_000_000, Z: -30_000_000}) || b.Reaches(size.At(geom.Vec3{X: 3e7})) || b.Touches(size.At(geom.Vec3{})) {
		t.Error("a level without a border has one")
	}
}

func BenchmarkMoveAtBorder(b *testing.B) {
	d := entitytest.New()
	blocks := entitytest.NewBlocks(d, 2)
	blocks.Fill(-24, 63, -24, 24, 63, 24, "stone")
	for name, border := range map[string]*entity.Border{"none": nil, "far": &entity.NoBorder, "near": &crooked} {
		b.Run(name, func(b *testing.B) {
			space := entity.NewShapes(d).Space(blocks)
			space.Border = border
			traits := entity.Traits{Gravity: 0.04, Drag: 0.98}
			b.ReportAllocs()
			for range b.N {
				body := entity.Body{Pos: geom.Vec3{X: 20.8, Y: 64.02, Z: 0.5}, Vel: geom.Vec3{X: 0.1, Y: -0.04, Z: 0.1}, Size: entity.Size{Width: 0.25, Height: 0.25}}
				space.Move(&body, &traits)
			}
		})
	}
}
