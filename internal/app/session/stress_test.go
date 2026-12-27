package session

import (
	"context"
	"fmt"
	"math/rand/v2"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// TestConnectionsComeAndGo has few names on many connections that give up, get kicked and fight for the same player.
func TestConnectionsComeAndGo(t *testing.T) {
	pool := work.NewPool(4)
	defer pool.Close()
	var engine *tick.Engine
	r := newRig(t, func(o *Options) {
		engine = tick.New(tick.Options{Clock: tick.Clock{Now: clock.Now, Pause: runtime.Gosched}, Pool: pool, Plugins: &fake.Plugins{}, Slots: noSlots{},
			Online: func() int { return 1 }, Log: &testLog{}})
		o.Loop = engine
	})
	engine.AddLevel(r.game.level)
	engine.AddInput(r.Service)
	for _, b := range r.batches {
		engine.AddPublish(b)
	}
	engine.AddSerial(stopwatch{func() {
		switch n := rand.IntN(40); {
		case n == 0:
			r.Accept(false)
			r.Accept(true)
		case n == 1:
			r.Disconnect(text.Plain("everybody out"))
		case n < 6 && r.Online() > 0:
			r.Service.players[rand.IntN(r.Online())].Kick(text.Plain("you"))
		case n < 10 && r.Online() > 1:
			a, b := r.Service.players[rand.IntN(r.Online())], r.Service.players[rand.IntN(r.Online())]
			a.Hide(b.Body())
		}
	}})
	before := runtime.NumGoroutine()
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { defer close(ended); engine.Run(ctx) }()

	var joined, refused atomic.Int32
	connect := func(random *rand.Rand, id uint32) {
		limited, cancel := context.WithTimeout(ctx, time.Duration(random.IntN(400))*time.Millisecond)
		defer cancel()
		link := &fake.Link{Num: id, Addr: (&wire{id: id}).Remote()}
		a := port.LoginAttempt{Profile: profile(fmt.Sprint("Player", random.IntN(12))), Remote: link.Addr}
		if v, err := r.Admit(limited, a); err != nil || !v.OK {
			refused.Add(1)
			return
		}
		inbox, err := r.Join(limited, link, port.Player{Profile: a.Profile, Settings: in.Settings{ViewDistance: 3}})
		if err != nil {
			refused.Add(1)
			return
		}
		joined.Add(1)
		for range random.IntN(8) {
			pushed := inbox.Push(in.TeleportDone{ID: 1, Pos: geom.Vec3{X: 8, Y: 64, Z: 8}})
			inbox.Push(in.Loaded{})
			inbox.Push(in.Move{Pos: geom.Vec3{X: 8 + random.Float64()*8, Y: 64, Z: 8}, HasPos: true})
			inbox.Push(in.BatchDone{ChunksPerTick: 20})
			inbox.Push(in.Chat{Text: "hello"})
			inbox.Push(in.Suggest{Line: "/x"})
			inbox.Push(in.Ping{})
			if inbox.Push(in.TickEnd{}); pushed != nil {
				break
			}
			time.Sleep(time.Duration(random.IntN(60)) * time.Millisecond)
		}
		inbox.Closed(nil)
	}
	var connections sync.WaitGroup
	end := time.Now().Add(3 * time.Second)
	for i := range uint32(40) {
		connections.Go(func() {
			random := rand.New(rand.NewPCG(uint64(i), 1))
			for id := i; time.Now().Before(end); id += 40 {
				connect(random, id)
			}
		})
	}
	connections.Wait()
	settled := func() (empty bool) {
		engine.Ask(ctx, func() { empty = r.Online() == 0 })
		return empty
	}
	waitFor(t, "the last player to leave", settled)
	time.Sleep(2 * tick.Period)
	stop()
	<-ended
	if joined.Load() == 0 || refused.Load() == 0 {
		t.Errorf("%d joined, %d refused", joined.Load(), refused.Load())
	}
	waitFor(t, "the last errand", func() bool { return runtime.NumGoroutine() <= before })
	r.passes.mu.Lock()
	clear(r.passes.list) // of those who were admitted and did not come
	r.passes.mu.Unlock()
	r.checkEmpty()
	t.Logf("%d joined, %d were refused or gave up", joined.Load(), refused.Load())
}

type noSlots struct{ world.Slots }

func (noSlots) Reclaim() {}
