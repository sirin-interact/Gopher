package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	raidOmenTicks = 600
	worstOmen     = 5 // higher levels of a raid change nothing
	omenEvery     = 20
	omenPlace     = "raid_omen_position" // in the file of a player
)

// runOmens turns bad omens into raid omens in villages, and those into raids.
func (s *Service) runOmens(l *land) {
	for _, p := range l.players {
		if !s.here(l, p.Entity) || p.Dead() || p.Mode == entities.Spectator {
			continue
		}
		if p.Effect(s.known.raidOmen) > 0 && s.omenIsOver(p) {
			s.omenComesTrue(l, p)
		}
		if (s.now+uint64(p.ID))%omenEvery == 0 {
			s.omenTurns(l, p)
		}
	}
}

// omenIsOver reports whether the raid omen of a player is in its last tick.
func (s *Service) omenIsOver(p *entities.Player) bool {
	return slices.ContainsFunc(p.Effects(), func(x entities.Effect) bool { return x.ID == s.known.raidOmen && x.Ticks == 1 })
}

func (s *Service) omensWork(l *land) bool {
	return !l.noRaids && s.rule(l, "minecraft:raids") && s.difficulty(l) != peaceful
}

func (s *Service) omenTurns(l *land, p *entities.Player) {
	bad, raid := p.Effect(s.known.badOmen), p.Effect(s.known.raidOmen)
	if raid == 0 {
		p.Kept().Delete(omenPlace) // milk or death has ended the omen
	}
	at := under(p.Entity)
	if bad == 0 || bad < raid || !s.omensWork(l) || !s.inVillage(l, at, 1) {
		return
	}
	if r := s.raidNear(l, at); r != nil && r.level >= worstOmen {
		return
	}
	ents := s.env.Entities()
	if ents.AddEffect(p.Entity, entities.Effect{ID: s.known.raidOmen, Level: bad - 1, Ticks: raidOmenTicks, Flags: entities.Visible | entities.Icon}, entities.ByUnknown, nil) {
		p.Kept().Put(omenPlace, []int32{at.X, at.Y, at.Z})
		ents.RemoveEffect(p.Entity, s.known.badOmen, entities.ByUnknown)
	}
}

// omenComesTrue begins a raid where the omen began, or makes one worse that has not started yet.
func (s *Service) omenComesTrue(l *land, p *entities.Player) {
	at, level := under(p.Entity), min(p.Effect(s.known.raidOmen), worstOmen)
	saved, _ := p.Kept().Get(omenPlace)
	if v, _ := saved.([]int32); len(v) == 3 {
		at = geom.BlockPos{X: v[0], Y: v[1], Z: v[2]}
	}
	p.Kept().Delete(omenPlace)
	if l.quiet || !s.omensWork(l) {
		return
	}
	r := s.raidNear(l, at)
	if r == nil { // a long village may have one at its other end
		r = s.raidNear(l, s.villageMiddle(l, at))
	}
	if r == nil {
		s.beginRaid(l, p, at, level)
	} else if !r.started && s.herald.Raiding(l.Level, r.report(), p) {
		r.level = min(r.level+level, worstOmen)
	}
}
