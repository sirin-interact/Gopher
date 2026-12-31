package loot

import (
	"iter"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Pocket is something with numbered slots. Both functions report false when there is no such slot, Set also when it refuses s.
type Pocket interface {
	Get(n int) (item.Stack, bool)
	Set(n int, s item.Stack) bool
}

// Slot is one slot of a pocket.
type Slot struct {
	in Pocket
	n  int
}

func (s Slot) Get() item.Stack {
	have, _ := s.in.Get(s.n)
	return have
}

func (s Slot) Set(to item.Stack) bool { return s.in.Set(s.n, to) }

// Slots lists slots one after the other, empty ones too. What happens to one is seen by all that come after it.
type Slots func(*Context) iter.Seq[Slot]

func noSlots(*Context) iter.Seq[Slot] { return func(func(Slot) bool) {} }

// SlotsOf are the slots with some numbers of what a command names.
func SlotsOf(numbers []int) Slots {
	return func(x *Context) iter.Seq[Slot] { return x.those(x.Container, numbers) }
}

func (x *Context) those(in Pocket, numbers []int) iter.Seq[Slot] {
	return func(yield func(Slot) bool) {
		if in == nil {
			return
		}
		for _, n := range numbers {
			if x.effort++; x.spent() {
				return
			}
			if _, ok := in.Get(n); ok && !yield(Slot{in, n}) {
				return
			}
		}
	}
}

// Stop ends the search for slots. What is not back in the item it came from is forgotten.
func (x *Context) Stop() { x.stopped = true }

// spent reports whether slots have taken all the effort they may.
func (x *Context) spent() bool {
	if x.Most > 0 {
		return x.stopped || x.effort > x.Most
	}
	return x.stopped || x.effort > maxEffort
}

// slotSource reads where items are taken from.
func (p *parser) slotSource(n datafile.Node) Slots {
	if n.IsList() || p.modern && isTag(n) {
		return p.slotGroup(n)
	}
	if n.IsText() {
		if p.form == oldForm {
			n.Failf("want an object")
		}
		return p.slotFile(n)
	}
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:empty":
		return noSlots
	case "minecraft:group":
		terms := p.oldList(n.Field("terms"))
		if !terms.Present() {
			terms.Failf("want sources of items")
		}
		return p.slotGroup(terms)
	case "minecraft:filtered":
		from, test := p.slotSource(n.Field("slot_source")), p.itemTest(n.Field("item_filter"))
		return func(x *Context) iter.Seq[Slot] {
			return func(yield func(Slot) bool) {
				for s := range from(x) {
					if x.read(n.Size()); test(s.Get()) && !yield(s) {
						return
					}
				}
			}
		}
	case "minecraft:limit_slots":
		from, limit := p.slotSource(n.Field("slot_source")), n.Field("limit")
		most := int(limit.Int())
		if most < 1 {
			limit.Failf("want at least 1")
		}
		return func(x *Context) iter.Seq[Slot] {
			return func(yield func(Slot) bool) {
				n := 0
				for s := range from(x) {
					if n++; !yield(s) || n >= most {
						return
					}
				}
			}
		}
	case "minecraft:contents":
		return p.slotsInside(p.slotSource(n.Field("slot_source")), p.contentIn(n))
	case "minecraft:slot_range":
		return p.slotRange(n)
	default:
		p.unknown(n, "source of items", kind)
		return noSlots
	}
}

func (p *parser) slotFile(n datafile.Node) Slots {
	from := Slots(noSlots)
	p.include("slot_source", n, func(p *parser, doc datafile.Node) {
		slots := p.slotSource(doc)
		from = func(x *Context) iter.Seq[Slot] { x.read(doc.Size()); return slots(x) }
	})
	return from
}

func (p *parser) slotGroup(n datafile.Node) Slots {
	var parts []Slots
	for _, one := range p.several(n, "slot_source") {
		parts = append(parts, p.slotSource(one))
	}
	return func(x *Context) iter.Seq[Slot] {
		return func(yield func(Slot) bool) {
			for _, part := range parts {
				for s := range part(x) {
					if !yield(s) {
						return
					}
				}
			}
		}
	}
}

func (p *parser) slotRange(n datafile.Node) Slots {
	slots, source := p.slotNumbers(n, n.Field("slots").Text()), n.Field("source")
	switch {
	case !source.Present(), source.Text() == "container":
		p.need(n, "container")
		return SlotsOf(slots)
	case source.Text() == "block_entity":
		p.need(n, "block_entity")
		return func(x *Context) iter.Seq[Slot] {
			if x.BlockEntity == nil {
				return noSlots(x)
			}
			v, _ := x.BlockEntity(p.items.Types.Container)
			return x.those(shown(p.content(v)), slots)
		}
	}
	who := p.entity(source)
	return func(x *Context) iter.Seq[Slot] {
		e := beingOf(who(x))
		switch {
		case e == nil:
			return noSlots(x)
		case x.Pocket != nil:
			return x.those(x.Pocket(e), slots)
		}
		return x.those(worn{p.server(), e}, slots)
	}
}

// shown are stacks that nobody can take away.
type shown []item.Stack

func (l shown) Get(n int) (item.Stack, bool) {
	if n < 0 || n >= len(l) {
		return item.Stack{}, false
	}
	return l[n], true
}

func (shown) Set(int, item.Stack) bool { return false }

// worn are the slots of an entity for whoever only looks.
type worn struct {
	Server
	e *entity.Entity
}

func (w worn) Get(n int) (item.Stack, bool) { return w.Slot(w.e, n) }
func (worn) Set(int, item.Stack) bool       { return false }

// These are the most items or stacks that a component holds.
const (
	mostInContainer = 256
	mostLoaded      = 1024
	mostInBundle    = 64
)

// slotsInside are the slots of the items inside of others. A pass over one item ends before its content is put back.
func (p *parser) slotsInside(from Slots, t registry.ID) Slots {
	return func(x *Context) iter.Seq[Slot] {
		return func(yield func(Slot) bool) {
			for s := range from(x) {
				outer := s.Get()
				if outer.Empty() {
					continue
				}
				v, _ := p.items.Get(outer, t)
				in := &opened{parser: p, x: x, kind: t, size: command.Size(v)}
				if x.read(in.size); x.spent() {
					return
				}
				in.stacks = p.content(v)
				in.first = len(in.stacks)
				more := in.each(yield)
				if in.changed && !in.close(s, outer) || !more {
					return
				}
			}
		}
	}
}

// opened is the content of an item while somebody goes through it.
type opened struct {
	*parser
	x       *Context
	kind    registry.ID // of the component
	size    int         // in bytes, before anybody changed it
	stacks  []item.Stack
	first   int // of the slots that were not there before
	changed bool
	full    bool // it has refused something new
}

// close puts the content back into the item it is from, unless that is too much.
func (o *opened) close(s Slot, outer item.Stack) bool {
	full := o.withContent(outer, o.kind, o.stacks)
	v, _ := o.items.Get(full, o.kind)
	size := command.Size(v)
	if o.x.read(size); o.x.spent() {
		return false
	}
	if o.x.Room != nil && !o.x.Room(size) {
		o.x.Stop()
		return false
	}
	s.Set(full)
	return true
}

// each goes through all slots, and through new ones as long as there is room when they are filled.
func (o *opened) each(yield func(Slot) bool) bool {
	last := o.first
	if o.x.Filling {
		switch o.kind {
		case o.items.Types.Container:
			last = max(last, mostInContainer)
		case o.items.Types.ChargedProjectiles:
			last = max(last, mostLoaded)
		case o.items.Types.BundleContents:
			last += mostInBundle
		}
	}
	for n := range last {
		if o.x.effort++; o.x.spent() || o.full {
			break
		}
		if !yield(Slot{o, n}) {
			return false
		}
	}
	return true
}

func (o *opened) Get(n int) (item.Stack, bool) {
	if n >= len(o.stacks) {
		return item.Stack{}, true
	}
	return o.stacks[n], true
}

func (o *opened) Set(n int, s item.Stack) bool {
	if o.kind == o.items.Types.BundleContents {
		return o.pack(n, s)
	}
	for n >= len(o.stacks) {
		o.stacks = append(o.stacks, item.Stack{})
	}
	o.stacks[n], o.changed = s, true
	return true
}

// pack puts a stack into a bundle that has room for all of it. A new one goes together with others of its kind.
func (o *opened) pack(n int, s item.Stack) bool {
	o.x.read(o.size) // all of it is looked at
	fresh := n >= o.first
	rest := slices.Clone(o.stacks)
	if !fresh {
		rest[n] = item.Stack{}
	}
	if !s.Empty() && o.items.BundleRoom(rest, s) < s.Count {
		o.full = fresh
		return false
	}
	switch {
	case !fresh:
		rest[n] = s
	case s.Empty():
		return false
	default:
		rest = slices.DeleteFunc(rest, func(have item.Stack) bool {
			same := item.Same(have, s) && o.items.StackSize(s) > 1
			if same {
				s.Count += have.Count
			}
			return same
		})
		rest = append(rest, s)
	}
	o.stacks, o.changed = rest, true
	return true
}
