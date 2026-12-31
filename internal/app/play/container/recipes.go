package container

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

// Filled says what came of a click in the recipe book.
type Filled uint8

const (
	NotHere Filled = iota // nothing was changed
	Lacking               // the grid is empty now, and the client is to show what is missing
	Placed
)

// Fill puts what a recipe needs into the open window, once more or as often as it can. It works out everything before it touches a slot.
func (s *Screen) Fill(id int32, v *recipe.View, all bool) Filled {
	w := s.usable()
	if w == nil || w.id != id || len(v.Inputs) == 0 {
		return NotHere
	}
	in, width := w.takes(v)
	if in == nil {
		return NotHere
	}
	cells := max(width*width, 1)
	before := make([]item.Stack, cells)
	pool := inventory.New(s.book.Items, inventory.MainSize)
	for i := range inventory.MainSize {
		pool.Set(i, s.Inv.Get(i))
	}
	for i := range before {
		before[i] = in.Get(i)
		if !s.stow(pool, before[i]) {
			return NotHere
		}
	}
	parts, at := spread(v, width)
	p := newPlan(s, v, parts, pool.All())
	n := int32(1)
	switch {
	case all:
		n = p.most()
	case p.holds(before, at):
		if n = least(before) + 1; !p.fits(n) {
			return Placed
		}
	}
	if n < 1 || !p.fits(n) {
		s.put(in, make([]item.Stack, cells), pool)
		return Lacking
	}
	after := make([]item.Stack, cells)
	for i, k := range p.chosen {
		after[at[i]] = s.take(pool, p.kinds[k], n)
	}
	s.put(in, after, pool)
	return Placed
}

// stow adds x to the pool like Add, and reports whether there was a place for all of it.
func (s *Screen) stow(pool *inventory.Inventory, x item.Stack) bool {
	for _, empty := range [...]bool{false, true} {
		for i := 0; i < pool.Len() && !x.Empty(); i++ {
			if have := pool.Get(i); have.Empty() == empty && have.Count < pool.Size(x) && (empty || s.hashes.Same(have, x)) {
				x = pool.Put(i, x)
			}
		}
	}
	return x.Empty()
}

// put carries out a change that was worked out. Slots that stay the same are not touched.
func (s *Screen) put(in *inventory.Inventory, cells []item.Stack, pool *inventory.Inventory) {
	set := func(v *inventory.Inventory, i int, x item.Stack) {
		if have := v.Get(i); have.Count != x.Count || !s.hashes.Same(have, x) {
			v.Set(i, x)
		}
	}
	for i := range inventory.MainSize {
		set(s.Inv, i, pool.Get(i))
	}
	for i, x := range cells {
		set(in, i, x)
	}
}

// takes returns the inputs of the window that a recipe is for, with the width of its grid, or nil.
func (w *Window) takes(v *recipe.View) (*inventory.Inventory, int) {
	switch {
	case v.Form == recipe.Cooked && w.cooks != nil && w.cooks.at == v.At:
		return w.cooks.Slots, 0
	case w.crafts == nil:
	case v.Form == recipe.Shaped && v.Width <= w.crafts.width && v.Height <= w.crafts.width,
		v.Form == recipe.Shapeless && len(v.Inputs) <= w.crafts.width*w.crafts.width:
		return w.crafts.in, w.crafts.width
	}
	return nil, 0
}

// spread returns the inputs without gaps, and the cell of each.
func spread(v *recipe.View, width int) (parts []recipe.Choice, at []int) {
	for i, c := range v.Inputs {
		if c.Gap() {
			continue
		}
		cell := i
		if v.Form == recipe.Shaped {
			cell = i/v.Width*width + i%v.Width
		}
		parts, at = append(parts, c), append(at, cell)
	}
	return parts, at
}

// plan finds an item for every input.
type plan struct {
	kinds  []item.Stack // with how many there are
	sizes  []int32
	suits  [][]int // kinds by input
	chosen []int   // kind by input
	used   []int32
	seen   []bool
	same   func(a, b item.Stack) bool
}

func newPlan(s *Screen, v *recipe.View, parts []recipe.Choice, stock []item.Stack) *plan {
	p := &plan{suits: make([][]int, len(parts)), chosen: make([]int, len(parts)), same: s.hashes.Same}
	c := s.book.Items
	for _, x := range stock {
		if x.Empty() {
			continue
		}
		if k := slices.IndexFunc(p.kinds, func(o item.Stack) bool { return p.same(o, x) }); k >= 0 {
			p.kinds[k].Count += x.Count
			continue
		}
		p.kinds, p.sizes = append(p.kinds, x), append(p.sizes, c.StackSize(x))
	}
	for k, x := range p.kinds {
		common := c.Damage(x) == 0 && !c.Has(x, c.Types.CustomName) && len(s.book.Enchantments.Attached(x)) == 0
		for i := range parts {
			if exact := slices.ContainsFunc(parts[i].Exact, func(o item.Stack) bool { return p.same(o, x) }); exact || common && parts[i].Items.Has(x) {
				p.suits[i] = append(p.suits[i], k)
			}
		}
	}
	p.used, p.seen = make([]int32, len(p.kinds)), make([]bool, len(p.kinds))
	return p
}

// fits looks for a kind of item for every input so that there are n of it for each.
func (p *plan) fits(n int32) bool {
	clear(p.used)
	for i := range p.chosen {
		p.chosen[i] = -1
	}
	for i := range slices.Backward(p.chosen) { // each kind fills as many as it can, the first one the last places
		clear(p.seen)
		if !p.assign(i, n) {
			return false
		}
	}
	return true
}

func (p *plan) assign(part int, n int32) bool {
	usable := func(k int) bool { return !p.seen[k] && p.sizes[k] >= n && p.kinds[k].Count >= n }
	for _, k := range p.suits[part] {
		if usable(k) && (p.used[k]+1)*n <= p.kinds[k].Count {
			p.used[k]++
			p.chosen[part] = k
			return true
		}
	}
	for _, k := range p.suits[part] {
		if !usable(k) {
			continue
		}
		p.seen[k] = true
		for other, has := range p.chosen {
			if has == k && other != part && p.assign(other, n) {
				p.chosen[part] = k
				return true
			}
		}
	}
	return false
}

func (p *plan) most() int32 {
	low, high := int32(0), slices.Max(append(p.sizes, 0))
	for low < high {
		if mid := (low + high + 1) / 2; p.fits(mid) {
			low = mid
		} else {
			high = mid - 1
		}
	}
	return low
}

// holds reports whether the cells have what the inputs need already, and nothing else.
func (p *plan) holds(cells []item.Stack, at []int) bool {
	for i, cell := range at {
		if !slices.ContainsFunc(p.suits[i], func(k int) bool { return p.same(p.kinds[k], cells[cell]) }) {
			return false
		}
	}
	return len(slices.DeleteFunc(slices.Clone(cells), item.Stack.Empty)) == len(at)
}

func least(cells []item.Stack) int32 {
	n := int32(0)
	for _, x := range cells {
		if !x.Empty() && (n == 0 || x.Count < n) {
			n = x.Count
		}
	}
	return n
}

// take removes n items like kind, which are there.
func (s *Screen) take(from *inventory.Inventory, kind item.Stack, n int32) item.Stack {
	left := n
	for i := 0; i < from.Len() && left > 0; i++ {
		if s.hashes.Same(from.Get(i), kind) {
			left -= from.Take(i, left).Count
		}
	}
	return kind.WithCount(n - left)
}
