package tick

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// Survey is what the ticks of a while were made of.
type Survey struct {
	Ticks   int
	Took    time.Duration // on the clock
	Work    time.Duration // of all ticks together
	Longest time.Duration // of these ticks
	Between time.Duration // work that did not hold up a tick
	Parts   []Part        // together they are Work; the most expensive first
	Regions []RegionCost  // what the compute phase took there on all workers together; the most expensive first
}

// Part is one system, or plugins wherever they are called.
type Part struct {
	Name           string
	Spent, Longest time.Duration // in all ticks, and in the longest one
}

// PluginPart is the name of the part that stands for all plugins.
const PluginPart = "plugins"

type RegionCost struct {
	RegionKey
	Spent time.Duration
}

// survey adds up who takes how long. There is none while nobody asks, so that ticks pay one look for each system.
type survey struct {
	began, until time.Duration
	done         func(Survey)

	sum     Survey
	parts   []part
	now     int // index of the part under way, -1 between ticks
	at      time.Duration
	systems []time.Duration // of the compute phase of this tick, on all workers together
	regions map[RegionKey]time.Duration
}

type part struct {
	name                 string
	tick, spent, longest time.Duration
}

// Survey measures the ticks of a while and then calls done between two of them. It reports false while another survey runs.
// Tick goroutine only.
func (e *Engine) Survey(while time.Duration, done func(Survey)) bool {
	if e.survey != nil {
		return false
	}
	now := e.clock.Now()
	e.survey = &survey{began: now, until: now + while, done: done, now: -1, systems: make([]time.Duration, len(e.parallel)), regions: map[RegionKey]time.Duration{}}
	return true
}

// part finds a part by its name, which systems in several phases may share.
func (v *survey) part(name string) *part { return &v.parts[v.index(name)] }

func (v *survey) index(name string) int {
	for i := range v.parts {
		if v.parts[i].name == name {
			return i
		}
	}
	v.parts = append(v.parts, part{name: name})
	return len(v.parts) - 1
}

// turn ends the part under way and begins another one.
func (v *survey) turn(now time.Duration, name *string) {
	if v.now >= 0 {
		v.parts[v.now].tick += now - v.at
	}
	v.at = now
	if name == nil || name == &phaseNames[PhaseIdle] {
		v.now = -1
		return
	}
	v.now = v.index(*name)
}

// plugins takes a wait out of the part in which it came up.
func (v *survey) plugins(d time.Duration) {
	if v.now >= 0 {
		v.part(PluginPart).tick += d
		v.at += d
	}
}

func (v *survey) computed(j *job, cost time.Duration) {
	v.systems[j.sys] += cost
	v.regions[j.region.key] += cost
}

// share gives the time of the compute phase to the systems that ran in it.
func (v *survey) share(systems []*parallel) {
	var all time.Duration
	for _, d := range v.systems {
		all += d
	}
	phase := v.part(phaseNames[PhaseCompute]).tick
	if all == 0 {
		return
	}
	left := phase
	for i, d := range v.systems {
		took := time.Duration(float64(phase) * float64(d) / float64(all))
		v.part(systems[i].name).tick += took
		left -= took
		v.systems[i] = 0
	}
	v.part(phaseNames[PhaseCompute]).tick = left
}

func (v *survey) tick(now, work time.Duration, systems []*parallel) {
	v.turn(now, nil)
	v.share(systems)
	longest := work > v.sum.Longest
	if longest {
		v.sum.Longest = work
	}
	for i := range v.parts {
		p := &v.parts[i]
		if longest {
			p.longest = p.tick
		}
		p.spent += p.tick
		p.tick = 0
	}
	v.sum.Ticks++
	v.sum.Work += work
}

func (v *survey) finish(now time.Duration) {
	s := &v.sum
	s.Took = now - v.began
	for _, p := range v.parts {
		s.Parts = append(s.Parts, Part{p.name, p.spent, p.longest})
	}
	slices.SortFunc(s.Parts, func(a, b Part) int { return cmp.Or(cmp.Compare(b.Spent, a.Spent), cmp.Compare(a.Name, b.Name)) })
	for _, k := range slices.SortedFunc(maps.Keys(v.regions), func(a, b RegionKey) int {
		return cmp.Or(cmp.Compare(v.regions[b], v.regions[a]), cmp.Compare(a.Dim, b.Dim), cmp.Compare(a.X, b.X), cmp.Compare(a.Z, b.Z))
	}) {
		s.Regions = append(s.Regions, RegionCost{k, v.regions[k]})
	}
	v.done(*s)
}
