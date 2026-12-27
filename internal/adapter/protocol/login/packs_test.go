package login

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

type entry struct {
	key   string
	value any
}

func sameEntry(a, b entry) bool {
	if a.value == nil || b.value == nil {
		return a.key == b.key && a.value == nil && b.value == nil
	}
	return a.key == b.key && nbt.Equal(a.value, b.value)
}

func readRegistry(t *testing.T, packet []byte) (name string, entries []entry) {
	t.Helper()
	r := wire.NewReader(packet)
	name = r.Identifier()
	for range r.Count(10000, 2) {
		e := entry{key: r.Identifier()}
		if r.Bool() {
			e.value = r.NBT()
		}
		entries = append(entries, e)
	}
	if err := r.Close(); err != nil {
		t.Fatal(name, err)
	}
	return name, entries
}

// TestRealPacks compares what the packs in GOPHER_PACK_DIR lead to with the packets of a vanilla server.
func TestRealPacks(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, v := range versions {
		t.Run(v.Name, func(t *testing.T) {
			pack := filepath.Join(dir, v.Name+".gvp")
			d, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d"})
			if err != nil {
				t.Fatal(err)
			}
			o := options(v)
			o.Data = d
			o.Packets = func(state, direction, name string) (int32, bool) {
				id := slices.Index(d.Packets[state+"."+direction], name)
				return int32(id), id >= 0
			}
			o.Value = func(registry, entry key.Key) any {
				r := d.Reg[registry]
				return wire.NewReader(r.Wire[r.ByKey[entry]]).NBT()
			}
			s := newServer(t, o)
			for file, frames := range map[string][]byte{"registries_full.json": s.full, "registries_known_packs.json": s.vanilla} {
				got := unframe(t, frames, o.Threshold)
				tags := readTags(t, got[len(got)-1])
				registries := map[string][]entry{}
				for _, packet := range got[:len(got)-1] {
					name, entries := readRegistry(t, packet)
					registries[name] = entries
				}
				golden := goldenPackets(t, v.Name, file)
				if len(golden) != len(registries) {
					t.Errorf("%s: %d registries, want %d", file, len(registries), len(golden))
				}
				for _, packet := range golden {
					name, want := readRegistry(t, packet)
					if !slices.EqualFunc(registries[name], want, sameEntry) {
						t.Errorf("%s: %s differs", file, name)
					}
				}
				want := readTags(t, goldenPackets(t, v.Name, "tags_full.json")[0])
				if v.Protocol == 774 {
					delete(tags, "minecraft:potion") // comes from the trades that the pack brings along
				}
				for _, all := range []map[key.Key]map[key.Key][]registry.ID{tags, want} {
					for _, of := range all {
						for _, ids := range of {
							slices.Sort(ids)
						}
					}
				}
				if !equalTags(tags, want) {
					t.Errorf("%s: tags differ", file)
				}
			}
		})
	}
}
