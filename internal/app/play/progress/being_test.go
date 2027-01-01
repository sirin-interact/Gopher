package progress

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// About knows more than this package does by itself.
func TestBeing(t *testing.T) {
	for _, wise := range []bool{false, true} {
		s := newScene(t, nil, func(e *Env) {
			if wise {
				e.About = func(e *entity.Entity) loot.Entity { return animal{simple: simple{e}, baby: true} }
			}
		})
		p := s.enter("Alice")
		b := s.being(p.Entity, s.env.Entities().Level(p.Entity), p.Body.Pos)
		if b.Flag("is_baby") != wise {
			t.Errorf("asked %v: a baby %v", wise, !wise)
		}
		for fire, burns := range map[int32]bool{-20: false, 0: false, 1: true} {
			if p.Fire = fire; b.Flag("is_on_fire") != burns {
				t.Errorf("%d ticks of fire: %v", fire, !burns)
			}
		}
	}
}
