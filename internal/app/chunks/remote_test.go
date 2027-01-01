package chunks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func withRemote(parallel int, before func()) (*remote, func(*fixture)) {
	r := &remote{parallel: parallel, before: before}
	return r, func(f *fixture) { r.Generator, f.generator, f.workers = f.generator, r, 1 }
}

// bare has a level but no chunks, not even those of the spawn.
func bare(t *testing.T, prepare ...func(*fixture)) *fixture {
	t.Helper()
	f := newFixture(t, prepare...)
	f.Service.info = &f.info
	_, err := f.addLevel(f.info.Dimensions[0])
	must(t, err)
	return f
}

func TestRemoteGeneratorTakesNoWorker(t *testing.T) {
	gate := make(chan struct{})
	r, prepare := withRemote(3, func() { <-gate })
	f := bare(t, prepare)
	l := f.level(0)
	must(t, f.disk.Save(t.Context(), []*world.Image{imageOf(t, f, at(20, 0))}))
	hold := f.Ticket(l, at(0, 0), 2, -1)
	f.until("the generator is busy", func() bool { return len(r.made()) == 3 })
	f.Ticket(l, at(20, 0), 0, -1)
	f.until("a saved chunk is loaded meanwhile", func() bool { return f.in(at(20, 0)) })
	if n := len(r.made()); n != 3 {
		t.Errorf("%d chunks at once", n)
	}
	hold.Move(at(40, 40)) // nobody wants the others any more
	close(gate)
	f.until("loaded", func() bool { return f.allIn(at(40, 40), 2) })
	if n := len(r.made()); n != 3+25 {
		t.Errorf("%d chunks were made", n)
	}
	if r.atMost != 3 {
		t.Errorf("%d chunks at once", r.atMost)
	}
}

// halves makes the chunks east of 0 outside of this process and the others here.
type halves struct {
	*remote
	here port.Generator
}

func (*halves) Elsewhere(_ *world.Dimension, p geom.ChunkPos) bool { return p.X > 0 }

func (h *halves) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if h.Elsewhere(d, p) {
		return h.remote.Generate(ctx, d, p)
	}
	return h.here.Generate(ctx, d, p)
}

// TestMixedGeneratorMakesTheRestMeanwhile has the other process hang, which must not hold up the chunks that are made here with a single worker.
func TestMixedGeneratorMakesTheRestMeanwhile(t *testing.T) {
	gate := make(chan struct{})
	h := &halves{remote: &remote{parallel: 2, before: func() { <-gate }}}
	f := bare(t, func(f *fixture) { h.Generator, h.here, f.generator, f.workers = f.generator, f.generator, h, 1 })
	f.Ticket(f.level(0), at(0, 0), 2, -1)
	f.until("the other process is busy", func() bool { return len(h.made()) == 2 })
	f.until("the chunks of this process are there", func() bool { return f.in(at(0, 0)) && f.in(at(-2, -2)) && f.in(at(0, 2)) && f.in(at(-1, 2)) })
	if f.in(at(1, 0)) || f.in(at(2, 2)) {
		t.Error("the chunks of the other process are there although it hangs")
	}
	close(gate)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 2) })
	if n := len(h.made()); n != 10 || h.atMost != 2 {
		t.Errorf("the other process has made %d chunks, %d at once", n, h.atMost)
	}
}

func imageOf(t *testing.T, f *fixture, p geom.ChunkPos) *world.Image {
	t.Helper()
	flat, err := ParseFlat(f.data, "")
	must(t, err)
	c, _, err := flat.Generate(t.Context(), f.levels[0].Dim, p)
	must(t, err)
	defer c.Release()
	return world.NewImage(c, nil)
}

// unmade is the number of chunks that wait for the generator.
func (f *fixture) unmade() int {
	f.loads.mu.Lock()
	defer f.loads.mu.Unlock()
	return len(f.loads.making.queue)
}

func TestRemoteGeneratorMakesTheClosestFirst(t *testing.T) {
	gate := make(chan struct{})
	r, prepare := withRemote(1, func() { <-gate })
	f := bare(t, prepare)
	hold := f.Ticket(f.level(0), at(0, 0), 4, -1)
	f.until("everything waits for the generator", func() bool { return f.unmade() == 80 })
	hold.Move(at(3, 0))
	f.until("everything waits again", func() bool { return f.unmade() == 80 })
	close(gate)
	f.until("loaded", func() bool { return f.allIn(at(3, 0), 4) })
	last := int32(0)
	for _, p := range r.made()[1:] {
		distance := (p.X-3)*(p.X-3) + p.Z*p.Z
		if distance < last {
			t.Fatalf("%v came too late", p)
		}
		last = distance
	}
}

func TestSomebodyWhoWaitsIsServedFirst(t *testing.T) {
	gate := make(chan struct{})
	r, prepare := withRemote(1, func() { <-gate })
	f := bare(t, prepare)
	l := f.level(0)
	f.Ticket(l, at(0, 0), 1, -1)
	f.until("the generator is busy", func() bool { return f.unmade() == 8 && len(r.made()) == 1 })
	go func() {
		for len(r.made()) < 2 {
			time.Sleep(time.Millisecond)
		}
		close(gate)
	}()
	_, err := f.Load(t.Context(), l, at(1, 1), true)
	must(t, err)
	if made := r.made(); made[1] != at(1, 1) {
		t.Errorf("made %v", made)
	}
}

func TestBegunChunksAreFinished(t *testing.T) {
	for name, prepare := range map[string]func(*fixture){
		"local":  func(*fixture) {},
		"remote": func(f *fixture) { f.generator = &remote{Generator: f.generator, parallel: 2} },
	} {
		t.Run(name, func(t *testing.T) {
			f := open(t, prepare)
			l := f.level(0)
			f.disk.begun[at(1, 0)] = true
			if _, err := f.Load(t.Context(), l, at(1, 0), false); !errors.Is(err, ErrAbsent) {
				t.Fatalf("got %v", err)
			}
			f.Ticket(l, at(0, 0), 1, 0)
			f.until("loaded", func() bool { return f.allIn(at(0, 0), 1) })
			c := l.Blocks.Column(at(1, 0))
			if c.Status != world.Full || c.Get(16, -64, 0) == 0 || f.heard.count("load 1 0 true") != 1 {
				t.Fatal("the chunk was not finished or not announced as new")
			}
			must(t, f.save())
			if f.disk.image(l.Dim.Key, at(1, 0)) == nil {
				t.Fatal("the finished chunk was not saved")
			}
		})
	}
}

func TestBegunChunksStayWithoutAGenerator(t *testing.T) {
	f := bare(t, func(f *fixture) { f.refusal = errors.New("no terrain") })
	f.disk.begun[at(1, 0)] = true
	c, err := f.Load(t.Context(), f.level(0), at(1, 0), true)
	must(t, err)
	if c.Status != world.Partial {
		t.Fatal("the chunk was finished")
	}
}

func TestAPanicOfARemoteGeneratorIsReported(t *testing.T) {
	_, prepare := withRemote(1, func() { panic("broken") })
	f := bare(t, prepare)
	f.mayPanic.Store(1)
	if _, err := f.Load(t.Context(), f.level(0), at(0, 0), true); !errors.Is(err, errAborted) {
		t.Errorf("got %v", err)
	}
	f.until("the report", func() bool { return f.panics.Load() == 1 })
}

func TestReadersOfRemoteChunksTakeNoWorker(t *testing.T) {
	gate := make(chan struct{})
	r, prepare := withRemote(3, func() { <-gate })
	f := bare(t, prepare)
	l := f.level(0)
	must(t, f.disk.Save(t.Context(), []*world.Image{imageOf(t, f, at(20, 0))}))
	peeked := make(chan error, 1)
	go func() {
		c, err := f.Peek(t.Context(), l, at(0, 0), true)
		if err == nil {
			if c.Status != world.Full || !c.LightValid || c.Get(0, -64, 0) == 0 {
				err = errors.New("the chunk is not complete")
			}
			c.Release()
		}
		peeked <- err
	}()
	f.until("the generator is busy", func() bool { f.engine.Serve(); return len(r.made()) == 1 })
	f.Ticket(l, at(20, 0), 0, -1)
	free := false
	for end := time.Now().Add(5 * time.Second); !free && time.Now().Before(end); time.Sleep(time.Millisecond) {
		f.tick()
		free = f.in(at(20, 0))
	}
	close(gate)
	if !free {
		t.Error("no worker is left for a saved chunk")
	}
	must(t, <-peeked)
}

func TestAReaderOfARemoteChunkMayGiveUp(t *testing.T) {
	r, prepare := withRemote(3, nil)
	f := bare(t, prepare)
	ctx, cancel := context.WithCancel(t.Context())
	r.before = cancel
	peeked := make(chan error, 1)
	go func() {
		c, err := f.Peek(ctx, f.level(0), at(0, 0), true)
		if err == nil {
			c.Release()
		}
		peeked <- err
	}()
	f.until("somebody gives up", func() bool { f.engine.Serve(); return len(peeked) == 1 })
	if err := <-peeked; err != nil && !errors.Is(err, context.Canceled) { // the chunk may be ready at the same moment
		t.Errorf("got %v", err)
	}
}

func TestAPanicForAReaderIsReported(t *testing.T) {
	_, prepare := withRemote(1, func() { panic("broken") })
	f := bare(t, prepare)
	f.mayPanic.Store(1)
	peeked := make(chan error, 1)
	go func() {
		_, err := f.Peek(t.Context(), f.level(0), at(0, 0), true)
		peeked <- err
	}()
	f.until("the answer", func() bool { f.engine.Serve(); return len(peeked) == 1 })
	if err := <-peeked; !errors.Is(err, errAborted) {
		t.Errorf("got %v", err)
	}
	f.until("the report", func() bool { return f.panics.Load() == 1 })
}

func TestPlayersGetOnlySoManyNewChunks(t *testing.T) {
	r, prepare := withRemote(3, nil)
	f := bare(t, prepare)
	l := f.level(0)
	f.SetMakeRate(25)
	f.Ticket(l, at(100, 0), 2, -1)
	f.until("chunks for the server itself", func() bool { return f.allIn(at(100, 0), 2) })
	began := time.Now()
	f.Viewers(func(*tick.Level) int { return 1 }).View(1, l, at(0, 0), 4, 0, true)
	f.until("a few chunks", func() bool { return f.in(at(0, 0)) && f.in(at(1, 0)) })
	if n := len(r.made()) - 25; n > 40+int(25*time.Since(began).Seconds()) {
		t.Errorf("%d chunks after %v", n, time.Since(began))
	}
	f.until("all of them", func() bool { return f.allIn(at(0, 0), 4) })
	if took := time.Since(began); took < 1500*time.Millisecond { // one second in advance
		t.Errorf("81 chunks took %v", took)
	}
	f.SetMakeRate(0)
	f.Viewers(func(*tick.Level) int { return 1 }).View(2, l, at(50, 50), 4, 0, true)
	f.until("no limit", func() bool { return f.allIn(at(50, 50), 4) })
}
