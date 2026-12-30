package helper

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func must(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}

// edition is an official server that is on this machine.
type edition struct {
	version string
	runtime Runtime
	data    *registry.Data
	shared  *Helper // for all tests that need no world, the consent is only claimed for the files that they run with
}

var (
	editions sync.Map // of functions that open an edition only once, by the version
	seats    = make(chan struct{}, min(max(runtime.GOMAXPROCS(0)/4, 1), 8))
	scratch  = sync.OnceValues(func() (string, error) { return os.MkdirTemp("", "") }) // for what several tests use
)

// eachEdition runs a test with <version>/server.jar below GOPHER_MOJANG. GOPHER_CACHE may name a folder that keeps what is made of them.
func eachEdition(t *testing.T, f func(t *testing.T, e edition)) {
	dir := os.Getenv("GOPHER_MOJANG")
	if dir == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	measures := os.Getenv("GOPHER_PERF") != ""
	if !measures {
		t.Parallel()
	}
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) {
			if !measures {
				t.Parallel()
				seats <- struct{}{}
				t.Cleanup(func() { <-seats })
			}
			f(t, openEdition(t, dir, version))
		})
	}
}

// oldestAndNewest is for tests that take long.
func oldestAndNewest(t *testing.T, f func(t *testing.T, e edition)) {
	all := provision.Versions()
	eachEdition(t, func(t *testing.T, e edition) {
		if e.version != all[0] && e.version != all[len(all)-1] {
			t.Skip("tried with the oldest and the newest version")
		}
		f(t, e)
	})
}

func openEdition(tb testing.TB, dir, version string) edition {
	tb.Helper()
	open, _ := editions.LoadOrStore(version, sync.OnceValues(func() (edition, error) { return prepare(dir, version) }))
	e, err := open.(func() (edition, error))()
	must(tb, err)
	return e
}

func prepare(dir, version string) (e edition, err error) {
	root, err := scratch()
	if err != nil {
		return e, err
	}
	server := filepath.Join(root, version)
	if err := os.MkdirAll(filepath.Join(server, "cache"), 0o755); err != nil {
		return e, err
	}
	for from, to := range map[string]string{"server.jar": "mojang_" + version + ".jar", "server_mappings.txt": "mojang_" + version + "_mappings.txt"} {
		content, err := os.ReadFile(filepath.Join(dir, version, from))
		if err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(server, "cache", to), content, 0o644); err != nil {
			return e, err
		}
	}
	p, err := provision.New(provision.Options{ServerDir: server, CacheDir: os.Getenv("GOPHER_CACHE"), Offline: true})
	if err != nil {
		return e, err
	}
	pack, err := p.Pack(context.Background(), version)
	if err != nil {
		return e, err
	}
	data, err := versionpack.Load(versionpack.Options{Pack: pack.Static, Bundle: pack.Datapack})
	if err != nil {
		return e, err
	}
	jars, err := p.ServerJars(context.Background(), version)
	if err != nil {
		return e, err
	}
	java, err := provision.FindJava(context.Background(), "")
	if err != nil {
		return e, err
	}
	e = edition{version: version, runtime: Runtime{Java: java.Path, Major: java.Major, ClassPath: jars}, data: data}
	e.shared = New(Options{
		EULAAccepted: true, Runtime: func(context.Context) (Runtime, error) { return e.runtime, nil }, Data: data, Dir: filepath.Join(server, "helper"), Threads: 2, Idle: 10 * time.Second,
	})
	return e, nil
}

// tidy ends what the tests have shared.
func tidy() {
	editions.Range(func(_, open any) bool {
		if e, err := open.(func() (edition, error))(); err == nil {
			_ = e.shared.Close()
		}
		return true
	})
	if root, err := scratch(); err == nil {
		_ = os.RemoveAll(root)
	}
}

// logTo passes output of a process on to a test.
type logTo struct{ testing.TB }

func (l logTo) Write(p []byte) (int, error) {
	l.Logf("%s", p)
	return len(p), nil
}

const (
	threads = 6
	alone   = 1 // with one thread the game makes nearly the same chunks every time
)

// helper starts nothing yet. The operator's consent is only claimed for the files that the tests run with.
func (e edition) helper(tb testing.TB, change func(*Options)) *Helper {
	tb.Helper()
	o := Options{EULAAccepted: true, Runtime: func(context.Context) (Runtime, error) { return e.runtime, nil }, Data: e.data, Dir: tb.TempDir(), Threads: threads}
	if change != nil {
		change(&o)
	}
	h := New(o)
	tb.Cleanup(func() { must(tb, h.Close()) })
	return h
}

// settings returns what a new world with seed 1234 has as world_gen_settings and level.dat.
func (e edition) settings(tb testing.TB, dir string) (generation, level *nbt.Compound) {
	tb.Helper()
	l := store.NewLevel(store.Options{Dir: dir, Data: e.data, New: &store.NewWorld{Seed: 1234, Structures: true}})
	info, err := l.Open(tb.Context())
	must(tb, err)
	generation, err = l.Saved(nil, "minecraft:world_gen_settings")
	must(tb, err)
	must(tb, l.Close())
	return generation, info.Raw
}

// folder is where vanilla keeps a dimension of a level.
func (e edition) folder(level string, dim key.Key) string {
	if e.version != "1.21.11" {
		return filepath.Join(level, "dimensions", "minecraft", string(dim)[len("minecraft:"):])
	}
	return filepath.Join(level, map[key.Key]string{"minecraft:the_nether": "DIM-1", "minecraft:the_end": "DIM1"}[dim])
}

// open has the helper work for the chunks in a folder, which may be empty.
func (e edition) open(tb testing.TB, h *Helper, dir string) {
	tb.Helper()
	generation, level := e.settings(tb, filepath.Join(tb.TempDir(), "world"))
	must(tb, h.Open(World{Dir: dir, Folder: func(dim key.Key) string { return e.folder(dir, dim) }, Settings: generation, Level: level}))
}

var arena = sync.OnceValues(func() (*offheap.Arena[world.Class, world.Ref], error) {
	return offheap.New[world.Class, world.Ref](4<<30, nil)
})

func dimension(tb testing.TB, d *registry.Data, name key.Key) *world.Dimension {
	tb.Helper()
	types := d.Reg["minecraft:dimension_type"]
	t := types.Values[types.ID(name)]
	minY, _ := t.Int32("min_y")
	height, _ := t.Int32("height")
	sky, _ := t.Bool("has_skylight")
	dim := &world.Dimension{Key: name, MinY: minY, Sections: height / 16, SkyLight: sky}
	states, err := world.NewStates(d)
	must(tb, err)
	slots, err := arena()
	must(tb, err)
	must(tb, dim.Bind(slots, states))
	return dim
}

// classesOfTests are those of the helper and of testdata.
var classesOfTests = sync.OnceValues(func() (string, error) {
	root, err := scratch()
	if err != nil {
		return "", err
	}
	java, err := provision.FindJava(context.Background(), "")
	if err != nil {
		return "", err
	}
	out := filepath.Join(root, "classes")
	if err := os.CopyFS(out, os.DirFS(filepath.Join("gen", "classes"))); err != nil {
		return "", err
	}
	sources, err := filepath.Glob(filepath.Join("testdata", "*.java"))
	if err != nil {
		return "", err
	}
	text, err := exec.Command(filepath.Join(filepath.Dir(java.Path), "javac"), append([]string{"-nowarn", "-cp", out, "-d", out}, sources...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, text)
	}
	return out, nil
})

func writeCompound(tb testing.TB, name string, c *nbt.Compound) {
	tb.Helper()
	must(tb, os.WriteFile(name, nbt.Encode(nil, "", c), 0o644))
}
