package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// TestReclaim: the plugins are gone while a player has an inventory of one of them open.
func TestReclaim(t *testing.T) {
	const move, pick = in.ClickMode(inventory.QuickMove), in.ClickMode(inventory.Pickup)
	for _, x := range []struct {
		name   string
		lent   bool
		clicks func(p *tester, v *inventory.Inventory)
		own    map[string]int32 // the player had 10 coal, 8 bread and 1 iron_sword, the plugin 5 stone and 64 bread
	}{
		{"nothing", true, func(*tester, *inventory.Inventory) {}, map[string]int32{"coal": 10, "bread": 8, "iron_sword": 1}},
		{"put in and taken out", true, func(p *tester, _ *inventory.Inventory) {
			p.click(9+27, 0, move)
			p.click(0, 0, move)
			p.click(1, 1, pick) // half of it stays at the pointer
		}, map[string]int32{"coal": 10, "bread": 8, "iron_sword": 1}},
		{"back again", true, func(p *tester, _ *inventory.Inventory) {
			p.click(9+27, 0, move)
			p.click(2, 0, move)
		}, map[string]int32{"coal": 10, "bread": 8, "iron_sword": 1}},
		{"the plugin has used it up", true, func(p *tester, v *inventory.Inventory) {
			p.click(9+27, 0, move)
			p.click(9+27+2, 0, move)
			v.Set(2, item.Stack{})
		}, map[string]int32{"bread": 8, "iron_sword": 1}},
		{"a chest", false, func(p *tester, _ *inventory.Inventory) {
			p.click(9+27, 0, move)
			p.click(0, 0, move)
		}, map[string]int32{"stone": 5, "bread": 8, "iron_sword": 1}},
	} {
		t.Run(x.name, func(t *testing.T) {
			p := newTest(t)
			for i, s := range []item.Stack{p.of("coal", 10), p.of("bread", 8), p.of("iron_sword", 1)} {
				p.Inv.Set(i, s)
			}
			v := inventory.New(p.book.Items, 9)
			v.Set(0, p.of("stone", 5))
			v.Set(1, p.of("bread", 64))
			p.open(p.Plain("minecraft:generic_9x1", Station{Lent: x.lent}, v))
			x.clicks(p, v)
			p.Reclaim()
			p.Reclaim()
			p.Close(Disconnected)
			got := map[string]int32{}
			for _, s := range append(p.Inv.All(), p.dropped...) {
				if !s.Empty() {
					got[string(p.book.Items.Name(itemRegistry, s.Item))[len("minecraft:"):]] += s.Count
				}
			}
			if len(got) != len(x.own) {
				t.Errorf("the player has %v, want %v", got, x.own)
			}
			for name, n := range x.own {
				if got[name] != n {
					t.Errorf("the player has %v, want %v", got, x.own)
				}
			}
		})
	}
}
