package migrate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sirin-interact/gopher/internal/adapter/store"
)

// workDir is inside of the world folder, because that can be a device of its own and files are only renamed within one.
const workDir = ".gopher-upgrade"

const (
	fresh   = "new"
	former  = "old"
	records = "worlds.json"
)

// steps of an exchange. Each can be repeated after an interruption.
const (
	stepOut   = "out"   // the files of the world leave its folder
	stepIn    = "in"    // the converted ones take their place
	stepClean = "clean" // what is not needed any more is deleted
)

// record is what stays known about a world that Gopher has taken over.
type record struct {
	Software  string   `json:"software,omitempty"` // that had the world before
	From      string   `json:"from,omitempty"`     // Minecraft version that saved it
	To        string   `json:"to"`                 // that it is for now
	Version   int32    `json:"dataVersion"`        // the same as a number
	Backup    string   `json:"backup,omitempty"`
	Folders   []string `json:"folders,omitempty"` // that a converted world had before
	Merged    []string `json:"merged,omitempty"`  // those of them that became part of the first one
	Converted bool     `json:"converted,omitempty"`
	Linear    bool     `json:"linear,omitempty"` // it had files in the Linear format
	Lost      bool     `json:"lost,omitempty"`   // there was no level.dat
	Place     string   `json:"place,omitempty"`  // of the world of a plugin, when it is not where it was
	Seed      string   `json:"seed,omitempty"`   // of its land, which tells it from another world that somebody puts in its place
}

// isOf reports whether Gopher has had this very world before. Only of one that it was about to create it does not know the seed.
func (r record) isOf(w origin) bool {
	if seed := w.seed(); seed != "" && r.Seed != "" {
		return seed == r.Seed
	}
	return r.From != "" || r.Seed != "" || w.ours()
}

// journal exists while converted files are put in their place.
type journal struct {
	record
	Step  string   `json:"step"`
	Roots []string `json:"roots"` // suffixes of the folders whose content is exchanged
	Gone  []string `json:"gone"`  // suffixes of the folders that are deleted in the end
}

func journalFile(dir string) string { return filepath.Join(dir, workDir, "journal.json") }

func readJournal(dir string) (journal, error) {
	var j journal
	return j, readJSON(journalFile(dir), &j)
}

// enter keeps the step before when the new one cannot be written.
func (j *journal) enter(dir, step string) error {
	next := *j
	next.Step = step
	if err := writeJSON(journalFile(dir), next); err != nil {
		return err
	}
	*j = next
	return nil
}

func readJSON(name string, v any) error {
	content, err := os.ReadFile(name)
	if err == nil {
		err = json.Unmarshal(content, v)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// writeJSON replaces a file in one step.
func writeJSON(name string, v any) error {
	content, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(name, append(content, '\n'))
}

func replaceFile(name string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	temporary := name + ".tmp"
	f, err := os.Create(temporary)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := store.Rename(temporary, name); err != nil {
		return err
	}
	return store.SyncDir(filepath.Dir(name))
}
