package feature

// How the versions before 26.4 count the steps from leaves to the next log. Measured with src/measure/old_leaf4.py and old_two.py of the oracle: 12,944 leaves of 120
// single trees of four kinds, and 28,154 of 28,155 leaves of 226 pairs of trees that touch (the last one hangs on the order in which a large oak got its logs).
// Of 48 readings the next best one has 17 leaves wrong.
//
// There is a list of places for each number of steps, kept as a hash set of Java keeps it. The first place of the lowest list is taken out and gets the number of its
// list. Each neighbour that was not taken out yet goes into the list of its own number or of one more than the lowest list so far, whichever is less. So leaves that
// are met twice may count one more than they are away, and a log of another tree begins anew.
// not measured: more than 8 places of a list that fall together in a table of 64 and more.

// placeSet is a hash set of Java that only ever gives its first entry.
type placeSet struct {
	heads, tails []int32 // of the chains by their place in the table, or -1
	nodes        []placeNode
	moved        []int32 // of grow
	n            int
	low          int // no chain before this one has an entry
}

type placeNode struct {
	at   [3]int32
	hash uint32
	next int32
}

func (s *placeSet) clear() {
	s.nodes, s.n = s.nodes[:0], 0
	s.room(firstTable)
}

// room makes an empty table.
func (s *placeSet) room(size int) {
	s.heads, s.tails, s.low = s.heads[:0], s.tails[:0], 0
	for range size {
		s.heads, s.tails = append(s.heads, -1), append(s.tails, -1)
	}
}

func (s *placeSet) hang(e int32) {
	at := int(s.nodes[e].hash) & (len(s.heads) - 1)
	s.nodes[e].next = -1
	if s.heads[at] < 0 {
		s.heads[at] = e
	} else {
		s.nodes[s.tails[at]].next = e
	}
	s.tails[at], s.low = e, min(s.low, at)
}

func (s *placeSet) add(x, y, z int32) {
	h := uint32((y+z*31)*31 + x)
	h ^= h >> 16
	at, chain := [3]int32{x, y, z}, 1
	for e := s.heads[int(h)&(len(s.heads)-1)]; e >= 0; e = s.nodes[e].next {
		if s.nodes[e].at == at {
			return
		}
		chain++
	}
	s.nodes = append(s.nodes, placeNode{at: at, hash: h})
	s.hang(int32(len(s.nodes) - 1))
	s.n++
	if chain > longChain && len(s.heads) < treeTable {
		s.grow()
	}
	if s.n > len(s.heads)*3/4 {
		s.grow()
	}
}

// grow doubles the table. The entries of a chain keep their order.
func (s *placeSet) grow() {
	s.moved = s.moved[:0]
	for _, e := range s.heads {
		for ; e >= 0; e = s.nodes[e].next {
			s.moved = append(s.moved, e)
		}
	}
	s.room(2 * len(s.heads))
	for _, e := range s.moved {
		s.hang(e)
	}
}

// take gives the first entry and forgets it.
func (s *placeSet) take() [3]int32 {
	for s.heads[s.low] < 0 {
		s.low++
	}
	e := s.heads[s.low]
	s.heads[s.low] = s.nodes[e].next
	s.n--
	return s.nodes[e].at
}

// recount is countLeaves of the versions before 26.4.
func (a *Area) recount() {
	g := &a.grown
	g.seen = append(g.seen[:0], g.own...)
	clear(g.seen)
	for i := range g.lists {
		g.lists[i].clear()
	}
	for _, p := range g.logs {
		g.lists[0].add(p[0], p[1], p[2])
	}
	for d := 0; ; {
		for d < len(g.lists) && g.lists[d].n == 0 {
			d++
		}
		if d == len(g.lists) {
			return
		}
		p := g.lists[d].take()
		i := g.at(p[0], p[1], p[2])
		g.seen[i>>6] |= 1 << (i & 63)
		if d > 0 {
			a.Set(p[0], p[1], p[2], a.steps.to[d][a.Get(p[0], p[1], p[2])])
		}
		for _, q := range allSides {
			x, y, z := p[0]+q[0], p[1]+q[1], p[2]+q[2]
			if !g.boxed(x, y, z) {
				continue
			}
			if i := g.at(x, y, z); g.seen[i>>6]>>(i&63)&1 != 0 {
				continue
			}
			s := a.Get(x, y, z)
			away := int(a.steps.of[s])
			if away == 0 && !a.steps.logs.Has(s) {
				continue
			}
			if away = min(away, d+1); away < len(g.lists) {
				g.lists[away].add(x, y, z)
				d = min(d, away)
			}
		}
	}
}
