package progress

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// porter lets a player leave at the first thing that it hears, and counts what it is told about that player afterwards.
type porter struct {
	umpire
	leave func(*entities.Player)
	heard int
}

func (x *porter) hears(p *entities.Player) bool {
	if x.heard++; x.heard == 1 {
		x.leave(p)
	}
	return true
}

func (x *porter) Revoking(p *entities.Player, _ key.Key, _ string) bool { return x.hears(p) }

func (x *porter) Carrying(p *entities.Player, _ int, _, _ item.Stack) bool { return x.hears(p) }

// TestNobodyHearsMoreOfThoseWhoLeave has things of which there is more than one to tell.
func TestNobodyHearsMoreOfThoseWhoLeave(t *testing.T) {
	for what, do := range map[string]func(s *scene, p *person){
		"an advancement with three criteria is taken away": func(s *scene, p *person) {
			s.Grant(p.Entity, "a:a", "", true)
			if s.Revoke(p.Entity, "a:a", "") {
				t.Error("somebody who has gone loses an advancement")
			}
		},
		"three places of an inventory change": func(s *scene, p *person) {
			for i := range 3 {
				p.inv.Set(i, s.stack("egg", 1))
			}
			s.now++
			s.Begin(s.now)
			s.Turn(p.Player, s.now)
		},
	} {
		x := &porter{}
		s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x", "y", "z")}, func(env *Env) { env.Listener = x })
		x.leave = func(p *entities.Player) {
			s.beings.Leave(p)
			s.Service.Leave(p)
		}
		p := s.join("Alice", nil)
		x.heard = 1
		s.turns(1, p)
		x.heard = 0
		if do(s, p); x.heard != 1 {
			t.Errorf("%s: %d calls", what, x.heard)
		}
	}
}
