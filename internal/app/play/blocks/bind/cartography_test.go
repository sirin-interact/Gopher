package bind

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func TestMapsAreCopiedWithoutAnAtlas(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		c := s.goods.Items
		s.put(at, "cartography_table")
		s.click(at)
		w := s.screen.Window()
		if w.Kind != "minecraft:cartography_table" || len(w.Slots) != 39 {
			t.Fatalf("the window %q has %d slots", w.Kind, len(w.Slots))
		}
		w.Slots[0].Inv.Set(0, c.With(item.Stack{Item: c.Item("minecraft:filled_map"), Count: 4}, c.Types.MapID, int32(5)))
		w.Slots[1].Inv.Set(1, item.Stack{Item: c.Item("minecraft:map"), Count: 3})
		s.screen.Click(in.Click{Container: w.ID(), Slot: 2, Mode: in.QuickMove})
		if n := s.carried("filled_map"); n != 6 || w.Slots[0].Get().Count != 1 || !w.Slots[1].Get().Empty() {
			t.Errorf("%d maps were made, %d and %d items are left", n, w.Slots[0].Get().Count, w.Slots[1].Get().Count)
		}
		s.hears("ui.cartography_table.take_result") // once for all three
	})
}

// mapService lets a table change every map.
type mapService struct{}

func (mapService) Map(int32) (int32, bool, bool) { return 0, false, true }
func (mapService) Extend(int32) int32            { return 6 }
func (mapService) Lock(int32) int32              { return 7 }

func TestMapsAreLockedWithAnAtlas(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		c := s.goods.Items
		s.hands.Windows.(*Screens).Maps = mapService{}
		s.put(at, "cartography_table")
		s.click(at)
		w := s.screen.Window()
		w.Slots[0].Inv.Set(0, c.With(item.Stack{Item: c.Item("minecraft:filled_map"), Count: 1}, c.Types.MapID, int32(5)))
		w.Slots[1].Inv.Set(1, item.Stack{Item: c.Item("minecraft:glass_pane"), Count: 1})
		s.screen.Click(in.Click{Container: w.ID(), Slot: 2})
		if id := c.Int(w.Carried, c.Types.MapID); w.Carried.Count != 1 || id != 7 {
			t.Errorf("the table gives %d maps with the number %d", w.Carried.Count, id)
		}
	})
}
