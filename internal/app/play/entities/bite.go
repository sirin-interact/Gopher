package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// nibble is how far a fish has come.
type nibble struct {
	phase phase
	left  int32   // ticks of the phase, 0 while waiting for a new time
	angle float64 // from where the fish comes
	open  bool    // treasure may bite
}

type phase uint8

const (
	waiting phase = iota
	coming
	biting
)

const (
	fishSight  = 32     // blocks from which one sees the water move
	fishPace   = 0.1    // blocks per tick
	fishTurn   = 0.1604 // most radians per tick
	bubbleOdds = 0.15   // share of the ticks

	// As in package blocks.
	leastWarmth = 0.15 // below it snows
	hillside    = 80
	chill       = 0.05 / 40 // for every block above the hillside
)

// wait lets a fish come closer, bite and get away again.
func (s *Entities) wait(r *room, p *Player, e *entity.Entity, h *Bobber) {
	some := func(least, most int32) int32 { return least + s.rand.Int32N(most-least+1) }
	agrees := func(state FishState) bool {
		return s.env.Listener.Fishing(p, &Catch{State: state, Hook: e}) && s.in(r, e)
	}
	how := s.Angling(e)
	if h.phase == waiting && h.left <= 0 {
		h.left, h.open = some(how.WaitLeast, how.WaitMost), true
		if how.Lure {
			h.left -= h.lure
		}
		return
	}
	h.left -= s.pace(r, e, h.phase, &how)
	switch {
	case h.phase == coming:
		h.angle += (s.rand.Float64() - s.rand.Float64()) * fishTurn
		s.trail(r, e, h.angle, float64(h.left)*fishPace)
	case h.phase == waiting && s.rand.Float64() < stirs(h.left):
		if at, ok := s.ripples(r, e, s.rand.Float64()*2*math.Pi, 2.5+s.rand.Float64()*3.5); ok {
			s.sprinkle(r, "minecraft:splash", at, [3]float32{0.1, 0, 0.1}, 0, 2+s.rand.Int32N(2))
		}
	}
	if h.left > 0 {
		return
	}
	was := h.phase
	h.phase, h.left = waiting, 0
	switch {
	case was == waiting && agrees(Lured):
		h.phase, h.left, h.angle = coming, some(how.LureLeast, how.LureMost), s.comes(&how)
	case was == coming && agrees(Bite):
		h.phase, h.left = biting, some(20, 40)
		at := e.Body.Pos
		s.dips(r, e, h)
		s.sound(r.Level, at, "minecraft:entity.fishing_bobber.splash", sourceNeutral, 0.25, 1+(s.rand.Float32()-s.rand.Float32())*0.4)
		for _, particle := range [...]key.Key{"minecraft:bubble", "minecraft:fishing"} {
			s.sprinkle(r, particle, plus(at, geom.Vec3{Y: 0.5}), [3]float32{0.25, 0, 0.25}, 0.2, 6)
		}
	case was == biting && !agrees(FailedAttempt) && s.in(r, e):
		h.phase, h.left = biting, some(20, 40)
	}
}

// stirs is the share of the ticks in which the water moves somewhere. It grows as the fish gets near, in three steps.
func stirs(left int32) float64 {
	const usual = 0.15
	switch near := float64(left); {
	case left < 20:
		return usual + (20-near)*0.05
	case left < 40:
		return usual + (40-near)*0.02
	case left < 60:
		return usual + (60-near)*0.01
	}
	return usual
}

// pace is how much of the time goes by in one tick: more in the rain, less without the sky.
func (s *Entities) pace(r *room, e *entity.Entity, now phase, how *Angling) int32 {
	above, n := beside(blockAt(e.Body.Pos), geom.Up), int32(1)
	if now == biting {
		return n
	}
	if how.Rain && s.rained(r, above) && s.rand.IntN(4) == 0 {
		n++
	}
	if how.Sky && !r.Open(above) && s.rand.IntN(2) == 0 {
		n--
	}
	return n
}

// rained reports whether rain falls on a place.
func (s *Entities) rained(r *room, p geom.BlockPos) bool {
	c := r.Blocks.Column(p.Chunk())
	if !r.raining || c == nil || c.Height(world.MotionBlocking, p.X, p.Z) > p.Y {
		return false
	}
	values, biome := s.data.Reg[biomes].Values, c.Biome(p.X, p.Y, p.Z)
	if biome < 0 || int(biome) >= len(values) {
		return false
	}
	wet, _ := values[biome].Bool("has_precipitation")
	warmth, _ := values[biome].Float64("temperature")
	return wet && warmth-float64(max(p.Y-hillside, 0))*chill >= leastWarmth
}

// openWater reports whether there is only still water and then only air around a place, which is what treasure needs.
func (w *worker) openWater(p geom.BlockPos) bool {
	const side, layers = 5, 4
	d, wet := w.s.data, true // up to the first layer of air
	for i := range int32(layers * side * side) {
		at := geom.BlockPos{X: p.X + i%side - side/2, Y: p.Y - 1 + i/(side*side), Z: p.Z + i/side%side - side/2}
		state, _ := w.room.Blocks.Get(at)
		about := &d.States[state]
		deep, _ := w.space.Fluids(state, at)
		still := deep > 0 && d.Fluids[about.Fluid].Source && len(d.Shapes[about.Collision]) == 0
		if i > 0 && i%(side*side) == 0 {
			wet = wet && still
		}
		if wet && !still || !wet && about.Flags&registry.Air == 0 && d.BlockOf(state).Key != "minecraft:lily_pad" {
			return false
		}
	}
	return true
}

// ripples finds the top of the water in some direction from a bobber.
func (s *Entities) ripples(r *room, e *entity.Entity, angle, far float64) (at geom.Vec3, ok bool) {
	at = plus(e.Body.Pos, geom.Vec3{X: math.Sin(angle) * far, Z: math.Cos(angle) * far})
	p := blockAt(at)
	at.Y = float64(p.Y) + 1
	state, _ := r.Blocks.Get(p)
	if s.data.Version.Data <= dryTrails {
		return at, s.data.BlockOf(state).Key == "minecraft:water"
	}
	deep, _ := r.space.Fluids(state, p)
	return at, deep > 0
}

// dryTrails is the last data version in which fish leave no trail in blocks that only hold water. It is that of 26.3.
const dryTrails = 5023

// trail shows that a fish comes closer.
func (s *Entities) trail(r *room, e *entity.Entity, angle, far float64) {
	at, ok := s.ripples(r, e, angle, far)
	if !ok {
		return
	}
	x, z := float32(math.Sin(angle)), float32(math.Cos(angle))
	if s.rand.Float64() < bubbleOdds {
		s.sprinkle(r, "minecraft:bubble", plus(at, geom.Vec3{Y: -0.1}), [3]float32{x, 0.1, z}, 0, 1)
	}
	for _, side := range [...]float32{0.04, -0.04} {
		s.sprinkle(r, "minecraft:fishing", at, [3]float32{z * side, 0.01, -x * side}, 1, 0)
	}
}

func (s *Entities) sprinkle(r *room, particle key.Key, at geom.Vec3, spread [3]float32, speed float32, n int32) {
	s.env.Audience.Near(r.Level, at, fishSight, nil, &out.Particles{Type: s.data.ID("minecraft:particle_type", particle), At: at, Spread: spread, Speed: speed, Count: n})
}
