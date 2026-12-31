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

func TestIronGolemSavesThatItIsCalm(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, _ := b.put("iron_golem", 0.5, 64, 0.5)
	until, known := b.again(e).Int64("anger_end_time")
	equal(t, "end of the anger", until, int64(-1))
	equal(t, "is saved", known, true)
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
