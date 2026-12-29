package progress

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// About and Within know more than this package does by itself.
func TestBeing(t *testing.T) {
	for _, wise := range []bool{false, true} {
		s := newScene(t, nil, func(e *Env) {
			if wise {
				e.About = func(e *entity.Entity) loot.Entity { return animal{simple: simple{e}, baby: true} }
				e.Within = func(_ *tick.Level, at geom.BlockPos, _ []registry.ID) bool { return at.X == 5 }
			}
		})
		p := s.enter("Alice")
		b, here := s.being(p.Entity, p.Body.Pos), site{Level: s.level, s: s.Service}
		if b.Flag("is_baby") != wise || here.Within(geom.BlockPos{X: 5}, nil) != wise || here.Within(geom.BlockPos{X: 4}, nil) {
			t.Errorf("asked %v: a baby %v, within %v", wise, b.Flag("is_baby"), here.Within(geom.BlockPos{X: 5}, nil))
		}
		for fire, burns := range map[int32]bool{-20: false, 0: false, 1: true} {
			if p.Fire = fire; b.Flag("is_on_fire") != burns {
				t.Errorf("%d ticks of fire: %v", fire, !burns)
			}
		}
	}
}
