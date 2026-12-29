package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// hit strikes a monster and tells what it felt.
func hit(target, weapon string, rest int, prepare func(*stage)) func(*stage) {
	return func(s *stage) {
		if weapon != "" {
			s.hold(weapon)
		}
		s.do("summon " + target + " $8.5,0,10.5 " + still)
		s.wait(12)
		e := s.near(target)
		before := s.healthOf(e.ID)
		if prepare != nil {
			prepare(s)
		}
		s.wait(rest)
		s.mark()
		s.must(s.Attack(e.ID))
		s.wait(8)
		s.number("health before", before, 0)
		s.number("health", s.healthOf(e.ID), 0.01)
		s.text("told", s.told(e.ID))
		s.wait(25)
		after, _ := s.Entity(e.ID)
		s.number("moved", math.Hypot(s.x(after.Pos.X)-8.5, after.Pos.Z-10.5), 0.1)
		if held := s.Held(); weapon != "" {
			s.text("weapon", s.wearOf(weapon)+fmt.Sprint(" ", held.Count))
		}
	}
}

var wear = regexp.MustCompile(`:damage:\d+`)

// wearOf is the wear of the held item, as the last update of its slot told it.
func (s *stage) wearOf(string) string {
	word := ""
	for _, e := range s.seen("container_set_slot", "set_player_inventory") {
		word = e.words[len(e.words)-1]
	}
	if at := wear.FindString(word); at != "" { // components come in any order
		word = strings.Replace(word, at, "", 1) + at
	}
	return word
}

// told lists sounds, particles and signals about an entity, each once. Their order inside of a tick means nothing to a player.
func (s *stage) told(id int32) string {
	var list []string
	have := map[string]bool{}
	for _, e := range s.seen("sound", "entity_event", "animate", "swing_animation", "damage_event", "hurt_animation", "level_particles", "sound_entity", "level_event") {
		word := ""
		switch e.packet {
		case "sound", "sound_entity":
			word = e.words[0]
		case "level_particles":
			word = "particles"
		case "level_event":
			word = "event " + e.words[0]
		default:
			if e.words[0] != fmt.Sprint(id) {
				continue
			}
			word = e.packet
			if e.packet == "entity_event" || e.packet == "damage_event" {
				word += " " + e.words[1]
			}
		}
		if !have[word] {
			have[word] = true
			list = append(list, word)
		}
	}
	slices.Sort(list)
	return strings.Join(list, ", ")
}

const full = 30 // ticks until the slowest weapon is ready again

var fighting = []scene{
	{"hit with the hand", hit("zombie", "", full, nil)},
	{"hit with a wooden sword", hit("zombie", "wooden_sword", full, nil)},
	{"hit with a diamond sword", hit("zombie", "diamond_sword", full, nil)},
	{"hit with a netherite axe", hit("zombie", "netherite_axe", full, nil)},
	{"hit with a pickaxe", hit("zombie", "iron_pickaxe", full, nil)},
	{"hit with a trident", hit("zombie", "trident", full, nil)},
	{"hit with a mace", hit("zombie", "mace", full, nil)},
	{"hit a pig", hit("pig", "stone_sword", full, nil)},
	{"hit a villager", hit("villager", "stone_sword", full, nil)},
	{"hit an iron golem", hit("iron_golem", "iron_sword", full, nil)},
	{"hit with sharpness", hit("zombie", "diamond_sword[enchantments={sharpness:5}]", full, nil)},
	{"hit with smite", hit("zombie", "diamond_sword[enchantments={smite:3}]", full, nil)},
	{"hit with knockback", hit("zombie", "wooden_sword[enchantments={knockback:2}]", full, nil)},
	{"hit with fire aspect", hit("zombie", "wooden_sword[enchantments={fire_aspect:1}]", full, nil)},
	{"hit in haste", hit("zombie", "diamond_sword", 0, func(s *stage) {
		s.wait(full)
		s.must(s.Hold(1))
		s.wait(2)
		s.must(s.Hold(0))
		s.wait(3)
	})},
	{"hit with strength", hit("zombie", "diamond_sword", full, func(s *stage) { s.do("effect give @s strength 30 1") })},
	{"hit with weakness", hit("zombie", "diamond_sword", full, func(s *stage) { s.do("effect give @s weakness 30") })},
	{"hit in the fall", hit("zombie", "diamond_sword", full, func(s *stage) {
		s.wait(full)
		s.do("tp @s $8.5,2.5,8.5")
		s.wait(6)
	})},
	{"hit twice", func(s *stage) {
		s.hold("diamond_sword")
		s.do("summon zombie $8.5,0,10.5 " + still)
		s.wait(full)
		e := s.near("zombie")
		s.mark()
		s.must(s.Attack(e.ID))
		s.wait(4)
		s.must(s.Attack(e.ID))
		s.wait(5)
		s.number("after 4 ticks", s.healthOf(e.ID), 0.01)
		s.wait(4)
		s.must(s.Attack(e.ID))
		s.wait(5)
		s.number("after 13 ticks", s.healthOf(e.ID), 0.3)
	}},
	{"kill a zombie", func(s *stage) {
		s.hold("diamond_sword[enchantments={sharpness:255}]")
		s.do("summon zombie $8.5,0,10.5 " + still)
		s.wait(full)
		e := s.near("zombie")
		s.mark()
		s.must(s.Attack(e.ID))
		s.wait(40)
		s.text("told", s.told(e.ID))
		gone, ok := s.until(1, "remove_entities", func(g event) bool { return strings.Contains(strings.Join(g.words, " "), fmt.Sprint(e.ID)) })
		s.number("gone after", when(gone, ok), 2)
		s.number("experience", s.experience(), 0)
	}},
	{"zombie hits", mobHits("zombie", nil)},
	{"zombie hits iron armor", mobHits("zombie", func(s *stage) {
		for _, piece := range []string{"helmet", "chestplate", "leggings", "boots"} {
			s.wear("iron_" + piece)
		}
	})},
	{"spider hits", mobHits("spider", nil)},
	{"husk hits", mobHits("husk", nil)},
	{"skeleton shoots", mobHits("skeleton", nil)},
	{"creeper explodes", mobHits("creeper", nil)},
	{"wither skeleton hits", mobHits("wither_skeleton", nil)},
	{"cave spider hits", mobHits("cave_spider", nil)},
	{"tnt", func(s *stage) {
		s.do("setblock $8,0,14 tnt", "summon zombie $8.5,0,18.5 "+still, "setblock $5,0,14 glass", "setblock $11,0,14 obsidian")
		s.wait(12)
		e := s.near("zombie")
		s.mark()
		s.do("setblock $8,1,14 redstone_block")
		boom, ok := s.until(120, "explode", nil)
		s.number("fuse", when(boom, ok), 2)
		s.wait(10)
		s.number("health", s.healthOf(e.ID), 3)
		s.number("own health", float64(s.Health()), 3)
		s.text("glass", s.block(s.at(5, 0, 14)))
		s.text("obsidian", s.block(s.at(11, 0, 14)))
		s.text("under it", s.block(s.at(8, -1, 14)))
	}},
	{"fire", burn("fire")},
	{"lava", burn("lava")},
	{"magma", burn("magma_block")},
	{"cactus", burn("cactus")},
	{"campfire", burn("campfire")},
	{"sweet berries", burn("sweet_berry_bush[age=3]")},
	{"wither rose", burn("wither_rose")},
	{"drown", func(s *stage) {
		s.do("fill $6,0,6 $10,4,10 glass hollow", "fill $7,0,7 $9,3,9 water", "tp @s $8.5,0,8.5")
		s.mark()
		s.number("first damage", s.firstDamage(400), 8)
		s.wait(45)
		s.text("health", s.health())
	}},
	{"suffocate", func(s *stage) {
		s.mark()
		s.do("fill $7,0,7 $9,3,9 stone")
		s.number("first damage", s.firstDamage(60), 4)
		s.wait(30)
		s.text("health", s.health())
	}},
	{"void", func(s *stage) {
		s.do("gamemode creative")
		s.do("tp @s $8.5,-70,8.5", "gamemode survival")
		s.number("first damage", s.lost(80), 0)
		s.do("tp @s $8.5,0,8.5")
	}},
}

func when(e event, ok bool) float64 {
	if !ok {
		return math.NaN()
	}
	return e.tick()
}

func (s *stage) firstDamage(ticks int) float64 {
	return when(s.until(ticks, "set_health", func(e event) bool { return e.number(0) < 20 }))
}

// experience adds up what the player has got.
func (s *stage) experience() float64 {
	total := math.NaN()
	for _, e := range s.seen("set_experience") {
		total = e.number(2)
	}
	return total - s.points
}

// mobHits lets a monster come from some blocks away and waits for its first blow.
func mobHits(kind string, prepare func(*stage)) func(*stage) {
	return func(s *stage) {
		if prepare != nil {
			prepare(s)
		}
		s.mark()
		s.do("summon " + kind + " $8.5,0,13.5 {IsBaby:0b}")
		s.number("damage", s.lost(200), 0.01)
		s.wait(3)
		for _, e := range s.seen("damage_event") {
			s.text("damage type", e.words[1])
			break
		}
		for _, e := range s.seen("explode") { // carries the push itself
			s.number("explosion push", math.Hypot(e.number(6), e.number(8)), 0.05)
			return
		}
		self := ""
		for _, e := range s.seen("damage_event") {
			self = e.words[0]
		}
		for _, e := range s.seen("set_entity_motion", "add_entity_motion") {
			if e.words[0] == self {
				s.number("push", math.Hypot(e.number(1), e.number(3)), 0.05)
				s.number("lift", e.number(2), 0.05)
				break
			}
		}
		for _, e := range s.seen("update_mob_effect") {
			s.text("effect", strings.Join(e.words[1:], " "))
			break
		}
	}
}

// burn puts the player onto or into a block that hurts.
func burn(block string) func(*stage) {
	return func(s *stage) {
		under := ""
		s.do("tp @s $8.5,0,4.5")
		switch {
		case block == "magma_block", block == "campfire":
			s.do("setblock $8,0,8 " + block)
			under = "tp @s $8.5,1.2,8.5"
		case block == "cactus":
			s.do("setblock $8,-1,8 sand", "setblock $8,0,8 cactus")
			under = "tp @s $8.5,1.2,8.5"
		case block == "fire":
			s.do("setblock $8,-1,8 netherrack", "setblock $8,0,8 fire")
			under = "tp @s $8.5,0,8.5"
		default:
			s.do("setblock $8,0,8 " + block)
			under = "tp @s $8.5,0,8.5"
		}
		s.mark()
		s.do(under)
		s.number("first damage", s.firstDamage(80), 4)
		s.wait(50)
		s.text("health", s.health())
	}
}

// aim turns to a point of the field.
func (s *stage) aim(x, y, z float64) {
	s.must(s.Aim(geom.Vec3{X: x + float64(s.lane*apart), Y: y + ground, Z: z}, 0))
}

// shoot fires at a monster some blocks away.
func shoot(weapon, ammunition string, draw int, distance float64) func(*stage) {
	return func(s *stage) {
		s.do("give @s " + weapon)
		if ammunition != "" {
			s.do("give @s " + ammunition)
		}
		s.do(fmt.Sprintf("summon zombie $8.5,0,%g %s", 8.5+distance, still))
		s.wait(12)
		e := s.near("zombie")
		s.aim(8.5, 1.3+distance*distance/600, 8.5+distance)
		s.wait(2)
		s.mark()
		s.must(s.Use())
		s.wait(draw)
		if draw > 0 {
			s.must(s.Release())
		}
		if strings.HasPrefix(weapon, "crossbow") {
			s.wait(3)
			s.must(s.Use())
		}
		shot, ok := s.until(10, "add_entity", nil)
		if ok {
			s.text("projectile", shot.words[2])
			s.number("speed", math.Sqrt(shot.number(6)*shot.number(6)+shot.number(7)*shot.number(7)+shot.number(8)*shot.number(8)), 0.12)
		}
		s.wait(30)
		s.number("health", s.healthOf(e.ID), 5) // critical arrows hurt by chance
		after, _ := s.Entity(e.ID)
		s.number("moved", after.Pos.Z-8.5-distance, 0.25)
		s.text("told", s.told(e.ID))
		s.text("left", s.wearOf(weapon))
	}
}

var shooting = []scene{
	{"bow at full draw", shoot("bow", "arrow 4", 25, 8)},
	{"bow at half draw", shoot("bow", "arrow 4", 10, 5)},
	{"bow with power", shoot("bow[enchantments={power:5}]", "arrow 4", 25, 8)},
	{"bow with punch", shoot("bow[enchantments={punch:2}]", "arrow 4", 25, 8)},
	{"bow with flame", shoot("bow[enchantments={flame:1}]", "arrow 4", 25, 8)},
	{"bow with infinity", shoot("bow[enchantments={infinity:1}]", "arrow 4", 25, 8)},
	{"crossbow", shoot("crossbow", "arrow 4", 30, 8)},
	{"crossbow with multishot", shoot("crossbow[enchantments={multishot:1}]", "arrow 4", 30, 8)},
	{"trident", shoot("trident", "", 15, 6)},
	{"snowball", shoot("snowball 4", "", 0, 5)},
	{"egg", shoot("egg 4", "", 0, 5)},
	{"wind charge", shoot("wind_charge 4", "", 0, 5)},
	{"splash potion", shoot(`splash_potion[potion_contents={potion:"minecraft:healing"}]`, "", 0, 4)},
	{"arrow of poison", shoot("bow", `tipped_arrow[potion_contents={potion:"minecraft:harming"}] 4`, 25, 8)},
	{"ender pearl", func(s *stage) {
		s.hold("ender_pearl 4")
		s.aim(8.5, 3, 18.5)
		s.wait(2)
		s.mark()
		s.must(s.Use())
		s.wait(50)
		s.number("z", s.Position().Z, 0.8)
		s.text("health", s.health())
		s.text("told", s.told(0))
	}},
}
