package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// shows returns the colour of a map at a place of the world, without its shade.
func shows(m client.Map, x, z int32) uint8 { return m.At(int(x)+64, int(z)+64) }

func (k *kit) colorOf(name key.Key) uint8 {
	return k.data.States[k.data.Blocks[k.data.ID("minecraft:block", name)].Default].MapColor
}

func marksOf(m client.Map) (names []string) {
	for _, x := range m.Marks {
		names = append(names, strings.TrimPrefix(string(x.Type), "minecraft:"))
	}
	return names
}

func (b bot) seesMap(id int32, what string, ok func(client.Map) bool) (m client.Map) {
	b.t.Helper()
	b.until(what, func() bool {
		var known bool
		m, known = b.Map(id)
		return known && ok(m)
	})
	return m
}

// holdsUp selects something in the hotbar.
func (b bot) holdsUp(name key.Key) {
	b.t.Helper()
	const hotbar = 36 // its first slot
	b.must("hold "+string(name), b.Hold(b.slotOf(name)-hotbar))
}

func hasMark(name string) func(client.Map) bool {
	return func(m client.Map) bool { return strings.Contains(" "+strings.Join(marksOf(m), " ")+" ", " "+name+" ") }
}

// TestMaps draws a map, hangs it up, marks a banner on it and finds it again after a restart.
func TestMaps(t *testing.T) { eachVersion(t, testMaps) }

func testMaps(t *testing.T, k *kit) {
	dir := k.folder(t, "difficulty=peaceful\n")
	r := k.start(t, dir)
	recording := filepath.Join(t.TempDir(), "alice.capture")
	tape, err := capture.Create(recording, k.data.Version.Protocol)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tape.Close() })
	alice, bob := r.join(client.Options{Name: "Alice", Record: tape.Record}), r.join(client.Options{Name: "Bob"})
	r.command("minecraft:tp Alice 8 200 8")
	r.command("fill 0 199 0 15 199 15 minecraft:gold_block")
	r.command("fill 0 199 0 3 199 3 minecraft:water")
	alice.until("the ground", func() bool { return alice.feet().Y == 200 })
	r.command("give Alice minecraft:map 2")
	alice.until("empty maps", func() bool { return alice.carries("minecraft:map") == 2 })
	alice.holdsUp("minecraft:map")
	alice.must("begin a map", alice.Use())
	alice.until("a map", func() bool { return alice.carries("minecraft:filled_map") == 1 && alice.carries("minecraft:map") == 1 })
	if _, known := alice.Map(0); !known {
		alice.seesMap(0, "the empty map", func(client.Map) bool { return true })
	}
	alice.holdsUp("minecraft:filled_map")
	gold, water := k.colorOf("minecraft:gold_block"), k.colorOf("minecraft:water")
	alice.seesMap(0, "gold and water", func(m client.Map) bool {
		return shows(m, 10, 10) == gold && shows(m, 1, 1) == water && hasMark("player")(m)
	})

	r.command("setblock 12 200 12 minecraft:red_banner")
	alice.seesBlock(geom.BlockPos{X: 12, Y: 200, Z: 12}, "minecraft:red_banner")
	r.command("minecraft:tp Alice 11 200 11")
	alice.until("the banner", func() bool { return alice.feet() == geom.BlockPos{X: 11, Y: 200, Z: 11} })
	alice.must("mark the banner", alice.Press(soon(t), geom.BlockPos{X: 12, Y: 200, Z: 12}, geom.North))
	alice.seesMap(0, "the banner", hasMark("banner_red"))

	// Bob sees the map in a frame without having one.
	r.command("minecraft:tp Bob 6 200 4")
	r.command("setblock 5 201 1 minecraft:stone")
	r.command(`summon minecraft:item_frame 5 201 2 {Facing:3b,Item:{id:"minecraft:filled_map",count:1,components:{"minecraft:map_id":0}}}`)
	bob.sees("minecraft:item_frame")
	m := bob.seesMap(0, "the map in the frame", func(m client.Map) bool { return hasMark("frame")(m) && hasMark("player")(m) })
	if shows(m, 10, 10) != gold || m.Whole != 1 {
		t.Errorf("Bob sees the colour %d and got the whole map %d times", shows(m, 10, 10), m.Whole)
	}
	r.command("setblock 14 200 2 minecraft:gold_block")
	r.command("setblock 14 201 2 minecraft:lapis_block")
	lapis := k.colorOf("minecraft:lapis_block")
	bob.seesMap(0, "a change of the land", func(m client.Map) bool { return shows(m, 14, 2) == lapis && m.Whole == 1 })
	copies := k.useTable(r, alice)
	r.command("save-all flush")
	r.says("Saved the game")
	r.stop()
	if err := tape.Close(); err != nil {
		t.Fatal(err)
	}
	k.showToGame(t, recording)

	files := []string{"data/minecraft/maps/0.dat", "data/minecraft/maps/last_id.dat"}
	if k.version == "1.21.11" {
		files = []string{"data/map_0.dat", "data/idcounts.dat"}
	}
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(dir, "world", filepath.FromSlash(name))); err != nil {
			t.Error(err)
		}
	}

	r = k.start(t, dir)
	bob = r.join(client.Options{Name: "Bob"})
	m = bob.seesMap(0, "the old map", func(m client.Map) bool { return hasMark("frame")(m) && hasMark("banner_red")(m) })
	if shows(m, 10, 10) != gold || shows(m, 14, 2) != lapis {
		t.Error("the map is not what it was")
	}
	alice = r.join(client.Options{Name: "Alice"})
	alice.holdsUp("minecraft:map")
	alice.must("begin another map", alice.Use())
	alice.until("another map", func() bool { return alice.carries("minecraft:filled_map") == copies+1 })
	alice.seesMap(3, "the map after those from the table", func(client.Map) bool { return true })
	r.stop()
}

// useTable makes a larger map and a locked one on a cartography table. It returns how many maps the player has then.
func (k *kit) useTable(r *running, alice bot) int32 {
	table := geom.BlockPos{X: 9, Y: 200, Z: 11}
	r.command("setblock 9 200 11 minecraft:cartography_table")
	r.command("give Alice minecraft:paper")
	r.command("give Alice minecraft:glass_pane")
	alice.seesBlock(table, "minecraft:cartography_table")
	alice.until("paper and glass", func() bool { return alice.carries("minecraft:paper")+alice.carries("minecraft:glass_pane") == 2 })
	for i, extra := range []key.Key{"minecraft:paper", "minecraft:glass_pane"} {
		alice.must("open the table", alice.Open(soon(alice.t), table, geom.Up))
		for _, name := range []key.Key{"minecraft:filled_map", extra} {
			alice.must("put in "+string(name), alice.Click(alice.slotOf(name), 0, client.QuickMove))
		}
		alice.until("an offer", func() bool { return alice.Slots()[2].Count == 1 })
		alice.must("take the map", alice.Click(2, 0, client.QuickMove))
		alice.must("close the table", alice.CloseWindow())
		alice.until("the new map", func() bool { return alice.carries("minecraft:filled_map") == 1 })
		alice.seesMap(int32(i+1), "the map from the table", func(m client.Map) bool { return m.Scale == 1 && m.Locked == (i == 1) })
	}
	return alice.carries("minecraft:filled_map")
}

func easel(t *testing.T, k *kit) (*kit, string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "easel.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin that draws maps is not built")
	}
	own := *k
	own.args = hostOptions
	return &own, own.pluginFolder(t, "difficulty=peaceful\n", jar)
}

// TestMapsOfPlugins shows pictures, among them another one for every player.
func TestMapsOfPlugins(t *testing.T) { eachVersion(t, testMapsOfPlugins) }

func testMapsOfPlugins(t *testing.T, k *kit) {
	k, dir := easel(t, k)
	r := k.start(t, dir)
	alice, bob := r.join(client.Options{Name: "Alice"}), r.join(client.Options{Name: "Bob"})
	for _, name := range []string{"Alice", "Bob"} {
		r.command("op " + name)
	}
	do := func(line string) {
		t.Helper()
		alice.runs("easel " + line)
		alice.hears("done " + strings.Fields(line)[0])
	}
	do("picture")
	r.says("MapInitializeEvent 0 FAR false 1")
	picture := func(m client.Map) bool {
		return m.At(20, 100) != 0 && m.At(20, 100) != m.At(100, 100) && hasMark("red_x")(m)
	}
	m := alice.seesMap(0, "the picture", picture)
	if m.Marks[0].Name != "here" || m.Marks[0].X != 10 || m.Marks[0].Turn != 4 {
		t.Errorf("the mark is %+v", m.Marks[0])
	}
	do("send")
	alice.seesMap(0, "the picture once more", func(m client.Map) bool { return m.Whole == 2 })

	do("mirror")
	for who, letter := range map[bot]uint8{alice: 1, bob: 2} {
		who.seesMap(1, "its own picture", func(m client.Map) bool { return m.At(64, 0) == letter })
		before, _ := who.Map(1)
		who.seesMap(1, "a changing picture", func(m client.Map) bool { return m.Packets > before.Packets+1 && m.At(5, 5) != before.At(5, 5) })
		if m, _ := who.Map(1); m.Whole > 2 {
			t.Errorf("a pixel sends the whole map: %d times", m.Whole)
		}
	}

	r.command("clear Alice")
	r.command("give Alice minecraft:map")
	alice.until("an empty map", func() bool { return alice.carries("minecraft:map") == 1 })
	alice.holdsUp("minecraft:map")
	alice.must("begin a map", alice.Use())
	r.says("MapInitializeEvent 2 CLOSEST false 1")
	r.says("PlayerMapFilledEvent Alice MAP 2")
	alice.seesMap(2, "the land", hasMark("player"))
	do("overlay")
	alice.seesMap(2, "a dot on top of the land", func(m client.Map) bool {
		dots := 0
		for x := range 128 {
			if m.Pixels[128+x] == 34 {
				dots++
			}
		}
		return dots == 1 && hasMark("player")(m) && m.At(64, 64) != 0
	})
	alice.runs("easel look 2")
	alice.hears("map 2 CLOSEST 0 0 world true false false")
	do("set")
	alice.runs("easel look 2")
	alice.hears("map 2 CLOSE 100 -100 world true true true")
	alice.runs("easel look 77")
	alice.hears("no map")
	r.stop()

	r = k.start(t, dir)
	r.command("save-all")
	alice = r.join(client.Options{Name: "Alice"})
	r.command("give Alice minecraft:filled_map[map_id=0]")
	r.says("MapInitializeEvent 0 FAR false 1")
	alice.seesMap(0, "the picture after a restart", picture)
	r.stop()
	if regexp.MustCompile(`\[missing\]`).MatchString(r.output()) {
		t.Error("the plugin called something that is missing")
	}
}

// TestWallOfMaps hangs up 200 pictures in front of a crowd.
func TestWallOfMaps(t *testing.T) { eachVersion(t, testWallOfMaps) }

func testWallOfMaps(t *testing.T, k *kit) {
	k, dir := easel(t, k)
	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.command("fill -15 199 -15 15 199 15 minecraft:stone")
	r.command("minecraft:tp Alice 0 200 0")
	alice.until("the floor", func() bool { return alice.feet().Y == 200 })
	alice.runs("easel wall 20 10")
	alice.within(time.Minute, "all pictures", func() bool { return alice.Maps() == 200 })
	var crowd []bot
	for i := range 10 {
		b := r.join(client.Options{Name: fmt.Sprintf("Guest%d", i)})
		r.command(fmt.Sprintf("minecraft:tp %s %d 200 3", b.Name(), i-5))
		crowd = append(crowd, b)
	}
	for _, b := range crowd {
		b.within(time.Minute, "all pictures", func() bool { return b.Maps() == 200 })
	}
	time.Sleep(time.Second)
	for _, b := range append(crowd, alice) {
		for id := range int32(200) {
			if m, _ := b.Map(id); m.Whole != 1 || m.Packets > 2 || m.At(20, 100) == m.At(100, 100) {
				t.Fatalf("%s got the map %d %d times, in %d packets", b.Name(), id, m.Whole, m.Packets)
			}
		}
	}
	r.stop()
}

// TestTreasureMaps opens a chest from a shipwreck, whose map the code of the game completes meanwhile.
func TestTreasureMaps(t *testing.T) { oneByOne(t, testTreasureMaps) }

func testTreasureMaps(t *testing.T, k *kit) {
	r := k.startLand(t, k.landFolder(t, "difficulty=peaceful\n"))
	alice := r.join(client.Options{Name: "Alice"})
	alice.findsTreasure(r)
	r.command(`summon minecraft:villager 8.5 280 6.5 {NoAI:1b,VillagerData:{profession:"minecraft:cartographer",level:5,type:"minecraft:plains"}}`)
	alice.until("a cartographer", func() bool { return len(alice.near("minecraft:villager")) > 0 })
	alice.must("trade", alice.Meet(alice.near("minecraft:villager")[0].ID))
	const offers = 3 + 36
	alice.until("the offers", func() bool { return len(alice.Slots()) == offers })
	r.command("data get entity @e[type=minecraft:villager,limit=1] Offers")
	r.says(`"minecraft:map_id"`)
	r.stop()
}

// findsTreasure takes the map out of a chest from a shipwreck and waits until it leads somewhere.
func (b bot) findsTreasure(r *running) {
	t, k, alice := r.T, r.kit, b
	t.Helper()
	at := geom.BlockPos{X: 8, Y: 280, Z: 8}
	r.command("minecraft:tp Alice 6.5 280 8.5")
	alice.within(landLimit, "the land", func() bool { _, loaded := alice.Block(at); return loaded && alice.feet().X == 6 })
	r.command("fill 4 279 4 12 279 12 minecraft:stone")
	r.command(fmt.Sprintf("setblock %d %d %d minecraft:chest{LootTable:%q}", at.X, at.Y, at.Z, "minecraft:chests/shipwreck_map"))
	r.command("minecraft:tp Alice 6.5 280 8.5")
	r.command("gamemode survival Alice")
	alice.seesBlock(at, "minecraft:chest")
	alice.until("the place", func() bool { return alice.feet() == geom.BlockPos{X: 6, Y: 280, Z: 8} })
	alice.must("open the chest", alice.Open(soon(t), at, geom.West))
	name := key.Key("minecraft:filled_map")
	if k.data.ID("minecraft:item", "minecraft:buried_treasure_map") > 0 {
		name = "minecraft:buried_treasure_map"
	}
	slot := alice.slotOf(name)
	if slot < 0 {
		t.Fatalf("there is no map in the chest: %v", alice.Slots())
	}
	alice.must("take the map", alice.Click(slot, 0, client.QuickMove))
	alice.must("close the chest", alice.CloseWindow())
	started := time.Now()
	var m client.Map
	alice.within(landLimit, "where the treasure is", func() bool { m, _ = alice.Map(0); return hasMark("red_x")(m) })
	t.Logf("the treasure was found after %v", time.Since(started).Round(100*time.Millisecond))
	drawn := 0
	for _, c := range m.Pixels {
		if c != 0 {
			drawn++
		}
	}
	if drawn < 1000 || m.Scale != 1 {
		t.Errorf("%d pixels of the coast are drawn with the scale %d", drawn, m.Scale)
	}
	if n := alice.carries(name); n != 1 {
		t.Errorf("Alice has %d maps", n)
	}
}
