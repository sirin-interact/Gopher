package codec

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	items          = "minecraft:item"
	componentTypes = "minecraft:data_component_type"
	predicateTypes = "minecraft:data_component_predicate_type"

	air = "minecraft:air"
)

// maxComponent limits the network form of one component from a client.
const maxComponent = 1 << 20

const largestStack = 99

var (
	errNoShape = errors.New("this version has no layout for it")
	errEmpty   = errors.New("an empty stack inside another value")
)

// Item writes a stack that may be empty.
func (e *Encoder) Item(s item.Stack) {
	if s.Count <= 0 {
		e.VarInt(0)
		return
	}
	e.VarInt(s.Count)
	e.entry(e.codec.items, items, s.Item)
	e.patch(s.Patch)
}

// mostShown is how many bytes an item takes that others see. Players could otherwise overload everybody around them.
const mostShown = 8 << 10

// Shown is Item for something that its viewers do not own.
func (e *Encoder) Shown(s item.Stack) {
	start := len(e.B)
	if e.Item(s); s.Patch == nil || len(e.B)-start <= mostShown {
		return
	}
	light := &item.Patch{Set: slices.Clone(s.Patch.Set), Removed: s.Patch.Removed}
	for i := range light.Set {
		if v := &light.Set[i]; slices.Contains(e.codec.bags, v.Type) {
			v.Data = item.Bare(v.Data)
		}
	}
	s.Patch, e.B = light, e.B[:start]
	e.Item(s)
}

// Template writes the form without an empty state that is used inside other values.
func (e *Encoder) Template(s item.Stack) {
	e.entry(e.codec.items, items, s.Item)
	if e.err == nil {
		e.stack(e.codec.items.Keys[s.Item], s.Count)
		e.patch(s.Patch)
	}
}

// CountedTemplate is the form of Template before 26.1, with the count in front.
func (e *Encoder) CountedTemplate(s item.Stack) {
	if e.Item(s); s.Count < 1 || e.err == nil && e.codec.items.Keys[s.Item] == air {
		e.Fail(errEmpty)
	}
}

// stack writes the count. An empty stack would disconnect the client.
func (e *Encoder) stack(name key.Key, count int32) {
	if name == air || count < 1 {
		e.Fail(errEmpty)
	}
	if e.limits && count > largestStack {
		e.want("a smaller stack", count)
	}
	e.VarInt(count)
}

// patch leaves out components that cannot be written: one broken component must not hide a whole inventory.
func (e *Encoder) patch(p *item.Patch) {
	if e.err != nil {
		return
	}
	if p == nil {
		e.B = append(e.B, 0, 0)
		return
	}
	at := len(e.B)
	e.VarInt(int32(len(p.Set)))
	e.VarInt(int32(len(p.Removed)))
	body, written := len(e.B), 0
	for i := range p.Set {
		start := len(e.B)
		if e.component(&p.Set[i]); e.err == nil {
			written++
			continue
		}
		e.codec.warn(e.err)
		e.B, e.err = e.B[:start], nil
	}
	for _, id := range p.Removed {
		e.entry(e.codec.types, componentTypes, id)
	}
	if written != len(p.Set) {
		rest := append([]byte(nil), e.B[body:]...)
		e.B = e.B[:at]
		e.VarInt(int32(written))
		e.VarInt(int32(len(p.Removed)))
		e.Raw(rest)
	}
}

func (e *Encoder) component(v *item.Value) {
	e.entry(e.codec.types, componentTypes, v.Type)
	if e.err != nil {
		return
	}
	if raw, ok := v.Data.(item.Opaque); ok {
		e.Raw(raw)
		return
	}
	if e.value(v.Type, v.Data); e.err != nil {
		e.err = fmt.Errorf("component %s: %w", e.codec.types.Keys[v.Type], e.err)
	}
}

func (e *Encoder) value(id registry.ID, v any) {
	s := e.codec.components[id]
	if s.Write == nil {
		e.Fail(errNoShape)
		return
	}
	s.Write(e, v)
}

// Untrusted reads a stack from the creative inventory. It fails where the game ends the connection, and leaves out components that the
// game takes although other clients might fail to parse them.
func (d *Decoder) Untrusted() item.Stack {
	n := d.VarInt()
	if n <= 0 {
		return item.Stack{}
	}
	if n > largestStack {
		d.Failf("item count %d", n)
	}
	d.limits = true
	defer func() { d.limits = false }()
	s := item.Stack{Item: d.ID(items), Count: n}
	if added, removed := d.patchSize(); added+removed > 0 {
		s.Patch = d.madeUp(added, removed)
	}
	if d.Err() != nil || d.codec.items.Keys[s.Item] == air {
		return item.Stack{}
	}
	return s
}

func (d *Decoder) madeUp(added, removed int) *item.Patch {
	p := &item.Patch{}
	for i := 0; i < added && d.Err() == nil; i++ {
		id := d.ID(componentTypes)
		raw := d.Bytes(math.MaxInt32)
		if d.Err() != nil {
			break
		}
		v, err := any(nil), ErrMemory
		if len(raw) <= maxComponent {
			v, err = d.detached(id, raw)
		}
		if err == nil {
			p.Set = append(p.Set, item.Value{Type: id, Data: v})
		} else if !leftOut(err) {
			d.Fail(fmt.Errorf("component %s: %w", d.codec.types.Key(id), err))
		}
	}
	for i := 0; i < removed && d.Err() == nil; i++ {
		p.Removed = append(p.Removed, d.ID(componentTypes))
	}
	if normalise(p); len(p.Set)+len(p.Removed) == 0 {
		return nil
	}
	return p
}

// patchSize takes a negative number for none when the other one makes up for it, like the game.
func (d *Decoder) patchSize() (added, removed int) {
	n, m := d.VarInt(), d.VarInt()
	a, b := max(int(n), 0), max(int(m), 0)
	switch known := len(d.codec.components); {
	case n+m < 0:
		d.Failf("%d and %d components", n, m)
	case a+b > d.Remaining():
		d.Fail(wire.ErrTruncated)
	case a > known || b > known:
		d.Fail(ErrMemory)
	default:
		return a, b
	}
	return 0, 0
}

// Component returns the saved form of a component from its network form. One without a layout stays as it is.
func (c *Codec) Component(id registry.ID, wire []byte) (any, error) {
	if id < 0 || int(id) >= len(c.components) {
		return nil, fmt.Errorf("codec: no component %d", id)
	}
	d := c.decoders.Get().(*Decoder)
	d.depth, d.memory = 0, 0
	defer func() {
		d.Reset(nil)
		c.decoders.Put(d)
	}()
	v, err := d.detached(id, wire)
	if err != nil {
		return nil, fmt.Errorf("codec: component %s: %w", c.data.Reg[componentTypes].Key(id), err)
	}
	return v, nil
}

// CheckComponent tells why clients cannot get the saved form of a component. One without a layout passes.
func (c *Codec) CheckComponent(id registry.ID, saved any) error {
	e := c.encoder(nil)
	e.checking, e.limits = true, true
	e.component(&item.Value{Type: id, Data: saved})
	err := e.err
	e.B, e.err, e.checking, e.limits = nil, nil, false, false
	c.encoders.Put(e)
	if errors.Is(err, errNoShape) {
		return nil
	}
	return err
}

// detached decodes one component on its own. A type without a layout stays as it came.
func (d *Decoder) detached(id registry.ID, raw []byte) (any, error) {
	s := d.codec.components[id]
	if s.Read == nil {
		return append(item.Opaque{}, raw...), nil
	}
	outer := d.Reader
	d.Reset(raw)
	d.untrusted = true
	v := s.Read(d)
	err := d.Err()
	if !d.limits {
		err = d.Close() // the game does not mind what follows in an item of a client
	}
	d.Reader, d.untrusted, d.depth = outer, false, 0
	return v, err
}

var (
	itemID          = ID(items)
	Template        = template(false)
	CountedTemplate = template(true)
)

// template is an item inside another value. With the count in front, even a count of one is kept on disk.
func template(counted bool) Shape {
	return Shape{
		func(e *Encoder, v any) { writeTemplate(e, v, counted) },
		func(d *Decoder) any { return readTemplate(d, counted) },
	}
}

func writeTemplate(e *Encoder, v any, counted bool) {
	if name, ok := v.(string); ok {
		v = nbt.NewCompound().Put("id", name)
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		e.want("an item", v)
		return
	}
	name, _ := c.String("id")
	count, ok := c.Int32("count")
	if !ok {
		count = 1
	}
	if counted {
		e.stack(key.Named(name), count)
		e.Named(items, name)
	} else {
		e.Named(items, name)
		e.stack(key.Named(name), count)
	}
	components, _ := c.Compound("components")
	e.persistentPatch(components)
}

func (e *Encoder) persistentPatch(c *nbt.Compound) {
	var added, removed int32
	for name := range c.All() {
		if strings.HasPrefix(name, "!") {
			removed++
		} else {
			added++
		}
	}
	e.VarInt(added)
	e.VarInt(removed)
	for name, v := range c.All() {
		if !strings.HasPrefix(name, "!") {
			e.persistent(name, v)
		}
	}
	for name := range c.All() {
		if name, ok := strings.CutPrefix(name, "!"); ok {
			e.Named(componentTypes, name)
		}
	}
}

func (e *Encoder) persistent(name string, v any) {
	id, ok := e.codec.lookup(componentTypes, name)
	if !ok {
		e.Fail(fmt.Errorf("unknown component %.80q", name))
		return
	}
	e.VarInt(int32(id))
	e.value(id, v)
}

func readTemplate(d *Decoder, counted bool) any {
	if !d.enter() {
		return nil
	}
	defer d.leave()
	var n int32
	if counted {
		n = d.VarInt()
	}
	name := d.Name(items)
	if name == air {
		d.Fail(errEmpty)
	}
	if !counted {
		n = d.VarInt()
	}
	if n < 1 || d.limits && n > largestStack {
		d.Failf("item count %d", n)
	}
	d.spend(2 * compoundMemory)
	c := nbt.NewCompound().Put("id", name)
	if counted || n != 1 {
		c.Put("count", n)
	}
	if patch := d.persistentPatch(); patch.Len() > 0 {
		c.Put("components", patch)
	}
	return c
}

func (d *Decoder) persistentPatch() *nbt.Compound {
	c := nbt.NewCompound()
	added, removed := d.patchSize()
	for i := 0; i < added && d.Err() == nil; i++ {
		d.component(c)
	}
	for i := 0; i < removed && d.Err() == nil; i++ {
		name := d.Name(componentTypes)
		c.Delete(name)
		c.Put("!"+name, nbt.NewCompound())
	}
	return c
}

// component reports whether there was a value for it already.
func (d *Decoder) component(into *nbt.Compound) (again bool) {
	id := d.ID(componentTypes)
	if d.Err() != nil {
		return false
	}
	s, name := d.codec.components[id], string(d.codec.data.Reg[componentTypes].Keys[id])
	if s.Read == nil {
		d.Failf("component %s inside another item has no layout", name)
		return false
	}
	again = into.Has(name)
	// Components without a persistent form are lost here, as when the game saves them.
	if v := s.Read(d); v != nil {
		if _, transient := v.(item.Opaque); !transient {
			put(into, name, v)
		}
	}
	return again
}

// normalise sorts the patch. Of several values for a component the last one counts, and none of them when it is removed as well.
func normalise(p *item.Patch) {
	slices.Sort(p.Removed)
	p.Removed = slices.Compact(p.Removed)
	slices.SortStableFunc(p.Set, func(a, b item.Value) int { return cmp.Compare(a.Type, b.Type) })
	kept := p.Set[:0]
	for i, v := range p.Set {
		if (i+1 == len(p.Set) || p.Set[i+1].Type != v.Type) && !slices.Contains(p.Removed, v.Type) {
			kept = append(kept, v)
		}
	}
	p.Set = kept
}

// Transient is a component that is never saved. It is checked and then kept as its network bytes.
func Transient(s Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			if raw, ok := v.(item.Opaque); ok {
				e.Raw(raw)
				return
			}
			s.Write(e, v)
		},
		func(d *Decoder) any {
			v := s.Read(d)
			d.fits(s, v)
			return append(item.Opaque{}, d.scratch.B...)
		},
	}
}
