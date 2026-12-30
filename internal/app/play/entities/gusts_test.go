package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// burstLog keeps all explosions.
type burstLog struct{ list []Blast }

func (x *burstLog) Explode(_ *tick.Level, b Blast) { x.list = append(x.list, b) }

func (b *lab) bursts() *burstLog {
	x := &burstLog{}
	b.env.Blasts = x
	return x
}

func TestWindChargesBurst(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		b.blocks.Fill(-2, 64, 6, 2, 68, 6, "stone")
		log := b.bursts()
		for _, c := range []struct {
			name        string
			power, push float32
			sound       key.Key
		}{{"wind_charge", 1.2, 1.22, ""}, {"breeze_wind_charge", 3, 1, "minecraft:entity.breeze.wind_burst"}} {
			log.list = nil
			b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(c.name)), At: geom.Vec3{X: 0.5, Y: 66, Z: 3.5}, Way: geom.Vec3{Z: 1}, Force: 0.5})
			b.pass(10)
			if len(log.list) != 1 {
				t.Fatalf("%s bursts %d times", c.name, len(log.list))
			}
			x := log.list[0]
			equal(t, c.name+": its power and push", [2]float32{x.Power, x.Push}, [2]float32{c.power, c.push})
			if math.Abs(x.At.Z-5.75) > 0.001 {
				t.Errorf("%s bursts at %v", c.name, x.At)
			}
			if c.sound != "" {
				equal(t, c.name+": its sound", x.Sound, b.data.ID(sounds, c.sound))
			}
		}
	})
}

// TestShotsFarAbove lets everything that flies rise above the level.
func TestShotsFarAbove(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 0.5, 340, 0.5)
		log, later := b.bursts(), b.data.Version.Data > version263
		for _, c := range []struct {
			name  string
			ends  bool
			power float32 // of the explosion, 0 without one
		}{
			{"wind_charge", true, 1.2}, {"breeze_wind_charge", true, 3}, {"fireball", later, 1}, {"wither_skull", later, 1}, {"small_fireball", later, 0},
			{"snowball", false, 0}, {"shulker_bullet", false, 0}, {"arrow", false, 0},
		} {
			log.list = nil
			e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(c.name)), At: geom.Vec3{X: 4.5, Y: 348.5, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 1})
			e.Logic.(*Projectile).Power = 1
			b.pass(1)
			equal(t, c.name+" is there below the limit", alive(e), true)
			b.pass(3)
			equal(t, c.name+" is there above it", alive(e), !c.ends)
			if c.ends && c.power > 0 {
				if len(log.list) != 1 || log.list[0].Power != c.power || log.list[0].At != e.Body.Pos || log.list[0].At.Y < 350 {
					t.Errorf("%s bursts at %v: %+v", c.name, e.Body.Pos, log.list)
				}
			} else if len(log.list) != 0 {
				t.Errorf("%s bursts", c.name)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBulletsVanishInLava(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		for _, block := range []string{"air", "water", "lava"} {
			b.blocks.Fill(-3, 64, 2, 3, 70, 8, block)
			e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{X: 0.5, Y: 67, Z: 1.5}, Way: geom.Vec3{Z: 1}, Force: 0.5})
			b.pass(4)
			equal(t, "it is there in "+block, alive(e), block != "lava")
			b.exit(e, entity.Discarded)
		}
	})
}
