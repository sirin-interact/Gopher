package pluginhost

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestJavaReadsAllNames(t *testing.T) {
	locales := t.TempDir()
	names := "de_DE.iso88591\x00ko_KR.utf8\x00"
	var archive bytes.Buffer
	if err := binary.Write(&archive, binary.NativeEndian, []uint32{0xde020109, 0, 56, 2, 100, 40, uint32(len(names)), 1000, 0, 0}); err != nil {
		t.Fatal(err)
	}
	archive.WriteString(names)
	if err := os.WriteFile(filepath.Join(locales, "locale-archive"), archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(locales, "C.utf8"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locales, "C.utf8", "LC_CTYPE"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		environment []string
		want        bool
	}{
		{nil, false},
		{[]string{"LANG=C.UTF-8"}, true},
		{[]string{"LANG=ko_KR.UTF-8"}, true},
		{[]string{"LANG=en_US.UTF-8"}, false}, // often comes from the other end of SSH
		{[]string{"LANG=de_DE.ISO-8859-1"}, false},
		{[]string{"LANG=de_DE"}, false},
		{[]string{"LANG=ko_KR.UTF-8", "LC_ALL=C"}, false},
		{[]string{"LC_CTYPE=ko_KR.utf8", "LANG=C", "LC_ALL="}, true},
	} {
		if got := readsAllNames(c.environment, locales); got != c.want {
			t.Errorf("%q: %v", c.environment, got)
		}
	}
	if !readsAllNames([]string{"LANG=en_US.UTF-8"}, filepath.Join(locales, "none")) {
		t.Error("only glibc needs installed locales")
	}
}

func TestTemporaryFolder(t *testing.T) {
	usual, dir := t.TempDir(), t.TempDir()
	if flags, err := temporaryFolder(usual, dir); err != nil || flags != nil {
		t.Fatal(flags, err)
	}
	if left, err := os.ReadDir(usual); err != nil || len(left) != 0 {
		t.Fatal(left, err)
	}
	flags, err := temporaryFolder(filepath.Join(usual, "none"), dir)
	if err != nil || !slices.Equal(flags, []string{"-Djava.io.tmpdir=" + filepath.Join(dir, "tmp")}) {
		t.Fatal(flags, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tmp")); err != nil {
		t.Fatal(err)
	}
}
