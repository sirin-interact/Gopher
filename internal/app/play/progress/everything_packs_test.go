package progress

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// animal is an entity of which more is known than its type.
type animal struct {
	simple
	variant string
	baby    bool
}

func (a animal) Component(name key.Key) any {
	if a.variant == "" || !strings.HasSuffix(string(name), "/variant") {
		return nil
	}
	return a.variant
}

func (a animal) Flag(name string) bool { return name == "is_baby" && a.baby || a.simple.Flag(name) }

// Detail tells how many fires a lightning made.
func (animal) Detail(string, string) any { return int32(0) }

// diligent is a player who does whatever there is, and the parts of the server that a scene does not have.
type diligent struct {
	*scene
	p     *person
	works bool // every effect
	known map[entity.ID]animal
	kinds map[string]bool // of entities
}

func playEverything(t *testing.T, d *registry.Data) *diligent {
	x := &diligent{known: map[entity.ID]animal{}, kinds: map[string]bool{}}
	x.scene = sceneOf(t, d, func(e *Env) {
		e.Effect = func(*entities.Player, registry.ID) (Effect, bool) { return Effect{Ticks: 100}, x.works }
		e.About = func(e *entity.Entity) loot.Entity { a := x.known[e.ID]; a.simple = simple{e}; return a }
	})
	x.rules["minecraft:fall_damage"] = 0
	x.level.Blocks = land{x.blocks, x.level.Dim.NewColumn(geom.ChunkPos{})}
	for _, name := range d.Reg["minecraft:entity_type"].Keys {
		x.kinds[strings.TrimPrefix(string(name), "minecraft:")] = true
	}
	x.p = x.join("Alice", nil)
	x.turn()
	return x
}

func (x *diligent) turn() {
	for x.turns(1, x.p); len(x.players[x.p.ID].pending) > 0; { // there is a budget
		x.turns(1, x.p)
	}
	x.p.got = nil
}

// left returns how many advancements that are drawn the player has, and the names of all others.
func (x *diligent) left() (drawn int, names []string) {
	for _, a := range x.tree.all {
		switch {
		case !x.Has(x.p.Entity, a.Name, ""):
			names = append(names, strings.TrimPrefix(string(a.Name), "minecraft:"))
		case a.Display != nil:
			drawn++
		}
	}
	return drawn, names
}

func (x *diligent) goes(l *tick.Level, px, y, z float64) {
	x.move(x.p, l, px, y, z)
	x.turn()
}

func (x *diligent) happens(trigger string, h Happening) {
	x.Happened(x.p.Player, key.MC(trigger), h)
	x.turn()
}

func (x *diligent) clicks(before, after, with string) {
	x.blocks.Put(3, 64, 3, after)
	x.Used(x.p.Player, geom.BlockPos{X: 3, Y: 64, Z: 3}, x.state(before), x.stack(with, 1), x.stack(with, 1), blocks.ByItem)
	x.turn()
}

func (x *diligent) attack(e *entity.Entity, damage, through string) {
	src := x.source(damage, x.p.Entity)
	src.Direct = x.spawn(through, 51, 64, 0)
	x.hits(nil, e, &entities.Hit{Source: src, Amount: 1})
	x.Beings(nil).Dying(e, &entities.Death{Source: src})
	x.turn()
}

func (x *diligent) throws(by, to *entity.Entity, what string) {
	e := x.beings.DropItem(x.level, geom.Vec3{X: 1, Y: 64}, geom.Vec3{}, x.stack(what, 1), 0)
	e.Logic.(*entities.Item).Thrower = by.UUID
	x.Beings(nil).Picking(to, e, 0)
	x.turn()
}

func (x *diligent) animal(kind, variant string, baby bool) *entity.Entity {
	e := x.spawn(kind, 0, 64, 0)
	x.known[e.ID] = animal{variant: variant, baby: baby}
	return e
}

// banner is what the captain of a raid wears, taken from the file that asks for it.
func (x *diligent) banner() item.Stack {
	doc, _ := x.data.Files("data/minecraft/advancement/adventure/voluntary_exile.json")
	var file any
	if err := json.Unmarshal(doc, &file); err != nil {
		x.t.Fatal(err)
	}
	var worn any
	var find func(v any)
	find = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, v := range v {
				find(v)
			}
		case map[string]any:
			if c := v["components"]; c != nil {
				worn = c
				return
			}
			for _, v := range v {
				find(v)
			}
		}
	}
	find(file)
	doc, _ = json.Marshal(map[string]any{"id": "white_banner", "components": worn})
	n, err := datafile.Parse(doc)
	if err != nil {
		x.t.Fatal(err)
	}
	return n.Stack(x.env.Items)
}

// byItself does what the service sees without help. Before anything is crafted, rewards have taught every recipe that the book shows.
func (x *diligent) byItself() {
	d, p, here := x.data, x.p, x.level.Blocks.(land)
	for i := range d.Items {
		p.inv.Set(i%36, item.Stack{Item: registry.ID(i), Count: 1})
		x.turn()
	}
	for i := range d.Reg["minecraft:worldgen/biome"].Keys {
		here.become(registry.ID(i))
		x.turns(placeEvery, p)
	}
	kinds := d.Reg["minecraft:dimension_type"]
	below, last := x.addLevel(1, nether, kinds.ID(nether)), x.addLevel(2, end, kinds.ID(end))
	x.goes(below, 0, 64, 0)
	x.goes(x.level, 7001, 64, 0)
	x.goes(last, 0, 64, 0)

	x.blocks.Put(5, 64, 5, "end_gateway")
	x.goes(x.level, 5.5, 64, 5.5)
	x.blocks.Put(5, 64, 5, "water")
	x.turn()
	x.blocks.Put(9, 63, 9, "powder_snow")
	x.move(p, x.level, 9.5, 64, 9.5)
	p.Body.OnGround, p.Gear[entities.Feet] = true, x.stack("leather_boots", 1)
	x.turns(placeEvery, p)
	x.works = true
	x.turn()
	x.goes(x.level, 0.5, 114, 0.5)
	x.works = false
	x.blocks.Put(0, -61, 0, "bedrock")
	for _, y := range []float64{320, 319.9, 0, -60} {
		x.beings.Walk(p.Player, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, y == 320 || y == -60)
		x.turn()
	}
	x.goes(x.level, 0.5, 64, 0.5)
	boat := x.spawn("oak_boat", 0, 64, 0)
	x.mount(x.spawn("goat", 0, 64, 0), boat)
	x.mount(p.Entity, boat)

	x.turn()
	for _, e := range x.current().all {
		if name := e.view.Name; x.Knows(p.Entity, name) != e.shown {
			x.t.Errorf("knows %s: %v", name, !e.shown)
		}
	}
	hooks := x.hooks(x.players[p.ID])
	for _, e := range x.current().all {
		var used []item.Stack
		for _, c := range e.view.Inputs {
			if len(c.Items) > 0 {
				used = append(used, item.Stack{Item: c.Items[0], Count: 1})
			}
		}
		hooks.Crafted(e.view.Name, used)
	}
	hooks.Crafted("minecraft:decorated_pot", slices.Repeat([]item.Stack{x.stack("angler_pottery_sherd", 1)}, 4))
	hooks.Enchanted(x.stack("iron_sword", 1), 1)
	hooks.Brewed(x.bottle("water"))
	x.turn()
}

// byListening does what other packages ask listeners about.
func (x *diligent) byListening() {
	d, p, at := x.data, x.p, geom.BlockPos{X: 3, Y: 64, Z: 3}
	x.blocks.Put(3, 64, 2, "chiseled_bookshelf")
	for i := range d.States {
		state, with := registry.State(i), &hand{p: p}
		if id := d.Blocks[d.States[i].Block].Item; id > 0 {
			with.main = item.Stack{Item: id, Count: 1}
		}
		x.blocks.Set(at, state)
		x.Ground(nil).Placing(with, blocks.Place{Level: x.level, Pos: at, State: state}, 0, nil, at, false)
		x.turn()
	}
	for kind := range x.kinds {
		x.attack(x.spawn(kind, 51, 64, 0), "arrow", "arrow")
	}
	x.attack(x.spawn("cow", 1, 64, 0), "trident", "trident")
	x.attack(x.spawn("ghast", 1, 64, 0), "fireball", "fireball")
	x.attack(x.spawn("breeze", 1, 64, 0), "wind_charge", "breeze_wind_charge")
	captain := x.spawn("pillager", 1, 64, 0)
	captain.Logic.(*beast).Gear[entities.Head] = x.banner()
	x.attack(captain, "arrow", "arrow")
	x.throws(p.Entity, x.spawn("piglin", 0, 64, 0), "gold_ingot")
	x.throws(x.spawn("allay", 0, 64, 0), p.Entity, "stone")
	for i := range d.Items {
		one, left := item.Stack{Item: registry.ID(i), Count: 1}, (*item.Stack)(nil)
		x.Beings(nil).Consuming(p.Player, &one, false, &left)
	}
	x.Beings(nil).Bending(p.Entity, x.spawn("arrow", 0, 64, 0), &entities.BowShot{Bow: x.stack("crossbow", 1)})
	x.Beings(nil).Resting(p.Player, at, entities.Sleeps, false)
	for kind := range x.kinds {
		e, points := x.animal(kind, "", false), int32(1)
		x.Beings(nil).Breeding(e, e, e, p.Entity, item.Stack{}, &points)
	}
	x.turn()
	if x.kinds["ice_ball"] {
		x.attack(x.spawn("frostbite", 1, 64, 0), "thrown", "ice_ball")
	}
	if x.kinds["sulfur_cube"] {
		x.throws(p.Entity, x.spawn("sulfur_cube", 0, 64, 0), "tnt")
	}
}

// byClicks does what the server has to tell about blocks and villagers.
func (x *diligent) byClicks() {
	x.clicks("copper_block", "waxed_copper_block", "honeycomb")
	x.clicks("waxed_copper_block", "copper_block", "iron_axe")
	x.clicks("oxidized_copper_bulb[lit=true]", "weathered_copper_bulb[lit=true]", "iron_axe")
	x.clicks("respawn_anchor[charges=3]", "respawn_anchor[charges=4]", "glowstone")
	x.clicks("lodestone", "lodestone", "compass")
	x.clicks("oak_sign", "oak_sign", "glow_ink_sac")
	x.clicks("vault[ominous=false]", "vault[ominous=false]", "trial_key")
	x.clicks("vault[ominous=true]", "vault[ominous=true]", "ominous_trial_key")
	x.blocks.Put(3, 60, 3, "campfire")
	x.clicks("bee_nest[honey_level=5]", "bee_nest", "glass_bottle")
	x.level.Blocks.(land).become(x.data.ID("minecraft:worldgen/biome", "minecraft:meadow"))
	x.clicks("jukebox[has_record=false]", "jukebox[has_record=true]", "music_disc_cat")
	x.goes(x.level, 0.5, 319, 0.5)
	x.happens("villager_trade", Happening{Entity: x.spawn("villager", 0, 64, 0), Item: x.stack("egg", 1)})
	x.goes(x.level, 0.5, 64, 0.5)
}

// byHearsay does what the server cannot do yet or does not tell.
func (x *diligent) byHearsay() {
	d, p := x.data, x.p
	for i := range d.Items {
		one := item.Stack{Item: registry.ID(i), Count: 1}
		for _, trigger := range []string{"used_totem", "filled_bucket", "using_item"} {
			x.happens(trigger, Happening{Item: one})
		}
		x.happens("fishing_rod_hooked", Happening{Item: one, Items: []item.Stack{x.stack("fishing_rod", 1)}})
	}
	for kind := range x.kinds {
		e := x.animal(kind, "", false)
		for _, trigger := range []string{"tame_animal", "summoned_entity"} {
			x.happens(trigger, Happening{Entity: e})
		}
	}
	for _, kind := range []string{"cat", "wolf", "frog"} {
		for _, variant := range d.Reg[key.MC(kind+"_variant")].Keys {
			about := Happening{Entity: x.animal(kind, string(variant), false), Item: x.stack("lead", 1)}
			x.happens("tame_animal", about)
			x.happens("player_interacted_with_entity", about)
		}
	}
	wolf := x.animal("wolf", "", false)
	wolf.Logic.(*beast).Gear[entities.BodyArmor] = x.stack("wolf_armor", 1)
	x.happens("player_sheared_equipment", Happening{Entity: wolf, Item: x.stack("wolf_armor", 1)})
	x.happens("player_interacted_with_entity", Happening{Entity: wolf, Item: x.stack("armadillo_scute", 1)})
	x.happens("player_interacted_with_entity", Happening{Entity: x.animal("armadillo", "", false), Item: x.stack("brush", 1)})
	x.happens("player_interacted_with_entity", Happening{Entity: x.animal("sniffer", "", true), Item: x.stack("torchflower_seeds", 1)})
	for _, path := range d.Dir("data/minecraft/loot_table/") {
		name := strings.TrimSuffix(strings.TrimPrefix(path, "data/minecraft/loot_table/"), ".json")
		x.happens("player_generates_container_loot", Happening{Name: key.MC(name)})
	}
	arrow, villager, phantom := x.spawn("arrow", 40, 64, 0), x.spawn("villager", 0, 64, 0), x.spawn("phantom", 0, 64, 0)
	x.happens("target_hit", Happening{Entity: arrow, Number: number(15)})
	x.happens("killed_by_arrow", Happening{Item: x.stack("crossbow", 1), Victims: []*entity.Entity{phantom, x.spawn("phantom", 0, 64, 0)}, Number: number(1)})
	x.happens("killed_by_arrow", Happening{Item: x.stack("crossbow", 1), Victims: []*entity.Entity{x.spawn("pillager", 0, 64, 0)}, Number: number(5)})
	x.happens("construct_beacon", Happening{Number: number(4)})
	x.happens("crafter_recipe_crafted", Happening{Name: "minecraft:crafter"})
	x.happens("fall_after_explosion", Happening{Start: &geom.Vec3{Y: 80}, Entity: x.spawn("wind_charge", 0, 64, 0)})
	x.happens("effects_changed", Happening{Entity: x.spawn("axolotl", 0, 64, 0)})
	x.happens("spear_mobs", Happening{Number: number(5)})
	x.happens("channeled_lightning", Happening{Victims: []*entity.Entity{villager}})
	x.happens("lightning_strike", Happening{Entity: x.spawn("lightning_bolt", 1, 64, 0), Victims: []*entity.Entity{villager}})
	for _, trigger := range []string{"avoid_vibration", "hero_of_the_village", "kill_mob_near_sculk_catalyst", "cured_zombie_villager"} {
		x.happens(trigger, Happening{})
	}
	at, honey, nest, note := geom.BlockPos{X: 3, Y: 64, Z: 3}, x.state("honey_block"), x.state("bee_nest"), x.state("note_block")
	x.happens("slide_down_block", Happening{State: &honey})
	silky := x.env.Recipes.Enchantments.Enchant(x.stack("iron_axe", 1), []enchant.Level{{ID: d.ID(enchant.Registry, "minecraft:silk_touch"), Level: 1}})
	x.happens("bee_nest_destroyed", Happening{State: &nest, Item: silky, Number: number(3)})
	x.blocks.Set(at, note)
	x.happens("allay_drop_item_on_block", Happening{At: &at, State: &note, Item: x.stack("cake", 1)})

	smash, shot := x.source("mace_smash", p.Entity), x.source("arrow", phantom)
	smash.Direct, shot.Direct = p.Entity, arrow
	p.Gear[entities.MainHand] = x.stack("mace", 1)
	x.happens("player_hurt_entity", Happening{Entity: phantom, Source: &smash, Dealt: 100, Taken: 100})
	x.happens("entity_hurt_player", Happening{Entity: phantom, Source: &shot, Dealt: 3, Blocked: true})
	strider := x.spawn("strider", 0, 64, 0)
	x.mount(p.Entity, strider)
	x.happens("item_durability_changed", Happening{Item: x.stack("warped_fungus_on_a_stick", 1), Number: number(-1), Durability: number(99)})
	x.happens("ride_entity_in_lava", Happening{Entity: strider, Start: &geom.Vec3{X: 51}})
}

// Somebody does whatever there is, and has all advancements of every version in the end. Those that are drawn are counted after each part.
func TestPackEverything(t *testing.T) {
	want := map[string][3]int{"1.21.11": {40, 64, 76}, "26.1.2": {40, 64, 76}, "26.2": {40, 65, 77}, "26.3": {40, 65, 77}, "26.4.1": {40, 66, 78}}
	never := []string{ // nobody knows what players look at, and this land has no structures
		"adventure/minecraft_trials_edition", "adventure/spyglass_at_parrot", "adventure/spyglass_at_ghast", "adventure/spyglass_at_dragon",
		"end/find_end_city", "nether/find_bastion", "nether/find_fortress", "recipes/root", "story/follow_ender_eye",
	}
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		x := playEverything(t, d)
		for i, part := range []func(){x.byItself, x.byListening, x.byClicks} {
			part()
			if got, names := x.left(); got != want[d.Version.Name][i] {
				t.Errorf("part %d: %d advancements, want %d, without %q", i+1, got, want[d.Version.Name][i], names)
			}
		}
		x.byHearsay()
		if _, names := x.left(); !slices.Equal(names, never) {
			t.Errorf("left are %q", names)
		}
		if known, all := len(x.players[x.p.ID].learned.known), len(x.current().all); known != all || len(x.warned) != 0 {
			t.Errorf("%d of %d recipes, %v", known, all, x.warned)
		}
		x.sound(x.p)
	})
}

// Nothing of the game itself makes a player wait for the tick goroutine whenever its place is looked at.
func TestPackPlacesAreIdle(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, nil)
		g := s.tree.steady.place
		if g == nil || len(g.any) < 50 {
			t.Fatal("hardly any places")
		}
		for _, at := range g.any {
			if c := s.tree.criteria[at]; !c.test.looks {
				t.Errorf("%s of %s", c.name, c.of.Name)
			}
		}
	})
}
