package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// TestReleasesRoundAlike: x*y+z is rounded twice in the game, and so it has to be on every machine that a release is for.
func TestReleasesRoundAlike(t *testing.T) {
	script, err := os.ReadFile("../../packaging/build.sh")
	if err != nil {
		t.Fatal(err)
	}
	flag := regexp.MustCompile(`-gcflags=all=(\S+)`).FindSubmatch(script)
	if flag == nil {
		t.Fatal("releases are built without the flag")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "p.go")
	const code = `package p

func Double(x, y, z float64) float64 { return x*y + z }
func Single(x, y, z float32) float32 { return z - x*y }
`
	if err := os.WriteFile(source, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	inOneStep := func(flags ...string) bool {
		t.Helper()
		c := exec.Command("go", append(append([]string{"tool", "compile", "-S", "-p", "p", "-o", filepath.Join(dir, "p.o")}, flags...), source)...)
		c.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64")
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return regexp.MustCompile(`\sFN?M(ADD|SUB)[SD]\s`).Match(out)
	}
	if inOneStep(string(flag[1])) {
		t.Error("releases for ARM round x*y+z only once")
	}
	if !inOneStep() {
		t.Error("the compiler does the same without the flag, so nobody needs it any more")
	}
}
