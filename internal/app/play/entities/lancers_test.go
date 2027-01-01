package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestMonstersChargeWithSpears looks how fast they come at somebody.
func TestMonstersChargeWithSpears(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			mount, rider string
			pace         float64 // blocks per tick
		}{{"", "zombie", 0.1165}, {"", "husk", 0.1165}, {"", "zombie_villager", 0.1165}, {"zombie_horse", "zombie", 0.2186}, {"horse", "zombie", 0.1115}, {"camel_husk", "husk", 0.2855}} {
			p, _ := b.join("Anna", 16.5, 64, 0.5)
			e, m := b.put(c.rider, 0.5, 64, 0.5)
			m.Gear[MainHand] = b.stack("iron_spear", 1)
			runs := e
			if c.mount != "" {
				x, xm := b.put(c.mount, 0.5, 64, 0.5)
				xm.SetBase(b.known.speed, map[string]float64{"horse": 0.225, "zombie_horse": 0.225, "camel_husk": 0.09}[c.mount])
				b.Mount(e, x)
				runs = x
			}
			b.harmed()
			health, fastest, at := p.Health, 0.0, runs.Body.Pos
			for i := 0; i < 400 && p.Health == health; i++ {
				b.pass(1)
				fastest = max(fastest, math.Hypot(runs.Body.Pos.X-at.X, runs.Body.Pos.Z-at.Z))
				at = runs.Body.Pos
			}
			what := fmt.Sprintf("a %s with a spear on %q", c.rider, c.mount)
			if math.Abs(fastest-c.pace) > c.pace/12 {
				t.Errorf("%s: %.4f blocks per tick, want %.4f", what, fastest, c.pace)
			}
			if c.mount != "camel_husk" { // whether that one hits depends on its seat as well
				equal(t, what+" hits", p.Health < health, true)
				equal(t, what+": kind of the hit", slices.Contains(b.harmed(), key.MC("spear")), true)
				away := 0.0
				for range 120 {
					b.pass(1)
					away = max(away, flat(e, p.Entity))
				}
				equal(t, what+" runs on before it comes again", away > 4, true)
			}
			b.exit(e, entity.Discarded)
			if runs != e {
				b.exit(runs, entity.Discarded)
			}
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

// TestSpearmenRunToTheCorners looks at the places to which they run away from somebody. The official zombies end 5 or 6 blocks to each side of
// where they begin beside it, those on a mount 2 farther, and every fourth or sixth try is good. When the spear has been held out for too long,
// they want to be farther away, and think of a good place more often the farther away they are.
func TestSpearmenRunToTheCorners(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 264, 0.5)
	victim, v := b.put("villager", 0.5, 64, 0.5)
	v.Still = true
	for _, c := range []struct {
		mount                  string
		far, least, more, most float64
		share                  float64
	}{
		{"", 1.3, lanceNear, 1, 5.7, 0.24}, {"zombie_horse", 1.3, lanceNear, 1, 7.7, 0.175},
		{"", 4.3, lanceFar, 2, 6.7, 0.43}, {"", 7.3, lanceFar, 2, 3.7, 0.78}, {"zombie_horse", 7.3, lanceFar, 2, 5.7, 0.53}, {"", 11.3, lanceFar, 2, 0, 0},
	} {
		e, _ := b.put("zombie", 0.5+c.far, 64, 0.5)
		if c.mount != "" {
			mount, _ := b.put(c.mount, 0.5+c.far, 64, 0.5)
			equal(t, "gets on", b.Mount(e, mount), true)
			mount.Body.OnGround = true
		}
		e.Body.OnGround = true
		const tries = 4000
		runs := 0
		for range tries {
			th := b.shoreThought(e)
			th.bridles()
			if !th.lanceLeaves(victim, c.far, c.least, c.more) {
				continue
			}
			runs++
			here, to := blockAt(e.Body.Pos), blockAt(th.m.mind.goal)
			x, z, least := float64(to.X-here.X), float64(to.Z-here.Z), max(c.most-c.more, 0)
			if x < 0 || x > c.most || z < -c.most-1 || z > c.most || math.Hypot(x+1, math.Abs(z)+1) < least*math.Sqrt2 {
				t.Fatalf("%v blocks away on a %q: it runs %v, %v blocks", c.far, c.mount, x, z)
			}
		}
		if share := float64(runs) / tries; math.Abs(share-c.share) > 0.04 {
			t.Errorf("%v blocks away on a %q: %.3f of the tries are good, want %.2f", c.far, c.mount, share, c.share)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestSpearmenStopBesideTheirVictim has them come at a villager. The official ones start at once, hit a first time from 2.5 or 2.6 blocks and
// again 10 ticks later, and come no closer than 1.2 blocks.
func TestSpearmenStopBesideTheirVictim(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 24.5)
	const runs = 40
	for _, mount := range []string{"", "pig"} {
		twice := 0
		for range runs {
			victim, v := b.put("villager", 0.5, 64, 0.5)
			v.SetBase(b.known.speed, 0)
			v.SetBase(b.data.ID(attributes, "minecraft:knockback_resistance"), 1)
			e, m := b.put("zombie", 7.5, 64, 0.5)
			body := e
			if mount != "" {
				body, _ = b.put(mount, 7.5, 64, 0.5)
				b.Mount(e, body)
			}
			m.Gear[MainHand] = b.stack("iron_spear", 1)
			b.SetTarget(e, victim, ForOthers)
			b.pass(8)
			equal(t, "a zombie on a "+mount+" starts at once", flat(body, victim) < 6.9, true)
			var hits []int
			near := math.Inf(1)
			for i := range 75 {
				v.Health = 20
				b.pass(1)
				if v.Health < 20 {
					hits = append(hits, i)
				}
				near = min(near, flat(body, victim))
			}
			twice += int(switched(len(hits) == 2 && hits[1]-hits[0] == 10))
			if near < 1.15 || near > 1.6 {
				t.Errorf("on a %q: it comes as close as %.2f blocks", mount, near)
			}
			for _, o := range []*entity.Entity{victim, e, body} {
				if alive(o) {
					b.exit(o, entity.Discarded)
				}
			}
		}
		if twice < runs/2 {
			t.Errorf("on a %q: %d of %d hit twice in a run", mount, twice, runs)
		}
	}
}

// TestSpearsOfRidersHitHard has zombies on tame horses, which look down at their victim. The official ones take 4 with their first hit, on normal.
func TestSpearsOfRidersHitHard(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 24.5)
	const runs = 60
	n := 0
	for range runs {
		victim, v := b.put("villager", 0.5, 64, 0.5)
		v.SetBase(b.known.speed, 0)
		v.SetBase(b.data.ID(attributes, "minecraft:knockback_resistance"), 1)
		e, m := b.put("zombie", -8.5, 64, 0.5)
		horse, _ := b.tamely("horse", -8.5, 0.5)
		b.Mount(e, horse)
		b.equip(e, m, MainHand, b.stack("iron_spear", 1))
		b.SetTarget(e, victim, ForOthers)
		var harm []float32
		for range 120 {
			v.Health = 20
			b.pass(1)
			if v.Health < 20 {
				harm = append(harm, 20-v.Health)
			}
		}
		n += int(switched(len(harm) > 0 && harm[0] == 4))
		for _, o := range []*entity.Entity{victim, e, horse} {
			b.exit(o, entity.Discarded)
		}
	}
	if n < runs*3/4 {
		t.Errorf("the first hits of %d of %d take 4", n, runs)
	}
}

// TestWhoStandsDoesNotFall looks at the pace that counts for a spear. What stands is always pulled down a bit.
func TestWhoStandsDoesNotFall(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("villager", 0.5, 64, 0.5)
	e.Body.Vel = geom.Vec3{X: 0.1, Y: -0.0784}
	e.Body.OnGround = true
	equal(t, "pace of one who stands", paceOf(e), geom.Vec3{X: 0.1})
	e.Body.OnGround = false
	equal(t, "pace of one who falls", paceOf(e), e.Body.Vel)
	m.Still = true
	equal(t, "pace of one without a will, who was pushed", paceOf(e), geom.Vec3{})
}

// TestSpearsHitDummiesAgain lets a zombie run through a villager that nothing moves.
func TestSpearsHitDummiesAgain(t *testing.T) {
	for _, version := range versions {
		b := newPackLab(t, version, &testSky{darkness: night, day: 18000})
		_, m := b.put("zombie", -9.5, 64, 0.5)
		m.Gear[MainHand] = b.stack("iron_spear", 1)
		_, v := b.put("villager", 2.5, 64, 0.5)
		v.Still, v.Health = true, 1000
		v.SetBase(b.known.maxHealth, 1000)
		hits, last := 0, v.Health
		for range 300 {
			if b.pass(1); v.Health < last {
				hits, last = hits+1, v.Health
			}
		}
		if hits < 3 {
			t.Errorf("%s: %d hits in 300 ticks", version, hits)
		}
	}
}
