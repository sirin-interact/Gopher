package entities

import (
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	turtleNearHome = 9 // blocks from its home in which it lays
	turtleMostEggs = 4

	turtleDigs      = 200 // ticks
	turtleDust      = 5   // ticks between two clouds of sand
	turtleNestReach = 1.7 // blocks, as close as something so wide gets
	turtleNestSide  = 8
	turtleMisses    = 8 // nests in a row that it learns from
)

// turtleNest is where a turtle is going to lay its eggs, or to get into the water.
type turtleNest struct {
	nest   geom.BlockPos
	seeks  int32 // ticks on the way
	digs   int32 // ticks since it has begun to dig
	missed int32 // nests in a row that it did not get to
}

func (x *turtleNest) reached(at geom.Vec3) bool {
	return between(at, middle(x.nest)) <= turtleNestReach*turtleNestReach
}

func (x *Turtle) farFromHome(at geom.Vec3) bool {
	return between(at, middle(x.Home)) > turtleNearHome*turtleNearHome
}

func turtleGoesHome(rank int8) goal {
	goes := func(t *thought) bool {
		x := t.m.Nature.(*Turtle)
		return x.Eggs && x.farFromHome(t.b.Pos)
	}
	return goal{name: "turtle_go_home", rank: rank, uses: walks, begin: func(t *thought) bool {
		t.m.mind.retry = 0
		return goes(t)
	}, stay: goes, run: func(t *thought) { shoreTravels(t, middle(t.m.Nature.(*Turtle).Home)) }, end: halts}
}

// turtleLikes reports whether eggs can be laid into a block: there is air above sand.
func turtleLikes(w *worker, at geom.BlockPos) bool {
	state, ok := w.room.Blocks.Get(at)
	return ok && w.s.data.States[state].Flags&registry.Air != 0 && w.stands(at, "minecraft:sand")
}

func turtleLays(rank int8) goal {
	return goal{name: "turtle_lay_egg", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Turtle)
		if !x.Eggs || x.farFromHome(t.b.Pos) || t.m.mind.dice.below(shorePatience) != 0 {
			return false
		}
		// The closest one may be out of reach, so it becomes less and less picky.
		at, ok := shoreFind(t, turtleNestSide, -2, 2, func(w *worker, at geom.BlockPos) bool {
			return turtleLikes(w, at) && t.m.mind.dice.below(1+x.missed) == 0
		})
		x.nest, x.seeks, t.m.mind.retry = at, 0, 0
		return ok
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Turtle)
		return x.Eggs && x.seeks < turtleGivesUp && (x.digs == 0 || x.reached(t.b.Pos)) && turtleLikes(t.w, x.nest)
	}, run: func(t *thought) {
		x := t.m.Nature.(*Turtle)
		if !x.reached(t.b.Pos) {
			x.seeks++
			shoreTravels(t, middle(x.nest))
			return
		}
		t.halt()
		switch x.digs++; {
		case x.digs > turtleDigs:
			x.digs = 0
			t.plan(deed{do: turtleLaysEggs})
		case x.digs%turtleDust == 1:
			t.plan(deed{do: turtleScatters})
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Turtle)
		if x.digs = 0; x.seeks >= turtleGivesUp {
			x.missed = min(x.missed+1, turtleMisses)
		}
		t.halt()
		t.plan(deed{do: turtleRests})
	}}
}

func turtleRests(s *Entities, e *entity.Entity, m *Mob, _ *deed) { m.Nature.show(s, e) }

// turtleScatters throws up some of the sand that a turtle digs in.
func turtleScatters(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Turtle)
	x.show(s, e)
	event := "PARTICLES_AND_SOUND_DESTROY_BLOCK"
	if s.hushed(e) {
		event = "PARTICLES_DESTROY_BLOCK"
	}
	r, at := s.roomOf(e), blockAt(e.Body.Pos)
	if state, ok := r.Blocks.Get(beside(at, geom.Down)); ok {
		s.happen(r.Level, at, event, int32(state))
	}
	s.noise(e, noise.Action)
}

func turtleLaysEggs(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Turtle)
	b := s.data.BlockOf(s.plainState("minecraft:turtle_egg"))
	eggs, ok := b.With(b.Default, "eggs", strconv.Itoa(1+s.rand.IntN(turtleMostEggs)))
	if !ok || !x.Eggs || !s.change(e, x.nest, eggs) {
		return
	}
	x.Eggs, x.missed = false, 0
	x.show(s, e)
	if !s.hushed(e) {
		at := middle(blockAt(e.Body.Pos))
		at.Y += 0.5
		s.sound(s.Level(e), at, "minecraft:entity.turtle.lay_egg", sourceBlocks, 0.3, 0.9+s.rand.Float32()*0.2)
	}
}
