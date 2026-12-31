package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestMountsFloatUnderMonsters(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 30.5)
		b.blocks.Fill(-4, 64, -4, 4, 70, 4, "stone")
		b.blocks.Fill(-3, 64, -3, 3, 69, 3, "water")
		for name, floats := range map[string]bool{"horse": true, "donkey": true, "mule": true, "zombie_horse": true, "camel": true, "camel_husk": true, "llama": false, "skeleton_horse": false} {
			e, _ := b.put(name, 0.5, 69.4, 0.5)
			z, _ := b.put("zombie", 0.5, 72, 0.5)
			b.Mount(z, e)
			lowest := e.Body.Pos.Y
			for range 80 {
				b.pass(1)
				lowest = min(lowest, e.Body.Pos.Y)
			}
			equal(t, name+" stays at the surface", lowest > 68.5, floats)
			equal(t, name+" keeps its rider", z.Vehicle == e.ID, floats || name == "llama" || name == "skeleton_horse")
			b.exit(z, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestSoundsOfMountsInWater compares with recordings of the official server.
func TestSoundsOfMountsInWater(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 8.5)
		b.blocks.Fill(-3, 64, -3, 3, 67, 3, "water")
		for _, c := range []struct {
			mount, rider  string
			high          float64
			swim          string
			swims, splash float32
		}{
			{"horse", "", 66, "generic", 0.10616, 0.06}, {"horse", "zombie", 67.2, "generic", 0.03136, 0.07056}, {"camel", "zombie", 67, "generic", 0.03136, 0.07056},
			{"skeleton_horse", "", 66, "skeleton_horse", 0.1, 0.06}, {"skeleton_horse", "zombie", 65, "skeleton_horse", 0.05, 0.0045},
		} {
			e, m := b.put(c.mount, 0.5, c.high, 0.5)
			if c.rider != "" {
				z, _ := b.put(c.rider, 0.5, c.high, 0.5)
				b.Mount(z, e)
			}
			b.pass(1)
			th, name := b.shoreThought(e), c.mount+" under "+c.rider
			loud := func(does func()) *out.Sound {
				b.audience.near = nil
				does()
				b.carryOut(b.level, e.ID)
				x, ok := last[*out.Sound](b.audience.near)
				if !ok {
					t.Fatalf("%s is not heard", name)
				}
				return x
			}
			e.Body.Vel, m.fluids.Water, m.went = geom.Vec3{Y: -0.3}, 1, 1
			e.Next.Pos, e.Next.OnGround = plus(e.Body.Pos, geom.Vec3{X: 0.1, Y: -0.3}), false
			x := loud(th.tramps)
			equal(t, name+" swims", x.Name, key.MC("entity."+c.swim+".swim"))
			near(t, name+" swims", float64(x.Volume), float64(c.swims))
			m.dry, m.dives = true, splashOf(e.Body.Vel)
			near(t, name+" splashes", float64(loud(th.splashes).Volume), float64(c.splash))
			if m.went, e.Next.OnGround = 1, true; c.swim == c.mount {
				equal(t, name+" walks", loud(th.tramps).Name, key.MC("entity.horse.step"+map[bool]string{true: "_wood"}[c.rider != ""]))
			}
			for _, r := range slices.Clone(e.Riders) {
				b.exit(b.level.Ents.ByID(r), entity.Discarded)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestSkeletonHorsesGlideUnderWater compares with recordings: they keep 96 % of their speed in each tick, others 80 %.
func TestSkeletonHorsesGlideUnderWater(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40.5)
		b.blocks.Fill(-4, 64, -2, 14, 69, 2, "water")
		for name, keeps := range map[string]float64{"skeleton_horse": 0.96, "horse": 0.8, "zombie_horse": 0.8, "camel": 0.8} {
			e, m := b.put(name, 0.5, 66, 0.5)
			m.SetBase(b.data.ID(attributes, "minecraft:movement_speed"), 0)
			b.pass(1)
			e.Body.Vel = geom.Vec3{X: 0.4}
			b.pass(1)
			near(t, name+" keeps its speed", e.Body.Vel.X/0.4, keeps)
			b.exit(e, entity.Discarded)
		}
	})
}
