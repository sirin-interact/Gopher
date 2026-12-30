package main

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestWrecker has every kind of being, players who fight, feed and ride them, and a plugin that removes, kills, moves and changes them in the
// middle of whatever they do. The server has to go on, and to come back afterwards. GOPHER_WRECKER=60 does it on every
// version, twice and for a minute.
func TestWrecker(t *testing.T) {
	versions := []string{newest()}
	if os.Getenv("GOPHER_WRECKER") != "" {
		versions = provision.Versions()
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { testWrecker(t, version) })
	}
}

func testWrecker(t *testing.T, version string) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "wrecker.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "level-type=flat\ngenerate-structures=false\ndifficulty=hard\nview-distance=4\nsimulation-distance=4\nspawn-protection=0\n", jar)
	seconds, _ := strconv.Atoi(cmp.Or(os.Getenv("GOPHER_WRECKER"), "4"))
	for i := range 2 {
		r := k.start(t, dir)
		if i == 0 || os.Getenv("GOPHER_WRECKER") != "" {
			r.wreck(time.Duration(seconds) * time.Second)
		}
		r.command("wrecker")
		r.says("The wrecker did")
		r.command("stop")
		r.wantEnd(exitOK)
		for line := range strings.Lines(r.output()) {
			if slices.ContainsFunc([]string{"panic", "goroutine ", "has crashed", "crash report", "Could not pass event", "Exception", "plugin call failed", " ERROR]"}, func(word string) bool { return strings.Contains(line, word) }) {
				t.Errorf("the server said %.600s", line)
			}
			if strings.Contains(line, "The wrecker did") {
				t.Logf("%s", line)
			}
		}
		if t.Failed() {
			return
		}
	}
}

var wreckerGear = strings.Fields(`
	saddle lead wheat carrot bone cod bucket water_bucket shears golden_apple gold_ingot diamond hay_block chest white_carpet wolf_armor slime_ball bamboo sweet_berries amethyst_shard
	iron_axe diamond_sword brush flint_and_steel red_dye bow snowball wind_charge zombie_spawn_egg villager_spawn_egg carrot_on_a_stick splash_potion[potion_contents=weakness]
`)

func (r *running) wreck(long time.Duration) {
	r.Helper()
	const crowd = 12
	var kinds []string
	for i := range r.kit.data.Entities {
		if about := &r.kit.data.Entities[i]; about.Is("Mob") {
			kinds = append(kinds, string(about.Key))
		}
	}
	for _, line := range []string{"gamerule spawn_mobs false", "gamerule immediate_respawn true", "gamerule keep_inventory true", "setworldspawn 0 -60 0", "gamemode survival @a"} {
		r.command("minecraft:" + line)
	}
	end, dice := time.Now().Add(long), rand.New(rand.NewPCG(3, 3))
	var bots sync.WaitGroup
	for i := range crowd {
		b, own := r.join(client.Options{Name: fmt.Sprint("Bot", i), View: 4}), rand.New(rand.NewPCG(4, uint64(i)))
		bots.Go(func() {
			for time.Now().Before(end) && b.Err() == nil {
				near := slices.DeleteFunc(b.Entities(), func(e client.Entity) bool { return e.ID == b.Self() })
				for range min(len(near), 4) {
					id := near[own.IntN(len(near))].ID
					_ = b.Hold(own.IntN(9))
					switch own.IntN(6) {
					case 0, 1:
						_ = b.Attack(id)
					case 2:
						_ = b.GetOff()
					case 3:
						_ = b.OpenVehicle()
					default:
						_ = b.Meet(id)
					}
				}
				time.Sleep(50 * time.Millisecond)
			}
		})
	}
	r.command("wrecker 12")
	for round := 0; time.Now().Before(end); round++ {
		who := fmt.Sprint("Bot", dice.IntN(crowd))
		near := fmt.Sprintf("minecraft:execute at %s run ", who)
		kind := kinds[dice.IntN(len(kinds))]
		lines := []string{
			near + "summon " + kind + " ~2 ~ ~1", near + "summon " + kind + " ~ ~ ~2 {IsBaby:1b,Age:-40}", near + "summon " + kind + " ~ ~ ~ {Tame:1b,InLove:600,PersistenceRequired:1b}",
			fmt.Sprintf("minecraft:item replace entity %s hotbar.%d with %s 4", who, dice.IntN(9), wreckerGear[dice.IntN(len(wreckerGear))]),
			fmt.Sprintf("minecraft:tp %s %d -60 %d", who, dice.IntN(40)-20, dice.IntN(40)-20),
		}
		for _, line := range lines {
			r.command(line)
		}
		switch round % 25 {
		case 3:
			r.command(fmt.Sprintf("minecraft:time set %d", dice.IntN(24000)))
		case 8:
			r.command(near + "fill ~3 ~ ~3 ~7 ~ ~7 " + []string{"water", "lava", "powder_snow", "stone", "air"}[dice.IntN(5)])
		case 12:
			r.command("minecraft:ride " + who + " mount @e[type=!player,sort=random,limit=1]")
		case 16:
			r.command("minecraft:save-all")
		case 20:
			r.command("minecraft:difficulty " + []string{"peaceful", "easy", "hard", "hard"}[dice.IntN(4)])
		case 24:
			r.command("minecraft:kill @e[type=!player,distance=0..,sort=random,limit=80]")
		}
		time.Sleep(100 * time.Millisecond)
	}
	r.command("wrecker 0")
	bots.Wait()
}
