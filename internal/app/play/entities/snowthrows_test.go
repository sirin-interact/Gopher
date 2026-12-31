package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestSnowGolemThrowsOnItsWay(t *testing.T) {
	b := newGolemField(t, "26.4.1", &testSky{}, "minecraft:plains")
	e, m := b.put("snow_golem", 0.5, 64, 0.5)
	b.pass(3)
	husk, x := b.put("husk", 15.5, 64, 0.5)
	x.Still = true
	b.until("it aims", 200, func() bool { return TargetOf(e) == husk.ID })
	b.pass(2)
	equal(t, "walks", m.mind.at < len(m.mind.way), true)
	ticks := 2
	b.until("it throws", 40, func() bool { ticks++; return b.heard("minecraft:entity.snow_golem.shoot") > 0 })
	if ticks < snowGolemPause || ticks > snowGolemPause+3 {
		t.Errorf("throws after %d ticks", ticks)
	}
	if far := flat(e, husk); far <= snowGolemReach {
		t.Errorf("only from %v blocks", far)
	}

	near, y := b.put("snow_golem", 0.5, 64, 20.5)
	b.pass(3)
	b.Move(husk, Place{Level: b.level, Pos: geom.Vec3{X: 8.5, Y: 64, Z: 20.5}})
	b.SetTarget(near, husk, AimByPlugin)
	b.until("the other one walks too", 6, func() bool { return y.mind.at < len(y.mind.way) })
	b.pass(snowGolemSight + 1)
	equal(t, "until it has seen enough", y.mind.at < len(y.mind.way), false)
}

// TestSnowGolemHuntsAsOftenAsMeasured counts how many of their looks for a monster find the one beside them.
func TestSnowGolemHuntsAsOftenAsMeasured(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	husk, x := b.put("husk", 5.5, 64, 0.5)
	x.Still = true
	for name, odds := range map[string]int{"snow_golem": 5} {
		e, m := b.put(name, 0.5, 64, 0.5)
		b.pass(3)
		i := slices.IndexFunc(m.kind.hunts, func(g goal) bool { return g.name == "nearest_attackable" })
		if i < 0 {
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
