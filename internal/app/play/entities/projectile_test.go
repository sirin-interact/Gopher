package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestBows(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "bow", 1)
	equal(t, "without arrows", b.ShootBow(p, false, 30), false)
	p.Inventory.Set(12, b.stack("arrow", 2))
	equal(t, "barely drawn", b.ShootBow(p, false, 1), false)
	b.Look(p.Entity, geom.Rot{Yaw: 0, Pitch: 5})
	cow, m := b.put("cow", 0.5, 64, 6.5)
	m.Still = true
	equal(t, "shoots", b.ShootBow(p, false, 30), true)
	equal(t, "arrows that are left", p.Inventory.Get(12).Count, 1)
	b.until("the arrow hits the cow", 20, func() bool { return m.Health < 10 })
	if len(b.of("arrow")) != 0 || m.Health > 4 && !m.Dead() {
		t.Errorf("%v health after a full shot, arrows %d", m.Health, len(b.of("arrow")))
	}
	equal(t, "who did it", m.attacker, p.ID)
	b.exit(cow, entity.Discarded)
	b.ShootBow(p, false, 20)
	b.until("the arrow is stuck", 100, func() bool { return b.of("arrow")[0].Logic.(*Projectile).stuck })
	arrow := b.of("arrow")[0]
	equal(t, "shown", arrow.Meta[b.known.inGround], any(true))
	equal(t, "arrows that are left", p.Inventory.Get(12).Count, 0)
	b.pass(10)
	b.Move(p.Entity, Place{Level: b.level, Pos: arrow.Body.Pos})
	b.pass(1)
	equal(t, "picks it up", [2]any{alive(arrow), p.Inventory.Get(1).Count + p.Inventory.Get(0).Count}, [2]any{false, int32(2)})
}

func TestStuckArrows(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Put(5, 64, 0, "stone")
	shoot := func() *entity.Entity {
		e := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.6, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
		b.pass(10)
		if !e.Logic.(*Projectile).stuck {
			t.Fatalf("the arrow is not stuck but at %v", e.Body.Pos)
		}
		return e
	}
	e := shoot()
	saved := b.Save(e)
	second, err := b.Load(saved.Clone())
	if err != nil {
		t.Fatal(err)
	}
	if again := b.Save(second); !nbt.Equal(again, saved) {
		t.Errorf("saved\n%s\nand again\n%s", nbt.Format(saved), nbt.Format(again))
	}
	at := e.Body.Pos
	b.pass(100)
	equal(t, "stays", e.Body.Pos, at)
	b.blocks.Put(5, 64, 0, "air")
	b.until("it falls down", 60, func() bool { return e.Logic.(*Projectile).stuck && e.Body.Pos.Y < 64.2 })
	b.pass(arrowLife)
	equal(t, "after a minute", alive(e), false)
	cow, m := b.put("cow", 3.5, 64, 0.5)
	m.Still, m.Invulnerable = true, true
	shot := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.6, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
	b.pass(10)
	if !alive(shot) || shot.Body.Pos.X > 3.1 || !alive(cow) {
		t.Errorf("an arrow that hurts nobody is at %v", shot.Body.Pos)
	}
}

func TestThrownThings(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Look(p.Entity, geom.Rot{Yaw: 0, Pitch: -10})
	b.hold(p, "stone", 1)
	equal(t, "throws a stone", b.ThrowItem(p, false), false)
	b.hold(p, "snowball", 2)
	equal(t, "throws a snowball", b.ThrowItem(p, false), true)
	equal(t, "snowballs that are left", p.Inventory.Get(0).Count, 1)
	b.until("the snowball is gone", 100, func() bool { return len(b.of("snowball")) == 0 })
	b.hold(p, "ender_pearl", 1)
	b.ThrowItem(p, false)
	b.until("the pearl lands", 100, func() bool { return len(b.of("ender_pearl")) == 0 })
	if at := p.Body.Pos; at.Z < 8 || at.Y < 63.9 || at.Y > 66 || p.Health != 15 {
		t.Errorf("the pearl took Anna to %v with %v health", at, p.Health)
	}
	b.SetMode(p, Creative)
	b.hold(p, "egg", 1)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: -40}})
	for range 200 {
		b.ThrowItem(p, false)
	}
	equal(t, "eggs that are left", p.Inventory.Get(0).Count, 1)
	b.until("all eggs are broken", 200, func() bool { return len(b.of("egg")) == 0 })
	if n := len(b.of("chicken")); n < 8 || n > 60 || !b.of("chicken")[0].Logic.(*Mob).Baby() {
		t.Errorf("%d chicks from 200 eggs", n)
	}
}

func TestBurningArrows(t *testing.T) {
	b := newMeadow(t, nil)
	_, m := b.put("cow", 3.5, 64, 0.5)
	m.Still = true
	b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.6, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1, Fire: 100})
	b.pass(6)
	if m.Fire <= 0 {
		t.Error("the cow does not burn")
	}
	p, _ := b.join("Anna", 0.5, 64, 9.5)
	q, _ := b.join("Bela", 4.5, 64, 9.5)
	b.rules.off["minecraft:pvp"] = true
	b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65, Z: 9.5}, Way: geom.Vec3{X: 1}, Force: 2})
	b.pass(10)
	equal(t, "health without pvp", q.Health, float32(20))
	pierced := []*Mob{}
	for i := range 3 {
		_, m := b.put("cow", float64(i)*2+3.5, 64, -9.5)
		m.Still = true
		pierced = append(pierced, m)
	}
	b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.8, Z: -9.5}, Way: geom.Vec3{X: 1}, Force: 2, Pierce: 1})
	b.pass(10)
	equal(t, "goes through one and stops at the next", [3]bool{pierced[0].Health < 10, pierced[1].Health < 10, pierced[2].Health < 10}, [3]bool{true, true, false})
}

// deaf is a listener that forbids what the tests here ask about.
type deaf struct{ Quiet }

func (deaf) Launching(_, _ *entity.Entity) bool           { return false }
func (deaf) Boarding(_, _ *entity.Entity) bool            { return false }
func (deaf) Priming(*entity.Entity, *float32, *bool) bool { return false }

func TestListenersForbidMore(t *testing.T) {
	blasts := &testBlasts{}
	b := newMeadow(t, func(e *Env) { e.Listener, e.Blasts = deaf{}, blasts })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "snowball", 1)
	equal(t, "throws", b.ThrowItem(p, false), false)
	equal(t, "snowballs that are left", p.Inventory.Get(0).Count, 1)
	boat := b.launch("oak_boat", 0.5, 64, 3.5)
	equal(t, "gets in", b.Interact(p, boat, Touch{}), false)
	e, m := b.put("creeper", 3.5, 64, 0.5)
	m.Nature.(*Creeper).Lit = true
	b.pass(100)
	equal(t, "creeper", [2]any{alive(e), len(blasts.list)}, [2]any{true, 0})
}

func TestArrowsCrossBorders(t *testing.T) {
	b, _ := newRealLab(t, 4)
	b.place(-64, 60, -64, 63, 63, 63, "stone")
	shoot := func(x, y float64, way geom.Vec3, force float32) *entity.Entity {
		e := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: x, Y: y, Z: 0.5}, Way: way, Force: force})
		b.pass(1)
		return e
	}
	// Through four regions, with a cow on the border between two chunks of the last one.
	cow, m := b.put("cow", 48, 64, 0.5)
	m.Still = true
	arrow := shoot(-60.5, 65.2, geom.Vec3{X: 1, Y: 0.04}, 8)
	b.until("the arrow hits", 40, func() bool { return !alive(arrow) })
	equal(t, "arrows in the cow", cow.Meta[b.known.arrows], any(int32(1)))
	if m.Health >= 10 {
		t.Error("the cow is not hurt")
	}
	// Nothing flies out of the loaded world, however fast it is.
	for _, force := range []float32{1, 50} {
		arrow = shoot(30.5, 90, geom.Vec3{X: 1, Y: 0.1}, force)
		b.pass(60)
		equal(t, "is still there", alive(arrow), true)
		if x := arrow.Body.Pos.X; x >= 64 || x < 30 || b.level.Ents.InChunk(entity.ChunkAt(arrow.Body.Pos))[0] != arrow {
			t.Errorf("an arrow with a speed of %v got to %v", force, arrow.Body.Pos)
		}
	}
}

// TestWhoIsToBlameForShots: some shots without an owner are to blame themselves, and tridents hurt as always.
func TestWhoIsToBlameForShots(t *testing.T) {
	inUndeadLabs(t, "cow", func(t *testing.T, b *lab) {
		for i, x := range []struct {
			shot         string
			hurts        float32
			alone, shown bool
		}{{"arrow", 3, true, true}, {"trident", 8, true, true}, {"small_fireball", 5, true, true}, {"snowball", 0, false, true}, {"wither_skull", 5, false, false}} {
			cow, m := b.put("cow", float64(8*i)+0.5, 64, 0.5)
			m.Still = true
			ball := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(x.shot)), At: geom.Vec3{X: cow.Body.Pos.X, Y: 65, Z: 3}, Way: geom.Vec3{Z: -1}, Force: 1.4})
			if err := b.Rewrite(ball, b.Save(ball).Put("damage", 2.0)); err != nil {
				t.Fatal(err)
			}
			health := m.Health
			b.until("the "+x.shot+" hits", 20, func() bool { return len(b.audience.hits(cow)) > 0 })
			hit, cause, direct := b.audience.hits(cow)[0], int32(-1), int32(-1)
			if x.alone {
				cause = int32(ball.ID)
			}
			if x.shown {
				direct = int32(ball.ID)
			}
			equal(t, "the "+x.shot, [3]any{health - m.Health, hit.Cause, hit.Direct}, [3]any{x.hurts, cause, direct})
		}
	})
}
