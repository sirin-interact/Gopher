package world

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestTickPreviewDoesNotTakeOrCommitTicks(t *testing.T) {
	w, _ := testWorld(t, 4)
	here, away := addColumn(t, w, 0, 0), addColumn(t, w, 1, 0)
	q := &w.BlockTicks
	for i := range int32(80) {
		q.Schedule(geom.BlockPos{X: i % 32, Y: i}, 1, i%3-1, 0)
	}
	here.Dirty, away.Dirty = false, false
	before := slices.Clone(here.BlockTicks)
	n := 0
	q.Preview(8, func(c *Column) bool { return c == here }, func(s ScheduledTick) {
		if s.Pos.Chunk() != here.Pos || s.At > w.Time || !q.Waiting(s.Pos, s.Target) || q.Running(s.Pos, s.Target) {
			t.Fatalf("not an eligible waiting tick: %v", s)
		}
		n++
	})
	if n != 8 || here.Dirty || away.Dirty || !slices.Equal(before, here.BlockTicks) {
		t.Fatalf("preview returned %d ticks or changed the queue", n)
	}
	w.Remove(here.Pos)
	p := geom.BlockPos{X: 16, Y: 100}
	q.Schedule(p, 1, -2, -1)
	if got := collect(q, 1); len(got) != 1 || got[0].Pos != p {
		t.Fatalf("preview determined the real run: %v", got)
	}
}

// A slow queue: search every list for its oldest tick and compare just
// those heads by priority. Overdue ticks of different chunks need not run
// in order of time.
func TestTickCalendar(t *testing.T) {
	w, _ := testWorld(t, 4)
	r := seeded(193, 57)
	q := &w.FluidTicks
	*q.order = ^uint32(0) - 43
	var lists [97][]ScheduledTick
	var active [len(lists)]bool
	for i := range lists {
		addColumn(t, w, int32(i), 0)
	}
	for round := range 600 {
		w.Time += int64(r.IntN(6) - 1)
		i := r.IntN(len(lists))
		w.Remove(geom.ChunkPos{X: int32(i)})
		addColumn(t, w, int32(i), 0)
		lists[i] = nil
		for i := range active {
			active[i] = r.IntN(3) != 0
		}
		for j := range 64 {
			x := r.IntN(len(lists))
			p := geom.BlockPos{X: int32(x * 16), Y: int32(j)}
			delay, priority := r.Int32N(60)-3, int8(r.IntN(7)-3)
			known := slices.ContainsFunc(lists[x], func(t ScheduledTick) bool { return t.Pos == p })
			tick := ScheduledTick{Pos: p, Target: 1, At: w.Time + int64(delay), Priority: priority, Seq: *q.order}
			if q.Waiting(p, 1) != known || q.Schedule(p, 1, delay, priority) == known {
				t.Fatalf("round %d: duplicate at %v", round, p)
			}
			if !known {
				lists[x] = append(lists[x], tick)
			}
		}
		limit := r.IntN(155)
		var want, got []ScheduledTick
		for range limit {
			x, y := -1, -1
			for i, list := range lists {
				if !active[i] || len(list) == 0 {
					continue
				}
				first := 0
				for j := range list {
					if byTime(list[j], list[first]) < 0 {
						first = j
					}
				}
				if list[first].At <= w.Time && (x < 0 || byPriority(list[first], lists[x][y]) < 0) {
					x, y = i, first
				}
			}
			if x < 0 {
				break
			}
			want = append(want, lists[x][y])
			lists[x] = slices.Delete(lists[x], y, y+1)
		}
		q.Run(limit, func(c *Column) bool { return active[c.Pos.X] }, func(s ScheduledTick) { got = append(got, s) })
		if !slices.Equal(got, want) {
			t.Fatalf("round %d: got %v, want %v", round, got, want)
		}
	}
}

// Equal sequence numbers occur across chunks loaded in the same tick.
func TestTickCalendarLoadedTies(t *testing.T) {
	w, _ := testWorld(t, 4)
	for i := range int32(6) {
		c := w.Dim.NewColumn(geom.ChunkPos{X: i})
		c.BlockTicks = []ScheduledTick{{Pos: geom.BlockPos{X: i << 4}, Target: 1, At: int64(i % 2)}}
		must(t, w.Add(c))
	}
	var xs []int32
	for range 2 {
		w.BlockTicks.Run(12, always, func(s ScheduledTick) { xs = append(xs, s.Pos.X>>4) })
		w.Time++
	}
	if want := []int32{0, 4, 2, 5, 3, 1}; !slices.Equal(xs, want) {
		t.Fatalf("order %v, want %v", xs, want)
	}
}

func TestOrderedTickRuns(t *testing.T) {
	w, _ := testWorld(t, 24)
	q := &w.BlockTicks
	*q.order = ^uint32(0) - 309
	const chunks = 7
	for i := range int32(chunks) {
		addColumn(t, w, i, 0)
	}
	// Each list is ordered by time, priority and sequence. Their heads
	// compete by priority and sequence only, even across the wrap.
	var all []ScheduledTick
	for i := range int32(1440) {
		p := geom.BlockPos{X: (i / 13 % chunks) * 16, Y: i / 16, Z: i % 16}
		delay := i / 1050
		priority := int8(i/210) - 3
		all = append(all, ScheduledTick{Pos: p, Target: 1, At: int64(delay), Priority: priority, Seq: *q.order})
		if !q.Schedule(p, 1, delay, priority) || q.Schedule(p, 1, delay, priority) {
			t.Fatalf("wrong duplicate check at %v", p)
		}
	}
	for _, limit := range []int{-1, 0, 1, 11, 101, 2400} {
		n := 0
		q.Preview(limit, always, func(s ScheduledTick) {
			if s.At > w.Time {
				t.Fatal("previewed a future tick")
			}
			n++
		})
		if n != min(max(0, limit), 1050) {
			t.Fatalf("previewed %d at limit %d", n, limit)
		}
	}
	for _, limit := range []int{1, 12, 44, 780, 110, 1000, 3, 117, 1000} {
		n := min(limit, len(all))
		for n > 0 && all[n-1].At > w.Time {
			n--
		}
		if got := collect(q, limit); !slices.Equal(got, all[:n]) {
			t.Fatalf("wrong order at limit %d, got %d, want %d", limit, len(got), n)
		}
		for _, s := range all[:n] {
			if q.Waiting(s.Pos, s.Target) {
				t.Fatalf("stale index for %v", s)
			}
		}
		all = all[n:]
		if len(all) != 0 {
			w.Time = all[0].At
		}
	}
	if len(all) != 0 || len(q.due) != 0 {
		t.Fatal("the queue did not empty")
	}
}

func TestTickQueueChangesOrder(t *testing.T) {
	w, _ := testWorld(t, 24)
	addColumn(t, w, 0, 0)
	q := &w.BlockTicks
	var next int32
	take := func(s ScheduledTick) {
		if s.Pos.Y != next {
			t.Fatalf("got %d, want %d", s.Pos.Y, next)
		}
		next++
	}
	for round := range int32(4) {
		next = 0
		// Keep a moving window of ticks in order, then put a more
		// urgent tick at the front and empty the queue.
		for i := range int32(250) {
			if !q.Schedule(geom.BlockPos{Y: i}, 1, 0, 0) {
				t.Fatalf("round %d: could not schedule %d", round, i)
			}
			if i >= 60 {
				q.Run(1, always, take)
			}
		}
		if !q.Schedule(geom.BlockPos{Y: -1}, 1, 0, -1) {
			t.Fatal("urgent tick rejected")
		}
		if first := collect(q, 1); len(first) != 1 || first[0].Pos.Y != -1 {
			t.Fatalf("urgent tick overtaken by %v", first)
		}
		q.Run(100, always, take)
		if next != 250 {
			t.Fatalf("round %d: missing ticks after %d", round, next)
		}
	}
}

func BenchmarkTickCalendar(b *testing.B) {
	w, _ := testWorld(b, 4)
	for x := range int32(8192) {
		addColumn(b, w, x, 0)
		w.BlockTicks.Schedule(geom.BlockPos{X: x << 4}, 1, 6000, 0)
	}
	b.ReportAllocs()
	for b.Loop() {
		w.BlockTicks.Run(65536, always, nil)
	}
}

func BenchmarkDeepTickQueue(b *testing.B) {
	w, _ := testWorld(b, 4)
	addColumn(b, w, 0, 0)
	q := &w.FluidTicks
	for i := range int32(8192) {
		q.Schedule(geom.BlockPos{X: i & 15, Z: i >> 4 & 15, Y: i >> 8}, 1, 6000, 0)
	}
	p := geom.BlockPos{Y: 32}
	b.ReportAllocs()
	for b.Loop() {
		q.Schedule(p, 1, 0, 0)
		q.Run(1, always, func(ScheduledTick) {})
	}
}
