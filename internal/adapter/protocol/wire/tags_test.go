package wire

import (
	"bytes"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// tagsOfLogin is how the login wrote tags when it had a writer of its own.
func tagsOfLogin(w *Writer, data *registry.Data) {
	var tagged []key.Key
	for _, name := range slices.Sorted(maps.Keys(data.Tags)) {
		if r := data.Reg[name]; len(data.TagsOf(name)) > 0 && r != nil && (r.Synced || r.Values == nil) {
			tagged = append(tagged, name)
		}
	}
	w.VarInt(int32(len(tagged)))
	for _, name := range tagged {
		tags := data.TagsOf(name)
		w.String(string(name))
		w.VarInt(int32(len(tags)))
		for _, tag := range slices.Sorted(maps.Keys(tags)) {
			w.String(string(tag))
			w.VarInt(int32(len(tags[tag])))
			for _, id := range tags[tag] {
				w.VarInt(int32(id))
			}
		}
	}
}

func TestTagsAreThoseOfTheLogin(t *testing.T) {
	rng, some := rand.New(rand.NewPCG(5, 6)), []*nbt.Compound{nbt.NewCompound()}
	for range 300 {
		data := &registry.Data{Reg: map[key.Key]*registry.Registry{}, Tags: map[key.Key]map[key.Key][]registry.ID{}}
		for i := range rng.IntN(12) {
			name := key.Key(fmt.Sprintf("minecraft:registry_%d", i))
			switch rng.IntN(5) {
			case 0: // nobody knows it
			case 1:
				data.Reg[name] = &registry.Registry{}
			case 2:
				data.Reg[name] = &registry.Registry{Values: some}
			default:
				data.Reg[name] = &registry.Registry{Synced: true, Values: some}
			}
			tags := map[key.Key][]registry.ID{}
			for j := range rng.IntN(6) {
				ids := make([]registry.ID, rng.IntN(5))
				for k := range ids {
					ids[k] = registry.ID(rng.IntN(1000))
				}
				tags[key.Key(fmt.Sprintf("pack:tag_%d", j*7%6))] = ids
			}
			data.Tags[name] = tags
		}
		var got, want Writer
		got.Tags(data, data.AllTags(), func(name key.Key) { got.String(string(name)) })
		if tagsOfLogin(&want, data); !bytes.Equal(got.B, want.B) {
			t.Fatalf("tags are %x, those of the login %x", got.B, want.B)
		}
	}
}
