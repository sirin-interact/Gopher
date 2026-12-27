package versionpack

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (s *static) readItems() {
	t := s.table("component_value")
	types, wire := t.ids("type", s.entries("data_component_type")), t.byteLists("wire")
	t = s.table("item")
	keys := s.mirrors(t)
	blocks, remainders, components := t.optionalIDs("block", s.entries("block")), t.optionalIDs("craft_remainder", t.rows), t.idLists("components", len(types))
	entities, dyes, transformers := t.optionalIDs("entity", s.entries("entity_type")), t.optionalIDs("dye", len(s.data.Enums["DyeColor"])), t.strings("transformer")
	if len(s.problems) > 0 {
		return
	}
	all := make([]registry.Component, len(components.items))
	for i, value := range components.items {
		all[i] = registry.Component{Type: types[value], Wire: wire.at(int(value))}
	}
	s.data.Items = make([]registry.Item, t.rows)
	for i := range s.data.Items {
		from, to := components.starts[i], components.starts[i+1]
		s.data.Items[i] = registry.Item{
			Key: keys[i], Block: blocks[i], Remainder: remainders[i], Entity: entities[i], Dye: dyes[i], Transformer: transformers[i], Components: all[from:to:to],
		}
	}
}

func (s *static) readEntities() {
	t := s.table("entity_type")
	keys, classes, category := s.mirrors(t), t.stringLists("classes"), t.ids("category", len(s.data.Enums["MobCategory"]))
	width, height, eye := t.float32s("width"), t.float32s("height"), t.float32s("eye_height")
	track, interval := integers[int32](t, "tracking_range"), integers[int32](t, "update_interval")
	fireImmune, summon := t.bools("fire_immune"), t.bools("summonable")
	immune := t.sortedIDLists("immune_blocks", s.entries("block"))

	a := s.table("accessor")
	owners, names := a.strings("owner"), a.strings("name")
	indexes, serializers := integers[uint8](a, "id"), a.ids("serializer", len(s.data.Enums["EntityDataSerializer"]))

	f := s.table("entity_data")
	fieldTypes, accessors, wire := f.ids("entity_type", t.rows), f.ids("accessor", a.rows), f.byteLists("wire")
	random := f.bools("random")

	v := s.table("entity_attribute")
	valueTypes, attributes, base := v.ids("entity_type", t.rows), v.ids("attribute", s.entries("attribute")), v.float64s("base")

	p := s.table("entity_pose")
	poseTypes, poses, baby := p.ids("entity_type", t.rows), p.ids("pose", len(s.data.Enums["Pose"])), p.bools("baby")
	poseWidth, poseHeight, poseEye := p.float32s("width"), p.float32s("height"), p.float32s("eye_height")
	s.readAttributes()
	if len(s.problems) > 0 {
		return
	}

	s.data.Entities = make([]registry.EntityType, t.rows)
	for i := range s.data.Entities {
		s.data.Entities[i] = registry.EntityType{
			Key: keys[i], Width: width[i], Height: height[i], Eye: eye[i], Category: uint8(category[i]),
			TrackRange: track[i], Interval: interval[i], Immune: immune.at(i), FireImmune: fireImmune[i], Summon: summon[i],
		}
		if c := classes.at(i); len(c) > 0 {
			s.data.Entities[i].Class = c[0]
		} else {
			s.problems.addf("entity_type.classes: %s has no class", keys[i])
		}
	}
	for i, id := range fieldTypes {
		e, accessor := &s.data.Entities[id], accessors[i]
		if len(wire.at(i)) == 0 && !random[i] {
			s.problems.addf("entity_data: %s has no default for %s.%s", e.Key, owners[accessor], names[accessor])
		}
		e.Fields = append(e.Fields, registry.MetaField{Class: owners[accessor], Name: names[accessor], Index: indexes[accessor], Serializer: serializers[accessor], Default: wire.at(i)})
	}
	for i := range s.data.Entities {
		e := &s.data.Entities[i]
		slices.SortFunc(e.Fields, func(a, b registry.MetaField) int { return cmp.Compare(a.Index, b.Index) })
		for k := 1; k < len(e.Fields); k++ {
			if e.Fields[k].Index == e.Fields[k-1].Index {
				s.problems.addf("entity_data: %s has two fields with index %d", e.Key, e.Fields[k].Index)
			}
		}
	}
	for i, id := range valueTypes {
		e := &s.data.Entities[id]
		if e.Attributes == nil {
			e.Attributes = map[registry.ID]float64{}
		}
		e.Attributes[attributes[i]] = base[i]
	}
	for i, id := range poseTypes {
		e := &s.data.Entities[id]
		e.Poses = append(e.Poses, registry.Pose{ID: uint8(poses[i]), Baby: baby[i], Width: poseWidth[i], Height: poseHeight[i], Eye: poseEye[i]})
	}
}

func (s *static) readAttributes() {
	t := s.table("attribute")
	s.mirrors(t)
	fallback, low, high, synced := t.float64s("default"), t.float64s("min"), t.float64s("max"), t.bools("synced")
	if len(s.problems) > 0 {
		return
	}
	s.data.Attributes = make([]registry.Attribute, t.rows)
	for i := range s.data.Attributes {
		s.data.Attributes[i] = registry.Attribute{Default: fallback[i], Min: low[i], Max: high[i], Synced: synced[i]}
	}
}
