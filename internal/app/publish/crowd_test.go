package publish

import (
	"context"
	"fmt"
	"math"
	"net/netip"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// thin is a codec that costs nothing. Its messages are as long as a step of an entity, its chunks as long as a compressed one.
type thin struct{ publishtest.Tape }

var nothing [6000]byte

func (*thin) Append(dst []byte, _ out.Message) ([]byte, error) {
	return append(dst, nothing[:14]...), nil
}
func (*thin) AppendChunk(dst []byte, _ *world.Column) ([]byte, error) {
	return append(dst, nothing[:]...), nil
}

// wire collects the bytes of a tick like a connection does.
type wire struct {
	id   uint32
	tick []byte
}

func (l *wire) ID() uint32                                { return l.id }
func (l *wire) Remote() netip.AddrPort                    { return netip.AddrPort{} }
func (l *wire) Queue(f *buf.Frame)                        { l.QueueOwn(f.B) }
func (l *wire) QueueChat(f *buf.Frame, _ *signed.Message) { l.QueueOwn(f.B) }
func (l *wire) QueueOwn(b []byte)                         { l.tick = append(l.tick, b...) }
func (l *wire) Inject(b []byte)                           { l.QueueOwn(b) }
func (l *wire) Pending() int                              { return 0 }
func (l *wire) Close(text.Text)                           {}

type wires struct{}

func (wires) Serve(context.Context, port.Door) error { return nil }
func (wires) Dispatch()                              {}

func (wires) Flush(_ int, links []port.Link) {
	for _, l := range links {
		l := l.(*wire)
		l.tick = l.tick[:0]
	}
}

type crowd struct {
	*rig
	level   *tick.Level
	bodies  []*entity.Entity
	heading []float64
}

// newCrowd puts players into an area of 96x96 blocks and waits until they have their chunks.
func newCrowd(tb testing.TB, players, workers int) *crowd {
	tb.Helper()
	c := &crowd{rig: newRig(tb, workers, func(o *Options) {
		o.Codec, o.Network = &thin{}, wires{}
		o.Data.Entities[playerType].Interval = 2
	})}
	c.level = c.addLevel(24)
	c.loadAround(c.level, 18)
	for i := range players {
		e := c.spawn(c.level, playerType, c.rand.Float64()*96, c.rand.Float64()*96)
		v := c.Add(&wire{id: uint32(i)}, e, 10)
		v.Awake()
		v.Answered(64)
		v.Enter(c.level)
		c.bodies, c.heading = append(c.bodies, e), append(c.heading, c.rand.Float64()*2*math.Pi)
	}
	for range 400 {
		c.publish()
		done := true
		for _, v := range c.viewers {
			v.Answered(64)
			done = done && v.missing == 0
		}
		if done {
			return c
		}
	}
	tb.Fatal("the crowd still waits for chunks")
	return nil
}

// walk moves everybody at walking speed inside the area. A third also turns the head.
func (c *crowd) walk() {
	const step = 4.317 / ticksPerSecond
	for i, e := range c.bodies {
		if c.rand.IntN(20) == 0 {
			c.heading[i] += c.rand.Float64()*2 - 1
		}
		to := geom.Vec3{X: e.Body.Pos.X + math.Cos(c.heading[i])*step, Y: e.Body.Pos.Y, Z: e.Body.Pos.Z + math.Sin(c.heading[i])*step}
		if to.X < 0 || to.Z < 0 || to.X >= 96 || to.Z >= 96 {
			c.heading[i] += math.Pi / 2
			continue
		}
		e.Body.Pos = to
		e.Body.Rot.Yaw = float32(c.heading[i] * 180 / math.Pi)
		if i%3 == int(c.tick.Number)%3 {
			e.Body.HeadYaw = e.Body.Rot.Yaw
		}
		c.level.Ents.Moved(e)
	}
}

func TestPublishDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	c := newCrowd(t, 200, 4)
	cow := c.spawn(c.level, cowType, 50, 50)
	sound := &out.Sound{}
	tick := func() {
		n := float64(c.tick.Number)
		for i, e := range c.bodies {
			// everybody runs around the middle of a chunk
			at := e.Body.Pos.Chunk()
			e.Body.Pos.X, e.Body.Pos.Z = float64(at.X)*16+8+5*math.Sin(n/7+float64(i)), float64(at.Z)*16+8+5*math.Cos(n/7+float64(i))
			e.Body.Rot.Yaw, e.Body.HeadYaw = float32(n*5), float32(n*-5)
			c.Nearby(c.level, e.Body.Pos, 16, e.ID, sound)
		}
		cow.Body.OnGround = !cow.Body.OnGround
		cow.Body.Vel.Y = math.Sin(n)
		for i := range int32(5) {
			c.level.Blocks.Set(geom.BlockPos{X: 20 + i*i, Y: 5, Z: 20}, registry.State(1+int(n)%2))
		}
		c.publish()
	}
	for range 200 {
		tick()
	}
	if n := testing.AllocsPerRun(200, tick); n != 0 {
		t.Errorf("%v allocations per tick", n)
	}
}

func BenchmarkCrowd(b *testing.B) {
	c := newCrowd(b, 1000, 6)
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		c.walk()
		b.StartTimer()
		c.publish()
	}
}

// BenchmarkSearch is the first step of publishing for players who are far from each other, with a few animals around each.
func BenchmarkSearch(b *testing.B) {
	for _, players := range []int{100, 500} {
		b.Run(fmt.Sprint(players), func(b *testing.B) {
			r := newRig(b, 6, func(o *Options) { o.Codec, o.Network = &thin{}, wires{} })
			l := r.index(r.addLevel(1))
			var bodies []*entity.Entity
			for i := range players {
				x, z := float64(i%25)*400, float64(i/25)*400
				e := r.spawn(l, playerType, x, z)
				bodies = append(bodies, e)
				r.Add(&wire{id: uint32(i)}, e, 10).Enter(l)
				for range 20 {
					r.spawn(l, cowType, x+r.rand.Float64()*100-50, z+r.rand.Float64()*100-50)
				}
			}
			r.publish()
			search := r.steps[0]
			b.ReportAllocs()
			for b.Loop() {
				r.tick.Number++
				if n := search.items(&r.tick); n > 0 {
					r.pool.Do(n, r.pool.Workers(), search.run)
				}
			}
		})
	}
}

// BenchmarkSpread has players far from each other, so that nothing is shared.
func BenchmarkSpread(b *testing.B) {
	r := newRig(b, 6, func(o *Options) { o.Codec, o.Network = &thin{}, wires{} })
	l := r.index(r.addLevel(1))
	var bodies []*entity.Entity
	for i := range 100 {
		x, z := float64(i%10)*400, float64(i/10)*400
		e := r.spawn(l, playerType, x, z)
		bodies = append(bodies, e)
		r.Add(&wire{id: uint32(i)}, e, 10).Enter(l)
		for range 20 {
			r.spawn(l, cowType, x+r.rand.Float64()*100-50, z+r.rand.Float64()*100-50)
		}
	}
	r.publish()
	b.ReportAllocs()
	for b.Loop() {
		for _, e := range bodies {
			e.Body.Rot.Yaw++
		}
		r.publish()
	}
}
