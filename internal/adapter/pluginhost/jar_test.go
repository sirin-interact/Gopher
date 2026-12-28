package pluginhost

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func jarOf(t *testing.T, files map[string]string) Jar {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range files {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write([]byte(content))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLibrariesOfTheJar(t *testing.T) {
	jar := jarOf(t, map[string]string{
		"gopher/classpath/26.4.1.txt": "ab12 42 org/a/a-1.jar https://example.org/maven/\ncd34 7 org/b/b-2.jar https://example.org/other/\n",
		"gopher/classpath/short.txt":  "ab12 42 org/a/a-1.jar\n",
		"gopher/classpath/size.txt":   "ab12 many org/a/a-1.jar https://example.org/\n",
	})
	got, err := jar.Libraries("26.4.1")
	want := []Library{
		{Path: "org/a/a-1.jar", URL: "https://example.org/maven/org/a/a-1.jar", SHA256: "ab12", Size: 42},
		{Path: "org/b/b-2.jar", URL: "https://example.org/other/org/b/b-2.jar", SHA256: "cd34", Size: 7},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	for _, version := range []string{"1.8.8", "short", "size"} {
		if _, err := jar.Libraries(version); err == nil {
			t.Errorf("version %s has libraries", version)
		}
	}
	if _, err := (Jar("no archive")).Libraries("26.4.1"); err == nil {
		t.Error("a broken jar has libraries")
	}
}

func TestUnpack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache", "host")
	first, second := Jar("first"), Jar("second")
	path, err := first.Unpack(dir)
	if err != nil {
		t.Fatal(err)
	}
	about, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := first.Unpack(dir); again != path || err != nil {
		t.Errorf("got %s, %v", again, err)
	}
	if now, err := os.Stat(path); err != nil || !now.ModTime().Equal(about.ModTime()) {
		t.Errorf("the jar was written twice, %v", err)
	}
	if err := os.WriteFile(path, []byte("damaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Unpack(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "first" {
		t.Errorf("the jar holds %q", b)
	}
	other, err := second.Unpack(dir)
	if err != nil || other == path {
		t.Fatalf("got %s, %v", other, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Errorf("the folder holds %q", left)
	}
}
