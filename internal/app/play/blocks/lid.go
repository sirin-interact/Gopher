package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	lidPace   = 0.1  // of its way in a tick
	lidMargin = 0.01 // blocks that it pushes farther than it gets
	lidHeight = 0.5  // blocks that an open lid reaches out
)

// lid is that of a shulker box which is not shut.
type lid struct {
	at   pos
	box  blockEntity
	open float32 // from 0 to 1
}

func (l *level) watchLid(p pos) {
	if e := l.entity(p); e != nil && !slices.ContainsFunc(l.boxes, func(x lid) bool { return x.box == e }) {
		l.boxes = append(l.boxes, lid{at: p, box: e})
	}
}

// stretchLids lets the lids of shulker boxes go up and down for a tick. One that opens takes along what is in front of it, through a whole
// block, and stands in the way of everything as far as it has got.
func (l *level) stretchLids() {
	all, _ := l.Ents.(*entity.Index)
	if len(l.boxes) == 0 || all == nil || l.settings.StillEntities {
		return
	}
	all.Lids = all.Lids[:0]
	l.boxes = slices.DeleteFunc(l.boxes, func(x lid) bool { return !l.loaded(x.at) || l.entity(x.at) != x.box })
	for i := range l.boxes {
		x := &l.boxes[i]
		way, was := l.b.table.Facing(l.get(x.at)), x.open
		front := block.Next(x.at, way)
		if x.box.Data.(*Storage).lid > 0 {
			x.open = min(was+lidPace, 1)
		} else {
			x.open = max(was-lidPace, 0)
		}
		if x.open > 0 {
			all.Lids = append(all.Lids, lidPart(front, way, 0, float64(x.open)*lidHeight))
		}
		if x.open <= was {
			continue
		}
		d, to := float64(x.open)-float64(was)+lidMargin, block.Toward(way)
		l.visit(lidPart(front, way, float64(was), float64(x.open)), func(being) bool { return true }, func(e being) { l.shove(e, geom.Vec3{X: to.X * d, Y: to.Y * d, Z: to.Z * d}) })
	}
	l.boxes = slices.DeleteFunc(l.boxes, func(x lid) bool { return x.open == 0 })
}

// lidPart is the part of the block at a place between two distances from the side where way comes in.
func lidPart(at pos, way face, from, to float64) geom.AABB {
	b := block.Cube
	switch way {
	case geom.Down:
		b.Min.Y, b.Max.Y = 1-to, 1-from
	case geom.Up:
		b.Min.Y, b.Max.Y = from, to
	case geom.North:
		b.Min.Z, b.Max.Z = 1-to, 1-from
	case geom.South:
		b.Min.Z, b.Max.Z = from, to
	case geom.West:
		b.Min.X, b.Max.X = 1-to, 1-from
	case geom.East:
		b.Min.X, b.Max.X = from, to
	}
	return block.Placed(b, at)
}
