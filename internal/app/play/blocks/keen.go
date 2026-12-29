package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Keen are the beings that hear noises as sculk does, such as wardens.
type Keen interface {
	Keen(*tick.Level) []*entity.Entity
	Hear(e *entity.Entity, what registry.ID, at geom.Vec3, by *entity.Entity)
}

const keenReach = 15 // blocks

// overhear lets the beings near hear a noise.
func (l *level) overhear(what registry.ID, radius int32, at geom.Vec3, by being, on state) {
	b := l.b
	if radius <= 0 || !b.alarming[what] || b.table.In(on, b.tags.Muffles) {
		return
	}
	reach := float64(min(radius, keenReach))
	for _, e := range b.env.Beings.Keen(l.Level) {
		ears := e.Body.Pos
		if e == by || squared(ears.X-at.X, ears.Y-at.Y, ears.Z-at.Z) > reach*reach || by != nil && b.quiet(by, what) {
			continue
		}
		if ears.Y += float64(b.env.Beings.Describe(e).Eyes); !l.muffled(at, block.At(ears)) {
			b.env.Beings.Hear(e, what, at, by)
		}
	}
}

// keenAround adds the chunks around those beings to the audience of a level.
func (l *level) keenAround() {
	for _, e := range l.b.env.Beings.Keen(l.Level) {
		at := block.At(e.Body.Pos).Chunk()
		for x := at.X - 1; x <= at.X+1; x++ {
			for z := at.Z - 1; z <= at.Z+1; z++ {
				l.audience[geom.ChunkPos{X: x, Z: z}] = true
			}
		}
	}
}
