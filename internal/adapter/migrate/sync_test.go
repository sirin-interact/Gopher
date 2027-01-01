package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func toCopy(t testing.TB, root string, n int) (string, tree) {
	t.Helper()
	from := filepath.Join(root, "original")
	when := time.Unix(1_700_000_000, 0)
	for i := range n + 2 {
		name := fmt.Sprintf("players/%d.dat", i)
		if i == n {
			name = "region/r.0.0.mca"
		}
		if i == n+1 {
			name = "region/c.1.2.mcc"
		}
		path := filepath.Join(from, name)
		must(t, os.MkdirAll(filepath.Dir(path), 0o755))
		must(t, os.WriteFile(path, make([]byte, 2048), 0o644))
		must(t, os.Chtimes(path, when, when))
	}
	files, err := list(from)
	must(t, err)
	return from, files
}

func TestBackupAndConvertedFiles(t *testing.T) {
	root := t.TempDir()
	from, files := toCopy(t, root, 20)
	tmp, dst := filepath.Join(root, "partial"), filepath.Join(root, "backup")
	must(t, copyAny(from, tmp))
	must(t, finishFolder(tmp, dst))
	copy, err := list(dst)
	must(t, err)
	if !files.same(copy) {
		t.Fatal("backup lost files or changed their dates")
	}
	for i, f := range files {
		src, err := os.Stat(f.path)
		must(t, err)
		other, err := os.Stat(copy[i].path)
		must(t, err)
		if os.SameFile(src, other) {
			t.Errorf("backup linked %s", f.name)
		}
	}
	work := filepath.Join(root, "prepared")
	must(t, (&takeover{}).prepare(t.Context(), files, work))
	name := filepath.Join("players", "1.dat")
	must(t, os.WriteFile(filepath.Join(work, name), []byte("converted"), 0o644))
	must(t, syncFolder(work))
	for _, dir := range []string{from, dst, work} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		must(t, err)
		if dir == work && string(data) != "converted" || dir != work && len(data) != 2048 {
			t.Errorf("wrong contents in %s", dir)
		}
	}
}

// Copy ordinary files and both kinds of region file. The conversion may
// link regions, while a backup must always own its bytes.
func BenchmarkCopyAndSync(b *testing.B) {
	for _, mode := range []string{"backup", "convert"} {
		b.Run(mode, func(b *testing.B) {
			root := b.TempDir()
			from, files := toCopy(b, root, 64)
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				i++
				path := filepath.Join(root, fmt.Sprint(i))
				if mode == "backup" {
					must(b, copyAny(from, path+partial))
					must(b, finishFolder(path+partial, path))
				} else {
					must(b, (&takeover{}).prepare(b.Context(), files, path))
					must(b, syncFolder(path))
				}
			}
		})
	}
}
