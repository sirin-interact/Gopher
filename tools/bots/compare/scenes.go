package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

type scene struct {
	name string
	play func(*stage)
}

// rules keep away what would happen by chance.
var rules = []string{"gamerule spawn_mobs false", "gamerule advance_time false", "gamerule advance_weather false", "time set midnight",
	"weather clear", "difficulty normal", "gamerule random_tick_speed 0", "gamerule mob_griefing true", "gamerule spawn_wandering_traders false",
	"gamerule respawn_radius 0", "setworldspawn 0 -60 0"}

// still is a monster that stays where it is.
const still = `{attributes:[{id:"movement_speed",base:0d},{id:"follow_range",base:1d}],Silent:1b}`

var scenes = slices.Concat(joining, falling, fighting, duels, shooting, mining, eating, effects, working, wiring, flowing, growing, storing, talking, dying, breeding)

// health lists how the health of the player changed.
func (s *stage) health() string {
	var list []string
	last := ""
	for _, e := range s.seen("set_health") {
		if h := fmt.Sprintf("%.2f", e.number(0)); h != last {
			list, last = append(list, h), h
		}
	}
	return strings.Join(list, " ")
}

// lost sums up what the player lost in the first blow.
func (s *stage) lost(ticks int) float64 {
	e, ok := s.until(ticks, "set_health", func(e event) bool { return e.number(0) < 20 })
	if !ok {
		return 0
	}
	return 20 - e.number(0)
}

const healthField = "9:3:" // of the entity data of everything that lives

// healthOf returns the last health that the server told about an entity.
func (s *stage) healthOf(id int32) float64 {
	health := math.NaN()
	for _, e := range about(id, s.seen("set_entity_data")) {
		for _, w := range e.words {
			if v, ok := strings.CutPrefix(w, healthField); ok {
				fmt.Sscan(v, &health)
			}
		}
	}
	return health
}

// push is the first velocity that an entity was given after the mark.
func (s *stage) push(id int32) (flat, up float64) {
	for _, e := range about(id, s.seen("set_entity_motion", "add_entity_motion")) {
		if e.number(1) != 0 || e.number(3) != 0 {
			return math.Hypot(e.number(1), e.number(3)), e.number(2)
		}
	}
	return math.NaN(), math.NaN()
}

// beside are packets about what others do meanwhile, and those that only repeat the login or what a client starts with.
var beside = []string{"level_particles", "sound", "sound_entity", "level_event", "add_entity", "remove_entities", "set_entity_data", "set_entity_motion", "update_attributes",
	"move_entity_pos", "move_entity_rot", "move_entity_pos_rot", "entity_position_sync", "rotate_head", "entity_event", "damage_event", "hurt_animation", "animate", "set_equipment",
	"take_item_entity", "block_update", "section_blocks_update", "block_entity_data", "block_event", "block_destruction", "explode", "system_chat", "player_chat", "container_set_slot",
	"ticking_state", "ticking_step", "set_simulation_distance", "set_chunk_cache_radius", "post_effects", "boss_event", "set_title_text"}

var joining = []scene{
	{"join sequence", func(s *stage) {
		// The stage has just joined for the first scene only, so a second player joins.
		other, err := openAs(s, s.lane+100)
		s.must(err)
		defer other.Close()
		var names []string
		for _, e := range other.seen() {
			if !slices.Contains(names, e.packet) && !slices.Contains(beside, e.packet) {
				names = append(names, e.packet)
			}
		}
		slices.Sort(names)
		s.text("packets", strings.Join(names, " "))
		for _, packet := range []string{"login", "change_difficulty", "player_abilities", "set_held_slot", "set_health", "set_experience", "set_default_spawn_position", "initialize_border", "server_data"} {
			words := other.last(packet).words
			s.text(packet, strings.Join(words[min(len(words), skipOf[packet]):], " "))
		}
	}},
}

var skipOf = map[string]int{"login": 1} // the id of the player

func openAs(s *stage, lane int) (*stage, error) {
	return open(s.ctx, s.data, s.game, s.address, lane)
}

// fall drops the player from a height and tells what it cost.
func fall(height float64, prepare ...string) func(*stage) {
	return func(s *stage) {
		s.do(prepare...)
		s.wait(2)
		s.mark()
		s.do(fmt.Sprintf("tp @s $8.5,%g,8.5", height))
		s.number("damage", s.lost(80), 0)
		s.wait(5)
		var sounds []string
		for _, e := range s.seen("sound") {
			if strings.Contains(e.words[0], "fall") || strings.Contains(e.words[0], "hurt") {
				sounds = append(sounds, e.words[0])
			}
		}
		for _, e := range s.seen("damage_event") {
			sounds = append(sounds, e.words[1])
		}
		s.text("told", strings.Join(sounds, " "))
		s.number("height", s.Position().Y-ground, 0.05)
	}
}

func fallWith(armor string) func(*stage) {
	return func(s *stage) {
		s.wear(armor)
		fall(16)(s)
	}
}

// hold puts an item into the hand.
func (s *stage) hold(item string) {
	s.do("clear @s", "give @s "+item)
	s.within(func() bool { return s.Held().Count > 0 }, "no "+item)
}

func (s *stage) wear(armor string) {
	s.hold(armor)
	s.must(s.Use())
	s.within(func() bool { return s.Held().Count == 0 }, armor+" does not fit")
}

const platform = "fill $6,0,6 $10,0,10 "

var falling = []scene{
	{"fall 3 blocks", fall(3.2)},
	{"fall 4 blocks", fall(4)},
	{"fall 10 blocks", fall(10)},
	{"fall 15 blocks", fall(15.7)},
	{"fall on hay", fall(16, platform+"hay_block")},
	{"fall on slime", fall(16, platform+"slime_block")},
	{"fall on honey", fall(16, platform+"honey_block")},
	{"fall on a bed", fall(16, platform+"red_bed")},
	{"fall on powder snow", fall(12, platform+"powder_snow")},
	{"fall on farmland", fall(8, platform+"farmland")},
	{"fall into water", fall(16, platform+"stone", "fill $5,0,5 $11,1,11 stone hollow", platform+"water")},
	{"fall into a cobweb", fall(16, platform+"cobweb")},
	{"fall through a ladder", fall(16, "setblock $8,0,9 stone", "setblock $8,0,8 ladder[facing=north]")},
	{"fall on stalagmite", fall(8, platform+"pointed_dripstone[vertical_direction=up]")},
	{"fall with feather falling", fallWith("diamond_boots[enchantments={feather_falling:4}]")},
	{"fall with protection", fallWith("diamond_chestplate[enchantments={protection:4}]")},
	{"fall with slow falling", fall(8, "effect give @s slow_falling 30")},
	{"fall with jump boost", fall(8, "effect give @s jump_boost 30 2")},
	{"fall in creative", fall(16, "gamemode creative")},
}
