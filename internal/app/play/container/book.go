package container

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Syncs between two changes of books, because everybody near gets to see what a player holds.
const writeWait = 20

// BookLimit keeps books from making chunks too big to send. The first page may have Page bytes, and every other one adds Share
// of what the one before it did. A Page of 0 allows everything. Texts are the limits of single texts, also on other items.
type BookLimit struct {
	Page  int
	Share float64
	Texts item.TextLimits
}

// UsualBooks is a limit that no client reaches by writing.
var UsualBooks = BookLimit{Page: 2560, Share: 0.98}

func (b BookLimit) allows(pages []string) bool {
	if b.Page == 0 {
		return true
	}
	allowed, more, bytes := 0.0, float64(b.Page), 0
	for _, page := range pages {
		if len(page) > b.Page {
			return false
		}
		allowed, more, bytes = allowed+more, more*b.Share, bytes+len(page)
	}
	return float64(bytes) <= allowed
}

// Write puts the text of a player into a book in its hotbar or its other hand. ask may change the new book or refuse it; it may be nil.
func (s *Screen) Write(m in.BookText, author string, ask func(old, now item.Stack) (item.Stack, bool)) {
	c, slot := s.book.Items, int(m.Slot)
	if s.player.Spectator() || slot != inventory.Offhand && (slot < 0 || slot >= inventory.HotbarSize) {
		return
	}
	book := s.Inv.Get(slot)
	if s.writing > 0 || !c.Has(book, c.Types.WritableBookContent) || !s.Books.allows(m.Pages) {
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
		put(c.With(book, c.Types.WritableBookContent, s.Books.Texts.ShortBook(content)))
		return
	}
	content.Put("title", raw(m.Title)).Put("author", author).PutBool("resolved", true)
	signed := c.Transmute(c.Without(book, c.Types.WritableBookContent), c.Item("minecraft:written_book"), book.Count)
	put(c.With(signed, c.Types.WrittenBookContent, s.Books.Texts.ShortBook(content)))
}

func raw(text string) *nbt.Compound { return nbt.NewCompound().Put("raw", text) }
