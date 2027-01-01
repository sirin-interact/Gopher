package light

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Fill lights a chunk that is not in a world yet, as if nothing was around it. Update joins it with its neighbours later.
func (k *Worker) Fill(c *world.Column) {
	k.world, k.alone, k.failed = nil, c, false
	k.originX, k.originZ = c.Pos.X-2, c.Pos.Z-2
	k.fill(c)
	k.alone = nil
	if k.failed {
		c.Unlit()
		return
	}
	c.Relit()
}

func (k *Worker) put(c *world.Column, section int, l *world.Levels) {
	if c.SetLevels(k.kind, section, l) != nil {
		k.failed = true
	}
}

func (k *Worker) fill(c *world.Column) {
	k.begin(world.Glow)
	k.collectEmitters(c)
	k.runSpread()
	k.finish()
	if !c.Dim.SkyLight {
		return
	}
	k.begin(world.Sky)
	k.findFloor(c)
	k.pourSky(c)
	k.runSpread()
	k.finish()
}

func (k *Worker) collectEmitters(c *world.Column) {
	base := k.origin(c)
	for i := range c.Sec {
		k.put(c, i, world.Uniform(false))
		if i == 0 || i == len(c.Sec)-1 {
			continue
		}
		b := c.Blocks(i)
		if b.Bits == 0 {
			if level := k.rules.states[b.Single].emission(); level > 0 {
				k.emitSection(base+place(i)<<(yShift+4), level)
			}
			continue
		}
		if !k.emitsLight(b) {
			continue
		}
		b.Unpack(k.cells[:])
		for j, v := range k.cells {
			if r := k.rules.states[v]; r.emission() > 0 {
				p := base + place(i)<<(yShift+4) + placeOf(j)
				k.spread[r.emission()] = append(k.spread[r.emission()], p|allFaces|emits|shaped)
			}
		}
	}
}

// emitSection starts all 4096 sources in one edit. Only the two layers
// next to another section can light it. A stronger source there may still
// brighten part of this section, so keep the edit open until runSpread ends.
func (k *Worker) emitSection(bottom place, level uint8) {
	s := k.at(bottom)
	k.own(s)
	if level == 15 {
		*s.levels = *world.Uniform(true)
	} else {
		for j := range s.levels {
			s.levels[j] = level * 0x11
		}
	}
	if level > 1 {
		for j := range 256 {
			p := bottom + placeOf(j)
			k.spread[level] = append(k.spread[level], p|toward(geom.Down)|shaped, p|15<<yShift|toward(geom.Up)|shaped)
		}
	}
}

func placeOf(cell int) place {
	return place(cell>>8)<<yShift | place(cell>>4&15)<<zShift | place(cell&15)
}

// findFloor computes for each of the 256 positions the lowest layer that open sky reaches. Layer 0 is the bottom of Sec[0].
func (k *Worker) findFloor(c *world.Column) {
	left := 256
	for j := range k.floor {
		k.floor[j] = -1
		k.above[j] = 0
	}
	shapesAbove := false // the previous layer may have shapes
	for i := len(c.Sec) - 2; i >= 0 && left > 0; i-- {
		b := c.Blocks(i)
		if b.Bits == 0 {
			r := k.rules.states[b.Single]
			if r.isClear() && r.shape() == 0 && !shapesAbove {
				continue
			}
			// Below the first layer every pair of faces is the same.
			top := int32(i+1) << 4
			closed := r.shape() != 0 && k.rules.blocked(r, r, geom.Down)
			for j, above := range k.above {
				if k.floor[j] >= 0 {
					continue
				}
				switch {
				case !r.isClear() || (r.shape()|above.shape()) != 0 && k.rules.blocked(above, r, geom.Down):
					k.floor[j] = top
				case closed:
					k.floor[j] = top - 1
				default:
					k.above[j] = r
					continue
				}
				left--
			}
			shapesAbove = r.shape() != 0
			continue
		}
		shapesAbove = true
		b.Unpack(k.cells[:])
		for y := int32(15); y >= 0; y-- {
			for j, v := range k.cells[y<<8 : y<<8+256] {
				if k.floor[j] >= 0 {
					continue
				}
				r := k.rules.states[v]
				if r.isClear() && ((r.shape()|k.above[j].shape()) == 0 || !k.rules.blocked(k.above[j], r, geom.Down)) {
					k.above[j] = r
					continue
				}
				k.floor[j] = int32(i)<<4 + y + 1
				left--
			}
			if left == 0 {
				return
			}
		}
	}
	for j, f := range k.floor {
		k.floor[j] = max(f, 0)
	}
}

// pourSky writes the light of the open sky and queues the places from which it can go on sideways or down.
func (k *Worker) pourSky(c *world.Column) {
	low, high := k.floor[0], k.floor[0]
	for _, f := range k.floor {
		low, high = min(low, f), max(high, f)
	}
	for i := range c.Sec {
		bottom := int32(i) << 4
		if bottom >= high || bottom+16 <= low {
			k.put(c, i, world.Uniform(bottom >= high))
			continue
		}
		k.initial = world.Levels{}
		for j, f := range k.floor {
			for y := max(f-bottom, 0); y < 16; y++ {
				k.initial.Set(int(y)<<8|j, 15)
			}
		}
		k.put(c, i, &k.initial)
	}
	if low == high {
		if low == 0 {
			return
		}
		if b := c.Blocks(int(low-1) >> 4); b.Bits == 0 && k.rules.states[b.Single].loss() == 15 {
			return
		}
	}
	base := k.origin(c)
	for j, f := range k.floor {
		var faces [4]int32
		x, z := j&15, j>>4
		if z > 0 {
			faces[0] = k.floor[j-16]
		}
		if z < 15 {
			faces[1] = k.floor[j+16]
		}
		if x > 0 {
			faces[2] = k.floor[j-1]
		}
		if x < 15 {
			faces[3] = k.floor[j+1]
		}
		column := base + placeOf(j)
		if f > 0 {
			k.spread[15] = append(k.spread[15], column+place(f)<<yShift|toward(geom.Down)|shaped)
		}
		for y := f; y < max(faces[0], faces[1], faces[2], faces[3]); y++ {
			e := column + place(y)<<yShift | shaped
			for n, other := range faces {
				if other > y {
					e |= toward(geom.North + geom.Face(n))
				}
			}
			k.spread[15] = append(k.spread[15], e)
		}
	}
}
