package entities

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// turnPlayers is the system as the engine runs it.
func (s *Entities) turnPlayers(tk *tick.Tick) {
	x := turns{s}
	for i := range x.Items(tk) {
		x.Ahead(tk, 0, i)
	}
	x.Run(tk)
}

// tickPlayers is turnPlayers, but it also checks that nothing gets lost when a worker takes a player.
func (s *Entities) tickPlayers(tk *tick.Tick) {
	x := turns{s}
	x.Items(tk)
	for i, p := range s.turn {
		if s.quiet[i] = alive(p.Entity) && s.idlesLikeAll(p); s.quiet[i] {
			quietTurns++
		}
	}
	x.Run(tk)
}

var quietTurns int

func (s *Entities) idlesLikeAll(p *Player) bool {
	e, r, w := p.Entity, s.roomOf(p.Entity), &s.workers[0]
	w.enter(s, r)
	player, body, meta := *p, *e, slices.Clone(e.Meta)
	client, _ := p.Client.(*testClient)
	quiet := s.idles(w.space, r, p)
	quietPlayer, quietBody, quietMeta := *p, *e, slices.Clone(e.Meta)
	if quiet {
		*p, *e = player, body
		copy(e.Meta, meta)
		heard := 0
		if client != nil {
			heard = len(client.got)
		}
		s.tickPlayer(r, p)
		if client != nil && len(client.got) != heard {
			panic("a quiet player gets messages")
		}
	}
	if !reflect.DeepEqual(quietPlayer, *p) || !reflect.DeepEqual(quietBody, *e) || !reflect.DeepEqual(quietMeta, e.Meta) {
		panic("a quiet turn does not do the same as every other")
	}
	return quiet
}

func TestNothingHappensToMostPlayers(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Alice", 0.5, 64, 0.5)
	b.pass(5)
	quiet := func(what string, want bool, before func()) {
		t.Helper()
		b.pass(3)
		quietTurns = 0
		if before != nil {
			before()
		}
		if b.pass(1); quietTurns == 1 != want {
			t.Errorf("%s: %d quiet turns", what, quietTurns)
		}
	}
	quiet("a player that stands", true, nil)
	quiet("a walk", true, func() { b.Walk(p, plus(p.Body.Pos, geom.Vec3{X: 0.2, Z: 0.1}), true) })
	quiet("another item in the hand", false, func() { p.Held++ })
	quiet("sneaking", false, func() { b.SetSneaking(p, true) })
	quiet("sneaking on", true, nil)
	quiet("getting up", false, func() { b.SetSneaking(p, false) })
	quiet("a wound", false, func() { b.Hurt(p.Entity, b.Damage(cactus), 3) })
	quiet("a thing at its feet", false, func() {
		b.pass(400)
		b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("stone", 1), 0)
	})
	quiet("water", false, func() {
		at := blockAt(p.Body.Pos)
		b.blocks.Put(at.X, at.Y, at.Z, "water")
	})
}

// TestNearestOfManyPlayers compares what beings know of the players around their region with a look at all of them.
func TestNearestOfManyPlayers(t *testing.T) {
	b, _ := newPlain(t)
	r := rand.New(rand.NewPCG(8, 8))
	at := func() geom.Vec3 {
		return geom.Vec3{X: r.Float64()*(herdRegionsX*64-2) + 1, Y: 57 + r.Float64()*60, Z: r.Float64()*(herdRegionsZ*64-2) + 1}
	}
	k, asked, close := animal("cow", 1, 1, 1, ""), 0, 0
	k.goals = nil
	k.act = func(t *thought) {
		for _, reach := range []float64{10, nearSight, 100} {
			var want, got []*Player
			for _, p := range t.w.room.players {
				if p.Mode != Spectator && !p.Dead() && between(p.Body.Pos, t.e.Body.Pos) <= reach*reach {
					want = append(want, p)
				}
			}
			for _, h := range t.w.humans(reach) {
				if p := t.w.room.players[h.who]; between(h.at, t.e.Body.Pos) <= reach*reach {
					got = append(got, p)
				}
			}
			if !slices.Equal(got, want) {
				b.t.Fatalf("%d players within %v blocks, want %d", len(got), reach, len(want))
			}
			close += len(want)
		}
		var want *Player
		most := math.Inf(1)
		for _, p := range t.w.room.players {
			if d := between(p.Body.Pos, t.e.Body.Pos); d < most && p.Mode != Spectator && !p.Dead() {
				want, most = p, d
			}
		}
		if p, far := t.nearest(); p != want || math.Abs(far-most) > 1e-9 { // the last digit differs on ARM
			b.t.Fatalf("the nearest player is %v away, want %v", math.Sqrt(far), math.Sqrt(most))
		}
		asked++
	}
	b.teach("cow", k)
	for range 300 {
		b.Spawn(b.level, b.Types.ID("minecraft:cow"), at(), Summoned)
	}
	for i := range 60 {
		p, _ := b.join(fmt.Sprint("Player", i), 0, 0, 0)
		b.Move(p.Entity, Place{Level: b.level, Pos: at()})
		if i%10 == 0 {
			b.SetMode(p, Spectator)
		}
		if i%10 == 1 {
			b.SetHealth(p.Entity, 0)
		}
		if i%20 == 19 {
			b.pass(1)
		}
	}
	if asked < 500 || close == 0 {
		t.Errorf("only %d beings were asked, %d players were close", asked, close)
	}
}
