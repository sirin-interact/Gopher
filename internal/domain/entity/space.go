package entity

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Space moves entities through the blocks of one dimension. It has buffers of its own, so goroutines must not share one.
type Space struct {
	Blocks world.Blocks
	Beings *Index         // whose solid and firm ones are in the way like blocks, nil for none
	Border *Border        // stops what moves, but nothing else asks for it; nil for none
	Extra  []geom.AABB    // more that is in the way of the next moves
	Spared *geom.BlockPos // a block that is not, nil for none
	shapes *Shapes
	found  []geom.AABB
	firm   int  // the first ones of found are beings
	odd    bool // some blocks of the last search are no cubes, so that what they put in the way depends on more than the place
	swept  bool // found has everything on the last way
	spare  []geom.AABB
	steps  []float32
}

func (s *Shapes) Space(b world.Blocks) *Space { return &Space{Blocks: b, shapes: s} }

// cells is the range of blocks whose shapes may reach into a box.
type cells struct{ from, to geom.BlockPos }

func cellsAround(b geom.AABB) cells {
	return cells{
		geom.BlockPos{X: floor(b.Min.X-margin) - 1, Y: floor(b.Min.Y-margin) - 1, Z: floor(b.Min.Z-margin) - 1},
		geom.BlockPos{X: floor(b.Max.X+margin) + 1, Y: floor(b.Max.Y+margin) + 1, Z: floor(b.Max.Z+margin) + 1},
	}
}

// most is a limit for the blocks one search looks at. Only a broken speed gets near it.
const most = 1 << 18

func (c cells) tooMany() bool {
	x, y, z := int64(c.to.X)-int64(c.from.X)+1, int64(c.to.Y)-int64(c.from.Y)+1, int64(c.to.Z)-int64(c.from.Z)+1
	return x <= 0 || y <= 0 || z <= 0 || x > most || y > most || z > most || x*y > most || x*y*z > most
}

// search calls visit with every state whose shape may reach into area until visit returns false. It fails when one of
// the blocks inside of area is not loaded, or on its way while nobody knows where it is.
func (s *Space) search(area geom.AABB, visit func(geom.BlockPos, registry.State) bool) (loaded bool) {
	c := cellsAround(area)
	if c.tooMany() {
		return false
	}
	blocks := world.ReaderOf(s.Blocks)
	var states [16]registry.State
	for y := c.from.Y; y <= c.to.Y; y++ {
		outer := uint8(0)
		if y == c.from.Y || y == c.to.Y {
			outer = 1
		}
		for z := c.from.Z; z <= c.to.Z; z++ {
			outside := outer
			if z == c.from.Z || z == c.to.Z {
				outside++
			}
			for x := c.from.X; x <= c.to.X; {
				n, found := blocks.Row(geom.BlockPos{X: x, Y: y, Z: z}, c.to.X-x+1, &states)
				if found == world.Missing && outside == 0 && x < c.to.X && x+n-1 > c.from.X {
					return false
				}
				if found == world.Filled {
					for i, state := range states[:n] {
						at, sides := x+int32(i), outside
						if at == c.from.X || at == c.to.X {
							sides++
						}
						if o := s.shapes.states[state]; o.reach > sides {
							if o.kind == moving && !s.tracks() {
								return false
							}
							if !visit(geom.BlockPos{X: at, Y: y, Z: z}, state) {
								return true
							}
						}
					}
				}
				x += n
			}
		}
	}
	return true
}

// sway is how far a being may rise into what stands on it, as a boat does that rocks on the water.
const sway = 1e-4

// collect fills found with the boxes in area that are in the way of what is at box.
func (s *Space) collect(box, area geom.AABB, feet float64, st Stance) bool {
	s.found, s.odd = s.found[:0], false
	if s.Beings != nil {
		s.Beings.obstacles(area, st.By, func(b geom.AABB) bool {
			if above := b.Max.Y - box.Min.Y; above > 0 && above < sway {
				b.Max.Y = box.Min.Y
			}
			if !collide(box, b) { // or it is inside already, like everything is inside of itself
				s.found, s.odd = append(s.found, b), true // Stuck does not mind beings
			}
			return true
		})
	}
	s.firm = len(s.found)
	for _, b := range s.Extra {
		if collide(area, b) {
			s.found, s.odd = append(s.found, b), true
		}
	}
	return s.search(area, func(p geom.BlockPos, state registry.State) bool {
		if s.Spared == nil || *s.Spared != p {
			s.append(area, p, state, feet, st)
		}
		return true
	})
}

func (s *Space) append(area geom.AABB, p geom.BlockPos, state registry.State, feet float64, st Stance) {
	if s.shapes.states[state].kind == cube {
		if b := block.Placed(block.Cube, p); Overlap(area, b) {
			s.found = append(s.found, b)
		}
		return
	}
	s.odd = true
	if s.spare = s.spare[:0]; s.shapes.states[state].kind == moving {
		s.spare = s.onTheMove(s.spare, p)
	} else {
		s.spare = s.shapes.appendBoxes(s.spare, state, p, feet, st)
	}
	for _, b := range s.spare {
		if collide(area, b) {
			s.found = append(s.found, b)
		}
	}
}

// tracks reports whether somebody knows where blocks are that pistons move.
func (s *Space) tracks() bool { return s.Beings != nil && s.Beings.Moving != nil }

// onTheMove adds the boxes of a block that a piston moves through p.
func (s *Space) onTheMove(dst []geom.AABB, p geom.BlockPos) []geom.AABB {
	if !s.tracks() {
		return dst
	}
	return s.Beings.Moving(dst, p)
}

// fence adds the walls of the border to found.
func (s *Space) fence(box, area geom.AABB) {
	if s.Border != nil {
		s.found = s.Border.append(s.found, box, area)
	}
}

// Free reports whether nothing solid is inside of box. Blocks that are not loaded count as solid.
func (s *Space) Free(box geom.AABB, st Stance) bool {
	return s.probe(box, box.Min.Y, st) && len(s.found) == 0
}

// Stuck reports whether something solid is inside of box. It is false when not all blocks are loaded.
func (s *Space) Stuck(box geom.AABB, st Stance) bool {
	return s.probe(box, box.Min.Y, st) && len(s.found) > 0
}

// Caught reports whether a being that is in the way of by reaches into box.
func (s *Space) Caught(box geom.AABB, by *Entity) (is bool) {
	if s.Beings != nil {
		s.Beings.obstacles(box, by, func(geom.AABB) bool {
			is = true
			return false
		})
	}
	return is
}

// Blocked is Stuck for no one in particular, so that blocks count which let some through.
func (s *Space) Blocked(box geom.AABB) bool {
	return s.probe(box, math.Inf(1), Stance{}) && len(s.found) > 0
}

// probe looks for one obstacle in box.
func (s *Space) probe(box geom.AABB, feet float64, st Stance) (loaded bool) {
	s.found = s.found[:0]
	return s.search(box, func(p geom.BlockPos, state registry.State) bool {
		s.append(box, p, state, feet, st)
		return len(s.found) == 0
	})
}

// Slide returns how far box gets on the way d, sliding along what it touches. A box on the ground climbs edges up to
// the height step. It fails when not all blocks around are loaded.
func (s *Space) Slide(box geom.AABB, d geom.Vec3, step float32, grounded bool, st Stance) (geom.Vec3, bool) {
	if d == (geom.Vec3{}) {
		return d, true
	}
	way := block.Stretch(box, d.X, d.Y, d.Z)
	if !s.collect(box, way, box.Min.Y, st) {
		return geom.Vec3{}, false
	}
	s.fence(box, way)
	got := s.slide(box, d)
	landed := d.Y < 0 && got.Y != d.Y
	if s.swept = step <= 0 || !landed && !grounded || got.X == d.X && got.Z == d.Z; s.swept {
		return got, true
	}
	base := box
	if landed {
		base = block.Shift(box, 0, got.Y, 0)
	}
	area := block.Stretch(base, d.X, float64(step), d.Z)
	if !landed {
		area.Min.Y -= above
	}
	if !s.collect(box, area, box.Min.Y, st) {
		return geom.Vec3{}, false
	}
	s.fence(box, area)
	s.steps = s.steps[:0]
	for _, b := range s.found {
		for _, y := range [...]float64{b.Min.Y, b.Max.Y} {
			if h := float32(y - base.Min.Y); h >= 0 && h != float32(got.Y) && h <= step {
				s.steps = append(s.steps, h)
			}
		}
	}
	slices.Sort(s.steps)
	for _, h := range s.steps {
		if up := s.slide(base, geom.Vec3{X: d.X, Y: float64(h), Z: d.Z}); up.X*up.X+up.Z*up.Z > got.X*got.X+got.Z*got.Z {
			up.Y -= box.Min.Y - base.Min.Y
			return up, true
		}
	}
	return got, true
}

// Arrive is Slide, and it also tells whether something solid is inside of end, which is about where box is after the whole way d.
func (s *Space) Arrive(box geom.AABB, d geom.Vec3, step float32, grounded bool, st Stance, end geom.AABB) (got geom.Vec3, blocked, loaded bool) {
	s.swept = false
	if got, loaded = s.Slide(box, d, step, grounded, st); !loaded {
		return got, false, false
	}
	if !s.swept || s.odd {
		return got, s.Stuck(end, st), true
	}
	return got, slices.ContainsFunc(s.found, func(b geom.AABB) bool { return Overlap(end, b) }), true
}

// slide moves along one axis after the other: up or down first, then the longer way.
func (s *Space) slide(box geom.AABB, d geom.Vec3) geom.Vec3 {
	if len(s.found) == 0 {
		return d
	}
	var got geom.Vec3
	got.Y = s.alongY(box, d.Y)
	box = block.Shift(box, 0, got.Y, 0)
	if math.Abs(d.X) < math.Abs(d.Z) {
		got.Z = s.alongZ(box, d.Z)
		got.X = s.alongX(block.Shift(box, 0, 0, got.Z), d.X)
	} else {
		got.X = s.alongX(box, d.X)
		got.Z = s.alongZ(block.Shift(box, got.X, 0, 0), d.Z)
	}
	return got
}

// heldUp reports whether a being was in the way sideways when a box got no farther than got on the way d, along x, z or both.
func (s *Space) heldUp(box geom.AABB, d, got geom.Vec3, x, z bool) bool {
	beside := func(done, next geom.Vec3) bool {
		at := block.Stretch(block.Shift(box, done.X, done.Y, done.Z), next.X, next.Y, next.Z)
		return slices.ContainsFunc(s.found[:s.firm], func(b geom.AABB) bool { return collide(at, b) })
	}
	atX, atZ := geom.Vec3{X: got.X, Y: got.Y}, geom.Vec3{Y: got.Y, Z: got.Z}
	if math.Abs(d.X) < math.Abs(d.Z) { // as in slide
		atX = got
	} else {
		atZ = got
	}
	return x && beside(atX, geom.Vec3{X: math.Copysign(noticeable, d.X)}) || z && beside(atZ, geom.Vec3{Z: math.Copysign(noticeable, d.Z)})
}

func (s *Space) alongX(box geom.AABB, d float64) float64 {
	for i := range s.found {
		b := &s.found[i]
		if math.Abs(d) < margin {
			return 0
		}
		if between(box.Min.Y, box.Max.Y, b.Min.Y, b.Max.Y) && between(box.Min.Z, box.Max.Z, b.Min.Z, b.Max.Z) {
			d = stop(d, box.Min.X, box.Max.X, b.Min.X, b.Max.X)
		}
	}
	return d
}

func (s *Space) alongY(box geom.AABB, d float64) float64 {
	for i := range s.found {
		b := &s.found[i]
		if math.Abs(d) < margin {
			return 0
		}
		if between(box.Min.X, box.Max.X, b.Min.X, b.Max.X) && between(box.Min.Z, box.Max.Z, b.Min.Z, b.Max.Z) {
			d = stop(d, box.Min.Y, box.Max.Y, b.Min.Y, b.Max.Y)
		}
	}
	return d
}

func (s *Space) alongZ(box geom.AABB, d float64) float64 {
	for i := range s.found {
		b := &s.found[i]
		if math.Abs(d) < margin {
			return 0
		}
		if between(box.Min.X, box.Max.X, b.Min.X, b.Max.X) && between(box.Min.Y, box.Max.Y, b.Min.Y, b.Max.Y) {
			d = stop(d, box.Min.Z, box.Max.Z, b.Min.Z, b.Max.Z)
		}
	}
	return d
}

func between(low, high, from, to float64) bool { return high-margin > from && low+margin < to }

// stop shortens the way d of something from low to high in front of an obstacle.
func stop(d, low, high, from, to float64) float64 {
	if d > 0 {
		if gap := from - high; gap >= -margin {
			return min(d, gap)
		}
	} else if gap := to - low; gap <= margin {
		return max(d, gap)
	}
	return d
}

// Support finds the block that carries a box standing at feet.
func (s *Space) Support(box geom.AABB, feet geom.Vec3, st Stance) (geom.BlockPos, bool) {
	const depth = 1e-6
	box.Min.Y, box.Max.Y = box.Min.Y-depth, box.Min.Y
	// Nothing is closer than the block right below the middle.
	if p := (geom.Vec3{X: feet.X, Y: box.Min.Y, Z: feet.Z}).Block(); s.carries(box, p, feet.Y, st) {
		return p, true
	}
	var best geom.BlockPos
	distance, found := math.Inf(1), false
	s.search(box, func(p geom.BlockPos, state registry.State) bool {
		s.found = s.found[:0]
		s.append(box, p, state, feet.Y, st)
		if len(s.found) == 0 {
			return true
		}
		d := geom.Vec3{X: float64(p.X) + 0.5 - feet.X, Y: float64(p.Y) + 0.5 - feet.Y, Z: float64(p.Z) + 0.5 - feet.Z}.Squared()
		if d < distance || d == distance && before(best, p) {
			best, distance, found = p, d, true
		}
		return true
	})
	return best, found
}

func (s *Space) carries(box geom.AABB, p geom.BlockPos, feet float64, st Stance) bool {
	state, ok := s.Blocks.Get(p)
	if !ok {
		return false
	}
	s.found = s.found[:0]
	s.append(box, p, state, feet, st)
	return len(s.found) > 0
}

func before(a, b geom.BlockPos) bool {
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	if a.Z != b.Z {
		return a.Z < b.Z
	}
	return a.X < b.X
}

// Touches reports whether the block at p is solid somewhere inside of box.
func (s *Space) Touches(box geom.AABB, p geom.BlockPos) bool {
	return s.carries(box, p, box.Min.Y, Stance{})
}

// Drives reports whether the block at p is on its way to somewhere else, so that nobody can rely on it.
func (s *Space) Drives(p geom.BlockPos) bool {
	state, ok := s.Blocks.Get(p)
	return ok && s.shapes.states[state].kind == moving
}

// Solid reports whether the block at p fills its whole space.
func (s *Space) Solid(p geom.BlockPos) bool {
	state, ok := s.Blocks.Get(p)
	if !ok {
		return false
	}
	if s.shapes.states[state].kind == moving {
		whole := block.Placed(block.Cube, p)
		s.spare = s.onTheMove(s.spare[:0], p)
		return slices.Contains(s.spare, whole)
	}
	return s.shapes.states[state].kind == cube
}
