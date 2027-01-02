package entities

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// species is what all beings of a type with a will of their own have in common.
type species struct {
	goals, hunts []goal // by rank
	costs        path.Costs
	treks        float64                                                            // blocks that its ways may be long even if it sees less far
	least        float64                                                            // blocks per tick below which it gives up a way in any case
	act          func(*thought)                                                     // in every tick, after the goals; may be nil
	ever         func(*thought)                                                     // in every tick, also of those without a will of their own; may be nil
	undying      bool                                                               // ever goes on while it dies
	hit          func(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) // after each blow; may be nil
	nature       func() nature                                                      // nil when there is nothing special about it
	voice        string                                                             // its sounds are called entity.<voice>.hurt and so on, "" for silence
	loud         float32
	calls        int32   // ticks between two calls, at least
	heels        float64 // pace on a lead, 0 for 1, below that it goes its own ways until the lead pulls
	rejoins      float64 // pace at which a child goes back to a grown one between two runs from what has hurt it, 0 for never
	worth        int32   // experience for whoever kills it
	neck         float32 // degrees that its head may be away from its body on the move, 0 for the usual
	firm         float32 // degrees up to which its body never follows its head, 0 for one that always does after a while
	recalls      int32   // half ticks that it hunts whom it does not see, 0 for the usual
	food         []registry.ID
	diet         key.Key // tag of food
	bait         key.Key // what else it follows, "" for nothing

	grazes   bool // likes grass
	prowls   bool // likes the dark
	grown    bool // whatever its age is
	unmoved  bool // by light or dark when it looks for a place to go
	gills    bool // never drowns
	burns    bool // in the sun
	shelters bool // stays in the shade by day, unless something is on its head
	breeds   bool
	woos     bool // it falls in love, but has no young
	flutters bool // falls slowly
	slips    bool // berry bushes do not hold it
	lifeless bool // does nothing by itself, such as a mannequin
	senses   bool // notices others only now and then
	sinks    bool // its ways lead along the ground of water

	hooks
}

func animal(voice string, fear, hunger, family float64, diet key.Key) *species {
	return &species{
		goals: []goal{
			staysAfloat(0), panics(1, fear), breeds(2, 1), tempted(3, hunger), followsParent(4, family), stroll(5, 1), watches(6, 6), glances(7),
		},
		costs: path.Plain, voice: voice, loud: 0.4, calls: 120, worth: 1, diet: diet, grazes: true, breeds: true,
	}
}

// mindless is for what goes on in those without a will of their own and in those that plugins keep from noticing anything, too. In all others
// act does it.
func mindless(do func(*thought)) func(*thought) {
	return func(t *thought) {
		if t.m.Still || t.m.Dull {
			do(t)
		}
	}
}

func monster(voice string, hunts, goals []goal) *species {
	return &species{
		goals: append(goals, watches(8, 8), glances(8)), hunts: hunts,
		costs: path.Plain, voice: voice, loud: 1, calls: 80, worth: 5, prowls: true,
	}
}

// newKinds returns the beings that behave, by class.
func newKinds() map[string]*species {
	sheep := animal("sheep", 1.25, 1.1, 1.1, "minecraft:sheep_food")
	sheep.loud = 1
	sheep.goals = append(sheep.goals[:5], grazesOn(5), stroll(6, 1), watches(7, 6), glances(8)) // it stops on its way to eat
	sheep.nature = func() nature { return &Sheep{} }

	chicken := animal("chicken", 1.4, 1, 1.1, "minecraft:chicken_food")
	chicken.loud = 1
	chicken.costs[path.Water] = 0
	chicken.act, chicken.flutters = broods, true
	chicken.nature = func() nature { return &Chicken{} }

	pig := animal("pig", 1.25, 1.2, 1.1, "minecraft:pig_food")
	pig.loud = 1

	zombie := monster("zombie", []goal{strikesBack(1, true), huntsPlayers(2, nil), remembers(hunts(3, "AbstractVillager", fierce))}, []goal{swipes(3, lanceless, strikePause), charges(3, true), stroll(7, 1)})
	zombie.gills, zombie.burns, zombie.hit, zombie.hurry = true, true, kindles, babySpeed

	skeleton := monster("skeleton", []goal{strikesBack(1, false), huntsPlayers(2, nil)}, []goal{
		habit("restrict_sun", 0), hidesFromSun(3, 1), shuns(3, "Wolf", 6, 1, 1.2), shoots(4, 1), fights(4, 1.2, func(t *thought) bool { return !t.holds(bow) }), stroll(5, 1),
	})
	skeleton.gills, skeleton.burns, skeleton.shelters = true, true, true

	creeper := monster("creeper", []goal{huntsPlayers(1, nil), strikesBack(2, false)}, []goal{
		staysAfloat(1), swells(2), shuns(3, "Ocelot", 6, 1, 1.2), shuns(3, "Cat", 6, 1, 1.2), fights(4, 1, nil), stroll(5, 0.8),
	})
	creeper.act, creeper.ever, creeper.calls = fuses, mindless(fuses), 0
	creeper.nature = func() nature { return &Creeper{Fuse: creeperFuse, Radius: creeperRadius} }

	spider := monster("spider", []goal{strikesBack(1, false), huntsPlayers(2, dim)}, []goal{
		staysAfloat(1), shuns(2, "Armadillo", 6, 1, 1.2), leapsAt(3, 0.4),
		fightsOn(4, 1, stubborn), stroll(5, 0.8),
	})
	spider.act = clings

	slime := &species{
		goals: []goal{
			habit("cube_mob_float", walks|jumps), habit("cube_mob_keep_on_jumping", walks|jumps),
			habit("cube_mob_attack", looks), habit("cube_mob_random_direction", looks),
		},
		hunts: []goal{huntsPlayers(1, level)}, costs: path.Plain, act: hops, voice: "slime", loud: 0.4, prowls: true,
		nature: func() nature { return &Slime{Size: 1} },
	}

	enderman := monster("enderman", []goal{notices(1), strikesBack(2, false)}, []goal{
		staysAfloat(0), stares(1), fights(2, 1, nil), stroll(7, 1), putsDown(10), picksUp(11),
	})
	enderman.act = flickers
	enderman.costs[path.Water] = -1
	enderman.nature = func() nature { return &Enderman{Fury: Fury{Until: calm}} }

	return map[string]*species{
		"Cow": animal("cow", 2, 1.25, 1.25, "minecraft:cow_food"), "Pig": pig, "Sheep": sheep, "Chicken": chicken, "Zombie": zombie, "Skeleton": skeleton,
		"Creeper": creeper, "Spider": spider, "Slime": slime, "Enderman": enderman, "Villager": villagerKind(),
	}
}

// readKinds finds the types of the beings that behave, and those of all classes that others look for.
func (s *Entities) readKinds() {
	known, flights := s.allKinds()
	s.kinds = make([]*species, len(s.data.Entities))
	s.classes, s.carriers = map[string][]registry.ID{}, nil
	s.flights = make([]*flight, len(s.data.Entities))
	for i := range s.data.Entities {
		info := &s.data.Entities[i]
		s.flights[i] = flights[info.Class]
		if k := known[info.Class]; k != nil {
			k.food = s.data.TagsOf(itemTypes)[k.diet]
			if info.Is("Animal") && k.costs[path.Fire] > 0 {
				k.costs[path.Fire] = -1
			}
			k.sinks = slices.ContainsFunc(sinkers[:], info.Is)
			s.kinds[i] = k
		}
		if slotsOn(info) > 0 {
			s.carriers = append(s.carriers, registry.ID(i))
		}
		for _, class := range info.Classes {
			s.classes[class] = append(s.classes[class], registry.ID(i))
		}
	}
	s.known.vessels = entity.KindsOf(s.classes["VehicleEntity"])
	s.known.firm = entity.KindsOf(slices.Concat(s.classes["AbstractBoat"], s.classes["Shulker"]))
	s.lawn, s.pasture, s.fodder = make([]bool, len(s.data.Blocks)), make([]bool, len(s.data.Blocks)), make([]bool, len(s.data.Blocks))
	for i := range s.data.Blocks {
		b := &s.data.Blocks[i]
		s.lawn[i] = b.Class == "GrassBlock"
		s.pasture[i] = s.lawn[i] || b.Key == "minecraft:mycelium"
		s.fodder[i] = b.Key == "minecraft:short_grass" || s.data.Tagged(blocks, "minecraft:edible_for_sheep", registry.ID(i))
	}
}

// look takes down what beings have to know about a level in this tick.
func (s *Entities) look(r *room) {
	r.findStill()
	r.difficulty, r.cramming = s.env.Rules.Difficulty(r.Level), s.env.Rules.Rule(r.Level, "minecraft:max_entity_cramming")
	r.griefs = s.rule(r.Level, "minecraft:mob_griefing")
	r.cartPace = float64(cmp.Or(s.env.Rules.Rule(r.Level, paceOfTheGame), usualPace)) / ticksPerSecond
	r.darkness, r.raining, r.moon = 0, false, 1
	if s.env.Sky != nil {
		_, moon := s.age(r.Level)
		r.darkness, r.raining, r.moon = s.env.Sky.Darkness(r.Level), s.env.Sky.Raining(r.Level), float64(moon)
		r.storms = r.raining && s.env.Sky.Thundering(r.Level)
	}
	r.learnNow(s)
	r.humans, r.unseen = r.humans[:0], r.unseen[:0]
	for i, p := range r.players {
		if p.Mode != Spectator && !p.Dead() {
			r.humans = append(r.humans, human{p.Body.Pos, i})
		} else {
			r.unseen = append(r.unseen, p.Body.Pos)
		}
	}
	r.where.follow(r.players)
	r.border = border{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}
	if s.env.Edges != nil {
		r.border.west, r.border.north, r.border.east, r.border.south = s.env.Edges(r.Level)
	}
}

const (
	sunset    = 4  // darkness from which on it is no longer day
	stormDark = 10 // for monsters that want to appear in a thunderstorm, at any time of the day
)

// sunburn returns how likely the sun sets on fire in a tick, by its light. Rain only makes it darker.
func sunburn(light uint8) float64 {
	share := float64(light) / 15
	return max(share/(4-3*share)-0.4, 0) / 15
}

// brightness returns the light at a place, 0 to 15. Where it is not known yet it counts as bright.
func (r *room) brightness(p geom.BlockPos) uint8 { return r.litBy(p, r.darkness) }

// shine is brightness as it is by day.
func (r *room) shine(p geom.BlockPos) uint8 { return r.litBy(p, 0) }

func (r *room) litBy(p geom.BlockPos, darkness uint8) uint8 {
	c := r.Blocks.Column(p.Chunk())
	if c == nil || !c.LightValid {
		return 15
	}
	sky := c.LightAt(world.Sky, p.X, p.Y, p.Z)
	return max(sky-min(sky, darkness), c.LightAt(world.Glow, p.X, p.Y, p.Z))
}
