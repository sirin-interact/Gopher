package density

import "sync"

// Two chunks next to each other have the same corners of cells on the side between them, and the noise there costs the most of all ground. So the one that is made first leaves them
// for the other.

// sidesWide is how many boxes in each direction have a place for their sides.
const sidesWide = 32

// sides are those of all boxes of a function, in both directions. Many goroutines use them.
type sides struct {
	of [2][sidesWide * sidesWide]side

	lock sync.Mutex
	free [][]float32 // of sides that have been used. All are as large
	room []float32   // not given to any side yet
}

// take lends memory for a side. So that not every new chunk has to ask for some, it comes from larger pieces.
func (s *sides) take(size int) []float32 {
	s.lock.Lock()
	defer s.lock.Unlock()
	if n := len(s.free); n > 0 {
		out := s.free[n-1]
		if s.free = s.free[:n-1]; len(out) >= size {
			return out
		}
	}
	if len(s.room) < size {
		s.room = make([]float32, 16*size)
	}
	out := s.room[:size:size]
	s.room = s.room[size:]
	return out
}

func (s *sides) give(b []float32) {
	s.lock.Lock()
	s.free = append(s.free, b)
	s.lock.Unlock()
}

// side is the row of corners where a box begins.
type side struct {
	sync.Mutex
	x, y, z int32
	levels  int32     // of corners, from the lowest on, or 0 for no side
	columns int32     // of corners
	values  []float32 // of each upscale, column after column, or nil
}

// at returns the place for the side of a box that begins at x, z and goes on along x or along z.
func (s *sides) at(along int, x, z int32, b *Blocks) *side {
	i, k := x/(b.SX*b.X), z/(b.SZ*b.Z)
	return &s.of[along][(i&(sidesWide-1))*sidesWide+k&(sidesWide-1)]
}

// border is one of the four sides of a box.
type border struct {
	of     *side
	x, z   int32 // the first corner
	along  int   // 0 when the side goes along x, 1 along z
	known  bool
	corner int32 // the place of the first corner in the box
	step   int32 // from one to the next
	count  int32
}

// borders returns the four sides of the box of b.
func (b *Blocks) borders() [4]border {
	v := &b.shape
	right, back := v.X+(v.SX-1)*v.DX, v.Z+(v.SZ-1)*v.DZ
	all := [4]border{
		{x: v.X, z: v.Z, along: 1, step: 1, count: v.SZ},
		{x: right, z: v.Z, along: 1, step: 1, count: v.SZ, corner: (v.SX - 1) * v.SZ},
		{x: v.X, z: v.Z, along: 0, step: v.SZ, count: v.SX},
		{x: v.X, z: back, along: 0, step: v.SZ, count: v.SX, corner: v.SZ - 1},
	}
	for i := range all {
		all[i].of = b.f.sides.at(all[i].along, all[i].x, all[i].z, b)
	}
	return all
}

// read copies what is known of the side into the corners of all upscales. Then nobody needs it any more, as only two boxes have the same side: what stays in memory is the edge of the
// land that is made.
func (o *border) read(b *Blocks) {
	s, v := o.of, &b.shape
	s.Lock()
	defer s.Unlock()
	if s.levels < v.SY || s.columns != o.count || s.x != o.x || s.z != o.z || s.y != v.Y {
		return
	}
	o.known = true
	from := s.values
	for i := range b.parts {
		if p := &b.parts[i]; p.corners != nil {
			for k := range o.count {
				copy(p.corners[(o.corner+k*o.step)*v.SY:][:v.SY], from)
				from = from[s.levels:]
			}
		}
	}
	b.f.sides.give(s.values)
	s.values, s.levels = nil, 0
}

// write leaves the side for the box beyond it.
func (o *border) write(b *Blocks) {
	s, v := o.of, &b.shape
	s.Lock()
	defer s.Unlock()
	if s.x == o.x && s.z == o.z && s.y == v.Y && s.columns == o.count && s.levels >= v.SY {
		return
	}
	s.x, s.y, s.z, s.levels, s.columns = o.x, v.Y, o.z, v.SY, o.count
	if size := b.mixed * int((b.SY+1)*o.count); len(s.values) < size { // as much as the highest land needs
		s.values = b.f.sides.take(size)
	}
	to := s.values
	for i := range b.parts {
		if p := &b.parts[i]; p.corners != nil {
			for k := range o.count {
				copy(to, p.corners[(o.corner+k*o.step)*v.SY:][:v.SY])
				to = to[v.SY:]
			}
		}
	}
}

// fillCorners computes the corners of the cells of the box, but for those on sides that a box next to it has left.
func (b *Blocks) fillCorners() {
	all := b.borders()
	v := b.shape
	for i := range all {
		all[i].read(b)
	}
	inner := v // what is not known, which is always a smaller box
	if all[0].known {
		inner.X, inner.SX = inner.X+v.DX, inner.SX-1
	}
	if all[1].known {
		inner.SX--
	}
	if all[2].known {
		inner.Z, inner.SZ = inner.Z+v.DZ, inner.SZ-1
	}
	if all[3].known {
		inner.SZ--
	}
	if inner.SX <= 0 || inner.SZ <= 0 {
		return
	}
	first := (inner.X-v.X)/v.DX*v.SZ + (inner.Z-v.Z)/v.DZ
	for i := range b.parts {
		p := &b.parts[i]
		if p.corners == nil {
			continue
		}
		in := p.n.(*upscale).input
		if inner == v {
			b.c.fill(in, v, p.corners)
			continue
		}
		out := b.c.take(inner.Len())
		b.c.fill(in, inner, out)
		for x := range inner.SX {
			copy(p.corners[(first+x*v.SZ)*v.SY:][:inner.SZ*v.SY], out[x*inner.SZ*v.SY:])
		}
		b.c.give(out)
	}
	for i := range all {
		if !all[i].known {
			all[i].write(b)
		}
	}
}

// keepsSides reports whether the corners of all upscales are the same every time. Where a structure changes something they are not.
func (b *Blocks) keepsSides() bool {
	some := false
	for i := range b.parts {
		n, ok := b.parts[i].n.(*upscale)
		if !ok || !b.mixes(n) {
			continue
		}
		below := map[node]trait{}
		inspect(n.input, below)
		if _, ok := below[beardifier{}]; ok {
			return false
		}
		some = true
	}
	return some
}
