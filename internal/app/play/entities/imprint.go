package entities

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hint is something that an item says about the being that comes out of it.
type hint struct {
	part key.Key // component of the item
	name string  // in the saved form of the being
	put  func(s *Entities, v, was any) any
	take func(s *Entities, v any) any
}

func unchanged(_ *Entities, v any) any { return v }

func replaced(_ *Entities, v, _ any) any { return v }

// spoken is for what both have as a name.
func spoken(part key.Key, name string) hint {
	return hint{"minecraft:" + part, name, replaced, unchanged}
}

// numbered is for what a being has as a number from shift on, with some bits.
func numbered(part key.Key, name string, shift, mask int32, names ...string) hint {
	return hint{"minecraft:" + part, name, func(_ *Entities, v, was any) any {
		text, _ := v.(string)
		old, _ := nbt.AsInt64(was)
		if i := slices.Index(names, text); i >= 0 {
			return int32(old)&^(mask<<shift) | int32(i)<<shift
		}
		return int32(old)
	}, func(_ *Entities, v any) any {
		n, ok := nbt.AsInt64(v)
		if i := int(int32(n) >> shift & mask); ok && i < len(names) {
			return names[i]
		}
		return nil
	}}
}

// dyed is for a color, which a being has as a number from shift on.
func dyed(part key.Key, name string, shift int32, small bool) hint {
	return hint{"minecraft:" + part, name, func(s *Entities, v, was any) any {
		text, _ := v.(string)
		old, _ := nbt.AsInt64(was)
		i := slices.IndexFunc(s.data.Enums["DyeColor"], func(name string) bool { return strings.EqualFold(name, text) })
		n := int32(old)
		if i >= 0 {
			n = n&^(0xFF<<shift) | int32(i)<<shift
		}
		if small {
			return int8(n)
		}
		return n
	}, func(s *Entities, v any) any {
		n, ok := nbt.AsInt64(v)
		names := s.data.Enums["DyeColor"]
		if i := int(int32(n) >> shift & 0xFF); ok && i < len(names) {
			return strings.ToLower(names[i])
		}
		return nil
	}}
}

var hints = []hint{
	spoken("cat/variant", "variant"), spoken("cow/variant", "variant"), spoken("pig/variant", "variant"), spoken("chicken/variant", "variant"),
	spoken("frog/variant", "variant"), spoken("wolf/variant", "variant"), spoken("zombie_nautilus/variant", "variant"),
	spoken("cat/sound_variant", "sound_variant"), spoken("cow/sound_variant", "sound_variant"), spoken("pig/sound_variant", "sound_variant"),
	spoken("chicken/sound_variant", "sound_variant"), spoken("wolf/sound_variant", "sound_variant"),
	spoken("fox/variant", "Type"), spoken("mooshroom/variant", "Type"), spoken("salmon/size", "type"),
	dyed("cat/collar", "CollarColor", 0, true), dyed("wolf/collar", "CollarColor", 0, true), dyed("sheep/color", "Color", 0, true), dyed("shulker/color", "Color", 0, true),
	numbered("axolotl/variant", "Variant", 0, 0xFF, "lucy", "wild", "gold", "cyan", "blue"),
	numbered("horse/variant", "Variant", 0, 0xFF, "white", "creamy", "chestnut", "brown", "black", "gray", "dark_brown"),
	numbered("llama/variant", "Variant", 0, 0xFF, "creamy", "white", "brown", "gray"),
	numbered("parrot/variant", "Variant", 0, 0xFF, "red_blue", "blue", "green", "yellow_blue", "gray"),
	{"minecraft:rabbit/variant", "RabbitType", putsRabbit, takesRabbit},
	{"minecraft:tropical_fish/pattern", "Variant", putsPattern, takesPattern},
	dyed("tropical_fish/base_color", "Variant", 16, false), dyed("tropical_fish/pattern_color", "Variant", 24, false),
	{"minecraft:villager/variant", "VillagerData", func(_ *Entities, v, was any) any {
		c, _ := was.(*nbt.Compound)
		if c == nil {
			c = nbt.NewCompound().Put("profession", "minecraft:none").Put("level", int32(1))
		}
		return c.Clone().Put("type", v)
	}, func(_ *Entities, v any) any {
		c, _ := v.(*nbt.Compound)
		kind, ok := c.Get("type")
		if !ok {
			return nil
		}
		return kind
	}},
	{"minecraft:sulfur_cube_content", "equipment", func(_ *Entities, v, was any) any {
		c, _ := was.(*nbt.Compound)
		if c == nil {
			c = nbt.NewCompound()
		}
		return c.Clone().Put("body", v)
	}, func(_ *Entities, v any) any {
		c, _ := v.(*nbt.Compound)
		st, ok := c.Compound("body")
		if !ok {
			return nil
		}
		return st
	}},
}

const evilRabbit = 99

var rabbits = []string{"brown", "white", "black", "white_splotched", "gold", "salt"}

func putsRabbit(_ *Entities, v, was any) any {
	if v == "evil" {
		return int32(evilRabbit)
	}
	text, _ := v.(string)
	if i := slices.Index(rabbits, text); i >= 0 {
		return int32(i)
	}
	return was
}

func takesRabbit(_ *Entities, v any) any {
	switch n, ok := nbt.AsInt64(v); {
	case n == evilRabbit:
		return "evil"
	case ok && n >= 0 && int(n) < len(rabbits):
		return rabbits[n]
	}
	return nil
}

// patterns are those of small tropical fish, and then those of large ones.
var patterns = []string{"kob", "sunstreak", "snooper", "dasher", "brinely", "spotty", "flopper", "stripey", "glitter", "blockfish", "betty", "clayfish"}

const shapePatterns = 6 // of each size

func putsPattern(_ *Entities, v, was any) any {
	text, _ := v.(string)
	old, _ := nbt.AsInt64(was)
	if i := int32(slices.Index(patterns, text)); i >= 0 {
		return int32(old)&^0xFFFF | i/shapePatterns | i%shapePatterns<<8
	}
	return int32(old)
}

func takesPattern(_ *Entities, v any) any {
	n, ok := nbt.AsInt64(v)
	if i := int(n&0xFF)*shapePatterns + int(n>>8&0xFF); ok && n&0xFF < 2 && n>>8&0xFF < shapePatterns {
		return patterns[i]
	}
	return nil
}

// own returns a component in its saved form that a stack has besides those of its item, or nil.
func (s *Entities) own(st item.Stack, name key.Key) any {
	v, _ := s.component(st, name)
	if wire, ok := v.(item.Opaque); ok {
		saved, err := s.savedPart(s.data.ID(components, name), nil, wire)
		if err != nil {
			s.warn(err)
		}
		return saved
	}
	return v
}

// told returns what an item says about the being that comes out of it, in the form of saved entities. was is what the being is without that.
// It is nil when the item says nothing.
func (s *Entities) told(l *tick.Level, st item.Stack, kind registry.ID, was func() *nbt.Compound) *nbt.Compound {
	if st.Patch == nil {
		return nil
	}
	var c *nbt.Compound
	begin := func() *nbt.Compound {
		if c == nil {
			c = was()
		}
		return c
	}
	if name := s.own(st, "minecraft:custom_name"); name != nil {
		begin().Put("CustomName", name)
	}
	of := strings.TrimPrefix(string(s.Types.Info(kind).Key), "minecraft:")
	for i := range hints {
		t := &hints[i]
		if about, _, _ := strings.Cut(string(t.part)[len("minecraft:"):], "/"); about != of && about != of+"_content" {
			continue
		}
		if v := s.own(st, t.part); v != nil {
			old, _ := begin().Get(t.name)
			if now := t.put(s, v, old); now != nil {
				c.Put(t.name, now)
			}
		}
	}
	if data := s.entityIn(l, st); data != nil {
		for name, v := range data.All() {
			if name != "id" && name != "UUID" && name != passengers {
				old, _ := begin().Get(name)
				c.Put(name, merged(old, v))
			}
		}
	}
	return c
}

// entityIn returns the data of an entity in an item, without what the owner of the server wants nobody to say there. It may be nil.
func (s *Entities) entityIn(l *tick.Level, st item.Stack) *nbt.Compound {
	data, _ := s.own(st, "minecraft:entity_data").(*nbt.Compound)
	if data == nil {
		return nil
	}
	data = data.Clone()
	for _, path := range s.rooms[l.Index].untold {
		path.Remove(data)
	}
	return data
}

func merged(old, now any) any {
	a, _ := old.(*nbt.Compound)
	b, _ := now.(*nbt.Compound)
	if a == nil || b == nil {
		return now
	}
	a = a.Clone()
	for name, v := range b.All() {
		was, _ := a.Get(name)
		a.Put(name, merged(was, v))
	}
	return a
}

// Hatch is Spawn for the being in an egg or a bucket, with everything the item says about it. by is the player who pays with the item, or nil.
func (s *Entities) Hatch(l *tick.Level, by *Player, st item.Stack, at geom.Vec3, why Reason) *entity.Entity {
	kind := s.data.Items[st.Item].Entity
	if data, ok := s.own(st, "minecraft:entity_data").(*nbt.Compound); ok {
		name, _ := data.String("id")
		if other := s.Types.ID(canonical(name)); other != registry.None {
			kind = other
		}
	}
	if kind == registry.None || !s.isMob(kind) {
		return nil
	}
	e := s.newMob(kind, at)
	s.finish(e, l, why)
	c := s.told(l, st, kind, func() *nbt.Compound { return s.Save(e) })
	if s.data.InBucket(st.Item) != registry.None {
		if c == nil {
			c = s.Save(e)
		}
		s.swimsOut(c, st)
	}
	if c != nil {
		fresh, err := s.Load(c)
		if err != nil {
			s.warn(err)
			return nil
		}
		e = fresh
	}
	if by != nil && !s.bring(by, e, l, why) || by == nil && !s.appear(e, l, why) {
		return nil
	}
	return e
}
