package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// menus are plugins with windows, games and rules of their own. Several of them are years old.
var menus = []struct {
	jar     string
	needs   []string
	version string // the only one it runs on, here and elsewhere
	try     func(*evening)
}{
	{"zmenu", nil, "26.4.1", tryMenu},
	{"cratereloaded", []string{"vaultunlocked", "essentialsx"}, "1.21.11", tryCrates},
	{"plugmanx", []string{"playerpoints"}, "", tryReloading},
	{"one-life-one-totem", nil, "", tryTotem},
	{"keepchunks", nil, "", tryKeptChunks},
}

// TestMenus uses those of the menus whose jars are in GOPHER_PLUGINS.
func TestMenus(t *testing.T) { withGate(t, testMenus) }

func testMenus(t *testing.T, k *kit, jars string) {
	for _, p := range menus {
		t.Run(p.jar, func(t *testing.T) {
			var files []string
			for _, name := range append(slices.Clone(p.needs), p.jar) {
				file := filepath.Join(jars, name+".jar")
				if _, err := os.Stat(file); err != nil {
					t.Skipf("%s is not in GOPHER_PLUGINS", name)
				}
				files = append(files, file)
			}
			if p.version != "" && p.version != k.version {
				t.Skipf("it only runs on Minecraft %s", p.version)
			}
			dir := k.pluginFolder(t, "", files...)
			for name, content := range map[string]string{
				"bStats/config.yml":           "enabled: false\n",
				"faststats/config.properties": "configVersion=3\nenabled=false\nsubmitMetrics=false\nsubmitErrors=false\nsubmitAdditionalMetrics=false\n",
			} {
				path := filepath.Join(dir, "plugins", filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			e := &evening{running: k.start(t, dir)}
			e.begin()
			e.play()
			p.try(e)
			e.end()
		})
	}
}

// shows waits for an item in a slot of the open window.
func (b bot) shows(slot int, name key.Key) {
	b.t.Helper()
	id := int32(b.k.data.ID("minecraft:item", name))
	b.until(fmt.Sprintf("%s in slot %d", name, slot), func() bool {
		slots := b.Slots()
		return slot < len(slots) && slots[slot].Count > 0 && slots[slot].Item == id
	})
}

func tryMenu(e *evening) {
	e.alice.runs("basic_command")
	e.alice.shows(4, "minecraft:grass_block")
	e.alice.must("click", e.alice.Click(4, 0, client.Pickup))
	_, err := e.alice.Ping(soon(e.T))
	e.alice.must("ping", err)
	e.alice.shows(4, "minecraft:grass_block")
	if n := e.alice.carries("minecraft:grass_block"); n > 1 {
		e.Errorf("Alice took %d of what the menu shows", n)
	}
	e.alice.must("close the menu", e.alice.CloseWindow())
	time.Sleep(time.Second) // it fills its windows in the background and does not like to be stopped then
}

func tryCrates(e *evening) {
	e.command("crate give to Bob FoodPack 1")
	e.bob.until("his crate", func() bool { return e.bob.carries("minecraft:minecart") == 1 })
	slot := slices.IndexFunc(e.bob.Slots()[firstHotbar:], func(s layout.Stack) bool { return s.Count > 0 })
	e.bob.must("hold the crate", e.bob.Hold(slot))
	e.bob.must("open the crate", e.bob.Use())
	e.bob.shows(29, "minecraft:green_stained_glass_pane")
	e.bob.must("agree", e.bob.Click(29, 0, client.Pickup))
	e.bob.hears("You have opened a")
	e.bob.until("what was in it", func() bool {
		return e.bob.carries("minecraft:minecart") == 0 && slices.ContainsFunc(e.bob.Slots()[firstMain:], func(s layout.Stack) bool { return s.Count > 0 })
	})
}

func tryReloading(e *evening) {
	e.command("points give Bob 10")
	e.bob.hears("You have received 10 Points")
	e.command("plugman unload PlayerPoints")
	e.says("PlayerPoints has been unloaded")
	e.alice.runs("points look Bob")
	e.alice.hears("command.unknown.command")
	e.command("plugman load playerpoints")
	e.says("playerpoints has been loaded")
	e.alice.runs("points look Bob")
	e.alice.hears("Bob has 10 Points")
	e.command("plugman reload PlayerPoints")
	e.says("PlayerPoints has been reloaded")
	e.alice.runs("points look Bob")
	e.alice.hears("Bob has 10 Points")
}

// tryTotem lets Bob fall twice with a totem in his hand. Only the first one works.
func tryTotem(e *evening) {
	const deadly = 60
	fall := func() {
		at := e.bob.Position()
		e.command(fmt.Sprintf("tp Bob %f %f %f", at.X, at.Y+deadly, at.Z))
		e.bob.until("the height", func() bool { return e.bob.Position().Y > at.Y+deadly/2 })
	}
	e.command("give Bob minecraft:totem_of_undying 2")
	e.bob.until("his totems", func() bool { return e.bob.carries("minecraft:totem_of_undying") == 2 })
	slot := slices.IndexFunc(e.bob.Slots()[firstHotbar:], func(s layout.Stack) bool { return s.Count > 0 })
	e.bob.must("hold it", e.bob.Hold(slot))
	lives := e.bob.Stats().Spawns
	fall()
	e.bob.until("one totem less", func() bool { return e.bob.carries("minecraft:totem_of_undying") == 1 })
	if e.bob.Stats().Spawns != lives {
		e.Fatal("Bob died with a totem in his hand")
	}
	e.bob.must("hold the other one", e.bob.Hold(slot+1))
	e.command("effect give Bob minecraft:instant_health 1 20")
	fall()
	e.bob.must("come back to life", waitForDeath(e.T, e.bob, lives))
}

// tryKeptChunks lets a furnace burn where nobody is.
func tryKeptChunks(e *evening) {
	at := e.alice.Position()
	far := geom.Vec3{X: at.X + 1000, Y: at.Y, Z: at.Z}
	e.command("gamemode creative Alice")
	e.alice.until("creative mode", e.alice.Creative)
	travel := func(to geom.Vec3) {
		e.Helper()
		e.command(fmt.Sprintf("tp Alice %f %f %f", to.X, to.Y, to.Z))
		e.alice.arrives(to)
	}
	travel(far)
	below := beneath(e.alice.feet())
	below.X += 2
	e.alice.seesBlock(below, "minecraft:grass_block")
	for i, item := range []key.Key{"minecraft:furnace", "minecraft:beef", "minecraft:coal"} {
		e.alice.must("take "+string(item), e.alice.Give(i, item, 2))
	}
	e.alice.must("hold it", e.alice.Hold(0))
	_, err := e.alice.Place(soon(e.T), below, geom.Up)
	e.alice.must("place", err)
	furnace := geom.BlockPos{X: below.X, Y: below.Y + 1, Z: below.Z}
	e.alice.must("open", e.alice.Open(soon(e.T), furnace, geom.Up))
	const main, hotbar = 27, 3 // slots of a furnace and its own come first
	for i := 1; i <= 2; i++ {
		e.alice.must("fill", e.alice.Click(hotbar+main+i, 0, client.QuickMove))
	}
	e.alice.must("close", e.alice.CloseWindow())
	e.alice.runs("kc keepchunk current")
	e.alice.hears("Marked chunk")
	travel(at)
	time.Sleep(25 * time.Second) // two pieces of beef take 20 seconds
	travel(far)
	e.alice.must("open", e.alice.Open(soon(e.T), furnace, geom.Up))
	e.alice.shows(2, "minecraft:cooked_beef")
	if done := e.alice.Slots()[2].Count; done != 2 {
		e.Errorf("the furnace finished %d of 2 while nobody was there", done)
	}
	e.alice.must("close", e.alice.CloseWindow())
}
