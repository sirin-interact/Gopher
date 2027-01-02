package ambience

import (
	"encoding/json"
	"maps"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

type kind uint8

const (
	unknown kind = iota
	logical
	numeric
	other
)

type value struct {
	kind   kind
	on     bool
	number float64
	other  any
}

func (v value) plain() any {
	switch v.kind {
	case logical:
		return v.on
	case numeric:
		return v.number
	}
	return v.other
}

func valueOf(v any) value {
	switch v := v.(type) {
	case nil:
		return value{}
	case bool:
		return value{kind: logical, on: v}
	case float64:
		return value{kind: numeric, number: v}
	}
	return value{kind: other, other: v}
}

// trait is what holds for an attribute without any files.
type trait struct {
	value       value
	smooth      bool    // between two keyframes it has something in between
	least, most float64 // limits of a number, if they differ
	weather     func(v value, rain, thunder float64) value
}

const eggsCrackAlone = 775 // protocol since which turtle eggs crack without a day, too

// usual returns the attributes that have a value where nobody says anything.
func usual(protocol int32) map[key.Key]trait {
	eggs := 0.0
	if protocol >= eggsCrackAlone {
		eggs = 0.002
	}
	all := map[key.Key]trait{
		"minecraft:gameplay/sky_light_level":            {value: valueOf(15.0), smooth: true, most: 15, weather: dimmed},
		"minecraft:gameplay/bees_stay_in_hive":          {value: valueOf(false), weather: soaked},
		"minecraft:gameplay/cat_waking_up_gift_chance":  {value: valueOf(0.0), smooth: true, most: 1},
		"minecraft:gameplay/surface_slime_spawn_chance": {value: valueOf(0.0), smooth: true, most: 1},
		"minecraft:gameplay/turtle_egg_hatch_chance":    {value: valueOf(eggs), smooth: true, most: 1},
		"minecraft:gameplay/villager_activity":          {value: valueOf("minecraft:idle")},
		"minecraft:gameplay/baby_villager_activity":     {value: valueOf("minecraft:idle")},
		"minecraft:gameplay/eyeblossom_open":            {value: valueOf("default")},
		"minecraft:gameplay/bed_rule": {value: valueOf(map[string]any{
			"can_sleep": "when_dark", "can_set_spawn": "always", "error_message": map[string]any{"translate": "block.minecraft.bed.no_sleep"},
		})},
	}
	for name, on := range map[key.Key]bool{
		"can_pillager_patrol_spawn": true, "can_start_raid": true, "piglins_zombify": true,
		"creaking_active": false, "fast_lava": false, "increased_fire_burnout": false, "monsters_burn": false, "nether_portal_spawns_piglin": false,
		"respawn_anchor_works": false, "snow_golem_melts": false, "water_evaporates": false,
	} {
		all["minecraft:gameplay/"+name] = trait{value: valueOf(on)}
	}
	for name, usually := range map[key.Key]float64{
		"cloud_fog_end_distance": 2048, "cloud_height": 192.33, "fog_end_distance": 1024, "fog_start_distance": 0, "moon_angle": 0, "sky_fog_end_distance": 512,
		"sky_light_factor": 1, "star_angle": 0, "star_brightness": 0, "sun_angle": 0, "water_fog_end_distance": 96, "water_fog_start_distance": -8,
	} {
		all["minecraft:visual/"+name] = trait{value: valueOf(usually), smooth: true}
	}
	all["minecraft:audio/music_volume"] = trait{value: valueOf(1.0), most: 1}
	all["minecraft:audio/firefly_bush_sounds"] = trait{value: valueOf(false)}
	return all
}

// Switch reports whether an attribute is only on or off.
func Switch(protocol int32, name key.Key) bool {
	return usual(protocol)[key.Named(string(name))].value.kind == logical
}

const (
	dimmest     = 4.0 // light of the sky at night and in the worst weather
	rainDims    = 0.3125
	thunderDims = 0.52734375
)

// dimmed takes away what rain and thunder take of the light of the sky.
func dimmed(v value, rain, thunder float64) value {
	v.number = mixed(v.number, dimmest, rainDims*max(rain-thunder, 0))
	v.number = mixed(v.number, dimmest, thunderDims*thunder)
	return v
}

func soaked(v value, rain, _ float64) value {
	v.on = v.on || rain > 0
	return v
}

func mixed(a, b, share float64) float64 { return a + (b-a)*share }

// Darkness is what is missing of the light of the sky at a level of it.
func Darkness(level float64) uint8 { return uint8(min(max(15-float32(level), 0), 15)) }

// change is what a file makes of the value so far.
type change struct {
	said  bool
	how   string
	with  value
	share float64 // of the new value, for alpha_blend
}

func (t *trait) readChange(said json.RawMessage) change {
	var v any
	if json.Unmarshal(said, &v) != nil {
		return change{}
	}
	if m, ok := v.(map[string]any); ok {
		if how, ok := m["modifier"].(string); ok {
			return t.changeOf(how, m["argument"])
		}
	}
	return t.changeOf("override", v)
}

// changeOf returns a change that says nothing for a value that cannot be one of the attribute.
func (t *trait) changeOf(how string, with any) change {
	c := change{said: with != nil, how: how, share: 1}
	if how == "alpha_blend" {
		if m, ok := with.(map[string]any); ok {
			with = m["value"]
			if share, ok := m["alpha"].(float64); ok {
				c.share = share
			}
		}
	}
	c.with = valueOf(with)
	if k := t.value.kind; (k == logical || k == numeric) && c.with.kind != k {
		return change{}
	}
	return c
}

func (c *change) on(v value) value {
	switch {
	case !c.said:
		return v
	case c.with.kind == logical:
		return value{kind: logical, on: joined(v.on, c.how, c.with.on)}
	case c.with.kind == numeric:
		return value{kind: numeric, number: c.counted(v.number)}
	case c.how == "overlay":
		return value{kind: other, other: overlaid(v.other, c.with.other)}
	}
	return c.with
}

// overlaid puts the entries of each part of a value in the place of those of the same name below it.
func overlaid(below, above any) any {
	was, ok := below.(map[string]any)
	now, both := above.(map[string]any)
	if !ok || !both {
		return above
	}
	all := maps.Clone(was)
	for part, x := range now {
		old, ok := was[part].(map[string]any)
		entries, both := x.(map[string]any)
		if !ok || !both {
			all[part] = x
			continue
		}
		old = maps.Clone(old)
		maps.Copy(old, entries)
		all[part] = old
	}
	return all
}

func (c *change) counted(a float64) float64 {
	b := c.with.number
	switch c.how {
	case "add":
		return a + b
	case "subtract":
		return a - b
	case "multiply":
		return a * b
	case "minimum":
		return math.Min(a, b)
	case "maximum":
		return math.Max(a, b)
	case "alpha_blend":
		return mixed(a, b, c.share)
	}
	return b
}

func joined(a bool, how string, b bool) bool {
	switch how {
	case "and":
		return a && b
	case "nand":
		return !(a && b)
	case "or":
		return a || b
	case "nor":
		return !(a || b)
	case "xor":
		return a != b
	case "xnor":
		return a == b
	}
	return b
}
