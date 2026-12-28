package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const convertLimit = 3 * time.Minute

var reported = regexp.MustCompile(`(?m)^.*Everything about the change to Gopher, and how to go back, is in .*$`)

func TestDataVersions(t *testing.T) {
	eachVersion(t, func(t *testing.T, k *kit) {
		if got := dataVersions[k.version]; got != k.data.Version.Data {
			t.Errorf("got %d instead of %d", got, k.data.Version.Data)
		}
	})
}

// linkServer gives a server folder Minecraft's own code, which conversions and terrain need.
func (k *kit) linkServer(t *testing.T, dir string) {
	t.Helper()
	servers, err := filepath.Glob(filepath.Join(k.cache, "server", k.version+"*"))
	if err != nil || len(servers) == 0 {
		t.Skipf("the cache has no server of Minecraft %s, %v", k.version, err)
	}
	for _, server := range servers {
		to := filepath.Join(dir, ".gopher", "cache", "server", filepath.Base(server))
		if err := filepath.WalkDir(server, func(path string, d os.DirEntry, err error) error {
			name, relErr := filepath.Rel(server, path)
			switch {
			case err != nil || relErr != nil:
				return errors.Join(err, relErr)
			case d.IsDir():
				return os.MkdirAll(filepath.Join(to, name), 0o755)
			}
			if os.Link(path, filepath.Join(to, name)) == nil {
				return nil
			}
			content, err := os.ReadFile(path)
			return errors.Join(err, os.WriteFile(filepath.Join(to, name), content, 0o644))
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// existing makes the folder of a server that Mojang's own classes have written the world of, with the blocks around its spawn.
func (k *kit) existing(t *testing.T, bukkit bool) (dir string, blocks map[geom.BlockPos]registry.State) {
	t.Helper()
	reference := os.Getenv("GOPHER_REFERENCE")
	if reference == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	dir = k.folder(t, "gamemode=creative\n")
	k.linkServer(t, dir)
	level := filepath.Join(dir, "world")
	if err := os.CopyFS(level, os.DirFS(filepath.Join(reference, "world", k.version, "universe", "world"))); err != nil {
		t.Fatal(err)
	}
	blocks = repair(t, k, level, geom.BlockPos{X: 8, Y: 120, Z: 8})
	if !bukkit {
		return dir, blocks
	}
	content, err := os.ReadFile(filepath.Join(level, "level.dat"))
	for from, to := range map[string]string{"DIM-1": level + "_nether", "DIM1": level + "_the_end"} {
		err = errors.Join(err, os.MkdirAll(to, 0o755), os.Rename(filepath.Join(level, from), filepath.Join(to, from)), os.WriteFile(filepath.Join(to, "level.dat"), content, 0o644))
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir, blocks
}

// backups returns the copies of the world.
func backups(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, ".gopher", "backups", "world_*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// without drops what the server rewrites while nobody plays.
func without(files map[string]string, prefixes ...string) map[string]string {
	maps.DeleteFunc(files, func(name, _ string) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(name, p) {
				return true
			}
		}
		return strings.HasSuffix(name, "session.lock")
	})
	return files
}

// TestTakeover starts Gopher in the folder of a server of the same version.
func TestTakeover(t *testing.T) {
	eachVersion(t, func(t *testing.T, k *kit) {
		dir, _ := k.existing(t, k.version == provision.Versions()[0])
		before := without(files(t, dir), ".gopher", "server.properties")
		r := k.start(t, dir)
		r.join(client.Options{Name: "Alice"})
		r.stop()
		kept := backups(t, dir)
		if len(kept) != 1 || !maps.Equal(without(files(t, kept[0])), before) {
			t.Errorf("the backups are %v", kept)
		}
		k.start(t, dir).stop()
		if again := backups(t, dir); len(again) != len(kept) {
			t.Errorf("the second start made %v", again)
		}
	})
}

// TestOlderWorld converts the world of the version before, and is killed once on the way.
func TestOlderWorld(t *testing.T) {
	for i, version := range provision.Versions()[1:] {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			older, newer := endToEnd(t, provision.Versions()[i]), endToEnd(t, version)
			dir, blocks := older.existing(t, i == 0)
			before := without(files(t, dir), ".gopher", "server.properties")
			newer.copyPack(t, dir)
			newer.linkServer(t, dir)
			r := newer.launch(t, dir)
			r.expect(regexp.MustCompile(`(?m)^.*Converting the world to Minecraft .*$`), convertLimit)
			if err := r.cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			<-r.ended
			r = newer.launch(t, dir)
			r.expect(reported, convertLimit)
			r.expect(ready, convertLimit)
			r.addr = place.FindStringSubmatch(r.output())[1]
			alice := r.join(client.Options{Name: "Alice"})
			at, changed := alice.feet(), 0
			for p, state := range blocks {
				got, ok := alice.Block(p)
				if want := string(older.data.AppendState(nil, state)); !ok || string(newer.data.AppendState(nil, got)) != want {
					changed++
				}
			}
			if changed > len(blocks)/100 { // water flows and leaves decay
				t.Errorf("Alice sees other blocks in %d of %d places", changed, len(blocks))
			}
			alice.until("terrain that is new", func() bool {
				state, ok := alice.Block(geom.BlockPos{X: 6*16 + 8, Y: 0, Z: 8})
				return ok && newer.data.BlockOf(state).Key != "minecraft:air"
			})
			r.clean()
			r.stop()
			if kept := backups(t, dir); len(kept) != 1 || !maps.Equal(without(files(t, kept[0])), before) {
				t.Errorf("the backups are %v", kept)
			}
			r = newer.start(t, dir)
			r.join(client.Options{Name: "Alice"}).seesPlace(at)
			r.stop()
		})
	}
}

// TestNewerWorld: no version can open what a newer one has saved.
func TestNewerWorld(t *testing.T) {
	older, newer := endToEnd(t, provision.Versions()[0]), endToEnd(t, newest())
	dir := newer.folder(t, "")
	newer.start(t, dir).stop()
	level := filepath.Join(dir, "world", "level.dat")
	before, err := os.ReadFile(level)
	if err != nil {
		t.Fatal(err)
	}
	older.copyPack(t, dir)
	cmd := exec.Command(older.program, "--minecraft", older.version)
	cmd.Dir = dir
	out, _ := cmd.Output()
	if cmd.ProcessState.ExitCode() != exitFailed || !strings.Contains(string(out), "the world was saved by Minecraft "+newer.version) {
		t.Errorf("got exit code %d and %s", cmd.ProcessState.ExitCode(), out)
	}
	if after, err := os.ReadFile(level); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the world has changed, %v", err)
	}
	r := newer.start(t, dir)
	r.join(client.Options{Name: "Alice"})
	r.stop()
}
