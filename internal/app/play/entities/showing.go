package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	showReach = 4.0  // blocks from a player at which a villager holds up what it sells
	showSight = 16.0 // blocks at which it notices one
	showLooks = 20   // ticks between two looks for somebody
	showTurns = 40   // ticks for each of the goods, and those after which it forgets where it was
)

// showing is how a villager holds up what it sells for the thing that a player has in the hand.
type showing struct {
	on    bool        // its hand is for that
	to    entity.ID   // the player whom it has seen
	wish  registry.ID // what that one holds
	place int         // in the round of the goods that fit
	wait  int32       // ticks until the next one
	idle  int32       // ticks without any that fits
}

// presenting lets villagers hold up what they sell.
func presenting() villagerPart {
	return villagerPart{act: showsGoods, renews: func(x, was *Villager) { x.showing = was.showing }}
}

func showsGoods(t *thought, x *Villager) {
	q := &x.showing
	if (t.e.Age+int32(t.e.ID))%showLooks == 0 {
		q.to = 0
		if p, far := t.nearest(); p != nil && far <= showSight*showSight && t.sees(p.Entity) {
			q.to = p.ID
		}
	}
	p := t.player(q.to)
	if p == nil || between(p.Body.Pos, t.b.Pos) > showReach*showReach || x.slumber.asleep || t.m.Baby() || t.w.s.jobless(x) {
		if q.on {
			*q = showing{to: q.to}
			t.plan(deed{do: holdsUp, n: -1})
		}
		return
	}
	if !q.on {
		*q = showing{on: true, to: q.to, wish: registry.None, wait: showTurns}
		t.plan(deed{do: holdsUp, n: -1})
	}
	wish := registry.None
	if st := p.Gear[MainHand]; st.Count > 0 {
		wish = st.Item
	}
	if !x.stocked {
		if wish != registry.None {
			t.plan(deed{do: stocksFirst})
		}
		return
	}
	_, fits := x.fitting(wish, 0)
	if wish != q.wish {
		if q.wish = wish; fits > 0 {
			t.plan(deed{do: holdsUp})
		} else {
			t.plan(deed{do: holdsUp, n: -1})
		}
	}
	if fits == 0 {
		if q.idle++; q.idle >= showTurns {
			q.place, q.wait, q.idle = 0, showTurns, 0
		}
		return
	}
	if q.idle = 0; fits > 1 {
		if q.wait--; q.wait <= 0 {
			q.place, q.wait = (q.place+1)%fits, showTurns
			t.plan(deed{do: holdsUp, n: float32(q.place)})
		}
	}
}

// fitting returns one of the goods for which a villager wants some kind of things, and how many there are.
func (x *Villager) fitting(wish registry.ID, place int) (good item.Stack, n int) {
	for i := range x.Trader.Offers {
		o := &x.Trader.Offers[i]
		if o.SoldOut() || (o.First.Empty() || o.First.Item != wish) && (o.Second.Empty() || o.Second.Item != wish) {
			continue
		}
		if n == place {
			good = o.Result
		}
		n++
	}
	return good, n
}

func stocksFirst(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x := m.Nature.(*Villager); !x.stocked {
		s.stock(e, x, 1)
	}
}

// holdsUp puts one of the goods into the hand of a villager, or nothing. It is only for show, and nobody gets it.
func holdsUp(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	var good item.Stack
	if x := m.Nature.(*Villager); d.n >= 0 {
		good, _ = x.fitting(x.showing.wish, int(d.n))
	}
	if good.Empty() && m.Gear[MainHand].Empty() {
		return
	}
	if SetDropChance(e, MainHand, 0); good.Empty() {
		SetDropChance(e, MainHand, usualDrop)
	}
	s.rearm(e, m, MainHand, good)
}
