package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// shoved returns the speed that a being has a tick after something has shoved it with 0.5 blocks per tick to the east.
func (b *lab) shoved(e *entity.Entity) geom.Vec3 {
	b.SetVelocity(e, geom.Vec3{X: 0.5})
	b.pass(1)
	return e.Body.Vel
}

// All numbers of these tests were measured on the official servers.
func TestEasyFeetOnSoulSand(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-8, 63, -8, 8, 63, 8, "soul_sand")
		for _, c := range []struct{ easy, want float64 }{{0, 0.1092}, {0.25, 0.15015}, {0.5, 0.1911}, {1, 0.273}} {
			cow, m := b.put("cow", 0.5, 63.875, 0.5)
			m.Dull = true
			m.SetBase(b.known.easy, c.easy)
			stand, x := b.stand(t, geom.Vec3{X: 0.5, Y: 63.875, Z: 4.5})
			x.SetBase(b.known.easy, c.easy)
			b.pass(5)
			near(t, "cow", b.shoved(cow).X, c.want)
			near(t, "armor stand", b.shoved(stand).X, c.want)
			b.Erase(cow, Erased)
			b.Erase(stand, Erased)
		}
	})
}

func TestSoulSpeedOfMobs(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			for _, c := range []struct {
				ground string
				height float64
				want   float64
			}{{"soul_sand", 63.875, 0.273}, {"honey_block", 63.9375, 0.1092}, {"stone", 64, 0.273}} {
				b.blocks.Fill(-8, 63, -8, 8, 63, 8, c.ground)
				e, m := b.put("zombie", 0.5, c.height, 0.5)
				m.Dull = true
				b.Wear(e, Feet, b.spelled("iron_boots", "soul_speed", 3))
				b.pass(5)
				near(t, c.ground, b.shoved(e).X, c.want)
				b.Erase(e, Erased)
			}
		})
	}
}

func TestEasyFeetInWater(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-8, 64, -8, 8, 69, 8, "water")
		for _, c := range []struct{ wading, ground, swims float64 }{{0, 0.4, 0.4}, {0.5, 0.3365, 0.36825}, {1, 0.273, 0.3365}} {
			e, x := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			x.SetBase(b.known.wading, c.wading)
			b.pass(5)
			near(t, "on the ground", b.shoved(e).X, c.ground)
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 67, Z: 0.5}, geom.Rot{})
			b.pass(1)
			near(t, "above it", b.shoved(e).X, c.swims)
			b.Erase(e, Erased)
		}
	})
}

// Zombies hunted somebody on a straight way through water one block deep and over stone, and had these paces in the end.
func TestPaceOfHunters(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			water               bool
			wading, ground, air float64
			want                float64
		}{
			{true, 0, 1, 1, 0.02296}, {true, 0.5, 1, 1, 0.08792}, {true, 2.0 / 3, 1, 1, 0.09964}, {true, 1, 1, 1, 0.11652},
			{false, 0, 1, 1, 0.11652}, {false, 0, 0.5, 1, 0.08204}, {false, 0, 1.5, 1, 0.08318}, {false, 0, 2, 1, 0.06467}, {false, 0, 1, 0.5, 0.12389}, {false, 0, 1, 2, 0.10413},
		} {
			if b.known.drags == registry.None && (c.ground != 1 || c.air != 1) {
				continue // there are no such attributes yet
			}
			b.blocks.Fill(-8, 63, -24, 40, 63, 24, "stone")
			if b.blocks.Fill(-8, 64, -24, 40, 64, 24, "air"); c.water {
				b.blocks.Fill(-8, 64, -24, 40, 64, 24, "water")
			}
			p, _ := b.join("Anna", 30.5, 64, 0.5)
			e, m := b.put("zombie", 0.5, 64, 0.5)
			m.SetBase(b.known.speed, 0.23)
			m.SetBase(b.known.followRange, 64)
			m.SetBase(b.known.wading, c.wading)
			if b.known.drags != registry.None {
				m.SetBase(b.known.slides, c.ground)
				m.SetBase(b.known.drags, c.air)
			}
			b.SetTarget(e, p.Entity, AimByPlugin)
			b.pass(60)
			was := e.Body.Pos
			b.pass(20)
			near(t, fmt.Sprintf("pace %+v", c), (e.Body.Pos.X-was.X)/20, c.want)
			b.cleared()
		}
	})
}

func TestLossesOfEverybody(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		if b.known.drags == registry.None {
			t.Skip("there are no such attributes yet")
		}
		b.blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
		b.blocks.Fill(3, 64, -8, 3, 99, 8, "stone")
		for _, name := range []string{"cow", "bee", "parrot", "bat", "vex", "armor_stand"} {
			e := b.load(t, name, geom.Vec3{X: -4.5, Y: 90, Z: 0.5})
			l := LivingOf(e)
			if m, ok := e.Logic.(*Mob); ok {
				m.Dull = true
			}
			for drag, want := range map[float64]float64{0: 0.5, 1: 0.455, 2: 0.41} {
				l.SetBase(b.known.drags, drag)
				b.setPlace(e, geom.Vec3{X: -4.5, Y: 90, Z: 0.5}, geom.Rot{})
				near(t, name+" through the air", b.shoved(e).X, want)
			}
			l.SetBase(b.known.drags, 1)
			if name == "vex" {
				continue // which goes through everything
			}
			if name != "bat" {
				for slips, want := range map[float64]float64{0: 0.455, 1: 0.273, 2: 0.091, 5: 0} {
					l.SetBase(b.known.slides, slips)
					b.setPlace(e, geom.Vec3{X: -4.5, Y: 64, Z: 0.5}, geom.Rot{})
					b.SetVelocity(e, geom.Vec3{})
					b.pass(5)
					near(t, name+" over the ground", b.shoved(e).X, want)
				}
			}
			if name != "bee" && name != "bat" {
				for bounce, want := range map[float64]float64{0: 0, 0.5: -0.2275} {
					l.SetBase(b.known.slides, 1)
					l.SetBase(b.known.bounces, bounce)
					b.setPlace(e, geom.Vec3{X: 3 - float64(e.Body.Size.Width)/2 - 0.1, Y: 80, Z: 0.5}, geom.Rot{})
					near(t, name+" against a wall", b.shoved(e).X, want)
				}
			}
			b.Erase(e, Erased)
		}
	})
}

// What falls two blocks deep comes back up with half of its bounciness.
func TestBounceOfEverybody(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		if b.known.bounces == registry.None {
			t.Skip("there is no such attribute yet")
		}
		b.blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
		e, x := b.stand(t, geom.Vec3{X: 0.5, Y: 66, Z: 0.5})
		x.SetBase(b.known.bounces, 0.5)
		up := 0.0
		for range 20 {
			b.pass(1)
			up = math.Max(up, e.Body.Vel.Y)
		}
		near(t, "speed upwards", up, 0.20132)
	})
}

// A being that falls slowly loses speed as fast as others in the tick in which it bounces, and as slowly as in its fall once it has hit its head.
func TestSlowFallingAfterABounceOrACeiling(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-2, 63, -2, 2, 63, 2, "slime_block")
		b.blocks.Fill(8, 63, -2, 12, 63, 2, "stone")
		b.blocks.Fill(8, 67, -2, 12, 67, 2, "stone")
		falls, m := b.put("cow", 0.5, 67, 0.5)
		rises, n := b.put("cow", 10.5, 64, 0.5)
		m.Dull, n.Dull = true, true
		for _, e := range []*entity.Entity{falls, rises} {
			b.AddEffect(e, Effect{ID: b.effect("slow_falling"), Ticks: 200}, ByUnknown, nil)
		}
		b.SetVelocity(rises, geom.Vec3{Y: 0.9})
		b.pass(2)
		near(t, "below the ceiling", rises.Body.Vel.Y, -0.0098)
		b.until("it bounces", 60, func() bool { return falls.Body.Vel.Y >= 0 })
		if want := map[string]float64{"1.21.11": 0.12349, "26.4.1": 0.12544}[b.data.Version.Name]; want != 0 {
			near(t, "after the bounce", falls.Body.Vel.Y, want)
		}
		if b.data.ID(blocks, "minecraft:shelf_mushroom") == registry.None {
			return
		}
		b.blocks.Fill(8, 63, -2, 12, 63, 2, "shelf_mushroom")
		b.pass(60)
		b.audience.near = nil
		b.pass(20)
		equal(t, "bounces that one hears while it lies there", len(b.soundsOf("block.shelf_mushroom.bounce")), 20)
	})
}

// Since 26.2 what is left of the way counts when slime or a bed throws something back, and who is hardly faster than its gravity stays down.
func TestBouncesOfEachVersion(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			ground, kind string
			old, now     float64 // the first speed upwards after a fall of three blocks
			lies, rests  float64 // the speed at rest, if it was measured
		}{
			{"slime_block", "cow", 0.56027, 0.59069, 0, 0}, {"red_bed", "cow", 0.38540, 0.45477, -0.04761, -0.0784},
			{"slime_block", "item", 0.36217, 0.36725, 0, 0}, {"red_bed", "item", 0.25495, 0.29234, 0, 0},
			{"slime_block", "minecart", 0.31146, 0.32619, 0.01143, 0}, {"slime_block", "oak_boat", 0.384, 0.408, 0, 0},
		} {
			b.blocks.Fill(-2, 63, -2, 2, 63, 2, c.ground)
			var e *entity.Entity
			switch c.kind {
			case "item":
				e = b.drop("stone", 1, 0.5, 67, 0.5)
				b.SetVelocity(e, geom.Vec3{})
			case "cow":
				var m *Mob
				e, m = b.put("cow", 0.5, 67, 0.5)
				m.Dull = true
			default:
				e = b.launch(c.kind, 0.5, 67, 0.5)
			}
			up, rest := c.old, c.lies
			if name := b.data.Version.Name; name != "1.21.11" && name != "26.1.2" {
				up, rest = c.now, c.rests
			}
			b.until("it bounces", 60, func() bool { return e.Body.Vel.Y > 0 })
			near(t, c.kind+" on "+c.ground, e.Body.Vel.Y, up)
			if c.lies != 0 {
				b.pass(200)
				near(t, c.kind+" at rest on "+c.ground, e.Body.Vel.Y, rest)
			}
			b.exit(e, entity.Discarded)
		}
	})
}
