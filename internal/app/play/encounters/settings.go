package encounters

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Settings is what the owner of a server decides about the bosses of one level. The empty one is the usual one.
type Settings struct {
	// Blocks within which players hear that a dragon dies or that a wither is ready, when not everybody does. 0 stands for the usual ones.
	DragonHeard, WitherHeard float64
	PodiumOnly               bool // a crystal that players put up elsewhere calls no dragon back, whatever stands on the podium
	LooseGuard               bool // crystals that somebody moves off their spikes while a dragon is on its way back stay safe for good, as in the game
	NoStrays                 bool // a dragon goes that is there without a podium when the fight of a land begins
}

func (s *Service) settings(l *land) Settings {
	if s.env.Settings == nil {
		return Settings{}
	}
	return s.env.Settings(l.Level)
}

// heard returns how far an event reaches that not everybody hears.
func (s *Service) heard(l *land, event registry.LevelEvent) float64 {
	set, reach := s.settings(l), 0.
	switch event {
	case s.known.dragonDies:
		reach = set.DragonHeard
	case s.known.witherSpawns:
		reach = set.WitherHeard
	}
	if reach > 0 {
		return reach
	}
	return inSight
}

// calls reports whether a crystal that somebody has put up may call a dragon back.
func (s *Service) calls(l *land, e *entity.Entity) bool {
	return !s.settings(l).PodiumOnly || l.fight == nil || l.fight.portal == nil || onPodium(*l.fight.portal, block.At(e.Body.Pos))
}

// onPodium reports whether a place is right above the podium around a portal.
func onPodium(portal, at geom.BlockPos) bool {
	return at.Y == portal.Y+1 && math.Hypot(float64(at.X-portal.X), float64(at.Z-portal.Z)) < podiumEdge
}

// dropStray takes the dragon away that is there without a podium, before anybody has looked at the land.
func (s *Service) dropStray(l *land) {
	if !l.fight.scan || !s.settings(l).NoStrays {
		return
	}
	if _, found := s.findPodium(l); found {
		return
	}
	if e := s.fightDragon(l); e != nil {
		s.env.Entities().Erase(e, entities.Dropped)
	}
}
