package publish

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type stale struct {
	level *level
	pos   geom.ChunkPos
}

// Refresh sends a chunk again to everyone who has it, with the next publish that has time for it.
func (p *Publisher) Refresh(l *tick.Level, at geom.ChunkPos) {
	if s := (stale{p.levelOf(l), at}); !slices.Contains(p.stale, s) {
		p.stale = append(p.stale, s)
	}
}

func (p *Publisher) refresh() {
	later := p.stale[:0]
	for _, s := range p.stale {
		c, col := s.level.cells[s.pos], s.level.Blocks.Column(s.pos)
		if c == nil || col == nil || col.Status != world.Full {
			continue
		}
		f := p.workers[0].chunk(s.level, c)
		if f == nil {
			if !c.chunk.failed {
				later = append(later, s)
			}
			continue
		}
		for _, v := range p.viewers {
			if v.level == s.level && v.Has(s.pos) {
				v.Send(&out.BatchStart{})
				v.link.Queue(f)
				v.Send(&out.BatchEnd{Chunks: 1})
				v.open++
			}
		}
	}
	p.stale = later
}
