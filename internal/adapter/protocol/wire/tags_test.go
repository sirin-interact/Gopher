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

func TestTagsAreSentAsTheirFilesListThem(t *testing.T) {
	const reg, a, b key.Key = "minecraft:item", "x:a", "x:b"
	data := &registry.Data{Reg: map[key.Key]*registry.Registry{reg: {}}, Tags: map[key.Key]map[key.Key][]registry.ID{reg: {a: {1, 2, 3}, b: {1, 2}}}}
	data.Renew(&registry.Fresh{Order: map[key.Key]map[key.Key][]registry.ID{reg: {a: {3, 1, 2}}}})
	var got, want Writer
	got.Tags(data, data.AllTags(), func(name key.Key) { got.String(string(name)) })
	want.VarInt(1)
	want.String(string(reg))
	want.VarInt(2)
	for _, tag := range []struct {
		name key.Key
		ids  []int32
	}{{a, []int32{3, 1, 2}}, {b, []int32{1, 2}}} {
		want.String(string(tag.name))
		want.VarInt(int32(len(tag.ids)))
		for _, id := range tag.ids {
			want.VarInt(id)
		}
	}
	if !bytes.Equal(got.B, want.B) {
		t.Errorf("tags are %x, want %x", got.B, want.B)
	}
}
