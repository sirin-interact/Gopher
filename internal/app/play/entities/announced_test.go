package entities

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// doorkeeper hears of everything that is about to come, and may refuse it.
type doorkeeper struct {
	Quiet
	b       *lab
	refuses bool
	seen    []string
}

func (x *doorkeeper) Spawning(e *entity.Entity, _ *tick.Level, _ Reason) bool {
	x.seen = append(x.seen, strings.TrimPrefix(string(x.b.data.Entities[e.Type].Key), "minecraft:"))
	return !x.refuses
}

func (x *doorkeeper) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(x.seen, want) {
		t.Errorf("heard of %v, want %v", x.seen, want)
	}
	for _, name := range want {
		there := 0
		if !x.refuses {
			for _, other := range want {
				if other == name {
					there++
				}
			}
		}
		equal(t, name, len(x.b.of(name)), there)
	}
	x.seen = nil
}

// Measured on Paper: plugins hear of everything that comes into the world, not only of beings.
func TestThingsAreAnnounced(t *testing.T) {
	for _, refuses := range []bool{false, true} {
		b, p, _, _ := ledLab(t)
		b.blocks.Put(2, 64, 2, "oak_fence")
		x := &doorkeeper{b: b, refuses: refuses}
		b.env.Listener = x
		b.Award(b.level, geom.Vec3{X: 9.5, Y: 64, Z: 9.5}, 10)
		x.expect(t, "experience_orb", "experience_orb")
		b.awardWhole(b.level, geom.Vec3{X: -9.5, Y: 64, Z: 9.5}, 10)
		equal(t, "one large orb", len(x.seen), 1)
		x.seen = nil
		equal(t, "a knot", b.Tie(p, geom.BlockPos{X: 2, Y: 64, Z: 2}, false), !refuses)
		x.expect(t, "leash_knot")
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:tnt").Put("Pos", doubles(geom.Vec3{X: 9.5, Y: 64, Z: -9.5})))
		if err != nil {
			t.Fatal(err)
		}
		ok, err := b.Introduce(e, b.level, Summoned)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "summoned", ok, !refuses)
		x.expect(t, "tnt")
	}
}

func TestCloudsAndFangsAreAnnounced(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		cow, _ := b.put("cow", 0.5, 64, 0.5)
		for _, refuses := range []bool{false, true} {
			x := &doorkeeper{b: b, refuses: refuses}
			b.env.Listener = x
			b.growFangs(cow, geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, 62, 66, 0, 9)
			x.expect(t, "evoker_fangs")
			b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:lingering_potion"), Item: b.potion("lingering_potion", "swiftness"), At: geom.Vec3{X: 9.5, Y: 66, Z: 9.5}, Way: geom.Vec3{Y: -1}, Force: 0.5})
			b.until("it breaks", 20, func() bool { return len(x.seen) > 0 })
			b.pass(2)
			x.expect(t, "area_effect_cloud")
			for _, name := range []string{"evoker_fangs", "area_effect_cloud"} {
				for _, e := range b.of(name) {
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}
