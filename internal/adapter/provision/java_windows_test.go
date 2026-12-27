package provision

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestJavaBehindALauncherOutsideASCII uses a character that Western and Korean code pages have, but in other bytes than UTF-8.
func TestJavaBehindALauncherOutsideASCII(t *testing.T) {
	java, err := FindJava(t.Context(), "")
	if err != nil {
		t.Skip(err)
	}
	home := filepath.Join(t.TempDir(), "2×2")
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", home, filepath.Dir(filepath.Dir(java.Path))).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	defer os.Remove(home)
	t.Setenv(envRole, "launcher")
	t.Setenv(envHome, home)
	found, err := javaSearch{onPath: []string{selfAsJava(t)}}.run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(java.Path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.Stat(found.Path); err != nil || !os.SameFile(got, want) {
		t.Errorf("got %+v, %v; want the executable in %s", found, err, home)
	}
}
