package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestJanitor lets a plugin filter and hear the log, change switches that outlast the server, and restart it.
func TestJanitor(t *testing.T) { oldestAndNewest(t, testJanitor) }

// comeback writes a script that starts the server again, or rather a file that says so.
func comeback(t *testing.T, dir string) (script string, came func() bool) {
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

func testJanitor(t *testing.T, k *kit) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "janitor.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	with := *k
	with.args = hostOptions
	dir := with.pluginFolder(t, "#Mine\nmotd=Hi\n", jar)
	script, came := comeback(t, dir)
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
	r.command("janitor switches")
	r.command("janitor restart")
	r.wantEnd(exitOK)
	if !came() {
		t.Error("the server does not come back")
	}
	r.says("Everything is saved")
	properties, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"#Mine\n", "motd=Hi\n", "white-list=true\n", "player-idle-timeout=7\n"} {
		if !strings.Contains(string(properties), want) {
			t.Errorf("server.properties lacks %q", want)
		}
	}
	content, err := os.ReadFile(filepath.Join(dir, "logs", "latest.log"))
	if err != nil || strings.Contains(string(content), "hunter2") || !strings.Contains(string(content), "Everything is saved") {
		t.Errorf("the log file holds %q, %v", content, err)
	}
}
