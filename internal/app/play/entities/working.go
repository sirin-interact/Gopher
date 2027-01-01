package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

const (
	workReach = 1.73 // blocks to the centre of a block at which a villager works
	workPace  = 0.4
	workEvery = 300 // ticks
	workOdds  = 3   // one of so many times one that walks around works again after that time, else only after twice as long

	strollEvery    = 90 // ticks between two strolls at work, at least
	workStrollOdds = 45 // then one begins in one of so many thoughts
	strollSide     = 5  // blocks
	strollClimb    = 5  // one of so many strolls leads onto the block

	learnHeals   = 200 // ticks of regeneration for a new level
	learnsAtOnce = 777 // protocol from which on a level comes with the trade, not after the window is shut

	byTrade Dose = "VILLAGER_TRADE"
)

// working lets villagers go to their blocks, work there, learn and fill up their stock.
func working() villagerPart {
	return villagerPart{
		goals: []goal{villagerCommutes(4), villagerStrolls(5), villagerTends(6)}, act: works, load: loadStock, save: saveStock,
		renews: func(x, was *Villager) {
			x.stock.day, x.stock.due, x.stock.strolls, x.stock.strolled = was.stock.day, was.stock.due, was.stock.strolls, was.stock.strolled
		},
		turns: func(t *thought, x *Villager, _, to Duty) {
			if to == Work && t.e.Age >= x.stock.due && !t.atWork(x) {
				x.stock.strolled = true
				t.worksLater(x)
			}
		},
	}
}

// worksLater draws when a villager works next. One that does not get away from its block works more often.
func (t *thought) worksLater(x *Villager) {
	x.stock.due = t.e.Age + workEvery
	if x.stock.strolled && t.m.mind.dice.below(workOdds) != 0 {
		x.stock.due += workEvery
	}
	x.stock.strolled = false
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
		if x.wait--; x.wait == 0 && x.learns {
			t.plan(deed{do: learns})
		}
	}
	if x.day.now != Work || !t.atWork(x) {
		return
	}
	x.search.astray[siteClaim] = false
	if t.e.Age >= x.stock.due {
		t.worksLater(x)
		t.lookAt(middle(x.Mind.Site.Pos), headTurn)
		t.plan(deed{do: toils})
	}
}

// atWork reports whether a villager is close enough to its block to work.
func (t *thought) atWork(x *Villager) bool {
	return x.Mind.Site.Dim == t.w.room.Dim.Key && t.within(x.Mind.Site.Pos, workReach)
}

// villagerCommutes lets a villager walk to its block.
func villagerCommutes(rank int8) goal {
	away := func(t *thought) bool {
		x := t.villager()
		return x.day.now == Work && x.Mind.Site.Dim == t.w.room.Dim.Key && !t.atWork(x)
	}
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		if t.walking() || t.e.Age < x.search.next[siteClaim] || !away(t) || !t.mayLook() {
			return false
		}
		pace := jobPace
		if x.stock.strolled {
			pace = workPace
		}
		if !t.heads(x, siteClaim, pace) {
			x.search.next[siteClaim] = t.e.Age + claimEvery
			return false
		}
		return true
	}, stay: func(t *thought) bool { return t.walking() && away(t) }, end: halts}
}

// villagerStrolls lets a villager take a few steps away from its block now and then, or onto it.
func villagerStrolls(rank int8) goal {
	return onDuty(Work, goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x, m := t.villager(), &t.m.mind
		if t.e.Age < x.stock.strolls || !t.atWork(x) || m.dice.below(workStrollOdds) != 0 || !t.mayLook() {
			return false
		}
		to := middle(x.Mind.Site.Pos)
		if to.Y++; m.dice.below(strollClimb) != 0 {
			var found bool
			if to, found = t.place(strollSide, 1, nil); !found {
				return false
			}
		}
		if !t.strolls(to, workPace) {
			return false
		}
		x.stock.strolls, x.stock.strolled = t.e.Age+strollEvery, true
		return true
	}, stay: (*thought).walking, end: halts})
}

// villagerTends keeps a villager at its block. Without it, it would wander off as at any other time.
func villagerTends(rank int8) goal {
	at := func(t *thought) bool { return t.atWork(t.villager()) }
	return onDuty(Work, goal{rank: rank, uses: walks, begin: at, stay: at})
}

// there reports whether a customer can still trade. Spectators keep the window that they had open.
func (t *thought) there(id entity.ID) bool {
	e := t.w.room.ents.ByID(id)
	return alive(e) && !LivingOf(e).Dead()
}

func cheersUp(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { e.SetInt(s.known.unhappy, 0) }

// toils lets a villager work once at its block, if that is still there.
func toils(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r := m.Nature.(*Villager), s.roomOf(e)
	state, _ := r.Blocks.Get(x.Mind.Site.Pos)
	if x.Mind.Site.Dim != r.Dim.Key || !s.befits(x, siteClaim, s.book.Kind(state)) || s.jobless(x) {
		return
	}
	x.Mind.Worked = s.now(r.Level, e)
	_, name, _ := strings.Cut(string(s.data.Reg[professions].Key(x.Job)), ":")
	s.call(e, "work_"+name)
	if s.folkToils(e, x); s.still(r, e, m) {
		fillsUp(s, e, m, d)
	}
}

func learns(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x := m.Nature.(*Villager); x.customer == 0 {
		s.rises(e, x)
	}
}

// rises gives a villager one level more, however much experience it has.
func (s *Entities) rises(e *entity.Entity, x *Villager) {
	x.learns = false
	if x.Trader.Level >= mostLevels {
		return
	}
	x.Trader.Level++
	s.stock(e, x, x.Trader.Level)
	x.show(s, e)
	if alive(e) {
		s.AddEffect(e, Effect{ID: s.known.regeneration, Ticks: learnHeals, Flags: Visible | Icon}, byTrade, nil)
	}
}
