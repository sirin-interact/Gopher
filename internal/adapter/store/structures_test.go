package store

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestStructuresOfAWorld(t *testing.T) {
	for version, folder := range map[int32]string{4671: "structures", 4790: "structure"} {
		dir := t.TempDir()
		l, _ := openLevel(t, Options{Dir: dir, Data: testData(t, version), New: &NewWorld{}})
		if file, err := l.ReadStructure("a:b/c"); file != nil || err != nil {
			t.Errorf("found %q, %v", file, err)
		}
		must(t, l.WriteStructure("a:b/c", []byte("one")))
		must(t, l.WriteStructure("a:b/c", []byte("two")))
		if got := content(t, filepath.Join(dir, "generated", "a", folder, "b", "c.nbt")); got != "two" {
			t.Errorf("the file has %q", got)
		}
		putFile(t, filepath.Join(dir, "generated", "old", "structures", "d.nbt"), "old")
		if file, err := l.ReadStructure("old:d"); string(file) != "old" || err != nil {
			t.Errorf("read %q, %v", file, err)
		}
		if got := l.Structures(); !slices.Equal(got, []key.Key{"a:b/c", "old:d"}) {
			t.Errorf("the world has %v", got)
		}
		before := filesBelow(t, dir)
		for _, name := range []key.Key{"b", "a:", ":b", "a:../../../b", "../a:b", "a:/b", "a:b/", `a:b\c`, "a:c:b"} {
			if err := l.WriteStructure(name, []byte("x")); err == nil {
				t.Errorf("%q was written", name)
			}
			if _, err := l.ReadStructure(name); err == nil {
				t.Errorf("%q was read", name)
			}
		}
		if after := filesBelow(t, dir); !slices.Equal(after, before) {
			t.Errorf("before %v, after %v", before, after)
		}
	}
}
