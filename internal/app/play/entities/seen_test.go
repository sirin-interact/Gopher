package entities

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// watcher is a client that follows entities by nothing but the packets it gets.
type watcher struct {
	b     *lab
	tape  *publishtest.Tape
	link  *fake.Link
	steps []tick.Batch
	tick  tick.Tick
	seen  map[int32]*entity.Body

	before func(step int) // what plugins do meanwhile, or nil
}

func (w *watcher) AddPublish(s tick.Batch)                                   { w.steps = append(w.steps, s) }
func (*watcher) Flush(int, []port.Link)                                      {}
func (*watcher) Dispatch()                                                   {}
func (*watcher) Serve(context.Context, port.Door) error                      { return nil }
func (*watcher) Data(*entity.Entity) int32                                   { return 0 }
func (*watcher) Details(*entity.Entity, []out.Message) []out.Message         { return nil }
func (*watcher) View(uint32, *tick.Level, geom.ChunkPos, int32, int32, bool) {}
func (*watcher) Forget(uint32)                                               {}

func (b *lab) watch(p *Player) *watcher {
	w := &watcher{b: b, tape: &publishtest.Tape{}, link: &fake.Link{Num: 1}, seen: map[int32]*entity.Body{}}
	w.tick.Levels = []*tick.Level{b.level}
	all := publish.New(publish.Options{Data: b.data, Codec: w.tape, Framer: publishtest.Plain{}, Network: w, Looks: w, Chunks: w, Workers: 1})
	all.Attach(w)
	all.Add(w.link, p.Entity, 2).Enter(b.level)
	return w
}

// pass runs a tick and reads what the client is told about it.
func (w *watcher) pass(n int) {
	for range n {
		w.b.pass(1)
		w.tick.Number++
		for n, s := range w.steps {
			if w.before != nil {
				w.before(n)
			}
			for i := range s.Items(&w.tick) {
				s.Run(&w.tick, 0, i)
			}
			if s, ok := s.(tick.Settled); ok {
				s.Settle(&w.tick)
			}
		}
		for _, m := range w.tape.Read(w.link.Take()...) {
			w.take(m)
		}
	}
}

func (w *watcher) take(m out.Message) {
	switch m := m.(type) {
	case *out.Bundle:
		for _, one := range m.Items {
			w.take(one)
		}
	case *out.AddEntity:
		w.seen[m.ID] = &entity.Body{Pos: m.Pos, Rot: m.Rot, HeadYaw: m.HeadYaw}
	case *out.EntityMove:
		if b := w.seen[m.ID]; b != nil && m.HasPos {
			b.Pos = plus(b.Pos, geom.Vec3{X: float64(m.DX) / 4096, Y: float64(m.DY) / 4096, Z: float64(m.DZ) / 4096})
		}
	case *out.EntitySync:
		if b := w.seen[m.ID]; b != nil {
			b.Pos, b.OnGround = m.Pos, m.OnGround
		}
	case *out.EntityHead:
		if b := w.seen[m.ID]; b != nil {
			b.HeadYaw = m.Yaw
		}
	}
}

func (w *watcher) check(what string, e *entity.Entity, at geom.Vec3) {
	w.b.t.Helper()
	b := w.seen[int32(e.ID)]
	if b == nil {
		w.b.t.Fatalf("%s: nobody sees it", what)
	}
	equal(w.b.t, what+": where it is", e.Body.Pos, at)
	if math.Sqrt(between(b.Pos, at)) > 0.01 {
		w.b.t.Errorf("%s: a client sees it at %v, not at %v", what, b.Pos, at)
	}
	if turn := between180(b.HeadYaw - e.Body.HeadYaw); turn < -2 || turn > 2 {
		w.b.t.Errorf("%s: a client sees its head at %v, not at %v", what, b.HeadYaw, e.Body.HeadYaw)
	}
}

// TestClientsSeeShulkers compares what players are told about shulkers with where these are, before and after they teleport.
func TestClientsSeeShulkers(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 8.5, 64, 8.5)
		w := b.watch(p)
		for side := geom.Down; side <= geom.East; side++ {
			from, to := geom.BlockPos{Y: 70}, geom.BlockPos{X: 3, Y: 72, Z: 1}
			for _, at := range []geom.BlockPos{from, to} {
				wall := beside(at, side)
				b.blocks.Put(wall.X, wall.Y, wall.Z, "stone")
			}
			e, m := b.put("shulker", 0.5, 70, 0.5)
			w.pass(8)
			for still, was := 0, e.Body.HeadYaw; still < 4; still, was = still+1, e.Body.HeadYaw { // it may look around
				if w.pass(1); e.Body.HeadYaw != was {
					still = 0
				}
			}
			equal(t, "side", m.Nature.(*Shulker).Face, side)
			w.check(fmt.Sprint("new at side ", side), e, middle(from))
			b.aimAt(m, p.Entity)
			w.pass(30)
			if e.Body.HeadYaw == 0 {
				t.Error("it does not look at the player")
			}
			w.check(fmt.Sprint("open at side ", side), e, middle(from))
			b.Teleport(e, Place{Level: b.level, Pos: plus(middle(to), geom.Vec3{X: 0.2, Y: 0.4}), Rot: e.Body.Rot}, byItself)
			w.pass(8)
			w.check(fmt.Sprint("elsewhere at side ", side), e, middle(to))
			equal(t, "the block it is in", e.Body.Hold.Block, to)
			b.exit(e, entity.Discarded)
			for _, at := range []geom.BlockPos{from, to} {
				wall := beside(at, side)
				b.blocks.Put(wall.X, wall.Y, wall.Z, "air")
			}
		}
	})
}

// TestClientsSeeKnots has clients hear of the block that something hangs in, not of the place in there.
func TestClientsSeeKnots(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 8.5, 64, 8.5)
		w := b.watch(p)
		e := b.newKnot(b.Types.ID("minecraft:leash_knot"), geom.BlockPos{X: 2, Y: 64, Z: 1})
		b.enter(e, b.level)
		w.pass(2)
		seen := w.seen[int32(e.ID)]
		if seen == nil {
			t.Fatal("nobody sees it")
		}
		equal(t, "where a client sees it", seen.Pos, geom.Vec3{X: 2, Y: 64, Z: 1})
	})
}

// TestBedsSetWhileATickIsSentAreFound puts beds down after the beings had their turn, as event handlers and threads of plugins do.
func TestBedsSetWhileATickIsSentAreFound(t *testing.T) {
	b, _ := newRealLab(t, 2)
	p, _ := b.join("Anna", 8.5, 64, 8.5)
	w := b.watch(p)
	w.pass(1)
	for step, s := range w.steps {
		bed := geom.BlockPos{X: int32(step), Y: 64, Z: 12}
		w.before = func(n int) {
			if n == step {
				b.place(bed.X, bed.Y, bed.Z, bed.X, bed.Y, bed.Z, "white_bed[part=head]")
			}
		}
		w.pass(2)
		if _, ok := b.Places(b.level).At(bed); !ok {
			t.Errorf("nobody knows of a bed from before %q", s.Name())
		}
	}
}
