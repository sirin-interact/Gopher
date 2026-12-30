package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// visitorLabWith is a visitor lab in which the owner has changed something.
func visitorLabWith(t *testing.T, sky *testSky, change func(*Settings)) (*lab, *Player) {
	b, p := newVisitorLab(t, "26.4.1", sky)
	b.rules.difficulty = hard
	b.env.Rested = func(*Player) int64 { return 1 << 50 }
	set := Usual()
	change(&set)
	b.env.Settings = func(*tick.Level) Settings { return set }
	b.Reconfigure()
	return b, p
}

// visitorTicks returns the ticks in which a being of some type wants to come.
func (b *lab) visitorTicks(ticks int, kind key.Key) (when []int) {
	b.look(b.rooms[b.level.Index])
	for i := range ticks {
		g := b.visitorsAsk(func(*entity.Entity) bool { return false })
		b.tickVisitors(nil)
		for _, e := range g.came {
			if b.data.Entities[e.Type].Key == kind {
				when = append(when, i+1)
				break
			}
		}
	}
	return when
}

func TestOwnersSetTheTimesOfPhantoms(t *testing.T) {
	sky := &testSky{darkness: night}
	b, _ := visitorLabWith(t, sky, func(set *Settings) { set.Phantoms = PhantomTimes{Least: 3, Most: 3, Awake: 500} })
	when := b.visitorTicks(6000, "minecraft:phantom")
	if len(when) < 20 {
		t.Errorf("phantoms came %d times in 100 tries", len(when))
	}
	for _, n := range when {
		if n%60 != 0 {
			t.Errorf("phantoms came in tick %d, want every three seconds", n)
		}
	}
	for awake, come := range map[int32]bool{500: true, 501: false, 0: true, -1: false} {
		b, _ := visitorLabWith(t, sky, func(set *Settings) { set.Phantoms.Awake = awake })
		b.env.Rested = func(*Player) int64 { return 501 }
		if got := len(b.visitorTries(4000, b.phantomsCome)) > 0; got != come {
			t.Errorf("after 501 ticks with %d needed they come: %v", awake, got)
		}
	}
	low, high := int32(math.MaxInt32), int32(0)
	set := Usual()
	for range 5000 {
		pause := b.phantomsPause(&set)
		low, high = min(low, pause), max(high, pause)
	}
	equal(t, "usual pauses", [2]int32{low, high}, [2]int32{1200, 2380})
}

func TestPhantomsSpareThoseWhoHaveSlept(t *testing.T) {
	for _, c := range []struct {
		fair   bool
		rested int64
		hunts  bool
	}{{false, 0, true}, {true, 0, false}, {true, 71999, false}, {true, 72000, true}} {
		b, p := visitorLabWith(t, &testSky{darkness: night}, func(set *Settings) { set.Phantoms.Fair = c.fair })
		b.env.Rested = func(*Player) int64 { return c.rested }
		_, m := b.put("phantom", 0.5, 84, 0.5)
		for range phantomLooks + sleepersEvery + 5 {
			b.pass(1)
			b.tickVisitors(nil)
		}
		equal(t, "hunts", m.mind.target == p.ID, c.hunts)
	}
}

func TestOwnersSetTheTimesOfPatrols(t *testing.T) {
	sky := &testSky{day: 47999}
	quick := func(set *Settings) { set.Patrols.Every, set.Patrols.Odds, set.Patrols.Day = 50, 1, 2 }
	b, _ := visitorLabWith(t, sky, quick)
	equal(t, "patrols before the second day", len(b.visitorTicks(5000, "minecraft:pillager")), 0)
	sky.day = 48000
	when := b.visitorTicks(20000, "minecraft:pillager")
	if len(when) < 25 {
		t.Errorf("%d patrols, want nearly one in 650 ticks", len(when))
	}
	for i, last := range when[:max(len(when)-1, 0)] {
		if when[i+1]-last < 50 {
			t.Errorf("patrols in the ticks %d and %d", last, when[i+1])
		}
	}
	b, _ = visitorLabWith(t, sky, func(set *Settings) { quick(set); set.Patrols.Odds = 0 })
	equal(t, "patrols without a chance", len(b.visitorTicks(5000, "minecraft:pillager")), 0)
}

func TestPatrolsForEachPlayer(t *testing.T) {
	b, p := visitorLabWith(t, &testSky{}, func(set *Settings) {
		set.Patrols = PatrolTimes{Every: 0, Odds: 1, Day: 3, Apart: true, Lived: true}
	})
	b.setPlace(p.Entity, geom.Vec3{X: -50.5, Y: 64, Z: 0.5}, geom.Rot{})
	other, _ := b.join("Bela", 50.5, 64, 0.5)
	b.env.Played = func(who *Player) int64 {
		if who == p {
			return 71999
		}
		return 72000
	}
	b.look(b.rooms[0])
	came := 0
	for range 20 * patrolsMore {
		g := b.visitorsAsk(func(*entity.Entity) bool { return false })
		if b.tickVisitors(nil); len(g.came) > 0 {
			if came++; g.came[0].Body.Pos.X < 0 {
				t.Errorf("a patrol for a player who is new, at %v", g.came[0].Body.Pos)
			}
		}
	}
	if came < 10 {
		t.Errorf("%d patrols for %s, want about 40", came, other.Name)
	}
	other.patrol = 5
	b.tickVisitors(nil)
	equal(t, "ticks until the next patrol", other.patrol, int32(4))
}

func TestOwnersSetTheTimesOfTraders(t *testing.T) {
	b, _ := visitorLabWith(t, &testSky{}, func(set *Settings) {
		set.Traders = TraderTimes{Minute: 10, Every: 100, First: 30, More: 7, Most: 40}
	})
	r := b.rooms[0]
	b.mindless("wandering_trader")
	x := &b.visitorsOf(0).trader
	equal(t, "at first", *x, arrivals{10, 100, 30})
	for _, want := range []int32{37, 40, 40} {
		for range 100 {
			b.awaitTrader(r, x)
		}
		equal(t, "after a day", *x, arrivals{10, 100, want})
	}
	x.chance = 10 // of a world where less was wanted
	for range 100 {
		b.awaitTrader(r, x)
	}
	equal(t, "chance after a saved one that is too low", x.chance, int32(37))
	*x = arrivals{1200, 24000, 25}
	b.Reconfigure()
	equal(t, "after another setting", *x, arrivals{10, 100, 25})
}

func TestVisitorsOnlyComeWhereTheyMay(t *testing.T) {
	b, _ := visitorLabWith(t, &testSky{darkness: night}, func(set *Settings) { set.Phantoms.Least, set.Phantoms.Most = 1, 1 })
	b.env.Visited = func(l *tick.Level) bool { return l != b.level }
	equal(t, "phantoms where nobody comes", len(b.visitorTicks(2000, "minecraft:phantom")), 0)
	equal(t, "a trader to save", b.SaveTrader(b.level) == nil, true)
	b.env.Visited = nil
	equal(t, "phantoms elsewhere", len(b.visitorTicks(2000, "minecraft:phantom")) > 0, true)
}
