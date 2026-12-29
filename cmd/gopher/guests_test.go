package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// visitors are plugins about worlds, boards, claims, menus and shops. Their files are only used when they are in GOPHER_PLUGINS.
var visitors = []struct {
	jar   string
	needs []string
	try   func(*evening)
}{
	{"multiverse-core", nil, tryMultiverse},
	{"parkour-bukkit", nil, tryParkour},
	{"towny", nil, tryTowny},
	{"griefprevention", nil, tryClaims},
	{"deluxemenus", []string{"placeholderapi"}, tryMenus},
	{"chestshop", []string{"vaultunlocked", "essentialsx"}, tryShop},
	{"worldguard", []string{"worldedit"}, tryRegions},
}

func TestGuests(t *testing.T) { withGate(t, testGuests) }

func testGuests(t *testing.T, k *kit, jars string) {
	for _, p := range visitors {
		t.Run(p.jar, func(t *testing.T) {
			var files []string
			for _, name := range append(slices.Clone(p.needs), p.jar) {
				files = append(files, filepath.Join(jars, name+".jar"))
				if _, err := os.Stat(files[len(files)-1]); err != nil {
					t.Skip(err)
				}
			}
			dir := k.pluginFolder(t, "gamemode=creative\nallow-nether=false\n", files...)
			for name, content := range map[string]string{"bukkit.yml": "settings:\n  allow-end: false\n", "plugins/Parkour/config.yml": "Scoreboard:\n  Enabled: true\n"} {
				name = filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			e := &evening{running: k.start(t, dir)}
			if strings.Contains(e.output(), "InvalidPluginException: needs API version") {
				t.Skip("the plugin is for newer versions")
			}
			e.begin()
			p.try(e)
			e.command("stop")
			e.wantEnd(exitOK)
			for line := range strings.Lines(e.output()) {
				if strings.Contains(line, "plugin call failed") || strings.Contains(line, "Could not pass event") || strings.Contains(line, "moved wrongly") {
					t.Errorf("the server said %s", line)
				}
			}
		})
	}
}

func (b bot) enters(world string) {
	b.t.Helper()
	b.until(world, func() bool { return b.World() == world })
	b.must("arrive", b.Ready(soon(b.t)))
}

// confirm gives the answer that Multiverse asks for.
func (e *evening) confirm() {
	e.Helper()
	line := e.expect(regexp.MustCompile(`Run /mv confirm \d+ to continue`), patience)
	e.command(regexp.MustCompile(`mv confirm \d+`).FindString(line))
}

func tryMultiverse(e *evening) {
	e.command("mv create arena normal -t flat")
	e.says("World 'arena' created!")
	e.alice.runs("mv tp arena")
	e.alice.enters("minecraft:arena")
	dug := beneath(e.alice.feet())
	dug.X++
	e.alice.must("dig", e.alice.Dig(soon(e.T), dug, geom.Up))
	e.command("mv unload arena")
	e.says("There are still 1 player(s) in the world!")
	e.alice.runs("mv tp world")
	e.alice.enters("minecraft:overworld")
	e.command("mv unload arena")
	e.says("World 'arena' unloaded!")
	e.command("mv load arena")
	e.says("World 'arena' loaded!")
	e.command("mv clone arena copy")
	e.says("World cloned to 'copy'!")
	for _, world := range []string{"arena", "copy"} {
		e.alice.runs("mv tp " + world)
		e.alice.enters("minecraft:" + world)
		e.alice.seesBlock(dug, "minecraft:air")
	}
	e.alice.runs("mv tp world")
	e.alice.enters("minecraft:overworld")
	e.command("mv regen copy")
	e.confirm()
	e.says("World 'copy' regenerated!")
	e.alice.runs("mv tp copy")
	e.alice.enters("minecraft:copy")
	e.alice.seesBlock(dug, "minecraft:grass_block")
	e.command("mv delete arena")
	e.confirm()
	e.says("World 'arena' deleted!")
}

func tryParkour(e *evening) {
	e.alice.runs("parkour create course demo")
	e.alice.hears("demo has been created!")
	at := e.alice.Position()
	e.alice.walk(at.X+3, at.Z)
	e.alice.runs("parkour create checkpoint demo")
	e.alice.hears("Checkpoint 1 has been set on demo!")
	e.alice.runs("parkour ready demo")
	e.alice.runs("parkour join demo")
	e.alice.until("the board of the course", func() bool { return len(e.alice.Sidebar()) > 10 })
	if e.bob.Sidebar() != nil {
		e.Error("Bob sees the board too")
	}
	e.alice.runs("parkour leave")
	e.alice.until("no board", func() bool { return e.alice.Sidebar() == nil })
}

func tryTowny(e *evening) {
	e.alice.runs("townyadmin town new Wien Alice")
	e.alice.hears("Alice created a new town called Wien")
	e.alice.runs("towny map hud")
	e.alice.until("the map", func() bool { return len(e.alice.Sidebar()) > 10 })
	first := e.alice.Sidebar()
	e.alice.runs("plot perm hud")
	e.alice.until("the rights", func() bool { return !maps.Equal(e.alice.Sidebar(), first) })
}

// refuses tells that somebody cannot dig up a block, and why.
func (b bot) refused(p geom.BlockPos, why string) {
	b.t.Helper()
	before := b.block(p)
	if err := b.Dig(soon(b.t), p, geom.Up); err == nil {
		b.t.Errorf("%s has dug up %v", b.Name(), p)
	}
	b.hears(why)
	b.seesBlock(p, before)
}

func tryClaims(e *evening) {
	e.alice.runs("adjustbonusclaimblocks Alice 500")
	e.alice.hears("New total bonus blocks: 500")
	e.alice.runs("claim 5")
	e.alice.hears("Claim created!")
	e.command("minecraft:tp Bob Alice")
	e.bob.arrives(e.alice.Position())
	dug := beneath(e.bob.feet())
	dug.X++
	e.bob.refused(dug, "You don't have Alice's permission to build here.")
	e.alice.runs("accesstrust Bob")
	e.alice.hears("Granted Bob permission to use buttons and levers in this claim.")
	e.keepsBook(2, func() {})
	e.bob.hears("You don't have Alice's permission to use that.")
	e.alice.runs("trust Bob")
	e.alice.hears("Granted Bob permission to build in this claim.")
	e.bob.must("dig", e.bob.Dig(soon(e.T), dug, geom.Up))
}

// keepsBook has Bob take a book from a lectern near him that is not his. While he reads it, that is forbidden.
func (e *evening) keepsBook(dx int32, forbid func()) {
	e.Helper()
	at := e.bob.feet()
	at.X += dx
	e.command(fmt.Sprintf("minecraft:setblock %d %d %d minecraft:lectern[has_book=true]{Book:{id:\"minecraft:written_book\",count:1,components:{"+
		"\"minecraft:written_book_content\":{title:\"T\",author:\"A\",pages:[\"a\",\"b\"]}}}}", at.X, at.Y, at.Z))
	e.bob.seesBlock(at, "minecraft:lectern")
	e.bob.must("read", e.bob.Open(soon(e.T), at, geom.Up))
	forbid()
	e.bob.must("take the book", e.bob.Choose(3))
	_, err := e.bob.Ping(soon(e.T))
	e.bob.must("wait", err)
	if e.bob.carries("minecraft:written_book") > 0 {
		e.Error("Bob took the book")
	}
	e.command(fmt.Sprintf("minecraft:data get block %d %d %d Book.id", at.X, at.Y, at.Z))
	e.says("written_book")
}

func tryMenus(e *evening) {
	e.alice.runs("dm open requirements_menu")
	e.alice.until("the menu", func() bool { return e.alice.carries("minecraft:gold_block") > 0 })
	e.alice.must("click", e.alice.Click(0, 0, client.Pickup))
	_, err := e.alice.Ping(soon(e.T))
	e.alice.must("wait", err)
	if e.alice.Cursor().Count > 0 {
		e.Error("Alice took an item out of the menu")
	}
	e.alice.must("close", e.alice.CloseWindow())
}

func tryShop(e *evening) {
	e.command("eco set Alice 1000")
	e.command("eco set Bob 1000")
	e.command("minecraft:gamemode survival Bob")
	e.command("minecraft:tp Alice 0 -60 0")
	e.command(`minecraft:setblock 2 -60 0 minecraft:chest{Items:[{Slot:0b,id:"minecraft:stone",count:64}]}`)
	e.alice.arrives(geom.Vec3{X: 0.5, Y: -60, Z: 0.5})
	chest := geom.BlockPos{X: 2, Y: -60}
	sign := geom.BlockPos{X: 2, Y: -59}
	e.alice.seesBlock(chest, "minecraft:chest")
	e.alice.must("take a sign", e.alice.Give(0, "minecraft:oak_sign", 1))
	e.alice.must("hold it", e.alice.Hold(0))
	e.alice.Sneak(true)
	time.Sleep(200 * time.Millisecond)
	_, err := e.alice.Place(soon(e.T), chest, geom.Up)
	e.alice.must("place it", err)
	e.alice.Sneak(false)
	e.alice.must("write", e.alice.Write(sign, [4]string{"", "16", "B 10:5 S", "Stone"}))
	e.alice.hears("Shop successfully created!")
	e.command("minecraft:tp Bob 0 -60 1")
	e.bob.arrives(geom.Vec3{X: 0.5, Y: -60, Z: 1.5})
	e.bob.must("buy", e.bob.Press(soon(e.T), sign, geom.Up))
	e.alice.hears("Bob bought 16 Stone for $10.")
	e.bob.until("his stone", func() bool { return e.bob.carries("minecraft:stone") == 16 })
}

func tryRegions(e *evening) {
	e.command("minecraft:tp Bob 3 -60 3")
	e.bob.arrives(geom.Vec3{X: 3.5, Y: -60, Z: 3.5})
	e.alice.runs("/pos1 -5,-64,-5")
	e.alice.runs("/pos2 5,-50,5")
	e.alice.hears("Second position set to (5, -50, 5) (1815).")
	e.alice.runs("rg define hall")
	e.alice.hears("A new region has been made named 'hall'.")
	inside := geom.BlockPos{X: 4, Y: -61, Z: 4}
	e.bob.refused(inside, "you can't break that block here")
	e.alice.runs("rg flag hall use allow")
	e.alice.hears("Region flag use set on 'hall'")
	e.keepsBook(2, func() {
		e.alice.runs("rg flag hall use")
		e.alice.hears("Region flag use removed from 'hall'")
	})
	e.alice.runs("rg addmember hall Bob")
	e.alice.hears("Region 'hall' updated with new members.")
	e.bob.must("dig", e.bob.Dig(soon(e.T), inside, geom.Up))
}
