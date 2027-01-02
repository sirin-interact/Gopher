package main

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestSceptic has a plugin that does random things on the server thread, in events and on another thread, and asks the core after
// each of them whether the plugin host remembers what is true. GOPHER_SCEPTIC is the number of its deeds.
func TestSceptic(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testSceptic(t, version) })
	}
}

// sceptical is a flat server with that plugin.
func sceptical(t *testing.T, version string) *running {
	t.Helper()
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "sceptic.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "level-type=flat\ngenerate-structures=false\ndifficulty=normal\nview-distance=4\nsimulation-distance=4\nspawn-protection=0\n", jar)
	r := k.start(t, dir)
	t.Cleanup(func() {
		reports, _ := filepath.Glob(filepath.Join(dir, ".gopher", "crash", "*"))
		for _, name := range reports {
			report, _ := os.ReadFile(name)
			t.Logf("%s:\n%s", name, report)
		}
	})
	for _, line := range []string{"gamerule spawn_mobs false", "gamerule immediate_respawn true", "setworldspawn 0 -60 0"} {
		r.command("minecraft:" + line)
	}
	return r
}

// dismiss ends the server, which must neither have complained nor still hold somebody who has gone.
func (r *running) dismiss() {
	r.Helper()
	r.command("sceptic weigh")
	r.expect(regexp.MustCompile(`(?m)^.*The plugin host needs.*$`), startLimit)
	r.command("stop")
	r.wantEnd(exitOK)
	for line := range strings.Lines(r.output()) {
		switch {
		case strings.Contains(line, "The world minecraft:passing stays: "): // it was closed in the middle of something
		case strings.Contains(line, "The plugin host is gone"), strings.Contains(line, "plugin host lost"): // by the test itself
		case strings.Contains(line, "that have gone") && !strings.Contains(line, " 0 are left"), strings.Contains(line, " ERROR]"), strings.Contains(line, "panic"),
			strings.Contains(line, "Could not pass event"), strings.HasPrefix(line, "\tat "),
			strings.Contains(line, "cannot see the memory of the worlds"):
			r.Errorf("the server said %.900s", line)
		case strings.Contains(line, "The sceptic did"), strings.Contains(line, "that have gone"), strings.Contains(line, "The plugin host needs"):
			r.Logf("%s", line)
		}
	}
}

// TestNobodyStays: the plugin host must forget players, beings and worlds that have gone, whatever plugins have done with them.
// GOPHER_GUESTS and GOPHER_HERD are how many come and go.
func TestNobodyStays(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) {
			r := sceptical(t, version)
			guests, _ := strconv.Atoi(cmp.Or(os.Getenv("GOPHER_GUESTS"), "30"))
			herd, _ := strconv.Atoi(cmp.Or(os.Getenv("GOPHER_HERD"), "20000"))
			r.join(client.Options{Name: "Alice", View: 2, Lenient: true})
			r.command("sceptic emigrate Alice")
			r.says("Everybody has emigrated")
			r.command("sceptic welcome")
			var crowd sync.WaitGroup
			for i := range 5 {
				crowd.Go(func() {
					for n := i; n < guests; n += 5 {
						b, err := r.dial(client.Options{Name: fmt.Sprint("Guest", n%1000), View: 2, Lenient: true})
						if err != nil {
							t.Errorf("guest %d: %v", n, err)
							return
						}
						b.Close()
					}
				})
			}
			crowd.Wait()
			r.command(fmt.Sprint("sceptic herd ", herd))
			r.expect(regexp.MustCompile(`The herd has gone`), startLimit+time.Duration(herd)*time.Millisecond)
			r.dismiss()
		})
	}
}

// TestOddItems: the code of Minecraft refuses some values that saved items may have. Plugins that look into the server go on beside them,
// and the items keep the values.
func TestOddItems(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) {
			r := sceptical(t, version)
			r.orders("setblock 0 -50 0 chest", "forceload add 0 0")
			r.orders(`data modify block 0 -50 0 Items append value {Slot:0b,id:"minecraft:stone",count:3,components:{"minecraft:use_cooldown":{seconds:0f}}}`)
			alice := r.join(client.Options{Name: "Alice", View: 2, Lenient: true})
			r.orders("item replace entity Alice hotbar.0 from block 0 -50 0 container.0", "item replace entity Alice hotbar.1 with dirt 7")
			alice.until("the odd item", func() bool { return alice.carries("minecraft:stone") == 3 })
			r.command("sceptic odd Alice")
			r.says("The odd item is seen")
			if now := r.asks("data get entity Alice Inventory[0]")[0]; !strings.Contains(now, "seconds: 0.0f") || !strings.Contains(now, `word: "odd"`) || !strings.Contains(now, "count: 6") {
				t.Errorf("the item has become %s", now)
			}
			r.dismiss()
		})
	}
}

func testSceptic(t *testing.T, version string) {
	r := sceptical(t, version)
	alice := r.join(client.Options{Name: "Alice", View: 4})
	for _, step := range [][2]string{{"arena", "The arena is closed"}, {"command", "The command is seen"}, {"follow", "The official ones follow"}, {"window", "The window is"}} {
		r.command("sceptic " + step[0] + " Alice")
		r.says(step[1])
	}
	alice.Close()
	rounds, _ := strconv.Atoi(cmp.Or(os.Getenv("GOPHER_SCEPTIC"), "600"))
	over := make(chan struct{})
	var bots sync.WaitGroup
	for i := range 3 {
		dice := rand.New(rand.NewPCG(7, uint64(i)))
		b := r.join(client.Options{Name: fmt.Sprint("Bot", i), View: 4})
		bots.Go(func() {
			for {
				select {
				case <-over:
					return
				case <-time.After(50 * time.Millisecond):
				}
				if b.Err() != nil || dice.IntN(100) == 0 {
					b.Close()
					if again, err := r.dial(client.Options{Name: b.Name(), View: 4}); err == nil {
						b.Bot = again
					}
					continue
				}
				switch dice.IntN(6) {
				case 0:
					_ = b.Hold(dice.IntN(9))
				case 1:
					_ = b.Click(dice.IntN(27), int8(dice.IntN(2)), client.Pickup)
				case 2:
					_ = b.CloseWindow()
				case 3:
					if near := b.Entities(); len(near) > 0 {
						_ = b.Attack(near[dice.IntN(len(near))].ID)
					}
				}
			}
		})
	}
	verdict := func() {
		r.expect(regexp.MustCompile(`(?m)^.*The sceptic did.*$`), time.Duration(rounds)*50*time.Millisecond+startLimit)
		if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
			r.says("The sceptic reads blocks where they are") // or it has asked for each of them, which nobody would notice
		}
	}
	doubt := fmt.Sprintf("sceptic %d 4 %s", rounds, os.Getenv("GOPHER_DEED"))
	r.command(doubt)
	verdict()
	host, err := os.FindProcess(javaBelow(r.cmd.Process.Pid)) // the next one knows nothing of what is in the worlds
	if err == nil {
		err = host.Kill()
	}
	if err != nil {
		t.Fatal(err)
	}
	r.expect(regexp.MustCompile(`The plugins are back after`), startLimit)
	r.command(doubt)
	verdict()
	close(over)
	bots.Wait()
	r.command(fmt.Sprintf("sceptic beside %d", rounds/4))
	verdict()
	for _, name := range []string{"Bot0", "Bot1", "Bot2"} {
		r.command("minecraft:kick " + name)
	}
	r.dismiss()
}
