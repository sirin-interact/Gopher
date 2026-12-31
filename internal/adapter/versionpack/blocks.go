package versionpack

import (
	"encoding/json"
	"maps"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var stateFlags = map[string]registry.StateFlag{
	"air":                   registry.Air,
	"replaceable":           registry.Replaceable,
	"solid":                 registry.Solid,
	"can_occlude":           registry.Occludes,
	"requires_tool":         registry.NeedsTool,
	"random_ticks":          registry.TicksRandomly,
	"suffocating":           registry.Suffocates,
	"redstone_conductor":    registry.Conducts,
	"outline_offset":        registry.OutlineOffset,
	"collision_offset":      registry.CollisionOffset,
	"context_collision":     registry.ContextCollision,
	"shape_light_occlusion": registry.ShapesLight,
	"skylight_down":         registry.PassesSkyLight,
	"solid_render":          registry.SolidRender,
	"ignited_by_lava":       registry.IgnitedByLava,
	"liquid":                registry.Liquid,
	"signal_source":         registry.SignalSource,
	"analog_output":         registry.AnalogOutput,
	"large_collision":       registry.LargeCollision,
	"full_collision":        registry.FullCollision,
	"path_land":             registry.PathLand,
	"path_water":            registry.PathWater,
	"path_air":              registry.PathAir,
	"respawnable":           registry.RespawnInside,
	"context_outline":       registry.ContextOutline,
	"fluid_random_ticks":    registry.FluidTicksRandomly,
}

func (s *static) readShapes() {
	t := s.table("shape")
	boxes := t.float64Lists("boxes")
	all := make([]geom.AABB, len(boxes.items)/6)
	for i := range all {
		b := boxes.items[6*i:]
		all[i] = geom.AABB{Min: geom.Vec3{X: b[0], Y: b[1], Z: b[2]}, Max: geom.Vec3{X: b[3], Y: b[4], Z: b[5]}}
	}
	s.data.Shapes = make([][]geom.AABB, t.rows)
	for i := range s.data.Shapes {
		from, to := boxes.starts[i], boxes.starts[i+1]
		if from%6 != 0 || to%6 != 0 {
			s.problems.addf("shape.boxes: shape %d is not a list of boxes", i)
			return
		}
		s.data.Shapes[i] = all[from/6 : to/6 : to/6]
	}
}

func (s *static) readProperties() []registry.Property {
	t := s.table("property")
	names, values := t.strings("name"), t.stringLists("values")
	out := make([]registry.Property, t.rows)
	for i := range out {
		out[i] = registry.Property{Name: names[i], Values: values.at(i)}
		if len(out[i].Values) == 0 {
			s.problems.addf("property %s has no values", names[i])
		}
	}
	return out
}

func (s *static) readBlocks() {
	properties := s.readProperties()
	t := s.table("block")
	keys := s.mirrors(t)
	first, count, defaults := integers[registry.State](t, "first_state"), integers[uint32](t, "state_count"), integers[registry.State](t, "default_state")
	props, classes, extra, loot := t.idLists("properties", len(properties)), t.stringLists("classes"), t.strings("extra"), t.strings("loot_table")
	items, entities := t.ids("item", s.entries("item")), t.optionalIDs("block_entity", s.entries("block_entity_type"))
	resistance, friction, speed := t.float32s("explosion_resistance"), t.float32s("friction"), t.float32s("speed_factor")
	jump, bounce, fall := t.float32s("jump_factor"), t.float32s("bounce_restitution"), t.float32s("fall_distance_reduction")
	fallDamage := t.float32s("fall_damage_multiplier")
	xpMin, xpMax := integers[int32](t, "xp_min"), integers[int32](t, "xp_max")
	offset, offsetXZ, offsetY := integers[uint8](t, "offset"), t.float32s("max_offset_xz"), t.float32s("max_offset_y")
	ignite, burn, dynamic := integers[uint8](t, "ignite_odds"), integers[uint8](t, "burn_odds"), t.bools("dynamic_shape")
	states := s.table("state").rows
	if states > maxStates {
		s.problems.addf("table state has %d rows, at most %d are supported", states, maxStates)
	}
	if len(s.problems) > 0 {
		return
	}

	parsed := map[string]map[string]any{"": nil}
	next := registry.State(0)
	s.data.Blocks = make([]registry.Block, t.rows)
	for i := range s.data.Blocks {
		if _, ok := parsed[extra[i]]; !ok {
			var v map[string]any
			if err := json.Unmarshal([]byte(extra[i]), &v); err != nil {
				s.problems.addf("block.extra of %s: %w", keys[i], err)
			}
			parsed[extra[i]] = v
		}
		b := &s.data.Blocks[i]
		*b = registry.Block{
			Key: keys[i], Extra: parsed[extra[i]], First: first[i], Default: defaults[i], Props: strides(properties, props.at(i)),
			Item: items[i], Entity: entities[i], Loot: key.Full(loot[i]),
			Resistance: resistance[i], Friction: friction[i], Speed: speed[i], Jump: jump[i], Bounce: bounce[i], FallReduction: fall[i], FallDamage: fallDamage[i],
			XPMin: xpMin[i], XPMax: xpMax[i], Offset: offset[i], MaxOffsetXZ: offsetXZ[i], MaxOffsetY: offsetY[i],
			IgniteOdds: ignite[i], BurnOdds: burn[i], DynamicShape: dynamic[i],
		}
		if b.Item == 0 {
			b.Item = registry.None
		}
		if c := classes.at(i); len(c) > 0 {
			b.Class = c[0]
		} else {
			s.problems.addf("block.classes: %s has no class", b.Key)
		}
		end := b.First + registry.State(count[i])
		if b.First != next || end <= b.First || int(end) > states || b.Default < b.First || b.Default >= end {
			s.problems.addf("block %s: states %d to %d with default %d do not fit, want them to start at %d", b.Key, b.First, end, b.Default, next)
			return
		}
		if n := b.Count(); len(b.Props) != len(props.at(i)) || n != registry.State(count[i]) {
			s.problems.addf("block %s: properties do not give %d states", b.Key, count[i])
		}
		next = end
	}
	if int(next) != states {
		s.problems.addf("blocks have %d states, table state has %d rows", next, states)
	}
}

// strides returns nil when the properties give more states than any version may have.
func strides(all []registry.Property, ids []registry.ID) []registry.Property {
	if len(ids) == 0 {
		return nil
	}
	out := make([]registry.Property, len(ids))
	stride := 1
	for k, id := range slices.Backward(ids) {
		out[k] = all[id]
		out[k].Stride = int32(stride)
		if stride *= len(out[k].Values); stride > maxStates {
			return nil
		}
	}
	return out
}

func (s *static) readFlagNames() [32]registry.StateFlag {
	t := s.table("state_flag")
	missing := maps.Clone(stateFlags)
	var out [32]registry.StateFlag
	for i, name := range t.strings("name") {
		if i < len(out) {
			out[i] = stateFlags[name]
			delete(missing, name)
		}
	}
	if !t.absent {
		for _, name := range slices.Sorted(maps.Keys(missing)) {
			s.problems.addf("state_flag has no %s", name)
		}
	}
	return out
}

func (s *static) readStates() {
	s.readFluids()
	flagNames := s.readFlagNames()
	t := s.table("state")
	flags, hardness, sturdy := integers[uint32](t, "flags"), t.float32s("destroy_speed"), integers[uint32](t, "sturdy")
	heightmaps := t.bytesOf("heightmaps")
	light, dampening, push := t.bytesOf("light"), t.bytesOf("dampening"), t.bytesOf("push")
	mapColor, instrument := t.bytesOf("map_color"), t.bytesOf("instrument")
	shapes := len(s.data.Shapes)
	collision, outline, occlusion := t.rowsOf("collision", shapes), t.rowsOf("outline", shapes), t.rowsOf("occlusion", shapes)
	support, interact, view := t.rowsOf("support", shapes), t.rowsOf("interaction", shapes), t.rowsOf("visual", shapes)
	fluid, sound, spawn := t.rowsOf("fluid", len(s.data.Fluids)), t.rowsOf("sound", len(s.data.Sounds)), t.rowsOf("spawn_rule", len(s.data.Spawns))
	turns := registry.Turns{Clockwise: t.rowsOf("rotate_cw90", t.rows), LeftRight: t.rowsOf("mirror_lr", t.rows), FrontBack: t.rowsOf("mirror_fb", t.rows)}
	if len(s.problems) > 0 {
		return
	}
	s.data.Turns = turns
	s.data.StateBits = indexBits(t.rows)
	s.data.States = make([]registry.StateInfo, t.rows)
	for i := range s.data.States {
		var mask registry.StateFlag
		for rest := flags[i]; rest != 0; rest &= rest - 1 {
			mask |= flagNames[bits.TrailingZeros32(rest)]
		}
		s.data.States[i] = registry.StateInfo{
			Flags:    mask,
			Hardness: hardness[i], Light: light[i], Dampening: dampening[i], Push: push[i], MapColor: mapColor[i], Instrument: instrument[i], Heightmaps: heightmaps[i],
			Collision: collision[i], Outline: outline[i], Occlusion: occlusion[i], Support: support[i], Interact: interact[i], View: view[i],
			Sturdy: sturdy[i], Fluid: fluid[i], Sound: sound[i], SpawnRule: spawn[i],
		}
	}
	for id := range s.data.Blocks {
		b := &s.data.Blocks[id]
		for state := b.First; state < b.First+b.Count(); state++ {
			s.data.States[state].Block = registry.ID(id)
		}
	}
}

func (s *static) readFluids() {
	t := s.table("fluid_state")
	fluid, amount, source, falling := t.ids("fluid", s.entries("fluid")), integers[uint8](t, "amount"), t.bools("source"), t.bools("falling")
	height, block := t.float32s("height"), t.ids("block_state", s.table("state").rows)
	s.data.Fluids = make([]registry.FluidState, t.rows)
	for i := range s.data.Fluids {
		s.data.Fluids[i] = registry.FluidState{Fluid: fluid[i], Amount: amount[i], Source: source[i], Falling: falling[i], Height: height[i], Block: registry.State(block[i])}
	}
}
