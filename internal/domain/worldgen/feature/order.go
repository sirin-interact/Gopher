package feature

import (
	"cmp"
	"slices"
)

// The game keeps places in hash sets of Java and goes through them in the order that these have. Random numbers are drawn on the way, so the
// order decides what comes where.

// asInJava returns places, each once, in the order of a hash set. The result is valid until the next call.
func (a *Area) asInJava(l [][3]int32) [][3]int32 { return a.ordered(l, false) }

// inOrder returns places from below, and at one height as a hash set has them, as the game goes through the blocks of a tree.
func (a *Area) inOrder(l [][3]int32) [][3]int32 { return a.ordered(l, true) }

func (a *Area) ordered(l [][3]int32, byHeight bool) [][3]int32 {
	g := &a.grown
	g.sorting = g.sorting[:0]
	for i, p := range l {
		g.sorting = append(g.sorting, sortedPlace{p, hashInJava(p), int32(i)})
	}
	slices.SortFunc(g.sorting, func(p, q sortedPlace) int {
		return cmp.Or(cmp.Compare(p.hash, q.hash), cmp.Compare(p.at[0], q.at[0]), cmp.Compare(p.at[1], q.at[1]), cmp.Compare(p.at[2], q.at[2]), cmp.Compare(p.came, q.came))
	})
	g.sorting = slices.CompactFunc(g.sorting, func(p, q sortedPlace) bool { return p.at == q.at })
	slices.SortFunc(g.sorting, func(p, q sortedPlace) int { return cmp.Compare(p.came, q.came) })
	last, trees := tableSize(g.sorting)
	if trees {
		g.table.order(g.sorting) // came says from now on where a place stands in the set
		last = 1
	}
	last--
	slices.SortFunc(g.sorting, func(p, q sortedPlace) int {
		if byHeight && p.at[1] != q.at[1] {
			return cmp.Compare(p.at[1], q.at[1])
		}
		return cmp.Or(cmp.Compare(p.hash&last, q.hash&last), cmp.Compare(p.came, q.came))
	})
	g.ordered = g.ordered[:0]
	for _, p := range g.sorting {
		g.ordered = append(g.ordered, p.at)
	}
	return g.ordered
}

// onceInJava does what asInJava does for places that all differ, much faster, as nothing has to be sorted.
func (a *Area) onceInJava(l [][3]int32) [][3]int32 {
	g := &a.grown
	g.sorting = g.sorting[:0]
	for i, p := range l {
		g.sorting = append(g.sorting, sortedPlace{p, hashInJava(p), int32(i)})
	}
	room, trees := tableSize(g.sorting)
	var ends [1024]uint16 // where the places of each chain of the table begin, and then where the next one goes
	if trees || int(room) > len(ends) {
		return a.asInJava(l)
	}
	for i := range g.sorting {
		ends[g.sorting[i].hash&(room-1)]++
	}
	n := uint16(0)
	for i := range ends[:room] {
		n, ends[i] = n+ends[i], n
	}
	g.ordered = slices.Grow(g.ordered[:0], len(l))[:len(l)]
	for i := range g.sorting {
		c := &ends[g.sorting[i].hash&(room-1)]
		g.ordered[*c] = g.sorting[i].at
		*c++
	}
	return g.ordered
}

func hashInJava(p [3]int32) uint32 {
	h := uint32((p[1]+p[2]*31)*31 + p[0])
	return h ^ h>>16
}

// How the hash sets of Java keep their entries, which their documentation tells: the table doubles when it is three quarters full. A chain of more
// than 8 entries becomes a tree, but doubles the table instead while that has less than 64 places. A tree that is left with 6 is a chain again.
const (
	firstTable = 16
	longChain  = 8
	treeTable  = 64
	shortTree  = 6
)

// tableSize returns how many places the table has after it got these entries in their order, and whether a chain became a tree on the way,
// for which the simple order of chains does not hold.
func tableSize(l []sortedPlace) (size uint32, trees bool) {
	room := uint32(firstTable)
	var chains [1024]uint8
	for i := range l {
		if room <= uint32(len(chains)) {
			c := &chains[l[i].hash&(room-1)]
			if *c++; *c > longChain {
				if room >= treeTable {
					return 0, true
				}
				room *= 2
				count(chains[:], l[:i+1], room)
			}
		}
		if uint32(i+1) > room*3/4 {
			room *= 2
			count(chains[:], l[:i+1], room)
		}
	}
	return room, false
}

func count(chains []uint8, l []sortedPlace, room uint32) {
	if room > uint32(len(chains)) {
		return // more than 768 places in a set do not occur
	}
	clear(chains[:room])
	for i := range l {
		chains[l[i].hash&(room-1)]++
	}
}

// hashTable is a hash set of Java with everything that has an influence on the order of its entries. It is only needed when many entries fall
// into one place.
type hashTable struct {
	first []int32 // entry by place, or -1
	tree  []int32 // root by place, or -1 for a chain
	nodes []hashNode
}

type hashNode struct {
	hash                int32
	next, prev          int32
	parent, left, right int32
	red                 bool
}

// order writes into came where each entry stands.
func (t *hashTable) order(l []sortedPlace) {
	t.nodes = t.nodes[:0]
	t.empty(firstTable)
	for i := range l {
		t.nodes = append(t.nodes, hashNode{hash: int32(l[i].hash), next: -1, prev: -1, parent: -1, left: -1, right: -1})
		t.add(int32(i))
		if (i+1)*4 > len(t.first)*3 {
			t.grow()
		}
	}
	n := int32(0)
	for _, e := range t.first {
		for ; e >= 0; e = t.nodes[e].next {
			l[e].came = n
			n++
		}
	}
}

func (t *hashTable) empty(room int) {
	t.first, t.tree = t.first[:0], t.tree[:0]
	for range room {
		t.first, t.tree = append(t.first, -1), append(t.tree, -1)
	}
}

func (t *hashTable) add(e int32) {
	at := int(uint32(t.nodes[e].hash) & uint32(len(t.first)-1))
	if t.first[at] < 0 {
		t.first[at] = e
		return
	}
	if t.tree[at] >= 0 {
		p := t.hang(at, e)
		after := t.nodes[p].next // in a tree an entry comes right behind its parent
		t.nodes[e].prev, t.nodes[e].next, t.nodes[p].next = p, after, e
		if after >= 0 {
			t.nodes[after].prev = e
		}
		t.settle(at, e)
		t.lead(at)
		return
	}
	n, last := 2, t.first[at]
	for ; t.nodes[last].next >= 0; n++ {
		last = t.nodes[last].next
	}
	t.nodes[last].next, t.nodes[e].prev = e, last
	if n > longChain {
		if len(t.first) < treeTable {
			t.grow()
		} else {
			t.plant(at)
		}
	}
}

// plant makes a tree of a chain.
func (t *hashTable) plant(at int) {
	t.tree[at] = -1
	for e := t.first[at]; e >= 0; e = t.nodes[e].next {
		n := &t.nodes[e]
		n.parent, n.left, n.right, n.red = -1, -1, -1, false
		if t.tree[at] < 0 {
			t.tree[at] = e
			continue
		}
		t.hang(at, e)
		t.settle(at, e)
	}
	t.lead(at)
}

// hang puts an entry into a tree as a leaf and returns its parent.
func (t *hashTable) hang(at int, e int32) int32 {
	p := t.tree[at]
	for {
		side := &t.nodes[p].right
		if t.nodes[e].hash <= t.nodes[p].hash { // Java decides between equal ones by what it does not tell
			side = &t.nodes[p].left
		}
		if *side < 0 {
			*side = e
			t.nodes[e].parent = p
			return p
		}
		p = *side
	}
}

// settle balances a red-black tree after a new leaf.
func (t *hashTable) settle(at int, e int32) {
	n := t.nodes
	n[e].red = true
	for n[e].parent >= 0 && n[n[e].parent].red {
		p := n[e].parent
		g := n[p].parent
		left := n[g].left == p
		uncle := n[g].left
		if left {
			uncle = n[g].right
		}
		if uncle >= 0 && n[uncle].red {
			n[p].red, n[uncle].red, n[g].red = false, false, true
			e = g
			continue
		}
		if left != (n[p].left == e) {
			t.turn(at, p, left)
			e, p = p, e
		}
		n[p].red, n[g].red = false, true
		t.turn(at, g, !left)
	}
	n[t.tree[at]].red = false
}

// turn rotates a tree at a node, to the left or to the right.
func (t *hashTable) turn(at int, e int32, left bool) {
	n := t.nodes
	var up int32
	if left {
		up = n[e].right
		n[e].right = n[up].left
		if n[e].right >= 0 {
			n[n[e].right].parent = e
		}
		n[up].left = e
	} else {
		up = n[e].left
		n[e].left = n[up].right
		if n[e].left >= 0 {
			n[n[e].left].parent = e
		}
		n[up].right = e
	}
	p := n[e].parent
	n[up].parent, n[e].parent = p, up
	switch {
	case p < 0:
		t.tree[at] = up
	case n[p].left == e:
		n[p].left = up
	default:
		n[p].right = up
	}
}

// lead brings the root to the front of its chain.
func (t *hashTable) lead(at int) {
	root, first, n := t.tree[at], t.first[at], t.nodes
	if root == first {
		return
	}
	before, after := n[root].prev, n[root].next
	if after >= 0 {
		n[after].prev = before
	}
	if before >= 0 {
		n[before].next = after
	}
	n[first].prev, n[root].next, n[root].prev = root, first, -1
	t.first[at] = root
}

// grow doubles the table. Every chain falls apart into two, in the order that it had.
func (t *hashTable) grow() {
	old, trees, room := slices.Clone(t.first), slices.Clone(t.tree), len(t.first)
	t.empty(room * 2)
	for at, e := range old {
		var first, last [2]int32
		first, last = [2]int32{-1, -1}, [2]int32{-1, -1}
		var n [2]int
		for e >= 0 {
			next, k := t.nodes[e].next, 0
			if uint32(t.nodes[e].hash)&uint32(room) != 0 {
				k = 1
			}
			t.nodes[e].next, t.nodes[e].prev = -1, last[k]
			if last[k] >= 0 {
				t.nodes[last[k]].next = e
			} else {
				first[k] = e
			}
			last[k] = e
			n[k]++
			e = next
		}
		for k := range 2 {
			to := at + k*room
			t.first[to] = first[k]
			if trees[at] < 0 || n[k] <= shortTree {
				continue
			}
			if n[1-k] == 0 {
				t.tree[to] = trees[at] // all stay together and the tree stays as it is
			} else {
				t.plant(to)
			}
		}
	}
}
