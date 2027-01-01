package game

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"net/netip"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/race"
)

// meter is a codec that keeps nothing but the number of messages and the last place that a player was put to.
type meter struct {
	port.Codec
	messages atomic.Int64
	place    atomic.Pointer[out.Position]
}

func (m *meter) Append(dst []byte, message out.Message) ([]byte, error) {
	m.messages.Add(1)
	if p, ok := message.(*out.Position); ok {
		m.place.Store(&out.Position{ID: p.ID, Pos: p.Pos, Rot: p.Rot})
	}
	return append(dst, 0, 0, 0, 0), nil
}

func (m *meter) AppendChunk(dst []byte, _ *world.Column) ([]byte, error) {
	m.messages.Add(1)
	return append(dst, 0, 0, 0, 0), nil
}

// forgetful is a store that keeps nothing, so that only the server can hold on to who has left.
type forgetful struct{}

func (forgetful) Load(context.Context, [16]byte) (*nbt.Compound, error) { return nil, nil }
func (forgetful) Save(context.Context, [16]byte, *nbt.Compound) error   { return nil }
func (forgetful) Names(context.Context) (map[[16]byte]string, error)    { return nil, nil }

// frugal is a game whose costs are measured.
type frugal struct {
	*rig
	meter *meter
	dice  *rand.Rand
}

func measured(t *testing.T, players int) *frugal {
	t.Helper()
	if race.Enabled {
		t.Skip("the race detector needs memory of its own")
	}
	d := newDisk(testData())
	d.haste = 1000
	f := &frugal{meter: &meter{}, dice: rand.New(rand.NewPCG(1, 2))}
	f.rig = start(t, d, func(o *Options) {
		f.meter.Codec = o.Codec
		o.Codec, o.Players, o.Sessions.Max = f.meter, forgetful{}, players
		o.Sessions.Autosave, o.SaveEvery = 0, 0
		o.Encode = func(m out.Message) ([]byte, error) { return f.meter.Append(nil, m) }
	})
	return f
}

// enter lets somebody in whose messages are thrown away.
func (f *frugal) enter(i int) *roamer {
	f.Helper()
	w := &roamer{link: &sink{full: true, Link: fake.Link{Num: uint32(i + 1), Addr: netip.AddrPortFrom(netip.MustParseAddr("192.0.2.1"), uint16(i+1))}}, heading: f.dice.Float64() * 2 * math.Pi}
	who := port.Profile{ID: idOf(fmt.Sprint("Bot", i)), Name: fmt.Sprint("Bot", i)}
	if a, err := f.Door().Admit(f.Context(), port.LoginAttempt{Profile: who, Remote: w.link.Addr}); err != nil || !a.OK {
		f.Fatalf("%s is not let in: %+v, %v", who.Name, a, err)
	}
	var err error
	if w.inbox, err = f.Door().Join(f.Context(), w.link, port.Player{Profile: who, Settings: in.Settings{ViewDistance: 3, SkinParts: 127}}); err != nil {
		f.Fatal(err)
	}
	at := f.meter.place.Load()
	w.pos = at.Pos
	w.push(f.T, in.TeleportDone{ID: at.ID, Pos: at.Pos, Rot: at.Rot}, in.Loaded{}, in.BatchDone{ChunksPerTick: 64})
	return w
}

// pass lets ticks go by.
func (f *frugal) pass(ticks uint64) {
	engine := f.server.Engine()
	for from := engine.Stats().Ticks; engine.Stats().Ticks < from+ticks; {
		time.Sleep(time.Millisecond)
	}
}

// cost returns what each tick allocates and sends.
func (f *frugal) cost(ticks uint64) (objects, bytes, messages float64) {
	f.Helper()
	var before, after runtime.MemStats
	var from, to uint64
	f.do(func() {
		runtime.ReadMemStats(&before)
		from = f.server.Engine().Stats().Ticks
		f.meter.messages.Store(0)
	})
	f.pass(ticks)
	f.do(func() {
		messages = float64(f.meter.messages.Load())
		to = f.server.Engine().Stats().Ticks
		runtime.ReadMemStats(&after)
	})
	n := float64(to - from)
	return float64(after.Mallocs-before.Mallocs) / n, float64(after.TotalAlloc-before.TotalAlloc) / n, messages / n
}

// heap returns the memory that is in use once everything has settled.
func (f *frugal) heap() float64 {
	least := uint64(math.MaxUint64)
	for range 5 {
		var m runtime.MemStats
		f.pass(100)
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&m)
		least = min(least, m.HeapAlloc)
	}
	return float64(least)
}

// walk lets everybody go around in 48x48 blocks, one step in each tick.
func (f *frugal) walk(list []*roamer) {
	f.do(func() {
		f.server.Engine().AddInput(system{"walkers", func(*tick.Tick) {
			for _, w := range list {
				if f.dice.IntN(20) == 0 {
					w.heading += f.dice.Float64()*2 - 1
				}
				to := geom.Vec3{X: w.pos.X + math.Cos(w.heading)*0.2, Y: w.pos.Y, Z: w.pos.Z + math.Sin(w.heading)*0.2}
				if to.X < -16 || to.Z < -16 || to.X >= 32 || to.Z >= 32 {
					w.heading += math.Pi / 2
				} else {
					w.pos = to
				}
				w.push(f.T, in.Move{Pos: w.pos, Rot: geom.Rot{Yaw: float32(w.heading * 180 / math.Pi)}, HasPos: true, HasRot: true, OnGround: true}, in.TickEnd{})
			}
		}})
	})
}

// most fails when something costs more than it may.
func (f *frugal) most(what string, got, limit float64) {
	f.Helper()
	f.Logf("%-40s %8.0f, limit %8.0f", what, got, limit)
	if got > limit {
		f.Errorf("%s: %.0f, more than %.0f", what, got, limit)
	}
}

// TestBudgets plays a small game and counts what it costs, in things that are the same on every machine. The limits leave some room above what
// it was when they were set. Whoever needs more has to say so here.
func TestBudgets(t *testing.T) {
	const players, pigs = 40, 200
	f := measured(t, players)
	f.pass(100)
	objects, bytes, _ := f.cost(500)
	f.most("objects per tick without players", objects, 2)
	f.most("bytes per tick without players", bytes, 200)
	before := f.heap()
	var list []*roamer
	for i := range players {
		list = append(list, f.enter(i))
	}
	f.pass(300)
	f.most("bytes for each player, with the land around", (f.heap()-before)/players, 70_000)
	objects, bytes, messages := f.cost(500)
	f.most("objects per tick, all stand", objects, 2)
	f.most("bytes per tick, all stand", bytes, 200)
	f.most("messages per tick, all stand", messages, 2)
	f.walk(list)
	f.pass(100)
	objects, bytes, messages = f.cost(500) // one object for each step is the message of the client
	f.most("objects per tick, all walk", objects, 1.5*players)
	f.most("bytes per tick, all walk", bytes, 100*players)
	f.most("messages per tick, all walk", messages, 1.5*players)
	before = f.heap()
	f.do(func() {
		for range pigs {
			at := geom.Vec3{X: f.dice.Float64()*40 - 12, Y: 0, Z: f.dice.Float64()*40 - 12}
			if f.entities.Spawn(f.main().level, f.data.ID("minecraft:entity_type", "minecraft:pig"), at, entities.ByPlugin) == nil {
				t.Error("a pig does not appear")
			}
		}
	})
	f.pass(100)
	f.most("bytes for each pig", (f.heap()-before)/pigs, 8000)
	objects, bytes, messages = f.cost(500)
	f.most("objects per tick, all walk among pigs", objects, 1.5*players)
	f.most("bytes per tick, all walk among pigs", bytes, 100*players)
	f.most("messages per tick, all walk among pigs", messages, 2*players)
	f.do(func() {
		if n := f.sessions.Online(); n != players {
			t.Errorf("%d of %d players are left", n, players)
		}
	})
}

// TestNobodyLeavesAnythingBehind lets a thousand people come and go, each of whom is new.
func TestNobodyLeavesAnythingBehind(t *testing.T) {
	const usual, more = 100, 1000
	f := measured(t, 20)
	come := func(from, n int) {
		for i := from; i < from+n; i++ {
			f.enter(i).inbox.Closed(nil)
		}
		f.until("everybody to leave", func() (gone bool) { f.do(func() { gone = f.sessions.Online() == 0 }); return gone })
	}
	come(0, usual)
	before, routines := f.heap(), runtime.NumGoroutine()
	come(usual, more)
	f.most("bytes that somebody leaves behind", (f.heap()-before)/more, 1000)
	f.most("goroutines after everybody has left", float64(runtime.NumGoroutine()-routines), 5)
}
