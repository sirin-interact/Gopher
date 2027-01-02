package item

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var ErrNoItem = errors.New("no item id")

// Encode returns the saved form of s. Components that are never saved are left out.
func (c *Catalog) Encode(s Stack) *nbt.Compound {
	return c.encode(s, true)
}

// EncodeNested returns the saved form that s has inside another component.
func (c *Catalog) EncodeNested(s Stack) *nbt.Compound {
	return c.encode(s, s.Count != 1 || c.Data.Version.Protocol < singleCountOmitted)
}

func (c *Catalog) encode(s Stack, count bool) *nbt.Compound {
	if s.Empty() {
		return nil
	}
	out := nbt.NewCompound().Put("id", string(c.Name(itemRegistry, s.Item)))
	if count {
		out.Put("count", s.Count)
	}
	if components := c.EncodePatch(s.Patch); components.Len() > 0 {
		out.Put("components", components)
	}
	return out
}

// EncodePatch returns the saved form of a patch, where removed components start with "!".
func (c *Catalog) EncodePatch(p *Patch) *nbt.Compound {
	out := nbt.NewCompound()
	if p == nil {
		return out
	}
	for _, v := range p.Set {
		data := Plain(v.Data)
		if _, ok := nbt.KindOf(data); ok {
			out.Put(string(c.Name(componentRegistry, v.Type)), data)
		}
	}
	for _, t := range p.Removed {
		out.Put("!"+string(c.Name(componentRegistry, t)), nbt.NewCompound())
	}
	return out
}

// Decode reads the saved form of a stack.
func (c *Catalog) Decode(v *nbt.Compound) (Stack, error) {
	name, ok := v.String("id")
	if !ok || name == "" {
		return Stack{}, ErrNoItem
	}
	id := c.Item(key.Key(Canonical(name)))
	if id == registry.None {
		return Stack{}, fmt.Errorf("unknown item %q", name)
	}
	count, ok := v.Int32("count")
	if !ok || count < 1 || count > mostInStack {
		count = 1
	}
	if id == c.air {
		return Stack{}, nil
	}
	s := Stack{Item: id, Count: count}
	components, ok := v.Compound("components")
	if !ok {
		return s, nil
	}
	return c.WithSaved(s, components)
}

// WithSaved sets components of s from their saved form.
func (c *Catalog) WithSaved(s Stack, components *nbt.Compound) (Stack, error) {
	p, err := c.DecodePatch(components)
	if err != nil {
		return Stack{}, fmt.Errorf("item %s: %w", c.Name(itemRegistry, s.Item), err)
	}
	return c.Overlay(s, p), nil
}

// DecodePatch reads the saved form of a patch. It returns nil when there is nothing in it.
func (c *Catalog) DecodePatch(components *nbt.Compound) (*Patch, error) {
	if components.Len() == 0 {
		return nil, nil
	}
	p := (*Patch)(nil).copied(components.Len())
	for name, v := range components.All() {
		bare, removed := strings.CutPrefix(name, "!")
		t := c.ID(componentRegistry, key.Key(Canonical(bare)))
		if t == registry.None {
			return nil, fmt.Errorf("unknown component %q", bare)
		}
		if removed {
			p.change(t, nil, true)
		} else {
			p.change(t, c.Exact(t, v), false)
		}
	}
	return p.settled(), nil
}

// Exact gives data the types and names its component has. Data this package cannot check stays as it is.
func (c *Catalog) Exact(t registry.ID, v any) any {
	if s := c.shapes[t]; s != nil {
		if _, x, ok := s(v, true); ok {
			return x
		}
	}
	switch c.Name(componentRegistry, t) {
	case "minecraft:custom_name", "minecraft:item_name":
		if x, ok := Tidied(v); ok {
			return x
		}
	case "minecraft:lore":
		lines := make([]any, max(Length(v), 0))
		for i := range lines {
			x, ok := Tidied(Element(v, i))
			if !ok {
				return v
			}
			lines[i] = x
		}
		if len(lines) > 0 {
			return Pack(lines)
		}
	}
	return v
}
