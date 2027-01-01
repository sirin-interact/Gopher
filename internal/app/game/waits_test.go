package game

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var far = geom.BlockPos{X: 1600, Y: 4, Z: 1600} // where nobody is

// tap holds up what flows through it until it is open.
type tap struct {
	gate chan struct{}
	open func()
}

func newTap(t *testing.T) tap {
	gate := make(chan struct{})
	open := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(open)
	return tap{gate, open}
}

// slow has the disk wait for some chunks.
func (d *disk) slow(which func(key.Key, geom.ChunkPos) bool, wait func()) {
	d.chunks.mu.Lock()
	defer d.chunks.mu.Unlock()
	d.chunks.delay = func(name key.Key, p geom.ChunkPos) {
		if which(name, p) {
			wait()
		}
	}
}

func isFar(_ key.Key, p geom.ChunkPos) bool { return p == far.Chunk() }

// withFarHome has a player whose home is far away, in land that is on the disk.
func withFarHome(t *testing.T, wait func(), change func(*Game)) (*rig, *client, *person) {
	t.Helper()
	d := newDisk(testData())
	r := start(t, d, nil)
	r.do(func() {
		if _, err := r.chunks.Load(t.Context(), r.main().level, far.Chunk(), true); err != nil {
			t.Error(err)
		}
	})
	r.stop(server.ExitOK)
	d.slow(isFar, wait)
	r = start(t, d, nil)
	if change != nil {
		r.do(func() { change(r.Game) })
	}
	a := r.join("Alice")
	who := a.person()
	r.do(func() {
		who.body.Home = &entities.Home{Spot: entities.Spot{Dim: overworld, Pos: far}, Forced: true}
		r.entities.Kill(who.body.Entity)
	})
	return r, a, who
}

func (r *rig) lives(p *person) (alive bool) {
	r.Helper()
	r.do(func() { alive = p.alive() })
	return alive
}

func (c *client) hears(word string) bool {
	return has(c, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), word) })
}

func TestTheWorldGoesOnWhileAHomeIsLoaded(t *testing.T) {
	tap := newTap(t)
	r, a, who := withFarHome(t, func() { <-tap.gate }, nil)
	a.push(in.Respawn{}, in.Respawn{})
	a.wait(50)
	if r.lives(who) {
		t.Fatal("Alice is back before her home is there")
	}
	if !a.hears("multiplayer.downloadingTerrain") {
		t.Error("nobody has told Alice what she waits for")
	}
	tap.open()
	r.until("Alice at home", func() bool { return r.lives(who) })
	if at := a.at(); at.X < 1590 {
		t.Errorf("Alice comes back at %v", at)
	}
}

func TestTheDeadDoNotWaitForEver(t *testing.T) {
	tap := newTap(t)
	r, a, who := withFarHome(t, func() { <-tap.gate }, func(g *Game) { g.limits.home = 200 * time.Millisecond })
	a.push(in.Respawn{})
	r.until("Alice at the spawn", func() bool { return r.lives(who) })
	if at := a.at(); at.X > 100 || who.body.Home == nil || !a.hears("block.minecraft.spawn.not_valid") {
		t.Errorf("Alice comes back at %v with the home %v and heard %v", at, who.body.Home, kindsOf(a.got))
	}
	tap.open()
	a.wait(5)
	if n := len(r.returning); n != 0 {
		t.Errorf("%d people still wait", n)
	}
}

func kindsOf(list []out.Message) (said []string) {
	for _, m := range list {
		if m, ok := m.(*out.SystemChat); ok {
			said = append(said, plain(m.Text))
		}
	}
	return said
}

func TestTheDeadMayLeaveMeanwhile(t *testing.T) {
	tap := newTap(t)
	r, a, _ := withFarHome(t, func() { <-tap.gate }, nil)
	a.push(in.Respawn{})
	a.wait(3)
	a.inbox.Closed(nil)
	r.until("the end of Alice", func() bool { return len(r.sessions.Players()) == 0 })
	tap.open()
	r.until("the end of the wait", func() (over bool) {
		r.do(func() { over = len(r.returning) == 0 })
		return over
	})
}

// TestCommandsGiveUpOnSlowLand: a command block may summon something in every tick.
func TestCommandsGiveUpOnSlowLand(t *testing.T) {
	tap := newTap(t)
	d := newDisk(testData())
	d.slow(func(_ key.Key, p geom.ChunkPos) bool { return p.X >= 100 }, func() { <-tap.gate })
	r := start(t, d, nil)
	r.do(func() {
		r.limits.command = 1500 * time.Millisecond
		for i := range 3 {
			begin := time.Now()
			err := r.open(r.main().level, geom.Vec3{X: 1600 + 16*float64(i), Y: 5, Z: 1600})
			if !errors.Is(err, chunks.ErrLate) {
				t.Errorf("got %v", err)
			}
			if took := time.Since(begin); took > 10*time.Second {
				t.Errorf("everything stood still for %v", took)
			}
		}
	})
	tap.open()
	r.must("summon minecraft:cow 1600 5 1600")
}

func TestTheWorldGoesOnWhilePlayersAreSpread(t *testing.T) {
	tap := newTap(t)
	d := newDisk(testData())
	d.slow(func(_ key.Key, p geom.ChunkPos) bool { return p.X >= 80 }, func() { <-tap.gate })
	r := start(t, d, nil)
	a, b := r.join("Alice"), r.join("Bob")
	r.must("spreadplayers 1600 1600 10 100 false @a")
	a.wait(20)
	for _, c := range []*client{a, b} {
		if at := c.at(); at.X > 100 {
			t.Errorf("%s is at %v before the land is there", c.name, at)
		}
	}
	tap.open()
	for _, c := range []*client{a, b} {
		r.until("the way of "+c.name, func() bool { at := c.at(); return at.X > 1490 && at.X < 1710 && at.Y == 4 })
	}
}

// TestASlowDiskHoldsUpNobody saves while the disk does not answer, first during play and then at the end.
func TestASlowDiskHoldsUpNobody(t *testing.T) {
	tap := newTap(t)
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	d.chunks.mu.Lock()
	d.chunks.saves = func() { <-tap.gate }
	d.chunks.mu.Unlock()
	r.must("setblock 5 4 5 minecraft:stone")
	r.run("save-all flush")
	a.wait(40)
	a.inbox.Closed(nil)
	r.until("the end of Alice", func() bool { return len(r.sessions.Players()) == 0 })
	r.join("Alice").wait(5)
	r.server.Stop(server.Command)
	r.until("a word", func() bool { return r.log.count("Still saving") > 0 })
	tap.open()
	r.stop(server.ExitOK)
	if im := d.chunks.images[geom.ChunkPos{}]; im == nil {
		t.Error("the spawn is not saved")
	}
}

// newestVersion runs a test for what is the same in every version.
func newestVersion(t *testing.T, test func(*testing.T, *rig)) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		if !isNewest(t) {
			t.Skip("one version is enough")
		}
		test(t, r)
	})
}

// isNewest is for tests that eachRealVersion or the like has begun.
func isNewest(t *testing.T) bool {
	packs, _ := filepath.Glob(filepath.Join(os.Getenv("GOPHER_PACK_DIR"), "*.gvp"))
	return strings.HasSuffix(t.Name(), strings.TrimSuffix(filepath.Base(packs[len(packs)-1]), ".gvp"))
}

// TestTravellersAreTold covers both kinds of portals while the other side takes its time, and when nobody can make it.
func TestTravellersAreTold(t *testing.T) {
	newestVersion(t, func(t *testing.T, r *rig) {
		tap := newTap(t)
		r.disk.slow(func(name key.Key, _ geom.ChunkPos) bool { return name != overworld }, func() { <-tap.gate })
		a, b := r.join("Alice"), r.join("Bob")
		alice, bob := a.person(), b.person()
		r.must("fill 3 1 3 7 6 7 minecraft:obsidian")
		r.must("fill 4 2 4 6 3 6 minecraft:lava")
		r.must("fill 4 4 4 6 5 6 minecraft:air")
		r.must("fill 4 6 4 6 6 6 minecraft:end_portal")
		r.gate(14, 5, 4)
		r.must("gamemode survival Alice")
		r.must("gamemode survival Bob")
		r.do(func() { r.limits.passage = 4 * time.Second })
		r.must("tp Alice 5.5 6 5.5")
		a.confirm()
		r.must("tp Bob 15 5 4.5")
		b.confirm()
		for _, c := range []*client{a, b} {
			r.until("a word for "+c.name, func() bool { return c.hears("multiplayer.downloadingTerrain") })
			r.until("the end of the patience of "+c.name, func() bool { return c.hears(plain(lateLand)) })
		}
		a.confirm()
		a.wait(40)
		r.do(func() {
			if !alice.alive() || alice.body.Fire > 0 || alice.body.Body.Pos.Y < 6 || r.entities.Level(alice.body.Entity).Dim.Key != overworld {
				t.Errorf("Alice is at %v with %v health", alice.body.Body.Pos, alice.body.Health)
			}
		})
		tap.open()
		b.push(in.Move{Pos: geom.Vec3{X: 15, Y: 5, Z: 6.5}, HasPos: true}, in.TickEnd{})
		b.wait(coolPlayers + 5)
		b.push(in.Move{Pos: geom.Vec3{X: 15, Y: 5, Z: 4.5}, HasPos: true}, in.TickEnd{})
		r.until("Bob in the nether", func() (there bool) {
			r.do(func() { there = r.entities.Level(bob.body.Entity).Dim.Key == theNether })
			return there
		})
	})
}

// TestThingsShareASearch: whoever throws many things into a portal must not have the whole disk searched for each of them.
func TestThingsShareASearch(t *testing.T) {
	newestVersion(t, func(t *testing.T, r *rig) {
		var reads atomic.Int32
		tap := newTap(t)
		r.disk.slow(func(_ key.Key, p geom.ChunkPos) bool { return p.X >= 80 }, func() { <-tap.gate; reads.Add(1) })
		answers := 0
		seek := func() {
			for range 20 {
				r.search(r.main().level, far, 128, func(_ geom.BlockPos, ok bool, err error) {
					if answers++; ok || err != nil {
						t.Errorf("found %v, %v", ok, err)
					}
				})
			}
		}
		answered := func(n int) {
			r.until("the answers", func() (all bool) {
				r.do(func() { all = answers == n })
				return all
			})
		}
		r.do(seek)
		tap.open()
		answered(20)
		r.do(seek)
		answered(40)
		if n := reads.Load(); n > 17*17 {
			t.Errorf("%d chunks were read", n)
		}
	})
}

// TestTheWayHomeIsLoaded leaves the end while the bed is in land that nobody has loaded.
func TestTheWayHomeIsLoaded(t *testing.T) {
	newestVersion(t, func(t *testing.T, r *rig) {
		a := r.join("Alice")
		who := a.person()
		l := r.main().level
		r.do(func() {
			if _, err := r.chunks.Load(t.Context(), l, far.Chunk(), true); err != nil {
				t.Error(err)
			}
			r.chunks.Unload(l, far.Chunk())
			who.body.Home = &entities.Home{Spot: entities.Spot{Dim: overworld, Pos: far}, Forced: true}
			who.body.Kept().PutBool(savedCredits, true)
		})
		r.until("the land is gone", func() (gone bool) {
			r.do(func() { gone = l.Blocks.Column(far.Chunk()) == nil })
			return gone
		})
		end := r.landNamed(theEnd).level
		r.do(func() {
			r.entities.Teleport(who.body.Entity, entities.Place{Level: end, Pos: geom.Vec3{X: 0.5, Y: 5, Z: 0.5}}, byCommand)
		})
		a.confirm()
		r.do(func() {
			r.blocks.Set(end, geom.BlockPos{X: 0, Y: 5, Z: 0}, stateOf(r.data, "minecraft:end_portal"), true)
		})
		r.until("Alice at home", func() bool { return a.at().X > 1590 })
	})
}

// TestPluginsSendTravellersToNewLand has a plugin change where an end portal leads. Nobody is sent there before the land is there.
func TestPluginsSendTravellersToNewLand(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		tap := newTap(t)
		r.disk.slow(func(name key.Key, p geom.ChunkPos) bool { return name == overworld && p.X >= 80 }, func() { <-tap.gate })
		a := r.join("Alice")
		who := a.person()
		asked := hear(h, func(e *event.PlayerPortal) { e.To = event.Loc{X: 1600.5, Y: 4, Z: 1600.5} })
		r.must("setblock 4 4 4 minecraft:end_portal")
		r.must("tp Alice 4.5 4 4.5")
		a.confirm()
		r.until("the question to the plugin", func() (yes bool) {
			r.do(func() { yes = len(*asked) > 0 })
			return yes
		})
		r.until("a word for Alice", func() bool { return a.hears("multiplayer.downloadingTerrain") })
		r.do(func() {
			if at := who.body.Body.Pos; at.X > 100 || len(*asked) != 1 {
				t.Errorf("Alice is at %v before the land is there, and the plugin was asked %d times", at, len(*asked))
			}
		})
		tap.open()
		r.until("the far land", func() bool { return a.at().X > 1590 })
		a.confirm()
		a.wait(5)
		if at := a.at(); at.X != 1600.5 || at.Z != 1600.5 {
			t.Errorf("Alice arrives at %v", at)
		}
	})
}

type caller struct{ addr netip.AddrPort }

func (c caller) Remote() netip.AddrPort { return c.addr }
func (caller) Send(out.Message) error   { return nil }
func (caller) Close(text.Text)          {}

// TestNobodyJoinsWithoutLand has somebody come back to land that takes its time. A plugin that looks at it when he joins would stop everybody.
func TestNobodyJoinsWithoutLand(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	r.must("tp Alice 1600 5 1600")
	r.until("the land", func() (there bool) {
		r.do(func() { there = r.chunks.World(r.main().level).Column(far.Chunk()) != nil })
		return there
	})
	a.settle()
	r.stop(server.ExitOK)

	tap := newTap(t)
	d.slow(isFar, func() { <-tap.gate })
	r = start(t, d, nil)
	prepare := func(limit time.Duration) chan error {
		r.do(func() { r.limits.arrival = limit })
		who, addr := port.Profile{ID: idOf("Alice"), Name: "Alice"}, netip.MustParseAddrPort("192.0.2.1:1")
		if x, err := r.Door().Admit(r.Context(), port.LoginAttempt{Profile: who, Remote: addr}); err != nil || !x.OK {
			t.Fatalf("Alice is not let in: %+v, %v", x, err)
		}
		v, ready := r.Door().Receive(caller{addr}, false), make(chan error, 1)
		go func() {
			err := v.Prepare(r.Context(), port.Player{Profile: who, Settings: in.Settings{ViewDistance: 3}})
			v.Over(errors.New("gone"))
			ready <- err
		}()
		return ready
	}
	if err := <-prepare(100 * time.Millisecond); err != nil {
		t.Errorf("without the land she never gets in: %v", err)
	}
	ready := prepare(time.Minute)
	b := r.join("Bob")
	b.wait(10)
	select {
	case err := <-ready:
		t.Fatalf("Alice joins without land: %v", err)
	default:
	}
	tap.open()
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	r.do(func() {
		if r.chunks.World(r.main().level).Column(far.Chunk()) == nil {
			t.Error("the land is not there")
		}
	})
}

func TestForcedChunksAreThereAtOnce(t *testing.T) {
	d := newDisk(testData())
	d.slow(isFar, func() { time.Sleep(300 * time.Millisecond) })
	r := start(t, d, nil)
	r.must(fmt.Sprintf("forceload add %d %d", far.X, far.Z))
	if said := r.run(fmt.Sprintf("setblock %d 5 %d minecraft:stone", far.X, far.Z)); strings.Contains(said, "unloaded") || strings.Contains(said, "not loaded") {
		t.Errorf("the next command finds no chunk: %s", said)
	}
}
