package command

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Components knows the components of items.
type Components interface {
	// Check turns NBT from a command into the persistent form of a component. The error says what is wrong with it.
	Check(id registry.ID, value any) (any, error)
	// Get returns the persistent form of a component the stack has, of its own or by default.
	Get(s item.Stack, id registry.ID) (any, bool)
}

const (
	itemRegistry      = "minecraft:item"
	componentRegistry = "minecraft:data_component_type"
	matcherRegistry   = "minecraft:data_component_predicate_type"
)

type stacks struct {
	data  *registry.Data
	parts Components
}

// Items accepts an item with components. The value is an item.Stack of one.
func Items(d *registry.Data, c Components) Type { return stacks{d, c} }

func (stacks) Spec() Spec { return Spec{Type: "minecraft:item_stack"} }

func (t stacks) parse(r *Reader, _ Source) (any, *Error) {
	p := stackReader{Reader: r, stacks: t}
	failure := p.read()
	return p.out, failure
}

func (t stacks) suggest(c *Completion) {
	p := stackReader{Reader: &Reader{line: c.Line, pos: c.start}, stacks: t}
	p.read()
	if p.give != nil {
		p.give(c, p.at)
	}
}

type stackReader struct {
	*Reader
	hint
	stacks
	out item.Stack
}

func (p *stackReader) read() *Error {
	start := p.pos
	p.set(start, func(c *Completion, at int) { c.keys(at, "", entries(p.data, itemRegistry), nil) })
	name, failure := readKey(p.Reader)
	if failure != nil {
		return failure
	}
	id := lookup(p.data, itemRegistry, name)
	if id == registry.None {
		return p.failAt(start, "argument.item.id.invalid", name)
	}
	p.out = item.Stack{Item: id, Count: 1}
	p.hint.words(p.pos, "[")
	if !p.next('[') {
		return nil
	}
	return p.readComponents()
}

func (p *stackReader) hintComponents(suffix string) {
	p.set(p.pos, func(c *Completion, at int) {
		if suffix != "" {
			c.add(at, "!", nil)
		}
		for _, name := range entries(p.data, componentRegistry) {
			if fitsKey(c.Line[at:], name) {
				c.add(at, string(name)+suffix, nil)
			}
		}
	})
}

func (p *stackReader) isSet(id registry.ID) bool {
	return p.out.Patch != nil && (slices.Contains(p.out.Patch.Removed, id) ||
		slices.ContainsFunc(p.out.Patch.Set, func(v item.Value) bool { return v.Type == id }))
}

func (p *stackReader) readComponents() *Error {
	patch := &item.Patch{}
	p.spaces()
	p.hintComponents("=")
	for p.more() && p.peek() != ']' {
		p.out.Patch = patch
		if failure := p.readComponent(patch); failure != nil {
			return failure
		}
		p.spaces()
		p.hint.words(p.pos, ",", "]")
		if !p.next(',') {
			break
		}
		p.spaces()
		p.hintComponents("=")
		if !p.more() {
			return p.fail("arguments.item.component.expected")
		}
	}
	plain := item.Stack{Item: p.out.Item, Count: 1}
	patch.Set = slices.DeleteFunc(patch.Set, func(v item.Value) bool {
		usual, ok := p.parts.Get(plain, v.Type)
		return ok && nbt.Equal(usual, v.Data) && !item.KeepsChoice(p.data, v.Type)
	})
	patch.Removed = slices.DeleteFunc(patch.Removed, func(id registry.ID) bool {
		_, ok := p.parts.Get(plain, id)
		return !ok
	})
	slices.SortFunc(patch.Set, func(a, b item.Value) int { return int(a.Type - b.Type) })
	slices.Sort(patch.Removed)
	if len(patch.Set)+len(patch.Removed) == 0 {
		p.out.Patch = nil
	}
	if failure := p.expect(']'); failure != nil {
		return failure
	}
	p.give = nil
	return nil
}

func (p *stackReader) readComponent(patch *item.Patch) *Error {
	remove := p.next('!')
	if remove {
		p.hintComponents("")
	}
	start := p.pos
	name, failure := readKey(p.Reader)
	if failure != nil {
		return failure
	}
	id := lookup(p.data, componentRegistry, name)
	switch {
	case id == registry.None:
		return p.failAt(start, "arguments.item.component.unknown", name)
	case p.isSet(id):
		return Fail("arguments.item.component.repeated", name)
	case remove:
		patch.Removed = append(patch.Removed, id)
		return nil
	}
	p.spaces()
	p.hint.words(p.pos, "=")
	if failure := p.expect('='); failure != nil {
		return failure
	}
	p.spaces()
	p.give = nil
	start = p.pos
	raw, failure := readTag(p.Reader)
	if failure != nil {
		return failure
	}
	value, err := p.parts.Check(id, raw)
	if err != nil {
		return p.failAt(start, "arguments.item.component.malformed", name, err.Error())
	}
	patch.Set = append(patch.Set, item.Value{Type: id, Data: value})
	return nil
}

// ItemTest matches stacks by item or tag and by components.
type ItemTest struct {
	data  *registry.Data
	parts Components
	items []registry.ID // nil matches every item
	all   [][]property  // one of each group has to hold
	costs []func(item.Stack) int
}

type property struct {
	not   bool
	holds func(item.Stack) bool
}

func (t *ItemTest) Matches(s item.Stack) bool {
	if s.Count <= 0 || t.items != nil && !slices.Contains(t.items, s.Item) {
		return false
	}
	for _, group := range t.all {
		if !slices.ContainsFunc(group, func(p property) bool { return p.holds(s) != p.not }) {
			return false
		}
	}
	return true
}

// Effort is how many values of NBT and names of enchantments Matches compares at most.
func (t *ItemTest) Effort(s item.Stack) (n int) {
	for _, cost := range t.costs {
		n += cost(s)
	}
	return n
}

type itemTests struct{ stacks }

// ItemTests accepts an item, a tag or *, with conditions on components. The value is an *ItemTest.
func ItemTests(d *registry.Data, c Components) Type { return itemTests{stacks{d, c}} }

func (itemTests) Spec() Spec { return Spec{Type: "minecraft:item_predicate"} }

func (t itemTests) parse(r *Reader, _ Source) (any, *Error) {
	p := testReader{Reader: r, stacks: t.stacks}
	failure := p.read()
	return &p.out, failure
}

func (t itemTests) suggest(c *Completion) {
	p := testReader{Reader: &Reader{line: c.Line, pos: c.start}, stacks: t.stacks}
	p.read()
	if p.give != nil {
		p.give(c, p.at)
	}
}

type testReader struct {
	*Reader
	hint
	stacks
	out ItemTest
}

func (p *testReader) read() *Error {
	p.out = ItemTest{data: p.data, parts: p.parts}
	p.set(p.pos, func(c *Completion, at int) {
		c.words(at, "#", "*")
		c.keys(at, "", entries(p.data, itemRegistry), nil)
	})
	if !p.next('*') {
		if failure := p.readItems(); failure != nil {
			return failure
		}
	}
	p.hint.words(p.pos, "[")
	if !p.next('[') {
		return nil
	}
	p.spaces()
	p.hintNames("!", "]")
	if p.next(']') {
		p.give = nil
		return nil
	}
	for {
		group, failure := p.readGroup()
		if failure != nil {
			return failure
		}
		p.out.all = append(p.out.all, group)
		if p.next(']') {
			p.give = nil
			return nil
		}
		if !p.next(',') {
			return p.fail("argument.literal.incorrect", "|")
		}
		p.spaces()
		p.hintNames("!")
	}
}

func (p *testReader) readItems() *Error {
	tagged := p.next('#')
	if tagged {
		p.set(p.pos, func(c *Completion, at int) { c.keys(at, "", tagNames(p.data, itemRegistry), nil) })
	}
	name, failure := p.readName()
	if failure != nil {
		return failure
	}
	if tagged {
		ids, ok := p.data.TagsOf(itemRegistry)[name]
		if !ok {
			return p.fail("arguments.item.tag.unknown", name)
		}
		p.out.items = append([]registry.ID{}, ids...)
		return nil
	}
	id := lookup(p.data, itemRegistry, name)
	if id == registry.None {
		return p.fail("argument.item.id.invalid", name)
	}
	p.out.items = []registry.ID{id}
	return nil
}

func (p *testReader) readName() (key.Key, *Error) {
	if !p.more() || !inKey(p.peek()) {
		return "", p.fail("argument.id.invalid")
	}
	return readKey(p.Reader)
}

func (p *testReader) hintNames(others ...string) {
	p.set(p.pos, func(c *Completion, at int) {
		c.words(at, others...)
		c.keys(at, "", append([]key.Key{countName}, entries(p.data, componentRegistry)...), nil)
	})
}

func (p *testReader) readGroup() ([]property, *Error) {
	var group []property
	for {
		not := p.next('!')
		if not {
			p.hintNames()
		}
		p.spaces()
		holds, failure := p.readProperty()
		if failure != nil {
			return nil, failure
		}
		group = append(group, property{not, holds})
		p.spaces()
		p.hint.words(p.pos, ",", "|", "]")
		if !p.next('|') {
			return group, nil
		}
		p.spaces()
		p.hintNames("!")
	}
}

const countName = "minecraft:count"

func (p *testReader) readProperty() (func(item.Stack) bool, *Error) {
	name, failure := p.readName()
	if failure != nil {
		return nil, failure
	}
	end := p.pos
	id := lookup(p.data, componentRegistry, name)
	if id == registry.None && name != countName {
		return nil, p.fail("arguments.item.component.unknown", name)
	}
	p.spaces()
	p.hint.words(p.pos, "=", "~", ",", "|", "]")
	kind := p.peek()
	if kind != '=' && kind != '~' {
		if !p.more() {
			return nil, p.fail("argument.literal.incorrect", "=")
		}
		p.pos = end
		return func(s item.Stack) bool { return name == countName || p.out.has(s, id) }, nil
	}
	p.pos++
	p.spaces()
	p.give = nil
	raw, failure := readTag(p.Reader)
	if failure != nil {
		return nil, failure
	}
	if name == countName {
		b, ok := amounts(raw)
		if !ok {
			return nil, p.fail("arguments.item.component.malformed", name, "Not a number or a range")
		}
		return func(s item.Stack) bool { return b.Contains(s.Count) }, nil
	}
	if kind == '=' {
		value, err := p.parts.Check(id, raw)
		if err != nil {
			return nil, p.fail("arguments.item.component.malformed", name, err.Error())
		}
		return func(s item.Stack) bool {
			got, ok := p.out.parts.Get(s, id)
			return ok && sameComponent(got, value)
		}, nil
	}
	if c, ok := raw.(*nbt.Compound); ok && c.Len() == 0 {
		return func(s item.Stack) bool { return p.out.has(s, id) }, nil
	}
	return p.readMatcher(name, id, raw)
}

func (t *ItemTest) has(s item.Stack, id registry.ID) bool {
	_, ok := t.parts.Get(s, id)
	return ok
}

func sameComponent(a, b any) bool {
	if _, isTag := nbt.KindOf(a); isTag {
		return nbt.Equal(a, b)
	}
	if x, ok := a.(item.Opaque); ok {
		y, ok := b.(item.Opaque)
		return ok && slices.Equal(x, y)
	}
	return a == b
}

// readMatcher builds the conditions behind ~. Kinds this server cannot check are refused instead of never matching.
func (p *testReader) readMatcher(name key.Key, id registry.ID, raw any) (func(item.Stack) bool, *Error) {
	want, _ := raw.(*nbt.Compound)
	malformed := p.fail("arguments.item.predicate.malformed", name, "Unexpected value")
	if lookup(p.data, matcherRegistry, name) == registry.None {
		return nil, malformed
	}
	switch name {
	case "minecraft:custom_data":
		if want == nil {
			return nil, malformed
		}
		p.out.costs = append(p.out.costs, func(s item.Stack) int {
			got, _ := p.out.parts.Get(s, id)
			return Effort(got, want)
		})
		return func(s item.Stack) bool {
			got, ok := p.out.parts.Get(s, id)
			return ok && Covers(got, want)
		}, nil
	case "minecraft:damage":
		return p.damageMatcher(want, malformed)
	case "minecraft:enchantments", "minecraft:stored_enchantments":
		return p.enchantmentMatcher(id, raw, malformed)
	}
	return nil, p.fail("arguments.item.predicate.unknown", name)
}

func (p *testReader) damageMatcher(want *nbt.Compound, malformed *Error) (func(item.Stack) bool, *Error) {
	if want == nil {
		return nil, malformed
	}
	damage, ok := amountsOf(want, "damage")
	left, ok2 := amountsOf(want, "durability")
	if !ok || !ok2 {
		return nil, malformed
	}
	damageID, limitID := lookup(p.data, componentRegistry, "minecraft:damage"), lookup(p.data, componentRegistry, "minecraft:max_damage")
	return func(s item.Stack) bool {
		got, ok := p.out.parts.Get(s, damageID)
		if !ok {
			return false
		}
		taken, _ := nbt.AsInt64(got)
		limit, _ := p.out.parts.Get(s, limitID)
		most, _ := nbt.AsInt64(limit)
		return damage.Contains(int32(taken)) && left.Contains(int32(most-taken))
	}, nil
}

// enchantmentMatcher needs one enchantment of the item for every entry of the list.
func (p *testReader) enchantmentMatcher(id registry.ID, raw any, malformed *Error) (func(item.Stack) bool, *Error) {
	list, ok := raw.(*nbt.List)
	if !ok {
		return nil, malformed
	}
	type wish struct {
		names  []key.Key // nil accepts any enchantment
		levels Bounds[int32]
	}
	wishes := make([]wish, 0, list.Len())
	compared := 0 // wishes and names that each enchantment of an item meets
	for _, v := range list.Items {
		c, ok := v.(*nbt.Compound)
		if !ok {
			return nil, malformed
		}
		levels, ok := amountsOf(c, "levels")
		if !ok {
			return nil, malformed
		}
		names, ok := p.enchantmentNames(c)
		if !ok {
			return nil, malformed
		}
		wishes = append(wishes, wish{names, levels})
		compared += 1 + len(names)
	}
	enchantments := func(s item.Stack) *nbt.Compound {
		got, _ := p.out.parts.Get(s, id)
		levels, _ := got.(*nbt.Compound)
		return levels
	}
	p.out.costs = append(p.out.costs, func(s item.Stack) int { return compared * enchantments(s).Len() })
	return func(s item.Stack) bool {
		levels := enchantments(s)
		for _, w := range wishes {
			found := false
			for name, level := range levels.All() {
				k, _ := completeKey(name)
				n, _ := nbt.AsInt64(level)
				found = found || (w.names == nil || slices.Contains(w.names, k)) && w.levels.Contains(int32(n))
			}
			if !found {
				return false
			}
		}
		return true
	}, nil
}

const enchantmentRegistry = "minecraft:enchantment"

func (p *testReader) enchantmentNames(c *nbt.Compound) ([]key.Key, bool) {
	v, ok := c.Get("enchantments")
	if !ok {
		return nil, true
	}
	if word, ok := v.(string); ok {
		v = nbt.NewList(nbt.String, word)
	}
	list, ok := v.(*nbt.List)
	if !ok {
		return nil, false
	}
	names, seen := []key.Key{}, map[string]bool{} // a long tag may be there again and again
	for _, v := range list.Items {
		word, _ := v.(string)
		if seen[word] {
			continue
		}
		seen[word] = true
		tag := len(word) > 0 && word[0] == '#'
		if tag {
			word = word[1:]
		}
		k, valid := completeKey(word)
		switch {
		case !valid:
			return nil, false
		case tag:
			ids, known := p.data.TagsOf(enchantmentRegistry)[k]
			if !known {
				return nil, false
			}
			for _, id := range ids {
				names = append(names, p.data.Reg[enchantmentRegistry].Keys[id])
			}
		case lookup(p.data, enchantmentRegistry, k) == registry.None:
			return nil, false
		default:
			names = append(names, k)
		}
	}
	return names, true
}

func amountsOf(c *nbt.Compound, field string) (Bounds[int32], bool) {
	v, ok := c.Get(field)
	if !ok {
		return Bounds[int32]{}, true
	}
	return amounts(v)
}

// amounts reads a number or {min,max}.
func amounts(v any) (Bounds[int32], bool) {
	if n, ok := nbt.AsInt64(v); ok {
		exact := int32(n)
		return Bounds[int32]{Min: &exact, Max: &exact}, true
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		return Bounds[int32]{}, false
	}
	var b Bounds[int32]
	if n, ok := c.Int32("min"); ok {
		b.Min = &n
	}
	if n, ok := c.Int32("max"); ok {
		b.Max = &n
	}
	return b, true
}
