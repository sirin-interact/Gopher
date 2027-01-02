package chunks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// attic is a disk with chunks of older versions, which somebody else has to upgrade.
type attic struct {
	*disk
	old      map[geom.ChunkPos]bool
	parallel int
	upgrade  func(context.Context) error
}

func (a *attic) Parallel() int { return a.parallel }

func (a *attic) Begin(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, *port.Later, error) {
	if !a.old[p] {
		c, mobs, err := a.disk.Load(ctx, d, p)
		return c, mobs, nil, err
	}
	return nil, nil, &port.Later{Wait: a.upgrade, Finish: func() (*world.Column, []*nbt.Compound, error) {
		c, mobs, err := a.disk.Load(ctx, d, p)
		if c != nil {
			c.Dirty = true
		}
		return c, mobs, err
	}}, nil
}

// withAttic keeps old chunks around the origin.
func withAttic(radius int32, upgrade func(context.Context) error) (*attic, func(*fixture)) {
	a := &attic{old: map[geom.ChunkPos]bool{}, parallel: 4, upgrade: upgrade}
	around(at(0, 0), radius, func(p geom.ChunkPos, _ int) { a.old[p] = true })
	return a, func(f *fixture) { a.disk, f.store, f.workers = f.disk, a, 1 }
}

// fillAttic saves chunks with a stone in them.
func (f *fixture) fillAttic(a *attic) {
	f.t.Helper()
	for p := range a.old {
		c, _, err := f.generator.Generate(f.t.Context(), f.levels[0].Dim, p)
		must(f.t, err)
		c.Set(p.X<<4, 0, p.Z<<4, stone)
		must(f.t, a.disk.Save(f.t.Context(), []*world.Image{world.NewImage(c, nil)}))
		c.Release()
	}
}

func upgraded(l *tick.Level, p geom.ChunkPos) bool {
	s, ok := l.Blocks.Get(geom.BlockPos{X: p.X << 4, Z: p.Z << 4})
	return ok && s == stone
}

// TestUpgradesDoNotDelaySaving has a single worker for everything, and upgrades that take for ever.
func TestUpgradesDoNotDelaySaving(t *testing.T) {
	gate := make(chan struct{})
	a, prepare := withAttic(3, func(ctx context.Context) error {
		select {
		case <-gate:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	f := bare(t, prepare)
	f.fillAttic(a)
	l := f.level(0)
	f.Ticket(l, at(0, 0), 3, -1)
	f.until("upgrades are under way", func() bool {
		f.loads.mu.Lock()
		defer f.loads.mu.Unlock()
		return f.loads.renewal.busy == 4 && len(f.loads.renewal.queue) == 45
	})
	f.Ticket(l, at(20, 0), 1, 0)
	f.until("other chunks are loaded", func() bool { return f.allIn(at(20, 0), 1) })
	l.Blocks.Set(geom.BlockPos{X: 20 << 4}, stone)
	must(t, f.save())
	if im := f.disk.image(l.Dim.Key, at(20, 0)); im == nil || stateIn(im, 20<<4, 0, 0) != stone {
		t.Error("nothing was saved")
	}
	close(gate)
	f.until("the old chunks", func() bool { return f.allIn(at(0, 0), 3) })
	if !upgraded(l, at(3, 3)) || f.heard.count("load 3 3 false") != 1 {
		t.Error("the old chunk was replaced")
	}
	before := f.disk.rank(at(0, 0))
	must(t, f.save())
	if f.disk.rank(at(0, 0)) == before {
		t.Error("an upgraded chunk was not saved, so it has to be upgraded every time")
	}
}

func TestSomebodyWaitsForAnOldChunk(t *testing.T) {
	a, prepare := withAttic(1, func(context.Context) error { return nil })
	f := bare(t, prepare)
	f.fillAttic(a)
	c, err := f.Load(t.Context(), f.level(0), at(1, 1), false)
	must(t, err)
	if c.Get(16, 0, 16) != stone {
		t.Error("it is another chunk")
	}
	peeked := make(chan error, 1)
	go func() {
		c, err := f.Peek(t.Context(), f.level(0), at(-1, 0), false)
		if err == nil {
			if c.Get(-16, 0, 0) != stone || !c.LightValid {
				err = errors.New("it is another chunk")
			}
			c.Release()
		}
		peeked <- err
	}()
	f.until("the reader has it", func() bool { f.engine.Serve(); return len(peeked) == 1 })
	must(t, <-peeked)
}

// TestOldChunksThatWereNeverFinished go from the one who upgrades to the one who makes chunks.
func TestOldChunksThatWereNeverFinished(t *testing.T) {
	_, attic := withAttic(1, func(context.Context) error { return nil })
	r, remote := withRemote(2, nil)
	f := bare(t, func(f *fixture) { remote(f); attic(f) })
	f.disk.begun[at(0, 0)] = true
	f.Ticket(f.level(0), at(0, 0), 0, -1)
	f.until("finished", func() bool { return f.in(at(0, 0)) })
	if made := r.made(); !slices.Equal(made, []geom.ChunkPos{at(0, 0)}) || f.heard.count("load 0 0 true") != 1 {
		t.Errorf("made %v, heard %v", made, f.heard.lines)
	}
}

// TestNobodyToAsk: without Java there are finished chunks and one line in the log, however many other chunks somebody wants.
func TestNobodyToAsk(t *testing.T) {
	down := errors.New("Java 25 or newer is needed")
	a, attic := withAttic(2, nil)
	bad := &switchable{}
	f := bare(t, func(f *fixture) {
		attic(f)
		bad.Generator = f.generator
		f.generator = &remote{Generator: bad, parallel: 4}
	})
	a.upgrade = func(context.Context) error { return bad.failure() }
	f.fillAttic(a)
	l := f.level(0)
	must(t, f.disk.Save(t.Context(), []*world.Image{imageOf(t, f, at(4, 0))}))
	bad.set(port.Unavailable{Reason: down})
	f.Ticket(l, at(0, 0), 4, 2)
	f.until("everything else has failed", func() bool { return f.failed.len() == 80 })
	f.ticks(2*retryAfter + 10)
	if !f.in(at(4, 0)) || l.Blocks.(*world.World).Len() != 1 {
		t.Error("the finished chunk cannot be played")
	}
	if n := f.log.count("has to wait"); n != 1 || f.log.count(down.Error()) != 1 {
		t.Errorf("it is said %d times: %q", n, f.log.lines)
	}
	f.until("nobody is asked", func() bool { return f.loading == 0 })
	bad.set(nil)
	f.until("the retry", func() bool { return f.allIn(at(0, 0), 4) })
	if !upgraded(l, at(2, 2)) || f.log.count("Land can be made again") != 1 {
		t.Errorf("the log is %q", f.log.lines)
	}
}

func TestReasonsAreQuotedOnce(t *testing.T) {
	a, attic := withAttic(2, nil)
	f := bare(t, attic)
	f.fillAttic(a)
	turn := 0
	a.parallel = 1
	a.upgrade = func(context.Context) error { turn++; return fmt.Errorf("there is no fixer %d", turn%2) }
	f.Ticket(f.level(0), at(0, 0), 2, -1)
	f.until("failures", func() bool { return f.failed.len() == 25 })
	if n := f.log.count("minecraft:overworld misses chunks for now"); n != 2 {
		t.Errorf("the log is %q", f.log.lines)
	}
}

func TestSettling(t *testing.T) {
	type call struct {
		tick   uint64
		places []geom.BlockPos
	}
	var calls []call
	f := bare(t)
	f.opt.Settle = func(l *tick.Level, places []geom.BlockPos) { calls = append(calls, call{f.now, places}) }
	marks := nbt.NewList(nbt.ListKind)
	for i := range 8 {
		marks.Append(nbt.NewList(nbt.Short))
		if i == 1 {
			marks.Items[1].(*nbt.List).Append(int16(0x321))
			marks.Items[1].(*nbt.List).Append(int16(0xF0F))
		}
	}
	plain := f.levels[0].generator
	f.levels[0].generator = generatorFunc(func(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
		c, mobs, err := plain.Generate(ctx, d, p)
		if c != nil && p == at(-1, 0) {
			c.Extra = nbt.NewCompound().Put("PostProcessing", marks)
		}
		return c, mobs, err
	})
	l := f.level(0)
	first := f.Ticket(l, at(-2, 0), 1, -1)
	f.until("some chunks", func() bool { return f.allIn(at(-2, 0), 1) })
	f.ticks(3)
	if len(calls) != 0 {
		t.Fatal("the chunk was settled although one beside it is missing")
	}
	f.Ticket(l, at(-1, 0), 1, 0)
	f.until("the others", func() bool { return f.allIn(at(-1, 0), 1) })
	f.ticks(3)
	want := []geom.BlockPos{{X: -15, Y: -46, Z: 3}, {X: -1, Y: -48, Z: 15}}
	if len(calls) != 1 || !slices.Equal(calls[0].places, want) {
		t.Fatalf("got %+v", calls)
	}
	first.Release()
	if c := l.Blocks.Column(at(-1, 0)); c.Extra.Has("PostProcessing") || !c.Dirty {
		t.Error("the chunk would be settled again after the next start")
	}
}

type generatorFunc func(context.Context, *world.Dimension, geom.ChunkPos) (*world.Column, []*nbt.Compound, error)

func (g generatorFunc) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	return g(ctx, d, p)
}

func TestSettlingKeepsToItsTime(t *testing.T) {
	f := bare(t)
	settled := 0
	f.opt.Settle = func(*tick.Level, []geom.BlockPos) { settled++; time.Sleep(5 * settleBudget) }
	for i := range int32(5) {
		c := &chunk{pos: at(i, 0), state: loaded, near: 9, column: f.levels[0].Dim.NewColumn(at(i, 0))}
		f.levels[0].chunks[c.pos] = c
		f.Service.raw.push(spot{f.levels[0], c.pos})
	}
	for want := 1; want <= 5; want++ {
		if f.startTick(&tick.Tick{}); settled != want {
			t.Fatalf("%d chunks after %d ticks", settled, want)
		}
	}
	clear(f.levels[0].chunks)
}

// TestNobodyWaitsForEveryLateChunk is about loops over chunks while nobody makes any.
func TestNobodyWaitsForEveryLateChunk(t *testing.T) {
	gate := make(chan struct{})
	_, prepare := withRemote(4, func() { <-gate })
	f := bare(t, prepare)
	l := f.level(0)
	load := func(p geom.ChunkPos) (time.Duration, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		start := time.Now()
		_, err := f.Load(ctx, l, p, true)
		return time.Since(start), err
	}
	if _, err := load(at(0, 0)); !errors.Is(err, ErrLate) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if f.log.count("waited for chunk 0 0 of minecraft:overworld") != 1 || f.log.count("goes on without chunk 0 0") != 1 {
		t.Errorf("log: %q", f.log.lines)
	}
	if took, err := load(at(1, 0)); !errors.Is(err, ErrLate) || took > 3*time.Second {
		t.Errorf("the second chunk: %v after %v", err, took)
	}
	must(t, f.disk.Save(t.Context(), []*world.Image{imageOf(t, f, at(20, 0))}))
	if _, err := load(at(20, 0)); err != nil {
		t.Errorf("a saved chunk: %v", err)
	}
	close(gate)
	if _, err := load(at(2, 0)); err != nil {
		t.Error(err)
	}
	if f.overdue != [2]bool{} {
		t.Errorf("still late: %v", f.overdue)
	}
}
