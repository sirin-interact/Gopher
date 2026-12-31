package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const pagePulse = 2 // ticks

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

// runLectern gives a short signal after a page was turned. Pages turned while it lasts give no other one.
func runLectern(l *level, p pos, s state, e blockEntity) {
	if d := l.peek(p); d != nil && l.b.table.Is(s, block.HasBook) && d.Machine.Working() == 0 { // somebody took the book
		l.noiseAt(noise.BlockChange, p, nil, s)
	}
	if !l.work(p, s, e).Power {
		return
	}
	if s = l.get(p); l.entity(p) != e {
		return
	}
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
