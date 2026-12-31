package nbt

import (
	"maps"
	"slices"
)

// Pack makes a list of values, which are wrapped as Unwrap undoes it when their kinds differ. It takes over the slice.
func Pack(items []any) *List {
	l := &List{Items: items}
	mixed := false
	for i, v := range items {
		k, _ := KindOf(v)
		if i == 0 {
			l.Kind = k
		}
		mixed = mixed || k != l.Kind
	}
	if mixed {
		l.Kind = CompoundKind
		for i, v := range items {
			if _, ok := v.(*Compound); !ok {
				items[i] = NewCompound().Put("", v)
			}
		}
	}
	return l
}

// Compounds returns the elements of a list of compounds, and none for anything else.
func Compounds(v any) (all []*Compound) {
	if l, ok := v.(*List); ok && l.Kind == CompoundKind {
		for _, item := range l.Items {
			all = append(all, item.(*Compound))
		}
	}
	return all
}

// InOrder returns a copy with the keys of all compounds in order.
func InOrder(v any) any {
	switch v := v.(type) {
	case *Compound:
		c := NewCompound()
		for _, name := range slices.Sorted(maps.Keys(maps.Collect(v.All()))) {
			value, _ := v.Get(name)
			c.Put(name, InOrder(value))
		}
		return c
	case *List:
		l := NewList(v.Kind)
		for _, item := range v.Items {
			l.Items = append(l.Items, InOrder(item))
		}
		return l
	}
	return v
}
