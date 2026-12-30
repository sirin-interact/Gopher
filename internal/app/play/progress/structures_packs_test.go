package progress

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Whoever is in a piece of a structure has found it, and nobody who stands beside it.
func TestPackStructures(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		for name, structure := range map[string]string{
			"nether/find_fortress": "fortress", "nether/find_bastion": "bastion_remnant", "end/find_end_city": "end_city", "story/follow_ender_eye": "stronghold",
			"adventure/minecraft_trials_edition": "trial_chambers",
		} {
			s := sceneOf(t, d, nil)
			here := land{s.blocks, s.level.Dim.NewColumn(geom.ChunkPos{})}
			piece := nbt.NewCompound().Put("id", "minecraft:jigsaw").Put("BB", []int32{0, 60, 0, 5, 70, 5})
			start := nbt.NewCompound().Put("id", "minecraft:"+structure).Put("Children", nbt.NewList(nbt.CompoundKind, piece))
			here.column.Extra = nbt.NewCompound().Put("structures", nbt.NewCompound().Put("starts", nbt.NewCompound().Put("minecraft:"+structure, start)).
				Put("References", nbt.NewCompound().Put("minecraft:"+structure, []int64{0})))
			s.level.Blocks = here
			p := s.join("Alice", nil)
			s.move(p, s.level, 8, 64, 3)
			s.turns(placeEvery, p)
			if s.Has(p.Entity, key.MC(name), "") {
				t.Errorf("%s beside it", name)
			}
			s.move(p, s.level, 3, 64, 3)
			if s.turns(placeEvery, p); !s.Has(p.Entity, key.MC(name), "") {
				t.Errorf("no %s inside of it", name)
			}
		}
	})
}
