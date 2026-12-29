package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestStranger: a plugin that links to nothing but the API finds by name what a Paper server has around it.
func TestStranger(t *testing.T) { eachVersion(t, testStranger) }

func testStranger(t *testing.T, k *kit) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "stranger.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin that looks around is not built")
	}
	own := *k
	own.args = hostOptions
	k = &own
	r := k.start(t, k.pluginFolder(t, "difficulty=peaceful\n", jar))
	wanted := []string{"paper=true", "official=true", "registries=true", "meta=true true Component", "type=COW ANIMAL", "limits=false", "ansi=true", "asm=true"}
	if !strings.HasPrefix(k.version, "26.4") { // Paper has another one since then
		wanted = append(wanted, "configurate=true")
	}
	for _, line := range wanted {
		if !strings.Contains(r.output(), "CHECK "+line+"\n") {
			t.Errorf("the plugin did not say %s", line)
		}
	}
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.command("fill 0 199 0 15 199 15 minecraft:stone")
	r.command("minecraft:tp Alice 8 200 8")
	alice.until("the ground", func() bool { return alice.feet() == geom.BlockPos{X: 8, Y: 200, Z: 8} })
	alice.runs("stranger")
	r.says("CHECK waits=false")
	r.says("CHECK back=COW true false")
	alice.seesCount("minecraft:cow", 1)
	r.command("stop")
	r.wantEnd(exitOK)
}
