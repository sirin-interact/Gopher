package helper

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// archivesIn lists the finished ones of all versions.
func archivesIn(t *testing.T, cache string) []string {
	t.Helper()
	all, err := filepath.Glob(filepath.Join(cache, "*", "*-"+archiveFile))
	must(t, err)
	return all
}

// TestPreparedStarts makes an archive with the game and has other servers use it, whatever somebody did to it meanwhile.
func TestPreparedStarts(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, e edition) {
		d, at := dimension(t, e.data, "minecraft:overworld"), geom.ChunkPos{X: 500, Z: -500}
		root := filepath.Join(t.TempDir(), "cache")
		cache := func() string { return filepath.Join(root, "start") }
		jars := func() (all []string) {
			for i := range e.runtime.ClassPath {
				all = append(all, filepath.Join(root, "server", strconv.Itoa(i)+".jar"))
			}
			return all
		}
		must(t, os.MkdirAll(filepath.Join(root, "server"), 0o755))
		for i, jar := range jars() {
			content, err := os.ReadFile(e.runtime.ClassPath[i])
			must(t, err)
			must(t, os.WriteFile(jar, content, 0o644))
		}
		server := func(dir string) *Helper {
			h := e.helper(t, func(o *Options) {
				o.Cache, o.Dir, o.Threads, o.Output = cache(), filepath.Join(t.TempDir(), dir), alone, logTo{t}
				o.Log = slog.New(slog.NewTextHandler(logTo{t}, nil))
				o.Runtime = func(context.Context) (Runtime, error) {
					return Runtime{Java: e.runtime.Java, Major: e.runtime.Major, ClassPath: jars()}, nil
				}
			})
			e.open(t, h, t.TempDir())
			return h
		}
		land := func(h *Helper) (*world.Column, *session) {
			start := time.Now()
			c, _, err := h.Generate(t.Context(), d, at)
			must(t, err)
			t.Logf("a chunk after %v", time.Since(start).Round(time.Millisecond))
			return c, h.session
		}

		h := server("first")
		want, s := land(h)
		defer want.Release()
		if s.archive != nil {
			t.Fatal("there is an archive before anybody made one")
		}
		start := time.Now()
		h.rest()
		made := archivesIn(t, cache())
		if len(made) != 1 {
			t.Fatalf("archives: %q", made)
		}
		about, err := os.Stat(made[0])
		must(t, err)
		t.Logf("%d MiB after %v", about.Size()>>20, time.Since(start).Round(time.Millisecond))
		if left, _ := filepath.Glob(filepath.Join(h.o.Dir, rehearsalFolder)); len(left) > 0 {
			t.Errorf("%q stays", left)
		}

		try := func(h *Helper, used bool) {
			t.Helper()
			got, s := land(h)
			defer got.Release()
			if (s.archive != nil) != used || s.tail.refusal() != "" || h.spurned {
				t.Errorf("archive %v, which the JVM refuses with %q", s.archive, s.tail.refusal())
			}
			if blocks, biomes := e.differences(t, want, got); blocks > 50 || biomes > 0 {
				t.Errorf("%d blocks and %d biomes are not the same", blocks, biomes)
			}
		}
		try(h, true)
		must(t, h.Close())
		try(server(filepath.Join("another", "much", "deeper")), true)

		moved := filepath.Join(t.TempDir(), "moved")
		must(t, os.Rename(root, moved))
		root = moved
		content, err := os.ReadFile(archivesIn(t, cache())[0])
		must(t, err)
		try(server("moved"), true)

		for i := len(content) / 4; i < len(content); i += 1 << 20 {
			content[i] ^= 0x55
		}
		hurt := archivesIn(t, cache())[0]
		must(t, os.Remove(hurt)) // the JVMs before this still have it
		must(t, os.WriteFile(hurt, content, 0o644))
		try(server("damaged"), false)

		sum, err := checksum(hurt)
		must(t, err)
		must(t, os.Rename(hurt, filepath.Join(filepath.Dir(hurt), sum+"-"+archiveFile)))
		h = server("crashes")
		got, s := land(h)
		got.Release()
		if s.archive != nil && s.archive.file != "" && !h.spurned || len(archivesIn(t, cache())) != 0 {
			t.Errorf("an archive that lets Java crash is still there: %q", archivesIn(t, cache()))
		}
		must(t, h.Close())
		h = server("later")
		got, _ = land(h)
		got.Release()
		if h.rest(); len(archivesIn(t, cache())) != 0 {
			t.Error("it is made again at once")
		}
	})
}
