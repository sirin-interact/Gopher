package progress

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// porter is a listener that does something as soon as it hears of what somebody carries.
type porter struct {
	Quiet
	do    func()
	heard int
}

func (x *porter) Carrying(*entities.Player, int, item.Stack, item.Stack) bool {
	x.heard++
	if x.do != nil {
		x.do()
	}
	return true
}

// TestCarriedAway: a listener that hears of new items sends the player to another level, or away.
func TestCarriedAway(t *testing.T) {
	x := &porter{}
	s := noticing(t, map[string][2]string{"water": {"enter_block", `{"block":"water"}`}}, func(e *Env) { e.Listener = x })
	below := s.addLevel(1, nether, 1)
	p := s.enter("Alice")
	s.blocks.Put(5, 64, 5, "water")
	s.turns(1, p)
	x.do = func() { s.move(p, below, 5.5, 64, 5.5) }
	p.inv.Set(0, s.stack("stick", 1))
	s.turns(1, p)
	s.expect(p, "where the other level has water")
	s.move(p, s.level, 5.5, 64, 5.5)
	s.turns(1, p)
	s.expect(p, "in the water", "water")
	if x.heard != 1 {
		t.Errorf("told %d times of one stick", x.heard)
	}

	x.heard, x.do = 0, func() {
		s.Leave(p.Player)
		s.beings.Leave(p.Player)
	}
	for i := range 3 {
		p.inv.Set(1+i, s.stack("stone", 1))
	}
	if s.Turn(p.Player, s.now+1); x.heard != 1 {
		t.Errorf("told %d times of somebody who has left at once", x.heard)
	}
}
