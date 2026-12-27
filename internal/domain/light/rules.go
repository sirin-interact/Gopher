// Package light computes sky and block light.
package light

import (
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// rule describes a block state: 4 bits emission, 4 bits loss of light entering the block, passesSky, then a shape or 0.
type rule uint32

const (
	passesSky rule = 1 << 8 // light from the open sky falls through without loss
	shapeStep rule = 1 << 9
)

func (r rule) emission() uint8 { return uint8(r & 15) }
func (r rule) loss() uint8     { return uint8(r >> 4 & 15) }
func (r rule) isClear() bool   { return r&passesSky != 0 }
func (r rule) shape() uint32   { return uint32(r / shapeStep) }

// Rules are the light properties of all block states of one version. They never change and may be shared.
type Rules struct {
	states [1 << 16]rule
	faces  [][6]uint16 // shape, face: index of its outline
	outs   int
	closed []uint64 // bit a*outs+b: outlines a and b together cover the whole face
}

// outline marks the covered parts of a block face on a 16x16 grid.
type outline [4]uint64

func (o outline) with(p outline) outline {
	return outline{o[0] | p[0], o[1] | p[1], o[2] | p[2], o[3] | p[3]}
}

func (o outline) full() bool { return o[0]&o[1]&o[2]&o[3] == math.MaxUint64 }

// NewRules prepares the tables of one version.
func NewRules(d *registry.Data) (*Rules, error) {
	if len(d.States) > len(Rules{}.states) {
		return nil, fmt.Errorf("light: %d block states", len(d.States))
	}
	r := &Rules{faces: make([][6]uint16, 1)}
	outlines := []outline{{}}
	outlineOf := map[outline]uint16{{}: 0}
	shapeOf := map[[6]uint16]uint32{{}: 0}
	byIndex := map[uint16]uint32{}
	for i := range d.States {
		s := &d.States[i]
		v := rule(s.Light&15) | rule(min(max(s.Dampening, 1), 15))<<4
		if s.Dampening == 0 {
			v |= passesSky
		}
		if s.Flags&registry.ShapesLight != 0 && s.Flags&registry.Occludes != 0 {
			shape, ok := byIndex[s.Occlusion]
			if !ok {
				if int(s.Occlusion) >= len(d.Shapes) {
					return nil, fmt.Errorf("light: block state %d has unknown shape %d", i, s.Occlusion)
				}
				var faces [6]uint16
				for f := range faces {
					o := outlineOn(d.Shapes[s.Occlusion], geom.Face(f))
					id, known := outlineOf[o]
					if !known {
						id = uint16(len(outlines))
						outlineOf[o] = id
						outlines = append(outlines, o)
					}
					faces[f] = id
				}
				if shape, ok = shapeOf[faces]; !ok {
					shape = uint32(len(r.faces))
					shapeOf[faces] = shape
					r.faces = append(r.faces, faces)
				}
				byIndex[s.Occlusion] = shape
			}
			v |= rule(shape) * shapeStep
		}
		r.states[i] = v
	}
	r.outs = len(outlines)
	r.closed = make([]uint64, (r.outs*r.outs+63)/64)
	for a, oa := range outlines {
		for b, ob := range outlines {
			if oa.with(ob).full() {
				k := a*r.outs + b
				r.closed[k>>6] |= 1 << (k & 63)
			}
		}
	}
	return r, nil
}

func outlineOn(boxes []geom.AABB, f geom.Face) (o outline) {
	for _, b := range boxes {
		lo, hi := [3]float64{b.Min.X, b.Min.Y, b.Min.Z}, [3]float64{b.Max.X, b.Max.Y, b.Max.Z}
		axis := [...]int{geom.Down: 1, geom.Up: 1, geom.North: 2, geom.South: 2, geom.West: 0, geom.East: 0}[f]
		if f&1 == 0 && lo[axis] > 1e-7 || f&1 == 1 && hi[axis] < 1-1e-7 {
			continue
		}
		u, v := [...]int{1, 0, 0}[axis], [...]int{2, 2, 1}[axis]
		for i := gridUp(lo[u]); i < gridDown(hi[u]); i++ {
			for j := gridUp(lo[v]); j < gridDown(hi[v]); j++ {
				o[i>>2] |= 1 << uint(i&3*16+j)
			}
		}
	}
	return o
}

func gridUp(v float64) int   { return min(max(int(math.Ceil(v*16-1e-6)), 0), 16) }
func gridDown(v float64) int { return min(max(int(math.Floor(v*16+1e-6)), 0), 16) }

// blocked reports whether the shapes of a and of its neighbour b in direction f close the face between them.
func (r *Rules) blocked(a, b rule, f geom.Face) bool {
	k := int(r.faces[a.shape()][f])*r.outs + int(r.faces[b.shape()][f^1])
	return r.closed[k>>6]>>(k&63)&1 != 0
}
