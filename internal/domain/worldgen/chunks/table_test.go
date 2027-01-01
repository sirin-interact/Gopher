package chunks_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// row is what one comparison with the game counted. verify.sh of the oracle makes its table of them.
type row struct {
	Test    string            // its name
	Chunks  int               // that were compared
	Bad     int               // of these, with a block that differs
	Blocks  int               // that were compared
	Wrong   int               // of these
	Changed int               // blocks that features and structures of the game changed, as a sample without any tells nothing
	Things  int               // that blocks hold, and mobs, that differ
	Ticks   int               // blocks and fluids that are looked at again in only one of the two
	Biomes  int               // chunks whose biomes differ
	Rough   int               // blocks and things that differ in structures that are not finished, which is no failure
	Without map[string]string // what we cannot make yet and left out, and why
	Worst   string            // the most common difference, and where it is
	Note    []string          // what else is wrong
}

// rows are those of the tests that run now.
var rows struct {
	sync.Mutex
	of map[*testing.T]*row
}

// count adds to the row of a test.
func count(t *testing.T, add func(*row)) {
	rows.Lock()
	defer rows.Unlock()
	if rows.of == nil {
		rows.of = map[*testing.T]*row{}
	}
	if rows.of[t] == nil {
		rows.of[t] = &row{Test: t.Name()}
		t.Cleanup(func() {
			rows.Lock()
			defer rows.Unlock()
			delete(rows.of, t)
		})
	}
	add(rows.of[t])
}

// tableRow writes the row of a test as a line of JSON into the file that the environment variable TABLE names, if it is set.
func tableRow(t *testing.T, d *differences, blocks int, worst string) {
	t.Helper()
	name := os.Getenv("TABLE")
	if name == "" {
		return
	}
	count(t, func(r *row) {
		r.Chunks, r.Bad, r.Blocks, r.Wrong, r.Worst = d.chunks, d.bad, blocks, d.n, worst
		if slices.Sort(r.Note); worst == "" && len(r.Note) > 0 {
			r.Worst = strings.Join(r.Note, "; ")
		}
		line, err := json.Marshal(r)
		if err != nil {
			t.Error(err)
			return
		}
		f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		if _, err := f.Write(append(line, '\n')); err != nil {
			t.Error(err)
		}
	})
}
