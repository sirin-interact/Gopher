package session

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestChat(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Events = nil })
	a, b, quiet, deaf := r.ready("A"), r.ready("B"), r.ready("Quiet"), r.ready("Deaf")
	quiet.push(in.Settings{ViewDistance: 4, ChatMode: chatSystemOnly})
	deaf.push(in.Settings{ViewDistance: 4, ChatMode: chatHidden})
	r.step()
	for _, c := range []*client{a, b, quiet, deaf} {
		c.read()
	}
	a.push(in.Chat{Text: " hello   world ", Time: 5, Salt: 6})
	r.step()
	for _, c := range []*client{a, b} {
		list := pick[*out.PlayerChat](c.read())
		if len(list) != 1 || list[0].Content != "hello world" || list[0].Sender != a.profile.ID || list[0].Type != 3 || list[0].Time != 5 || list[0].Shown != nil || plainText(list[0].Name) != "A" {
			t.Errorf("%s got %+v", c.Login(), list)
		}
	}
	if n := len(pick[*out.PlayerChat](quiet.read())) + len(pick[*out.PlayerChat](deaf.read())); n != 0 {
		t.Errorf("%d messages for those who do not want any", n)
	}
	r.Broadcast(text.Plain("attention"))
	r.step()
	if len(quiet.read()) != 1 || len(deaf.read()) != 0 {
		t.Error("system messages reach the wrong players")
	}
	if !r.log.has("<A> hello world") {
		t.Errorf("log: %q", r.log.lines)
	}
	deaf.push(in.Chat{Text: "hi"})
	r.step()
	if list := pick[*out.SystemChat](deaf.read()); len(list) != 1 || plainText(list[0].Text) != "chat.disabled.options" {
		t.Errorf("somebody without chat got %v", list)
	}
}

// TestPluginsJudgeEveryKick: plugins hear before the server sends somebody away, whatever for, and may object.
func TestPluginsJudgeEveryKick(t *testing.T) {
	for name, x := range map[string]struct {
		does func(r *rig, c *client)
		why  string
	}{
		"an illegal line":     {func(_ *rig, c *client) { c.push(in.RunCommand{Line: "say \x7f"}) }, "illegal_characters"},
		"a move to no number": {func(_ *rig, c *client) { c.push(in.Move{Pos: geom.Vec3{X: math.NaN()}, HasPos: true}) }, "invalid_player_movement"},
	} {
		for _, stays := range []bool{false, true} {
			r := newRig(t, nil)
			c := r.ready("Steve")
			var asked []string
			r.plugin.kicking = func(_ *Player, why *text.Text) bool { asked = append(asked, plainText(*why)); return !stays }
			x.does(r, c)
			r.step()
			if len(asked) != 1 || asked[0] != "multiplayer.disconnect."+x.why || c.Gone() == stays {
				t.Errorf("%s, a plugin wants him to stay %v: asked about %q, gone %v", name, stays, asked, c.Gone())
			}
		}
	}
}

// TestReturnsWhilePluginsHearOfTheEnd: a client is often back before all plugins have heard that it was gone.
func TestReturnsWhilePluginsHearOfTheEnd(t *testing.T) {
	r := newRig(t, nil)
	a := r.attempt("Steve")
	came := make(chan error, 1)
	r.plugin.left = func(former *Player, _ *text.Text) {
		r.plugin.left = nil
		go func() {
			v, err := r.Admit(context.Background(), a)
			if err == nil && !v.OK {
				err = errors.New(plainText(v.Reason))
			}
			if err == nil {
				_, err = r.Join(context.Background(), &fake.Link{Num: 77, Addr: a.Remote}, port.Player{Profile: a.Profile, Settings: in.Settings{ViewDistance: 10}})
			}
			came <- err
		}()
		for range 50 { // plugins take their time
			time.Sleep(time.Millisecond)
			r.loop.pump()
		}
		if r.byID[a.Profile.ID] != former {
			t.Error("two at once")
		}
	}
	former := r.ready("Steve")
	former.Kick(text.Plain("bye"))
	r.until("the next session", func() bool { return len(came) != 0 })
	if err := <-came; err != nil {
		t.Error(err)
	} else if now := r.byID[a.Profile.ID]; now == nil || now == former.Player || r.Online() != 1 {
		t.Errorf("%d are online", r.Online())
	}
}

func TestIllegalLinesEndTheSession(t *testing.T) {
	r := newRig(t, nil)
	for _, m := range []in.Message{in.Chat{Text: "§4red"}, in.Chat{Text: "a\nb"}, in.RunCommand{Line: "say \x7f"}} {
		c := r.ready("Steve")
		c.push(m)
		r.step()
		if c.ended() != "multiplayer.disconnect.illegal_characters" {
			t.Errorf("%v: ended with %q", m, c.ended())
		}
	}
	if len(r.commands.lines) != 0 {
		t.Errorf("ran %q", r.commands.lines)
	}
}

func TestSpam(t *testing.T) {
	r := newRig(t, nil)
	r.access.Ops.Put(port.Access{ID: entity.UUID(profile("Admin").ID).String(), Level: 4})
	c, admin := r.ready("Steve"), r.ready("Admin")
	for range 10 {
		c.push(in.RunCommand{Line: "help"})
		admin.push(in.RunCommand{Line: "help"})
	}
	if r.step(); c.Gone() {
		t.Error("ten lines are too much")
	}
	c.push(in.RunCommand{Line: "help"})
	for range 20 {
		admin.push(in.RunCommand{Line: "help"})
	}
	if r.step(); c.ended() != "disconnect.spam" || admin.Gone() {
		t.Errorf("ended with %q, operator gone: %v", c.ended(), admin.Gone())
	}
	talker := r.ready("Talker")
	for range 11 {
		talker.push(in.Chat{Text: "more"})
	}
	if r.step(); talker.ended() != "disconnect.spam" {
		t.Errorf("chat ended with %q", talker.ended())
	}
}

func TestSettingsOfSpam(t *testing.T) {
	r := newRig(t, func(o *Options) {
		o.Settings.ChatLines, o.Settings.CommandLines, o.Settings.Unlimited = -1, 3, []string{"/skill"}
	})
	a, b := r.ready("A"), r.ready("B")
	for range 30 {
		a.push(in.Chat{Text: "more"}, in.RunCommand{Line: "skill 1"})
	}
	for range 4 {
		b.push(in.RunCommand{Line: "help"})
	}
	if r.step(); a.Gone() || b.ended() != "disconnect.spam" {
		t.Errorf("without a limit: gone %v, with a low one: ended with %q", a.Gone(), b.ended())
	}
}

func TestSpamOfRequests(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Tabs, o.Settings.Recipes = Spam{1, 20}, Spam{1, 20} })
	r.access.Ops.Put(port.Access{ID: entity.UUID(profile("Admin").ID).String(), Level: 4})
	for _, m := range []in.Message{in.Suggest{Line: "/he"}, in.Recipe{}} {
		calm, wild, admin := r.ready("Calm"), r.ready("Wild"), r.ready("Admin")
		for range 20 {
			calm.push(m)
			wild.push(m, m)
			admin.push(m, m)
		}
		if r.step(); calm.Gone() || admin.Gone() || wild.ended() != "disconnect.spam" {
			t.Errorf("%T: gone %v and %v, ended with %q", m, calm.Gone(), admin.Gone(), wild.ended())
		}
		for range 100 {
			calm.push(m)
			r.step()
		}
		if calm.Gone() {
			t.Errorf("%T: one in each tick is too much", m)
		}
		for _, c := range []*client{calm, admin} {
			c.Kick(text.Plain("bye"))
		}
		r.step()
	}
}

func TestDoors(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Doors, o.Settings.NoLegacy = []string{"front", "back"}, true })
	for id, opens := range map[string]bool{"front": true, "back": true, "Front": false, "side": false, "": false} {
		if r.Opens(id) != opens {
			t.Errorf("%q: %v", id, !opens)
		}
	}
	old := port.StatusQuery{Legacy: true}
	if !r.Status(context.Background(), old).Hidden {
		t.Error("old clients get an answer")
	}
	r.Change(func(s *Settings) { s.NoLegacy = false })
	if !r.Status(context.Background(), old).Hidden || r.Status(context.Background(), port.StatusQuery{}).Hidden {
		t.Error("old clients, which cannot name an id, get an answer, or others get none")
	}
	r.Change(func(s *Settings) { s.Doors = nil })
	if r.Status(context.Background(), old).Hidden || !r.Opens("") {
		t.Error("the server is shut although it asks for no id")
	}
}

func TestNoTabCompletion(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.NoTab = true })
	c := r.ready("Steve")
	c.push(in.Suggest{ID: 1, Line: "he"})
	r.step()
	for _, m := range c.read() {
		switch m.(type) {
		case *out.Commands, *out.Suggestions:
			t.Errorf("the client got %T", m)
		}
	}
}

func TestPluginsAndChat(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("A"), r.ready("B")
	block := make(chan struct{})
	r.plugin.chatting = func(ctx context.Context, p *Player, s *Said) error {
		switch s.Content.Value {
		case "slow":
			<-block
		case "bad":
			s.Cancelled = true
		case "shout":
			s.Content = text.Plain("SHOUT")
		case "whisper":
			s.To = s.To[:1]
		case "line":
			line := text.Plain("[Admin] " + p.Login())
			s.Line = &line
		case "lost":
			return errors.New("no plugin host")
		}
		return nil
	}
	lines := func(c *client) (list []string) {
		for _, m := range c.read() {
			switch m := m.(type) {
			case *out.PlayerChat:
				if m.Shown != nil {
					list = append(list, plainText(*m.Shown))
				} else {
					list = append(list, m.Content)
				}
			case *out.SystemChat:
				list = append(list, plainText(m.Text))
			}
		}
		return list
	}
	a.read()
	b.read()
	for _, line := range []string{"one", "bad", "lost", "shout", "whisper", "line", "slow", "last"} {
		a.push(in.Chat{Text: line})
	}
	r.step()
	b.push(in.Chat{Text: "from b"})
	var got []string
	r.until("the fast messages", func() bool { got = append(got, lines(b)...); return len(got) >= 4 })
	slices.Sort(got)
	if want := []string{"SHOUT", "[Admin] A", "from b", "one"}; !slices.Equal(got, want) {
		t.Errorf("b got %q, want %q", got, want)
	}
	close(block)
	r.until("the slow messages", func() bool { got = append(got, lines(b)...); return len(got) >= 6 })
	if !slices.Equal(got[4:], []string{"slow", "last"}) {
		t.Errorf("b got %q", got[4:])
	}
}

func TestCommands(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.LogCommands = true })
	c := r.ready("Steve")
	r.plugin.command = func(_ *Player, line *string) bool {
		*line = strings.ReplaceAll(*line, "home", "spawn")
		return *line != "stop"
	}
	c.push(in.RunCommand{Line: "home now"}, in.RunCommand{Line: "stop"})
	r.step()
	if !slices.Equal(r.commands.lines, []string{"Steve: spawn now"}) {
		t.Errorf("ran %q", r.commands.lines)
	}
	if !r.log.has("Steve issued server command: /stop") {
		t.Errorf("log: %q", r.log.lines)
	}
}

func TestOneSuggestionRequestPerTick(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Events = nil })
	c := r.ready("Steve")
	for i, line := range []string{"/g", "/gi", "/give ", "/give 😀"} {
		c.push(in.Suggest{ID: int32(i), Line: line})
	}
	r.step()
	list := pick[*out.Suggestions](c.read())
	if len(list) != 1 || list[0].ID != 3 || list[0].Start != 6 || list[0].Length != 2 || !slices.Equal(r.commands.suggests, []string{"/give 😀"}) {
		t.Fatalf("got %+v for %q", list, r.commands.suggests)
	}
	r.step()
	if n := len(c.read()); n != 0 {
		t.Errorf("%d more messages", n)
	}
	c.push(in.Suggest{ID: 9, Line: "/" + strings.Repeat("x", longestCompletion)})
	r.step()
	if n := len(c.read()); n != 0 || c.Gone() {
		t.Errorf("a line that is too long: %d messages, gone %v", n, c.Gone())
	}
}

func TestPluginsAndSuggestions(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	var calls, open, most atomic.Int32
	release := make(chan struct{}, 100)
	r.plugin.completing = func(_ context.Context, line string, a *Completion) error {
		calls.Add(1)
		most.Store(max(most.Load(), open.Add(1)))
		defer open.Add(-1)
		<-release
		switch line {
		case "/warp ":
			a.List = []string{"shop", "Arena"}
		case "/tpa ":
			a.List, a.Done = []string{"Alex"}, true
		case "/lost ":
			return errors.New("no plugin host")
		}
		return nil
	}
	ask := func(line string) []string {
		t.Helper()
		c.push(in.Suggest{ID: 1, Line: line})
		release <- struct{}{}
		var list []*out.Suggestions
		r.until("suggestions", func() bool { list = append(list, pick[*out.Suggestions](c.read())...); return len(list) > 0 })
		words := make([]string, len(list[0].List))
		for i, s := range list[0].List {
			words[i] = s.Text
		}
		if int(list[0].Start) != len(line) || list[0].Length != 0 {
			t.Errorf("%q: start %d, length %d", line, list[0].Start, list[0].Length)
		}
		return words
	}
	for line, want := range map[string][]string{"/warp ": {"Arena", "built-in", "shop"}, "/tpa ": {"Alex"}, "/lost ": {}, "/other ": {"built-in"}} {
		if got := ask(line); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}

	calls.Store(0)
	for i := range 50 {
		c.push(in.Suggest{ID: int32(i), Line: "/a "})
		r.step()
	}
	release <- struct{}{}
	release <- struct{}{}
	var last *out.Suggestions
	r.until("the newest suggestion", func() bool {
		for _, m := range pick[*out.Suggestions](c.read()) {
			last = m
		}
		return last != nil && last.ID == 49
	})
	if calls.Load() != 2 || most.Load() != 1 {
		t.Errorf("plugins were asked %d times, %d at once", calls.Load(), most.Load())
	}
}

func TestMessagesForTheGame(t *testing.T) {
	r := newRig(t, nil)
	var got []string
	Handle(r.Service, func(p *Player, m in.Dig) { got = append(got, "dig") })
	Handle(r.Service, func(p *Player, m in.UseOn) { got = append(got, "use") })
	Handle(r.Service, func(p *Player, m in.HeldSlot) { got = append(got, "slot"); p.Kick(text.Plain("no")) })
	c := r.ready("Steve")
	c.push(in.Dig{Action: in.StartDig, Seq: 3}, in.UseOn{Seq: 5}, in.Dig{Action: in.DropOne, Seq: 9}, in.Trade{})
	r.step()
	if !slices.Equal(got, []string{"dig", "use", "dig"}) {
		t.Errorf("got %v", got)
	}
	if list := pick[*out.BlockAck](c.read()); len(list) != 1 || list[0].Seq != 5 {
		t.Errorf("confirmed %+v", list)
	}
	c.push(in.HeldSlot{}, in.UseOn{Seq: 6})
	r.step()
	if len(got) != 4 {
		t.Errorf("got %v after the end of the session", got)
	}
	for _, m := range []in.Message{in.Use{Seq: -5}, in.Use{Seq: -1}, in.UseOn{Seq: -1}, in.Dig{Action: in.AbortDig, Seq: -1}} {
		c = r.ready("Alex")
		c.push(m)
		if r.step(); c.ended() != "disconnect.packetError" {
			t.Errorf("%+v is fine", m)
		}
	}
}

func TestVehicleMovesWaitForTeleports(t *testing.T) {
	r := newRig(t, nil)
	got := 0
	Handle(r.Service, func(*Player, in.VehicleMove) { got++ })
	c := r.ready("Steve")
	c.push(in.VehicleMove{})
	r.step()
	c.Teleport(Place{Pos: c.pos()}, "COMMAND")
	c.push(in.VehicleMove{})
	if r.step(); got != 1 {
		t.Errorf("%d moves of the vehicle", got)
	}
	c.push(in.VehicleMove{Pos: geom.Vec3{X: math.NaN()}})
	if r.step(); c.ended() != "multiplayer.disconnect.invalid_vehicle_movement" {
		t.Errorf("ended with %q", c.ended())
	}
}

func TestChangedDistances(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	for range 5 {
		c.push(in.BatchDone{ChunksPerTick: 64})
		r.step()
	}
	c.read()
	r.Change(func(s *Settings) { s.View, s.Simulation = 2, 3 })
	r.step()
	list := c.read()
	if view, run := pick[*out.ViewDistance](list), pick[*out.SimulationDistance](list); len(view) != 1 || view[0].Chunks != 2 || len(run) != 1 || run[0].Chunks != 3 {
		t.Errorf("got %s", kinds(list))
	}
	if len(pick[*out.ForgetChunk](list)) == 0 {
		t.Error("the client keeps all chunks")
	}
}

// TestFullServerTellsItsPlayers: the client hears of a shorter view as when a plugin sets one, and plugins get the distances that count.
func TestFullServerTellsItsPlayers(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.View, o.Settings.Simulation = 6, 5 })
	c := r.ready("Steve")
	c.push(in.Settings{ViewDistance: 12})
	for range 5 {
		c.push(in.BatchDone{ChunksPerTick: 200})
		r.step()
	}
	for _, x := range []struct {
		what                      string
		do                        func()
		view, run                 int32 // that the client hears, 0 for nothing
		sees, simulates, alive, n int32 // n chunks are sent: the square without some at its corners
	}{
		{"short of memory", func() { r.Narrow(5) }, 5, 0, 5, 5, 5, 109},
		{"even shorter", func() { r.Narrow(3) }, 3, 3, 3, 3, 3, 7 * 7},
		{"a plugin wants more", func() { c.SetView(8) }, 0, 0, 3, 3, 3, 7 * 7},
		{"a plugin wants less", func() { c.SetView(2) }, 2, 0, 2, 3, 2, 5 * 5},
		{"as before", func() { c.SetView(0) }, 3, 0, 3, 3, 3, 7 * 7},
		{"room again", func() { r.Narrow(0) }, 6, 5, 6, 5, 5, 157},
	} {
		c.read()
		x.do()
		var list []any
		for range 5 {
			c.push(in.BatchDone{ChunksPerTick: 200})
			r.step()
			for _, m := range c.read() {
				list = append(list, m)
			}
		}
		view, run := int32(0), int32(0)
		for _, m := range list {
			switch m := m.(type) {
			case *out.ViewDistance:
				view = m.Chunks
			case *out.SimulationDistance:
				run = m.Chunks
			}
		}
		alive, _ := c.Runs()
		if view != x.view || run != x.run || c.View() != x.sees || c.Simulation() != x.simulates || alive != x.alive || int32(len(c.Viewer().Sent())) != x.n {
			t.Errorf("%s: the client hears %d and %d, plugins read %d and %d, %d run, %d chunks are there; want %d and %d, %d and %d, %d, %d", x.what, view, run, c.View(), c.Simulation(), alive, len(c.Viewer().Sent()), x.view, x.run, x.sees, x.simulates, x.alive, x.n)
		}
	}
}

// TestChunksThatAreSent: a plugin may send fewer than stay loaded around a player.
func TestChunksThatAreSent(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.View = 6 })
	c := r.ready("Steve")
	c.push(in.Settings{ViewDistance: 5})
	r.step()
	level := c.level
	for _, x := range []struct {
		what              string
		do                func()
		told, sent, loads int32 // told is 0 when the client hears nothing
	}{
		{"fewer in this level", func() { r.SetSends(level, 4) }, 4, 4, 5},
		{"even fewer for this player", func() { c.SetSends(2) }, 2, 2, 5},
		{"the player before the level", func() { r.SetSends(level, 3) }, 0, 2, 5},
		{"more than the player sees", func() { c.SetSends(20) }, 6, 5, 5},
		{"a level that shows less", func() { r.SetReach(level, 4, 0) }, 4, 4, 4},
		{"as in the level again", func() { c.SetSends(0) }, 3, 3, 4},
		{"as far as the player sees again", func() { r.SetSends(level, 0) }, 4, 4, 4},
	} {
		c.read()
		x.do()
		r.step()
		told := int32(0)
		if list := pick[*out.ViewDistance](c.read()); len(list) > 0 {
			told = list[len(list)-1].Chunks
		}
		if told != x.told || c.Sends() != x.sent || r.tickets.loaded != x.loads {
			t.Errorf("%s: the client hears %d and gets %d chunks of %d, want %d, %d of %d", x.what, told, c.Sends(), r.tickets.loaded, x.told, x.sent, x.loads)
		}
	}
}

// TestChunksThatRunForOnePlayer: a plugin may change how many do, the client may not.
func TestChunksThatRunForOnePlayer(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	for _, x := range []struct {
		what         string
		do           func()
		alive, spawn int32
	}{
		{"as in the level", func() {}, 0, 0},
		{"a client that wants to see less", func() { c.push(in.Settings{ViewDistance: 2}) }, 0, 0},
		{"a plugin that keeps more alive than the level shows", func() { c.SetSimulation(6) }, 4, 3},
		{"a plugin that lets the player see more, too", func() { c.SetView(8) }, 6, 6},
		{"a plugin that only lets the player see less", func() { c.SetSimulation(0); c.SetView(3) }, 3, 2},
		{"new settings for all", func() { r.Change(func(s *Settings) { s.Simulation = 2 }) }, 2, 2},
		{"as in the level again", func() { c.SetView(0) }, 0, 0},
	} {
		x.do()
		if r.step(); r.tickets.alive != x.alive {
			t.Errorf("%s: %d chunks, want %d", x.what, r.tickets.alive, x.alive)
		}
		if all, spawn := c.Runs(); x.alive != 0 && (all != x.alive || spawn != x.spawn) {
			t.Errorf("%s: %d chunks run and mobs appear in %d, want %d and %d", x.what, all, spawn, x.alive, x.spawn)
		}
	}
}

func TestSettingsReachTheOthersOncePerTick(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("A"), r.ready("B")
	b.read()
	for i := range 101 {
		a.push(in.Settings{ViewDistance: 4, SkinParts: uint8(1-i%2) * hatLayer})
	}
	r.step()
	if list := pick[*out.PlayerInfo](b.read()); len(list) != 1 || list[0].Mask != tabHat || !list[0].Entries[0].Hat {
		t.Errorf("%d updates", len(list))
	}
	r.step()
	if n := len(pick[*out.PlayerInfo](b.read())); n != 0 {
		t.Errorf("%d more updates", n)
	}
	r.plugin.command = func(p *Player, _ *string) bool { p.SetMode(creative); return true }
	a.push(in.Settings{ViewDistance: 4}, in.RunCommand{Line: "x"})
	r.step()
	if list := pick[*out.PlayerInfo](b.read()); len(list) != 2 || list[1].Mask != tabHat || list[1].Entries[0].Hat {
		t.Errorf("%d updates with a new game mode", len(list))
	}
	a.push(in.Settings{ViewDistance: 4, SkinParts: hatLayer})
	r.step()
	c := r.ready("C")
	r.step()
	for _, m := range pick[*out.PlayerInfo](c.got) {
		if m.Mask == tabAll && m.Entries[0].ID == a.profile.ID && !m.Entries[0].Hat {
			t.Error("a new player gets the old settings")
		}
	}
}

func TestIdlePlayersAreKicked(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.IdleTimeout = 2 * time.Second })
	idle, busy := r.ready("Idle"), r.ready("Busy")
	for range 45 {
		idle.push(in.TickEnd{}, in.Pong{}, in.Move{Pos: idle.pos(), HasPos: true, OnGround: true}, in.TickEnd{})
		busy.push(in.Swing{})
		r.step()
		if idle.Gone() {
			break
		}
	}
	if idle.ended() != "multiplayer.disconnect.idling" || busy.Gone() {
		t.Errorf("ended with %q, busy player gone: %v", idle.ended(), busy.Gone())
	}
	asked := 0
	r.plugin.kicking = func(*Player, *text.Text) bool { asked++; return false }
	if r.steps(100); asked != 2 || busy.Gone() {
		t.Errorf("a plugin that keeps an idle player was asked %d times in 5 seconds", asked)
	}
}

func TestInboxIsLimited(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	for range inboxSize {
		c.push(in.TickEnd{})
	}
	if err := c.Push(in.TickEnd{}); !errors.Is(err, errFlood) {
		t.Errorf("got %v", err)
	}
}

func TestMovementInboxOwnsEachBatch(t *testing.T) {
	var p Player
	put := func(n int) {
		t.Helper()
		m := in.Move{Pos: geom.Vec3{X: float64(n)}, HasPos: true}
		if err := p.PushMove(m); err != nil {
			t.Fatal(err)
		}
	}
	check := func(batch []in.Message, first, count int) {
		t.Helper()
		if len(batch) != count {
			t.Fatalf("got %d messages, want %d", len(batch), count)
		}
		for i, msg := range batch {
			if move, ok := msg.(*in.Move); ok {
				msg = *move
			}
			if m, ok := msg.(in.Move); !ok || !m.HasPos || m.Pos.X != float64(first+i) {
				t.Fatalf("move %d: %+v", first+i, msg)
			}
		}
	}

	put(0)
	if err := p.Push(in.TickEnd{}); err != nil {
		t.Fatal(err)
	}
	put(1)
	batch := p.inbox.take()
	for i := range mostAtOnce + 2 {
		put(i)
	}
	check(batch[:1], 0, 1)
	if _, ok := batch[1].(in.TickEnd); !ok {
		t.Fatal("the tick boundary moved")
	}
	check(batch[2:], 1, 1)
	batch = p.inbox.take()
	put(mostAtOnce + 2)
	check(batch, 0, mostAtOnce)
	batch = p.inbox.take()
	for i := range inboxSize {
		put(i)
	}
	check(batch, mostAtOnce, 3)
	if err := p.PushMove(in.Move{}); !errors.Is(err, errFlood) {
		t.Fatalf("full: %v", err)
	}
	p.inbox.close(errGone)
	if err := p.PushMove(in.Move{}); !errors.Is(err, errGone) {
		t.Fatalf("closed: %v", err)
	}
	var paused Player
	paused.inbox.pause()
	if err := paused.PushMove(in.Move{}); err != nil || len(paused.inbox.take()) != 0 {
		t.Fatalf("paused: %v", err)
	}
}

func TestInboxDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	var p Player
	b := &p.inbox
	m := in.Message(in.TickEnd{})
	fill := func() {
		p.PushMove(in.Move{HasRot: true})
		for range 20 {
			b.put(m)
		}
		b.take()
	}
	fill()
	fill()
	if n := testing.AllocsPerRun(100, fill); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestLatencyReportsFollowConnectionsAndHost(t *testing.T) {
	r := newRig(t, nil)
	a := r.ready("A")
	r.time.Store(int64(time.Hour))
	now := time.Hour.Milliseconds()
	a.push(in.KeepAlive{ID: now - 80})
	first := map[int32]int32{}
	r.ReportPlayers(port.PlayerReports{Latency: func(id, ms int32) { first[id] = ms }})
	id := int32(a.Body().ID)
	if first[id] != 80 {
		t.Fatalf("initial latency %v", first)
	}
	b := r.ready("B")
	other := int32(b.Body().ID)
	if ms, ok := first[other]; !ok || ms != 0 {
		t.Fatalf("new player %v", first)
	}
	r.time.Store(int64(time.Hour))
	a.push(in.KeepAlive{ID: now - 40})
	if first[id] != 70 {
		t.Fatalf("measurement not visible immediately: %v", first)
	}
	r.ReportPlayers(port.PlayerReports{})
	a.push(in.KeepAlive{ID: now - 30})
	if first[id] != 70 {
		t.Fatalf("wrote to detached host: %v", first)
	}
	next := map[int32]int32{}
	r.ReportPlayers(port.PlayerReports{Latency: func(id, ms int32) { next[id] = ms }})
	if next[id] != 60 || len(next) != 2 {
		t.Fatalf("after restart: %v", next)
	}
	a.Closed(nil)
	r.steps(2)
	a.measure(now - 20)
	if next[id] != -1 || next[other] != 0 {
		t.Fatalf("after disconnect: %v", next)
	}
	r.ReportPlayers(port.PlayerReports{})
}

// Keep-alive responses come from connection goroutines, even during a host restart.
func TestLatencyReportsStopBeforeDetachReturns(t *testing.T) {
	r := newRig(t, nil)
	a := r.ready("A")
	r.time.Store(int64(time.Hour))
	when := time.Hour.Milliseconds() - 33
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 1000 {
			a.measure(when)
		}
	}()
	for range 100 {
		var detached atomic.Bool
		r.ReportPlayers(port.PlayerReports{Latency: func(id, ms int32) {
			if detached.Load() {
				t.Errorf("report after detach: %d %d", id, ms)
			}
		}})
		r.ReportPlayers(port.PlayerReports{})
		detached.Store(true)
	}
	wg.Wait()
}

func TestReplacedSlotsIncludeEqualWrites(t *testing.T) {
	r := newRig(t, nil)
	p := r.ready("Alice")
	p.ReportInventory(40)
	p.ReportSlot(4, 41)
	p.ReportSlot(40, 42)
	p.ReportSlot(4, 43)
	for since, want := range map[uint64]int64{41: 1<<4 | 1<<40, 42: 1<<4 | 1<<40, 43: 1 << 4, 44: 0} {
		if got := p.ReplacedSlots(since); got != want {
			t.Errorf("slots since %d: %x, want %x", since, got, want)
		}
	}
	p.ReportSlot(41, 44)
	p.ReportSlot(42, 45)
	if got := p.ReplacedSlots(44); got != 1<<41|1<<42 {
		t.Errorf("body and saddle slots: %x", got)
	}
}

func TestInputReportsFollowSessionAndHost(t *testing.T) {
	r := newRig(t, nil)
	values := map[int32]int32{}
	held := map[int32]int32{}
	reports := port.PlayerReports{Input: func(id, keys, slot int32) { values[id] = keys; held[id] = slot }}
	r.ReportPlayers(reports)
	defer r.ReportPlayers(port.PlayerReports{})
	a := r.ready("A")
	id := int32(a.Body().ID)
	if keys, ok := values[id]; !ok || keys != 0 {
		t.Fatal("new player has no reported input")
	}
	if held[id] != -1 {
		t.Error("reported a slot before the inventory arrived")
	}
	a.ReportHeld(4)
	a.ReportInput(33)
	r.ReportPlayers(port.PlayerReports{})
	a.ReportInput(5)
	a.ReportHeld(8)
	if values[id] != 33 || held[id] != 4 {
		t.Error("sent input to a detached host")
	}
	r.ReportPlayers(reports)
	if values[id] != 5 || held[id] != 8 {
		t.Error("lost input on restart")
	}
	a.Closed(nil)
	r.steps(2)
	if values[id] != -1 || held[id] != -1 {
		t.Error("input survived the session")
	}
}

func TestAttributeReportsFollowSessionAndHost(t *testing.T) {
	r := newRig(t, nil)
	a := r.ready("A")
	id := int32(a.Body().ID)
	values := map[int32]int32{}
	reports := port.PlayerReports{Attributes: func(id, revision int32) { values[id] = revision }}
	r.ReportPlayers(reports)
	defer r.ReportPlayers(port.PlayerReports{})
	if len(values) != 0 {
		t.Fatal("reported attributes before attaching the body")
	}
	a.ReportAttributes()
	r.ReportPlayers(port.PlayerReports{})
	a.ReportAttributes()
	if values[id] != 1 {
		t.Error("sent attributes to a detached host")
	}
	r.ReportPlayers(reports)
	if values[id] != 2 {
		t.Error("lost attributes on restart")
	}
	a.Closed(nil)
	r.steps(2)
	a.ReportAttributes()
	if values[id] != -1 {
		t.Error("attributes survived the session")
	}
}

func TestAttributeReportsNeverWrap(t *testing.T) {
	r := newRig(t, nil)
	a := r.ready("A")
	var got int32
	r.ReportPlayers(port.PlayerReports{Attributes: func(id, revision int32) { got = revision }})
	defer r.ReportPlayers(port.PlayerReports{})
	a.attributeRev = math.MaxInt32 - 1
	for _, want := range []int32{math.MaxInt32, -1, -1} {
		a.ReportAttributes()
		if got != want {
			t.Errorf("got revision %d, want %d", got, want)
		}
	}
}

func TestInventoryReportsNeverWrap(t *testing.T) {
	r := newRig(t, nil)
	a := r.ready("A")
	var got int32
	r.ReportPlayers(port.PlayerReports{Inventory: func(id, revision int32) { got = revision }})
	defer r.ReportPlayers(port.PlayerReports{})
	for _, test := range []struct {
		revision uint64
		want     int32
	}{{0, 1}, {math.MaxInt32 - 1, math.MaxInt32}, {math.MaxInt32, -1}, {math.MaxUint32, -1}} {
		a.ReportInventory(test.revision)
		if got != test.want {
			t.Errorf("revision %d: got %d, want %d", test.revision, got, test.want)
		}
	}
}

func TestLatencyAndPing(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("A"), r.ready("B")
	r.time.Store(int64(time.Hour))
	now := time.Hour.Milliseconds()
	a.push(in.KeepAlive{ID: now - 80}, in.KeepAlive{ID: now - 40}, in.KeepAlive{ID: now + 5}, in.KeepAlive{ID: 0})
	if a.Latency() != 70*time.Millisecond {
		t.Errorf("latency %v", a.Latency())
	}
	a.push(in.Ping{Time: 12345})
	if list := pick[*out.Pong](a.read()); len(list) != 1 || list[0].Time != 12345 {
		t.Errorf("got %+v before the tick", list)
	}
	b.read()
	r.tick.Number = latencyEvery - 1
	r.step()
	list := pick[*out.PlayerInfo](b.read())
	if len(list) != 1 || list[0].Mask != tabLatency || len(list[0].Entries) != 2 || list[0].Entries[0].Latency != 70 {
		t.Errorf("got %+v", list)
	}
}

// Everybody hears once in a round of exactly those on the own list, and who has the same players hidden shares what is encoded.
func TestLatenciesLeaveOutWhoIsHidden(t *testing.T) {
	for players, want := range map[int]int{6: 3, tabGroupSize + 8: tabGroupSize + 7} {
		encoded := 0
		r := newRig(t, func(o *Options) { o.Settings.Max = 1000 })
		var all []*client
		for i := range players {
			all = append(all, r.ready(fmt.Sprint("P", i)))
		}
		cow := &entity.Entity{ID: 9000, Type: cowType, UUID: entity.UUID{9}}
		all[0].Hide(cow) // is on no list
		all[1].Hide(all[0].Body())
		all[2].Hide(all[0].Body())
		all[3].Hide(all[0].Body())
		all[3].Hide(all[4].Body())
		if players > 6 {
			for i := 5; i < players; i++ {
				all[i].Hide(all[i-1].Body())
			}
		}
		for _, c := range all {
			c.read()
		}
		r.tape.Refuse = func(m out.Message) error {
			if info, ok := m.(*out.PlayerInfo); ok && info.Mask == tabLatency {
				encoded++
			}
			return nil
		}
		r.tick.Number = latencyEvery - 1
		r.steps(latencyEvery)
		for i, c := range all {
			got := map[[16]byte]int{}
			for _, m := range pick[*out.PlayerInfo](c.read()) {
				for _, e := range m.Entries {
					got[e.ID]++
				}
			}
			for n, other := range all {
				if hides := c.viewer.Hides(other.profile.ID); got[other.profile.ID] != map[bool]int{false: 1}[hides] {
					t.Errorf("player %d of %d hears %d times of %d", i, players, got[other.profile.ID], n)
				}
			}
		}
		if encoded != want {
			t.Errorf("%d lists were made for %d players, want %d", encoded, players, want)
		}
	}
}

// BenchmarkLatencies is the round in which everybody hears of everybody, while a plugin hides one of 300 players from the others.
func BenchmarkLatencies(b *testing.B) {
	for _, hidden := range []bool{false, true} {
		b.Run(fmt.Sprintf("hidden=%v", hidden), func(b *testing.B) {
			r := newRig(b, func(o *Options) { o.Settings.Max = 1000 })
			var all []*client
			for i := range 300 {
				all = append(all, r.ready(fmt.Sprint("P", i)))
				if hidden && i > 0 {
					all[i].Hide(all[0].Body())
				}
			}
			for b.Loop() {
				for range latencyEvery {
					r.now++
					r.sendPings()
				}
				b.StopTimer()
				for _, c := range all {
					c.link.Take()
				}
				b.StartTimer()
			}
		})
	}
}

func TestHide(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("A"), r.ready("B")
	r.steps(4)
	a.read()
	a.Hide(b.Body())
	a.Hide(b.Body())
	r.steps(2)
	if got := kinds(a.read()); got != "PlayerInfoRemove RemoveEntities" {
		t.Errorf("got %s", got)
	}
	b.SetMode(creative)
	b.SetTabName(&text.Text{Value: "Bee"})
	r.tick.Number = latencyEvery - 1
	r.step()
	for _, m := range pick[*out.PlayerInfo](a.read()) {
		for _, e := range m.Entries {
			if e.ID == b.profile.ID {
				t.Errorf("the hidden player is in %+v", m)
			}
		}
	}
	d := r.ready("D")
	a.read()
	a.Hide(d.Body())
	r.step()
	a.read()
	d.Closed(nil)
	r.steps(2)
	if list := kinds(a.read()); list != "SystemChat" {
		t.Errorf("a hidden player leaves with %s", list)
	}
	c := r.ready("C")
	r.steps(3)
	if !c.Viewer().Sees(b.Body()) || a.Viewer().Sees(b.Body()) {
		t.Error("the player is hidden from the wrong ones")
	}
	a.read()
	a.Show(b.Body())
	r.step()
	list := a.read()
	if info := pick[*out.PlayerInfo](list); len(info) != 1 || info[0].Entries[0].Mode != creative || plainText(*info[0].Entries[0].Shown) != "Bee" || len(pick[*out.Bundle](list)) != 1 {
		t.Errorf("got %s", kinds(list))
	}
}

// Plugins hide players in the join event, and then not even their names may reach the client.
func TestHideInTheJoinEvent(t *testing.T) {
	r := newRig(t, nil)
	ghost, friend := r.ready("Ghost"), r.ready("Friend")
	r.plugin.joined = func(p *Player, _ *text.Text) {
		p.Hide(ghost.Body())
		ghost.Hide(p.Body())
		friend.Hide(p.Body())
		friend.Show(p.Body())
	}
	ghost.read()
	friend.read()
	about := func(c *client, other *client) (added, other_ int) {
		for _, m := range c.got {
			switch m := m.(type) {
			case *out.PlayerInfo:
				for _, e := range m.Entries {
					if e.ID == other.profile.ID {
						if m.Mask&tabAdd != 0 {
							added++
						} else {
							other_++
						}
					}
				}
			case *out.PlayerInfoRemove:
				if slices.Contains(m.IDs, other.profile.ID) {
					other_++
				}
			}
		}
		return added, other_
	}
	p := r.join("New")
	r.steps(3)
	p.read()
	ghost.read()
	friend.read()
	if a, o := about(p, ghost); a+o != 0 {
		t.Errorf("the new player hears of the hidden one %d times", a+o)
	}
	if a, o := about(ghost, p); a+o != 0 {
		t.Errorf("the hidden player hears of the new one %d times", a+o)
	}
	if a, _ := about(friend, p); a != 1 {
		t.Errorf("the new player was added %d times", a)
	}
	if a, _ := about(p, friend); a != 1 || !p.Viewer().Sees(friend.Body()) || p.Viewer().Sees(ghost.Body()) {
		t.Errorf("the friend was added %d times", a)
	}
}

func TestModeAndRights(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("A"), r.ready("B")
	r.steps(3)
	a.read()
	b.read()
	a.SetMode(spectator)
	a.SetMode(spectator)
	r.step()
	if list := pick[*out.PlayerInfo](a.read()); len(list) != 1 || list[0].Entries[0].Mode != spectator {
		t.Errorf("got %+v", list)
	}
	if got := kinds(b.read()); got != "PlayerInfo RemoveEntities" {
		t.Errorf("the other player got %s", got)
	}
	if a.May(1, "x") {
		t.Error("everybody is an operator")
	}
	r.access.Ops.Put(port.Access{ID: entity.UUID(a.profile.ID).String(), Level: 3})
	a.Promoted()
	list := a.read()
	if status := pick[*out.EntityStatus](list); len(status) != 1 || status[0].Code.Number != 27 || len(pick[*out.Commands](list)) != 1 || !a.May(3, "x") || a.May(4, "x") {
		t.Errorf("got %s", kinds(list))
	}
}

func TestDataOfAPlayerWhoComesBackAtOnce(t *testing.T) {
	r := newRig(t, nil)
	r.store.block = make(chan struct{})
	for visit := range int32(5) {
		c := r.ready("Steve")
		if n, _ := c.Body().Extra.Int32("visits"); n != visit+1 {
			t.Fatalf("visit %d has the data of visit %d", visit+1, n)
		}
		c.moveTo(8+float64(visit+1), 64, 8)
		r.step()
		if visit%2 == 0 {
			c.Closed(nil)
			r.step()
		}
	}
	close(r.store.block)
	r.Disconnect(text.Plain("bye"))
	r.checkEmpty()
	saved, _ := r.store.Players.Load(context.Background(), profile("Steve").ID)
	if n, _ := saved.Int32("visits"); n != 5 {
		t.Errorf("the disk has visit %d", n)
	}
}

func TestSaving(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Autosave = 10 })
	r.saves.retryAfter = 100 * time.Millisecond
	save := func() error {
		t.Helper()
		var err error
		done := make(chan error, 1)
		r.Save(func(err error) { done <- err })
		select {
		case err = <-done:
		case <-time.After(patience10s):
			t.Fatal("saving takes for ever")
		}
		return err
	}
	if err := save(); err != nil {
		t.Errorf("nothing to save: %v", err)
	}
	const players = 5
	for i := range players {
		r.join(fmt.Sprint("P", i))
	}
	if err := save(); err != nil {
		t.Error(err)
	}
	r.store.fail.Store(true)
	if err := save(); err == nil || strings.Count(err.Error(), "disk is full") != players {
		t.Errorf("got %v", err)
	}
	if n := r.log.count("disk is full"); n < 1 || n > 2 { // the first players may have been tried before the others were ready
		t.Errorf("%d lines in the log", n)
	}
	r.store.fail.Store(false)
	r.until("another try", func() bool {
		r.saves.mu.Lock()
		defer r.saves.mu.Unlock()
		return len(r.saves.pending) == 0
	})
	before := r.store.saves.Load()
	r.steps(10)
	r.until("the autosave", func() bool { return r.store.saves.Load() >= before+players })
}

func TestSavedWhileTheDiskIsSlow(t *testing.T) {
	r := newRig(t, nil)
	r.store.block = make(chan struct{})
	p := r.join("A")
	id := p.profile.ID
	p.end(text.Plain("bye"))
	if c, err := r.Saved(t.Context(), id); err != nil || c == nil {
		t.Errorf("the data of somebody who has just left: %v, %v", c, err)
	}
	close(r.store.block)
	r.until("the write", func() bool { return r.store.saves.Load() > 0 })
	if c, err := r.Saved(t.Context(), id); err != nil || c == nil {
		t.Errorf("the data on the disk: %v, %v", c, err)
	}
	if c, err := r.Saved(t.Context(), [16]byte{9}); err != nil || c != nil {
		t.Errorf("the data of nobody: %v, %v", c, err)
	}
}

// After a crash the players are saved with whatever caused it still there.
func TestOneBrokenPlayerDoesNotStopTheOthersFromBeingSaved(t *testing.T) {
	r := newRig(t, nil)
	a, b, c := r.join("A"), r.join("B"), r.join("C")
	r.game.cursed = a.Body().ID
	r.store.panic = func(id [16]byte) bool { return id == b.profile.ID }
	for range 2 {
		done := make(chan error, 1)
		r.Save(func(err error) { done <- err })
		select {
		case err := <-done:
			if err == nil || !strings.Contains(err.Error(), entity.UUID(a.profile.ID).String()) || !strings.Contains(err.Error(), entity.UUID(b.profile.ID).String()) || strings.Contains(err.Error(), entity.UUID(c.profile.ID).String()) {
				t.Errorf("got %v", err)
			}
		case <-time.After(patience10s):
			t.Fatal("saving takes for ever")
		}
		if data, _ := r.store.Players.Load(context.Background(), c.profile.ID); data == nil {
			t.Error("the third player is not saved")
		}
	}
}

func TestSaverKeepsTheNewestData(t *testing.T) {
	store := &players{}
	s := newSaver(store, &testLog{})
	s.retryAfter = time.Millisecond
	var wg sync.WaitGroup
	for id := range byte(8) {
		wg.Go(func() {
			for n := range int32(200) {
				if n%50 == 7 {
					store.fail.Store(true)
				}
				s.put([16]byte{id}, nbt.NewCompound().Put("n", n))
				if n%50 == 9 {
					store.fail.Store(false)
				}
				if got, err := s.load(context.Background(), [16]byte{id}); err != nil {
					continue
				} else if have, _ := got.Int32("n"); have != n {
					t.Errorf("loaded %d after %d", have, n)
				}
			}
		})
	}
	wg.Wait()
	store.fail.Store(false)
	waitFor(t, "the last write", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.pending)+len(s.writing) == 0 })
	for id := range byte(8) {
		data, _ := store.Players.Load(context.Background(), [16]byte{id})
		if n, _ := data.Int32("n"); n != 199 {
			t.Errorf("the disk has %d", n)
		}
	}
}

// gated is a slow disk. Every write waits for a value in open.
type gated struct {
	fake.Players
	begun chan [16]byte
	open  chan struct{}
}

func (g *gated) Save(ctx context.Context, id [16]byte, data *nbt.Compound) error {
	g.begun <- id
	<-g.open
	return g.Players.Save(ctx, id, data)
}

func TestSeveralFilesAreWrittenAtOnce(t *testing.T) {
	const players = savesInRush + 2*savesAtOnce
	store := &gated{begun: make(chan [16]byte, players+1), open: make(chan struct{})}
	s := newSaver(store, &testLog{})
	for id := range byte(players) {
		s.put([16]byte{id}, nbt.NewCompound().Put("n", int32(1)))
	}
	var busy [16]byte
	for range savesAtOnce {
		busy = <-store.begun
	}
	noMore := func() {
		t.Helper()
		select {
		case id := <-store.begun:
			t.Fatalf("%x is written too early", id)
		case <-time.After(20 * time.Millisecond):
		}
	}
	noMore()
	s.put(busy, nbt.NewCompound().Put("n", int32(2)))
	done := make(chan error, 1)
	s.flush(func(err error) { done <- err })
	for range savesInRush - savesAtOnce {
		if id := <-store.begun; id == busy {
			t.Fatalf("%x is written twice at once", id)
		}
	}
	noMore()
	close(store.open)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for id := range byte(players) {
		want := int32(1)
		if id == busy[0] {
			want = 2
		}
		data, _ := store.Players.Load(t.Context(), [16]byte{id})
		if n, _ := data.Int32("n"); n != want {
			t.Errorf("the disk has %d of player %d, want %d", n, id, want)
		}
	}
}

func TestLookups(t *testing.T) {
	r := newRig(t, nil)
	c := r.join("Steve")
	if r.Of(c.Body().ID) != c.Player || r.ByID(c.profile.ID) != c.Player || r.ByName("STEVE") != c.Player || r.ByName("x") != nil || r.Of(entity.ID(99)) != nil {
		t.Error("the player is not found")
	}
	if c.Brand() != "vanilla" || c.Addr().String() != "10.0.0.1" || c.Mode() != 0 || c.Op() != 0 {
		t.Error("wrong answers about the player")
	}
}

// Clients show an error instead of a message from somebody who is not on their list.
func TestChatOfThoseWhoAreNotOnTheList(t *testing.T) {
	r := newRig(t, nil)
	a, b, c := r.ready("A"), r.ready("B"), r.ready("C")
	a.Hide(b.Body())
	release := make(chan struct{})
	r.plugin.chatting = func(_ context.Context, _ *Player, s *Said) error {
		if s.Content.Value == "last words" {
			<-release
		}
		return nil
	}
	expect := func(reader *client, chats int, line string) {
		t.Helper()
		var list []out.Message
		r.until("the message", func() bool {
			for _, m := range reader.read() {
				switch m := m.(type) {
				case *out.PlayerChat:
					list = append(list, m)
				case *out.DisguisedChat:
					if plainText(m.Name) == "B" && plainText(m.Text) == line {
						list = append(list, m)
					}
				}
			}
			return len(list) > 0
		})
		if n := len(pick[*out.PlayerChat](list)); n != chats || len(list) != 1 {
			t.Errorf("%s got %d chat messages of %d", reader.Login(), n, len(list))
		}
	}
	b.push(in.Chat{Text: "boo"})
	expect(c, 1, "boo")
	expect(a, 0, "boo")
	b.push(in.Chat{Text: "last words"})
	r.step()
	b.Closed(nil)
	r.steps(2)
	close(release)
	expect(c, 0, "last words")
}

func TestSpeakAndOrder(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("A"), r.ready("B")
	p, said := r.players[0], 0
	if p.Login() != "A" {
		p = r.players[1]
	}
	a.read()
	b.read()
	const lines = 50 // far more than a client may type
	for range lines {
		p.Speak("hello  there")
	}
	p.Speak("  ")
	p.Order("home")
	r.until("the chat", func() bool {
		for _, m := range b.read() {
			if c, ok := m.(*out.PlayerChat); ok && c.Content == "hello there" {
				said++
			}
		}
		return said == lines
	})
	if p.Gone() || !slices.Equal(r.commands.lines, []string{"A: home"}) {
		t.Errorf("gone: %v, commands %q", p.Gone(), r.commands.lines)
	}
	p.end(text.Plain("bye"))
	p.Speak("again")
	p.Order("again")
	if len(r.commands.lines) != 1 {
		t.Error("somebody who left gives orders")
	}
}

func TestSetProfile(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("Ann"), r.ready("Bob")
	r.step()
	a.read()
	b.read()
	skin := []out.Property{{Name: "textures", Value: "red", Signature: "signed"}}
	b.SetProfile("Robert", skin)
	r.step()
	for _, c := range []*client{a, b} {
		list := c.read()
		if gone := pick[*out.PlayerInfoRemove](list); len(gone) != 1 || gone[0].IDs[0] != b.Profile().ID {
			t.Errorf("%s: %d players left the list", c.Login(), len(gone))
		}
		info := pick[*out.PlayerInfo](list)
		if len(info) != 1 || info[0].Mask != tabAll || info[0].Entries[0].Name != "Robert" || !slices.Equal(info[0].Entries[0].Properties, skin) {
			t.Errorf("%s gets %v", c.Login(), info)
		}
	}
	if got := kinds(a.got); !strings.HasSuffix(got, "PlayerInfoRemove PlayerInfo RemoveEntities Bundle") {
		t.Errorf("the others get %s", got)
	}
	if !a.Viewer().Sees(b.Body()) {
		t.Error("the player with the new skin is gone")
	}
	respawn := pick[*out.Respawn](b.got)
	if len(respawn) != 1 || respawn[0].Keep != KeepAttributes|KeepMetadata || len(pick[*out.Position](b.got)) == 0 {
		t.Errorf("the player itself gets %s", kinds(b.got))
	}
	if b.Login() != "Bob" {
		t.Errorf("the account is called %s now", b.Login())
	}
	horse := &entity.Entity{ID: 77, Type: cowType, Riders: []entity.ID{b.Body().ID}}
	b.Level().Ents.Add(horse)
	b.Body().Vehicle = horse.ID
	b.SetProfile("Bob", nil)
	if list := pick[*out.Passengers](b.read()); len(list) == 0 || list[0].ID != 77 || !slices.Equal(list[0].Riders, []int32{int32(b.Body().ID)}) {
		t.Errorf("the client is not told what its player rides: %v", list)
	}
	b.Body().Vehicle, horse.Riders = 0, nil
	b.confirm()
	b.push(in.Loaded{})
	r.step()
	b.moveTo(b.pos().X+0.2, 64, 8)
	r.step()
	if b.pos().X == 8 {
		t.Error("the player cannot walk any more")
	}
}

func TestSetProfileInTheJoinEvent(t *testing.T) {
	r := newRig(t, nil)
	a := r.ready("Ann")
	r.plugin.joined = func(p *Player, _ *text.Text) { p.SetProfile("Robert", nil) }
	b := r.join("Bob")
	r.step()
	if info := pick[*out.PlayerInfo](a.read()); len(info) != 1 || info[0].Entries[0].Name != "Robert" {
		t.Errorf("the others get %v", info)
	}
	b.read()
	if n := len(pick[*out.Respawn](b.got)); n != 0 {
		t.Error("the player respawns before it has seen anything")
	}
}

// TestDismissedPlayersLeaveAfterwards sends somebody away while a message is handled, and somebody else between two ticks.
func TestDismissedPlayersLeaveAfterwards(t *testing.T) {
	r := newRig(t, nil)
	c, d := r.ready("Steve"), r.ready("Alex")
	heard := 0
	Handle(r.Service, func(p *Player, _ in.Pong) {
		heard++
		p.Dismiss(text.Plain("away"))
		if _, closed := c.link.Closed(); closed || p.Gone() {
			t.Error("Steve leaves before his message is through")
		}
	})
	c.push(in.Pong{ID: 1}, in.Pong{ID: 2})
	r.step()
	if reason, closed := c.link.Closed(); !closed || !c.Gone() || reason != text.Plain("away") || heard != 1 {
		t.Errorf("gone %v, closed %v with %v after %d messages", c.Gone(), closed, reason, heard)
	}
	d.Dismiss(text.Plain("away"))
	d.Dismiss(text.Plain("twice"))
	if d.Gone() {
		t.Error("Alex leaves at once")
	}
	if r.step(); !d.Gone() {
		t.Error("Alex stays")
	}
}

func TestLongCommandsInTheLog(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.LogCommands = true })
	c := r.ready("Steve")
	line := strings.Repeat("é", 16_000)
	c.push(in.RunCommand{Line: line})
	r.step()
	if len(r.commands.lines) != 1 || r.commands.lines[0] != "Steve: "+line {
		t.Error("the command did not run as it was typed")
	}
	if said := r.log.find("issued server command"); len(said) > longestLogged+100 || !utf8.ValidString(said) || !strings.HasSuffix(said, "... (32000 bytes)") {
		t.Errorf("%d bytes in the log, the end is %q", len(said), said[max(0, len(said)-30):])
	}
}

func TestManyMessagesAreSharedOutOverTicks(t *testing.T) {
	r := newRig(t, nil)
	var got []int32
	Handle(r.Service, func(_ *Player, m in.Pong) { got = append(got, m.ID) })
	c := r.ready("Steve")
	const all = 5*mostAtOnce + 7
	for i := range int32(all) {
		c.push(in.Pong{ID: i})
	}
	for tick := 1; len(got) < all; tick++ {
		before := len(got)
		if r.step(); len(got)-before > mostAtOnce || len(got) == before {
			t.Fatalf("tick %d deals with %d messages", tick, len(got)-before)
		}
	}
	if !slices.IsSorted(got) {
		t.Error("the messages came in another order")
	}
}
