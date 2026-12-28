package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
)

func TestPlain(t *testing.T) {
	p := newTest(t)
	v := inventory.New(p.book.Items, 3)
	v.Set(1, p.of("stone", 5))
	p.open(p.Plain("minecraft:anvil", Station{}, v))
	if got := p.Window().Kind; got != "minecraft:anvil" {
		t.Errorf("the menu is %s", got)
	}
	p.click(1, 0, in.ClickMode(inventory.QuickMove))
	if !v.Get(1).Empty() || p.Inv.Get(8) != p.of("stone", 5) {
		t.Errorf("slot 1 holds %v, the hotbar %v", v.Get(1), p.Inv.Get(8))
	}
	p.check("after a move")
}
