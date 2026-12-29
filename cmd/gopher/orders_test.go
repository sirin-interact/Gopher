package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestOrdersAndFishing lets commands of the game and of a plugin work together, and somebody fish.
func TestOrdersAndFishing(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testOrders(t, version) })
	}
}

func testOrders(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	ear := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "ear.jar")
	if _, err := os.Stat(ear); err != nil {
		t.Skip("the plugin that listens is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "level-type=flat\ndifficulty=peaceful\nspawn-protection=0\ngenerate-structures=false\n", ear)
	pack := filepath.Join(dir, "world", "datapacks", "orders", "data", "a", "function")
	if err := os.MkdirAll(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	about := `{"pack":{"description":"","min_format":[1,0],"max_format":[999,0],"pack_format":94,"supported_formats":[1,999]}}`
	for path, text := range map[string]string{
		filepath.Join(pack, "..", "..", "..", "pack.mcmeta"): about, filepath.Join(pack, "self.mcfunction"): "scoreboard players add runs done 1\nfunction a:self",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := k.start(t, dir)
	x := &eavesdropper{running: r, alice: r.join(client.Options{Name: "Alice"})}
	alice := x.alice
	alice.must("arrive", alice.Ready(soon(t)))
	const ground = -60
	alice.until("ground", func() bool { return alice.Position().Y == ground })
	x.spot = alice.feet()
	x.order("gamerule minecraft:spawn_mobs false")
	x.order("scoreboard objectives add done dummy")
	x.order("scoreboard objectives setdisplay sidebar done")

	alice.runs("execute as @s run say hidden")
	alice.hears("I'm sorry, but you do not have permission to perform this command. Please contact the server administrators if you believe that this is in error.")
	for _, line := range []string{"/exec", "/data ge", "/loot gi", "/function a", "/minecraft:exec"} {
		if list, err := alice.Complete(soon(t), line); err != nil || len(list) > 0 {
			t.Errorf("somebody without rights is offered %v for %s, %v", list, line, err)
		}
	}
	x.order("op Alice")
	x.order("execute as Alice store success score plugin done run ear who")
	x.hears("Asked by CONSOLE true false")
	alice.until("the result of a plugin", func() bool { return alice.Sidebar()["plugin"] == 1 })
	alice.runs("execute as @e[type=player] run ear who")
	x.hears("Asked by Alice true false")
	alice.runs("function a:self")
	alice.until("the end of a function without one", func() bool { return alice.Sidebar()["runs"] > 1000 })

	// What clients cannot read must not reach them.
	x.order(`summon minecraft:cow %d %d %d {CustomName:{foo:1},CustomNameVisible:1b,NoAI:1b}`, x.spot.X+2, x.spot.Y, x.spot.Z)
	cow := alice.sees("minecraft:cow")
	x.order(`data modify entity @e[type=cow,limit=1] CustomName set value 5`)
	x.order(`give Alice minecraft:stick[custom_name={foo:1}]`)
	x.order(`summon minecraft:text_display %d %d %d {text:{text:"a",extra:[]},transformation:[1f,0f,0f,0f,0f,1f,0f,1f,0f,0f,1f,0f,0f,0f,0f,1f]}`, x.spot.X+2, x.spot.Y, x.spot.Z)
	alice.sees("minecraft:text_display")
	x.order("kill @e[type=!player]")
	alice.until("the cow is gone", func() bool { _, there := alice.Entity(cow.ID); return !there })
	x.order("clear Alice")

	x.order("fill %d %d %d %d %d %d water", x.spot.X-3, x.spot.Y-2, x.spot.Z+3, x.spot.X+3, x.spot.Y-1, x.spot.Z+12)
	x.order(`give Alice minecraft:fishing_rod[minecraft:enchantments={"minecraft:lure":5}]`)
	alice.until("a rod", func() bool { return alice.carries("minecraft:fishing_rod") == 1 })
	at := alice.Position()
	alice.must("look at the water", alice.Aim(geom.Vec3{X: at.X, Y: at.Y, Z: at.Z + 8}, 0))
	hooks := func() (list []client.Entity) {
		return slices.DeleteFunc(alice.Entities(), func(e client.Entity) bool { return e.Type != "minecraft:fishing_bobber" })
	}
	alice.must("cast", alice.Use())
	alice.sees("minecraft:fishing_bobber")
	x.order("clear Alice") // whoever has no rod any more loses the bobber
	alice.until("no bobber", func() bool { return len(hooks()) == 0 })
	x.order(`give Alice minecraft:fishing_rod[minecraft:enchantments={"minecraft:lure":5}]`)
	alice.until("another rod", func() bool { return alice.carries("minecraft:fishing_rod") == 1 })
	total := func() (n int32) {
		for _, st := range alice.Slots() {
			n += st.Count
		}
		return n
	}
	const calm = ground - 0.4 // a fish pulls the bobber below it, and so does a bad cast
	for end := time.Now().Add(4 * patience); total() < 2; {
		if time.Now().After(end) {
			t.Fatal("Alice catches nothing")
		}
		alice.must("cast", alice.Use())
		alice.sees("minecraft:fishing_bobber")
		time.Sleep(2 * time.Second)
		alice.within(4*patience, "a bite", func() bool { list := hooks(); return len(list) == 0 || list[0].Pos.Y < calm })
		alice.must("reel in", alice.Use())
		time.Sleep(time.Second)
	}
	alice.until("no bobber in the end", func() bool { return len(hooks()) == 0 })

	if strings.Contains(r.output(), "wrong thread") || strings.Contains(r.output(), "Could not pass event") {
		t.Error("an event did not work")
	}
}
