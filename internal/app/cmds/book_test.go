package cmds

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestBooksAreFilledIn(t *testing.T) {
	g := newGame()
	c, alice := New(g.env()), g.join("Alice", 0, 0, 0, 0)
	pages := []any{
		nbt.NewCompound().Put("raw", nbt.NewCompound().Put("selector", "@p")),
		nbt.NewCompound().Put("raw", nbt.NewCompound().Put("text", "").Put("extra", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("nbt", "x").Put("storage", "a:b")))),
	}
	book := nbt.NewCompound().Put("title", nbt.NewCompound().Put("raw", "T")).Put("author", "A").Put("pages", nbt.NewList(nbt.CompoundKind, pages...))
	blind, changed := c.Book(alice, g.levels[0], book)
	if said := nbt.Format(blind); !changed || !strings.Contains(said, "resolved:1b") || !strings.Contains(said, `selector:"@p"`) || strings.Contains(said, "a:b") {
		t.Errorf("%v: %s", changed, said)
	}
	c.Reconfigure(false, nil, Ways{BookSelectors: true})
	now, _ := c.Book(alice, g.levels[0], book)
	if said := nbt.Format(now); !strings.Contains(said, "Alice") || strings.Contains(said, "selector") {
		t.Errorf("got %s", said)
	}
	if _, changed = c.Book(alice, g.levels[0], now); changed {
		t.Error("a book is filled in twice")
	}
	if strings.Contains(nbt.Format(book), "resolved") {
		t.Error("the old book has changed")
	}
	long := nbt.NewCompound().Put("pages", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("raw", nbt.NewCompound().Put("text", strings.Repeat("x", 40000)))))
	if now, _ = c.Book(alice, g.levels[0], long); !strings.Contains(nbt.Format(now), "resolved:1b") {
		t.Error("a long book is read again and again")
	}
}

// Books on lecterns and texts of signs are filled in from where they are, and nobody is @s there.
func TestTextsAtPlacesAreFilledIn(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.join("Alice", 0, 0, 5, 0)
	g.join("Bob", 0, 0, 90, 0)
	c.Reconfigure(false, nil, Ways{BookSelectors: true})
	selector := func(s string) *nbt.Compound { return nbt.NewCompound().Put("selector", s) }
	for _, x := range []struct {
		z          int32
		text, want string
	}{{0, "@p", "Alice"}, {90, "@p", "Bob"}, {0, "@s", ""}, {0, "@a", "Alice, Bob"}} {
		at := geom.BlockPos{Z: x.z}
		page := nbt.NewCompound().Put("raw", selector(x.text)).Put("filtered", selector(x.text))
		book := nbt.NewCompound().Put("pages", nbt.NewList(nbt.CompoundKind, page))
		now, changed := c.BookAt(g.levels[0], at, book)
		if _, again := c.BookAt(g.levels[0], at, now); !changed || again {
			t.Errorf("%s: a book changes: %t, and again: %t", x.text, changed, again)
		}
		pages, _ := now.List("pages")
		about, _ := pages.Items[0].(*nbt.Compound)
		raw, _ := about.Get("raw")
		filtered, _ := about.Get("filtered")
		for where, v := range map[string]any{"a sign": c.TextAt(g.levels[0], at, selector(x.text)), "a page": raw, "a filtered page": filtered} {
			said := nbt.Format(v)
			for _, name := range []string{"Alice", "Bob"} {
				if strings.Contains(said, name) != strings.Contains(x.want, name) {
					t.Errorf("%s at %d says %s on %s", x.text, x.z, said, where)
				}
			}
			if strings.Contains(said, "selector") {
				t.Errorf("%s stays on %s: %s", x.text, where, said)
			}
		}
	}
}

// A book as a command writes it may have no list of pages.
func TestBooksWithoutPages(t *testing.T) {
	g := newGame()
	c := New(g.env())
	for what, book := range map[string]*nbt.Compound{"nothing": nbt.NewCompound(), "no list": nbt.NewCompound().Put("pages", "x"), "an empty list": nbt.NewCompound().Put("pages", &nbt.List{})} {
		if now, _ := c.BookAt(g.levels[0], geom.BlockPos{}, book); now.Len() < 1 {
			t.Errorf("a book with %s becomes %s", what, nbt.Format(now))
		}
	}
}
