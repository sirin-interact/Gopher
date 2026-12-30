package item_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func catalog(t testing.TB, d *registry.Data) *item.Catalog {
	t.Helper()
	c, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func component(c *item.Catalog, name string) registry.ID {
	return c.ID("minecraft:data_component_type", key.MC(name))
}

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
}

func TestHash(t *testing.T) {
	c := catalog(t, itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "dirt"}))
	compound := nbt.NewCompound
	slot := func(n int32, id string, count int32) *nbt.Compound {
		stack := compound().Put("id", id)
		if count > 1 {
			stack.Put("count", count)
		}
		return compound().Put("slot", n).Put("item", stack)
	}
	for _, v := range []struct {
		component string
		data      any
		want      uint32
	}{
		{"damage", int32(5), 0x2672e6ef},
		{"custom_name", "Blade", 0x9fd0cf29},
		{"custom_name", compound().Put("text", "Blade"), 0x9fd0cf29},
		{"custom_name", compound().Put("text", "Blade").Put("unheard_of", int32(1)), 0x9fd0cf29},
		{"custom_name", nbt.NewList(nbt.String, "Blade"), 0x9fd0cf29},
		{"unbreakable", item.Unit{}, 0xc574b4c8},
		{"unbreakable", compound(), 0xc574b4c8},
		{"lore", &nbt.List{}, 0x8a1a0212},
		{"enchantment_glint_override", true, 0xc336cec2},
		{"enchantment_glint_override", int8(1), 0xc336cec2},
		{"custom_data", compound().Put("b", int32(2)).Put("a", int32(1)), 0x31f0198c},
		{"custom_data", nbt.NewList(nbt.Int, int32(1), int32(2)), 0xae1b0624},
		{"custom_data", []int32{1, 2}, 0x08416b0b},
		{"custom_data", []int64{1, 2}, 0x901cd967},
		{"custom_data", []byte{1, 2}, 0xa671a4e7},
		{"custom_data", "\U0001F600", 0x5a59150b},
		{"custom_data", int16(5), 0x49bc3eb8},
		{"custom_data", int64(5), 0x9f89b336},
		{"custom_data", float64(1.5), 0xad470e4e},
	} {
		h, ok := c.Hash(component(c, v.component), v.data)
		if !ok || uint32(h) != v.want {
			t.Errorf("%s %v: %08x %v, want %08x", v.component, v.data, uint32(h), ok, v.want)
		}
	}

	short := nbt.NewList(nbt.CompoundKind, slot(0, "stone", 1), slot(2, "minecraft:dirt", 64))
	long := nbt.NewList(nbt.CompoundKind, slot(0, "minecraft:stone", 1), slot(2, "minecraft:dirt", 64))
	a, okA := c.Hash(c.Types.Container, short)
	b, okB := c.Hash(c.Types.Container, long)
	if !okA || !okB || a != b {
		t.Errorf("container hashes %08x and %08x", uint32(a), uint32(b))
	}
	for name, data := range map[string]any{
		"damage": "five", "lore": int32(1), "unbreakable": int32(1), "custom_name": compound().Put("selector", "@a"),
		"container": nbt.NewList(nbt.CompoundKind, compound()), "creative_slot_lock": item.Unit{}, "custom_data": item.Opaque{1},
	} {
		if _, ok := c.Hash(component(c, name), data); ok {
			t.Errorf("%s accepts %v", name, data)
		}
	}
	if _, ok := c.Hash(registry.None, int32(1)); ok {
		t.Error("a component without an id has a hash")
	}
}

type goldenCase struct {
	Name       string
	CRC32C     any
	Persistent json.RawMessage
}

func golden(t *testing.T, version, name string, v any) {
	t.Helper()
	dir := os.Getenv("GOPHER_GOLDEN")
	if dir == "" {
		t.Skip("GOPHER_GOLDEN is not set")
	}
	b, err := os.ReadFile(filepath.Join(dir, version, "play", name))
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestHashGolden(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		c := catalog(t, d)
		var file struct{ Cases []goldenCase }
		golden(t, d.Version.Name, "components.json", &file)
		checked, covered := 0, map[registry.ID]bool{}
		for _, v := range file.Cases {
			want, ok := v.CRC32C.(float64)
			if !ok {
				continue
			}
			name, _, _ := strings.Cut(v.Name, " ")
			id := c.ID("minecraft:data_component_type", key.Key(item.Canonical(name)))
			data, err := nbt.Parse(string(v.Persistent)) // where whole numbers are ints
			if err != nil {
				doc, err := datafile.Parse(v.Persistent)
				if err != nil {
					t.Fatal(err)
				}
				data = doc.NBT()
			}
			got, ok := c.Hash(id, data)
			if !ok || got != int32(want) {
				t.Errorf("%s: %08x %v, want %08x for %s", v.Name, uint32(got), ok, uint32(int32(want)), v.Persistent)
			}
			covered[id] = true
			checked++
		}
		if checked < 120 {
			t.Errorf("only %d hashes were checked", checked)
		}
		for id, name := range d.Reg["minecraft:data_component_type"].Keys {
			if !covered[registry.ID(id)] {
				t.Logf("no vector for %s", name)
			}
		}
	})
}
