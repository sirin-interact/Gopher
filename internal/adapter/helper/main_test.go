package helper

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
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
}

// eachEdition runs a test with <version>/server.jar below GOPHER_MOJANG. GOPHER_CACHE may name a folder that keeps what is made of them.
func eachEdition(t *testing.T, f func(t *testing.T, e edition)) {
	dir := os.Getenv("GOPHER_MOJANG")
	if dir == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) { f(t, openEdition(t, dir, version)) })
	}
}

// oldestAndNewest is for tests that take long.
func oldestAndNewest(t *testing.T, f func(t *testing.T, e edition)) {
	all := provision.Versions()
	eachEdition(t, func(t *testing.T, e edition) {
		if name := e.data.Version.Name; name != all[0] && name != all[len(all)-1] {
			t.Skip("tried with the oldest and the newest version")
		}
		f(t, e)
	})
}

func openEdition(tb testing.TB, dir, version string) edition {
	tb.Helper()
	server := tb.TempDir()
	must(tb, os.Mkdir(filepath.Join(server, "cache"), 0o755))
	for from, to := range map[string]string{"server.jar": "mojang_" + version + ".jar", "server_mappings.txt": "mojang_" + version + "_mappings.txt"} {
		content, err := os.ReadFile(filepath.Join(dir, version, from))
		if err == nil {
			must(tb, os.WriteFile(filepath.Join(server, "cache", to), content, 0o644))
		}
	}
	p, err := provision.New(provision.Options{ServerDir: server, CacheDir: os.Getenv("GOPHER_CACHE"), Offline: true})
	must(tb, err)
	pack, err := p.Pack(tb.Context(), version)
	must(tb, err)
	data, err := versionpack.Load(versionpack.Options{Pack: pack.Static, Bundle: pack.Datapack})
	must(tb, err)
	jars, err := p.ServerJars(tb.Context(), version)
	must(tb, err)
	java, err := provision.FindJava(tb.Context(), "")
	must(tb, err)
	return edition{version, Runtime{Java: java.Path, Major: java.Major, ClassPath: jars}, data}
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

// java runs a class of testdata with the classes of the helper and the game.
func (e edition) java(tb testing.TB, threads int, dir, class string, args ...string) {
	tb.Helper()
	out := tb.TempDir()
	must(tb, os.CopyFS(out, os.DirFS(filepath.Join("gen", "classes"))))
	javac := filepath.Join(filepath.Dir(e.runtime.Java), "javac")
	if text, err := exec.Command(javac, "-nowarn", "-cp", out, "-d", out, filepath.Join("testdata", class+".java")).CombinedOutput(); err != nil {
		tb.Fatalf("%v\n%s", err, text)
	}
	h := New(Options{Heap: func() int64 { return 2 << 30 }, Threads: threads})
	arguments, err := h.arguments(e.runtime, dir, out)
	must(tb, err)
	arguments[len(arguments)-1] = "gopher.helper." + class
	command := exec.CommandContext(tb.Context(), e.runtime.Java, append(arguments, args...)...)
	command.Dir, command.WaitDelay = dir, time.Second
	if text, err := command.CombinedOutput(); err != nil {
		tb.Fatalf("%s: %v\n%s", class, err, text)
	}
}

func writeCompound(tb testing.TB, name string, c *nbt.Compound) {
	tb.Helper()
	must(tb, os.WriteFile(name, nbt.Encode(nil, "", c), 0o644))
}
