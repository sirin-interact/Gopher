package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// oldSchematic was saved by 1.16.5: six blocks in a row and a zombie with a sword.
const oldSchematic = `{Version:2,DataVersion:2586,Width:6s,Height:1s,Length:1s,Offset:[I;0,0,0],PaletteMax:6,
	Palette:{"minecraft:grass_path":0,"minecraft:chest[facing=north,type=single,waterlogged=false]":1,"minecraft:oak_sign[rotation=0,waterlogged=false]":2,
	"minecraft:grass":3,"minecraft:cauldron[level=3]":4,"minecraft:stone":5},BlockData:[B;0b,1b,2b,3b,4b,5b],
	BlockEntities:[{Id:"minecraft:chest",Pos:[I;1,0,0],Items:[{Slot:0b,id:"minecraft:diamond_sword",Count:1b,tag:{Damage:9}},{Slot:1b,id:"minecraft:grass_path",Count:3b}]},
	{Id:"minecraft:sign",Pos:[I;2,0,0],Text1:'{"text":"From old times"}',Text2:'{"text":""}',Text3:'{"text":""}',Text4:'{"text":""}'}],
	Entities:[{Id:"minecraft:zombie",Pos:[0.5d,0.95d,0.5d],Rotation:[0f,0f],NoAI:1b,PersistenceRequired:1b,HandItems:[{id:"minecraft:iron_sword",Count:1b},{}]}]}`

func leaveSchematic(t *testing.T, dir, plugin, name, content string) {
	t.Helper()
	v, err := nbt.Parse(content)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, _ = w.Write(nbt.Encode(nil, "Schematic", v.(*nbt.Compound)))
	_ = w.Close()
	folder := filepath.Join(dir, "plugins", plugin, "schematics")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, name+".schem"), b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestEditorAndNature: editors use the code of the game for what older versions have saved, and for trees, features and new land.
func TestEditorAndNature(t *testing.T) {
	for _, editor := range []struct{ jar, folder string }{{"worldedit", "WorldEdit"}, {"fastasyncworldedit", "FastAsyncWorldEdit"}} {
		t.Run(editor.folder, func(t *testing.T) {
			withGate(t, func(t *testing.T, k *kit, _ string) { testEditorAndNature(t, k.version, editor.jar, editor.folder) })
		})
	}
}

func testEditorAndNature(t *testing.T, version, jar, folder string) {
	k, jars := gateFolder(t, version)
	file := filepath.Join(jars, jar+".jar")
	if _, err := os.Stat(file); err != nil {
		t.Skip("GOPHER_PLUGINS has no " + jar + ".jar")
	}
	dir := k.pluginFolder(t, landRules+"difficulty=easy\n", file)
	stats := filepath.Join(dir, "plugins", "bStats")
	if err := os.MkdirAll(stats, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stats, "config.yml"), []byte("enabled: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	leaveSchematic(t, dir, folder, "old", oldSchematic)
	e := &evening{running: k.start(t, dir)}
	e.alice = e.join(client.Options{Name: "Alice"})
	e.command("op Alice")
	e.says("Made Alice a server operator")
	e.command("gamerule spawn_mobs false") // others would be in the way of the counts
	home := e.alice.feet()
	edit := func(command, answer string) {
		t.Helper()
		e.alice.runs(command)
		if err := waitFor(e.alice, answer); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, strings.Join(tail(e.output(), 40), "\n"))
		}
	}

	// What an older version has saved.
	sky := geom.BlockPos{X: home.X, Y: 200, Z: home.Z}
	e.command(fmt.Sprintf("fill %d 199 %d %d 199 %d grass_block", sky.X-3, sky.Z-3, sky.X+8, sky.Z+3))
	e.takes(e.alice, sky)
	edit("/schem load old.schem", "loaded")
	edit("/paste -e", "pasted")
	at := func(x int32) geom.BlockPos { return geom.BlockPos{X: sky.X + x, Y: sky.Y, Z: sky.Z} }
	for x, want := range map[int32]key.Key{0: "minecraft:dirt_path", 1: "minecraft:chest", 2: "minecraft:oak_sign", 3: "minecraft:short_grass", 4: "minecraft:water_cauldron", 5: "minecraft:stone"} {
		e.alice.seesBlock(at(x), want)
	}
	e.alice.seesText(at(2), "From old times")
	e.command(fmt.Sprintf("data get block %d %d %d Items[0].components", at(1).X, sky.Y, sky.Z))
	e.says(`minecraft:damage": 9`)
	e.alice.wantChest(at(1), "1 minecraft:diamond_sword, 3 minecraft:dirt_path")
	e.command("data get entity @e[type=zombie,limit=1] equipment.mainhand.id")
	e.says(`"minecraft:iron_sword"`)
	edit("/undo", "Undid 1")
	e.alice.seesBlock(at(1), "minecraft:air")

	// New land instead of what somebody has built.
	ground := e.alice.solidBelow(sky.X+4, sky.Z+4)
	from, to := geom.BlockPos{X: sky.X + 2, Y: ground - 6, Z: sky.Z + 2}, geom.BlockPos{X: sky.X + 20, Y: ground + 4, Z: sky.Z + 20}
	was := e.alice.box(from, to)
	e.alice.selects(from, to)
	e.alice.runs("/set gold_block")
	e.alice.seesBox(from, to, "minecraft:gold_block")
	e.alice.runs("/regen")
	e.alice.within(time.Minute, "the land as it was", func() bool { return different(was, e.alice.box(from, to)) < len(was)/50 })
	edit("/undo", "Undid 1")
	e.alice.seesBox(from, to, "minecraft:gold_block")

	// Trees and features.
	e.takes(e.alice, sky)
	e.alice.must("take a stick", e.alice.Give(0, "minecraft:stick", 1))
	e.alice.must("hold it", e.alice.Hold(0))
	edit("tool tree birch", "Tree tool bound")
	foot := geom.BlockPos{X: sky.X + 3, Y: 199, Z: sky.Z}
	e.alice.must("look down", e.alice.Aim(geom.Vec3{X: float64(foot.X) + 0.5, Y: 200, Z: float64(foot.Z) + 0.5}, 0))
	_, _ = e.alice.Place(soon(t), foot, geom.Up) // the tool answers instead of the stick
	e.alice.seesBlock(geom.BlockPos{X: foot.X, Y: 201, Z: foot.Z}, "minecraft:birch_log")
	edit("/undo", "Undid 1")
	e.alice.seesBlock(geom.BlockPos{X: foot.X, Y: 201, Z: foot.Z}, "minecraft:air")
	shows := func(command string, name key.Key, lowest int32) {
		t.Helper()
		area := func() int {
			list := e.alice.box(geom.BlockPos{X: sky.X - 20, Y: lowest, Z: sky.Z - 20}, geom.BlockPos{X: sky.X + 20, Y: 215, Z: sky.Z + 20})
			return len(slices.DeleteFunc(list, func(k key.Key) bool { return k != name }))
		}
		e.alice.runs(command)
		e.alice.within(time.Minute, string(name)+" by "+command, func() bool { return area() > 0 })
		edit("/undo", "Undid 1")
		e.alice.until("no "+string(name), func() bool { return area() == 0 })
	}
	shows("/feature forest_rock", "minecraft:mossy_cobblestone", 195)
	shows("/feature fallen_oak_tree", "minecraft:oak_log", 195)
	shows("/structure swamp_hut", "minecraft:spruce_planks", 40) // on the land below
	e.command("data get entity @e[type=witch,limit=1] Health")
	e.says("No entity was found")
	e.end()
}

func waitFor(b bot, answer string) error {
	ctx, cancel := context.WithTimeout(b.t.Context(), time.Minute) // the code of the game starts first
	defer cancel()
	var others []string
	_, err := b.Hear(ctx, func(m client.Message) bool {
		others = append(others, m.Text)
		return strings.Contains(m.Text, answer)
	})
	if err != nil {
		return fmt.Errorf("no %q among %q: %w", answer, others, err)
	}
	return nil
}

func tail(text string, n int) []string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[max(len(lines)-n, 0):]
}

func (b bot) box(from, to geom.BlockPos) (list []key.Key) {
	for y := from.Y; y <= to.Y; y++ {
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				list = append(list, b.block(geom.BlockPos{X: x, Y: y, Z: z}))
			}
		}
	}
	return list
}

func different(a, b []key.Key) (n int) {
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return n
}

// solidBelow returns the height of the land at a column, below the plate in the sky.
func (b bot) solidBelow(x, z int32) int32 {
	b.t.Helper()
	for y := int32(190); y > -60; y-- {
		switch b.block(geom.BlockPos{X: x, Y: y, Z: z}) {
		case "minecraft:air", "":
		default:
			return y
		}
	}
	b.t.Fatal("there is no land")
	return 0
}
