package places

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const nearMiddle = 8 // blocks

// center returns the middle of a section.
func (s section) center() geom.BlockPos {
	return geom.BlockPos{X: s.x<<4 + 8, Y: s.y<<4 + 8, Z: s.z<<4 + 8}
}

func (s section) steps(o section) int32 {
	return max(s.x-o.x, o.x-s.x, s.y-o.y, o.y-s.y, s.z-o.z, o.z-s.z)
}

// Nearer returns the middle of a section at most ahead sections away, from which the next village is ahead sections less away. There is none
// in a village, right beside one and more than most sections away. pick chooses one of several.
func (m *Map) Nearer(at geom.BlockPos, ahead, most int32, pick func(n int32) int32) (geom.BlockPos, bool) {
	far := m.Steps(at, most)
	if far < 2 || far > most {
		return geom.BlockPos{}, false
	}
	s := sectionOf(at)
	var ways []section
	for i := range ahead + 1 {
		ways = slices.AppendSeq(ways, s.shell(i))
	}
	fits := make([]bool, len(ways))
	look := func(home section) {
		for i, o := range ways {
			fits[i] = fits[i] || o.steps(home) <= far-ahead
		}
	}
	if len(m.homes) <= cube(far)-cube(far-1) {
		for home := range m.homes {
			look(home)
		}
	} else {
		for home := range s.shell(far) {
			if _, ok := m.homes[home]; ok {
				look(home)
			}
		}
	}
	n := int32(0)
	for i, ok := range fits {
		if ok {
			ways[n] = ways[i]
			n++
		}
	}
	return ways[pick(n)].center(), true
}

// Home returns a taken place of a village near the middle of a section that is up to reach sections away. pick chooses the section first, so
// there may be none although another section has one.
func (m *Map) Home(at geom.BlockPos, reach int32, pick func(n int32) int32) (geom.BlockPos, bool) {
	var homes []section
	for far := range reach + 1 {
		for o := range sectionOf(at).shell(far) {
			if _, ok := m.homes[o]; ok {
				homes = append(homes, o)
			}
		}
	}
	if len(homes) == 0 {
		return geom.BlockPos{}, false
	}
	var taken []geom.BlockPos
	m.around(homes[pick(int32(len(homes)))].center(), nearMiddle, m.village, func(p *Place) {
		if p.Taken > 0 {
			taken = append(taken, p.At)
		}
	})
	if len(taken) == 0 {
		return geom.BlockPos{}, false
	}
	return taken[pick(int32(len(taken)))], true
}

// shell goes through the sections that are exactly far sections away.
func (s section) shell(far int32) func(yield func(section) bool) {
	return func(yield func(section) bool) {
		for x := -far; x <= far; x++ {
			for y := -far; y <= far; y++ {
				step := int32(1)
				if max(x, -x, y, -y) < far {
					step = 2 * far
				}
				for z := -far; z <= far; z += step {
					if !yield(section{s.x + x, s.y + y, s.z + z}) {
						return
					}
				}
			}
		}
	}
}
