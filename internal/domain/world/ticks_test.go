package world

import (
	"cmp"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func always(*Column) bool { return true }

func collect(q *TickQueue, limit int) (out []ScheduledTick) {
	q.Run(limit, always, func(t ScheduledTick) { out = append(out, t) })
	return out
}

func TestTickOrder(t *testing.T) {
	w, _ := testWorld(t, 24)
	addColumn(t, w, 0, 0)
	addColumn(t, w, 1, 0)
	q := &w.BlockTicks
	at := func(x int32) geom.BlockPos { return geom.BlockPos{X: x} }
	w.Time = 100
	for _, s := range []struct {
		x, delay int32
		priority int8
	}{{1, 2, 0}, {17, 1, 0}, {2, 1, 0}, {18, 1, -3}, {3, 1, 1}, {4, 2, -1}, {5, 1, 0}} {
		if !q.Schedule(at(s.x), 9, s.delay, s.priority) {
			t.Fatal("not scheduled")
		}
	}
	if q.Schedule(at(5), 9, 1, 0) || !q.Schedule(at(5), 8, 50, 0) || q.Schedule(at(99), 9, 1, 0) {
		t.Fatal("duplicates and unloaded chunks")
	}
	if n := q.Run(10, always, nil); n != 0 {
		t.Fatalf("%d ticks ran early", n)
	}
	w.Time = 102
	var order []int32
	q.Run(100, always, func(s ScheduledTick) {
		if order == nil && (!q.Running(at(2), 9) || q.Running(at(2), 8) || q.Running(s.Pos, 9) || q.Waiting(at(2), 9)) {
			t.Error("Running does not describe the rest of the run")
		}
		order = append(order, s.Pos.X)
		if s.Pos.X == 5 && !q.Schedule(at(5), 9, 0, 0) {
			t.Error("a tick cannot schedule itself again")
		}
	})
	// The two chunks are merged by priority and order, each of them runs in order of time.
	if want := []int32{18, 17, 2, 5, 3, 4, 1}; !slices.Equal(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
	if q.Running(at(5), 9) || !q.Waiting(at(5), 9) || !q.Waiting(at(5), 8) {
		t.Fatal("state after the run")
	}
	if got := collect(q, 100); len(got) != 1 || got[0].Pos.X != 5 {
		t.Fatalf("rescheduled ticks: %v", got)
	}
}

func TestTickLimitAndInactiveChunks(t *testing.T) {
	w, _ := testWorld(t, 24)
	a, b := addColumn(t, w, 0, 0), addColumn(t, w, 1, 0)
	q := &w.FluidTicks
	for i := range int32(100) {
		q.Schedule(geom.BlockPos{X: i % 32, Y: i}, 1, 0, 0)
	}
	if n := q.Run(30, func(c *Column) bool { return c == a }, func(s ScheduledTick) {
		if s.Pos.X > 15 {
			t.Fatal("ran a tick of an inactive chunk")
		}
	}); n != 30 {
		t.Fatalf("%d ticks ran", n)
	}
	a.Dirty = false
	if len(collect(q, 0)) != 0 || a.Dirty {
		t.Fatal("a run without room for ticks changed a chunk")
	}
	if n := len(collect(q, 1000)); n != 70 || len(q.due) != 0 || len(b.FluidTicks) != 0 {
		t.Fatalf("%d ticks left", n)
	}
}

func TestPartialChunksDoNotTick(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := w.Dim.NewColumn(geom.ChunkPos{})
	c.Status = Partial
	c.BlockTicks = []ScheduledTick{{Target: 1}}
	must(t, w.Add(c))
	if got := collect(&w.BlockTicks, 10); len(got) != 0 || len(c.BlockTicks) != 1 {
		t.Fatalf("%d ticks ran", len(got))
	}
}

func TestLoadedTicksComeFirst(t *testing.T) {
	w, _ := testWorld(t, 24)
	addColumn(t, w, 1, 0)
	w.Time = 5000
	q := &w.BlockTicks
	q.Schedule(geom.BlockPos{X: 16}, 1, 3, 0)
	c := w.Dim.NewColumn(geom.ChunkPos{})
	c.BlockTicks = []ScheduledTick{{Pos: geom.BlockPos{X: 1}, Target: 1, At: 3}, {Pos: geom.BlockPos{X: 2}, Target: 1, At: 3}, {Pos: geom.BlockPos{X: 3}, Target: 1, At: 1}}
	if c.Time() != 0 {
		t.Fatal("time of a detached column")
	}
	if err := w.Add(c); err != nil {
		t.Fatal(err)
	}
	if c.BlockTicks[0].At-c.Time() != 1 {
		t.Fatalf("delay is now %d", c.BlockTicks[0].At-c.Time())
	}
	w.Time += 3
	var order []int32
	for _, s := range collect(q, 10) {
		order = append(order, s.Pos.X)
	}
	if want := []int32{3, 1, 2, 16}; !slices.Equal(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
	q.Schedule(geom.BlockPos{X: 3}, 1, 0, 0)
	w.Remove(c.Pos)
	if got := collect(q, 10); len(got) != 0 {
		t.Fatal("ticks of a removed chunk ran")
	}
}

func TestTickDeadlines(t *testing.T) {
	w, _ := testWorld(t, 2)
	q := &w.FluidTicks
	for i := range int32(129) {
		c := w.Dim.NewColumn(geom.ChunkPos{X: i})
		// Ties across columns occur on load. They must enter the merge in
		// the same order even after changing the size of the directory.
		c.FluidTicks = []ScheduledTick{{Pos: geom.BlockPos{X: i * 16}, Target: 1, At: int64(i % 5)}}
		must(t, w.Add(c))
	}
	for _, x := range []int32{1, 26, 65, 90, 77} {
		w.Remove(geom.ChunkPos{X: x})
	}
	r := seeded(57, 30)
	for round := 0; len(q.due) != 0; round++ {
		w.Time = int64(r.IntN(8) - 2)
		var want, got []*Column
		for _, d := range q.due {
			if d.col.FluidTicks[0].At <= w.Time {
				want = append(want, d.col)
			}
		}
		q.Run(7, func(c *Column) bool {
			got = append(got, c)
			return (int(c.Pos.X)+round)%3 != 0
		}, func(s ScheduledTick) {
			if s.At > w.Time || (int(s.Pos.X/16)+round)%3 == 0 {
				t.Fatalf("unexpected tick %v on turn %d", s, round)
			}
		})
		if !slices.Equal(got, want) || round > 200 {
			t.Fatalf("turn %d examined %d columns, want %d in packed order", round, len(got), len(want))
		}
	}
}

func TestTickHeapAfterOrderedPrefix(t *testing.T) {
	w, _ := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	q := &w.BlockTicks
	var want []ScheduledTick
	for i := range int32(600) {
		s := ScheduledTick{Pos: geom.BlockPos{Y: i % 200, Z: i / 200}, Target: 7, At: int64(i), Seq: uint32(i)}
		if i >= 500 {
			s.At = int64(550 - i)
		}
		if !q.Schedule(s.Pos, s.Target, int32(s.At-w.Time), 0) {
			t.Fatal("could not schedule tick", i)
		}
		want = append(want, s)
		if i >= 100 && i < 500 {
			w.Time = int64(i)
			if ran := collect(q, 1); len(ran) != 1 || ran[0] != want[0] {
				t.Fatalf("tick %d ran %v, want %v", i, ran, want[0])
			}
			want = want[1:]
		}
	}
	before := slices.Clone(c.BlockTicks)
	slices.SortFunc(want, byTime)
	if !slices.Equal(c.TicksForSave(c.BlockTicks), want) || !slices.Equal(c.BlockTicks, before) {
		t.Fatal("saving lost tick order or mutated the live heap")
	}
	w.Time = 1000
	if got := collect(q, 1000); !slices.Equal(got, want) {
		t.Fatal("heap did not drain in deadline order")
	}
	if !q.Schedule(want[0].Pos, 7, 0, 0) || len(collect(q, 1)) != 1 {
		t.Fatal("could not reuse an empty queue")
	}
}

func TestTicksAgainstModel(t *testing.T) {
	w, _ := testWorld(t, 24)
	for x := range int32(3) {
		addColumn(t, w, x, 0)
	}
	type waiting struct {
		ScheduledTick
		n int
	}
	r := seeded(11, 11)
	q := &w.BlockTicks
	*q.order = ^uint32(0) - 500
	var model []waiting
	n := 0
	for range 400 {
		w.Time++
		for range r.IntN(60) {
			p := geom.BlockPos{X: r.Int32N(48), Y: r.Int32N(3), Z: r.Int32N(4)}
			target, delay, priority := registry.ID(r.IntN(2)), r.Int32N(12), int8(r.IntN(7)-3)
			known := slices.ContainsFunc(model, func(m waiting) bool { return m.Pos == p && m.Target == target })
			if q.Waiting(p, target) != known || q.Schedule(p, target, delay, priority) == known {
				t.Fatalf("duplicate check of %v", p)
			}
			if !known {
				model = append(model, waiting{ScheduledTick{Pos: p, Target: target, At: w.Time + int64(delay), Priority: priority}, n})
				n++
			}
		}
		slices.SortFunc(model, func(a, b waiting) int {
			return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.n, b.n))
		})
		due := 0
		for due < len(model) && model[due].At <= w.Time {
			due++
		}
		got := collect(q, 1<<16)
		if len(got) != due {
			t.Fatalf("%d ticks ran, want %d", len(got), due)
		}
		for i, s := range got {
			if m := model[i]; s.Pos != m.Pos || s.Target != m.Target || s.At != m.At {
				t.Fatalf("tick %d is %v, want %v", i, s, m)
			}
		}
		model = slices.Delete(model, 0, due)
	}
}

func BenchmarkTicks(b *testing.B) {
	w, _ := testWorld(b, 24)
	for x := range int32(8) {
		addColumn(b, w, x, 0)
	}
	r := seeded(12, 12)
	pos := make([]geom.BlockPos, 4000)
	for i := range pos {
		pos[i] = geom.BlockPos{X: r.Int32N(128), Y: r.Int32N(100), Z: r.Int32N(16)}
	}
	b.ReportAllocs()
	for n := 0; b.Loop(); n++ {
		p := pos[n%len(pos)]
		w.FluidTicks.Schedule(p, 1, 5, 0)
		if n%400 == 399 {
			w.Time++
			w.FluidTicks.Run(1<<16, always, func(ScheduledTick) {})
		}
	}
}

// TestRunning compares many ticks at once with a plain search.
func TestRunning(t *testing.T) {
	w, _ := testWorld(t, 24)
	for x := range int32(3) {
		addColumn(t, w, x, 0)
	}
	q := &w.BlockTicks
	place := func(i int) (geom.BlockPos, registry.ID) {
		return geom.BlockPos{X: int32(i % 48), Y: int32(i / 48 % 7), Z: int32(i / 336)}, registry.ID(i % 3)
	}
	for round := range 40 {
		all := 1 + round*37%900
		for i := range all {
			p, id := place(i * 7 % 2000)
			q.Schedule(p, id, 1, int8(i%3))
		}
		w.Time++
		left := map[tickKey]bool{}
		for c := range w.All() {
			for _, s := range c.BlockTicks {
				left[tickKey{s.Pos, s.Target}] = true
			}
		}
		n := 0
		q.Run(1<<20, always, func(s ScheduledTick) {
			delete(left, tickKey{s.Pos, s.Target})
			if n++; n < round%5*20 { // nobody asks before
				return
			}
			for i := n; i < n+5; i++ {
				p, id := place(i * 7 % 2000)
				if got := q.Running(p, id); got != left[tickKey{p, id}] {
					t.Fatalf("round %d, tick %d: %v is running: %v", round, n, p, got)
				}
			}
		})
		if p, id := place(0); q.Running(p, id) {
			t.Fatal("something runs after the end")
		}
	}
}
