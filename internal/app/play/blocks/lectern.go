package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const pagePulse = 2 // ticks

func useLecternWith(l *level, p pos, _ state, c *Click) result {
	d := l.peek(p)
	if d == nil || d.Machine == nil || d.Machine.Working() != 0 {
		return passed
	}
	book := Port{Inventory: d.Inventory, Takes: func(x item.Stack) bool { return l.b.data.Tagged("minecraft:item", "minecraft:lectern_books", x.Item) }}
	if !l.stow(c, []Port{book}) {
		return passed
	}
	l.sound(p, l.b.soundNamed("minecraft:item.book.put"), 1, 1, 0)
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
