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

// A short sorted run benefits from a FIFO well before a map of its
// positions pays for itself.
const (
	fifoFrom  = 4
	indexFrom = 48
)

type tickKey struct {
	pos    geom.BlockPos
	target registry.ID
}

// Large queues often receive ticks in time order (e.g. a field of water
// with the same delay). In that case the heap is also a sorted queue.
// Keep its backing array so popping a prefix only advances the slice.
type tickIndex struct {
	waiting map[tickKey]struct{}
	buffer  []ScheduledTick // nil once an out-of-order insertion needs the heap
}

// TickQueue runs scheduled block or fluid ticks in the order vanilla runs them. Only the tick goroutine may use it.
type TickQueue struct {
	world *World
	kind  uint8
	order *uint32 // shared by the two queues of a world

	due     []*Column // stable traversal order, including ties between ticks from disk
	times   []int64   // minimum time in each subtree of due, root at 1
	ready   []*Column
	heads   []*Column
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

// TicksForSave keeps the order of ties on reload. The save format has no
// sequence numbers, and the array of a heap is not in execution order.
// An unattached column still has its original list from disk.
func (c *Column) TicksForSave(list []ScheduledTick) []ScheduledTick {
	if c.changes.world != nil && !slices.IsSortedFunc(list, byTime) {
		list = slices.Clone(list)
		slices.SortFunc(list, byTime)
	}
	return list
}

// sinkTick fills a hole in the min-heap of one chunk.
func sinkTick(list []ScheduledTick, i int, t ScheduledTick) {
	for child := 2*i + 1; child < len(list); child = 2*i + 1 {
		if child+1 < len(list) && byTime(list[child+1], list[child]) < 0 {
			child++
		}
		if byTime(list[child], t) >= 0 {
			break
		}
		list[i] = list[child]
		i = child
	}
	list[i] = t
}

func (q *TickQueue) attach(c *Column) {
	list := *c.tickList(q.kind)
	for i := range list {
		t := &list[i]
		t.At += q.world.Time
		t.Seq = *q.order - loadedFirst + uint32(i)
	}
	for i := len(list)/2 - 1; i >= 0; i-- {
		sinkTick(list, i, list[i])
	}
	c.queued[q.kind] = nil
	q.index(c)
	q.reschedule(c)
}

func (q *TickQueue) detach(c *Column) {
	*c.tickList(q.kind) = nil
	c.queued[q.kind] = nil
	q.reschedule(c)
}

func (q *TickQueue) index(c *Column) {
	list := *c.tickList(q.kind)
	if len(list) < fifoFrom {
		return
	}
	index := c.queued[q.kind]
	if index == nil {
		index = &tickIndex{}
		c.queued[q.kind] = index
		if slices.IsSortedFunc(list, byTime) {
			index.buffer = list[:0]
		}
	}
	if len(list) >= indexFrom {
		index.waiting = make(map[tickKey]struct{}, 2*len(list))
		for i := range list {
			index.waiting[tickKey{list[i].Pos, list[i].Target}] = struct{}{}
		}
	}
}

// setTime maintains the minimum over each half of the list of chunks.
// A change often stops at the first parent, e.g. when many chunks tick together.
func (q *TickQueue) setTime(i int, at int64) {
	i += len(q.times) / 2
	for q.times[i] != at {
		q.times[i] = at
		if i >>= 1; i == 0 {
			break
		}
		at = min(q.times[2*i], q.times[2*i+1])
	}
}

func (q *TickQueue) growTimes() {
	n := len(q.times) / 2
	base := max(1, 2*n)
	times := make([]int64, 2*base)
	copy(times[base:], q.times[n:])
	for i := base + n; i < len(times); i++ {
		times[i] = math.MaxInt64
	}
	for i := base - 1; i >= 1; i-- {
		times[i] = min(times[2*i], times[2*i+1])
	}
	q.times = times
}

// reschedule keeps one leaf per chunk, in the same order as before pruning
// sleeping subtrees. Two loaded chunks can have exactly the same Priority and Seq.
func (q *TickQueue) reschedule(c *Column) {
	at := &c.changes.due[q.kind]
	list := *c.tickList(q.kind)
	if len(list) != 0 {
		if *at == 0 {
			if len(q.due) == len(q.times)/2 {
				q.growTimes()
			}
			q.due = append(q.due, c)
			*at = int32(len(q.due))
		}
		q.setTime(int(*at)-1, list[0].At)
		return
	}
	if *at == 0 {
		return
	}
	i, last := int(*at)-1, len(q.due)-1
	if i != last {
		q.due[i] = q.due[last]
		q.due[i].changes.due[q.kind] = *at
		q.setTime(i, q.times[len(q.times)/2+last])
	}
	q.setTime(last, math.MaxInt64)
	q.due[last] = nil
	q.due, *at = q.due[:last], 0
}

// addTick also reports whether the earliest tick changed. A sorted list is
// already a heap, so changing over to heap order takes no rebuilding.
func addTick(list []ScheduledTick, index *tickIndex, t ScheduledTick) ([]ScheduledTick, bool) {
	i := len(list)
	if index != nil && index.buffer != nil && (i == 0 || byTime(t, list[i-1]) >= 0) {
		if i == cap(list) {
			// Leave room for at least another i appends after copying.
			if cap(index.buffer) < 2*i {
				index.buffer = make([]ScheduledTick, 0, 2*i)
			}
			list = append(index.buffer, list...)
		}
		return append(list, t), i == 0
	}
	if index != nil {
		index.buffer = nil
	}
	list = append(list, t)
	for i > 0 {
		parent := (i - 1) / 2
		if byTime(t, list[parent]) >= 0 {
			break
		}
		list[i] = list[parent]
		i = parent
	}
	list[i] = t
	return list, i == 0
}

func popTick(list []ScheduledTick, index *tickIndex) []ScheduledTick {
	if index != nil {
		if index.waiting != nil {
			delete(index.waiting, tickKey{list[0].Pos, list[0].Target})
		}
		if len(list) == 1 {
			if index.buffer == nil {
				index.buffer = list[:0]
			}
			return index.buffer
		}
		if index.buffer != nil {
			return list[1:]
		}
	}
	n := len(list) - 1
	if n > 0 {
		sinkTick(list[:n], 0, list[n])
	}
	return list[:n]
}

// Schedule makes target tick at p after delay ticks. It fails when that tick is waiting already or the chunk is not loaded.
func (q *TickQueue) Schedule(p geom.BlockPos, target registry.ID, delay int32, priority int8) bool {
	c := q.world.Column(p.Chunk())
	if c == nil || q.waits(c, p, target) {
		return false
	}
	t := ScheduledTick{Pos: p, Target: target, At: q.world.Time + int64(delay), Priority: priority, Seq: *q.order}
	*q.order++
	list, index := c.tickList(q.kind), c.queued[q.kind]
	var first bool
	*list, first = addTick(*list, index, t)
	if index != nil && index.waiting != nil {
		index.waiting[tickKey{p, target}] = struct{}{}
	} else if len(*list) == fifoFrom || len(*list) == indexFrom {
		q.index(c)
	}
	if first {
		q.reschedule(c)
	}
	c.Dirty = true
	return true
}

func (q *TickQueue) waits(c *Column, p geom.BlockPos, target registry.ID) bool {
	if index := c.queued[q.kind]; index != nil && index.waiting != nil {
		_, ok := index.waiting[tickKey{p, target}]
		return ok
	}
	list := *c.tickList(q.kind)
	for i := range list {
		if list[i].Pos == p && list[i].Target == target {
			return true
		}
	}
	return false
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

// find skips whole subtrees whose earliest tick is in the future. Due but
// inactive chunks stay put and can run immediately after becoming active.
func (q *TickQueue) find(i int, now int64, active, visit func(*Column) bool) bool {
	if q.times[i] > now {
		return true
	}
	if base := len(q.times) / 2; i < base {
		return q.find(2*i, now, active, visit) && q.find(2*i+1, now, active, visit)
	} else if i -= base; i < len(q.due) {
		if c := q.due[i]; c.Status == Full && active(c) {
			return visit(c)
		}
	}
	return true
}

// Preview shows up to limit candidates, in no particular order, without
// taking any out of the queue. Run still decides which ticks get a turn.
// This lets work in later dimensions be prepared without changing what a
// listener in an earlier dimension can see, cancel or schedule.
func (q *TickQueue) Preview(limit int, active func(*Column) bool, visit func(ScheduledTick)) {
	now := q.world.Time
	if limit <= 0 || len(q.due) == 0 || q.times[1] > now {
		return
	}
	q.find(1, now, active, func(c *Column) bool {
		list := *c.tickList(q.kind)
		if idx := c.queued[q.kind]; idx != nil && idx.buffer != nil {
			for _, t := range list {
				if t.At > now {
					break
				}
				visit(t)
				limit--
				if limit == 0 {
					return false
				}
			}
			return true
		}
		return preview(list, 0, now, &limit, visit)
	})
}

func preview(list []ScheduledTick, i int, now int64, left *int, visit func(ScheduledTick)) bool {
	if list[i].At > now {
		return true
	}
	visit(list[i])
	*left--
	child := 2*i + 1
	return *left != 0 && (child >= len(list) || preview(list, child, now, left, visit)) &&
		(child+1 >= len(list) || preview(list, child+1, now, left, visit))
}

func (q *TickQueue) collect(limit int, active func(*Column) bool) {
	now := q.world.Time
	if limit <= 0 || len(q.due) == 0 || q.times[1] > now {
		return
	}
	q.find(1, now, active, func(c *Column) bool {
		q.ready = append(q.ready, c)
		q.push(c)
		return true
	})
	for len(q.heads) > 0 && len(q.batch) < limit {
		c := q.heads[0]
		list := c.tickList(q.kind)
		index := c.queued[q.kind]
		if index != nil && index.buffer != nil && len(*list) > 1 {
			*list = q.takeRun(*list, index, limit-len(q.batch), now)
		} else {
			q.batch = append(q.batch, (*list)[0])
			*list = popTick(*list, index)
		}
		c.Dirty = true
		if len(*list) != 0 && (*list)[0].At <= now {
			q.sink(0)
			continue
		}
		last := len(q.heads) - 1
		q.heads[0] = q.heads[last]
		q.heads[last] = nil
		q.heads = q.heads[:last]
		if last > 0 {
			q.sink(0)
		}
	}
	for _, c := range q.ready {
		q.reschedule(c)
	}
	clear(q.ready)
	clear(q.heads)
	q.ready, q.heads = q.ready[:0], q.heads[:0]
}

// While the same chunk wins, its only competitors are the two children
// of the root. On a tie sink would leave the root in place.
func (q *TickQueue) takeRun(list []ScheduledTick, index *tickIndex, left int, now int64) []ScheduledTick {
	n := min(left, len(list))
	if len(q.heads) == 1 {
		for i := 1; i < n; i++ {
			if list[i].At > now {
				n = i
				break
			}
		}
	} else {
		c := q.heads[1]
		if len(q.heads) > 2 && q.before(q.heads[2], c) {
			c = q.heads[2]
		}
		other := (*c.tickList(q.kind))[0]
		for i := 1; i < n; i++ {
			if list[i].At > now || byPriority(other, list[i]) < 0 {
				n = i
				break
			}
		}
	}
	q.batch = append(q.batch, list[:n]...)
	if index.waiting != nil {
		for _, t := range list[:n] {
			delete(index.waiting, tickKey{t.Pos, t.Target})
		}
	}
	if n == len(list) {
		return index.buffer
	}
	return list[n:]
}

func (q *TickQueue) before(a, b *Column) bool {
	return byPriority((*a.tickList(q.kind))[0], (*b.tickList(q.kind))[0]) < 0
}

func (q *TickQueue) push(r *Column) {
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
