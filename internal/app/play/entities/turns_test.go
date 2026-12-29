package entities

import (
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
