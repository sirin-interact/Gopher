package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	tadpoleGrown  = childhood // ticks until it is a frog
	tadpoleWaits  = 40        // ticks until it tries again when somebody objects
	tadpoleCruise = 0.01
	tadpolePace   = 0.5
	tadpoleFlop   = 0.4 // blocks per tick, upwards
	tadpoleSlides = 0.05
)

// Tadpole is what only tadpoles have. They are no animals, so their age is their own.
type Tadpole struct {
	Age int32 // ticks

	waits int32
	shoreStroke
}

func newTadpole(x *shoreline) *species {
	return &species{
		goals: []goal{panics(0, 1.25), tempted(3, 1.25), shoreRoams(4, tadpoleRoams), watches(6, 6)},
		costs: path.Wet, voice: "tadpole", loud: 1, diet: "minecraft:frog_food",
		act: func(t *thought) { tadpoleLives(t, x) }, nature: func() nature { return &Tadpole{} },
		hooks: hooks{
			roams: swims, cruise: tadpoleCruise, strict: true, nudges: true, turns: shoreTurn, moves: tadpoleMoves, sound: tadpoleSound, mute: true, airs: dries, lurks: true, eases: true,
			uses: func(s *Entities, c *click) (done, swings bool) { return tadpoleUses(s, c, x) },
		},
	}
}

func (x *Tadpole) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Age = number(c, "Age", 0)
}

func (x *Tadpole) save(_ *Entities, c *nbt.Compound) {
	note(c, "Age", x.Age, x.Age == 0)
}

func (x *Tadpole) rereads(_ *Entities, fresh nature) { x.Age = fresh.(*Tadpole).Age }

func (x *Tadpole) show(s *Entities, e *entity.Entity) {
	locked, _ := e.Extra.Bool("AgeLocked")
	e.Switch(s.Types.Of(e.Type, "Tadpole", "AGE_LOCKED"), locked)
}

// startsOver makes it as young as it can be.
func (x *Tadpole) startsOver() { x.Age = 0 }

func tadpoleSound(_ *Mob, sound string) (key.Key, float32, float32) {
	switch sound {
	case "ambient":
		return "", 0, 0
	case "swim":
		return "minecraft:entity.fish.swim", 1, 1
	case "splash":
		return "minecraft:entity.generic.splash", 1, 1
	}
	return key.Key("minecraft:entity.tadpole." + sound), 1, 1
}

// tadpoleRoams lets one that sees a player swim there most of the time.
func tadpoleRoams(t *thought) bool {
	pace := tadpolePace
	if p, far := t.nearest(); p != nil && far <= shoreSight*shoreSight && t.m.mind.dice.below(3) != 0 && t.sees(p.Entity) {
		if t.shoreMeets(1) {
			return true
		}
		pace = 1 // it cannot get to the player, so it swims on, as fast
	}
	return t.shoreGoes(pace, shoreSide, shoreUp)
}

// tadpoleMoves lets it swim, never faster than at its usual pace.
func tadpoleMoves(t *thought, g gait) bool {
	if !t.free() {
		return t.stride(gait{}, &t.drift)
	}
	g.pace = min(g.pace, 1)
	return t.shoreSwims(g, 0)
}

func tadpoleLives(t *thought, known *shoreline) {
	x := t.m.Nature.(*Tadpole)
	x.goes(t)
	if x.waits > 0 {
		x.waits--
	}
	if t.m.fluids.Water <= 0 && t.b.OnGround && t.m.ground.Y {
		dice := &t.m.mind.dice
		t.b.Vel = plus(t.b.Vel, geom.Vec3{X: (dice.share()*2 - 1) * tadpoleSlides, Y: tadpoleFlop, Z: (dice.share()*2 - 1) * tadpoleSlides})
		t.b.OnGround = false
		t.plan(deed{do: tadpoleFlops})
	}
	if x.Age < tadpoleGrown && known.locked(t.e) {
		return
	}
	if x.Age = min(x.Age, tadpoleGrown-1) + 1; x.Age == tadpoleGrown && x.waits == 0 {
		x.waits = tadpoleWaits
		t.plan(deed{do: tadpoleTurns})
	}
}

func tadpoleFlops(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.call(e, "flop") }

// tadpoleTurns makes a frog of it, one that fits the biome.
func tadpoleTurns(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, at := s.roomOf(e), blockAt(e.Body.Pos)
	frog := s.turnInto(e, m, s.Types.ID("minecraft:frog"), Grown)
	if frog == nil {
		return
	}
	s.pickBreed(frog.Type, r.Biome(at), r.Level, at, frog.Extra)
	s.dressUp(frog)
	s.play(frog, "minecraft:entity.tadpole.grow_up", 0.15, 1, true)
}

func tadpoleUses(s *Entities, c *click, known *shoreline) (done, swings bool) {
	x := c.m.Nature.(*Tadpole)
	if !c.m.kind.eats(c.st) {
		return false, false
	}
	if known.locked(c.e) || !s.takeOne(c) {
		return true, false
	}
	x.Age += (tadpoleGrown - x.Age) / perSecond / mealShare * perSecond
	s.show(c.e, &out.EntityStatus{ID: int32(c.e.ID), Code: s.known.happy})
	s.munches(c.e, c.m)
	return true, true
}
