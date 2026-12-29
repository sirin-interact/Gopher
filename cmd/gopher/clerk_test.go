package main

import (
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestClerk asks a plugin about the age of chunks and the loot of containers, and lets it change what monitoring programs hear.
func TestClerk(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testClerk(t, version) })
	}
}

func testClerk(t *testing.T, version string) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "clerk.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	free, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	door := free.LocalAddr().String()
	_, port, _ := net.SplitHostPort(door)
	if err := free.Close(); err != nil {
		t.Fatal(err)
	}
	dir := k.pluginFolder(t, "motd=\\u00a7aHello\nmax-players=7\nenable-query=true\nquery.port="+port+"\n", jar)
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "paper-world-defaults.yml"), []byte("lootables: {auto-replenish: true, refresh-min: 1h}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))

	basic, full := questions(t, door)
	r.says("BASIC question from 127.0.0.1: Hello, [Alice], 1 of 7 in world aside")
	r.says("FULL question from 127.0.0.1")
	if want := "\u00a7aHello\x00SMP\x00den\x001\x007\x00"; !strings.HasPrefix(basic, want) {
		t.Errorf("got %q, want %q", basic, want)
	}
	for _, want := range []string{"version\x00" + version + "\x00", "plugins\x00", ": Clerk 1.0, draft\x00map\x00den\x00", "\x00\x01player_\x00\x00Nobody\x00\x00"} {
		if !strings.Contains(full, want) {
			t.Errorf("got %q without %q", full, want)
		}
	}

	at := geom.BlockPos{X: 2, Y: -60, Z: 2}
	place := fmt.Sprintf("%d %d %d", at.X, at.Y, at.Z)
	r.command("minecraft:tp Alice 0.5 -60 0.5")
	r.command("minecraft:setblock " + place + ` minecraft:chest{LootTable:"minecraft:chests/simple_dungeon"}`)
	alice.until("the place", func() bool { return alice.feet() == geom.BlockPos{Y: -60} })
	alice.seesBlock(at, "minecraft:chest")
	r.command("clerk chest " + place)
	r.says("enabled true, filled false, pending false, looted false, may loot true, table true")
	look := func(want, before string) {
		t.Helper()
		alice.must("open the chest", alice.Open(soon(t), at, geom.Up))
		alice.must("close the chest", alice.CloseWindow())
		if before != "" {
			r.says(before)
		}
		r.command("clerk count " + place)
		r.says("the chest is empty: " + want)
	}
	look("false", "")
	r.command("minecraft:data merge block " + place + " {Items:[]}")
	r.command("clerk chest " + place)
	r.says("enabled true, filled true, pending true, looted true, may loot false, table true")
	r.says("the refill is due now")
	look("true", "Alice refills, cancelled: true, minecraft:chests/simple_dungeon")
	r.command("clerk generous")
	look("false", "Alice refills, cancelled: true")
	for start := time.Now(); !strings.Contains(r.output(), "players were here: true"); time.Sleep(time.Second) {
		if r.command("clerk here"); time.Since(start) > time.Minute {
			t.Fatal("the time that players spend in a chunk does not grow")
		}
	}
	r.command("clerk age")
	r.says("the far chunk is old, slimes: ")
	r.command("stop")
	r.wantEnd(exitOK)
	if strings.Contains(r.output(), "Could not pass event") || strings.Contains(r.output(), "[missing]") || strings.Contains(r.output(), "Exception") {
		t.Error("something did not work")
	}
}

// questions asks as monitoring programs do and returns both answers after their heads.
func questions(t *testing.T, door string) (basic, full string) {
	t.Helper()
	c, err := net.Dial("udp", door)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ask := func(b []byte) string {
		t.Helper()
		if _, err := c.Write(b); err != nil {
			t.Fatal(err)
		}
		if err := c.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
			t.Fatal(err)
		}
		answer := make([]byte, 1<<16)
		n, err := c.Read(answer)
		if err != nil {
			t.Fatal(err)
		}
		return string(answer[5:n])
	}
	token, err := strconv.ParseInt(strings.TrimSuffix(ask([]byte{0xFE, 0xFD, 9, 0, 0, 0, 1}), "\x00"), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	q := binary.BigEndian.AppendUint32([]byte{0xFE, 0xFD, 0, 0, 0, 0, 1}, uint32(token))
	return ask(q), ask(append(q, 0, 0, 0, 0))
}
