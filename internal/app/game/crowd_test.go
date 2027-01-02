package game

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// sink is a connection that throws away what it gets once it has the first messages.
type sink struct {
	fake.Link
	full bool
}

func (l *sink) Queue(f *buf.Frame)                        { l.QueueOwn(f.B) }
func (l *sink) QueueChat(f *buf.Frame, _ *signed.Message) { l.QueueOwn(f.B) }
func (l *sink) QueueOwn(b []byte) {
	if !l.full {
		l.Link.QueueOwn(b)
	}
}

type roamer struct {
	inbox   port.Inbox
	link    *sink
	pos     geom.Vec3
	heading float64
}

func (w *roamer) push(t *testing.T, list ...in.Message) {
	for _, m := range list {
		if err := w.inbox.Push(m); err != nil {
			t.Error(err)
		}
	}
}

// enter lets all of them join, a few at a time.
func (r *rig) enter(list []*roamer, view int8) {
	var joining sync.WaitGroup
	for i, w := range list {
		w.link = &sink{Link: fake.Link{Num: uint32(i + 1), Addr: netip.AddrPortFrom(netip.MustParseAddr("192.0.2.1"), uint16(i+1))}}
		joining.Go(func() {
			who := port.Profile{ID: idOf(fmt.Sprint("Bot", i)), Name: fmt.Sprint("Bot", i)}
			a, err := r.Door().Admit(r.Context(), port.LoginAttempt{Profile: who, Remote: w.link.Addr})
			if err != nil || !a.OK {
				r.Errorf("%s is not let in: %+v, %v", who.Name, a, err)
				return
			}
			if w.inbox, err = r.Door().Join(r.Context(), w.link, port.Player{Profile: who, Settings: in.Settings{ViewDistance: view, SkinParts: 127}}); err != nil {
				r.Error(err)
			}
		})
		if i%20 == 19 {
			joining.Wait()
		}
	}
	if joining.Wait(); r.Failed() {
		r.FailNow()
	}
}

// station sends the i-th of them somewhere on the ground, where its client shows the world.
func (r *rig) station(w *roamer, i int, at geom.Vec3) *person {
	p := r.sessions.ByName(fmt.Sprint("Bot", i))
	w.pos = geom.Vec3{X: at.X, Y: p.Body().Body.Pos.Y, Z: at.Z}
	w.link.Take()
	p.Teleport(session.Place{Pos: w.pos}, "PLUGIN")
	r.arrives(w)
	return r.personOf(p.Body())
}

// arrives answers when the server has put somebody somewhere, and takes no notice of anything from then on.
func (r *rig) arrives(w *roamer) {
	for _, m := range r.tape.Read(w.link.Take()...) {
		if at, ok := m.(*out.Position); ok {
			w.push(r.T, in.TeleportDone{ID: at.ID, Pos: at.Pos, Rot: at.Rot}, in.Loaded{})
			w.link.full = true
		}
	}
}

// TestSpeedOfACrowd logs what the phases of a tick take while everybody walks around in 96x96 blocks. It needs GOPHER_PERF, which
// may be the number of players.
func TestSpeedOfACrowd(t *testing.T) {
	packs, _ := filepath.Glob(filepath.Join(os.Getenv("GOPHER_PACK_DIR"), "*.gvp"))
	if os.Getenv("GOPHER_PERF") == "" || len(packs) == 0 {
		t.Skip("GOPHER_PERF or GOPHER_PACK_DIR is not set")
	}
	players, _ := strconv.Atoi(os.Getenv("GOPHER_PERF"))
	players = max(players, 100)
	const haste, side, ticks = 5, 96, 3000
	pack := packs[len(packs)-1]
	data, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d", Layouts: codec.Layouts})
	if err != nil {
		t.Fatal(err)
	}
	d := newDisk(data)
	d.haste = haste
	r := start(t, d, func(o *Options) {
		o.Sessions = session.Settings{Max: players, View: 6, Simulation: 6, ChatLines: -1}
		world := o.World
		o.World = func(dim key.Key, name string) World {
			w := world(dim, name)
			w.Simulation = 6
			return w
		}
	})
	dice := rand.New(rand.NewPCG(1, 2))
	list := make([]*roamer, players)
	for i := range list {
		list[i] = &roamer{heading: dice.Float64() * 2 * math.Pi}
	}
	r.enter(list, 6)
	r.do(func() {
		for i, w := range list {
			r.station(w, i, geom.Vec3{X: dice.Float64() * side, Z: dice.Float64() * side})
		}
	})
	var spent time.Duration
	n := 0
	step := func(*tick.Tick) {
		begin := clock.Now()
		for _, w := range list {
			if dice.IntN(20) == 0 {
				w.heading += dice.Float64()*2 - 1
			}
			to := geom.Vec3{X: w.pos.X + math.Cos(w.heading)*0.2, Y: w.pos.Y, Z: w.pos.Z + math.Sin(w.heading)*0.2}
			if to.X < 0 || to.Z < 0 || to.X >= side || to.Z >= side {
				w.heading += math.Pi / 2
			} else {
				w.pos = to
			}
			w.push(t, in.Move{Pos: w.pos, Rot: geom.Rot{Yaw: float32(w.heading * 180 / math.Pi)}, HasPos: true, HasRot: true, OnGround: true}, in.BatchDone{ChunksPerTick: 64}, in.TickEnd{})
		}
		list[dice.IntN(len(list))].push(t, in.Chat{Text: "hello"})
		spent += clock.Now() - begin
		n++
	}
	r.do(func() { r.server.Engine().AddInput(system{"walkers", step}) })
	engine := r.server.Engine()
	wait := func(ticks int) {
		from := engine.Stats().Ticks
		for engine.Stats().Ticks < from+uint64(ticks) {
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait(200)
	r.do(func() { spent, n = 0, 0 })
	wait(ticks)
	r.do(func() {
		s := engine.Stats()
		mine := spent / time.Duration(n)
		if stayed := r.sessions.Online(); stayed != players {
			t.Errorf("%d of %d players are left", stayed, players)
		}
		t.Logf("%d players: input %v, commit %v, publish %v", players, s.Phase[tick.PhaseInput]/haste-mine, s.Phase[tick.PhaseCommit]/haste, s.Phase[tick.PhasePublish]/haste)
	})
}
