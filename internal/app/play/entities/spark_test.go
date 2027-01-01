package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// arson writes down who or what sets somebody on fire.
type arson struct {
	Quiet
	sparks []Spark
	hits   []Source
}

func (x *arson) Burning(_ *entity.Entity, _ *int32, by Spark) bool {
	x.sparks = append(x.sparks, by)
	return true
}

func (x *arson) Hurting(_ *entity.Entity, h *Hit) bool {
	x.hits = append(x.hits, h.Source)
	return true
}

// TestBlocksThatBurnAreNamed, for players as for mobs. The harm of a fire is that of no block, as on Paper.
func TestBlocksThatBurnAreNamed(t *testing.T) {
	for _, c := range []struct {
		block  string
		at     geom.BlockPos
		damage key.Key
		named  bool
	}{{"fire", geom.BlockPos{Y: 64}, inFire, false}, {"lava", geom.BlockPos{Y: 63}, inLava, true}} {
		for _, who := range []string{"player", "cow"} {
			b, x := newLab(t, nil), &arson{}
			b.place(0, 63, 0, 0, 63, 0, "netherrack")
			b.place(c.at.X, c.at.Y, c.at.Z, c.at.X, c.at.Y, c.at.Z, c.block)
			at := geom.Vec3{X: 0.5, Y: float64(c.at.Y) + 0.1, Z: 0.5}
			if who == "player" {
				b.join("Anna", at.X, at.Y, at.Z)
			} else {
				b.put(who, at.X, at.Y, at.Z)
			}
			b.env.Listener = x
			b.pass(3)
			if len(x.sparks) == 0 || x.sparks[0].By != nil || x.sparks[0].Block == nil || *x.sparks[0].Block != c.at {
				t.Errorf("%s in %s is set on fire by %+v", who, c.block, x.sparks)
			}
			if len(x.hits) == 0 || x.hits[0].Type != b.Damage(c.damage).Type || (x.hits[0].Manner == Touched) != c.named || c.named && x.hits[0].Block != c.at {
				t.Errorf("%s in %s is hurt by %+v", who, c.block, x.hits)
			}
		}
	}
}

func TestMissilesThatBurnAreNamed(t *testing.T) {
	for _, name := range []string{"arrow", "small_fireball"} {
		b, x := newLab(t, nil), &arson{}
		cow, m := b.put("cow", 0.5, 64, 0.5)
		m.Still = true
		b.pass(1)
		b.env.Listener = x
		e := b.load(t, name, geom.Vec3{X: 0.5, Y: 66.5, Z: 0.5}, "Motion", doubles(geom.Vec3{Y: -0.8}), "Fire", int16(200))
		if b.pass(10); len(x.sparks) != 1 || x.sparks[0].By != e || x.sparks[0].Block != nil || Fire(cow) <= 0 {
			t.Errorf("a burning %s is %+v for the cow, which burns for %d", name, x.sparks, Fire(cow))
		}
	}
}
