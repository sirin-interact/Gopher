package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	bellHears  = 32 // blocks to a raider that makes a bell resonate, and to villagers who hide
	bellShows  = 48 // blocks to the raiders that glow
	bellKeeps  = 60 // ticks for which it does not look again who is around
	bellWaits  = 6  // ticks from its stroke until it resonates
	bellHums   = 40 // ticks from then until the raiders glow
	bellGlows  = 60
	bellAlarms = 300
	bellSource = 4 // source of a sound
)

// bell is one that has been rung a short while ago.
type bell struct {
	at     geom.BlockPos
	around []*entity.Entity // villagers and raiders at its last look
	looked uint64           // tick of that
	due    uint64           // tick in which it resonates, or in which the raiders glow, 0 for none
	hums   bool
}

func (s *Service) bellRings(l *land, at geom.BlockPos) {
	i := slices.IndexFunc(l.bells, func(b bell) bool { return b.at == at })
	fresh := i < 0
	if fresh {
		i, l.bells = len(l.bells), append(l.bells, bell{at: at})
	}
	b, middle := &l.bells[i], block.Middle(at)
	if fresh || s.now-b.looked > bellKeeps {
		b.looked = s.now
		b.around = s.near(l, middle, bellShows, func(e *entity.Entity) bool { return s.isVillager(e) || entities.RaiderOf(e) != nil })
	}
	heard := false
	for _, e := range b.around {
		if !s.lives(l, e) || apart(e.Body.Pos, middle) > bellHears {
			continue
		}
		heard = heard || entities.RaiderOf(e) != nil
		s.env.Entities().Alarm(e, entities.BellRung, bellAlarms)
	}
	if b.hums {
		b.due = s.now + bellHums + 1
	} else if heard {
		b.due = s.now + bellWaits
	}
}

// runBells lets the bells resonate that were rung, and then their raiders glow.
func (s *Service) runBells(l *land) {
	var shown []bell
	l.bells = slices.DeleteFunc(l.bells, func(b bell) bool {
		return b.due == 0 && s.now-b.looked > bellKeeps || s.data.States[l.stateAt(b.at)].Block != s.known.bell
	})
	for i := range l.bells {
		b, middle := &l.bells[i], block.Middle(l.bells[i].at)
		if b.due == 0 || s.now < b.due {
			continue
		}
		if !b.hums {
			b.hums, b.due = true, s.now+bellHums
			s.env.Audience.Near(l.Level, middle, 16, nil, s.sound(middle, "minecraft:block.bell.resonate", bellSource, 1, 1))
			continue
		}
		b.hums, b.due = false, 0
		shown = append(shown, *b)
	}
	for _, b := range shown { // somebody who hears of it may ring others
		s.showRaiders(l, &b)
	}
}

// Hums returns for how many ticks a bell has been resonating, or -1 when it does not.
func (s *Service) Hums(level *tick.Level, at geom.BlockPos) int64 {
	if l := s.landOf(level); l != nil {
		for _, b := range l.bells {
			if b.at == at && b.hums {
				return max(int64(s.now+bellHums)-int64(b.due), 0)
			}
		}
	}
	return -1
}

func (s *Service) showRaiders(l *land, b *bell) {
	var raiders []*entity.Entity
	for _, e := range b.around {
		if entities.RaiderOf(e) != nil && s.lives(l, e) && apart(e.Body.Pos, block.Middle(b.at)) <= bellShows {
			raiders = append(raiders, e)
		}
	}
	for _, e := range s.herald.Resonating(l.Level, b.at, raiders) {
		if s.lives(l, e) && (entities.RaiderOf(e) == nil || s.herald.Revealing(l.Level, b.at, e) && s.lives(l, e)) {
			s.env.Entities().AddEffect(e, entities.Effect{ID: s.known.glowing, Ticks: bellGlows, Flags: entities.Visible | entities.Icon}, entities.ByUnknown, nil)
		}
	}
}
