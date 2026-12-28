package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// testPlugin returns a jar that the Gradle task :host:<name>PluginJar has built.
func testPlugin(t *testing.T, name string) string {
	t.Helper()
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", name+".jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skipf("the plugin %s is not built", name)
	}
	return jar
}

// TestOldPlugins runs plugins that were compiled against 1.12.2 and 1.16.5 and use what the API has changed since.
func TestOldPlugins(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) {
			jars := []string{testPlugin(t, "old"), testPlugin(t, "middle")}
			k := *endToEnd(t, version)
			k.args = hostOptions
			e := &evening{running: k.start(t, k.pluginFolder(t, "gamemode=creative\n", jars...))}
			for _, all := range []string{"CHECK old=49/49", "CHECK middle=13/13"} {
				if !strings.Contains(e.output(), all) {
					t.Errorf("no plugin says %s", all)
				}
			}
			e.begin()
			e.command("old")
			e.says("CHECK blocks=12/12")
			e.alice.runs("middle")
			e.says("CHECK entities=3/3")

			at := e.alice.feet()
			for _, x := range []struct {
				number, data string
				block        key.Key
			}{{"35", "14", "minecraft:red_wool"}, {"17", "5", "minecraft:spruce_log"}, {"0", "0", "minecraft:air"}} {
				e.alice.runs("old " + x.number + " " + x.data)
				e.alice.seesBlock(geom.BlockPos{X: at.X, Y: at.Y + 3, Z: at.Z}, x.block)
			}
			e.alice.runs("old hold")
			e.alice.until("her dye", func() bool { return e.alice.carries("minecraft:lapis_lazuli") == 3 })
			e.end()
		})
	}
}
