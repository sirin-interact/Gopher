package tick

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// testPool claims items with an atomic counter, like the real pool, but parks between phases.
type testPool struct {
	n     int
	next  atomic.Int64
	items int64
	f     func(worker, item int)
	start []chan struct{}
	busy  sync.WaitGroup
	wakes atomic.Int64
	fault atomic.Pointer[workerPanic]
}

type workerPanic struct{ value any }

func newPool(t testing.TB, workers int) *testPool {
	p := &testPool{n: workers, start: make([]chan struct{}, workers)}
	for w := 1; w < workers; w++ {
		p.start[w] = make(chan struct{}, 1)
		go func() {
			for range p.start[w] {
				p.work(w)
				p.busy.Done()
			}
		}()
	}
	t.Cleanup(func() {
		for _, c := range p.start[1:] {
			close(c)
		}
	})
	return p
}

func (p *testPool) Workers() int { return p.n }
func (p *testPool) Wake()        { p.wakes.Add(1) }

func (p *testPool) Do(items int, f func(worker, item int)) {
	p.items, p.f = int64(items), f
	p.next.Store(0)
	p.busy.Add(p.n - 1)
	for _, c := range p.start[1:] {
		c <- struct{}{}
	}
	p.work(0)
	p.busy.Wait()
	if f := p.fault.Swap(nil); f != nil {
		panic(f)
	}
}

func (p *testPool) work(w int) {
	defer func() {
		if v := recover(); v != nil {
			p.fault.Store(&workerPanic{v})
		}
	}()
	for i := p.next.Add(1) - 1; i < p.items; i = p.next.Add(1) - 1 {
		p.f(w, int(i))
	}
}

type testSlots struct {
	world.Slots
	reclaimed int
}

func (s *testSlots) Reclaim() { s.reclaimed++ }

type testEngine struct {
	*Engine
	testPlugins *fake.Plugins
	testSlots   *testSlots
	testPool    *testPool
	testLog     testLog
	players     atomic.Int32
}

type testLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *testLog) add(format string, args []any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}
func (l *testLog) Infof(format string, args ...any)  { l.add(format, args) }
func (l *testLog) Warnf(format string, args ...any)  { l.add(format, args) }
func (l *testLog) Errorf(format string, args ...any) { l.add(format, args) }

func newEngine(t testing.TB, workers int) *testEngine {
	plugins := &fake.Plugins{}
	e := newEngineWith(t, workers, plugins)
	e.testPlugins = plugins
	return e
}

func newEngineWith(t testing.TB, workers int, plugins port.Plugins) *testEngine {
	te := &testEngine{testSlots: &testSlots{}, testPool: newPool(t, workers)}
	te.Engine = New(Options{
		Clock:   Clock{Now: preciseNow, Pause: runtime.Gosched},
		Pool:    te.testPool,
		Plugins: plugins,
		Slots:   te.testSlots,
		Online:  func() int { return int(te.players.Load()) },
		Log:     &te.testLog,
	})
	te.period = time.Millisecond
	te.Bind()
	return te
}

// start runs the loop and returns a function that stops it and waits.
func (e *testEngine) start(t testing.TB) (stop func()) {
	done := make(chan error, 1)
	running := make(chan struct{})
	e.Post(func() { close(running) })
	go func() { done <- e.Run(t.Context()) }()
	<-running
	return sync.OnceFunc(func() {
		e.Stop("test over")
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the loop did not stop")
		}
	})
}

func receive[T any](t testing.TB, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("timeout: %s", what)
		panic("unreachable")
	}
}

type serialFunc struct {
	name string
	run  func(*Tick)
}

func (s serialFunc) Name() string { return s.name }
func (s serialFunc) Run(t *Tick)  { s.run(t) }

type parallelFunc struct {
	name    string
	regions func(*Tick, []RegionKey) []RegionKey
	compute func(t *Tick, w int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent
}

func (p parallelFunc) Name() string { return p.name }
func (p parallelFunc) Regions(t *Tick, dst []RegionKey) []RegionKey {
	return p.regions(t, dst)
}
func (p parallelFunc) Compute(t *Tick, w int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
	return p.compute(t, w, r, chunks, dst)
}

type batchFunc struct {
	name  string
	items func(*Tick) int
	run   func(t *Tick, w, item int)
}

func (b batchFunc) Name() string             { return b.name }
func (b batchFunc) Items(t *Tick) int        { return b.items(t) }
func (b batchFunc) Run(t *Tick, w, item int) { b.run(t, w, item) }

const gridHeight = 16

// grid is a square world of side x side chunks, one section high. Chunks do not share memory.
type grid struct {
	side   int32
	chunks [][16 * 16 * gridHeight]uint16
}

func newGrid(side int32) *grid {
	return &grid{side: side, chunks: make([][16 * 16 * gridHeight]uint16, side*side)}
}

func (g *grid) at(p geom.BlockPos) *uint16 {
	c := p.Chunk()
	if c.X < 0 || c.Z < 0 || c.X >= g.side || c.Z >= g.side || p.Y < 0 || p.Y >= gridHeight {
		return nil
	}
	return &g.chunks[c.Z*g.side+c.X][p.Y<<8|(p.Z&15)<<4|p.X&15]
}

func (g *grid) Get(p geom.BlockPos) (registry.State, bool) {
	b := g.at(p)
	if b == nil {
		return 0, false
	}
	return registry.State(*b), true
}

func (g *grid) Set(p geom.BlockPos, s registry.State) (registry.State, bool) {
	b := g.at(p)
	if b == nil {
		return 0, false
	}
	old := *b
	*b = uint16(s)
	return registry.State(old), true
}

func (g *grid) Column(geom.ChunkPos) *world.Column { return nil }

func (g *grid) regions(_ *Tick, dst []RegionKey) []RegionKey {
	for z := range g.side >> RegionShift {
		for x := range g.side >> RegionShift {
			dst = append(dst, RegionKey{X: x, Z: z})
		}
	}
	return dst
}

type store struct {
	entity.Store
	list  map[entity.ID]*entity.Entity
	moved []entity.ID
}

func (s *store) ByID(id entity.ID) *entity.Entity { return s.list[id] }
func (s *store) Moved(e *entity.Entity)           { s.moved = append(s.moved, e.ID) }

var spun atomic.Uint32

// spinHint stands in for the pause instruction and does not enter the scheduler.
func spinHint() { spun.Load() }
