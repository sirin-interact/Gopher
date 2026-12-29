package cmds

import (
	"strings"
	"testing"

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
