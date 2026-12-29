package command

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hint is what could come next while a composed argument is read.
type hint struct {
	at   int
	give func(c *Completion, at int)
}

func (h *hint) set(at int, give func(*Completion, int)) { h.at, h.give = at, give }

func (h *hint) words(at int, words ...string) {
	h.set(at, func(c *Completion, at int) { c.words(at, words...) })
}

// Block is a block state with the data of its block entity.
type Block struct {
	State registry.State
	Fixed []string      // properties that were written out, neighbours must not change them
	Data  *nbt.Compound // nil when none was given
}

// BlockTest matches blocks by kind or tag, by the properties that were written and by block entity data.
type BlockTest struct {
	Blocks []registry.ID
	Props  []Setting
	Data   *nbt.Compound
}

type Setting struct{ Name, Value string }

func (t *BlockTest) Matches(d *registry.Data, s registry.State, data func() *nbt.Compound) bool {
	id := d.States[s].Block
	if !slices.Contains(t.Blocks, id) {
		return false
	}
	for _, want := range t.Props {
		if value, ok := propertyOf(&d.Blocks[id], s, want.Name); !ok || value != want.Value {
			return false
		}
	}
	if t.Data == nil {
		return true
	}
	c := data()
	return c != nil && Covers(c, t.Data)
}

func propertyOf(b *registry.Block, s registry.State, name string) (string, bool) {
	for i := range b.Props {
		if p := &b.Props[i]; p.Name == name {
			return p.Values[int(s-b.First)/int(p.Stride)%len(p.Values)], true
		}
	}
	return "", false
}

type blocks struct {
	data *registry.Data
	test bool
}

// BlockStates accepts a block with properties and data. The value is a Block.
func BlockStates(d *registry.Data) Type { return blocks{data: d} }

// BlockTests also accepts a tag. The value is a *BlockTest.
func BlockTests(d *registry.Data) Type { return blocks{data: d, test: true} }

func (b blocks) Spec() Spec {
	if b.test {
		return Spec{Type: "minecraft:block_predicate"}
	}
	return Spec{Type: "minecraft:block_state"}
}

func (b blocks) parse(r *Reader, _ Source) (any, *Error) {
	p := blockReader{Reader: r, data: b.data, test: b.test}
	if failure := p.read(); failure != nil {
		return nil, failure
	}
	if b.test {
		return &BlockTest{Blocks: p.kinds, Props: p.settings, Data: p.content}, nil
	}
	block := &b.data.Blocks[p.kinds[0]]
	out := Block{State: block.Default, Data: p.content}
	for _, s := range p.settings {
		out.State = withProperty(block, out.State, s)
		out.Fixed = append(out.Fixed, s.Name)
	}
	return out, nil
}

func (b blocks) suggest(c *Completion) {
	p := blockReader{Reader: &Reader{line: c.Line, pos: c.start}, data: b.data, test: b.test}
	p.read()
	if p.give != nil {
		p.give(c, p.at)
	}
}

// withProperty needs a setting that was checked against the block.
func withProperty(b *registry.Block, s registry.State, want Setting) registry.State {
	for i := range b.Props {
		if p := &b.Props[i]; p.Name == want.Name {
			old := int(s-b.First) / int(p.Stride) % len(p.Values)
			return registry.State(int(s) + (slices.Index(p.Values, want.Value)-old)*int(p.Stride))
		}
	}
	return s
}

type blockReader struct {
	*Reader
	hint
	data     *registry.Data
	test     bool
	tag      bool
	name     key.Key
	kinds    []registry.ID
	settings []Setting
	names    map[string]bool // of the settings, a tag takes any number of them
	content  *nbt.Compound
}

const blockRegistry = "minecraft:block"

func (p *blockReader) read() *Error {
	start := p.pos
	p.set(start, func(c *Completion, at int) {
		if p.test {
			c.keys(at, "#", tagNames(p.data, blockRegistry), nil)
		}
		c.keys(at, "", entries(p.data, blockRegistry), nil)
	})
	if failure := p.readName(start); failure != nil {
		return failure
	}
	p.hintAfterName()
	if p.peek() == '[' {
		if failure := p.readSettings(); failure != nil {
			return failure
		}
		p.set(p.pos, p.hintData)
	}
	if p.peek() == '{' {
		p.give = nil
		c, failure := readCompound(p.Reader)
		p.content = c
		return failure
	}
	return nil
}

func (p *blockReader) readName(start int) *Error {
	if p.peek() == '#' {
		if !p.test {
			return p.fail("argument.block.tag.disallowed")
		}
		p.pos++
		p.tag = true
	}
	name, failure := readKey(p.Reader)
	if failure != nil {
		return failure
	}
	if p.tag {
		ids, ok := p.data.TagsOf(blockRegistry)[name]
		if !ok {
			return p.failAt(start, "arguments.block.tag.unknown", name)
		}
		p.name, p.kinds = "minecraft:", ids
		return nil
	}
	id := lookup(p.data, blockRegistry, name)
	if id == registry.None {
		return p.failAt(start, "argument.block.id.invalid", name)
	}
	p.name, p.kinds = name, []registry.ID{id}
	return nil
}

func (p *blockReader) hasData() bool {
	return slices.ContainsFunc(p.kinds, func(id registry.ID) bool { return p.data.Blocks[id].Entity != registry.None })
}

// property returns the values a property can have in any of the blocks.
func (p *blockReader) property(name string) []string {
	var values []string
	for _, id := range p.kinds {
		for i := range p.data.Blocks[id].Props {
			prop := &p.data.Blocks[id].Props[i]
			if prop.Name != name {
				continue
			}
			for _, v := range prop.Values {
				if !slices.Contains(values, v) {
					values = append(values, v)
				}
			}
		}
	}
	return values
}

// open returns the properties that were not set yet.
func (p *blockReader) open() []string {
	var names []string
	for _, id := range p.kinds {
		for i := range p.data.Blocks[id].Props {
			name := p.data.Blocks[id].Props[i].Name
			if !slices.Contains(names, name) && !p.names[name] {
				names = append(names, name)
			}
		}
	}
	return names
}

// hintAfterName looks through the blocks only when somebody completes the line, like all hints, because tags are long.
func (p *blockReader) hintAfterName() {
	p.set(p.pos, func(c *Completion, at int) {
		if len(p.open()) > 0 {
			c.words(at, "[")
		}
		p.hintData(c, at)
	})
}

func (p *blockReader) hintData(c *Completion, at int) {
	if p.hasData() {
		c.words(at, "{")
	}
}

func (p *blockReader) hintProperty(first bool) {
	p.set(p.pos, func(c *Completion, at int) {
		if first {
			c.words(at, "]")
		}
		for _, name := range p.open() {
			c.words(at, name+"=")
		}
	})
}

func (p *blockReader) readSettings() *Error {
	p.pos++
	p.spaces()
	p.hintProperty(true)
	for p.more() && p.peek() != ']' {
		closed, failure := p.readSetting()
		if failure != nil {
			return failure
		}
		if closed {
			break
		}
		p.spaces()
		p.hintProperty(false)
	}
	if !p.next(']') {
		return p.fail("argument.block.property.unclosed")
	}
	return nil
}

// readSetting reads name=value and the comma behind it. It reports true when there was none.
func (p *blockReader) readSetting() (bool, *Error) {
	start := p.pos
	name, failure := p.text()
	if failure != nil {
		return false, failure
	}
	var values []string // of a tag only for hints
	if !p.tag {
		values = p.property(name)
	}
	switch {
	case !p.tag && values == nil:
		return false, p.failAt(start, "argument.block.property.unknown", p.name, name)
	case p.names[name]:
		return false, p.failAt(start, "argument.block.property.duplicate", name, p.name)
	}
	p.spaces()
	if !p.tag {
		p.hint.words(p.pos, "=")
	}
	if !p.next('=') {
		at := p.pos
		if p.tag {
			at = start
		}
		return false, p.failAt(at, "argument.block.property.novalue", name, p.name)
	}
	p.spaces()
	at := p.pos
	p.set(at, func(c *Completion, at int) { c.words(at, p.property(name)...) })
	value, failure := p.text()
	switch {
	case failure != nil:
		return false, failure
	case p.tag && !p.more():
		p.hintAfterValue(at, name, value)
		return false, p.failAt(at, "argument.block.property.unclosed")
	case !p.tag && !slices.Contains(values, value):
		return false, p.failAt(at, "argument.block.property.invalid", p.name, value, name)
	}
	if p.names == nil {
		p.names = map[string]bool{}
	}
	p.settings, p.names[name] = append(p.settings, Setting{name, value}), true
	p.hintAfterValue(at, name, value)
	p.spaces()
	return !p.next(','), nil
}

// hintAfterValue also completes the value itself, from start on, when no block of the tag has it.
func (p *blockReader) hintAfterValue(start int, name, value string) {
	p.set(p.pos, func(c *Completion, at int) {
		if values := p.property(name); p.tag && !slices.Contains(values, value) {
			c.words(start, values...)
			return
		}
		c.words(at, "]")
		if len(p.open()) > 0 {
			c.words(at, ",")
		}
	})
}
