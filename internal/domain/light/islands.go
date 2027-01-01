package light

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// reach is how far apart two columns with work may be and still write to a common neighbour.
const reach = 2

// Islands splits columns into groups that can be lit at the same time.
type Islands struct {
	cols   []*world.Column
	parent []int32
	size   []int32
	at     []int32
	sorted []*world.Column
	groups [][]*world.Column
	tasks  []Task
	splits []*division
}

func order(a, b geom.ChunkPos) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) }

// Group returns the columns that need light, the largest group first. It is valid until the next call.
func (g *Islands) Group(cols []*world.Column) [][]*world.Column {
	g.cols, g.parent, g.groups = g.cols[:0], g.parent[:0], g.groups[:0]
	for _, c := range cols {
		if c.NeedsLight() {
			g.cols = append(g.cols, c)
			g.parent = append(g.parent, int32(len(g.parent)))
		}
	}
	if len(g.cols) == 0 {
		return nil
	}
	if len(g.cols) == 1 {
		g.groups = append(g.groups, g.cols[:1:1])
		return g.groups
	}
	slices.SortFunc(g.cols, func(a, b *world.Column) int { return order(a.Pos, b.Pos) })
	for row := range int32(reach + 1) {
		g.join(row)
	}
	g.collect()
	return g.groups
}

// join links every column with those at most reach away in x, row rows further up.
func (g *Islands) join(row int32) {
	first := 0
	for i, c := range g.cols {
		z, x := c.Pos.Z-row, c.Pos.X-reach
		for first < i && (g.cols[first].Pos.Z < z || g.cols[first].Pos.Z == z && g.cols[first].Pos.X < x) {
			first++
		}
		for n := first; n < i && g.cols[n].Pos.Z == z && g.cols[n].Pos.X <= c.Pos.X+reach; n++ {
			a, b := g.root(int32(n)), g.root(int32(i))
			g.parent[max(a, b)] = min(a, b)
		}
	}
}

func (g *Islands) root(i int32) int32 {
	for g.parent[i] != i {
		g.parent[i] = g.parent[g.parent[i]]
		i = g.parent[i]
	}
	return i
}

func (g *Islands) collect() {
	n := len(g.cols)
	g.size = append(g.size[:0], make([]int32, n)...)
	g.at = append(g.at[:0], make([]int32, n)...)
	g.sorted = append(g.sorted[:0], g.cols...)
	for i := range g.cols {
		g.size[g.root(int32(i))]++
	}
	sum := int32(0)
	for i, size := range g.size {
		if size > 0 {
			g.at[i] = sum
			g.groups = append(g.groups, g.sorted[sum:sum+size:sum+size])
			sum += size
		}
	}
	for i, c := range g.cols {
		r := g.root(int32(i))
		g.sorted[g.at[r]] = c
		g.at[r]++
	}
	slices.SortStableFunc(g.groups, func(a, b []*world.Column) int { return len(b) - len(a) })
}
