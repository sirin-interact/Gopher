package container

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestBooksAreWritten(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) {
		blank := p.of("writable_book", 1)
		saved := func(slot int) string { return nbt.Format(p.c.Encode(p.Inv.Get(slot))) }
		wants := func(what string, slot int, parts ...string) {
			t.Helper()
			x := p.Inv.Get(slot)
			if back, err := p.c.Decode(p.c.Encode(x)); err != nil || !item.Equal(back, x) {
				t.Errorf("%s %s: %s is read as %+v, %v", d.Version.Name, what, saved(slot), back, err)
			}
			for _, part := range parts {
				if !strings.Contains(saved(slot), part) {
					t.Errorf("%s %s: %s is missing in %s", d.Version.Name, what, part, saved(slot))
				}
			}
		}
		rest := func() {
			for range writeWait {
				p.Sync()
			}
		}
		p.Inv.Set(3, p.with(blank, p.c.Types.CustomName, "Diary"))
		p.Write(in.BookText{Slot: 3, Pages: []string{"one", "", "drei ü"}}, "Alice", nil)
		wants("a draft", 3, `writable_book"`, `raw:"one"`, `raw:"drei ü"`, "Diary")
		p.Write(in.BookText{Slot: 3, Pages: []string{"two"}, Title: "Mine", Signed: true}, "Alice", nil)
		wants("a book written twice at once", 3, `writable_book"`, `raw:"one"`)
		rest()
		p.Write(in.BookText{Slot: 3, Pages: []string{"two"}, Title: "Mine", Signed: true}, "Alice", nil)
		wants("a signed book", 3, `written_book"`, `raw:"two"`, `title:{raw:"Mine"}`, `author:"Alice"`, "resolved:1b", "Diary")
		if strings.Contains(saved(3), "writable_book_content") || strings.Contains(saved(3), `"one"`) {
			t.Errorf("a signed book keeps its draft: %s", saved(3))
		}
		rest()
		p.check("a signed book")

		done := p.Inv.All()
		p.Write(in.BookText{Slot: 3, Pages: []string{"three"}, Title: "Yours", Signed: true}, "Bob", nil)
		p.Write(in.BookText{Slot: 3, Pages: []string{"three"}}, "Bob", nil)
		if !slices.EqualFunc(p.Inv.All(), done, item.Equal) {
			t.Errorf("a signed book was changed: %s", saved(3))
		}
		p.Inv.Set(inventory.Offhand, blank)
		p.Write(in.BookText{Slot: inventory.Offhand, Pages: []string{"left"}}, "Alice", nil)
		wants("a book in the other hand", inventory.Offhand, `raw:"left"`)
		rest()

		p.Inv.Set(9, blank)
		p.Inv.Set(0, p.of("stone", 1))
		p.Inv.Set(1, blank)
		before := p.Inv.All()
		for _, m := range []in.BookText{
			{Slot: 9, Pages: []string{"x"}}, {Slot: 0, Pages: []string{"x"}}, {Slot: -1, Pages: []string{"x"}}, {Slot: 1 << 30, Pages: []string{"x"}},
			{Slot: 1, Pages: []string{strings.Repeat("漢", 1024)}}, {Slot: 1, Pages: slices.Repeat([]string{strings.Repeat("漢", 1024)}, 100), Title: "x", Signed: true},
		} {
			p.Write(m, "Mallory", nil)
		}
		p.spectator = true
		p.Write(in.BookText{Slot: 1, Pages: []string{"x"}}, "Mallory", nil)
		p.spectator = false
		if !slices.EqualFunc(p.Inv.All(), before, item.Equal) {
			t.Errorf("%s: a book was changed that must not be", d.Version.Name)
		}
	})
}

func TestBookLimit(t *testing.T) {
	page := func(n int) string { return strings.Repeat("x", n) }
	for _, c := range []struct {
		limit BookLimit
		pages []string
		want  bool
	}{
		{BookLimit{Page: 10, Share: 0.5}, []string{page(10)}, true}, {BookLimit{Page: 10, Share: 0.5}, []string{page(11)}, false},
		{BookLimit{Page: 10, Share: 0.5}, []string{page(8), page(7)}, true}, {BookLimit{Page: 10, Share: 0.5}, []string{page(8), page(8)}, false},
		{BookLimit{}, []string{page(5000)}, true}, {UsualBooks, slices.Repeat([]string{page(1023)}, 100), true},
		{UsualBooks, slices.Repeat([]string{page(2560)}, 100), false},
	} {
		if got := c.limit.allows(c.pages); got != c.want {
			t.Errorf("%+v allows %d pages: %v", c.limit, len(c.pages), got)
		}
	}
}
