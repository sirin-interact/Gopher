package native

import (
	"math"
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/roma/vm"
)

// spans turns a shape into rows of pixels: those whose centre is inside.
type spans struct {
	normalize bool // points go to the middle of pixels, so that the same shape looks the same everywhere
	evenOdd   bool
	lo, hi    [2]int // the clip
	edges     []edge

	from, at [2]float64 // where the part of the path begins, and where it is
	moved    [2]float64 // how far normalize has moved the last point
	box      [4]float64
	some     bool

	sorted bool
	y      int // the row that comes next
	row    []int
	active []edge
}

// edge goes down. dir is 1 when the path did, and -1 when it went up.
type edge struct {
	x0, y0, x1, y1 float64
	dir            int
}

var shapes struct {
	sync.Mutex
	next int64
	all  map[int64]*spans
}

func (s *spans) point(x, y float64) [2]float64 {
	p := [2]float64{x, y}
	if s.normalize {
		p = [2]float64{math.Floor(x+0.25) + 0.25, math.Floor(y+0.25) + 0.25}
		s.moved = [2]float64{p[0] - x, p[1] - y}
	}
	return p
}

func (s *spans) include(p [2]float64) {
	if !s.some {
		s.box, s.some = [4]float64{p[0], p[1], p[0], p[1]}, true
		return
	}
	s.box = [4]float64{min(s.box[0], p[0]), min(s.box[1], p[1]), max(s.box[2], p[0]), max(s.box[3], p[1])}
}

func (s *spans) line(p [2]float64) {
	a, b, dir := s.at, p, 1
	s.at = p
	s.include(p)
	if a[1] == b[1] {
		return
	}
	if a[1] > b[1] {
		a, b, dir = b, a, -1
	}
	s.edges = append(s.edges, edge{a[0], a[1], b[0], b[1], dir})
}

func (s *spans) close() {
	if s.at != s.from {
		s.line(s.from)
	}
}

// add takes a part of a path in the form of java.awt.geom.PathIterator.
func (s *spans) add(kind int, c []float64) {
	switch kind {
	case 0:
		s.close()
		s.at = s.point(c[0], c[1])
		s.from = s.at
		s.include(s.at)
	case 1:
		s.line(s.point(c[0], c[1]))
	case 2, 3:
		before := s.moved
		p := [][2]float64{s.at, {c[0] + before[0], c[1] + before[1]}}
		if kind == 3 {
			p = append(p, [2]float64{c[2], c[3]})
		}
		end := s.point(c[len(c)-2], c[len(c)-1])
		if kind == 3 {
			p[2][0] += s.moved[0]
			p[2][1] += s.moved[1]
		} else { // one point belongs to both ends
			p[1] = [2]float64{c[0] + (before[0]+s.moved[0])/2, c[1] + (before[1]+s.moved[1])/2}
		}
		p = append(p, end)
		s.curve(p, 0)
	case 4:
		s.close()
	}
}

// curve halves a curve until its control points are less than a pixel away from a line.
func (s *spans) curve(p [][2]float64, depth int) {
	end := p[len(p)-1]
	flat := true
	for _, c := range p[1 : len(p)-1] {
		dx, dy := end[0]-p[0][0], end[1]-p[0][1]
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = min(1, max(0, ((c[0]-p[0][0])*dx+(c[1]-p[0][1])*dy)/l))
		}
		x, y := c[0]-p[0][0]-t*dx, c[1]-p[0][1]-t*dy
		flat = flat && x*x+y*y <= 1
	}
	if flat || depth == 10 {
		s.line(end)
		return
	}
	n := len(p)
	a, b := make([][2]float64, n), slices.Clone(p)
	for k := range n {
		a[k] = b[0]
		for j := range n - 1 - k {
			b[j] = [2]float64{(b[j][0] + b[j+1][0]) / 2, (b[j][1] + b[j+1][1]) / 2}
		}
	}
	s.curve(a, depth+1)
	s.curve(b, depth+1)
}

// next returns the next run of pixels, x and y from and to.
func (s *spans) next() (box [4]int32, ok bool) {
	if !s.sorted {
		s.sorted = true
		slices.SortFunc(s.edges, func(a, b edge) int {
			if a.y0 < b.y0 {
				return -1
			} else if a.y0 > b.y0 {
				return 1
			}
			return 0
		})
		if s.y = s.hi[1]; s.some {
			s.y = max(s.lo[1], int(math.Ceil(s.box[1]-0.5)))
		}
	}
	for len(s.row) == 0 {
		if s.y >= s.hi[1] || len(s.edges) == 0 && len(s.active) == 0 {
			return box, false
		}
		s.fill(float64(s.y) + 0.5)
		s.y++
	}
	box = [4]int32{int32(s.row[0]), int32(s.y - 1), int32(s.row[1]), int32(s.y)}
	s.row = s.row[2:]
	return box, true
}

// fill finds the runs of the row whose middle is at y.
func (s *spans) fill(y float64) {
	for len(s.edges) > 0 && s.edges[0].y0 <= y {
		s.active = append(s.active, s.edges[0])
		s.edges = s.edges[1:]
	}
	s.active = slices.DeleteFunc(s.active, func(e edge) bool { return e.y1 <= y })
	type cross struct {
		x   float64
		dir int
	}
	l := make([]cross, len(s.active))
	for i, e := range s.active {
		l[i] = cross{e.x0 + (y-e.y0)*(e.x1-e.x0)/(e.y1-e.y0), e.dir}
	}
	slices.SortFunc(l, func(a, b cross) int {
		if a.x < b.x {
			return -1
		} else if a.x > b.x {
			return 1
		}
		return 0
	})
	s.row = s.row[:0]
	n := 0
	begin := 0.0
	for _, c := range l {
		was := n != 0
		if s.evenOdd {
			n ^= 1
		} else {
			n += c.dir
		}
		if is := n != 0; !was && is {
			begin = c.x
		} else if was && !is {
			from, to := max(s.lo[0], int(math.Floor(begin+0.5))), min(s.hi[0], int(math.Floor(c.x+0.5)))
			if k := len(s.row); from < to && k > 0 && s.row[k-1] >= from {
				s.row[k-1] = max(s.row[k-1], to)
			} else if from < to {
				s.row = append(s.row, from, to)
			}
		}
	}
}

// registerSpans has sun.java2d.pipe.ShapeSpanIterator.
func registerSpans(m *vm.VM) {
	const c = "sun/java2d/pipe/ShapeSpanIterator."
	field := func(r vm.Ref) uint32 { return m.ClassOf(r).FindField("pData", "J").Offset }
	get := func(r vm.Ref) *spans {
		shapes.Lock()
		defer shapes.Unlock()
		if s := shapes.all[m.Long(r, field(r))]; s != nil {
			return s
		}
		return &spans{}
	}
	put := func(name string, f func(t *vm.Thread, s *spans, a vm.Args) uint64) {
		m.Register(c+name, func(t *vm.Thread, a vm.Args) uint64 { return f(t, get(a.Ref(0)), a) })
	}
	m.Register(c+"setNormalize(Z)V", func(_ *vm.Thread, a vm.Args) uint64 {
		s := &spans{normalize: a.Bool(1)}
		shapes.Lock()
		defer shapes.Unlock()
		if shapes.all == nil {
			shapes.all = map[int64]*spans{}
		}
		shapes.next++
		shapes.all[shapes.next] = s
		m.SetLong(a.Ref(0), field(a.Ref(0)), shapes.next)
		return 0
	})
	m.Register(c+"dispose()V", func(_ *vm.Thread, a vm.Args) uint64 {
		shapes.Lock()
		defer shapes.Unlock()
		delete(shapes.all, m.Long(a.Ref(0), field(a.Ref(0))))
		m.SetLong(a.Ref(0), field(a.Ref(0)), 0)
		return 0
	})
	put("setOutputAreaXYXY(IIII)V", func(_ *vm.Thread, s *spans, a vm.Args) uint64 {
		s.lo, s.hi = [2]int{int(a.Int(1)), int(a.Int(2))}, [2]int{int(a.Int(3)), int(a.Int(4))}
		return 0
	})
	put("intersectClipBox(IIII)V", func(_ *vm.Thread, s *spans, a vm.Args) uint64 {
		for i := range 2 {
			s.lo[i], s.hi[i] = max(s.lo[i], int(a.Int(1+i))), min(s.hi[i], int(a.Int(3+i)))
		}
		return 0
	})
	put("setRule(I)V", func(_ *vm.Thread, s *spans, a vm.Args) uint64 { s.evenOdd = a.Int(1) == 0; return 0 })
	put("addSegment(I[F)V", func(t *vm.Thread, s *spans, a vm.Args) uint64 {
		kind := int(a.Int(1))
		n := [...]int{2, 2, 4, 6, 0}[kind]
		v := m.Ints(a.Ref(2))
		l := make([]float64, n)
		for i := range l {
			l[i] = float64(math.Float32frombits(uint32(v[i])))
		}
		s.add(kind, l)
		return 0
	})
	for name, kind := range map[string]int{"moveTo(FF)V": 0, "lineTo(FF)V": 1, "quadTo(FFFF)V": 2, "curveTo(FFFFFF)V": 3} {
		n := [...]int{2, 2, 4, 6}[kind]
		put(name, func(_ *vm.Thread, s *spans, a vm.Args) uint64 {
			l := make([]float64, n)
			for i := range l {
				l[i] = float64(math.Float32frombits(uint32(a.Int(1 + i))))
			}
			s.add(kind, l)
			return 0
		})
	}
	put("closePath()V", func(_ *vm.Thread, s *spans, _ vm.Args) uint64 { s.close(); return 0 })
	put("pathDone()V", func(_ *vm.Thread, s *spans, _ vm.Args) uint64 { s.close(); return 0 })
	put("appendPoly([I[IIII)V", func(t *vm.Thread, s *spans, a vm.Args) uint64 {
		if a.Ref(1) == 0 || a.Ref(2) == 0 {
			t.Throw("java/lang/NullPointerException", "polygon data arrays")
			return 0
		}
		xs, ys, n := m.Ints(a.Ref(1)), m.Ints(a.Ref(2)), int(a.Int(3))
		if n > len(xs) || n > len(ys) {
			t.Throw("java/lang/ArrayIndexOutOfBoundsException", "polygon data arrays")
			return 0
		}
		s.evenOdd = true
		for i := range n {
			s.add(min(i, 1), []float64{float64(xs[i]) + float64(a.Int(4)), float64(ys[i]) + float64(a.Int(5))})
		}
		s.close()
		return 0
	})
	put("getPathBox([I)V", func(_ *vm.Thread, s *spans, a vm.Args) uint64 {
		for i, v := range s.box {
			m.Ints(a.Ref(1))[i] = int32(math.Ceil(v - 0.5))
		}
		return 0
	})
	put("nextSpan([I)Z", func(_ *vm.Thread, s *spans, a vm.Args) uint64 {
		b, ok := s.next()
		if ok {
			copy(m.Ints(a.Ref(1)), b[:])
		}
		return vm.Bool(ok)
	})
	put("skipDownTo(I)V", func(_ *vm.Thread, s *spans, a vm.Args) uint64 {
		if y := int(a.Int(1)); !s.sorted {
			s.lo[1] = max(s.lo[1], y)
		} else if y > s.y-1 {
			s.y, s.row = max(s.y, y), nil
		}
		return 0
	})
	zero := func(*vm.Thread, *spans, vm.Args) uint64 { return 0 }
	put("getNativeIterator()J", zero)
	put("getNativeConsumer()J", zero)
}
