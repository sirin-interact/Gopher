package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// Plugins decide around whom beings appear, and how far around them.
func TestPluginsAndNaturalSpawning(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		alice := a.person().body
		ok, reach := false, int32(-1)
		heard := hear(h, func(e *event.PlayerLures) {
			if e.Cancelled = !ok; reach >= 0 {
				e.Reach = reach
			}
		})
		farthest := func() (n int, far int32) {
			r.do(func() {
				home := entity.ChunkAt(alice.Body.Pos)
				for e := range r.main().level.Ents.(*entity.Index).All() {
					if _, is := e.Logic.(*entities.Mob); is {
						c := entity.ChunkAt(e.Body.Pos)
						n, far = n+1, max(far, c.X-home.X, home.X-c.X, c.Z-home.Z, home.Z-c.Z)
					}
				}
			})
			return n, far
		}
		r.must("time set midnight")
		a.wait(5)
		r.do(func() {
			if len(*heard) > 0 {
				t.Errorf("%d questions where nothing appears", len(*heard))
			}
		})
		r.must("gamerule minecraft:spawn_mobs true")
		a.wait(100)
		if n, _ := farthest(); n != 0 {
			t.Errorf("%d beings appear although the plugin does not want it", n)
		}
		r.do(func() {
			if n := len(*heard); n < 95 || (*heard)[0].P != int32(alice.ID) || (*heard)[0].Reach < 1 {
				t.Fatalf("%d questions, the first one %+v", n, (*heard)[0])
			}
			ok, reach = true, 2
		})
		r.until("beings close by", func() bool { n, _ := farthest(); return n > 5 })
		if n, far := farthest(); far > 3 {
			t.Errorf("%d beings, up to %d chunks away", n, far)
		}
	})
}

// The limits of mobs count in as many chunks as run around a player.
func TestChunksThatRunAroundSomebody(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	p := r.join("Alice").person()
	r.do(func() {
		for _, x := range [][4]int32{{7, 3, 3, 3}, {4, 9, 4, 3}} {
			r.sessions.SetReach(r.main().level, x[0], x[1])
			if all, spawn := r.runsAround(p.body); all != x[2] || spawn != x[3] {
				t.Errorf("%d chunks run and mobs appear in %d with a view of %d and a simulation of %d", all, spawn, x[0], x[1])
			}
		}
	})
}
