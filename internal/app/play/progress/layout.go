package progress

import "slices"

// place gives every advancement of a tab a spot of its own, x steps from the root and beside the middle of its children.
func place(root *advancement) {
	if root.Display == nil {
		return
	}
	moved := map[*advancement]float32{} // how far a subtree is below where it was worked out
	upper, _ := outline(root, 0, moved)
	var settle func(a *advancement, by float32)
	settle = func(a *advancement, by float32) {
		by += moved[a]
		a.Y += by
		for _, x := range a.shown() {
			settle(x, by)
		}
	}
	settle(root, -slices.Min(upper))
}

// shown are the next descendants that are drawn, whatever is between.
func (a *advancement) shown() (list []*advancement) {
	for _, x := range a.children {
		if x.Display != nil {
			list = append(list, x)
		} else {
			list = append(list, x.shown()...)
		}
	}
	return list
}

// outline places a subtree by itself and returns its first and last row at every depth.
func outline(a *advancement, depth float32, moved map[*advancement]float32) (upper, lower []float32) {
	list := a.shown()
	for _, x := range list {
		up, low := outline(x, depth+1, moved)
		by := float32(0)
		for i := range min(len(lower), len(up)) {
			by = max(by, lower[i]+1-up[i])
		}
		moved[x] = by
		for i := range up {
			if i < len(lower) {
				lower[i] = low[i] + by
				continue
			}
			upper, lower = append(upper, up[i]+by), append(lower, low[i]+by)
		}
	}
	if a.X, a.Y = depth, 0; len(list) > 0 {
		first, last := list[0], list[len(list)-1]
		a.Y = (first.Y + moved[first] + last.Y + moved[last]) / 2
	}
	return slices.Insert(upper, 0, a.Y), slices.Insert(lower, 0, a.Y)
}
