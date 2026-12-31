package migrate

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// linkFolder makes a link, on Windows a junction because everybody may do that.
func linkFolder(t *testing.T, to, name string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Clean(name), filepath.Clean(to)).CombinedOutput(); err != nil {
			t.Skipf("no junctions here: %v %s", err, out)
		}
		return
	}
	must(t, os.Symlink(to, name))
}

func TestLinksThatLeadNowhereStopTheTakeover(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	before := contentOf(t, filepath.Dir(o.Dir))
	disk := filepath.Join(t.TempDir(), "disk")
	must(t, os.Rename(filepath.Join(o.Dir, "region"), disk))
	linkFolder(t, disk, filepath.Join(o.Dir, "region"))
	must(t, os.Rename(disk, disk+" that is not there now"))
	if runtime.GOOS != "windows" { // where these are no links but junctions
		if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), store.LinksFile) {
			t.Errorf("a link to another place that nobody has allowed: %v", err)
		}
		write(t, filepath.Join(filepath.Dir(o.Dir), store.LinksFile), "[prefix]"+filepath.Dir(disk))
		o.Links = store.ReadLinks(o.Log, filepath.Dir(o.Dir))
	}
	if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "leads to nothing") {
		t.Fatalf("got %v", err)
	}
	must(t, os.Rename(disk+" that is not there now", disk))
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	checkBackup(t, o, before, 1)
	if !filesys.Exists(filepath.Join(disk, "r.0.0.mca")) {
		t.Error("the files behind the link are gone")
	}
}

func TestLoopsAreFoundAtOnce(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "region", "r.0.0.mca"), "chunks")
	for i := range 4 { // four ways on every level would be 4^64 folders
		linkFolder(t, dir, filepath.Join(dir, "region", fmt.Sprint("again", i)))
	}
	if _, err := list(dir); err == nil || !strings.Contains(err.Error(), "again0") {
		t.Errorf("got %v", err)
	}
}

func TestSettingsOfTheSameName(t *testing.T) {
	dir := t.TempDir()
	own := filepath.Join(dir, ".gopher")
	write(t, filepath.Join(dir, "server.properties"), "not in use")
	write(t, filepath.Join(dir, "conf", "server.properties"), "in use")
	other := filepath.Join(t.TempDir(), "server.properties")
	write(t, other, "elsewhere")
	must(t, KeepSettings(dir, own, "conf/server.properties", other, "./server.properties"))
	kept := contentOf(t, filepath.Join(own, backups, settings))
	for _, want := range []string{"not in use", "in use", "elsewhere"} {
		found := 0
		for _, content := range kept {
			if content == want {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%q was kept %d times: %v", want, found, namesOf(kept))
		}
	}
	if kept["server.properties"] != "not in use" {
		t.Errorf("server.properties is the one with %q", kept["server.properties"])
	}
}

func TestSettingsAreKeptOnceByTwoStarts(t *testing.T) {
	for range 5 {
		dir := t.TempDir()
		own := filepath.Join(dir, ".gopher")
		for i := range 30 {
			write(t, filepath.Join(dir, "config", fmt.Sprint(i)), "before")
		}
		var starts sync.WaitGroup
		for range 4 {
			starts.Go(func() {
				if err := KeepSettings(dir, own); err != nil {
					t.Error(err)
				}
				if n := len(contentOf(t, filepath.Join(own, backups, settings))); n != 30 {
					t.Errorf("%d files were kept", n)
				}
			})
		}
		starts.Wait()
		if entries, err := os.ReadDir(filepath.Join(own, backups)); err != nil || len(entries) != 1 {
			t.Errorf("there are %v, %v", entries, err)
		}
	}
}

func TestDimensionsStayInsideOfTheWorld(t *testing.T) {
	for _, name := range []string{"minecraft:../../../plugins", "..:a", "minecraft:"} {
		o := options(t.TempDir(), v2641)
		oldBukkit(t, o.Dir, v1211)
		levelOf(t, o.Dir, v1211, 1, strings.Replace(oldSettings, `"minecraft:the_end":`, `"`+name+`":{type:"a:b"},"minecraft:the_end":`, 1))
		before := contentOf(t, filepath.Dir(o.Dir))
		if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "dimension") {
			t.Errorf("%s: got %v", name, err)
		}
		if after := contentOf(t, filepath.Dir(o.Dir)); !maps.Equal(before, after) {
			t.Errorf("%s: the folder has changed: %v", name, namesOf(after))
		}
	}
}

// TestDimensionThatWasSwitchedOff: a server with allow-end=false never opens the folder of the end, so that stays as an older version left it.
func TestDimensionThatWasSwitchedOff(t *testing.T) {
	o := options(t.TempDir(), v1211)
	oldBukkit(t, o.Dir, v1211)
	levelOf(t, o.Dir+"_the_end", registry.Version{Name: "1.20.4", Data: 3700}, 3, oldSettings)
	before := contentOf(t, filepath.Dir(o.Dir))
	must(t, Run(t.Context(), o))
	for _, suffix := range []string{"", "_nether", "_the_end"} {
		if w, err := look(o.Dir + suffix); err != nil || w.version != v1211.Data {
			t.Errorf("world%s has data version %d, %v", suffix, w.version, err)
		}
	}
	checkResult(t, o, "old paper")
	checkBackup(t, o, before, 1)

	o = options(t.TempDir(), v1211)
	oldBukkit(t, o.Dir, v1211)
	levelOf(t, o.Dir+"_the_end", v2641, 3, oldSettings)
	before = contentOf(t, filepath.Dir(o.Dir))
	if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("a dimension of a newer version: got %v", err)
	}
	if !maps.Equal(before, contentOf(t, filepath.Dir(o.Dir))) {
		t.Error("something was changed")
	}
}

func TestNothingIsLostWithoutABackup(t *testing.T) {
	o := options(t.TempDir(), v2641)
	o.NoBackup = true
	oldBukkit(t, o.Dir, v1211)
	region(t, filepath.Join(o.Dir, "DIM-1"), "nether of another server")
	before := contentOf(t, filepath.Dir(o.Dir))
	if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "DIM-1") {
		t.Errorf("got %v", err)
	}
	if !maps.Equal(before, contentOf(t, filepath.Dir(o.Dir))) {
		t.Error("something was changed")
	}
	must(t, os.RemoveAll(filepath.Join(o.Dir, "DIM-1")))
	region(t, o.Dir+"_nether", "chunks in the wrong place")
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	found := 0
	for _, content := range contentOf(t, filepath.Dir(o.Dir)) {
		if strings.HasPrefix(content, "chunks in the wrong place") {
			found++
		}
	}
	if found != 1 {
		t.Errorf("the chunks in the wrong place are there %d times", found)
	}
}

// TestFilesThatCannotBeMoved is about folders that another program holds or that are devices of their own.
func TestFilesThatCannotBeMoved(t *testing.T) {
	broken := errors.New("wanted by the test")
	for _, noBackup := range []bool{false, true} {
		for stop := 0; ; stop += 3 {
			o := options(t.TempDir(), v2641)
			o.NoBackup = noBackup
			oldBukkit(t, o.Dir, v1211)
			before := contentOf(t, filepath.Dir(o.Dir))
			calls := 0
			o.before = func(stage string) error {
				if calls++; calls == stop+1 && stage == stageMove {
					return broken
				}
				return nil
			}
			err := Run(t.Context(), o)
			if err == nil {
				if stop < 10 {
					t.Errorf("only %d renames", stop)
				}
				break
			}
			if !errors.Is(err, broken) {
				t.Fatalf("rename %d: got %v", stop, err)
			}
			if after := contentOf(t, filepath.Dir(o.Dir)); !maps.Equal(before, after) {
				t.Fatalf("rename %d: the world has changed: %v", stop, namesOf(after))
			}
			o.before = nil
			must(t, Run(t.Context(), o))
			checkResult(t, o, "paper")
		}
	}
}

// TestRestoredFoldersAreNotDeleted: the owner may put the backup back while a conversion is not quite finished.
func TestRestoredFoldersAreNotDeleted(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	before := contentOf(t, filepath.Dir(o.Dir))
	halfway(t, o, func(j journal) bool { return j.Step == stepClean })
	o.before = nil
	must(t, os.RemoveAll(o.Dir+"_nether"))
	for name, content := range before {
		if strings.HasPrefix(name, "world_nether/") {
			write(t, filepath.Join(filepath.Dir(o.Dir), name), content)
		}
	}
	must(t, Run(t.Context(), o))
	for name, content := range contentOf(t, filepath.Dir(o.Dir)) {
		if strings.HasPrefix(name, "world_nether/") && content == before[name] {
			delete(before, name)
		}
	}
	for name := range before {
		if strings.HasPrefix(name, "world_nether/") {
			t.Errorf("%s was deleted", name)
		}
	}
}

// TestFilesInUse: Windows renames no folder with a file that another program has open.
func TestFilesInUse(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	before := contentOf(t, filepath.Dir(o.Dir))
	reader, err := os.Open(filepath.Join(o.Dir, "region", "r.0.0.mca"))
	must(t, err)
	defer reader.Close()
	if err := Run(t.Context(), o); err != nil {
		if after := contentOf(t, filepath.Dir(o.Dir)); !maps.Equal(before, after) {
			t.Errorf("after %v the world has changed: %v", err, namesOf(after))
		}
		must(t, reader.Close())
		must(t, Run(t.Context(), o))
	} else if runtime.GOOS == "windows" {
		t.Error("the test does not test anything")
	}
	checkResult(t, o, "paper")
	checkBackup(t, o, before, 1)
}

func TestFilesThatAreOnlyForReading(t *testing.T) {
	o := options(filepath.Join(t.TempDir(), strings.Repeat("ein sehr langer Name für 폴더, ", 5)+"."+"x", strings.Repeat("x", 100)), v2641)
	oldBukkit(t, o.Dir, v1211)
	for _, suffix := range []string{"", nether.suffix, theEnd.suffix} {
		files, err := list(o.Dir + suffix)
		must(t, err)
		for _, f := range files {
			must(t, os.Chmod(f.path, 0o444))
		}
	}
	before := contentOf(t, filepath.Dir(o.Dir))
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	checkBackup(t, o, before, 1)
}

func TestWorldStaysLockedUntilTheEnd(t *testing.T) {
	for _, version := range []registry.Version{v1211, v2641} { // without and with folders that are merged
		o := options(t.TempDir(), version)
		oldBukkit(t, o.Dir, registry.Version{Name: "1.20.4", Data: 3700})
		stages := 0
		o.before = func(string) error {
			stages++
			if l, err := store.Lock(o.Dir, store.Links{}); !errors.Is(err, store.ErrLocked) {
				t.Errorf("stage %d: another server can have the world, %v", stages, err)
				_ = l.Close()
			}
			return nil
		}
		must(t, Run(t.Context(), o))
		if stages < 10 {
			t.Errorf("only %d stages", stages)
		}
	}
}

func TestDamagedStructuresStopNothing(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	write(t, filepath.Join(o.Dir, "data", "Fortress.dat"), "")
	write(t, filepath.Join(o.Dir+"_nether", "data", "Fortress.dat"), "damaged")
	before := contentOf(t, filepath.Dir(o.Dir))
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	checkBackup(t, o, before, 1)
}

// TestAnotherWorldInTheSamePlace: owners try Gopher with a new world first and bring their own later.
func TestAnotherWorldInTheSamePlace(t *testing.T) {
	seeded := func(seed string) string { return strings.Replace(oldSettings, "seed:77L", "seed:"+seed, 1) }
	o := options(t.TempDir(), v1211)
	must(t, Run(t.Context(), o)) // makes a new one
	levelOf(t, o.Dir, v1211, 1, seeded("1L")+`,ServerBrands:["Gopher"]`)
	must(t, Run(t.Context(), o))
	if last, err := latest(filepath.Join(o.Own, backups), "world"); err != nil || last != "" {
		t.Errorf("the world of this server got the backup %s, %v", last, err)
	}
	for i, seed := range []string{"2L", "3L"} {
		must(t, os.RemoveAll(o.Dir))
		oldBukkit(t, o.Dir, v1211)
		levelOf(t, o.Dir, v1211, 1, seeded(seed))
		if i == 0 {
			longAgo(t, o.Dir)
		}
		before := contentOf(t, filepath.Dir(o.Dir))
		must(t, Run(t.Context(), o))
		must(t, Run(t.Context(), o))
		checkBackup(t, o, before, i+1)
		time.Sleep(1100 * time.Millisecond) // the backups are named after the second
	}
}
