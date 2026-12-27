package pluginhost

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBase64BugByVersion(t *testing.T) {
	for version, want := range map[string]bool{
		"": true, "17.0.21": true, "21.0.13.1": false, "25": true, "25.0.2": true, "25.0.5": true, "25.0.5.1": false, "25.0.6": false,
		"25.1": false, "26.0.2": true, "27": true, "27.0.1.1": false, "28-ea": false, "28": false,
	} {
		if got := hasBase64Bug(parseVersion(version)); got != want {
			t.Errorf("%q: %v", version, got)
		}
	}
}

func TestJavaVersionComesFromTheReleaseFile(t *testing.T) {
	home := t.TempDir()
	java := filepath.Join(home, "bin", "java")
	if v := javaVersion(java); v != nil {
		t.Fatal(v)
	}
	if err := os.WriteFile(filepath.Join(home, "release"), []byte("IMPLEMENTOR=\"x\"\r\nJAVA_VERSION=\"25.0.5.1\"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := javaVersion(java); len(v) != 4 || v[0] != 25 || v[3] != 1 {
		t.Fatal(v)
	}
	if err := errors.Join(os.Mkdir(filepath.Dir(java), 0o700), os.WriteFile(java, nil, 0o700)); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "java")
	if err := os.Symlink(java, link); err != nil {
		t.Skip(err)
	}
	if v := javaVersion(link); len(v) != 4 {
		t.Fatal("not found behind a link:", v)
	}
}

func TestSpinBudget(t *testing.T) {
	for cpus, want := range map[int]time.Duration{1: 0, 2: 20 * time.Microsecond, 3: 50 * time.Microsecond, 4: 200 * time.Microsecond, 64: 200 * time.Microsecond} {
		if got := spinBudget(cpus); got != want {
			t.Errorf("%d CPUs: %v", cpus, got)
		}
	}
}

func TestSpinningStopsWhenItKeepsFailing(t *testing.T) {
	s := spinner{budget: time.Microsecond}
	tries := 0
	never := func() bool { tries++; return false }
	for range missesAllowed {
		s.until(never)
	}
	tries = 0
	for range waitsSkipped {
		s.until(never)
	}
	if tries != 0 {
		t.Fatal("spun", tries, "times while spinning was off")
	}
	if s.until(func() bool { return true }); s.misses != 0 {
		t.Fatal("a success must switch spinning on again")
	}
	if (&spinner{}).until(func() bool { return true }) {
		t.Fatal("no budget, no spinning")
	}
}

func TestLogLimit(t *testing.T) {
	var l logLimit
	if _, ok := l.allow("a", 0); !ok {
		t.Fatal("first")
	}
	for range 5 {
		if _, ok := l.allow("a", time.Millisecond); ok {
			t.Fatal("too many")
		}
	}
	if _, ok := l.allow("b", time.Millisecond); !ok {
		t.Fatal("names are separate")
	}
	if n, ok := l.allow("a", 2*time.Second); !ok || n != 5 {
		t.Fatal(n, ok)
	}
}
