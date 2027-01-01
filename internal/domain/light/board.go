package light

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// A board carries one breadth-first wave inside a section. Its sources
// have already been written. Only steps to the next lower light level go
// on the next wave. Larger drops stay in the queues by light level.
type board struct {
	base   place
	wave   world.Cells
	seen   world.Cells
	active bool
}

// Keep sparse waves in the ordinary queues. Once started, a board can
// also pick up single steps from the neighbouring sections.
const (
	waveThreshold = 32
	maxBoards     = 256 // bound the scratch space even on islands of thousands of chunks
)

func (r rule) carriesWave() bool { return r.shape() == 0 && r.loss() == 1 }

func (k *Worker) enqueue(s *spot, i int, dense bool) bool {
	if s.board == 0 {
		if !dense || len(k.boards) == maxBoards {
			return false
		}
		k.boards = append(k.boards, board{base: s.tag & positionMask})
		s.board = uint16(len(k.boards))
	}
	b := &k.boards[s.board-1]
	b.wave.Add(i)
	b.active = true
	return true
}

const (
	west = uint64(0x0001000100010001)
	east = west << 15
)

// Each word holds four rows of sixteen cells. Stop shifts at the ends
// of rows and layers. A step into another section goes through the usual
// face checks, including the limits of the island.
func (k *Worker) expand(b *board, next *world.Cells, edges []place) []place {
	for w, word := range &b.wave {
		if word == 0 {
			continue
		}
		b.seen[w] |= word
		next[w] |= (word&^west)>>1 | (word&^east)<<1 | word>>16 | word<<16
		edge := word & (west | east)
		if w&3 != 0 {
			next[w-1] |= word << 48
		} else {
			edge |= word & 0xffff
		}
		if w&3 != 3 {
			next[w+1] |= word >> 48
		} else {
			edge |= word & (0xffff << 48)
		}
		if k.alone != nil {
			edge = 0
		}
		if w >= 4 {
			next[w-4] |= word
		} else {
			edge = word
		}
		if w < 60 {
			next[w+4] |= word
		} else {
			edge = word
		}
		for ; edge != 0; edge &= edge - 1 {
			i := w<<6 | bits.TrailingZeros64(edge)
			p := b.base + placeOf(i)
			edges = append(edges, p|outside(i))
		}
	}
	return edges
}

func outside(i int) (faces place) {
	if i < 256 {
		faces |= toward(geom.Down)
	}
	if i >= 15<<8 {
		faces |= toward(geom.Up)
	}
	if i&240 == 0 {
		faces |= toward(geom.North)
	}
	if i&240 == 240 {
		faces |= toward(geom.South)
	}
	if i&15 == 0 {
		faces |= toward(geom.West)
	}
	if i&15 == 15 {
		faces |= toward(geom.East)
	}
	return faces
}

// facing returns the directions from cell i to the wave inside this section.
func (b *board) facing(i int) (faces place) {
	skip := outside(i)
	for f, offset := range [...]int{-256, 256, -16, 16, -1, 1} {
		if face := toward(geom.Face(f)); skip&face == 0 && b.wave.Has(i+offset) {
			faces |= face
		}
	}
	return faces
}

// A shaped target may receive light from several sides in the same wave.
// Check each of those faces against an unshaped source.
func (k *Worker) accepts(r rule, faces place) bool {
	for mask := uint8(faces >> facesShift); mask != 0; mask &= mask - 1 {
		if !k.rules.blocked(r, 0, geom.Face(bits.TrailingZeros8(mask))) {
			return true
		}
	}
	return false
}

// Advance the boards before the ordinary queue at this level. Steps out
// of a section are appended to that queue and so take place at once.
func (k *Worker) advance(level uint8, fading bool) {
	edges := &k.spread[level]
	if fading {
		edges = &k.fade[level]
	}
	for i := range k.boards {
		b := &k.boards[i]
		if !b.active || k.failed {
			continue
		}
		var next world.Cells
		*edges = k.expand(b, &next, *edges)
		s := k.at(b.base)
		b.active = false
		if fading {
			k.darken(b, s, level, &next)
		} else {
			k.brighten(b, s, level, &next)
		}
		b.wave = next
	}
}

func (k *Worker) darken(b *board, s *spot, level uint8, next *world.Cells) {
	for w, word := range next {
		word &^= b.seen[w]
		next[w] = 0
		for ; word != 0; word &= word - 1 {
			i := w<<6 | bits.TrailingZeros64(word)
			have := s.levels.At(i)
			if have == 0 {
				continue
			}
			if have >= level {
				k.spread[have] = append(k.spread[have], b.base+placeOf(i)|b.facing(i)|shaped)
				continue
			}
			s.levels.Set(i, 0)
			if have == level-1 {
				next.Add(i)
				b.active = true
			} else {
				k.fade[have] = append(k.fade[have], b.base+placeOf(i)|allFaces)
			}
			if s.glows {
				k.restoreSource(s, i, b.base+placeOf(i))
			}
		}
	}
}

func (k *Worker) brighten(b *board, s *spot, level uint8, next *world.Cells) {
	// In an empty section every step costs one, with no faces to check.
	plain := s.uniform.carriesWave()
	for w, word := range next {
		word &^= b.seen[w]
		next[w] = 0
		for ; word != 0; word &= word - 1 {
			i := w<<6 | bits.TrailingZeros64(word)
			have := s.levels.At(i)
			if have >= level-1 {
				continue
			}
			if !plain {
				r := k.rule(s, i)
				if !r.carriesWave() {
					if have+r.loss() >= level || r.shape() != 0 && !k.accepts(r, b.facing(i)) {
						continue
					}
					got := level - r.loss()
					s.levels.Set(i, got)
					if got > 1 {
						k.spread[got] = append(k.spread[got], b.base+placeOf(i)|allFaces|shaped)
					}
					continue
				}
			}
			s.levels.Set(i, level-1) // the wave itself already owns this section
			if level > 2 {
				next.Add(i)
				b.active = true
			}
		}
	}
}
