package client_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

func TestWalk(t *testing.T) { eachVersion(t, testWalk) }

func testWalk(t *testing.T, o mini.Options) {
	join := serve(t, o)
	walker, watcher := mustJoin(t, join, "Walker"), mustJoin(t, join, "Watcher")
	start := time.Now()
	if err := walker.WalkTo(soon(t), 5.5, -3.5); err != nil {
		t.Fatal(err)
	}
	at := walker.Position()
	if math.Hypot(at.X-5.5, at.Z+3.5) > 0.5 || at.Y != mini.Ground {
		t.Errorf("arrived at %v", at)
	}
	if took, least := time.Since(start), 1200*time.Millisecond; took < least {
		t.Errorf("walked 6.4 blocks in %v", took)
	}
	if !eventually(func() bool {
		seen := watcher.Entities()
		return len(seen) == 1 && seen[0].Type == "minecraft:player" && seen[0].Name == "Walker" && math.Hypot(seen[0].Pos.X-at.X, seen[0].Pos.Z-at.Z) < 0.01
	}) {
		t.Errorf("the other bot sees %v, not a player at %v", watcher.Entities(), at)
	}
}

func TestWalkOverObstacles(t *testing.T) {
	b := mustJoin(t, serve(t, mini.Options{Threshold: 256}), "Steve")
	if err := b.Give(0, "minecraft:stone", 64); err != nil {
		t.Fatal(err)
	}
	wall := func(x, height int32) {
		for z := int32(-1); z <= 1; z++ {
			for y := int32(mini.Ground - 1); y < mini.Ground-1+height; y++ {
				if _, err := b.Place(soon(t), geom.BlockPos{X: x, Y: y, Z: z}, geom.Up); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	wall(-2, 1)
	if err := b.WalkTo(soon(t), -4.5, 0.5); err != nil {
		t.Errorf("one block in the way: %v", err)
	}
	wall(-7, 2)
	if err := b.WalkTo(soon(t), -9.5, 0.5); !errors.Is(err, client.ErrStuck) {
		t.Errorf("two blocks in the way: %v", err)
	}
	if err := b.Err(); err != nil {
		t.Error(err)
	}
}

func TestBuild(t *testing.T) { eachVersion(t, testBuild) }

func testBuild(t *testing.T, o mini.Options) {
	for _, survival := range []bool{false, true} {
		o.Survival = survival
		b := mustJoin(t, serve(t, o), "Steve")
		if err := b.Give(1, "minecraft:dirt", 3); (err == nil) == survival {
			t.Errorf("survival %v: a gift ended with %v", survival, err)
		}
		if !survival {
			if err := b.Hold(1); err != nil {
				t.Fatal(err)
			}
		}
		floor := geom.BlockPos{X: 1, Y: mini.Ground - 1, Z: 1}
		above := geom.BlockPos{X: 1, Y: mini.Ground, Z: 1}
		if s, err := b.Place(soon(t), floor, geom.Up); err != nil || s != mini.Dirt {
			t.Fatalf("survival %v: placed state %d, %v", survival, s, err)
		}
		start := time.Now()
		if err := b.Dig(soon(t), above, geom.Up); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); survival && took < 600*time.Millisecond {
			t.Errorf("dug dirt with the hand in %v", took)
		}
		if s, _ := b.Block(above); s != mini.Air {
			t.Errorf("survival %v: state %d is left", survival, s)
		}
		if err := b.Dig(soon(t), above, geom.Up); err == nil {
			t.Error("dug air")
		}
		if err := b.Dig(soon(t), geom.BlockPos{X: 9, Y: mini.Ground - 1, Z: 9}, geom.Up); !errors.Is(err, client.ErrReach) {
			t.Errorf("dug a block far away: %v", err)
		}
	}
}

func TestContainer(t *testing.T) { eachVersion(t, testContainer) }

func testContainer(t *testing.T, o mini.Options) {
	o.Survival = true
	b := mustJoin(t, serve(t, o), "Steve")
	if err := b.Open(soon(t), mini.ChestAt, geom.West); err != nil {
		t.Fatal(err)
	}
	stone, dirt := layout.Stack{Item: int32(mini.StoneItem), Count: 40}, layout.Stack{Item: int32(mini.DirtItem), Count: 5}
	const firstHotbar = 27 + 27
	if s := b.Slots(); len(s) != 63 || s[0] != stone || s[firstHotbar] != dirt {
		t.Fatalf("the chest shows %v", s)
	}
	click := func(slot int, button int8, mode client.Mode) {
		t.Helper()
		if err := b.Click(slot, button, mode); err != nil {
			t.Fatal(err)
		}
	}
	click(0, 1, client.Pickup)
	click(5, 0, client.Pickup)
	click(firstHotbar, 0, client.Pickup)
	click(5, 0, client.Pickup)
	half := layout.Stack{Item: stone.Item, Count: 20}
	check := func(when string) {
		t.Helper()
		if s := b.Slots(); s[0] != half || s[5] != dirt || s[firstHotbar] != (layout.Stack{}) || b.Cursor() != half {
			t.Errorf("%s: slots %v, cursor %v", when, s, b.Cursor())
		}
	}
	check("foreseen")
	// The server only answers a click like this one with the whole content.
	click(0, 0, client.QuickMove)
	if _, err := b.Ping(soon(t)); err != nil {
		t.Fatal(err)
	}
	check("from the server")
	click(firstHotbar, 0, client.Pickup)
	if err := b.CloseWindow(); err != nil {
		t.Fatal(err)
	}
	if s := b.Slots(); len(s) != 46 || s[36] != half {
		t.Errorf("the inventory shows %v", s)
	}
}

// inject lets the server do something wrong as soon as the player types a command, and returns how the bot ended.
func inject(t *testing.T, act func(*mini.Player)) error {
	t.Helper()
	b := mustJoin(t, serve(t, mini.Options{Threshold: 256, Command: func(p *mini.Player, _ string) { act(p) }}), "Steve")
	if err := b.Command("go"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.Done():
	case <-time.After(patience):
		t.Fatal("the bot did not notice")
	}
	return b.Err()
}

func TestViolations(t *testing.T) {
	const pig, item = 1, 2
	one := func(m out.Message) func(*mini.Player) { return func(p *mini.Player) { p.Send(m) } }
	raw := func(name string, body ...byte) func(*mini.Player) {
		return func(p *mini.Player) { p.SendRaw(append(wire.AppendVarInt(nil, clientboundID(name)), body...)) }
	}
	all := func(ms ...out.Message) func(*mini.Player) {
		return func(p *mini.Player) {
			for _, m := range ms {
				p.Send(m)
			}
		}
	}
	name := text.Plain("x")
	for _, c := range []struct {
		name, want string
		act        func(*mini.Player)
	}{
		{"unknown packet", "no packet 145", func(p *mini.Player) { p.SendRaw([]byte{0x91, 1}) }},
		{"trailing byte", "trailing data", raw("set_held_slot", 1, 0)},
		{"cut off", "unexpected end", raw("keep_alive", 1, 2, 3)},
		{"enum", "out of range", raw("change_difficulty", 4, 0)},
		{"number", "finite", raw("set_border_size", 0x7F, 0xF8, 0, 0, 0, 0, 0, 0)},
		{"registry id", "outside of its registry", raw("open_screen", 1, 1, 8, 0, 1, 'x')},
		{"text", "component", raw("set_title_text", 3, 0, 0, 0, 1)},
		{"unasked", "no client asked", raw("tag_query", 1, 0)},
		{"second login", "login: unexpected packet", one(&out.Login{Worlds: []key.Key{"minecraft:overworld"}, Spawn: out.Spawn{World: "minecraft:overworld", Previous: -1}})},
		{"move without entity", "no entity 99", one(&out.EntityMove{ID: 99, HasPos: true})},
		{"head without entity", "no entity 99", one(&out.EntityHead{ID: 99})},
		{"remove unknown", "no entity 99", one(&out.RemoveEntities{IDs: []int32{99}})},
		{"entity twice", "entity 7 exists", all(&out.AddEntity{ID: 7, Type: pig}, &out.AddEntity{ID: 7, Type: pig})},
		{"player not listed", "not in the player list", one(&out.AddEntity{ID: 8, UUID: [16]byte{1}})},
		{"foreign field", "has no field 19", all(&out.AddEntity{ID: 7, Type: item}, &out.EntityData{ID: 7, Type: pig, Fields: []out.Field{{Index: 19}}})},
		{"block in unknown chunk", "is not loaded", one(&out.BlockChange{Pos: geom.BlockPos{X: 500}, State: 1})},
		{"block above the world", "outside of the world", one(&out.BlockChange{Pos: geom.BlockPos{Y: 400}, State: 1})},
		{"block entity on stone", "has no block entity", one(&out.BlockEntityData{Pos: geom.BlockPos{Y: mini.Ground - 1}, Data: nbt.NewCompound()})},
		{"forget unknown chunk", "is not loaded", one(&out.ForgetChunk{Pos: geom.ChunkPos{X: 40}})},
		{"batch without start", "no batch is open", one(&out.BatchEnd{Chunks: 1})},
		{"wrong batch size", "announces 3 chunks after 0", all(&out.BatchStart{}, &out.BatchEnd{Chunks: 3})},
		{"early acknowledgement", "the last ones were 0", one(&out.BlockAck{Seq: 1})},
		{"chat index", "message 5 instead of 0", raw("player_chat", append(append([]byte{5}, make([]byte, 16)...), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 8, 0, 1, 'x', 0)...)},
		{"slot of closed window", "window 9 is not open", one(&out.Slot{Container: 9})},
		{"slot before content", "before its content", all(&out.OpenScreen{Container: 9, Title: name}, &out.Slot{Container: 9})},
		{"slot out of range", "no slot 46", one(&out.Slot{Slot: 46})},
		{"team twice", "on team", all(&out.Team{Name: "a", Title: name, Prefix: name, Suffix: name, Color: -1}, &out.Team{Name: "a", Title: name, Prefix: name, Suffix: name, Color: -1})},
		{"unknown objective", "no objective", one(&out.ShowObjective{Name: "a"})},
		{"boss bar without add", "boss bar", one(&out.BossBar{Op: 2, Value: 1})},
		{"answer without ping", "no ping", one(&out.Pong{Time: 5})},
		{"suggestions without question", "no question", one(&out.Suggestions{ID: 3})},
		{"command tree", "invalid command tree", one(&out.Commands{Nodes: []out.CommandNode{{Redirect: -1, Children: []int32{1}}, {Kind: 1, Name: "a", Redirect: -1, Children: []int32{1}}}})},
		{"unknown event", "no event of this version", raw("entity_event", 0, 0, 0, 1, 4)},
		{"light outside of the world", "light: value out of range", raw("light_update", 0, 0, 0, 0, 4, 0, 0, 0, 4, 0, 0, 0)},
		{"another name for the bot", `lists the bot as "Alex"`, func(p *mini.Player) {
			p.Send(&out.PlayerInfo{Mask: 1, Entries: []out.InfoEntry{{ID: p.ID(), Name: "Alex"}}})
		}},
		{"unknown player leaves", "is not in the list", one(&out.PlayerInfoRemove{IDs: [][16]byte{{9}}})},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if err := inject(t, c.act); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ended with %v, want %q", err, c.want)
			}
		})
	}
}

func clientboundID(name string) int32 {
	id := slices.Index(layout.PacketNames(mini.Newest)["play.clientbound"], name)
	if id < 0 {
		panic(name)
	}
	return int32(id)
}

// TestSwings counts what servers hear of the arm. Clients up to 26.2 also tell them when they use an item.
func TestSwings(t *testing.T) { eachVersion(t, testSwings) }

func testSwings(t *testing.T, o mini.Options) {
	var swings atomic.Int32
	o.Seen = func(_ *mini.Player, m in.Message) {
		if _, ok := m.(in.Swing); ok {
			swings.Add(1)
		}
	}
	b := mustJoin(t, serve(t, o), "Steve")
	floor := geom.BlockPos{X: 1, Y: mini.Ground - 1, Z: 1}
	if err := b.Give(0, "minecraft:dirt", 1); err != nil {
		t.Fatal(err)
	}
	want := int32(1)
	if o.Data.Version.Protocol >= 777 {
		want = 0
	}
	counted := func(what string, err error, want int32) {
		t.Helper()
		if _, late := b.Ping(soon(t)); err != nil || late != nil { // the answer comes after everything that was sent before
			t.Fatal(err, late)
		}
		if n := swings.Load(); n != want {
			t.Errorf("%d swings after %s, want %d", n, what, want)
		}
	}
	_, err := b.Place(soon(t), floor, geom.Up)
	counted("placing a block", err, want)
	counted("digging", b.Dig(soon(t), geom.BlockPos{X: 1, Y: mini.Ground, Z: 1}, geom.Up), want+1)
}

func TestKicked(t *testing.T) {
	err := inject(t, func(p *mini.Player) { p.Send(&out.Disconnect{Reason: text.Plain("too good")}) })
	if kicked := new(client.Kicked); !errors.As(err, &kicked) || kicked.Reason != "too good" {
		t.Errorf("ended with %v", err)
	}
}

func TestCommands(t *testing.T) {
	lines := make(chan string, 2)
	b := mustJoin(t, serve(t, mini.Options{Threshold: 256, Command: func(_ *mini.Player, line string) { lines <- line }}), "Steve")
	if err := b.Command("help me"); err != nil {
		t.Fatal(err)
	}
	if err := b.SignedCommand("say", "hi"); err != nil {
		t.Fatal(err)
	}
	if first, second := <-lines, <-lines; first != "help me" || second != "say hi" {
		t.Errorf("the server got %q and %q", first, second)
	}
	if words, err := b.Complete(soon(t), "/he"); err != nil || !slices.Equal(words, []string{"help", "hello"}) {
		t.Errorf("completions are %q, %v", words, err)
	}
	for _, line := range []string{"", "a\nb", "§c"} {
		if b.Chat(line) == nil || b.Command(line) == nil || b.SignedCommand(line, "x") == nil {
			t.Errorf("%q was sent", line)
		}
	}
	if b.Chat(strings.Repeat("x", 257)) == nil {
		t.Error("a very long message was sent")
	}
}

func TestTeleport(t *testing.T) { eachVersion(t, testTeleport) }

// testTeleport leaves it to the server to look at the movement that older clients send after their answer.
func testTeleport(t *testing.T, o mini.Options) {
	answers := make(chan in.TeleportDone, 8)
	o.Command = func(p *mini.Player, _ string) {
		p.Pos = geom.Vec3{X: 8.5, Y: 3, Z: 2.5}
		p.Send(&out.Position{ID: 2, Pos: geom.Vec3{X: 8, Y: 3, Z: 2.5}, Relative: 1})
	}
	o.Seen = func(_ *mini.Player, m in.Message) {
		if m, ok := m.(in.TeleportDone); ok {
			answers <- m
		}
	}
	b := mustJoin(t, serve(t, o), "Steve")
	if err := b.Command("up"); err != nil {
		t.Fatal(err)
	}
	<-answers
	want := in.TeleportDone{ID: 2}
	if o.Data.Version.Protocol >= 777 {
		want.Pos = geom.Vec3{X: 8.5, Y: 3, Z: 2.5}
	}
	if got := <-answers; got != want {
		t.Errorf("answered %+v, want %+v", got, want)
	}
	if _, err := b.Ping(soon(t)); err != nil {
		t.Error(err)
	}
}

func TestTeleportWhileWalking(t *testing.T) {
	t.Parallel()
	b := mustJoin(t, serve(t, mini.Options{Threshold: 256, Command: func(p *mini.Player, _ string) {
		p.Pos = geom.Vec3{X: -14.5, Y: mini.Ground, Z: 0.5}
		p.Send(&out.Position{ID: 2, Pos: p.Pos})
	}}), "Steve")
	arrived := make(chan error, 1)
	go func() { arrived <- b.WalkTo(soon(t), 4, 0.5) }()
	if !eventually(func() bool { return b.Position().X > 3 }) {
		t.Fatal("the bot does not walk")
	}
	if err := b.Command("back"); err != nil {
		t.Fatal(err)
	}
	if err := <-arrived; err != nil {
		t.Error(err)
	}
	if n := b.Stats().Corrections; n != 1 {
		t.Errorf("%d corrections", n)
	}
}

func TestHits(t *testing.T) {
	t.Parallel()
	b := mustJoin(t, serve(t, mini.Options{Command: func(p *mini.Player, line string) {
		id, err := strconv.Atoi(line)
		if err != nil {
			t.Error(err)
		}
		p.Send(&out.Hurt{ID: int32(id), Cause: -1, Direct: -1})
	}}), "Steve")
	if err := b.Command(strconv.Itoa(int(b.Self()))); err != nil {
		t.Fatal(err)
	}
	if !eventually(func() bool { return b.Stats().Hits == 1 }) {
		t.Errorf("%d hits", b.Stats().Hits)
	}
}

func TestPings(t *testing.T) {
	b := mustJoin(t, serve(t, mini.Options{Threshold: 256}), "Steve")
	var pings sync.WaitGroup
	for range 8 {
		pings.Go(func() {
			for range 50 {
				if took, err := b.Ping(soon(t)); err != nil || took <= 0 {
					t.Errorf("took %v, %v", took, err)
					return
				}
			}
		})
	}
	pings.Wait()
}

// TestUnansweredQuestions sends the bot back to the configuration, after which no answer can come any more.
func TestUnansweredQuestions(t *testing.T) {
	asked := make(chan bool, 2)
	o := mini.Options{Threshold: 256, Command: func(p *mini.Player, _ string) { p.Send(&out.Reconfigure{}) }, Drop: func(m out.Message) bool {
		switch m.(type) {
		case *out.Pong, *out.Suggestions:
			asked <- true
			return true
		}
		return false
	}}
	b := mustJoin(t, serve(t, o), "Steve")
	errs := make(chan error, 2)
	go func() { _, err := b.Ping(soon(t)); errs <- err }()
	go func() { _, err := b.Complete(soon(t), "/he"); errs <- err }()
	<-asked
	<-asked
	if err := b.Command("again"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := <-errs; !errors.Is(err, client.ErrInterrupted) {
			t.Errorf("ended with %v", err)
		}
	}
}

func TestAbortedDig(t *testing.T) { eachVersion(t, testAbortedDig) }

func testAbortedDig(t *testing.T, o mini.Options) {
	o.Survival = true
	b := mustJoin(t, serve(t, o), "Steve")
	stone := geom.BlockPos{X: 1, Y: mini.Ground - 1, Z: 1}
	short, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if err := b.Dig(short, stone, geom.Up); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if _, err := b.Ping(soon(t)); err != nil {
		t.Error(err)
	}
}

// TestWindowStates opens a window on top of the inventory. Each of them counts its own contents.
func TestWindowStates(t *testing.T) {
	clicks := make(chan in.Click, 2)
	o := mini.Options{Threshold: 256, Command: func(p *mini.Player, line string) {
		p.Send(&out.OpenScreen{Container: 7, Title: text.Plain("x")})
		p.Send(&out.Contents{State: 5, Items: make([]item.Stack, 46)})
		p.Send(&out.Contents{Container: 7, State: 900, Items: make([]item.Stack, 63)})
		if line == "close" {
			p.Send(&out.CloseScreen{Container: 7})
		}
	}, Seen: func(_ *mini.Player, m in.Message) {
		if m, ok := m.(in.Click); ok {
			clicks <- m
		}
	}}
	b := mustJoin(t, serve(t, o), "Steve")
	for _, step := range []struct {
		command       string
		window, state int32
	}{{"open", 7, 900}, {"close", 0, 5}} {
		if err := b.Command(step.command); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Ping(soon(t)); err != nil {
			t.Fatal(err)
		}
		if err := b.Click(36, 0, client.Clone); err != nil {
			t.Fatal(err)
		}
		if c := <-clicks; c.Container != step.window || c.State != step.state {
			t.Errorf("after %s: clicks in window %d with state %d", step.command, c.Container, c.State)
		}
	}
}

func TestSettle(t *testing.T) {
	hole := geom.ChunkPos{X: -2, Z: 1}
	join := serve(t, mini.Options{Threshold: 256, Lose: func(at geom.ChunkPos) bool { return at == hole }})
	b := mustJoin(t, join, "Steve")
	short, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := b.Settle(short); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "chunk -2 1 is missing") {
		t.Errorf("with a hole in the world: %v", err)
	}
	near, err := join(client.Options{Name: "Near", View: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := near.Settle(soon(t)); err != nil {
		t.Errorf("with a hole outside of the view: %v", err)
	}
}

func TestReconfigure(t *testing.T) { eachVersion(t, testReconfigure) }

func testReconfigure(t *testing.T, o mini.Options) {
	o.Command = func(p *mini.Player, _ string) { p.Send(&out.Reconfigure{}) }
	b := mustJoin(t, serve(t, o), "Steve")
	for i := range int64(2) {
		if err := b.Command("again"); err != nil {
			t.Fatal(err)
		}
		if !eventually(func() bool { return b.Stats().Spawns == i+2 }) {
			t.Fatalf("the bot did not come back: %v", b.Err())
		}
		if err := b.WalkTo(soon(t), 2, 2); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJoinOrder(t *testing.T) {
	game := gameOf(t, mini.Newest)
	kind := func(want out.Message) func(out.Message) bool {
		return func(m out.Message) bool { return reflect.TypeOf(m) == reflect.TypeOf(want) }
	}
	for _, c := range []struct {
		name, want string
		drop       func(out.Message) bool
	}{
		{"no login", "before login", kind(&out.Login{})},
		{"no position", "no position yet", kind(&out.Position{})},
		{"no event", "no word that chunks will follow", kind(&out.Event{})},
		{"no center", "before the center of the view", kind(&out.Center{})},
		{"no batch", "no batch is open", kind(&out.BatchStart{})},
		{"hasty", "before the client has said anything", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			conn := dial(t, mini.Options{Threshold: 256, Drop: c.drop, Hasty: c.drop == nil})
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			b, err := game.Join(ctx, conn, client.Options{Name: "Steve", Host: "localhost:25565"})
			if err == nil { // the chunks were enough to join, and what is wrong comes behind them
				defer b.Close()
				select {
				case <-b.Done():
					err = b.Err()
				case <-ctx.Done():
					t.Fatal("the bot joined")
				}
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("ended with %v, want %q", err, c.want)
			}
		})
	}
}

func TestChunksMustBeTakenBack(t *testing.T) {
	err := inject(t, func(p *mini.Player) {
		p.Send(&out.Center{X: 100})
		p.Send(&out.BatchStart{})
		p.Send(&out.BatchEnd{})
	})
	if err == nil || !strings.Contains(err.Error(), "never took it back") {
		t.Errorf("ended with %v", err)
	}
}
