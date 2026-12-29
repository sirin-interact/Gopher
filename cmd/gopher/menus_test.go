package main

import (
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

// menus are plugins with windows, games and rules of their own. Several of them are years old.
var menus = []struct {
	jar     string
	needs   []string
	version string // the only one it runs on, here and elsewhere
	try     func(*evening)
}{
	{"zmenu", nil, "", tryMenu},
	{"screamingbedwars", nil, "", tryBedWars},
	{"cratereloaded", []string{"vaultunlocked", "essentialsx"}, "1.21.11", tryFoodCrate},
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
				"bStats/config.yml": "enabled: false\n",
				"zMenu/inventories/toast.yml": "name: Toast\nsize: 9\nitems:\n  one:\n    slot: 0\n    item:\n      material: STONE\n    actions:\n" +
					"      - type: toast\n        material: DIAMOND\n        message: Look\n        toast-type: GOAL\n",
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
	e.command("zmenu open toast Alice")
	e.alice.shows(0, "minecraft:stone")
	time.Sleep(time.Second) // clicks count again after a while
	e.alice.must("click", e.alice.Click(0, 0, client.Pickup))
	toast := func(name string) bool { return strings.HasPrefix(name, "zmenu:") }
	e.alice.until("a toast", func() bool { _, popped := e.alice.Advancements(); return slices.ContainsFunc(popped, toast) })
	e.alice.until("the end of the toast", func() bool { known, _ := e.alice.Advancements(); return !slices.ContainsFunc(known, toast) })
	e.alice.must("close the menu", e.alice.CloseWindow())
	time.Sleep(time.Second) // it fills its windows in the background and does not like to be stopped then
}

// tryBedWars builds an arena for two teams and plays a round: choose a team, shop, break the bed, win.
func tryBedWars(e *evening) {
	const x, z = 100, 100
	y := e.alice.feet().Y
	stand := func(b bot, dx, dy, dz int32) {
		e.Helper()
		to := geom.Vec3{X: float64(x+dx) + 0.5, Y: float64(y + dy), Z: float64(z+dz) + 0.5}
		e.command(fmt.Sprintf("tp %s %f %f %f", b.Name(), to.X, to.Y, to.Z))
		b.arrives(to)
	}
	admin := func(line, answer string) {
		e.Helper()
		e.alice.runs("bw admin a1 " + line)
		e.alice.hears(answer)
	}
	e.command("gamerule spawn_mobs false")
	e.command("gamemode creative Alice")
	e.alice.until("creative mode", e.alice.Creative)
	stand(e.alice, 25, 0, 45)
	admin("add", "Arena added")
	admin("lobby", "Lobby spawn")
	for i, corner := range []geom.BlockPos{{X: 0, Y: 0, Z: 0}, {X: 50, Y: 16, Z: 40}} {
		e.command(fmt.Sprintf("setblock %d %d %d minecraft:stone", x+corner.X, y+corner.Y-1, z+corner.Z))
		stand(e.alice, corner.X, corner.Y, corner.Z)
		admin(fmt.Sprintf("pos%d", i+1), fmt.Sprintf("Position %d", i+1))
	}
	admin("spec", "Spectator spawn")
	for _, option := range []string{"minplayers 2", "pausecountdown 11", "time 600"} {
		admin(option, "")
	}
	for _, team := range []struct {
		name, color string
		x           int32
	}{{"Red", "red", 10}, {"Blue", "blue", 40}} {
		for part, dz := range map[string]int32{"foot": 10, "head": 9} {
			e.command(fmt.Sprintf("setblock %d %d %d minecraft:%s_bed[facing=north,part=%s]", x+team.x, y, z+dz, team.color, part))
		}
		admin("team add "+team.name+" "+team.name+" 2", "successfully created")
		stand(e.alice, team.x+2, 0, 10)
		e.alice.seesBlock(geom.BlockPos{X: x + team.x, Y: y, Z: z + 10}, key.MC(team.color+"_bed"))
		at := e.alice.Position()
		e.alice.must("look at the bed", e.alice.Aim(geom.Vec3{X: at.X - 2, Y: at.Y + 0.4, Z: at.Z}, 0))
		_, err := e.alice.Ping(soon(e.T))
		e.alice.must("ping", err)
		admin("team bed "+team.name, "Bed of team "+team.name)
		stand(e.alice, team.x, 0, 13)
		admin("team spawn "+team.name, "Spawn of team "+team.name)
		admin("spawner add bronze false 1 "+team.color+" "+team.name, "Spawner Bronze")
		stand(e.alice, team.x+2, 0, 14)
		admin("store add", "villager")
	}
	e.alice.runs("bw admin a1 save")
	e.alice.hears("successfully saved")

	for i, b := range []bot{e.alice, e.bob} {
		b.runs("bw join a1")
		b.hears(b.Name() + " joined the game")
		b.until("the compass", func() bool { return b.carries("minecraft:compass") == 1 })
		b.must("hold the compass", b.Hold(0))
		b.must("use it", b.Use())
		b.shows(i, []key.Key{"minecraft:red_wool", "minecraft:blue_wool"}[i])
		b.must("choose a team", b.Click(i, 0, client.Pickup))
		b.hears("Selected team: " + []string{"Red", "Blue"}[i])
	}
	e.bob.within(startLimit, "the start of the round", func() bool { return e.bob.Position().X < x+41 && e.bob.Position().Z < z+15 })
	e.bob.until("bronze", func() bool { return e.bob.carries("minecraft:brick") >= 8 })
	e.bob.until("a hologram", func() bool { return len(e.bob.near("minecraft:armor_stand", "minecraft:text_display")) > 0 })
	dealers := e.bob.near("minecraft:villager")
	if len(dealers) == 0 {
		e.Fatal("Bob sees no dealer")
	}
	e.bob.must("meet the dealer", e.bob.Meet(dealers[0].ID))
	e.bob.shows(13, "minecraft:diamond_sword")
	e.bob.must("look at swords", e.bob.Click(13, 0, client.Pickup))
	e.bob.shows(9, "minecraft:stick")
	e.bob.must("buy a stick", e.bob.Click(9, 0, client.Pickup))
	e.bob.hears("Successfully purchased 1x Stick")
	e.bob.must("close the shop", e.bob.CloseWindow())

	stand(e.bob, 12, 0, 9)
	e.bob.must("break the bed", e.bob.Dig(soon(e.T), geom.BlockPos{X: x + 10, Y: y, Z: z + 9}, geom.East))
	e.alice.hears("Bed of Red is destroyed")
	e.command("kill Alice")
	e.bob.hears("Team Blue won")
	e.bob.within(startLimit, "the lobby", func() bool { return e.bob.carries("minecraft:brick") == 0 })
}

func tryFoodCrate(e *evening) {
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
	if below.X&15 < 14 {
		below.X += 2
	} else {
		below.X -= 2 // the chunk beside it is not kept
	}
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
	time.Sleep(15 * time.Second) // a piece of beef takes 10 seconds
	travel(far)
	e.alice.seesBlock(furnace, "minecraft:furnace")
	e.alice.must("open", e.alice.Open(soon(e.T), furnace, geom.Up))
	_, err = e.alice.Ping(soon(e.T))
	e.alice.must("ping", err)
	if done := e.alice.Slots()[2]; done.Count == 0 {
		e.Error("the furnace has not finished anything while nobody was there")
	}
	e.alice.must("close", e.alice.CloseWindow())
}
