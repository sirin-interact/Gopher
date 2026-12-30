package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestPlainCommands runs commands that need the generator of the game, or go on after a restart.
func TestPlainCommands(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testPlainCommands(t, endToEnd(t, version)) })
	}
}

func testPlainCommands(t *testing.T, k *kit) {
	const patient = 4 * time.Minute
	dir := k.landFolder(t, "difficulty=peaceful\nspawn-protection=0\ngenerate-structures=true\n")
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	r.command("plugins")
	r.says("Server Plugins (0):")

	r.command("locate structure #minecraft:village")
	found := r.expect(regexp.MustCompile(`The nearest #minecraft:village \(minecraft:village_\w+\) is at \[(-?\d+), ~, (-?\d+)\]`), patient)
	r.command("locate biome minecraft:desert")
	r.expect(regexp.MustCompile(`The nearest minecraft:desert is at \[-?\d+, -?\d+, -?\d+\] \(\d+ blocks away\)|Could not find a biome of type "minecraft:desert"`), patient)
	place := regexp.MustCompile(`\[(-?\d+), ~, (-?\d+)\]`).FindStringSubmatch(found)
	t.Log("village", place[1:])

	village, _ := strconv.Atoi(place[1])
	street, _ := strconv.Atoi(place[2])
	const reach = 40
	around := fmt.Sprintf("%d %d %d %d", village-reach, street-reach, village+reach, street+reach)
	r.command("forceload add " + around)
	r.says("to be force loaded")
	for x := village - reach; x <= village+reach; x += reach {
		for z := street - reach; z <= street+reach; z += reach {
			r.loads(x, z, patient)
		}
	}
	r.command("spreadplayers " + place[1] + " " + place[2] + fmt.Sprintf(" 5 %d false @a", reach))
	r.says("Spread 1 ")
	r.command("forceload remove " + around)
	r.command("forceload add 1600 1600")
	r.says("Marked chunk [100, 100] in minecraft:overworld to be force loaded")
	alice.until("the new place", func() bool { at := int(alice.feet().X); return at >= village-reach-1 && at <= village+reach+1 })
	r.command("random value 0..1000000 test:one")
	first := r.expect(regexp.MustCompile(`Randomized value: \d+`), patience)
	r.command("random reset test:one")
	r.command("tick freeze")
	r.says("The game is frozen")
	r.command("tick query")
	r.says("Percentiles: P50: ")
	r.command("execute at Alice run particle dust")
	r.says("Can't parse particle options: field color is missing")
	r.command("execute at Alice run particle dust{color:[1.0,0.0,0.0],scale:1.0}")
	r.says("Displaying particle minecraft:dust")
	r.command(`execute at Alice run particle block{block_state:"stone"}`)
	r.says("Displaying particle minecraft:block")
	r.command("save-all flush")
	r.says("Saved the game")
	r.stop()

	r = k.startLand(t, dir)
	r.command("forceload query")
	r.says("A force loaded chunk was found in minecraft:overworld at: [100, 100]")
	r.command("random value 0..1000000 test:one")
	if again := r.expect(regexp.MustCompile(`Randomized value: \d+`), patience); strings.TrimSpace(first[strings.LastIndex(first, " "):]) != strings.TrimSpace(again[strings.LastIndex(again, " "):]) {
		t.Errorf("a sequence gives %q and then %q", first, again)
	}
	r.stop()
}
