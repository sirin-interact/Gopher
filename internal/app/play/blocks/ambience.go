package blocks

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// attributes are those of the surroundings that blocks ask for.
type attributes struct {
	evaporates, fastLava, anchors, portals, burnsOut, blossoms, creaks, eggs, beds, straws, hives *ambience.Attribute

	still []bool // by dimension type, where the sun does not move
}

func (b *Blocks) findAttributes() {
	r := ambience.New(b.data)
	for name, to := range map[key.Key]**ambience.Attribute{
		"water_evaporates": &b.says.evaporates, "fast_lava": &b.says.fastLava, "respawn_anchor_works": &b.says.anchors, "nether_portal_spawns_piglin": &b.says.portals,
		"increased_fire_burnout": &b.says.burnsOut, "eyeblossom_open": &b.says.blossoms, "creaking_active": &b.says.creaks, "turtle_egg_hatch_chance": &b.says.eggs,
		"bed_rule": &b.says.beds, "straw_bed_rule": &b.says.straws, "bees_stay_in_hive": &b.says.hives,
	} {
		*to = r.Attribute("minecraft:gameplay/" + name)
	}
	if types := b.data.Reg["minecraft:dimension_type"]; types != nil {
		b.says.still = make([]bool, len(types.Keys))
		for i, about := range types.Values {
			if about != nil {
				b.says.still[i], _ = about.Bool("has_fixed_time")
			}
		}
	}
}

// sunMoves reports whether a level has days and nights. In the end a clock goes on, but the sun does not follow it.
func (l *level) sunMoves() bool {
	kind := int(l.Dim.Type)
	return kind < 0 || kind >= len(l.b.says.still) || !l.b.says.still[kind]
}

// scene is a place at the present time.
func (l *level) scene(p pos) ambience.Scene {
	x := ambience.Scene{Dimension: l.Dim.Type, Biome: registry.None, Clock: l.clock}
	if c := l.world.Column(p.Chunk()); c != nil && l.inside(p) {
		x.Biome = c.Biome(p.X, p.Y, p.Z)
	}
	if l.b.env.Sky.Raining(l.Level) {
		x.Rain = 1
	}
	if l.b.env.Sky.Thundering(l.Level) {
		x.Thunder = 1
	}
	return x
}

func (l *level) grants(a *ambience.Attribute, p pos) bool {
	x := l.scene(p)
	return a.Is(&x)
}

func (l *level) hot(p pos) bool { return l.grants(l.b.says.evaporates, p) }

// fastLava is the same everywhere in a dimension.
func (l *level) fastLava() bool {
	return l.b.says.fastLava.Is(&ambience.Scene{Dimension: l.Dim.Type, Biome: registry.None, Clock: l.clock})
}

// timeOf returns the time of a clock, which has the name of the level that shows it. Levels of the same type have one of their own.
func (l *level) timeOf(clock key.Key) int64 {
	for _, o := range l.b.levels {
		if o != nil && o.Dim.Key == clock && o.Dim.Type != l.Dim.Type {
			return l.b.env.Sky.DayTime(o.Level)
		}
	}
	return l.b.env.Sky.DayTime(l.Level)
}

func readBedRule(said any) BedRule {
	r := BedRule{Home: Always}
	about, ok := said.(map[string]any)
	if !ok {
		return r
	}
	times := map[string]BedTime{"always": Always, "when_dark": InTheDark, "never": Never}
	sleep, _ := about["can_sleep"].(string)
	home, _ := about["can_set_spawn"].(string)
	r.Sleep, r.Home = times[sleep], times[home]
	r.bursts = about["explodes"] == true || about["destroy_on_use"] == true
	r.Vanishes = about["destroy_on_leave"] == true
	if why := about["error_message"]; why != nil {
		text, _ := json.Marshal(why)
		r.Refusal = string(text)
	}
	return r
}
