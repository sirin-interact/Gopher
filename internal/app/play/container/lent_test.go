package container

import (
	"maps"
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
			Reclaim(p.Screen)
			Reclaim(p.Screen)
			if got := p.leaves(); !maps.Equal(got, x.own) {
				t.Errorf("the player has %v, want %v", got, x.own)
			}
		})
	}
}

// leaves closes the window of a player who leaves, and counts what it has then.
func (p *tester) leaves() map[string]int32 {
	p.Leave()
	got := map[string]int32{}
	for _, s := range append(p.Inv.All(), p.dropped...) {
		if !s.Empty() {
			got[string(p.book.Items.Name(itemRegistry, s.Item))[len("minecraft:"):]] += s.Count
		}
	}
	return got
}

// TestReclaimFromOthers: several players look into the same inventory of a plugin, and one takes out what another has put in.
func TestReclaimFromOthers(t *testing.T) {
	const move, pick = in.ClickMode(inventory.QuickMove), in.ClickMode(inventory.Pickup)
	type counts = map[string]int32
	for _, x := range []struct {
		name   string
		shared bool
		clicks func(a, b *tester, v *inventory.Inventory)
		a, b   counts // they had 10 coal and 8 bread, the plugin 5 stone
	}{
		{"taken by the other", true, func(_, b *tester, _ *inventory.Inventory) { b.click(1, 0, move) }, counts{"coal": 10}, counts{"bread": 8}},
		{"half of it at the pointer", true, func(_, b *tester, _ *inventory.Inventory) { b.click(1, 1, pick) }, counts{"coal": 10}, counts{"bread": 8}},
		{"exchanged", true, func(a, b *tester, _ *inventory.Inventory) {
			b.click(1, 0, move)
			b.click(9+27, 0, move)
			a.click(1, 0, move)
			a.click(0, 0, move)
		}, counts{"coal": 10}, counts{"bread": 8}},
		{"no place left in the window", true, func(a, b *tester, v *inventory.Inventory) {
			b.click(1, 0, move)
			for i := range v.Len() {
				v.Set(i, a.of("stone", 64))
			}
		}, counts{"coal": 10}, counts{"bread": 8}},
		{"the other has lost it", true, func(_, b *tester, _ *inventory.Inventory) {
			b.click(1, 0, move)
			b.Inv.Clear()
		}, counts{}, counts{}},
		{"taken out of another inventory", false, func(_, b *tester, v *inventory.Inventory) {
			b.click(0, 0, move)
			v.Set(1, item.Stack{})
		}, counts{}, counts{"bread": 8}},
	} {
		for _, turned := range []bool{false, true} {
			a := newTest(t)
			b := newTester(t, a.book, nil)
			a.Inv.Set(0, a.of("coal", 10))
			b.Inv.Set(0, b.of("bread", 8))
			v := inventory.New(a.book.Items, 9)
			v.Set(0, a.of("stone", 5))
			seen := v
			if !x.shared {
				seen = inventory.New(a.book.Items, 9)
				seen.Set(0, a.of("coal", 3))
			}
			a.open(a.Plain("minecraft:generic_9x1", Station{Lent: true}, v))
			b.open(b.Plain("minecraft:generic_9x1", Station{Lent: true}, seen))
			a.click(9+27, 0, move)
			b.Sync()
			x.clicks(a, b, v)
			if turned {
				Reclaim(b.Screen, a.Screen)
			} else {
				Reclaim(a.Screen, b.Screen)
			}
			if one, other := a.leaves(), b.leaves(); !maps.Equal(one, x.a) || !maps.Equal(other, x.b) {
				t.Errorf("%s: the players have %v and %v, want %v and %v", x.name, one, other, x.a, x.b)
			}
		}
	}
}

// TestReclaimWhileAWindowCloses: that the plugins are gone may come out when somebody closes the window, or leaves.
func TestReclaimWhileAWindowCloses(t *testing.T) {
	for _, why := range []Reason{ByPlayer, Disconnected, Died} {
		p, j := newJudged(t)
		p.Inv.Set(0, p.of("coal", 10))
		v := inventory.New(p.book.Items, 9)
		p.open(p.Plain("minecraft:generic_9x1", Station{Lent: true}, v))
		p.click(9+27, 0, in.ClickMode(inventory.QuickMove))
		j.closed = func(*Window, Reason) { Reclaim(p.Screen) }
		if p.Close(why); !v.Get(0).Empty() || !item.Equal(p.Inv.Get(0), p.of("coal", 10)) {
			t.Errorf("%s: the plugin has %+v, the player %+v", why, v.Get(0), p.Inv.Get(0))
		}
	}
}
