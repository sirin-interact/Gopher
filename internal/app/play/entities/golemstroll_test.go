package entities

import (
	"slices"
	"testing"
)

// goalOf returns the goal with a name.
func goalOf(t *testing.T, m *Mob, name string) *goal {
	t.Helper()
	i := slices.IndexFunc(m.kind.goals, func(g goal) bool { return g.name == name })
	if i < 0 {
		t.Fatalf("no goal %s", name)
	}
	return &m.kind.goals[i]
}

// TestIronGolemStrollsInAPen looks whether an iron golem that gets nowhere still sets out, which ends its offers.
func TestIronGolemStrollsInAPen(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-2, 64, -2, 1, 67, 1, "stone")
	b.place(-1, 64, -1, 0, 67, 0, "air")
	e, m := b.put("iron_golem", 0, 64, 0)
	b.pass(3)
	stroll, out := goalOf(t, m, "golem_random_stroll_in_village"), 0
	for range 100 * patrolRests {
		if stroll.begin(b.shoreThought(e)) {
			out++
		}
	}
	if out < 50 || out > 150 {
		t.Errorf("it sets out %d times", out)
	}
	b.place(-1, 64, -1, 0, 64, 0, "water")
	b.pass(2)
	for range 20 * patrolRests {
		if stroll.begin(b.shoreThought(e)) {
			t.Fatal("it sets out in water")
		}
	}
}
