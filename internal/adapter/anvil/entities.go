package anvil

import (
	"strconv"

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
	return nbt.Compounds(v), err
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
			dropLegacy(nbt.Compounds(riders))
		}
	}
}

// interestMark is on the records that Gopher has kept up to date. Vanilla drops it as soon as it writes a chunk, and then they are valid.
// The first versions of Gopher leave it there although they do not keep them up to date.
const interestMark = "Gopher"

// counted reports whether nobody has saved a chunk since its records were written.
func counted(chunk *nbt.Compound) bool {
	at, ok := chunk.Int64(keyCounted)
	updated, _ := chunk.Int64(keyUpdate)
	return ok && at == updated
}

// readInterest makes the value for world.InterestKey. Records of no use are left out.
func readInterest(poi, chunk *nbt.Compound, p geom.ChunkPos) *nbt.Compound {
	exact, records := poi.Has(interestMark) && counted(chunk), nbt.NewList(nbt.CompoundKind)
	sections, _ := poi.Compound("Sections")
	for _, v := range sections.All() {
		s, _ := v.(*nbt.Compound)
		valid, _ := s.Bool("Valid")
		exact = exact || valid
		list, _ := s.Get("Records")
		for _, r := range nbt.Compounds(list) {
			if at, ok := interestAt(r); ok && at.Chunk() == p {
				records.Append(r)
			}
		}
	}
	return nbt.NewCompound().PutBool("Exact", exact).Put("Records", records)
}

func interestAt(record *nbt.Compound) (at geom.BlockPos, ok bool) {
	v, _ := record.Get("pos")
	pos, _ := v.([]int32)
	if name, _ := record.String("type"); name == "" || len(pos) != 3 {
		return at, false
	}
	return geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}, true
}

// interest makes what is on disk, nil without records. No section is valid, so vanilla finds the other places itself and keeps these tickets.
func (c *dialect) interest(taken *nbt.Compound) *nbt.Compound {
	list, _ := taken.Get("Records")
	sections := nbt.NewCompound()
	for _, r := range nbt.Compounds(list) {
		at, ok := interestAt(r)
		if !ok {
			continue
		}
		y := strconv.Itoa(int(at.Y >> 4))
		s, _ := sections.Compound(y)
		if s == nil {
			s = nbt.NewCompound().PutBool("Valid", false).Put("Records", nbt.NewList(nbt.CompoundKind))
			sections.Put(y, s)
		}
		records, _ := s.List("Records")
		name, _ := r.String("type")
		free, _ := r.Int32("free_tickets")
		records.Append(nbt.NewCompound().Put("pos", []int32{at.X, at.Y, at.Z}).Put("type", name).Put("free_tickets", free))
	}
	if sections.Len() == 0 {
		return nil
	}
	poi := nbt.NewCompound().Put(keyVersion, c.version)
	if exact, _ := taken.Bool("Exact"); exact {
		poi.Put(interestMark, int32(1))
	}
	return poi.Put("Sections", sections)
}

// distrust makes vanilla search the blocks again. The records stay, as they tell which beds and workplaces are taken.
func distrust(poi *nbt.Compound) (changed bool) {
	changed = poi.Delete(interestMark)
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
