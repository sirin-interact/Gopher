package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestLodestoneCompasses(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 2.5)
			at := geom.BlockPos{X: 1, Y: 64, Z: 0}
			use := func() bool { return b.UseOn(p, false, at, geom.South, [3]float32{}) }
			target := func(slot int) *nbt.Compound {
				return first(b.compoundPart(p.Inventory.Get(slot), lodestonePart).Compound("target"))
			}
			b.hold(p, "compass", 3)
			equal(t, "on air", use(), false)
			b.blocks.Put(at.X, at.Y, at.Z, "lodestone")
			equal(t, "on a lodestone", use(), true)
			equal(t, "compasses that are left", p.Inventory.Get(p.Held).Count, 2)
			if c := target(1); nbt.Format(c) != nbt.Format(Spot{"minecraft:overworld", at}.save()) {
				t.Errorf("points to %s", nbt.Format(c))
			}
			b.hold(p, "compass", 1)
			equal(t, "a single one", use(), true)
			equal(t, "points somewhere", target(p.Held) != nil, true)
			b.pass(21)
			equal(t, "still points somewhere", target(p.Held) != nil, true)
			b.blocks.Put(at.X, at.Y, at.Z, "stone")
			b.pass(21)
			equal(t, "points to nothing", target(p.Held) == nil && target(1) == nil && b.compoundPart(p.Inventory.Get(p.Held), lodestonePart) != nil, true)
		})
	}
}
