package provision

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRomaUsesThisProgramAndTheLibraryOfAJava(t *testing.T) {
	dir := t.TempDir()
	library := filepath.Join(dir, "jdk")
	for _, f := range []string{"lib/modules", "bin/" + javaExecutable} {
		f = filepath.Join(library, f)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	p := &Provisioner{options: Options{CacheDir: filepath.Join(dir, "cache")}}
	for range 2 { // the second time everything is there
		java, err := p.roma(Java{Path: filepath.Join(library, "bin", javaExecutable), Version: "25.0.5", Major: 25})
		if err != nil {
			t.Fatal(err)
		}
		if java.Major != 25 || java.Source != "roma" || filepath.Base(java.Path) != javaExecutable {
			t.Errorf("got %+v", java)
		}
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		a, err1 := os.Stat(self)
		b, err2 := os.Stat(java.Path)
		if err1 != nil || err2 != nil || a.Size() != b.Size() {
			t.Errorf("%s is not this program: %v, %v", java.Path, err1, err2)
		}
		text, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(java.Path)), "lib", "jdk"))
		if err != nil || string(text) != library {
			t.Errorf("the class library is %q, %v, not %q", text, err, library)
		}
	}
	if _, err := p.roma(Java{Path: filepath.Join(dir, "nothing", "bin", javaExecutable)}); err == nil {
		t.Error("a Java without a class library is accepted")
	}
}
