// Package entitytest has a small version and a small world for tests of everything that moves.
package entitytest

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type values map[string]string

type block struct {
	name, class string
	flags       registry.StateFlag
	props       []registry.Property
	shape       func(values) []geom.AABB
	fluid       func(values) registry.FluidState
	change      func(*registry.Block)
}

func box(x0, y0, z0, x1, y1, z1 float64) geom.AABB {
	return geom.AABB{Min: geom.Vec3{X: x0 / 16, Y: y0 / 16, Z: z0 / 16}, Max: geom.Vec3{X: x1 / 16, Y: y1 / 16, Z: z1 / 16}}
}

func fixed(b ...geom.AABB) func(values) []geom.AABB { return func(values) []geom.AABB { return b } }

func numbers(name string, from, to int) registry.Property {
	p := registry.Property{Name: name}
	for i := from; i <= to; i++ {
		p.Values = append(p.Values, strconv.Itoa(i))
	}
	return p
}

func words(name string, v ...string) registry.Property {
	return registry.Property{Name: name, Values: v}
}

var (
	cube      = box(0, 0, 0, 16, 16, 16)
	scaffolds = []geom.AABB{
		box(0, 0, 0, 2, 16, 2), box(0, 0, 14, 2, 16, 16), box(14, 0, 0, 16, 16, 2), box(14, 0, 14, 16, 16, 16),
		box(0, 14, 2, 16, 16, 14), box(2, 14, 0, 14, 16, 2), box(2, 14, 14, 14, 16, 16),
	}
)

const solid = registry.Solid | registry.Occludes | registry.Suffocates | registry.FullCollision | registry.Conducts

func fluid(id registry.ID) func(values) registry.FluidState {
	return func(v values) registry.FluidState {
		level, _ := strconv.Atoi(v["level"])
		f := registry.FluidState{Fluid: id, Amount: uint8(8 - level), Source: level == 0}
		if level >= 8 {
			f.Amount, f.Falling = 8, true
		}
		f.Height = float32(f.Amount) / 9
		return f
	}
}

func friction(v float32) func(*registry.Block) { return func(b *registry.Block) { b.Friction = v } }

var list = []block{
	{name: "air", class: "AirBlock", flags: registry.Air},
	{name: "stone", class: "Block", flags: solid, shape: fixed(cube)},
	{name: "glass", class: "TransparentBlock", flags: registry.Solid, shape: fixed(cube)},
	{name: "ice", class: "IceBlock", flags: solid, shape: fixed(cube), change: friction(0.98)},
	{name: "soul_sand", class: "SoulSandBlock", flags: solid, shape: fixed(box(0, 0, 0, 16, 14, 16)), change: func(b *registry.Block) { b.Speed = 0.4 }},
	{name: "honey_block", class: "HoneyBlock", shape: fixed(box(1, 0, 1, 15, 15, 15)), change: func(b *registry.Block) { b.Speed, b.FallDamage = 0.4, 0.2 }},
	{name: "slime_block", class: "SlimeBlock", shape: fixed(cube), change: func(b *registry.Block) { b.Bounce, b.Friction, b.FallDamage = 1, 0.8, 0 }},
	{name: "hay_block", class: "HayBlock", flags: solid, shape: fixed(cube), change: func(b *registry.Block) { b.FallDamage = 0.2 }},
	{
		name: "white_bed", class: "BedBlock", props: []registry.Property{words("part", "head", "foot")}, change: func(b *registry.Block) { b.Bounce, b.FallReduction = 0.75, 0.5 },
		shape: fixed(box(0, 3, 0, 16, 9, 16), box(0, 0, 0, 3, 3, 3), box(13, 0, 0, 16, 3, 3)),
	},
	{name: "oak_slab", class: "SlabBlock", shape: fixed(box(0, 0, 0, 16, 8, 16))},
	{name: "oak_fence", class: "FenceBlock", flags: registry.LargeCollision, shape: fixed(box(6, 0, 6, 10, 24, 10))},
	{name: "cobblestone_wall", class: "WallBlock", flags: registry.LargeCollision, shape: fixed(box(4, 0, 4, 12, 24, 12))},
	{
		name: "oak_stairs", class: "StairBlock", props: []registry.Property{words("facing", "north", "south", "west", "east"), words("shape", "straight", "inner_left")},
		shape: func(v values) []geom.AABB {
			half := map[string]geom.AABB{
				"north": box(0, 8, 0, 16, 16, 8), "south": box(0, 8, 8, 16, 16, 16), "west": box(0, 8, 0, 8, 16, 16), "east": box(8, 8, 0, 16, 16, 16),
			}
			boxes := []geom.AABB{box(0, 0, 0, 16, 8, 16), half[v["facing"]]}
			if v["shape"] == "inner_left" {
				left := map[string]string{"north": "west", "south": "east", "west": "south", "east": "north"}
				boxes = append(boxes, half[left[v["facing"]]])
			}
			return boxes
		},
	},
	{name: "snow", class: "SnowLayerBlock", props: []registry.Property{numbers("layers", 1, 8)}, shape: func(v values) []geom.AABB {
		n, _ := strconv.Atoi(v["layers"])
		if n == 1 {
			return nil
		}
		return []geom.AABB{box(0, 0, 0, 16, float64(2*n-2), 16)}
	}},
	{name: "chest", class: "ChestBlock", shape: fixed(box(1, 0, 1, 15, 14, 15))},
	{name: "cactus", class: "CactusBlock", shape: fixed(box(1, 0, 1, 15, 15, 15))},
	{name: "cobweb", class: "WebBlock"},
	{name: "ladder", class: "LadderBlock", shape: fixed(box(0, 0, 13, 16, 16, 16))},
	{name: "sweet_berry_bush", class: "SweetBerryBushBlock", props: []registry.Property{numbers("age", 0, 3)}},
	{name: "fire", class: "FireBlock", change: func(b *registry.Block) { b.Extra = map[string]any{"fireDamage": 1.0} }},
	{name: "magma_block", class: "MagmaBlock", flags: solid, shape: fixed(cube)},
	{name: "powder_snow", class: "PowderSnowBlock"},
	{name: "scaffolding", class: "ScaffoldingBlock", flags: registry.ContextCollision, props: []registry.Property{words("bottom", "true", "false"), numbers("distance", 0, 7)}, shape: fixed(scaffolds...)},
	{
		name: "bamboo", class: "BambooStalkBlock", flags: registry.CollisionOffset, shape: fixed(box(6.5, 0, 6.5, 9.5, 16, 9.5)),
		change: func(b *registry.Block) { b.Offset, b.MaxOffsetXZ = 1, 0.25 },
	},
	{
		name: "pointed_dripstone", class: "PointedDripstoneBlock", props: []registry.Property{words("thickness", "tip", "base"), words("vertical_direction", "up", "down")},
		shape: fixed(box(5, 0, 5, 11, 11, 11)), change: func(b *registry.Block) { b.FallDamage, b.FallReduction = 2, -0.25 },
	},
	{name: "water", class: "LiquidBlock", flags: registry.Liquid, props: []registry.Property{numbers("level", 0, 15)}, fluid: fluid(1)},
	{name: "bubble_column", class: "BubbleColumnBlock", props: []registry.Property{words("drag", "true", "false")}, fluid: fluid(1)},
	{name: "lava", class: "LiquidBlock", flags: registry.Liquid, props: []registry.Property{numbers("level", 0, 15)}, fluid: fluid(2)},
	{name: "grass_block", class: "GrassBlock", flags: solid, shape: fixed(cube)},
	{name: "dirt", class: "Block", flags: solid, shape: fixed(cube)},
	{name: "short_grass", class: "TallGrassBlock", flags: registry.Replaceable},
	{name: "oak_leaves", class: "LeavesBlock", flags: registry.Solid, shape: fixed(cube)},
	{name: "obsidian", class: "Block", flags: solid, shape: fixed(cube)},
	{name: "moving_piston", class: "MovingPistonBlock"},
	{name: "composter", class: "ComposterBlock", flags: registry.Solid, shape: fixed(cube)},
	{
		name: "oak_door", class: "DoorBlock", props: []registry.Property{words("open", "true", "false")}, shape: func(v values) []geom.AABB {
			if v["open"] == "true" {
				return []geom.AABB{box(0, 0, 0, 3, 16, 16)}
			}
			return []geom.AABB{box(0, 0, 0, 16, 16, 3)}
		},
	},
	{name: "rail", class: "RailBlock", props: []registry.Property{words("shape", railShapes...)}},
	{name: "powered_rail", class: "PoweredRailBlock", props: []registry.Property{words("powered", "true", "false"), words("shape", railShapes[:6]...)}},
	{name: "activator_rail", class: "PoweredRailBlock", props: []registry.Property{words("powered", "true", "false"), words("shape", railShapes[:6]...)}},
}

var railShapes = []string{
	"north_south", "east_west", "ascending_east", "ascending_west", "ascending_north", "ascending_south", "south_east", "south_west", "north_west", "north_east",
}

// addUses gives items what they have in their saved form.
func addUses(d *registry.Data) {
	c := func(pairs ...any) *nbt.Compound {
		x := nbt.NewCompound()
		for i := 0; i < len(pairs); i += 2 {
			x.Put(pairs[i].(string), pairs[i+1])
		}
		return x
	}
	give := func(name, component string, v any) {
		it := &d.Items[d.ID("minecraft:item", key.MC(name))]
		it.Components = append(it.Components, registry.Component{Type: d.ID("minecraft:data_component_type", key.MC(component)), Value: v})
	}
	for name, slot := range map[string]string{"iron_chestplate": "chest", "leather_boots": "feet", "iron_boots": "feet", "elytra": "chest"} {
		give(name, "equippable", c("slot", slot))
	}
	for name, points := range map[string]int32{"iron_sword": 1, "iron_axe": 2, "iron_shovel": 2} {
		give(name, "weapon", c("item_damage_per_attack", points))
	}
	give("iron_axe", "weapon", c("item_damage_per_attack", int32(2), "disable_blocking_for_seconds", float32(5)))
	give("bread", "food", c("nutrition", int32(5), "saturation", float32(6)))
	give("bread", "consumable", c("consume_seconds", float32(1.6)))
	effects := func(list ...any) *nbt.List { return nbt.NewList(nbt.CompoundKind, list...) }
	give("golden_apple", "food", c("nutrition", int32(4), "saturation", float32(9.6), "can_always_eat", int8(1)))
	give("golden_apple", "consumable", c("on_consume_effects", effects(c("type", "minecraft:apply_effects", "effects", effects(c("id", "minecraft:regeneration", "duration", int32(100), "amplifier", int8(1)))))))
	give("chorus_fruit", "consumable", c("on_consume_effects", effects(c("type", "minecraft:teleport_randomly"))))
	give("chorus_fruit", "use_cooldown", c("seconds", float32(1)))
	give("milk_bucket", "consumable", c("animation", "drink", "on_consume_effects", effects(c("type", "minecraft:clear_all_effects"))))
	give("milk_bucket", "use_remainder", c("id", "minecraft:bucket", "count", int32(1)))
	give("potion", "consumable", c("animation", "drink"))
	give("potion", "use_remainder", c("id", "minecraft:glass_bottle", "count", int32(1)))
	give("ender_pearl", "use_cooldown", c("seconds", float32(1)))
	give("shield", "blocks_attacks", c("block_delay_seconds", float32(0.25), "item_damage", c("threshold", float32(3), "base", float32(1), "factor", float32(1)),
		"bypassed_by", "#minecraft:bypasses_shield", "block_sound", "minecraft:item.shield.block", "disabled_sound", "minecraft:item.shield.break"))
	give("totem_of_undying", "death_protection", c("death_effects", effects(c("type", "minecraft:clear_all_effects"),
		c("type", "minecraft:apply_effects", "effects", effects(c("id", "minecraft:absorption", "duration", int32(100), "amplifier", int8(1)))))))
}

// passable are the blocks with a shape that beings walk into all the same.
var passable = []string{"honey_block", "scaffolding", "snow", "ladder"}

// New builds the version. Its numbers are those of the real blocks, items and beings of the same names.
func New() *registry.Data {
	d := &registry.Data{
		Version: registry.Version{Name: "test", Protocol: 779, Data: 5141},
		Reg:     map[key.Key]*registry.Registry{}, Tags: map[key.Key]map[key.Key][]registry.ID{},
		Enums:     map[string][]string{"Pose": {"STANDING", "FALL_FLYING", "SLEEPING", "SWIMMING", "SPIN_ATTACK", "CROUCHING", "LONG_JUMPING", "DYING"}, "DyeColor": dyes},
		Fluids:    []registry.FluidState{{}},
		Shapes:    [][]geom.AABB{nil},
		StateBits: 15, BiomeSize: 4096, BiomeBits: 1,
		EntityEvents: map[string]registry.EntityEvent{
			"DEATH": {Number: 3}, "POOF": {Number: 60}, "DROWN_PARTICLES": {Number: 67}, "IN_LOVE_HEARTS": {Number: 18}, "VILLAGER_HAPPY": {Number: 14},
			"VILLAGER_ANGRY": {Number: 13}, "EAT_GRASS": {Number: 10}, "TELEPORT": {Number: 46}, "USE_ITEM_COMPLETE": {Number: 9}, "KINETIC_HIT": {Number: 2}, "PROTECTED_FROM_DEATH": {Number: 35}, "ARMORSTAND_WOBBLE": {Number: 32}, "FIREWORKS_EXPLODE": {Number: 17}, "MAINHAND_BREAK": {Number: 47}, "FISHING_ROD_REEL_IN": {Number: 31},
		},
	}
	register(d, "fluid", "empty", "water", "lava")
	addBlocks(d)
	addAttributes(d)
	addDamage(d)
	addEffects(d)
	addBeings(d)
	addItems(d)
	register(d, "sound_event", "item.armor.equip_generic", "entity.mooshroom.milk", "entity.player.hurt", "entity.player.hurt_on_fire", "entity.player.hurt_drown", "entity.player.death", "entity.player.levelup",
		"entity.player.big_fall", "entity.player.small_fall", "entity.generic.extinguish_fire",
		"item.crossbow.loading_start", "item.crossbow.loading_middle", "item.crossbow.loading_end", "item.crossbow.hit", "entity.arrow.hit")
	register(d, "particle_type", "damage_indicator", "sweep_attack")
	register(d, "worldgen/biome", "plains", "desert")
	d.Reg["minecraft:worldgen/biome"].Values = []*nbt.Compound{
		nbt.NewCompound().PutBool("has_precipitation", true).Put("temperature", float32(0.8)), nbt.NewCompound().Put("temperature", float32(2)),
	}
	register(d, "painting_variant", "alban", "pool", "match", "pointer", "earth")
	for _, size := range [][2]int32{{1, 1}, {2, 1}, {2, 2}, {4, 4}, {2, 2}} {
		r := d.Reg["minecraft:painting_variant"]
		r.Values = append(r.Values, nbt.NewCompound().Put("width", size[0]).Put("height", size[1]))
	}
	tag(d, "painting_variant", "placeable", "alban", "pool", "match", "pointer")
	register(d, "villager_type", "desert", "plains")
	register(d, "villager_profession", "farmer", "nitwit", "none")
	register(d, "point_of_interest_type", "farmer", "home", "meeting")
	tag(d, "point_of_interest_type", "acquirable_job_site", "farmer")
	tag(d, "point_of_interest_type", "village", "farmer", "home", "meeting")
	d.Interests = make([][]registry.State, 3)
	for s := range d.States {
		b := d.BlockOf(registry.State(s))
		part, _ := b.Value(registry.State(s), "part")
		if b.Key == "minecraft:composter" {
			d.Interests[0] = append(d.Interests[0], registry.State(s))
		} else if b.Class == "BedBlock" && part == "head" {
			d.Interests[1] = append(d.Interests[1], registry.State(s))
		}
	}
	register(d, "dimension_type", "overworld", "the_nether")
	d.Reg["minecraft:dimension_type"].Values = []*nbt.Compound{
		nbt.NewCompound(), nbt.NewCompound().PutBool("has_fixed_time", true),
	}
	d.Files = func(path string) ([]byte, bool) {
		doc, ok := documents[path]
		return []byte(doc), ok
	}
	d.Dir = func(string) []string { return nil }
	return d
}

// documents are files of the version.
var documents = map[string]string{
	"data/minecraft/dimension_type/overworld.json":  `{"timelines": ["minecraft:day"]}`,
	"data/minecraft/dimension_type/the_nether.json": `{"attributes": {"minecraft:gameplay/fast_lava": true}}`,
	"data/minecraft/timeline/day.json": `{"period_ticks": 24000, "tracks": {
		"minecraft:gameplay/monsters_burn": {"modifier": "or", "keyframes": [{"ticks": 12542, "value": false}, {"ticks": 23460, "value": true}]},
		"minecraft:gameplay/sky_light_level": {"modifier": "multiply", "keyframes": [{"ticks": 0, "value": 1}, {"ticks": 12000, "value": 1}, {"ticks": 13600, "value": 0.2666667}, {"ticks": 22400, "value": 0.2666667}]}}}`,
}

func register(d *registry.Data, name string, entries ...string) {
	r := &registry.Registry{Name: key.MC(name), ByKey: map[key.Key]registry.ID{}}
	for i, e := range entries {
		r.Keys = append(r.Keys, key.MC(e))
		r.ByKey[key.MC(e)] = registry.ID(i)
	}
	d.Reg[r.Name] = r
}

func tag(d *registry.Data, name, tag string, entries ...string) {
	k := key.MC(name)
	if d.Tags[k] == nil {
		d.Tags[k] = map[key.Key][]registry.ID{}
	}
	var ids []registry.ID
	for _, e := range entries {
		ids = append(ids, d.ID(k, key.MC(e)))
	}
	slices.Sort(ids)
	d.Tags[k][key.MC(tag)] = ids
}

func addBlocks(d *registry.Data) {
	var names []string
	for i, b := range list {
		names = append(names, b.name)
		r := registry.Block{
			Key: key.MC(b.name), Class: b.class, First: registry.State(len(d.States)), Item: registry.None, Entity: registry.None,
			Friction: 0.6, Speed: 1, Jump: 1, FallDamage: 1, Props: slices.Clone(b.props),
		}
		count := 1
		for k := len(r.Props) - 1; k >= 0; k-- {
			r.Props[k].Stride = int32(count)
			count *= len(r.Props[k].Values)
		}
		r.Default = r.First
		if b.change != nil {
			b.change(&r)
		}
		for n := range count {
			v := values{}
			for k := range r.Props {
				v[r.Props[k].Name] = r.Props[k].Values[r.Index(r.First+registry.State(n), k)]
			}
			info := registry.StateInfo{Block: registry.ID(i), Flags: b.flags}
			if b.name != "lava" && (b.shape == nil || slices.Contains(passable, b.name)) {
				info.Flags |= registry.PathLand
			}
			info.SpawnRule = 1
			if b.flags&registry.FullCollision != 0 {
				info.SpawnRule = 0
			}
			if b.shape != nil {
				d.Shapes = append(d.Shapes, b.shape(v))
				info.Collision = uint16(len(d.Shapes) - 1)
				if s := d.Shapes[info.Collision]; len(s) == 1 && s[0] == cube {
					info.Sturdy = 1<<18 - 1
				}
			}
			if b.fluid != nil {
				d.Fluids = append(d.Fluids, b.fluid(v))
				info.Fluid = uint16(len(d.Fluids) - 1)
				info.Heightmaps = 1<<world.WorldSurface | 1<<world.MotionBlocking | 1<<world.MotionBlockingNoLeaves
			} else if info.Collision != 0 {
				info.Heightmaps = 1<<world.WorldSurface | 1<<world.OceanFloor | 1<<world.MotionBlocking | 1<<world.MotionBlockingNoLeaves
			}
			d.States = append(d.States, info)
		}
		d.Blocks = append(d.Blocks, r)
	}
	register(d, "block", names...)
	tag(d, "fluid", "water", "water")
	tag(d, "fluid", "lava", "lava")
	tag(d, "block", "fences", "oak_fence")
	tag(d, "block", "walls", "cobblestone_wall")
	tag(d, "block", "suppresses_bounce") // what is known since 26.2
	tag(d, "block", "climbable", "ladder", "scaffolding")
	tag(d, "block", "leaves", "oak_leaves")
	tag(d, "block", "animals_spawnable_on", "grass_block")
	tag(d, "block", "enderman_holdable", "dirt", "grass_block")
	tag(d, "block", "edible_for_sheep", "short_grass")
	tag(d, "block", "rails", "rail", "powered_rail", "activator_rail")
	tag(d, "block", "wooden_doors", "oak_door")
}

// ofFew are the attributes that only players or some mobs have.
var ofFew = []key.Key{"minecraft:attack_damage", "minecraft:attack_speed", "minecraft:block_interaction_range", "minecraft:entity_interaction_range", "minecraft:follow_range", "minecraft:tempt_range"}

func addAttributes(d *registry.Data) {
	var names []string
	for _, a := range []struct {
		name                string
		fallback, low, high float64
	}{
		{"armor", 0, 0, 30}, {"armor_toughness", 0, 0, 20}, {"attack_damage", 2, 0, 2048}, {"attack_knockback", 0, 0, 5}, {"attack_speed", 4, 0, 1024},
		{"block_interaction_range", 4.5, 0, 64}, {"entity_interaction_range", 3, 0, 64}, {"fall_damage_multiplier", 1, 0, 100}, {"follow_range", 32, 0, 2048},
		{"gravity", 0.08, -1, 1}, {"jump_strength", float64(float32(0.42)), 0, 32}, {"knockback_resistance", 0, -2, 1}, {"max_absorption", 0, 0, 2048},
		{"max_health", 20, 1, 1024}, {"movement_speed", 0.7, 0, 1024}, {"oxygen_bonus", 0, 0, 1024}, {"safe_fall_distance", 3, -1024, 1024},
		{"spawn_reinforcements", 0, 0, 1}, {"step_height", 0.6, 0, 10}, {"tempt_range", 10, 0, 2048},
	} {
		names = append(names, a.name)
		hidden := a.name == "attack_damage" || a.name == "knockback_resistance" || a.name == "spawn_reinforcements"
		d.Attributes = append(d.Attributes, registry.Attribute{Default: a.fallback, Min: a.low, Max: a.high, Synced: !hidden})
	}
	register(d, "attribute", names...)
}

func addDamage(d *registry.Data) {
	names := []string{"cactus", "drown", "fall", "generic_kill", "in_fire", "in_wall", "lava", "mob_attack", "on_fire", "out_of_world", "player_attack", "starve", "stalagmite", "sweet_berry_bush", "hot_floor", "campfire",
		"cramming", "arrow", "mob_projectile", "thrown", "explosion", "ender_pearl", "magic", "indirect_magic", "wither", "player_explosion", "generic"}
	register(d, "damage_type", names...)
	r := d.Reg["minecraft:damage_type"]
	for _, name := range names {
		c := nbt.NewCompound().Put("message_id", name).Put("exhaustion", float32(0.1)).Put("scaling", "when_caused_by_living_non_player")
		switch name {
		case "fall":
			c.Put("exhaustion", float32(0)).Put("death_message_type", "fall_variants")
		case "on_fire", "drown", "starve", "in_wall", "out_of_world":
			c.Put("exhaustion", float32(0))
		case "lava", "in_fire":
			c.Put("effects", "burning")
		}
		r.Values = append(r.Values, c)
	}
	const kind = "damage_type"
	tag(d, kind, "is_fire", "in_fire", "on_fire", "lava", "hot_floor", "campfire")
	tag(d, kind, "is_fall", "fall", "stalagmite")
	tag(d, kind, "is_drowning", "drown")
	tag(d, kind, "bypasses_armor", "on_fire", "in_wall", "drown", "starve", "fall", "out_of_world", "generic_kill", "stalagmite", "magic", "indirect_magic", "wither", "generic")
	tag(d, kind, "bypasses_resistance", "out_of_world", "generic_kill")
	tag(d, kind, "always_most_significant_fall", "out_of_world")
	tag(d, kind, "bypasses_effects", "starve")
	tag(d, kind, "bypasses_invulnerability", "out_of_world", "generic_kill")
	tag(d, kind, "bypasses_cooldown", "generic_kill")
	tag(d, kind, "panic_causes", "cactus", "hot_floor", "in_fire", "lava", "on_fire", "mob_attack", "player_attack", "arrow")
	tag(d, kind, "no_impact", "drown")
	tag(d, kind, "is_explosion", "explosion", "player_explosion")
	tag(d, kind, "burns_armor_stands", "on_fire")
	tag(d, kind, "ignites_armor_stands", "in_fire", "campfire")
	tag(d, kind, "can_break_armor_stand", "player_attack", "player_explosion")
	tag(d, kind, "always_kills_armor_stands", "arrow")
	tag(d, kind, "no_impact", "drown")
	tag(d, kind, "no_knockback", "in_fire", "on_fire", "lava", "hot_floor", "in_wall", "drown", "starve", "cactus", "fall", "out_of_world", "generic_kill", "sweet_berry_bush", "stalagmite", "campfire", "explosion", "player_explosion")
}

func addEffects(d *registry.Data) {
	attribute := func(name string) registry.ID { return d.ID("minecraft:attribute", key.MC(name)) }
	var names []string
	for _, x := range []struct {
		name    string
		rhythms []int32
		boost   string
		amount  float64
		op      uint8
	}{
		{name: "speed", boost: "movement_speed", amount: 0.2, op: 2}, {name: "slowness", boost: "movement_speed", amount: -0.15, op: 2},
		{name: "haste", boost: "attack_speed", amount: 0.1, op: 2}, {name: "strength", boost: "attack_damage", amount: 3}, {name: "weakness", boost: "attack_damage", amount: -4},
		{name: "instant_health", rhythms: []int32{1}}, {name: "instant_damage", rhythms: []int32{1}}, {name: "jump_boost", boost: "safe_fall_distance", amount: 1},
		{name: "regeneration", rhythms: []int32{50, 25, 12}}, {name: "resistance"}, {name: "fire_resistance"}, {name: "water_breathing"}, {name: "invisibility"},
		{name: "hunger", rhythms: []int32{1}}, {name: "poison", rhythms: []int32{25, 12, 6}}, {name: "wither", rhythms: []int32{40, 20, 10}},
		{name: "health_boost", boost: "max_health", amount: 4}, {name: "absorption", rhythms: []int32{1}, boost: "max_absorption", amount: 4},
		{name: "saturation", rhythms: []int32{1}}, {name: "glowing"}, {name: "levitation"}, {name: "slow_falling"},
	} {
		names = append(names, x.name)
		e := registry.EffectType{Rhythms: x.rhythms, Color: 0x123456, Sound: registry.None}
		e.Instant = strings.HasPrefix(x.name, "instant") || x.name == "saturation"
		if x.boost != "" {
			e.Boosts = []registry.EffectBoost{{Attribute: attribute(x.boost), Key: key.MC("effect." + x.name), Amount: x.amount, Op: x.op}}
		}
		d.Effects = append(d.Effects, e)
	}
	register(d, "mob_effect", names...)
	effect := func(name string) registry.ID { return d.ID("minecraft:mob_effect", key.MC(name)) }
	register(d, "potion", "water", "swiftness", "strong_healing", "harming")
	d.Potions = [][]registry.PotionEffect{
		nil, {{Effect: effect("speed"), Ticks: 3600, Visible: true, Icon: true}}, {{Effect: effect("instant_health"), Level: 1, Ticks: 1, Visible: true, Icon: true}},
		{{Effect: effect("instant_damage"), Ticks: 1, Visible: true, Icon: true}},
	}
}

// being is a type that is no player.
type being struct {
	name                                      string
	classes                                   string // from its own to the one below Mob
	width, height, eye                        float32
	babyWidth, babyHeight, babyEye            float32
	health, speed, sight, damage, jump, armor float64
	monster                                   bool
	fields                                    []registry.MetaField
}

func field(class, name string) registry.MetaField {
	return registry.MetaField{Class: class, Name: name}
}

var beings = []being{
	{name: "chicken", classes: "Chicken Animal AgeableMob", width: 0.4, height: 0.7, eye: 0.644, babyWidth: 0.2, babyHeight: 0.35, babyEye: 0.322, health: 4, speed: 0.25, sight: 16},
	{name: "cow", classes: "Cow AbstractCow Animal AgeableMob", width: 0.9, height: 1.4, eye: 1.3, babyWidth: 0.45, babyHeight: 0.7, babyEye: 0.65, health: 10, speed: 0.2, sight: 16},
	{name: "creeper", classes: "Creeper Monster", width: 0.6, height: 1.7, eye: 1.445, speed: 0.25, sight: 16, monster: true, fields: []registry.MetaField{
		field("Creeper", "DATA_SWELL_DIR"), field("Creeper", "DATA_IS_POWERED"), field("Creeper", "DATA_IS_IGNITED"),
	}},
	{name: "enderman", classes: "Enderman Monster", width: 0.6, height: 2.9, eye: 2.55, health: 40, speed: 0.3, sight: 64, damage: 7, monster: true, fields: []registry.MetaField{
		field("Enderman", "DATA_CARRY_STATE"), field("Enderman", "DATA_CREEPY"), field("Enderman", "DATA_STARED_AT"),
	}},
	{name: "horse", classes: "Horse AbstractHorse Animal AgeableMob", width: 1.4, height: 1.6, eye: 1.52, babyWidth: 0.7, babyHeight: 0.8, babyEye: 0.76, health: 53, speed: 0.225, sight: 16, fields: []registry.MetaField{
		field("AbstractHorse", "DATA_ID_FLAGS"), field("Horse", "DATA_ID_TYPE_VARIANT"),
	}},
	{name: "pig", classes: "Pig Animal AgeableMob", width: 0.9, height: 0.9, eye: 0.765, babyWidth: 0.45, babyHeight: 0.45, babyEye: 0.38, health: 10, speed: 0.25, sight: 16},
	{name: "sheep", classes: "Sheep Animal AgeableMob", width: 0.9, height: 1.3, eye: 1.235, babyWidth: 0.45, babyHeight: 0.65, babyEye: 0.62, health: 8, speed: 0.23, sight: 16, fields: []registry.MetaField{field("Sheep", "DATA_WOOL_ID")}},
	{name: "skeleton", classes: "Skeleton AbstractSkeleton Monster", width: 0.6, height: 1.99, eye: 1.74, speed: 0.25, sight: 16, monster: true},
	{name: "slime", classes: "Slime AbstractCubeMob", width: 0.52, height: 0.52, eye: 0.325, speed: 0.7, sight: 16, monster: true, fields: []registry.MetaField{field("AbstractCubeMob", "ID_SIZE")}},
	{name: "spider", classes: "Spider Monster", width: 1.4, height: 0.9, eye: 0.65, health: 16, speed: 0.3, sight: 16, monster: true, fields: []registry.MetaField{field("Spider", "DATA_FLAGS_ID")}},
	{name: "villager", classes: "Villager AbstractVillager AgeableMob", width: 0.6, height: 1.95, eye: 1.62, babyWidth: 0.3, babyHeight: 0.98, babyEye: 0.81, speed: 0.5, sight: 48, fields: []registry.MetaField{field("AbstractVillager", "DATA_UNHAPPY_COUNTER"), field("Villager", "DATA_VILLAGER_DATA")}},
	{name: "zombie", classes: "Zombie Monster", width: 0.6, height: 1.95, eye: 1.74, babyWidth: 0.3, babyHeight: 0.98, babyEye: 0.93, speed: 0.23, sight: 35, damage: 3, armor: 2, monster: true, fields: []registry.MetaField{field("Zombie", "DATA_BABY_ID")}},
}

// object is a type without a life of its own.
type object struct {
	name, classes string
	size, eye     float32
	fields        []registry.MetaField
}

var (
	arrowFields  = []registry.MetaField{field("AbstractArrow", "ID_FLAGS"), field("AbstractArrow", "PIERCE_LEVEL"), field("AbstractArrow", "IN_GROUND")}
	throwFields  = []registry.MetaField{field("ThrowableItemProjectile", "DATA_ITEM_STACK")}
	hullFields   = []registry.MetaField{field("VehicleEntity", "DATA_ID_HURT"), field("VehicleEntity", "DATA_ID_HURTDIR"), field("VehicleEntity", "DATA_ID_DAMAGE")}
	burnerFields = append(slices.Clone(hullFields), field("MinecartFurnace", "DATA_ID_FUEL"))
	ballFields   = []registry.MetaField{field("Fireball", "DATA_ITEM_STACK")}
	rocketFields = []registry.MetaField{field("FireworkRocketEntity", "DATA_ID_FIREWORKS_ITEM"), field("FireworkRocketEntity", "DATA_ATTACHED_TO_TARGET"), field("FireworkRocketEntity", "DATA_SHOT_AT_ANGLE")}
	boatFields   = append(slices.Clone(hullFields), field("AbstractBoat", "DATA_ID_PADDLE_LEFT"), field("AbstractBoat", "DATA_ID_PADDLE_RIGHT"), field("AbstractBoat", "DATA_ID_BUBBLE_TIME"))
	vehicles     = []object{
		{"minecart", "Minecart AbstractMinecart VehicleEntity", 0.98, 0.595, hullFields}, {"furnace_minecart", "MinecartFurnace AbstractMinecart VehicleEntity", 0.98, 0.595, burnerFields},
		{"hopper_minecart", "MinecartHopper AbstractMinecartContainer AbstractMinecart VehicleEntity", 0.98, 0.595, hullFields},
		{"tnt_minecart", "MinecartTNT AbstractMinecart VehicleEntity", 0.98, 0.595, hullFields},
		{"oak_chest_boat", "ChestBoat AbstractChestBoat AbstractBoat VehicleEntity", 1.375, 0.5625, boatFields},
		{"chest_minecart", "MinecartChest AbstractMinecartContainer AbstractMinecart VehicleEntity", 0.98, 0.595, hullFields},
		{"oak_boat", "Boat AbstractBoat VehicleEntity", 1.375, 0.5625, boatFields}, {"bamboo_raft", "Raft AbstractBoat VehicleEntity", 1.375, 0.5625, boatFields},
	}
	frameFields = []registry.MetaField{field("HangingEntity", "DATA_DIRECTION"), field("ItemFrame", "DATA_ITEM"), field("ItemFrame", "DATA_ROTATION")}
	ornaments   = []object{
		{"item_frame", "ItemFrame HangingEntity BlockAttachedEntity", 0.5, 0, frameFields}, {"glow_item_frame", "GlowItemFrame ItemFrame HangingEntity BlockAttachedEntity", 0.5, 0, frameFields},
		{"painting", "Painting HangingEntity BlockAttachedEntity", 0.5, 0, []registry.MetaField{field("HangingEntity", "DATA_DIRECTION"), field("Painting", "DATA_PAINTING_VARIANT_ID")}},
		{"leash_knot", "LeashFenceKnotEntity BlockAttachedEntity", 0.375, 0.0625, nil}, {"ominous_item_spawner", "OminousItemSpawner", 0.25, 0.2125, []registry.MetaField{field("OminousItemSpawner", "DATA_ITEM")}},
		{"interaction", "Interaction", 1, 0, []registry.MetaField{field("Interaction", "DATA_WIDTH_ID"), field("Interaction", "DATA_HEIGHT_ID"), field("Interaction", "DATA_RESPONSE_ID")}},
	}
	missiles = []object{
		{"arrow", "Arrow AbstractArrow", 0.5, 0.13, arrowFields}, {"spectral_arrow", "SpectralArrow AbstractArrow", 0.5, 0.13, arrowFields},
		{"egg", "ThrownEgg ThrowableItemProjectile", 0.25, 0.2125, throwFields}, {"ender_pearl", "ThrownEnderpearl ThrowableItemProjectile", 0.25, 0.2125, throwFields},
		{"snowball", "Snowball ThrowableItemProjectile", 0.25, 0.2125, throwFields}, {"splash_potion", "ThrownSplashPotion ThrowableItemProjectile", 0.25, 0.2125, throwFields},
		{"trident", "ThrownTrident AbstractArrow", 0.5, 0.13, arrowFields}, {"lingering_potion", "ThrownLingeringPotion ThrowableItemProjectile", 0.25, 0.2125, throwFields},
		{"firework_rocket", "FireworkRocketEntity", 0.25, 0.2125, rocketFields}, {"fireball", "LargeFireball Fireball AbstractHurtingProjectile", 1, 0.85, ballFields},
		{"small_fireball", "SmallFireball Fireball AbstractHurtingProjectile", 0.3125, 0.265, ballFields}, {"wind_charge", "WindCharge AbstractWindCharge AbstractHurtingProjectile", 0.3125, 0, nil},
		{"fishing_bobber", "FishingHook", 0.25, 0.2125, []registry.MetaField{field("FishingHook", "DATA_HOOKED_ENTITY"), field("FishingHook", "DATA_BITING")}},
	}
)

func addBeings(d *registry.Data) {
	names := []string{"area_effect_cloud", "armor_stand", "experience_orb", "item", "player"}
	for _, b := range beings {
		names = append(names, b.name)
	}
	for _, m := range slices.Concat(missiles, vehicles, ornaments) {
		names = append(names, m.name)
	}
	slices.Sort(names)
	register(d, "entity_type", names...)
	d.Categories = []registry.Category{
		{Name: "monster", Cap: 70, Vanish: 128, Stay: 32}, {Name: "creature", Cap: 10, Friendly: true, Persistent: true, Vanish: 128, Stay: 32},
		{Name: "misc", Cap: -1, Friendly: true, Persistent: true, Vanish: 128, Stay: 32},
	}
	everything := []registry.MetaField{
		field("Entity", "DATA_SHARED_FLAGS_ID"), field("Entity", "DATA_AIR_SUPPLY_ID"), field("Entity", "DATA_CUSTOM_NAME"), field("Entity", "DATA_CUSTOM_NAME_VISIBLE"),
		field("Entity", "DATA_SILENT"), field("Entity", "DATA_NO_GRAVITY"), field("Entity", "DATA_POSE"), field("Entity", "DATA_TICKS_FROZEN"),
	}
	living := []registry.MetaField{
		field("LivingEntity", "DATA_LIVING_ENTITY_FLAGS"), field("LivingEntity", "DATA_HEALTH_ID"), field("LivingEntity", "DATA_EFFECT_PARTICLES"),
		field("LivingEntity", "DATA_EFFECT_AMBIENCE_ID"), field("LivingEntity", "DATA_ARROW_COUNT_ID"), field("LivingEntity", "DATA_STINGER_COUNT_ID"),
		field("LivingEntity", "SLEEPING_POS_ID"),
	}
	player := []registry.MetaField{
		field("Avatar", "DATA_PLAYER_MAIN_HAND"), field("Avatar", "DATA_PLAYER_MODE_CUSTOMISATION"), field("Player", "DATA_PLAYER_ABSORPTION_ID"), field("Player", "DATA_SCORE_ID"),
	}
	fields := func(parts ...[]registry.MetaField) []registry.MetaField {
		all := slices.Concat(parts...)
		for i := range all {
			all[i].Index = uint8(i)
		}
		return all
	}
	attribute := func(name string) registry.ID { return d.ID("minecraft:attribute", key.MC(name)) }
	d.Entities = make([]registry.EntityType, len(names))
	at := func(name string) *registry.EntityType {
		return &d.Entities[d.ID("minecraft:entity_type", key.MC(name))]
	}
	*at("experience_orb") = registry.EntityType{
		Key: "minecraft:experience_orb", Class: "ExperienceOrb", Width: 0.5, Height: 0.5, Eye: 0.425, Category: 2, Fields: fields(everything, []registry.MetaField{field("ExperienceOrb", "DATA_VALUE")}),
	}
	*at("item") = registry.EntityType{
		Key: "minecraft:item", Class: "ItemEntity", Width: 0.25, Height: 0.25, Eye: 0.2125, Category: 2, Fields: fields(everything, []registry.MetaField{field("ItemEntity", "DATA_ITEM")}),
	}
	*at("area_effect_cloud") = registry.EntityType{
		Key: "minecraft:area_effect_cloud", Class: "AreaEffectCloud", Width: 6, Height: 0.5, Category: 2, Summon: true,
		Fields: fields(everything, []registry.MetaField{field("AreaEffectCloud", "DATA_RADIUS"), field("AreaEffectCloud", "DATA_WAITING")}),
	}
	*at("player") = registry.EntityType{
		Key: "minecraft:player", Class: "Player", Width: 0.6, Height: 1.8, Eye: 1.62, Category: 2, Fields: fields(everything, living, player),
		Attributes: map[registry.ID]float64{attribute("attack_damage"): 1, attribute("movement_speed"): float64(float32(0.1))},
		Poses: []registry.Pose{
			{ID: 1, Width: 0.6, Height: 0.6, Eye: 0.4}, {ID: 2, Width: 0.2, Height: 0.2, Eye: 0.2}, {ID: 3, Width: 0.6, Height: 0.6, Eye: 0.4},
			{ID: 4, Width: 0.6, Height: 0.6, Eye: 0.4}, {ID: 5, Width: 0.6, Height: 1.5, Eye: 1.27}, {ID: 7, Width: 0.2, Height: 0.2, Eye: 1.62},
		},
	}
	pose := []registry.MetaField{field("ArmorStand", "DATA_CLIENT_FLAGS")}
	for _, part := range []string{"HEAD", "BODY", "LEFT_ARM", "RIGHT_ARM", "LEFT_LEG", "RIGHT_LEG"} {
		pose = append(pose, field("ArmorStand", "DATA_"+part+"_POSE"))
	}
	*at("armor_stand") = registry.EntityType{
		Key: "minecraft:armor_stand", Class: "ArmorStand", Classes: []string{"ArmorStand", "LivingEntity", "Entity"}, Width: 0.5, Height: 1.975, Eye: 1.7775, Category: 2, Summon: true,
		Fields: fields(everything, living, pose), Attributes: map[registry.ID]float64{attribute("max_health"): 20},
	}
	for _, o := range ornaments {
		classes := append(strings.Fields(o.classes), "Entity")
		*at(o.name) = registry.EntityType{
			Key: key.MC(o.name), Class: classes[0], Classes: classes, Width: o.size, Height: 0.5, Eye: o.eye, Category: 2, Summon: true, Fields: fields(everything, o.fields),
		}
	}
	for _, m := range missiles {
		classes := append(strings.Fields(m.classes), "Projectile", "Entity")
		*at(m.name) = registry.EntityType{
			Key: key.MC(m.name), Class: classes[0], Classes: classes, Width: m.size, Height: m.size, Eye: m.eye, Category: 2, Summon: true, Fields: fields(everything, m.fields),
		}
	}
	for _, v := range vehicles {
		classes := append(strings.Fields(v.classes), "Entity")
		t := registry.EntityType{Key: key.MC(v.name), Class: classes[0], Classes: classes, Width: v.size, Height: 0.5625, Eye: v.eye, Category: 2, Summon: true, Fields: fields(everything, v.fields)}
		if strings.HasSuffix(v.name, "minecart") {
			t.Height, t.Seats = 0.7, []geom.Vec3{{Y: 0.1875}}
		}
		*at(v.name) = t
	}
	for _, b := range beings {
		classes := append(strings.Fields(b.classes), "PathfinderMob", "Mob", "LivingEntity", "Entity")
		mob := []registry.MetaField{field("Mob", "DATA_MOB_FLAGS_ID")}
		if slices.Contains(classes, "AgeableMob") {
			mob = append(mob, field("AgeableMob", "DATA_BABY_ID"), field("AgeableMob", "AGE_LOCKED"))
		}
		t := registry.EntityType{
			Key: key.MC(b.name), Class: classes[0], Classes: classes, Width: b.width, Height: b.height, Eye: b.eye, Category: 1, Summon: true,
			Placement: "on_ground", SpawnsFar: !b.monster, Loot: key.MC("entities/" + b.name), Fields: fields(everything, living, mob, b.fields),
			Attributes: map[registry.ID]float64{attribute("max_health"): max(b.health, 1), attribute("movement_speed"): float64(float32(b.speed)), attribute("follow_range"): b.sight},
			Poses:      []registry.Pose{{ID: 7, Width: b.width, Height: b.height, Eye: b.eye}},
		}
		if b.health == 0 {
			t.Attributes[attribute("max_health")] = 20
		}
		if b.damage > 0 {
			t.Attributes[attribute("attack_damage")] = b.damage
		}
		if b.armor > 0 {
			t.Attributes[attribute("armor")] = b.armor
		}
		if b.monster {
			t.Category = 0
		}
		if b.babyWidth > 0 {
			t.Poses = append(t.Poses, registry.Pose{Baby: true, Width: b.babyWidth, Height: b.babyHeight, Eye: b.babyEye})
		}
		*at(b.name) = t
	}
	for i := range d.Entities {
		if t := &d.Entities[i]; t.Attributes != nil {
			for id, a := range d.Attributes {
				if _, ok := t.Attributes[registry.ID(id)]; !ok && (t.Class == "Player" && d.Reg["minecraft:attribute"].Keys[id] != "minecraft:tempt_range" || !slices.Contains(ofFew, d.Reg["minecraft:attribute"].Keys[id])) {
					t.Attributes[registry.ID(id)] = a.Default
				}
			}
		}
	}
	tag(d, "entity_type", "redirectable_projectile", "fireball", "wind_charge")
	tag(d, "entity_type", "burn_in_daylight", "zombie", "skeleton")
	tag(d, "entity_type", "fall_damage_immune", "chicken")
	tag(d, "entity_type", "immune_to_freezing", "zombie", "skeleton")
	// Everything appears on full blocks and nothing on others.
	d.Spawns = [][]registry.ID{nil, {}}
	for i := range d.Entities {
		d.Entities[i].Peaceful = d.Entities[i].Category != 0
		d.Spawns[0] = append(d.Spawns[0], registry.ID(i))
	}
}

var dyes = []string{"WHITE", "ORANGE", "MAGENTA", "LIGHT_BLUE", "YELLOW", "LIME", "PINK", "GRAY", "LIGHT_GRAY", "CYAN", "PURPLE", "BLUE", "BROWN", "GREEN", "RED", "BLACK"}

func addItems(d *registry.Data) {
	register(d, "data_component_type", "attribute_modifiers", "custom_name", "damage_resistant", "glider", "food", "consumable", "use_remainder", "use_cooldown", "blocks_attacks",
		"weapon", "equippable", "death_protection", "potion_contents", "charged_projectiles", "damage", "fireworks",
		"entity_data", "painting/variant", "map_id")
	names := []string{
		"air", "stone", "egg", "iron_chestplate", "netherite_ingot", "leather_boots", "elytra", "wheat", "wheat_seeds", "carrot", "shears", "red_dye", "bucket", "milk_bucket",
		"name_tag", "bow", "arrow", "iron_sword", "iron_shovel", "flint_and_steel", "cow_spawn_egg", "white_wool", "snowball", "ender_pearl", "minecart", "oak_boat", "emerald", "bread",
		"crossbow", "trident", "shield", "totem_of_undying", "potion", "splash_potion", "lingering_potion", "tipped_arrow", "glass_bottle", "iron_axe", "golden_apple", "chorus_fruit", "iron_boots",
		"item_frame", "glow_item_frame", "painting", "armor_stand", "lead", "filled_map",
		"firework_rocket", "fire_charge", "wind_charge", "coal", "chest_minecart", "hopper_minecart", "furnace_minecart", "tnt_minecart", "oak_chest_boat",
		"fishing_rod",
	}
	register(d, "item", names...)
	for _, name := range names {
		it := registry.Item{Key: key.MC(name), Block: registry.None, Remainder: registry.None, Entity: registry.None, Dye: registry.None}
		switch name {
		case "red_dye":
			it.Dye = registry.ID(slices.Index(dyes, "RED"))
		case "cow_spawn_egg":
			it.Entity = d.ID("minecraft:entity_type", "minecraft:cow")
		case "item_frame", "glow_item_frame", "painting":
			it.Entity = d.ID("minecraft:entity_type", key.MC(name))
		}
		d.Items = append(d.Items, it)
	}
	tag(d, "item", "cow_food", "wheat")
	tag(d, "item", "sheep_food", "wheat")
	tag(d, "item", "pig_food", "carrot")
	tag(d, "item", "chicken_food", "wheat_seeds")
	tag(d, "item", "furnace_minecart_fuel", "coal")
	tag(d, "item", "swords", "iron_sword")
	tag(d, "item", "arrows", "arrow", "tipped_arrow")
	tag(d, "item", "creeper_igniters", "flint_and_steel")
	// Armor 6 and toughness 1 on the chest, in network form.
	id := "\x1aminecraft:armor.chestplate"
	armor := byte(d.ID("minecraft:attribute", "minecraft:armor"))
	toughness := byte(d.ID("minecraft:attribute", "minecraft:armor_toughness"))
	wire := slices.Concat([]byte{2, armor}, []byte(id), []byte{0x40, 0x18, 0, 0, 0, 0, 0, 0, 0, 6, 0}, []byte{toughness}, []byte(id), []byte{0x3F, 0xF0, 0, 0, 0, 0, 0, 0, 0, 6, 0})
	d.Items[3].Components = []registry.Component{{Type: 0, Wire: wire}}
	d.Items[4].Components = []registry.Component{{Type: 2, Wire: []byte("\x00\x11minecraft:is_fire")}}
	d.Items[6].Components = []registry.Component{{Type: 3}}
	addUses(d)
}
