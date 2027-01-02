package entities

import (
	"maps"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// batch is what one file adds to the beings: species and projectiles by class, and changes to those of other files.
type batch struct {
	kinds   map[string]*species
	flights map[string]*flight
	learns  func(s *Entities)                            // at the start and whenever the tags change; may be nil
	alters  func(s *Entities, kinds map[string]*species) // at the start, when all are known; may be nil
}

func batches() []batch {
	return []batch{
		undead(), pests(), pets(), farm(), golems(), mounts(), sea(), shore(), skies(), nether(), gunners(), illagers(), deep(), villagers(),
	}
}

// rovers are the classes of those that stroll however far away all players are.
var rovers = [...]string{
	"Armadillo", "Axolotl", "Breeze", "Camel", "CamelHusk", "CopperGolem", "Creaking", "Frog", "Goat", "Hoglin", "IronGolem", "Nautilus", "Piglin", "PiglinBrute", "Sniffer",
	"Villager", "Warden", "ZombieNautilus", "Zoglin",
}

// sensing are the classes of those that notice others only now and then, and forget them in a way of their own.
var sensing = [...]string{
	"Allay", "Armadillo", "Axolotl", "Breeze", "Camel", "CamelHusk", "CopperGolem", "Creaking", "Frog", "Goat", "Hoglin", "Nautilus", "Piglin", "PiglinBrute", "Sniffer",
	"Tadpole", "Villager", "Warden", "ZombieNautilus", "Zoglin",
}

// allKinds returns every species and projectile by class.
func (s *Entities) allKinds() (map[string]*species, map[string]*flight) {
	all, kinds, flights := batches(), newKinds(), newFlights()
	for _, b := range all {
		maps.Copy(kinds, b.kinds)
		for class, f := range b.flights {
			flights[class] = f
		}
	}
	s.lore = all
	s.learn()
	for _, b := range all {
		if b.alters != nil {
			b.alters(s, kinds)
		}
	}
	for _, class := range rovers {
		kinds[class].roves = true
	}
	for _, class := range sensing {
		kinds[class].senses = true
	}
	usual := newKinds()
	for class, k := range kinds {
		k.lurks = k.lurks || usual[class] == nil && k.spawns == nil
	}
	return kinds, flights
}

// learn makes anew what beings know because of tags.
func (s *Entities) learn() {
	for _, b := range s.lore {
		if b.learns != nil {
			b.learns(s)
		}
	}
}

// has reports whether this version of the game has a type.
func (s *Entities) has(kind key.Key) bool { return s.Types.ID(kind) != registry.None }

// course is how a projectile differs from those that only fall. Each may be nil or false.
type course struct {
	steers  func(w *worker, e *entity.Entity, x *Projectile)
	dries   func(w *worker, e *entity.Entity, x *Projectile) bool               // whether it ends where it is
	struck  func(s *Entities, e *entity.Entity, x *Projectile, src Source) bool // nil: others fly through it
	warlike bool                                                                // vanishes in peaceful worlds
	melts   func(s *Entities, e *entity.Entity, x *Projectile, damage key.Key)  // ends in lava and fire, also in its own
	gusts   bool                                                                // is a wind charge
}

// guided is what a projectile that steers itself knows.
type guided struct {
	prey  entity.ID
	turns int32     // ticks until it chooses another way
	wish  geom.Vec3 // speed that it would like to have
	was   geom.Vec3 // its speed before it steered in this tick
	side  geom.Face // along which it flies, if sided
	sided bool
}

// hitBack lets somebody hit a projectile. It returns false when that is not possible.
func (s *Entities) hitBack(e *entity.Entity, x *Projectile, src Source) bool {
	return x.flight.struck != nil && x.flight.struck(s, e, x, src)
}

// like returns a copy with another voice, whose goals can be changed.
func (k *species) like(voice string) *species {
	c := *k
	c.voice = voice
	c.goals, c.hunts = append([]goal(nil), k.goals...), append([]goal(nil), k.hunts...)
	return &c
}

// cube is how others that hop like slimes differ from them.
type cube struct {
	pause  int32                                 // times that of slimes between two jumps, 0 for one
	stings bool                                  // small ones hurt, too
	higher float32                               // that much more force its jumps have for each point of its size
	grows  func(s *Entities, m *Mob, size int32) // sets what depends on the size; may be nil
}
