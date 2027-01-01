package feature

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// changeEach calls use with every small change of a JSON document: each number, text, list and object becomes something else or is taken away.
// The document is changed in place and put back afterwards.
func changeEach(doc any, use func(path string)) {
	var visit func(path string, v any, set func(any))
	visit = func(path string, v any, set func(any)) {
		try := func(others ...any) {
			for _, other := range others {
				set(other)
				use(fmt.Sprintf("%s = %v", path, other))
			}
			set(v)
		}
		switch v := v.(type) {
		case float64:
			try(-1.0, 0.0, 1.0, 1e6, 1e12, 0.5)
		case string:
			try("x", "minecraft:stone", 3.0)
		case []any:
			try([]any{}, 3.0, nil)
			if len(v) > 0 {
				try([]any{v[0], v[0]})
			}
			for i := range v {
				visit(fmt.Sprintf("%s[%d]", path, i), v[i], func(to any) { v[i] = to })
			}
		case map[string]any:
			try(3.0, nil)
			for _, k := range sortedKeys(v) {
				was := v[k]
				delete(v, k)
				use(path + "." + k + " taken away")
				v[k] = was
				visit(path+"."+k, was, func(to any) { v[k] = to })
			}
		}
	}
	fields := doc.(map[string]any)
	for _, k := range sortedKeys(fields) {
		was := fields[k]
		delete(fields, k)
		use(k + " taken away")
		fields[k] = was
		visit(k, was, func(to any) { fields[k] = to })
	}
}

func sortedKeys(m map[string]any) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	slices.Sort(l)
	return l
}

// safely runs f and returns the text of a panic, or what it says when it takes too long.
func safely(f func()) string {
	done := make(chan string, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Sprintf("panic: %v", p)
				return
			}
			done <- ""
		}()
		f()
	}()
	select {
	case s := <-done:
		return s
	case <-time.After(5 * time.Second):
		return tooSlow
	}
}

const tooSlow = "takes longer than five seconds"

// TestChangedFilesNeverPanic changes the files of the game in every small way, as a datapack may hold anything: they are read or refused, and what
// was read can be placed.
func TestChangedFilesNeverPanic(t *testing.T) {
	f, b := realFacts(t), testBook(t)
	dir := filepath.Join(oracle.Dir(t), version, "data", "minecraft", "worldgen", "feature")
	var files []string
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	dirt, each := parse(t, f, "minecraft:dirt"), 23
	if v, err := strconv.Atoi(os.Getenv("EACH")); err == nil {
		each = v
	}
	if testing.Short() {
		each = 97
	}
	land := func() *Area {
		a := flatArea(f, 60)
		a.Warm = func(uint16, int32, int32, int32) float32 { return 0.1 }
		onDirt(a, dirt)
		return a
	}
	a, n, placed, wrong := land(), 0, 0, 0
	before := keepArea(a)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		changeEach(doc, func(path string) {
			if n++; n%each != 0 || wrong >= 40 {
				return
			}
			changed, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			var made Feature
			if s := safely(func() { made, err = b.Feature(changed) }); s != "" {
				wrong++
				t.Errorf("reading %s with %s: %s", name, path, s)
				return
			}
			if err != nil || made == nil {
				return
			}
			placed++
			if s := safely(func() { made.Place(a, random.NewXoroshiro(int64(n)), 8, 60, 8) }); s != "" {
				wrong++
				t.Errorf("placing %s with %s: %s", name, path, s)
				if s == tooSlow { // it goes on in this land
					a = land()
				}
			}
			for i, c := range a.Chunks {
				copy(c.States, before.states[i])
				for k := range c.Heights {
					copy(c.Heights[k][:], before.heights[i][k])
				}
				c.Tiles, c.Ticks, c.Beings, c.Loose = nil, nil, nil, nil
			}
		})
	}
	t.Logf("%d files, %d changes, %d of them placed", len(files), n/each, placed)
}

func TestChangeEachPutsBack(t *testing.T) {
	const text = `{"a":[1,{"b":"c"}],"d":{"e":2}}`
	var doc any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	changeEach(doc, func(path string) {
		raw, _ := json.Marshal(doc)
		if seen[string(raw)] {
			return
		}
		seen[string(raw)] = true
	})
	if raw, _ := json.Marshal(doc); string(raw) != text {
		t.Errorf("left %s", raw)
	}
	for _, want := range []string{`{"d":{"e":2}}`, `{"a":[1,{}],"d":{"e":2}}`, `{"a":[1,{"b":"x"}],"d":{"e":2}}`, `{"a":[1,{"b":"c"}],"d":{"e":-1}}`, `{"a":[],"d":{"e":2}}`, `{"a":[1,1],"d":{"e":2}}`} {
		if !seen[want] {
			t.Errorf("%s was not tried", want)
		}
	}
}
