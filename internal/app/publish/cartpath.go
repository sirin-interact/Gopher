package publish

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// cartFeature is the experiment in which clients let minecarts follow the way that they are told.
const cartFeature = "minecraft:minecart_improvements"

// glider is a minecart of the experiment. It gives the pieces of its last tick only once.
type glider interface {
	TakePath() (way []out.CartStep, ok bool)
}

// refreshTicks is how long a cart may stand still until its place is repeated.
const refreshTicks = 60

func stepTo(b *entity.Body) out.CartStep {
	return out.CartStep{Pos: b.Pos, Vel: b.Vel, Rot: b.Rot, Weight: 1}
}

// glide is move for a minecart of the experiment.
func (w *worker) glide(dst []byte, t *tracked, way []out.CartStep) []byte {
	m, b := &t.motion, &t.entity.Body
	due := m.urgent || t.entity.MetaDirt != 0 || (w.p.now+uint64(t.id))%t.interval == 0
	here := stepTo(b)
	if n := len(way); n > 0 {
		m.way, m.last = append(m.way, way...), here
		m.last.Pos = way[n-1].Pos
	}
	if m.quiet++; here.Pos != m.last.Pos || here.Rot != m.last.Rot || here.Vel != m.last.Vel || due && len(m.way) == 0 && m.quiet >= refreshTicks {
		m.way = append(m.way, here)
	}
	m.last = here
	if !due {
		return dst
	}
	if len(m.way) > 0 {
		w.gliding = out.CartPath{ID: int32(t.id), Steps: m.way}
		dst = w.append(dst, &w.gliding)
		m.way, m.quiet = m.way[:0], 0
	}
	m.now, m.velocity, m.urgent, m.riding = m.pose(b), b.Vel, false, false
	return dst
}
