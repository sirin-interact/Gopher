package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const (
	pagePulse = 2 // ticks
	// Where the book falls out, from the middle of the block.
	bookFront = 0.25
	bookUp    = 0.5
)

func useLecternWith(l *level, p pos, s state, c *Click) result {
	d := l.peek(p)
	if d == nil || d.Machine == nil || d.Machine.Working() != 0 {
		return passed
	}
	slot, used := []Port{{Inventory: d.Inventory}}, c.Stack.WithCount(1)
	book := used
	if empty(book) || !l.b.data.Tagged("minecraft:item", "minecraft:lectern_books", book.Item) || !l.roomFor(slot, book) {
		return passed
	}
	if !l.b.env.Listener.Storing(c.By, l.place(p, s), &book) || empty(book) || l.peek(p) != d || !l.roomFor(slot, book) || !l.spend(c) {
		return refused
	}
	if item.Equal(book, used) { // the listener may have put another one into the hand
		book = c.Stack.WithCount(1)
	}
	if l.b.env.Books != nil {
		book = l.b.env.Books(l.place(p, s), book)
	}
	if !insert(slot, book) && !c.By.Creative() {
		c.By.Give(book)
	}
	l.sound(p, l.b.soundNamed("minecraft:item.book.put"), 1, 1, 0)
	l.noiseAt(noise.BlockChange, p, c.By.Body(), s)
	return done
}

// useLectern keeps a click on an empty lectern from placing a block at it.
func useLectern(l *level, p pos, s state, c *Click) result {
	if l.isVacant(p) {
		return refused
	}
	return openStorage(l, p, s, c)
}

// spillLectern drops the book in front of the lectern.
func spillLectern(l *level, p pos, s state, e blockEntity) {
	at, front := block.Middle(p), block.Toward(l.b.table.Facing(s))
	at.X, at.Y, at.Z = at.X+front.X*bookFront, at.Y+bookUp, at.Z+front.Z*bookFront
	l.clear(p, e, func(book item.Stack) { l.throw(at, book) })
}

// Reader is the machine of a lectern.
type Reader interface {
	Machine
	// Paged reports whether a page was turned since it was asked last.
	Paged() bool
	// Readable reports whether there is a book.
	Readable() bool
}

// lecternMeasure measures what the block shows: also a book that is not there, and none that only lies in it.
func lecternMeasure(l *level, p pos, s state) int {
	if !l.b.table.Is(s, block.HasBook) {
		return 0
	}
	if d := l.peek(p); d != nil && d.Machine != nil && d.Machine.Working() == 0 {
		return fullPower - 1
	}
	return gauge(l, p, s)
}

// storedPage shows at once whether there is a book, and lets others hear of a page that was turned.
func storedPage(l *level, p pos, s state, _ int) {
	d := l.peek(p)
	if d == nil {
		return
	}
	m, ok := d.Machine.(Reader)
	if !ok {
		return
	}
	if m.Paged() {
		l.turned(p)
		return
	}
	defer l.b.acting(nil, p)() // sculk does not feel who it was
	had, has := l.b.table.Is(s, block.HasBook), m.Readable()
	if had && l.b.table.Is(s, block.Powered) {
		s = l.b.table.Put(s, block.Powered, false)
		defer aroundWithBelow(l, p, s)
	}
	if l.set(p, l.b.table.Put(s, block.HasBook, has), notify); had && !has {
		l.noiseAt(noise.BlockChange, p, nil, s)
	}
}

// turned gives a short signal because of a page. Pages turned while it lasts give no other one.
func (l *level) turned(p pos) {
	s := l.get(p)
	l.happen(p, "SOUND_PAGE_TURN", 0, 0)
	l.schedule(p, s, pagePulse) // also for a lectern that was put down with a signal
	if !l.b.table.Is(s, block.Powered) {
		l.showPage(p, s, true)
	}
}

func tickLectern(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Powered) {
		l.showPage(p, s, false)
	}
}

func (l *level) showPage(p pos, s state, on bool) {
	s = l.b.table.Put(s, block.Powered, on)
	l.set(p, s, notify)
	aroundWithBelow(l, p, s)
}
