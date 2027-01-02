package entities

import (
	"maps"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Measured with a pig and a player in deep water, and with axolotls on land between water and lava.
func TestPacksChooseWhoSwims(t *testing.T) {
	for _, packed := range []bool{false, true} {
		everyVersion(t, func(t *testing.T, b *lab) {
			d := b.data
			if packed {
				all := maps.Clone(d.AllTags())
				all[fluids] = maps.Clone(all[fluids])
				for _, tag := range []key.Key{"minecraft:entity_floatable", "minecraft:swimmable", "minecraft:axolotl_tries_to_find"} {
					all[fluids][tag] = []registry.ID{d.ID(fluids, "minecraft:lava")}
				}
				b = newLabWith(t, d.With(&registry.Fresh{Tags: all, File: d.Files, List: d.Dir}), nil)
				b.place(-12, 63, -12, 12, 63, 12, "stone")
			}
			own := func(tag key.Key) bool { return !packed || !d.Knows(fluids, tag) }
			b.shorePond(-3, -3, 3, 3, 6)
			pig, _ := b.put("pig", 0.5, 60, 0.5)
			p, _ := b.join("Anna", 2.5, 60, 0.5)
			p.SetFlag(b.known.flags, flagSprinting, true)
			b.pass(100)
			equal(t, "the pig floats", pig.Body.Pos.Y > 62.5, own("minecraft:entity_floatable"))
			equal(t, "the player swims", p.Flag(b.known.flags, flagSwimming), own("minecraft:swimmable"))
			b.exit(pig, entity.Discarded)
			axolotl, _ := b.put("axolotl", 6.5, 64, 0.5)
			seeks, looks := axolotlSeeksWater(0), false
			for range 400 {
				looks = looks || seeks.begin(b.shoreThought(axolotl))
				b.pass(1)
			}
			equal(t, "the axolotl looks for water", looks, own("minecraft:axolotl_tries_to_find"))
		})
	}
}
