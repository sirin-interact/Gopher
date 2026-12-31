package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// frame is the shape that a wither is built in.
type frame struct {
	heads, base [3]geom.BlockPos
	foot        geom.BlockPos
	air         [2]geom.BlockPos // beside the foot
	yaw         float32          // of the wither
}

const (
	witherBuilt entities.Reason = "BUILD_WITHER"

	witherLeast = 2    // blocks above the bottom of the world from which on a dispenser builds
	witherRises = 0.55 // blocks from the bottom of the foot to a new wither
	witherSeen  = 50   // blocks around a new wither in which players get the credit

	witherStarts float32 = 100 // health
)

// framesAt returns all frames that have a place among their heads.
func framesAt(at geom.BlockPos) (list []frame) {
	for down := geom.Down; down <= geom.East; down++ {
		for _, row := range [...]geom.Face{geom.Up, geom.South, geom.East} {
			if block.AxisOf(row) == block.AxisOf(down) {
				continue
			}
			for n := int32(-1); n <= 1; n++ {
				f := frame{}
				if row != geom.South {
					f.yaw = 90
				}
				middle := block.Far(at, row, n)
				for i := range f.heads {
					f.heads[i] = block.Far(middle, row, int32(i)-1)
					f.base[i] = block.Next(f.heads[i], down)
				}
				f.foot = block.Next(f.base[1], down)
				f.air = [2]geom.BlockPos{block.Next(f.base[0], down), block.Next(f.base[2], down)}
				list = append(list, f)
			}
		}
	}
	return list
}

// wholeFrame reports whether a frame is there. It takes the skull at one place for granted.
func (s *Service) wholeFrame(l *land, f *frame, at geom.BlockPos) bool {
	for i := range f.heads {
		if f.heads[i] != at && !s.isSkull(l.stateAt(f.heads[i])) || !s.isFrameBase(l, f.base[i]) {
			return false
		}
	}
	return s.isFrameBase(l, f.foot) && s.air(l, f.air[0]) && s.air(l, f.air[1])
}

func (s *Service) isFrameBase(l *land, at geom.BlockPos) bool {
	return s.known.witherBase.has(s.table.Block(l.stateAt(at)))
}

// frameWith returns the frame that a skull at a place completes, or nil.
func (s *Service) frameWith(l *land, at geom.BlockPos) *frame {
	if s.difficulty(l) == peaceful {
		return nil
	}
	list := framesAt(at)
	if i := slices.IndexFunc(list, func(f frame) bool { return s.wholeFrame(l, &f, at) }); i >= 0 {
		return &list[i]
	}
	return nil
}

// frames turns what players have built in this tick into withers.
func (s *Service) frames(l *land) {
	for _, at := range l.placed {
		if !s.isSkull(l.stateAt(at)) {
			continue
		}
		if f := s.frameWith(l, at); f != nil {
			s.awakenWither(l, f, at)
		}
	}
}

// awakenWither makes a wither of a frame.
func (s *Service) awakenWither(l *land, f *frame, at geom.BlockPos) {
	foot := block.Middle(f.foot)
	foot.Y = float64(f.foot.Y) + witherRises
	var e *entity.Entity
	s.env.Entities().Built(slices.Concat(f.heads[:], f.base[:], []geom.BlockPos{f.foot}, f.air[:]), func() {
		e = s.create(l, being("minecraft:wither", foot, f.yaw).Put("Health", witherStarts).Put(witherChargeKey, witherCharge), witherBuilt)
	})
	if e == nil {
		return
	}
	if !s.isSkull(l.stateAt(at)) || !s.wholeFrame(l, f, at) { // whoever heard of it has taken a part away
		s.env.Entities().Erase(e, entities.Dropped)
		return
	}
	l.withers.add(e)
	e.Body.HeadYaw = s.rand.Float32()*360 - 180
	s.clearFrame(l, f, f.heads[0] == at)
	near := entity.Grow(e.Body.Box(), witherSeen, witherSeen, witherSeen)
	for _, p := range l.players {
		if s.here(l, e) && s.here(l, p.Entity) && entity.Overlap(near, p.Body.Box()) {
			s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:summoned_entity", Entity: e})
		}
	}
}

// clearFrame takes the blocks away, which is seen and heard column by column, also where there is only air.
func (s *Service) clearFrame(l *land, f *frame, rising bool) {
	var changes []blocks.Change
	var olds []registry.State
	for i, foot := range [...]geom.BlockPos{f.air[0], f.foot, f.air[1]} {
		for _, p := range [...]geom.BlockPos{f.heads[i], f.base[i], foot} {
			changes, olds = append(changes, blocks.Change{Pos: p, State: block.Air}), append(olds, l.stateAt(p))
		}
	}
	s.env.Blocks().SetAll(l.Level, slices.DeleteFunc(slices.Clone(changes), func(c blocks.Change) bool { return c.Pos == f.air[0] || c.Pos == f.air[1] }), true)
	for i := range changes {
		if !rising {
			i = 3*(2-i/3) + i%3
		}
		s.happen(l, block.Middle(changes[i].Pos), s.known.blockBreaks, int32(olds[i]))
	}
}

// DispenseSkull puts a wither skeleton skull in front of a dispenser when it completes a wither.
func (s *Service) DispenseSkull(at blocks.Place, way geom.Face) bool {
	l, to := s.landOf(at.Level), block.Next(at.Pos, way)
	if l == nil || to.Y < l.Dim.MinY+witherLeast || !s.air(l, to) || s.frameWith(l, to) == nil {
		return false
	}
	if !s.env.Blocks().Set(l.Level, to, s.table.Default(s.known.skullBlock), true) {
		return false
	}
	l.placed = append(l.placed, to) // the wither comes with the next run
	return true
}
