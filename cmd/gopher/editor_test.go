package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// editorFolder is a server with a world editor and maybe more of GOPHER_PLUGINS, where nobody counts how plugins are used.
func editorFolder(t *testing.T, version, properties string, more ...string) (*kit, string) {
	t.Helper()
	k, jars := gateFolder(t, version)
	var files []string
	for _, name := range append([]string{"worldedit"}, more...) {
		file := filepath.Join(jars, name+".jar")
		if _, err := os.Stat(file); err != nil {
			t.Skipf("GOPHER_PLUGINS has no %s.jar", name)
		}
		files = append(files, file)
	}
	dir := k.pluginFolder(t, properties, files...)
	stats := filepath.Join(dir, "plugins", "bStats")
	if err := os.MkdirAll(stats, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stats, "config.yml"), []byte("enabled: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return k, dir
}

func (b bot) selects(from, to geom.BlockPos) {
	b.t.Helper()
	b.runs(fmt.Sprintf("/pos1 %d,%d,%d", from.X, from.Y, from.Z))
	b.hears("First position set")
	b.runs(fmt.Sprintf("/pos2 %d,%d,%d", to.X, to.Y, to.Z))
	b.hears("Second position set")
}

// state is what the bot sees at a place, with all properties.
func (b bot) state(p geom.BlockPos) string {
	s, ok := b.Block(p)
	if !ok {
		return "nothing"
	}
	return strings.TrimPrefix(string(b.k.data.AppendState(nil, s)), "minecraft:")
}

// takes brings a player to a place.
func (r *running) takes(b bot, to geom.BlockPos) {
	r.Helper()
	at := to.Foot()
	r.command(fmt.Sprintf("minecraft:tp %s %.1f %d %.1f", b.Name(), at.X, to.Y, at.Z))
	b.arrives(at)
}

func (b bot) seesState(p geom.BlockPos, want string) {
	b.t.Helper()
	b.until(fmt.Sprintf("%s at %v instead of %s", want, p, b.state(p)), func() bool { return b.state(p) == want })
}

func (b bot) seesBox(from, to geom.BlockPos, name key.Key) {
	b.t.Helper()
	missing := geom.BlockPos{}
	b.within(time.Minute, fmt.Sprintf("%s everywhere between %v and %v", name, from, to), func() bool {
		for y := from.Y; y <= to.Y; y++ {
			for z := from.Z; z <= to.Z; z++ {
				for x := from.X; x <= to.X; x++ {
					if missing = (geom.BlockPos{X: x, Y: y, Z: z}); b.block(missing) != name {
						return false
					}
				}
			}
		}
		return true
	})
}

// chestAt opens a chest and returns what is in its first slots.
func (b bot) chestAt(p geom.BlockPos) (inside []string) {
	b.t.Helper()
	b.must("open a chest", b.Open(soon(b.t), p, geom.Up))
	b.until("what is in the chest", func() bool {
		inside = nil
		slots := b.Slots()
		for _, s := range slots[:min(27, len(slots))] {
			if s.Count > 0 {
				inside = append(inside, fmt.Sprintf("%d %s", s.Count, b.k.data.Reg["minecraft:item"].Keys[s.Item]))
			}
		}
		return len(inside) > 0
	})
	b.must("close the chest", b.CloseWindow())
	return inside
}

func (b bot) wantChest(p geom.BlockPos, want string) {
	b.t.Helper()
	if got := strings.Join(b.chestAt(p), ", "); got != want {
		b.t.Errorf("the chest at %v holds %s, want %s", p, got, want)
	}
}

func (b bot) seesText(p geom.BlockPos, text string) {
	b.t.Helper()
	b.until(fmt.Sprintf("%q at %v", text, p), func() bool { return strings.Contains(b.Written(p), text) })
}

func TestEditor(t *testing.T) {
	withGate(t, func(t *testing.T, k *kit, _ string) { testEditor(t, k.version) })
}

func testEditor(t *testing.T, version string) {
	k, dir := editorFolder(t, version, "gamemode=creative\nspawn-monsters=false\nspawn-animals=false\n")
	e := &evening{running: k.start(t, dir)}
	e.begin()
	home := e.alice.feet()
	at := func(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: home.X + x, Y: home.Y + y, Z: home.Z + z} }
	edit := func(command, answer string) {
		t.Helper()
		e.alice.runs(command)
		e.alice.hears(answer)
	}
	stairs := "oak_stairs[facing=east,half=top,shape=straight,waterlogged=false]"

	e.alice.selects(at(3, 0, 3), at(6, 3, 6))
	edit("/set minecraft:stone", "64 blocks")
	e.alice.seesBox(at(3, 0, 3), at(6, 3, 6), "minecraft:stone")
	e.bob.seesBox(at(3, 0, 3), at(6, 3, 6), "minecraft:stone")
	edit("/replace stone oak_stairs[facing=east,half=top]", "64 blocks")
	e.alice.seesState(at(3, 0, 3), stairs)
	edit("/undo", "Undid 1")
	e.alice.seesBox(at(3, 0, 3), at(6, 3, 6), "minecraft:stone")
	edit("/redo", "Redid 1")
	e.alice.seesState(at(6, 3, 6), stairs)
	edit("/set air", "64 blocks")
	e.alice.seesBox(at(3, 0, 3), at(6, 3, 6), "minecraft:air")

	// A small house with things that have content, turned and set down somewhere else.
	place := func(p geom.BlockPos, what string) {
		e.command(fmt.Sprintf("minecraft:setblock %d %d %d %s", p.X, p.Y, p.Z, what))
	}
	place(at(3, 0, 3), `chest[facing=north]{Items:[{Slot:0b,id:"minecraft:diamond",count:5},{Slot:4b,id:"minecraft:stone",count:64}]}`)
	place(at(4, 0, 3), `oak_sign[rotation=0]{front_text:{messages:["Hello","there","",""]}}`)
	place(at(5, 0, 3), "oak_stairs[facing=east]")
	place(at(6, 1, 3), "stone")
	place(at(6, 1, 2), "wall_torch[facing=north]")
	e.alice.seesBlock(at(6, 1, 2), "minecraft:wall_torch")
	e.alice.seesText(at(4, 0, 3), "Hello")
	e.command(fmt.Sprintf("minecraft:summon armor_stand %d %d %d", at(5, 0, 5).X, home.Y, at(5, 0, 5).Z))
	e.alice.sees("minecraft:armor_stand")
	corner := e.alice.feet()
	e.alice.selects(at(3, 0, 2), at(6, 2, 6))
	edit("/copy -e", "entities affected")
	edit("/rotate 90", "rotated")
	edit("/paste -e", "pasted")
	turned := func(p geom.BlockPos) geom.BlockPos {
		x, z := p.X-corner.X, p.Z-corner.Z
		return geom.BlockPos{X: corner.X - z, Y: p.Y, Z: corner.Z + x}
	}
	chest, sign := turned(at(3, 0, 3)), turned(at(4, 0, 3))
	e.alice.seesState(chest, "chest[facing=east,type=single,waterlogged=false]")
	e.alice.seesState(turned(at(5, 0, 3)), "oak_stairs[facing=south,half=bottom,shape=straight,waterlogged=false]")
	e.alice.seesState(turned(at(6, 1, 2)), "wall_torch[facing=east]")
	e.alice.seesState(sign, "oak_sign[rotation=4,waterlogged=false]")
	e.alice.seesText(sign, "Hello")
	e.alice.wantChest(chest, "5 minecraft:diamond, 64 minecraft:stone")
	e.alice.until("two armor stands", func() bool { return len(e.alice.near("minecraft:armor_stand")) == 2 })
	edit("/undo", "Undid 1")
	e.alice.seesBlock(chest, "minecraft:air")
	e.alice.until("one armor stand", func() bool { return len(e.alice.near("minecraft:armor_stand")) == 1 })
	edit("/redo", "Redid 1")
	e.alice.seesText(sign, "Hello")
	e.alice.wantChest(chest, "5 minecraft:diamond, 64 minecraft:stone")
	edit("/schem save house", "saved")
	edit("/undo", "Undid 1")

	// Shapes, formulas, brushes and biomes.
	edit("/sphere glass 3", "blocks have been created")
	e.alice.seesBlock(geom.BlockPos{X: corner.X, Y: corner.Y + 3, Z: corner.Z}, "minecraft:glass")
	edit("/undo", "Undid 1")
	e.alice.selects(at(3, 0, 8), at(11, 8, 16))
	for deadline := time.Now().Add(startLimit); ; time.Sleep(100 * time.Millisecond) {
		names, _ := os.ReadFile(filepath.Join(dir, helperDir, "names.txt"))
		if bytes.Contains(names, []byte("minecraft:music_disc_wait")) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("nobody learns the names behind old numbers")
		}
	}
	edit("/generate oak_log[axis=x] x^2+y^2+z^2<1", "blocks have been created")
	if out := e.output(); strings.Contains(out, "reads something of an older version") {
		t.Error("everybody waited for the names behind old numbers")
	}
	e.alice.seesState(at(7, 4, 12), "oak_log[axis=x]")
	e.alice.seesBlock(at(3, 0, 8), "minecraft:air")
	edit("/set air", "blocks")
	edit("/setbiome minecraft:desert", "Biomes were changed")
	e.alice.must("take a stick", e.alice.Give(0, "minecraft:stick", 1))
	e.alice.must("hold it", e.alice.Hold(0))
	edit("brush sphere gold_block 1", "Sphere brush")
	e.alice.must("look down", e.alice.Aim(geom.Vec3{X: float64(at(3, 0, 3).X) + 0.5, Y: float64(home.Y) + 0.9, Z: float64(at(3, 0, 3).Z) + 0.5}, 0))
	e.alice.must("use the brush", e.alice.Use())
	e.alice.seesBlock(at(3, 1, 3), "minecraft:gold_block")

	// What builders do by hand.
	edit("/wand", "Left click: select pos #1")
	wand := -1
	e.alice.until("the wand", func() bool { // which may come after the answer
		wand = slices.IndexFunc(e.alice.Slots()[firstHotbar:firstHotbar+9], func(s layout.Stack) bool {
			return s.Count > 0 && k.data.Reg["minecraft:item"].Keys[s.Item] == "minecraft:wooden_axe"
		})
		return wand >= 0
	})
	e.alice.must("hold the wand", e.alice.Hold(wand))
	_ = e.alice.Dig(soon(t), at(2, -1, 0), geom.Up)
	e.alice.hears("First position set")
	e.alice.seesBlock(at(2, -1, 0), "minecraft:grass_block")
	e.alice.selects(at(3, -4, 8), at(11, 9, 16))
	edit("/replace #solid stone", "blocks")
	edit("/naturalize", "look more natural")
	e.alice.seesBlock(at(3, -1, 8), "minecraft:grass_block")
	edit("/smooth", "Terrain's height map smoothed")
	edit("/stack 1 up", "blocks changed")
	edit("/undo 4", "Undid 4")
	edit("up 3", "Woosh!")
	e.alice.until("the air", func() bool { return e.alice.feet().Y == home.Y+3 })

	// Physics of what is not whole any more: a torch falls when its wall goes.
	place(at(-5, 0, 0), "stone")
	place(at(-5, 0, 1), "wall_torch[facing=south]")
	e.alice.seesBlock(at(-5, 0, 1), "minecraft:wall_torch")
	e.alice.selects(at(-5, 0, 0), at(-5, 0, 0))
	edit("/set air", "1 blocks")
	e.alice.seesBlock(at(-5, 0, 1), "minecraft:air")

	e.takes(e.alice, corner)
	e.alice.seesBlock(sign, "minecraft:air")
	edit("/schem load house.schem", "loaded")
	edit("/paste", "pasted")
	e.alice.seesState(sign, "oak_sign[rotation=4,waterlogged=false]")
	e.end()

	e.running = k.start(t, dir)
	e.alice = e.join(client.Options{Name: "Alice"})
	e.alice.seesState(sign, "oak_sign[rotation=4,waterlogged=false]")
	e.alice.must("put the wand away", e.alice.Hold(5))
	e.alice.wantChest(chest, "5 minecraft:diamond, 64 minecraft:stone")
	place(chest, "air")
	e.takes(e.alice, corner)
	edit("/schem load house.schem", "loaded")
	edit("/paste", "pasted")
	e.alice.seesText(sign, "Hello")
	e.alice.wantChest(chest, "5 minecraft:diamond, 64 minecraft:stone")
	e.end()
}

// TestEditMillion changes a million blocks with one command, which come through a restart.
func TestEditMillion(t *testing.T) {
	withGate(t, func(t *testing.T, k *kit, _ string) { testEditMillion(t, k.version) })
}

func testEditMillion(t *testing.T, version string) {
	k, dir := editorFolder(t, version, "gamemode=creative\n")
	e := &evening{running: k.start(t, dir)}
	e.begin()
	home := e.alice.feet()
	from, to := geom.BlockPos{X: home.X - 50, Y: 0, Z: home.Z - 50}, geom.BlockPos{X: home.X + 49, Y: 99, Z: home.Z + 49}
	some := []geom.BlockPos{from, to, {X: home.X, Y: 50, Z: home.Z}, {X: from.X + 7, Y: 99, Z: to.Z}}
	e.alice.selects(from, to)
	for _, name := range []key.Key{"stone", "glass", "dirt"} {
		e.alice.runs("/set " + string(name))
		e.alice.hears("1000000 blocks")
		for _, p := range some {
			e.bob.seesBlock(p, "minecraft:"+name)
		}
	}
	e.end()
	e.checkTicks(time.Hour, 1000)

	e.running = k.start(t, dir)
	e.alice = e.join(client.Options{Name: "Alice"})
	for _, p := range some {
		e.alice.seesBlock(p, "minecraft:dirt")
	}
	e.end()
}

// TestGuard protects a piece of land with a plugin that builds on the editor.
func TestGuard(t *testing.T) {
	withGate(t, func(t *testing.T, k *kit, _ string) { testGuard(t, k.version) })
}

func testGuard(t *testing.T, version string) {
	guard := "worldguard-" + version // releases for older versions have a name of their own
	if _, err := os.Stat(filepath.Join(os.Getenv("GOPHER_PLUGINS"), guard+".jar")); err != nil {
		guard = "worldguard"
	}
	k, dir := editorFolder(t, version, "gamemode=survival\ndifficulty=normal\n", guard)
	e := &evening{running: k.start(t, dir)}
	e.begin()
	e.command("gamerule spawn_mobs false")
	e.command("minecraft:gamemode creative Alice")
	home := e.alice.feet()
	at := func(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: home.X + x, Y: home.Y + y, Z: home.Z + z} }
	order := func(command, answer string) {
		t.Helper()
		e.alice.runs(command)
		e.alice.hears(answer)
	}

	e.alice.selects(at(10, -5, -5), at(20, 20, 5))
	order("region define home Alice", "A new region has been made named 'home'")
	e.takes(e.bob, at(12, 0, 0))

	// Building.
	if err := e.bob.Dig(soon(t), at(13, -1, 0), geom.Up); err == nil {
		t.Error("Bob digs in the land of somebody else")
	}
	e.alice.seesBlock(at(13, -1, 0), "minecraft:grass_block")
	e.command("minecraft:give Bob stone 8")
	e.bob.until("his stone", func() bool { return e.bob.carries("minecraft:stone") == 8 })
	if _, err := e.bob.Place(soon(t), at(13, -1, 0), geom.Up); err == nil {
		t.Error("Bob builds in the land of somebody else")
	}
	e.alice.seesBlock(at(13, 0, 0), "minecraft:air")
	e.takes(e.alice, at(14, 0, 0))
	e.alice.must("dig at home", e.alice.Dig(soon(t), at(15, -1, 0), geom.Up))
	e.bob.seesBlock(at(15, -1, 0), "minecraft:air")

	// Fights.
	order("region flag home pvp deny", "Region flag pvp set on 'home' to 'DENY'")
	e.command("minecraft:gamemode survival Alice")
	_ = e.alice.Attack(e.alice.sees("minecraft:player").ID)
	e.alice.hears("you can't PvP here")
	order("region flag home pvp allow", "to 'ALLOW'")
	time.Sleep(time.Second)
	_ = e.alice.Attack(e.alice.sees("minecraft:player").ID)
	e.bob.until("the pain", func() bool { return e.bob.Health() < 20 })

	// Mobs.
	order("region flag home mob-spawning deny", "to 'DENY'")
	e.command("minecraft:kill @e[type=cow]") // some come with the land
	cows := func() int {
		here := e.alice.Position()
		return len(slices.DeleteFunc(e.alice.near("minecraft:cow"), func(o client.Entity) bool { return distance(o.Pos, here) > 30 }))
	}
	e.alice.until("no cows", func() bool { return cows() == 0 })
	summon := func(p geom.BlockPos) { e.command(fmt.Sprintf("minecraft:summon cow %d %d %d", p.X, p.Y, p.Z)) }
	summon(at(16, 0, 3))
	summon(at(2, 0, 3))
	e.alice.until("a cow", func() bool { return cows() > 0 })
	if n := cows(); n != 1 {
		t.Errorf("%d cows, want the one outside", n)
	}

	// Coming in.
	e.takes(e.bob, at(6, 0, 0))
	order("region flag home entry -g nonmembers deny", "to 'DENY'")
	_ = e.bob.WalkTo(soon(t), float64(at(12, 0, 0).X), float64(at(12, 0, 0).Z)+0.5)
	e.bob.hears("not permitted to enter this area")
	border := float64(at(10, 0, 0).X)
	e.bob.until("that he is outside", func() bool { return e.bob.Position().X < border })
	e.alice.until("Bob outside", func() bool {
		return slices.ContainsFunc(e.alice.Entities(), func(o client.Entity) bool { return o.Type == "minecraft:player" && o.Pos.X < border })
	})
	e.end()

	e.running = k.start(t, dir)
	e.bob = e.join(client.Options{Name: "Bob"})
	e.command("region info -w world home")
	e.says("mob-spawning")
	e.end()
}
