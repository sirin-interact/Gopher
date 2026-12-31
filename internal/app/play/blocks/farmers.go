package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// Composter reports whether there is a composter at a place, and whether it holds bone meal.
func (b *Blocks) Composter(l *tick.Level, at geom.BlockPos) (ready, ok bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(composter) {
		return false, false
	}
	return b.table.Get(s, block.Level) == compostReady, true
}

// Compost lets a being put single items into a composter at once, until it is full. It returns how many of them were used.
func (b *Blocks) Compost(l *tick.Level, at geom.BlockPos, waste []item.Stack, by *entity.Entity) (used int) {
	lvl := b.of(l)
	was := lvl.get(at)
	if !lvl.kind(was).is(composter) || b.table.Get(was, block.Level) >= compostReady {
		return 0
	}
	first := b.table.Get(was, block.Level)
	n := first
	for used < len(waste) && n < compostFull {
		layers, ok := lvl.rots(at, b.table.With(was, block.Level, n), waste[used], by)
		if lvl.get(at) != was {
			return used
		}
		if !ok {
			break
		}
		n = min(n+int(layers), compostFull)
		used++
	}
	lvl.heap(at, was, int32(n-first))
	return used
}

// EmptyComposter takes the bone meal out of a composter. It lies on top of it then.
func (b *Blocks) EmptyComposter(l *tick.Level, at geom.BlockPos) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	return lvl.kind(s).is(composter) && useComposter(lvl, at, s, nil) == done
}
