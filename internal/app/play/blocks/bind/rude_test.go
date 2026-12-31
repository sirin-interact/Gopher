package bind

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestChestThatGoesWhileItOpens: whoever hears of the lock or the loot of a large chest breaks a half of it, or closes the world.
func TestChestThatGoesWhileItOpens(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		goods := s.goods
		if s.d.Version.Name == "test" {
			itemtest.Files(s.d, map[string]string{"data/minecraft/loot_table/chests/igloo_chest.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}]}]}`})
		}
		defer func() { goods.Found = nil }()
		east := block.Next(at, geom.East)
		for name, harm := range map[string]func(s *shop){
			"first":  func(s *shop) { s.put(east, "air") },
			"second": func(s *shop) { s.put(at, "air") },
			"both":   func(s *shop) { s.put(at, "air"); s.put(east, "air") },
			"world": func(s *shop) {
				for x := int32(-2); x < 2; x++ {
					for z := int32(-2); z < 2; z++ {
						s.world.Remove(geom.ChunkPos{X: x, Z: z})
					}
				}
			},
		} {
			for _, when := range []string{"lock", "loot"} {
				s := newShop(t, goods)
				s.hands.Windows.(*Screens).Bus = s.bus
				s.put(at, "chest[type=left,facing=north]")
				s.put(east, "chest[type=right,facing=north]")
				if when == "loot" {
					for _, p := range []geom.BlockPos{at, east} {
						s.blocks.SetEntityData(s.level, p, nbt.NewCompound().Put("LootTable", "minecraft:chests/igloo_chest"))
					}
				}
				goods.Found = func(_ blocks.Place, _ *entity.Entity, _ key.Key, _ float32, list []item.Stack) []item.Stack {
					harm(s)
					return list
				}
				if when == "lock" {
					s.bus.On(event.KindBlockLock, func(event.Event) { harm(s) })
				}
				s.click(at)
				s.screen.Sync()
				if w := s.screen.Window(); w.ID() != 0 && name != "first" && name != "second" {
					t.Errorf("%s, %s: %q is open", when, name, w.Kind)
				}
			}
		}
	})
}
