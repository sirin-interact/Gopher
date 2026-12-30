package entities

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

func TestCartographersSellMaps(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		items := b.env.Items.(*item.Catalog)
		var sought []loot.Treasure
		b.env.Chart = func(l *tick.Level, at geom.BlockPos, st item.Stack, want loot.Treasure) item.Stack {
			equal(t, "where", l == b.level && at == geom.BlockPos{Y: 64}, true)
			sought = append(sought, want)
			if b.data.Items[st.Item].Key == "minecraft:map" {
				st = items.Transmute(st, items.Item("minecraft:filled_map"), 1)
			}
			return items.With(st, items.Types.MapID, int32(len(sought)))
		}
		vain := false
		b.env.Vain = func(st item.Stack) bool { return vain && mapNumber(b, st) }
		maps := func(level int32) (n int) {
			e, _, x := b.villager(0.5, 0.5)
			b.SetJob(e, b.data.ID(professions, "minecraft:cartographer"), level)
			b.stock(e, x, 5)
			for _, o := range x.Trader.Offers {
				if mapNumber(b, o.Result) {
					n++
				}
			}
			return n
		}
		equal(t, v+": a map to a mansion among the last offers", maps(5) == 1 && len(sought) == 1 && strings.Contains(sought[0].Destination, "woodland"), true)

		p, _ := b.join("Anna", 0.5, 64, 1.5)
		e, _, x := b.villager(0.5, 0.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:cartographer"), 5)
		b.stock(e, x, 1)
		all := len(x.Trader.Offers)
		vain = true
		equal(t, "trades", b.Trade(p, e), true)
		if left := x.Trader.Offers; len(left) >= all || slices.ContainsFunc(left, func(o item.Offer) bool { return mapNumber(b, o.Result) }) {
			t.Errorf("%s: %d of %d offers are left where the maps lead nowhere", v, len(left), all)
		}

		b.env.Chart = nil
		equal(t, v+": maps where nobody finds anything", maps(5), 0)
	}
}

func mapNumber(b *lab, st item.Stack) bool {
	items := b.env.Items.(*item.Catalog)
	_, ok := items.Get(st, items.Types.MapID)
	return ok && strings.HasSuffix(string(b.data.Items[st.Item].Key), "map")
}
