package feature

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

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
)

func (b *Book) foliage(o, of *object) leafShape {
	c := crownSize{o.ints("radius"), o.ints("offset")}
	var l leafShape
	switch o.kind {
	case "blob_foliage_placer":
		l = &blobLeaves{c, o.integer("height")}
	case "spruce_foliage_placer":
		l = &spruceLeaves{c, o.ints("trunk_height")}
	case "pine_foliage_placer":
		l = &pineLeaves{c, o.ints("height")}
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
