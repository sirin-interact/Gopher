package anvil

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// readEntities returns the entities of a chunk from a tree of this version.
func readEntities(t *tree, p geom.ChunkPos) ([]*nbt.Compound, error) {
	e := t.find("Position")
	if e == nil {
		return nil, damaged("no position")
	}
	v, _ := e.value()
	if at, _ := v.([]int32); len(at) != 2 || at[0] != p.X || at[1] != p.Z {
		return nil, damaged("the entities belong to chunk %v", at)
	}
	if e = t.find("Entities"); e == nil {
		return nil, damaged("no entities")
	}
	v, err := e.value()
	return compounds(v), err
}

func (c *dialect) appendEntities(b []byte, p geom.ChunkPos, list nbt.Raw) []byte {
	b = nbt.AppendHeader(b, nbt.CompoundKind, "")
	b = appendInt(b, keyVersion, c.version)
	b = appendEntry(b, "Position", []int32{p.X, p.Z})
	b = appendEntry(b, "Entities", list)
	return append(b, byte(nbt.End))
}

// dropLegacy removes what Mojang's upgrade leaves behind next to the new form.
func dropLegacy(entities []*nbt.Compound) {
	for _, e := range entities {
		for _, name := range [...]string{"ArmorItems", "HandItems", "Attributes"} {
			e.Delete(name)
		}
		if riders, ok := e.List("Passengers"); ok {
			dropLegacy(compounds(riders))
		}
	}
}

// distrust makes vanilla search the blocks again. The records stay, as they tell which beds and workplaces are taken.
func distrust(poi *nbt.Compound) (changed bool) {
	sections, _ := poi.Compound("Sections")
	for _, v := range sections.All() {
		s, ok := v.(*nbt.Compound)
		if valid, _ := s.Bool("Valid"); ok && valid {
			s.PutBool("Valid", false)
			changed = true
		}
	}
	return changed
}
