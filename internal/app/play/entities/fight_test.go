package entities

import "testing"

func TestBeingsRememberTheirFight(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Sore", 2, 65, 2)
	q, _ := b.join("Mean", 4, 65, 2)
	check := func(when string, pains int, met bool, ticks int32) {
		t.Helper()
		got, fighting, since := p.Fight(p.Entity)
		if len(got) != pains || fighting != met || since != ticks {
			t.Fatalf("%s: %d hits, fighting %v for %d ticks, want %d, %v, %d", when, len(got), fighting, since, pains, met, ticks)
		}
	}
	check("at the beginning", 0, false, 0)

	b.Hurt(p.Entity, b.Damage("minecraft:magic"), 1)
	p.Entity.Age += painPause
	check("after a hit of nobody", 1, false, 0)
	p.Entity.Age++
	check("after the pause", 0, false, 0)

	p.pause = 0
	b.Hurt(p.Entity, b.Damage("minecraft:magic"), 1)
	p.Entity.Age += 40
	p.pause = 0
	b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:player_attack").Type, By: q.Entity, Direct: q.Entity}, 2)
	p.Entity.Age += fightPause
	check("after a hit of somebody", 2, true, fightPause)
	pains, _, _ := p.Fight(p.Entity)
	if h := pains[1]; h.By != q.Entity.ID || h.Direct != q.Entity.ID || h.Amount != 2 {
		t.Fatalf("the hit was %+v", h)
	}
	p.Entity.Age++
	check("after the longer pause", 0, false, 0)

	b.Remember(p.Entity, []Pain{{Type: b.Damage("minecraft:magic").Type, Amount: 3}, {Type: b.Damage("minecraft:player_attack").Type, By: q.Entity.ID, Amount: 4}})
	check("after a plugin told", 2, true, 0)
	when := p.LastHit()
	b.Remember(p.Entity, nil)
	check("after a plugin made it forget", 0, false, 0)
	if p.LastHit() != when {
		t.Fatalf("the last hit was at %d, want %d", p.LastHit(), when)
	}

	b.Remember(p.Entity, pains)
	for range 3 * mostPains {
		p.suffer(p.Entity, Pain{Amount: 1}, false)
	}
	check("after many hits", mostPains, true, 0)
}
