package versionpack

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// readRules reads what items do to blocks and in workstations.
func (s *static) readRules() {
	items, sounds := s.entries("item"), s.entries("sound_event")
	s.readFuels(items)
	s.readBrewing(items)
	s.readDispense(items, sounds)
	s.readTransforms(sounds)
	s.readGameRules()
	s.readGameEvents()
	s.readEffects(sounds)
	s.readClimates()
	if s.tables["poi_type"] != nil {
		t := s.table("poi_type")
		s.mirrors(t)
		states := t.idLists("states", s.table("state").rows)
		for i := range t.rows {
			list := make([]registry.State, 0, len(states.at(i)))
			for _, id := range states.at(i) {
				list = append(list, registry.State(id))
			}
			s.data.Interests = append(s.data.Interests, list)
		}
	}
}

// climateAxes are in the order of registry.Climate.
var climateAxes = [...]string{"temperature", "humidity", "continentalness", "erosion", "depth", "weirdness"}

func (s *static) readClimates() {
	if s.tables["biome_parameter"] == nil {
		return
	}
	t := s.table("biome_parameter")
	preset, biome, offset := t.strings("preset"), t.ids("biome", s.entries("worldgen/biome")), integers[int32](t, "offset")
	list := make([]registry.Climate, t.rows)
	for i, axis := range climateAxes {
		low, high := integers[int32](t, axis+"_min"), integers[int32](t, axis+"_max")
		if len(s.problems) > 0 {
			return
		}
		for k := range list {
			list[k].Min[i], list[k].Max[i] = low[k], high[k]
		}
	}
	s.data.Climates = map[string][]registry.Climate{}
	for k := range list {
		list[k].Biome, list[k].Offset = biome[k], offset[k]
		s.data.Climates[preset[k]] = append(s.data.Climates[preset[k]], list[k])
	}
}

func (s *static) readEffects(sounds int) {
	t := s.table("mob_effect")
	s.mirrors(t)
	category, instant, color := t.strings("category"), t.bools("instant"), integers[int32](t, "color")
	rhythms, sound := t.integerLists("tick_period"), t.optionalIDs("sound_on_added", sounds)

	b := s.table("mob_effect_modifier")
	effect, attribute, id := b.ids("effect", t.rows), b.ids("attribute", s.entries("attribute")), b.strings("id")
	amount, op := b.float64s("amount"), integers[uint8](b, "operation")

	p := s.table("potion")
	s.mirrors(p)
	e := s.table("potion_effect")
	potion, given, level, ticks := e.ids("potion", p.rows), e.ids("effect", t.rows), integers[int32](e, "amplifier"), integers[int32](e, "duration")
	ambient, visible, icon := e.bools("ambient"), e.bools("visible"), e.bools("icon")
	if len(s.problems) > 0 {
		return
	}
	s.data.Effects = make([]registry.EffectType, t.rows)
	for i := range s.data.Effects {
		s.data.Effects[i] = registry.EffectType{Harmful: category[i] == "harmful", Instant: instant[i], Color: color[i], Rhythms: rhythms.at(i), Sound: sound[i]}
	}
	for i, id := range id {
		x := &s.data.Effects[effect[i]]
		x.Boosts = append(x.Boosts, registry.EffectBoost{Attribute: attribute[i], Key: toKey(id), Amount: amount[i], Op: op[i]})
	}
	s.data.Potions = make([][]registry.PotionEffect, p.rows)
	for i, to := range potion {
		s.data.Potions[to] = append(s.data.Potions[to], registry.PotionEffect{
			Effect: given[i], Level: level[i], Ticks: ticks[i], Ambient: ambient[i], Visible: visible[i], Icon: icon[i],
		})
	}
}

func (s *static) readGameRules() {
	t := s.table("game_rule")
	keys, kinds, features := s.mirrors(t), t.strings("type"), t.stringLists("features")
	usual, low, high := integers[int32](t, "default"), integers[int32](t, "min"), integers[int32](t, "max")
	if len(s.problems) > 0 {
		return
	}
	s.data.GameRules, s.ruled = make([]registry.GameRule, t.rows), make([][]key.Key, t.rows)
	for i, kind := range kinds {
		if kind != "boolean" && kind != "integer" {
			s.problems.addf("game_rule: %s has the unknown type %q", keys[i], kind)
		}
		s.data.GameRules[i] = registry.GameRule{Switch: kind == "boolean", Hidden: len(features.at(i)) > 0, Default: usual[i], Min: low[i], Max: high[i]}
		for _, name := range features.at(i) {
			s.ruled[i] = append(s.ruled[i], toKey(name))
		}
	}
}

// showRules lets owners have the game rules of the features that are on.
func (s *static) showRules() {
	for i, needs := range s.ruled {
		s.data.GameRules[i].Hidden = slices.ContainsFunc(needs, func(f key.Key) bool { return !slices.Contains(s.data.Features, f) })
	}
}

func (s *static) readGameEvents() {
	t := s.table("game_event")
	s.mirrors(t)
	radius, frequency := integers[int32](t, "radius"), integers[uint8](t, "vibration_frequency")
	if len(s.problems) > 0 {
		return
	}
	s.data.GameEvents = make([]registry.GameEvent, t.rows)
	for i := range s.data.GameEvents {
		s.data.GameEvents[i] = registry.GameEvent{Radius: radius[i], Frequency: frequency[i]}
	}
}

func (s *static) readFuels(items int) {
	t := s.table("fuel")
	item, ticks, fastTicks := t.ids("item", items), integers[int32](t, "ticks"), integers[int32](t, "ticks_fast")
	speed, fastSpeed := t.float32s("speed"), t.float32s("speed_fast")
	s.data.Fuels = make([]registry.Fuel, len(item))
	for i := range item {
		s.data.Fuels[i] = registry.Fuel{Item: item[i], Ticks: ticks[i], FastTicks: fastTicks[i], Speed: speed[i], FastSpeed: fastSpeed[i]}
	}
	ascending(t, "item", item)

	t = s.table("compostable")
	item, chance := t.ids("item", items), t.float32s("chance")
	s.data.Composts = make([]registry.Compost, len(item))
	for i := range item {
		s.data.Composts[i] = registry.Compost{Item: item[i], Chance: chance[i]}
	}
	ascending(t, "item", item)

	t = s.table("brewing_fuel")
	item, uses, speed := t.ids("item", items), integers[int32](t, "uses"), t.float32s("speed")
	s.data.BrewingFuels = make([]registry.BrewingFuel, len(item))
	for i := range item {
		s.data.BrewingFuels[i] = registry.BrewingFuel{Item: item[i], Uses: uses[i], Speed: speed[i]}
	}
	ascending(t, "item", item)
}

// ascending refuses rows that a binary search could not find. A missing column is reported already.
func ascending(t *table, name string, ids []registry.ID) {
	if _, ok := t.columns[name]; !ok {
		return
	}
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			t.pack.problems.addf("%s.%s: value %d is %d, which is not above the one before it", t.name, name, i, ids[i])
			return
		}
	}
}

func (s *static) readBrewing(items int) {
	t := s.table("brewing")
	potions := s.entries("potion")
	container, potion, reagent := t.ids("container", items), t.optionalIDs("potion", potions), t.ids("reagent", items)
	result, resultPotion := t.ids("result_container", items), t.optionalIDs("result_potion", potions)
	s.data.Brewing = make([]registry.Brewing, len(container))
	for i := range container {
		b := registry.Brewing{Container: container[i], Potion: potion[i], Reagent: reagent[i], Result: result[i], ResultPotion: resultPotion[i]}
		s.data.Brewing[i] = b
		if i == 0 || len(s.problems) > 0 {
			continue
		}
		a := s.data.Brewing[i-1]
		if cmp.Or(cmp.Compare(a.Container, b.Container), cmp.Compare(a.Potion, b.Potion), cmp.Compare(a.Reagent, b.Reagent)) >= 0 {
			s.problems.addf("brewing: row %d is not above the one before it", i)
		}
	}
}

func (s *static) readDispense(items, sounds int) {
	t := s.table("dispense")
	item, kinds, sound := t.ids("item", items), t.stringLists("kinds"), t.optionalIDs("sound", sounds)
	power, uncertainty, scale, offset := t.float32s("power"), t.float32s("uncertainty"), t.float32s("scale"), t.float32s("offset_y")
	ascending(t, "item", item)
	if len(item) != items && !t.absent {
		s.problems.addf("table dispense has %d rows, want one for each of %d items", len(item), items)
	}
	s.data.Dispense = make([]registry.Dispense, len(item))
	for i := range item {
		s.data.Dispense[i] = registry.Dispense{Kinds: kinds.at(i), Power: power[i], Uncertainty: uncertainty[i], Scale: scale[i], OffsetY: offset[i], Sound: sound[i]}
	}
}

func (s *static) readTransforms(sounds int) {
	t := s.table("block_transform_entry")
	tools, entries, kinds := t.strings("tool"), integers[uint32](t, "entry"), t.strings("type")
	sound, event, faces := t.optionalIDs("sound", sounds), integers[int32](t, "level_event"), integers[uint8](t, "disallowed_faces")
	loot, drop, neighbors := t.strings("loot_table"), t.strings("drop_strategy"), t.bools("update_from_neighbors")
	consume, damage := t.bools("consume_item"), integers[int32](t, "item_damage")

	c := s.table("block_transform")
	changeTools, changeEntries := c.strings("tool"), integers[uint32](c, "entry")
	from, to := c.ids("from", s.entries("block")), c.ids("to_state", s.table("state").rows)
	keep, air := c.bools("copy_properties"), c.bools("needs_air_above")
	if len(s.problems) > 0 {
		return
	}

	type entry struct {
		tool   string
		number uint32
	}
	rows, next := map[entry]int{}, map[string]uint32{}
	s.data.Transforms = make([]registry.Transform, t.rows)
	for i, tool := range tools {
		if entries[i] != next[tool] {
			s.problems.addf("block_transform_entry: row %d is entry %d of %s, want %d", i, entries[i], tool, next[tool])
		}
		next[tool]++
		rows[entry{tool, entries[i]}] = i
		s.data.Transforms[i] = registry.Transform{
			Tool: tool, BothHalves: kinds[i] == "copper_chest", UpdateNeighbors: neighbors[i], ForbiddenFaces: faces[i],
			Sound: sound[i], LevelEvent: registry.LevelEvent{Number: event[i]}, Loot: toKey(loot[i]), Drop: drop[i], ConsumesItem: consume[i], Damage: damage[i],
		}
		switch kinds[i] {
		case "default", "single_block", "copper_chest":
		default:
			s.problems.addf("block_transform_entry: %s has the unknown type %q", tool, kinds[i])
		}
	}
	for i := range from {
		row, ok := rows[entry{changeTools[i], changeEntries[i]}]
		if !ok {
			s.problems.addf("block_transform: row %d belongs to entry %d of %s, which does not exist", i, changeEntries[i], changeTools[i])
			return
		}
		changes := &s.data.Transforms[row].Changes
		if n := len(*changes); n > 0 && (*changes)[n-1].From >= from[i] {
			s.problems.addf("block_transform: row %d of %s is not in the order of blocks", i, changeTools[i])
			return
		}
		*changes = append(*changes, registry.BlockChange{From: from[i], To: registry.State(to[i]), KeepProperties: keep[i], NeedsAirAbove: air[i]})
	}
	for i := range s.data.Items {
		if tool := s.data.Items[i].Transformer; tool != "" && next[tool] == 0 {
			s.problems.addf("item.transformer: %s has %q, for which there are no transforms", s.data.Items[i].Key, tool)
		}
	}
}
