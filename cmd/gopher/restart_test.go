package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestRestart has the server come back in the same console, twice, because the second time is another case on Windows.
func TestRestart(t *testing.T) {
	k := endToEnd(t, newest())
	r := k.start(t, k.folder(t, ""))
	for range 2 {
		r.command("restart")
		r.says("Stopping the server (restart command)")
		r.expect(ready, startLimit)
	}
	r.addr = lastPlace(r.output())
	r.join(client.Options{Name: "Alice"})
	r.command("say still here")
	r.says("still here")
	r.stop()
}

func lastPlace(said string) string {
	all := place.FindAllStringSubmatch(said, -1)
	return all[len(all)-1][1]
}

func TestRestartWithAScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("it opens a window")
	}
	k := endToEnd(t, newest())
	dir := k.folder(t, "")
	if err := os.WriteFile(filepath.Join(dir, "start.sh"), []byte("echo done >script.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, dir)
	r.command("restart")
	r.says("Started ./start.sh")
	r.wantEnd(exitOK)
}
