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
	seaTop    = 63 // heights between which most of them appear
	seaBottom = 50
	seaTurn   = 10 // degrees that a body turns in a tick

	seaStrokeEvery = 1 / 0.6 // blocks along the ground between two sounds of swimming
	seaStrokeLoud  = 0.35    // volume with one block per tick up or down
	seaSplashLoud  = 0.2
)

// seaBetween lets beings appear between two heights, with water below and plain water above.
func seaBetween(low, high int32) func(*worker, dice, geom.BlockPos) bool {
	return func(w *worker, _ dice, at geom.BlockPos) bool { return at.Y >= low && at.Y <= high && w.seaDeep(at) }
}

// seaUsual is the rule of those whose heights are up to the owner.
func seaUsual(w *worker, _ dice, at geom.BlockPos) bool { return w.seaUsual(at) && w.seaDeep(at) }

func (w *worker) seaUsual(at geom.BlockPos) bool {
	return at.Y >= w.room.set.WaterLow && at.Y <= w.room.set.WaterHigh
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
func (t *thought) seaFlops(side, up float64) bool {
	if t.m.fluids.Water > 0 || !t.b.OnGround || t.e.Vehicle != 0 {
		return false
	}
	d := &t.m.mind.dice
	t.b.Vel = plus(t.b.Vel, geom.Vec3{X: (2*d.share() - 1) * side, Y: up, Z: (2*d.share() - 1) * side})
	return true
}

func seaCalls(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.call(e, string(d.name)) }

const seaSplash key.Key = "minecraft:entity.generic.splash"

// seaPlays makes a sound that is always the same.
func seaPlays(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, 1, 1, true) }

// seaStrokes makes the sounds of those that swim and fall into the water. Natures embed it.
type seaStrokes struct {
	went float64 // blocks since it was heard last
	dry  bool    // it was out of the water
}

func (x *seaStrokes) swims(t *thought, stroke, splash key.Key) {
	if t.m.fluids.Water <= 0 {
		x.went, x.dry = 0, true
		return
	}
	v := t.b.Vel
	way := math.Hypot(v.X, v.Z)
	force := math.Sqrt(0.2*way*way + v.Y*v.Y)
	if x.went += way; x.dry {
		x.dry = false
		t.plan(deed{do: seaStirs, name: splash, n: float32(force * seaSplashLoud)})
	}
	if x.went < seaStrokeEvery {
		return
	}
	x.went = math.Mod(x.went, seaStrokeEvery)
	if _, far := t.nearest(); far < soundReach*soundReach {
		t.plan(deed{do: seaStirs, name: stroke, n: float32(force * seaStrokeLoud)})
	}
}

func seaStirs(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.play(e, d.name, min(d.n, 1), 1+(s.rand.Float32()-s.rand.Float32())*0.4, true)
}
