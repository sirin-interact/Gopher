package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// TestScholar lets a plugin grant advancements, show toasts, teach recipes, and hear what players do with books.
func TestScholar(t *testing.T) { eachVersion(t, testScholar) }

func testScholar(t *testing.T, k *kit) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "scholar.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin with the scholar is not built")
	}
	own := *k
	own.args = hostOptions
	k = &own
	dir := k.pluginFolder(t, "difficulty=peaceful\n", jar)
	r := k.start(t, dir)
	alice, bob := r.join(client.Options{Name: "Alice"}), r.join(client.Options{Name: "Bob"})
	r.command("op Alice")
	r.command("fill 0 199 0 15 199 15 minecraft:stone")
	r.command("minecraft:tp Alice 8 200 8")
	alice.until("the ground", func() bool { return alice.feet() == geom.BlockPos{X: 8, Y: 200, Z: 8} })
	works := func(part string) {
		t.Helper()
		alice.runs("scholar " + part)
		alice.hears(strings.Fields(part)[0] + " works")
	}
	at := func(x, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: 200, Z: z} }
	puts := func(p geom.BlockPos, what string) {
		t.Helper()
		name, _, _ := strings.Cut(what, "[")
		r.command(fmt.Sprintf("setblock %d %d %d minecraft:%s", p.X, p.Y, p.Z, what))
		alice.seesBlock(p, key.MC(name))
	}
	gets := func(what string) {
		t.Helper()
		r.command("clear Alice")
		alice.until("empty pockets", func() bool {
			return !slices.ContainsFunc(alice.Slots(), func(s layout.Stack) bool { return s.Count > 0 })
		})
		r.command("give Alice minecraft:" + what)
		name, _, _ := strings.Cut(what, " ")
		alice.until(what, func() bool { return alice.carries(key.MC(name)) > 0 })
	}

	works("advancements")
	r.expect(regexp.MustCompile(`(?s)done minecraft:story/mine_stone true.*Bravo Alice for |Bravo Alice for .*done minecraft:story/mine_stone true`), patience)
	bob.hears("advancements.story.mine_stone.title")
	works("toast")
	toast := func(list []string) bool {
		return slices.ContainsFunc(list, func(name string) bool { return strings.HasPrefix(name, "scholar:toast_") })
	}
	alice.until("a toast", func() bool { _, popped := alice.Advancements(); return toast(popped) })
	alice.hears("toast over")
	alice.until("the end of the toast", func() bool { known, _ := alice.Advancements(); return !toast(known) })
	if known, popped := bob.Advancements(); toast(known) || toast(popped) {
		t.Error("Bob saw the toast of Alice")
	}

	works("recipes")
	stick := alice.Recipe() // the bot only knows the first one of a message
	r.command("recipe take Alice scholar:ruby")
	r.command("recipe give Alice scholar:ruby")
	alice.until("the recipe of the plugin", func() bool { return alice.Recipe() != stick })
	ruby := alice.Recipe()
	gets("dirt 5")
	alice.must("open the recipe book", alice.OpenRecipes(0, true, false))
	r.says("configured CRAFTING true false")
	alice.must("choose a recipe", alice.PlaceRecipe(ruby, false))
	r.says("clicked scholar:ruby false")
	r.says("chosen EMERALD true")
	alice.until("a full grid", func() bool { s := alice.Slots(); return s[0].Count == 2 && s[1].Count == 5 })
	alice.must("make rubies", alice.Click(0, 0, client.QuickMove))
	alice.until("rubies", func() bool { return alice.carries("minecraft:emerald") == 10 })

	puts(at(4, 4), "crafter[orientation=north_up]")
	for i, refused := range []bool{true, false} {
		if refused {
			works("refuse crafter")
		} else {
			works("allow")
		}
		r.command("data merge block 4 200 4 {Items:[{Slot:0b,id:\"minecraft:oak_planks\",count:2},{Slot:3b,id:\"minecraft:oak_planks\",count:2}]}")
		puts(at(4, 5), "redstone_block")
		r.says("crafter minecraft:stick ItemStack{STICK x 4}")
		puts(at(4, 5), "air")
		r.command("data get block 4 200 4 Items[0].count")
		r.says(fmt.Sprintf("data: %d", 2-i))
	}
	r.command("tp @e[type=item] Alice")
	alice.until("gold", func() bool { r.command("tp @e[type=item] Alice"); return alice.carries("minecraft:gold_ingot") == 3 })

	gets("writable_book")
	works("refuse book")
	alice.must("write", alice.Draft(0, "a secret"))
	r.says("book 0 0 [a secret] false")
	works("allow")
	time.Sleep(1500 * time.Millisecond) // a book is only written once a second
	alice.must("write", alice.Draft(0, "first"))
	r.says("book 0 0 [first] false")
	time.Sleep(1500 * time.Millisecond) // a book is only written once a second
	alice.must("sign", alice.Sign(0, "Mine", "first", "second"))
	r.says("book 0 2 [first, second] true")
	alice.until("a signed book", func() bool { return alice.carries("minecraft:written_book") == 1 })
	r.command("data get entity Alice Inventory[0].components.minecraft:written_book_content")
	content := r.says("following entity data")
	for _, part := range []string{"Better", "first", "second", "and more"} {
		if !strings.Contains(content, part) {
			t.Errorf("%s is missing in %s", part, content)
		}
	}
	if strings.Contains(content, "secret") {
		t.Error("the refused text is in the book")
	}

	desk := at(10, 8)
	puts(desk, "lectern")
	alice.holdsUp("minecraft:written_book")
	works("refuse insert")
	alice.must("put it on the lectern", alice.Press(soon(t), desk, geom.Up))
	r.says("inserted WRITTEN_BOOK LECTERN")
	works("allow")
	if alice.carries("minecraft:written_book") != 1 {
		t.Error("the book is gone although the plugin refused")
	}
	alice.must("put it on the lectern", alice.Press(soon(t), desk, geom.Up))
	alice.until("an empty hand", func() bool { return alice.carries("minecraft:written_book") == 0 })
	alice.must("read", alice.Open(soon(t), desk, geom.Up))
	alice.must("turn the page", alice.Choose(2))
	r.says("turned RIGHT 0 1 WRITTEN_BOOK")
	alice.must("turn the page", alice.Choose(2))
	r.says("turned RIGHT 1 2 WRITTEN_BOOK")
	alice.must("turn the page back", alice.Choose(1))
	r.says("turned LEFT 4 3 WRITTEN_BOOK")
	works("refuse take")
	alice.must("take the book", alice.Choose(3))
	r.says("taken WRITTEN_BOOK 3")
	works("allow")
	alice.must("take the book", alice.Choose(3))
	alice.until("the book", func() bool { return alice.carries("minecraft:written_book") == 1 })

	works("lectern")
	alice.must("turn the page", alice.Choose(2))
	r.says("turned RIGHT 1 2 WRITTEN_BOOK")
	alice.must("close", alice.CloseWindow())
	works("reading")
	alice.must("turn the page", alice.Choose(2))
	if k.version >= "26.3" { // before that, every lectern of an event had a block
		r.says("turned RIGHT 1 2 WRITTEN_BOOK")
	}
	alice.must("take the book", alice.Choose(3))
	alice.until("two books", func() bool { return alice.carries("minecraft:written_book") == 2 })
	r.stop()
	if regexp.MustCompile(`\[missing\]|Could not pass event|Exception`).MatchString(r.output()) {
		t.Error("the plugin called something that is missing, or an event failed")
	}

	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	alice.until("the recipe of the plugin", func() bool { return alice.Recipe() >= 0 })
	files, err := filepath.Glob(filepath.Join(dir, "world", "players", "advancements", "*.json"))
	if len(files) == 0 {
		files, err = filepath.Glob(filepath.Join(dir, "world", "advancements", "*.json"))
	}
	if err != nil || len(files) != 2 {
		t.Fatalf("the files of advancements are %v, %v", files, err)
	}
	for _, name := range files {
		if saved, err := os.ReadFile(name); err != nil || strings.Contains(string(saved), "toast_") {
			t.Errorf("%s: %s, %v", name, saved, err)
		}
	}
	r.stop()
}
