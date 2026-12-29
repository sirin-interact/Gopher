package codec

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const maxPredicates = 64

// textMemory is how much more than the value itself its text can take.
const textMemory = 16

var (
	propertyRange = Record(Opt("min", String), Opt("max", String))
	blockSet      = Set(blocks)
	itemSet       = Set(items)
)

func writeBlockPredicate(e *Encoder, v any) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		e.want("a block predicate", v)
		return
	}
	set, ok := c.Get("blocks")
	if e.Bool(ok); ok {
		blockSet.Write(e, set)
	}
	state, ok := c.Compound("state")
	if e.Bool(ok); ok {
		e.VarInt(int32(state.Len()))
		for name, value := range state.All() {
			e.String(name)
			exact, ok := value.(string)
			if e.Bool(ok); ok {
				e.String(exact)
			} else {
				propertyRange.Write(e, value)
			}
		}
	}
	data, ok := c.Get("nbt")
	if e.Bool(ok); ok {
		Compound.Write(e, data)
	}
	writeMatchers(e, c)
}

func readBlockPredicate(d *Decoder) any {
	d.spend(4 * compoundMemory)
	c := nbt.NewCompound()
	if d.Bool() {
		put(c, "blocks", blockSet.Read(d))
	}
	if d.Bool() {
		state := nbt.NewCompound()
		n := d.Count(maxElements, 3)
		d.spend(2 * n * elementMemory)
		for i := 0; i < n && d.Err() == nil; i++ {
			name := d.String(32767)
			if d.Bool() {
				state.Put(name, d.String(32767))
			} else {
				put(state, name, propertyRange.Read(d))
			}
		}
		c.Put("state", state)
	}
	if d.Bool() {
		before := d.memory
		data := readCompound(d)
		if d.spend(textMemory * (d.memory - before)); d.Err() == nil {
			c.Put("nbt", nbt.Format(sorted(data)))
		}
	}
	readMatchers(d, c)
	return c
}

// writeMatchers sends the conditions on item components that several predicates share.
func writeMatchers(e *Encoder, c *nbt.Compound) {
	exact, _ := c.Compound("components")
	e.VarInt(int32(exact.Len()))
	for name, v := range exact.All() {
		e.persistent(name, v)
	}
	partial, _ := c.Compound("predicates")
	if e.strict && partial.Len() > 0 {
		e.Fail(errUnchecked)
	}
	e.VarInt(int32(partial.Len()))
	for name, v := range partial.All() {
		id, ok := e.codec.lookup(predicateTypes, name)
		if e.Bool(ok); ok {
			e.VarInt(int32(id))
		} else {
			e.Named(componentTypes, name)
		}
		e.NBT(v)
	}
}

func readMatchers(d *Decoder, c *nbt.Compound) {
	exact := nbt.NewCompound()
	n := d.Count(maxElements, 1)
	for i := 0; i < n && d.Err() == nil; i++ {
		d.component(exact)
	}
	if exact.Len() > 0 {
		c.Put("components", exact)
	}
	partial := nbt.NewCompound()
	n = d.Count(maxPredicates, 3)
	if d.untrusted && n > 0 {
		d.Fail(errUnchecked)
	}
	for i := 0; i < n && d.Err() == nil; i++ {
		var name string
		if d.Bool() {
			name = d.Name(predicateTypes)
		} else {
			name = d.Name(componentTypes)
		}
		put(partial, name, d.NBT())
	}
	if partial.Len() > 0 {
		c.Put("predicates", partial)
	}
}

// writeItemPredicate is only used to check values, the predicate itself travels as NBT.
func writeItemPredicate(e *Encoder, v any) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		e.want("an item predicate", v)
		return
	}
	if set, ok := c.Get("items"); ok {
		itemSet.Write(e, set)
	}
	if e.strict && (c.Has("count") || c.Has("components") || c.Has("predicates")) {
		e.Fail(errUnchecked)
	}
}

// sorted orders the keys of compounds the way the game prints them.
func sorted(v any) any {
	switch v := v.(type) {
	case *nbt.List:
		l := &nbt.List{Kind: v.Kind}
		for _, x := range v.Items {
			l.Items = append(l.Items, sorted(x))
		}
		return l
	case *nbt.Compound:
		names := make([]string, 0, v.Len())
		for name := range v.All() {
			names = append(names, name)
		}
		slices.Sort(names)
		c := nbt.NewCompound()
		for _, name := range names {
			x, _ := v.Get(name)
			c.Put(name, sorted(x))
		}
		return c
	}
	return v
}
