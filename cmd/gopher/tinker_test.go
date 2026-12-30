package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestTinker uses the recipes of a plugin that ask for more than the names of items.
func TestTinker(t *testing.T) { eachVersion(t, testTinker) }

func testTinker(t *testing.T, k *kit) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "tinker.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin with the recipes is not built")
	}
	own := *k
	own.args = hostOptions
	k = &own
	r := k.start(t, k.pluginFolder(t, "difficulty=peaceful\n", jar))
	for _, line := range []string{"transmute=true", "smithing=true", "trim=true", "cutting=true", "twice=refused"} {
		if !strings.Contains(r.output(), "CHECK "+line) {
			t.Errorf("the plugin did not say %s", line)
		}
	}
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.command("fill 0 199 0 15 199 15 minecraft:stone")
	r.command("minecraft:tp Alice 8 200 8")
	alice.until("the ground", func() bool { return alice.feet() == geom.BlockPos{X: 8, Y: 200, Z: 8} })
	alice.runs("tinker")
	r.says("CHECK counts=true true")
	r.says("CHECK kinds=TransmuteRecipe true minecraft:coast")
	r.says("CHECK gild=tinker:gild GOLDEN_SWORD true")
	r.says("CHECK rocket=true")
	r.says("CHECK gone=true false")
	r.says("CHECK taken=null 0")
	alice.until("her things", func() bool { return alice.carries("minecraft:iron_sword") == 1 })
	gets := func(what string) {
		t.Helper()
		r.command("minecraft:give Alice minecraft:" + what)
		alice.until(what, func() bool { return alice.carries(key.MC(what)) == 1 })
	}
	moves := func(name key.Key) {
		t.Helper()
		alice.until(string(name), func() bool { return alice.slotOf(name) >= 0 })
		alice.must("move "+string(name), alice.Click(alice.slotOf(name), 0, client.QuickMove))
	}
	puts := func(from key.Key, to int) {
		t.Helper()
		alice.must("take "+string(from), alice.Click(alice.slotOf(from), 0, client.Pickup))
		alice.must("put it down", alice.Click(to, 0, client.Pickup))
	}
	opens := func(x int32, name string) {
		t.Helper()
		p := geom.BlockPos{X: x, Y: 200, Z: 10}
		r.command(fmt.Sprintf("setblock %d 200 10 minecraft:%s", x, name))
		alice.seesBlock(p, key.MC(name))
		alice.must("open "+name, alice.Open(soon(t), p, geom.Up))
	}

	gets("gold_ingot")
	puts("minecraft:iron_sword", 1)
	puts("minecraft:gold_ingot", 2)
	alice.must("craft", alice.Click(0, 0, client.QuickMove))
	r.says("CHECK craft=TransmuteRecipe MOVE_TO_OTHER_INVENTORY GOLDEN_SWORD")
	alice.until("a golden sword", func() bool { return alice.carries("minecraft:golden_sword") == 1 })

	gets("diamond")
	opens(6, "smithing_table")
	puts("minecraft:stick", 1)
	puts("minecraft:diamond", 2)
	alice.must("forge", alice.Click(3, 0, client.QuickMove))
	alice.until("a wand", func() bool { return alice.carries("minecraft:blaze_rod") == 1 })
	alice.must("close", alice.CloseWindow())

	opens(7, "stonecutter")
	moves("minecraft:stone")
	alice.must("choose the last one", alice.Choose(int32(cuttingsOf(t, k, "minecraft:stone"))))
	alice.must("cut", alice.Click(1, 0, client.QuickMove))
	alice.until("an emerald", func() bool { return alice.carries("minecraft:emerald") == 1 })
	alice.must("close", alice.CloseWindow())

	gets("glass_bottle")
	gets("blaze_powder")
	opens(9, "brewing_stand")
	puts("minecraft:glass_bottle", 0)
	puts("minecraft:blaze_powder", 4)
	puts("minecraft:sugar", 3)
	r.command("tick sprint 500")
	alice.until("a tonic", func() bool {
		return alice.Slots()[0].Item == int32(k.data.ID("minecraft:item", "minecraft:honey_bottle"))
	})
	alice.must("close", alice.CloseWindow())

	chest := geom.BlockPos{X: 10, Y: 200, Z: 10}
	r.command(`setblock 10 200 10 minecraft:chest{lock:{items:"minecraft:gold_ingot",components:{"minecraft:custom_name":"Key"}}}`)
	alice.seesBlock(chest, "minecraft:chest")
	r.command("item replace entity Alice weapon.mainhand with minecraft:dirt")
	alice.until("dirt", func() bool { return alice.carries("minecraft:dirt") == 1 })
	alice.must("try", alice.Press(soon(t), chest, geom.Up))
	r.says("CHECK lock=true DIRT DEFAULT")
	alice.hears("container.isLocked")
	r.command("item replace entity Alice weapon.mainhand with minecraft:stick")
	alice.until("a stick", func() bool { return alice.carries("minecraft:stick") > 0 })
	alice.must("try", alice.Press(soon(t), chest, geom.Up))
	alice.hears("No sticks here")
	r.command("item replace entity Alice weapon.mainhand with minecraft:diamond")
	alice.until("a diamond", func() bool { return alice.carries("minecraft:diamond") == 1 })
	r.command("data get entity Alice SelectedItem")
	alice.must("open the chest", alice.Open(soon(t), chest, geom.Up))
	r.says("CHECK lock=true DIAMOND DEFAULT")
	r.command("stop")
	r.wantEnd(exitOK)
}

// cuttingsOf counts what a stonecutter of the game makes of an item.
func cuttingsOf(t *testing.T, k *kit, name string) (n int) {
	t.Helper()
	for _, path := range k.data.List("data/minecraft/recipe/") {
		doc, _ := k.data.File(path)
		var r struct {
			Type       string
			Ingredient any
		}
		if err := json.Unmarshal(doc, &r); err != nil {
			t.Fatal(err)
		}
		if r.Type == "minecraft:stonecutting" && r.Ingredient == name {
			n++
		}
	}
	return n
}
