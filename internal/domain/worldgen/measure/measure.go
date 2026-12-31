// Package measure measures what one kind of feature does to the ground, from
// nothing but the chunks that the game made: the chunks of bare ground and the
// same chunks after the feature. It knows no rule of the game. It says where
// the states differ, which changes belong together, and which states took the
// place of which.
package measure

import (
	"sort"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// Change is one place whose state is not the same in the ground and in the
// built chunk. X and Z are places in the world, counted from the corner of the
// world, and Y is a height in the world, so that changes of two chunks that
// touch can be put together.
type Change struct {
	X, Y, Z  int32
	From, To uint16 // the state of the ground and the state after the feature
}

// Compare returns every place whose state differs in the ground and in the
// built chunk, by chunk, y, z and x. A chunk of the ground without a built
// chunk of the same place is left out, and so is a built chunk without ground.
// Where the two chunks differ in length only the places both hold are compared.
// The places are counted first, so that the result is made in one piece.
func Compare(ground, built []*oracle.Chunk) []Change {
	type place struct{ x, z int32 }
	at := make(map[place]int32, len(built))
	for i, c := range built {
		at[place{x: c.X, z: c.Z}] = int32(i)
	}

	n := 0
	for _, g := range ground {
		if i, ok := at[place{x: g.X, z: g.Z}]; ok {
			n += differences(g.States, built[i].States)
		}
	}
	changes := make([]Change, 0, n)
	for _, g := range ground {
		i, ok := at[place{x: g.X, z: g.Z}]
		if !ok {
			continue
		}
		b := built[i]
		for j := range min(len(g.States), len(b.States)) {
			from, to := g.States[j], b.States[j]
			if from == to {
				continue
			}
			changes = append(changes, Change{
				X:    g.X*16 + int32(j&15),
				Y:    g.Bottom + int32(j>>8),
				Z:    g.Z*16 + int32((j>>4)&15),
				From: from,
				To:   to,
			})
		}
	}
	return changes
}

// differences counts the places of two chunks whose state is not the same.
func differences(ground, built []uint16) int {
	n := 0
	for j := range min(len(ground), len(built)) {
		if ground[j] != built[j] {
			n++
		}
	}
	return n
}

// Groups puts the changes into groups: two changes are in one group when a
// chain of changes links them and every step of the chain is at most reach
// places apart on each axis. Two changes that are further apart on any one axis
// are never in one group. The groups come by the first change of each, and the
// changes of a group keep the order they were given in.
func Groups(changes []Change, reach int32) [][]Change {
	n := len(changes)
	if n == 0 {
		return nil
	}

	// The changes are looked up by the cell that holds them. Two changes at most
	// reach apart on each axis are in the same cell or in neighbouring ones, so
	// only the 27 cells around one have to be searched and no pair of all the
	// changes has to be compared. The step of the cells grows until every cell
	// coordinate fits in cellBits bits; that only makes the search wider.
	step := max(reach, 1)
	limit := max(reach, 0)
	cells := make([][3]int32, n)
	spans := func() int32 {
		var lo, hi [3]int32
		for i := range cells {
			cells[i] = [3]int32{cellOf(changes[i].X, step), cellOf(changes[i].Y, step), cellOf(changes[i].Z, step)}
			if i == 0 {
				lo, hi = cells[i], cells[i]
				continue
			}
			for a := range cells[i] {
				lo[a], hi[a] = min(lo[a], cells[i][a]), max(hi[a], cells[i][a])
			}
		}
		span := int32(0)
		for a := range lo {
			span = max(span, hi[a]-lo[a]+1)
		}
		return span
	}
	for span := spans(); span > cellSpan && step < 1<<20; span = spans() {
		step <<= 1
	}

	slots := tableSize(n)
	f := finder{
		slots:  make([]cellSlot, slots),
		marked: make([]uint8, markSize),
		next:   make([]int32, n),
		mask:   uint64(slots - 1),
	}
	for i := range cells {
		f.put(pack(cells[i]), int32(i))
	}

	parent := make([]int32, n)
	size := make([]int32, n)
	for i := range parent {
		parent[i], size[i] = int32(i), 1
	}
	for i := range changes {
		for k, off := range offsets {
			c := cells[i]
			for j := f.get(pack([3]int32{c[0] + off[0], c[1] + off[1], c[2] + off[2]})); j >= 0; j = f.next[j] {
				if k == 0 && j < int32(i) { // the own cell, once: by the later of the two
					continue
				}
				o := changes[j]
				if abs(changes[i].X-o.X) > limit || abs(changes[i].Y-o.Y) > limit || abs(changes[i].Z-o.Z) > limit {
					continue
				}
				union(int32(i), j, parent, size)
			}
		}
	}

	// the groups, by the first change of each
	counts := make([]int32, n)
	starts := make([]int32, n)
	for i := range starts {
		starts[i] = int32(n)
	}
	groups := make([]int32, 0, n)
	for i := range changes {
		r := find(int32(i), parent)
		if starts[r] == int32(n) { // the first change of this group
			starts[r] = int32(i)
			groups = append(groups, r)
		}
		counts[r]++
	}
	sort.Slice(groups, func(a, b int) bool { return starts[groups[a]] < starts[groups[b]] })

	// Every group takes its room in one piece of memory, so that the number of
	// groups does not decide how much is made.
	out := make([][]Change, len(groups))
	where := make([]int32, n) // the group of a root, and -1 when it has none
	for i := range where {
		where[i] = -1
	}
	holds := make([]int, len(groups)) // where a group starts in the changes below
	held := make([]Change, n)
	pos := 0
	for g, r := range groups {
		where[r] = int32(g)
		holds[g] = pos
		pos += int(counts[r])
		out[g] = held[pos-int(counts[r]) : pos]
	}
	room := make([]int, len(groups)) // how many changes of a group are set already
	for i := range changes {
		g := where[find(int32(i), parent)]
		held[holds[g]+room[g]] = changes[i]
		room[g]++
	}
	return out
}

const (
	cellBits = 21
	cellSpan = 1 << cellBits
	cellMask = cellSpan - 1

	// markSize is the size of the small table of bytes that says which cells may
	// hold a change. It stays in the cache of the processor.
	markSize = 1 << 13
)

// offsets are the cell of the change itself and the 13 cells that come after
// it, so that every pair of neighbouring cells is searched once.
var offsets = [14][3]int32{}

func init() {
	k := 1
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for dz := int32(-1); dz <= 1; dz++ {
				first := dx
				if first == 0 {
					first = dy
					if first == 0 {
						first = dz
					}
				}
				if first <= 0 { // the own cell and the cells that come before it
					continue
				}
				offsets[k] = [3]int32{dx, dy, dz}
				k++
			}
		}
	}
}

func cellOf(v, step int32) int32 {
	q := v / step
	if v < 0 && q*step != v {
		q--
	}
	return q
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// pack puts the three cell coordinates into one number. Every cell lies in a
// window of cellSpan cells, so the window is all that has to be kept.
func pack(c [3]int32) int64 {
	return int64((c[0]+cellSpan/2)&cellMask)<<42 |
		int64((c[1]+cellSpan/2)&cellMask)<<21 |
		int64((c[2]+cellSpan/2)&cellMask)
}

// tableSize returns a power of two that is at least twice the changes, so that
// a cell is in a free half of the table at least.
func tableSize(n int) int {
	s := 16
	for s < 2*n {
		s <<= 1
	}
	return s
}

// cellSlot is one place of the table of a cell: the cell it holds and the
// first change in it.
type cellSlot struct {
	key   int64 // 0 is a free place, every other one holds a packed cell plus one
	first int32 // the first change of the cell, plus one; 0 when there is none
}

// finder is a table from a cell to the changes in it. Most of the 14 cells
// around a change hold nothing, so a small table of bytes, marked when a cell
// may be there, is looked at first: it stays in the cache and keeps the big
// table out of it.
type finder struct {
	slots  []cellSlot
	marked []uint8
	mask   uint64
	next   []int32 // the change before one in the same cell
}

func hash(key int64) uint64 {
	h := (uint64(key) + 1) * 0x9E3779B97F4A7C15
	h ^= h >> 29
	return h * 0xBF58476D1CE4E5B9
}

func (f *finder) slot(key int64) int {
	i := int(hash(key) & f.mask)
	for f.slots[i].key != 0 && f.slots[i].key != key+1 {
		i = (i + 1) & int(f.mask) //nolint:gosec // the mask is small
	}
	return i
}

func (f *finder) put(key int64, i int32) {
	f.marked[hash(key)&uint64(len(f.marked)-1)] = 1
	s := f.slot(key)
	if f.slots[s].key == 0 {
		f.slots[s].key, f.slots[s].first, f.next[i] = key+1, i+1, -1
		return
	}
	f.next[i], f.slots[s].first = f.slots[s].first-1, i+1
}

// get returns the first change of a cell, or -1 when the cell holds none.
func (f *finder) get(key int64) int32 {
	h := hash(key)
	if f.marked[h&uint64(len(f.marked)-1)] == 0 {
		return -1
	}
	s := f.slot(key)
	if f.slots[s].key == 0 {
		return -1
	}
	return f.slots[s].first - 1
}

func find(i int32, parent []int32) int32 {
	for parent[i] != i {
		parent[i] = parent[parent[i]]
		i = parent[i]
	}
	return i
}

func union(a, b int32, parent, size []int32) {
	ra, rb := find(a, parent), find(b, parent)
	if ra == rb {
		return
	}
	if size[ra] < size[rb] {
		ra, rb = rb, ra
	}
	parent[rb] = ra
	size[ra] += size[rb]
}

// Box is the smallest box that holds every change of a group.
type Box struct{ MinX, MinY, MinZ, MaxX, MaxY, MaxZ int32 }

// Width, Height and Depth are the sizes of a box in places.
func (b Box) Width() int32  { return b.MaxX - b.MinX + 1 }
func (b Box) Height() int32 { return b.MaxY - b.MinY + 1 }
func (b Box) Depth() int32  { return b.MaxZ - b.MinZ + 1 }

// Pair is a state of the ground with the state that took its place.
type Pair struct {
	From, To uint16
	Count    int
}

// Summary says what a group did: where it is, how many places it touched and
// which state took the place of which.
type Summary struct {
	Box   Box
	Count int
	Pairs []Pair // by how often they occur, most first, then by the states
}

// Summarise returns what a group of changes did.
func Summarise(group []Change) Summary {
	s := Summary{}
	if len(group) == 0 {
		return s
	}
	s.Box = Box{MinX: group[0].X, MinY: group[0].Y, MinZ: group[0].Z, MaxX: group[0].X, MaxY: group[0].Y, MaxZ: group[0].Z}
	how := map[uint32]int{}
	for _, c := range group {
		s.Count++
		s.Box.MinX, s.Box.MaxX = min(c.X, s.Box.MinX), max(c.X, s.Box.MaxX)
		s.Box.MinY, s.Box.MaxY = min(c.Y, s.Box.MinY), max(c.Y, s.Box.MaxY)
		s.Box.MinZ, s.Box.MaxZ = min(c.Z, s.Box.MinZ), max(c.Z, s.Box.MaxZ)
		how[uint32(c.From)<<16|uint32(c.To)]++
	}
	s.Pairs = make([]Pair, 0, min(len(how), 32))
	for key, count := range how {
		s.Pairs = append(s.Pairs, Pair{From: uint16(key >> 16), To: uint16(key), Count: count})
	}
	sort.Slice(s.Pairs, func(a, b int) bool {
		if s.Pairs[a].Count != s.Pairs[b].Count {
			return s.Pairs[a].Count > s.Pairs[b].Count
		}
		if s.Pairs[a].From != s.Pairs[b].From {
			return s.Pairs[a].From < s.Pairs[b].From
		}
		return s.Pairs[a].To < s.Pairs[b].To
	})
	return s
}
