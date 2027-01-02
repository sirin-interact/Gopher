package main

import (
	"bytes"
	"errors"
	"io"
	"net"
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
	folder := k.pluginFolder(t, "max-players=1\nenable-code-of-conduct=true\nbug-report-link=https://bugs.example\nstatus-contact-details=owner@doorman.example\n", jar)
	if err := errors.Join(os.Mkdir(filepath.Join(folder, conductFolder), 0o755),
		os.WriteFile(filepath.Join(folder, conductFolder, "en_us.txt"), []byte("Be nice to the doorman"), 0o644)); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, folder)
	if r.status(); version == newest() {
		r.says("ask owner@doorman.example about the server")
	}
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
	(&insider{running: r}).gets(seen, "commands", "trigger")
	if seen.has("commands", "random") {
		t.Error("the plugin could not take a command away")
	}
	first := alice
	alice = r.join(client.Options{Name: "Alice"})
	r.says("Alice is sent away for DUPLICATE_LOGIN")
	r.says("Alice leaves, KICKED")
	r.says("Alice has gone, 127.0.0.1")
	<-first.Done()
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
	showToTraveller(r)
	r.command("stop")
	r.wantEnd(exitOK)
	if strings.Contains(r.output(), "Could not pass event") || strings.Contains(r.output(), "[missing]") {
		t.Error("an event did not work")
	}
}

// TestDoormanBehindAProxy has a player who comes through a proxy like HAProxy, which says first for whom it speaks.
func TestDoormanBehindAProxy(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testDoormanBehindAProxy(t, version) })
	}
}

func testDoormanBehindAProxy(t *testing.T, version string) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "doorman.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	folder := k.pluginFolder(t, "", jar)
	if err := errors.Join(os.MkdirAll(filepath.Join(folder, "config"), 0o755),
		os.WriteFile(filepath.Join(folder, "config", "paper-global.yml"), []byte("_version: 32\nproxies:\n  proxy-protocol: true\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, folder)
	front, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer front.Close()
	server, sockets := r.addr, make(chan net.Addr, 1)
	go func() {
		client, err := front.Accept()
		if err != nil {
			return
		}
		defer client.Close()
		back, err := net.Dial("tcp", server)
		if err != nil {
			t.Error(err)
			return
		}
		defer back.Close()
		sockets <- back.LocalAddr()
		io.WriteString(back, "PROXY TCP4 198.51.100.7 192.0.2.1 5000 25565\r\n")
		go io.Copy(back, client)
		io.Copy(client, back)
	}()
	r.addr = front.Addr().String()
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	proxy := (<-sockets).String()
	for _, step := range []string{"early", "late", "guest", "player"} {
		r.says(step + " through " + proxy + " for 198.51.100.7")
	}
	r.command("stop")
	r.wantEnd(exitOK)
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
	r.says("links with https://bugs.example")
	r.says("Traveller shows nothing")
	r.says("Traveller comes aside")
	for _, line := range []string{"the word is swordfish, Traveller", "called with marlin, same: true", "no ticket: true", "ticket 42",
		"pack SUCCESSFULLY_LOADED 00000000-0000-0001-0000-000000000002", "listens to [doorman:bell]", "guest Traveller rings dong after ding"} {
		r.says(line)
	}
	mu.Lock()
	for packet, part := range map[string]string{"reset_chat": "", "clear_dialog": "", "store_cookie": "doorman:ticket", "server_links": "https://doorman.example/rules", "code_of_conduct": "Be nice to the doorman",
		"custom_report_details": "front", "resource_pack_push": "https://packs.example/a.zip"} {
		if b, ok := got[packet]; !ok || !bytes.Contains(b, []byte(part)) {
			r.Errorf("the client got %q as %s", b, packet)
		}
	}
	mu.Unlock()
	r.says("Traveller listens in the game to [doorman:bell]")
	b.must("arrive", b.Ready(soon(r.T)))
	r.command("again Traveller")
	r.says("cookie of Traveller: none")
	r.says("Traveller is back, online: false")
	r.says("goes on, connected: true")
	r.says("Traveller listens in the game to [doorman:bell]")
	b.must("arrive again", b.Ready(soon(r.T)))
	r.command("again Traveller far.example")
	r.says("cookie of Traveller: wax")
	<-b.Done()
	if err := b.Err(); err == nil || !strings.Contains(err.Error(), "transferred to far.example:25567") {
		r.Errorf("Traveller has left with %v", err)
	}
	r.says("Traveller has gone")
}

// showToTraveller uses what the client of a player can do in the game, by commands and by the plugin.
func showToTraveller(r *running) {
	r.Helper()
	version := r.kit.data
	seen := &trace{names: version.Packets["play.clientbound"]}
	b := r.join(client.Options{Name: "Friend", Record: seen.record})
	a := r.join(client.Options{Name: "Owner"}) // for whom there is always room
	b.must("arrive", b.Ready(soon(r.T)))
	r.command("show Friend Owner")
	for _, line := range []string{"lists true true false false true", "waypoint Color:[argb0xFF102030] doorman:bell", "idle for a second: false",
		"pack status null", "pack in the game SUCCESSFULLY_LOADED, status SUCCESSFULLY_LOADED"} {
		r.says(line)
	}
	r.command("waypoint modify Owner color hex 00ff80")
	r.says("Waypoint color is now 00FF80")
	r.command("waypoint list")
	r.says("2 waypoint(s) in minecraft:overworld")
	for packet, part := range map[string]string{"custom_chat_completions": "doorbell", "player_look_at": "", "hurt_animation": "", "waypoint": "\x00\xff\x80"} {
		(&insider{running: r}).gets(seen, packet, part)
	}
	if version.Version.Protocol >= 777 {
		r.command("posteffect add Friend minecraft:invert")
		r.says("Added post effect minecraft:invert to Friend")
		(&insider{running: r}).gets(seen, "post_effects", "minecraft:invert")
	}
	a.Close()
	r.says("Owner has gone")
	r.command("transfer third.example 25570 Friend")
	r.says("Transferring Friend to third.example:25570")
	<-b.Done()
	if err := b.Err(); err == nil || !strings.Contains(err.Error(), "transferred to third.example:25570") {
		r.Errorf("Friend has left with %v", err)
	}
}
