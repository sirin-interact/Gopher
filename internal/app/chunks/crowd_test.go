package chunks

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net/netip"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// sketch is a codec whose messages are as long as a step of an entity, and its chunks as long as a compressed one.
type sketch struct{ publishtest.Tape }

var nothing [6000]byte

func (*sketch) Append(dst []byte, _ out.Message) ([]byte, error) {
	return append(dst, nothing[:14]...), nil
}
func (*sketch) AppendChunk(dst []byte, _ *world.Column) ([]byte, error) {
	return append(dst, nothing[:]...), nil
}

type plain struct{}

func (plain) Data(*entity.Entity) int32                                 { return 0 }
func (plain) Details(_ *entity.Entity, dst []out.Message) []out.Message { return dst }

// socket collects the bytes of a tick.
type socket struct {
	port.Link
	id   uint32
	tick []byte
}

func (l *socket) ID() uint32                                { return l.id }
func (l *socket) Remote() netip.AddrPort                    { return netip.AddrPort{} }
func (l *socket) Queue(f *buf.Frame)                        { l.QueueOwn(f.B) }
func (l *socket) QueueChat(f *buf.Frame, _ *signed.Message) { l.QueueOwn(f.B) }
func (l *socket) QueueOwn(b []byte)                         { l.tick = append(l.tick, b...) }
func (l *socket) Pending() int                              { return 0 }
func (l *socket) Close(text.Text)                           {}

type sockets struct{ port.Network }

func (sockets) Dispatch() {}
func (sockets) Flush(_ int, links []port.Link) {
	for _, l := range links {
		l := l.(*socket)
		l.tick = l.tick[:0]
	}
}

// deserted land has nobody but the players.
type deserted struct{ *mobs }

func (deserted) Freeze(*tick.Level, geom.ChunkPos) []*nbt.Compound { return nil }
func (deserted) Unload(*tick.Level, geom.ChunkPos) []*nbt.Compound { return nil }

type batches []tick.Batch

func (b *batches) AddPublish(x tick.Batch) { *b = append(*b, x) }

// walkers are groups of 20 players, 300 blocks apart, who walk around on flat land.
type walkers struct {
	*fixture
	*publish.Publisher
	steps   batches
	crew    *work.PhasePool
	tick    tick.Tick
	random  *rand.Rand
	store   *entity.Index
	bodies  []*entity.Entity
	views   []*publish.Viewer
	heading []float64
	took    [4]time.Duration // by the steps of the publish phase, in all
}

func newWalkers(tb testing.TB, players, workers int) *walkers {
	w := &walkers{crew: work.NewPool(workers), random: rand.New(rand.NewPCG(1, 2)), heading: make([]float64, players)}
	tb.Cleanup(w.crew.Close)
	w.fixture = open(tb, func(f *fixture) { f.workers, f.memory = workers, int64(players)<<20+512<<20 })
	l := w.level(0)
	w.store = entity.NewIndex(l.Dim.Key)
	l.Ents, w.fixture.opt.Entities = w.store, deserted{w.mobs}
	w.data.Entities = []registry.EntityType{{Key: "minecraft:player", TrackRange: 32, Interval: 2}}
	w.tick.Levels = []*tick.Level{l}
	w.Publisher = publish.New(publish.Options{Data: w.data, Codec: &sketch{}, Framer: publishtest.Plain{}, Network: sockets{}, Looks: plain{},
		Chunks: w.Viewers(func(*tick.Level) int { return 10 }), Workers: workers, Log: w.log})
	w.Publisher.Attach(&w.steps)
	for i := range players {
		e := &entity.Entity{ID: entity.ID(i + 1), UUID: entity.UUID{byte(i), byte(i >> 8), 1}}
		e.Body.Pos = w.home(i).Plus(geom.Vec3{X: w.random.Float64() * 40, Z: w.random.Float64() * 40})
		w.store.Add(e)
		v := w.Add(&socket{id: uint32(i)}, e, 10)
		v.Awake()
		v.Enter(l)
		w.bodies, w.views = append(w.bodies, e), append(w.views, v)
	}
	w.until("the land", func() bool { return w.step(false) })
	return w
}

func (w *walkers) home(i int) geom.Vec3 {
	side := int(math.Ceil(math.Sqrt(float64(len(w.heading)) / 20)))
	return geom.Vec3{X: float64(i/20%side) * 300, Y: 64, Z: float64(i/20/side) * 300}
}

// step reports whether everybody has all chunks.
func (w *walkers) step(walk bool) bool {
	for i, e := range w.bodies {
		if !walk {
			break
		}
		if w.random.IntN(40) == 0 {
			to := w.home(i).Minus(e.Body.Pos)
			w.heading[i] = math.Atan2(to.Z+20, to.X+20) + w.random.Float64()*3 - 1.5
		}
		e.Body.Pos.X += math.Cos(w.heading[i]) * 0.216
		e.Body.Pos.Z += math.Sin(w.heading[i]) * 0.216
		w.store.Moved(e)
	}
	w.tick.Number++
	w.fixture.tick(func() {
		for i, s := range w.steps {
			begun := clock.Now()
			if n := s.Items(&w.tick); n > 0 {
				w.crew.Do(n, w.crew.Workers(), func(worker, item int) { s.Run(&w.tick, worker, item) })
			}
			s.(tick.Settled).Settle(&w.tick)
			w.took[i] += clock.Now() - begun
		}
	})
	whole := true
	for i, v := range w.views {
		v.Answered(64)
		at := w.bodies[i].Body.Pos.Chunk()
		whole = whole && v.Has(at) && v.Has(geom.ChunkPos{X: at.X - 10, Z: at.Z}) && v.Has(geom.ChunkPos{X: at.X + 7, Z: at.Z + 7}) && v.Has(geom.ChunkPos{X: at.X, Z: at.Z + 10})
	}
	return whole
}

// TestWalkers is mostly for the race detector, because workers ask for chunks while others send them.
func TestWalkers(t *testing.T) {
	w := newWalkers(t, 60, 4)
	for range 150 {
		w.step(true)
	}
	w.until("the rest of the land", func() bool { return w.step(false) })
	for _, v := range w.views {
		w.Remove(v)
	}
	w.bodies, w.views = nil, nil
	w.until("nobody needs it any more", func() bool { w.step(false); return len(w.fixture.levels[0].chunks) == 0 })
}

// BenchmarkWalkers is the publish phase of a crowd that is far from each other.
func BenchmarkWalkers(b *testing.B) {
	for _, players := range []int{20, 400, 3000} {
		w := newWalkers(b, players, 12)
		for range 200 {
			w.step(true)
		}
		b.Run(fmt.Sprint(players), func(b *testing.B) {
			w.took = [4]time.Duration{}
			for b.Loop() {
				w.step(true)
			}
			all := time.Duration(0)
			for i, name := range []string{"scan", "encode", "send", "finish"} {
				b.ReportMetric(float64(w.took[i].Microseconds())/float64(b.N), "us/"+name)
				all += w.took[i]
			}
			b.ReportMetric(float64(all.Microseconds())/float64(b.N), "us/publish")
			b.ReportMetric(0, "ns/op")
		})
	}
}
