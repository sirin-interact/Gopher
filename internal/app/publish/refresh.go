package publish

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

type stale struct {
	level *level
	pos   geom.ChunkPos
}

// Refresh sends a chunk again with the next publish to everyone who has it.
func (p *Publisher) Refresh(l *tick.Level, at geom.ChunkPos) {
	p.stale = append(p.stale, stale{p.levelOf(l), at})
}

func (p *Publisher) refresh() {
	for _, s := range p.stale {
		c := s.level.cells[s.pos]
		if c == nil {
			continue
		}
		f := p.workers[0].chunk(s.level, c)
		if f == nil {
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
	p.stale = p.stale[:0]
}
