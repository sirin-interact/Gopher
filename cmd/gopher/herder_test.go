package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestHerder lets a plugin make beings, change them and look at them again after a restart.
func TestHerder(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testHerder(t, version) })
	}
}

func testHerder(t *testing.T, version string) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "herder.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "spawn-monsters=false\nspawn-animals=false\n", jar)
	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	r.command("herder items")
	r.says("the items lay there: all is well")
	for _, part := range []string{"variety", "bags", "paint", "examine"} {
		if part == "examine" {
			alice.Close()
			r.command("stop")
			r.wantEnd(exitOK)
			herderIsWell(t, r.output())
			r = k.start(t, dir)
			alice = r.join(client.Options{Name: "Alice"})
			alice.must("arrive again", alice.Ready(soon(t)))
		}
		r.command("herder " + part)
		r.says("the " + part + ": all is well")
	}
	r.command("stop")
	r.wantEnd(exitOK)
	herderIsWell(t, r.output())
}

func herderIsWell(t *testing.T, log string) {
	t.Helper()
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "Could not pass event") || strings.Contains(line, "[missing]") || strings.Contains(line, "Exception") {
			t.Error(line)
		}
	}
}
