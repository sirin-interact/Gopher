package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	turtleHighest  = 66 // where they appear by themselves
	turtleBabies   = 0.05
	turtleLooksFor = 23   // blocks to each side in which it looks for water
	turtleBelow    = -2   // from its feet
	turtleGivesUp  = 1200 // ticks on the way to the water or a nest
	turtleGrown    = "minecraft:gameplay/turtle_grow"

	turtleCruise = 0.6
	turtleCrawl  = 0.5 // most of its pace on land
	turtleFlees  = 7   // blocks to water that it flees to
	turtleOdds   = 40  // of so many tries to look for water
)

// Turtle is what only turtles have.
type Turtle struct {
	Home geom.BlockPos // where it lays its eggs
	Eggs bool          // it carries some

	homed bool // Home is known
	young bool // it was a baby in its last tick
	turtleNest
	shoreStroke
}

func newTurtle() *species {
	k := animal("turtle", 1.2, 1.1, 1.1, "minecraft:turtle_food")
	k.goals = []goal{
		turtlePanics(0, 1.2), turtleLays(1), turtleGoesHome(1), breeds(2, 1), tempted(3, 1.1), turtleSeeksWater(4), followsParent(5, 1.1), stroll(6, 1), watches(7, 6), glances(8),
	}
	k.costs[path.Water], k.costs[path.NearWater], k.costs[path.OpenDoor] = 0, 0, -1
	k.gills, k.grazes, k.act, k.nature = true, false, turtleLives, func() nature { return &Turtle{} }
	k.hooks = hooks{
		roams: wades, cruise: turtleCruise, sound: turtleSound,
		spawns: func(w *worker, _ dice, at geom.BlockPos) bool {
			return at.Y <= turtleHighest && w.stands(at, "minecraft:sand") && w.room.brightness(at) > animalLight
		},
		born: func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
			m.Nature.(*Turtle).settles(blockAt(e.Body.Pos))
			if b.why == Naturally {
				s.litter(e, turtleBabies)
			}
		},
		uses: func(_ *Entities, c *click) (done, swings bool) {
			return c.m.Nature.(*Turtle).Eggs && c.m.kind.eats(c.st), false
		},
		begets: turtleBegets,
	}
	return k
}

func (x *Turtle) load(_ *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Eggs, _ = c.Bool("has_egg")
	x.settles(blockAt(e.Body.Pos))
	v, _ := c.Get("home_pos")
	if at, ok := v.([]int32); ok && len(at) == 3 {
		x.settles(geom.BlockPos{X: at[0], Y: at[1], Z: at[2]})
	}
}

func (x *Turtle) save(_ *Entities, c *nbt.Compound) {
	note(c, "has_egg", switched(x.Eggs), !x.Eggs)
	if x.homed {
		c.Put("home_pos", []int32{x.Home.X, x.Home.Y, x.Home.Z})
	}
}

func (x *Turtle) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Turtle", "HAS_EGG", x.Eggs)
	s.mark(e, "Turtle", "LAYING_EGG", x.digs > 0)
}

func (x *Turtle) settles(at geom.BlockPos) { x.Home, x.homed = at, true }

func turtleSound(m *Mob, sound string) (key.Key, float32, float32) {
	volume := float32(1)
	switch sound {
	case "ambient":
		if m.fluids.Water > 0 {
			return "", 0, 0
		}
		return "minecraft:entity.turtle.ambient_land", 0.8, 1
	case "eat", "splash":
		return "", 0, 0
	case "swim":
		return "minecraft:entity.turtle.swim", 1, 1
	case "step":
		sound, volume = "shamble", shoreSoftly
	}
	if m.Baby() {
		sound += "_baby"
	}
	return key.Key("minecraft:entity.turtle." + sound), volume, 1
}

func turtleLives(t *thought) {
	x := t.m.Nature.(*Turtle)
	if !x.homed {
		x.settles(blockAt(t.e.Body.Pos))
	}
	if young := t.m.Baby(); young != x.young {
		if x.young = young; !young {
			t.plan(deed{do: turtleSheds})
		}
	}
	x.goes(t)
	shoreCrawls(t, turtleCrawl)
}

// turtleSheds leaves a scute when a turtle has grown up.
func turtleSheds(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	l := s.Level(e)
	if !s.rule(l, "minecraft:mob_drops") {
		return
	}
	for _, st := range s.roll(e, turtleGrown, Occasion{}) {
		s.shed(e, l, e.Body.Pos, s.scattered(), st)
	}
}

// turtleBegets lets one of two turtles carry eggs. There is no child yet.
func turtleBegets(s *Entities, a, b *entity.Entity) registry.ID {
	if s.rand.IntN(2) == 0 {
		a = b
	}
	x := a.Logic.(*Mob).Nature.(*Turtle)
	x.Eggs = true
	x.show(s, a)
	return registry.None
}

// HatchTurtle lets a baby out of an egg. It comes back to that place to lay its own. It returns nil when somebody objects.
func (s *Entities) HatchTurtle(l *tick.Level, at geom.BlockPos) *entity.Entity {
	e := s.newMob(s.Types.ID("minecraft:turtle"), middle(at))
	e.Logic.(*Mob).Nature.(*Turtle).settles(at)
	s.SetGrowth(e, -childhood)
	s.present(e, e.Logic.(*Mob))
	if !s.appear(e, l, Thrown) {
		return nil
	}
	return e
}

func turtlePanics(rank int8, pace float64) goal {
	g := panics(rank, pace)
	g.name = "turtle_panic"
	usual := g.begin
	g.begin = func(t *thought) bool {
		if t.e.Age < t.m.scared && t.m.fluids.Water <= 0 && t.mayLook() {
			if at, ok := t.water(turtleFlees); ok {
				return t.leave(at, pace)
			}
		}
		return usual(t)
	}
	return g
}

// turtleWater reports whether a block is nothing but water. What stands in water does not count.
func turtleWater(w *worker, at geom.BlockPos) bool {
	state, _ := w.room.Blocks.Get(at)
	return w.s.data.BlockOf(state).Key == "minecraft:water"
}

func turtleSeeksWater(rank int8) goal {
	return goal{name: "turtle_go_to_water", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Turtle)
		if x.Eggs || t.m.fluids.Water > 0 || t.m.mind.dice.below(turtleOdds) != 0 {
			return false
		}
		at, ok := shoreFind(t, turtleLooksFor, turtleBelow, turtleBelow, turtleWater)
		if !ok {
			return false
		}
		x.nest, x.seeks, t.m.mind.retry = beside(at, geom.Up), 0, 0
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Turtle)
		return !x.Eggs && t.m.fluids.Water <= 0 && x.seeks < turtleGivesUp
	}, run: func(t *thought) {
		x := t.m.Nature.(*Turtle)
		x.seeks += 2
		shoreTravels(t, middle(x.nest))
	}, end: halts}
}
