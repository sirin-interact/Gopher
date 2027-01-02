package plugapi

import (
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestPlayers(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		online, err := core.ServerOnline()
		if err != nil || len(online) != 1 {
			t.Fatalf("online %+v, %v", online, err)
		}
		if p := online[0]; p.Name != "Steve" || p.Base.ID != c.id || p.Profile.ID != idFor("Steve") || p.Locale != "de_de" || p.Address != "192.0.2.1:1" {
			t.Errorf("player %+v", p)
		}
		if len(r.host.players) != 1 || r.host.players[0].Name != "Steve" {
			t.Errorf("the host heard of %+v", r.host.players)
		}

		stacks := []item.Stack{r.stones(1), r.stones(2)}
		if err := core.PlayerSetInvAll(c.id, stacks); err != nil {
			t.Error(err)
		}
		if all, _ := core.PlayerInvAll(c.id); len(all) != 43 || !slices.Equal(all[:2], stacks) || !all[2].Empty() {
			t.Errorf("content %v", all)
		}
		if it, _ := core.PlayerInvItem(c.id, -1); it != r.stones(1) {
			t.Errorf("the selected slot holds %v", it)
		}
		_, err = core.PlayerInvItem(c.id, 43)
		r.wantErr("slot 43", err, ErrArgument)
		changes, err := core.PlayerInvChanges(c.id, 0)
		if err != nil || changes.Revision < 1 {
			t.Errorf("inventory revision %d, %v", changes.Revision, err)
		}
		if err := core.PlayerSetInvItem(c.id, 42, r.stones(2)); err != nil {
			t.Fatal(err)
		}
		if list, err := core.PlayerInvAll(c.id); err != nil || len(list) != 43 || list[42] != r.stones(2) {
			t.Errorf("changed the last slot: %+v, %v", list, err)
		}
		if err := core.PlayerSetInvAll(c.id, stacks); err != nil {
			t.Fatal(err)
		}
		if last, err := core.PlayerInvItem(c.id, 42); err != nil || !last.Empty() {
			t.Errorf("the last slot after a shorter list: %v, %v", last, err)
		}
		_, err = core.PlayerInvChanges(c.id, -1)
		r.wantErr("inventory revision", err, ErrArgument)

		if err := core.PlayerSetMode(c.id, 1); err != nil {
			t.Error(err)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumMode)); v != 1 {
			t.Errorf("mode %v", v)
		}
		r.wantErr("mode 4", core.PlayerSetMode(c.id, 4), ErrArgument)
		signature := "signed"
		skin := Profile{Name: "Stefan", Props: []Prop{{Name: "textures", Value: "red", Sig: &signature}}}
		if err := core.PlayerSetProfile(c.id, skin); err != nil {
			t.Error(err)
		}
		if online, _ := core.ServerOnline(); online[0].Name != "Steve" || online[0].Profile.ID != idFor("Steve") || len(online[0].Profile.Props) != 1 || *online[0].Profile.Props[0].Sig != "signed" {
			t.Errorf("with another skin: %+v", online[0])
		}
		r.wantErr("no name", core.PlayerSetProfile(c.id, Profile{}), ErrArgument)
		r.wantErr("a long name", core.PlayerSetProfile(c.id, Profile{Name: strings.Repeat("x", 17)}), ErrArgument)
		if err := core.PlayerLevel(c.id, 5, 0.5, 60); err != nil {
			t.Error(err)
		}
		r.wantErr("two levels at once", core.PlayerLevel(c.id, 5, 2, 60), ErrArgument)
		if err := core.PlayerFly(c.id, true, true, 0.1, 0.2); err != nil {
			t.Error(err)
		}
		if a := last[*out.Abilities](c); a.Flags&6 != 6 || a.Fly != 0.05 || a.Walk != 0.1 {
			t.Errorf("abilities %+v", a)
		}
		for _, err := range []error{
			core.PlayerClientTime(c.id, 6000, true, false), core.PlayerClientTime(c.id, 0, false, true),
			core.PlayerClientWeather(c.id, 1), core.PlayerClientWeather(c.id, -1), core.PlayerResync(c.id),
		} {
			if err != nil {
				t.Error(err)
			}
		}
		if want := []string{"time 6000 true", "own time", "rain true", "own weather"}; !slices.Equal(r.ether.private, want) {
			t.Errorf("the sky of the player: %q", r.ether.private)
		}
		if at, err := core.PlayerRespawnAt(c.id, false); at != nil || err != nil {
			t.Errorf("home %+v, %v", at, err)
		}
		book := item.Stack{Item: r.item("minecraft:written_book"), Count: 1}
		c.forget()
		if err := core.PlayerOpenBook(c.id, book); err != nil {
			t.Error(err)
		}
		if m := last[*out.Slot](c); m.Item != book || count[*out.OpenBook](c) != 1 {
			t.Errorf("the client holds %+v", m)
		}
		if n, err := core.PlayerStat(c.id, "minecraft:mined", "minecraft:stone"); n != 7 || err != nil {
			t.Errorf("statistics: %d, %v", n, err)
		}
	})
}

func TestPlayerPlacesInRequestOrder(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	r.do(func() {
		core := r.api.Core()
		for _, at := range []Loc{{X: 1, Y: 5, Z: 4, Yaw: 90}, {W: 1, X: -2, Y: 7, Pitch: -10}} {
			if ok, err := core.EntityTeleport(a.id, at, "PLUGIN", 0); !ok || err != nil {
				t.Fatalf("teleport: %v, %v", ok, err)
			}
			ids := []int32{b.id, -1, a.id, b.id}
			rows, err := core.ServerPlayerPlaces(ids)
			if err != nil || len(rows) != len(ids) {
				t.Fatalf("read %d players: %v", len(rows), err)
			}
			for i, id := range ids {
				if id < 0 {
					if rows[i].W != -1 {
						t.Errorf("world of missing player: %d", rows[i].W)
					}
					continue
				}
				if want, err := core.EntityLoc(id); err != nil || rows[i] != want {
					t.Errorf("place %d: got %+v, want %+v, %v", i, rows[i], want, err)
				}
			}
		}
		if rows, err := core.ServerPlayerPlaces(make([]int32, 128)); err != nil || len(rows) != 128 {
			t.Errorf("full batch: %d, %v", len(rows), err)
		}
		_, err := core.ServerPlayerPlaces(make([]int32, 129))
		r.wantErr("too many players", err, ErrArgument)
	})
}

func TestPlayerNumbersInRequestOrder(t *testing.T) {
	r := newRig(t)
	alice, bob := r.join("Alice"), r.join("Bob")
	r.do(func() {
		core := r.api.Core()
		p := r.people[entity.ID(bob.id)].body
		p.Keys, p.Held, p.Health, p.Food.Level = 93, 3, 8.75, 12
		ids := []int32{bob.id, -1, alice.id, bob.id}
		for range 2 {
			rows, err := core.ServerPlayerNumbers(ids)
			if err != nil || len(rows) != len(ids) {
				t.Fatalf("read %d players: %v", len(rows), err)
			}
			for i, row := range rows {
				if row.ID != ids[i] {
					t.Fatalf("row %d: got %d, want %d", i, row.ID, ids[i])
				}
				if row.ID < 0 {
					continue
				}
				for n, got := range map[Num]float64{
					NumFlags: float64(row.Flags), NumHealth: float64(row.Health), NumFood: float64(row.Food),
					NumMode: float64(row.Mode), NumHeldSlot: float64(row.Held), NumInputKeys: float64(row.Keys),
					NumAttackCooldown: float64(row.Cooldown),
				} {
					want, err := core.EntityGetNumber(row.ID, uint16(n))
					if err != nil || got != want {
						t.Errorf("row %d number %d: got %v, want %v, %v", i, n, got, want, err)
					}
				}
			}
			p.Abilities.Flying = !p.Abilities.Flying
			p.Food.Level++
		}
		rows, err := core.ServerPlayerNumbers(make([]int32, 128))
		if err != nil || len(rows) != 128 {
			t.Errorf("full batch: %d, %v", len(rows), err)
		}
		_, err = core.ServerPlayerNumbers(make([]int32, 129))
		r.wantErr("too many players", err, ErrArgument)
	})
}

func TestPlayerInputIsReadOnly(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		body := r.people[entity.ID(c.id)].body
		for keys := range 128 {
			body.Keys = uint8(keys)
			if got, err := core.EntityGetNumber(c.id, uint16(NumInputKeys)); err != nil || got != float64(keys) {
				t.Errorf("keys %d read as %v, %v", keys, got, err)
				return
			}
		}
		r.wantErr("input", core.EntitySetNumber(c.id, uint16(NumInputKeys), 0), ErrUnsupported)
	})
}

func TestVisibility(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	r.ticks(2)
	r.do(func() {
		a.forget()
		if err := r.api.Core().PlayerVisible(a.id, b.id, false); err != nil {
			t.Error(err)
		}
	})
	r.ticks(2)
	if m := last[*out.RemoveEntities](a); !slices.Contains(m.IDs, b.id) {
		t.Errorf("the client forgets %v", m.IDs)
	}
	r.do(func() {
		if err := r.api.Core().PlayerVisible(a.id, b.id, true); err != nil {
			t.Error(err)
		}
	})
	r.ticks(2)
	if m := last[*out.AddEntity](a); m.ID != b.id {
		t.Errorf("the client sees %+v", m)
	}
}

// TestHiddenAgain has a player who was hidden leave and come back, which is somebody new to the plugins.
func TestHiddenAgain(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	r.do(func() {
		if err := r.api.Core().PlayerVisible(a.id, b.id, false); err != nil {
			t.Error(err)
		}
		b.inbox.Closed(nil)
	})
	r.heard("the end of the session", func() bool { return len(r.host.gone) == 1 })
	a.forget()
	again := r.join("Alex")
	r.ticks(2)
	if m := last[*out.AddEntity](a); m.ID != again.id {
		t.Errorf("the client sees %+v", m)
	}
}

func TestRefreshedChunk(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	chunks := func() (n int) {
		for _, m := range c.read() {
			if x, ok := m.(*publishtest.Chunk); ok && x.Pos == (geom.ChunkPos{}) {
				n++
			}
		}
		return n
	}
	r.until("the chunk", func() bool { return chunks() == 1 })
	r.do(func() {
		if err := r.api.Core().WorldSet(0, "refresh", int64(0)); err != nil {
			t.Error(err)
		}
		r.wantErr("no chunk", r.api.Core().WorldSet(0, "refresh", "a"), ErrArgument)
	})
	r.ticks(2)
	if n := chunks(); n != 2 {
		t.Errorf("the chunk came %d times", n)
	}
}

func TestSpeakAndOrder(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	var lines []string
	r.host.command = func(sender int32, line string) bool {
		lines = append(lines, line)
		return sender == a.id
	}
	r.host.On(event.KindPlayerCommandPreprocess, func(e event.Event) {
		x := e.(*event.PlayerCommandPreprocess)
		x.Cancelled = x.Line == "forbidden"
		x.Line = strings.ToUpper(x.Line)
	})
	r.do(func() {
		for _, line := range []string{"Hello  there", "/home sweet", "/forbidden"} {
			if err := r.api.Core().PlayerChat(a.id, line); err != nil {
				t.Error(err)
			}
		}
		if !slices.Equal(lines, []string{"HOME SWEET"}) {
			t.Errorf("the plugins ran %q", lines)
		}
	})
	r.until("the chat", func() bool { return count[*out.PlayerChat](b) == 1 })
	if m := last[*out.PlayerChat](b); m.Content != "Hello there" {
		t.Errorf("Alex reads %+v", m)
	}
}

// parted is the end of a connection with a reason of the server.
type parted string

func (p parted) Error() string     { return string(p) }
func (p parted) Reason() text.Text { return command.Translate(string(p)) }

// TestReasonsOfQuits: plugins hear whether somebody has left, was too slow, sent what no client sends or broke the connection off.
func TestReasonsOfQuits(t *testing.T) {
	r := newRig(t)
	var heard []QuitReason
	r.host.On(event.KindPlayerQuit, func(e event.Event) { heard = append(heard, QuitReason(e.(*event.PlayerQuit).Reason)) })
	for _, end := range []error{nil, parted("disconnect.timeout"), parted("disconnect.packetError"), io.EOF, fmt.Errorf("%w: read", port.ErrReset)} {
		n := len(r.host.gone)
		r.join("Steve").inbox.Closed(end)
		r.heard("the end", func() bool { return len(r.host.gone) == n+1 })
	}
	if want := []QuitReason{QuitReasonDisconnected, QuitReasonTimedOut, QuitReasonErroneousState, QuitReasonDisconnected, QuitReasonErroneousState}; !slices.Equal(heard, want) {
		t.Errorf("the reasons are %v, want %v", heard, want)
	}
}

// TestKicksOfLostConnections: plugins hear why the server has ended a connection, before the player leaves. They cannot keep the player.
func TestKicksOfLostConnections(t *testing.T) {
	r := newRig(t)
	var heard []string
	r.host.On(event.KindPlayerKick, func(e event.Event) {
		x := e.(*event.PlayerKick)
		heard = append(heard, fmt.Sprintf("%v %v", KickCause(x.Cause), translationOf(x.Reason)))
		x.Cancelled, x.Leave = true, text.Plain("Steve is lost")
	})
	r.host.On(event.KindPlayerQuit, func(e event.Event) {
		x := e.(*event.PlayerQuit)
		said, _ := x.Message.Value.(string)
		heard = append(heard, fmt.Sprintf("%v %v", QuitReason(x.Reason), said))
	})
	for _, end := range []error{nil, parted("disconnect.timeout"), parted("disconnect.packetError"), io.EOF, parted("multiplayer.disconnect.server_shutdown")} {
		n := len(r.host.gone)
		r.join("Steve").inbox.Closed(end)
		r.heard("the end", func() bool { return len(r.host.gone) == n+1 })
	}
	if want := []string{"disconnected ", "timeout disconnect.timeout", "timedOut Steve is lost", "unknown disconnect.packetError", "erroneousState Steve is lost",
		"disconnected ", "disconnected "}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
}

// TestKickCauses: an operator has words of his own, and the server uses those of the game.
func TestKickCauses(t *testing.T) {
	r := newRig(t)
	for key, want := range map[string]KickCause{"": KickCauseKickCommand, "multiplayer.disconnect.kicked": KickCauseKickCommand,
		"multiplayer.disconnect.duplicate_login": KickCauseDuplicateLogin, "multiplayer.disconnect.flying": KickCauseFlyingPlayer,
		"multiplayer.disconnect.invalid_player_movement": KickCauseInvalidPlayerMovement, "disconnect.packetError": KickCauseUnknown} {
		r.join("Steve")
		var got KickCause
		r.host.On(event.KindPlayerKick, func(e event.Event) { got = KickCause(e.(*event.PlayerKick).Cause) })
		reason := text.Plain("bye")
		if key != "" {
			reason = command.Translate(key)
		}
		r.do(func() { r.sessions.ByName("Steve").Kick(reason) })
		if got != want {
			t.Errorf("%q has the cause %v, want %v", key, got, want)
		}
	}
}

func TestKick(t *testing.T) {
	r := newRig(t)
	r.data.Version.Protocol = 779 // in older versions the player would be gone at once
	c := r.join("Steve")
	var causes []KickCause
	r.host.On(event.KindPlayerKick, func(e event.Event) {
		x := e.(*event.PlayerKick)
		causes = append(causes, KickCause(x.Cause))
		if x.Reason == text.Plain("no") {
			x.Cancelled = true
			return
		}
		x.Reason, x.Leave = text.Plain("Out!"), text.Plain("Steve was thrown out")
	})
	var quit event.PlayerQuit
	r.host.On(event.KindPlayerQuit, func(e event.Event) {
		quit = *e.(*event.PlayerQuit)
		if _, err := r.api.Core().EntityInfo(quit.P); err != nil {
			t.Errorf("a player who quits is gone already: %v", err)
		}
	})
	var body *entities.Player
	r.do(func() {
		body = bodyOf(r.sessions.ByName("Steve"))
		body.Kept().Put("Paper", nbt.NewCompound().Put("LastSeen", int64(1)).Put("LastLogin", int64(1)).Put("other", int32(1)))
		core := r.api.Core()
		if err := core.PlayerKick(c.id, text.Plain("no")); err != nil {
			t.Error(err)
		}
		if r.sessions.Online() != 1 {
			t.Error("a refused kick works")
		}
		if err := core.PlayerKick(c.id, text.Plain("yes")); err != nil {
			t.Error(err)
		}
		if info, err := core.EntityInfo(c.id); err != nil || info.UUID != idFor("Steve") || r.sessions.Online() != 1 || quit.P != 0 {
			t.Errorf("he leaves before the plugin has finished: %v, %+v", err, quit)
		}
		if _ = core.PlayerKick(c.id, text.Plain("twice")); len(causes) != 2 {
			t.Errorf("plugins are asked %d times", len(causes))
		}
	})
	r.leaves(c)
	r.do(func() {
		core := r.api.Core()
		if reason, closed := c.link.Closed(); !closed || reason != text.Plain("Out!") {
			t.Errorf("the client reads %v", reason)
		}
		if !slices.Equal(causes, []KickCause{KickCausePlugin, KickCausePlugin}) || QuitReason(quit.Reason) != QuitReasonKicked || *quit.Message != text.Plain("Steve was thrown out") {
			t.Errorf("causes %v, quit %+v", causes, quit)
		}
		r.wantErr("a kick of somebody who is gone", core.PlayerKick(c.id, text.Plain("again")), ErrGone)
		visits, _ := body.Kept().Compound("Paper")
		login, _ := visits.Int64("LastLogin")
		if seen, _ := visits.Int64("LastSeen"); login <= 1 || seen < login || !visits.Has("other") {
			t.Errorf("the visit is saved as %v", visits)
		}
		came, _ := body.Kept().Compound("bukkit")
		if first, _ := came.Int64("firstPlayed"); first != login {
			t.Errorf("the first visit began at %d and not at %d", first, login)
		}
		if g := r.host.gone; len(g) != 1 || g[0].why != WhyQuit || g[0].last.UUID != idFor("Steve") || g[0].last.At.X != 8.5 {
			t.Errorf("the plugins heard %+v", g)
		}
	})
}

func TestRespawn(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	spares, hurries := false, false
	r.host.On(event.KindPlayerDeath, func(e event.Event) {
		x := e.(*event.PlayerDeath)
		if x.Cancelled = spares; spares || hurries {
			if err := r.api.Core().PlayerRespawn(c.id); err != nil {
				t.Error(err)
			}
			return
		}
		x.Drops = append(x.Drops, r.stones(1))
		x.NewXP = 20
	})
	var why []string
	r.host.On(event.KindPlayerRespawn, func(e event.Event) {
		x := e.(*event.PlayerRespawn)
		x.At.X, why = 12.5, append(why, x.Reason)
	})
	r.do(func() {
		core := r.api.Core()
		_ = core.PlayerSetInvItem(c.id, 0, r.stones(5))
		if err := core.EntitySetNumber(c.id, uint16(NumHealth), 0); err != nil {
			t.Error(err)
		}
		if list, _ := core.WorldEntities(0, nil); len(list.All) != 3 {
			t.Errorf("%d entities after a death with two stacks", len(list.All))
		}
		body := r.people[entity.ID(c.id)].body
		to, ok := r.entities.Respawn(body, r.homeOf())
		if !ok || to.Pos.X != 12.5 {
			t.Errorf("respawn at %v, %v", to.Pos, ok)
		}
		if body.XP.Total != 20 || body.XP.Level != 2 {
			t.Errorf("experience after the death: %+v", body.XP)
		}
		if err := core.PlayerRespawn(c.id); err != nil {
			t.Error(err)
		}
		dies := func() { _ = core.EntitySetNumber(c.id, uint16(NumHealth), 0) }
		back := func() {
			if _, ok := r.entities.Respawn(body, r.homeOf()); !ok {
				t.Error("nobody is dead")
			}
		}
		dies()
		if err := core.PlayerRespawn(c.id); err != nil || body.Dead() {
			t.Errorf("a plugin revives a player, which is dead afterwards: %v, %v", body.Dead(), err)
		}
		dies()
		back()
		hurries = true
		if dies(); body.Dead() {
			t.Error("a plugin revives a player during its death in vain")
		}
		hurries = false
		dies()
		back()
		spares = true
		if dies(); body.Dead() {
			t.Error("a death that a plugin has cancelled")
		}
		spares = false
		dies()
		back()
		if want := []string{"DEATH", "PLUGIN", "DEATH", "PLUGIN", "DEATH", "DEATH"}; !slices.Equal(why, want) {
			t.Errorf("respawns because of %v, want %v", why, want)
		}
	})
}

// Plugins against death bring somebody back while they hear of it.
func TestSavedFromDeath(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	core := r.api.Core()
	r.host.On(event.KindPlayerDeath, func(e event.Event) {
		e.(*event.PlayerDeath).Cancelled = true
		if err := core.EntitySetNumber(c.id, uint16(NumHealth), 7); err != nil {
			t.Error(err)
		}
	})
	r.do(func() {
		for range 2 {
			if err := core.EntitySetNumber(c.id, uint16(NumHealth), 0); err != nil {
				t.Error(err)
			}
			if body := r.people[entity.ID(c.id)].body; body.Health != 7 {
				t.Errorf("health %v after the death, want 7", body.Health)
			}
		}
	})
}

func TestNamesInAnyCase(t *testing.T) {
	// What String.equalsIgnoreCase answers.
	for _, x := range []struct {
		a, b string
		same bool
	}{{"Alex", "aLEX", true}, {"Alex", "Alexa", false}, {"", "", true}, {"", "a", false}, {"i", "\u0131", true}, {"\u0130", "i", true}, {"\u212a", "k", true},
		{"stra\u00dfe", "STRASSE", false}, {"\u03c3", "\u03c2", true}, {"_1", "_1", true}, {"_", "-", false}} {
		if sameLetters(x.a, x.b) != x.same || sameLetters(x.b, x.a) != x.same {
			t.Errorf("%q and %q", x.a, x.b)
		}
	}
}

func TestServer(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.ticks(3)
	r.do(func() {
		core := r.api.Core()
		for field, want := range map[string]string{"maxPlayers": "20", "port": "25565", "motd": `"Hello"`, "allowNether": "1b", "velocity": "0b", "allowEnd": "0b", "viewDistance": "3",
			"level": `"world"`, "spawnProtection": "16", "gameMode": "0", "ip": `""`, "whitelist": "0b", "respawnWorld": "0", "ticking": "0b"} {
			if v, err := core.ServerGet(field); err != nil || nbt.Format(v) != want {
				t.Errorf("%s is %s, want %s: %v", field, nbt.Format(v), want, err)
			}
		}
		cow := 3 * r.data.ID("minecraft:entity_type", "minecraft:cow")
		if sizes, err := core.ServerSizes(); err != nil || len(sizes) != 3*len(r.data.Entities) || !slices.Equal(sizes[cow:cow+3], []float64{float64(float32(0.9)), float64(float32(1.4)), float64(float32(1.3))}) {
			t.Errorf("sizes of all entities %v, %v", sizes, err)
		}
		_, err := core.ServerGet("awake")
		r.wantErr("a field that is only for setting", err, ErrUnsupported)
		times, _ := core.ServerGet("tickTimes")
		if list, _ := times.([]int64); len(list) == 0 || len(list) > 100 || slices.Min(list) <= 0 || !slices.Equal(list, r.engine.TickTimes()) {
			t.Errorf("tick times %v", times)
		}
		if p, err := core.ServerOfflineByName("steve"); err != nil || p == nil || p.ID != idFor("Steve") {
			t.Errorf("profile %+v, %v", p, err)
		}
		if p, _ := core.ServerOfflineByName("Alex"); p == nil || p.ID != idFor("Alex") {
			t.Errorf("profile %+v", p)
		}
		for _, name := range []string{"Nobody", "Stranger"} {
			if p, err := core.ServerOfflineByName(name); p != nil || err != nil {
				t.Errorf("%s has never been here: %+v, %v", name, p, err)
			}
		}
		if v, err := core.ServerOffline(idFor("Steve")); err != nil || v.(*nbt.Compound).Len() == 0 {
			t.Errorf("data of somebody online %v, %v", v, err)
		}
		if v, err := core.ServerOffline(idFor("Nobody")); err != nil || v != nil {
			t.Errorf("data of nobody %v, %v", v, err)
		}

		until := time.UnixMilli(time.Now().Add(time.Hour).UnixMilli())
		for _, x := range []struct{ list, target string }{{"players", "Alex"}, {"addresses", "192.0.2.9"}, {"addresses", "2001:db8::9"}, {"addresses", "2001:db8:0:0:0:0:0:9"}, {"whitelist", entity.UUID(idFor("Steve")).String()}, {"ops", "Alex"}} {
			if err := core.ServerBan(x.list, x.target, "why", until.UnixMilli(), "me"); err != nil {
				t.Errorf("%s: %v", x.list, err)
			}
			list, err := core.ServerList(x.list)
			if err != nil || len(list) != 1 {
				t.Fatalf("%s: %+v, %v", x.list, list, err)
			}
			if x.list != "ops" && (list[0].Why != "why" || list[0].Until != until.UnixMilli() || list[0].Source != "me") {
				t.Errorf("%s: %+v", x.list, list[0])
			}
			for target, listed := range map[string]bool{x.target: true, list[0].Target: true, strings.ToUpper(list[0].Target): true, entity.UUID(list[0].ID).String(): true, "Nobody": false} {
				if e, err := core.ServerListed(x.list, target); err != nil || (e != nil) != listed || listed && *e != list[0] {
					t.Errorf("%s: %q is %+v, %v", x.list, target, e, err)
				}
			}
			if id := entity.UUID(list[0].ID).String(); strings.ToUpper(id) != id {
				if e, err := core.ServerListed(x.list, strings.ToUpper(id)); e != nil || err != nil {
					t.Errorf("%s: an id in capitals is %+v, %v", x.list, e, err)
				}
			}
			if err := core.ServerPardon(x.list, x.target); err != nil {
				t.Error(err)
			}
			if list, _ := core.ServerList(x.list); len(list) != 0 {
				t.Errorf("%s: %+v is still there", x.list, list)
			}
		}
		if _, on := r.host.ops[idFor("Alex")]; !on {
			t.Error("the plugins did not hear about the operator")
		}
		_, err = core.ServerList("bans")
		r.wantErr("an unknown list", err, ErrArgument)
		_, err = core.ServerListed("bans", "Alex")
		r.wantErr("an unknown list", err, ErrArgument)
		r.wantErr("a ban of somebody unknown", core.ServerBan("players", "Nobody", "", 0, ""), ErrArgument)

		steve := entity.UUID(idFor("Steve")).String()
		if err := r.lists.Ops.Put(port.Access{ID: steve, Level: 1, Bypasses: true}); err != nil {
			t.Error(err)
		}
		if err := core.ServerOp(idFor("Steve"), true); err != nil {
			t.Error(err)
		}
		if op, _ := r.lists.Ops.Get(steve); op.Level != 4 || !op.Bypasses {
			t.Errorf("an operator with a higher level: %+v", op)
		}
		if r.sessions.ByName("Steve").Op() != 4 || !r.host.ops[idFor("Steve")] {
			t.Error("Steve is no operator")
		}
		if err := core.ServerStop(); err != nil || r.stopped.Load() != 1 {
			t.Errorf("stopped %d times, %v", r.stopped.Load(), err)
		}
		if err := core.PlayerKick(c.id, text.Plain("bye")); err != nil {
			t.Error(err)
		}
	})
}

func (r *rig) admission(name string) port.Admission {
	_, _, a := r.admit(name)
	return a
}

func TestCookiesAtTheDoor(t *testing.T) {
	r := newRig(t)
	answers := make(chan string, 1)
	r.host.On(event.KindCookieAnswer, func(e event.Event) {
		x := e.(*event.CookieAnswer)
		answers <- x.Key + "=" + string(*x.Data)
	})
	number := int32(0)
	r.host.On(event.KindAsyncPlayerPreLogin, func(e event.Event) {
		x := e.(*event.AsyncPlayerPreLogin)
		number = x.ID
		if err := r.api.Core().WhoAskCookie(number, "a:ticket"); err != nil {
			t.Error(err)
		}
		if got := <-answers; got != "a:ticket=42" {
			t.Errorf("the client answers %q", got)
		}
	})
	if a, err := r.sessions.Admit(r.Context(), port.LoginAttempt{Profile: port.Profile{ID: idFor("Eve"), Name: "Eve"}, Cookie: func(key.Key) ([]byte, error) { return []byte("42"), nil }}); err != nil || !a.OK {
		t.Errorf("%+v, %v", a, err)
	}
	r.wantErr("somebody whose login is over", r.api.Core().WhoAskCookie(number, "a:ticket"), ErrGone)
}

// balanced is the connection of somebody who comes through a proxy in front of the server.
type balanced struct{ *fake.Link }

func (balanced) Balancer() netip.AddrPort { return proxyInFront }

type balancedWalker struct{ walker }

func (balancedWalker) Balancer() netip.AddrPort { return proxyInFront }

var proxyInFront = netip.MustParseAddrPort("198.51.100.9:41000")

// TestProxyInFront asks for the address of a proxy from the login on.
func TestProxyInFront(t *testing.T) {
	for _, through := range []bool{false, true} {
		r := newRig(t)
		want, ctx := "", r.Context()
		if through {
			want, ctx = proxyInFront.String(), port.WithBalancer(ctx, proxyInFront)
		}
		var early int32
		ask := func(when string, id int32) {
			t.Helper()
			if got, err := r.api.Core().EntityMeta(id, "balancer"); got != want || err != nil {
				t.Errorf("%s, through a proxy %t: %v, %v", when, through, got, err)
			}
		}
		r.host.On(event.KindAsyncPlayerPreLogin, func(e event.Event) { early = e.(*event.AsyncPlayerPreLogin).ID; ask("before the login", early) })
		r.host.On(event.KindPlayerLogin, func(e event.Event) { ask("at the login", e.(*event.PlayerLogin).Info.Base.ID) })
		at := netip.MustParseAddrPort("192.0.2.1:7")
		who := port.Player{Profile: port.Profile{ID: idFor("Steve"), Name: "Steve"}}
		if a, err := r.sessions.Admit(ctx, port.LoginAttempt{Profile: who.Profile, Remote: at}); err != nil || !a.OK {
			t.Fatalf("%+v, %v", a, err)
		}
		var guest port.Guest = walker{at}
		var link port.Link = &fake.Link{Num: 1, Addr: at}
		if through {
			guest, link = balancedWalker{walker{at}}, balanced{&fake.Link{Num: 1, Addr: at}}
		}
		ask("while the client gets its data", r.api.visitors.meet(r.sessions.Receive(guest, false).(*session.Visitor)))
		if _, err := r.sessions.Join(r.Context(), link, who); err != nil {
			t.Fatal(err)
		}
		r.do(func() { ask("in the game", int32(r.sessions.ByName("Steve").Body().ID)) })
		for _, id := range []int32{early, nobody} {
			_, err := r.api.Core().EntityMeta(id, "balancer")
			r.wantErr("somebody whose login is over", err, ErrGone)
		}
	}
}

func TestLogin(t *testing.T) {
	r := newRig(t)
	var results []Admission
	r.host.On(event.KindAsyncPlayerPreLogin, func(e event.Event) {
		x := e.(*event.AsyncPlayerPreLogin)
		if r.engine.OnTick() {
			t.Error("an event of another thread comes on the tick goroutine")
		}
		if x.Host != "play.example" || !strings.HasPrefix(x.Address, "192.0.2.1:") {
			t.Errorf("event %+v", x)
		}
		switch x.Profile.Name {
		case "Eve":
			x.Result, x.Kick = uint8(AdmissionKickOther), text.Plain("not you")
		case "Mallory":
			signature := "s"
			x.Profile = Profile{ID: idFor("Bob"), Name: "Bob", Props: []Prop{{Name: "textures", Value: "v", Sig: &signature}}}
		}
	})
	r.host.On(event.KindPlayerLogin, func(e event.Event) {
		x := e.(*event.PlayerLogin)
		results = append(results, Admission(x.Result))
		if x.Info.Name == "Trent" {
			x.Result = uint8(AdmissionAllowed)
		}
	})
	if a := r.admission("Eve"); a.OK || a.Reason != text.Plain("not you") {
		t.Errorf("Eve: %+v", a)
	}
	if a := r.admission("Mallory"); !a.OK || a.Profile.Name != "Bob" || a.Profile.Properties[0].Signature != "s" {
		t.Errorf("Mallory: %+v", a)
	}
	for _, name := range []string{"Oscar", "Trent"} {
		if err := r.lists.Bans.Put(port.Access{ID: entity.UUID(idFor(name)).String(), Name: name, Reason: "cheating"}); err != nil {
			t.Fatal(err)
		}
	}
	if a := r.admission("Oscar"); a.OK {
		t.Error("somebody banned gets in")
	}
	if a := r.admission("Trent"); !a.OK {
		t.Error("a plugin cannot let somebody in")
	}
	if want := []Admission{AdmissionAllowed, AdmissionKickBanned, AdmissionKickBanned}; !slices.Equal(results, want) {
		t.Errorf("results %v, want %v", results, want)
	}
	r.host.On(event.KindServerListPing, func(e event.Event) {
		x := e.(*event.ServerListPing)
		x.Motd, x.Online, x.Max, x.Icon, x.Version, x.Protocol, x.Sample = text.Plain("Welcome"), 7, 99, []byte("png"), "Later", 5, []Profile{{Name: "line"}}
	})
	if s := r.sessions.Status(r.Context(), port.StatusQuery{Host: "a"}); s.MOTD != text.Plain("Welcome") || s.Online != 7 || s.Max != 99 ||
		string(s.Icon) != "png" || s.VersionName != "Later" || s.Protocol != 5 || len(s.Sample) != 1 || s.Sample[0].Name != "line" {
		t.Errorf("status %+v", s)
	}
}

func TestChatEvent(t *testing.T) {
	r := newRig(t)
	a, b, c := r.join("Steve"), r.join("Alex"), r.join("Eve")
	r.host.On(event.KindAsyncChat, func(e event.Event) {
		x := e.(*event.AsyncChat)
		if r.engine.OnTick() || len(x.Viewers) != 3 || x.P != a.id {
			t.Errorf("chat event on the tick goroutine or wrong: %+v", x)
		}
		switch x.Message {
		case text.Plain("secret"):
			x.Cancelled = true
		case text.Plain("team"):
			x.Hidden = []int32{c.id, -1}
		default:
			line := text.Plain("[Admin] Steve: hi")
			x.Line = &line
		}
	})
	a.push(in.Chat{Text: "secret"}, in.Chat{Text: "team"}, in.Chat{Text: "hi"})
	r.until("the last line", func() bool {
		return count[*out.SystemChat](c) >= 1 && last[*out.SystemChat](c).Text == text.Plain("[Admin] Steve: hi")
	})
	if n := count[*out.PlayerChat](b); n != 1 {
		t.Errorf("Alex got %d lines", n)
	}
	if n := count[*out.PlayerChat](c); n != 0 {
		t.Errorf("Eve got %d lines", n)
	}
	r.log.mu.Lock()
	defer r.log.mu.Unlock()
	if said := strings.Join(r.log.lines, "\n"); strings.Contains(said, "team") || !strings.Contains(said, "[Admin] Steve: hi") {
		t.Errorf("the console hears %s", said)
	}
}

func TestMoving(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var moves []event.PlayerMove
	aside := false
	r.host.On(event.KindPlayerMove, func(e event.Event) {
		x := e.(*event.PlayerMove)
		moves = append(moves, *x)
		switch {
		case x.To.X > 12:
			if x.Cancelled = true; aside {
				x.To.X, x.To.Z = 9.5, 3.5
			}
		case x.To.X > 10:
			x.To.Z = 2.5
		}
	})
	step := func(x float64) {
		c.push(in.Move{Pos: geom.Vec3{X: x, Z: 8.5}, HasPos: true, OnGround: true}, in.TickEnd{})
		r.ticks(1)
	}
	step(9.5)
	r.do(func() {
		if len(moves) != 1 || moves[0].From.X != 8.5 || moves[0].To.X != 9.5 {
			t.Errorf("moves %+v", moves)
		}
	})
	step(10.5)
	m := last[*out.Position](c)
	c.push(in.TeleportDone{ID: m.ID, Pos: m.Pos, Rot: m.Rot})
	r.do(func() {
		if at, _ := r.api.Core().EntityLoc(c.id); at.Z != 2.5 {
			t.Errorf("a plugin wants the player at z 2.5, not at %+v", at)
		}
	})
	step(12.5)
	r.do(func() {
		if at, _ := r.api.Core().EntityLoc(c.id); at.X != 10.5 {
			t.Errorf("a cancelled step leads to %+v", at)
		}
		aside = true
	})
	m = last[*out.Position](c)
	c.push(in.TeleportDone{ID: m.ID, Pos: m.Pos, Rot: m.Rot})
	step(12.5)
	r.do(func() {
		if at, _ := r.api.Core().EntityLoc(c.id); at.X != 9.5 || at.Z != 3.5 {
			t.Errorf("a plugin wants the player back at 9.5 and 3.5, not at %+v", at)
		}
	})
}

func TestItemsOnTheGround(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	refuse := map[event.Kind]bool{}
	seen := map[event.Kind]int{}
	look := func(kind event.Kind, id int32) bool {
		seen[kind]++
		if info, err := r.api.Core().EntityInfo(id); err != nil || info.At.W != 0 {
			t.Errorf("%d: a handler cannot look at the item: %+v, %v", kind, info, err)
		}
		return refuse[kind]
	}
	r.host.On(event.KindPlayerDropItem, func(e event.Event) {
		x := e.(*event.PlayerDropItem)
		x.Cancelled = look(x.Kind(), x.ID)
	})
	r.host.On(event.KindItemSpawn, func(e event.Event) { x := e.(*event.ItemSpawn); x.Cancelled = look(x.Kind(), x.ID) })
	r.host.On(event.KindEntityPickupItem, func(e event.Event) {
		x := e.(*event.EntityPickupItem)
		x.Cancelled = look(x.Kind(), x.It)
	})
	refuse[event.KindEntityPickupItem] = true
	r.do(func() {
		p := r.people[entity.ID(c.id)].body
		for _, kind := range []event.Kind{event.KindPlayerDropItem, event.KindItemSpawn} {
			refuse[kind] = true
			if r.entities.Throw(p, r.stones(2)) {
				t.Errorf("a refused item is thrown (%d)", kind)
			}
			refuse[kind] = false
		}
		if len(r.host.gone) != 2 {
			t.Errorf("the plugins know %+v", r.host.gone)
		}
		if !r.entities.Throw(p, r.stones(2)) {
			t.Error("the item is not thrown")
		}
		if id, _ := r.api.Core().WorldDropItem(Loc{X: 8.5, Y: 0.1, Z: 8.5}, r.stones(3), false); id == nobody {
			t.Error("no item")
		} else if err := r.api.Core().EntitySetNumber(id, uint16(NumPickupDelay), 0); err != nil {
			t.Error(err)
		}
	})
	r.heard("the item", func() bool { return seen[event.KindEntityPickupItem] > 1 })
	r.do(func() { refuse[event.KindEntityPickupItem] = false })
	// The three stones and those that nobody could drop.
	r.heard("the inventory", func() bool { it, _ := r.api.Core().PlayerInvItem(c.id, 0); return it.Count == 5 })
	r.heard("the goodbye", func() bool { return len(r.host.gone) == 3 && r.host.gone[2].why == WhyKilled })
}
