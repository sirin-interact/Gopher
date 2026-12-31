package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Angling is what a plugin may decide about the bobber of a fishing rod.
type Angling struct {
	WaitLeast, WaitMost   int32 // ticks until a fish comes
	LureLeast, LureMost   int32 // ticks that it then takes to bite
	AngleLeast, AngleMost float32
	Reach                 float32 // blocks from its player
	Lure                  bool    // the enchantment of the rod counts
	Sky, Rain             bool    // what is above the water counts
}

// Angling returns how a bobber fishes.
func (s *Entities) Angling(e *entity.Entity) Angling {
	h, ok := e.Logic.(*Bobber)
	if ok && h.own != nil {
		return *h.own
	}
	a := Angling{WaitLeast: 100, WaitMost: 600, LureLeast: 20, LureMost: 80, AngleMost: 360, Reach: lineLength, Lure: true, Sky: true, Rain: true}
	if r := s.roomOf(e); r != nil {
		a.WaitLeast, a.WaitMost = r.set.BiteLeast, max(r.set.BiteLeast, r.set.BiteMost)
	}
	return a
}

// SetAngling reports false for what is no bobber or makes no sense.
func (s *Entities) SetAngling(e *entity.Entity, a Angling) bool {
	h, ok := e.Logic.(*Bobber)
	if !ok || a.WaitLeast < 0 || a.WaitMost < a.WaitLeast || a.LureLeast < 0 || a.LureMost < a.LureLeast || !(a.AngleMost >= a.AngleLeast) || !(a.Reach >= 0) {
		return false
	}
	h.own = &a
	return true
}

// Hooked is how far a fish has come. Left counts the ticks of the phase, 0 before the first one.
type Hooked struct {
	On      entity.ID // what hangs on the bobber, or 0
	State   HookState
	Open    bool // treasure may bite
	Waiting int32
	Coming  int32
}

func HookOf(e *entity.Entity) (x Hooked, ok bool) {
	h, ok := e.Logic.(*Bobber)
	if !ok {
		return x, false
	}
	x.On, x.State, x.Open = h.on, h.state, h.open || h.phase == waiting && h.left == 0
	switch h.phase {
	case waiting:
		x.Waiting = max(h.left, 0)
	case coming:
		x.Coming = max(h.left, 0)
	}
	return x, true
}

// Await lets a fish come after so many ticks, or bite after them.
func Await(e *entity.Entity, ticks int32, bite bool) bool {
	h, ok := e.Logic.(*Bobber)
	if !ok || ticks < 0 {
		return false
	}
	h.phase, h.left, h.open = waiting, ticks, true
	if bite {
		h.phase, h.left = coming, max(ticks, 1)
	}
	return true
}

// Hang puts something on a bobber, nil for nothing.
func Hang(e, on *entity.Entity) bool {
	h, ok := e.Logic.(*Bobber)
	if !ok {
		return false
	}
	h.sits, h.nibble = h.sits && on != nil && on.ID == h.on, nibble{}
	if h.on = 0; on != nil {
		h.on = on.ID
	}
	return true
}

// Tug pulls what hangs on a bobber to its player.
func (s *Entities) Tug(e *entity.Entity) bool {
	h, ok := e.Logic.(*Bobber)
	r := s.roomOf(e)
	if !ok || r == nil {
		return false
	}
	p, _ := s.playerOf(r.ents.ByID(h.owner))
	o := r.ents.ByID(h.on)
	if p == nil || o == nil {
		return false
	}
	s.pullIn(p, e, o)
	return true
}

// Reel takes a bobber in like its player does. It returns false when a listener refuses.
func (s *Entities) Reel(e *entity.Entity, off bool) bool {
	h, ok := e.Logic.(*Bobber)
	r := s.roomOf(e)
	if !ok || r == nil {
		return false
	}
	p, _ := s.playerOf(r.ents.ByID(h.owner))
	return p != nil && s.reel(p, e, h, off)
}

// comes returns from where the next fish comes, as an angle.
func (s *Entities) comes(a *Angling) float64 {
	return (float64(a.AngleLeast) + s.rand.Float64()*float64(a.AngleMost-a.AngleLeast)) * math.Pi / 180
}

func (a *Angling) reaches(from, to geom.Vec3) bool {
	return between(from, to) <= float64(a.Reach)*float64(a.Reach)
}
