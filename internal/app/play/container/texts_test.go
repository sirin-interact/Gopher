package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestPlayersCannotMakeLongTexts(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) {
		p.Screen.Books.Texts = item.TextLimits{Author: 4, Page: 5, Title: 3, Name: 6, Line: 2}
		is := func(what string, got, want item.Stack) {
			t.Helper()
			if !item.Equal(got, want) {
				t.Errorf("%s %s: %s, want %s", d.Version.Name, what, nbt.Format(p.c.Encode(got)), nbt.Format(p.c.Encode(want)))
			}
		}
		named := func(name string) item.Stack { return p.with(p.of("stone", 1), p.c.Types.CustomName, name) }

		p.creative = true
		for range 2 { // the client shows the long name again
			p.Screen.Creative(in.CreativeSlot{Slot: 36, Item: named("Excalibur")})
			is("the item of a creative player", p.Inv.Get(0), named("Excali"))
			p.sent = nil
			p.Sync()
			if len(p.sent) == 0 {
				t.Errorf("%s: the client does not hear that the name is shorter", d.Version.Name)
			}
		}
		p.Screen.Creative(in.CreativeSlot{Slot: -1, Item: named("Excalibur")})
		if len(p.dropped) != 1 {
			t.Fatalf("%s: %d items were thrown", d.Version.Name, len(p.dropped))
		}
		is("a thrown item", p.dropped[0], named("Excali"))
		p.creative = false

		text := func(s string) *nbt.Compound { return compound("raw", s) }
		blank := p.with(p.of("writable_book", 1), p.c.Types.Lore, nbt.NewList(nbt.String, "a line of a plugin"))
		p.Inv.Set(3, blank)
		p.Write(in.BookText{Slot: 3, Pages: []string{"123456", "x"}}, "Alice", func(_, now item.Stack) (item.Stack, bool) {
			is("the draft that plugins see", now, p.with(blank, p.c.Types.WritableBookContent, compound("pages", nbt.NewList(nbt.CompoundKind, text("12345"), text("x")))))
			return now, true
		})
		for range writeWait {
			p.Sync()
		}
		p.Write(in.BookText{Slot: 3, Pages: []string{"123456"}, Title: "Title", Signed: true}, "Alice", nil)
		is("a signed book", p.Inv.Get(3), p.with(p.c.Transmute(blank, p.c.Item("minecraft:written_book"), 1), p.c.Types.WrittenBookContent,
			compound("pages", nbt.NewList(nbt.CompoundKind, text("12345")), "title", text("Tit"), "author", "Alic", "resolved", int8(1))))

		p.levels = 5
		p.open(p.Anvil(Station{}))
		p.put(0, p.of("stone", 1))
		p.Rename(in.Rename{Name: "Excali"})
		p.Sync()
		p.sent = nil
		p.Rename(in.Rename{Name: "Excalibur"})
		p.Sync()
		is("a name of an anvil", p.at(2), named("Excali"))
		if len(p.sent) == 0 {
			t.Errorf("%s: the client goes on showing a longer name in the anvil", d.Version.Name)
		}
		if name := p.Window().Name(); name != "Excali" {
			t.Errorf("%s: plugins see the name %q", d.Version.Name, name)
		}

		// A plugin may have given a longer name.
		sword := p.with(p.c.WithDamage(p.of("iron_sword", 1), 200), p.c.Types.CustomName, "Excalibur")
		p.put(0, sword)
		p.Sync()
		is("a sword that keeps its name", p.at(2), item.Stack{})
		p.put(1, p.of("iron_ingot", 4))
		p.Sync()
		is("a repaired sword", p.at(2), p.with(p.c.WithDamage(sword, 0), p.c.Types.RepairCost, int32(1)))
		p.put(0, p.of("iron_sword", 1))
		p.put(1, item.Stack{})
		p.Sync()
		is("another sword", p.at(2), p.with(p.of("iron_sword", 1), p.c.Types.CustomName, "Excali"))
		p.leave()
	})
}
