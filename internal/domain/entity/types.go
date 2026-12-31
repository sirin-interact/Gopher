package entity

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Slot is the index of a metadata field in Entity.Meta and on the wire.
type Slot uint8

// NoSlot stands for a field that the version does not have. Setting it does nothing.
const NoSlot Slot = 0xFF

// Types answers questions about the entity types of one version. It never changes after NewTypes.
type Types struct {
	data  *registry.Data
	slots map[fieldName]fieldAt
	poses map[string]uint8
	meta  []int // length of Entity.Meta by type
}

type fieldName struct{ class, name string }

// fieldAt is where a metadata field is, and the types that have it.
type fieldAt struct {
	slot  Slot
	kinds Kinds
}

func NewTypes(d *registry.Data) (*Types, error) {
	if n := len(d.Entities); n > mostKinds {
		return nil, fmt.Errorf("there are %d entity types, supported are %d", n, mostKinds)
	}
	t := &Types{data: d, slots: map[fieldName]fieldAt{}, poses: map[string]uint8{}, meta: make([]int, len(d.Entities))}
	for i, name := range d.Enums["Pose"] {
		t.poses[strings.ToLower(name)] = uint8(i)
	}
	for i := range d.Entities {
		for _, f := range d.Entities[i].Fields {
			if f.Index == uint8(NoSlot) || f.Index >= 64 {
				return nil, fmt.Errorf("entity type %s: field %s.%s has index %d, supported are 0 to 63", d.Entities[i].Key, f.Class, f.Name, f.Index)
			}
			name := fieldName{f.Class, f.Name}
			at, ok := t.slots[name]
			if ok && at.slot != Slot(f.Index) {
				return nil, fmt.Errorf("entity type %s: field %s.%s has index %d, other types have it at %d", d.Entities[i].Key, f.Class, f.Name, f.Index, at.slot)
			}
			at.slot = Slot(f.Index)
			at.kinds.add(registry.ID(i))
			t.slots[name] = at
			t.meta[i] = max(t.meta[i], int(f.Index)+1)
		}
	}
	return t, nil
}

// ID returns the network id of an entity type, or registry.None.
func (t *Types) ID(name key.Key) registry.ID { return t.data.ID("minecraft:entity_type", name) }

func (t *Types) Info(kind registry.ID) *registry.EntityType { return &t.data.Entities[kind] }

// Slot finds a metadata field by the class that declares it and its name.
func (t *Types) Slot(class, field string) Slot {
	if at, ok := t.slots[fieldName{class, field}]; ok {
		return at.slot
	}
	return NoSlot
}

// Of finds a metadata field like Slot, but only when the given type has it.
func (t *Types) Of(kind registry.ID, class, field string) Slot {
	if at := t.slots[fieldName{class, field}]; at.kinds.has(kind) {
		return at.slot
	}
	return NoSlot
}

// Pose returns the number of a pose. Poses the version does not have count as standing.
func (t *Types) Pose(name string) uint8 { return t.poses[name] }

// Size returns the size and eye height of a type in a pose.
func (t *Types) Size(kind registry.ID, pose uint8, baby bool) (Size, float32) {
	info := t.Info(kind)
	find := func(pose uint8, baby bool) int {
		return slices.IndexFunc(info.Poses, func(p registry.Pose) bool { return p.ID == pose && p.Baby == baby })
	}
	i := find(pose, baby)
	if i < 0 && baby {
		i = find(t.poses["standing"], true)
	}
	if i < 0 {
		return Size{info.Width, info.Height}, info.Eye
	}
	p := &info.Poses[i]
	return Size{p.Width, p.Height}, p.Eye
}

// New returns an entity of a known type that is in no store yet.
func (t *Types) New(id ID, uuid UUID, kind registry.ID) *Entity {
	e := &Entity{ID: id, UUID: uuid, Type: kind, Meta: make([]any, t.meta[kind])}
	e.Body.Size, _ = t.Size(kind, 0, false)
	e.Next = e.Body
	return e
}
