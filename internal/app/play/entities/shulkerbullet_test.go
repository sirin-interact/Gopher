package entities

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestBulletFlies follows one tick by tick, from each side that a shulker may hold on to.
func TestBulletFlies(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 12.5, 80, 9.5)
		p.Mode = Creative
		for side := geom.Down; side <= geom.East; side++ {
			wall := beside(geom.BlockPos{Y: 80}, side)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "stone")
			e, m := b.put("shulker", 0.5, 80, 0.5)
			m.Still, m.Nature.(*Shulker).Face = true, side
			shulkerFires(b.Entities, e, m, &deed{other: p.ID})
			s := b.of("shulker_bullet")[0]
			way := facing(block.Opposite(side))
			equal(t, fmt.Sprint("where it begins at side ", side), s.Body.Pos, geom.Vec3{X: 0.5 + way.X/2, Y: 80.5 + way.Y/2, Z: 0.5 + way.Z/2})
			equal(t, "its speed there", s.Body.Vel, geom.Vec3{})
			x := s.Logic.(*Projectile)
			wish, vel, pos, left := geom.Vec3{}, geom.Vec3{}, s.Body.Pos, int32(0)
			for i := range 30 {
				b.pass(1)
				if i == 0 && x.side>>1 == side>>1 {
					t.Errorf("it leaves side %d along side %d", side, x.side)
				}
				if left--; left <= 0 || !x.sided || x.turns != left {
					if left = x.turns; left%shulkerBulletStep != 0 || left < 10 || left > 50 {
						t.Errorf("it chooses again after %d ticks", left)
					}
					wish = overlay(facing(x.side), 0.15, 0.15, 0.15)
				}
				wish = overlay(wish, 1.025, 1.025, 1.025)
				vel = plus(vel, overlay(plus(wish, overlay(vel, -1, -1, -1)), 0.2, 0.2, 0.2))
				pos = plus(pos, vel)
				near(t, "how far it is along x", s.Body.Pos.X, pos.X)
				near(t, "how far it is up", s.Body.Pos.Y, pos.Y)
				near(t, "how far it is along z", s.Body.Pos.Z, pos.Z)
			}
			saved := b.Save(s)
			steps, _ := saved.Int32("Steps")
			equal(t, "saved ticks", steps, x.turns)
			dir, _ := saved.Int32("Dir")
			equal(t, "saved side", dir, int32(x.side))
			back, err := b.Load(saved)
			if err != nil {
				t.Fatal(err)
			}
			y := back.Logic.(*Projectile)
			equal(t, "what it knows again", fmt.Sprint(y.turns, y.wish, y.side, y.sided), fmt.Sprint(x.turns, x.wish, x.side, x.sided))
			b.exit(s, entity.Discarded)
			b.exit(e, entity.Discarded)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "air")
		}
	})
}

// TestBulletEnds has what one hears and sees of the end of a bullet.
func TestBulletEnds(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.blocks.Fill(-2, 64, 5, 2, 68, 5, "stone")
		b.blocks.Fill(8, 64, 2, 8, 66, 2, "lava")
		shoot := func(at, way geom.Vec3) *entity.Entity {
			b.quiet()
			return b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: at, Way: way, Force: 0.3})
		}
		name := func(id registry.ID) string {
			for _, name := range []key.Key{"minecraft:explosion", "minecraft:crit"} {
				if b.data.ID("minecraft:particle_type", name) == id {
					return string(name)
				}
			}
			return "?"
		}
		// ends returns the sounds and the particles since then.
		ends := func(s *entity.Entity) string {
			var list []string
			b.until("it ends", 40, func() bool { return !alive(s) })
			for _, n := range b.audience.near {
				switch x := n.(type) {
				case *out.Sound:
					if strings.Contains(string(x.Name), "bullet") || strings.HasSuffix(string(x.Name), "generic.burn") {
						list = append(list, fmt.Sprint(strings.TrimPrefix(string(x.Name), "minecraft:entity."), " ", x.Source, " ", x.Volume))
					}
				case *out.Particles:
					list = append(list, fmt.Sprint(name(x.Type), " ", x.Count))
				}
			}
			slices.Sort(list)
			return strings.Join(list, ", ")
		}
		equal(t, "at a block", ends(shoot(geom.Vec3{X: 0.5, Y: 66, Z: 3.5}, geom.Vec3{Z: 1})), "minecraft:explosion 2, shulker_bullet.hit 5 1")
		equal(t, "in lava", ends(shoot(geom.Vec3{X: 8.5, Y: 65.5, Z: 0.7}, geom.Vec3{Z: 1})), "generic.burn 5 0.4, minecraft:crit 15, shulker_bullet.hurt 5 1")
		s := shoot(geom.Vec3{X: 0.5, Y: 65.5, Z: 2}, geom.Vec3{Y: 1})
		b.Attack(p, s)
		equal(t, "after a blow", ends(s), "minecraft:crit 15, shulker_bullet.hurt 5 1")
	})
}

// TestShotsTurnFireballs has an arrow, a bullet and a blast meet the fireball of a ghast.
func TestShotsTurnFireballs(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, -8.5)
		edit(p.Entity, func(to *entity.Body) { to.Rot = geom.Rot{Yaw: 90} })
		meet := func(name string, by *entity.Entity, force float32) (ball, shot *entity.Entity) {
			b.quiet()
			ball = b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:fireball"), At: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 1e-4})
			ball.Logic.(*Projectile).Push = 0
			shot = b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), By: by, At: geom.Vec3{X: 0.5, Y: 70.5, Z: -2.5}, Way: geom.Vec3{Z: 1}, Force: force})
			shot.Logic.(*Projectile).away = true
			for range 20 {
				if b.pass(1); math.Sqrt(ball.Body.Vel.Squared()) > 0.5 || !alive(shot) {
					break
				}
			}
			return ball, shot
		}
		ball, arrow := meet("arrow", p.Entity, 1)
		if v := ball.Body.Vel; v.X > -0.8 {
			t.Errorf("the fireball flies %v, not where the player looks", v)
		}
		near(t, "what drives it", ball.Logic.(*Projectile).Push, ballPush)
		equal(t, "the arrow is there", alive(arrow), true)
		if v := arrow.Body.Vel; v.Z > -0.05 {
			t.Errorf("the arrow flies on with %v", v)
		}
		equal(t, "sounds of the arrow", b.heard("minecraft:entity.arrow.hit"), 0)
		b.exit(ball, entity.Discarded)
		b.exit(arrow, entity.Discarded)

		ball, bullet := meet("shulker_bullet", nil, 0.5)
		equal(t, "the bullet is gone", alive(bullet), false)
		if along := ball.Body.Vel.Z > 0.8; along != (b.data.Version.Data >= version263) {
			t.Errorf("the fireball flies %v after a bullet", ball.Body.Vel)
		}
		b.exit(ball, entity.Discarded)

		for _, name := range []string{"breeze_wind_charge", "wind_charge"} {
			wind := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), At: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 1e-4})
			wind.Logic.(*Projectile).Push = 0
			bullet = b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{X: 0.5, Y: 70.2, Z: -2.5}, Way: geom.Vec3{Z: 1}, Force: 1.5})
			b.until("a bullet ends at "+name, 4, func() bool { return !alive(bullet) })
			b.pass(1)
			if along := wind.Body.Vel.Z > 0.8; along != (b.data.Version.Data >= version263 && name == "breeze_wind_charge") {
				t.Errorf("a %s flies %v after a bullet", name, wind.Body.Vel)
			}
			if name == "breeze_wind_charge" && b.data.Version.Data >= version263 {
				near(t, "what drives it", wind.Logic.(*Projectile).Push, ballPush)
				near(t, "how it goes down", wind.Body.Vel.Y/wind.Body.Vel.Z, -shulkerBulletFalls/1.5) // as the bullet before it met it
			}
			equal(t, name+" is there", alive(wind), true)
			b.exit(wind, entity.Discarded)
		}

		ball = b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:fireball"), At: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 1e-4})
		ball.Logic.(*Projectile).Push = 0
		b.Blow(ball, b.Damage("minecraft:explosion"), 1)
		near(t, "what drives it after a blast", ball.Logic.(*Projectile).Push, ballPush)
	})
}

func TestBulletsPassEachOther(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 0.5, 64, -8.5)
		var list []*entity.Entity
		for i := range 2 {
			way := float64(1 - 2*i)
			list = append(list, b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{X: 0.5, Y: 75, Z: 0.5 - 2.3*way}, Way: geom.Vec3{Z: way}, Force: 0.5}))
		}
		b.pass(8)
		for _, e := range list {
			equal(t, "it flies on", alive(e) && math.Abs(e.Body.Pos.Z-0.5) > 1, true)
		}
	})
}

func TestBlowsAtShotsAreHeard(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, want := range map[string]key.Key{"small_fireball": "nodamage", "shulker_bullet": "strong"} {
			b.pass(30)
			b.quiet()
			b.Attack(p, b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), At: geom.Vec3{X: 0.5, Y: 65.5, Z: 2}, Way: geom.Vec3{Y: 1}, Force: 0.01}))
			equal(t, "a blow at "+name, b.heard("minecraft:entity.player.attack."+want), 1)
		}
		wind := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:breeze_wind_charge"), At: geom.Vec3{X: 0.5, Y: 65.5, Z: 2}, Way: geom.Vec3{Z: 1}, Force: 0.01})
		wind.Logic.(*Projectile).Push = 0
		b.Attack(p, wind)
		near(t, "what drives a wind charge after a blow", wind.Logic.(*Projectile).Push, ballPush)
	})
}
