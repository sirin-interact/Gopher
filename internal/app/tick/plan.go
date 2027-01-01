package tick

import (
	"cmp"
	"math/bits"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	regionSide   = 1 << RegionShift
	regionChunks = regionSide * regionSide
	blockShift   = 4 + RegionShift

	minSplit    = 50 * time.Microsecond // cheaper regions are not worth splitting; also the first guess for a new one
	forgetEvery = 200                   // ticks between cleanups
	keepIntents = 4096
)

// region remembers what one region cost, and holds its jobs of the current tick that have intents for the apply phase.
type region struct {
	key        RegionKey
	loads      []load // by parallel system
	tick       uint64
	head, tail int32
	local      int32 // intents
}

// load is what one system spent on one region the last time.
type load struct {
	tick uint64
	cost time.Duration
}

// job is one system on one region in one tick.
type job struct {
	region     *region
	sys        int32
	first, end int32 // its tasks
	next       int32 // next job of the same region in commit order
	local      int32
	open       int32 // intents left for the commit phase
}

// task is one call of Compute or ComputePart.
type task struct {
	job      int32
	lo, hi   int32 // chunks of the region
	part     int32 // of the only chunk, counted from 1, or 0 for all of what the chunks have
	worker   int32
	from, to int32 // intents in the buffer of the worker
	local    int32
	cost     time.Duration // estimate before the call, measured after it
}

type worker struct {
	intents []Intent
	peak    int
	chunks  [regionChunks]geom.ChunkPos
	_       [64]byte
}

// plan runs phases 4 to 6. Task costs decide who works on what and when, never the order in which intents take effect.
type plan struct {
	e       *Engine
	workers []worker
	regions map[RegionKey]*region
	jobs    []job
	tasks   []task
	order   []int32     // items for the pool, most expensive first
	active  []int32     // jobs with intents, in commit order
	busy    []*region   // with intents for the apply phase
	cursor  int         // into active
	direct  [kinds]bool // kinds whose local intents the workers may try to apply

	computed, applied        shared
	computeTask, applyRegion func(worker, item int)
	compareJobs              func(a, b int32) int
	wants                    func(event.Kind) bool
}

func (p *plan) init(e *Engine) {
	p.e = e
	p.workers = make([]worker, e.pool.Workers())
	p.regions = map[RegionKey]*region{}
	p.computeTask, p.applyRegion, p.compareJobs, p.wants = p.runTask, p.runRegion, p.commitOrder, e.plugins.Wants
}

func (p *plan) level(dim int16) *Level {
	if levels := p.e.tick.Levels; dim >= 0 && int(dim) < len(levels) {
		return levels[dim]
	}
	return nil
}

func (p *plan) region(k RegionKey) *region {
	r := p.regions[k]
	if r == nil {
		r = &region{key: k}
		p.regions[k] = r
	}
	if len(r.loads) < len(p.e.parallel) {
		r.loads = append(r.loads, make([]load, len(p.e.parallel)-len(r.loads))...)
	}
	return r
}

func (p *plan) compute(t *Tick) {
	p.e.expect(&p.computed)
	for i := range p.workers {
		w := &p.workers[i]
		w.peak = max(w.peak, len(w.intents))
		w.intents = w.intents[:0]
	}
	if t.Number%forgetEvery == 0 {
		p.forget(t.Number)
	}
	for k := range p.direct {
		r := &p.e.rules[k]
		p.direct[k] = r.Apply != nil && !slices.ContainsFunc(r.Events, p.wants)
	}
	total := p.collect(t)
	p.split(total)
	p.orderByCost(len(p.tasks), func(i int) time.Duration { return p.tasks[i].cost })
	p.e.fan(len(p.tasks), max(total, 1), &p.computed, p.computeTask)
	p.gather(t)
}

func (p *plan) collect(t *Tick) (total time.Duration) {
	p.jobs = p.jobs[:0]
	for i, s := range p.e.parallel {
		s.keys = s.sys.Regions(t, s.keys[:0])
		for _, k := range s.keys {
			if p.level(k.Dim) == nil {
				continue
			}
			r := p.region(k)
			if l := &r.loads[i]; l.tick != t.Number {
				if l.tick == 0 {
					l.cost = minSplit
				}
				l.tick = t.Number
				total += l.cost
				p.jobs = append(p.jobs, job{region: r, sys: int32(i)})
			}
		}
	}
	return total
}

// split cuts expensive regions into chunks so that none of them holds up the phase, and the chunks of a system that shares
// them into their parts.
func (p *plan) split(total time.Duration) {
	p.tasks = p.tasks[:0]
	limit := max(total/time.Duration(2*len(p.workers)), minSplit)
	for i := range p.jobs {
		j := &p.jobs[i]
		cost := j.region.loads[j.sys].cost
		j.first = int32(len(p.tasks))
		switch s := p.e.parallel[j.sys]; {
		case len(p.workers) == 1 || cost <= limit:
			p.tasks = append(p.tasks, task{job: int32(i), hi: regionChunks, cost: cost})
		case s.parts != nil:
			p.divide(int32(i), s.parts, cost, limit)
		default:
			for lo := int32(0); lo < regionChunks; lo++ {
				p.tasks = append(p.tasks, task{job: int32(i), lo: lo, hi: lo + 1, cost: cost / regionChunks})
			}
		}
		j.end = int32(len(p.tasks))
	}
}

// divide makes the tasks of an expensive region whose system knows the parts of its chunks. Each part is taken to cost the
// same, and a chunk stays whole unless it is expensive by itself.
func (p *plan) divide(job int32, s Divisible, cost, limit time.Duration) {
	key := p.jobs[job].region.key
	var parts [regionChunks]int32
	all := int32(0)
	for n := range parts {
		parts[n] = int32(max(s.Parts(&p.e.tick, key, chunkIn(key, int32(n))), 0))
		all += parts[n]
	}
	for n, own := range parts {
		lo := int32(n)
		switch whole := cost * time.Duration(own) / time.Duration(max(all, 1)); {
		case own == 0:
		case own == 1 || whole <= limit:
			p.tasks = append(p.tasks, task{job: job, lo: lo, hi: lo + 1, cost: whole})
		default:
			for part := int32(1); part <= own; part++ {
				p.tasks = append(p.tasks, task{job: job, lo: lo, hi: lo + 1, part: part, cost: whole / time.Duration(own)})
			}
		}
	}
}

// chunkIn returns chunk n of a region.
func chunkIn(key RegionKey, n int32) geom.ChunkPos {
	return geom.ChunkPos{X: key.X<<RegionShift + n&(regionSide-1), Z: key.Z<<RegionShift + n>>RegionShift}
}

func (p *plan) runTask(w, item int) {
	tk := &p.tasks[p.order[item]]
	j := &p.jobs[tk.job]
	s := p.e.parallel[j.sys]
	me := &p.workers[w]
	key := j.region.key
	chunks := me.chunks[:0]
	for n := tk.lo; n < tk.hi; n++ {
		chunks = append(chunks, chunkIn(key, n))
	}
	from := len(me.intents)
	start := p.e.clock.Now()
	if tk.part > 0 {
		me.intents = s.parts.ComputePart(&p.e.tick, w, key, chunks[0], int(tk.part-1), me.intents)
	} else {
		me.intents = s.sys.Compute(&p.e.tick, w, key, chunks, me.intents)
	}
	tk.cost = p.e.clock.Now() - start
	if len(me.intents) < from {
		panic("tick: " + s.name + " did not return the intents it was given")
	}
	tk.worker, tk.from, tk.to = int32(w), int32(from), int32(len(me.intents))
	for i := from; i < len(me.intents); i++ {
		in := &me.intents[i]
		if in.Local = in.Local && p.mayApply(key, in); in.Local {
			tk.local++
		}
	}
}

func (p *plan) mayApply(key RegionKey, in *Intent) bool {
	if int(in.Kind) >= len(p.direct) || !p.direct[in.Kind] {
		return false
	}
	return in.Kind != SetBlock || in.Pos.X>>blockShift == key.X && in.Pos.Z>>blockShift == key.Z
}

// gather remembers the costs and puts the jobs with intents into commit order.
func (p *plan) gather(t *Tick) {
	p.active, p.busy, p.cursor = p.active[:0], p.busy[:0], 0
	for i := range p.jobs {
		j := &p.jobs[i]
		l := &j.region.loads[j.sys]
		l.cost = 0
		total := int32(0)
		for _, tk := range p.tasks[j.first:j.end] {
			l.cost += tk.cost
			j.local += tk.local
			total += tk.to - tk.from
		}
		j.open = total - j.local
		if v := p.e.survey; v != nil {
			v.computed(j, l.cost)
		}
		if total > 0 {
			p.active = append(p.active, int32(i))
		}
	}
	slices.SortFunc(p.active, p.compareJobs)
	for _, i := range p.active {
		j := &p.jobs[i]
		if j.local == 0 {
			continue
		}
		r := j.region
		j.next = -1
		if r.tick != t.Number {
			r.tick, r.head, r.local = t.Number, i, 0
			p.busy = append(p.busy, r)
		} else {
			p.jobs[r.tail].next = i
		}
		r.tail = i
		r.local += j.local
	}
}

func (p *plan) commitOrder(a, b int32) int {
	x, y := &p.jobs[a], &p.jobs[b]
	k, l := &x.region.key, &y.region.key
	return cmp.Or(
		cmp.Compare(p.e.parallel[x.sys].stage, p.e.parallel[y.sys].stage),
		cmp.Compare(k.Dim, l.Dim),
		cmp.Compare(k.Z, l.Z),
		cmp.Compare(k.X, l.X),
		cmp.Compare(x.sys, y.sys),
	)
}

func (p *plan) intents(tk *task) []Intent { return p.workers[tk.worker].intents[tk.from:tk.to] }

func (p *plan) apply() {
	const perIntent = 20 * time.Nanosecond
	cost := func(i int) time.Duration { return time.Duration(p.busy[i].local) * perIntent }
	total := time.Duration(0)
	for i := range p.busy {
		total += cost(i)
	}
	p.orderByCost(len(p.busy), cost)
	p.e.fan(len(p.busy), max(total, 1), &p.applied, p.applyRegion)
}

func (p *plan) runRegion(_, item int) {
	r := p.busy[p.order[item]]
	t, l := &p.e.tick, p.level(r.key.Dim)
	for i := r.head; i >= 0; i = p.jobs[i].next {
		j := &p.jobs[i]
		for n := j.first; n < j.end; n++ {
			tk := &p.tasks[n]
			if tk.local == 0 {
				continue
			}
			list := p.intents(tk)
			for i := range list {
				in := &list[i]
				if in.Local && !l.outdated(in) && !p.e.rules[in.Kind].Apply(t, l, in) {
					in.Local = false
					tk.local--
					j.open++
				}
			}
		}
	}
}

// commit runs the intents of one stage that phase 5 left open.
func (p *plan) commit(t *Tick, stage Stage) {
	for ; p.cursor < len(p.active); p.cursor++ {
		j := &p.jobs[p.active[p.cursor]]
		s := p.e.parallel[j.sys]
		if s.stage != stage {
			return
		}
		if j.open == 0 {
			continue
		}
		p.e.enter(&s.name)
		l := p.level(j.region.key.Dim)
		for n := j.first; n < j.end; n++ {
			tk := &p.tasks[n]
			if tk.local == tk.to-tk.from { // another part of the region needed commit
				continue
			}
			list := p.intents(tk)
			for i := range list {
				if in := &list[i]; !in.Local {
					p.e.commitOne(t, l, in)
					if p.e.detour != nil {
						return
					}
				}
			}
		}
	}
}

// forget drops regions without recent work and buffers that one busy tick has blown up.
func (p *plan) forget(now uint64) {
	for k, r := range p.regions {
		if !slices.ContainsFunc(r.loads, func(l load) bool { return l.tick+forgetEvery > now }) {
			delete(p.regions, k)
		}
	}
	for i := range p.workers {
		w := &p.workers[i]
		if cap(w.intents) > keepIntents && w.peak < cap(w.intents)/4 {
			w.intents = make([]Intent, 0, 2*w.peak)
		}
		w.peak = 0
	}
}

// orderByCost lists the items 0 to n-1 by falling cost, exact to a quarter of a power of two, in linear time.
func (p *plan) orderByCost(n int, cost func(int) time.Duration) {
	var next [256]int32
	for i := range n {
		next[rank(cost(i))]++
	}
	at := int32(0)
	for r, count := range next {
		next[r] = at
		at += count
	}
	p.order = slices.Grow(p.order[:0], n)[:n]
	for i := range n {
		r := rank(cost(i))
		p.order[next[r]] = int32(i)
		next[r]++
	}
}

// rank is lower for a higher cost: its power of two, then the two bits that follow.
func rank(d time.Duration) uint8 {
	v := uint64(max(d, 0)) | 4
	n := bits.Len64(v)
	return 255 - uint8(n<<2|int(v>>(n-3)&3))
}
