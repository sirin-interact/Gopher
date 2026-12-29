package command

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// HasType reports whether clients of the version know an argument type.
func HasType(d *registry.Data, name string) bool {
	return lookup(d, "minecraft:command_argument_type", key.MC(name)) != registry.None
}

// FunctionName is the name of a function or of a tag with functions.
type FunctionName struct {
	Key key.Key
	Tag bool
}

func (f FunctionName) String() string {
	if f.Tag {
		return "#" + string(f.Key)
	}
	return string(f.Key)
}

// Functions accepts the name of a function or a tag without checking it. The value is a FunctionName.
func Functions(names, tags func() []key.Key) Type {
	return asking{simple{Spec{Type: "minecraft:function"}, func(r *Reader) (any, *Error) {
		tag := r.next('#')
		k, failure := readKey(r)
		return FunctionName{k, tag}, failure
	}, func(c *Completion) {
		c.keys(c.start, "#", tags(), nil)
		c.Keys(names())
	}}}
}

// Document is something that a datapack has in a file and a line can also write out, such as a loot table.
type Document struct {
	Type     string  // of the argument, such as loot_table
	Context  key.Key // empty when clients do not get to know what it may ask about, nor ask for its names
	Registry key.Key // in messages
	Starts   string  // characters that begin a value instead of a name
	Names    func() []key.Key
	// Read gets a key.Key or an NBT value and returns the value of the argument. known is false when there is no such file.
	Read func(v any) (value any, known bool, err error)
}

// Documents accepts a document by name or written out as NBT.
func Documents(d Document) Type {
	t := simple{Spec{Type: key.MC(d.Type), Registry: d.Context}, func(r *Reader) (any, *Error) {
		start := r.pos
		var (
			from    any
			failure *Error
		)
		if r.more() && strings.IndexByte(d.Starts, r.peek()) >= 0 {
			from, failure = readTag(r)
		} else {
			from, failure = readKey(r)
		}
		if failure != nil {
			return nil, failure
		}
		value, known, err := d.Read(from)
		switch {
		case !known:
			return nil, r.failAt(start, "argument.resource_or_id.no_such_element", from, d.Registry)
		case err != nil:
			return nil, r.failAt(start, "argument.resource_or_id.failed_to_parse", err.Error())
		}
		return value, nil
	}, func(c *Completion) {
		if d.Names != nil {
			c.Keys(d.Names())
		}
	}}
	if d.Context == "" {
		return t
	}
	return asking{t}
}
