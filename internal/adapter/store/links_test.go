package store

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/platform/log"
)

func TestAllowedLinks(t *testing.T) {
	for line, targets := range map[string]map[string]bool{
		"/mnt/disk":              {"/mnt/disk": true, "/mnt/disk/": true, "/mnt/disk/a/b": true, "/mnt": false, "/mnt/disk/../../etc": false, "x/mnt/disk": false},
		"[prefix]/mnt/disk/":     {"/mnt/disk": true, "/mnt/disk/a": true, "/mnt/disks": false},
		"[regex]/mnt/(a|b)/.*":   {"/mnt/a/x/y": true, "/mnt/c/x": false, "/x/mnt/a/x": false},
		"[regex].*":              {"/anywhere": true, "../beside": true},
		"[glob]/mnt/*/world":     {"/mnt/a/world": true, "/mnt/a/b/world": false, "/mnt/a/world/x": false},
		"[glob]/mnt/**.mc[ab]":   {"/mnt/a/b/r.mca": true, "/mnt/r.mcb": true, "/mnt/r.mcc": false},
		"[glob]/{a,b.c}/?[!0-9]": {"/a/xy": true, "/b.c/xy": true, "/bxc/xy": false, "/a/x1": false},
		`[glob]/a\*`:             {"/a*": true, "/ab": false},
		"# /mnt/disk":            {"/mnt/disk": false, "# /mnt/disk": false},
		"[other]/mnt":            {"/mnt": false},
		"[regex](":               {"(": false},
		"[glob]/{a":              {"/a": false, "/{a": false},
		"[glob]/[a":              {"/a": false},
		"[glob]/a\\":             {"/a": false},
		"[prefix":                {"/a": false},
		"/other\r\n\n/mnt/a\r\n": {"/mnt/a": true, "/mnt/b": false},
	} {
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, LinksFile), []byte(line), 0o644))
		if runtime.GOOS == "windows" {
			if strings.Contains(line, `\`) {
				continue
			}
			if !strings.HasPrefix(line, "[regex]") && !strings.HasPrefix(line, "[glob]") {
				must(t, os.WriteFile(filepath.Join(dir, LinksFile), []byte(filepath.FromSlash(line)), 0o644))
			} else if strings.HasPrefix(line, "[regex]") {
				must(t, os.WriteFile(filepath.Join(dir, LinksFile), []byte(strings.ReplaceAll(line, "/", `\\`)), 0o644))
			}
		}
		links := ReadLinks(log.Logger{}, dir, dir)
		for target, want := range targets {
			if got := links.allow(filepath.FromSlash(target)); got != want {
				t.Errorf("%q, link to %s: allowed %v", line, target, got)
			}
		}
	}
	if (Links{}).allow("/mnt") || ReadLinks(log.Logger{}, t.TempDir()).allow("/mnt") {
		t.Error("links are allowed although nobody has said so")
	}
}

// TestLinksInWorlds: without a look at them the server would write to files that the maker of the world has picked.
func TestLinksInWorlds(t *testing.T) {
	const mine = "mine and nobody else's"
	for _, version := range []int32{4671, 5141} {
		for _, name := range []string{"session.lock", "level.dat.tmp", "region/r.0.0.mca", "DIM-1", "../world_nether/uid.dat", "dimensions/minecraft/overworld/region/r.5.5.mca", "players/data"} {
			if version == 5141 && strings.HasPrefix(name, "..") {
				continue
			}
			top := t.TempDir()
			o := Options{Dir: filepath.Join(top, "world"), Data: testData(t, version), New: &NewWorld{}}
			l, _ := openLevel(t, o)
			must(t, l.Close())
			other := filepath.Join(top, "other")
			must(t, os.WriteFile(other, []byte(mine), 0o644))
			link := filepath.Join(o.Dir, filepath.FromSlash(name))
			must(t, os.RemoveAll(link))
			must(t, os.MkdirAll(filepath.Dir(link), 0o755))
			if err := os.Symlink(other, link); err != nil {
				t.Skipf("no links here: %v", err)
			}
			if _, err := NewLevel(o).Open(background); err == nil || !strings.Contains(err.Error(), LinksFile) || !strings.Contains(err.Error(), filepath.Base(name)) {
				t.Errorf("version %d, %s: got %v", version, name, err)
			}
			if lock, err := Lock(filepath.Dir(link), Links{}); err == nil {
				t.Errorf("version %d, %s: the folder can be taken over", version, name)
				must(t, lock.Close())
			}
			if content, err := os.ReadFile(other); err != nil || string(content) != mine {
				t.Errorf("version %d, %s: the other file is now %q, %v", version, name, content, err)
			}
			if name != "DIM-1" && name != "players/data" {
				continue
			}
			must(t, os.Remove(link))
			must(t, os.Remove(other))
			must(t, os.Mkdir(other, 0o755))
			must(t, os.Symlink(other, link)) // Windows tells links to folders from those to files
			must(t, os.WriteFile(filepath.Join(top, LinksFile), []byte(other), 0o644))
			o.Links = ReadLinks(log.Logger{}, top)
			openLevel(t, o)
		}
	}
}

// Whoever allows every link does not wait for a search through the whole world.
func TestEveryLinkMayBeAllowed(t *testing.T) {
	for line := range allowsAll {
		allows, err := parseLink(line)
		must(t, err)
		for _, target := range []string{"/", "/a", "..", "../b", "c/d.e", `C:\f`} {
			if !allows(target) {
				t.Errorf("%s does not allow %q", line, target)
			}
		}
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, LinksFile), []byte("# all of them\n"+line+"\n"), 0o644))
		links := ReadLinks(log.Logger{}, dir)
		if looked := links.find(filepath.Join(dir, LinksFile), nil); looked == nil && runtime.GOOS != "windows" { // where a file counts as no folder at all
			t.Fatal("a file can be searched like a folder, so this test says nothing")
		}
		if err := links.check(filepath.Join(dir, LinksFile)); err != nil { // which fails for whoever looks
			t.Errorf("%s: somebody has looked: %v", line, err)
		}
	}
	if (Links{}).all || ReadLinks(log.Logger{}, t.TempDir()).all {
		t.Error("every link is allowed although nobody has said so")
	}
}

func TestWorldsWithLinksAreNotAdded(t *testing.T) {
	for version, folder := range map[int32]string{4671: "Arena", 5141: "world/dimensions/minecraft/arena"} {
		top := t.TempDir()
		l, _ := openLevel(t, Options{Dir: filepath.Join(top, "world"), Data: testData(t, version), New: &NewWorld{}})
		folder = filepath.Join(top, filepath.FromSlash(folder))
		must(t, os.MkdirAll(folder, 0o755))
		if err := os.Symlink(top, filepath.Join(folder, "data")); err != nil {
			t.Skipf("no links here: %v", err)
		}
		if _, err := l.AddWorld(arena(t, 1)); err == nil || !strings.Contains(err.Error(), LinksFile) {
			t.Errorf("version %d: got %v", version, err)
		}
		must(t, os.Remove(filepath.Join(folder, "data")))
		if _, err := l.AddWorld(arena(t, 1)); err != nil {
			t.Errorf("version %d: %v", version, err)
		}
	}
}

func TestFoldersThatNobodyCanRead(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"lost+found", "region"} {
		folder := filepath.Join(dir, name)
		must(t, os.Mkdir(folder, 0o700))
		t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	}
	must(t, os.Chmod(filepath.Join(dir, "lost+found"), 0))
	if _, err := os.ReadDir(filepath.Join(dir, "lost+found")); err == nil {
		t.Skip("this user may read everything")
	}
	if err := (Links{}).check(dir); err != nil {
		t.Errorf("a folder without anything for the server keeps the world closed: %v", err)
	}
	must(t, os.Chmod(filepath.Join(dir, "region"), 0o300))
	if err := (Links{}).check(dir); err == nil {
		t.Error("nobody knows what is in a folder that the server can write to")
	}
}
