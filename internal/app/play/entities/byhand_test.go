package entities

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// busybody does something in the middle of the question with the number at. Listener is nil, so that the test stops at a question
// that is missing below.
type busybody struct {
	Listener
	at, asked int
	name      string // of that question
	does      func()
}

func (x *busybody) hear(name string) bool {
	if x.asked++; x.asked-1 == x.at {
		x.name = name
		x.does()
	}
	return true
}

func (x *busybody) Touching(*Player, *entity.Entity, Touch) bool        { return x.hear("Touching") }
func (x *busybody) Shearing(*entity.Entity, *Shears) bool               { return x.hear("Shearing") }
func (x *busybody) Dyeing(*entity.Entity, *Player, *uint8) bool         { return x.hear("Dyeing") }
func (x *busybody) Courting(*entity.Entity, *Player, *int32) bool       { return x.hear("Courting") }
func (x *busybody) Naming(*Player, *Naming) bool                        { return x.hear("Naming") }
func (x *busybody) Kindling(*entity.Entity) bool                        { return x.hear("Kindling") }
func (x *busybody) Sitting(*entity.Entity, bool) bool                   { return x.hear("Sitting") }
func (x *busybody) Doubling(_, _ *entity.Entity) bool                   { return x.hear("Doubling") }
func (x *busybody) Hurting(*entity.Entity, *Hit) bool                   { return x.hear("Hurting") }
func (x *busybody) Dying(*entity.Entity, *Death) bool                   { return x.hear("Dying") }
func (x *busybody) Healing(*entity.Entity, *float32, Heal) bool         { return x.hear("Healing") }
func (x *busybody) Dropping(*Player, *entity.Entity) bool               { return x.hear("Dropping") }
func (x *busybody) Shedding(_, _ *entity.Entity) bool                   { return x.hear("Shedding") }
func (x *busybody) Appearing(*entity.Entity, item.Stack) bool           { return x.hear("Appearing") }
func (x *busybody) Picking(_, _ *entity.Entity, _ int32) bool           { return x.hear("Picking") }
func (x *busybody) Merging(_, _ *entity.Entity) bool                    { return x.hear("Merging") }
func (x *busybody) Boarding(_, _ *entity.Entity) bool                   { return x.hear("Boarding") }
func (x *busybody) Leaving(_, _ *entity.Entity) bool                    { return x.hear("Leaving") }
func (x *busybody) Tying(_, _ *entity.Entity, _ *Player, _ bool) bool   { return x.hear("Tying") }
func (x *busybody) Unhanging(_, _ *entity.Entity, _ Unhanging) bool     { return x.hear("Unhanging") }
func (x *busybody) Entered(*entity.Entity, *tick.Level)                 { x.hear("Entered") }
func (x *busybody) Crossed(_, _ *entity.Entity)                         { x.hear("Crossed") }
func (x *busybody) Going(*entity.Entity, *tick.Level, Exit)             { x.hear("Going") }
func (x *busybody) Posed(*entity.Entity, uint8)                         { x.hear("Posed") }
func (x *busybody) Mourning(*entity.Entity, *text.Text) bool            { return x.hear("Mourning") }
func (x *busybody) Burning(*entity.Entity, *int32, Spark) bool          { return x.hear("Burning") }
func (x *busybody) Targeting(*entity.Entity, **entity.Entity, Aim) bool { return x.hear("Targeting") }
func (x *busybody) Dresses() bool                                       { return true }
func (x *busybody) Wants() Frequent                                     { return 0 }
func (x *busybody) Tires() bool                                         { return false }
func (x *busybody) Rolls() bool                                         { return false }

func (x *busybody) Dressed(*entity.Entity, []uint8, []item.Stack, []item.Stack) { x.hear("Dressed") }
func (x *busybody) Hurling(_ *Player, v geom.Vec3) (geom.Vec3, bool)            { return v, x.hear("Hurling") }

func (x *busybody) Bucketing(*Player, *entity.Entity, item.Stack, *item.Stack, bool) bool {
	return x.hear("Bucketing")
}

func (x *busybody) Milking(*Player, *entity.Entity, item.Stack, *item.Stack, bool) bool {
	return x.hear("Milking")
}

func (x *busybody) Rooting(*Player, *entity.Entity, item.Stack, bool, bool) bool {
	return x.hear("Rooting")
}

func (x *busybody) Swallowing(*entity.Entity, *Player, item.Stack, *item.Stack) bool {
	return x.hear("Swallowing")
}

func (x *busybody) Framing(*Player, *entity.Entity, *item.Stack, FrameDeed) bool {
	return x.hear("Framing")
}

func (x *busybody) Arming(*Player, *entity.Entity, item.Stack, item.Stack, uint8, bool) bool {
	return x.hear("Arming")
}

func (x *busybody) Untying(*entity.Entity, *Player, Untying, bool, *bool) bool {
	return x.hear("Untying")
}

func (x *busybody) Spawning(*entity.Entity, *tick.Level, Reason) bool { return x.hear("Spawning") }

func (x *busybody) Transforming(*entity.Entity, []*entity.Entity, string) bool {
	return x.hear("Transforming")
}

func (x *busybody) Teleporting(*entity.Entity, *Place, string) bool { return x.hear("Teleporting") }

func (x *busybody) Wearing(_ *Player, _ item.Stack, _ uint8, _, points int32) int32 {
	x.hear("Wearing")
	return points
}

func (x *busybody) Scuffing(_ *entity.Entity, _ item.Stack, points int32) int32 {
	x.hear("Scuffing")
	return points
}

func (x *busybody) Afflicting(_ *entity.Entity, _, _ Effect, _ Affliction, replace bool) (bool, bool) {
	return replace, x.hear("Afflicting")
}

func (x *busybody) Attacking(_ *Player, _ *entity.Entity, can bool) bool {
	return x.hear("Attacking") && can
}

func (x *busybody) Changing(*entity.Entity, geom.BlockPos, registry.State) bool {
	return x.hear("Changing")
}

// handful is something that a player does to a being with an item in the hand, or with none.
type handful struct {
	holds  string
	being  string // with data
	counts string // items and beings of which there are as many afterwards as before, in groups: "a b; c"
	uses   int32  // of the first group, at most
	makes  int32  // of the first group, at most
	sheds  bool   // the being leaves the same when it dies
	again  bool   // it makes more each time
	first  func(b *lab, p *Player, e *entity.Entity)
	act    func(b *lab, p *Player, e *entity.Entity) bool // a click when it is nil
}

func dressedIn(slot, name string) string {
	return fmt.Sprintf(`drop_chances:{%s:2f},equipment:{%[1]s:{id:"minecraft:%s",count:1}}`, slot, name)
}

func clicks(t Touch) func(*lab, *Player, *entity.Entity) bool {
	return func(b *lab, p *Player, e *entity.Entity) bool { return b.Interact(p, e, t) }
}

func leads(b *lab, p *Player, e *entity.Entity) { b.Lead(e, p.Entity) }

// leadsAnother gives the player a cow on a lead.
func leadsAnother(b *lab, p *Player, _ *entity.Entity) {
	e := b.load(b.t.(*testing.T), "cow", geom.Vec3{X: 0.5, Y: 64, Z: 2.5}, "NoAI", int8(1))
	b.Lead(e, p.Entity)
}

func dances(b *lab, _ *Player, e *entity.Entity) { b.allayDance(e, true) }

func hitsIt(b *lab, p *Player, e *entity.Entity) bool { return b.Attack(p, e) }

var handfuls = []handful{
	// gear taken off
	{holds: "shears", being: "horse{Tame:1b," + dressedIn("saddle", "saddle") + "}", counts: "saddle; shears"}, {holds: "shears", being: "horse{Tame:1b," + dressedIn("body", "iron_horse_armor") + "}", counts: "iron_horse_armor"},
	{holds: "shears", being: "donkey{Tame:1b," + dressedIn("saddle", "saddle") + "}", counts: "saddle"}, {holds: "shears", being: "llama{Tame:1b," + dressedIn("body", "white_carpet") + "}", counts: "white_carpet"},
	{holds: "shears", being: "happy_ghast{" + dressedIn("body", "white_harness") + "}", counts: "white_harness"}, {holds: "shears", being: "pig{" + dressedIn("saddle", "saddle") + "}", counts: "saddle"},
	{holds: "shears", being: "strider{" + dressedIn("saddle", "saddle") + "}", counts: "saddle"}, {holds: "shears", being: "camel{" + dressedIn("saddle", "saddle") + "}", counts: "saddle"},
	{holds: "shears", being: "nautilus{Tame:1b," + dressedIn("saddle", "saddle") + "}", counts: "saddle"}, {holds: "shears", being: "nautilus{Tame:1b," + dressedIn("body", "iron_nautilus_armor") + "}", counts: "iron_nautilus_armor"},
	{holds: "shears", being: "wolf{Tame:1b," + dressedIn("body", "wolf_armor") + "}", counts: "wolf_armor"}, {holds: "shears", being: "copper_golem{" + dressedIn("saddle", "poppy") + "}", counts: "poppy"},
	{holds: "shears", being: "sulfur_cube{Size:1," + dressedIn("body", "oak_planks") + "}", counts: "oak_planks"},
	// what grows on them
	{holds: "shears", being: "sheep{}", counts: "white_wool", makes: 3}, {holds: "shears", being: "mooshroom{}", counts: "red_mushroom", makes: 5}, {holds: "shears", being: "snow_golem{}", counts: "carved_pumpkin", makes: 1},
	{holds: "shears", being: "bogged{}", counts: "red_mushroom brown_mushroom", makes: 2}, {holds: "brush", being: "armadillo{}", counts: "armadillo_scute; brush", makes: 1, again: true}, {holds: "shears", being: "mooshroom{" + dressedIn("mainhand", "diamond") + "}", counts: "diamond; mooshroom cow"},
	// gear put on
	{holds: "saddle", being: "horse{Tame:1b}"}, {holds: "iron_horse_armor", being: "horse{Tame:1b}"}, {holds: "white_carpet", being: "llama{Tame:1b}"}, {holds: "white_harness", being: "happy_ghast{}"}, {holds: "saddle", being: "pig{}"},
	{holds: "saddle", being: "strider{}"}, {holds: "saddle", being: "camel{}"}, {holds: "saddle", being: "nautilus{Tame:1b}"}, {holds: "iron_nautilus_armor", being: "nautilus{Tame:1b}"}, {holds: "wolf_armor", being: "wolf{Tame:1b}"},
	{holds: "chest", being: "donkey{Tame:1b}", uses: 1}, {holds: "chest", being: "llama{Tame:1b}", uses: 1}, {holds: "oak_planks", being: "sulfur_cube{Size:1}"}, {holds: "oak_planks", being: "sulfur_cube{Size:1," + dressedIn("body", "stone") + "}", counts: "oak_planks; stone"},
	{holds: "armadillo_scute", being: `wolf{Tame:1b,equipment:{body:{id:"minecraft:wolf_armor",count:1,components:{damage:60}}}}`, counts: "armadillo_scute; wolf_armor", uses: 1},
	// food, medicine and colors
	{holds: "wheat", being: "cow{}", uses: 1}, {holds: "wheat", being: "cow{Age:-9000}", uses: 1}, {holds: "bone", being: "wolf{}", uses: 1}, {holds: "beef", being: "wolf{Tame:1b,Health:3f}", uses: 1}, {holds: "cod", being: "cat{}", uses: 1},
	{holds: "wheat_seeds", being: "parrot{}", uses: 1}, {holds: "golden_apple", being: "horse{Tame:1b,Health:3f}", uses: 1}, {holds: "hay_block", being: "llama{Tame:1b}", uses: 1}, {holds: "sweet_berries", being: "fox{}", uses: 1},
	{holds: "bamboo", being: "panda{}", uses: 1, sheds: true}, {holds: "slime_ball", being: "frog{}", uses: 1}, {holds: "torchflower_seeds", being: "sniffer{}", uses: 1}, {holds: "warped_fungus", being: "strider{}", uses: 1},
	{holds: "cactus", being: "camel{}", uses: 1}, {holds: "carrot", being: "rabbit{}", uses: 1}, {holds: "snowball", being: "happy_ghast{Age:-9000}", uses: 1}, {holds: "golden_dandelion", being: "cow{Age:-9000}", uses: 1},
	{holds: "tropical_fish_bucket", being: "axolotl{}", counts: "tropical_fish_bucket water_bucket axolotl_bucket; axolotl axolotl_bucket"}, {holds: "pufferfish_bucket", being: "nautilus{Tame:1b}", counts: "pufferfish_bucket water_bucket"},
	{holds: "poppy", being: `mooshroom{Type:"brown"}`, uses: 1}, {holds: "white_dye", being: "wolf{Tame:1b}", uses: 1}, {holds: "black_dye", being: "sheep{}", uses: 1}, {holds: "cow_spawn_egg", being: "cow{}", uses: 1},
	{holds: "golden_apple", being: `zombie_villager{active_effects:[{id:"minecraft:weakness",duration:9999}]}`, uses: 1}, {holds: "gold_ingot", being: "piglin{NoAI:0b,IsImmuneToZombification:1b}"}, {holds: "flint_and_steel", being: "creeper{}"},
	{holds: "poppy", being: "bee{}", uses: 1}, {holds: "cod", being: "dolphin{}", uses: 1, sheds: true}, {holds: "slime_ball", being: "tadpole{}", uses: 1}, {holds: "seagrass", being: "turtle{}", uses: 1, sheds: true}, {holds: "crimson_fungus", being: "hoglin{}", uses: 1},
	{holds: "wheat", being: "sheep{}", uses: 1}, {holds: "coal", being: "furnace_minecart{}", uses: 1}, {holds: "iron_axe", being: "copper_golem{weather_state:\"exposed\"}"},
	// buckets and bowls
	{holds: "bucket", being: "cow{}", counts: "bucket milk_bucket"}, {holds: "bucket", being: "goat{}", counts: "bucket milk_bucket"}, {holds: "bowl", being: "mooshroom{}", counts: "bowl mushroom_stew"},
	{holds: "bowl", being: `mooshroom{Type:"brown",stew_effects:[{id:"minecraft:saturation",duration:7}]}`, counts: "bowl suspicious_stew mushroom_stew"},
	{holds: "water_bucket", being: "axolotl{}", counts: "water_bucket axolotl_bucket; axolotl axolotl_bucket"}, {holds: "water_bucket", being: "tadpole{}", counts: "water_bucket tadpole_bucket; tadpole tadpole_bucket"},
	{holds: "water_bucket", being: "pufferfish{}", counts: "water_bucket pufferfish_bucket; pufferfish pufferfish_bucket"}, {holds: "bucket", being: "sulfur_cube{Size:1}", counts: "bucket sulfur_cube_bucket; sulfur_cube sulfur_cube_bucket", sheds: true},
	{holds: "bucket", being: "sulfur_cube{Size:1," + dressedIn("body", "oak_planks") + "}", counts: "oak_planks"},
	{holds: "water_bucket", being: "axolotl{}", counts: "lead", uses: 1, first: leads}, {holds: "shears", being: "mooshroom{}", counts: "lead", first: leads, act: clicks(Touch{Sneaks: true})},
	{holds: "amethyst_shard", being: `allay{Inventory:[{id:"minecraft:cookie",count:12}],` + dressedIn("mainhand", "cookie") + "}", counts: "cookie", first: dances},
	// names and leads
	{holds: "name_tag[named]", being: "cow{}", uses: 1}, {holds: "name_tag[named]", being: "armor_stand{}", uses: 1}, {holds: "lead", being: "cow{}"}, {holds: "lead", being: "oak_boat{}"}, {being: "cow{}", counts: "lead", first: leads},
	{holds: "lead", being: "cow{}", first: leads}, {holds: "shears", being: "cow{}", counts: "lead", first: leads}, {being: "pig{}", counts: "lead", first: leadsAnother, act: clicks(Touch{Sneaks: true})},
	{being: "leash_knot{}", counts: "lead", first: leadsAnother}, {holds: "shears", being: "leash_knot{}", counts: "lead", first: func(b *lab, p *Player, knot *entity.Entity) { leadsAnother(b, p, nil); b.Lead(b.must("Cow"), knot) }},
	{being: "leash_knot{}", counts: "lead", first: func(b *lab, p *Player, knot *entity.Entity) { leadsAnother(b, p, nil); b.Lead(b.must("Cow"), knot) }},
	// allays and golems
	{holds: "cookie", being: "allay{}"}, {being: `allay{Inventory:[{id:"minecraft:cookie",count:12}],` + dressedIn("mainhand", "cookie") + "}", counts: "cookie"},
	{holds: "amethyst_shard", being: "allay{}", counts: "allay", makes: 1, first: dances}, {holds: "amethyst_shard", being: "allay{}", uses: 1, first: dances},
	{holds: "iron_ingot", being: "iron_golem{Health:10f}", uses: 1, sheds: true}, {holds: "honeycomb", being: "copper_golem{}", uses: 1}, {being: "copper_golem{" + dressedIn("mainhand", "dirt") + "}", counts: "dirt"},
	// frames and stands
	{holds: "stone", being: "item_frame{Facing:3b}"}, {being: `item_frame{Facing:3b,Item:{id:"minecraft:stone",count:1}}`, counts: "stone; item_frame", act: hitsIt}, {being: `item_frame{Facing:3b,Item:{id:"minecraft:stone",count:1}}`, counts: "stone"},
	{holds: "iron_helmet", being: "armor_stand{}"}, {being: "armor_stand{" + dressedIn("head", "iron_helmet") + "}", counts: "iron_helmet", act: clicks(Touch{At: geom.Vec3{Y: 1.7}})},
	{holds: "iron_helmet*", being: "armor_stand{" + dressedIn("head", "golden_helmet") + "}", counts: "iron_helmet; golden_helmet"}, {holds: "stone", being: "armor_stand{ShowArms:1b}"},
}

// put brings the being of a deed into the world.
func (h *handful) put(b *lab, p *Player) *entity.Entity {
	name, data, _ := strings.Cut(h.being, "{")
	v, err := nbt.Parse("{" + data)
	if err != nil {
		b.t.Fatal(h.being, err)
	}
	c, at := v.(*nbt.Compound), geom.Vec3{X: 2.5, Y: 64, Z: 0.5}
	if name == "happy_ghast" {
		at.X = 4.5
	}
	c.Put("id", "minecraft:"+name).Put("Pos", doubles(at))
	if !c.Has("NoAI") {
		c.Put("NoAI", int8(1))
	}
	if c.Has("Tame") {
		c.Put("Owner", uuidInts(p.UUID))
	}
	if name == "item_frame" || name == "leash_knot" {
		c.Put("block_pos", []int32{2, 64, 0})
		b.blocks.Fill(2, 64, -1, 2, 64, -1, "stone")
		b.blocks.Fill(2, 64, 0, 2, 64, 0, map[string]string{"item_frame": "air", "leash_knot": "oak_fence"}[name])
	}
	e, err := b.Load(c)
	if err == nil {
		err = b.Enter(e, b.level)
	}
	if err != nil {
		b.t.Fatal(h.being, err)
	}
	return e
}

func (h *handful) item(b *lab) (st item.Stack, ok bool) {
	name, named := strings.CutSuffix(h.holds, "[named]")
	name, single := strings.CutSuffix(name, "*")
	if name == "" {
		return st, true
	}
	if st = b.one(key.MC(name)); st.Count <= 0 {
		return st, false
	}
	if !single && b.env.Items.StackSize(st) > 1 {
		st.Count = 3
	}
	if named {
		st = b.env.Items.With(st, b.data.ID(components, "minecraft:custom_name"), "Bob")
	}
	return st, true
}

// amountOf counts items in saved data, whatever they lie in. A being with that name is one, too, and so is a lead on somebody.
func amountOf(v any, names []string) (n int32) {
	switch v := v.(type) {
	case *nbt.List:
		for _, x := range v.Items {
			n += amountOf(x, names)
		}
	case *nbt.Compound:
		for name, x := range v.All() {
			if name != "SelectedItem" && name != passengers && name != savedLead {
				n += amountOf(x, names)
			}
		}
		id, _ := v.String("id")
		if slices.Contains(names, strings.TrimPrefix(id, "minecraft:")) {
			n += number(v, "count", 1)
		}
		if v.Has(savedLead) && slices.Contains(names, "lead") {
			n++
		}
	}
	return n
}

// countAll counts what there is of some things in all worlds. Of the dead only the leads are left, which fall down later.
func (b *lab) countAll(names []string, players ...*Player) (n int32) {
	for _, p := range players {
		n += amountOf(b.SavePlayer(p), names)
	}
	for _, r := range b.rooms {
		for e := range r.ents.All() {
			switch l := LivingOf(e); {
			case isPlayer(e):
			case l != nil && l.Dead():
				if r.leadOf(e) != nil && slices.Contains(names, "lead") {
					n++
				}
			default:
				n += amountOf(b.Save(e), names)
			}
		}
	}
	return n
}

// around is who and what there is while a player does something.
type around struct {
	*lab
	p, other *Player
	e        *entity.Entity
	off      bool
	h        *handful
}

func (a *around) acts(p *Player) bool {
	if a.h.act != nil {
		return a.h.act(a.lab, p, a.e)
	}
	return a.Interact(p, a.e, Touch{Off: a.off})
}

// takes takes up to n items out of the hand.
func (a *around) takes(n int32) item.Stack {
	slot := a.p.slot(a.off)
	st := a.p.Inventory.Get(slot)
	n = min(n, st.Count)
	if a.p.Inventory.Set(slot, st.WithCount(st.Count-n)); st.Count == n {
		a.p.Inventory.Set(slot, item.Stack{})
	}
	return st.WithCount(n)
}

func (a *around) sends(e *entity.Entity) {
	a.Teleport(e, Place{Level: a.rooms[1].Level, Pos: geom.Vec3{X: 9.5, Y: 64, Z: 9.5}}, "PLUGIN")
}

const (
	killsIt   = "kills it"
	removesIt = "removes it"
	doesSame  = "does the same"
	otherSame = "lets another do the same"
)

var inBetween = map[string]func(a *around){
	"puts the item away":   func(a *around) { a.p.Inventory.Set(20, a.takes(64)) },
	"puts one away":        func(a *around) { a.p.Inventory.Set(20, a.takes(1)) },
	"throws the item":      func(a *around) { a.Throw(a.p, a.takes(64)) },
	"selects another slot": func(a *around) { a.Select(a.p, 3) },
	"swaps the hands": func(a *around) {
		main, off := a.p.Inventory.Get(a.p.Held), a.p.Inventory.Get(a.p.slot(true))
		a.p.Inventory.Set(a.p.Held, off)
		a.p.Inventory.Set(a.p.slot(true), main)
	},
	"fills the hand": func(a *around) {
		a.p.Inventory.Set(20, a.takes(64))
		a.p.Inventory.Set(a.p.slot(a.off), a.stack("stick", 1))
	},
	"marks the item": func(a *around) {
		if st := a.takes(64); st.Count > 0 {
			a.p.Inventory.Set(a.p.slot(a.off), a.env.Items.With(st, a.data.ID(components, "minecraft:repair_cost"), int32(7)))
		}
	},
	"takes what it has": func(a *around) {
		if l := LivingOf(a.e); l != nil && alive(a.e) && !l.Dead() {
			for gear, st := range l.Gear {
				if a.Wear(a.e, uint8(gear), item.Stack{}); st.Count > 0 {
					a.p.Inventory.Set(21+gear, st)
				}
			}
		}
	},
	"writes it anew": func(a *around) {
		if alive(a.e) {
			if err := a.Rewrite(a.e, a.Save(a.e)); err != nil {
				a.t.Error(err)
			}
		}
	},
	doesSame:                func(a *around) { a.acts(a.p) },
	otherSame:               func(a *around) { a.acts(a.other) },
	"shears it":             func(a *around) { a.Shear(a.e, &Shears{}) },
	"rides it":              func(a *around) { a.Mount(a.p.Entity, a.e) },
	killsIt:                 func(a *around) { a.Kill(a.e) },
	removesIt:               func(a *around) { a.Vanish(a.e) },
	"sends it away":         func(a *around) { a.sends(a.e) },
	"sends the player away": func(a *around) { a.sends(a.p.Entity) },
	"kills the player":      func(a *around) { a.Kill(a.p.Entity) },
}

// tries does something once while a plugin gets in the way, and returns how many questions were asked and whether it worked.
func (h *handful) tries(b *lab, st item.Stack, off bool, way string, at int) (asked int, done bool) {
	b.env.Listener = Quiet{}
	for _, r := range b.rooms {
		for _, e := range slices.Collect(r.ents.All()) {
			b.exit(e, entity.Discarded)
		}
	}
	a := &around{lab: b, off: off, h: h}
	a.p, _ = b.join("Anna", 0.5, 64, 0.5)
	a.other, _ = b.join("Berta", 0.5, 64, -0.5)
	defer func() {
		b.env.Listener = Quiet{}
		b.Leave(a.p)
		b.Leave(a.other)
	}()
	a.e = h.put(b, a.p)
	for _, p := range [...]*Player{a.p, a.other} {
		p.Inventory.Set(p.slot(off), st)
		p.wear(b.Entities)
	}
	if h.first != nil {
		h.first(b, a.p, a.e)
	}
	counts := h.counts
	if counts == "" {
		counts = strings.TrimSuffix(h.holds, "[named]")
	}
	var names [][]string
	var before []int32
	for group := range strings.SplitSeq(counts, "; ") {
		names = append(names, strings.Fields(group))
		before = append(before, b.countAll(strings.Fields(group), a.p, a.other))
		if before[len(before)-1] == 0 && h.makes == 0 {
			b.t.Fatalf("%q on %s: there is no %s", h.holds, h.being, group)
		}
	}
	being, _, _ := strings.Cut(h.being, "{")
	_, isMob := a.e.Logic.(*Mob)
	x := &busybody{at: at, does: func() { inBetween[way](a) }}
	b.env.Listener = x
	done = a.acts(a.p)
	b.pass(2)
	x.at = -1
	for i, was := range before {
		most, least := was, was
		if i == 0 {
			most, least = most+h.makes, least-h.uses
			if way == doesSame || way == otherSame {
				if least -= h.uses; h.again {
					most += h.makes
				}
			}
		}
		if way == removesIt || way == killsIt && (!isMob || slices.Contains(names[i], being)) {
			least = 0
		}
		if way == killsIt && h.sheds {
			most = 99
		}
		if n := b.countAll(names[i], a.p, a.other); n > most || n < least {
			b.t.Errorf("%q on %s (off hand %v): %d of %v became %d when a plugin %s in question %d %s", h.holds, h.being, off, was, names[i], n, way, at, x.name)
		}
	}
	return x.asked, done
}

// TestNothingDoublesByHand lets a plugin get in the way of everything that players do to beings with their hands: in each question
// that is asked meanwhile, in each way.
func TestNothingDoublesByHand(t *testing.T) {
	tried := make([]bool, len(handfuls))
	everyVersion(t, func(t *testing.T, b *lab) {
		b.addLevel("minecraft:the_nether", 1)
		for i, h := range handfuls {
			being, _, _ := strings.Cut(h.being, "{")
			st, ok := h.item(b)
			if !ok || b.Types.ID(key.MC(being)) == registry.None {
				continue
			}
			tried[i] = true
			for _, off := range [...]bool{false, true} {
				if off && (h.holds == "" || h.act != nil) {
					continue
				}
				asks, done := h.tries(b, st, off, "", -1)
				if !done {
					t.Errorf("%q on %s (off hand %v): nothing happens", h.holds, h.being, off)
				}
				for _, way := range slices.Sorted(maps.Keys(inBetween)) {
					for at := range asks {
						h.tries(b, st, off, way, at)
					}
				}
			}
		}
	})
	if i := slices.Index(tried, false); i >= 0 && slices.Contains(tried, true) {
		t.Errorf("no version knows %q or %s", handfuls[i].holds, handfuls[i].being)
	}
}

// clicker clicks on everybody who is about to go.
type clicker struct {
	Quiet
	b     *lab
	p     *Player
	asked int
	shorn bool
}

func (x *clicker) Touching(*Player, *entity.Entity, Touch) bool { x.asked++; return true }

func (x *clicker) Going(e *entity.Entity, _ *tick.Level, _ Exit) {
	x.b.Interact(x.p, e, Touch{})
	x.shorn = x.shorn || x.b.Shear(e, &Shears{})
}

func TestNobodyClicksOnWhatGoes(t *testing.T) {
	x := &clicker{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	x.b = b
	x.p, _ = b.join("Anna", 0.5, 64, 0.5)
	for _, why := range []entity.Removal{entity.Discarded, entity.Unloaded} {
		e, _ := b.put("sheep", 2.5, 64, 0.5)
		b.exit(e, why)
		equal(t, "shorn while it goes", x.shorn, false)
	}

	e, _ := b.put("sheep", 2.5, 64, 0.5)
	b.Hold(b.level, true) // its file is written
	b.Interact(x.p, e, Touch{})
	equal(t, "shorn in a world that is being closed", b.Shear(e, &Shears{}), false)
	b.Hold(b.level, false)
	equal(t, "clicks that count", x.asked, 0)

	b.Interact(x.p, e, Touch{})
	equal(t, "clicks on one that stays", x.asked, 1)
	equal(t, "shorn when it stays", b.Shear(e, &Shears{}), true)
}
