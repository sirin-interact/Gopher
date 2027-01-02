package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// pursuit is what a being remembers from tick to tick about whom it goes after, fights or climbs to.
type pursuit struct {
	begun uint64 // when its fight began
	seen  uint64 // the last tick in which it wanted to get closer
	wait  int32  // looks until it asks for another way
	tried bool   // it has just looked for one, and wait does not count yet whether that got there

	looked uint64 // when it looked last whether it can fight

	climbs, over bool // to the block at up, once its way is over
	up           geom.BlockPos
}

const mostFailed = 4 // ways in a row that make a being less eager

// chase brings a being closer to somebody who may move. Goals call it in each tick in which they want that. One in the air waits until it stands.
func (t *thought) chase(o *entity.Entity, pace float64, reach int32) {
	if (t.glides(o.Body.Pos) || !t.aloft()) && t.looksFor(o) {
		t.headsFor(o, pace, reach)
	}
}

// closesIn is chase for a fight. A way that is found again is not a new one: a being that has gone to its end stays there.
func (t *thought) closesIn(o *entity.Entity, pace float64) {
	if !t.looksFor(o) {
		return
	}
	m, w := &t.m.mind, t.w
	from, at := m.from, m.at
	w.gone = append(w.gone[:0], m.way...)
	t.headsFor(o, pace, 0)
	if m.pursuit.climbs, m.pursuit.up = true, blockAt(o.Body.Pos); from == m.from && slices.Equal(w.gone, m.way) {
		m.at = at
	}
}

func (t *thought) looksFor(o *entity.Entity) bool {
	return t.w.s.clock >= t.m.mind.muses && t.looksAnew(o) && t.mayLook()
}

// headsFor looks for a way to somebody and starts to follow it.
func (t *thought) headsFor(o *entity.Entity, pace float64, reach int32) {
	t.after = o.ID
	found := t.walk(o.Body.Pos, pace, reach)
	if t.after = 0; found {
		t.m.mind.failed = 0
	} else {
		t.m.mind.failed++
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
		x.wait, x.tried = 0, false // it has only begun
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
	stays bool // it fights on at the end of its way
	ready bool // it begins as soon as it has somebody
	afar  bool // it fights on outside of its home, too
}

// fights makes a being run to its target and hit it. At the end of its way it stops, and looks later whether it can begin anew.
func fights(rank int8, pace float64, when func(*thought) bool) goal {
	return fightsWith(rank, pace, when, fighting{pause: strikePause, hit: strikes})
}

// fightsOn is fights for those that do not stop at the end of their way.
func fightsOn(rank int8, pace float64, when func(*thought) bool) goal {
	return fightsWith(rank, pace, when, fighting{pause: strikePause, hit: strikes, stays: true})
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
		if !f.begins(t, whom) {
			return false
		}
		if t.m.mind.pursuit.begun = t.w.s.clock; !f.arms {
			t.plan(deed{do: threatens, n: 1})
		}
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
			t.closesIn(o, pace)
		}
		if f.strikes(t, o) {
			m.rest = f.pause
			t.plan(t.swoops(deed{do: f.hit, other: o.ID}))
		}
		if !f.arms {
			return
		}
		if up := f.raises(t); up != t.e.Flag(t.w.s.known.mobFlags, mobAngry) {
			t.plan(deed{do: threatens, n: float32(switched(up))})
		}
	}, end: standsDown}
}

const (
	fightLooks = 20 // ticks between two looks whether a being can fight, also while there is nobody to
	armsRise   = 4  // ticks after the beginning
)

// begins reports whether a being starts to fight now. That needs a way, even one that does not get there.
func (f *fighting) begins(t *thought, whom func(*thought) *entity.Entity) bool {
	m, now := &t.m.mind, t.w.s.clock
	x := &m.pursuit
	if f.ready {
		if whom(t) == nil {
			return false
		}
		x.wait, x.tried, x.seen = 0, false, now
		return true
	}
	if x.looked != 0 && now-x.looked < fightLooks {
		return false
	}
	o := whom(t)
	if o != nil && !t.mayLook() {
		return false
	}
	if x.looked = now; o == nil {
		return false
	}
	if t.headsFor(o, f.pace, 0); !t.looked && !t.reaches(o) {
		return false
	}
	m.rest = 0
	*x = pursuit{seen: now, looked: now, climbs: true, up: blockAt(o.Body.Pos)}
	return true
}

// goesOn reports whether a being that fights still does. Most that do not stop at the end of their way do so at once after somebody outside of their home.
func (f *fighting) goesOn(t *thought, o *entity.Entity) bool {
	if o == nil || f.stays && !f.afar && t.homestead().shuts(blockAt(o.Body.Pos), false) {
		return false
	}
	return f.stays || f.ready || t.walking()
}

// strikes reports whether a being that fights hits its target now.
func (f *fighting) strikes(t *thought, o *entity.Entity) bool {
	return t.m.mind.rest == 0 && t.reaches(o) && t.sees(o)
}

// raises reports whether the arms of a being that fights are up now: some ticks after the beginning, and in the second half of each pause.
func (f *fighting) raises(t *thought) bool {
	return t.w.s.clock-t.m.mind.pursuit.begun >= armsRise && t.m.mind.rest < f.pause/2
}

// --- walls --------------------------------------------------------------------------------------------------------------

// climbsOn reports whether a being that can climb goes straight to a place in this tick: once its way is over, to the corner of the block that
// it looked for a way to, such as the one its target was in. If it is close to the middle of that block by then, it stays where it is.
func (t *thought) climbsOn() (to geom.Vec3, on bool) {
	m := &t.m.mind
	x := &m.pursuit
	was := x.over
	if x.over = !t.walking(); !x.over || !was || !x.climbs {
		return geom.Vec3{}, false
	}
	p, near := x.up, float64(t.b.Size.Width)
	if x.climbs = between(geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 0.5, Z: float64(p.Z) + 0.5}, t.b.Pos) >= near*near; !x.climbs {
		return geom.Vec3{}, false
	}
	if t.prey() != nil {
		m.pace = 1
	}
	return geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}, true
}
