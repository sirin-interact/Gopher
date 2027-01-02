package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/proc"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestJanitor lets a plugin filter and hear the log, change switches that outlast the server, and restart it.
func TestJanitor(t *testing.T) { oldestAndNewest(t, testJanitor) }

// withComeback writes a script that starts the server again, or rather a file that says so.
func withComeback(t *testing.T, dir string) (script string, came func() bool) {
	t.Helper()
	mark := filepath.Join(dir, "again")
	script, content := "again.sh", "#!/bin/sh\necho again > again\n"
	if runtime.GOOS == "windows" {
		script, content = "again.bat", "@echo again> \""+mark+"\"\r\n@exit\r\n"
	}
	if err := os.WriteFile(filepath.Join(dir, script), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return "./" + script, func() bool {
		for start := time.Now(); time.Since(start) < time.Minute; time.Sleep(50 * time.Millisecond) {
			if _, err := os.Stat(mark); err == nil {
				return true
			}
		}
		return false
	}
}

// Under a service manager or in a container the server restarts in place.
func (r *running) wantComeback(came func() bool) {
	r.Helper()
	r.says("Everything is saved")
	if proc.TakesAllAlong() {
		r.says("it would end together with this service or container")
		r.expect(ready, startLimit)
		r.command("stop")
		r.wantEnd(exitOK)
		return
	}
	r.wantEnd(exitOK)
	if !came() {
		r.Error("the server does not come back")
	}
}

func testJanitor(t *testing.T, k *kit) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "janitor.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	with := *k
	with.args = hostOptions
	dir := with.pluginFolder(t, "#Mine\nmotd=Hi\n", jar)
	script, came := withComeback(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "spigot.yml"), []byte("settings:\n  restart-script: "+script+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := with.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	alice.must("log in", alice.Command("login hunter2"))
	alice.must("ask", alice.Command("list"))
	r.says("Alice issued server command: /list")
	r.command("janitor heard issued server command")
	r.says("janitor heard 1: [Server thread|net.minecraft.server.MinecraftServer|INFO|Alice issued server command: /list]")
	r.command("janitor heard joined the game")
	r.says("janitor heard 1: ")
	if out := r.output(); strings.Contains(out, "hunter2") || strings.Contains(out, "/login 1234") {
		t.Error("the log shows what the filter hides")
	}
	// Keep the first run's log even when the next server rotates it.
	log, err := os.Open(filepath.Join(dir, "logs", "latest.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	r.command("janitor switches")
	r.command("janitor restart")
	r.wantComeback(came)
	properties, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"#Mine\n", "motd=Hi\n", "white-list=true\n", "player-idle-timeout=7\n"} {
		if !strings.Contains(string(properties), want) {
			t.Errorf("server.properties lacks %q", want)
		}
	}
	content, err := io.ReadAll(log)
	if err != nil || strings.Contains(string(content), "hunter2") || !strings.Contains(string(content), "Everything is saved") {
		t.Errorf("the log file holds %q, %v", content, err)
	}
}

// TestReload changes settings while the server runs.
func TestReload(t *testing.T) { oldestAndNewest(t, testReload) }

func testReload(t *testing.T, k *kit) {
	dir := k.folder(t, "motd=Before\nmax-players=5\nenforce-whitelist=true\n")
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("spigot.yml", "settings: {sample-count: 11}\n") // otherwise 26.4 makes files that take its place
	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	r.command("whitelist on")
	r.expelled(alice, patience, "not_whitelisted")
	r.command("whitelist off")
	r.says("Whitelist is now turned off")
	alice = r.join(client.Options{Name: "Alice"})

	properties, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	write("server.properties", strings.Replace(string(properties), "motd=Before", "motd=After", 1))
	write("spigot.yml", "messages: {unknown-command: '&cNot here'}\nworld-settings: {default: {item-despawn-rate: 60}}\n")
	r.command("paper reload")
	r.says("The settings are read again. ")
	s := r.status()
	if !strings.Contains(string(s.Description), "After") || s.Players.Max != 5 {
		t.Errorf("the server list shows %s and %d players", s.Description, s.Players.Max)
	}
	alice.runs("nothing-like-this")
	alice.hears("Not here")
	r.command("minecraft:kill @e[type=item]")
	r.command("execute at Alice run summon minecraft:item ~ ~5 ~5 {PickupDelay:32767,Item:{id:\"minecraft:stone\",count:1}}")
	r.command("paper entity list item")
	r.says("1 of minecraft:item, most of them in these chunks:")
	for start := time.Now(); !strings.Contains(r.output(), "]: 0 of minecraft:item,"); time.Sleep(time.Second) {
		if r.command("paper entity list item"); time.Since(start) > time.Minute {
			t.Fatal("items stay as long as before")
		}
	}
	r.command("paper mobcaps")
	r.says("Mob caps for world: world (")
	r.command("paper playermobcaps Alice")
	r.says("Mob caps for player: Alice")
	write("spigot.yml", "world-settings: [")
	r.command("spigot reload")
	r.says("The settings stay as they are: config: spigot.yml")
	r.stop()
}
