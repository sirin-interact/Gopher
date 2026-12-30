package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// disguise returns how far away beings of a kind notice what somebody wears, as a share of the usual distance. Items say that themselves
// since they have a component for it. Before, only one head fools each kind.
func (s *Entities) disguise(l *Living, kind registry.ID, fooled key.Key) float64 {
	if s.partTypes[hidingPart] == registry.None {
		if s.isItem(l.Gear[Head], fooled) {
			return headSight
		}
		return 1
	}
	share := 1.0
	for slot, st := range l.Gear {
		about := s.compoundPart(st, hidingPart)
		if about == nil || !s.wornIn(st, slot) {
			continue
		}
		if kinds, _ := about.Get("targeting_entity_types"); s.means(entityTypes, kinds, kind) {
			share *= decimal(about, "visibility", 1)
		}
	}
	return min(share, mostSight)
}

// standsOut reports whether somebody wears something that beings of any kind notice from further away.
func (s *Entities) standsOut(l *Living) bool {
	if s.partTypes[hidingPart] == registry.None {
		return false
	}
	for slot, st := range l.Gear {
		if about := s.compoundPart(st, hidingPart); about != nil && s.wornIn(st, slot) && decimal(about, "visibility", 1) > 1 {
			return true
		}
	}
	return false
}

// wornIn reports whether an item is where it works.
func (s *Entities) wornIn(st item.Stack, slot int) bool {
	name, ok := s.compoundPart(st, wornPart).String("slot")
	return ok && name == gearNames[slot]
}

// means reports whether the name of an entry, a tag or a list of names stands for an entry.
func (s *Entities) means(reg key.Key, v any, id registry.ID) bool {
	switch x := v.(type) {
	case string:
		if len(x) > 0 && x[0] == '#' {
			return s.data.Tagged(reg, canonical(x[1:]), id)
		}
		return s.data.ID(reg, canonical(x)) == id
	case *nbt.List:
		for _, one := range x.Items {
			if s.means(reg, one, id) {
				return true
			}
		}
	}
	return false
}
