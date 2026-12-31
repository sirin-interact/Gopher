package main

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/mem/memtest"
)

// lyingArchive has a file that says it is much larger than it is, as damaged archives do.
func lyingArchive(t testing.TB, name string, size uint64) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	content := []byte(`{"pack":{"description":"a"}}`)
	w, err := z.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store, CompressedSize64: uint64(len(content)), UncompressedSize64: size})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestArchivesThatLie: a damaged datapack is named as such. It does not take all memory, which would end the server.
func TestArchivesThatLie(t *testing.T) {
	for _, size := range []uint64{1 << 32, 1 << 50, 1<<63 - 1} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "datapacks"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "datapacks", "a.zip"), lyingArchive(t, packFile, size), 0o644); err != nil {
			t.Fatal(err)
		}
		var list []port.Datapack
		var err error
		taken := memtest.Taken(func() { list, err = (&datapacks{dir: dir}).list() })
		if err != nil || len(list) != 2 || list[1].Problem == "" {
			t.Errorf("%d: %+v, %v", size, list, err)
		}
		if taken > 4<<20 {
			t.Errorf("%d bytes for a file that says it has %d", taken, size)
		}
	}
}

// FuzzArchive puts a file into the folder for datapacks that only claims to be one, or that says wrong things about its size.
func FuzzArchive(f *testing.F) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, doc := range map[string]string{packFile: `{"pack":{"description":{"text":"a"},"min_format":1,"max_format":200}}`, "data/a/function/b.mcfunction": "say hi", "../c": "d", "/e": "f"} {
		w, err := z.Create(name)
		if err != nil {
			f.Fatal(err)
		}
		_, _ = w.Write([]byte(doc))
	}
	if err := z.Close(); err != nil {
		f.Fatal(err)
	}
	f.Add(b.Bytes())
	f.Add(b.Bytes()[:b.Len()/2])
	f.Add(lyingArchive(f, packFile, 1<<32))
	f.Add(lyingArchive(f, paperPlugin, 1<<40))
	f.Fuzz(func(t *testing.T, file []byte) {
		dir := t.TempDir()
		folder, copied := filepath.Join(dir, "world", "datapacks"), filepath.Join(dir, "all", "copied")
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "a.zip"), file, 0o644); err != nil {
			t.Fatal(err)
		}
		d := &datapacks{dir: filepath.Join(dir, "world")}
		taken := memtest.Taken(func() {
			if list, err := d.list(); err != nil || len(list) != 2 {
				t.Errorf("%d datapacks, %v", len(list), err)
			}
			d.hasLand(inFolder + "a.zip")
		})
		if taken > 16<<20+2000*uint64(len(file)) {
			t.Errorf("%d bytes for a file of %d", taken, len(file))
		}
		if files, closer, err := d.openPack(inFolder + "a.zip"); err == nil {
			if len(file) < 1<<16 {
				_ = os.CopyFS(copied, files)
			}
			_ = closer.Close()
		}
		d.warn(log.Logger{}, fs.ErrInvalid)
		beside, _ := os.ReadDir(dir)
		inside, _ := os.ReadDir(filepath.Join(dir, "all"))
		if len(beside) > 2 || len(inside) > 1 {
			t.Errorf("files outside of the folder: %v, %v", beside, inside)
		}
		hasBootstrapper(filepath.Join(folder, "a.zip"))
	})
}
