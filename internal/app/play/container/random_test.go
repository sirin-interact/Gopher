package container

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// room is a place with every station and two players who do random things there.
type room struct {
	t       testing.TB
	r       *rand.Rand
	book    *recipe.Book
	players [2]*tester
	chest   [2]*inventory.Inventory
	furnace [3]*Furnace
	brewing *Brewing
	crafter *Crafter
	lectern *Lectern
	jukebox *Jukebox
	atlas   atlas
	beacon  Beacon
	trader  Trader
	kinds   []item.Stack
	stock   map[key.Key][][]item.Stack // contents that make something, by menu
	nested  bool                       // a listener or a drop does something in the middle of an action
	modes   bool                       // players are now and then creative or spectators
	busy    bool
	used    bool // a station may have used something up
	taken   []item.Stack
}

func newRoom(t testing.TB, r *rand.Rand, b *recipe.Book, kinds []item.Stack) *room {
	g := &room{t: t, r: r, book: b, kinds: kinds, brewing: NewBrewing(b), beacon: Beacon{Levels: 4, Primary: registry.None, Secondary: registry.None}}
	for i := range g.furnace {
		g.furnace[i] = NewFurnace(b, recipe.Station(i))
	}
	g.crafter, g.lectern, g.jukebox = NewCrafter(b), NewLectern(b.Items), NewJukebox(b.Items)
	g.atlas = atlas{{}, {scale: 4}, {locked: true}}
	g.newChest()
	for _, v := range g.working() {
		v.Watch(g.changed)
	}
	for i := range g.players {
		j := &judge{}
		p := newTester(t, b, j)
		g.players[i], p.levels, p.rand = p, 1000, r
		p.onDrop = func() { g.interrupt(p) }
		p.onChange = p.onDrop
		j.clicking = func(*Window, inventory.Click, inventory.Action) bool { g.interrupt(p); return r.IntN(16) > 0 }
		j.dragging = func(*Window, *inventory.Spread) bool { g.interrupt(p); return r.IntN(16) > 0 }
		j.opening = func(*Window) bool { g.interrupt(p); return r.IntN(16) > 0 }
		j.closed = func(*Window, Reason) { g.interrupt(p) }
		j.prepare = func(*Window, *item.Stack, *int32) { g.interrupt(p) }
	}
	return g
}

// working returns the slots of the blocks that work by themselves.
func (g *room) working() []*inventory.Inventory {
	return []*inventory.Inventory{g.furnace[0].Slots, g.furnace[1].Slots, g.furnace[2].Slots, g.brewing.Slots, g.crafter.Slots, g.lectern.Slots, g.jukebox.Slots}
}

func (g *room) newChest() {
	for i := range g.chest {
		g.chest[i] = inventory.New(g.book.Items, 9)
		g.chest[i].Watch(g.changed)
	}
}

// changed is what a comparator beside one of the blocks tells a plugin.
func (g *room) changed(int) { g.interrupt(g.players[g.r.IntN(len(g.players))]) }

// quietly does something that no plugin hears of.
func (g *room) quietly(f func()) {
	g.busy = true
	f()
	g.busy = false
}

// interrupt does what a plugin might do while an event about p is being handled.
func (g *room) interrupt(p *tester) {
	if !g.nested || g.busy || g.r.IntN(5) > 0 {
		return
	}
	g.busy = true
	switch g.r.IntN(8) {
	case 0:
		p.Close(ByPlugin)
	case 1:
		g.open(p)
	case 2:
		g.breakChest()
	case 3:
		p.SwapHands()
	case 4:
		place, w := g.r.IntN(p.Inv.Len()), p.Window()
		have := p.Inv.Get(place)
		p.Inv.Set(place, w.Carried)
		p.SetCursor(have)
	case 5:
		w := p.Window()
		a, b := &w.Slots[g.r.IntN(len(w.Slots))], &w.Slots[g.r.IntN(len(w.Slots))]
		if a.Output == nil && b.Output == nil && !a.Inv.Retired() && !b.Inv.Retired() {
			x, y := a.Get(), b.Get()
			a.Inv.Set(a.Index, y)
			b.Inv.Set(b.Index, x)
		}
	case 6:
		if w := p.Window(); w != p.own {
			p.Open(w, text.Plain("again"))
		}
	case 7: // the player may not drop this
		if last := len(p.dropped) - 1; last >= 0 {
			x := p.dropped[last]
			if p.dropped = p.dropped[:last]; p.Inv.Get(p.held).Empty() {
				p.Inv.Set(p.held, x)
			} else {
				p.dropped = append(p.dropped, p.Inv.Give(x, p.held))
			}
		}
	}
	g.busy = false
}

func (g *room) breakChest() {
	for _, v := range g.chest {
		g.taken = append(g.taken, v.Retire()...)
	}
	g.newChest()
}

func (g *room) open(p *tester) {
	st := Station{Used: func() { g.used = true; g.interrupt(p) }, Closed: func() { g.interrupt(p) }}
	var w *Window
	switch g.r.IntN(17) {
	case 0:
		w, _ = p.Chest(st, g.chest[0], g.chest[1])
	case 1:
		w = p.CraftingTable(st)
	case 2, 3, 4:
		w = p.Furnace(st, g.furnace[g.r.IntN(len(g.furnace))])
	case 5:
		w = p.BrewingStand(st, g.brewing)
	case 6:
		w = p.Anvil(st)
	case 7:
		w = p.EnchantingTable(st, func() int32 { return int32(g.r.IntN(16)) })
	case 8:
		w = p.Grindstone(st)
	case 9:
		w = p.SmithingTable(st)
	case 10:
		w = p.Stonecutter(st)
	case 11:
		w = p.Loom(st)
	case 12:
		w = p.Beacon(st, &g.beacon)
	case 13:
		w = p.Merchant(st, &g.trader)
	case 14:
		w = p.CartographyTable(st, &g.atlas)
	case 15:
		w = p.Crafter(st, g.crafter)
	case 16:
		w = p.Lectern(st, g.lectern, func() bool { return true })
	}
	p.Open(w, text.Plain("x"))
}

func (g *room) some(s item.Stack) item.Stack {
	return s.WithCount(1 + int32(g.r.IntN(int(g.book.Items.StackSize(s)))))
}

func (g *room) stack() item.Stack { return g.some(g.kinds[g.r.IntN(len(g.kinds))]) }

// supply puts something useful into the open window.
func (g *room) supply(p *tester) {
	w := p.Window()
	choices := g.stock[w.Kind]
	if len(choices) == 0 {
		return
	}
	for i, s := range choices[g.r.IntN(len(choices))] {
		x := &w.Slots[i]
		if x.Output != nil {
			continue
		}
		if s = g.some(s); x.Max > 0 {
			s = s.WithCount(min(s.Count, x.Max))
		}
		x.Inv.Set(x.Index, s)
	}
}

// refill replaces what the players have.
func (g *room) refill() {
	for _, p := range g.players {
		p.dropped = nil
		for i := range p.Inv.Len() {
			if p.Inv.Set(i, item.Stack{}); g.r.IntN(3) > 0 {
				p.Inv.Set(i, g.stack())
			}
		}
		p.Sync()
	}
	g.taken = nil
	for i := range g.trader.Offers {
		g.trader.Offers[i].Uses = 0
	}
}

func (g *room) click(p *tester) {
	w := p.Window()
	at := g.r.IntN(len(w.Slots)+2) - 1
	if at == len(w.Slots) {
		at = inventory.Outside
	}
	mode := in.ClickMode(g.r.IntN(8))
	switch output := slices.IndexFunc(w.Slots, func(s inventory.Slot) bool { return s.Output != nil }); g.r.IntN(4) {
	case 0:
		at = g.r.IntN(max(w.main.First, 1))
	case 1:
		if output >= 0 {
			at = output
			mode = []in.ClickMode{in.Pickup, in.QuickMove}[g.r.IntN(2)]
		}
	}
	m := in.Click{Container: w.ID(), State: p.state, Slot: int16(at), Mode: mode, Button: int8(g.r.IntN(3))}
	switch m.Mode {
	case in.Swap:
		m.Button = int8(g.r.IntN(42) - 1)
	case in.QuickCraft:
		m.Button = int8(g.r.IntN(12))
	}
	switch g.r.IntN(16) {
	case 0:
		m.State--
	case 1:
		m.Container++
	}
	// A client that guesses wrong shows its guess until it is corrected.
	if m.Container == w.ID() {
		m.Changed = map[int16]in.Claim{}
		for range g.r.IntN(4) {
			slot, guess := g.r.IntN(len(w.Slots)), g.stack()
			m.Changed[int16(slot)] = p.claim(guess)
			p.show(slot, guess)
		}
		if g.r.IntN(4) == 0 {
			p.cursor = g.stack()
		}
	}
	m.Carried = p.claim(p.cursor)
	p.Click(m)
}

// drag moves the cursor over some slots with a button held.
func (g *room) drag(p *tester) {
	kind := g.r.IntN(3) << 2
	send := func(slot, step int) {
		p.Click(in.Click{Container: p.Window().ID(), State: p.state, Slot: int16(slot), Button: int8(kind | step), Mode: in.QuickCraft, Carried: p.claim(p.cursor)})
	}
	send(inventory.Outside, 0)
	for range 1 + g.r.IntN(6) {
		send(g.r.IntN(len(p.Window().Slots)), 1)
	}
	send(inventory.Outside, 2)
}

// machines lets hoppers, redstone and readers work at the blocks of the room.
func (g *room) machines(p *tester, n int) string {
	hop := func(from, to []inventory.Slot) { g.quietly(func() { inventory.MoveOne(from, to, nil) }) }
	mine, chest := inventory.Slots(nil, p.Inv), inventory.Slots(nil, g.chest[0])
	switch n {
	case 100, 101:
		p.toggle(int32(g.r.IntN(crafterSlots)), g.r.IntN(2) == 0)
		return "toggle"
	case 102, 103:
		for range 1 + g.r.IntN(12) {
			hop(chest, g.crafter.Reach(geom.Up))
		}
		return "hopper into the crafter"
	case 104:
		hop(g.crafter.Reach(geom.Down), chest)
		return "hopper out of the crafter"
	case 105, 106:
		made := craft(g.crafter)
		g.taken = append(g.taken, made...)
		return "craft"
	case 107:
		if at := g.r.IntN(inventory.MainSize); !g.lectern.HasBook() && p.Inv.Get(at).Item == p.of("written_book", 1).Item {
			g.lectern.Slots.Set(0, p.Inv.Take(at, 1))
		}
		return "read"
	case 108:
		if hop(mine, g.jukebox.Reach(geom.Up)); g.r.IntN(2) == 0 {
			hop(g.jukebox.Reach(geom.Down), chest)
		}
		return "music"
	}
	p.Button(in.ContainerButton{Container: p.Window().ID(), Button: int32(g.r.IntN(306)) - 5})
	for range g.r.IntN(5) {
		g.lectern.Tick()
		if g.jukebox.Playlist = nil; g.r.IntN(2) == 0 {
			g.jukebox.Playlist = chest[0].Inv
		}
		g.jukebox.Tick()
		g.crafter.Tick()
	}
	return "turn"
}

// behind does things to a player whose client has closed its window without the server knowing.
func (g *room) behind(p *tester) {
	for range g.r.IntN(4) {
		a, b := g.r.IntN(p.Inv.Len()), g.r.IntN(p.Inv.Len())
		x, y := p.Inv.Get(a), p.Inv.Get(b)
		p.Inv.Set(a, y)
		p.Inv.Set(b, x)
		switch p.Sync(); g.r.IntN(8) {
		case 0:
			p.Resend()
		case 1:
			p.Close(ByPlugin)
		case 2:
			g.open(p)
		}
	}
}

func (g *room) step() string {
	p := g.players[g.r.IntN(len(g.players))]
	button := int32(g.r.IntN(6)) - 1
	if g.modes {
		p.creative, p.spectator = g.r.IntN(3) == 0, g.r.IntN(20) == 0
		if p.creative && p.Window() == p.own && g.r.IntN(10) == 0 {
			slot, x := 1+g.r.IntN(ownOff), g.stack()
			p.show(slot, x)
			p.Screen.Creative(in.CreativeSlot{Slot: int16(slot), Item: x})
		}
	}
	switch n := g.r.IntN(110); {
	case n >= 100:
		return g.machines(p, n)
	case n < 60:
		g.click(p)
		return "click"
	case n < 70:
		g.drag(p)
		return "drag"
	case n < 75:
		g.open(p)
		return "open"
	case n < 76:
		if p.Window().ID() != 0 {
			p.leaveDuring(func() { g.behind(p) })
		}
		return "leave"
	case n < 84:
		p.Button(in.ContainerButton{Container: p.Window().ID(), Button: button})
		return "button"
	case n < 86:
		p.Rename(in.Rename{Name: []string{"", "Rock", "Blade"}[g.r.IntN(3)]})
		return "rename"
	case n < 88:
		p.ChooseOffer(in.Trade{Index: button})
		return "offer"
	case n < 90:
		effects := len(g.book.Items.Data.Reg["minecraft:mob_effect"].Keys)
		p.ChooseEffects(in.Beacon{Primary: registry.ID(g.r.IntN(effects+1) - 1), Secondary: registry.ID(g.r.IntN(effects+1) - 1)})
		return "effects"
	case n < 92 && !p.spectator:
		p.held = g.r.IntN(inventory.HotbarSize)
		all := g.r.IntN(2) == 0
		if have := &p.inv[p.held]; all {
			*have = item.Stack{}
		} else {
			have.Split(1)
		}
		p.DropHeld(all)
		return "drop"
	case n < 93:
		p.SwapHands()
		return "swap hands"
	case n < 94:
		g.quietly(g.breakChest)
		return "break"
	}
	g.used = true
	for range 1 + g.r.IntN(30) {
		for _, f := range g.furnace {
			f.Tick()
		}
		if spill := g.brewing.Tick().Spill; !spill.Empty() {
			g.taken = append(g.taken, spill)
		}
	}
	return "tick"
}

// each calls f for every stack that exists.
func (g *room) each(f func(item.Stack)) {
	seen := map[*inventory.Inventory]bool{}
	add := func(v *inventory.Inventory) {
		if !seen[v] {
			seen[v] = true
			for i := range v.Len() {
				f(v.Get(i))
			}
		}
	}
	for _, v := range append(g.working(), g.chest[:]...) {
		add(v)
	}
	for _, p := range g.players {
		windows := []*Window{p.own}
		if p.Window() != p.own {
			windows = append(windows, p.Window())
		}
		for _, w := range windows {
			f(w.Carried)
			for _, v := range w.sources {
				add(v)
			}
		}
		for _, s := range p.dropped {
			f(s)
		}
	}
	for _, s := range g.taken {
		f(s)
	}
}

func (g *room) worth() (total int) {
	c := g.book.Items
	var add func(s item.Stack, times int)
	add = func(s item.Stack, times int) {
		if s.Empty() {
			return
		}
		each, known := worth[strings.TrimPrefix(string(c.Name("minecraft:item", s.Item)), "minecraft:")]
		if !known {
			g.t.Fatalf("no worth for %+v", s)
		}
		times *= int(s.Count)
		total += each * times
		content, _ := c.Nested(s, c.Types.BundleContents)
		for _, inner := range content {
			add(inner, times)
		}
	}
	g.each(func(s item.Stack) { add(s, 1) })
	return total
}

// next goes on, mostly to another tick.
func (g *room) next(what string) {
	g.t.Helper()
	if g.r.IntN(4) > 0 {
		g.settle(what)
	}
}

// settle ends the tick for both players and compares what they see with the truth.
func (g *room) settle(what string) {
	g.t.Helper()
	for i, p := range g.players {
		p.Sync()
		p.check(fmt.Sprintf("%s, player %d", what, i))
		p.sent = p.sent[:0]
	}
	g.each(func(s item.Stack) {
		if s.Count < 0 || s.Empty() && s != (item.Stack{}) {
			g.t.Fatalf("%s left %+v", what, s)
		}
	})
}

func testKinds(p *tester) []item.Stack {
	c := p.c
	var kinds []item.Stack
	for name := range worth {
		kinds = append(kinds, p.of(name, 1))
	}
	// The order of a map must not decide what a seed does.
	sortStacks(kinds)
	return append(kinds,
		p.of("raw_iron", 1), p.of("coal", 1), p.of("oak_planks", 1), p.of("emerald", 1), p.of("lapis_lazuli", 1), p.of("blaze_powder", 1),
		c.WithDamage(p.of("iron_sword", 1), 200), c.WithDamage(p.of("netherite_sword", 1), 3), p.enchanted("iron_sword", "sharpness", 2),
		p.enchanted("enchanted_book", "smite", 1), p.enchanted("iron_helmet", "binding_curse", 1), p.with(p.of("stone", 1), c.Types.CustomName, "Rock"),
		p.potion("potion", "water"), p.potion("potion", "awkward"), p.with(p.of("coal", 1), c.Types.Lore, item.Opaque{1}),
		c.WithNested(p.of("bundle", 1), c.Types.BundleContents, []item.Stack{p.of("coal", 7), p.of("oak_planks", 1)}),
		p.with(p.of("milk_bucket", 1), c.Types.MaxStackSize, int32(16)), p.chart(0), p.chart(1), p.book3(), p.of("music_disc_13", 1),
	)
}

func sortStacks(s []item.Stack) {
	for i := range s {
		for k := i; k > 0 && s[k].Item < s[k-1].Item; k-- {
			s[k], s[k-1] = s[k-1], s[k]
		}
	}
}

// supplies lists what makes something in the slots of each menu.
func supplies(p *tester) map[key.Key][][]item.Stack {
	list := func(names ...string) (out []item.Stack) {
		for _, name := range names {
			s := item.Stack{}
			if name != "" {
				s = p.of(name, 1)
			}
			out = append(out, s)
		}
		return out
	}
	hot := [][]item.Stack{list("raw_iron", "coal", ""), list("wet_sponge", "lava_bucket", "")}
	sharp, worn := p.enchanted("iron_sword", "sharpness", 1), p.c.WithDamage(p.of("iron_sword", 1), 200)
	return map[key.Key][][]item.Stack{
		"":                   {list("", "oak_planks", "", "oak_planks"), list("", "", "coal", "", "stick"), list("", "milk_bucket", "oak_planks")},
		"minecraft:crafting": {list("", "", "oak_planks", "", "", "oak_planks"), list("", "", "", "", "", "", "coal", "", "", "stick"), list("", "", "", "oak_planks", "", "milk_bucket")},
		"minecraft:furnace":  hot, "minecraft:blast_furnace": hot[:1], "minecraft:smoker": hot[:1],
		"minecraft:brewing_stand": {
			{p.potion("potion", "water"), {}, p.potion("potion", "water"), p.of("nether_wart", 1), p.of("blaze_powder", 1)},
			{p.potion("splash_potion", "awkward"), {}, {}, p.of("dragon_breath", 1), p.of("blaze_powder", 1)},
		},
		"minecraft:anvil":             {{sharp, sharp}, {worn, p.of("iron_ingot", 1)}, {sharp, p.enchanted("enchanted_book", "mending", 1)}},
		"minecraft:enchantment":       {list("iron_sword", "lapis_lazuli"), list("book", "lapis_lazuli")},
		"minecraft:grindstone":        {{sharp, {}}, {worn, worn}, {{}, p.enchanted("enchanted_book", "smite", 2)}},
		"minecraft:smithing":          {list("netherite_upgrade_smithing_template", "iron_sword", "netherite_ingot"), {p.of("netherite_upgrade_smithing_template", 1), sharp, p.of("netherite_ingot", 1)}},
		"minecraft:stonecutter":       {list("stone")},
		"minecraft:loom":              {list("white_banner", "red_dye", ""), list("white_banner", "red_dye", "creeper_banner_pattern")},
		"minecraft:beacon":            {list("emerald")},
		"minecraft:crafter_3x3":       {list("", "", "coal", "", "", "stick"), list("milk_bucket", "oak_planks"), list("", "oak_planks", "", "", "oak_planks")},
		"minecraft:lectern":           {{p.book3()}},
		"minecraft:cartography_table": {{p.chart(0), p.of("paper", 1)}, {p.chart(0), p.of("glass_pane", 1)}, {p.chart(1), p.of("map", 1)}, {p.chart(2), p.of("paper", 1)}},
		"minecraft:merchant":          {list("emerald", "book"), list("emerald", ""), list("", "bread")},
	}
}

func testRoom(t testing.TB, r *rand.Rand) *room {
	p := newTest(t)
	g := newRoom(t, r, p.book, testKinds(p))
	g.stock = supplies(p)
	g.trader = Trader{Villager: true, Traded: func(*item.Offer, bool) {}, Offers: []item.Offer{
		{First: p.of("emerald", 2), Result: p.of("bread", 1), MaxUses: 50},
		{First: p.of("emerald", 1), Second: p.of("book", 1), Result: p.of("map", 1), MaxUses: 50},
		{First: p.of("bread", 1), Result: p.of("emerald", 2), MaxUses: 2},
	}}
	return g
}

func playedOut(g *room, more func() bool) {
	g.refill()
	g.settle("refill")
	for n := 0; more(); n++ {
		if n%200 == 199 {
			g.refill()
			g.settle("refill")
		}
		if g.r.IntN(8) == 0 {
			g.supply(g.players[g.r.IntN(len(g.players))])
			g.settle("supply")
		}
		before := g.worth()
		g.used = false
		what := fmt.Sprintf("step %d, %s", n, g.step())
		if after := g.worth(); after > before || after < before && !g.used {
			g.t.Fatalf("%s: everything was worth %d and is worth %d now", what, before, after)
		}
		g.next(what)
	}
}

func TestRandomPlayKeepsItems(t *testing.T) {
	seeds, steps := uint64(40), 1500
	if testing.Short() {
		seeds = 5
	}
	for seed := range seeds {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			g := testRoom(t, rand.New(rand.NewPCG(seed, 3)))
			g.nested = seed%2 == 1
			left := steps
			playedOut(g, func() bool { left--; return left >= 0 })
		})
	}
}

// bytesSource takes its randomness from fuzz data as long as there is some.
type bytesSource struct {
	data []byte
	rest rand.Source
}

func (s *bytesSource) Uint64() uint64 {
	if len(s.data) == 0 {
		return s.rest.Uint64()
	}
	b := s.data[0]
	s.data = s.data[1:]
	return uint64(b)*0x0101010101010101 ^ uint64(b)<<13
}

func FuzzPlay(f *testing.F) {
	f.Add([]byte("some bytes to choose stations, slots and buttons from"), false)
	f.Fuzz(func(t *testing.T, data []byte, nested bool) {
		g := testRoom(t, rand.New(rand.NewPCG(uint64(len(data)), 4)))
		g.nested = nested
		src := &bytesSource{data, rand.NewPCG(1, 5)}
		g.r = rand.New(src)
		n := 0
		playedOut(g, func() bool { n++; return len(src.data) > 0 && n < 2000 })
	})
}

// With real data nobody knows what everything is worth, but what players see must still be right.
func TestPackRandomPlay(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) {
		c, r := p.c, rand.New(rand.NewPCG(9, 9))
		var kinds []item.Stack
		levels := func(id registry.ID) []enchant.Level { return []enchant.Level{{ID: id, Level: 1}} }
		for i := 1; i < len(d.Items); i++ {
			s := item.Stack{Item: registry.ID(i), Count: 1}
			kinds = append(kinds, s)
			if c.Damageable(s) {
				kinds = append(kinds, c.WithDamage(s, c.MaxDamage(s)-1))
			}
			for id := range d.Reg[enchant.Registry].Keys {
				if r.IntN(100) == 0 {
					kinds = append(kinds, p.book.Enchantments.Enchant(s, levels(registry.ID(id))))
				}
			}
		}
		// Most items do nothing in most stations, so those that do get more chances.
		for _, name := range []string{
			"coal", "raw_iron", "lapis_lazuli", "blaze_powder", "nether_wart", "gunpowder", "white_banner", "red_dye", "emerald", "stone", "oak_planks",
			"iron_ingot", "diamond", "iron_sword", "book", "paper", "leather_helmet", "netherite_ingot", "netherite_upgrade_smithing_template", "bundle",
		} {
			for range len(kinds) / 100 {
				kinds = append(kinds, p.of(name, 1))
			}
		}
		for i := range d.Reg["minecraft:potion"].Keys {
			data := nbt.NewCompound().Put("potion", string(d.Reg["minecraft:potion"].Keys[i]))
			kinds = append(kinds, p.with(p.of("potion", 1), c.Types.PotionContents, data))
		}
		g := newRoom(p.t, r, p.book, kinds)
		g.nested, g.modes, g.stock = true, true, supplies(p)
		g.trader.Offers = []item.Offer{{First: p.of("emerald", 1), Result: p.of("bread", 6), MaxUses: 16, XP: 1, PriceFactor: 0.05}}
		for n := range 4000 {
			if n%200 == 0 {
				g.refill()
			}
			if n%8 == 0 {
				g.supply(g.players[n/8%2])
			}
			g.next(fmt.Sprintf("step %d, %s", n, g.step()))
		}
	})
}

// oddValue is data that no version saves for a component.
func oddValue(r *rand.Rand, depth int) any {
	n := r.IntN(14)
	if depth > 3 {
		n = r.IntN(10)
	}
	switch n {
	case 0:
		return int8(r.IntN(256) - 128)
	case 1:
		return int32(r.Uint32())
	case 2:
		return int64(r.Uint64())
	case 3:
		return float32(r.NormFloat64() * 1e30)
	case 4:
		return []string{"", "minecraft:stone", "#minecraft:swords", "#none", "red", "head", "minecraft:water", "water", "x:y"}[r.IntN(9)]
	case 5:
		return []int32{1, 2, int32(r.Uint32())}
	case 6:
		return []byte{1, 2}
	case 7:
		return []int64{1, 2}
	case 8:
		return int32(r.IntN(5) - 2)
	case 9:
		return float64(1e300)
	case 10, 11:
		l := &nbt.List{}
		first := oddValue(r, depth+1)
		k, _ := nbt.KindOf(first)
		for range r.IntN(4) {
			v := oddValue(r, depth+1)
			if vk, _ := nbt.KindOf(v); vk == k {
				l.Append(v)
			}
		}
		return l
	}
	c := nbt.NewCompound()
	names := []string{"id", "count", "components", "slot", "item", "levels", "value", "items", "potion", "text", "extra", "", "pattern", "color",
		"shape", "colors", "generation", "pages", "raw", "minecraft:sharpness", "minecraft:mending", "nothing", "flight_duration", "explosions", "minecraft:damage"}
	for range r.IntN(5) {
		c.Put(names[r.IntN(len(names))], oddValue(r, depth+1))
	}
	return c
}

// Saved worlds and commands can give components any data. It must neither stop a station nor fool a client.
func TestOddComponents(t *testing.T) {
	for seed := range uint64(10) {
		r := rand.New(rand.NewPCG(seed, 77))
		g := testRoom(t, r)
		g.modes = true
		c := g.book.Items
		types := c.Data.Reg["minecraft:data_component_type"].Keys
		spoil := func(s item.Stack) item.Stack {
			if s.Empty() || r.IntN(3) == 0 {
				return s
			}
			saved := nbt.NewCompound()
			for range 1 + r.IntN(2) {
				saved.Put(string(types[r.IntN(len(types))]), oddValue(r, 0))
			}
			odd, err := c.WithSaved(s, saved)
			if err != nil {
				t.Fatal(err)
			}
			if r.IntN(10) == 0 {
				odd = c.With(odd, registry.ID(r.IntN(len(types))), item.Opaque{1, 2, 3})
			}
			return odd
		}
		for i, s := range g.kinds {
			g.kinds[i] = spoil(s)
		}
		for n := range 3000 {
			if n%100 == 0 {
				g.refill()
			}
			p := g.players[n%2]
			w := p.Window()
			if choices := g.stock[w.Kind]; n%3 == 0 && len(choices) > 0 {
				for i, s := range choices[r.IntN(len(choices))] {
					if x := &w.Slots[i]; x.Output == nil {
						x.Inv.Set(x.Index, spoil(s))
					}
				}
				p.Button(in.ContainerButton{Container: w.ID(), Button: int32(r.IntN(3))})
			}
			g.next(fmt.Sprintf("seed %d, step %d, %s", seed, n, g.step()))
		}
	}
}
