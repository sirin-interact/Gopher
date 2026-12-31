package entity_test

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// fieldsOf asks for every field of every type and compares the answers with the fields of the type itself.
func fieldsOf(t *testing.T, d *registry.Data) {
	types, err := entity.NewTypes(d)
	if err != nil {
		t.Fatal(err)
	}
	names := map[[2]string]bool{{"Nobody", "DATA_NOTHING"}: true}
	for i := range d.Entities {
		for _, f := range d.Entities[i].Fields {
			names[[2]string{f.Class, f.Name}] = true
		}
	}
	for i := range d.Entities {
		for name := range names {
			want, fields := entity.NoSlot, d.Entities[i].Fields
			if n := slices.IndexFunc(fields, func(f registry.MetaField) bool { return f.Class == name[0] && f.Name == name[1] }); n >= 0 {
				want = entity.Slot(fields[n].Index)
			}
			if got := types.Of(registry.ID(i), name[0], name[1]); got != want {
				t.Errorf("%s has %v at %d, want %d", d.Entities[i].Key, name, got, want)
			}
			if got := types.Slot(name[0], name[1]); want != entity.NoSlot && got != want {
				t.Errorf("%v is at %d, want %d", name, got, want)
			}
		}
	}
	if types.Slot("Nobody", "DATA_NOTHING") != entity.NoSlot {
		t.Error("a field that nobody has was found")
	}
}

func TestFieldsOfTypes(t *testing.T) { fieldsOf(t, entitytest.New()) }

func TestPackFieldsOfTypes(t *testing.T) {
	itemtest.EachPack(t, func(pack, bundle string) (*registry.Data, error) {
		return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
	}, fieldsOf)
}

func BenchmarkFieldOfType(b *testing.B) {
	d := entitytest.New()
	types, err := entity.NewTypes(d)
	if err != nil {
		b.Fatal(err)
	}
	player := types.ID("minecraft:player")
	fields := d.Entities[player].Fields
	last := fields[len(fields)-1]
	b.ReportAllocs()
	for b.Loop() {
		if types.Of(player, last.Class, last.Name) == entity.NoSlot {
			b.Fatal("not there")
		}
	}
}
