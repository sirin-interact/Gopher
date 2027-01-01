package light

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Update lights an island made by Group and the columns next to it. When memory runs out the island still needs light afterwards.
func (k *Worker) Update(w *world.World, island []*world.Column) {
	k.Run(w, Task{Island: island})
}

// Run lights a task returned by Tasks. All its strips use the same
// origin so that the last one can take over their unfinished queues.
func (k *Worker) Run(w *world.World, task Task) {
	island := task.Island
	k.world, k.island, k.part, k.failed = w, island, task.part, false
	if p := task.part; p != nil {
		k.originX, k.originZ = p.division.origin.X, p.division.origin.Z
		k.update(p.cols)
		p.failed = k.failed
		k.part = nil
		if p.division.left.Add(-1) != 0 {
			return
		}
		k.join(p.division)
	} else {
		k.originX, k.originZ = island[0].Pos.X-2, island[0].Pos.Z-2
		for _, c := range island[1:] {
			k.originX = min(k.originX, c.Pos.X-2)
		}
		k.update(island)
	}
	for _, c := range island {
		if !k.failed {
			c.Relit()
		}
		c.ShowLight()
	}
}

func (k *Worker) update(cols []*world.Column) {
	for _, c := range cols {
		if !c.LightValid { // it stays so until all borders are done as well, also those of other strips
			c.HideLight()
		}
	}
	for _, c := range cols {
		if !c.LightValid {
			k.alone = c
			k.fill(c)
			k.alone = nil
			if k.failed {
				return
			}
		}
	}
	for _, kind := range [...]world.Light{world.Glow, world.Sky} {
		if kind == world.Sky && !k.world.Dim.SkyLight {
			continue
		}
		k.begin(kind)
		for _, c := range cols {
			if c.LightValid {
				k.queueChanges(c)
			}
		}
		for _, c := range cols {
			if c.Joined() || !c.LightValid {
				k.queueBorder(c)
			}
		}
		k.runFade()
		k.runSpread()
		k.finish()
		if k.failed {
			return
		}
	}
}

func (k *Worker) queueChanges(c *world.Column) {
	if k.kind == world.Sky {
		k.queueSky(c)
		return
	}
	base := k.origin(c)
	for left := c.RelightSections(); left.Any(); {
		section := left.Pop()
		cells := c.RelightCells(section)
		for w, word := range cells {
			for ; word != 0; word &= word - 1 {
				i := w<<6 | bits.TrailingZeros64(word)
				p := base + place(section)<<(yShift+4) + placeOf(i)
				s := k.at(p)
				r := k.rule(s, i)
				k.reconsider(p, s, i, r, r.emission())
			}
		}
	}
}

// queueSky follows changes in the open sky down each of the 256 positions, then treats changed blocks like any other.
func (k *Worker) queueSky(c *world.Column) {
	changed := c.RelightSections()
	if !changed.Any() {
		return
	}
	var top, low [256]int32
	var hit world.Sections // one bit per (x,z) position
	for left := changed; left.Any(); {
		section := left.Pop()
		cells := c.RelightCells(section)
		for w, word := range cells {
			for ; word != 0; word &= word - 1 {
				i := w<<6 | bits.TrailingZeros64(word)
				j, y := i&255, int32(section<<4|i>>8)
				if !hit.Has(j) {
					hit.Add(j)
					low[j] = y
				}
				top[j] = y
			}
		}
	}
	base := k.origin(c)
	for hit.Any() {
		j := hit.Pop()
		p := base + placeOf(j) + place(top[j]+1)<<yShift
		s := k.at(p)
		above := k.rule(s, p.index())
		open := s.levels.At(p.index()) == 15
		for y := top[j]; y >= 0; y-- {
			p -= 1 << yShift
			s, i := k.at(p), p.index()
			r := k.rule(s, i)
			was := s.levels.At(i) == 15
			open = open && r.isClear() && ((r.shape()|above.shape()) == 0 || !k.rules.blocked(above, r, geom.Down))
			above = r
			if y < low[j] && open == was {
				break
			}
			if open != was || changed.Has(int(y>>4)) && c.RelightCells(int(y>>4)).Has(i) {
				source := uint8(0)
				if open {
					source = 15
				}
				k.reconsider(p, s, i, r, source)
			}
		}
	}
}

// reconsider queues the work for a place whose block or source changed.
func (k *Worker) reconsider(p place, s *spot, i int, r rule, source uint8) {
	have := s.levels.At(i)
	if r.shape() == 0 {
		best := source
		for f := geom.Face(0); f < 6 && best+r.loss() < 15; f++ {
			best = max(best, k.supplyFrom(p, r, f, best))
		}
		if best >= have {
			if best > have {
				k.set(s, i, best)
			}
			if best > 1 {
				k.spread[best] = append(k.spread[best], p|allFaces)
			}
			return
		}
	}
	if have > 0 {
		k.set(s, i, 0)
	}
	k.fade[max(have, 1)] = append(k.fade[max(have, 1)], p|allFaces)
	if source > 0 {
		k.spread[source] = append(k.spread[source], p|allFaces|emits|shaped)
	}
}

// supplyFrom is the light entering p through face f, or 0 when that is not more than known.
func (k *Worker) supplyFrom(p place, r rule, f geom.Face, known uint8) uint8 {
	n := p + steps[f]
	s := k.at(n)
	if s.levels == nil {
		if s.cut {
			b := &k.part.edges[k.kind]
			b.spread = append(b.spread, n|toward(f^1))
		}
		return 0
	}
	i := n.index()
	have := s.levels.At(i)
	if have <= known+r.loss() {
		return 0
	}
	if other := k.rule(s, i); (other.shape()|r.shape()) != 0 && k.rules.blocked(r, other, f) {
		return 0
	}
	return have - r.loss()
}

// queueBorder compares both sides of the borders of a chunk that was loaded or lit without its neighbours.
func (k *Worker) queueBorder(c *world.Column) {
	for f := geom.North; f <= geom.East; f++ {
		k.queueFace(c, f)
	}
}

func (k *Worker) queueFace(c *world.Column, f geom.Face) {
	inner := k.origin(c)
	switch f {
	case geom.South:
		inner += 15 << zShift
	case geom.East:
		inner += 15
	}
	along := place(1)
	if f >= geom.West {
		along = 1 << zShift
	}
	for section := range c.Sec {
		p := inner + place(section)<<(yShift+4)
		a, b := k.at(p), k.at(p+steps[f])
		if b.cut {
			edges := &k.part.edges[k.kind]
			edges.borders = append(edges.borders, border{c, f})
			return
		}
		if b.levels == nil || section == 0 && f&1 != 0 && k.comparesBorder(b.column) {
			break
		}
		if a.levels == b.levels {
			continue
		}
		for y := range place(16) {
			for n := range place(16) {
				q := p + y<<yShift + n*along
				here, there := a.levels.At(q.index()), b.levels.At((q + steps[f]).index())
				if here == there && (here == 0 || here == 15) {
					continue
				}
				k.verify(q, f)
				k.verify(q+steps[f], f^1)
			}
		}
	}
}

// comparesBorder reports whether queueBorder runs for c too. Of two such chunks, the one further south or east does the work.
func (k *Worker) comparesBorder(c *world.Column) bool {
	return (c.Joined() || !c.LightValid) && k.inIsland(c.Pos)
}

// lacksNeighbour reports whether a chunk beside p is not loaded, which can only be so at the corner of two borders.
func (k *Worker) lacksNeighbour(p place) bool {
	for f := geom.North; f <= geom.East; f++ {
		if s := k.at(p + steps[f]); s.levels == nil && !s.cut {
			return true
		}
	}
	return false
}

// verify queues work when the level at p is not what its surroundings give. Only the light at face f may be new to p.
func (k *Worker) verify(p place, f geom.Face) {
	s, i := k.at(p), p.index()
	have := s.levels.At(i)
	r := k.rule(s, i)
	source := r.emission()
	if k.kind == world.Sky {
		source = 0
		if have == 15 {
			return
		}
	}
	if have == source && source+r.loss() >= 15 {
		return
	}
	want := max(source, k.supplyFrom(p, r, f, source))
	if want == have {
		return
	}
	for n := range geom.Face(6) {
		if want = max(want, k.supplyFrom(p, r, n, want)); want == have {
			return
		}
	}
	if want > have {
		k.set(s, i, want)
		k.spread[want] = append(k.spread[want], p|allFaces|shaped)
		return
	}
	if k.lacksNeighbour(p) { // its light may come from there, and that chunk looks at this border again
		return
	}
	k.set(s, i, 0)
	k.fade[have] = append(k.fade[have], p|allFaces)
	if source > 0 {
		k.spread[source] = append(k.spread[source], p|allFaces|emits|shaped)
	}
}
