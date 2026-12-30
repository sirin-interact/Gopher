package encounters

import (
	"iter"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	villageReach = 64 // blocks to what counts for the middle of a village
	villageStray = 2  // sections that the center of a raid may move at once
)

// homes goes through the beds, bells and places of work that the villagers of a land have claimed, some of them more than once.
func (s *Service) homes(l *land) iter.Seq[geom.BlockPos] {
	return func(yield func(geom.BlockPos) bool) {
		l.villagers.refresh(l.ents)
		for _, e := range l.villagers.list {
			if entities.LivingOf(e).Dead() {
				continue
			}
			for _, at := range entities.ClaimsOf(e) {
				st, loaded := l.Blocks.Get(at.Pos)
				if at.Dim == l.Dim.Key && (!loaded || s.known.homes.has(s.data.States[st].Block)) && !yield(at.Pos) {
					return
				}
			}
		}
	}
}

// section is a cube of 16 blocks to each side.
type section struct{ x, y, z int32 }

func sectionOf(at geom.BlockPos) section { return section{at.X >> 4, at.Y >> 4, at.Z >> 4} }

// claims are the sections in which villagers have claimed something, as they were in one tick.
type claims struct {
	in    map[section]struct{}
	since uint64 // tick
}

// inVillage reports whether villagers have claimed something up to reach sections away from a place, to each side, up and down.
// It looks at all villagers once in a tick, however many players and monsters ask.
func (s *Service) inVillage(l *land, at geom.BlockPos, reach int32) bool {
	if x := &l.claims; x.in == nil || x.since != s.now {
		if x.since = s.now; x.in == nil {
			x.in = map[section]struct{}{}
		}
		clear(x.in)
		for p := range s.homes(l) {
			x.in[sectionOf(p)] = struct{}{}
		}
	}
	if len(l.claims.in) == 0 {
		return false
	}
	middle := sectionOf(at)
	for x := middle.x - reach; x <= middle.x+reach; x++ {
		for y := middle.y - reach; y <= middle.y+reach; y++ {
			for z := middle.z - reach; z <= middle.z+reach; z++ {
				if _, ok := l.claims.in[section{x, y, z}]; ok {
					return true
				}
			}
		}
	}
	return false
}

func (s *Service) isVillager(e *entity.Entity) bool {
	return e.Type == s.known.villager && !entities.LivingOf(e).Dead()
}

// villageMiddle returns the middle of all that is claimed around a place, or the place itself.
func (s *Service) villageMiddle(l *land, at geom.BlockPos) geom.BlockPos {
	var list []geom.BlockPos
	var sum geom.Vec3
	for p := range s.homes(l) {
		if apart(block.Middle(p), block.Middle(at)) <= villageReach && !slices.Contains(list, p) {
			list, sum = append(list, p), plus(sum, geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)})
		}
	}
	if len(list) == 0 {
		return at
	}
	return block.At(times(sum, 1/float64(len(list))))
}

// villageBeside returns the middle of the section closest to a place that is in a village.
func (s *Service) villageBeside(l *land, from geom.BlockPos) (at geom.BlockPos, ok bool) {
	closest := math.Inf(1)
	for x := int32(-villageStray); x <= villageStray; x++ {
		for y := int32(-villageStray); y <= villageStray; y++ {
			for z := int32(-villageStray); z <= villageStray; z++ {
				p := geom.BlockPos{X: (from.X>>4+x)<<4 + 8, Y: (from.Y>>4+y)<<4 + 8, Z: (from.Z>>4+z)<<4 + 8}
				if far := apart(block.Middle(p), block.Middle(from)); far < closest && s.inVillage(l, p, 1) {
					at, closest, ok = p, far, true
				}
			}
		}
	}
	return at, ok
}
