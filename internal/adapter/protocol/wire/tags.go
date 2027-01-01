package wire

import (
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Tags writes the tags of the registries that the client has, because it refuses those of one that it does not know. put writes a name.
func (w *Writer) Tags(data *registry.Data, tags map[key.Key]map[key.Key][]registry.ID, put func(key.Key)) {
	var names []key.Key
	for _, name := range slices.Sorted(maps.Keys(tags)) {
		r := data.Reg[name]
		if clientHas := r != nil && (r.Synced || r.Values == nil); clientHas && len(tags[name]) > 0 {
			names = append(names, name)
		}
	}
	w.VarInt(int32(len(names)))
	for _, name := range names {
		put(name)
		r := data.Reg[name]
		w.VarInt(int32(len(tags[name])))
		for _, tag := range slices.Sorted(maps.Keys(tags[name])) {
			put(tag)
			ids := tags[name][tag]
			// Tags are sorted. A plugin's membership must not leak to every vanilla
			// item or block sharing its client appearance.
			if len(r.Display) != 0 {
				n, _ := slices.BinarySearch(ids, registry.ID(r.ClientCount()))
				ids = ids[:n]
			}
			w.VarInt(int32(len(ids)))
			for _, id := range ids {
				w.VarInt(int32(id))
			}
		}
	}
}
