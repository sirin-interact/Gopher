package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

type cageWatch struct {
	Quiet
	s     *Entities
	level *tick.Level
}

func (w *cageWatch) Releasing(e *entity.Entity, _ *tick.Level, _ geom.BlockPos) bool {
	w.level = w.s.Level(e)
	return false
}

// Plugins ask in which world a mob is that a spawner is about to let out.
func TestCagedMobsHaveAWorld(t *testing.T) {
	b, _ := newRealLab(t, 12)
	w := &cageWatch{s: b.Entities}
	b.env.Sky, b.env.Listener = &testSky{}, w
	lit := nbt.NewCompound().Put("sky_light_limit", nbt.NewCompound().Put("max_inclusive", int32(15)).Put("min_inclusive", int32(0)))
	for range 50 {
		b.Uncage(b.level, geom.BlockPos{Y: 70}, &Caged{Being: nbt.NewCompound().Put("id", "minecraft:zombie"), Rules: lit, Reach: 4, Crowd: 6, Why: FromCage})
	}
	if w.level != b.level {
		t.Errorf("a zombie of a spawner is in %v", w.level)
	}
}

func TestUncage(t *testing.T) {
	count := func(b *lab, kind string, rules *nbt.Compound) (n int) {
		cage := geom.BlockPos{Y: 70}
		for range 400 {
			e, crowded := b.Uncage(b.level, cage, &Caged{Being: nbt.NewCompound().Put("id", kind), Rules: rules, Reach: 4, Crowd: 6, Why: FromCage})
			if e != nil {
				n++
				if d := e.Body.Pos.X - 0.5; d < -4 || d > 4 {
					t.Errorf("%s appears at %v", kind, e.Body.Pos)
				}
			} else if crowded {
				break
			}
		}
		return n
	}
	b, _ := newRealLab(t, 12)
	b.env.Sky = &testSky{}
	b.light(60)
	if n := count(b, "minecraft:zombie", nil); n != 0 {
		t.Errorf("%d zombies in the sun", n)
	}
	lit := nbt.NewCompound().Put("sky_light_limit", nbt.NewCompound().Put("max_inclusive", int32(15)).Put("min_inclusive", int32(0)))
	if n := count(b, "minecraft:zombie", lit); n != 6 {
		t.Errorf("%d zombies by rules of their own, want 6", n)
	}
	if n := count(b, "minecraft:cow", nil); n != 0 {
		t.Errorf("%d cows in the air", n)
	}
	b.rules.difficulty = peaceful
	if n := count(b, "minecraft:skeleton", lit); n != 0 {
		t.Errorf("%d skeletons in a peaceful world", n)
	}
	if n := count(b, "minecraft:item", nil); n != 0 {
		t.Errorf("%d items without a stack", n)
	}
}
