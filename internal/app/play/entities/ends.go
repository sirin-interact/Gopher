package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// findEnds takes down where the levels end in this tick.
func (s *Entities) findEnds(*tick.Tick) {
	if s.env.Edges == nil {
		return
	}
	for _, r := range s.rooms {
		if r != nil {
			b := &r.ends
			b.West, b.North, b.East, b.South = s.env.Edges(r.Level)
		}
	}
}

// Border returns where a level ends for what moves in it. It follows the border from tick to tick.
func (s *Entities) Border(l *tick.Level) *entity.Border { return &s.rooms[l.Index].ends }
