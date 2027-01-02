package codec

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// ID is a registry entry. The persistent form is its name.
func ID(reg key.Key) Shape {
	return Shape{
		func(e *Encoder, v any) {
			name, ok := v.(string)
			if !ok {
				e.want("a name from "+string(reg), v)
				return
			}
			e.Named(reg, name)
		},
		func(d *Decoder) any { return d.Name(reg) },
	}
}

// Defaulted is ID for a registry that has an entry for unknown numbers.
func Defaulted(reg key.Key, usual string) Shape {
	return Shape{ID(reg).Write, func(d *Decoder) any {
		n, r := registry.ID(d.VarInt()), d.codec.data.Reg[reg]
		if r == nil || d.Err() != nil {
			d.Fail(ErrID)
			return ""
		}
		if n < 0 || int(n) >= len(r.Keys) {
			return usual
		}
		return string(r.Keys[n])
	}}
}

// Known is a Holder that the game only takes from clients when it is an entry.
func Known(reg key.Key, inline Shape) Shape {
	s := Holder(reg, inline)
	return Shape{
		func(e *Encoder, v any) {
			if _, ok := v.(string); !ok && e.limits {
				e.want("a name from "+string(reg), v)
			}
			s.Write(e, v)
		},
		func(d *Decoder) any {
			start := d.Reader
			if d.limits && d.VarInt() == 0 {
				d.Failf("a value of its own instead of an entry of %s", reg)
				return nil
			}
			d.Reader = start
			return s.Read(d)
		},
	}
}

// Holder is a registry entry or a value of its own.
func Holder(reg key.Key, inline Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			name, ok := v.(string)
			if !ok {
				e.VarInt(0)
				inline.Write(e, v)
				return
			}
			id, ok := e.codec.lookup(reg, name)
			if !ok {
				e.want("a name from "+string(reg), v)
				return
			}
			e.VarInt(int32(id) + 1)
		},
		func(d *Decoder) any {
			n := d.VarInt()
			if n == 0 {
				return inline.Read(d)
			}
			r := d.codec.data.Reg[reg]
			if r == nil || n < 0 || int(n) > len(r.Keys) {
				d.Fail(ErrID)
				return nil
			}
			return string(r.Keys[n-1])
		},
	}
}

// Set is a tag or a list of registry entries. The persistent form of a single entry is its name.
func Set(reg key.Key) Shape {
	return Shape{
		func(e *Encoder, v any) {
			if name, ok := v.(string); ok {
				if tag, ok := strings.CutPrefix(name, "#"); ok {
					e.VarInt(0)
					e.Tag(reg, key.Named(tag))
					return
				}
				e.VarInt(2)
				e.Named(reg, name)
				return
			}
			n := item.Length(v)
			if n < 0 {
				e.want("a tag or names from "+string(reg), v)
				return
			}
			e.VarInt(int32(n) + 1)
			for i := 0; i < n && e.err == nil; i++ {
				name, _ := item.Element(v, i).(string)
				e.Named(reg, name)
			}
		},
		func(d *Decoder) any {
			n := d.VarInt()
			if n == 0 {
				tag := d.Key()
				if _, ok := d.codec.data.TagsOf(reg)[tag]; !ok {
					d.Fail(ErrTag)
				}
				return "#" + string(tag)
			}
			if n < 0 || int(n)-1 > d.Remaining() {
				d.Failf("%d entries of %s", n-1, reg)
				return nil
			}
			if n > maxElements {
				d.Fail(ErrMemory)
				return nil
			}
			d.spend(int(n) * elementMemory)
			names := make([]any, 0, min(n-1, 64))
			for range n - 1 {
				names = append(names, d.Name(reg))
			}
			if d.Err() != nil {
				return nil
			}
			if len(names) == 1 {
				return names[0]
			}
			return item.Pack(names)
		},
	}
}

// OrName is an entry that 1.21.11 sends by name alone when its registry lacks it.
func OrName(reg key.Key, entry Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			name, named := v.(string)
			_, known := e.codec.lookup(reg, name)
			if e.Bool(known || !named); known || !named {
				entry.Write(e, v)
			} else {
				Identifier.Write(e, v)
			}
		},
		func(d *Decoder) any {
			if d.Bool() {
				return entry.Read(d)
			}
			return d.Identifier()
		},
	}
}

// TagName is a tag that 1.21.11 sends by name, whether the client knows it or not.
var TagName = Shape{
	func(e *Encoder, v any) {
		name, _ := v.(string)
		tag, ok := strings.CutPrefix(name, "#")
		if !ok {
			e.want("a tag", v)
			return
		}
		e.Key(key.Named(tag))
	},
	func(d *Decoder) any { return "#" + d.Identifier() },
}

// Tagged is a record whose layout depends on an entry of a registry, named by the field "type".
func Tagged(reg key.Key, layouts map[string]Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			c, ok := v.(*nbt.Compound)
			if !ok {
				e.want("a compound", v)
				return
			}
			name, _ := c.String("type")
			s, ok := layouts[string(key.Named(name))]
			if !ok {
				e.want("a type from "+string(reg), name)
				return
			}
			e.Named(reg, name)
			s.Write(e, c)
		},
		func(d *Decoder) any {
			name := d.Name(reg)
			s, ok := layouts[name]
			if !ok {
				d.Failf("unknown entry %q of %s", name, reg)
				return nil
			}
			c, ok := s.Read(d).(*nbt.Compound)
			if !ok {
				return nil
			}
			return c.Put("type", name)
		},
	}
}
