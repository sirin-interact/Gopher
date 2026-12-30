package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// crystalMind is what is known of an end crystal, which otherwise belongs to the entities.
type crystalMind struct {
	safe   bool           // nothing hurts it
	struck bool           // since the last run, so that is why it is gone
	by     *entity.Entity // whoever is to blame for that, may be nil
}

// loseCrystals finds out which crystals are there, and tells the dragons of those that broke since the last run.
func (s *Service) loseCrystals(l *land) {
	for _, e := range l.crystals.list {
		m := l.crystals.mind(e)
		if !s.here(l, e) && (e.Removed == entity.Killed || e.Removed == entity.Discarded) {
			s.crystalLost(l, e, *m)
		}
		m.struck, m.by = false, nil
	}
	l.crystals.refresh(l.ents)
}

// meetCrystals looks whether the crystals that players have put up call a dragon back.
func (s *Service) meetCrystals(l *land) {
	if slices.ContainsFunc(l.raised, func(e *entity.Entity) bool { return s.here(l, e) && s.calls(l, e) }) {
		s.tryRespawn(l)
	}
	clear(l.raised)
	l.raised = l.raised[:0]
}

// guardCrystals keeps the crystals on the spikes from harm while the dragon is on its way back.
func (s *Service) guardCrystals(l *land) {
	returns := l.fight != nil && l.fight.stage != ""
	for _, e := range l.crystals.list {
		m, safe := l.crystals.mind(e), returns && spikeUnder(under(e))
		if returns && m.safe && !safe && s.settings(l).LooseGuard {
			if e.Extra == nil {
				e.Extra = nbt.NewCompound()
			}
			e.Extra.PutBool("Invulnerable", true)
		}
		m.safe = safe
	}
}

// crystalBeam returns where the beam of a crystal ends, or nil when it has none.
func (s *Service) crystalBeam(e *entity.Entity) *geom.BlockPos {
	at, _ := e.Meta[s.known.beam].(*geom.BlockPos)
	return at
}

// aimCrystal gives a crystal a beam, or takes it away with nil.
func (s *Service) aimCrystal(e *entity.Entity, to *geom.BlockPos) {
	was := s.crystalBeam(e)
	switch {
	case to == nil && was != nil:
		e.Set(s.known.beam, nil)
	case to != nil && (was == nil || *was != *to):
		at := *to
		e.Set(s.known.beam, &at)
	}
}

// raiseCrystal brings a new crystal into the land, on top of a block.
func (s *Service) raiseCrystal(l *land, on geom.BlockPos) *entity.Entity {
	e := s.create(l, being("minecraft:end_crystal", podiumFoot(block.Next(on, geom.Up)), 0), entities.BySomebody)
	if e != nil {
		l.crystals.add(e)
	}
	return e
}
