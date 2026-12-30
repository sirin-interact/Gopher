package bind

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Goods implements blocks.Items, blocks.Goods and blocks.Spoils with items, recipes and loot tables.
type Goods struct {
	Items    *item.Catalog
	Enchants *enchant.Table
	Book     *recipe.Book
	Loot     *loot.Tables
	Log      blocks.Logger
	// Treasure makes a map to a structure of an item in the loot of a container. It may be nil.
	Treasure func(blocks.Place, item.Stack, loot.Treasure) item.Stack
	// Found may change the loot of a container before that gets it. It may be nil.
	Found func(at blocks.Place, by *entity.Entity, table key.Key, luck float32, list []item.Stack) []item.Stack
	// Decided returns what the owner has decided about a level. It may be nil.
	Decided func(*tick.Level) *blocks.Settings

	table     *block.Table
	rand      *rand.Rand
	tools     map[registry.ID]blocks.Tool // of plain items
	tool      registry.ID                 // component
	unbreak   registry.ID
	potion    registry.ID // item
	flags     entity.Slot // sneaking and the like
	roll      loot.Context
	busy      bool // a roll is on its way
	complains map[key.Key]bool
	places    [2]registry.ID         // components can_place_on and can_break
	fits      map[any]loot.BlockTest // by the value of the component
}

var (
	_ blocks.Items  = (*Goods)(nil)
	_ blocks.Goods  = (*Goods)(nil)
	_ blocks.Spoils = (*Goods)(nil)
)

// NewGoods reads recipes, enchantments and loot tables of a version. Broken ones are left out and reported.
func NewGoods(table *block.Table, types *entity.Types, log blocks.Logger, seed uint64) (*Goods, error) {
	items, err := item.NewCatalog(table.Data)
	if err != nil {
		return nil, err
	}
	enchants, err := enchant.Load(items)
	if err != nil {
		return nil, err
	}
	book, err := recipe.Load(items, enchants)
	if err != nil {
		if book == nil {
			return nil, err
		}
		log.Errorf("Some recipes cannot be used: %v", err)
	}
	g := &Goods{
		Items: items, Enchants: enchants, Book: book, Loot: loot.New(book), Log: log, table: table, rand: rand.New(rand.NewPCG(seed, 2)),
		tools: map[registry.ID]blocks.Tool{}, complains: map[key.Key]bool{}, tool: table.Data.ID("minecraft:data_component_type", "minecraft:tool"),
		unbreak: table.Data.ID(enchant.Registry, "minecraft:unbreaking"), potion: items.Item("minecraft:potion"),
		flags: types.Slot("Entity", "DATA_SHARED_FLAGS_ID"), fits: map[any]loot.BlockTest{},
		places: [2]registry.ID{table.Data.ID("minecraft:data_component_type", "minecraft:can_place_on"), table.Data.ID("minecraft:data_component_type", "minecraft:can_break")},
	}
	g.Loot.Block = func(x *loot.Context, at geom.BlockPos) {
		if column := x.World.(sites.Site).Level.Blocks.Column(at.Chunk()); column != nil {
			g.about(x, column.Entity(at))
		}
	}
	return g, nil
}

// Prepare reads what the datapacks of d say, on any goroutine. take makes it count, once these datapacks do. Broken recipes are
// left out and reported.
func (g *Goods) Prepare(d *registry.Data) (fresh *Goods, take func(), err error) {
	items, err := item.NewCatalog(d)
	if err != nil {
		return nil, nil, err
	}
	enchants, err := enchant.Load(items)
	if err != nil {
		return nil, nil, err
	}
	book, err := recipe.Load(items, enchants)
	if err != nil {
		if book == nil {
			return nil, nil, err
		}
		g.Log.Errorf("Some recipes cannot be used: %v", err)
	}
	tables := loot.New(book)
	tables.Server, tables.Warn = g.Loot.Server, g.Loot.Warn
	return &Goods{Items: items, Enchants: enchants, Book: book, Loot: tables}, func() {
		clear(g.tools)
		clear(g.complains)
		clear(g.fits)
		g.Enchants.Renew(enchants)
		g.Book.Renew(book)
		g.Loot.Renew()
	}, nil
}

func (g *Goods) StackSize(s item.Stack) int32 { return g.Items.StackSize(s) }

func (g *Goods) Compost(s item.Stack) (registry.Compost, bool) {
	t := g.Items.Types.Compostable
	if like := g.Items.Like(s, t); like != registry.None {
		return g.Items.Data.Compost(like)
	}
	own, _ := g.Items.Get(s, t)
	about, _ := own.(*nbt.Compound)
	layers, _ := about.Int32("layers")
	return registry.Compost{Item: s.Item, Chance: 1, Layers: layers}, layers > 0
}

// Unlocks reports whether an item is the key of a lock in its saved form. What nobody understands stays shut.
func (g *Goods) Unlocks(lock any, key item.Stack) bool {
	fits, err := g.Loot.Key(lock)
	return err == nil && fits(key)
}

func (g *Goods) Dispense(s item.Stack) *registry.Dispense {
	like := g.Items.Like(s, g.Items.Types.DispenseBehavior)
	if all := g.Items.Data.Dispense; like != registry.None && int(like) < len(all) {
		return &all[like]
	}
	return nil
}

func (g *Goods) Transformer(s item.Stack) string {
	if like := g.Items.Like(s, g.Items.Types.BlockTransformer); like != registry.None {
		return g.Items.Data.Items[like].Transformer
	}
	return ""
}

func (g *Goods) FitsInBox(s item.Stack) bool { return g.Items.FitsInContainers(s) }

func (g *Goods) Tool(s item.Stack) blocks.Tool {
	if s.Empty() {
		return blocks.Tool{Speed: 1}
	}
	if s.Patch == nil {
		if t, ok := g.tools[s.Item]; ok {
			return t
		}
	}
	t := blocks.Tool{Speed: 1}
	if v, ok := g.Items.Get(s, g.tool); ok {
		var err error
		if t, err = g.readTool(v); err != nil {
			g.complain(g.Items.Name("minecraft:item", s.Item), err)
		}
	}
	if s.Patch == nil {
		g.tools[s.Item] = t
	}
	return t
}

const mostFits = 256 // values of can_place_on and can_break whose tests are kept

// Fits reports whether a component of an item lets an adventurer place it on a block, or break the block with it.
func (g *Goods) Fits(l *tick.Level, s item.Stack, breaks bool, at geom.BlockPos) bool {
	kind := g.places[0]
	if breaks {
		kind = g.places[1]
	}
	if s.Empty() || kind == registry.None {
		return false
	}
	v, ok := g.Items.Get(s, kind)
	switch v.(type) {
	case *nbt.Compound, *nbt.List:
	default:
		return false
	}
	test, known := g.fits[v]
	if ok && !known {
		var err error
		if test, err = g.Loot.Blocks(v); err != nil {
			g.complain(g.Items.Name("minecraft:item", s.Item), err)
			test = func(loot.World, geom.BlockPos) bool { return false }
		}
		if len(g.fits) >= mostFits {
			clear(g.fits)
		}
		g.fits[v] = test
	}
	return ok && test(sites.Site{Level: l, Data: g.table.Data}, at)
}

func (g *Goods) complain(about key.Key, err error) {
	if !g.complains[about] {
		g.complains[about] = true
		g.Log.Warnf("%s: %v", about, err)
	}
}

func (g *Goods) blocksOf(ids []registry.ID) block.Set {
	set := g.table.NewSet()
	for _, id := range ids {
		set.Add(id)
	}
	return set
}

func (g *Goods) readTool(v any) (blocks.Tool, error) {
	if raw, ok := v.(item.Opaque); ok {
		return g.sentTool(raw)
	}
	t := blocks.Tool{Speed: 1, Wear: 1}
	c, ok := v.(*nbt.Compound)
	if !ok {
		return t, fmt.Errorf("a tool cannot be a %T", v)
	}
	if n, ok := c.Float64("default_mining_speed"); ok {
		t.Speed = float32(n)
	}
	if n, ok := c.Int32("damage_per_block"); ok {
		t.Wear = n
	}
	if on, ok := c.Bool("can_destroy_blocks_in_creative"); ok {
		t.Gentle = !on
	}
	rules, _ := c.List("rules")
	if rules == nil {
		return t, nil
	}
	for _, x := range rules.Items {
		r, ok := x.(*nbt.Compound)
		if !ok {
			return t, fmt.Errorf("a rule of a tool cannot be a %T", x)
		}
		names, _ := r.Get("blocks")
		ids, err := g.Items.Set("minecraft:block", names)
		if err != nil {
			return t, err
		}
		rule := blocks.ToolRule{Blocks: g.blocksOf(ids)}
		if n, ok := r.Float64("speed"); ok {
			rule.Speed = float32(n)
		}
		if good, ok := r.Bool("correct_for_drops"); ok {
			rule.Drops = verdict(good)
		}
		t.Rules = append(t.Rules, rule)
	}
	return t, nil
}

func verdict(good bool) int8 {
	if good {
		return 1
	}
	return -1
}

// sentTool reads the form in which the version sends the tool of a plain item.
func (g *Goods) sentTool(b []byte) (blocks.Tool, error) {
	r := wire{b: b}
	var t blocks.Tool
	for n := r.count(); n > 0 && !r.failed; n-- {
		var rule blocks.ToolRule
		if kind := r.count(); kind == 0 {
			ids, ok := g.Items.Entries("minecraft:block", "#"+r.text())
			if !ok && !r.failed {
				return t, fmt.Errorf("a tool has a rule for an unknown tag")
			}
			rule.Blocks = g.blocksOf(ids)
		} else {
			rule.Blocks = g.table.NewSet()
			for ; kind > 1 && !r.failed; kind-- {
				if id := r.count(); id < len(g.table.Data.Blocks) {
					rule.Blocks.Add(registry.ID(id))
				}
			}
		}
		if r.flag() {
			rule.Speed = r.float()
		}
		if r.flag() {
			rule.Drops = verdict(r.flag())
		}
		t.Rules = append(t.Rules, rule)
	}
	t.Speed, t.Wear, t.Gentle = r.float(), int32(r.count()), !r.flag()
	if r.failed || len(r.b) > 0 {
		return blocks.Tool{Speed: 1}, fmt.Errorf("a tool of %d bytes cannot be read", len(b))
	}
	return t, nil
}

type wire struct {
	b      []byte
	failed bool
}

func (r *wire) take(n int) []byte {
	if n < 0 || n > len(r.b) {
		r.failed, r.b = true, nil
		return make([]byte, 8)
	}
	part := r.b[:n]
	r.b = r.b[n:]
	return part
}

func (r *wire) count() int {
	v, n := binary.Uvarint(r.b)
	if n <= 0 || v > math.MaxInt32 {
		r.failed, r.b = true, nil
		return 0
	}
	r.b = r.b[n:]
	return int(v)
}

func (r *wire) flag() bool     { return r.take(1)[0] != 0 }
func (r *wire) float() float32 { return math.Float32frombits(binary.BigEndian.Uint32(r.take(4))) }
func (r *wire) text() string   { return string(r.take(r.count())) }

const mostRolls = 1000 // tools made up by creative players can lose any number of points at once

func (g *Goods) Wear(s item.Stack, points int32) int32 {
	if !g.Items.Damageable(s) {
		return 0
	}
	if level := g.Enchants.Active(s, g.unbreak); level > 0 && points > mostRolls {
		points /= level + 1
	} else if level > 0 {
		for range points {
			if g.rand.Int32N(level+1) > 0 {
				points--
			}
		}
	}
	return max(points, 0)
}

func (g *Goods) Worn(s item.Stack, points int32) item.Stack {
	if points <= 0 {
		return s
	}
	if left := g.Items.Damage(s) + min(points, math.MaxInt32/2); left < g.Items.MaxDamage(s) {
		return g.Items.WithDamage(s, left)
	}
	return item.Stack{}
}

const water = "minecraft:water"

func (g *Goods) Bottled() item.Stack {
	return g.Items.With(item.Stack{Item: g.potion, Count: 1}, g.Items.Types.PotionContents, nbt.NewCompound().Put("potion", water))
}

func (g *Goods) IsWater(s item.Stack) bool {
	return !s.Empty() && s.Item == g.potion && g.Book.Potion(s) == water
}

func (g *Goods) Washed(s item.Stack) (item.Stack, bool) {
	t := &g.Items.Types
	dyed := key.Key("minecraft:cauldron_can_remove_dye")
	if _, known := g.Items.Data.TagsOf("minecraft:item")[dyed]; !known {
		dyed = "minecraft:dyeable"
	}
	if g.Items.Tagged("minecraft:item", dyed, s.Item) && g.Items.Has(s, t.DyedColor) {
		one := s.WithCount(1)
		return g.Items.Without(one, t.DyedColor), true
	}
	if v, ok := g.Items.Get(s, t.BannerPatterns); ok {
		if list, ok := v.(*nbt.List); ok && list.Len() > 0 {
			rest := &nbt.List{}
			for _, x := range list.Items[:list.Len()-1] {
				rest.Append(x)
			}
			return g.Items.With(s.WithCount(1), t.BannerPatterns, rest), true
		}
	}
	return s, false
}

// Imprint moves the components that block entities know into their place and keeps the others as components.
func (g *Goods) Imprint(s item.Stack, bare bool) *nbt.Compound {
	if s.Patch == nil {
		return nil
	}
	data, rest := nbt.NewCompound(), nbt.NewCompound()
	kind := registry.None
	if b := g.Items.Data.Items[s.Item].Block; b > 0 {
		kind = g.table.Data.Blocks[b].Entity
	}
	for _, v := range s.Patch.Set {
		switch name := g.Items.Name("minecraft:data_component_type", v.Type); name {
		case "minecraft:block_entity_data":
			if own, ok := v.Data.(*nbt.Compound); ok && !bare {
				for field, x := range own.All() {
					if field != "id" {
						data.Put(field, x)
					}
				}
			}
		case "minecraft:custom_name":
			if field := g.nameField(kind); field != "" {
				data.Put(field, v.Data)
			} else {
				rest.Put(string(name), v.Data)
			}
		case "minecraft:note_block_sound":
			if g.nameField(kind) == headName {
				data.Put("note_block_sound", v.Data)
			} else {
				rest.Put(string(name), v.Data)
			}
		case "minecraft:container":
			data.Put("Items", itemsOf(v.Data))
		case "minecraft:container_loot":
			if own, ok := v.Data.(*nbt.Compound); ok {
				table, _ := own.String("loot_table")
				seed, _ := own.Int64("seed")
				data.Put("LootTable", table).Put("LootTableSeed", seed)
			}
		case "minecraft:banner_patterns":
			data.Put("patterns", v.Data)
		case "minecraft:profile":
			data.Put("profile", v.Data)
		case "minecraft:lock":
			data.Put("lock", v.Data)
		case "minecraft:pot_decorations":
			data.Put("sherds", v.Data)
		case "minecraft:bees":
			data.Put("bees", v.Data)
		case "minecraft:block_state", "minecraft:enchantments", "minecraft:lore", "minecraft:repair_cost":
		default:
			rest.Put(string(name), v.Data)
		}
	}
	if rest.Len() > 0 {
		data.Put("components", rest)
	}
	if data.Len() == 0 {
		return nil
	}
	return data
}

// headName is where heads have their name, other block entities have it in blockName or among their components.
const (
	headName  = "custom_name"
	blockName = "CustomName"
)

func (g *Goods) nameField(kind registry.ID) string {
	switch g.Items.Name("minecraft:block_entity_type", kind) {
	case "minecraft:skull":
		return headName
	case "minecraft:banner", "minecraft:barrel", "minecraft:beacon", "minecraft:blast_furnace", "minecraft:brewing_stand", "minecraft:chest", "minecraft:command_block",
		"minecraft:crafter", "minecraft:dispenser", "minecraft:dropper", "minecraft:enchanting_table", "minecraft:furnace", "minecraft:hopper", "minecraft:shulker_box",
		"minecraft:smoker", "minecraft:trapped_chest":
		return blockName
	}
	return ""
}

func (g *Goods) Properties(s item.Stack) *nbt.Compound {
	if s.Patch == nil {
		return nil
	}
	for _, v := range s.Patch.Set {
		if g.Items.Name("minecraft:data_component_type", v.Type) == "minecraft:block_state" {
			c, _ := v.Data.(*nbt.Compound)
			return c
		}
	}
	return nil
}

// itemsOf turns the content of a container item into that of a container block.
func itemsOf(v any) *nbt.List {
	list, items := &nbt.List{}, &nbt.List{}
	if l, ok := v.(*nbt.List); ok {
		list = l
	}
	for _, x := range list.Items {
		c, _ := x.(*nbt.Compound)
		inner, ok := c.Compound("item")
		slot, _ := c.Int32("slot")
		if ok {
			items.Append(inner.Clone().Put("Slot", int8(slot)))
		}
	}
	return items
}

// contentOf is the way back.
func (g *Goods) contentOf(v blocks.Inventory) *nbt.List {
	list := &nbt.List{}
	for i := range v.Len() {
		if s := v.Get(i); !s.Empty() {
			list.Append(nbt.NewCompound().Put("slot", int32(i)).Put("item", g.Items.EncodeNested(s)))
		}
	}
	return list
}

// --- containers -----------------------------------------------------------------------------------------------------

func (g *Goods) Inventory(slots int) blocks.Inventory { return inventory.New(g.Items, slots) }

var ovens = map[string]recipe.Station{"FurnaceBlock": recipe.Furnace, "BlastFurnaceBlock": recipe.BlastFurnace, "SmokerBlock": recipe.Smoker}

func (g *Goods) Machine(class string) blocks.Machine {
	if at, ok := ovens[class]; ok {
		o := &oven{Furnace: container.NewFurnace(g.Book, at), rand: g.rand}
		o.Spill = func(s item.Stack) { o.spilled = s }
		o.reach = reachOf(o.Furnace.Reach)
		return o
	}
	switch class {
	case "BrewingStandBlock":
		b := &stand{Brewing: container.NewBrewing(g.Book)}
		b.reach = reachOf(b.Brewing.Reach)
		return b
	case "CrafterBlock":
		return newCrafter(g.Book)
	case "JukeboxBlock":
		return newJukebox(g.Items)
	case "LecternBlock":
		return newLectern(g.Items)
	}
	return nil
}

func reachOf(slots func(geom.Face) []inventory.Slot) (reach [6][]blocks.Port) {
	for side := geom.Down; side <= geom.East; side++ {
		for _, s := range slots(side) {
			port := blocks.Port{Inventory: s.Inv, Index: s.Index, Takes: s.Accept}
			if locked := s.Locked; locked != nil {
				port.Gives = func(item.Stack) bool { return !locked() }
			}
			reach[side] = append(reach[side], port)
		}
	}
	return reach
}

var _, _ blocks.Asking = (*oven)(nil), (*stand)(nil)

type oven struct {
	*container.Furnace
	rand    *rand.Rand
	spilled item.Stack
	reach   [6][]blocks.Port
}

func (o *oven) Inventory() blocks.Inventory        { return o.Slots }
func (o *oven) Reach(side geom.Face) []blocks.Port { return o.reach[side] }
func (o *oven) Experience() int32                  { return o.Furnace.Experience(o.rand) }
func (o *oven) Listen(w blocks.Worker)             { o.Furnace.Listener = w }
func (o *oven) Tick() (w blocks.Work) {
	w.Changed = o.Furnace.Tick()
	w.Spill, o.spilled = o.spilled, item.Stack{}
	return w
}

func (o *oven) Working() int {
	if o.Burning() {
		return 1
	}
	return 0
}

type stand struct {
	*container.Brewing
	reach [6][]blocks.Port
}

func (b *stand) Inventory() blocks.Inventory        { return b.Slots }
func (b *stand) Reach(side geom.Face) []blocks.Port { return b.reach[side] }
func (*stand) Experience() int32                    { return 0 }

func (b *stand) Listen(w blocks.Worker) { b.Brewing.Listener = w }

func (b *stand) Tick() blocks.Work {
	done := b.Brewing.Tick()
	w := blocks.Work{Changed: done.Active, Spill: done.Spill}
	if done.Done {
		w.Event = "SOUND_BREWING_STAND_BREW"
	}
	return w
}

func (b *stand) Working() (bits int) {
	for i, has := range b.Bottles() {
		if has {
			bits |= 1 << i
		}
	}
	return bits
}

// --- loot -----------------------------------------------------------------------------------------------------------

func (g *Goods) Drops(l *tick.Level, dst []item.Stack, b *blocks.Broken) []item.Stack {
	return g.Roll(l, dst, g.table.Data.BlockOf(b.State).Loot, b)
}

func (g *Goods) Roll(l *tick.Level, dst []item.Stack, table key.Key, b *blocks.Broken) []item.Stack {
	if table == "" {
		return dst
	}
	// Rolls seldom happen inside of others, so one context is enough most of the time.
	x := &g.roll
	if g.busy {
		x = &loot.Context{}
	} else {
		g.busy = true
		defer func() { g.busy = false }()
	}
	state := b.State
	x.Rand, x.Tool, x.State, x.Explosion, x.At, x.World = g.rand, b.Tool, &state, b.Blast, b.Pos, sites.Site{Level: l, Data: g.table.Data}
	x.This, x.ByPlayer = nil, false
	if b.By != nil {
		x.This = self{b.By, g.flags}
		if g.Loot.Server != nil {
			x.This = g.Loot.Server.About(b.By)
		}
	}
	g.about(x, b.Entity)
	set := g.decided(l)
	if x.Hoarding = set.Hoarding; set.Forgetful && !byPlayer(b.By) {
		x.BlockEntity = func(t registry.ID) (any, bool) {
			if t == g.Items.Types.ContainerLoot {
				return nil, false
			}
			return g.kept(b.Entity, t)
		}
	}
	list, err := g.Loot.Roll(dst, table, x)
	if err != nil {
		g.complain(table, err)
		return dst
	}
	return list
}

// about lets a roll ask what a block entity holds, which may be nil.
func (g *Goods) about(x *loot.Context, e *world.BlockEntity) {
	x.BlockData = func() *nbt.Compound { return blocks.SavedEntity(e) }
	x.BlockEntity = func(t registry.ID) (any, bool) { return g.kept(e, t) }
	x.Dynamic = func(name key.Key) []item.Stack { return g.sherds(name, e) }
}

// Sample returns what a table gives at a place on the occasion x. A seed of 0 is a random one.
func (g *Goods) Sample(l *tick.Level, at geom.BlockPos, table key.Key, seed int64, x loot.Context) ([]item.Stack, error) {
	x.At, x.World, x.Rand = at, sites.Site{Level: l, Data: g.table.Data}, g.rand
	if seed != 0 {
		x.Rand, x.Seeded = enchant.NewSeeded(seed), true
	}
	return g.Loot.Roll(nil, table, &x)
}

// sherds returns the sides of a pot, in the order in which they fall to the ground.
func (g *Goods) sherds(name key.Key, e *world.BlockEntity) (list []item.Stack) {
	if name != "minecraft:sherds" || e == nil {
		return nil
	}
	switch sides := g.sides(e).(type) {
	case *nbt.List:
		for _, side := range sides.Items {
			if s := (item.Stack{Item: g.Items.Item(key.Key(side.(string))), Count: 1}); s.Item > 0 {
				list = append(list, s)
			}
		}
	case *nbt.Compound:
		for _, side := range [...]string{"left", "back", "front", "right"} {
			if one, ok := sides.Compound(side); ok {
				if s, err := g.Items.Decode(one); err == nil && !s.Empty() {
					list = append(list, s.WithCount(1))
				}
			}
		}
	}
	return list
}

// sides returns what a pot is made of, in the form of the version. All sides are bricks when nobody has said anything else.
func (g *Goods) sides(e *world.BlockEntity) any {
	saved, _ := e.Extra.Get("sherds")
	bricks := g.Items.PotSides([4]string{plainSide, plainSide, plainSide, plainSide})
	if _, named := bricks.(*nbt.Compound); named {
		if c, ok := saved.(*nbt.Compound); ok {
			return g.Items.Exact(g.Items.Types.PotDecorations, c)
		}
	}
	list, ok := saved.(*nbt.List)
	if !ok {
		return bricks
	}
	names := [4]string{plainSide, plainSide, plainSide, plainSide}
	for i, v := range list.Items[:min(list.Len(), len(names))] {
		if name, ok := v.(string); ok && name != "" {
			names[i] = item.Canonical(name)
		}
	}
	return g.Items.PotSides(names)
}

const plainSide = "minecraft:brick"

// self is what loot tables may ask about whoever broke a block.
type self struct {
	*entity.Entity
	flags entity.Slot
}

func (s self) Type() registry.ID    { return s.Entity.Type }
func (self) Vehicle() loot.Entity   { return nil }
func (self) Component(key.Key) any  { return nil }
func (self) Detail(_, _ string) any { return nil }

var gearSlots = map[string]uint8{
	"mainhand": entities.MainHand, "offhand": entities.OffHand, "feet": entities.Feet, "legs": entities.Legs, "chest": entities.Chest, "head": entities.Head,
}

func (s self) Equipment(slot string) item.Stack {
	at, ok := gearSlots[slot]
	if l := entities.LivingOf(s.Entity); ok && l != nil {
		return l.Gear[at]
	}
	return item.Stack{}
}

func (s self) Flag(name string) bool {
	switch name {
	case "is_sneaking":
		return s.Entity.Flag(s.flags, sneakingFlag)
	case "is_on_ground":
		return s.Body.OnGround
	case "is_on_fire":
		l := entities.LivingOf(s.Entity)
		return l != nil && l.Fire > 0
	}
	return false
}

// kept returns a component that a block entity gives to the item it becomes.
func (g *Goods) kept(e *world.BlockEntity, t registry.ID) (any, bool) {
	if e == nil {
		return nil, false
	}
	types := &g.Items.Types
	from := func(name string) (any, bool) {
		v, ok := e.Extra.Get(name)
		if ok {
			v = g.Items.Exact(t, v)
		}
		return v, ok
	}
	among := func() (any, bool) {
		rest, _ := e.Extra.Compound("components")
		return rest.Get(string(g.Items.Name("minecraft:data_component_type", t)))
	}
	switch t {
	case types.Container:
		if d, ok := e.Data.(*blocks.Storage); ok && d.Inventory != nil {
			list := g.contentOf(d.Inventory)
			return list, list.Len() > 0
		}
		return nil, false
	case types.CustomName:
		field := g.nameField(e.Type)
		if field == "" {
			if v, ok := among(); ok {
				return v, ok
			}
		} else if v, ok := from(field); ok {
			return v, ok
		}
		return from(blockName) // where older worlds of Gopher have it
	case types.BannerPatterns:
		return from("patterns")
	case types.PotDecorations:
		return g.sides(e), e.Extra.Has("sherds")
	case types.Bees:
		return from("bees")
	case types.Lock:
		if v, ok := from("lock"); ok {
			return v, ok
		}
	case types.ContainerLoot:
		saved := blocks.SavedEntity(e)
		if table, ok := saved.String("LootTable"); ok {
			loot := nbt.NewCompound().Put("loot_table", table)
			if seed, _ := saved.Int64("LootTableSeed"); seed != 0 {
				loot.Put("seed", seed)
			}
			return loot, true
		}
	}
	switch g.Items.Name("minecraft:data_component_type", t) {
	case "minecraft:profile":
		return from("profile")
	case "minecraft:note_block_sound":
		if g.nameField(e.Type) == headName {
			return from("note_block_sound")
		}
	}
	return among()
}

func (g *Goods) Experience(tool item.Stack, points int32) int32 {
	if g.Enchants.Affects(tool, "minecraft:block_experience") {
		return 0
	}
	return points
}

func (g *Goods) Roast(s item.Stack) (item.Stack, int32, key.Key, bool) {
	r := g.Book.Cook(recipe.Campfire, s)
	if r == nil {
		return item.Stack{}, 0, "", false
	}
	return r.Result, r.Ticks, r.Name, true
}

func byPlayer(e *entity.Entity) bool {
	if e == nil {
		return false
	}
	_, ok := e.Logic.(*entities.Player)
	return ok
}

func (g *Goods) decided(l *tick.Level) blocks.Settings {
	if g.Decided == nil {
		return blocks.Settings{}
	}
	return *g.Decided(l)
}

// Fill scatters the loot over the free slots. by opens the container, or is nil when nobody does.
func (g *Goods) Fill(at blocks.Place, table key.Key, seed int64, by *entity.Entity, into blocks.Inventory) {
	x := &loot.Context{At: at.Pos, World: sites.Site{Level: at.Level, Data: g.table.Data}, Rand: g.rand, Hoarding: g.decided(at.Level).Hoarding}
	if by != nil && g.Loot.Server != nil {
		x.This, x.Luck = g.Loot.Server.About(by), g.Loot.Server.Luck(by)
	}
	if g.Treasure != nil {
		x.Treasure = func(s item.Stack, want loot.Treasure) item.Stack { return g.Treasure(at, s, want) }
	}
	if seed != 0 {
		x.Rand, x.Seeded = enchant.NewSeeded(seed), true
	}
	list, err := g.Loot.Roll(nil, table, x)
	if err != nil {
		g.complain(table, err)
		return
	}
	if g.Found != nil {
		list = g.Found(at, by, table, x.Luck, list)
	}
	var free []int
	for i := range into.Len() {
		if into.Get(i).Empty() {
			free = append(free, i)
		}
	}
	for _, s := range list {
		if s.Empty() {
			continue
		}
		if len(free) == 0 {
			return
		}
		at := x.Rand.IntN(len(free))
		into.Set(free[at], s)
		free = append(free[:at], free[at+1:]...)
	}
}
