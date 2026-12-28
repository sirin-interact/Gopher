package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const heldSlot = 0 // of the hotbar

// handles gives a bot something for its hand in creative mode.
func (b bot) handles(name key.Key, count int32) {
	b.t.Helper()
	b.must("take "+string(name), b.Give(heldSlot, name, count))
	b.must("hold it", b.Hold(0))
}

func (b bot) count(name key.Key) int { return len(b.near(name)) }

func (b bot) seesCount(name key.Key, n int) {
	b.t.Helper()
	b.until(fmt.Sprintf("%d of %s", n, name), func() bool { return b.count(name) == n })
}

// gallery is a room with a wall in the north, where a bot stands four blocks away from it.
func (r *running) gallery(b bot) (corner geom.BlockPos) {
	r.Helper()
	at := b.feet()
	corner = geom.BlockPos{X: at.X, Y: at.Y + 20, Z: at.Z}
	fill := func(x0, y0, z0, x1, y1, z1 int32, name string) {
		r.command(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:%s", corner.X+x0, corner.Y+y0, corner.Z+z0, corner.X+x1, corner.Y+y1, corner.Z+z1, name))
	}
	fill(-6, -1, -2, 6, -1, 6, "stone")
	fill(-6, 0, -1, 6, 5, -1, "stone")
	r.puts(b, corner, 0, 2)
	b.seesBlock(geom.BlockPos{X: corner.X + 6, Y: corner.Y + 5, Z: corner.Z - 1}, "minecraft:stone")
	b.until("the room", func() bool { return b.feet() == geom.BlockPos{X: corner.X, Y: corner.Y, Z: corner.Z + 2} })
	return corner
}

// puts takes a bot to the middle of a block of the gallery.
func (r *running) puts(b bot, corner geom.BlockPos, x, z int32) {
	r.command(fmt.Sprintf("minecraft:tp %s %.1f %d %.1f", b.Name(), float64(corner.X+x)+0.5, corner.Y, float64(corner.Z+z)+0.5))
}

// TestGallery hangs up frames and paintings and dresses armor stands, and finds everything again after a restart.
func TestGallery(t *testing.T) { eachVersion(t, testGallery) }

func testGallery(t *testing.T, k *kit) {
	dir := k.folder(t, "difficulty=peaceful\n")
	r := k.start(t, dir)
	recording := filepath.Join(t.TempDir(), "alice.capture")
	tape, err := capture.Create(recording, k.data.Version.Protocol)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tape.Close() })
	alice, bob := r.join(client.Options{Name: "Alice", Record: tape.Record}), r.join(client.Options{Name: "Bob"})
	r.command("gamemode creative Alice")
	alice.until("creative mode", alice.Creative)
	c := r.gallery(alice)
	at := func(x, y, z int32) geom.BlockPos {
		return geom.BlockPos{X: c.X + x, Y: c.Y + y, Z: c.Z + z}
	}
	r.puts(bob, c, 1, 4)

	alice.handles("minecraft:item_frame", 1)
	alice.must("hang up a frame", alice.Press(soon(t), at(0, 1, -1), geom.South))
	frame := alice.sees("minecraft:item_frame")
	bob.sees("minecraft:item_frame")
	if want := at(0, 1, 0); frame.Pos != (geom.Vec3{X: float64(want.X), Y: float64(want.Y), Z: float64(want.Z)}) {
		t.Errorf("clients see the frame at %v, want %v", frame.Pos, want)
	}
	// A comparator behind the wall counts the turns.
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:stone", c.X, c.Y, c.Z-3, c.X, c.Y, c.Z-2))
	r.command(fmt.Sprintf("setblock %d %d %d minecraft:comparator[facing=south]", c.X, c.Y+1, c.Z-2))
	r.command(fmt.Sprintf("setblock %d %d %d minecraft:redstone_wire", c.X, c.Y+1, c.Z-3))
	alice.handles("minecraft:diamond", 5)
	for range 3 {
		alice.must("use the frame", alice.Meet(frame.ID))
	}
	alice.until("a signal of 3", func() bool {
		s, _ := alice.Block(at(0, 1, -3))
		power, _ := k.data.BlockOf(s).Value(s, "power")
		return power == "3"
	})

	alice.handles("minecraft:painting", 1)
	alice.must("hang up a painting", alice.Press(soon(t), at(3, 1, -1), geom.South))
	alice.sees("minecraft:painting")
	alice.handles("minecraft:armor_stand", 1)
	alice.must("put up a stand", alice.Press(soon(t), at(-1, -1, 1), geom.Up))
	stand := alice.sees("minecraft:armor_stand")
	for _, piece := range []key.Key{"minecraft:diamond_helmet", "minecraft:iron_boots"} {
		alice.handles(piece, 1)
		alice.must("dress the stand", alice.Meet(stand.ID))
	}
	alice.handles("minecraft:oak_fence", 1)
	alice.must("place a fence", alice.Press(soon(t), at(2, -1, 2), geom.Up))
	alice.seesBlock(at(2, 0, 2), "minecraft:oak_fence")
	r.command(fmt.Sprintf("summon minecraft:cow %.1f %d %.1f {NoAI:1b}", float64(c.X)+2.5, c.Y, float64(c.Z)+4.5))
	cow := alice.sees("minecraft:cow")
	alice.handles("minecraft:lead", 1)
	alice.must("take the cow on a lead", alice.Meet(cow.ID))
	alice.must("tie it to the fence", alice.Press(soon(t), at(2, 0, 2), geom.Up))
	alice.sees("minecraft:leash_knot")
	r.command("save-all flush")
	r.says("Saved the game")
	r.stop()
	if err := tape.Close(); err != nil {
		t.Fatal(err)
	}
	k.showToGame(t, recording)

	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	for _, name := range []key.Key{"minecraft:item_frame", "minecraft:painting", "minecraft:armor_stand", "minecraft:leash_knot"} {
		alice.sees(name)
	}
	r.command("gamemode survival Alice")
	alice.until("survival mode", func() bool { return !alice.Creative() })
	r.command("clear Alice")
	alice.until("empty hands", func() bool { return alice.Held().Count == 0 })
	stand = alice.sees("minecraft:armor_stand")
	alice.must("take the helmet", alice.MeetAt(stand.ID, 1.7))
	alice.until("a helmet", func() bool { return alice.carries("minecraft:diamond_helmet") == 1 })
	frame = alice.sees("minecraft:item_frame")
	alice.must("hit the frame", alice.Attack(frame.ID))
	alice.must("hit it again", alice.Attack(frame.ID))
	alice.seesCount("minecraft:item_frame", 0)
	alice.collects("minecraft:diamond", 1)
	alice.collects("minecraft:item_frame", 1)

	// The wall goes, and what hangs on it falls.
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d minecraft:air", c.X-6, c.Y, c.Z-1, c.X+6, c.Y+5, c.Z-1))
	alice.within(patience, "no painting", func() bool { return alice.count("minecraft:painting") == 0 })
	r.command(fmt.Sprintf("setblock %d %d %d minecraft:air", c.X+2, c.Y, c.Z+2))
	alice.within(patience, "no knot", func() bool { return alice.count("minecraft:leash_knot") == 0 })
	r.stop()
}

// TestGalleryOfPlugins does the same with a plugin that puts such things up itself, watches the players and forbids them things.
func TestGalleryOfPlugins(t *testing.T) { eachVersion(t, testGalleryOfPlugins) }

func testGalleryOfPlugins(t *testing.T, k *kit) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "gallery.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin with the gallery is not built")
	}
	own := *k
	own.args = hostOptions
	dir := own.pluginFolder(t, "difficulty=peaceful\n", jar)
	r := own.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.command("gamemode creative Alice")
	alice.until("creative mode", alice.Creative)
	c := r.gallery(alice)
	press := func(what string, x, y, z int32, side geom.Face) {
		t.Helper()
		alice.must(what, alice.Press(soon(t), geom.BlockPos{X: c.X + x, Y: c.Y + y, Z: c.Z + z}, side))
	}
	// The console and the players have connections of their own, so a rule counts only once the plugin has answered.
	rules := func(line string) {
		t.Helper()
		r.command("gallery " + line)
		r.says("done " + strings.Fields(line)[0])
	}

	alice.handles("minecraft:item_frame", 1)
	rules("forbid HangingPlaceEvent")
	press("hang up a frame", 0, 1, -1, geom.South)
	r.says("HangingPlaceEvent ITEM_FRAME STONE SOUTH HAND forbidden")
	rules("allow")
	press("hang up a frame", 0, 1, -1, geom.South)
	r.says("HangingPlaceEvent ITEM_FRAME STONE SOUTH HAND")
	frame := alice.sees("minecraft:item_frame")
	alice.seesCount("minecraft:item_frame", 1)
	alice.handles("minecraft:diamond", 5)
	alice.must("fill it", alice.Meet(frame.ID))
	r.says("PlayerInteractAtEntityEvent ITEM_FRAME low")
	r.says("PlayerItemFrameChangeEvent PLACE DIAMOND")
	rules("forbid PlayerItemFrameChangeEvent")
	alice.must("empty it", alice.Attack(frame.ID))
	r.says("PlayerItemFrameChangeEvent REMOVE DIAMOND forbidden")
	rules("allow")
	alice.must("empty it", alice.Attack(frame.ID))
	r.says("PlayerItemFrameChangeEvent REMOVE DIAMOND")
	rules("forbid HangingBreakByEntityEvent")
	alice.must("break it", alice.Attack(frame.ID))
	r.says("HangingBreakByEntityEvent ITEM_FRAME ENTITY PLAYER forbidden")
	rules("allow")
	alice.must("break it", alice.Attack(frame.ID))
	alice.seesCount("minecraft:item_frame", 0)

	alice.handles("minecraft:armor_stand", 1)
	press("put up a stand", -2, -1, 1, geom.Up)
	r.says("EntityPlaceEvent ARMOR_STAND STONE UP")
	stand := alice.sees("minecraft:armor_stand")
	alice.handles("minecraft:diamond_helmet", 1)
	rules("forbid PlayerArmorStandManipulateEvent")
	alice.must("dress it", alice.Meet(stand.ID))
	r.says("PlayerArmorStandManipulateEvent DIAMOND_HELMET AIR HEAD forbidden")
	rules("allow")
	alice.must("dress it", alice.Meet(stand.ID))
	r.says("PlayerArmorStandManipulateEvent DIAMOND_HELMET AIR HEAD")
	alice.must("break it", alice.Attack(stand.ID))
	r.says("EntityDamageByEntityEvent ARMOR_STAND seen")
	alice.seesCount("minecraft:armor_stand", 0)

	spot := func(x, y, z int32) string { return fmt.Sprintf("%d %d %d", c.X+x, c.Y+y, c.Z+z) }
	for _, line := range []string{"hang " + spot(-1, 1, 0), "stand " + spot(-4, 0, 2), "leash " + spot(2, 0, 3)} {
		alice.runs("gallery " + line)
		alice.hears("done " + strings.Fields(line)[0])
	}
	alice.runs("gallery count")
	alice.hears("frames 2 paintings 1 stands 2 knots 0")
	cow := alice.sees("minecraft:cow")
	alice.must("let it go", alice.Meet(cow.ID))
	r.says("PlayerUnleashEntityEvent COW PLAYER_UNLEASH Alice")
	alice.handles("minecraft:lead", 1)
	alice.must("take it again", alice.Meet(cow.ID))
	r.says("PlayerLeashEntityEvent COW PLAYER")
	press("tie it up", 2, 0, 3, geom.Up)
	r.says("HangingPlaceEvent LEASH_KNOT OAK_FENCE SELF HAND")
	r.says("PlayerLeashEntityEvent COW LEASH_KNOT")
	hidden := alice.near("minecraft:armor_stand")
	for _, e := range hidden {
		alice.must("hit it", alice.Attack(e.ID))
	}
	r.stop()

	r = own.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	alice.sees("minecraft:leash_knot")
	alice.runs("gallery look " + spot(0, 0, 2))
	for _, line := range []string{
		"cow LEASH_KNOT", "frame DIAMOND CLOCKWISE SOUTH true false", "frame STICK NONE SOUTH false true", "painting kebab SOUTH", "stand Welcome true AIR 0", "stand null false DIAMOND_HELMET -20",
	} {
		alice.hears(line)
	}
	r.stop()
	if regexp.MustCompile(`\[missing\]`).MatchString(r.output()) {
		t.Error("the plugin called something that is missing")
	}
}
