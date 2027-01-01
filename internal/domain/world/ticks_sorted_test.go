package world

import (
	"container/heap"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// sortedQueue does what TickQueue does, with a sorted list for every column and a look at all of them in every run.
type sortedQueue struct {
	due   []*sortedTicks
	heads sortedHeads
}

type sortedTicks struct {
	col   *Column
	list  []ScheduledTick
	known map[tickKey]struct{}
	place int // in due, plus one
	taken int
}

type sortedHeads []*sortedTicks

func (h sortedHeads) Len() int      { return len(h) }
func (h sortedHeads) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h sortedHeads) Less(i, j int) bool {
	return byPriority(h[i].list[h[i].taken], h[j].list[h[j].taken]) < 0
}
func (h *sortedHeads) Push(x any) { *h = append(*h, x.(*sortedTicks)) }
func (h *sortedHeads) Pop() any {
	last := (*h)[len(*h)-1]
	*h = (*h)[:len(*h)-1]
	return last
}

func (q *sortedQueue) reschedule(s *sortedTicks) {
	switch {
	case len(s.list) > 0 && s.place == 0:
		q.due = append(q.due, s)
		s.place = len(q.due)
	case len(s.list) == 0 && s.place > 0:
		last := q.due[len(q.due)-1]
		q.due[s.place-1], last.place = last, s.place
		q.due, s.place = q.due[:len(q.due)-1], 0
	}
}

func (s *sortedTicks) index() {
	if s.known != nil || len(s.list) < indexFrom {
		return
	}
	s.known = map[tickKey]struct{}{}
	for _, t := range s.list {
		s.known[tickKey{t.Pos, t.Target}] = struct{}{}
	}
}

func (s *sortedTicks) waits(k tickKey) bool {
	if s.known != nil {
		_, ok := s.known[k]
		return ok
	}
	return slices.ContainsFunc(s.list, func(t ScheduledTick) bool { return tickKey{t.Pos, t.Target} == k })
}

func (q *sortedQueue) insert(s *sortedTicks, t ScheduledTick) {
	i := len(s.list)
	for i > 0 && byTime(t, s.list[i-1]) < 0 {
		i--
	}
	s.list = slices.Insert(s.list, i, t)
	if s.known != nil {
		s.known[tickKey{t.Pos, t.Target}] = struct{}{}
	}
	s.index()
	q.reschedule(s)
}

func (q *sortedQueue) run(now int64, limit int, active func(*Column) bool) (batch []ScheduledTick) {
	var runs []*sortedTicks
	for _, s := range q.due {
		if s.list[0].At <= now && s.col.Status == Full && active(s.col) {
			runs = append(runs, s)
		}
	}
	for _, s := range runs {
		heap.Push(&q.heads, s)
	}
	for len(q.heads) > 0 && len(batch) < limit {
		s := q.heads[0]
		batch = append(batch, s.list[s.taken])
		if s.taken++; s.taken < len(s.list) && s.list[s.taken].At <= now {
			heap.Fix(&q.heads, 0)
		} else {
			heap.Pop(&q.heads)
		}
	}
	for _, s := range runs {
		for _, t := range s.list[:s.taken] {
			delete(s.known, tickKey{t.Pos, t.Target})
		}
		s.list, s.taken = slices.Delete(s.list, 0, s.taken), 0
		q.reschedule(s)
	}
	q.heads = nil
	return batch
}

// tickTwins holds the same ticks in both kinds of queues.
type tickTwins struct {
	t       *testing.T
	r       *rand.Rand
	w       *World
	queues  [2]*TickQueue
	sorted  [2]sortedQueue
	columns map[geom.ChunkPos]*[2]sortedTicks
	seq     uint32
	side    int32 // chunks
	steady  int32 // ticks that all wait equally long, or 0
}

func (w *tickTwins) chunk() geom.ChunkPos {
	return geom.ChunkPos{X: w.r.Int32N(w.side), Z: w.r.Int32N(w.side) - 1}
}

func (w *tickTwins) tick(p geom.ChunkPos) ScheduledTick {
	t := ScheduledTick{
		Pos:    geom.BlockPos{X: p.X*16 + w.r.Int32N(5), Y: w.r.Int32N(9), Z: p.Z*16 + w.r.Int32N(5)},
		Target: registry.ID(w.r.IntN(2)), At: int64(w.steady),
	}
	if w.steady == 0 {
		t.At, t.Priority = int64(w.r.IntN(24)-2), int8(w.r.IntN(7)-3)
	}
	return t
}

func (w *tickTwins) add(p geom.ChunkPos, lists [2][]ScheduledTick, status Status) {
	c := w.w.Dim.NewColumn(p)
	c.Status, c.BlockTicks, c.FluidTicks = status, slices.Clone(lists[0]), slices.Clone(lists[1])
	must(w.t, w.w.Add(c))
	twins := &[2]sortedTicks{}
	w.columns[p] = twins
	for kind, list := range lists {
		s := &twins[kind]
		s.col, s.list = c, slices.Clone(list)
		for i := range s.list {
			s.list[i].At += w.w.Time
			s.list[i].Seq = w.seq - loadedFirst + uint32(i)
		}
		slices.SortFunc(s.list, byTime)
		s.index()
		w.sorted[kind].reschedule(s)
	}
}

func (w *tickTwins) load(p geom.ChunkPos) {
	var lists [2][]ScheduledTick
	for kind := range lists {
		for range w.r.IntN(2) * w.r.IntN(60) {
			lists[kind] = append(lists[kind], w.tick(p))
		}
	}
	w.add(p, lists, [...]Status{Partial, Full, Full, Full}[w.r.IntN(4)])
}

func (w *tickTwins) unload(p geom.ChunkPos) (saved [2][]ScheduledTick, status Status) {
	twins := w.columns[p]
	c := twins[0].col
	status = c.Status
	for kind := range twins {
		s := &twins[kind]
		saved[kind] = slices.Clone(c.TicksForSave(*c.tickList(uint8(kind))))
		if !slices.Equal(saved[kind], s.list) {
			w.t.Fatalf("saved %v, want %v", saved[kind], s.list)
		}
		for i := range saved[kind] {
			saved[kind][i].At -= w.w.Time
			saved[kind][i].Seq = uint32(i)
		}
		s.list, s.known = nil, nil
		w.sorted[kind].reschedule(s)
	}
	delete(w.columns, p)
	w.w.Remove(p)
	return saved, status
}

func (w *tickTwins) schedule() {
	kind, t := w.r.IntN(2), w.tick(w.chunk())
	if w.r.IntN(50) == 0 {
		t.At += 5000
	}
	twins := w.columns[t.Pos.Chunk()]
	waits := twins != nil && twins[kind].waits(tickKey{t.Pos, t.Target})
	if got := w.queues[kind].Waiting(t.Pos, t.Target); got != waits {
		w.t.Fatalf("%v waits: %v", t, got)
	}
	if got := w.queues[kind].Schedule(t.Pos, t.Target, int32(t.At), t.Priority); got != (twins != nil && !waits) {
		w.t.Fatalf("%v was scheduled: %v", t, got)
	} else if got {
		t.At, t.Seq = t.At+w.w.Time, w.seq
		w.seq++
		w.sorted[kind].insert(&twins[kind], t)
	}
}

// meddle is what blocks and listeners may do between two ticks of a run and at any other time.
func (w *tickTwins) meddle() {
	p := w.chunk()
	switch n := w.r.IntN(40); {
	case w.columns[p] == nil && n < 20:
		w.load(p)
	case w.columns[p] != nil && n < 2:
		w.unload(p)
	case w.columns[p] != nil && n < 4:
		saved, status := w.unload(p)
		w.add(p, saved, status)
	case w.columns[p] != nil && n < 5:
		w.columns[p][0].col.Status = Full
	default:
		w.schedule()
	}
}

func (w *tickTwins) run(kind int) {
	q, sorted := w.queues[kind], &w.sorted[kind]
	turn := w.r.Int32N(5)
	active := func(c *Column) bool { return (c.Pos.X+3*c.Pos.Z+turn)%5 != 0 }
	limit := [...]int{0, 1, w.r.IntN(40), w.r.IntN(400), 1 << 16}[w.r.IntN(5)]

	due := map[ScheduledTick]bool{}
	for _, s := range sorted.due {
		for _, t := range s.list {
			if t.At <= w.w.Time && s.col.Status == Full && active(s.col) {
				due[t] = true
			}
		}
	}
	want := min(limit, len(due))
	q.Preview(limit, active, func(c *Column, t ScheduledTick) {
		if !due[t] || c != w.columns[t.Pos.Chunk()][0].col {
			w.t.Fatalf("%v is not due", t)
		}
		delete(due, t)
		want--
	})
	if want != 0 {
		w.t.Fatalf("%d more ticks should have been shown", want)
	}

	batch := sorted.run(w.w.Time, limit, active)
	ran := 0
	n := q.Run(limit, active, func(t ScheduledTick) {
		if ran == len(batch) || t != batch[ran] {
			w.t.Fatalf("tick %d of %d is %v", ran, len(batch), t)
		}
		ran++
		for range w.r.IntN(3) {
			w.meddle()
		}
	})
	if n != len(batch) || ran != n {
		w.t.Fatalf("%d ticks ran, want %d", ran, len(batch))
	}
}

func (w *tickTwins) compare() {
	for kind, q := range w.queues {
		waiting, sorted := 0, w.sorted[kind].due
		if len(q.due) != len(sorted) {
			w.t.Fatalf("%d columns have ticks, want %d", len(q.due), len(sorted))
		}
		for i, s := range sorted {
			if d := q.due[i]; d.col != s.col || d.at != s.list[0].At || q.first[len(q.first)/2+i] != d.at {
				w.t.Fatalf("column %d is %v at %d, want %v at %d", i, d.col.Pos, d.at, s.col.Pos, s.list[0].At)
			}
			waiting += len(s.list)
		}
		for i := 1; i < len(q.first)/2; i++ {
			if q.first[i] != min(q.first[2*i], q.first[2*i+1]) {
				w.t.Fatalf("range %d begins at %d", i, q.first[i])
			}
		}
		for i := len(q.first)/2 + len(q.due); i < len(q.first); i++ {
			if q.first[i] != math.MaxInt64 {
				w.t.Fatalf("an empty place is due at %d", q.first[i])
			}
		}
		if q.Len() != waiting {
			w.t.Fatalf("%d ticks wait, want %d", q.Len(), waiting)
		}
	}
}

func TestTicksAgainstSortedLists(t *testing.T) {
	shared, _ := testWorld(t, 1)
	for seed := range uint64(40) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			w := tickTwins{t: t, r: seeded(seed, 923), w: New(shared.Dim), columns: map[geom.ChunkPos]*[2]sortedTicks{}}
			w.queues = [2]*TickQueue{&w.w.BlockTicks, &w.w.FluidTicks}
			w.side = [...]int32{1, 2, 5, 12}[seed%4]
			if seed%3 == 0 {
				w.steady = 5
			}
			w.seq = [...]uint32{0, math.MaxUint32 - 700, loadedFirst - 300}[w.r.IntN(3)]
			*w.w.BlockTicks.order = w.seq
			w.w.Time = w.r.Int64N(100000)
			for range 120 {
				for range w.r.IntN(60) {
					w.meddle()
				}
				w.w.Time += int64([...]int{1, 1, 1, 1, 1, 1, 0, 7, -3, 300}[w.r.IntN(10)])
				for kind := range w.queues {
					w.run(kind)
					w.compare()
				}
			}
			for p := range w.columns {
				w.unload(p)
			}
			w.compare()
		})
	}
}
