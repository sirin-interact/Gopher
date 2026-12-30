package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestDownloadedWorlds starts servers with worlds that somebody else has made. Nothing beside a world may change.
func TestDownloadedWorlds(t *testing.T) {
	all := provision.Versions()
	for _, version := range []string{all[0], all[len(all)-1]} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			testDownloadedWorlds(t, endToEnd(t, version))
		})
	}
}

func testDownloadedWorlds(t *testing.T, k *kit) {
	dir, mine := k.folder(t, ""), t.TempDir()
	level, beside := filepath.Join(dir, "world"), filepath.Base(mine)
	k.start(t, dir).stop()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(mine, "world", "region"), 0o755))
	must(os.WriteFile(filepath.Join(mine, "world", "region", "r.0.0.mca"), make([]byte, 8192), 0o644))
	must(os.WriteFile(filepath.Join(mine, "keys"), []byte("nobody else has these"), 0o600))
	before := files(t, mine)
	refused := func(what, why string) {
		t.Helper()
		r := k.launch(t, dir)
		r.says(why)
		r.wantEnd(exitFailed)
		if after := files(t, mine); !maps.Equal(before, after) {
			t.Errorf("%s has changed the files of another server", what)
		}
	}

	work := filepath.Join(level, ".gopher-upgrade")
	must(os.Mkdir(work, 0o755))
	must(os.WriteFile(filepath.Join(work, "journal.json"), fmt.Appendf(nil, `{"to":%q,"dataVersion":%d,"step":"out","roots":["_x/../../%s"]}`, k.version, k.data.Version.Data, beside), 0o644))
	refused("a conversion", "If you got the world from somebody else")
	must(os.RemoveAll(work))

	settings := filepath.Join(level, "level.dat")
	if k.version != provision.Versions()[0] {
		settings = filepath.Join(level, "dimensions", "minecraft", "overworld", "data", "minecraft", "world_gen_settings.dat")
	}
	good, err := os.ReadFile(settings)
	must(err)
	root, err := store.ReadNBT(settings)
	must(err)
	dims, ok := root.Compound("data")
	if !ok {
		dims, _ = root.Compound("Data")
		dims, _ = dims.Compound("WorldGenSettings")
	}
	dims, _ = dims.Compound("dimensions")
	dims.Put("minecraft:../../../../"+beside+"/world", nbt.NewCompound().Put("type", "minecraft:overworld"))
	must(os.WriteFile(settings, zipped(nbt.Encode(nil, "", root), true), 0o644))
	refused("a dimension", "would not be in a folder of their own")
	must(os.WriteFile(settings, good, 0o644))

	lock := filepath.Join(level, "session.lock")
	must(os.Remove(lock))
	if err := os.Symlink(filepath.Join(mine, "keys"), lock); err != nil {
		t.Logf("no links here: %v", err)
	} else {
		refused("a link", store.LinksFile)
		must(os.Remove(lock))
		region := filepath.Join(level, "region")
		if k.version != provision.Versions()[0] {
			region = filepath.Join(level, "dimensions", "minecraft", "overworld", "region")
		}
		disk := filepath.Join(t.TempDir(), "disk")
		must(os.Rename(region, disk))
		must(os.Symlink(disk, region))
		refused("another link", store.LinksFile)
		must(os.WriteFile(filepath.Join(dir, store.LinksFile), []byte("# the other disk\n"+disk+"\n"), 0o644))
	}
	r := k.start(t, dir)
	r.join(client.Options{Name: "Alice"})
	r.stop()
}
