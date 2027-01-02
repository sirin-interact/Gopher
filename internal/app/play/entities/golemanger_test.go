package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

func TestIronGolemRage(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Clock = func(*tick.Level) int64 { return 0 }
	p, _ := b.join("Anna", 4.5, 64, 0.5)
	e, m := b.put("iron_golem", 0.5, 64, 0.5)
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.pass(1)
	x, least, most := m.Nature.(*IronGolem), int64(math.MaxInt64), int64(0)
	for range 5000 {
		x.Fury = Fury{Until: calm, At: p.UUID}
		m.kind.act(b.shoreThought(e))
		least, most = min(least, x.Until), max(most, x.Until)
	}
	equal(t, "angry for so many ticks", [2]int64{least, most}, [2]int64{400, 780})
}

func TestCalmOnesSaveThatTheyAreCalm(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"iron_golem", "wolf", "bee", "enderman", "zombified_piglin", "polar_bear"} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			until, known := b.again(e).Int64("anger_end_time")
			equal(t, name+", end of the anger", until, int64(-1))
			equal(t, name+", is saved", known, true)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestIronGolemsAndCreativePlayers changes the mode of a player who has hit a golem. Until 1.21.11 it remembers that.
func TestIronGolemsAndCreativePlayers(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		for _, mode := range []Mode{Creative, Spectator} {
			b := newPackLab(t, v, &testSky{})
			b.env.Clock = func(*tick.Level) int64 { return 0 }
			p, _ := b.join("Anna", 8.5, 64, 0.5)
			e, m := b.put("iron_golem", 0.5, 64, 0.5)
			b.Hurt(e, Source{Type: b.Damage(thrown).Type, By: p.Entity}, 0)
			b.pass(3)
			equal(t, "hunts", TargetOf(e), p.ID)
			b.SetMode(p, mode)
			b.pass(3)
			equal(t, "hunts no more", TargetOf(e), entity.ID(0))
			equal(t, "still angry", m.Nature.(*IronGolem).raging(0), v == "1.21.11")
		}
	})
}

// TestAngerIsDrawnAnew looks in every tick how long beings are still angry at somebody whom they hunt. Newer bees draw that once.
func TestAngerIsDrawnAnew(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		for _, name := range []string{"wolf", "bee", "iron_golem", "polar_bear", "zombified_piglin"} {
			b := newPackLab(t, v, &testSky{})
			now := int64(1000)
			b.env.Clock = func(*tick.Level) int64 { return now }
			p, _ := b.join("Anna", 6.5, 64, 0.5)
			e, m := b.put(name, 0.5, 64, 0.5)
			m.Stays = true
			b.hits(p, e, 1)
			b.until("it hunts", 10, func() bool { return m.mind.target == p.ID })
			b.pass(2)
			x, was, draws, ticks := m.Nature.(interface{ fury() *Fury }).fury(), int64(0), 0, 400
			if name == "bee" {
				ticks = 50 // later it stings
			}
			for range ticks {
				p.Health = 20
				now++
				b.pass(1)
				if left := x.Until - now; x.Until != was {
					if draws++; left < 400 || left > 780 {
						t.Errorf("%s: angry for %d ticks", name, left)
					}
				}
				was = x.Until
			}
			if often := draws > ticks/2; often != (name != "bee" || v == "1.21.11") {
				t.Errorf("%s: its anger is drawn %d times", name, draws)
			}
		}
	})
}
