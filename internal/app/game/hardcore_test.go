package game

import (
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// dies lets somebody die and come back.
func (c *client) dies(how string) *person {
	c.r.Helper()
	who := c.person()
	c.r.must(how)
	c.push(in.Respawn{})
	c.r.until("the next life of "+c.name, func() bool { return c.r.lives(who) })
	c.settle()
	return who
}

func TestHardcoreOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		refuse := false
		heard := hear(h, func(x *event.PlayerGameModeChange) { x.Cancelled = refuse })
		explores := func() (on bool) {
			r.do(func() { on = rules{r.Game}.on(r.main().level, "minecraft:spectators_generate_chunks") })
			return on
		}
		a := r.join("Alice")
		if who := a.dies("kill Alice"); who.body.Mode != entities.Survival || len(*heard) > 0 {
			t.Errorf("without hardcore Alice comes back in mode %d", who.body.Mode)
		}
		var err error
		r.do(func() { err = h.core.WorldSet(0, "hardcore", int8(1)) })
		a.settle()
		if m := last[*out.Difficulty](a); err != nil || m.Level != 3 || m.Locked {
			t.Errorf("in hardcore clients see %+v, %v", m, err)
		}
		if said := r.run("difficulty easy"); !strings.Contains(said, "has been set to Easy") {
			t.Errorf("the command says %q", said)
		}
		if said := r.run("difficulty"); !strings.Contains(said, "difficulty is Hard") {
			t.Errorf("after a change the difficulty is %q", said)
		}

		for _, mode := range []entities.Mode{entities.Survival, entities.Creative, entities.Adventure} {
			r.do(func() { r.setMode(r.personOf(r.sessions.ByName("Alice").Body()), mode, entities.ModeByCommand) })
			refuse, *heard = false, nil
			who := a.dies("kill Alice")
			if who.body.Mode != entities.Spectator || who.body.Previous != mode {
				t.Errorf("after mode %d Alice has %d, before that %d", mode, who.body.Mode, who.body.Previous)
			}
			if len(*heard) != 1 || (*heard)[0].Mode != uint8(entities.Spectator) || plugapi.ModeCause((*heard)[0].Cause) != plugapi.ModeCauseHardcoreDeath {
				t.Errorf("plugins heard %+v", *heard)
			}
			if m := last[*out.Respawn](a); m.Spawn.Mode != int8(mode) {
				t.Errorf("the client comes back in mode %d", m.Spawn.Mode)
			}
			if m := last[*out.Abilities](a); m.Flags != 7 {
				t.Errorf("the client may %b", m.Flags)
			}
		}
		if on := explores(); on != (r.data.Version.Protocol >= protocol26_2) {
			t.Errorf("spectators make new land: %v", on)
		}
		if who := a.dies("kill Alice"); who.body.Mode != entities.Spectator || who.body.Previous != entities.Adventure {
			t.Errorf("a spectator who dies has mode %d, before that %d", who.body.Mode, who.body.Previous)
		}

		r.must("gamemode survival Alice")
		refuse = true
		if who := a.dies("kill Alice"); who.body.Mode != entities.Survival {
			t.Errorf("although a plugin refuses, Alice gets mode %d", who.body.Mode)
		}
	})
}

func TestForcedModesOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		refuse := false
		var place plugapi.Loc
		known := func(id int32) (mode float64) {
			mode, err := h.core.EntityGetNumber(id, uint16(plugapi.NumMode))
			info, err2 := h.core.EntityInfo(id)
			at, err3 := h.core.EntityLoc(id)
			if err := errors.Join(err, err2, err3); err != nil || info.At != at || at.W != 0 {
				t.Errorf("plugins see %+v at %+v, %v", info, at, err)
			}
			place = at
			return mode
		}
		var before float64
		heard := hear(h, func(x *event.PlayerGameModeChange) {
			x.Cancelled = refuse
			before = known(x.P)
		})
		causes := func() (list []plugapi.ModeCause) {
			for _, x := range *heard {
				list = append(list, plugapi.ModeCause(x.Cause))
			}
			*heard = nil
			return list
		}
		same := func(what string, want ...plugapi.ModeCause) {
			t.Helper()
			got := causes()
			if len(got) != len(want) {
				t.Errorf("%s: causes %v instead of %v", what, got, want)
				return
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("%s: causes %v instead of %v", what, got, want)
				}
			}
		}
		sets := func(mode string, want string) {
			t.Helper()
			r.must("execute store result score #n n run defaultgamemode " + mode)
			if said := r.run("scoreboard players get #n n"); !strings.Contains(said, want) {
				t.Errorf("defaultgamemode %s: %q instead of %s", mode, said, want)
			}
		}
		r.must("scoreboard objectives add n dummy")
		a := r.join("Alice")
		b := r.join("Bob")
		sets("adventure", "#n has 0 ")
		same("without force")
		r.do(func() { r.opt.ForceMode = true })
		r.must("gamemode creative Bob")
		same("the command", plugapi.ModeCauseCommand)
		sets("creative", "#n has 1 ")
		same("with force", plugapi.ModeCauseDefaultGamemode)
		sets("adventure", "#n has 2 ")
		same("with force for both", plugapi.ModeCauseDefaultGamemode, plugapi.ModeCauseDefaultGamemode)
		a.settle()
		if m := last[*out.Event](a); m.Code != 3 || m.Value != 2 {
			t.Errorf("Alice is told %+v", m)
		}
		if has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "gameMode.changed") }) {
			t.Error("Alice reads of her new mode")
		}
		r.must("op Bob")
		b.push(in.ChooseMode{Mode: 3})
		b.settle()
		same("the keys", plugapi.ModeCauseGamemodeSwitcher)
		r.do(func() { _ = h.core.PlayerSetMode(int32(r.people[1].body.ID), 0) })
		same("a plugin", plugapi.ModeCausePlugin)

		leaves := func(c *client) {
			c.inbox.Closed(nil)
			r.until(c.name+" to leave", func() (gone bool) { r.do(func() { gone = r.sessions.ByName(c.name) == nil }); return gone })
		}
		where := b.at()
		leaves(b)
		b = r.join("Bob")
		same("coming back", plugapi.ModeCauseDefaultGamemode)
		if before != 0 || (geom.Vec3{X: place.X, Y: place.Y, Z: place.Z}) != where {
			t.Errorf("while Bob comes back plugins see mode %v at %+v", before, place)
		}
		if m := last[*out.Login](b); m.Spawn.Mode != 2 || m.Spawn.Previous != 3 || b.person().body.Mode != entities.Adventure {
			t.Errorf("Bob comes back with %+v", m.Spawn)
		}
		r.must("gamemode creative Bob")
		leaves(b)
		refuse, *heard = true, nil
		b = r.join("Bob")
		same("coming back although a plugin refuses", plugapi.ModeCauseDefaultGamemode)
		if m := last[*out.Login](b); m.Spawn.Mode != 1 || b.person().body.Mode != entities.Creative {
			t.Errorf("Bob comes back with %+v", m.Spawn)
		}

		leaves(b)
		refuse = false
		spots := hear(h, func(x *event.PlayerSpawnPlace) {
			if mode := known(x.P); mode != 2 || place != x.At {
				t.Errorf("before the first place %+v plugins see mode %v at %+v", x.At, mode, place)
			}
		})
		r.join("Bob")
		if len(*spots) != 1 {
			t.Errorf("plugins were asked for %d places", len(*spots))
		}
	})
}

// TestDataBeforeTheFirstPlace: plugins look at a player and at what they have stored with him before he is in the world, and add to it.
func TestDataBeforeTheFirstPlace(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		read := func(id int32) *nbt.Compound {
			v, err := h.core.EntityPDC(id)
			if err != nil {
				t.Fatal(err)
			}
			return v.(*nbt.Compound)
		}
		write := func(id int32, c *nbt.Compound) {
			if err := h.core.EntitySetPDC(id, c); err != nil {
				t.Error(err)
			}
		}
		b := r.join("Bob")
		id := int32(b.person().body.ID)
		r.do(func() { write(id, nbt.NewCompound().Put("home:x", int32(7))) })
		b.inbox.Closed(nil)
		r.until("Bob to leave", func() (gone bool) { r.do(func() { gone = r.sessions.ByName("Bob") == nil }); return gone })
		found := 0
		hear(h, func(x *event.PlayerSpawnPlace) {
			if most, err := h.core.EntityAttribute(x.P, int32(r.data.ID("minecraft:attribute", "minecraft:max_health"))); err != nil || most == nil || most.Value != 20 {
				t.Errorf("before the first place the most health is %+v: %v", most, err)
			}
			c := read(x.P)
			found = c.Len()
			write(x.P, c.Clone().Put("home:visits", int32(2)))
		})
		id = int32(r.join("Bob").person().body.ID)
		r.do(func() {
			if n := read(id).Len(); found != 1 || n != 2 {
				t.Errorf("plugins found %d values before the first place and %d later", found, n)
			}
		})
	})
}

// TestThrownOutInHardcore lets a plugin throw somebody out who is coming back.
func TestThrownOutInHardcore(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		heard := hear[event.PlayerGameModeChange](h, nil)
		hear(h, func(x *event.PlayerRespawn) {
			r.sessions.Of(entity.ID(x.P)).Kick(text.Plain("enough"))
		})
		r.do(func() {
			if err := h.core.WorldSet(0, "hardcore", int8(1)); err != nil {
				t.Error(err)
			}
		})
		r.must("kill Alice")
		a.push(in.Respawn{})
		r.until("Alice to leave", func() (gone bool) { r.do(func() { gone = r.sessions.ByName("Alice") == nil }); return gone })
		if len(*heard) > 0 {
			t.Errorf("plugins heard %+v of somebody who has left", *heard)
		}
		r.do(func() {
			if !(rules{r.Game}).on(r.main().level, "minecraft:spectators_generate_chunks") {
				t.Error("spectators make no new land although nobody is one")
			}
		})
	})
}

func startWithWorlds(t *testing.T, data *registry.Data) (*rig, *atlas, *host) {
	d, h := newDisk(data), &host{own: "greet"}
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	return startWithHost(t, d, h, func(o *Options) { o.Levels = a }), a, h
}

// TestEveryAddedWorldIsHardcoreByItself, and those of the level are together.
func TestEveryAddedWorldIsHardcoreByItself(t *testing.T) {
	r, a, h := startWithWorlds(t, testData())
	l := r.create(arena(stoneFloor))
	wild := arena(stoneFloor)
	wild.Key, wild.Name, wild.Hardcore = "minecraft:wild", "Wild", true
	w := r.create(wild)
	r.do(func() {
		both, main := rules{r.Game}, r.main().level
		same := func(what string, first, added uint8) {
			t.Helper()
			if m, n := both.Difficulty(main), both.Difficulty(l); m != first || n != added || both.difficultyOf(l).Level != added {
				t.Errorf("%s the world has difficulty %d and the added one %d", what, m, n)
			}
		}
		set := func(l *tick.Level, on int8) {
			t.Helper()
			if err := h.core.WorldSet(int32(l.Index), "hardcore", on); err != nil {
				t.Error(err)
			}
			if now, err := h.core.WorldGet(int32(l.Index), "hardcore"); now != on || err != nil {
				t.Errorf("hardcore is %v, %v", now, err)
			}
		}
		set(main, 1)
		same("with hardcore", hard, easy)
		if now, _ := h.core.WorldGet(1, "hardcore"); now != int8(1) {
			t.Error("the nether of the level is not hardcore")
		}
		both.SetDifficulty(l, 0)
		both.SetDifficulty(main, easy)
		same("after a change", hard, 0)
		set(main, 0)
		same("without hardcore", hard, 0)
		both.SetDifficulty(main, easy)
		set(l, 1)
		same("when the added one is hardcore", easy, 0)
		both.SetDifficulty(l, 2)
		same("after a change of that", easy, 2)
		if now, _ := h.core.WorldGet(0, "hardcore"); now != int8(0) {
			t.Error("the first world is hardcore as well")
		}
		if now, _ := h.core.WorldGet(int32(w.Index), "hardcore"); now != int8(1) || both.Difficulty(w) != easy {
			t.Errorf("a world that is made for it is hardcore: %v, with difficulty %d", now, both.Difficulty(w))
		}
	})
	r.stop(server.ExitOK)
	if one, two := a.worlds["minecraft:arena"].State, a.worlds["minecraft:wild"].State; !one.Hardcore || one.Difficulty != 2 || !two.Hardcore {
		t.Errorf("the worlds are saved as %+v and %+v", one, two)
	}
}

// TestDeathInHardcore ends the game everywhere on a hardcore server, but nowhere else: Paper lets those live on who die in a hardcore world of a
// plugin. In the versions before 26.2 spectators make no new land from then on. Plugins hear that the dead come back in another world.
func TestDeathInHardcore(t *testing.T) {
	const explores key.Key = "minecraft:spectators_generate_chunks"
	for _, c := range []struct {
		server, world, there bool // hardcore, and whether the death is in the world of the plugin
		want                 entities.Mode
	}{
		{false, false, true, entities.Survival}, {false, true, true, entities.Survival}, {false, true, false, entities.Survival},
		{true, false, true, entities.Spectator}, {true, false, false, entities.Spectator},
	} {
		data := testData()
		names := data.Reg[ruleRegistry]
		names.ByKey[explores], names.Keys = registry.ID(len(names.Keys)), append(names.Keys, explores)
		data.GameRules = append(data.GameRules, registry.GameRule{Switch: true, Default: 1, Max: 1})
		data.Version.Protocol = protocol26_1
		r, _, h := startWithWorlds(t, data)
		w := arena(stoneFloor)
		w.Hardcore = c.world
		l, a := r.create(w), r.join("Alice")
		who := a.person()
		r.do(func() {
			r.levels.info.Hardcore = c.server
			if _, err := r.chunks.Load(t.Context(), l, geom.ChunkPos{}, true); err != nil {
				t.Error(err)
			}
			if c.there && !who.session.Teleport(session.Place{Level: l, Pos: geom.Vec3{X: 8, Y: 10, Z: 8}}, "PLUGIN") {
				t.Error("Alice stays at home")
			}
			r.entities.Kill(who.body.Entity)
			if who.alive() {
				t.Error("Alice does not die")
			}
		})
		changes := hear[event.PlayerChangedWorld](h, nil)
		a.push(in.Respawn{})
		r.until("the next life of Alice", func() bool { return r.lives(who) })
		if c.there && (len(*changes) != 1 || (*changes)[0].From != int32(l.Index)) || !c.there && len(*changes) > 0 {
			t.Errorf("%+v: plugins hear of the changes %+v", c, *changes)
		}
		if who.body.Mode != c.want {
			t.Errorf("%+v: Alice comes back in mode %d", c, who.body.Mode)
		}
		r.do(func() {
			all := rules{r.Game}
			if first, added := all.on(r.main().level, explores), all.on(l, explores); first == c.server || added == c.server {
				t.Errorf("%+v: spectators make new land in the first world: %t, in the added one: %t", c, first, added)
			}
		})
		r.stop(server.ExitOK)
	}
}
