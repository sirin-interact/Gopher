package container

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestLectern(t *testing.T) {
	p, q := newTest(t), newTest(t)
	l := NewLectern(p.c)
	l.Slots.Set(0, p.book3())
	allowed := false
	p.open(p.Lectern(Station{}, l, func() bool { return allowed }))
	q.open(q.Lectern(Station{}, l, func() bool { return true }))
	press := func(p *tester, n int32) {
		p.Button(in.ContainerButton{Container: p.Window().ID(), Button: n})
		p.Sync()
		p.check("button")
	}
	for i, c := range []struct {
		button, page int32
		signal       int
	}{{1, 0, 1}, {2, 1, 8}, {2, 2, 15}, {2, 2, 15}, {100, 0, 1}, {101, 1, 8}, {300, 2, 15}, {0, 2, 15}, {-3, 2, 15}, {1, 1, 8}} {
		if press(p, c.button); l.Page() != c.page || l.Signal() != c.signal || p.props[0] != int16(c.page) {
			t.Errorf("press %d: page %d, signal %d, the client shows %v", i, l.Page(), l.Signal(), p.props)
		}
	}
	if !l.Tick() || l.Tick() {
		t.Error("the page was not turned once")
	}
	saved := compound("Other", "x")
	l.Write(saved)
	if text := nbt.Format(saved); strings.Contains(text, "Slot") {
		t.Errorf("saved as %s", text)
	}
	again := NewLectern(p.c)
	if again.Read(saved); again.Page() != 1 || !item.Equal(again.Slots.Get(0), p.book3()) {
		t.Errorf("%s was read as page %d of %+v", nbt.Format(saved), again.Page(), again.Slots.Get(0))
	}
	for _, mode := range []in.ClickMode{in.Pickup, in.QuickMove, in.Swap, in.Throw} {
		p.click(0, 0, mode)
	}
	if press(p, takeBook); !l.HasBook() {
		t.Error("the book was taken without permission")
	}
	allowed = true
	press(p, takeBook)
	press(q, takeBook)
	if n := p.Inv.Get(0).Count + q.Inv.Get(0).Count; n != 1 || p.Window() != p.own || q.Window() != q.own {
		t.Errorf("%d books were taken", n)
	}
	if l.Write(saved); saved.Len() != 1 {
		t.Errorf("without a book %s is saved", nbt.Format(saved))
	}
}

func TestLecternOpensEveryBook(t *testing.T) {
	p := newTest(t)
	written, writable := p.c.Types.WrittenBookContent, p.c.Types.WritableBookContent
	pages := func(n int) *nbt.Compound {
		list := nbt.NewList(nbt.CompoundKind)
		for range n {
			list.Append(compound("raw", "a"))
		}
		return compound("pages", list)
	}
	l := NewLectern(p.c)
	for what, c := range map[string]struct {
		book     item.Stack
		readable bool
		signal   int
	}{
		"three pages":      {p.with(p.of("written_book", 1), written, pages(3)), true, 1},
		"one page":         {p.with(p.of("written_book", 1), written, pages(1)), true, 15},
		"no pages":         {p.with(p.of("written_book", 1), written, compound()), true, 15},
		"a book and quill": {p.with(p.of("book", 1), writable, pages(2)), true, 1},
		"no book":          {p.of("stone", 1), false, 14},
	} {
		l.Slots.Set(0, p.book3())
		l.Turn(2)
		l.Slots.Set(0, c.book)
		if l.Readable() != c.readable || l.Page() != 0 || l.Signal() != c.signal {
			t.Errorf("%s: readable %t, page %d, signal %d", what, l.Readable(), l.Page(), l.Signal())
		}
	}
	saved := compound()
	l.Slots.Set(0, p.book3())
	l.Write(saved)
	if l.Read(saved.Put("Page", int32(99))); l.Page() != 2 {
		t.Errorf("page 99 of 3 is page %d", l.Page())
	}
	p.open(p.Lectern(Station{}, l, always))
	l.Slots.Set(0, p.of("stone", 1)) // as a plugin does
	if p.Sync(); p.Window() != p.own {
		t.Error("the window stays open with a stone")
	}
}

// A written book without a word has one empty page.
func TestLecternOpensBareBooks(t *testing.T) {
	d := testData()
	itemtest.Tag(d, "item", "lectern_books", "written_book")
	p := newTester(t, newBook(t, d), nil)
	l := NewLectern(p.c)
	for name, signal := range map[string]int{"written_book": 15, "stone": 14} {
		if l.Slots.Set(0, p.of(name, 1)); l.Readable() != (signal == 15) || l.Signal() != signal {
			t.Errorf("%s: readable %t, signal %d", name, l.Readable(), l.Signal())
		}
	}
}

func TestAskedAtLectern(t *testing.T) {
	j := &judge{turning: func(old int32, page *int32) bool { return false }, removing: func() bool { return false }}
	p := newTester(t, newBook(t, testData()), j)
	l := LecternOf(p.c, inventory.New(p.c, 1)) // without a block
	l.Slots.Set(0, p.book3())
	p.open(p.Lectern(Station{}, l, always))
	press := func(n int32) {
		p.Button(in.ContainerButton{Container: p.Window().ID(), Button: n})
		p.Sync()
	}
	press(pageOn)
	if press(takeBook); l.Page() != 0 || !l.HasBook() {
		t.Error("the listener was not obeyed")
	}
	j.turning = func(old int32, page *int32) bool { *page = old + 2; return true }
	if press(pageOn); l.Page() != 2 || p.Window().Book() != l {
		t.Errorf("page %d", l.Page())
	}
	j.turning = func(int32, *int32) bool { t.Error("asked about the page that is open"); return true }
	press(firstPage + 7)
	j.removing = nil
	if press(takeBook); l.HasBook() || p.Inv.Get(0).Count != 1 {
		t.Error("the book was not taken")
	}
}
