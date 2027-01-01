package blocks

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Measured: how far a box takes along what floats in front of it. at is counted from the block in front.
func TestLidsPushWhatIsInFront(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, x := range []struct {
			facing, kind string
			at, want     geom.Vec3
		}{
			{"up", "cow", geom.Vec3{X: .5, Z: .5}, geom.Vec3{Y: 1.1}},
			{"up", "cow", geom.Vec3{X: .5, Y: .3, Z: .5}, geom.Vec3{Y: .77}},
			{"up", "cow", geom.Vec3{X: .5, Y: .45, Z: .5}, geom.Vec3{Y: .55}},
			{"up", "cow", geom.Vec3{X: .5, Y: .6, Z: .5}, geom.Vec3{Y: .44}},
			{"up", "cow", geom.Vec3{X: 1.2, Z: .5}, geom.Vec3{Y: 1.1}},
			{"up", "cow", geom.Vec3{X: 1.5, Z: .5}, geom.Vec3{}},
			{"up", "chicken", geom.Vec3{X: .5, Y: -.1, Z: .5}, geom.Vec3{Y: 1.1}},
			{"west", "cow", geom.Vec3{X: .6, Z: .5}, geom.Vec3{X: -1.1}},
			{"west", "chicken", geom.Vec3{X: .6, Z: .5}, geom.Vec3{X: -.88}},
			{"north", "villager", geom.Vec3{X: .5, Z: .6}, geom.Vec3{Z: -.99}},
			{"down", "chicken", geom.Vec3{X: .5, Y: .3, Z: .5}, geom.Vec3{Y: -.3}},
		} {
			if d.ID("minecraft:entity_type", key.MC(x.kind)) == registry.None {
				continue // of the made up data
			}
			s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(4, 2, 4)
			s.put(at, "shulker_box[facing="+x.facing+"]")
			front := map[string]pos{"up": p3(4, 3, 4), "west": p3(3, 2, 4), "north": p3(4, 2, 3), "down": p3(4, 1, 4)}[x.facing].Corner()
			e := s.crowd.add(x.kind, front.Plus(x.at))
			e.Body.Vel.X = .01
			s.b.Opened(s.l.Level, at)
			s.run(20)
			far := e.Body.Pos.Minus(front.Plus(x.at))
			if math.Abs(far.X-x.want.X) > 1e-6 || math.Abs(far.Y-x.want.Y) > 1e-6 || math.Abs(far.Z-x.want.Z) > 1e-6 || e.Body.Vel.X != .01 {
				t.Errorf("%s on a box that faces %s from %v: moved by %v and %v fast, want %v", x.kind, x.facing, x.at, far, e.Body.Vel, x.want)
			}
		}
	})
}

// An open lid is half a block high for everybody, and goes down again when nobody looks into the box any more.
func TestOpenLidsAreSolid(t *testing.T) {
	s, at := newScene(t).floor(), p3(4, 1, 4)
	s.put(at, "shulker_box[facing=up]")
	solid := func(what string, want float64) {
		t.Helper()
		list, got := s.l.Ents.(*entity.Index).Lids, 0.0
		if len(list) == 1 {
			got = list[0].Max.Y - 2
		}
		if len(list) > 1 || math.Abs(got-want) > 1e-6 {
			t.Errorf("%s: %v, want a height of %v", what, list, want)
		}
	}
	s.run(1)
	solid("shut", 0)
	s.b.Opened(s.l.Level, at)
	s.run(4)
	solid("after 4 ticks", .2)
	s.run(20)
	solid("open", .5)
	s.b.Closed(s.l.Level, at)
	e := s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 2, Z: 4.5})
	s.run(3)
	solid("3 ticks after it was shut", .35)
	s.b.Opened(s.l.Level, at)
	s.run(1)
	solid("opened anew", .4)
	if y := e.Body.Pos.Y; math.Abs(y-2.11) > 1e-6 {
		t.Errorf("only an opening lid pushes, and that by 0.11: %v", y)
	}
	s.b.Closed(s.l.Level, at)
	s.run(20)
	solid("shut again", 0)
	s.b.Opened(s.l.Level, at)
	s.run(5)
	s.put(at, "air")
	s.run(1)
	solid("broken", 0)
	if len(s.l.boxes) != 0 {
		t.Errorf("still watched: %v", s.l.boxes)
	}
}
