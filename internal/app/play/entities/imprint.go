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

// hintOf returns what tells of a part of a species, or nil.
func hintOf(part key.Key) *hint {
	if i := slices.IndexFunc(hints, func(h hint) bool { return h.part == part }); i >= 0 {
		return &hints[i]
	}
	return nil
}

func replaced(_ *Entities, v, _ any) any { return v }

// spoken is for what both have as a name.
func spoken(part key.Key, name string) hint {
	return hint{"minecraft:" + part, name, replaced, same}
}

// numbered is for what a being has as a number. astray says which of the names stands for one that is too low or too high.
func numbered(part key.Key, name string, astray func(n, names int) int, names ...string) hint {
	return hint{"minecraft:" + part, name, func(_ *Entities, v, was any) any {
		text, _ := v.(string)
		if i := slices.Index(names, text); i >= 0 {
			return int32(i)
		}
		old, _ := nbt.AsInt32(was)
		return old
	}, func(_ *Entities, v any) any {
		n, _ := nbt.AsInt32(v)
		if n < 0 || int(n) >= len(names) {
			return names[astray(int(n), len(names))]
		}
		return names[n]
	}}
}

func firstOf(int, int) int       { return 0 }
func nearestOf(n, names int) int { return min(max(n, 0), names-1) }

// coats are those of horses. What is above the lowest byte are their markings.
var coats = []string{"white", "creamy", "chestnut", "brown", "black", "gray", "dark_brown"}

// dyed is for a color, which a being has as a number from shift on.
func dyed(part key.Key, name string, shift int32, small bool) hint {
	return hint{"minecraft:" + part, name, func(s *Entities, v, was any) any {
		text, _ := v.(string)
		n, _ := nbt.AsInt32(was)
		i := slices.IndexFunc(s.data.Enums["DyeColor"], func(name string) bool { return strings.EqualFold(name, text) })
		if i >= 0 {
			n = n&^(0xFF<<shift) | int32(i)<<shift
		}
		if small {
			return int8(n)
		}
		return n
	}, func(s *Entities, v any) any {
		n, ok := nbt.AsInt32(v)
		names := s.data.Enums["DyeColor"]
		if i := int(n >> shift & 0xFF); ok && i < len(names) {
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
	numbered("axolotl/variant", "Variant", firstOf, "lucy", "wild", "gold", "cyan", "blue"),
	{"minecraft:horse/variant", "Variant", func(_ *Entities, v, was any) any {
		text, _ := v.(string)
		old, _ := nbt.AsInt32(was)
		if i := slices.Index(coats, text); i >= 0 {
			return old&^0xFF | int32(i)
		}
		return old
	}, func(_ *Entities, v any) any {
		n, _ := nbt.AsInt32(v)
		return coats[int(n&0xFF)%len(coats)]
	}},
	numbered("llama/variant", "Variant", nearestOf, "creamy", "white", "brown", "gray"),
	numbered("parrot/variant", "Variant", nearestOf, "red_blue", "blue", "green", "yellow_blue", "gray"),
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
	{cubeContent, "equipment", func(_ *Entities, v, was any) any {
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

// numberedCoats are the numbers that animals cannot keep when no variant has them.
var numberedCoats = map[string]string{"axolotl": "Variant", "llama": "Variant", "parrot": "Variant", "rabbit": "RabbitType"}

func (s *Entities) settleCoat(kind registry.ID, c *nbt.Compound) {
	species := s.species(kind)
	name := numberedCoats[species]
	was, ok := c.Int32(name)
	if !ok {
		return
	}
	h := hintOf(key.Key("minecraft:" + species + "/variant"))
	if now := h.put(s, h.take(s, was), was); now != any(was) {
		c.Put(name, now)
	}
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
	return rabbits[0]
}

// patterns are those of small tropical fish, and then those of large ones.
var patterns = []string{"kob", "sunstreak", "snooper", "dasher", "brinely", "spotty", "flopper", "stripey", "glitter", "blockfish", "betty", "clayfish"}

const shapePatterns = 6 // of each size

func putsPattern(_ *Entities, v, was any) any {
	text, _ := v.(string)
	old, _ := nbt.AsInt32(was)
	if i := int32(slices.Index(patterns, text)); i >= 0 {
		return old&^0xFFFF | i/shapePatterns | i%shapePatterns<<8
	}
	return old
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
func (s *Entities) told(r *room, st item.Stack, kind registry.ID, was func() *nbt.Compound) *nbt.Compound {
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
	of := s.species(kind)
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
	if data, ok := s.own(st, "minecraft:entity_data").(*nbt.Compound); ok {
		for name, v := range r.harmless(data).All() {
			if name != "id" && name != "UUID" && name != passengers {
				old, _ := begin().Get(name)
				c.Put(name, merged(old, v))
			}
		}
	}
	return c
}

// harmless leaves out of the data of an item what the settings do not allow.
func (r *room) harmless(data *nbt.Compound) *nbt.Compound {
	for i, path := range r.banned {
		if i == 0 {
			data = data.Clone()
		}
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

// inside returns the type of the being in an egg or a bucket.
func (s *Entities) inside(st item.Stack) registry.ID {
	if data, ok := s.own(st, "minecraft:entity_data").(*nbt.Compound); ok {
		name, _ := data.String("id")
		if other := s.Types.ID(key.Full(name)); other != registry.None {
			return other
		}
	}
	return s.data.Items[st.Item].Entity
}

// banned reports whether a type cannot be in a level because that is peaceful.
func (s *Entities) banned(l *tick.Level, kind registry.ID) bool {
	return kind != registry.None && s.env.Rules.Difficulty(l) == peaceful && !s.Types.Info(kind).Peaceful
}

// LeavesPeace reports whether a being vanishes in a peaceful world.
func (s *Entities) LeavesPeace(e *entity.Entity) bool {
	if m := bodyOf(e); m != nil && m.InPeace != entity.Unsaid {
		return m.InPeace == entity.Always
	}
	return !s.Types.Info(e.Type).Peaceful
}

// Hatch is Spawn for the being in an egg or a bucket, with everything the item says about it. costs is nil when no player pays for it.
func (s *Entities) Hatch(l *tick.Level, costs *price, st item.Stack, at geom.Vec3, why Reason) *entity.Entity {
	kind := s.inside(st)
	if kind == registry.None || !s.isMob(kind) || s.banned(l, kind) {
		return nil
	}
	e := s.newMob(kind, at)
	s.finish(e, l, why)
	c := s.told(s.rooms[l.Index], st, kind, func() *nbt.Compound { return s.Save(e) })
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
	if !s.bring(costs, e, l, why) {
		return nil
	}
	if why == Hatched || why == Dispensed || why == FromBucket {
		s.greets(e)
	}
	return e
}

// greets lets a being that is new to the world call at once.
func (s *Entities) greets(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok && alive(e) && m.kind != nil && m.kind.calls > 0 {
		s.call(e, "ambient")
	}
}
