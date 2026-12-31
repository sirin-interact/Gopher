package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	raidOmenTicks = 600
	worstOmen     = 5                    // higher levels of a raid change nothing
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
		s.omenTurns(l, p)
	}
}

// omenIsOver reports whether the raid omen of a player is in its last tick.
func (s *Service) omenIsOver(p *entities.Player) bool {
	return slices.ContainsFunc(p.Effects(), func(x entities.Effect) bool { return x.ID == s.known.raidOmen && x.Ticks == 1 })
}

// omensWork reports whether bad omens become raid omens, which they also do without the rule for raids.
func (s *Service) omensWork(l *land) bool { return !l.noRaids && s.difficulty(l) != peaceful }

func (s *Service) omenTurns(l *land, p *entities.Player) {
	bad, raid, at := p.Effect(s.known.badOmen), p.Effect(s.known.raidOmen), under(p.Entity)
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

// omenComesTrue begins a raid where the omen began, or makes one worse. Nothing comes of an omen without a place.
func (s *Service) omenComesTrue(l *land, p *entities.Player) {
	level := min(p.Effect(s.known.raidOmen), worstOmen)
	saved, _ := p.Kept().Get(omenPlace)
	p.Kept().Delete(omenPlace)
	v, _ := saved.([]int32)
	if len(v) != 3 || !s.omensWork(l) || !s.rule(l, "minecraft:raids") {
		return
	}
	at := geom.BlockPos{X: v[0], Y: v[1], Z: v[2]}
	if !s.raidsBegin(l, at) {
		return
	}
	r := s.raidNear(l, at)
	if r == nil { // a long village may have one at its other end
		r = s.raidNear(l, s.villageMiddle(l, at))
	}
	if r == nil {
		s.beginRaid(l, p, at, level)
	} else if r.status == ongoing && r.level < worstOmen && s.herald.Raiding(l.Level, r.report(), p) {
		r.level = min(r.level+level, worstOmen)
	}
}
