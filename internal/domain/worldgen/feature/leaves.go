package feature

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// crownSize is what all shapes of leaves have.
type crownSize struct{ wide, offset ints }

func (c *crownSize) radius(r random.Source, _ int32) int32 { return c.wide.draw(r) }

type (
	// blobLeaves are a cushion that is wider below. Leaves at the corners come by chance.
	blobLeaves struct {
		crownSize
		tall int32
	}
	// spruceLeaves widen again and again on the way down, each time a little further.
	spruceLeaves struct {
		crownSize
		bare ints // how much of the trunk stays bare
	}
	// pineLeaves are a small crown with a point.
	pineLeaves struct {
		crownSize
		tall ints
	}
	// acaciaLeaves are two flat layers.
	acaciaLeaves struct{ crownSize }
	// darkOakLeaves are a wide roof over the trunk and a small one over each post.
	darkOakLeaves struct{ crownSize }
	// bushLeaves are a heap that gets one block wider with each layer.
	bushLeaves struct {
		crownSize
		tall int32
	}
	// giantPineLeaves are round layers that get wider below. Where two in a row are as wide, the one at an even height is wider.
	giantPineLeaves struct {
		crownSize
		tall ints
	}
	// jungleLeaves are round layers, a big roof over the trunk and small ones over the branches.
	jungleLeaves struct {
		crownSize
		tall int32
	}
	// looseLeaves are tried at many places around each end.
	looseLeaves struct {
		crownSize
		tall  ints
		tries int32
	}
	// cherryLeaves are a round crown with holes at its corners, from whose lowest layers more leaves hang.
	cherryLeaves struct {
		crownSize
		tall                       ints
		wideHole, hole, hang, more float32
	}
	// poplarLeaves are layers like diamonds, of which two opposite quarters are a block wider, with holes at their edges.
	poplarLeaves struct {
		crownSize
		tall ints
		hole float32
	}
	// fancyLeaves are a ball at the end of each branch.
	fancyLeaves struct {
		crownSize
		tall int32
	}
)

func (b *Book) foliage(o, of *object) leafShape {
	c := crownSize{o.sizes("radius"), o.sizes("offset")}
	var l leafShape
	switch o.kind {
	case "blob_foliage_placer":
		l = &blobLeaves{c, o.size("height")}
	case "spruce_foliage_placer":
		l = &spruceLeaves{c, o.sizes("trunk_height")}
	case "pine_foliage_placer":
		l = &pineLeaves{c, o.sizes("height")}
	case "acacia_foliage_placer":
		l = &acaciaLeaves{c}
	case "dark_oak_foliage_placer":
		l = &darkOakLeaves{c}
	case "bush_foliage_placer":
		l = &bushLeaves{c, o.size("height")}
	case "mega_pine_foliage_placer":
		l = &giantPineLeaves{c, o.sizes("crown_height")}
	case "jungle_foliage_placer":
		l = &jungleLeaves{c, o.size("height")}
	case "random_spread_foliage_placer":
		f := &looseLeaves{c, o.sizes("foliage_height"), o.integer("leaf_placement_attempts")}
		for _, v := range [2]ints{f.wide, f.tall} {
			if v == nil {
				continue
			}
			if low, _ := v.span(); low < 1 { // numbers are drawn below both
				o.fail(fmt.Errorf("%s: no room for leaves: %w", o.kind, ErrUnsupported))
			}
		}
		l = f
	case "cherry_foliage_placer":
		l = &cherryLeaves{c, o.sizes("height"), float32(o.number("wide_bottom_layer_hole_chance")), float32(o.number("corner_hole_chance")),
			float32(o.number("hanging_leaves_chance")), float32(o.number("hanging_leaves_extension_chance"))}
	case "poplar_foliage_placer":
		l = &poplarLeaves{c, o.sizes("height"), float32(o.number("side_hole_chance"))}
	case "fancy_foliage_placer":
		f := &fancyLeaves{c, o.size("height")}
		if f.wide != (constInt{2}) || f.offset != (constInt{4}) || f.tall != 4 {
			of.fail(o.unknown("size of fancy leaves"))
		}
		l = f
	default:
		of.fail(o.unknown("shape of leaves"))
	}
	of.fail(o.end())
	return l
}

// disk puts one layer of leaves. corner decides about the four corners of it.
func (t *tree) disk(a *Area, r random.Source, e *treeEnd, y, radius int32, corner func(r random.Source) bool) {
	more := int32(0)
	if e.wide {
		more = 1
	}
	for dx := -radius; dx <= radius+more; dx++ {
		for dz := -radius; dz <= radius+more; dz++ {
			px, pz := dx, dz
			if dx > 0 {
				px -= more
			}
			if dz > 0 {
				pz -= more
			}
			if (px == radius || px == -radius) && (pz == radius || pz == -radius) && !corner(r) {
				continue
			}
			t.leave(a, r, e.x+dx, y, e.z+dz)
		}
	}
}

func (l *blobLeaves) height(random.Source, int32) int32 { return l.tall }

func (l *blobLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	top := l.offset.draw(r)
	for dy := top; dy >= top-height; dy-- {
		// the number is drawn for the topmost layer too, where the corners are bare anyway
		t.disk(a, r, &e, e.y+dy, max(radius+e.more-1-dy/2, 0), func(r random.Source) bool { return r.IntN(2) != 0 && dy != 0 })
	}
}

func (l *spruceLeaves) height(r random.Source, tall int32) int32 { return max(4, tall-l.bare.draw(r)) }

func (l *spruceLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	top := l.offset.draw(r)
	wide, most, least := r.IntN(2), int32(1), int32(0)
	for dy := top; dy >= -height; dy-- {
		t.disk(a, r, &e, e.y+dy, wide, func(random.Source) bool { return wide == 0 })
		if wide >= most {
			wide, least, most = least, 1, min(most+1, radius+e.more)
		} else {
			wide++
		}
	}
}

func (l *pineLeaves) height(r random.Source, _ int32) int32 { return l.tall.draw(r) }

func (l *pineLeaves) radius(r random.Source, bare int32) int32 {
	return l.wide.draw(r) + r.IntN(max(bare+1, 1))
}

func (l *pineLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	top, wide := l.offset.draw(r), int32(0)
	for dy := top; dy >= top-height; dy-- {
		t.disk(a, r, &e, e.y+dy, wide, func(random.Source) bool { return wide == 0 })
		if wide >= 1 && dy == top-height+1 {
			wide--
		} else if wide < radius+e.more {
			wide++
		}
	}
}

// layer puts the leaves of a square for which keep holds, which is asked with the steps away from the trunk along x and z.
func (t *tree) layer(a *Area, r random.Source, e *treeEnd, y, radius int32, keep func(dx, dz int32) bool) {
	more := int32(0)
	if e.wide {
		more = 1
	}
	for dx := -radius; dx <= radius+more; dx++ {
		for dz := -radius; dz <= radius+more; dz++ {
			if keep(dx, dz) {
				t.leave(a, r, e.x+dx, y, e.z+dz)
			}
		}
	}
}

func (l *acaciaLeaves) height(random.Source, int32) int32 { return 0 }

func (l *acaciaLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, _, radius int32) {
	y, wide := e.y+l.offset.draw(r), radius+e.more
	t.layer(a, r, &e, y-1, wide, func(dx, dz int32) bool { return max(dx, -dx) < wide || max(dz, -dz) < wide })
	t.layer(a, r, &e, y, wide-1, func(dx, dz int32) bool { return dx*dx <= 1 && dz*dz <= 1 || dx == 0 || dz == 0 })
}

func (l *darkOakLeaves) height(random.Source, int32) int32 { return 0 }

func (l *darkOakLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, _, _ int32) {
	y := e.y + l.offset.draw(r)
	all := func(int32, int32) bool { return true }
	if !e.wide {
		t.layer(a, r, &e, y-1, 2, func(dx, dz int32) bool { return dx*dx < 4 || dz*dz < 4 })
		t.layer(a, r, &e, y, 1, all)
		return
	}
	t.layer(a, r, &e, y-1, 2, all)
	t.layer(a, r, &e, y, 3, func(dx, dz int32) bool { return dx > -3 && dx < 3 || dz > -3 && dz < 3 })
	t.layer(a, r, &e, y+1, 2, func(dx, dz int32) bool {
		return min(max(dx, -dx), max(dx-1, 1-dx))+min(max(dz, -dz), max(dz-1, 1-dz)) <= 2
	})
	if r.Bool() {
		t.layer(a, r, &e, y+2, 0, all)
	}
}

func (l *fancyLeaves) height(random.Source, int32) int32 { return l.tall }

func (l *fancyLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	top := l.offset.draw(r)
	for dy := top; dy >= top-height; dy-- {
		wide := radius
		if dy == top || dy == top-height {
			wide--
		}
		t.disk(a, r, &e, e.y+dy, wide, func(random.Source) bool { return false })
	}
}

func (l *bushLeaves) height(random.Source, int32) int32 { return l.tall }

func (l *bushLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	top := l.offset.draw(r)
	for dy := top; dy >= top-height; dy-- {
		t.disk(a, r, &e, e.y+dy, radius+e.more-1-dy, func(r random.Source) bool { return r.IntN(2) != 0 })
	}
}

// round puts a layer of leaves in a circle.
func (t *tree) round(a *Area, r random.Source, e *treeEnd, y, radius int32) {
	more := int32(0)
	if e.wide {
		more = 1
	}
	t.layer(a, r, e, y, radius, func(dx, dz int32) bool {
		if dx > 0 {
			dx -= more
		}
		if dz > 0 {
			dz -= more
		}
		return dx*dx+dz*dz <= radius*radius && max(dx, -dx)+max(dz, -dz) < 7
	})
}

func (l *giantPineLeaves) height(r random.Source, _ int32) int32 { return l.tall.draw(r) }

func (l *giantPineLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	top, below := e.y+l.offset.draw(r), int32(0)
	for y := top - height; y <= top; y++ {
		wide := radius + e.more + int32(float32(float32(e.y-y)/float32(height))*3.5)
		more := wide
		if y < e.y && wide == below && y&1 == 0 {
			more++
		}
		t.round(a, r, &e, y, more)
		below = wide
	}
}

func (l *jungleLeaves) height(random.Source, int32) int32 { return l.tall }

func (l *jungleLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	top := l.offset.draw(r)
	if !e.wide {
		height = 1 + r.IntN(2)
	}
	for dy := top; dy >= top-height; dy-- {
		t.round(a, r, &e, e.y+dy, radius+e.more+1-dy)
	}
}

func (l *looseLeaves) height(r random.Source, _ int32) int32 { return l.tall.draw(r) }

func (l *looseLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	l.offset.draw(r)
	for range l.tries {
		x := e.x + r.IntN(radius) - r.IntN(radius)
		y := e.y + r.IntN(height) - r.IntN(height)
		z := e.z + r.IntN(radius) - r.IntN(radius)
		t.leave(a, r, x, y, z)
	}
}

func (l *cherryLeaves) height(r random.Source, _ int32) int32 { return l.tall.draw(r) }

func (l *cherryLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	e.y += l.offset.draw(r)
	wide := radius + e.more - 1
	l.row(t, a, r, &e, wide-2, height-3)
	l.row(t, a, r, &e, wide-1, height-4)
	for dy := height - 5; dy >= 0; dy-- {
		l.row(t, a, r, &e, wide, dy)
	}
	l.row(t, a, r, &e, wide, -1)
	l.below(t, a, r, &e, wide, -1)
	l.row(t, a, r, &e, wide-1, -2)
	l.below(t, a, r, &e, wide-1, -2)
}

func (l *cherryLeaves) row(t *tree, a *Area, r random.Source, e *treeEnd, radius, dy int32) {
	t.layer(a, r, e, e.y+dy, radius, func(dx, dz int32) bool {
		dx, dz = max(dx, -dx), max(dz, -dz)
		if dy == -1 && (dx == radius || dz == radius) && r.Float() < l.wideHole {
			return false
		}
		corner := dx == radius && dz == radius
		if radius > 2 {
			return !corner && (dx+dz <= radius*2-2 || r.Float() >= l.hole)
		}
		return !corner || r.Float() >= l.hole
	})
}

// eastFirst are the sides in the order in which leaves hang from them.
var eastFirst = [4][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}

// below lets leaves hang from the edges of a layer, one or two blocks deep.
func (l *cherryLeaves) below(t *tree, a *Area, r random.Source, e *treeEnd, radius, dy int32) {
	for _, s := range eastFirst {
		for k := -radius; k < radius; k++ {
			dx, dz := s[0]*radius+s[1]*k, s[1]*radius-s[0]*k
			if !t.hasLeaf(a, e.x+dx, e.y+dy, e.z+dz) {
				continue
			}
			if l.one(t, a, r, e, dx, dy-1, dz, l.hang) {
				l.one(t, a, r, e, dx, dy-2, dz, l.more)
			}
		}
	}
}

func (l *cherryLeaves) one(t *tree, a *Area, r random.Source, e *treeEnd, dx, dy, dz int32, chance float32) bool {
	if max(dx, -dx)+max(dy, -dy)+max(dz, -dz) > 7 || r.Float() > chance {
		return false
	}
	return t.leave(a, r, e.x+dx, e.y+dy, e.z+dz)
}

// hasLeaf reports whether the tree has put leaves at a place.
func (t *tree) hasLeaf(a *Area, x, y, z int32) bool {
	g := a.grown.leaves
	for i := len(g) - 1; i >= 0; i-- {
		if g[i] == [3]int32{x, y, z} {
			return true
		}
	}
	return false
}

func (l *poplarLeaves) height(r random.Source, _ int32) int32 { return l.tall.draw(r) }

func (l *poplarLeaves) grow(t *tree, a *Area, r random.Source, _ int32, e treeEnd, height, radius int32) {
	e.y += l.offset.draw(r)
	same := r.Bool() // the quarters where x and z go the same way are the wide ones
	for dy := height; dy >= 0; dy-- {
		wide := radius - 1
		switch {
		case dy == 0:
			wide = 2
		case dy == 1:
			wide = radius - 2
		case dy > height-3:
			wide = radius - 2 - (dy - height + 2)
		}
		more := int32(1)
		if dy >= height-1 {
			more = 2
		}
		t.layer(a, r, &e, e.y+dy, wide, func(dx, dz int32) bool {
			hole := r.Float() < l.hole
			limit := wide
			if dx != 0 && dz != 0 && (dx > 0 == (dz > 0)) == same {
				limit += more
			}
			d := max(dx, -dx) + max(dz, -dz)
			return d < limit || d == limit && !hole
		})
	}
}
