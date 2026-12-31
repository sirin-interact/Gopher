package world

import (
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// loadedFirst puts the ticks of a chunk that was just loaded before the ones scheduled since.
const loadedFirst = 1 << 30

// indexFrom is the queue length of a chunk from which a set replaces the search for duplicates.
const indexFrom = 24

type tickKey struct {
	pos    geom.BlockPos
	target registry.ID
}

// TickQueue runs scheduled block or fluid ticks in the order vanilla runs them. Only the tick goroutine may use it.
type TickQueue struct {
	world *World
	kind  uint8
	order *uint32 // shared by the two queues of a world

	due     []dueColumn
	heads   []*tickRun
	runs    []tickRun
	batch   []ScheduledTick
	next    int
	pending pending
}

// pending finds the ticks of a batch by what they are for. Entries of earlier batches stay and do not count.
type pending struct {
	slots []pendingTick
	batch uint32 // counts the batches that somebody has asked about
	known bool   // the present one is in it
}

type pendingTick struct {
	tickKey
	batch uint32
	index int32 // in the batch
}

func (p *pending) slot(k tickKey) *pendingTick {
	mask := len(p.slots) - 1
	i := int((uint64(uint32(k.pos.X))|uint64(uint32(k.pos.Z))<<32^uint64(uint32(k.pos.Y))<<20^uint64(uint32(k.target))<<44)*hashFactor>>32) & mask
	for p.slots[i].batch == p.batch && p.slots[i].tickKey != k {
		i = (i + 1) & mask
	}
	return &p.slots[i]
}

// learn takes in what is left of a batch from its tick number next on.
func (p *pending) learn(batch []ScheduledTick, next int) {
	if size := 2 * len(batch); size > len(p.slots) {
		p.slots, p.batch = make([]pendingTick, 1<<bits.Len(uint(size))), 0
	}
	if p.batch++; p.batch == 0 { // after a very long time
		clear(p.slots)
		p.batch = 1
	}
	for i := next; i < len(batch); i++ {
		k := tickKey{batch[i].Pos, batch[i].Target}
		if x := p.slot(k); x.batch != p.batch {
			*x = pendingTick{k, p.batch, int32(i)}
		}
	}
	p.known = true
}

type dueColumn struct {
	at  int64
	col *Column
}

type tickRun struct {
	col   *Column
	taken int
}

func (c *Column) tickList(kind uint8) *[]ScheduledTick {
	if kind == 0 {
		return &c.BlockTicks
	}
	return &c.FluidTicks
}

// byTime orders the ticks of one chunk.
func byTime(a, b ScheduledTick) int {
	if a.At != b.At {
		if a.At < b.At {
			return -1
		}
		return 1
	}
	return byPriority(a, b)
}

// byPriority orders ticks of different chunks that are due together.
func byPriority(a, b ScheduledTick) int {
	if a.Priority != b.Priority {
		return int(a.Priority) - int(b.Priority)
	}
	return int(int32(a.Seq - b.Seq))
}

func (q *TickQueue) attach(c *Column) {
	list := *c.tickList(q.kind)
	for i := range list {
		t := &list[i]
		t.At += q.world.Time
		t.Seq = *q.order - loadedFirst + uint32(i)
	}
	slices.SortFunc(list, byTime)
	c.queued[q.kind] = nil
	q.index(c)
	q.reschedule(c)
}

func (q *TickQueue) detach(c *Column) {
	*c.tickList(q.kind) = nil
	q.reschedule(c)
}

func (q *TickQueue) index(c *Column) {
	list := *c.tickList(q.kind)
	if c.queued[q.kind] != nil || len(list) < indexFrom {
		return
	}
	set := make(map[tickKey]struct{}, 2*len(list))
	for i := range list {
		set[tickKey{list[i].Pos, list[i].Target}] = struct{}{}
	}
	c.queued[q.kind] = set
}

// reschedule keeps the entry of c in the list of columns with waiting ticks.
func (q *TickQueue) reschedule(c *Column) {
	at := &c.changes.due[q.kind]
	list := *c.tickList(q.kind)
	switch {
	case len(list) > 0 && *at == 0:
		q.due = append(q.due, dueColumn{list[0].At, c})
		*at = int32(len(q.due))
	case len(list) > 0:
		q.due[*at-1].at = list[0].At
	case *at != 0:
		last := q.due[len(q.due)-1]
		q.due[*at-1] = last
		last.col.changes.due[q.kind] = *at
		q.due[len(q.due)-1] = dueColumn{}
		q.due = q.due[:len(q.due)-1]
		*at = 0
	}
}

// Schedule makes target tick at p after delay ticks. It fails when that tick is waiting already or the chunk is not loaded.
func (q *TickQueue) Schedule(p geom.BlockPos, target registry.ID, delay int32, priority int8) bool {
	c := q.world.Column(p.Chunk())
	if c == nil || q.waits(c, p, target) {
		return false
	}
	t := ScheduledTick{Pos: p, Target: target, At: q.world.Time + int64(delay), Priority: priority, Seq: *q.order}
	*q.order++
	list := c.tickList(q.kind)
	i := len(*list)
	for i > 0 && byTime(t, (*list)[i-1]) < 0 {
		i--
	}
	*list = slices.Insert(*list, i, t)
	if set := c.queued[q.kind]; set != nil {
		set[tickKey{p, target}] = struct{}{}
	} else {
		q.index(c)
	}
	if i == 0 {
		q.reschedule(c)
	}
	c.Dirty = true
	return true
}

func (q *TickQueue) waits(c *Column, p geom.BlockPos, target registry.ID) bool {
	if set := c.queued[q.kind]; set != nil {
		_, ok := set[tickKey{p, target}]
		return ok
	}
	return slices.ContainsFunc(*c.tickList(q.kind), func(t ScheduledTick) bool { return t.Pos == p && t.Target == target })
}

// Waiting reports whether target is scheduled at p for a later run.
func (q *TickQueue) Waiting(p geom.BlockPos, target registry.ID) bool {
	c := q.world.Column(p.Chunk())
	return c != nil && q.waits(c, p, target)
}

// Running reports whether target at p is part of the current run and still to come.
func (q *TickQueue) Running(p geom.BlockPos, target registry.ID) bool {
	if q.next == len(q.batch) {
		return false
	}
	if !q.pending.known {
		q.pending.learn(q.batch, q.next)
	}
	t := q.pending.slot(tickKey{p, target})
	return t.batch == q.pending.batch && int(t.index) >= q.next
}

// Run calls f for at most limit due ticks of the chunks that active accepts. Ticks scheduled by f run later.
func (q *TickQueue) Run(limit int, active func(*Column) bool, f func(ScheduledTick)) int {
	q.collect(limit, active)
	n := len(q.batch)
	for q.next = 0; q.next < n; {
		t := q.batch[q.next]
		q.next++
		f(t)
	}
	q.batch, q.next, q.pending.known = q.batch[:0], 0, false
	return n
}

func (r *tickRun) head(kind uint8) *ScheduledTick { return &(*r.col.tickList(kind))[r.taken] }

func (q *TickQueue) collect(limit int, active func(*Column) bool) {
	now := q.world.Time
	q.runs, q.heads = q.runs[:0], q.heads[:0]
	for _, d := range q.due {
		if d.at <= now && d.col.Status == Full && active(d.col) {
			q.runs = append(q.runs, tickRun{col: d.col})
		}
	}
	for i := range q.runs {
		q.push(&q.runs[i])
	}
	for len(q.heads) > 0 && len(q.batch) < limit {
		r := q.heads[0]
		list := *r.col.tickList(q.kind)
		q.batch = append(q.batch, list[r.taken])
		r.taken++
		if r.taken < len(list) && list[r.taken].At <= now {
			q.sink(0)
			continue
		}
		last := len(q.heads) - 1
		q.heads[0] = q.heads[last]
		q.heads = q.heads[:last]
		if last > 0 {
			q.sink(0)
		}
	}
	for i := range q.runs {
		q.runs[i].cut(q)
	}
	clear(q.runs)
}

// cut removes the ticks that were taken.
func (r *tickRun) cut(q *TickQueue) {
	if r.taken == 0 {
		return
	}
	list := r.col.tickList(q.kind)
	if set := r.col.queued[q.kind]; set != nil {
		for _, t := range (*list)[:r.taken] {
			delete(set, tickKey{t.Pos, t.Target})
		}
	}
	*list = slices.Delete(*list, 0, r.taken)
	r.col.Dirty = true
	q.reschedule(r.col)
}

func (q *TickQueue) before(a, b *tickRun) bool {
	return byPriority(*a.head(q.kind), *b.head(q.kind)) < 0
}

func (q *TickQueue) push(r *tickRun) {
	q.heads = append(q.heads, r)
	for i := len(q.heads) - 1; i > 0; {
		up := (i - 1) / 2
		if !q.before(q.heads[i], q.heads[up]) {
			return
		}
		q.heads[i], q.heads[up] = q.heads[up], q.heads[i]
		i = up
	}
}

func (q *TickQueue) sink(i int) {
	for {
		child := 2*i + 1
		if child >= len(q.heads) {
			return
		}
		if child+1 < len(q.heads) && q.before(q.heads[child+1], q.heads[child]) {
			child++
		}
		if !q.before(q.heads[child], q.heads[i]) {
			return
		}
		q.heads[i], q.heads[child] = q.heads[child], q.heads[i]
		i = child
	}
}
