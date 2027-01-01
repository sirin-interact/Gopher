package container

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// chooser is what a judge says about choices.
type chooser struct {
	choosing  func(*key.Key) bool
	tuning    func(primary, secondary *registry.ID, pays *bool) bool
	selecting func(int) bool
	trading   func(*Deal) bool
	emptying  func(item.Stack, *int32)
	heard     []string
	quotes    bool // it wants to hear of them
}

func (c *chooser) Choosing(_ *Window, choice *key.Key) bool {
	c.heard = append(c.heard, string(*choice))
	return c.choosing == nil || c.choosing(choice)
}

func (c *chooser) Tuning(_ *Window, primary, secondary *registry.ID, pays *bool) bool {
	return c.tuning == nil || c.tuning(primary, secondary, pays)
}

func (c *chooser) Selecting(_ *Window, offer int) bool {
	return c.selecting == nil || c.selecting(offer)
}

func (c *chooser) Trading(_ *Window, d *Deal) bool { return c.trading == nil || c.trading(d) }

func (c *chooser) Quoting(_ *Window, offer int, gives item.Stack) {
	if c.quotes {
		c.heard = append(c.heard, fmt.Sprintf("offer %d gives %d", offer, gives.Count))
	}
}

func (c *chooser) Crafted(_ *Window, x item.Stack) {
	c.heard = append(c.heard, fmt.Sprintf("crafted %d", x.Count))
}

func (c *chooser) Emptying(_ *Window, x item.Stack, points *int32) {
	if c.emptying != nil {
		c.emptying(x, points)
	}
}

func (c *chooser) Scrolled(_ *Window, slot, was, now int) {
	c.heard = append(c.heard, fmt.Sprintf("slot %d from %d to %d", slot, was, now))
}

func (c *chooser) hears(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(c.heard, want) {
		t.Errorf("heard %q, want %q", c.heard, want)
	}
	c.heard = nil
}

func (p *tester) chooses(n int32) {
	p.t.Helper()
	p.Button(in.ContainerButton{Container: p.Window().ID(), Button: n})
	p.Sync()
	p.check("choose")
}

func TestAskedStonecutter(t *testing.T) {
	p, j := newJudged(t)
	p.open(p.Stonecutter(Station{}))
	p.put(0, p.of("stone", 5))
	p.Sync()
	refuse, other := true, key.Key("")
	j.choosing = func(choice *key.Key) bool {
		if other != "" {
			*choice = other
		}
		return !refuse
	}
	p.chooses(1)
	p.expect("a refused choice", 1, item.Stack{})
	second := j.heard[0]
	refuse = false
	p.chooses(0)
	first := p.at(1)
	other = key.Key(second)
	p.chooses(0)
	if first.Empty() || p.at(1).Empty() || p.at(1) == first || p.props[0] != 1 {
		t.Errorf("another choice makes %+v instead of %+v", p.at(1), first)
	}
	other = "a:b"
	p.chooses(0)
	if p.props[0] != 1 {
		t.Errorf("something unknown is chosen: %d", p.props[0])
	}
	j.heard = nil
	p.chooses(9)
	j.hears(t)
}

func TestAskedLoom(t *testing.T) {
	p, j := newJudged(t)
	p.open(p.Loom(Station{}))
	p.put(0, p.of("white_banner", 1))
	p.put(1, p.of("red_dye", 1))
	p.Sync()
	j.choosing = func(choice *key.Key) bool { *choice = "minecraft:stripe_top"; return true }
	p.chooses(0)
	p.expect("another pattern", 3, p.with(p.of("white_banner", 1), p.c.Types.BannerPatterns, nbt.NewList(nbt.CompoundKind, compound("pattern", "minecraft:stripe_top", "color", "red"))))
	j.choosing = func(*key.Key) bool { return false }
	j.heard = nil
	p.chooses(0)
	if len(j.heard) != 1 || p.props[0] != 1 {
		t.Errorf("a refused pattern is chosen: %d after %q", p.props[0], j.heard)
	}
}

func TestAskedBeacon(t *testing.T) {
	p, j := newJudged(t)
	b := &Beacon{Levels: 1, Primary: registry.None, Secondary: registry.None}
	p.open(p.Beacon(Station{}, b))
	speed, haste, wither := p.c.ID("minecraft:mob_effect", "minecraft:speed"), p.c.ID("minecraft:mob_effect", "minecraft:haste"), p.c.ID("minecraft:mob_effect", "minecraft:wither")
	for _, v := range []struct {
		name      string
		ok, pays  bool
		give, got registry.ID
		left      int32
	}{
		{"refused", false, true, speed, registry.None, 1}, {"another effect", true, true, haste, haste, 0}, {"one that is not possible", true, true, wither, haste, 1},
		{"for nothing", true, false, speed, speed, 1},
	} {
		j.tuning = func(primary, _ *registry.ID, pays *bool) bool { *primary, *pays = v.give, v.pays; return v.ok }
		p.put(0, p.of("emerald", 1))
		p.ChooseEffects(in.Beacon{Primary: speed, Secondary: registry.None})
		p.Sync()
		p.check(v.name)
		if b.Primary != v.got || p.at(0).Count != v.left {
			t.Errorf("%s: the effect is %d and %d emeralds are left", v.name, b.Primary, p.at(0).Count)
		}
	}
}

func TestAskedMerchant(t *testing.T) {
	p, j := newJudged(t)
	var paid []string
	trader := &Trader{ID: 7, Traded: func(o *item.Offer, gives bool) { paid = append(paid, fmt.Sprint(o.First.Count, gives)) }, Offers: []item.Offer{
		{First: p.of("emerald", 1), Result: p.of("bread", 1), MaxUses: 9},
		{First: p.of("emerald", 2), Result: p.of("map", 1), MaxUses: 9},
	}}
	p.open(p.Merchant(Station{}, trader))
	p.Inv.Set(0, p.of("emerald", 20))
	p.Sync()
	j.selecting = func(offer int) bool { return offer != 1 }
	p.ChooseOffer(in.Trade{Index: 1})
	p.Sync()
	p.check("a refused offer")
	p.expect("a refused offer", 0, item.Stack{})
	p.ChooseOffer(in.Trade{Index: 0})
	p.Sync()
	j.trading = func(d *Deal) bool {
		if d.Trader != trader || d.Index != 0 || d.Offer != &trader.Offers[0] || !d.Gives || !d.Uses {
			t.Errorf("asked about %+v", d)
		}
		return false
	}
	p.click(2, 0, in.Pickup)
	p.click(2, 0, in.QuickMove)
	if len(paid) > 0 || p.at(0).Count != 20 || !p.Window().Carried.Empty() || trader.Offers[0].Uses != 0 {
		t.Errorf("a refused trade: %q, %+v left", paid, p.at(0))
	}
	j.trading = func(d *Deal) bool { d.Uses, d.Gives = false, false; return true }
	p.click(2, 0, in.Pickup)
	if !slices.Equal(paid, []string{"1 false"}) || trader.Offers[0].Uses != 0 || p.at(0).Count != 19 {
		t.Errorf("a trade that does not count: %q, %d uses", paid, trader.Offers[0].Uses)
	}
	j.trading = func(d *Deal) bool { d.Offer = &item.Offer{First: p.of("emerald", 5)}; return true }
	p.click(2, 0, in.Pickup)
	if len(paid) != 2 || paid[1] != "5 true" || trader.Offers[0].Uses != 0 {
		t.Errorf("another offer counts: %q, %d uses", paid, trader.Offers[0].Uses)
	}
	j.trading = func(*Deal) bool { // which gives it another list, as every change of an offer by a plugin does
		trader.Offers = slices.Clone(trader.Offers)
		p.ResendOffers()
		return true
	}
	p.click(2, 0, in.Pickup)
	if len(paid) != 3 || trader.Offers[0].Uses != 1 {
		t.Errorf("a new list: %q, %d uses", paid, trader.Offers[0].Uses)
	}
	j.trading = func(*Deal) bool { p.Close(ByPlugin); return true }
	p.Click(in.Click{Container: p.Window().ID(), State: p.state, Slot: 2, Mode: in.Pickup})
	if len(paid) != 3 {
		t.Errorf("a trade in a window that was closed: %q", paid)
	}
	total := p.Window().Carried.Count
	for _, s := range p.Inv.All() {
		total += s.Count
	}
	if total != 20 {
		t.Errorf("%d items are left of 17 emeralds and 3 breads", total)
	}
}

func TestToldOfWhatIsTaken(t *testing.T) {
	p, j := newJudged(t)
	p.put(1, p.of("coal", 2))
	p.put(3, p.of("stick", 2))
	p.Sync()
	p.click(0, 0, in.QuickMove)
	j.hears(t, "crafted 4", "crafted 4")

	// As on Paper, for each recipe that has worked since the last time.
	f := NewFurnace(p.book, 0)
	f.Slots.Set(furnaceResult, p.of("iron_ingot", 7))
	f.owed = map[key.Key]int32{"minecraft:iron": 8, "minecraft:sponge": 1}
	p.open(p.Furnace(Station{}, f))
	var took, worth []int32
	j.emptying = func(x item.Stack, points *int32) {
		took, worth = append(took, x.Count), append(worth, *points)
		*points = 11
	}
	p.click(furnaceResult, 1, in.Pickup)
	p.SetCursor(item.Stack{})
	p.Sync()
	p.click(furnaceResult, 0, in.QuickMove)
	if !slices.Equal(took, []int32{4, 4}) || !slices.Equal(worth, []int32{4, 0}) || p.reward != 22 {
		t.Errorf("took %v for %v points, got %d", took, worth, p.reward)
	}
}

func TestToldOfScrolling(t *testing.T) {
	p, j := newJudged(t)
	for _, m := range []in.BundleItem{{Slot: 36, Item: 1}, {Slot: 36, Item: 0}, {Slot: 37, Item: 2}, {Slot: 37, Item: -1}, {Slot: 999, Item: 1}} {
		p.ChooseItem(m)
	}
	j.hears(t, "slot 36 from -1 to 1", "slot 36 from 1 to 0", "slot 37 from -1 to 2", "slot 37 from 2 to -1")
}

func TestToldMerchant(t *testing.T) {
	p, j := newJudged(t)
	trader := &Trader{Offers: []item.Offer{
		{First: p.of("emerald", 1), Result: p.of("bread", 3), MaxUses: 9},
		{First: p.of("stone", 2), Result: p.of("map", 1), MaxUses: 9, Uses: 9},
	}}
	j.quotes = true
	p.open(p.Merchant(Station{}, trader))
	p.Sync()
	if !slices.Contains(j.heard, "offer -1 gives 0") {
		t.Errorf("heard %q of an empty shop", j.heard)
	}
	for slot, item := range []string{"emerald", "stone"} {
		p.Inv.Set(slot, p.of(item, 5))
		p.Sync()
		j.heard = nil
		p.ChooseOffer(in.Trade{Index: int32(slot)})
		p.Sync()
		if want := []string{"offer 0 gives 3", "offer 1 gives 0"}[slot]; !slices.Contains(j.heard, want) {
			t.Errorf("heard %q, not %q", j.heard, want)
		}
	}
}

// TestNothingDoublesInTrades: a plugin gets in the way before a trade is paid. Each bread costs one emerald.
func TestNothingDoublesInTrades(t *testing.T) {
	for name, meddles := range map[string]func(p *tester, w *Window){
		"takes the payment":  func(p *tester, w *Window) { p.Inv.Set(20, w.Slots[0].Inv.Take(w.Slots[0].Index, 64)) },
		"takes one emerald":  func(p *tester, w *Window) { p.Inv.Set(20, w.Slots[0].Inv.Take(w.Slots[0].Index, 1)) },
		"leaves one emerald": func(p *tester, w *Window) { p.Inv.Set(20, w.Slots[0].Inv.Take(w.Slots[0].Index, 3)) },
		"puts it into the other": func(_ *tester, w *Window) {
			w.Slots[1].Inv.Set(w.Slots[1].Index, w.Slots[0].Inv.Take(w.Slots[0].Index, 64))
		},
		"trades as well": func(p *tester, w *Window) {
			p.Click(in.Click{Container: w.ID(), State: p.state, Slot: 2, Mode: in.Pickup})
		},
		"sells everything": func(p *tester, w *Window) {
			p.Click(in.Click{Container: w.ID(), State: p.state, Slot: 2, Mode: in.QuickMove})
		},
		"closes the window":     func(p *tester, _ *Window) { p.Close(ByPlugin) },
		"lets the player leave": func(p *tester, _ *Window) { p.Close(Disconnected) },
		"ends the offer":        func(_ *tester, w *Window) { w.trading.trader.Offers[0].Uses = 99 },
	} {
		for _, mode := range []in.ClickMode{in.Pickup, in.QuickMove} {
			p, j := newJudged(t)
			trades := int32(0)
			trader := &Trader{Traded: func(*item.Offer, bool) { trades++ }, Offers: []item.Offer{{First: p.of("emerald", 1), Result: p.of("bread", 1), MaxUses: 9}}}
			w := p.Merchant(Station{}, trader)
			p.open(w)
			p.put(0, p.of("emerald", 4))
			p.Sync()
			asked := false
			j.trading = func(*Deal) bool {
				if !asked {
					asked = true
					meddles(p, w)
				}
				return true
			}
			p.Click(in.Click{Container: w.ID(), State: p.state, Slot: 2, Mode: mode})
			if !asked {
				t.Fatal("nobody was asked")
			}
			p.Close(ByPlugin)
			var emeralds, breads int32
			for _, st := range append(p.Inv.All(), p.dropped...) {
				switch {
				case item.Same(st, p.of("emerald", 1)):
					emeralds += st.Count
				case item.Same(st, p.of("bread", 1)):
					breads += st.Count
				}
			}
			if emeralds+breads != 4 || breads != trades {
				t.Errorf("a plugin %s (mode %v): %d emeralds and %d breads after %d trades", name, mode, emeralds, breads, trades)
			}
		}
	}
}
