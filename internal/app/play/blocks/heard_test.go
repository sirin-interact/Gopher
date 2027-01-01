package blocks

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// sound is a noise that somebody, or nobody, has made.
type sound struct {
	what noise.Event
	at   pos
	by   being
}

// spy writes down all noises.
type spy struct {
	Quiet
	s     *scene
	heard []sound
}

func (*spy) Wants() Frequent { return Noises }
func (x *spy) Noising(_ *tick.Level, what registry.ID, at geom.Vec3, by *entity.Entity, _ *int32) bool {
	x.heard = append(x.heard, sound{noise.Event(slices.Index(x.s.b.noises[:], what)), block.At(at), by})
	return true
}

// spied is a scene whose noises are compared with what was measured.
func spied(t *testing.T, d *registry.Data) (*scene, func(what string, f func(), want ...sound)) {
	s := sculkScene(t, d)
	x := &spy{s: s}
	s.b.env.Listener, s.b.hot = x, Noises
	return s, func(what string, f func(), want ...sound) {
		t.Helper()
		x.heard = nil
		if f(); !slices.Equal(x.heard, want) {
			t.Errorf("%s is heard as %v, want %v", what, x.heard, want)
		}
	}
}

// Measured: what players do with cauldrons and mud is put down to nobody.
func TestWhatHandsDoToBlocksIsHeard(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, hears := spied(t, d)
		p, at := s.player(), p3(0, 1, 2)
		p.stand(0.5, 1, 0.5, 0, 45)
		me, over := block.At(p.body.Body.Pos), block.Next(at, geom.Up)
		for _, c := range []struct {
			item  string
			count int32
			on    string
			want  []sound
		}{
			{"bone_meal", 2, "sweet_berry_bush[age=1]", []sound{{noise.UseFinish, me, p.body}}},
			{"bone_meal", 1, "sweet_berry_bush[age=1]", nil},
			{"bone_meal", 2, "stone", nil},
			{"flint_and_steel", 1, "netherrack", []sound{{noise.BlockPlace, at, p.body}}},
			{"fire_charge", 1, "netherrack", []sound{{noise.BlockPlace, over, p.body}}},
			{"flint_and_steel", 1, "candle[lit=false]", []sound{{noise.BlockChange, at, p.body}}},
			{"potion", 1, "dirt", []sound{{noise.FluidPlace, at, nil}}},
			{"glass_bottle", 1, "beehive[honey_level=5]", []sound{{noise.FluidPickup, at, p.body}}},
			{"shears", 1, "beehive[honey_level=5]", []sound{{noise.Shear, at, p.body}}},
			{"potion", 1, "cauldron", []sound{{noise.FluidPlace, at, nil}}},
			{"potion", 1, "water_cauldron[level=1]", []sound{{noise.FluidPlace, at, nil}}},
			{"glass_bottle", 1, "water_cauldron[level=3]", []sound{{noise.FluidPickup, at, nil}, {noise.BlockChange, at, nil}}},
			{"bucket", 1, "water_cauldron[level=3]", []sound{{noise.FluidPickup, at, nil}}},
			{"bucket", 1, "lava_cauldron", []sound{{noise.FluidPickup, at, nil}}},
			{"water_bucket", 1, "cauldron", []sound{{noise.FluidPlace, at, nil}}},
			{"water_bucket", 1, "water_cauldron[level=3]", []sound{{noise.FluidPlace, at, nil}}},
			{"lava_bucket", 1, "cauldron", []sound{{noise.FluidPlace, at, nil}}},
			{"honeycomb", 1, "copper_block", []sound{{noise.BlockChange, at, p.body}}},
		} {
			s.put(over, "air")
			s.put(at, c.on)
			p.hold(c.item, c.count)
			hears(fmt.Sprintf("%d %s on %s", c.count, c.item, c.on), func() { p.click(at, geom.Up) }, c.want...)
		}
		p.creative = true
		for count, want := range map[int32][]sound{1: nil, 2: {{noise.UseFinish, me, p.body}}} {
			s.put(at, "sweet_berry_bush[age=1]")
			p.hold("bone_meal", count)
			hears(fmt.Sprintf("%d bone meal of a builder", count), func() { p.click(at, geom.Up) }, want...)
		}
		p.creative = false
		s.put(over, "air")
		s.put(at, "water")
		p.hold("glass_bottle", 1)
		hears("a bottle filled from water", func() { s.b.Use(p, false) }, sound{noise.FluidPickup, at, p.body})
	})
}

func TestBottlesInDispensersAreHeard(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, hears := spied(t, d)
		at, front := p3(0, 1, 0), p3(1, 1, 0)
		for _, c := range []struct {
			item, front string
			want        []sound
		}{
			{"glass_bottle", "water", []sound{{noise.FluidPickup, at, nil}}},
			{"glass_bottle", "beehive[honey_level=5]", []sound{{noise.FluidPickup, at, nil}}},
			{"shears", "beehive[honey_level=5]", []sound{{noise.Shear, front, nil}}},
			{"bone_meal", "sweet_berry_bush[age=1]", nil},
			{"potion", "dirt", nil},
		} {
			s.put(front, c.front)
			s.put(at, "air")
			s.put(at, "dispenser[facing=east]")
			s.stock(at, 0, c.item, 1)
			hears(c.item+" in front of "+c.front, func() { tickDispenser(s.l, at, s.l.get(at)) }, c.want...)
		}
	})
}
