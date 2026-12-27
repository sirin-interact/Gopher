package store

import (
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Up to 1.21.11 level.dat holds what has files of its own since 26.1. Everything outside of this file uses the new form.

type pair struct{ old, new string }

type moved struct {
	inside string // the compound that holds it, "" for level.dat itself
	keys   []pair // of that compound, all others are left alone
}

var movedData = map[key.Key]moved{
	genSettings:                    {"WorldGenSettings", []pair{{"generate_features", "generate_structures"}}},
	container:                      {"BukkitValues", nil},
	"minecraft:game_rules":         {"game_rules", nil},
	"minecraft:custom_boss_events": {"CustomBossEvents", nil},
	"minecraft:ender_dragon_fight": {"DragonFight", []pair{
		{"DragonKilled", "dragon_killed"},
		{"PreviouslyKilled", "previously_killed"},
		{"NeedsStateScanning", "needs_state_scanning"},
		{"Gateways", "gateways"},
		{"Dragon", "dragon_uuid"},
		{"ExitPortalLocation", "exit_portal_location"},
	}},
	"minecraft:weather": {"", []pair{
		{"clearWeatherTime", "clear_weather_time"},
		{"rainTime", "rain_time"},
		{"raining", "raining"},
		{"thunderTime", "thunder_time"},
		{"thundering", "thundering"},
	}},
	"minecraft:wandering_trader": {"", []pair{
		{"WanderingTraderSpawnChance", "spawn_chance"},
		{"WanderingTraderSpawnDelay", "spawn_delay"},
	}},
	clocks:                       {},
	"minecraft:scheduled_events": {},
}

// fromLevel returns saved data in the new form, nil when level.dat has none.
func fromLevel(level *nbt.Compound, name key.Key) *nbt.Compound {
	switch name {
	case clocks:
		time, ok := level.Int64("DayTime")
		if !ok {
			return nil
		}
		return nbt.NewCompound().Put(string(overworld), nbt.NewCompound().Put("total_ticks", time))
	case "minecraft:scheduled_events":
		events, ok := level.List("ScheduledEvents")
		if !ok {
			return nil
		}
		return nbt.NewCompound().Put("events", renameEvents(events, false))
	}
	m := movedData[name]
	if m.inside != "" {
		inner, ok := level.Compound(m.inside)
		if !ok {
			return nil
		}
		return renamed(inner, m.keys, false)
	}
	out := nbt.NewCompound()
	for _, k := range m.keys {
		if v, ok := level.Get(k.old); ok {
			out.Put(k.new, nbt.Clone(v))
		}
	}
	if out.Len() == 0 {
		return nil
	}
	return out
}

func intoLevel(level *nbt.Compound, name key.Key, data *nbt.Compound) {
	switch name {
	case clocks:
		if clock, ok := data.Compound(string(overworld)); ok {
			time, _ := clock.Int64("total_ticks")
			level.Put("DayTime", time)
		}
		return
	case "minecraft:scheduled_events":
		if events, ok := data.List("events"); ok {
			level.Put("ScheduledEvents", renameEvents(events, true))
		}
		return
	}
	m := movedData[name]
	if m.inside != "" {
		level.Put(m.inside, renamed(data, m.keys, true))
		return
	}
	for _, k := range m.keys {
		if v, ok := data.Get(k.new); ok {
			level.Put(k.old, nbt.Clone(v))
		}
	}
}

// movedKeys are the entries of level.dat that only PutSaved changes.
func movedKeys() []string {
	keys := []string{"DayTime", "ScheduledEvents"}
	for _, m := range movedData {
		if m.inside != "" {
			keys = append(keys, m.inside)
			continue
		}
		for _, k := range m.keys {
			keys = append(keys, k.old)
		}
	}
	return keys
}

func renamed(c *nbt.Compound, keys []pair, back bool) *nbt.Compound {
	out := nbt.NewCompound()
	for name, v := range c.All() {
		for _, k := range keys {
			if back && name == k.new {
				name = k.old
				break
			}
			if !back && name == k.old {
				name = k.new
				break
			}
		}
		out.Put(name, nbt.Clone(v))
	}
	return out
}

func renameEvents(events *nbt.List, back bool) *nbt.List {
	out := nbt.NewList(events.Kind)
	for _, v := range events.Items {
		event, ok := v.(*nbt.Compound)
		if !ok {
			continue
		}
		event = renamed(event, []pair{{"Name", "id"}, {"TriggerTime", "trigger_time"}, {"Callback", "callback"}}, back)
		for _, name := range []string{"Callback", "callback"} {
			if callback, ok := event.Compound(name); ok {
				event.Put(name, renamed(callback, []pair{{"Type", "type"}, {"Name", "id"}}, back))
			}
		}
		out.Append(event)
	}
	return out
}
