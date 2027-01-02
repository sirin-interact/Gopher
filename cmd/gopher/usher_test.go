package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestUsher lets a plugin change what the clients of some players see of the commands.
func TestUsher(t *testing.T) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "usher.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	eachVersion(t, func(t *testing.T, k *kit) {
		own := *k
		own.args = hostOptions
		r := own.start(t, own.pluginFolder(t, "level-type=flat\ngenerate-structures=false\n", jar))
		e := &insider{running: r}
		join := func(name string) (bot, *trace) {
			seen := &trace{names: own.data.Packets["play.clientbound"]}
			return r.join(client.Options{Name: name, Record: seen.record}), seen
		}
		count := func(seen *trace) (n int) {
			seen.mu.Lock()
			defer seen.mu.Unlock()
			for _, p := range seen.packets {
				if p.name == "commands" {
					n++
				}
			}
			return n
		}

		guest, seen := join("Guest")
		r.says("CHECK Guest=async true, before false, beside true, hall [open, keys, back]")
		r.says("CHECK Guest=async false, before true, beside false, hall [open, back]")
		r.says("CHECK names of Guest=true false")
		e.gets(seen, "commands", "north0", "south", "tea", "party", "objective", "usher:hall", "minecraft:me")
		for _, hidden := range []string{"bell", "staff", "vault", "minecraft:trigger"} {
			if seen.has("commands", hidden) {
				t.Errorf("the client has read of %s", hidden)
			}
		}
		guest.must("arrive", guest.Ready(soon(t)))
		guest.must("use a command", guest.Command("hall keys 3"))
		r.says("CHECK hall=keys 3")

		seen.forget()
		r.command("again Guest")
		guest.until("the commands once more", func() bool { return count(seen) == 1 })
		if !seen.has("commands", "north1") {
			t.Error("the plugin was not asked again after the last change")
		}
		r.command("minecraft:execute in minecraft:the_nether run tp Guest 0 100 0")
		guest.until("the commands in another world", func() bool { return count(seen) == 2 })
		r.command("op Guest")
		e.gets(seen, "commands", "north1", "minecraft:gamemode")

		knot, seen := join("Knot")
		r.says("have made of the commands of Knot")
		e.gets(seen, "commands", "bell", "usher:hall", "minecraft:trigger")
		knot.must("arrive", knot.Ready(soon(t)))
		_, seen = join("Late")
		e.gets(seen, "commands", "patience")
		if n := count(seen); n != 1 {
			t.Errorf("the commands came %d times to somebody who had to wait for them", n)
		}
		r.command("stop")
		r.wantEnd(exitOK)
	})
}
