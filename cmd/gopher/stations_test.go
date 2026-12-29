package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

func TestStations(t *testing.T) { eachVersion(t, testStations) }

func testStations(t *testing.T, k *kit) {
	dir := k.folder(t, "difficulty=peaceful\n")
	r := k.start(t, dir)
	recording := filepath.Join(t.TempDir(), "alice.capture")
	tape, err := capture.Create(recording, k.data.Version.Protocol)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tape.Close() })
	alice, bob := r.join(client.Options{Name: "Alice", Record: tape.Record}), r.join(client.Options{Name: "Bob"})
	r.command("fill 0 199 0 15 199 15 minecraft:stone")
	r.command("minecraft:tp @a 8 200 8")
	for _, b := range []bot{alice, bob} {
		b.until("the ground", func() bool { return b.feet() == geom.BlockPos{X: 8, Y: 200, Z: 8} })
	}
	closed := func(b bot) func() bool { return func() bool { return len(b.Slots()) == 46 } }
	at := func(x, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: 200, Z: z} }
	puts := func(p geom.BlockPos, name, more string) {
		t.Helper()
		r.command(fmt.Sprintf("setblock %d %d %d minecraft:%s%s", p.X, p.Y, p.Z, name, more))
		for _, b := range []bot{alice, bob} {
			b.seesBlock(p, key.MC(name))
		}
	}
	opens := func(p geom.BlockPos, list ...bot) {
		t.Helper()
		for _, b := range list {
			b.must("open", b.Open(soon(t), p, geom.Up))
		}
	}
	gets := func(b bot, name key.Key, count int32) {
		t.Helper()
		before := b.carries(name)
		r.command(fmt.Sprintf("give %s %s %d", b.Name(), name, count))
		b.until(string(name), func() bool { return b.carries(name) == before+count })
	}

	desk := at(10, 8)
	puts(desk, "lectern", "")
	gets(alice, "minecraft:writable_book", 1)
	alice.must("sign the book", alice.Sign(0, "Mine", "a", "b", "c"))
	alice.until("a signed book", func() bool { return alice.carries("minecraft:written_book") == 1 })
	alice.holdsUp("minecraft:written_book")
	alice.must("put it on the lectern", alice.Press(soon(t), desk, geom.Up))
	alice.until("an empty hand", func() bool { return alice.carries("minecraft:written_book") == 0 })
	opens(desk, alice, bob)
	for _, page := range []int32{102, 1, 2, 2000000000, -5} {
		alice.must("turn a page", alice.Choose(page))
	}
	bob.must("take the book", bob.Choose(3))
	alice.must("take the book", alice.Choose(3))
	alice.until("the end of the windows", func() bool { return closed(alice)() && closed(bob)() })
	if n := alice.carries("minecraft:written_book") + bob.carries("minecraft:written_book"); n != 1 {
		t.Errorf("there are %d books", n)
	}

	crafter := at(10, 10)
	puts(crafter, "crafter", "[orientation=north_up]")
	gets(alice, "minecraft:oak_planks", 3)
	opens(crafter, alice, bob)
	alice.must("turn off a slot", alice.Toggle(0, false))
	alice.must("store planks", alice.Click(alice.slotOf("minecraft:oak_planks"), 0, client.QuickMove))
	bob.until("the planks", func() bool { s := bob.Slots(); return s[1].Count == 3 && s[0].Count == 0 && s[45].Count == 1 })
	bob.must("take what is only shown", bob.Click(45, 0, client.QuickMove))
	bob.must("take what is only shown", bob.Click(45, 1, client.Throw))
	puts(geom.BlockPos{X: 10, Y: 200, Z: 11}, "redstone_block", "")
	alice.until("a craft", func() bool { return alice.Slots()[1].Count == 2 })
	alice.must("close", alice.CloseWindow())
	r.command("setblock 10 200 10 minecraft:air destroy")
	bob.until("the end of the window", closed(bob))
	alice.until("everything", func() bool {
		r.command("tp @e[type=item] Alice")
		for i, name := range []key.Key{"minecraft:oak_planks", "minecraft:oak_button", "minecraft:crafter"} {
			if alice.carries(name)+bob.carries(name) != []int32{2, 1, 0}[i] {
				return false
			}
		}
		return true
	})

	box := at(6, 8)
	puts(box, "jukebox", "")
	gets(bob, "minecraft:music_disc_13", 1)
	bob.holdsUp("minecraft:music_disc_13")
	bob.must("play it", bob.Press(soon(t), box, geom.Up))
	bob.until("an empty hand", func() bool { return bob.carries("minecraft:music_disc_13") == 0 })
	alice.must("take it out", alice.Press(soon(t), box, geom.Up))
	bob.must("take it out", bob.Press(soon(t), box, geom.Up))
	alice.until("the disc", func() bool {
		r.command("tp @e[type=item] Alice")
		return alice.carries("minecraft:music_disc_13")+bob.carries("minecraft:music_disc_13") == 1
	})

	bench := at(6, 10)
	puts(bench, "crafting_table", "")
	r.command("clear @a")
	alice.until("empty pockets", func() bool { return alice.carries("minecraft:oak_planks") == 0 })
	r.command("recipe take Alice *")
	r.command("recipe give Alice minecraft:stick")
	r.says("Unlocked 1 recipe")
	gets(alice, "minecraft:oak_planks", 64)
	alice.until("a recipe", func() bool { return alice.Recipe() >= 0 })
	stick := alice.Recipe()
	opens(bench, alice)
	alice.must("place the recipe", alice.PlaceRecipe(stick, true))
	alice.until("a full grid", func() bool { s := alice.Slots(); return s[0].Count == 4 && s[1].Count == 32 && s[4].Count == 32 })
	alice.must("take sticks", alice.Click(0, 0, client.QuickMove))
	alice.until("128 sticks", func() bool { return alice.carries("minecraft:stick") == 128 && alice.Slots()[1].Count == 0 })
	for _, id := range []int32{-1, stick + 1, 1 << 30} {
		alice.must("place a recipe that it does not know", alice.PlaceRecipe(id, true))
	}
	alice.must("close", alice.CloseWindow())

	r.command("advancement revoke Alice everything")
	gets(alice, "minecraft:crafting_table", 1)
	gets(alice, "minecraft:cobblestone", 1)
	alice.hears("story.mine_stone.title")
	r.command("execute as @a[advancements={minecraft:story/mine_stone=true}] run say has it")
	alice.hears("has it")
	gets(alice, "minecraft:totem_of_undying", 1)
	alice.holdsUp("minecraft:totem_of_undying")
	for _, feat := range []struct{ title, lines string }{
		{"adventure.summon_iron_golem", "fill 7 201 4 9 201 4 iron_block; setblock 8 200 4 iron_block; setblock 8 202 4 carved_pumpkin"},
		{"adventure.totem_of_undying", "effect give Alice instant_damage 1 10"},
		{"nether.create_beacon", "fill 1 199 1 3 199 3 iron_block; setblock 2 200 2 beacon"},
		{"adventure.crafters_crafting_crafters", "setblock 10 200 11 air; setblock 10 200 10 crafter[orientation=north_up]{Items:[" +
			grid("iron_ingot", "iron_ingot", "iron_ingot", "iron_ingot", "crafting_table", "iron_ingot", "redstone", "dropper", "redstone") + "]}; setblock 10 200 11 redstone_block"},
	} {
		for line := range strings.SplitSeq(feat.lines, "; ") {
			r.command(line)
		}
		alice.hears(feat.title + ".title")
	}
	alice.Close()
	r.says("Alice left the game")
	r.stop()
	if err := tape.Close(); err != nil {
		t.Fatal(err)
	}
	k.showToGame(t, recording)

	files, err := filepath.Glob(filepath.Join(dir, "world", "*", "advancements", "*.json"))
	if len(files) == 0 {
		files, err = filepath.Glob(filepath.Join(dir, "world", "advancements", "*.json"))
	}
	if err != nil || len(files) != 2 {
		t.Fatalf("the files of advancements are %q", files)
	}
	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	r.command("execute as @a[advancements={minecraft:story/mine_stone=true}] run say still has it")
	alice.hears("still has it")
	r.stop()
	for _, name := range files {
		if err := os.WriteFile(name, []byte(`{"minecraft:story/root":{"criteria":{"crafting`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	alice.hears("story.mine_stone.title")
	if n := alice.carries("minecraft:stick"); n != 128 {
		t.Errorf("%d sticks are left", n)
	}
	r.stop()
}

// grid is what a crafter holds.
func grid(names ...string) string {
	for i, name := range names {
		names[i] = fmt.Sprintf(`{Slot:%db,id:"minecraft:%s",count:1}`, i, name)
	}
	return strings.Join(names, ",")
}
