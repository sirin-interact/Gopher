package codec

import (
	"cmp"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const particleTypes = "minecraft:particle_type"

func addParticles(t *Table) {
	block := Shape{writeBlockOption, readBlockOption}
	tint := Record(Req("color", Color))
	spell := Record(Def("color", Color, int32(-1)), Def("power", Float, float32(1)))
	t.Particle(774, "item", itemOption(CountedTemplate, (*Encoder).CountedTemplate))
	t.Particle(774, "current_down", Shape{})
	t.Particle(774, "bubble_column_up", Shape{})
	since := map[string]int32{"item": 775, "geyser": 776, "geyser_plume": 776, "geyser_base": 776, "geyser_poof": 776, "current_down": 779, "bubble_column_up": 779}
	for name, s := range map[string]Shape{
		"block":            block,
		"block_marker":     block,
		"falling_dust":     block,
		"dust_pillar":      block,
		"block_crumble":    block,
		"geyser":           Record(Req("water_blocks", Int)),
		"geyser_plume":     Record(Req("water_blocks", Int)),
		"geyser_base":      Record(Req("water_blocks", Int), Req("burst_impulse_base", Float)),
		"geyser_poof":      Record(Req("water_blocks", Int), Req("burst_impulse_base", Float)),
		"dragon_breath":    Record(Def("power", Float, float32(1))),
		"dust":             Record(Req("color", Color), Req("scale", Float)),
		"effect":           spell,
		"instant_effect":   spell,
		"entity_effect":    tint,
		"tinted_leaves":    tint,
		"flash":            tint,
		"sculk_charge":     Record(Req("roll", Float)),
		"item":             itemOption(Template, (*Encoder).Template),
		"shriek":           Record(Req("delay", VarInt)),
		"current_down":     Record(Req("radius", Float)),
		"bubble_column_up": Record(Def("pop_chance", Float, float32(0))),
		"dust_color_transition": Record(
			Req("from_color", Color), Req("to_color", Color), Req("scale", Float)),
		"trail": Record(Req("target", Fixed(Double, 3)), Req("color", Color), Req("duration", VarInt)),
		"vibration": Record(Req("destination", Tagged("minecraft:position_source_type", map[string]Shape{
			"minecraft:block":  Record(Req("pos", Position)),
			"minecraft:entity": Record(Req("source_entity", VarInt), Def("y_offset", Float, float32(0))),
		})), Req("arrival_in_ticks", VarInt)),
	} {
		t.Particle(cmp.Or(since[name], 774), name, s)
	}
}

// Particle writes a type and its options: nil, a block state, an item or the persistent compound.
func (e *Encoder) Particle(id registry.ID, options any) {
	e.ID(particleTypes, id)
	if e.err != nil {
		return
	}
	s := e.codec.particles[id]
	if s.Write == nil {
		return
	}
	s.Write(e, options)
}

// persistentParticle writes a particle whose compound names its own type.
func (e *Encoder) persistentParticle(c *nbt.Compound) {
	name, _ := c.String("type")
	id, ok := e.codec.lookup(particleTypes, name)
	if !ok {
		e.want("a particle", c)
		return
	}
	e.Particle(id, c)
}

// State writes a global block state id.
func (e *Encoder) State(s registry.State) { e.VarInt(int32(e.codec.data.ClientState(s))) }

// itemOption takes a stack or the persistent compound.
func itemOption(s Shape, direct func(*Encoder, item.Stack)) Shape {
	compound := Record(Req("item", s))
	return Shape{
		func(e *Encoder, v any) {
			if s, ok := v.(item.Stack); ok {
				direct(e, s)
				return
			}
			compound.Write(e, v)
		},
		compound.Read,
	}
}

func writeBlockOption(e *Encoder, v any) {
	if s, ok := v.(registry.State); ok {
		e.State(s)
		return
	}
	c, _ := v.(*nbt.Compound)
	option, _ := c.Get("block_state")
	s, ok := blockState(e.codec.data, option)
	if !ok {
		e.want("a block state", option)
		return
	}
	e.State(s)
}

func readBlockOption(d *Decoder) any {
	s := registry.State(d.VarInt())
	name, ok := stateName(d.codec.data, s)
	if !ok {
		d.Fail(ErrID)
		return nil
	}
	return nbt.NewCompound().Put("block_state", name)
}

// blockState finds the state that a name or a compound of name and properties stands for.
func blockState(data *registry.Data, v any) (registry.State, bool) {
	name, ok := v.(string)
	c, _ := v.(*nbt.Compound)
	if !ok {
		if name, ok = c.String("id"); !ok {
			name, _ = c.String("Name")
		}
	}
	r := data.Reg[blocks]
	if r == nil {
		return 0, false
	}
	id, ok := r.ByKey[key.Named(name)]
	if !ok {
		return 0, false
	}
	b := &data.Blocks[id]
	properties, ok := c.Compound("properties")
	if !ok {
		properties, _ = c.Compound("Properties")
	}
	s := b.Default
	for i := range b.Props {
		p := &b.Props[i]
		want, _ := properties.String(p.Name)
		for index, value := range p.Values {
			if value == want {
				s += registry.State((index - int(s-b.First)/int(p.Stride)%len(p.Values)) * int(p.Stride))
			}
		}
	}
	return s, true
}

func stateName(data *registry.Data, s registry.State) (any, bool) {
	if int(s) >= len(data.States)-len(data.DisplayStates) {
		return nil, false
	}
	b := &data.Blocks[data.States[s].Block]
	if s == b.Default {
		return string(b.Key), true
	}
	properties := nbt.NewCompound()
	for i := range b.Props {
		p := &b.Props[i]
		properties.Put(p.Name, p.Values[int(s-b.First)/int(p.Stride)%len(p.Values)])
	}
	return nbt.NewCompound().Put("id", string(b.Key)).Put("properties", properties), true
}
