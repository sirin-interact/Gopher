package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// environmentRules are the attributes of the surroundings that beings ask for.
type environmentRules struct {
	fastLava, burns, hives, zombify, melts, patrols, slimes, gifts, villagers, children *ambience.Attribute

	still []bool // by dimension type, where it is never day nor night
}

func (s *Entities) findAttributes() {
	r := ambience.New(s.data)
	for name, to := range map[key.Key]**ambience.Attribute{
		"fast_lava": &s.says.fastLava, "monsters_burn": &s.says.burns, "bees_stay_in_hive": &s.says.hives, "piglins_zombify": &s.says.zombify,
		"snow_golem_melts": &s.says.melts, "can_pillager_patrol_spawn": &s.says.patrols, "surface_slime_spawn_chance": &s.says.slimes,
		"cat_waking_up_gift_chance": &s.says.gifts, "villager_activity": &s.says.villagers, "baby_villager_activity": &s.says.children,
	} {
		*to = r.Attribute("minecraft:gameplay/" + name)
	}
	if types := s.data.Reg["minecraft:dimension_type"]; types != nil {
		s.says.still = make([]bool, len(types.Keys))
		for i, about := range types.Values {
			if about != nil {
				s.says.still[i], _ = about.Bool("has_fixed_time")
			}
		}
	}
}

// scene is a place in the present tick.
func (r *room) scene(at geom.BlockPos) ambience.Scene {
	x := r.now
	x.Biome = r.Biome(at)
	return x
}

func (r *room) grants(a *ambience.Attribute, at geom.BlockPos) bool {
	x := r.scene(at)
	return a.Is(&x)
}

// sayings are the answers that are the same for all beings of a region, because no biome has a say in them. Each is asked for once.
type sayings struct {
	grants []saying
	duties [2]Duty // of grown villagers and of children
	knows  [2]bool
}

type saying struct {
	of *ambience.Attribute
	on bool
}

func (x *sayings) forget() { x.grants, x.knows = x.grants[:0], [2]bool{} }

// grants is room.grants for a thought.
func (t *thought) grants(a *ambience.Attribute) bool {
	w := t.w
	if w.every || !a.Everywhere() {
		return w.room.grants(a, blockAt(t.b.Pos))
	}
	for _, x := range w.said.grants {
		if x.of == a {
			return x.on
		}
	}
	on := a.Is(&w.room.now)
	w.said.grants = append(w.said.grants, saying{a, on})
	return on
}

// learnNow takes down what the surroundings are like in this tick.
func (r *room) learnNow(s *Entities) {
	r.now.Dimension, r.now.Biome, r.now.Rain, r.now.Thunder = r.Dim.Type, registry.None, 0, 0
	if s.env.Sky != nil {
		if s.env.Sky.Raining(r.Level) {
			r.now.Rain = 1
		}
		if s.env.Sky.Thundering(r.Level) {
			r.now.Thunder = 1
		}
	}
	r.fastLava = s.says.fastLava.Is(&r.now)
	r.sunny = r.darkness < sunset && (r.Dim.Type < 0 || int(r.Dim.Type) >= len(s.says.still) || !s.says.still[r.Dim.Type])
}

// busy returns what villagers do at this time of the day, without the name space of the game.
func (s *Entities) busy(r *room, e *entity.Entity) string {
	if s.env.Sky == nil {
		return ""
	}
	a := s.says.villagers
	if m, ok := e.Logic.(*Mob); ok && m.Baby() {
		a = s.says.children
	}
	x := r.scene(blockAt(e.Body.Pos))
	what, _ := a.Value(&x).(string)
	return strings.TrimPrefix(what, "minecraft:")
}

// restingAt reports whether it is the time of the day in which a villager does nothing.
func (s *Entities) restingAt(r *room, e *entity.Entity) bool { return s.busy(r, e) == "rest" }
