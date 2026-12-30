package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestPowerThatLightsTNT(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			name string
			put  map[pos]string
			want bool
		}{
			{"nothing", nil, false},
			{"a block of redstone beside", map[pos]string{p3(1, 1, 0): "redstone_block"}, true},
			{"a block of redstone above", map[pos]string{p3(0, 2, 0): "redstone_block"}, true},
			{"a block of redstone below", map[pos]string{p3(0, 0, 0): "redstone_block"}, true},
			{"a block of redstone two away", map[pos]string{p3(2, 1, 0): "redstone_block"}, false},
			{"stone with a lever", map[pos]string{p3(1, 1, 0): "stone", p3(2, 1, 0): "lever[face=wall,facing=east,powered=true]"}, true},
			{"a lever that is on", map[pos]string{p3(0, 1, 0): "lever[face=floor,powered=true]"}, true},
			{"a lever that is off", map[pos]string{p3(0, 1, 0): "lever[face=floor,powered=false]"}, false},
			{"a lamp that burns", map[pos]string{p3(1, 1, 0): "redstone_lamp[lit=true]"}, false},
		} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			for p, text := range c.put {
				s.raw(p, text)
			}
			if got := s.b.Powered(s.l.Level, p3(0, 1, 0)); got != c.want {
				t.Errorf("%s: power %t", c.name, got)
			}
		}
	})
}

func TestBlocksSettle(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.raw(p3(0, 0, 0), "stone")
		s.raw(p3(4, 0, 0), "grass_block")
		for _, c := range []struct {
			block string
			at    pos
			as    string
			stays bool
		}{{"stone", p3(0, 1, 0), "stone", true}, {"dandelion", p3(0, 1, 0), "air", true}, {"dandelion", p3(4, 1, 0), "dandelion", true}, {"cactus", p3(4, 1, 0), "cactus", false}} {
			if as, ok := s.b.Settles(s.l.Level, c.at, s.state(c.block)); ok != c.stays || as != s.state(c.as) {
				t.Errorf("%s at %v: %s, %t", c.block, c.at, s.b.data.BlockOf(as).Key, ok)
			}
		}
	})
}

// flammable are beings that a dispenser lights.
type flammable struct {
	Beings
	lit int
}

func (f *flammable) Dispense(at Place, way geom.Face, kind string, s item.Stack, how *registry.Dispense) (item.Stack, bool) {
	if kind == "ignite" {
		f.lit++
		return s, true
	}
	return f.Beings.Dispense(at, way, kind, s, how)
}

func TestDispensersLightBeingsFirst(t *testing.T) {
	for _, there := range []bool{false, true} {
		var beings *flammable
		s := newScene(t, func(env *Env) {
			if beings = (&flammable{Beings: env.Beings}); there {
				env.Beings = beings
			}
		}).floor()
		at, front := p3(0, 1, 0), p3(1, 1, 0)
		s.put(at, "dispenser[facing=east]")
		s.stock(at, 0, "flint_and_steel", 1)
		tickDispenser(s.l, at, s.l.get(at))
		if lit := s.name(front) == "fire"; lit == there || (beings.lit == 1) != there {
			t.Errorf("beings %t: fire %t, %d beings lit", there, lit, beings.lit)
		}
	}
}
