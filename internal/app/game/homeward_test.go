package game

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestWhoLeavesTheEndComesBack: on Paper that is no portal for plugins but a respawn, which differs after the credits.
func TestWhoLeavesTheEndComesBack(t *testing.T) {
	d := newDisk(testData())
	d.end = true
	r, h := startWithPlugins(t, d)
	a := r.join("Alice")
	who, end, main := a.person(), r.landNamed(theEnd).level, r.main().level
	var said []string
	say := func(what ...any) { said = append(said, fmt.Sprint(what...)) }
	diverts := false
	hear(h, func(*event.PlayerPortal) { say("portal") })
	hear(h, func(x *event.PlayerRespawn) {
		if say("respawn ", x.Reason, " ", x.Missing, " ", x.Told); diverts {
			who.session.Teleport(session.Place{Level: main, Pos: geom.Vec3{X: 2.5, Y: 4, Z: 2.5}}, "PLUGIN")
		}
	})
	hear(h, func(x *event.PlayerTeleport) { say("teleport ", x.Cause) })
	hear(h, func(x *event.PlayerChangedWorld) { say("from ", x.From == int32(end.Index)) })
	hear(h, func(x *event.PlayerHome) { say("home ", x.Cause) })
	unable := func() (n int) {
		for _, m := range a.read() {
			if e, ok := m.(*out.Event); ok && e.Code == eventNoReturn {
				n++
			}
		}
		return n
	}
	gone := &entities.Home{Spot: entities.Spot{Dim: overworld, Pos: geom.BlockPos{X: 3, Y: 4, Z: 3}}}
	for _, x := range []struct {
		name          string
		seen, diverts bool
		home          *entities.Home
		keeps         bool
		want          []string
	}{
		{"credits", false, false, nil, false, []string{"respawn END_PORTAL false true", "from true"}},
		{"no credits", true, false, nil, false, []string{"respawn END_PORTAL false false", "teleport UNKNOWN", "from true"}},
		{"credits without a bed", false, false, gone, false, []string{"respawn END_PORTAL true true", "home PLAYER_RESPAWN", "from true"}},
		{"no bed", true, false, gone, true, []string{"respawn END_PORTAL true false", "teleport UNKNOWN", "from true"}},
		{"a plugin diverts", true, true, nil, false, []string{"respawn END_PORTAL false false", "teleport PLUGIN", "from true"}},
	} {
		r.do(func() {
			who.session.Teleport(session.Place{Level: end, Pos: geom.Vec3{X: 2.5, Y: 4, Z: 2.5}}, "PLUGIN")
			who.body.Home, diverts = x.home, x.diverts
			who.body.Kept().PutBool(savedCredits, x.seen)
		})
		a.confirm()
		before := unable()
		r.do(func() {
			said = nil
			r.portals.by = map[entity.ID]*passage{who.body.ID: {away: true}}
			r.enterPortal(who.body.ID, blocks.Place{Level: end, Pos: geom.BlockPos{X: 2, Y: 4, Z: 2}}, false)
		})
		if !x.seen {
			a.settle()
			r.do(func() {
				if len(said) != 0 || who.session.Level() != end {
					t.Errorf("%s: before the client has seen them the plugins heard %q", x.name, said)
				}
			})
			a.push(in.Respawn{})
		}
		r.until("the way home", func() (home bool) {
			r.do(func() { home = who.session.Level() == main })
			return home
		})
		r.do(func() {
			if !slices.Equal(said, x.want) || (who.body.Home != nil) != x.keeps {
				t.Errorf("%s: the plugins heard %q, want %q, and the home is %v", x.name, said, x.want, who.body.Home)
			}
			if p := r.portals.by[who.body.ID]; p != nil && p.rests > r.thisTick()+coolPlayers {
				t.Errorf("%s: no portal works until %d, now is %d", x.name, p.rests, r.thisTick())
			}
		})
		if told := unable() - before; told != 0 != (x.home != nil) {
			t.Errorf("%s: the client hears %d times that the bed is gone", x.name, told)
		}
	}
}

// TestPluginsReviveAtOnce: they go on with somebody who lives again, even when its bed is in land that is not there yet.
func TestPluginsReviveAtOnce(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	a := r.join("Alice")
	who, l := a.person(), r.main().level
	r.do(func() {
		if _, err := r.chunks.Load(t.Context(), l, far.Chunk(), true); err != nil {
			t.Error(err)
		}
		r.chunks.Unload(l, far.Chunk())
	})
	r.until("the land is gone", func() (gone bool) {
		r.do(func() { gone = l.Blocks.Column(far.Chunk()) == nil })
		return gone
	})
	lives := hear[event.PlayerRespawn](h, nil)
	r.do(func() {
		who.body.Home = &entities.Home{Spot: entities.Spot{Dim: overworld, Pos: far}, Forced: true}
		r.entities.Kill(who.body.Entity)
		err := h.core.PlayerRespawn(int32(who.body.ID))
		if at := who.body.Body.Pos; err != nil || who.body.Dead() || at.X < 1590 || len(*lives) != 1 || (*lives)[0].Reason != "PLUGIN" {
			t.Errorf("Alice is at %v, dead %v, the plugins heard %+v: %v", at, who.body.Dead(), *lives, err)
		}
		if ok, err := h.core.EntityTeleport(int32(who.body.ID), event.Loc{X: 5.5, Y: 4, Z: 5.5}, "PLUGIN", 0); !ok || err != nil || who.body.Body.Pos.X != 5.5 {
			t.Errorf("then a plugin sends her to %v: %v, %v", who.body.Body.Pos, ok, err)
		}
	})
}
