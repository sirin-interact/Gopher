package world

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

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
			if i >= 42 {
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
