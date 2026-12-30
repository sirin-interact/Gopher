package plugapi

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSilentEvents wants the list of events that plugins never hear to name those of the bridge that the core never sends, so
// that nobody is told of events that come after all.
func TestSilentEvents(t *testing.T) {
	list, err := os.ReadFile("../../../bridge/host/src/main/resources/gopher/plugin/silent-events.txt")
	if err != nil {
		t.Fatal(err)
	}
	var source strings.Builder
	err = filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		text, err := os.ReadFile(path)
		source.Write(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(list)) {
		class, sent, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && class != "#" && strings.Contains(source.String(), "event."+sent+"{") {
			t.Errorf("plugins hear %s now, so it does not belong into the list", class)
		}
	}
}
