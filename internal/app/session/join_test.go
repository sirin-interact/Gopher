package session

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func kinds(list []out.Message) string {
	names := make([]string, len(list))
	for i, m := range list {
		names[i] = strings.TrimPrefix(fmt.Sprintf("%T", m), "*out.")
	}
	return strings.Join(names, " ")
}

func TestJoinOrder(t *testing.T) {
	r := newRig(t, func(o *Options) {
		o.Events = nil
		o.Static = []out.Message{&out.Recipes{}}
	})
	steve := r.join("Steve")
	want := "Login ServerInfo Recipes EntityStatus Commands Abilities Health EntityData Position Border Time SpawnPoint Event PlayerInfo PlayerInfo SystemChat " +
		"Center *publishtest.Chunk"
	first := steve.read()
	if got := kinds(first); !strings.HasPrefix(got, want) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	login := first[0].(*out.Login)
	if info := first[1].(*out.ServerInfo); info.MOTD != r.Settings().MOTD {
		t.Errorf("the message of the day is %v", info.MOTD)
	}
	if login.Entity != int32(steve.Body().ID) || login.MaxPlayers != 20 || login.View != 4 || login.Spawn.Previous != -1 || login.SecureChat {
		t.Errorf("login: %+v", login)
	}
	if e := pick[*out.Event](first)[0]; e.Code != waitForChunks {
		t.Errorf("event %d", e.Code)
	}

	alex := r.join("Alex")
	r.step()
	for _, c := range []*client{steve, alex} {
		other := alex
		if c == alex {
			other = steve
		}
		c.confirm()
		listed := false
		for _, m := range c.got {
			switch m := m.(type) {
			case *out.PlayerInfo:
				listed = listed || m.Mask&tabAdd != 0 && slices.ContainsFunc(m.Entries, func(e out.InfoEntry) bool { return e.ID == other.profile.ID })
			case *out.Bundle:
				if !listed {
					t.Errorf("%s sees %s before it is on the list", c.Login(), other.Login())
				}
			}
		}
	}
	r.steps(3)
	if !steve.Viewer().Sees(alex.Body()) || !alex.Viewer().Sees(steve.Body()) {
		t.Error("they do not see each other")
	}
	if !r.log.has("Alex[/10.0.0.1:2] logged in with entity id 2 at ([minecraft:overworld]8, 64, 8)") || !r.log.has("multiplayer.player.joined Alex") {
		t.Errorf("log: %q", r.log.lines)
	}
}

func TestJoinMetadataIncludesPluginChanges(t *testing.T) {
	r := newRig(t, nil)
	r.plugin.joined = func(p *Player, _ *text.Text) {
		p.Body().Meta[0] = byte(8)
	}
	steve := r.join("Steve")
	first := steve.read()
	data := pick[*out.EntityData](first)
	if len(data) != 1 || data[0].ID != int32(steve.Body().ID) || len(data[0].Fields) == 0 ||
		data[0].Fields[0].Index != 0 || data[0].Fields[0].Value != byte(8) {
		t.Fatalf("expected the plugin's metadata exactly once, got %s: %+v", kinds(first), data)
	}
}

func TestJoiningUnderANewName(t *testing.T) {
	r := newRig(t, nil)
	r.store.last = map[string]string{"Alex": "Sandy", "Steve": "STEVE"}
	r.join("Steve")
	r.join("Alex")
	r.join("Kai")
	for _, want := range []string{"multiplayer.player.joined Steve", "multiplayer.player.joined.renamed Alex Sandy", "multiplayer.player.joined Kai"} {
		if !r.log.has(want) {
			t.Errorf("no %q in the log: %q", want, r.log.lines)
		}
	}
}

func TestModesThatAreForced(t *testing.T) {
	r := newRig(t, nil)
	var asked string
	r.game.mode, r.game.force = 0, func(p *Player) int8 {
		asked = fmt.Sprint(p.Login(), p.Body().ID, len(r.Players()), p.Level() == r.game.level, p.Body().Body.Pos)
		return creative
	}
	steve := r.join("Steve")
	if login := pick[*out.Login](steve.read())[0]; login.Spawn.Mode != creative || login.Spawn.Previous != -1 {
		t.Errorf("login: %+v", login.Spawn)
	}
	if asked != "Steve1 0 true {8 64 8}" {
		t.Errorf("asked with %q", asked)
	}
	for _, m := range pick[*out.PlayerInfo](steve.got) {
		if m.Mask&tabAdd != 0 && m.Entries[0].Mode != creative {
			t.Errorf("the list has %+v", m.Entries[0])
		}
	}
}

func TestAdmission(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Max = 2 })
	bans, addresses := r.access.Bans, r.access.AddressBans
	id := func(name string) string { return entity.UUID(profile(name).ID).String() }
	expect := func(name, reason string) {
		t.Helper()
		v := r.admit(r.attempt(name))
		if got := plainText(v.Reason); v.OK != (reason == "") || !v.OK && got != reason {
			t.Errorf("%s: %v %q, want %q", name, v.OK, got, reason)
		}
	}
	expect("Steve", "")
	bans.Put(port.Access{ID: id("Steve"), Reason: "griefing"})
	expect("Steve", "multiplayer.disconnect.banned.reason griefing")
	bans.Put(port.Access{ID: id("Steve"), Expires: time.Now().Add(time.Hour)})
	expect("Steve", "multiplayer.disconnect.banned.reason multiplayer.disconnect.banned.reason.default")
	bans.Put(port.Access{ID: id("Steve"), Expires: time.Now().Add(-time.Hour)})
	expect("Steve", "")

	addresses.Put(port.Access{ID: "10.0.0.1"})
	expect("Steve", "multiplayer.disconnect.banned_ip.reason multiplayer.disconnect.banned.reason.default")
	addresses.Remove("10.0.0.1")
	addresses.Put(port.Access{ID: "2001:db8:0:0:0:0:0:1"})
	away := r.attempt("Steve")
	if away.Remote = netip.MustParseAddrPort("[2001:db8::1]:5"); r.admit(away).OK {
		t.Error("a banned address of IPv6 gets in")
	}
	addresses.Remove("2001:db8:0:0:0:0:0:1")

	r.Change(func(s *Settings) { s.Whitelist = true; s.NotWhitelisted = text.Plain("friends only") })
	expect("Steve", "friends only")
	r.access.Whitelist.Put(port.Access{ID: id("Steve")})
	expect("Steve", "")
	expect("Alex", "friends only")
	r.access.Ops.Put(port.Access{ID: id("Alex"), Level: 4})
	expect("Alex", "")
	r.Change(func(s *Settings) { s.Whitelist = false })

	a, b := r.join("A"), r.join("B")
	expect("C", "multiplayer.disconnect.server_full")
	r.access.Ops.Put(port.Access{ID: id("Alex"), Level: 4})
	expect("Alex", "multiplayer.disconnect.server_full")
	r.access.Ops.Put(port.Access{ID: id("Alex"), Level: 4, Bypasses: true})
	expect("Alex", "")
	expect("A", "") // takes its own place
	if got := a.ended(); got != "multiplayer.disconnect.duplicate_login" || !a.Gone() || b.Gone() {
		t.Errorf("the old session ended with %q", got)
	}
}

func TestPluginsDecideAboutLogins(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Max = 0 })
	r.plugin.preLogin = func(a port.LoginAttempt, v *port.Admission) error {
		switch a.Profile.Name {
		case "Denied":
			v.OK, v.Reason = false, text.Plain("no")
		case "Renamed":
			v.Profile = profile("Other")
		case "Lost":
			return errors.New("no plugin host")
		}
		return nil
	}
	r.plugin.login = func(a port.LoginAttempt, v *port.Admission) { v.OK = a.Profile.Name != "Late" }
	for name, want := range map[string]string{"Denied": "no", "Late": "multiplayer.disconnect.server_full", "Lost": plainText(r.closed().message)} {
		if v := r.admit(r.attempt(name)); v.OK || plainText(v.Reason) != want {
			t.Errorf("%s: %v %q", name, v.OK, plainText(v.Reason))
		}
	}
	a := r.attempt("Renamed")
	if v := r.admit(a); !v.OK || v.Profile.Name != "Other" {
		t.Errorf("got %+v", v)
	}
	a.Profile = profile("Other")
	if c, err := r.connect(context.Background(), a, in.Settings{}); err != nil || c.Login() != "Other" {
		t.Errorf("the renamed player cannot join: %v", err)
	}
}

func TestOnlyAdmittedPlayersJoin(t *testing.T) {
	r := newRig(t, nil)
	join := func(a port.LoginAttempt) error {
		t.Helper()
		_, err := r.connect(context.Background(), a, in.Settings{})
		return err
	}
	a := r.attempt("Steve")
	if join(a) == nil {
		t.Error("joined without admission")
	}
	r.admit(a)
	other := a
	other.Remote = r.attempt("Steve").Remote
	if join(other) == nil {
		t.Error("joined from another connection")
	}
	if err := join(a); err != nil {
		t.Error(err)
	}
	if join(a) == nil {
		t.Error("joined twice with one admission")
	}
	if r.Online() != 1 {
		t.Errorf("%d players", r.Online())
	}
}

// Everybody who was let in before the plugins were lost has to log in again, wherever the login has got to.
func TestJoinAfterThePluginHostWasLost(t *testing.T) {
	r := newRig(t, nil)
	lose := func() { r.Accept(false); r.Accept(true) }

	a := r.attempt("Admitted")
	r.admit(a)
	lose()
	_, err := r.connect(context.Background(), a, in.Settings{})
	if !errors.Is(err, errClosed) {
		t.Errorf("admitted before: %v", err)
	}

	a = r.attempt("Checked")
	r.plugin.preLogin = func(port.LoginAttempt, *port.Admission) error { // on the goroutine of the connection
		r.gate.set(false)
		r.gate.set(true)
		return nil
	}
	if v := r.admit(a); v.OK {
		t.Error("admitted although the plugins were lost during the check")
	}
	r.plugin.preLogin = nil
	r.plugin.login = func(port.LoginAttempt, *port.Admission) { lose() }
	if v := r.admit(a); v.OK {
		t.Error("admitted although the plugins were lost during the login event")
	}
	r.plugin.login = nil

	a = r.attempt("Queued")
	r.admit(a)
	done := make(chan error, 1)
	go func() {
		_, err := r.Join(context.Background(), &nobody{remote: a.Remote}, port.Player{Profile: a.Profile})
		done <- err
	}()
	waitFor(t, "the queued join", func() bool { r.loop.mu.Lock(); defer r.loop.mu.Unlock(); return len(r.loop.queue) > 0 })
	lose()
	r.steps(2)
	if err := <-done; !errors.Is(err, errClosed) {
		t.Errorf("queued before: %v", err)
	}

	r.Accept(false)
	if v := r.admit(r.attempt("Closed")); v.OK {
		t.Error("admitted while the server is closed")
	}
	r.Accept(true)
	r.join("Fresh")
	if r.Online() != 1 {
		t.Errorf("%d players", r.Online())
	}
}

func TestLeavingAtAnyPointLeavesNothing(t *testing.T) {
	r := newRig(t, nil)
	witness := r.ready("Witness")
	before := runtime.NumGoroutine()
	left := errors.New("gone")
	for name, leave := range map[string]func(){
		"while the data is loaded": func() {
			a := r.attempt("A")
			r.admit(a)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if _, err := r.connect(ctx, a, in.Settings{}); err == nil {
				t.Error("joined with an ended context")
			}
		},
		"in the queue": func() {
			a := r.attempt("A")
			r.admit(a)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() {
				_, err := r.Join(ctx, &nobody{remote: a.Remote}, port.Player{Profile: a.Profile})
				done <- err
			}()
			waitFor(t, "the queued join", func() bool { r.loop.mu.Lock(); defer r.loop.mu.Unlock(); return len(r.loop.queue) > 0 })
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("got %v", err)
			}
		},
		"unreadable data": func() {
			r.store.fail.Store(true)
			defer r.store.fail.Store(false)
			a := r.attempt("Stranger")
			r.admit(a)
			if _, err := r.connect(context.Background(), a, in.Settings{}); err == nil {
				t.Error("joined without data")
			}
		},
		"broken data": func() {
			r.game.broken = true
			defer func() { r.game.broken = false }()
			a := r.attempt("A")
			r.admit(a)
			if _, err := r.connect(context.Background(), a, in.Settings{}); err == nil {
				t.Error("joined with broken data")
			}
		},
		"kicked by the join event": func() {
			r.plugin.joined = func(p *Player, _ *text.Text) { p.Kick(text.Plain("not today")) }
			defer func() { r.plugin.joined = nil }()
			a := r.attempt("A")
			r.admit(a)
			c, err := r.connect(context.Background(), a, in.Settings{})
			if !errors.Is(err, errGone) || c.ended() != "not today" {
				t.Errorf("%v, %q", err, c.ended())
			}
		},
		"before the first tick": func() { r.join("A").Closed(left) },
		"during the first chunks": func() {
			c := r.join("A")
			r.step()
			c.Closed(left)
			c.Closed(left)
		},
		"before the world is shown": func() {
			c := r.join("A")
			r.steps(5)
			c.confirm()
			r.step()
			c.Closed(left)
		},
		"in the game": func() {
			c := r.ready("A")
			r.steps(5)
			c.Closed(left)
		},
		"kicked in a move": func() {
			c := r.ready("A")
			r.plugin.moving = func(p *Player, _ *Place) bool { p.Kick(text.Plain("no")); return true }
			defer func() { r.plugin.moving = nil }()
			c.moveTo(9, 64, 9)
			c.push(in.Chat{Text: "hi"})
			r.step()
		},
	} {
		leave()
		r.steps(3)
		if n := r.Online(); n != 1 {
			t.Fatalf("%s: %d players are left", name, n)
		}
		if n := len(r.game.level.Ents.InChunk(geom.ChunkPos{})); n != 1 {
			t.Errorf("%s: %d entities are left", name, n)
		}
	}
	witness.read()
	known := map[[16]byte]int{}
	for _, m := range witness.got {
		switch m := m.(type) {
		case *out.PlayerInfo:
			if m.Mask&tabAdd != 0 {
				known[m.Entries[0].ID]++
			}
		case *out.PlayerInfoRemove:
			known[m.IDs[0]]--
		}
	}
	for id, n := range known {
		if name := strings.TrimRight(string(id[:]), "\x00"); name != "Witness" && n > 0 {
			t.Errorf("%s is still on the list", name)
		}
	}
	witness.Closed(left)
	r.steps(2)
	r.checkEmpty()
	waitFor(t, "the goroutines", func() bool { return runtime.NumGoroutine() <= before })
}

// TestSentAwayWhileEntering: plugins hear of players who are not completely in the world yet, and may not want them.
func TestSentAwayWhileEntering(t *testing.T) {
	r := newRig(t, nil)
	var now func(*Player)
	places := map[string]func(){
		"when the mode is forced":    func() { r.game.force = func(p *Player) int8 { now(p); return 0 } },
		"when the place is settled":  func() { r.plugin.settling = func(p *Player, _ *Place) { now(p) } },
		"when it comes to the level": func() { r.game.enters = func(e *entity.Entity) { now(r.Of(e.ID)) } },
	}
	for name, hear := range places {
		for _, again := range []bool{false, true} {
			hear()
			left, asked := 0, 0
			r.plugin.left = func(p *Player, _ *text.Text) {
				if left++; p.Gone() || r.ByName("a") != p || r.game.level.Ents.ByID(p.Body().ID) == nil {
					t.Errorf("%s: it is not in the world when others hear that it leaves", name)
				}
			}
			r.plugin.kicking = func(*Player, *text.Text) bool { asked++; return true }
			r.plugin.joined = func(*Player, *text.Text) { t.Errorf("%s: it joins although it has gone", name) }
			now = func(p *Player) {
				if again {
					p.Reconfigure()
				}
				p.Kick(text.Plain("not today"))
				p.Kick(text.Plain("nor tomorrow"))
				p.Reconfigure()
			}
			a := r.attempt("A")
			r.admit(a)
			c, err := r.connect(context.Background(), a, in.Settings{})
			if again && (err != nil || c.ended() != "" || asked != 0) || !again && (!errors.Is(err, errGone) || c.ended() != "not today" || asked != 1) {
				t.Errorf("%s, to come again %v: %v, %q, asked %d times", name, again, err, c.ended(), asked)
			}
			if left != 1 {
				t.Errorf("%s, to come again %v: left %d times", name, again, left)
			}
			r.steps(3)
			r.game.force, r.game.enters, r.plugin.settling, r.plugin.joined, r.plugin.left, r.plugin.kicking = nil, nil, nil, nil, nil, nil
			r.passes.mu.Lock()
			clear(r.passes.list)
			r.passes.mu.Unlock()
			r.checkEmpty()
		}
	}
}

func TestLeaveFiresWhileThePlayerIsThere(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("A"), r.ready("B")
	r.plugin.left = func(p *Player, m *text.Text) {
		if p != b.Player || r.ByName("b") != p || r.game.level.Ents.ByID(p.Body().ID) == nil || p.Gone() {
			t.Error("the player is gone before the event")
		}
		p.Kick(text.Plain("again"))
		m.Value = nil
	}
	a.read()
	b.Closed(errFlood)
	r.steps(2)
	list := a.read()
	if len(pick[*out.PlayerInfoRemove](list)) != 1 || len(pick[*out.SystemChat](list)) != 0 || len(pick[*out.RemoveEntities](list)) != 1 {
		t.Errorf("got %s", kinds(list))
	}
	if !r.log.has("B lost connection: disconnect.exceeded_packet_rate") {
		t.Errorf("log: %q", r.log.lines)
	}
	if err := b.Push(in.TickEnd{}); err == nil {
		t.Error("the session still takes messages")
	}
}

// TestKickedAfterPluginsHear: plugins still use the connection of somebody who is kicked while they hear that he leaves.
func TestKickedAfterPluginsHear(t *testing.T) {
	for name, kick := range map[string]func(*rig, *Player){
		"kicked":  func(_ *rig, p *Player) { p.Kick(text.Plain("enough")) },
		"evicted": func(r *rig, p *Player) { r.evict(p.profile.ID) },
		"stopped": func(r *rig, _ *Player) { r.Disconnect(text.Plain("enough")) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			c := r.ready("A")
			heard := 0
			r.plugin.left = func(p *Player, _ *text.Text) {
				heard++
				if c.ended() != "" {
					t.Error("the connection is closed before the event")
				}
				if err := c.Push(in.TickEnd{}); err != nil {
					t.Errorf("a message of the client during the event: %v", err)
				}
				p.Kick(text.Plain("again"))
			}
			kick(r, c.Player)
			if why := c.ended(); heard != 1 || why == "" || why == "again" || !c.Gone() {
				t.Errorf("heard %d times, disconnected with %q, gone %v", heard, why, c.Gone())
			}
		})
	}
}

// steadyLink leads through handlers of plugins.
type steadyLink struct {
	port.Link
	kept, times int
	gone        chan struct{} // nil while the client is there
}

func (l *steadyLink) Keep() (release func(), gone <-chan struct{}) {
	l.times++
	if l.gone != nil {
		return nil, l.gone
	}
	l.kept++
	return func() { l.kept-- }, nil
}

// TestConnectionsAreSteady: the handlers of plugins neither come nor go during the events of somebody who leaves.
func TestConnectionsAreSteady(t *testing.T) {
	for name, end := range map[string]func(*rig, *Player){
		"kicked":       func(_ *rig, p *Player) { p.Kick(text.Plain("enough")) },
		"evicted":      func(r *rig, p *Player) { r.evict(p.profile.ID) },
		"reconfigured": func(_ *rig, p *Player) { p.Reconfigure() },
	} {
		for _, going := range []bool{false, true} {
			t.Run(fmt.Sprint(name, ", going ", going), func(t *testing.T) {
				r := newRig(t, nil)
				c := r.ready("A")
				l := &steadyLink{Link: c.link}
				c.Player.link = l
				waited := 0
				if going {
					l.gone = make(chan struct{})
					r.loop.wait = func(done <-chan struct{}) {
						waited++
						if done != (<-chan struct{})(l.gone) {
							t.Error("waits for something else")
						}
					}
				}
				check := func() {
					if (l.kept == 1) == going || (waited == 1) != going {
						t.Errorf("held %d times, waited %d times", l.kept, waited)
					}
				}
				r.plugin.kicking = func(*Player, *text.Text) bool { check(); return true }
				r.plugin.left = func(*Player, *text.Text) { check() }
				end(r, c.Player)
				if l.kept != 0 || l.times != 1 || !c.Gone() {
					t.Errorf("held %d times, asked %d times, gone %v", l.kept, l.times, c.Gone())
				}
			})
		}
	}

	r := newRig(t, nil)
	c := r.ready("A")
	l := &steadyLink{Link: c.link}
	c.Player.link = l
	r.plugin.kicking = func(*Player, *text.Text) bool { return false }
	c.Kick(text.Plain("enough"))
	if l.kept != 0 || l.times != 1 || c.Gone() {
		t.Errorf("after a kick that a plugin has refused: held %d times, asked %d times, gone %v", l.kept, l.times, c.Gone())
	}
	c.Closed(errFlood)
	r.steps(2)
	if l.times != 1 || !c.Gone() {
		t.Errorf("after the end of the connection: asked %d times, gone %v", l.times, c.Gone())
	}
}

func TestReconfigure(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.Reconfigure()
	if list := c.read(); kinds(list[len(list)-1:]) != "Reconfigure" {
		t.Errorf("got %s", kinds(list))
	}
	if r.Online() != 0 {
		t.Error("the player is still there")
	}
	c.push(in.TickEnd{}, in.Reconfigured{})
	again, err := r.connect(context.Background(), port.LoginAttempt{Profile: c.profile, Remote: c.link.Addr}, in.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	if visits, _ := again.Body().Extra.Int32("visits"); visits != 2 {
		t.Errorf("visit %d", visits)
	}
	if n := len(pick[*out.Login](again.read())); n != 1 {
		t.Errorf("%d logins", n)
	}
}

func TestReconfigureInTheJoinEvent(t *testing.T) {
	r := newRig(t, nil)
	r.plugin.joined = func(p *Player, _ *text.Text) { p.Reconfigure() }
	a := r.attempt("Steve")
	r.admit(a)
	first, err := r.connect(context.Background(), a, in.Settings{})
	if err != nil || r.Online() != 0 {
		t.Fatalf("got %v, %d online", err, r.Online())
	}
	if list := first.read(); kinds(list[len(list)-1:]) != "Reconfigure" {
		t.Errorf("got %s", kinds(list))
	}
	first.push(in.TickEnd{}, in.Reconfigured{})
	r.plugin.joined = nil
	if _, err := r.connect(context.Background(), a, in.Settings{}); err != nil || r.Online() != 1 {
		t.Errorf("got %v, %d online", err, r.Online())
	}
}

func TestStatus(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Max = 100 })
	for i := range 15 {
		r.join(fmt.Sprint("Player", i))
	}
	s := r.Status(context.Background(), port.StatusQuery{})
	if s.Online != 15 || s.Max != 100 || len(s.Sample) != sampleSize || plainText(s.MOTD) != "hello" {
		t.Errorf("got %+v", s)
	}
	seen := map[string]bool{}
	for _, p := range s.Sample {
		seen[p.Name] = true
	}
	if len(seen) != sampleSize {
		t.Errorf("sample %v", seen)
	}
	r.Players()[0].unlisted.Store(true)
	r.Change(func(s *Settings) { s.Anonymous = true })
	if s := r.Status(context.Background(), port.StatusQuery{}); len(s.Sample) != 0 || s.Online != 15 {
		t.Errorf("got %+v", s)
	}
	r.Change(func(s *Settings) { s.Hidden = true })
	if s := r.Status(context.Background(), port.StatusQuery{}); !s.Hidden || s.Online != 15 {
		t.Errorf("got %+v", s)
	}
}

func TestDisconnectEndsEverySession(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.join("A"), r.join("B")
	r.Disconnect(text.Plain("bye"))
	if a.ended() != "bye" || b.ended() != "bye" || r.Online() != 0 {
		t.Errorf("%q, %q, %d online", a.ended(), b.ended(), r.Online())
	}
	r.checkEmpty()
}

func TestPassesDoNotPileUp(t *testing.T) {
	var now time.Duration
	p := passes{now: func() time.Duration { return now }}
	r := &rig{TB: t}
	for i := range 5 * manyPasses {
		now += 10 * time.Millisecond
		p.give([16]byte{byte(i), byte(i >> 8), byte(i >> 16)}, r.attempt("x").Remote, pass{opening: 1})
	}
	if n := len(p.list); n > 2*manyPasses {
		t.Errorf("%d passes", n)
	}
}

func reasonOf(err error) string {
	if e, ok := err.(interface{ Reason() text.Text }); ok {
		return plainText(e.Reason())
	}
	return ""
}

func TestTheListsAreAskedAgainWhenAPlayerEnters(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Max = 2 })
	admitted := func(name string) port.LoginAttempt {
		t.Helper()
		a := r.attempt(name)
		if v := r.admit(a); !v.OK {
			t.Fatalf("%s: %s", name, plainText(v.Reason))
		}
		return a
	}
	enter := func(a port.LoginAttempt, want string) {
		t.Helper()
		_, err := r.connect(context.Background(), a, in.Settings{})
		if got := reasonOf(err); got != want || (err == nil) != (want == "") {
			t.Errorf("%s: %q, want %q", a.Profile.Name, got, want)
		}
	}
	a, b, c, banned := admitted("A"), admitted("B"), admitted("C"), admitted("Banned")
	r.access.Bans.Put(port.Access{ID: entity.UUID(banned.Profile.ID).String(), Reason: "late"})
	enter(banned, "multiplayer.disconnect.banned.reason late")
	enter(a, "")
	enter(b, "")
	enter(c, "multiplayer.disconnect.server_full")
	if r.Online() != 2 {
		t.Errorf("%d players", r.Online())
	}
	enter(admitted("A"), "")

	r.plugin.login = func(_ port.LoginAttempt, v *port.Admission) { v.OK = true }
	guest := admitted("Guest")
	r.plugin.login = nil
	enter(guest, "")
	p := r.ByName("Guest")
	remote := p.link.Remote()
	p.Reconfigure()
	enter(port.LoginAttempt{Profile: guest.Profile, Remote: remote}, "")
}

// TestCrowdOfGoodbyes: plugins may take long for each, so there is one at a time in the order in which the connections were lost.
func TestCrowdOfGoodbyes(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Max = 9 })
	var all []*client
	for i := range 9 {
		all = append(all, r.ready(fmt.Sprint("P", i)))
	}
	var order []string
	r.plugin.left = func(p *Player, _ *text.Text) { order = append(order, p.Login()) }
	for _, c := range all {
		c.Closed(nil)
	}
	for before := 0; len(order) < len(all); before = len(order) {
		if r.step(); len(order) > before+1 {
			t.Fatalf("%d players left at once", len(order)-before)
		}
		if len(order) == 1 {
			if v := r.admit(r.attempt("New")); !v.OK {
				t.Errorf("the places of those who are leaving are taken: %s", plainText(v.Reason))
			}
			if v := r.admit(r.attempt("P8")); !v.OK || !slices.Contains(order, "P8") {
				t.Errorf("P8 comes back before it has left: %v, %v", v, order)
			}
		}
	}
	r.steps(len(all))
	if len(order) != len(all) || order[0] != "P0" || order[len(all)-1] != "P7" {
		t.Errorf("left: %v", order)
	}
}

func TestJoinsInOneTick(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Joins = 2 })
	var admitted []port.LoginAttempt
	for i := range 6 {
		admitted = append(admitted, r.attempt(fmt.Sprint("P", i)))
		r.admit(admitted[i])
	}
	join := func(ctx context.Context, i int) <-chan error {
		a, end := admitted[i], make(chan error, 1)
		go func() {
			_, err := r.Join(ctx, &nobody{remote: a.Remote}, port.Player{Profile: a.Profile})
			end <- err
		}()
		waitFor(t, "the join", func() bool { r.loop.pump(); return r.Online()+len(r.passage.in) > i })
		return end
	}
	wantEnd := func(end <-chan error, want error) {
		t.Helper()
		select {
		case err := <-end:
			if !errors.Is(err, want) {
				t.Errorf("a join ended with %v, want %v", err, want)
			}
		case <-time.After(patience10s):
			t.Error("a connection still waits")
		}
	}
	ctx, giveUp := context.WithCancel(context.Background())
	var ends []<-chan error
	for i := range 4 {
		ends = append(ends, join(context.Background(), i))
	}
	impatient, late := join(ctx, 4), join(context.Background(), 5)
	for _, want := range []int{2, 4} {
		for range 10 { // as often as the engine likes before the next tick
			r.loop.pump()
		}
		if r.Online() != want {
			t.Errorf("%d players are in, want %d", r.Online(), want)
		}
		if want == 4 {
			break
		}
		r.step()
	}
	for _, end := range ends {
		wantEnd(end, nil)
	}
	giveUp()
	wantEnd(impatient, context.Canceled)
	r.Accept(false)
	wantEnd(late, errClosed)
	r.Accept(true)
	r.step()
	r.join("Fresh")
	if r.Online() != 5 || len(r.passage.in) != 0 {
		t.Errorf("%d players are in and %d wait", r.Online(), len(r.passage.in))
	}
}

func TestJoinsWaitForSpareTime(t *testing.T) {
	cost, left := 10*time.Millisecond, time.Duration(0)
	r := newRig(t, func(o *Options) { o.Left = func() time.Duration { return left } })
	r.game.spot = func(port.Profile) geom.Vec3 {
		r.time.Add(int64(cost))
		left = max(left-cost, 0)
		return geom.Vec3{X: 8, Y: floor, Z: 8}
	}
	const players = 24
	var admitted []port.LoginAttempt
	for i := range players {
		admitted = append(admitted, r.attempt(fmt.Sprint("P", i)))
		r.admit(admitted[i])
	}
	for i, a := range admitted {
		go r.Join(context.Background(), &nobody{remote: a.Remote}, port.Player{Profile: a.Profile})
		waitFor(t, "the join", func() bool { r.loop.pump(); return r.Online()+len(r.passage.in) > i })
	}
	between := func(spare time.Duration) (came int) {
		before := r.Online()
		left = spare
		for range players {
			r.loop.pump()
		}
		left = 0
		return r.Online() - before
	}
	if r.Online() != 1 {
		t.Fatalf("%d players came although only the first one costs nothing as far as anybody knows", r.Online())
	}
	r.step()
	const ms = time.Millisecond
	for i, tick := range []struct {
		cost, spare time.Duration
		came        int
	}{
		{10 * ms, 35 * ms, 3}, {10 * ms, 5 * ms, 0}, {10 * ms, 5 * ms, 1}, {10 * ms, 25 * ms, 2}, {10 * ms, 0, 0}, {10 * ms, 0, 1}, {10 * ms, 0, 1},
		{100 * ms, 45 * ms, 1}, {100 * ms, 0, 0}, {100 * ms, 0, 0}, {100 * ms, 0, 1}, {100 * ms, 0, 0}, {100 * ms, 0, 1}, {1 * ms, 0, 0}, {1 * ms, 0, 1},
		{1 * ms, 0, 0}, {1 * ms, 0, 1}, {1 * ms, 0, 1}, {1 * ms, 0, 1},
	} {
		cost = tick.cost
		if came := between(tick.spare); came != tick.came {
			t.Errorf("tick %d: %d players came in %v, want %d", i, came, tick.spare, tick.came)
		}
		r.step()
	}
}

// TestSilentPlugins: a plugin that hangs costs neither the entry in the server list nor the reason why nobody can join.
func TestSilentPlugins(t *testing.T) {
	r := newRig(t, func(o *Options) {
		o.Events = &events{
			ping: func(ctx context.Context) { <-ctx.Done() },
			preLogin: func(port.LoginAttempt, *port.Admission) error {
				return fmt.Errorf("event: %w", context.DeadlineExceeded)
			},
		}
	})
	begin := time.Now()
	if reply := r.Status(t.Context(), port.StatusQuery{}); reply.Max != 20 || time.Since(begin) > 15*time.Second {
		t.Errorf("the status is %+v after %v", reply, time.Since(begin))
	}
	r.during(func() {
		if _, err := r.Admit(t.Context(), r.attempt("Steve")); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("the login ends with %v, which has no reason for the player", err)
		}
	})
}
