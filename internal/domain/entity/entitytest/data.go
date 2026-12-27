// Package entitytest has a small version and a small world for tests of everything that moves.
package entitytest

import (
	"slices"
	"strconv"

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

const solid = registry.Solid | registry.Occludes | registry.Suffocates | registry.FullCollision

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
	{name: "ladder", class: "LadderBlock"},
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
}

// New builds the version. Its numbers are those of the real blocks, items and beings of the same names.
func New() *registry.Data {
	d := &registry.Data{
		Version: registry.Version{Name: "test", Protocol: 779, Data: 5141},
		Reg:     map[key.Key]*registry.Registry{}, Tags: map[key.Key]map[key.Key][]registry.ID{},
		Enums:     map[string][]string{"Pose": {"STANDING", "FALL_FLYING", "SLEEPING", "SWIMMING", "SPIN_ATTACK", "CROUCHING", "LONG_JUMPING", "DYING"}},
		Fluids:    []registry.FluidState{{}},
		Shapes:    [][]geom.AABB{nil},
		StateBits: 15, BiomeSize: 4096, BiomeBits: 1,
		EntityEvents: map[string]registry.EntityEvent{"DEATH": {Number: 3}, "POOF": {Number: 60}, "DROWN_PARTICLES": {Number: 67}},
	}
	register(d, "fluid", "empty", "water", "lava")
	addBlocks(d)
	addAttributes(d)
	addDamage(d)
	addBeings(d)
	addItems(d)
	register(d, "sound_event", "entity.player.hurt", "entity.player.hurt_on_fire", "entity.player.hurt_drown", "entity.player.death", "entity.player.levelup",
		"entity.player.big_fall", "entity.player.small_fall", "entity.generic.extinguish_fire")
	register(d, "dimension_type", "overworld", "the_nether")
	d.Reg["minecraft:dimension_type"].Values = []*nbt.Compound{
		nbt.NewCompound(), nbt.NewCompound().Put("attributes", nbt.NewCompound().PutBool("minecraft:gameplay/fast_lava", true)),
	}
	return d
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
	tag(d, "block", "climbable", "ladder", "scaffolding")
}

func addAttributes(d *registry.Data) {
	var names []string
	for _, a := range []struct {
		name                string
		fallback, low, high float64
	}{
		{"armor", 0, 0, 30}, {"armor_toughness", 0, 0, 20}, {"attack_damage", 2, 0, 2048}, {"block_interaction_range", 4.5, 0, 64},
		{"entity_interaction_range", 3, 0, 64}, {"fall_damage_multiplier", 1, 0, 100}, {"knockback_resistance", 0, -2, 1}, {"max_absorption", 0, 0, 2048},
		{"max_health", 20, 1, 1024}, {"movement_speed", 0.7, 0, 1024}, {"oxygen_bonus", 0, 0, 1024}, {"safe_fall_distance", 3, -1024, 1024},
	} {
		names = append(names, a.name)
		d.Attributes = append(d.Attributes, registry.Attribute{Default: a.fallback, Min: a.low, Max: a.high, Synced: a.name != "attack_damage" && a.name != "knockback_resistance"})
	}
	register(d, "attribute", names...)
}

func addDamage(d *registry.Data) {
	names := []string{"cactus", "drown", "fall", "generic_kill", "in_fire", "in_wall", "lava", "mob_attack", "on_fire", "out_of_world", "player_attack", "starve", "stalagmite", "sweet_berry_bush", "hot_floor", "campfire"}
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
	tag(d, kind, "bypasses_armor", "on_fire", "in_wall", "drown", "starve", "fall", "out_of_world", "generic_kill", "stalagmite")
	tag(d, kind, "bypasses_effects", "starve")
	tag(d, kind, "bypasses_invulnerability", "out_of_world", "generic_kill")
	tag(d, kind, "bypasses_cooldown", "generic_kill")
	tag(d, kind, "no_impact", "drown")
	tag(d, kind, "no_knockback", "in_fire", "on_fire", "lava", "hot_floor", "in_wall", "drown", "starve", "cactus", "fall", "out_of_world", "generic_kill", "sweet_berry_bush", "stalagmite", "campfire")
}

func addBeings(d *registry.Data) {
	register(d, "entity_type", "cow", "experience_orb", "item", "player")
	everything := []registry.MetaField{
		{Class: "Entity", Name: "DATA_SHARED_FLAGS_ID"}, {Class: "Entity", Name: "DATA_AIR_SUPPLY_ID"}, {Class: "Entity", Name: "DATA_CUSTOM_NAME"},
		{Class: "Entity", Name: "DATA_CUSTOM_NAME_VISIBLE"}, {Class: "Entity", Name: "DATA_SILENT"}, {Class: "Entity", Name: "DATA_NO_GRAVITY"},
		{Class: "Entity", Name: "DATA_POSE"}, {Class: "Entity", Name: "DATA_TICKS_FROZEN"},
	}
	living := []registry.MetaField{
		{Class: "LivingEntity", Name: "DATA_LIVING_ENTITY_FLAGS"}, {Class: "LivingEntity", Name: "DATA_HEALTH_ID"}, {Class: "LivingEntity", Name: "DATA_EFFECT_PARTICLES"},
		{Class: "LivingEntity", Name: "DATA_EFFECT_AMBIENCE_ID"}, {Class: "LivingEntity", Name: "DATA_ARROW_COUNT_ID"}, {Class: "LivingEntity", Name: "DATA_STINGER_COUNT_ID"},
		{Class: "LivingEntity", Name: "SLEEPING_POS_ID"},
	}
	player := []registry.MetaField{
		{Class: "Avatar", Name: "DATA_PLAYER_MAIN_HAND"}, {Class: "Avatar", Name: "DATA_PLAYER_MODE_CUSTOMISATION"},
		{Class: "Player", Name: "DATA_PLAYER_ABSORPTION_ID"}, {Class: "Player", Name: "DATA_SCORE_ID"},
	}
	fields := func(parts ...[]registry.MetaField) []registry.MetaField {
		all := slices.Concat(parts...)
		for i := range all {
			all[i].Index = uint8(i)
		}
		return all
	}
	d.Entities = []registry.EntityType{
		{Key: "minecraft:cow", Class: "Cow", Width: 0.9, Height: 1.4, Eye: 1.3, Fields: fields(everything, living), Summon: true},
		{Key: "minecraft:experience_orb", Class: "ExperienceOrb", Width: 0.5, Height: 0.5, Eye: 0.425, Fields: fields(everything, []registry.MetaField{{Class: "ExperienceOrb", Name: "DATA_VALUE"}})},
		{Key: "minecraft:item", Class: "ItemEntity", Width: 0.25, Height: 0.25, Eye: 0.2125, Fields: fields(everything, []registry.MetaField{{Class: "ItemEntity", Name: "DATA_ITEM"}})},
		{
			Key: "minecraft:player", Class: "Player", Width: 0.6, Height: 1.8, Eye: 1.62, Fields: fields(everything, living, player),
			Attributes: map[registry.ID]float64{d.ID("minecraft:attribute", "minecraft:attack_damage"): 1, d.ID("minecraft:attribute", "minecraft:movement_speed"): float64(float32(0.1))},
			Poses: []registry.Pose{
				{ID: 1, Width: 0.6, Height: 0.6, Eye: 0.4}, {ID: 2, Width: 0.2, Height: 0.2, Eye: 0.2}, {ID: 3, Width: 0.6, Height: 0.6, Eye: 0.4},
				{ID: 4, Width: 0.6, Height: 0.6, Eye: 0.4}, {ID: 5, Width: 0.6, Height: 1.5, Eye: 1.27}, {ID: 7, Width: 0.2, Height: 0.2, Eye: 1.62},
			},
		},
	}
}

func addItems(d *registry.Data) {
	register(d, "data_component_type", "attribute_modifiers", "custom_name", "damage_resistant", "glider")
	names := []string{"air", "stone", "egg", "iron_chestplate", "netherite_ingot", "leather_boots", "elytra"}
	register(d, "item", names...)
	for _, name := range names {
		d.Items = append(d.Items, registry.Item{Key: key.MC(name), Block: registry.None, Remainder: registry.None, Entity: registry.None, Dye: registry.None})
	}
	// Armor 6 and toughness 1 on the chest, in network form.
	id := "\x1aminecraft:armor.chestplate"
	armor := byte(d.ID("minecraft:attribute", "minecraft:armor"))
	toughness := byte(d.ID("minecraft:attribute", "minecraft:armor_toughness"))
	wire := slices.Concat([]byte{2, armor}, []byte(id), []byte{0x40, 0x18, 0, 0, 0, 0, 0, 0, 0, 6, 0}, []byte{toughness}, []byte(id), []byte{0x3F, 0xF0, 0, 0, 0, 0, 0, 0, 0, 6, 0})
	d.Items[3].Components = []registry.Component{{Type: 0, Wire: wire}}
	d.Items[4].Components = []registry.Component{{Type: 2, Wire: []byte("\x00\x11minecraft:is_fire")}}
	d.Items[6].Components = []registry.Component{{Type: 3}}
}
