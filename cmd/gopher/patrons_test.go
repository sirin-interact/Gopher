package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// patrons are plugins that change how a server is played. Their files are only used when they are in GOPHER_PLUGINS.
// again looks for what has to be left after a restart.
var patrons = []struct {
	jar   string
	needs []string
	files map[string]string
	try   func(*insider)
	again func(*insider)
}{
	{"skript", nil, map[string]string{"plugins/Skript/scripts/shop.sk": shopScript}, tryScript, func(e *insider) {
		e.alice.runs("coins")
		e.alice.hears("You have 75 coins")
	}},
	{"coreprotect", nil, nil, tryRollback, func(e *insider) {
		e.alice.runs("co lookup u:Bob t:1h")
		e.alice.hears("broke clay")
	}},
	{"quickshop-hikari", []string{"vaultunlocked", "essentialsx"}, map[string]string{"plugins/QuickShop-Hikari/config.yml": "auto-report-errors: false\n"},
		tryChestShop, func(e *insider) { buys(e, "$937") }},
	{"smartspawner", []string{"vaultunlocked", "essentialsx"}, nil, trySpawners, func(e *insider) {
		e.command("tp Alice 0 -60 0")
		e.alice.arrives(geom.Vec3{X: 0.5, Y: -60, Z: 0.5})
		e.toAlice.forget()
		e.alice.must("open", e.alice.Open(soon(e.T), spawnerAt, geom.West))
		e.gets(e.toAlice, "open_screen", "2 ")
	}},
	{"auraskills", nil, nil, trySkills, func(e *insider) {
		e.command("sk xp add Alice mining 5000 -s")
		e.alice.hears("Skill Level Up")
	}},
	{"levelledmobs", nil, nil, tryLevels, func(*insider) {}},
	{"lifestealz", nil, nil, tryHearts, func(e *insider) {
		e.alice.runs("hearts")
		e.alice.hears("12 hearts")
	}},
	{"crazycrates", nil, nil, tryCrates, func(e *insider) {
		e.alice.runs("keys")
		e.alice.hears("2 keys")
	}},
}

const shopScript = `
on first join:
    set {coins::%player's uuid%} to 100

command /coins:
    trigger:
        send "You have %{coins::%player's uuid%}% coins" to player

command /addcoins <player> <integer>:
    permission: skript.op
    trigger:
        add arg-2 to {coins::%arg-1's uuid%}
        send "Gave %arg-2% coins to %arg-1%" to sender

command /shop:
    trigger:
        set {_menu} to a new chest inventory with 3 rows named "Shop"
        set slot 13 of {_menu} to diamond named "A diamond"
        open {_menu} to player

on inventory click:
    name of event-inventory is "Shop"
    cancel event
    if index of event-slot is 13:
        remove 25 from {coins::%player's uuid%}
        give 1 diamond to player
        send "Bought!" to player

command /later:
    trigger:
        wait 1 second
        send "It is later" to player

on break of clay:
    cancel event
    set event-block to stone
    send "Lucky you" to player

on right click with stick:
    spawn a zombie at location 2 blocks in front of player
    set display name of last spawned zombie to "Boss"

on death of zombie:
    clear drops
    add 3 gold ingots to drops
    if attacker is a player:
        send "You killed a %victim%" to attacker
`

// unsupported are the words of plugins, and about them, that are not made for a version.
var unsupported = regexp.MustCompile(`InvalidPluginException: needs API version|is not loaded: it needs server internals|Minecraft \S+ is not supported\.`)

func TestPatrons(t *testing.T) { withGate(t, testPatrons) }

func testPatrons(t *testing.T, k *kit, jars string) {
	for _, p := range patrons {
		t.Run(p.jar, func(t *testing.T) {
			var files []string
			for _, name := range append(slices.Clone(p.needs), p.jar) {
				files = append(files, filepath.Join(jars, name+".jar"))
				if _, err := os.Stat(files[len(files)-1]); err != nil {
					t.Skip(err)
				}
			}
			dir := k.pluginFolder(t, "difficulty=normal\n", files...)
			own := map[string]string{
				"plugins/bStats/config.yml":           "enabled: false\n",
				"plugins/faststats/config.properties": "configVersion=3\nenabled=false\nserverId=00000000-0000-4000-8000-000000000000\n",
			}
			for _, files := range []map[string]string{own, p.files} {
				for name, content := range files {
					name = filepath.Join(dir, filepath.FromSlash(name))
					if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, visit := range []func(*insider){p.try, p.again} {
				e := &insider{running: k.start(t, dir)}
				if why := unsupported.FindString(e.output()); why != "" {
					t.Skip(why)
				}
				e.alice, e.toAlice = e.enter("Alice")
				e.bob, e.toBob = e.enter("Bob")
				e.command("op Alice")
				visit(e)
				e.command("stop")
				e.wantEnd(exitOK)
				for line := range strings.Lines(e.output()) {
					for _, bad := range []string{"plugin call failed", "Could not pass event", "moved wrongly", "could not be sent to the players", "This may only be done"} {
						if strings.Contains(line, bad) {
							t.Errorf("the server said %s", line)
						}
					}
				}
			}
		})
	}
}

// settle puts both players next to a place where nothing disturbs them.
func (e *insider) settle(commands ...string) {
	e.Helper()
	for _, command := range append([]string{"gamerule spawn_mobs false", "kill @e[type=!player]", "tp Alice 0 -60 0", "tp Bob 1 -60 2", "gamemode survival Alice", "gamemode survival Bob"}, commands...) {
		e.command("minecraft:" + command)
	}
	e.alice.arrives(geom.Vec3{X: 0.5, Y: -60, Z: 0.5})
	e.bob.arrives(geom.Vec3{X: 1.5, Y: -60, Z: 2.5})
}

// takes gives something to a player, who then holds it.
func (e *insider) takes(b bot, what string) {
	e.Helper()
	name, _, _ := strings.Cut(what, "[")
	e.command("minecraft:give " + b.Name() + " " + what)
	b.until(what, func() bool { return b.carries(key.Key(name)) > 0 })
	b.holds(key.Key(name))
}

func (b bot) holds(name key.Key) {
	b.t.Helper()
	b.must("hold "+string(name), b.Hold(slices.IndexFunc(b.Slots()[firstHotbar:], func(s layout.Stack) bool {
		return s.Count > 0 && s.Item == int32(b.k.data.ID("minecraft:item", name))
	})))
}

func tryScript(e *insider) {
	e.settle("setblock 1 -60 1 clay")
	e.alice.runs("coins")
	e.alice.hears("You have 100 coins")
	e.alice.runs("addcoins Bob 50")
	e.alice.hears("Gave 50 coins to Bob")
	e.bob.runs("addcoins Bob 50")
	e.bob.runs("coins")
	e.bob.hears("You have 150 coins")
	e.alice.runs("shop")
	e.alice.until("the menu", func() bool { return e.alice.carries("minecraft:diamond") == 1 })
	e.alice.must("click", e.alice.Click(13, 0, client.Pickup))
	e.alice.hears("Bought!")
	e.alice.until("both diamonds", func() bool { return e.alice.carries("minecraft:diamond") == 2 })
	e.alice.must("close", e.alice.CloseWindow())
	e.alice.until("her diamond", func() bool { return e.alice.carries("minecraft:diamond") == 1 })
	e.alice.runs("later")
	e.alice.hears("It is later")

	ore := geom.BlockPos{X: 1, Y: -60, Z: 1}
	e.alice.seesBlock(ore, "minecraft:clay")
	_ = e.alice.Dig(soon(e.T), ore, geom.West) // the script turns it into something else
	e.alice.hears("Lucky you")
	e.alice.seesBlock(ore, "minecraft:stone")

	e.takes(e.alice, "minecraft:stick")
	e.alice.must("use the stick", e.alice.Use())
	e.alice.sees("minecraft:zombie")
	e.takes(e.alice, "minecraft:diamond_sword[enchantments={sharpness:20}]")
	e.command("minecraft:tp Bob 30 -60 30") // he would take some of the gold
	e.alice.slays(e.alice.sees("minecraft:zombie"))
	e.alice.hears("You killed a zombie")
	e.alice.collects("minecraft:gold_ingot", 3)
}

const clickPause = 400 * time.Millisecond // some plugins do not like it faster

func tryRollback(e *insider) {
	e.settle("setblock 1 -60 1 clay", "setblock 2 -60 0 chest{Items:[{Slot:0b,id:\"minecraft:diamond\",count:20}]}")
	clay, chest := geom.BlockPos{X: 1, Y: -60, Z: 1}, geom.BlockPos{X: 2, Y: -60}
	e.bob.seesBlock(clay, "minecraft:clay")
	e.bob.must("dig", e.bob.Dig(soon(e.T), clay, geom.Up))
	e.bob.seesBlock(chest, "minecraft:chest")
	e.bob.must("open the chest", e.bob.Open(soon(e.T), chest, geom.Up))
	e.bob.must("take the diamonds", e.bob.Click(0, 0, client.QuickMove))
	e.bob.must("close the chest", e.bob.CloseWindow())
	e.bob.until("his diamonds", func() bool { return e.bob.carries("minecraft:diamond") == 20 })
	inside := func() int32 {
		e.Helper()
		e.alice.must("open the chest", e.alice.Open(soon(e.T), chest, geom.Up))
		defer func() { e.alice.must("close the chest", e.alice.CloseWindow()) }()
		return e.alice.carries("minecraft:diamond")
	}
	// It writes its log every few seconds, and refuses to look into it meanwhile.
	insists := func(command, answer string) {
		e.Helper()
		e.alice.until(answer, func() bool {
			time.Sleep(clickPause)
			e.alice.runs(command)
			ctx, cancel := context.WithTimeout(e.Context(), patience/3)
			defer cancel()
			m, err := e.alice.Hear(ctx, func(m client.Message) bool {
				return strings.Contains(m.Text, answer) || strings.Contains(m.Text, "Database busy") || strings.Contains(m.Text, "No results found")
			})
			return err == nil && strings.Contains(m.Text, answer)
		})
	}
	insists("co lookup u:Bob t:1h a:-container", "removed x20 diamond")
	insists("co rollback u:Bob t:1h r:10", "Rollback completed")
	e.alice.seesBlock(clay, "minecraft:clay")
	if n := inside(); n != 20 {
		e.Errorf("%d diamonds are back in the chest", n)
	}
	e.alice.until("an empty chest", func() bool { // what the rollback did is written later, too
		insists("co restore u:Bob t:1h r:10", "Restore completed")
		return inside() == 0
	})
	e.alice.seesBlock(clay, "minecraft:air")
}

func tryChestShop(e *insider) {
	e.settle("setblock 2 -60 0 chest{Items:[{Slot:0b,id:\"minecraft:diamond\",count:20}]}")
	e.command("eco set Alice 1000")
	e.command("eco set Bob 1000")
	e.takes(e.alice, "minecraft:diamond")
	e.alice.seesBlock(shopAt, "minecraft:chest")
	e.alice.taps(shopAt, geom.West)
	e.alice.hears("how much you wish to trade")
	e.alice.must("say the price", e.alice.Chat("10"))
	e.alice.seesBlock(geom.BlockPos{X: 1, Y: -60}, "minecraft:oak_wall_sign")
	e.gets(e.toBob, "block_entity_data", "Alice")
	buys(e, "$968.50")
	e.alice.hears("you earned $30")
}

var shopAt = geom.BlockPos{X: 2, Y: -60}

// buys has Bob buy three diamonds.
func buys(e *insider, left string) {
	e.Helper()
	e.settle()
	had := e.bob.carries("minecraft:diamond")
	e.bob.taps(shopAt, geom.South)
	e.bob.hears("how many you wish to BUY")
	e.bob.must("say how many", e.bob.Chat("3"))
	e.bob.hears("Successfully purchased")
	e.bob.until("his diamonds", func() bool { return e.bob.carries("minecraft:diamond") == had+3 })
	e.command("essentials:balance Bob")
	e.says(left)
}

func brief(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	t.Cleanup(cancel)
	return ctx
}

// taps hits a block once, without breaking it.
func (b bot) taps(p geom.BlockPos, face geom.Face) {
	b.t.Helper()
	_ = b.Dig(brief(b.t), p, face)
}

var spawnerAt = geom.BlockPos{X: 1, Y: -60}

func trySpawners(e *insider) {
	e.settle()
	const spawner = "minecraft:spawner"
	e.command("ss give Alice zombie 4")
	e.alice.until("the spawners", func() bool { return e.alice.carries(spawner) == 4 })
	e.alice.holds(spawner)
	place := func(against geom.BlockPos, face geom.Face, left int32) {
		e.Helper()
		time.Sleep(clickPause)
		_, _ = e.alice.Place(soon(e.T), against, face) // what joins the stack is not placed
		e.alice.until("one less", func() bool { return e.alice.carries(spawner) == left })
	}
	place(beneath(spawnerAt), geom.Up, 3)
	e.alice.hears("activated")
	e.alice.seesBlock(spawnerAt, spawner)
	place(spawnerAt, geom.West, 2)
	place(spawnerAt, geom.West, 1)
	e.takes(e.alice, "minecraft:diamond_pickaxe[enchantments={silk_touch:1}]")
	slowly, done := context.WithTimeout(e.Context(), time.Minute) // bots dig as if with bare hands
	defer done()
	go func() { _ = e.alice.Dig(slowly, spawnerAt, geom.West) }() // it would wait for the block to go, but the other spawners stay
	e.alice.within(time.Minute, "a spawner of the stack", func() bool {
		for _, seen := range e.alice.Entities() {
			if seen.Type == "minecraft:item" { // it may fall behind the other spawners
				e.command("minecraft:tp @e[type=item] Alice")
			}
		}
		return e.alice.carries(spawner) == 2
	})
	e.alice.seesBlock(spawnerAt, spawner)
	e.toAlice.forget()
	e.alice.must("open", e.alice.Open(soon(e.T), spawnerAt, geom.West))
	e.gets(e.toAlice, "open_screen", "2 ")
	e.alice.must("close", e.alice.CloseWindow())
}

func trySkills(e *insider) {
	e.settle("setblock 1 -60 1 clay", "setblock -1 -60 1 diamond_ore")
	e.takes(e.alice, "minecraft:diamond_pickaxe")
	e.alice.must("dig", e.alice.Dig(soon(e.T), geom.BlockPos{X: -1, Y: -60, Z: 1}, geom.East))
	e.gets(e.toAlice, "boss_event", "Mining XP")
	e.takes(e.alice, "minecraft:diamond_sword[enchantments={sharpness:20}]")
	e.command("minecraft:summon zombie 3 -60 3")
	e.alice.slays(e.alice.sees("minecraft:zombie"))
	e.gets(e.toAlice, "boss_event", "Fighting XP")
	e.command("sk xp add Alice mining 80")
	e.alice.hears("Skill Level Up")
	e.alice.runs("skills")
	e.gets(e.toAlice, "open_screen", "Your Skills")
	e.alice.must("close", e.alice.CloseWindow())
}

func tryLevels(e *insider) {
	e.settle()
	e.command("minecraft:effect give Alice minecraft:resistance 600 4 true") // or the zombies win
	// One zombie in twenty is a baby, and the plugin leaves the level out of their names.
	e.alice.runs("lm summon 1 wither_skeleton 30")
	e.alice.hears("Lvl.30")
	e.gets(e.toAlice, "set_entity_data", "30 ", "entity.minecraft.wither_skeleton") // the names are packets
	e.takes(e.alice, "minecraft:diamond_sword[enchantments={sharpness:40}]")
	e.alice.slays(e.alice.sees("minecraft:wither_skeleton"))
	e.command("minecraft:summon zombie 3 -60 3")
	e.alice.slays(e.alice.sees("minecraft:zombie"))
}

func tryHearts(e *insider) {
	e.settle()
	e.alice.runs("hearts")
	e.alice.hears("10 hearts")
	e.takes(e.alice, "minecraft:diamond_sword[enchantments={sharpness:40}]")
	for _, hearts := range []string{"11", "12"} {
		e.settle()
		e.alice.until("Bob", func() bool { return len(e.alice.near("minecraft:player")) > 0 })
		deaths := e.bob.Stats().Spawns
		for end := time.Now().Add(patience); e.bob.Stats().Spawns == deaths; time.Sleep(hitPause) {
			if time.Now().After(end) {
				e.Fatal("Bob does not die")
			}
			if near := e.alice.near("minecraft:player"); len(near) > 0 {
				_ = e.alice.Attack(near[0].ID)
			}
		}
		e.alice.runs("hearts")
		e.alice.hears(hearts + " hearts")
	}
	e.bob.runs("hearts")
	e.bob.hears("8 hearts")
	e.alice.runs("withdrawheart")
	e.alice.until("a heart in her hands", func() bool { return e.alice.carries("minecraft:nether_star") == 1 })
	e.alice.holds("minecraft:nether_star")
	e.alice.must("use it", e.alice.Use())
	e.alice.until("it is gone", func() bool { return e.alice.carries("minecraft:nether_star") == 0 })
}

func tryCrates(e *insider) {
	e.settle()
	e.command("crates give virtual CrateExample 3 Alice")
	e.alice.hears("3 Basic Crate Key")
	e.alice.runs("crates")
	const crate, inventorySize = 11, 46
	e.alice.until("the crates", func() bool {
		s := e.alice.Slots()
		return len(s) > inventorySize && s[crate].Count > 0
	})
	e.alice.must("open the crate", e.alice.Click(crate, 1, client.Pickup))
	e.bob.hears("Alice is opening a Basic Crate")
	e.alice.hears(" won ") // each prize has words of its own
	e.alice.runs("keys")
	e.alice.hears("2 keys")
}
