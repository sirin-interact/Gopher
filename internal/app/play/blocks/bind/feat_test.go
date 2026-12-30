package bind

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestFeatsAreTold(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		var told []string
		var used int32
		s = newShop(t, s.goods, func(e *blocks.Env) {
			e.Feat = func(at blocks.Place, what blocks.Feat, by *entity.Entity, name key.Key, n int, of []item.Stack) {
				name = key.Key(strings.ReplaceAll(string(name), "oak_", "")) // as the test data calls the recipe
				told = append(told, fmt.Sprint(s.name(at.Pos), what, by != nil, name, n))
				if len(of) > 0 {
					used = of[0].Count
				}
			}
		})
		expect := func(want ...string) {
			t.Helper()
			if !slices.Equal(told, want) {
				t.Errorf("told %q, want %q", told, want)
			}
			told = nil
		}
		east, west := block.Next(at, geom.East), block.Next(at, geom.West)
		s.put(at, "crafter[orientation=east_up]")
		s.put(east, "chest")
		s.fill(at, 0, "oak_log", 3)
		s.put(west, "redstone_block")
		s.ticks(6)
		expect() // everything went into the chest
		s.put(west, "air")
		s.put(east, "air")
		s.put(west, "redstone_block")
		s.ticks(6)
		if expect(fmt.Sprint("minecraft:crafter", blocks.CrafterThrew, false, "minecraft:planks", 0)); used != 2 {
			t.Errorf("made one log out of %d, want the whole stack", used)
		}

		s.put(at, "chest")
		s.blocks.SetEntityData(s.level, at, nbt.NewCompound().Put("LootTable", "a:treasure"))
		s.click(at)
		s.click(at)
		expect(fmt.Sprint("minecraft:chest", blocks.LootFound, true, "a:treasure", 0))
		s.put(at, "chest")
		s.put(block.Next(at, geom.Down), "hopper[facing=down]")
		s.blocks.SetEntityData(s.level, at, nbt.NewCompound().Put("LootTable", "a:treasure"))
		s.ticks(10)
		expect(fmt.Sprint("minecraft:chest", blocks.LootFound, false, "a:treasure", 0))
	})
}
