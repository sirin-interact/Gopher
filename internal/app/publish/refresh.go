package publish

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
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
	w, later := &p.workers[0], p.stale[:0]
	for _, s := range p.stale {
		c, col := s.level.cells[s.pos], s.level.Blocks.Column(s.pos)
		if c == nil || col == nil || col.Status != world.Full {
			continue
		}
		f, raw := w.chunkWithBody(s.level, c)
		if f == nil {
			if !c.chunk.failed {
				later = append(later, s)
			}
			continue
		}
		var real *buf.Frame // for those who see everything
		if slices.ContainsFunc(p.viewers, func(v *Viewer) bool { return v.level == s.level && v.Has(s.pos) && p.trusts(v) }) {
			raw = nil // real may use the worker to encode a different view
			if real = w.real(s.level, c); real == nil {
				later = append(later, s)
				continue
			}
		}
		for _, v := range p.viewers {
			if v.level != s.level || !v.Has(s.pos) {
				continue
			}
			if v.awake {
				v.Send(&out.BatchStart{})
			}
			if real != nil && p.trusts(v) {
				v.Queue(real)
			} else {
				v.queueChunk(f, raw)
			}
			if v.awake {
				v.Send(&out.BatchEnd{Chunks: 1})
				v.open++
			}
		}
		if real != nil {
			real.Release()
		}
	}
	p.stale = later
}
