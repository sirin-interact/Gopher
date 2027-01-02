package codec

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// profile is a player head: a complete game profile or a partial one that the client looks up, plus skin overrides.
var profile = Shape{writeProfile, readProfile}

var (
	playerName = StringOf(16)
	properties = List(Record(Req("name", StringOf(64)), Req("value", String), Opt("signature", StringOf(1024))), 16)
	skin       = Record(Opt("texture", Identifier), Opt("cape", Identifier), Opt("elytra", Identifier), Opt("model", skinModel))
	skinModel  = Shape{
		func(e *Encoder, v any) {
			if v != "slim" && v != "wide" {
				e.want("slim or wide", v)
			}
			e.Bool(v == "slim")
		},
		func(d *Decoder) any {
			if d.Bool() {
				return "slim"
			}
			return "wide"
		},
	}
)

func writeProfile(e *Encoder, v any) {
	if name, ok := v.(string); ok {
		v = nbt.NewCompound().Put("name", name)
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		e.want("a profile", v)
		return
	}
	name, named := c.Get("name")
	id, identified := c.Get("id")
	if text, _ := name.(string); e.strict && strings.ContainsFunc(text, func(r rune) bool { return r <= ' ' || r >= 0x7F }) {
		e.want("a player name", name)
	}
	complete := named && identified
	if e.Bool(complete); complete {
		UUID.Write(e, id)
		playerName.Write(e, name)
	} else {
		if e.Bool(named); named {
			playerName.Write(e, name)
		}
		if e.Bool(identified); identified {
			UUID.Write(e, id)
		}
	}
	list, _ := c.Get("properties")
	properties.Write(e, propertyList(list))
	skin.Write(e, c)
}

// propertyList also takes the older form, a compound of value lists.
func propertyList(v any) any {
	c, ok := v.(*nbt.Compound)
	if !ok {
		if v == nil {
			return empty
		}
		return v
	}
	out := &nbt.List{Kind: nbt.CompoundKind}
	for name, values := range c.All() {
		n := item.Length(values)
		for i := range n {
			if len(out.Items) > maxProperties {
				return out
			}
			value, _ := item.Element(values, i).(string)
			out.Items = append(out.Items, nbt.NewCompound().Put("name", name).Put("value", value))
		}
	}
	return out
}

func readProfile(d *Decoder) any {
	c := nbt.NewCompound()
	if d.Bool() {
		put(c, "id", UUID.Read(d))
		put(c, "name", playerName.Read(d))
	} else {
		if d.Bool() {
			put(c, "name", playerName.Read(d))
		}
		if d.Bool() {
			put(c, "id", UUID.Read(d))
		}
	}
	start := d.Reader
	if d.VarInt() > 0 {
		d.Reader = start
		put(c, "properties", properties.Read(d))
	}
	overrides, _ := skin.Read(d).(*nbt.Compound)
	for name, v := range overrides.All() {
		c.Put(name, v)
	}
	if d.untrusted {
		d.fits(Shape{Write: writeProfile}, c)
	}
	return c
}
