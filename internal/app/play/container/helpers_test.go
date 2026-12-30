package container

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// worth gives every item a value that no recipe or trade of the test data changes, apart from what stations use up.
var worth = map[string]int{
	"stick": 1, "oak_planks": 2, "coal": 7, "torch": 2, "bucket": 5, "water_bucket": 5, "milk_bucket": 6, "lava_bucket": 9, "cake": 3,
	"raw_iron": 4, "iron_ingot": 4, "wet_sponge": 3, "sponge": 3, "iron_sword": 10, "iron_helmet": 8, "netherite_upgrade_smithing_template": 2, "netherite_ingot": 8,
	"netherite_sword": 20, "stone": 2, "stone_slab": 1, "polished_stone": 2, "emerald": 3, "bread": 6, "map": 7, "book": 4,
	"enchanted_book": 4, "lapis_lazuli": 1, "white_banner": 3, "red_dye": 1, "creeper_banner_pattern": 2, "glass_bottle": 1, "potion": 1,
	"splash_potion": 1, "lingering_potion": 1, "nether_wart": 2, "gunpowder": 2, "dragon_breath": 2, "blaze_powder": 3, "bundle": 5,
	"shulker_box": 6, "shield": 7, "filled_map": 7, "paper": 1, "glass_pane": 1, "written_book": 4, "music_disc_13": 5,
}

var menus = []string{
	"generic_9x1", "generic_9x2", "generic_9x3", "generic_9x4", "generic_9x5", "generic_9x6", "generic_3x3", "crafter_3x3", "anvil", "beacon",
	"blast_furnace", "brewing_stand", "crafting", "enchantment", "furnace", "grindstone", "hopper", "lectern", "loom", "merchant", "shulker_box",
	"smithing", "smoker", "cartography_table", "stonecutter",
}

func compound(pairs ...any) *nbt.Compound {
	c := nbt.NewCompound()
	for i := 0; i < len(pairs); i += 2 {
		c.Put(pairs[i].(string), pairs[i+1])
	}
	return c
}

func testData() *registry.Data {
	enchantable := compound("value", int32(10))
	sword := map[string]any{"enchantable": enchantable, "repairable": compound("items", "minecraft:iron_ingot")}
	d := itemtest.Data(
		itemtest.Spec{Name: "stick"}, itemtest.Spec{Name: "oak_planks"}, itemtest.Spec{Name: "coal"}, itemtest.Spec{Name: "torch"},
		itemtest.Spec{Name: "bucket", Stack: 16}, itemtest.Spec{Name: "water_bucket", Stack: 1, Remainder: "bucket"},
		itemtest.Spec{Name: "milk_bucket", Stack: 1, Remainder: "bucket"}, itemtest.Spec{Name: "lava_bucket", Stack: 1, Remainder: "bucket"},
		itemtest.Spec{Name: "cake", Stack: 1}, itemtest.Spec{Name: "raw_iron"}, itemtest.Spec{Name: "iron_ingot"},
		itemtest.Spec{Name: "wet_sponge"}, itemtest.Spec{Name: "sponge"}, itemtest.Spec{Name: "iron_sword", Durability: 250, Components: sword},
		itemtest.Spec{Name: "iron_helmet", Durability: 100, Components: map[string]any{"equippable": compound("slot", "head")}},
		itemtest.Spec{Name: "shield", Durability: 300, Components: map[string]any{"equippable": compound("slot", "offhand")}},
		itemtest.Spec{Name: "netherite_upgrade_smithing_template"}, itemtest.Spec{Name: "netherite_ingot"}, itemtest.Spec{Name: "netherite_sword", Durability: 2000, Components: sword},
		itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "stone_slab"}, itemtest.Spec{Name: "polished_stone"},
		itemtest.Spec{Name: "emerald"}, itemtest.Spec{Name: "bread"}, itemtest.Spec{Name: "map"},
		itemtest.Spec{Name: "book", Components: map[string]any{"enchantable": enchantable}},
		itemtest.Spec{Name: "enchanted_book", Stack: 1, Components: map[string]any{"stored_enchantments": nbt.NewCompound()}},
		itemtest.Spec{Name: "lapis_lazuli"}, itemtest.Spec{Name: "white_banner", Stack: 16},
		itemtest.Spec{Name: "red_dye", Components: map[string]any{"dye": "red"}},
		itemtest.Spec{Name: "creeper_banner_pattern", Stack: 1, Components: map[string]any{"provides_banner_patterns": "minecraft:creeper"}},
		itemtest.Spec{Name: "glass_bottle"}, itemtest.Spec{Name: "potion", Stack: 1}, itemtest.Spec{Name: "splash_potion", Stack: 1},
		itemtest.Spec{Name: "lingering_potion", Stack: 1}, itemtest.Spec{Name: "nether_wart"}, itemtest.Spec{Name: "gunpowder"},
		itemtest.Spec{Name: "dragon_breath", Remainder: "glass_bottle"}, itemtest.Spec{Name: "blaze_powder"},
		itemtest.Spec{Name: "bundle", Stack: 1, Components: map[string]any{"bundle_contents": &nbt.List{}}}, itemtest.Spec{Name: "shulker_box", Stack: 1},
		itemtest.Spec{Name: "filled_map"}, itemtest.Spec{Name: "paper"}, itemtest.Spec{Name: "glass_pane"}, itemtest.Spec{Name: "written_book", Stack: 16},
		itemtest.Spec{Name: "music_disc_13", Stack: 1, Components: map[string]any{"jukebox_playable": "minecraft:13"}},
	)
	enchantment := func(levels int32, items, exclusive string, effects *nbt.Compound) *nbt.Compound {
		return compound("max_level", levels, "weight", int32(5), "anvil_cost", int32(2), "supported_items", items, "exclusive_set", exclusive,
			"min_cost", compound("base", int32(1), "per_level_above_first", int32(8)), "max_cost", compound("base", int32(40), "per_level_above_first", int32(8)),
			"effects", effects)
	}
	itemtest.Tag(d, "item", "swords", "iron_sword", "netherite_sword")
	itemtest.Tag(d, "item", "armor", "iron_helmet")
	itemtest.Tag(d, "item", "banners", "white_banner")
	itemtest.Tag(d, "item", "beacon_payment_items", "emerald", "iron_ingot")
	itemtest.Registry(d, "enchantment", []string{"binding_curse", "mending", "sharpness", "smite"},
		enchantment(1, "#armor", "#none", compound("minecraft:prevent_armor_change", nbt.NewCompound())), enchantment(1, "#swords", "#none", nbt.NewCompound()),
		enchantment(5, "#swords", "#damage", nbt.NewCompound()), enchantment(5, "#swords", "#damage", nbt.NewCompound()))
	itemtest.Tag(d, "enchantment", "damage", "sharpness", "smite")
	itemtest.Tag(d, "enchantment", "none")
	itemtest.Tag(d, "enchantment", "curse", "binding_curse")
	itemtest.Tag(d, "enchantment", "in_enchanting_table", "mending", "sharpness", "smite")
	itemtest.Registry(d, "menu", menus)
	itemtest.Registry(d, "jukebox_song", []string{"13", "cat"}, compound("length_in_seconds", float32(1.51), "comparator_output", int32(1)),
		compound("length_in_seconds", float32(2), "comparator_output", int32(2)))
	itemtest.Registry(d, "potion", []string{"water", "awkward"})
	itemtest.Registry(d, "mob_effect", []string{"speed", "haste", "resistance", "jump_boost", "strength", "regeneration", "wither"})
	itemtest.Registry(d, "banner_pattern", []string{"base", "creeper", "cross", "stripe_top"})
	itemtest.Tag(d, "banner_pattern", "no_item_required", "cross", "stripe_top")

	id := func(name string) registry.ID { return d.ID("minecraft:item", key.MC(name)) }
	d.Fuels = []registry.Fuel{
		{Item: id("coal"), Ticks: 40, FastTicks: 20, Speed: 1, FastSpeed: 2}, {Item: id("lava_bucket"), Ticks: 200, FastTicks: 100, Speed: 1, FastSpeed: 2},
	}
	d.BrewingFuels = []registry.BrewingFuel{{Item: id("blaze_powder"), Uses: 2, Speed: 20}}
	d.Brewing = []registry.Brewing{
		{Container: id("potion"), Potion: 0, Reagent: id("nether_wart"), Result: id("potion"), ResultPotion: 1},
		{Container: id("potion"), Potion: registry.None, Reagent: id("gunpowder"), Result: id("splash_potion"), ResultPotion: registry.None},
		{Container: id("splash_potion"), Potion: registry.None, Reagent: id("dragon_breath"), Result: id("lingering_potion"), ResultPotion: registry.None},
	}
	itemtest.Files(d, map[string]string{
		"data/minecraft/recipe/stick.json":  `{"type":"crafting_shaped","key":{"#":"oak_planks"},"pattern":["#","#"],"result":{"id":"stick","count":4}}`,
		"data/minecraft/recipe/torch.json":  `{"type":"crafting_shaped","key":{"#":"coal","|":"stick"},"pattern":["#","|"],"result":{"id":"torch","count":4}}`,
		"data/minecraft/recipe/cake.json":   `{"type":"crafting_shapeless","ingredients":["milk_bucket","oak_planks"],"result":{"id":"cake"}}`,
		"data/minecraft/recipe/iron.json":   `{"type":"smelting","ingredient":"raw_iron","result":{"id":"iron_ingot"},"experience":0.5,"cookingtime":10}`,
		"data/minecraft/recipe/fast.json":   `{"type":"blasting","ingredient":"raw_iron","result":{"id":"iron_ingot"},"experience":0.5,"cookingtime":10}`,
		"data/minecraft/recipe/sponge.json": `{"type":"smelting","ingredient":"wet_sponge","result":{"id":"sponge"},"cookingtime":10}`,
		"data/minecraft/recipe/slab.json":   `{"type":"stonecutting","ingredient":"stone","result":{"id":"stone_slab","count":2}}`,
		"data/minecraft/recipe/polish.json": `{"type":"stonecutting","ingredient":"stone","result":{"id":"polished_stone"}}`,
		"data/minecraft/recipe/sword.json": `{"type":"smithing_transform","template":"netherite_upgrade_smithing_template","base":"iron_sword","addition":"netherite_ingot",
			"result":{"id":"netherite_sword"}}`,
	})
	return d
}

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
}

// eachVersion runs f with a player on every version.
func eachVersion(t *testing.T, f func(p *tester, d *registry.Data)) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) { f(newTester(t, newBook(t, d), nil), d) })
}

func newBook(t testing.TB, d *registry.Data) *recipe.Book {
	t.Helper()
	c, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	table, err := enchant.Load(c)
	if err != nil {
		t.Fatal(err)
	}
	b, err := recipe.Load(c, table)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// tester is a player with a client that shows what the server sent, after it guessed what its own clicks do.
type tester struct {
	*Screen
	t       testing.TB
	c       *item.Catalog
	rand    *rand.Rand
	dropped []item.Stack
	onDrop  func()

	onChange func() // of levels or experience

	held                int
	creative, spectator bool
	levels, reward      int32
	seed                int32

	inv     [inventory.PlayerSize]item.Stack
	grid    map[int]item.Stack // slots of the window every player has
	station map[int]item.Stack
	cursor  item.Stack
	state   int32
	away    bool // the client has closed the window, and the server has not heard of it yet
	props   map[int16]int16
	menu    registry.ID
	sent    []out.Message
}

func (p *tester) Drop(s item.Stack) {
	p.dropped = append(p.dropped, s)
	if p.onDrop != nil {
		p.onDrop()
	}
}
func (p *tester) happened() {
	if p.onChange != nil {
		p.onChange()
	}
}
func (p *tester) Held() int              { return p.held }
func (p *tester) Creative() bool         { return p.creative }
func (p *tester) Spectator() bool        { return p.spectator }
func (p *tester) Levels() int32          { return p.levels }
func (p *tester) AddLevels(n int32)      { p.levels += n; p.happened() }
func (p *tester) Reward(n int32)         { p.reward += n; p.happened() }
func (p *tester) Rand() enchant.Rand     { return p.rand }
func (p *tester) EnchantSeed() int32     { return p.seed }
func (p *tester) SetEnchantSeed(n int32) { p.seed = n }

func (p *tester) Send(m out.Message) {
	p.sent = append(p.sent, m)
	if p.ignores(m) {
		return
	}
	switch m := m.(type) {
	case *out.OpenScreen:
		p.away = false
		p.station, p.props, p.menu, p.cursor = map[int]item.Stack{}, map[int16]int16{}, m.Menu, item.Stack{}
	case *out.MountScreen, *out.CloseScreen:
		p.closeClient()
	case *out.Contents:
		p.expectWindow(m.Container)
		for i, s := range m.Items {
			p.show(i, s)
		}
		p.cursor, p.state = m.Carried, m.State
	case *out.Slot:
		if m.Container == 0 && m.Slot == ownOff {
			p.inv[inventory.Offhand] = m.Item
			return
		}
		p.expectWindow(m.Container)
		p.show(int(m.Slot), m.Item)
		p.state = m.State
	case *out.CursorItem:
		p.cursor = m.Item
	case *out.ContainerProperty:
		p.expectWindow(m.Container)
		p.props[m.Prop] = m.Value
	}
}

// ignores tells which messages about a window do nothing at a client that has closed it.
func (p *tester) ignores(m out.Message) bool {
	if !p.away {
		return false
	}
	switch m := m.(type) {
	case *out.Contents:
		return m.Container != 0
	case *out.Slot:
		return m.Container != 0
	case *out.ContainerProperty:
		return m.Container != 0
	}
	return false
}

func (p *tester) expectWindow(id int32) {
	if p.Screen != nil && p.Window().ID() != id {
		p.t.Helper()
		p.t.Errorf("a message for window %d arrived while %d is open", id, p.Window().ID())
	}
}

func (p *tester) closeClient() {
	p.station, p.props, p.menu, p.cursor = map[int]item.Stack{}, map[int16]int16{}, registry.None, item.Stack{}
}

// place returns what the client knows about the slots that are not in the inventory.
func (p *tester) place() map[int]item.Stack {
	if p.Window() == p.Screen.own {
		return p.grid
	}
	return p.station
}

// placeOf returns which slot of the player's inventory a window slot shows, or -1.
func (p *tester) placeOf(slot int) int { return slices.Index(p.Window().places[:], slot) }

func (p *tester) show(slot int, s item.Stack) {
	if place := p.placeOf(slot); place >= 0 {
		p.inv[place] = s
	} else {
		p.place()[slot] = s
	}
}

func (p *tester) shown(slot int) item.Stack {
	if place := p.placeOf(slot); place >= 0 {
		return p.inv[place]
	}
	return p.place()[slot]
}

// check compares what the client shows with the truth.
func (p *tester) check(what string) {
	p.t.Helper()
	w := p.Window()
	for i := range w.Slots {
		if have, shown := w.Slots[i].Get(), p.shown(i); !item.Equal(have, shown) {
			p.t.Fatalf("%s: slot %d of %q has %+v, the client shows %+v", what, i, w.Kind, have, shown)
		}
	}
	if !item.Equal(w.Carried, p.cursor) {
		p.t.Fatalf("%s: the cursor has %+v, the client shows %+v", what, w.Carried, p.cursor)
	}
	if w.props != nil {
		var now properties
		w.props(&now)
		for i, v := range now.values[:now.n] {
			if p.props[int16(i)] != v {
				p.t.Fatalf("%s: property %d of %q is %d, the client shows %d", what, i, w.Kind, v, p.props[int16(i)])
			}
		}
	}
}

func (p *tester) claim(s item.Stack) in.Claim {
	if s.Empty() {
		return in.Claim{}
	}
	c := in.Claim{Item: s.Item, Count: s.Count, Added: map[registry.ID]int32{}}
	if s.Patch != nil {
		for _, v := range s.Patch.Set {
			c.Added[v.Type], _ = p.c.Hash(v.Type, v.Data)
		}
		c.Removed = s.Patch.Removed
	}
	return c
}

// click sends a click by a client that expects nothing to happen.
func (p *tester) click(slot, button int, mode in.ClickMode) {
	p.t.Helper()
	p.Click(in.Click{Container: p.Window().ID(), State: p.state, Slot: int16(slot), Button: int8(button), Mode: mode, Carried: p.claim(p.cursor)})
	p.Sync()
	p.check("click")
}

func (p *tester) of(name string, n int32) item.Stack {
	id := p.c.Item(key.MC(name))
	if id == registry.None {
		p.t.Fatalf("no item %q", name)
	}
	return item.Stack{Item: id, Count: n}
}

func (p *tester) with(s item.Stack, component registry.ID, data any) item.Stack {
	return p.c.With(s, component, data)
}

// put fills a slot of the open window behind the player's back.
func (p *tester) put(slot int, s item.Stack) {
	x := &p.Window().Slots[slot]
	x.Inv.Set(x.Index, s)
}

func (p *tester) at(slot int) item.Stack { return p.Window().Slots[slot].Get() }

func (p *tester) expect(what string, slot int, want item.Stack) {
	p.t.Helper()
	if got := p.at(slot); !item.Equal(got, want) {
		p.t.Errorf("%s: slot %d has %+v, want %+v", what, slot, got, want)
	}
}

func (p *tester) open(w *Window) {
	p.t.Helper()
	if !p.Open(w, text.Plain("x")) {
		p.t.Fatal("the window was refused")
	}
	p.Sync()
	p.check("open")
}

// Sync also checks that a screen is not idle when it has something to say.
func (p *tester) Sync() {
	p.t.Helper()
	idle, sent := p.Idle(), len(p.sent)
	if p.Screen.Sync(); idle && len(p.sent) != sent {
		p.t.Error("an idle screen has sent something")
	}
}

func newTester(t testing.TB, b *recipe.Book, l Listener) *tester {
	p := &tester{t: t, c: b.Items, rand: rand.New(rand.NewPCG(1, 1)), menu: registry.None, grid: map[int]item.Stack{}, props: map[int16]int16{}}
	p.Screen = NewScreen(b, p, inventory.New(b.Items, inventory.PlayerSize), l)
	p.Resend()
	p.Sync()
	p.check("start")
	return p
}

func newTest(t testing.TB) *tester {
	return newTester(t, newBook(t, testData()), nil)
}

// leave closes the window on the client.
func (p *tester) leave() {
	p.t.Helper()
	p.leaveDuring(func() {})
}

// leaveDuring closes the window on the client, and the server hears of it after f.
func (p *tester) leaveDuring(f func()) {
	p.t.Helper()
	id := p.Window().ID()
	if id != 0 {
		p.closeClient()
		p.away = true
	}
	f()
	p.away = false
	p.Closed(in.CloseContainer{Container: id})
	p.Sync()
	p.check("leave")
}
