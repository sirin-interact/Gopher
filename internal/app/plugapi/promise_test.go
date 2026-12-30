package plugapi

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// The tests here are the promises that plugins rely on. What a handler does is a function of the test.

func TestHandlerWaitsForAnotherThread(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var got Loc
	r.host.On(event.KindPlayerItemHeld, func(event.Event) {
		done := make(chan struct{})
		go func() {
			r.engine.TryReenter(func() { got, _ = r.api.Async().EntityLoc(c.id); close(done) })
		}()
		if err := r.engine.Wait(r.Context(), done); err != nil {
			t.Error(err)
		}
	})
	r.do(func() {
		if !r.api.Holding(bodyOf(r.sessions.ByName("Steve")), 3) || got.X != 8.5 {
			t.Errorf("the other thread got %+v", got)
		}
	})
}

func TestHandlerLoadsAChunk(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	at := geom.BlockPos{X: 22 << 4, Y: -1}
	r.host.On(event.KindPlayerItemHeld, func(event.Event) {
		r.host.note("before")
		if s, err := r.api.Core().BlockGet(0, at); err != nil || s != r.state("minecraft:stone") {
			t.Errorf("the block is %d, %v", s, err)
		}
		r.host.note("after")
	})
	r.host.On(event.KindChunkLoad, func(e event.Event) {
		if x := e.(*event.ChunkLoad); x.X != 22 {
			return
		}
		if ok, _ := r.api.Core().WorldLoaded(0, 22, 0); !ok {
			t.Error("a chunk is announced before it is there")
		}
		r.host.note("load")
	})
	r.do(func() {
		r.host.log = nil
		r.api.Holding(bodyOf(r.api.peers.find(c.id).Player), 1)
		if want := []string{"before", "load", "after"}; !slices.Equal(r.host.log, want) {
			t.Errorf("order %q, want %q", r.host.log, want)
		}
	})
}

// TestUnloadedEntity keeps an entity over the unload of its chunk.
func TestUnloadedEntity(t *testing.T) {
	r := newRig(t)
	var cow int32
	r.host.track("unload", event.KindChunkUnload)
	r.do(func() {
		core := r.api.Core()
		if _, err := core.WorldChunk(0, 33, 0, true); err != nil {
			t.Fatal(err)
		}
		cow = r.spawnCow(r.here(33*16+1, 1, 1))
		hidden, err := r.api.make(r.here(33*16+2, 1, 1), r.typeOf("cow"), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.entities.Enter(hidden, r.levels[0]); err != nil {
			t.Fatal(err)
		}
		if ok, _ := core.WorldChunk(0, 33, 0, false); !ok {
			t.Error("the chunk stays")
		}
		if _, err := core.EntityInfo(cow); err != nil {
			t.Error("the entity goes inside of an op")
		}
	})
	r.heard("the goodbye", func() bool { return len(r.host.gone) > 0 })
	r.do(func() {
		if g := r.host.gone; len(g) != 1 || g[0].id != cow || g[0].why != WhyUnloaded || g[0].last.At.X != 33*16+1 || g[0].health != 10 || g[0].maxHealth != 10 {
			t.Errorf("the plugins, who know one of the two cows, heard %+v", g)
		}
		if i, j := slices.Index(r.host.log, "unload"), slices.Index(r.host.log, "gone unloaded"); i < 0 || j < i {
			t.Errorf("the entity went before the chunk: %q", r.host.log)
		}
		_, err := r.api.Core().EntityInfo(cow)
		r.wantErr("a cow that was unloaded", err, ErrGone)
	})
}

// TestGoodbyeComesFirst asks for an entity in the tick in which the game or a plugin has removed it: the plugins must have its
// last state by then.
func TestGoodbyeComesFirst(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		first, second := r.spawnCow(r.here(3, 1, 3)), r.spawnCow(r.here(4, 1, 3))
		r.levels[0].Ents.Remove(entity.ID(first), entity.Killed)
		if len(r.host.gone) != 0 {
			t.Error("the goodbye came early")
		}
		_, err := core.EntityLoc(first)
		if !errors.Is(err, ErrGone) || len(r.host.gone) != 1 || r.host.gone[0].last.At.X != 3 {
			t.Errorf("%v, the plugins heard %+v", err, r.host.gone)
		}
		if err := core.EntityRemove(second); err != nil || len(r.host.gone) != 2 || r.host.gone[1].last.At.X != 4 {
			t.Errorf("%v, the plugins heard %+v", err, r.host.gone)
		}
	})
	r.ticks(2)
	r.do(func() {
		if n := len(r.host.gone); n != 2 {
			t.Errorf("%d goodbyes", n)
		}
	})
}

// TestNewNumbersAreKnownFirst: an entity gets another number in another world. Plugins that meet it there have to know who it is.
func TestNewNumbersAreKnownFirst(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		met := 0
		r.host.On(event.KindEntityEnters, func(e event.Event) {
			met++
			now := e.(*event.EntityEnters).Info.ID
			if n := len(r.host.gone); n != 1 || r.host.gone[0].id != cow || r.host.gone[0].last.ID != now || now == cow {
				t.Errorf("%d became %d, the plugins heard %+v", cow, now, r.host.gone)
			}
		})
		if ok, err := core.EntityTeleport(cow, Loc{W: 1, X: 5, Y: 2, Z: 5}, "PLUGIN", 0); !ok || err != nil || met != 1 {
			t.Fatalf("teleport: %v, %v, met %d times", ok, err, met)
		}
		if err := core.EntityRemove(r.host.gone[0].last.ID); err != nil {
			t.Error(err)
		}
	})
	r.ticks(2)
	r.do(func() {
		if n := len(r.host.gone); n != 2 {
			t.Errorf("%d goodbyes", n)
		}
	})
}

// TestKeptPlayer keeps a player after the end of its session.
func TestKeptPlayer(t *testing.T) {
	r := newRig(t)
	r.host.On(event.KindAsyncPlayerPreLogin, func(event.Event) { r.host.note("prelogin") })
	r.host.track("login", event.KindPlayerLogin)
	r.host.track("join", event.KindPlayerJoin)
	r.host.On(event.KindPlayerQuit, func(e event.Event) {
		id := e.(*event.PlayerQuit).P
		r.host.note("quit")
		if list, _ := r.api.Core().WorldPlayers(0); !slices.Contains(list, id) {
			t.Error("a player who quits is not in the world")
		}
		if online, _ := r.api.Core().ServerOnline(); len(online) != 1 {
			t.Error("a player who quits is not online")
		}
	})
	r.host.log = nil
	first := r.join("Steve")
	first.inbox.Closed(nil)
	r.heard("the quit", func() bool { return len(r.host.gone) == 1 })
	second := r.join("Steve")
	r.do(func() {
		want := []string{"prelogin", "login", "player Steve", "join", "quit", "gone quit", "prelogin", "login", "player Steve", "join"}
		if !slices.Equal(r.host.log, want) {
			t.Errorf("order %q, want %q", r.host.log, want)
		}
		core := r.api.Core()
		_, err := core.EntityInfo(first.id)
		r.wantErr("the first Steve", err, ErrGone)
		r.wantErr("a message to the first Steve", core.PlayerMessage(first.id, text.Plain(""), false), ErrGone)
		r.wantErr("an item for the first Steve", core.PlayerSetInvItem(first.id, 0, r.stones(1)), ErrGone)
		if second.id == first.id {
			t.Error("the same number again")
		}
		if online, _ := core.ServerOnline(); len(online) != 1 || online[0].Base.ID != second.id || online[0].First == 0 || online[0].Last == 0 {
			t.Errorf("online %+v", online)
		}
	})
}

func TestMessagesKeepTheirOrder(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	c.forget()
	r.do(func() {
		_ = r.api.Core().PlayerMessage(c.id, text.Plain("first"), false)
		r.sessions.ByName("Steve").Viewer().Send(&out.HeldSlot{Slot: 2})
		_ = r.api.Core().PlayerMessage(c.id, text.Plain("last"), false)
	})
	list := c.read()
	if len(list) < 3 {
		t.Fatalf("%d messages", len(list))
	}
	if _, ok := list[1].(*out.HeldSlot); !ok || list[0].(*out.SystemChat).Text != text.Plain("first") {
		t.Errorf("order %+v", list[:3])
	}
}

// TestLostHost checks that nothing happens that plugins could have forbidden, and that nothing gets stuck.
func TestLostHost(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		r.host.lost = errors.New("the plugin host is gone")
		p := bodyOf(r.sessions.ByName("Steve"))
		screen := r.screen(c)
		cow, err := r.api.Core().WorldSpawn(r.here(3, 1, 3), r.typeOf("cow"), nil, "CUSTOM")
		if err != nil {
			t.Error(err)
		}
		for what, happens := range map[string]bool{
			"a hit":      r.entities.Hurt(p.Entity, r.entities.Damage("minecraft:cactus"), 1),
			"a new mode": r.entities.SetMode(p, 1),
			"a drop":     r.entities.Throw(p, r.stones(1)),
			"a new slot": r.api.Holding(p, 2),
			"a swap":     r.api.Swapping(p, new(item.Stack), new(item.Stack)),
			"a use":      r.api.Waving(p, false, false),
			"a click":    r.api.Windows(p).Clicking(screen.Window(), inventory.Click{Slot: 3}, 0),
			"a drag":     r.api.Windows(p).Dragging(screen.Window(), &inventory.Spread{}),
			"a teleport": r.sessions.ByName("Steve").Teleport(session.Place{Pos: geom.Vec3{X: 1, Y: 1, Z: 1}}, "PLUGIN"),
			"a new cow":  cow != nobody,
		} {
			if happens {
				t.Errorf("%s happens without the plugins", what)
			}
		}
		if err := r.api.Sessions().Chatting(context.Background(), r.sessions.ByName("Steve"), &session.Said{}); err == nil {
			t.Error("chat goes on without the plugins")
		}
	})
	if _, _, a := r.admit("Alex"); a.OK {
		t.Error("somebody gets in without the plugins")
	}
	c.push(in.RunCommand{Line: "say hi"}, in.Suggest{ID: 1, Line: "say "})
	r.ticks(2)
}

// TestReset checks that a new plugin host starts with nothing of the old one.
func TestReset(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		id, _ := core.InvCreate(9, noMenu, text.Plain(""))
		_ = core.BarCreate([16]byte{1}, text.Plain(""), 0, 0, 0)
		_, _ = core.WorldTickets(0, 41, 1, "Chunky", true)
		r.api.Reset()
		if _, err := core.InvInfo(id); err != ErrGone {
			t.Errorf("an inventory of the old host: %v", err)
		}
		if err := core.BarFree([16]byte{1}); err != nil || len(r.api.bars.list) != 0 {
			t.Error("a bar of the old host")
		}
		if r.held(geom.ChunkPos{X: 41, Z: 1}) {
			t.Error("a chunk is still held for a plugin that is gone")
		}
		if again, _ := core.InvCreate(9, noMenu, text.Plain("")); again == id {
			t.Error("a number is used again")
		}
	})
}
