package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// aimJudge hears why beings hunt and follow somebody, and refuses what it is told to.
type aimJudge struct {
	Quiet
	heard  []Aim
	refuse Aim
	other  *entity.Entity
}

func (x *aimJudge) Targeting(_ *entity.Entity, to **entity.Entity, why Aim) bool {
	x.heard = append(x.heard, why)
	if x.other != nil {
		*to = x.other
	}
	return why != x.refuse
}

func (x *aimJudge) count(why Aim) (n int) {
	for _, have := range x.heard {
		if have == why {
			n++
		}
	}
	return n
}

func TestLostTargetsHaveAReason(t *testing.T) {
	x := &aimJudge{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	nether := b.addLevel("minecraft:the_nether", 1)
	for _, c := range []struct {
		why Aim
		do  func()
	}{
		{TargetBarred, func() { b.SetMode(p, Creative) }},
		{TargetBarred, func() { b.SetMode(p, Spectator) }},
		{TargetDied, func() { p.Health, p.DeadFor = 0, 1 }},
		{Forgotten, func() { p.Body.Pos.X = 90 }},
		{TargetElsewhere, func() { b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{Y: 70}}) }},
	} {
		_, m := b.put("zombie", 0.5, 64, 0.5)
		m.Stays = true
		b.until("a target", 400, func() bool { return m.mind.target == p.ID })
		x.heard = nil
		c.do()
		b.until("no target because of "+string(c.why), 400, func() bool { return m.mind.target == 0 })
		if len(x.heard) == 0 || x.heard[0] != c.why {
			t.Errorf("heard %v, not %s", x.heard, c.why)
		}
		for _, e := range b.of("zombie") {
			b.exit(e, entity.Discarded)
		}
		b.SetMode(p, Survival)
		p.Health, p.DeadFor, p.Body.Pos = 20, 0, geom.Vec3{X: 6.5, Y: 64, Z: 0.5}
	}
}

func TestRefusedToForgetATarget(t *testing.T) {
	x := &aimJudge{refuse: Forgotten}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	z, m := b.put("zombie", 0.5, 64, 0.5)
	m.Stays = true
	b.until("a target", 400, func() bool { return m.mind.target == p.ID })
	p.Body.Pos.X = 60 // out of sight
	b.pass(100)
	equal(t, "target", m.mind.target, p.ID)
	if x.count(Forgotten) == 0 {
		t.Error("nobody was asked")
	}
	x.refuse = ""
	b.until("no target", 400, func() bool { return TargetOf(z) == 0 })
	p.Body.Pos.X = 6.5
	b.until("a target", 400, func() bool { return m.mind.target == p.ID })
	x.refuse = TargetBarred
	b.SetMode(p, Creative)
	b.pass(5)
	equal(t, "target that nobody may hunt", m.mind.target, 0)
}

func TestFoodAsksForATarget(t *testing.T) {
	for _, c := range []struct{ being, food string }{{"cow", "wheat"}, {"pig", "carrot_on_a_stick"}, {"cat", "cod"}, {"goat", "wheat"}, {"happy_ghast", "snowball"}} {
		t.Run(c.being, func(t *testing.T) {
			x := &aimJudge{}
			b := newPackLab(t, "26.4.1", &testSky{})
			b.env.Listener = x
			b.place(-32, 63, -32, 32, 63, 32, "stone")
			p, _ := b.join("Anna", 7.5, 64, 0.5)
			b.hold(p, c.food, 1)
			e, m := b.put(c.being, 0.5, 64, 0.5)
			follows := func() bool { return m.mind.feeder == p.ID }
			b.until("somebody to follow", 400, follows)
			b.pass(3)
			equal(t, "questions", x.count(AtFood), 1)
			equal(t, "follows", follows(), true)

			b.exit(e, entity.Discarded)
			x.heard, x.refuse = nil, AtFood
			e, m = b.put(c.being, 0.5, 64, 0.5)
			b.until("a question", 400, func() bool { return slices.Contains(x.heard, AtFood) })
			at := e.Body.Pos
			b.pass(2)
			equal(t, "follows against a refusal", follows(), false)
			if d := between(e.Body.Pos, at); d > 0.1 {
				t.Errorf("it goes %f far", d)
			}
			equal(t, "questions", x.count(AtFood), 1)
		})
	}
}

// TestTargetsWithoutHunting: a plugin takes the goals away that look for targets, and chooses one itself.
func TestTargetsWithoutHunting(t *testing.T) {
	x := &aimJudge{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	z, m := b.put("zombie", 0.5, 64, 0.5)
	b.Take(z, "", true, true)
	b.pass(50)
	equal(t, "target of its own", TargetOf(z), 0)
	health := p.Health
	equal(t, "may hunt", b.SetTarget(z, p.Entity, AimByPlugin), true)
	b.until("a hit", 200, func() bool { return p.Health < health })
	equal(t, "target", m.mind.target, p.ID)
	x.heard = nil
	b.SetMode(p, Creative)
	b.pass(3)
	equal(t, "target that nobody may hunt", m.mind.target, 0)
	equal(t, "heard", slices.Equal(x.heard, []Aim{TargetBarred}), true)
}
