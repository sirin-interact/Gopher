package entities

import "github.com/sirin-interact/gopher/internal/domain/entity"

// title is what the plugin API calls a goal of the beings of one class that has another name for the rest.
type title struct {
	class, goal string
	rank        int8 // anyRank for every one
	name        string
}

const anyRank int8 = -1

// titles hold the closest class first.
var titles = [...]title{
	{"Drowned", "melee_attack", anyRank, "drowned_attack"},
	{"Drowned", "water_avoiding_random_stroll", anyRank, "random_stroll"},
	{"Frostbite", "melee_attack", anyRank, "zombie_ranged_zombie_melee_attack"},
	{"Frostbite", "water_avoiding_random_stroll", anyRank, "random_stroll"},
	{"Zombie", "melee_attack", anyRank, "zombie_attack"},
	{"AbstractSkeleton", "melee_attack", anyRank, "skeleton_melee"},
	{"Spider", "melee_attack", anyRank, "spider_attack"},
	{"Spider", "nearest_attackable", anyRank, "spider"},
	{"IronGolem", "move_towards_target", anyRank, "move_towards"},
	{"Shulker", "nearest_attackable", 2, "shulker_nearest_attack"},
	{"Shulker", "nearest_attackable", 3, "shulker_defense_attack"},

	{"AbstractIllager", "water_avoiding_random_stroll", anyRank, "random_stroll"},
	{"Evoker", "spellcaster_casting_spell", anyRank, "evoker_casting_spell"},
	{"Vindicator", "break_door", anyRank, "vindicator_break_door"},
	{"Vindicator", "open_door", anyRank, "raider_open_door"},
	{"Vindicator", "nearest_attackable", 4, "vindicator_johnny_attack"},
	{"Witch", "nearest_attackable", anyRank, "raider_nearest_attackable_witch"},

	{"Cat", "panic", anyRank, "tamable_animal_panic"},
	{"Cat", "ocelot_tempt", anyRank, "cat_tempt"},
	{"Cat", "avoid_entity", anyRank, "cat_avoid_entity"},
	{"Cat", "nearest_attackable", anyRank, "non_tame_random"},
	{"Ocelot", "avoid_entity", anyRank, "ocelot_avoid_entity"},
	{"Wolf", "panic", anyRank, "tamable_animal_panic"},
	{"Wolf", "avoid_entity", anyRank, "wolf_avoid_entity"},
	{"Wolf", "nearest_attackable", 5, "non_tame_random"},
	{"Fox", "float", anyRank, "fox_float"},
	{"Fox", "panic", anyRank, "fox_panic"},
	{"Fox", "melee_attack", anyRank, "fox_melee_attack"},
	{"Fox", "breed", anyRank, "fox_breed"},
	{"Fox", "follow_parent", anyRank, "fox_follow_parent"},
	{"Fox", "look_at_player", anyRank, "fox_look_at_player"},
	{"Panda", "hurt_by", anyRank, "panda_hurt_by"},
	{"Panda", "panic", anyRank, "panda_panic"},
	{"Panda", "melee_attack", anyRank, "panda_attack"},
	{"Panda", "avoid_entity", anyRank, "panda_avoid"},
	{"Panda", "look_at_player", anyRank, "panda_look_at_player"},
	{"Rabbit", "panic", anyRank, "rabbit_panic"},
	{"Rabbit", "avoid_entity", anyRank, "rabbit_avoid_entity"},
	{"Turtle", "breed", anyRank, "turtle_breed"},
	{"Turtle", "water_avoiding_random_stroll", anyRank, "turtle_random_stroll"},
	{"PolarBear", "hurt_by", anyRank, "polar_bear_hurt_by"},
	{"PolarBear", "water_avoiding_random_stroll", anyRank, "random_stroll"},
	{"Llama", "hurt_by", anyRank, "llama_hurt_by"},
	{"Llama", "horse_mount_panic", anyRank, "panic"},
	{"Strider", "horse_mount_panic", anyRank, "panic"},
	{"Strider", "water_avoiding_random_stroll", anyRank, "random_stroll"},
	{"HappyGhast", "float", anyRank, "happy_ghast_float"},
	{"AbstractFish", "water_avoiding_random_stroll", anyRank, "fish_swim"},
	{"Dolphin", "water_avoiding_random_stroll", anyRank, "random_swimming"},
}

const (
	oldBoats  = 4671 // the last version of data of the game whose plugin API knows FOLLOW_BOAT
	oldSlimes = 4902 // and SLIME_ATTACK
)

// formerly are the names of some goals up to a version of data.
var formerly = map[string]struct {
	last int32
	name string
}{
	"follow_player_ridden_entity": {oldBoats, "follow_boat"},
	"cube_mob_float":              {oldSlimes, "slime_float"},
	"cube_mob_attack":             {oldSlimes, "slime_attack"},
	"cube_mob_random_direction":   {oldSlimes, "slime_random_direction"},
	"cube_mob_keep_on_jumping":    {oldSlimes, "slime_keep_on_jumping"},
}

// titleOf returns what the plugin API calls a goal of a being, "" when it has no name for it.
func (s *Entities) titleOf(e *entity.Entity, g *goal) string {
	name, info := g.name, s.Types.Info(e.Type)
	for i := range titles {
		if x := &titles[i]; x.goal == name && (x.rank == anyRank || x.rank == g.rank) && info.Is(x.class) {
			name = x.name
			break
		}
	}
	if was, ok := formerly[name]; ok && s.data.Version.Data <= was.last {
		return was.name
	}
	return name
}

// never is for goals that only plugins know: the being does what they stand for by itself, unless they take them away.
func never(*thought) bool { return false }

const habitual = Unruled - 1 // the rank of all habits: whatever plugins want with the same limbs comes first

func habit(name string, uses limb) goal {
	return goal{name: name, rank: habitual, uses: uses, begin: never}
}

// may reports whether plugins leave one of its habits to a being.
func (t *thought) may(name string) bool {
	x := t.m.mind.rule
	if x == nil {
		return true
	}
	for _, of := range t.m.wills(x) {
		for i := range of.list {
			if g := &of.list[i]; g.name == name {
				return *of.taken>>i&1 == 0 && x.allows(g)
			}
		}
	}
	return !x.dull
}
