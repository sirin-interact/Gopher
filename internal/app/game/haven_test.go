package game

import (
	"fmt"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestPluginsChooseWhereTheDeadComeBack: those with a bed go on coming back there, and whoever is new begins there only since 26.1.
func TestPluginsChooseWhereTheDeadComeBack(t *testing.T) {
	for _, protocol := range []int32{protocol26_1 - 1, protocol26_1} {
		t.Run(fmt.Sprint(protocol), func(t *testing.T) { testHaven(t, protocol) })
	}
}

func testHaven(t *testing.T, protocol int32) {
	data := testData()
	data.Version.Protocol = protocol
	d, h := newDisk(data), &host{own: "greet"}
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = a })
	heard := hear[event.PlayerRespawn](h, nil)
	l, alice := r.create(arena(stoneFloor)), r.join("Alice")
	main, who := r.main().level, alice.person()
	dies := func(what string, want *tick.Level) {
		t.Helper()
		*heard = nil
		r.do(func() { r.entities.Kill(who.body.Entity) })
		alice.push(in.Respawn{})
		r.until("the next life of Alice", func() bool { return r.lives(who) })
		r.do(func() {
			if at := who.session.Level(); at != want || len(*heard) != 1 || (*heard)[0].At.W != int32(want.Index) {
				t.Errorf("%s Alice comes back in %s, and the plugins heard %+v", what, at.Dim.Key, *heard)
			}
		})
	}
	choose := func(l *tick.Level) {
		t.Helper()
		r.do(func() {
			if err := h.core.ServerSet("respawnWorld", int32(l.Index)); err != nil {
				t.Error(err)
			}
			if now, err := h.core.ServerGet("respawnWorld"); now != int32(l.Index) || err != nil {
				t.Errorf("the world is %v, %v", now, err)
			}
		})
	}
	move := func(x int32) {
		r.do(func() { spawns{r.Game}.SetWorldSpawn(l, geom.BlockPos{X: x, Y: 10, Z: 100}, geom.Rot{Yaw: 90}) })
	}

	dies("before a plugin chooses", main)
	move(100) // where nobody has been
	choose(l)
	for _, x := range []int32{100, 300} {
		move(x)
		dies("after that", l)
		if at := alice.at(); at != (geom.Vec3{X: float64(x) + 0.5, Y: 10, Z: 100.5}) {
			t.Errorf("Alice comes back at %v", at)
		}
	}
	bob := r.join("Bob").person()
	r.do(func() {
		if at := bob.session.Level(); at != map[bool]*tick.Level{true: l, false: main}[protocol >= protocol26_1] {
			t.Errorf("somebody new begins in %s", at.Dim.Key)
		}
		who.body.Home = &entities.Home{Spot: entities.Spot{Dim: overworld, Pos: geom.BlockPos{X: 3, Y: 4, Z: 3}}, Forced: true}
	})
	dies("with a bed", main)
	r.do(func() {
		bob.session.Teleport(session.Place{Level: main, Pos: geom.Vec3{X: 3.5, Y: 4, Z: 3.5}}, "PLUGIN")
	}) // or the world could not go
	r.do(func() {
		who.body.Home = nil
		if gone, err := h.core.WorldUnload(int32(l.Index), true); !gone || err != nil {
			t.Errorf("the world is gone: %t, %v", gone, err)
		}
		if now, err := h.core.ServerGet("respawnWorld"); now != int32(0) || err != nil {
			t.Errorf("without its world it is %v, %v", now, err)
		}
	})
	dies("without that world", main)

	l = r.create(arena(stoneFloor))
	dies("when it is there again", l)
	again := func() {
		t.Helper()
		r.stop(server.ExitOK)
		a.open = map[key.Key]bool{}
		r = startWithHost(t, d, h, func(o *Options) { o.Levels = a })
		heard, alice = hear[event.PlayerRespawn](h, nil), r.join("Alice")
		main, who = r.main().level, alice.person()
	}
	again()
	r.do(func() {
		if now, err := h.core.ServerGet("respawnWorld"); now != int32(0) || err != nil {
			t.Errorf("before the plugin has opened its world it is %v, %v", now, err)
		}
	})
	l = r.create(arena(stoneFloor))
	dies("after a restart", l)
	choose(main)
	dies("once a plugin wants the first world again", main)
	again()
	r.create(arena(stoneFloor))
	dies("after a restart with the first world", main)
}

// TestPluginsChooseAWorldBeforeItsSpawnIsKnown: the process that makes its land may take many seconds to start, and only the dead wait for it.
func TestPluginsChooseAWorldBeforeItsSpawnIsKnown(t *testing.T) {
	r, _, h, s := startWithLatecomer(t)
	l, alice := r.createQuickly(h, s), r.join("Alice")
	who, chosen := alice.person(), make(chan error, 1)
	r.server.Engine().Reenter(func() { chosen <- r.API().Async().ServerSet("respawnWorld", int32(l.Index)) })
	select {
	case err := <-chosen:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(patience):
		close(s.gate)
		t.Fatal("the server stands still until the spawn is known")
	}
	r.do(func() { r.entities.Kill(who.body.Entity) })
	alice.push(in.Respawn{})
	if alice.settle(); r.lives(who) {
		t.Error("Alice is back before anybody knows where")
	}
	close(s.gate)
	r.until("the next life of Alice", func() bool { return r.lives(who) })
	r.do(func() {
		if at := who.session.Level(); at != l {
			t.Errorf("Alice comes back in %s", at.Dim.Key)
		}
		if at := r.haven.near; at == nil {
			t.Error("nobody holds the land around the spawn")
		}
	})
	if alice.settle(); alice.at().Block().Chunk() != surveyed {
		t.Errorf("Alice comes back at %v", alice.at())
	}
}
