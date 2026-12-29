package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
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
	refused("Nomad", "transferred to next.example:25566")
	talkToTraveller(r)
	r.command("stop")
	r.wantEnd(exitOK)
	if strings.Contains(r.output(), "Could not pass event") || strings.Contains(r.output(), "[missing]") {
		t.Error("an event did not work")
	}
}

// talkToTraveller lets the plugin use everything that a client understands while it is being configured, twice.
func talkToTraveller(r *running) {
	r.Helper()
	var mu sync.Mutex
	got := map[string][]byte{}
	names := r.kit.data.Packets["configuration.clientbound"]
	words := []string{"swordfish", "marlin"}
	b := r.join(client.Options{Name: "Traveller", Channels: []string{"doorman:bell"},
		Reply: func(_ string, data []byte) []byte { return append([]byte("dong after "), data...) },
		Dialog: func(d client.Dialog) *client.Answer {
			word := words[0]
			words = words[1:]
			return &client.Answer{Fields: map[string]any{d.Inputs[0].Key: word}, After: 100 * time.Millisecond}
		},
		Record: func(state string, clientbound bool, b []byte) {
			if state == "configuration" && clientbound {
				mu.Lock()
				defer mu.Unlock()
				got[names[wire.NewReader(b).VarInt()]] = bytes.Clone(b)
			}
		}})
	r.says("Traveller comes aside")
	for _, line := range []string{"the word is swordfish, Traveller", "called with marlin, same: true", "no ticket: true", "ticket 42",
		"pack SUCCESSFULLY_LOADED 00000000-0000-0001-0000-000000000002", "listens to [doorman:bell]", "guest Traveller rings dong after ding"} {
		r.says(line)
	}
	mu.Lock()
	for packet, part := range map[string]string{"reset_chat": "", "clear_dialog": "", "store_cookie": "doorman:ticket", "server_links": "https://doorman.example/rules",
		"custom_report_details": "front", "resource_pack_push": "https://packs.example/a.zip"} {
		if b, ok := got[packet]; !ok || !bytes.Contains(b, []byte(part)) {
			r.Errorf("the client got %q as %s", b, packet)
		}
	}
	mu.Unlock()
	b.must("arrive", b.Ready(soon(r.T)))
	r.command("again Traveller")
	r.says("cookie of Traveller: none")
	r.says("Traveller is back, online: false")
	r.says("goes on, connected: true")
	b.must("arrive again", b.Ready(soon(r.T)))
	r.command("again Traveller far.example")
	r.says("cookie of Traveller: wax")
	<-b.Done()
	if err := b.Err(); err == nil || !strings.Contains(err.Error(), "transferred to far.example:25567") {
		r.Errorf("Traveller has left with %v", err)
	}
}
