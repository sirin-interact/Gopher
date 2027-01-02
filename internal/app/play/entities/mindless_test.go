package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestFusesWithoutAI has creepers without a will of their own: one that is lit explodes when its fuse is over, and so does one that
// loses its will while it hisses.
func TestFusesWithoutAI(t *testing.T) {
	blasts := &testBlasts{}
	b := newMeadow(t, func(e *Env) { e.Blasts = blasts })
	for _, still := range []bool{true, false} { // one that a plugin keeps from noticing anything does the same
		for _, fuse := range []int32{12, creeperFuse} {
			e, m := b.put("creeper", 0.5, 64, 0.5)
			x := m.Nature.(*Creeper)
			m.Still, m.Dull, x.Lit, x.Fuse = still, !still, true, fuse
			equal(t, "ticks", int32(b.until("it explodes", 100, func() bool { return !alive(e) })), fuse)
		}
		e, m := b.put("creeper", 0.5, 64, 0.5)
		m.Still, m.Dull = still, !still
		b.pass(2 * creeperFuse)
		equal(t, "one that nobody has lit is there", alive(e), true)
		m.Nature.(*Creeper).Swell, m.Nature.(*Creeper).rising = 15, true
		b.until("it goes on", creeperFuse-15+1, func() bool { return !alive(e) })
	}
	equal(t, "explosions", len(blasts.list), 6)
}

type damper struct {
	Quiet
	asked int
}

func (x *damper) Priming(*entity.Entity, *float32, *bool) bool { x.asked++; return false }

// TestRefusedExplosions: who may not explode is not lit any more. One with a will of its own calms down, the others begin anew.
func TestRefusedExplosions(t *testing.T) {
	b, x := newMeadow(t, nil), &damper{}
	b.env.Listener = x
	for _, c := range []struct {
		still, dull bool
		asked       int
	}{{false, false, 1}, {true, false, 4}, {false, true, 4}} {
		e, m := b.put("creeper", 0.5, 64, 0.5)
		n := m.Nature.(*Creeper)
		m.Still, m.Dull, n.Lit, n.Fuse, x.asked = c.still, c.dull, true, 10, 0
		b.pass(10)
		equal(t, "asked once", x.asked, 1)
		equal(t, "lit", n.Lit, false)
		b.pass(33)
		equal(t, "asked", x.asked, c.asked)
		equal(t, "swells", n.Swell > 0, c.asked > 1)
		b.exit(e, entity.Discarded)
	}
}

// TestBreathWithoutAI: nautiluses, axolotls and dolphins without a will of their own do not dry out on land.
func TestBreathWithoutAI(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.place(-4, 62, -4, 40, 63, 4, "stone")
		b.place(19, 64, -1, 21, 67, 1, "water")
		for _, x := range []struct {
			kind        string
			still, sunk bool
			air         int32 // ten ticks after it had 100
		}{
			{"nautilus", false, false, 90}, {"nautilus", false, true, 300}, {"nautilus", true, false, 140}, {"nautilus", true, true, 140},
			{"axolotl", false, false, 90}, {"axolotl", false, true, 6000}, {"axolotl", true, false, 140}, {"axolotl", true, true, 140},
			{"dolphin", false, true, 90}, {"dolphin", true, false, 4800}, {"dolphin", true, true, 4800},
			{"zombie_nautilus", true, false, 140}, {"cod", true, false, 90}, {"squid", true, false, 90}, {"tadpole", true, false, 90},
		} {
			at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
			if x.sunk {
				at.X, at.Y = 20.5, 65
			}
			e := b.Spawn(b.level, b.Types.ID(key.MC(x.kind)), at, Summoned)
			m := e.Logic.(*Mob)
			m.Still, m.Air = x.still, 100
			m.SetBase(b.known.speed, 0)
			wet := int32(0)
			if d, ok := m.Nature.(*Dolphin); ok {
				wet = d.Moistness
			}
			b.pass(10)
			if m.Air != x.air {
				t.Errorf("%+v: air %d", x, m.Air)
			}
			if d, ok := m.Nature.(*Dolphin); ok && x.still && d.Moistness != wet {
				t.Errorf("%+v: moistness %d, was %d", x, d.Moistness, wet)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestGogglesWithoutAI: the goggles of a happy ghast move with and without a harness, a will of its own, and noticing anything.
func TestGogglesWithoutAI(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, mind := range [][2]bool{{false, false}, {true, false}, {false, true}} {
			for _, harness := range []bool{false, true} {
				e, m := b.put("happy_ghast", 0.5, 66, 0.5)
				if m.Still, m.Dull = mind[0], mind[1]; harness {
					m.Gear[BodyArmor] = b.stack("blue_harness", 1)
				}
				cow, _ := b.put("cow", 8.5, 64, 0.5)
				b.pass(2)
				heard := func() [2]bool {
					down, up := b.skySound("entity.happy_ghast.harness_goggles_down"), b.skySound("entity.happy_ghast.harness_goggles_up")
					b.audience.near = nil
					return [2]bool{down != nil, up != nil}
				}
				equal(t, "before", heard(), [2]bool{})
				b.Mount(cow, e)
				b.pass(3)
				equal(t, "gets on", heard(), [2]bool{true, false})
				b.Dismount(cow)
				b.pass(3)
				equal(t, "gets off", heard(), [2]bool{false, true})
				b.exit(e, entity.Discarded)
				b.exit(cow, entity.Discarded)
			}
		}
	})
}

// TestGettingOffWithoutAI: whoever does not steer a mount gets off to the right of its look, not of the own one.
func TestGettingOffWithoutAI(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.place(-4, 62, -4, 4, 63, 4, "stone")
		for _, x := range []struct {
			kind string
			yaw  float32
			side geom.Vec3
		}{
			{"horse", 90, geom.Vec3{Z: -0.998245}}, {"horse", 0, geom.Vec3{X: -0.998245}}, {"horse", 115, geom.Vec3{X: 0.465489, Z: -0.998245}},
			{"donkey", 180, geom.Vec3{X: 0.998245}}, {"llama", -90, geom.Vec3{Z: 0.75001}}, {"camel", 90, geom.Vec3{Z: -1.15001}},
		} {
			for _, still := range []bool{true, false} {
				e, m := b.put(x.kind, 0.5, 64, 0.5)
				m.Still = still
				b.setPlace(e, e.Body.Pos, geom.Rot{Yaw: x.yaw})
				rider, r := b.put("zombie", 3.5, 64, 3.5)
				r.Still = true
				b.Mount(rider, e)
				rider.Body.Rot.Yaw = x.yaw + 70
				b.Dismount(rider)
				if got := rider.Body.Pos.Minus(e.Body.Pos); got.Minus(x.side).Squared() > 1e-5 {
					t.Errorf("off a %s that looks to %v: %v, want %v", x.kind, x.yaw, got, x.side)
				}
				b.exit(e, entity.Discarded)
				b.exit(rider, entity.Discarded)
			}
		}
	})
}
