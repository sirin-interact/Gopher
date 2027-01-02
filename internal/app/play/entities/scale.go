package entities

import (
	"cmp"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// mostSpread is how wide and high a being may get that looks for room when it grows. Larger ones keep their feet where they are.
const mostSpread = 4

// factor returns how much larger than usual the scale attribute makes a being.
func (s *Entities) factor(e *entity.Entity) float32 {
	l := LivingOf(e)
	if l == nil || l.data == nil || s.known.scale == registry.None {
		return 1
	}
	f := float32(l.Value(s.known.scale))
	switch s.data.Entities[e.Type].Class {
	case "EnderDragon":
		return 1
	case "Shulker":
		return min(f, shulkerWidest)
	}
	return f
}

// built returns the size and the height of the eyes that a being has in a pose.
func (s *Entities) built(e *entity.Entity, pose uint8, baby bool) (entity.Size, float32) {
	if s.prone(e, pose) {
		return s.Types.Size(e.Type, pose, false)
	}
	size, eyes := s.Types.Size(e.Type, pose, baby)
	f := s.factor(e)
	return entity.Size{Width: size.Width * f, Height: size.Height * f}, eyes * f
}

// misfits reports whether the scale of a being has changed since it was asked last.
func (s *Entities) misfits(e *entity.Entity, l *Living) bool {
	if l.fitted == l.rev {
		return false
	}
	l.fitted = l.rev
	return s.factor(e) != cmp.Or(l.scaled, 1)
}

// prone reports whether a pose has the same size for everybody: that of who sleeps, and of a player who dies.
func (s *Entities) prone(e *entity.Entity, pose uint8) bool {
	return s.known.sleeping != 0 && (pose == s.known.sleeping || pose == s.known.dying && s.Types.Info(e.Type).Is("Avatar"))
}

// refit gives a being the size that its scale says.
func (s *Entities) refit(e *entity.Entity) {
	l := LivingOf(e)
	l.scaled, l.fitted = s.factor(e), l.rev
	m, was := bodyOf(e), e.Body.Size
	if m != nil {
		m.rest.now = false
	}
	if s.reshape(e); m != nil {
		s.spreads(e, m, was)
		if x, ok := m.Nature.(*Shulker); ok {
			x.resize(s, e)
		}
	}
}

// reshape gives a living being the size of its pose.
func (s *Entities) reshape(e *entity.Entity) {
	switch x := e.Logic.(type) {
	case *Player:
		size, _ := s.built(e, e.Body.Pose, false)
		edit(e, func(b *entity.Body) { b.Size = size })
		if r := s.roomOf(e); r != nil {
			r.ents.Moved(e)
		}
	case *Stand:
		s.shape(e, x)
	default:
		if m := bodyOf(e); m != nil {
			s.resize(e, m)
		}
	}
}

// spreads finds room for a being if it has grown, as close to its old middle as it can.
func (s *Entities) spreads(e *entity.Entity, m *Mob, was entity.Size) {
	switch m.Nature.(type) {
	case *Slime, *SulfurCube:
		return
	}
	r, now := s.roomOf(e), e.Body.Size
	if r == nil || e.Vehicle != 0 || now.Height <= was.Height || now.Width > mostSpread || now.Height > mostSpread {
		return
	}
	if at, ok := r.space.Room(e.Body.Pos, was, now, entity.Stance{}); ok {
		if isShulker(e) {
			at = middle(blockAt(plus(at, geom.Vec3{Y: 0.5})))
		}
		edit(e, func(b *entity.Body) { b.Pos = at })
		r.ents.Moved(e)
	}
}

// refits is refit for a being that was alive with its logic at the beginning of the tick.
func (s *Entities) refits(e *entity.Entity, logic any) {
	if alive(e) && e.Logic == logic && s.roomOf(e) != nil {
		s.refit(e)
	}
}
