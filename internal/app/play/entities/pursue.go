package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// pursuit is what a being remembers from tick to tick about whom it goes after, fights or climbs to.
type pursuit struct {
	seen  uint64 // the last tick in which it wanted to get closer
	wait  int32  // looks until it asks for another way
	tried bool   // it has just looked for one, and wait does not count yet whether that got there
}

const mostFailed = 4 // ways in a row that make a being less eager

// chase brings a being closer to somebody who may move. Goals call it in each tick in which they want that.
func (t *thought) chase(o *entity.Entity, pace float64, reach int32) {
	m := &t.m.mind
	if t.w.s.clock < m.muses || !t.looksAnew(o) || !t.mayLook() {
		return
	}
	t.after = o.ID
	found := t.walk(o.Body.Pos, pace, reach)
	if t.after = 0; found {
		m.failed = 0
	} else {
		m.failed++
	}
}

// looksAnew reports whether a being that goes after somebody looks for a way now. It does not all the time, and less and less where there is none.
func (t *thought) looksAnew(o *entity.Entity) bool {
	m := &t.m.mind
	x := &m.pursuit
	switch t.m.Nature.(type) {
	case *Frog, *Villager: // some of their goals look in every tick
	default:
		if t.odd() {
			return false
		}
	}
	if x.seen+2 < t.w.s.clock {
		*x = pursuit{} // it has only begun
	}
	if x.seen = t.w.s.clock; x.tried {
		x.tried, x.wait = false, x.wait+7*min(m.failed, mostFailed)
	}
	if x.wait--; x.wait > 0 || t.walking() && between(o.Body.Pos, m.goal) < 1 && (m.low || m.dice.below(10) != 0) || !t.mayLook() {
		return false
	}
	x.tried, x.wait = true, 2+m.dice.below(4)
	if far := between(o.Body.Pos, t.b.Pos); far > 32*32 {
		x.wait += 5
	} else if far > 16*16 {
		x.wait += 2
	}
	return true
}

// --- fights -------------------------------------------------------------------------------------------------------------

// fighting is how a kind of beings hits others.
type fighting struct {
	pace  float64 // set by fightsWith
	pause int32   // ticks between two hits
	hit   func(*Entities, *entity.Entity, *Mob, *deed)
	arms  bool // others see its arms go up and down
}

// fights makes a being run to its target and hit it.
func fights(rank int8, pace float64, when func(*thought) bool) goal {
	return fightsWith(rank, pace, when, fighting{pause: strikePause, hit: strikes})
}

// swipes is fights for zombies of all kinds.
func swipes(rank int8, when func(*thought) bool, pause int32) goal {
	return fightsWith(rank, 1, when, fighting{pause: pause, hit: strikes, arms: true})
}

func fightsWith(rank int8, pace float64, when func(*thought) bool, f fighting) goal {
	f.pace, when = pace, nearHolder(when)
	whom := func(t *thought) *entity.Entity {
		if o := t.prey(); o != nil && (when == nil || when(t)) {
			return o
		}
		return nil
	}
	return goal{name: "melee_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !f.begins(t, whom(t)) {
			return false
		}
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: func(t *thought) bool { return f.goesOn(t, whom(t)) }, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if m.rest = max(m.rest-1, 0); o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if t.m.kind.halts && t.reaches(o) {
			t.halt()
		} else {
			t.chase(o, pace, 0)
		}
		if f.strikes(t, o) {
			m.rest = f.pause
			t.plan(deed{do: f.hit, other: o.ID})
		}
		if !f.arms {
			return
		}
		if up := f.raises(t, o); up != t.e.Flag(t.w.s.known.mobFlags, mobAngry) {
			t.plan(deed{do: threatens, n: float32(switched(up))})
		}
	}, end: standsDown}
}

// begins reports whether a being starts to fight now. o is whom it may fight, or nil.
func (f *fighting) begins(t *thought, o *entity.Entity) bool {
	if o == nil {
		return false
	}
	t.m.mind.pursuit = pursuit{seen: t.w.s.clock}
	return true
}

// goesOn reports whether a being that fights still does.
func (f *fighting) goesOn(_ *thought, o *entity.Entity) bool { return o != nil }

// strikes reports whether a being that fights hits its target now.
func (f *fighting) strikes(t *thought, o *entity.Entity) bool {
	return t.m.mind.rest == 0 && t.reaches(o) && t.sees(o)
}

// raises reports whether the arms of a being that fights are up now.
func (f *fighting) raises(*thought, *entity.Entity) bool { return true }

// --- walls --------------------------------------------------------------------------------------------------------------

// climbsOn reports whether a being that can climb goes straight to a place in this tick, whatever its way says.
func (t *thought) climbsOn() (to geom.Vec3, on bool) {
	// Behind the end of its way it goes straight on, up the walls.
	o := t.prey()
	if o == nil || t.walking() {
		return geom.Vec3{}, false
	}
	t.m.mind.pace = 1
	return o.Body.Pos, true
}
