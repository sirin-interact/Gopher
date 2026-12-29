package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestDoorman lets a plugin decide who may join and where, through the events that come before the player.
func TestDoorman(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testDoorman(t, version) })
	}
}

func testDoorman(t *testing.T, version string) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "doorman.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	r := k.start(t, k.pluginFolder(t, "max-players=1\n", jar))
	refused := func(name, why string) {
		t.Helper()
		if _, err := r.dial(client.Options{Name: name}); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s got %v, not %q", name, err, why)
		}
	}
	seen := &trace{names: k.data.Packets["play.clientbound"]}
	alice := r.join(client.Options{Name: "Alice", Record: seen.record})
	r.says("Alice knocks from 127.0.0.1 at 127.0.0.1, allowed: true")
	r.says("Alice gets ready, speaks en_us aside")
	r.says("Alice begins, new: true aside")
	alice.arrives(geom.Vec3{X: 100.5, Y: -60, Z: 100.5})
	alice.must("arrive", alice.Ready(soon(t)))
	if !seen.has("commands", "trigger") || seen.has("commands", "teammsg") {
		t.Error("the plugin could not take a command away")
	}
	refused("Bob", "multiplayer.disconnect.server_full")
	owner := r.join(client.Options{Name: "Owner"})
	r.says("room for Owner: false")
	refused("Rogue", "Not under this name")
	r.command("whitelist on")
	owner.Close()
	r.says("Owner leaves")
	r.says("Owner has gone, 127.0.0.1")
	alice.Close()
	r.says("Alice has gone, 127.0.0.1")
	refused("Bob", "multiplayer.disconnect.not_whitelisted")
	r.join(client.Options{Name: "Friend"}).Close()
	r.says("Friend was listed: false")
	r.says("Friend has gone")
	r.command("whitelist off")
	r.says("Whitelist is now turned off")
	refused("Slow", "Come back later")
	r.command("stop")
	r.wantEnd(exitOK)
	if strings.Contains(r.output(), "Could not pass event") || strings.Contains(r.output(), "[missing]") {
		t.Error("an event did not work")
	}
}
