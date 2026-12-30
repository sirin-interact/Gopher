package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// sea has those that live in rivers and oceans and do not come ashore.
func sea() batch {
	var prey, toys []registry.ID // of guardians, and of nautiluses
	return batch{
		kinds: map[string]*species{
			"Cod": cods(), "Salmon": salmons(), "TropicalFish": tropicals(), "Pufferfish": puffers(), "Squid": squid("squid", 0.4), "GlowSquid": glowSquid(),
			"Dolphin": dolphin(), "Guardian": guardian(&prey), "ElderGuardian": elderGuardian(&prey),
			"Nautilus": nautilus(&toys), "ZombieNautilus": zombieNautilus(&toys),
		},
		learns: func(s *Entities) {
			prey = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Is("Squid") || x.Is("Axolotl") })
			toys = s.data.TagsOf(entityTypes)["minecraft:nautilus_hostiles"]
		},
	}
}

const (
	seaTop         = 63 // heights between which most of them appear
	seaBottom      = 50
	seaTurn        = 10 // degrees that a body turns in a tick
	seaHop         = 0.4
	seaStrokeEvery = 1.5  // blocks between two sounds of swimming
	seaStrokeLoud  = 0.35 // for each block per tick
)

// seaBetween lets beings appear between two heights, with water below and plain water above.
func seaBetween(low, high int32) func(*worker, dice, geom.BlockPos) bool {
	return func(w *worker, _ dice, at geom.BlockPos) bool { return at.Y >= low && at.Y <= high && w.seaDeep(at) }
}

func (w *worker) seaDeep(at geom.BlockPos) bool {
	above, _ := w.room.Blocks.Get(beside(at, geom.Up))
	return w.wet(beside(at, geom.Down)) && w.s.data.BlockOf(above).Key == "minecraft:water"
}

// seaMoves lets a being in the water point where it swims, and turn by no more than some degrees in a tick. On land it lies still.
func seaMoves(turn float32) func(*thought, gait) bool {
	return func(t *thought, g gait) bool {
		if !t.free() {
			return t.stride(gait{}, &t.drift)
		}
		if !t.float(g) {
			return false
		}
		if g.pace > 0 {
			t.seaTurns(t.b.Vel, turn)
		}
		return true
	}
}

// seaTurns turns the whole body to a direction, also up and down.
func (t *thought) seaTurns(way geom.Vec3, most float32) {
	if way.X*way.X+way.Y*way.Y+way.Z*way.Z < boxMargin*boxMargin {
		return
	}
	was := t.e.Body.Rot
	t.b.Rot = turned(geom.Rot{Yaw: towards(was.Yaw, yawTo(way), most), Pitch: towards(was.Pitch, pitchTo(way), most)})
	t.b.HeadYaw = t.b.Rot.Yaw
}

// seaFlops lets a being hop around that lies on land.
func (t *thought) seaFlops(side float64) {
	if t.m.fluids.Water > 0 || !t.b.OnGround || t.e.Vehicle != 0 {
		return
	}
	d := &t.m.mind.dice
	t.b.Vel = plus(t.b.Vel, geom.Vec3{X: (2*d.share() - 1) * side, Y: seaHop, Z: (2*d.share() - 1) * side})
	t.plan(deed{do: seaCalls, name: "flop"})
}

func seaCalls(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.call(e, string(d.name)) }

// seaStrokes is how far somebody has swum since it was heard last. Natures embed it.
type seaStrokes float64

func (x *seaStrokes) swims(t *thought, name key.Key) {
	v := t.b.Vel
	if t.m.fluids.Water <= 0 {
		*x = 0
		return
	}
	speed := math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
	if *x += seaStrokes(speed); *x < seaStrokeEvery {
		return
	}
	*x = 0
	if _, far := t.nearest(); far < soundReach*soundReach {
		t.plan(deed{do: seaSwims, name: name, n: float32(speed)})
	}
}

func seaSwims(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.play(e, d.name, min(d.n*seaStrokeLoud, 1), 0.6+s.rand.Float32()*0.8, true)
}
