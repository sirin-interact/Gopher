package container

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	// Buttons of a lectern. From firstPage on they are numbers of pages.
	pageBack  = 1
	pageOn    = 2
	takeBook  = 3
	firstPage = 100
)

// Lectern is the state of one lectern. Everybody who reads there sees the same page.
type Lectern struct {
	Slots *inventory.Inventory

	items       *item.Catalog
	book        item.Stack // that the numbers hold for
	rev         uint64     // of the slots when that was found out
	page, pages int32      // the page counts from 0
	turned      bool       // since the last tick
	paged       bool       // since Paged was asked
}

func NewLectern(c *item.Catalog) *Lectern {
	l := &Lectern{Slots: inventory.New(c, 1), items: c}
	l.Slots.Limit(1)
	return l
}

// LecternOf returns a lectern without a block, whose book is in the only slot of v.
func LecternOf(c *item.Catalog, v *inventory.Inventory) *Lectern { return &Lectern{Slots: v, items: c} }

// settle opens another book at its first page, whoever put it there.
func (l *Lectern) settle() {
	if rev := l.Slots.Rev(); rev != l.rev {
		l.rev = rev
		if now := l.Slots.Get(0); !item.Equal(now, l.book) {
			l.book, l.page, l.pages, l.turned = now, 0, l.count(now), false
		}
	}
}

// count returns the pages of a book, at least one, or 0 for anything else.
func (l *Lectern) count(book item.Stack) int32 {
	for _, t := range [...]registry.ID{l.items.Types.WrittenBookContent, l.items.Types.WritableBookContent} {
		if v, ok := l.items.Get(book, t); ok {
			content, _ := v.(*nbt.Compound)
			pages, _ := content.List("pages")
			return int32(max(pages.Len(), 1))
		}
	}
	if !book.Empty() && l.items.Tagged("minecraft:item", "minecraft:lectern_books", book.Item) { // one without a word, as /give makes it
		return 1
	}
	return 0
}

// Readable tells whether there is something that can be opened.
func (l *Lectern) Readable() bool {
	l.settle()
	return l.pages > 0
}

// HasBook is also true for a saved book that this version cannot read, so that no other one takes its place.
func (l *Lectern) HasBook() bool { return !l.Slots.Get(0).Empty() || l.Slots.Unread() }

func (l *Lectern) Page() int32 {
	l.settle()
	return l.page
}

// nearest returns the page that Turn opens.
func (l *Lectern) nearest(to int32) int32 {
	l.settle()
	return max(min(to, l.pages-1), 0)
}

// Turn opens the page nearest to the wanted one.
func (l *Lectern) Turn(to int32) {
	if to = l.nearest(to); to == l.page {
		return
	}
	l.page, l.turned, l.paged = to, true, true
	l.Slots.Set(0, l.book) // so that whoever watches the slots hears of the page
}

// Paged reports whether a page was turned since it was asked last, which whoever watches the slots may do for each one.
func (l *Lectern) Paged() (paged bool) {
	paged, l.paged = l.paged, false
	return paged
}

// Tick reports whether a page was turned since the last one.
func (l *Lectern) Tick() (turned bool) {
	l.settle()
	turned, l.turned = l.turned, false
	return turned
}

// Signal is what a comparator reads: how far the book is read.
func (l *Lectern) Signal() int {
	l.settle()
	switch {
	case !l.HasBook():
		return 0
	case l.pages == 0: // what is no book
		return fullSignal - 1
	case l.pages == 1:
		return fullSignal
	}
	return int(1 + (fullSignal-1)*l.page/(l.pages-1))
}

// Read takes the state out of saved.
func (l *Lectern) Read(saved *nbt.Compound) {
	readOne(l.Slots, saved, "Book")
	l.settle()
	if l.page = counter(saved, "Page", 0); l.pages > 0 {
		l.page = min(l.page, l.pages-1)
	}
	saved.Delete("Page")
}

// Write adds the saved state to into.
func (l *Lectern) Write(into *nbt.Compound) {
	if writeOne(l.Slots, into, "Book"); l.HasBook() {
		into.Put("Page", l.Page())
	}
}

// Book returns the lectern that the window shows, or nil.
func (w *Window) Book() *Lectern { return w.lectern }

// Lectern returns the window of a lectern. The book stays while may is false.
func (s *Screen) Lectern(st Station, l *Lectern, may func() bool) *Window {
	valid := st.Valid
	st.Valid = func() bool { return l.Readable() && (valid == nil || valid()) }
	w := newWindow(s, "lectern", st)
	w.lectern = l
	w.add(inventory.Slot{Inv: l.Slots, Accept: nothing, Locked: always})
	turn := func(to int32) {
		if to = l.nearest(to); to != l.Page() && (s.listener == nil || s.listener.Turning(w, l.Page(), &to)) {
			l.Turn(to)
		}
	}
	w.button = func(n int32) {
		switch {
		case n == pageBack:
			turn(l.Page() - 1)
		case n == pageOn:
			turn(l.Page() + 1)
		case n == takeBook && may() && (s.listener == nil || s.listener.Removing(w)):
			s.Give(l.Slots.Take(0, 1))
		case n >= firstPage:
			turn(n - firstPage)
		}
	}
	w.props = func(p *properties) { p.add(int16(min(l.Page(), math.MaxInt16))) }
	return w
}
