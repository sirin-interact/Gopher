package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestIronGolemNearsItsTarget has the first way that it takes, which ends anywhere on that side of it.
func TestIronGolemNearsItsTarget(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	cow, x := b.put("cow", 20.5, 64, 0.5)
	x.Still = true
	e, m := b.put("iron_golem", 0.5, 64, 0.5)
	b.pass(3)
	b.SetTarget(e, cow, AimByPlugin)
	nears := &m.kind.goals[slices.IndexFunc(m.kind.goals, func(g goal) bool { return g.name == "move_towards_target" })]
	ways, aside := 0, 0
	for range 200 {
		th := b.shoreThought(e)
		if m.mind.at = len(m.mind.way); !nears.begin(th) {
			continue
		}
		to := middle(m.mind.way[len(m.mind.way)-1])
		if ways++; to.X < 0 || to.X > 17 {
			t.Fatalf("it goes to %v", to)
		}
		if math.Abs(to.Z-0.5) > to.X {
			aside++
		}
	}
	if ways < 100 || aside < ways/10 || aside > ways*9/10 {
		t.Errorf("%d ways, %d of them more aside than ahead", ways, aside)
	}
}

// TestIronGolemHuntsAsOftenAsMeasured counts how many of their looks for a monster find the one beside them.
func TestIronGolemHuntsAsOftenAsMeasured(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	husk, x := b.put("husk", 5.5, 64, 0.5)
	x.Still = true
	for name, odds := range map[string]int{"iron_golem": 3} {
		e, m := b.put(name, 0.5, 64, 0.5)
		b.pass(3)
		i := len(m.kind.hunts) - 1 // those before it are about whoever has made it angry
		if m.kind.hunts[i].name != "nearest_attackable" {
			t.Fatalf("%s hunts nobody", name)
		}
		const looks = 6000
		found := 0
		for range looks {
			m.mind.target = 0
			if m.kind.hunts[i].begin(b.shoreThought(e)) {
				found++
			}
		}
		if want := looks / odds; found < want*9/10 || found > want*11/10 {
			t.Errorf("%s finds it %d times, want about %d", name, found, want)
		}
		b.exit(e, entity.Discarded)
	}
	b.exit(husk, entity.Discarded)
}
