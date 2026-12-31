package item

import (
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// share is the part of a bundle that something fills.
type share struct{ num, den int64 }

var whole = share{1, 1}

// plus rounds up to a whole when the result has no small denominator, which only odd custom stack sizes can cause.
func (a share) plus(b share) share {
	num, den := a.num*b.den+b.num*a.den, a.den*b.den
	x, y := num, den
	for y != 0 {
		x, y = y, x%y
	}
	if num >= den || den/x > maxDenominator {
		return whole
	}
	return share{num / x, den / x}
}

func (a share) full() bool { return a.num >= a.den }

const (
	maxDenominator   = 1 << 24
	bundleInBundle   = 16
	maxBundleNesting = 16
)

// Nested reads the stacks inside a component such as bundle_contents. It is false when s has no such component or when
// something in it cannot be read, and must therefore not be changed.
func (c *Catalog) Nested(s Stack, t registry.ID) ([]Stack, bool) {
	v, ok := c.Get(s, t)
	n := Length(v)
	if !ok || n < 0 {
		return nil, false
	}
	stacks := make([]Stack, n)
	for i := range stacks {
		m, ok := Element(v, i).(*nbt.Compound)
		if !ok {
			return nil, false
		}
		inner, err := c.Decode(m)
		if err != nil || inner.Empty() {
			return nil, false
		}
		stacks[i] = inner
	}
	return stacks, true
}

// WithNested replaces the stacks inside a component such as bundle_contents.
func (c *Catalog) WithNested(s Stack, t registry.ID, stacks []Stack) Stack {
	l := &nbt.List{}
	for _, inner := range stacks {
		l.Append(c.EncodeNested(inner))
	}
	return c.With(s, t, l)
}

func (c *Catalog) weight(s Stack, depth int) (share, bool) {
	if inner, ok := c.Nested(s, c.Types.BundleContents); ok && depth < maxBundleNesting {
		w, ok := c.contentWeight(inner, depth+1)
		return w.plus(share{1, bundleInBundle}), ok
	}
	if bees, _ := c.Get(s, c.Types.Bees); Length(bees) > 0 {
		return whole, true
	}
	return share{1, int64(c.StackSize(s))}, depth < maxBundleNesting
}

func (c *Catalog) contentWeight(stacks []Stack, depth int) (share, bool) {
	total := share{0, 1}
	for _, s := range stacks {
		w, ok := c.weight(s, depth)
		if !ok {
			return whole, false
		}
		all := share{w.num * int64(s.Count), w.den}
		if all.full() {
			return whole, true
		}
		if total = total.plus(all); total.full() {
			return whole, true
		}
	}
	return total, true
}

// BundleRoom returns how many items of the kind of s still fit into a bundle with the given content.
func (c *Catalog) BundleRoom(content []Stack, s Stack) int32 {
	if s.Empty() || !c.FitsInContainers(s) {
		return 0
	}
	used, ok := c.contentWeight(content, 0)
	each, valid := c.weight(s, 0)
	if !ok || !valid || used.full() {
		return 0
	}
	return int32(min((used.den-used.num)*each.den/(used.den*each.num), int64(s.Count)))
}

// FitsInContainers reports whether an item may be stored inside other items. Shulker boxes may not.
func (c *Catalog) FitsInContainers(s Stack) bool {
	if !c.known(s.Item) {
		return false
	}
	block := c.Data.Items[s.Item].Block
	return block < 0 || int(block) >= len(c.Data.Blocks) || c.Data.Blocks[block].Class != "ShulkerBoxBlock"
}

// Unpack takes the first stack out of a bundle. It is false when there is none.
func (c *Catalog) Unpack(bundle Stack) (left, out Stack, ok bool) {
	content, ok := c.Nested(bundle, c.Types.BundleContents)
	if !ok || len(content) == 0 {
		return bundle, Stack{}, false
	}
	return c.WithNested(bundle, c.Types.BundleContents, content[1:]), content[0], true
}
