package world

import "github.com/sirin-interact/gopher/internal/domain/registry"

// BlockSet is an immutable set of states to look for. Build a new one when tags change.
type BlockSet struct{ bits [maxStates / 64]uint64 }

// NewBlockSet selects all states of the blocks that fit.
func NewBlockSet(d *registry.Data, fits func(*registry.Block, registry.ID) bool) *BlockSet {
	set := new(BlockSet)
	for i := range d.Blocks {
		if b := &d.Blocks[i]; fits(b, registry.ID(i)) {
			for s := b.First; s < b.First+b.Count() && s < maxStates; s++ {
				set.bits[s>>6] |= 1 << (s & 63)
			}
		}
	}
	return set
}

func (s *BlockSet) Has(v registry.State) bool {
	return v < maxStates && s.bits[v>>6]>>(v&63)&1 != 0
}

// BlockIndex remembers the cells of uncommon blocks in recently searched sections.
// Each worker has its own. A section pointer distinguishes successive loads of the
// same chunk, without keeping the column or its world alive.
type BlockIndex struct {
	entries map[selection]locations
}

type selection struct {
	section *Section
	set     *BlockSet
}

type locations struct {
	rev   uint32
	cells []uint16 // in the order of Column.Spot
}

const rememberedSections = 256

// Matches returns the cells of the given states in a section. The result is valid
// until the next call on this index. A nil index looks just once, as for a file.
func (x *BlockIndex) Matches(c *Column, i int, set *BlockSet) []uint16 {
	p := c.Blocks(i)
	if !p.May(func(v uint16) bool { return set.Has(registry.State(v)) }) {
		return nil
	}
	k := selection{&c.Sec[i], set}
	var found locations
	// Only loaded columns keep revisions for all ways of changing their blocks.
	keep := x != nil && c.changes.world != nil
	if keep {
		var ok bool
		if found, ok = x.entries[k]; ok && found.rev == k.section.Rev {
			return found.cells
		}
	}
	found.rev, found.cells = k.section.Rev, set.find(found.cells[:0], p)
	if keep {
		if x.entries == nil {
			x.entries = make(map[selection]locations)
		} else if len(x.entries) >= rememberedSections {
			clear(x.entries)
		}
		x.entries[k] = found
	}
	return found.cells
}

func (s *BlockSet) find(dst []uint16, p Packed) []uint16 {
	var cells [Volume]uint16
	p.Unpack(cells[:])
	for n, v := range cells {
		if s.Has(registry.State(v)) {
			dst = append(dst, uint16(n))
		}
	}
	return dst
}
