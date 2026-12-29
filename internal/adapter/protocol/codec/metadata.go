package codec

import (
	"errors"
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

func (c *Codec) bindMetadata(t *Table) (problems []error) {
	names := c.data.Enums["EntityDataSerializer"]
	layouts, _ := t.metadata.at(c.data.Version.Protocol)
	for _, name := range names {
		if layouts[name] == nil {
			problems = append(problems, fmt.Errorf("no layout of the entity data serializer %s", name))
		}
	}
	c.metadata = make([][]metaField, len(c.data.Entities))
	for i := range c.data.Entities {
		for _, f := range c.data.Entities[i].Fields {
			if f.Serializer < 0 || int(f.Serializer) >= len(names) {
				problems = append(problems, fmt.Errorf("entity data %s.%s has the unknown serializer %d", f.Class, f.Name, f.Serializer))
				continue
			}
			for len(c.metadata[i]) <= int(f.Index) {
				c.metadata[i] = append(c.metadata[i], metaField{})
			}
			c.metadata[i][f.Index] = metaField{int32(f.Serializer), f.Name, f.Default, layouts[names[f.Serializer]]}
		}
	}
	return problems
}

func addMetadata(t *Table) {
	Metadata(t, 774, "byte", (*Encoder).I8)
	Metadata(t, 774, "int", (*Encoder).VarInt)
	Metadata(t, 774, "long", (*Encoder).VarLong)
	Metadata(t, 774, "float", (*Encoder).F32)
	Metadata(t, 774, "string", (*Encoder).String)
	Metadata(t, 774, "component", (*Encoder).Component)
	Metadata(t, 774, "optional_component", (*Encoder).OptComponent)
	Metadata(t, 774, "item_stack", (*Encoder).Shown)
	Metadata(t, 774, "boolean", (*Encoder).Bool)
	Metadata(t, 774, "rotations", (*Encoder).vec3f)
	Metadata(t, 774, "vector3", (*Encoder).vec3f)
	Metadata(t, 774, "quaternion", func(e *Encoder, q [4]float32) {
		for _, v := range q {
			e.F32(v)
		}
	})
	Metadata(t, 774, "block_pos", (*Encoder).Pos)
	Metadata(t, 774, "optional_block_pos", func(e *Encoder, p *geom.BlockPos) {
		if e.Bool(p != nil); p != nil {
			e.Pos(*p)
		}
	})
	Metadata(t, 774, "direction", func(e *Encoder, f geom.Face) { e.VarInt(int32(f)) })
	Metadata(t, 774, "optional_living_entity_reference", func(e *Encoder, u *entity.UUID) {
		if e.Bool(u != nil); u != nil {
			e.UUID(*u)
		}
	})
	Metadata(t, 774, "block_state", (*Encoder).State)
	Metadata(t, 774, "optional_block_state", (*Encoder).State)
	Metadata(t, 774, "particle", (*Encoder).persistentParticle)
	Metadata(t, 774, "particles", func(e *Encoder, list []*nbt.Compound) {
		e.VarInt(int32(len(list)))
		for _, p := range list {
			e.persistentParticle(p)
		}
	})
	Metadata(t, 774, "villager_data", func(e *Encoder, v [3]int32) {
		e.ID("minecraft:villager_type", registry.ID(v[0]))
		e.ID("minecraft:villager_profession", registry.ID(v[1]))
		e.VarInt(v[2])
	})
	Metadata(t, 774, "optional_unsigned_int", func(e *Encoder, v int32) { e.VarInt(v + 1) })
	Metadata(t, 774, "optional_global_pos", func(e *Encoder, p *nbt.Compound) {
		if e.Bool(p != nil); p != nil {
			globalPosition.Write(e, p)
		}
	})
	Metadata(t, 774, "painting_variant", func(e *Encoder, id registry.ID) { e.Holder("minecraft:painting_variant", id) })
	Metadata(t, 774, "resolvable_profile", profile.Write)
	for since, names := range map[int32][]string{
		774: {"cat_variant", "cow_variant", "wolf_variant", "wolf_sound_variant", "frog_variant", "pig_variant", "chicken_variant", "zombie_nautilus_variant"},
		775: {"cat_sound_variant", "cow_sound_variant", "pig_sound_variant", "chicken_sound_variant"},
	} {
		for _, name := range names {
			registryKey := key.MC(name)
			Metadata(t, since, name, func(e *Encoder, id registry.ID) { e.ID(registryKey, id) })
		}
	}
	for _, name := range []string{"pose", "sniffer_state", "armadillo_state", "copper_golem_state", "weathering_copper_state", "humanoid_arm"} {
		Metadata(t, 774, name, writeNumber)
	}
	Metadata(t, 777, "dye_color", writeNumber)
}

func writeNumber(e *Encoder, v uint8) { e.VarInt(int32(v)) }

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
		switch {
		case f.Value != nil:
			field.write(e, f.Value)
		case len(field.fallback) == 0: // random for every entity
			e.Fail(errors.New("no default value"))
		default:
			e.Raw(field.fallback)
		}
		if e.err != nil {
			e.err = fmt.Errorf("%s.%s: %w", e.codec.data.Entities[m.Type].Key, field.name, e.err)
			return
		}
	}
	e.U8(metadataEnd)
}
