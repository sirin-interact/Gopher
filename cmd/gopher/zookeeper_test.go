package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestZooKeeper lets a plugin call what hardly any plugin calls, and look whether the beings do it.
func TestZooKeeper(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) {
			jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "zookeeper.jar")
			if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
				t.Skip("the test plugins are not built")
			}
			k := *endToEnd(t, version)
			k.args = hostOptions
			r := k.start(t, k.pluginFolder(t, "level-type=flat\ngenerate-structures=false\nspawn-monsters=false\n", jar))
			alice := r.join(client.Options{Name: "Alice"})
			alice.must("arrive", alice.Ready(soon(t)))
			for _, part := range partsIn(t, jar) {
				r.command("zookeeper " + part)
				r.says(part + ": all is well")
			}
			r.command("stop")
			r.wantEnd(exitOK)
			herderIsWell(t, r.output())
		})
	}
}

// partsIn lists the classes of the zookeeper that are parts.
func partsIn(t *testing.T, jar string) (parts []string) {
	z, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		name, ok := strings.CutSuffix(filepath.Base(f.Name), ".class")
		if ok && !strings.Contains(name, "$") && name != "Part" && name != "ZooKeeper" {
			parts = append(parts, name)
		}
	}
	slices.Sort(parts)
	return parts
}
