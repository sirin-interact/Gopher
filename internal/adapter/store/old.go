package store

import (
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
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

// valuesOfOthers has the data of plugins of the dimensions that share the level.dat of the overworld, below their names. The first versions
// of Gopher kept those of all worlds there.
const valuesOfOthers = "GopherBukkitValues"

// levelOf returns the part of level.dat that has moved data of a dimension.
func (l *Level) levelOf(dim, name key.Key) *nbt.Compound {
	level := l.levels[l.layout.level(dim, name)]
	if l.sharesValues(dim, name) {
		level, _ = level.Compound(valuesOfOthers)
		level, _ = level.Compound(string(dim))
	}
	return level
}

func (l *Level) sharesValues(dim, name key.Key) bool {
	return name == container && dim != overworld && l.layout.old && l.layout.level(dim, name) == l.o.Dir
}

// settleValues gives each dimension the data of plugins that the first versions of Gopher kept for it in the level.dat of the overworld.
func (l *Level) settleValues(dims []*world.Dimension) error {
	main := l.levels[l.o.Dir].Clone()
	others, _ := main.Compound(valuesOfOthers)
	settled := false
	for _, d := range dims {
		from := main
		if d.Key != overworld {
			from, _ = others.Compound(string(d.Key))
		} else if l.layout.old {
			continue // that is the place
		}
		old, _ := from.Compound("BukkitValues")
		if old == nil || l.sharesValues(d.Key, container) {
			continue
		}
		now, err := l.saved(d.Key, container)
		if err != nil {
			return err
		}
		if now = now.Clone(); now == nil {
			now = nbt.NewCompound()
		}
		for name, v := range old.All() {
			if !now.Has(name) {
				now.Put(name, v)
			}
		}
		if err := l.putSaved(d.Key, container, now); err != nil {
			return err
		}
		from.Delete("BukkitValues")
		settled = true
	}
	if !settled {
		return nil
	}
	return l.writeLevel(l.o.Dir, main)
}

// noFight is what level.dat has while nobody has met the dragon. Paper reports an error for each world without it.
var noFight = nbt.NewCompound().PutBool("NeedsStateScanning", true).PutBool("DragonKilled", false).PutBool("PreviouslyKilled", false)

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
		if !ok || nbt.Equal(inner, noFight) {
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

const (
	border      = key.Key("minecraft:world_border")
	inLevel     = "world_border" // what Minecraft's own upgrade makes of the border that level.dat had up to 1.21.8
	netherScale = 8
	perSecond   = 20
	perTick     = 50 // milliseconds
)

// oldBorder returns the border of level.dat, for a dimension without a file. In vanilla worlds that of the overworld counts for all of them.
func (l *Level) oldBorder(dim key.Key) *nbt.Compound {
	dir := l.layout.level(dim, border)
	old, ok := l.levels[dir].Compound(inLevel)
	if !ok {
		return nil
	}
	c := old.Clone()
	if dim == nether && dir == l.layout.dir {
		for _, name := range []string{"center_x", "center_z"} {
			if v, ok := c.Float64(name); ok {
				c.Put(name, v/netherScale)
			}
		}
	}
	if v, ok := c.Int32("warning_time"); ok {
		c.Put("warning_time", v*perSecond)
	}
	if v, ok := c.Int64("lerp_time"); ok {
		c.Put("lerp_time", v/perTick)
	}
	return c
}

// dropOldBorder is for a border that has a file now. Minecraft would prefer the one in level.dat.
func (l *Level) dropOldBorder(dim key.Key) error {
	dir := l.layout.level(dim, border)
	if dim != overworld && dir == l.layout.dir || !l.levels[dir].Has(inLevel) {
		return nil
	}
	level := l.levels[dir].Clone()
	level.Delete(inLevel)
	return l.writeLevel(dir, level)
}

// movedKeys are the entries of level.dat that only PutSaved changes.
func movedKeys() []string {
	keys := []string{"DayTime", "ScheduledEvents", inLevel, valuesOfOthers}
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
