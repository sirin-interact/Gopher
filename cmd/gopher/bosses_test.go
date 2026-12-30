package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	fightLimit = 3 * time.Minute // for what a fight is about to bring, on a busy machine
	hurry      = "tick rate 100"
	raiders    = "@e[type=#minecraft:raiders]"
	theDragon  = "@e[type=minecraft:ender_dragon]"
)

var countLine = regexp.MustCompile(`(?m)^.*Test (?:failed|passed.*?(\d+))$`)

// count asks the server how many entities a selector finds. The dead are none of them.
func (r *running) count(selector string) int {
	r.Helper()
	r.command("execute if entity " + selector)
	n, _ := strconv.Atoi(countLine.FindStringSubmatch(r.expect(countLine, patience))[1])
	return n
}

func (r *running) waitFor(what string, ok func() bool) {
	r.Helper()
	for end := time.Now().Add(fightLimit); !ok(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(end) {
			r.Fatalf("it never comes to %s", what)
		}
	}
}

// strikes has a bot do harm to whom a selector finds, however far away.
func (r *running) strikes(by bot, selector string, points int) {
	r.command(fmt.Sprintf("execute as %s run damage @s %d minecraft:player_attack by %s", selector, points, by.Name()))
}

// claimed is what a villager remembers of a place that it has claimed, for those without a will of their own to find one.
func claimed(what string, at geom.BlockPos) string {
	return fmt.Sprintf(`Brain:{memories:{"minecraft:%s":{value:{dimension:"minecraft:overworld",pos:[I;%d,%d,%d]}}}}`, what, at.X, at.Y, at.Z)
}

// TestRaid lets a wave come from as far away as it does, with the usual settings, and stops the server in the middle.
func TestRaid(t *testing.T) {
	for _, version := range []string{provision.Versions()[0], newest()} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			k := endToEnd(t, version)
			dir := k.folder(t, "difficulty=easy\n")
			r := k.start(t, dir)
			r.command("gamerule spawn_mobs false")
			alice := r.join(client.Options{Name: "Alice"})
			r.command("setblock 0 -60 0 bell")
			r.command("setblock 1 -60 0 red_bed[facing=north,part=head]")
			r.command("setblock 1 -60 1 red_bed[facing=north,part=foot]")
			for x := range 3 {
				r.command(fmt.Sprintf("summon villager %d.5 -60 -2.5 {NoAI:1b,PersistenceRequired:1b,Invulnerable:1b,%s}", 3*x-3, claimed("meeting_point", geom.BlockPos{Y: -60})))
			}
			r.command("tp Alice 6.5 -60 6.5")
			r.command("effect give Alice resistance infinite 255")
			r.command("effect give Alice bad_omen 1000 0")
			r.command(hurry)
			r.waitFor("a raid", func() bool { return alice.BossBars() == 1 && r.count(raiders) > 0 })
			r.waitFor("raiders in the village", func() bool { return r.count("@e[type=#minecraft:raiders,x=0,y=-60,z=0,distance=..24]") > 0 })
			came := r.count(raiders)
			r.stop()

			r = k.start(t, dir)
			alice = r.join(client.Options{Name: "Alice"})
			alice.until("the bar again", func() bool { return alice.BossBars() == 1 })
			if n := r.count(raiders); n != came {
				t.Errorf("%d of %d raiders are back", n, came)
			}
			r.command(hurry)
			r.waitFor("the end of the raid", func() bool {
				r.strikes(alice, raiders, 1000)
				return alice.BossBars() == 0
			})
			if n := r.count("@a[nbt={active_effects:[{id:\"minecraft:hero_of_the_village\"}]}]"); n != 1 {
				t.Errorf("%d heroes", n)
			}
			r.stop()
		})
	}
}

// podiumOf counts the blocks of the way home and the eggs in the middle of the End.
func (b bot) podiumOf() (portals, eggs int) {
	for x := int32(-4); x <= 4; x++ {
		for z := int32(-4); z <= 4; z++ {
			for y := int32(40); y < 100; y++ {
				switch b.block(geom.BlockPos{X: x, Y: y, Z: z}) {
				case "minecraft:end_portal":
					portals++
				case "minecraft:dragon_egg":
					eggs++
				}
			}
		}
	}
	return portals, eggs
}

// TestDragon fights the dragon of the End, whose owner wants an egg from each of them, and calls the next one.
func TestDragon(t *testing.T) {
	for _, version := range []string{provision.Versions()[0], newest()} {
		t.Run(version, func(t *testing.T) {
			k := endToEnd(t, version)
			dir := k.landFolder(t, "difficulty=easy\n")
			settings := filepath.Join(dir, "config", "paper-world-defaults.yml")
			if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settings, []byte("entities:\n  behavior:\n    ender-dragons-death-always-places-dragon-egg: true\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var alice bot
			start := func() (r *running) {
				r = k.startLand(t, dir)
				r.command("gamerule spawn_mobs false")
				alice = r.join(client.Options{Name: "Alice", View: 8})
				r.command("execute in minecraft:the_end run tp Alice 0.5 80 20.5")
				alice.goes("the end", func(geom.BlockPos) bool { return alice.World() == "minecraft:the_end" })
				alice.looksAround()
				r.command(hurry)
				r.waitFor("a dragon", func() bool { return r.count(theDragon) == 1 && alice.BossBars() == 1 })
				return r
			}
			slay := func(r *running, eggs int) {
				t.Helper()
				r.waitFor("the end of the dragon", func() bool {
					r.strikes(alice, theDragon, 60)
					return alice.BossBars() == 0
				})
				_, err := alice.Ping(soon(t))
				alice.must("wait", err)
				if n, lie := alice.podiumOf(); n != 20 || lie != eggs {
					t.Errorf("the dragon leaves %d blocks of a portal and %d eggs, not %d", n, lie, eggs)
				}
			}
			start().stop()
			r := start()
			slay(r, 1)
			r.command("kill @e[type=!minecraft:player,type=!minecraft:end_crystal]") // nothing can be put where orbs and clouds are
			r.command("tick rate 20")
			var portal geom.BlockPos
			for y := int32(40); y < 100; y++ {
				if at := (geom.BlockPos{X: 1, Y: y}); alice.block(at) == key.Key("minecraft:end_portal") {
					portal = at
				}
			}
			alice.must("take crystals", alice.Give(0, "minecraft:end_crystal", 4))
			alice.must("hold them", alice.Hold(0))
			for _, side := range [][2]int32{{3, 0}, {-3, 0}, {0, 3}, {0, -3}} {
				r.command(fmt.Sprintf("execute in minecraft:the_end run tp Alice %d %d %d", 2*side[0], portal.Y+1, 2*side[1]))
				alice.until("the podium", func() bool { at := alice.feet(); return at.X == 2*side[0] && at.Z == 2*side[1] })
				alice.must("put a crystal down", alice.Press(soon(t), geom.BlockPos{X: side[0], Y: portal.Y, Z: side[1]}, geom.Up))
			}
			r.command(hurry)
			r.waitFor("the next dragon", func() bool { return r.count(theDragon) == 1 && alice.BossBars() == 1 })
			slay(r, 2)
			r.stop()
		})
	}
}
