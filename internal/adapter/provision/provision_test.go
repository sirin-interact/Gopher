package provision

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func countRuns(t *testing.T) (runs func() int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "runs")
	t.Setenv(envRuns, path)
	t.Setenv(envRole, "java")
	return func() int {
		text, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return strings.Count(string(text), "run")
	}
}

func TestPackFromEmptyCache(t *testing.T) {
	runs := countRuns(t)
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	options := Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}

	pack, err := newFake(t, options, rel).Pack(t.Context(), fakeVersion)
	if err != nil {
		t.Fatal(err)
	}
	datapack, err := os.ReadFile(pack.Datapack)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`{"result":"bread"}`, `{"a":"b"}`, "structure/hut.nbt", "trade_set/a.json", `{"amount":2}`, "version.json", `{"id":"9.9"}`} {
		if !bytes.Contains(datapack, []byte(want)) {
			t.Errorf("datapack lacks %q", want)
		}
	}
	if !strings.HasPrefix(filepath.Base(pack.Static), fakeVersion+"-"+rel.inner[:12]+"-") {
		t.Errorf("pack is called %s", pack.Static)
	}
	leftovers, err := os.ReadDir(filepath.Join(options.ServerDir, ".gopher", "cache", "tmp"))
	if err != nil || len(leftovers) != 0 {
		t.Errorf("temporary files left: %v %v", leftovers, err)
	}

	requests := server.requests.Load()
	options.Offline, options.EULAAccepted = true, false
	again, err := newFake(t, options, rel).Pack(t.Context(), fakeVersion)
	if err != nil || again != pack {
		t.Fatalf("second call: %v %v", again, err)
	}
	if runs() != 1 || server.requests.Load() != requests {
		t.Errorf("second call started %d JVMs and sent %d requests", runs()-1, server.requests.Load()-requests)
	}
}

func TestPackRebuildsDamagedFiles(t *testing.T) {
	runs := countRuns(t)
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	p := newFake(t, Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}, rel)
	pack, err := p.Pack(t.Context(), fakeVersion)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(pack.Static)
	if err != nil {
		t.Fatal(err)
	}
	damages := map[string]func(){
		"flipped bit":        func() { overwrite(t, pack.Static, 40) },
		"truncated datapack": func() { truncate(t, pack.Datapack) },
		"altered datapack":   func() { overwrite(t, pack.Datapack, 200) },
		"altered server":     func() { overwrite(t, filepath.Join(p.serverDir(rel), serverJarName), 10); truncate(t, pack.Static) },
	}
	want := 1
	for name, damage := range damages {
		damage()
		want++
		if _, err := p.Pack(t.Context(), fakeVersion); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		repaired, err := os.ReadFile(pack.Static)
		if err != nil || !bytes.Equal(repaired[packHeader:packHeader+4], original[packHeader:packHeader+4]) || runs() != want {
			t.Errorf("%s: not repaired, %d runs, %v", name, runs(), err)
		}
	}
	if n := server.downloads.Load(); n != 2 {
		t.Errorf("the server was downloaded %d times, want once and once after it was altered", n)
	}
}

func overwrite(t *testing.T, path string, at int) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content[at] ^= 1
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func truncate(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, info.Size()-1); err != nil {
		t.Fatal(err)
	}
}

func TestPackUsesTheJarOfPaper(t *testing.T) {
	countRuns(t)
	bundle, rel := fakeBundle(t)
	dir := t.TempDir()
	jar := filepath.Join(dir, "cache", "mojang_9.9.jar")
	if err := writeFile(jar, bytes.NewReader(bundle)); err != nil {
		t.Fatal(err)
	}
	p := newFake(t, Options{ServerDir: dir, Offline: true}, rel)
	if _, err := p.Pack(t.Context(), fakeVersion); err != nil {
		t.Fatal(err)
	}
	if kept, err := os.ReadFile(jar); err != nil || !bytes.Equal(kept, bundle) {
		t.Errorf("the file of Paper changed: %v", err)
	}
	jars, err := p.ServerJars(t.Context(), fakeVersion)
	if err != nil || len(jars) != 2 || filepath.Base(jars[1]) != "b-1.jar" {
		t.Errorf("server jars: %v %v", jars, err)
	}
}

func TestNothingIsFetchedWithoutPermission(t *testing.T) {
	countRuns(t)
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	dir := t.TempDir()
	altered := bytes.Clone(bundle)
	altered[len(altered)/2] ^= 1
	if err := writeFile(filepath.Join(dir, "cache", "mojang_9.9.jar"), bytes.NewReader(altered)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		options Options
		want    error
		text    string
	}{
		{Options{}, ErrEULA, "eula=true"},
		{Options{EULAAccepted: true, Offline: true}, ErrOffline, filepath.Join(dir, "cache", "mojang_9.9.jar")},
	} {
		c.options.ServerDir, c.options.ManifestURL = dir, server.URL+"/manifest.json"
		_, err := newFake(t, c.options, rel).Pack(t.Context(), fakeVersion)
		if !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.text) {
			t.Errorf("got %v, want %v with %q", err, c.want, c.text)
		}
	}
	if n := server.requests.Load(); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestWrongServerIsRejected(t *testing.T) {
	runs := countRuns(t)
	bundle, rel := fakeBundle(t)
	altered := bytes.Clone(bundle)
	altered[len(altered)/2] ^= 1
	for name, c := range map[string]struct {
		files map[string][]byte
		down  bool
		want  string
	}{
		"replaced at Mojang": {map[string][]byte{"server": altered}, false, "publishes another server"},
		"not listed":         {map[string][]byte{"client": bundle}, false, "lists no server"},
		"cannot be fetched":  {map[string][]byte{"server": bundle}, true, "404 Not Found"},
	} {
		server := newMojang(t, fakeVersion, c.files)
		server.down = c.down
		p := newFake(t, Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}, rel)
		_, err := p.Pack(t.Context(), fakeVersion)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "mojang_9.9.jar") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if runs() != 0 {
		t.Error("the extractor ran on a rejected file")
	}
}

func TestUnknownVersion(t *testing.T) {
	p, err := New(Options{ServerDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Pack(t.Context(), "1.8.8"); err == nil || !strings.Contains(err.Error(), "26.4.1") {
		t.Errorf("unknown version: %v", err)
	}
}

func TestExtractorFailures(t *testing.T) {
	for fault, want := range map[string]string{
		"crash":   "java.lang.IllegalStateException: something broke",
		"warning": "blocks: missing method getFoo",
	} {
		t.Run(fault, func(t *testing.T) {
			countRuns(t)
			t.Setenv(envFault, fault)
			bundle, rel := fakeBundle(t)
			server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
			p := newFake(t, Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}, rel)
			if _, err := p.Pack(t.Context(), fakeVersion); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got %v, want %q", err, want)
			}
			packs, err := filepath.Glob(filepath.Join(p.options.CacheDir, "packs", "*"))
			if err != nil || len(packs) != 0 {
				t.Errorf("a failed run left %v %v", packs, err)
			}
			t.Setenv(envFault, "")
			if _, err := p.Pack(t.Context(), fakeVersion); err != nil {
				t.Errorf("after the fault: %v", err)
			}
		})
	}
}

func TestTwoServersShareOneCache(t *testing.T) {
	runs := countRuns(t)
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	cache := filepath.Join(t.TempDir(), "cache")
	leftover := filepath.Join(cache, "tmp", "123", "server", "half.jar")
	if err := writeFile(leftover, strings.NewReader("half a file")); err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(t.TempDir(), "bundle")
	if err := os.WriteFile(bundlePath, bundle, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envRole, "server")
	t.Setenv(envServer, bundlePath)
	t.Setenv(envCache, cache)
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			if output, err := exec.Command(selfAsJava(t), server.URL+"/manifest.json", rel.inner).CombinedOutput(); err != nil {
				t.Errorf("%v\n%s", err, output)
			}
		})
	}
	group.Wait()
	if runs() != 1 || server.downloads.Load() != 1 {
		t.Errorf("%d extractor runs and %d downloads for one pack", runs(), server.downloads.Load())
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("files of a killed process stay: %v", err)
	}
}

// TestLeftoversInUse starts while the Java of a killed server still works in the shared cache, which Windows does not let us delete.
func TestLeftoversInUse(t *testing.T) {
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	p := newFake(t, Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}, rel)
	orphan := exec.Command(selfAsJava(t))
	orphan.Env = append(os.Environ(), envRole+"=waiter")
	orphan.Dir = filepath.Join(p.options.CacheDir, "tmp", "123", "run")
	if err := os.MkdirAll(orphan.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	input, err := orphan.StdinPipe()
	if err == nil {
		err = orphan.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = input.Close()
		_ = orphan.Wait()
	}()
	countRuns(t)
	if _, err := p.Pack(t.Context(), fakeVersion); err != nil {
		t.Error(err)
	}
}

func TestSharedCacheWithoutLocks(t *testing.T) {
	countRuns(t)
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	p := newFake(t, Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}, rel)
	id, err := extractorID(p.classes)
	if err != nil {
		t.Fatal(err)
	}
	pack := Pack{filepath.Join(p.options.CacheDir, "packs", "a.gvp"), filepath.Join(p.options.CacheDir, "packs", "a.gvpd")}
	var group sync.WaitGroup
	for range 3 {
		group.Go(func() {
			if err := p.build(t.Context(), rel, id, pack, t.TempDir()); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if err := pack.check(); err != nil {
		t.Error(err)
	}
	if _, err := openServer(p.serverDir(rel)); err != nil {
		t.Error(err)
	}
}

func TestOldPacksAreRemoved(t *testing.T) {
	countRuns(t)
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	p := newFake(t, Options{ServerDir: filepath.Join(t.TempDir(), "[a] server"), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}, rel)
	packs := filepath.Join(p.options.CacheDir, "packs")
	long := time.Now().Add(-2 * packLifetime)
	for _, name := range []string{"9.9-aaaaaaaaaaaa-00000000.gvp", "9.9-aaaaaaaaaaaa-00000000.gvpd", "9.9.1-aaaaaaaaaaaa-00000000.gvp"} {
		path := filepath.Join(packs, name)
		if err := writeFile(path, strings.NewReader("old")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, long, long); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Pack(t.Context(), fakeVersion); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"9.9-aaaaaaaaaaaa-00000000.gvp": false, "9.9-aaaaaaaaaaaa-00000000.gvpd": false, "9.9.1-aaaaaaaaaaaa-00000000.gvp": true} {
		if _, err := os.Stat(filepath.Join(packs, name)); (err == nil) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestTwoBuildsShareOneCache makes sure that neither build of Gopher deletes the pack that the other one is about to read.
func TestTwoBuildsShareOneCache(t *testing.T) {
	runs := countRuns(t)
	bundle, rel := fakeBundle(t)
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle})
	options := Options{ServerDir: t.TempDir(), EULAAccepted: true, ManifestURL: server.URL + "/manifest.json"}
	older, newer := newFake(t, options, rel), newFake(t, options, rel)
	newer.classes = fstest.MapFS{"gopher/extractor/Main.class": {Data: []byte("another class")}}
	for range 2 {
		for _, p := range []*Provisioner{older, newer} {
			pack, err := p.Pack(t.Context(), fakeVersion)
			if err != nil {
				t.Fatal(err)
			}
			long := time.Now().Add(-2 * packLifetime)
			if err := os.Chtimes(pack.Static, long, long); err != nil {
				t.Fatal(err)
			}
			if again, err := p.Pack(t.Context(), fakeVersion); err != nil || again != pack {
				t.Fatal(again, err)
			}
		}
	}
	if runs() != 2 {
		t.Errorf("%d extractor runs for two builds", runs())
	}
}

func TestManyLibrariesAtOnce(t *testing.T) {
	_, rel := fakeBundle(t)
	var open, most atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n := open.Add(1); n > most.Load() {
			most.Store(n)
		}
		time.Sleep(20 * time.Millisecond)
		open.Add(-1)
		if strings.Contains(r.URL.Path, "missing") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(r.URL.Path))
	}))
	defer server.Close()
	var log bytes.Buffer
	p := newFake(t, Options{ServerDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(&log, nil))}, rel)
	var list []Artifact
	for i := range 30 {
		name := fmt.Sprintf("/org/x/x-%d.jar", i)
		list = append(list, Artifact{Path: name[1:], URL: server.URL + name, SHA256: sha256Of([]byte(name)), Size: int64(len(name))})
	}
	paths, err := p.Libraries(t.Context(), list)
	if err != nil {
		t.Fatal(err)
	}
	for i, path := range paths {
		if err := list[i].digest().checkFile(path); err != nil {
			t.Error(err)
		}
	}
	if most.Load() < 2 || most.Load() > librariesAtOnce || !strings.Contains(log.String(), "30 of 30 libraries are here") {
		t.Errorf("%d at once, and the log is %s", most.Load(), &log)
	}
	for i := range list {
		list[i].Path = "again/" + list[i].Path
	}
	list[3].URL = server.URL + "/missing"
	if _, err := p.Libraries(t.Context(), list); !errors.Is(err, statusError(http.StatusNotFound)) {
		t.Errorf("got %v", err)
	}
}

func TestLibraries(t *testing.T) {
	bundle, rel := fakeBundle(t)
	fromPaper, fromMaven := []byte("jar of paper"), []byte("jar from the repository")
	server := newMojang(t, fakeVersion, map[string][]byte{"server": bundle, "maven/x-1.jar": fromMaven})
	dir := t.TempDir()
	if err := writeFile(filepath.Join(dir, "libraries", "org", "p", "p-1.jar"), bytes.NewReader(fromPaper)); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(dir, "libraries", "org", "x", "x-1.jar"), strings.NewReader("an altered jar")); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	p := newFake(t, Options{ServerDir: dir, Log: slog.New(slog.NewTextHandler(&log, nil))}, rel)
	list := []Artifact{
		{Path: "org/p/p-1.jar", SHA256: sha256Of(fromPaper), Size: int64(len(fromPaper))},
		{Path: "org/x/x-1.jar", SHA256: sha256Of(fromMaven), Size: int64(len(fromMaven)), URL: server.URL + "/maven/x-1.jar"},
	}
	for range 2 {
		paths, err := p.Libraries(t.Context(), list)
		if err != nil {
			t.Fatal(err)
		}
		for i, path := range paths {
			if err := list[i].digest().checkFile(path); err != nil || !strings.HasPrefix(path, p.options.CacheDir) {
				t.Errorf("%s: %v", path, err)
			}
		}
	}
	if n := server.downloads.Load(); n != 1 {
		t.Errorf("%d downloads", n)
	}
	p.options.Offline = true
	list[1].Path = "org/y/y-1.jar"
	if _, err := p.Libraries(t.Context(), list); !errors.Is(err, ErrOffline) {
		t.Errorf("offline: %v", err)
	}
	for _, bad := range []string{"../a.jar", "/a.jar", "a.txt", ""} {
		list[1].Path = bad
		if _, err := p.Libraries(t.Context(), list); err == nil {
			t.Errorf("path %q accepted", bad)
		}
	}
}
