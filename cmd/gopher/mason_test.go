package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestStructuresAndDatapacks lets operators, a plugin and datapacks build, reload and watch.
func TestStructuresAndDatapacks(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testMason(t, version) })
	}
}

// write makes files below a folder, with everything above them.
func write(t *testing.T, folder string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		err := os.MkdirAll(filepath.Dir(path), 0o755)
		if err == nil {
			err = os.WriteFile(path, []byte(text), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

const anyPack = `{"pack":{"description":"","min_format":[1,0],"max_format":[999,0],"pack_format":94,"supported_formats":[1,999]}}`

func testMason(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	mason := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "mason.jar")
	if _, err := os.Stat(mason); err != nil {
		t.Skip("the plugin that builds is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "level-type=flat\ndifficulty=peaceful\nspawn-protection=0\ngenerate-structures=false\n", mason)
	packs := filepath.Join(dir, "world", "datapacks")
	write(t, packs, map[string]string{
		"one/pack.mcmeta": anyPack, "one/data/a/tags/block/soft.json": `{"values":["minecraft:dirt"]}`, "one/data/a/function/say.mcfunction": "say one",
		"one/data/minecraft/tags/function/load.json": `{"values":["a:load"]}`, "one/data/a/function/load.mcfunction": "say loaded one",
		"one/data/a/advancement/first.json": `{"criteria":{"x":{"trigger":"minecraft:impossible"}},"rewards":{"function":"a:say"}}`,
	})
	r := k.start(t, dir)
	x := &eavesdropper{running: r, alice: r.join(client.Options{Name: "Alice"})}
	x.alice.must("arrive", x.alice.Ready(soon(t)))
	const ground = -60
	x.alice.until("ground", func() bool { return x.alice.Position().Y == ground })
	x.spot = x.alice.feet()
	x.order("gamerule minecraft:spawn_mobs false")
	x.says("loaded one")
	x.command("mason about")
	x.hears("[Mason] tag [DIRT], recipe false, own true, feats [x][mine], packs [vanilla, file/one]")
	x.order("advancement grant Alice only a:first")
	x.says("[Alice] one")

	// A plugin and the game share their structures.
	at := func(dx, dy, dz int32) string { p := x.at(dx, dy, dz); return fmt.Sprintf("%d %d %d", p.X, p.Y, p.Z) }
	test := func(where, block, word string) {
		t.Helper()
		x.order("execute if block %s minecraft:%s run say %s", where, block, word)
		x.says(word)
	}
	x.order("setblock %s minecraft:oak_stairs[facing=north]", at(2, 0, 2))
	x.order("setblock %s minecraft:barrel{Items:[{Slot:0b,id:\"minecraft:diamond\",count:5}]}", at(3, 0, 2))
	x.order("summon cow %s {NoAI:1b}", at(2, 1, 3))
	folder := map[string]string{"1.21.11": "structures"}[version]
	if folder == "" {
		folder = "structure"
	}
	x.command("mason copy test:hut " + at(2, 0, 2) + " " + at(3, 1, 3))
	x.hears("[Mason] copied 8 blocks and 1 entities to " + folder)
	x.order("place template test:hut %s", at(-6, 0, 2))
	x.says(`Loaded template "test:hut"`)
	test(at(-6, 0, 2), "oak_stairs[facing=north]", "the plugin has saved stairs")
	test(at(-5, 0, 2), "barrel{Items:[{count:5}]}", "and a barrel")
	x.order("setblock %s minecraft:structure_block[mode=save]{name:\"test:tower\",mode:\"SAVE\",posX:1,posY:0,posZ:0,sizeX:2,sizeY:1,sizeZ:1}", at(1, 0, 2))
	x.order("setblock %s minecraft:redstone_block", at(1, 0, 1))
	x.command("mason place test:tower " + at(6, 0, 2))
	x.hears("[Mason] placed test:tower of 2.0,1.0,1.0")
	test(at(6, 0, 2), "oak_stairs[facing=east]", "the plugin has turned stairs")
	x.command("mason place minecraft:igloo/top " + at(20, 0, 20))
	x.hears("[Mason] placed minecraft:igloo/top of 7.0,5.0,8.0")
	x.command("mason place test:nothing 0 0 0")
	x.hears("[Mason] no test:nothing")

	// What a plugin changes is there at once, and with physics it is the same whether somebody listens or not.
	x.command("mason mix " + at(-16, 16, -24))
	x.hears("[Mason] mixed, 0 lost, 0 unlike")
	x.command("mason await " + at(4, 2, 8))
	x.order("setblock %s minecraft:redstone_wire", at(8, 0, 8))
	x.order("setblock %s minecraft:redstone_block", at(9, 0, 8))
	test(at(4, 2, 8), "stone", "a current lets the plugin build")
	test(at(3, 2, 8), "oak_fence[east=true]", "and its fence holds on to the stone")

	// A file of 1.20 has a name that nobody knows any more.
	cell := func(x int32) *nbt.Compound {
		return nbt.NewCompound().Put("pos", nbt.NewList(nbt.Int, x, int32(0), int32(0))).Put("state", x)
	}
	old, err := structure.Pack(nbt.NewCompound().Put("DataVersion", int32(3463)).Put("size", nbt.NewList(nbt.Int, int32(2), int32(1), int32(1))).
		Put("palette", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("Name", "minecraft:grass"), nbt.NewCompound().Put("Name", "minecraft:stone"))).
		Put("blocks", nbt.NewList(nbt.CompoundKind, cell(0), cell(1))).Put("entities", nbt.NewList(nbt.CompoundKind)))
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"old.nbt": string(old)})
	x.command("mason file old.nbt " + at(10, 0, 2))
	x.says("[Mason] read [short_grass, stone]")
	test(at(11, 0, 2), "stone", "the old file has its stone")

	// Everything of a datapack changes while everybody goes on, and a damaged one changes nothing.
	write(t, packs, map[string]string{
		"one/data/a/function/say.mcfunction": "say two", "one/data/a/function/load.mcfunction": "say loaded two", "one/data/a/tags/block/soft.json": `{"values":["minecraft:stone"]}`,
		"one/data/a/advancement/first.json": `{"criteria":{"y":{"trigger":"minecraft:impossible"}}}`,
		"one/data/a/recipe/gem.json":        `{"type":"minecraft:crafting_shapeless","ingredients":["minecraft:dirt"],"result":{"id":"minecraft:diamond"}}`,
	})
	x.order("reload")
	x.says("loaded two")
	x.hears("[Mason] hears of a reload by COMMAND")
	x.order("function a:say")
	x.says("two")
	x.command("mason about")
	x.hears("[Mason] tag [STONE], recipe true, own true, feats [y][mine], packs [vanilla, file/one]")
	write(t, packs, map[string]string{"two/pack.mcmeta": "damaged", "one/data/a/function/say.mcfunction": "say three"})
	x.order("reload")
	x.says("The datapack file/two stays out: pack.mcmeta")
	x.says("were read again")
	write(t, packs, map[string]string{"one/pack.mcmeta": "damaged", "one/data/a/function/say.mcfunction": "say four"})
	x.order("reload")
	x.says("Reload failed; keeping old data")
	x.says("file/one: pack.mcmeta")
	x.order("function a:say")
	x.says("three")
	write(t, packs, map[string]string{"one/pack.mcmeta": anyPack, "two/pack.mcmeta": anyPack, "two/data/b/function/new.mcfunction": "say new"})
	x.command("mason reload")
	x.hears("[Mason] hears of a reload by PLUGIN", "[Mason] reloaded")
	x.order("function b:new")
	x.says("new")
	x.order(`datapack disable "file/two"`)
	x.says("were read again")
	x.command("mason about")
	x.hears("[Mason] tag [STONE], recipe true, own true, feats [y][mine], packs [vanilla, file/one]")

	// A spectator.
	x.returns()
	x.command("mason watch Alice cow")
	x.hears("[Mason] start PLAYER to COW", "[Mason] watches COW")
	x.command("mason watch Alice nobody")
	x.hears("[Mason] stop COW", "[Mason] watches null")
	x.command("mason refuse")
	x.command("mason watch Alice cow")
	x.hears("[Mason] refuses true")
	x.order("spectate @e[type=cow,limit=1] Alice")
	x.order("execute as Alice at Alice run say Alice is still here")
	x.says("Alice is still here")
	if n := strings.Count(x.output(), "[Mason] watches null"); n != 2 {
		t.Errorf("a plugin could not refuse, %d times nobody is watched", n)
	}
	x.order("save-all")
	x.says("Saved the game")
	r.stop()

	r = k.start(t, dir)
	r.command("minecraft:datapack list")
	r.says("There are 2 data pack(s) enabled: [vanilla (built-in)], [file/one (world)]")
	r.says("data pack(s) available: [file/two (world)]") // and the experiments of the game
	r.stop()
}

// TestFeaturesAndStructures has the generator of the game put things into a world that goes on meanwhile.
func TestFeaturesAndStructures(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testFeatures(t, endToEnd(t, version)) })
	}
}

func testFeatures(t *testing.T, k *kit) {
	dir := k.landFolder(t, "difficulty=peaceful\nspawn-protection=0\ngenerate-structures=true\n")
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	for z := 1600; z < 1760; z += 32 { // in parts, each holds the server up until its land is there
		r.command(fmt.Sprintf("forceload add 1600 %d 1760 %d", z, z+31))
		r.expect(regexp.MustCompile(`Marked 22 chunks`), patience)
	}
	r.command("forceload add 1600 1760 1760 1760")
	r.expect(regexp.MustCompile(`Marked 11 chunks`), patience)
	test := func(block, word string) {
		t.Helper()
		r.command("execute if block " + block + " run say " + word)
		r.says(word)
	}
	answer := regexp.MustCompile(`(?m)(Placed|Generated|Successfully filled|No blocks were filled).*|.*(Failed to|<--|failed|is not loaded).*`)
	run := func(line, want string) {
		t.Helper()
		for { // until the chunks are there
			r.command(line)
			said := r.expect(answer, 4*time.Minute)
			if strings.Contains(said, "is not loaded") && want != "is not loaded" {
				time.Sleep(time.Second)
				continue
			}
			if !strings.Contains(said, want) {
				t.Errorf("%s: %s", line, said)
			}
			return
		}
	}
	place := func(line, want string) {
		t.Helper()
		run("place "+line, want)
	}
	run("fill 1640 200 1640 1650 200 1650 minecraft:dirt", "Successfully filled")
	place("feature minecraft:oak 1645 201 1645", `Placed "minecraft:oak" at 1645, 201, 1645`)
	test("1645 201 1645 minecraft:oak_log", "the tree stands")
	place("structure minecraft:desert_pyramid 1680 64 1680", `Generated structure "minecraft:desert_pyramid" at 1680, 64, 1680`)
	place("jigsaw minecraft:village/plains/town_centers minecraft:bottom 3 1720 220 1720", "Generated jigsaw at 1720, 220, 1720")
	place("jigsaw minecraft:village/plains/town_centers minecraft:nothing 3 1720 260 1720", "Failed to generate jigsaw")
	place("structure minecraft:igloo 90000 64 90000", "is not loaded")
	place("feature minecraft:nonsense", "<--")
	r.stop()
}
