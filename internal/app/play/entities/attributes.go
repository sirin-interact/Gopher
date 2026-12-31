package entities

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// What a modifier does to an attribute: it adds to the base, multiplies the base, or multiplies the result.
const (
	addValue uint8 = iota
	addBase
	addTotal
)

var operations = [...]string{"add_value", "add_multiplied_base", "add_multiplied_total"}

// Attributes holds what differs from the values every entity of a type has.
type Attributes struct {
	data    *registry.Data
	kind    *registry.EntityType
	changed []attribute // by id
	report  func()
	unread  []*nbt.Compound
	rev     uint32   // grows with every change
	beacons *beacons // of the level it is in, nil for players
	marked  bool     // one of them although nobody sees it from afar
}

type attribute struct {
	id    registry.ID
	base  float64
	value float64
	mods  []modifier
	dirty bool // unknown to clients
}

type modifier struct {
	out.Modifier
	id     registry.ID // of the attribute
	slots  uint16      // where a piece of equipment has to be, one bit per slot
	worn   uint8       // slot it comes from plus one, 0 for none
	passes bool        // never saved
}

func byAttribute(a attribute, id registry.ID) int { return cmp.Compare(a.id, id) }

func (a *Attributes) find(id registry.ID) *attribute {
	if i, ok := slices.BinarySearchFunc(a.changed, id, byAttribute); ok {
		return &a.changed[i]
	}
	return nil
}

func (a *Attributes) plain(id registry.ID) float64 {
	if v, ok := a.kind.Attributes[id]; ok {
		return v
	}
	return a.data.Attributes[id].Default
}

// own returns the attribute for a change.
func (a *Attributes) own(id registry.ID) *attribute {
	a.rev++
	i, ok := slices.BinarySearchFunc(a.changed, id, byAttribute)
	if !ok {
		v := a.plain(id)
		a.changed = slices.Insert(a.changed, i, attribute{id: id, base: v, value: v})
	}
	return &a.changed[i]
}

// Value returns what an attribute is worth with all its modifiers.
func (a *Attributes) Value(id registry.ID) float64 {
	if x := a.find(id); x != nil {
		return x.value
	}
	return a.plain(id)
}

// Has reports whether the kind of entity has an attribute, or this one got it on its own.
func (a *Attributes) Has(id registry.ID) bool {
	_, usual := a.kind.Attributes[id]
	return usual || a.find(id) != nil
}

// WatchAttributes reports the initial state and subsequent changes to the
// bases and modifiers. Pass nil when the player leaves.
func (a *Attributes) WatchAttributes(report func()) {
	a.report = report
	a.reportChange()
}

func (a *Attributes) reportChange() {
	if a.report != nil {
		a.report()
	}
}

// Register gives an entity an attribute that its kind does not have.
func (a *Attributes) Register(id registry.ID) {
	if !a.Has(id) {
		a.own(id)
		a.reportChange()
	}
}

func (a *Attributes) Base(id registry.ID) float64 {
	if x := a.find(id); x != nil {
		return x.base
	}
	return a.plain(id)
}

func (a *Attributes) SetBase(id registry.ID, v float64) {
	if a.Base(id) != v {
		x := a.own(id)
		x.base = v
		a.update(x)
	}
}

// Modify adds a modifier, or replaces the one with the same key. A passing one is never saved.
func (a *Attributes) Modify(id registry.ID, m out.Modifier, passes bool) {
	a.modify(modifier{Modifier: m, id: id, passes: passes})
}

func (a *Attributes) modify(m modifier) {
	if m.worn != 0 && !a.Has(m.id) {
		return
	}
	x := a.own(m.id)
	if i := slices.IndexFunc(x.mods, func(o modifier) bool { return o.Key == m.Key }); i < 0 {
		x.mods = append(x.mods, m)
	} else if x.mods[i] != m {
		x.mods[i] = m
	} else {
		return
	}
	a.update(x)
}

// passOn takes over the modifiers that are never saved, except for those of equipment.
func (a *Attributes) passOn(from *Attributes) {
	for i := range from.changed {
		for _, m := range from.changed[i].mods {
			if m.passes && m.worn == 0 {
				a.modify(m)
			}
		}
	}
	if a.beacons = from.beacons; a.beacons != nil {
		reach := a.beacons.reach
		a.marked = from.marked && (a.Value(reach) > 0 || from.Value(reach) <= 0)
		a.beacons.stale = true
	}
}

// VisitModifiers visits the changes to an attribute in order, including
// whether they are temporary. It returns false if the visitor stopped early.
func (a *Attributes) VisitModifiers(id registry.ID, visit func(out.Modifier, bool) bool) bool {
	if x := a.find(id); x != nil {
		for _, m := range x.mods {
			if !visit(m.Modifier, m.passes) {
				return false
			}
		}
	}
	return true
}

// Passing reports whether a modifier is never saved.
func (a *Attributes) Passing(id registry.ID, k key.Key) bool {
	x := a.find(id)
	return x != nil && slices.ContainsFunc(x.mods, func(m modifier) bool { return m.Key == k && m.passes })
}

func (a *Attributes) modified(id registry.ID, k key.Key) bool {
	x := a.find(id)
	return x != nil && slices.ContainsFunc(x.mods, func(m modifier) bool { return m.Key == k })
}

// modifier returns how much one modifier does, 0 when there is none of the key.
func (a *Attributes) modifier(id registry.ID, k key.Key) float64 {
	if x := a.find(id); x != nil {
		for _, m := range x.mods {
			if m.Key == k {
				return m.Amount
			}
		}
	}
	return 0
}

func (a *Attributes) Unmodify(id registry.ID, k key.Key) {
	if x := a.find(id); x != nil {
		a.rev++
		a.drop(x, func(m modifier) bool { return m.Key == k })
	}
}

// unmodifyAll leaves nothing but the bases.
func (a *Attributes) unmodifyAll() {
	a.rev++
	for i := range a.changed {
		a.drop(&a.changed[i], func(modifier) bool { return true })
	}
}

// strip takes back what the piece of equipment in a slot did.
func (a *Attributes) strip(slot uint8) {
	a.rev++
	for i := range a.changed {
		a.drop(&a.changed[i], func(m modifier) bool { return m.worn == slot+1 })
	}
}

func (a *Attributes) drop(x *attribute, which func(modifier) bool) {
	n := len(x.mods)
	if x.mods = slices.DeleteFunc(x.mods, which); len(x.mods) != n {
		a.update(x)
	}
}

func (a *Attributes) update(x *attribute) {
	was := x.value
	base := x.base
	for _, m := range x.mods {
		if m.Op == addValue {
			base += m.Amount
		}
	}
	v := base
	for _, m := range x.mods {
		if m.Op == addBase {
			v += base * m.Amount
		}
	}
	for _, m := range x.mods {
		if m.Op == addTotal {
			v *= 1 + m.Amount
		}
	}
	limit := &a.data.Attributes[x.id]
	if !(v >= limit.Min) {
		v = limit.Min
	}
	x.value, x.dirty = min(v, limit.Max), true
	if a.beacons != nil && x.id == a.beacons.reach {
		a.marked = a.marked && x.value > 0
		a.beacons.stale = a.beacons.stale || was <= 0 && x.value > 0
	}
	a.reportChange()
}

// news returns the attributes that changed for clients since the last call, or with all set everything that differs from the type.
func (a *Attributes) news(all bool) []out.Attribute {
	var list []out.Attribute
	for i := range a.changed {
		x := &a.changed[i]
		if !x.dirty && !all {
			continue
		}
		if !all {
			x.dirty = false
		}
		if !a.data.Attributes[x.id].Synced {
			continue
		}
		o := out.Attribute{ID: x.id, Base: x.base}
		for _, m := range x.mods {
			o.Modifiers = append(o.Modifiers, m.Modifier)
		}
		list = append(list, o)
	}
	return list
}

func (a *Attributes) renew() {
	for i := range a.changed {
		a.changed[i].dirty = true
	}
}

func (a *Attributes) stale() bool {
	return slices.ContainsFunc(a.changed, func(x attribute) bool { return x.dirty })
}

func (a *Attributes) save() *nbt.List {
	l := nbt.NewList(nbt.CompoundKind)
	names := a.data.Reg[attributes]
	for i := range a.changed {
		x := &a.changed[i]
		c := nbt.NewCompound().Put("id", string(names.Key(x.id))).Put("base", x.base)
		mods := nbt.NewList(nbt.CompoundKind)
		for _, m := range x.mods {
			if !m.passes && m.worn == 0 {
				mods.Append(nbt.NewCompound().Put("id", string(m.Key)).Put("amount", m.Amount).Put("operation", operations[m.Op]))
			}
		}
		if mods.Len() > 0 {
			c.Put("modifiers", mods)
		}
		if mods.Len() > 0 || x.base != a.plain(x.id) {
			l.Append(c)
		}
	}
	for _, c := range a.unread {
		l.Append(c)
	}
	return l
}

func (a *Attributes) load(l *nbt.List) {
	for c := range compounds(l) {
		name, _ := c.String("id")
		id := a.data.ID(attributes, canonical(name))
		if id == registry.None {
			a.unread = append(a.unread, c)
			continue
		}
		if base, ok := c.Float64("base"); ok && drawable(base) {
			a.SetBase(id, base)
		}
		mods, _ := c.List("modifiers")
		for m := range compounds(mods) {
			if o, ok := readModifier(m); ok {
				a.Modify(id, o, false)
			}
		}
	}
}

func readModifier(c *nbt.Compound) (m out.Modifier, ok bool) {
	name, _ := c.String("id")
	amount, _ := c.Float64("amount")
	operation, _ := c.String("operation")
	op := slices.Index(operations[:], operation)
	return out.Modifier{Key: canonical(name), Amount: amount, Op: uint8(op)}, name != "" && op >= 0 && drawable(amount)
}
