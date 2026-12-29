package container

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	// No client can fill a page with that many bytes, but books full of it would make chunks too big to send.
	longestPage = 2560
	// Syncs between two changes of books, because everybody near gets to see what a player holds.
	writeWait = 20
)

// Write puts the text of a player into a book in its hotbar or its other hand. ask may change the new book or refuse it; it may be nil.
func (s *Screen) Write(m in.BookText, author string, ask func(old, now item.Stack) (item.Stack, bool)) {
	c, slot := s.book.Items, int(m.Slot)
	if s.player.Spectator() || slot != inventory.Offhand && (slot < 0 || slot >= inventory.HotbarSize) {
		return
	}
	book := s.Inv.Get(slot)
	if s.writing > 0 || !c.Has(book, c.Types.WritableBookContent) || slices.ContainsFunc(m.Pages, func(page string) bool { return len(page) > longestPage }) {
		s.Resend()
		return
	}
	s.writing = writeWait
	pages := nbt.NewList(nbt.CompoundKind)
	for _, page := range m.Pages {
		pages.Append(raw(page))
	}
	content := nbt.NewCompound().Put("pages", pages)
	put := func(now item.Stack) {
		if ask != nil {
			var ok bool
			if now, ok = ask(book, now); !ok || !item.Equal(s.Inv.Get(slot), book) {
				s.Resend()
				return
			}
		}
		s.Inv.Set(slot, now)
	}
	if !m.Signed {
		put(c.With(book, c.Types.WritableBookContent, content))
		return
	}
	content.Put("title", raw(m.Title)).Put("author", author).PutBool("resolved", true)
	signed := c.Transmute(c.Without(book, c.Types.WritableBookContent), c.Item("minecraft:written_book"), book.Count)
	put(c.With(signed, c.Types.WrittenBookContent, content))
}

func raw(text string) *nbt.Compound { return nbt.NewCompound().Put("raw", text) }
