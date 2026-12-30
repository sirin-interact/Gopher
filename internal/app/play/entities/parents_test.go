package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// matchmaker stores a value on whoever it is asked about.
type matchmaker struct {
	Quiet
	b       *lab
	refuses bool
	births  int
}

func (x *matchmaker) Courting(e *entity.Entity, _ *Player, _ *int32) bool {
	x.b.rewrites(e)
	return true
}

func (x *matchmaker) Breeding(_, mother, father, _ *entity.Entity, _ item.Stack, _ *int32) bool {
	x.births++
	x.b.rewrites(mother)
	x.b.rewrites(father)
	return !x.refuses
}

func TestRewrittenParentsRest(t *testing.T) {
	for _, refuses := range []bool{false, true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		x := &matchmaker{b: b, refuses: refuses}
		b.env.Listener = x
		b.join("Anna", 0.5, 64, 4.5)
		one, _ := b.put("cow", 0.5, 64, 0.5)
		two, _ := b.put("cow", 2.5, 64, 0.5)
		for _, e := range []*entity.Entity{one, two} {
			equal(t, "is fed", b.Breed(e) && e.Logic.(*Mob).Love > 0, true)
		}
		b.pass(500)
		equal(t, "births", x.births, 1)
		for _, e := range []*entity.Entity{one, two} {
			equal(t, "rests", e.Logic.(*Mob).Growth > 0, !refuses)
		}
	}
}
