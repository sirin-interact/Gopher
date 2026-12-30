package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// working lets villagers learn and fill up their stock.
func working() villagerPart {
	return villagerPart{act: works, load: loadStock, save: saveStock, renews: func(x, was *Villager) { x.stock.day, x.stock.last = was.stock.day, was.stock.last }}
}

// works is what villagers do about their job besides their goals.
func works(t *thought, x *Villager) {
	m := &t.m.mind
	if m.pout > 0 {
		if m.pout--; m.pout == 0 {
			t.plan(deed{do: cheersUp})
		}
	}
	if x.customer != 0 && !t.there(x.customer) {
		x.customer, x.wait = 0, learnPause
		t.w.s.haggled(x)
	}
	if x.customer == 0 && x.wait > 0 {
		if x.wait--; x.wait == 0 && x.Trader.XP >= levelXP[x.Trader.Level-1] {
			t.plan(deed{do: rises})
		}
	}
	if (t.e.Age+int32(t.e.ID))%stockEvery == 0 && x.stocked && x.customer == 0 {
		t.plan(deed{do: fillsUp})
	}
}

// there reports whether a customer can still trade. Spectators keep the window that they had open.
func (t *thought) there(id entity.ID) bool {
	e := t.w.room.ents.ByID(id)
	return alive(e) && !LivingOf(e).Dead()
}

func cheersUp(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { e.SetInt(s.known.unhappy, 0) }

func rises(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Villager)
	if x.customer != 0 || x.Trader.Level >= mostLevels {
		return
	}
	x.Trader.Level++
	s.stock(e, x, x.Trader.Level)
	x.show(s, e)
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.happy})
}
