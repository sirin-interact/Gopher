package entities

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
	dutyEvery = 20  // ticks between two looks at the time
	wayThere  = 600 // ticks that a villager without players around has to get to where its duty calls it, before it rests

	roamPace  = 0.5
	roamOdds  = 37 // a villager without anything to do begins to stroll in one of so many thoughts
	nightOdds = 22 // the same at night, when it has no bed
	roamSide  = 10 // blocks
	roamSwims = 15 // blocks in water
	roamRise  = 7

	leastGain = 2 // blocks that a way has to lead closer to a place that it does not reach

	atBlock = 2.0 // blocks from its block at which a villager has arrived there

	timetable = "data/minecraft/timeline/villager_schedule.json"
)

// routine is what a villager does now.
type routine struct {
	now  Duty
	busy int32 // its age until which it does not rest, because it is on its way
}

type shift struct {
	from int64 // time of the day
	duty Duty
}

// The last shift of a day ends when the first one begins.
var (
	workdays = [...]shift{{10, Idle}, {2000, Work}, {9000, Meet}, {11000, Idle}, {12000, Rest}}
	playdays = [...]shift{{10, Idle}, {3000, Play}, {6000, Idle}, {10000, Play}, {12000, Rest}}
)

// customs is what the files of the game say about all villagers.
type customs struct {
	length                 int64 // of a day
	adults, kids           []shift
	adultTrack, childTrack bool    // the schedule may omit one age group
	bed                    key.Key // tag of the beds that they sleep in
}

func daily() villagerPart {
	return villagerPart{
		goals: []goal{roams(6)}, learn: learnHours, renews: func(x, was *Villager) { x.day = was.day },
		turns: func(t *thought, x *Villager, from, to Duty) {
			if from == Rest || to == Rest || to == Meet || to == Work {
				x.day.busy = t.e.Age + wayThere
			}
		},
	}
}

// learnHours reads the days of villagers. What the files leave out stays as it is in the game.
func learnHours(s *Entities) {
	c := &s.customs
	c.adultTrack, c.childTrack = false, false
	c.length, c.adults, c.kids = dayLength, workdays[:], playdays[:]
	if s.data.Files == nil {
		return
	}
	var file struct {
		Period int64 `json:"period_ticks"`
		Tracks map[string]struct {
			Keyframes []struct {
				Ticks int64
				Value string
			}
		}
	}
	if b, ok := s.data.File(timetable); !ok || json.Unmarshal(b, &file) != nil {
		return
	}
	if file.Period > 0 {
		c.length = file.Period
	}
	duties := map[string]Duty{"idle": Idle, "work": Work, "meet": Meet, "rest": Rest, "play": Play}
	for name, to := range map[string]*[]shift{"villager_activity": &c.adults, "baby_villager_activity": &c.kids} {
		var list []shift
		for _, k := range file.Tracks["minecraft:gameplay/"+name].Keyframes {
			list = append(list, shift{k.Ticks, duties[strings.TrimPrefix(k.Value, "minecraft:")]})
		}
		if len(list) > 0 {
			slices.SortStableFunc(list, func(a, b shift) int { return cmp.Compare(a.from, b.from) })
			*to = list
			if to == &c.adults {
				c.adultTrack = true
			} else {
				c.childTrack = true
			}
		}
	}
}

// arriving reports whether a villager is on its way to where its duty calls it.
func (t *thought) arriving() bool {
	x, ok := t.m.Nature.(*Villager)
	if !ok || !t.w.room.set.Tireless || t.e.Vehicle != 0 {
		return false
	}
	if x.slumber.asleep {
		return !t.needs(homeClaim) // it has to get up
	}
	if t.e.Age >= x.day.busy {
		return false
	}
	switch to := x.Mind; x.day.now {
	case Rest:
		return to.Home.Dim == t.w.room.Dim.Key
	case Meet:
		near := int32(bellNear)
		if t.e.Age > x.day.busy-wayThere/2 {
			near += bellCrowd
		}
		return to.Bell.Dim == t.w.room.Dim.Key && steps(blockAt(t.b.Pos), to.Bell.Pos) > near
	case Work:
		return to.Site.Dim == t.w.room.Dim.Key && between(middle(to.Site.Pos), t.b.Pos) > atBlock*atBlock
	}
	return false
}

// roams lets a villager stroll about when it has nothing better to do. No player has to be near. At night one without a bed takes mostly
// short steps under a roof.
func roams(rank int8) goal {
	return goal{name: "water_avoiding_random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		x, dice := t.villager(), &t.m.mind.dice
		homeless := t.homeless(x)
		odds, side, rise := int32(roamOdds), int32(roamSide), int32(roamRise)
		if homeless {
			odds = nightOdds
		}
		if t.e.Age < dutyEvery || len(t.e.Riders) > 0 || t.meetsNow(x) || dice.below(odds) != 0 || t.homestead().reach >= 0 || !t.mayLook() {
			return false
		}
		if t.m.fluids.Water > 0 {
			side = roamSwims
		} else if homeless && !t.underSky() && dice.below(leaveOdds) != 0 {
			side, rise = 1, 1
		}
		to, ok := t.place(side, rise, nil)
		return ok && t.strolls(to, roamPace)
	}, stay: walking, end: halts}
}

// strolls is leave for a walk to exactly this place.
func (t *thought) strolls(to geom.Vec3, pace float64) bool {
	t.walk(to, pace, 0)
	return t.looked && t.walking()
}

// nears lets a being walk to within a few blocks of a place, or at least closer to it. Then it has to look again.
func (t *thought) nears(at geom.BlockPos, pace float64, reach int32) bool {
	found := t.walk(middle(at), pace, reach)
	if !t.looked { // in the air
		return false
	}
	if way := t.m.mind.way; t.walking() && (found || steps(way[len(way)-1], at)+leastGain <= steps(blockAt(t.b.Pos), at)) {
		return true
	}
	t.halt()
	return false
}

// steps returns how many blocks are between two along the axes.
func steps(a, b geom.BlockPos) int32 {
	x, y, z := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return max(x, -x) + max(y, -y) + max(z, -z)
}

// duty returns what the time of the day says, Idle in a world without one.
func (s *Entities) duty(l *tick.Level, baby bool) Duty {
	if s.env.Sky == nil {
		return Idle
	}
	shifts := s.customs.adults
	if baby {
		shifts = s.customs.kids
	}
	now, what := s.DayTime(l, Days)%s.customs.length, shifts[len(shifts)-1].duty
	for _, x := range shifts {
		if now >= x.from {
			what = x.duty
		}
	}
	return what
}

// scheduledDuty includes the activity of the current biome and dimension.
func (t *thought) scheduledDuty() Duty {
	w, who, a, tracked := t.w, 0, t.w.s.says.villagers, t.w.s.customs.adultTrack
	if t.m.Baby() {
		who, a, tracked = 1, w.s.says.children, w.s.customs.childTrack
	}
	if w.every || tracked && !a.Everywhere() {
		return t.asksDuty(tracked)
	}
	if !w.said.knows[who] {
		w.said.duties[who], w.said.knows[who] = t.asksDuty(tracked), true
	}
	return w.said.duties[who]
}

func (t *thought) asksDuty(tracked bool) Duty {
	if !tracked {
		return t.w.s.duty(t.w.room.Level, t.m.Baby())
	}
	switch t.w.s.busy(t.w.room, t.e) {
	case "work":
		return Work
	case "meet":
		return Meet
	case "rest":
		return Rest
	case "play":
		return Play
	}
	return Idle
}

// dutyOf is duty for a villager, who idles without a block to work at or a bell to meet at.
func (t *thought) dutyOf(x *Villager) Duty {
	what := t.scheduledDuty()
	if what == Work && x.Mind.Site.Dim == "" || what == Meet && x.Mind.Bell.Dim == "" {
		return Idle
	}
	return what
}

// needs reports whether it is the time of the day at which villagers go to what they have claimed.
func (t *thought) needs(c claim) bool {
	switch now := t.scheduledDuty(); c {
	case homeClaim:
		return now == Rest
	case bellClaim:
		return now == Meet
	default:
		return now == Work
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
