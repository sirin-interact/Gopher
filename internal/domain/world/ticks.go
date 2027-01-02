package world

import (
	"math"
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

// Long queues with a single delay (notably water) are already in order.
// Pop those from the front. A sorted slice is also a heap, so the first
// out-of-order insertion can switch to heap operations immediately.
type tickIndex struct {
	keys    map[tickKey]struct{} // nil until somebody asks what waits, which nobody does for most chunks: new land comes with many ticks that wait until a player is near
	base    []ScheduledTick      // spare space in front of the live ticks
	ordered bool
}

// TickQueue runs scheduled block or fluid ticks in the order vanilla runs them. Only the tick goroutine may use it.
type TickQueue struct {
	world   *World
	kind    uint8
	order   *uint32 // shared by the two queues of a world
	waiting int     // all columns, excluding the running batch

	due     []dueColumn
	first   []int64 // least deadline in each range of due
	heads   []*tickRun
	runs    []tickRun
	batch   []ScheduledTick
	next    int
	pending pending
	loaded  pending // finds twins in the list of one chunk, and is used again for the next one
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
// learn reports whether two of the ticks are for the same.
func (p *pending) learn(batch []ScheduledTick, next int) (twins bool) {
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
		} else {
			twins = true
		}
	}
	p.known = true
	return twins
}

type dueColumn struct {
	at  int64
	col *Column
}

type tickRun struct {
	col   *Column
	taken bool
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
	if cap(list)-len(list) > len(list)/8 { // whoever filled it did not know how many there would be, and most chunks get no more
		list = slices.Clone(list)
		*c.tickList(q.kind) = list
	}
	q.waiting += len(list)
	for i := range list {
		t := &list[i]
		t.At += q.world.Time
		t.Seq = *q.order - loadedFirst + uint32(i)
	}
	for i := len(list)/2 - 1; i >= 0; i-- {
		sinkTick(list, i)
	}
	c.queued[q.kind] = nil
	q.index(c)
	q.reschedule(c)
}

func (q *TickQueue) detach(c *Column) {
	q.waiting -= len(*c.tickList(q.kind))
	*c.tickList(q.kind) = nil
	c.queued[q.kind] = nil
	q.reschedule(c)
}

func (q *TickQueue) index(c *Column) {
	list := *c.tickList(q.kind)
	if c.queued[q.kind] != nil || len(list) < indexFrom {
		return
	}
	x := &tickIndex{ordered: slices.IsSortedFunc(list, byTime)}
	if q.loaded.learn(list, 0) { // the second one does not count as waiting any more when the first has run, and later nobody would know that there was one
		x.learn(list)
	}
	c.queued[q.kind] = x
}

func (x *tickIndex) learn(list []ScheduledTick) {
	x.keys = make(map[tickKey]struct{}, 2*len(list))
	for i := range list {
		x.keys[tickKey{list[i].Pos, list[i].Target}] = struct{}{}
	}
}

// reschedule keeps the entry of c in the list of columns with waiting ticks.
func (q *TickQueue) reschedule(c *Column) {
	at := &c.changes.due[q.kind]
	list := *c.tickList(q.kind)
	switch {
	case len(list) > 0 && *at == 0:
		q.due = append(q.due, dueColumn{list[0].At, c})
		*at = int32(len(q.due))
		q.deadline(len(q.due)-1, list[0].At)
	case len(list) > 0:
		if q.due[*at-1].at != list[0].At {
			q.due[*at-1].at = list[0].At
			q.deadline(int(*at)-1, list[0].At)
		}
	case *at != 0:
		i, last := int(*at)-1, len(q.due)-1
		if i != last {
			q.due[i] = q.due[last]
			q.due[i].col.changes.due[q.kind] = *at
			q.deadline(i, q.due[i].at)
		}
		q.due[last] = dueColumn{}
		q.due = q.due[:last]
		q.deadline(last, math.MaxInt64)
		*at = 0
	}
}

// Keep the packed order of due. Ticks loaded in different chunks can have
// the same sequence number, so the order in which their heads enter the
// priority queue matters. A tree of minima skips whole ranges in that order.
func (q *TickQueue) deadline(i int, at int64) {
	n := len(q.first) / 2
	if i >= n {
		n = max(8, 2*n)
		q.first = make([]int64, 2*n)
		for j := range n {
			q.first[n+j] = math.MaxInt64
			if j < len(q.due) {
				q.first[n+j] = q.due[j].at
			}
		}
		for j := n - 1; j > 0; j-- {
			q.first[j] = min(q.first[j*2], q.first[j*2+1])
		}
		return
	}
	for i += n; i > 0 && q.first[i] != at; i /= 2 {
		q.first[i] = at
		at = min(at, q.first[i^1])
	}
}

// Due ticks of the same chunk form a min-heap. The file stores no
// sequence numbers, so write a sorted snapshot to preserve their order.
func (c *Column) TicksForSave(ticks []ScheduledTick) []ScheduledTick {
	if c.changes.world == nil || slices.IsSortedFunc(ticks, byTime) {
		return ticks
	}
	out := slices.Clone(ticks)
	slices.SortFunc(out, byTime)
	return out
}

func sinkTick(list []ScheduledTick, i int) {
	t := list[i]
	for child := 2*i + 1; child < len(list); child = 2*i + 1 {
		if child+1 < len(list) && byTime(list[child+1], list[child]) < 0 {
			child++
		}
		if byTime(t, list[child]) <= 0 {
			break
		}
		list[i] = list[child]
		i = child
	}
	list[i] = t
}

// Schedule makes target tick at p after delay ticks. It fails when that tick is waiting already or the chunk is not loaded.
func (q *TickQueue) Schedule(p geom.BlockPos, target registry.ID, delay int32, priority int8) bool {
	c := q.world.Column(p.Chunk())
	if c == nil || q.waits(c, p, target) {
		return false
	}
	t := ScheduledTick{Pos: p, Target: target, At: q.world.Time + int64(delay), Priority: priority, Seq: *q.order}
	*q.order++
	q.waiting++
	if q.insert(c, t) {
		q.reschedule(c)
	}
	c.Dirty = true
	return true
}

// insert reports whether the first tick of c changed.
func (q *TickQueue) insert(c *Column, t ScheduledTick) bool {
	list := c.tickList(q.kind)
	i := len(*list)
	index := c.queued[q.kind]
	if index != nil {
		if i == cap(*list) && index.base != nil {
			// Reclaim the prefix only when at least half is free. Otherwise
			// let append grow the queue, amortising the cost of the copy.
			if i <= cap(index.base)/2 {
				*list = append(index.base, (*list)...)
			}
			index.base = nil
		}
		if i != 0 && index.ordered && byTime(t, (*list)[i-1]) < 0 {
			index.ordered = false
		}
	}
	*list = append(*list, t)
	if index == nil || !index.ordered {
		for i > 0 {
			parent := (i - 1) / 2
			if byTime(t, (*list)[parent]) >= 0 {
				break
			}
			(*list)[i] = (*list)[parent]
			i = parent
		}
		(*list)[i] = t
	}
	switch {
	case index == nil:
		q.index(c)
	case index.keys != nil:
		index.keys[tickKey{t.Pos, t.Target}] = struct{}{}
	}
	return i == 0
}

func (q *TickQueue) waits(c *Column, p geom.BlockPos, target registry.ID) bool {
	if index := c.queued[q.kind]; index != nil {
		if index.keys == nil {
			index.learn(*c.tickList(q.kind))
		}
		_, ok := index.keys[tickKey{p, target}]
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
	q.waiting -= n
	for q.next = 0; q.next < n; {
		t := q.batch[q.next]
		q.next++
		f(t)
	}
	q.batch, q.next, q.pending.known = q.batch[:0], 0, false
	return n
}

func (r *tickRun) head(kind uint8) *ScheduledTick { return &(*r.col.tickList(kind))[0] }

func (q *TickQueue) ready(node, lo, size int, now int64, active func(*Column) bool) {
	if lo >= len(q.due) || q.first[node] > now {
		return
	}
	if size > 8 {
		q.ready(node*2, lo, size/2, now, active)
		q.ready(node*2+1, lo+size/2, size/2, now, active)
		return
	}
	for _, d := range q.due[lo:min(lo+size, len(q.due))] {
		if d.at <= now && d.col.Status == Full && active(d.col) {
			q.runs = append(q.runs, tickRun{col: d.col})
		}
	}
}

// Len counts waiting ticks, including those in inactive columns.
func (q *TickQueue) Len() int { return q.waiting }

// Preview visits up to limit candidates without consuming them. It does
// not promise execution order. Run checks activity and deadlines again
// since a callback in another dimension may still change this queue.
// The visitor must not modify the queue or its world.
func (q *TickQueue) Preview(limit int, active func(*Column) bool, visit func(*Column, ScheduledTick)) {
	now := q.world.Time
	if limit <= 0 || len(q.due) == 0 || q.first[1] > now {
		return
	}
	q.ready(1, 0, len(q.first)/2, now, active)
	for _, r := range q.runs {
		c := r.col
		list := *c.tickList(q.kind)
		if x := c.queued[q.kind]; x != nil && x.ordered {
			for _, t := range list[:min(len(list), limit)] {
				if t.At > now {
					break
				}
				visit(c, t)
				limit--
			}
		} else if len(list) < indexFrom {
			for _, t := range list {
				if t.At <= now {
					visit(c, t)
					limit--
					if limit == 0 {
						break
					}
				}
			}
		} else {
			limit = previewHeap(c, list, 0, limit, now, visit)
		}
		if limit == 0 {
			break
		}
	}
	clear(q.runs)
	q.runs = q.runs[:0]
}

func previewHeap(c *Column, list []ScheduledTick, i, limit int, now int64, visit func(*Column, ScheduledTick)) int {
	if limit == 0 || i >= len(list) || list[i].At > now {
		return limit
	}
	visit(c, list[i])
	limit--
	if 2*i+1 < len(list) {
		limit = previewHeap(c, list, 2*i+1, limit, now, visit)
		limit = previewHeap(c, list, 2*i+2, limit, now, visit)
	}
	return limit
}

func (q *TickQueue) collect(limit int, active func(*Column) bool) {
	now := q.world.Time
	if limit <= 0 || len(q.due) == 0 || q.first[1] > now {
		return
	}
	q.ready(1, 0, len(q.first)/2, now, active)
	for i := range q.runs {
		q.push(&q.runs[i])
	}
	for len(q.heads) > 0 && len(q.batch) < limit {
		r := q.heads[0]
		q.batch = append(q.batch, q.take(r.col))
		r.taken = true
		if list := *r.col.tickList(q.kind); len(list) != 0 && list[0].At <= now {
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
	for _, r := range q.runs {
		if r.taken {
			r.col.Dirty = true
			q.reschedule(r.col)
		}
	}
	clear(q.runs)
	q.runs, q.heads = q.runs[:0], q.heads[:0]
}

func (q *TickQueue) take(c *Column) ScheduledTick {
	list := c.tickList(q.kind)
	t := (*list)[0]
	last := len(*list) - 1
	index := c.queued[q.kind]
	if index != nil {
		delete(index.keys, tickKey{t.Pos, t.Target})
	}
	if index != nil && index.ordered {
		if index.base == nil {
			index.base = (*list)[:0]
		}
		*list = (*list)[1:]
	} else {
		(*list)[0] = (*list)[last]
		*list = (*list)[:last]
		if last > 1 {
			sinkTick(*list, 0)
		}
	}
	if last == 0 && index != nil {
		index.ordered = true
		if index.base != nil {
			*list, index.base = index.base, nil
		}
	}
	return t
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
