package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func TestMountWindow(t *testing.T) {
	p := newTest(t)
	v, chest := inventory.New(p.c, 1), inventory.New(p.c, 15)
	is := func(name string) func(item.Stack) bool {
		return func(s item.Stack) bool { return s.Item == p.of(name, 1).Item }
	}
	p.open(p.Mount(Station{}, 300, chest, v, is("iron_helmet")))
	if count[*out.OpenScreen](p) != 0 {
		t.Error("the client opened a menu")
	}
	for _, m := range p.sent {
		if m, ok := m.(*out.MountScreen); ok && *m != (out.MountScreen{Container: p.Window().ID(), Columns: 5, Mount: 300}) {
			t.Errorf("shown %+v", m)
		}
	}
	p.Inv.Set(0, p.of("coal", 3))
	p.Inv.Set(1, p.of("iron_helmet", 2))
	p.Sync()
	hotbar := len(p.Window().Slots) - 9
	p.click(hotbar, 0, in.Pickup)
	p.click(0, 0, in.Pickup)
	p.expect("no coal on the head", 0, item.Stack{})
	p.click(hotbar, 0, in.Pickup)
	p.click(hotbar, 0, in.QuickMove)
	p.expect("coal in the bag", 1, p.of("coal", 3))
	p.click(hotbar+1, 0, in.QuickMove)
	p.expect("one helmet", 0, p.of("iron_helmet", 1))
	p.click(1, 0, in.QuickMove)
	p.expect("an empty bag", 1, item.Stack{})
	if n := p.Inv.Get(8).Count; n != 3 {
		t.Errorf("%d coal came back to the last slot", n)
	}
}
