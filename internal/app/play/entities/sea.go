package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// sea has those that live in rivers and oceans and do not come ashore.
func sea() batch {
	var prey, toys []registry.ID // of guardians, and of nautiluses
	return batch{
		kinds: map[string]*species{
			"Cod": cods(), "Salmon": salmons(), "TropicalFish": tropicals(), "Pufferfish": puffers(), "Squid": squid("squid"), "GlowSquid": glowSquid(),
			"Dolphin": dolphin(), "Guardian": guardian(&prey), "ElderGuardian": elderGuardian(&prey),
			"Nautilus": nautilus(&toys), "ZombieNautilus": zombieNautilus(),
		},
		learns: func(s *Entities) {
			prey = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Is("Squid") || x.Is("Axolotl") })
			toys = s.data.TagsOf(entityTypes)["minecraft:nautilus_hostiles"]
		},
		alters: func(s *Entities, kinds map[string]*species) {
			dolphinLearnsToPlay(kinds["Dolphin"], s.data.Version.Data)
		},
	}
}

const (
	seaTop    = 63 // heights between which most of them appear
	seaBottom = 50

	seaTurn  = 10                    // degrees that a nose turns in a tick
	seaTilt  = 5                     // and up or down
	seaSteep = 85                    // but no farther than that
	seaKeeps = float64(float32(0.9)) // share of its speed that a body keeps in a tick
	seaLift  = 0.005                 // blocks per tick by which water carries a body up
	seaNext  = 2.0                   // blocks to a place on the way at which the next one counts
	seaLevel = 0.5                   // blocks up and down at which a place is reached

	finsHaste = 0.125 // share of what is missing to its pace that a being gets faster by in a tick
	finsUp    = 0.1   // blocks per tick up or down, for each point of its pace

	seaStrokeLoud = 0.35 // volume with one block per tick up or down
	seaSplashLoud = 0.2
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

// fins push those along the ground that face where they swim at once, but get faster only bit by bit. Natures embed it.
type fins struct{ pace float64 }

// push brings a body closer to where it wants to be. strength is what a pace of 1 makes along the ground.
func (x *fins) push(t *thought, g gait, strength float64) {
	b, to := t.b, t.m.mind.want.to
	d := geom.Vec3{X: to.X - b.Pos.X, Y: to.Y - b.Pos.Y, Z: to.Z - b.Pos.Z}
	n := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	if g.pace <= 0 || n < boxMargin {
		x.pace = 0
		return
	}
	x.pace += (float64(g.pace) - x.pace) * finsHaste
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	b.Vel = plus(b.Vel, geom.Vec3{X: -sin * x.pace * strength, Y: d.Y / n * x.pace * finsUp, Z: cos * x.pace * strength})
}

// seaNoses is how those swim that push where their nose points. They turn it slowly, also up and down.
func (t *thought) seaNoses(g gait, strength float64) {
	b, was := t.b, t.e.Body.Rot
	if g.pace <= 0 {
		b.Rot = geom.Rot{Yaw: was.Yaw, Pitch: towards(was.Pitch, b.Rot.Pitch, seaTilt)}
		return
	}
	to := t.m.mind.want.to
	d := geom.Vec3{X: to.X - b.Pos.X, Y: to.Y - b.Pos.Y, Z: to.Z - b.Pos.Z}
	pitch := min(max(pitchTo(d), -seaSteep), seaSteep)
	b.Rot = turned(geom.Rot{Yaw: towards(was.Yaw, yawTo(d), seaTurn), Pitch: towards(was.Pitch, pitch, seaTilt)})
	b.HeadYaw = b.Rot.Yaw
	b.Vel = plus(b.Vel, seaAhead(b.Rot, float64(g.pace)*strength))
}

// seaAhead is the way that a nose points, so many blocks long.
func seaAhead(r geom.Rot, far float64) geom.Vec3 {
	sin, cos := math.Sincos(float64(r.Yaw) * math.Pi / 180)
	down, level := math.Sincos(float64(r.Pitch) * math.Pi / 180)
	return geom.Vec3{X: -sin * level * far, Y: -down * far, Z: cos * level * far}
}

// buoyed is by how much the water carries a body up in a tick. Those that doze stay where they are.
func (t *thought) buoyed() float64 {
	if t.sleeps {
		return 0
	}
	return seaLift
}

// seaSteps moves a body through the water by its speed.
func (t *thought) seaSteps() bool {
	m := t.m
	m.Fallen, m.mind.want.hopping = 0, false
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &m.Living), Drag: float32(airDrag), Step: float32(m.power(&t.w.s.known).step), Living: true}
	return t.step(&t.drift, &traits, false)
}

// seaGlides is seaSteps with what the water does to the speed. sinks is by how much it gets slower upwards.
func (t *thought) seaGlides(sinks float64) bool {
	if !t.seaSteps() {
		return false
	}
	t.b.Vel = overlay(t.b.Vel, seaKeeps, seaKeeps, seaKeeps)
	t.b.Vel.Y -= sinks
	return true
}

// seaFollows is follow for those that keep to the places of their way in the water. They turn to the next one before they get to a place.
func (t *thought) seaFollows() {
	m, b := &t.m.mind, t.b
	near := 0.75 - float64(b.Size.Width)/2
	if b.Size.Width > 0.75 {
		near = float64(b.Size.Width) / 2
	}
	at := middle(m.way[m.at])
	ahead := at
	ahead.Y -= float64(b.Size.Height) / 2
	level := seaLevel
	if t.m.kind.slack {
		near, level = seaLevel, 2*seaLevel
	}
	there := math.Abs(b.Pos.X-at.X) < near && math.Abs(b.Pos.Z-at.Z) < near && math.Abs(b.Pos.Y-at.Y) < level
	if there || m.at+1 < len(m.way) && between(b.Pos, ahead) < seaNext*seaNext {
		if m.at++; !t.walking() {
			return
		}
	}
	if m.slow++; m.slow >= restCheck {
		pace := t.headway()
		if t.m.kind.tires && t.w.s.data.Version.Protocol < protocol26_4 || between(b.Pos, m.origin) < pace*pace*restCheck*restCheck/16 {
			t.halt()
			return
		}
		m.origin, m.slow = b.Pos, 0
	}
	p, inset := m.way[m.at], t.inset()
	m.want = steering{to: geom.Vec3{X: float64(p.X) + inset, Y: float64(p.Y), Z: float64(p.Z) + inset}, pace: m.pace, on: true}
}

// seaSpot is place for them: the first water of some places around, or else the last of these, to which they get as close as they can.
func (t *thought) seaSpot(side, up int32, away *geom.Vec3) (at geom.Vec3, found bool) {
	d, here := &t.m.mind.dice, blockAt(t.b.Pos)
	for range placeTries + 1 {
		p := geom.BlockPos{X: d.spread(side - 1), Y: d.spread(up), Z: d.spread(side - 1)}
		if away != nil && float64(p.X)*(t.b.Pos.X-away.X)+float64(p.Z)*(t.b.Pos.Z-away.Z) < 0 {
			p.X, p.Z = -p.X, -p.Z
		}
		p = geom.BlockPos{X: here.X + p.X, Y: here.Y + p.Y, Z: here.Z + p.Z}
		if at = middle(p); t.w.paths.Kind(p) == path.Water {
			break
		}
	}
	return at, true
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
	t.b.Vel, t.b.OnGround = plus(t.b.Vel, geom.Vec3{X: (2*d.share() - 1) * side, Y: up, Z: (2*d.share() - 1) * side}), false // the ground slows no hop
	return true
}

func seaCalls(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.call(e, string(d.name)) }

const seaSplash key.Key = "minecraft:entity.generic.splash"

// seaPlays makes a sound that is always the same.
func seaPlays(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, 1, 1, true) }

// seaDips makes the sound of those that fall into the water. Natures embed it.
type seaDips struct {
	dry bool // it was out of the water
}

func (x *seaDips) dips(t *thought, splash key.Key) {
	if t.m.fluids.Water <= 0 {
		x.dry = true
	} else if x.dry {
		x.dry = false
		t.plan(deed{do: seaStirs, name: splash, n: float32(seaForce(t.b.Vel) * seaSplashLoud)})
	}
}

// seaStrokes lets a being be heard that has just swum that way.
func (t *thought) seaStrokes(way geom.Vec3) {
	if _, far := t.nearest(); far < soundReach*soundReach {
		t.plan(deed{do: seaStirs, name: t.m.kind.strokes(t.m), n: float32(seaForce(way) * seaStrokeLoud)})
	}
}

func seaForce(v geom.Vec3) float64 { return math.Sqrt(0.2*(v.X*v.X+v.Z*v.Z) + v.Y*v.Y) }

func seaStirs(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.play(e, d.name, min(d.n, 1), 1+(s.rand.Float32()-s.rand.Float32())*0.4, true)
}
