package blocks

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// pips gives seeds for every table.
type pips struct {
	spoils
	what item.Stack
}

func (x pips) Roll(_ *tick.Level, dst []item.Stack, _ key.Key, _ *Broken) []item.Stack {
	return append(dst, x.what)
}

// TestSeedsComeOutOfTheCarvedSide: Paper 1.21.11 and 26.4.1 always let them out at the same place.
func TestSeedsComeOutOfTheCarvedSide(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		for side, want := range map[geom.Face]geom.Vec3{geom.West: {X: -0.15, Y: 1.1, Z: 2.5}, geom.South: {X: 0.5, Y: 1.1, Z: 3.15}} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			s.b.env.Spoils = pips{spoils{s.data}, s.item("stone", 4)}
			at, p := p3(0, 1, 2), s.player()
			s.put(at, "pumpkin")
			p.hold("shears", 1)
			if p.click(at, side); len(s.crowd.served) != 1 {
				t.Fatalf("%d stacks come out", len(s.crowd.served))
			}
			got, speed, way := s.crowd.served[0][0], s.crowd.served[0][1], want
			way.X, way.Z = math.Round((want.X-0.5)/0.65)*0.05, math.Round((want.Z-2.5)/0.65)*0.05
			if math.Abs(got.X-want.X)+math.Abs(got.Y-want.Y)+math.Abs(got.Z-want.Z) > 1e-9 {
				t.Errorf("out of the side %d they come at %v, want %v", side, got, want)
			}
			if speed.Y != 0.05 || speed.X < way.X || speed.X > way.X+0.02 || speed.Z < way.Z || speed.Z > way.Z+0.02 {
				t.Errorf("out of the side %d they come with %v", side, speed)
			}
		}
	})
}

// TestHoesPullRootsOut: in the versions before 26.3 no table says so.
func TestHoesPullRootsOut(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" || d.Version.Protocol >= newTools {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at, p := p3(0, 1, 2), s.player()
		s.put(at, "rooted_dirt")
		p.hold("iron_hoe", 1)
		p.click(at, geom.West)
		if s.expect(at, "dirt"); s.crowd.dropped["hanging_roots"] != 1 {
			t.Errorf("out of the dirt come %v", s.crowd.dropped)
		}
	})
}
