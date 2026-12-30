package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Duty is what villagers have to do at a time of the day.
type Duty uint8

const (
	Idle Duty = iota
	Work
	Meet
	Rest
	Play
)

// Days is the clock that villagers live by in every dimension.
const Days key.Key = "minecraft:overworld"

const (
	dayLength = 24000
	dutyEvery = 20 // ticks between two looks at the time
)

// routine is what a villager does now.
type routine struct{ now Duty }

type shift struct {
	from int64 // time of the day
	duty Duty
}

// The last shift of a day ends when the first one begins.
var (
	workdays = [...]shift{{10, Idle}, {2000, Work}, {9000, Meet}, {11000, Idle}, {12000, Rest}}
	playdays = [...]shift{{10, Idle}, {3000, Play}, {6000, Idle}, {10000, Play}, {11000, Idle}, {12000, Rest}}
)

func daily() villagerPart {
	return villagerPart{renews: func(x, was *Villager) { x.day = was.day }}
}

// duty returns what the time of the day says, Idle in a world without one.
func (s *Entities) duty(l *tick.Level, baby bool) Duty {
	if s.env.Sky == nil {
		return Idle
	}
	shifts := workdays[:]
	if baby {
		shifts = playdays[:]
	}
	now, what := s.DayTime(l, Days)%dayLength, shifts[len(shifts)-1].duty
	for _, x := range shifts {
		if now >= x.from {
			what = x.duty
		}
	}
	return what
}

// dutyOf is duty for a villager, who idles without a block to work at or a bell to meet at.
func (t *thought) dutyOf(x *Villager) Duty {
	what := t.w.s.duty(t.w.room.Level, t.m.Baby())
	if what == Work && x.Mind.Site.Dim == "" || what == Meet && x.Mind.Bell.Dim == "" {
		return Idle
	}
	return what
}

// needs reports whether it is the time of the day at which villagers go to what they have claimed.
func (t *thought) needs(c claim) bool {
	switch now := t.w.s.duty(t.w.room.Level, t.m.Baby()); c {
	case homeClaim:
		return now == Rest
	case bellClaim:
		return now == Meet
	default:
		return now == Work || now == Idle
	}
}

// onDuty limits a goal to a duty.
func onDuty(d Duty, g goal) goal {
	on := func(t *thought) bool { return t.villager().day.now == d }
	stay := g.stay
	g.stay = func(t *thought) bool { return on(t) && stay(t) }
	return onlyWhen(on, g)
}

// resting reports whether it is the time of the day in which villagers do nothing.
func (s *Entities) resting(l *tick.Level) bool { return s.duty(l, false) == Rest }

// DayTime returns the time of a clock, which has the name of the level that shows it. Levels of the same type have one of their own.
func (s *Entities) DayTime(l *tick.Level, clock key.Key) int64 {
	if s.env.Sky == nil {
		return 0
	}
	if r := s.byName[clock]; r != nil && r.Dim.Type != l.Dim.Type {
		l = r.Level
	}
	return s.env.Sky.DayTime(l)
}
