package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// aim is what is known of a hit on a dragon before the entities hear of it.
type aim struct {
	dragon entity.ID
	part   int            // index into the parts of the dragon, or -1
	direct *entity.Entity // what flew, nil for a blow
	whole  bool           // the damage of a lost crystal, which counts in full
	ends   bool           // the last blow, which we deal ourselves
}

// Beings has to be the listener of the entities. It asks next, which may be nil.
func (s *Service) Beings(next entities.Listener) entities.Listener {
	if next == nil {
		next = entities.Quiet{}
	}
	s.ears = next
	return beings{next, s}
}

// Ground has to be the listener of the blocks. It asks next, which may be nil.
func (s *Service) Ground(next blocks.Listener) blocks.Listener {
	if next == nil {
		next = blocks.Quiet{}
	}
	s.floor = next
	return ground{next, s}
}

type beings struct {
	entities.Listener
	s *Service
}

func (b beings) Hurting(e *entity.Entity, h *entities.Hit) bool {
	s, next, k := b.s, b.Listener, &b.s.known
	l := s.landWith(e)
	if l == nil {
		return next.Hurting(e, h)
	}
	switch e.Type {
	case k.wither:
		if h.Warded = !s.hitsWither(l, e, h); h.Warded || !next.Hurting(e, h) {
			return false
		}
		if !h.Refused {
			s.witherHit(l, e, h)
		}
		return true
	case k.dragon:
		if !s.hitsDragon(l, e, h) || !next.Hurting(e, h) {
			return false
		}
		if !h.Refused {
			s.dragonHit(l, e, h)
		}
		return true
	case k.crystal:
		m := l.crystals.mind(e)
		if m.safe || !next.Hurting(e, h) {
			return false
		}
		m.struck, m.by = true, h.By
		if !k.holdsOn && k.blasts.has(h.Type) && l.fight != nil && slices.Contains(l.fight.crystals, e.UUID) {
			s.stopRespawn(l) // at once, so the explosion spares what falls off the podium
		}
		return true
	}
	if !next.Hurting(e, h) {
		return false
	}
	if _, _, raids := raidOf(e); raids && !h.Refused {
		s.raiderHurt(l, e)
	}
	return true
}

// Shoving leaves a dragon alone that does not fly around.
func (b beings) Shoving(e, by *entity.Entity, why entities.Shove, strength float64, push geom.Vec3) (geom.Vec3, bool) {
	if e.Type == b.s.known.dragon && !b.s.known.drifts && dragonRests(dragonPhase(e)) {
		return push, false
	}
	return b.Listener.Shoving(e, by, why, strength, push)
}

func (b beings) Dying(e *entity.Entity, d *entities.Death) bool {
	s, next := b.s, b.Listener
	l := s.landWith(e)
	if l == nil {
		return next.Dying(e, d)
	}
	switch e.Type {
	case s.known.wither:
		s.witherDies(l, e, d)
		if !next.Dying(e, d) {
			return false
		}
		l.starDue = true
		return true
	case s.known.dragon:
		return s.dragonDies(l, e, d, func() bool { return next.Dying(e, d) })
	}
	_, _, raids := raidOf(e)
	if !next.Dying(e, d) {
		return false
	}
	if raids {
		s.raiderDied(l, e, d.Source.By)
	}
	s.leaveRose(l, e)
	return true
}

// Stays reports whether something is a boss, which no portal takes out of its land.
func (s *Service) Stays(e *entity.Entity) bool {
	return e.Type == s.known.wither || e.Type == s.known.dragon
}

// Teleporting keeps the bosses in their land. Plugins and commands may still move them.
func (b beings) Teleporting(e *entity.Entity, to *entities.Place, cause string) bool {
	if b.s.Stays(e) {
		switch cause {
		case entities.ThroughNether, entities.ThroughEnd, entities.ThroughGateway:
			return false
		}
	}
	return b.Listener.Teleporting(e, to, cause)
}

func (b beings) Appearing(e *entity.Entity, st item.Stack) bool {
	if !b.Listener.Appearing(e, st) {
		return false
	}
	// What the dead leave appears only after Dying.
	if l := b.s.landWith(e); l != nil && l.starDue && st.Item == b.s.known.star {
		e.Logic.(*entities.Item).SetAge(witherStarAge)
	}
	return true
}

// Striking remembers which part of a dragon was hit for the damage that follows.
func (b beings) Striking(e *entity.Entity, h *entities.Impact) bool {
	s := b.s
	s.aim = aim{}
	if !b.Listener.Striking(e, h) {
		return false
	}
	if o := h.Entity; o != nil && o.Type == s.known.dragon {
		part, _ := closestPart(o, h.At)
		s.aim = aim{dragon: o.ID, part: part, direct: e}
	}
	return true
}

// Priming lets blue skulls explode in their own way.
func (b beings) Priming(e *entity.Entity, power *float32, fire *bool) bool {
	if !b.Listener.Priming(e, power, fire) {
		return false
	}
	if e != nil && e.Type == b.s.known.skull {
		if l := b.s.landWith(e); l != nil && b.s.here(l, e) && b.s.blueBlast(l, e, *power, *fire) {
			return false
		}
	}
	return true
}

// Setting takes note of the crystals that players put up, which are not there yet.
func (b beings) Setting(p *entities.Player, e *entity.Entity, on geom.BlockPos, side geom.Face, off bool) bool {
	if !b.Listener.Setting(p, e, on, side, off) {
		return false
	}
	if l := b.s.landWith(p.Entity); l != nil && e.Type == b.s.known.crystal {
		l.raised = append(l.raised, e)
	}
	return true
}

type ground struct {
	blocks.Listener
	s *Service
}

// Placing only takes note of skulls, because the old block comes back once more after the question.
func (g ground) Placing(p blocks.Player, at blocks.Place, old registry.State, more []blocks.Change, against geom.BlockPos, off bool) bool {
	if !g.Listener.Placing(p, at, old, more, against, off) {
		return false
	}
	if l := g.s.landOf(at.Level); l != nil && g.s.isSkull(at.State) && !slices.Contains(l.placed, at.Pos) {
		l.placed = append(l.placed, at.Pos)
	}
	return true
}

// Ringing takes note of bells for the raiders around them.
func (g ground) Ringing(at blocks.Place, side geom.Face, by *entity.Entity) bool {
	if !g.Listener.Ringing(at, side, by) {
		return false
	}
	if l := g.s.landOf(at.Level); l != nil {
		g.s.bellRings(l, at.Pos)
	}
	return true
}

// isSkull reports whether a block is a head for a wither.
func (s *Service) isSkull(st registry.State) bool {
	b := s.data.States[st].Block
	return b == s.known.skullBlock || b == s.known.wallSkull
}

// stateAt returns the block at a place, air where nothing is loaded.
func (l *land) stateAt(at geom.BlockPos) registry.State {
	st, _ := l.Blocks.Get(at)
	return st
}

// air reports whether nothing at all is at a loaded place.
func (s *Service) air(l *land, at geom.BlockPos) bool {
	st, ok := l.Blocks.Get(at)
	return ok && s.table.Any(st, registry.Air)
}

// under returns the block at the feet of an entity.
func under(e *entity.Entity) geom.BlockPos { return block.At(e.Body.Pos) }
