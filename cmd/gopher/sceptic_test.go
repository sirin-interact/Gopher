package main

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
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

func testSceptic(t *testing.T, version string) {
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
	r.command("sceptic weigh")
	r.expect(regexp.MustCompile(`(?m)^.*The plugin host needs.*$`), startLimit)
	r.command("stop")
	r.wantEnd(exitOK)
	for line := range strings.Lines(r.output()) {
		if strings.Contains(line, "The sceptic did") || strings.Contains(line, "that have gone") || strings.Contains(line, "The plugin host needs") {
			t.Logf("%s", line)
			if strings.Contains(line, "that have gone") && !strings.Contains(line, " 0 are left") {
				t.Error("the plugin host keeps them")
			}
		} else if strings.Contains(line, " ERROR]") || strings.Contains(line, "panic") || strings.Contains(line, "Could not pass event") || strings.HasPrefix(line, "\tat ") {
			t.Errorf("the server said %.900s", line)
		}
	}
}
