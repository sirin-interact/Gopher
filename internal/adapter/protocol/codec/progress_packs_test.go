package codec

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle, Layouts: Layouts})
}

// The layouts of the bots were written without looking at this package.
func TestPackProgress(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		c, err := New(Config{Table: NewTable(), Data: d, Packets: d.Packets, Warn: func(err error) { t.Errorf("warning: %v", err) }})
		if err != nil {
			t.Fatal(err)
		}
		v, err := layout.Bind(d)
		if err != nil {
			t.Fatal(err)
		}
		r := v.NewReader()
		for name, reg := range d.Reg {
			if reg.Synced {
				r.Learn(name, len(reg.Keys))
			}
		}
		read := func(m out.Message) {
			t.Helper()
			b, err := c.Append(nil, m)
			if err != nil {
				t.Errorf("%T: %v", m, err)
			}
			n := 0
			for p := range wire.Packets(b) {
				if n++; n > 1 {
					t.Errorf("%T became several packets", m)
				}
				if _, err := r.Check(layout.Play, p); err != nil {
					t.Errorf("%T: %v", m, err)
				}
			}
			if n == 0 {
				t.Errorf("%T became nothing", m)
			}
		}
		this := releases[releaseOf(d.Version.Protocol)]
		checkProgress(t, this, c)
		for _, v := range append(recipeVectors(this), advancementVectors(this)...) {
			read(v.message)
		}

		items, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		table, err := enchant.Load(items)
		if err != nil {
			t.Fatal(err)
		}
		book, err := recipe.Load(items, table)
		if err != nil {
			t.Fatal(err)
		}
		all := &out.RecipeBook{Reset: true}
		views := book.Views(recipe.Labels(d))
		for i := range views {
			if views[i].Category != "" {
				read(&out.GhostRecipe{Container: 1, Recipe: &views[i]})
				all.Added = append(all.Added, out.BookRecipe{ID: int32(i), Group: int32(i % 3), Recipe: &views[i], Toast: true, New: true})
			}
		}
		if read(all); len(all.Added) < 1400 {
			t.Errorf("only %d recipes", len(all.Added))
		}
	})
}
