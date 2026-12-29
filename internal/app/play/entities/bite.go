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
	fishSight  = 32  // blocks from which one sees the water move
	fishPace   = 0.1 // blocks per tick
	fishTurn   = 0.2 // most radians per tick
	rippleOdds = 7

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
		h.angle += (s.rand.Float64()*2 - 1) * fishTurn
		s.stir(r, e, h.angle, float64(h.left)*fishPace, "minecraft:fishing")
	case h.phase == waiting && s.rand.IntN(rippleOdds) == 0:
		s.stir(r, e, s.rand.Float64()*2*math.Pi, 2.5+s.rand.Float64()*3.5, "minecraft:splash")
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
		s.sound(r.Level, e.Body.Pos, "minecraft:entity.fishing_bobber.splash", sourceNeutral, 0.25, 0.6+s.rand.Float32()*0.8)
		s.sprinkle(r, "minecraft:bubble", e.Body.Pos, 6)
		s.sprinkle(r, "minecraft:fishing", e.Body.Pos, 6)
	case was == biting && !agrees(FailedAttempt) && s.in(r, e):
		h.phase, h.left = biting, some(20, 40)
	}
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

// stir shows that something moves in the water around a bobber.
func (s *Entities) stir(r *room, e *entity.Entity, angle, far float64, particle key.Key) {
	at := plus(e.Body.Pos, geom.Vec3{X: math.Sin(angle) * far, Z: math.Cos(angle) * far})
	p := blockAt(at)
	state, _ := r.Blocks.Get(p)
	if deep, _ := r.space.Fluids(state, p); deep > 0 {
		at.Y = float64(p.Y) + float64(deep)
		s.sprinkle(r, particle, at, 2)
	}
}

func (s *Entities) sprinkle(r *room, particle key.Key, at geom.Vec3, n int32) {
	s.env.Audience.Near(r.Level, at, fishSight, nil, &out.Particles{Type: s.data.ID("minecraft:particle_type", particle), At: at, Spread: [3]float32{0.1, 0, 0.1}, Speed: 0.05, Count: n})
}
