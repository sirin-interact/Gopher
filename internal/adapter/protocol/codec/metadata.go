package codec

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const metadataEnd = 0xFF

type metaField struct {
	serializer int32
	name       string
	fallback   []byte
	write      func(*Encoder, any)
}

func (c *Codec) bindMetadata(t *Table) error {
	names := c.data.Enums["EntityDataSerializer"]
	c.metadata = make([][]metaField, len(c.data.Entities))
	for i := range c.data.Entities {
		entity := &c.data.Entities[i]
		for _, f := range entity.Fields {
			if f.Serializer < 0 || int(f.Serializer) >= len(names) {
				return fmt.Errorf("codec: metadata %s.%s has the unknown serializer %d", f.Class, f.Name, f.Serializer)
			}
			write, ok := t.metadata[names[f.Serializer]]
			if !ok {
				return fmt.Errorf("codec: no layout for the entity data serializer %s", names[f.Serializer])
			}
			for len(c.metadata[i]) <= int(f.Index) {
				c.metadata[i] = append(c.metadata[i], metaField{})
			}
			c.metadata[i][f.Index] = metaField{int32(f.Serializer), f.Name, f.Default, write}
		}
	}
	return nil
}

func addMetadata(t *Table) {
	Metadata(t, "byte", (*Encoder).I8)
	Metadata(t, "int", (*Encoder).VarInt)
	Metadata(t, "long", (*Encoder).VarLong)
	Metadata(t, "float", (*Encoder).F32)
	Metadata(t, "string", (*Encoder).String)
	Metadata(t, "component", (*Encoder).Component)
	Metadata(t, "optional_component", (*Encoder).OptComponent)
	Metadata(t, "item_stack", (*Encoder).Item)
	Metadata(t, "boolean", (*Encoder).Bool)
	Metadata(t, "rotations", (*Encoder).vec3f)
	Metadata(t, "vector3", (*Encoder).vec3f)
	Metadata(t, "quaternion", func(e *Encoder, q [4]float32) {
		for _, v := range q {
			e.F32(v)
		}
	})
	Metadata(t, "block_pos", (*Encoder).Pos)
	Metadata(t, "optional_block_pos", func(e *Encoder, p *geom.BlockPos) {
		if e.Bool(p != nil); p != nil {
			e.Pos(*p)
		}
	})
	Metadata(t, "direction", func(e *Encoder, f geom.Face) { e.VarInt(int32(f)) })
	Metadata(t, "optional_living_entity_reference", func(e *Encoder, u *entity.UUID) {
		if e.Bool(u != nil); u != nil {
			e.UUID(*u)
		}
	})
	Metadata(t, "block_state", (*Encoder).State)
	Metadata(t, "optional_block_state", (*Encoder).State)
	Metadata(t, "particle", (*Encoder).persistentParticle)
	Metadata(t, "particles", func(e *Encoder, list []*nbt.Compound) {
		e.VarInt(int32(len(list)))
		for _, p := range list {
			e.persistentParticle(p)
		}
	})
	Metadata(t, "villager_data", func(e *Encoder, v [3]int32) {
		e.ID("minecraft:villager_type", registry.ID(v[0]))
		e.ID("minecraft:villager_profession", registry.ID(v[1]))
		e.VarInt(v[2])
	})
	Metadata(t, "optional_unsigned_int", func(e *Encoder, v int32) { e.VarInt(v + 1) })
	Metadata(t, "optional_global_pos", func(e *Encoder, p *nbt.Compound) {
		if e.Bool(p != nil); p != nil {
			globalPosition.Write(e, p)
		}
	})
	Metadata(t, "painting_variant", func(e *Encoder, id registry.ID) { e.Holder("minecraft:painting_variant", id) })
	Metadata(t, "resolvable_profile", profile.Write)
	for _, name := range []string{"cat_variant", "cat_sound_variant", "cow_variant", "cow_sound_variant", "wolf_variant", "wolf_sound_variant",
		"frog_variant", "pig_variant", "pig_sound_variant", "chicken_variant", "chicken_sound_variant", "zombie_nautilus_variant"} {
		registryKey := key.MC(name)
		Metadata(t, name, func(e *Encoder, id registry.ID) { e.ID(registryKey, id) })
	}
	for _, name := range []string{"pose", "sniffer_state", "armadillo_state", "copper_golem_state", "weathering_copper_state", "humanoid_arm", "dye_color"} {
		Metadata(t, name, func(e *Encoder, v uint8) { e.VarInt(int32(v)) })
	}
}

func (e *Encoder) vec3f(v [3]float32) {
	for _, x := range v {
		e.F32(x)
	}
}

func entityData(e *Encoder, m *out.EntityData) {
	e.VarInt(m.ID)
	if m.Type < 0 || int(m.Type) >= len(e.codec.metadata) {
		e.Fail(fmt.Errorf("unknown entity type %d", m.Type))
		return
	}
	fields := e.codec.metadata[m.Type]
	for i := range m.Fields {
		f := &m.Fields[i]
		if int(f.Index) >= len(fields) || fields[f.Index].write == nil {
			e.Fail(fmt.Errorf("%s has no metadata %d", e.codec.data.Entities[m.Type].Key, f.Index))
			return
		}
		field := &fields[f.Index]
		e.U8(f.Index)
		e.VarInt(field.serializer)
		if f.Value == nil {
			e.Raw(field.fallback)
		} else if field.write(e, f.Value); e.err != nil {
			e.err = fmt.Errorf("%s.%s: %w", e.codec.data.Entities[m.Type].Key, field.name, e.err)
			return
		}
	}
	e.U8(metadataEnd)
}
