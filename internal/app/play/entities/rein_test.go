package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// jockey puts a being on the back of another one.
func (b *lab) jockey(rider, mount string, x, z float64) (e, v *entity.Entity) {
	b.t.Helper()
	v, _ = b.put(mount, x, 64, z)
	e, _ = b.put(rider, x, 65, z)
	equal(b.t, rider+" rides", b.Seat(e, v), true)
	return e, v
}

func TestMobsSteerTheirMounts(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			rider, mount, weapon string
			small, still         bool
			comes                bool
		}{
			{"zombie", "chicken", "", true, false, true}, {"zombie", "pig", "", false, false, true}, {"zombie", "zombie_horse", "", false, false, true},
			{"skeleton", "skeleton_horse", "iron_sword", false, false, true}, {"vindicator", "ravager", "iron_axe", false, false, true},
			{"zombie", "pig", "", false, true, false}, {"slime", "pig", "", false, false, false}, {"cow", "chicken", "", false, false, false},
		} {
			name := x.rider + " on " + x.mount
			b.SetHealth(p.Entity, 20)
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			e, v := b.jockey(x.rider, x.mount, 10.5, 0.5)
			m, n := e.Logic.(*Mob), v.Logic.(*Mob)
			if m.Gear[MainHand] = b.stack("air", 0); x.weapon != "" {
				m.Gear[MainHand] = b.stack(x.weapon, 1)
			}
			if x.small {
				b.SetGrowth(e, forever)
			}
			n.Still = x.still
			hurt := false
			for range 400 {
				b.aimAt(m, p.Entity)
				if b.pass(1); p.Health < 20 {
					hurt = true
					break
				}
			}
			equal(t, name+": is hurt", hurt, x.comes)
			equal(t, name+": still rides", e.Vehicle, v.ID)
			b.exit(e, entity.Discarded)
			b.exit(v, entity.Discarded)
		}
	})
}

// TestMountsKeepTheirSpeed has numbers from the official server: blocks in five seconds of a straight way.
func TestMountsKeepTheirSpeed(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, v := b.jockey("zombie", "chicken", 30.5, 0.5)
		b.SetGrowth(e, forever)
		b.aimAt(e.Logic.(*Mob), p.Entity)
		b.pass(60)
		from := v.Body.Pos.X
		b.pass(100)
		if went := from - v.Body.Pos.X; went < 13 || went > 15.5 {
			t.Errorf("a chicken with a rider went %v blocks", went)
		}
	})
}

// TestRavagersKeepTheirWill has what ravagers of the official server do ten blocks from a victim.
func TestRavagersKeepTheirWill(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			rider        string
			still, bites bool
		}{{"evoker", false, true}, {"evoker", true, true}, {"pillager", true, true}, {"vindicator", true, true}, {"witch", true, true}, {"zombie", true, false}, {"skeleton", true, false}} {
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			e, v := b.jockey(x.rider, "ravager", 10.5, 0.5)
			e.Logic.(*Mob).Still = x.still
			bites := false
			for n := 0; n < 200 && !bites; n++ {
				b.SetHealth(p.Entity, 20)
				b.aimAt(v.Logic.(*Mob), p.Entity)
				b.pass(1)
				bites = v.Logic.(*Mob).Nature.(*Ravager).Bite > 0
			}
			equal(t, x.rider+": the ravager bites", bites, x.bites)
			equal(t, x.rider+": it stays where it is", v.Body.Pos.X == 10.5, !x.bites)
			b.exit(e, entity.Discarded)
			b.exit(v, entity.Discarded)
			for _, vex := range b.of("vex") {
				b.exit(vex, entity.Discarded)
			}
		}
	})
}

// TestTwoWillsOfARavager: a pillager stops the ravager to shoot, which then goes on by itself a little at a time.
func TestTwoWillsOfARavager(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, v := b.jockey("pillager", "ravager", 12.5, 0.5)
		m := e.Logic.(*Mob)
		m.Gear[MainHand] = b.stack("crossbow", 1)
		at := func(ticks int) float64 {
			for range ticks {
				b.SetHealth(p.Entity, 20)
				b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
				b.aimAt(m, p.Entity)
				b.aimAt(v.Logic.(*Mob), p.Entity)
				b.pass(1)
			}
			return v.Body.Pos.X - 0.5
		}
		if first, later := at(100), at(200); first < 5 || first > 8 || later > first-0.5 {
			t.Errorf("%v blocks away after 100 ticks, %v after 300", first, later)
		}
	})
}

func TestRavagersRestBetweenBites(t *testing.T) {
	inIllagerLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		_, m := b.put("ravager", 2.5, 64, 0.5)
		x := m.Nature.(*Ravager)
		var bites []int
		for n, last := 0, int32(0); n < 120; n++ {
			b.SetHealth(p.Entity, 20)
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			b.aimAt(m, p.Entity)
			if b.pass(1); x.Bite > last {
				bites = append(bites, n)
			}
			last = x.Bite
		}
		if len(bites) < 3 {
			t.Fatalf("bites at %v", bites)
		}
		for i := range bites[1:] {
			equal(t, "ticks from one to the next", bites[i+1]-bites[i], 29)
		}
	})
}

func TestCarriersAreNotPushed(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		_, v := b.jockey("zombie", "cow", 0.5, 0.5)
		other, m := b.put("cow", 0.9, 64, 0.5)
		m.Still = true
		alone, _ := b.put("cow", 1.3, 64, 0.5)
		for _, e := range []*entity.Entity{v, alone} {
			th := b.shoreThought(e)
			th.b.Vel = geom.Vec3{}
			th.crowd()
			equal(t, "is pushed", th.b.Vel != geom.Vec3{}, e == alone)
		}
		b.exit(other, entity.Discarded)
	})
}

func TestRidersOfSpidersKeepAway(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, v := b.jockey("skeleton", "spider", 8.5, 0.5)
		m := e.Logic.(*Mob)
		m.Gear[MainHand] = b.stack("bow", 1)
		b.aimAt(m, p.Entity)
		b.aimAt(v.Logic.(*Mob), p.Entity)
		moved, shots := false, 0
		for range 200 {
			b.SetHealth(p.Entity, 20)
			b.pass(1)
			moved = moved || v.Body.Pos.Z != 0.5
			shots = max(shots, len(b.of("arrow")))
			if between(v.Body.Pos, p.Body.Pos) < 9 {
				t.Fatalf("the spider attacks from %v", v.Body.Pos)
			}
		}
		equal(t, "it strafes", moved, true)
		equal(t, "the skeleton shoots", shots > 0, true)
	})
}

// TestWilfulMounts has what beings of the Nether do on the official server with a zombie on their back that hunts a villager.
func TestWilfulMounts(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"piglin", "piglin_brute", "hoglin"} {
			o, n := b.put("villager", 11.5, 64, 0.5)
			n.Still = true
			e, v := b.jockey("zombie", name, 0.5, 0.5)
			b.aimAt(e.Logic.(*Mob), o)
			b.until("a "+name+" comes to the prey of its rider", 300, func() bool { return between(v.Body.Pos, o.Body.Pos) < 4 || !alive(o) })
			b.clearNether()
		}
	})
}
