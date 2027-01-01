package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// blame is a noise and who is to blame for it, or nobody.
type blame struct {
	what noise.Event
	by   *entity.Entity
}

// blamingGround writes down who makes which noise.
type blamingGround struct {
	listeningGround
	blamed []blame
}

func (g *blamingGround) Noise(_ *tick.Level, what noise.Event, _ geom.Vec3, by *entity.Entity, _ registry.State) {
	g.blamed = append(g.blamed, blame{what, by})
}

// broke is the noise of something that somebody has broken. Measured: 26.3 alone puts it down to who did it, all others to the thing.
func broke(b *lab, by, e *entity.Entity) blame {
	if b.data.Version.Data == version263 {
		return blame{noise.Die, by}
	}
	return blame{noise.Die, e}
}

// inEarshot runs f in every version with a function that compares the noises of something with what was measured.
func inEarshot(t *testing.T, f func(t *testing.T, b *lab, p *Player, hears func(what string, does func(), want ...blame))) {
	everyVersion(t, func(t *testing.T, b *lab) {
		ground := &blamingGround{}
		b.SetFeeling(ground)
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.pass(2)
		f(t, b, p, func(what string, does func(), want ...blame) {
			t.Helper()
			ground.blamed = nil
			if does(); !slices.Equal(ground.blamed, want) {
				t.Errorf("%s is heard as %v, want %v", what, ground.blamed, want)
			}
		})
	})
}

func TestFramesAndPaintingsAreHeard(t *testing.T) {
	inEarshot(t, func(t *testing.T, b *lab, p *Player, hears func(string, func(), ...blame)) {
		wall := geom.BlockPos{X: 0, Y: 65, Z: -1}
		me := p.Entity
		put := func(name string) (e *entity.Entity) {
			t.Helper()
			b.blocks.Fill(-3, 64, -1, 3, 67, -1, "stone")
			b.holdsNow(p, name, 1)
			hears(name+" on a wall", func() { b.UseOn(p, false, wall, geom.South, [3]float32{}) }, blame{noise.Place, me})
			b.level.Ents.InBox(geom.AABB{Min: geom.Vec3{X: -3, Y: 62, Z: -1}, Max: geom.Vec3{X: 4, Y: 69, Z: 1}}, func(o *entity.Entity) bool {
				if _, ok := o.Logic.(*Hanging); ok {
					e = o
				}
				return true
			})
			if e == nil {
				t.Fatalf("no %s on the wall", name)
			}
			return e
		}
		for _, name := range []string{"item_frame", "glow_item_frame"} {
			e := put(name)
			b.holdsNow(p, "stick", 1)
			hears("an item for the "+name, func() { b.Interact(p, e, Touch{}) }, blame{noise.BlockChange, me})
			hears("a turn in the "+name, func() { b.Interact(p, e, Touch{}) }, blame{noise.BlockChange, me})
			hears("a hit that empties the "+name, func() { b.Attack(p, e) }, blame{noise.BlockChange, me})
			hears("a hit that breaks the "+name, func() { b.Attack(p, e) }, blame{noise.BlockChange, me}, broke(b, me, e))
		}
		for name, c := range map[string]struct{ falls, pushed []noise.Event }{
			"item_frame": {[]noise.Event{noise.BlockChange}, []noise.Event{noise.BlockChange, noise.Die}},
			"painting":   {nil, []noise.Event{noise.Die}},
		} {
			blames := func(list []noise.Event, e *entity.Entity) (all []blame) {
				for _, what := range list {
					by := (*entity.Entity)(nil)
					if what == noise.Die {
						by = e
					}
					all = append(all, blame{what, by})
				}
				return all
			}
			e := put(name)
			b.blocks.Fill(-3, 64, -1, 3, 67, -1, "air")
			hears(name+" without its wall", func() { b.comeDown(b.level, e.ID) }, blames(c.falls, e)...)
			e = put(name)
			hears(name+" before a piston", func() { b.Dislodge(e) }, blames(c.pushed, e)...)
		}
		e := put("painting")
		hears("a hit on a painting", func() { b.Attack(p, e) }, broke(b, me, e))
		pig, _ := b.put("pig", 0.5, 64, 4.5)
		e = put("painting")
		hears("a painting that a mob breaks", func() { b.Hurt(e, Source{Type: b.Damage(anything).Type, By: pig, Direct: pig}, 1) }, broke(b, pig, e))
	})
}

func TestStandsVehiclesAndCushionsAreHeard(t *testing.T) {
	inEarshot(t, func(t *testing.T, b *lab, p *Player, hears func(string, func(), ...blame)) {
		me := p.Entity
		put := func(name, class string, on geom.BlockPos) *entity.Entity {
			t.Helper()
			for _, drop := range b.byClass("ItemEntity") {
				b.exit(drop, entity.Discarded)
			}
			b.holdsNow(p, name, 1)
			hears(name+" put down", func() { b.UseOn(p, false, on, geom.Up, [3]float32{0.5, 1, 0.5}) }, blame{noise.Place, me})
			b.holdsNow(p, "air", 0)
			return b.must(class)
		}
		floor, rail := geom.BlockPos{X: 0, Y: 63, Z: 0}, geom.BlockPos{X: 0, Y: 64, Z: 0}
		e := put("armor_stand", "ArmorStand", floor)
		hears("a first hit on a stand", func() { b.Attack(p, e) }, blame{noise.Hurt, me})
		hears("a second hit on a stand", func() { b.Attack(p, e) }, broke(b, me, e))
		e = put("armor_stand", "ArmorStand", floor)
		p.Abilities.Instabuild = true
		hears("a hit of a builder on a stand", func() { b.Attack(p, e) }, broke(b, me, e))
		p.Abilities.Instabuild = false

		b.blocks.Put(0, 64, 0, "rail")
		e = put("minecart", "Minecart", rail)
		hears("a light hit on a cart", func() { b.Hurt(e, Source{Type: b.Damage(anything).Type, By: me}, 1) }, blame{noise.Hurt, me})
		hears("a hit that breaks a cart", func() { b.Hurt(e, Source{Type: b.Damage(anything).Type, By: me}, 100) }, blame{noise.Hurt, me}, blame{noise.Die, e})
		e = put("minecart", "Minecart", rail)
		p.Abilities.Instabuild = true
		hears("a hit of a builder on a cart", func() { b.Attack(p, e) }, blame{noise.Hurt, me})
		p.Abilities.Instabuild = false
		b.blocks.Put(0, 64, 0, "air")
		if b.Types.ID("minecraft:cushion") == registry.None {
			return
		}
		e = put("red_cushion", "Cushion", floor)
		hears("a hit on a cushion", func() { b.Attack(p, e) }, broke(b, me, e))
		e = put("red_cushion", "Cushion", floor)
		hears("a cushion before a piston", func() { b.Dislodge(e) }, blame{noise.Die, e})
	})
}

func TestWhatACommandKillsIsHeard(t *testing.T) {
	inEarshot(t, func(t *testing.T, b *lab, _ *Player, hears func(string, func(), ...blame)) {
		for _, name := range []string{"item_frame", "painting", "minecart", "oak_boat", "arrow", "end_crystal", "tnt", "armor_stand", "experience_orb"} {
			e := b.load(t, name, geom.Vec3{X: 0.5, Y: 66, Z: 0.5})
			want := []blame{{noise.Die, e}}
			if name == "experience_orb" {
				want = nil
			}
			hears("/kill of "+name, func() { b.Kill(e) }, want...)
		}
	})
}

func TestDispensersPutThingsDownInSilence(t *testing.T) {
	inEarshot(t, func(t *testing.T, b *lab, _ *Player, hears func(string, func(), ...blame)) {
		b.blocks.Put(0, 64, 1, "rail")
		for kind, name := range map[string]string{"place_minecart": "minecart", "place_armor_stand": "armor_stand"} {
			hears(name+" out of a dispenser", func() {
				if _, ok := b.dispense(kind, b.stack(name, 1)); !ok {
					t.Errorf("no %s comes out", name)
				}
			})
		}
	})
}

func TestRabbitsAtCarrotsAreHeard(t *testing.T) {
	inEarshot(t, func(t *testing.T, b *lab, _ *Player, hears func(string, func(), ...blame)) {
		b.blocks.Put(3, 63, 0, "farmland")
		b.blocks.Put(3, 64, 0, "carrots[age=7]")
		e, m := b.put("rabbit", 3.5, 64, 0.5)
		hears("a carrot", func() { rabbitNibbles(b.Entities, e, m, &deed{at: middle(geom.BlockPos{X: 3, Y: 64})}) }, blame{noise.BlockChange, e})
	})
}
