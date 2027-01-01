package light

import (
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// place is a position within a job: 20 bits x, 20 bits z, 13 bits y. Queue entries add the faces to visit and two flags.
type place uint64

const (
	zShift = 20
	yShift = 40

	inSection = 15 | 15<<zShift | 15<<yShift

	facesShift = 53
	allFaces   = 63 << facesShift
	emits      = 1 << 59 // the entry itself is a source and still has to be written
	shaped     = 1 << 60 // the block may have a shape that holds light back

	positionMask = 1<<facesShift - 1
)

var steps = [6]place{
	geom.Down: ^place(1<<yShift) + 1, geom.Up: 1 << yShift,
	geom.North: ^place(1<<zShift) + 1, geom.South: 1 << zShift,
	geom.West: ^place(0), geom.East: 1,
}

func (p place) index() int {
	return int(p>>yShift&15)<<8 | int(p>>zShift&15)<<4 | int(p&15)
}

func toward(f geom.Face) place { return 1 << (facesShift + place(f)) }

// spot is a cached section. It is found by the low bits of its position; tag also holds the job it was loaded for.
type spot struct {
	tag     place
	levels  *world.Levels // nil when the section is not loaded
	column  *world.Column
	section int32
	uniform rule   // 0 for a mixed section
	board   uint16 // index plus one
	own     bool
	glows   bool // block light only: some block here emits light
	cut     bool // another strip of this island owns the section
}

const spots = 1 << 12

// Worker lights columns. It keeps its queues, so use one for each goroutine.
type Worker struct {
	rules *Rules
	kind  world.Light

	world   *world.World
	island  []*world.Column
	part    *strip
	alone   *world.Column // not in a world yet
	originX int32
	originZ int32
	job     place
	cache   [spots]spot
	fade    [16][]place
	spread  [16][]place
	boards  []board
	edits   []world.LightEdit
	failed  bool

	cells   [world.Volume]uint16
	initial world.Levels // copied by SetLevels
	above   [256]rule
	floor   [256]int32
}

func NewWorker(r *Rules) *Worker { return &Worker{rules: r} }

func (k *Worker) begin(kind world.Light) {
	k.kind = kind
	k.job += 1 << facesShift
	if k.job == 0 {
		k.cache = [spots]spot{}
		k.job = 1 << facesShift
	}
}

func (k *Worker) at(p place) *spot {
	s := &k.cache[p>>4&7|p>>(zShift+1)&56|p>>(yShift-2)&(63<<6)]
	if tag := p&(positionMask&^inSection) | k.job; s.tag != tag {
		k.load(s, tag)
	}
	return s
}

func (k *Worker) load(s *spot, tag place) {
	*s = spot{tag: tag}
	tag &= positionMask
	pos := geom.ChunkPos{X: k.originX + int32(tag>>4&0xFFFF), Z: k.originZ + int32(tag>>(zShift+4)&0xFFFF)}
	c := k.alone
	if c == nil {
		c = k.world.Column(pos)
	} else if c.Pos != pos {
		return
	}
	section := int(tag>>(yShift+4)) - 1
	if c == nil || c.Status != world.Full && c != k.alone || section < 0 || section >= len(c.Sec) {
		return
	}
	if k.alone == nil && !k.mayTouch(pos) {
		if k.part != nil {
			k.part.suspect = append(k.part.suspect, pos)
		} else if !k.failed {
			k.distrust(pos)
		}
		return
	}
	if k.part != nil && !k.part.owns(pos) {
		s.cut = true
		return
	}
	s.column, s.section = c, int32(section)
	s.levels = c.Levels(k.kind, section)
	s.own = c.Editing(k.kind, section)
	b := c.Blocks(section)
	if b.Bits == 0 {
		s.uniform = k.rules.states[b.Single]
		s.glows = k.kind == world.Glow && s.uniform.emission() != 0
	} else {
		s.glows = k.kind == world.Glow && k.emitsLight(b)
	}
}

func (k *Worker) inIsland(pos geom.ChunkPos) bool {
	_, ok := slices.BinarySearchFunc(k.island, pos, func(c *world.Column, p geom.ChunkPos) int { return order(c.Pos, p) })
	return ok
}

// mayTouch reports whether pos lies next to a column of the island. Anything further out may belong to another island.
func (k *Worker) mayTouch(pos geom.ChunkPos) bool {
	if len(k.island) == 1 {
		p := k.island[0].Pos
		return uint32(pos.X-p.X+1) <= 2 && uint32(pos.Z-p.Z+1) <= 2
	}
	for z := pos.Z - 1; z <= pos.Z+1; z++ {
		i, _ := slices.BinarySearchFunc(k.island, geom.ChunkPos{X: pos.X - 1, Z: z}, func(c *world.Column, p geom.ChunkPos) int { return order(c.Pos, p) })
		if i < len(k.island) && k.island[i].Pos.Z == z && k.island[i].Pos.X <= pos.X+1 {
			return true
		}
	}
	return false
}

// distrust has the columns between the island and pos lit again. Light only gets as far as pos when theirs was wrong before.
func (k *Worker) distrust(pos geom.ChunkPos) {
	for _, d := range [...]geom.ChunkPos{{X: -1}, {X: 1}, {Z: -1}, {Z: 1}} {
		p := geom.ChunkPos{X: pos.X + d.X, Z: pos.Z + d.Z}
		if !k.mayTouch(p) {
			continue
		}
		if c := k.world.Column(p); c != nil && c.Status == world.Full && c.LightValid {
			c.Unlit()
		}
	}
}

// emitsLight reports whether a mixed section may contain a source.
func (k *Worker) emitsLight(b world.Packed) bool {
	if b.Bits == 16 {
		return true
	}
	for _, v := range b.Palette {
		if k.rules.states[v].emission() != 0 {
			return true
		}
	}
	return false
}

func (k *Worker) rule(s *spot, i int) rule {
	if s.uniform != 0 {
		return s.uniform
	}
	return k.rules.states[s.column.StateAt(int(s.section), i)&(1<<16-1)]
}

func (k *Worker) set(s *spot, i int, v uint8) {
	if !s.own {
		k.own(s)
	}
	s.levels.Set(i, v)
}

// own makes the levels of s writable. Without memory it hands out a copy that is thrown away, and finish cancels the job.
func (k *Worker) own(s *spot) {
	s.own = true
	e, err := s.column.BeginLight(k.kind, int(s.section))
	if err != nil {
		k.failed = true
		copied := *s.levels
		s.levels = &copied
		return
	}
	if k.part != nil && k.alone == nil {
		k.part.edits = append(k.part.edits, e)
	} else {
		k.edits = append(k.edits, e)
	}
	s.levels = s.column.Levels(k.kind, int(s.section))
}

func (k *Worker) origin(c *world.Column) place {
	return place(uint32(c.Pos.X-k.originX))<<4 | place(uint32(c.Pos.Z-k.originZ))<<(zShift+4) | 16<<yShift
}

// runFade darkens everything that may have got its light from the queued places and collects the light around it.
func (k *Worker) runFade() {
	for level := uint8(15); level > 0; level-- {
		if len(k.boards) != 0 {
			k.advance(level, true)
		}
		dense := len(k.fade[level]) >= waveThreshold
		for _, e := range k.fade[level] {
			p := e & positionMask
			from := k.at(p)
			for faces := uint8(e >> facesShift & 63); faces != 0; faces &= faces - 1 {
				f := geom.Face(bits.TrailingZeros8(faces))
				n := p + steps[f]
				s := from
				if (p^n)&^inSection != 0 {
					s = k.at(n)
				}
				if s.levels == nil {
					if s.cut {
						b := &k.part.edges[k.kind]
						b.fade[level] = append(b.fade[level], p|toward(f))
					}
					continue
				}
				i := n.index()
				have := s.levels.At(i)
				if have == 0 {
					continue
				}
				if have >= level {
					k.spread[have] = append(k.spread[have], n|toward(f^1)|shaped)
					continue
				}
				k.set(s, i, 0)
				if have != level-1 || !k.enqueue(s, i, dense) {
					k.fade[have] = append(k.fade[have], n|allFaces)
				}
				if s.glows {
					k.restoreSource(s, i, n)
				}
			}
		}
		k.fade[level] = k.fade[level][:0]
	}
	for i := range k.boards {
		k.boards[i].seen = world.Cells{}
	}
}

func (k *Worker) restoreSource(s *spot, i int, p place) {
	if own := k.rule(s, i).emission(); own > 0 {
		k.spread[own] = append(k.spread[own], p|allFaces|emits|shaped)
	}
}

// runSpread carries light outwards. Brighter places come first, so every place is written once.
func (k *Worker) runSpread() {
	for level := uint8(15); level > 0; level-- {
		if len(k.boards) != 0 {
			k.advance(level, false)
		}
		dense := len(k.spread[level]) >= waveThreshold
		for _, e := range k.spread[level] {
			p := e & positionMask
			from := k.at(p)
			i := p.index()
			have := from.levels.At(i)
			if e&emits != 0 && have < level {
				k.set(from, i, level)
				have = level
			}
			if have != level || level == 1 {
				continue
			}
			var own rule
			if e&shaped != 0 {
				own = k.rule(from, i)
			}
			for faces := uint8(e >> facesShift & 63); faces != 0; faces &= faces - 1 {
				f := geom.Face(bits.TrailingZeros8(faces))
				n := p + steps[f]
				s := from
				if (p^n)&^inSection != 0 {
					s = k.at(n)
				}
				if s.levels == nil {
					if s.cut {
						b := &k.part.edges[k.kind]
						b.spread = append(b.spread, p|toward(f))
					}
					continue
				}
				i := n.index()
				have := s.levels.At(i)
				if have >= level-1 {
					continue
				}
				r := k.rule(s, i)
				if level <= have+r.loss() {
					continue
				}
				if (r.shape()|own.shape()) != 0 && k.rules.blocked(own, r, f) {
					continue
				}
				got := level - r.loss()
				k.set(s, i, got)
				if got == 1 {
					continue
				}
				if r.carriesWave() && k.enqueue(s, i, dense) {
					continue
				}
				next := n | allFaces&^toward(f^1)
				if r.shape() != 0 {
					next |= shaped
				}
				k.spread[got] = append(k.spread[got], next)
			}
		}
		k.spread[level] = k.spread[level][:0]
	}
	k.boards = k.boards[:0]
}

func (k *Worker) finish() {
	finishEdits(k.edits, k.failed)
	k.edits = k.edits[:0]
}

func finishEdits(edits []world.LightEdit, failed bool) {
	for i, e := range edits {
		if failed {
			e.Column.CancelLight(e)
		} else {
			e.Column.EndLight(e)
		}
		edits[i] = world.LightEdit{}
	}
}
