package chunks_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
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

// limit is how long one chunk may take before the maker is taken to run on.
const limit = 20 * time.Second

const tooLong = "takes longer than 20 seconds"

// safely runs f and returns the text of a panic, with the first line of our own code where it happened, or what it says when it takes too long.
func safely(f func()) string {
	done := make(chan string, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Sprintf("panic: %v, at %s", p, ourLine())
				return
			}
			done <- ""
		}()
		f()
	}()
	select {
	case s := <-done:
		return s
	case <-time.After(limit):
		return tooLong
	}
}

// ourLine returns the first line of the stack of this goroutine that lies in our own code and is not a test.
func ourLine() string {
	buf := make([]byte, 1<<13)
	stack := string(buf[:runtime.Stack(buf, false)])
	for _, l := range strings.Split(stack, "\n") {
		if strings.Contains(l, "internal/domain/worldgen") && !strings.Contains(l, "_test.go") {
			return strings.TrimSpace(l)
		}
	}
	return "unknown"
}

// readOnce keeps what it has read, as a world that is opened reads thousands of small files and the test opens hundreds of worlds.
type readOnce struct {
	layers
	*sync.Mutex // a world that took too long still reads
	known       map[string]file
}

type file struct {
	data []byte
	err  error
}

func (r readOnce) once(name string, read func() ([]byte, error)) ([]byte, error) {
	r.Lock()
	defer r.Unlock()
	f, ok := r.known[name]
	if !ok {
		f.data, f.err = read()
		r.known[name] = f
	}
	return f.data, f.err
}

func (r readOnce) JSON(kind, id string) ([]byte, error) {
	return r.once(kind+" "+id, func() ([]byte, error) { return r.layers.JSON(kind, id) })
}

func (r readOnce) Structure(id string) ([]byte, error) {
	return r.once("nbt "+id, func() ([]byte, error) { return r.layers.Structure(id) })
}

// changedFiles are the files below with one of them changed. Everything else is looked up below, as if the file was replaced.
type changedFiles struct {
	readOnce
	kind, id string // the kind and the id of the changed file
	raw      []byte // the changed bytes of it
}

func (c changedFiles) JSON(kind, id string) ([]byte, error) {
	if kind == c.kind && id == c.id {
		return c.raw, nil
	}
	return c.readOnce.JSON(kind, id)
}

// TestChangedWorldsNeverPanic changes the files of the game that a world reads in every small way, as a datapack may hold anything: each kind of
// folder of worldgen on its own, one file at a time, and makes a chunk of the world that reads it.
func TestChangedWorldsNeverPanic(t *testing.T) {
	data(t)
	env := os.Getenv("EACH")
	force, _ := strconv.Atoi(env)
	store := readOnce{layers{density.Dir(filepath.Join(where, version))}, &sync.Mutex{}, map[string]file{}}
	known := map[string]chunks.Options{} // the options of each dimension, found once
	// world returns the options of one dimension. As in TestGround, a dimension whose own features cannot be read yet is taken with a
	// datapack without them, so that the rest of the world is there to be changed.
	world := func(dimension string) chunks.Options {
		if o, ok := known[dimension]; ok {
			return o
		}
		o := options(t, dimension, "")
		_, err := chunks.New(o)
		if errors.Is(err, feature.ErrUnsupported) {
			o = options(t, dimension, "bare")
		}
		known[dimension] = o
		return o
	}
	for _, kind := range []string{"noise_settings", "density_function", "noise", "configured_carver", "structure", "structure_set", "template_pool", "processor_list", "placed_feature", "multi_noise_biome_source_parameter_list", "biome"} {
		files := walk(t, kind)
		if len(files) == 0 {
			t.Logf("%s has no files", kind)
			continue
		}
		total := 0
		for _, f := range files {
			total += countChanges(t, f)
		}
		every := max(total/15, 1) // so that a kind tries about 15 changes in all
		if env == "1" {           // EVERY change is tried
			every = 1
		} else if force > 0 {
			every = force
		}
		n := 0
		t.Run(kind, func(t *testing.T) {
			wrong, made := 0, 0
			first := ""
			for _, file := range files {
				raw, err := os.ReadFile(file.path)
				if err != nil {
					t.Fatal(err)
				}
				var doc any
				if err := json.Unmarshal(raw, &doc); err != nil {
					t.Fatal(err)
				}
				if _, is := doc.(map[string]any); !is {
					t.Logf("%s is no object, so nothing of it is changed", file.id)
					continue
				}
				o := world(file.dimension)
				changeEach(doc, func(path string) {
					if n++; n%every != 0 || wrong >= 10 {
						return
					}
					changed, err := json.Marshal(doc)
					if err != nil {
						t.Fatal(err)
					}
					o.Files = changedFiles{store, kind, file.id, changed}
					opened := false
					s := safely(func() {
						g, err := chunks.New(o)
						if err != nil {
							first = first + "\n    " + file.id + " changed " + path + ": " + err.Error()
							return // an error is a right answer
						}
						opened = true // what the game would read is there
						m, err := g.NewMaker()
						if err != nil {
							return
						}
						m.Ground(0, 0)
					})
					if opened {
						made++
					}
					if s != "" {
						wrong++
						t.Errorf("%s changed %s: %s", file.id, path, s)
						if s == tooLong { // the goroutine goes on and cannot be ended, so this kind stops here
							t.Fatalf("%s changed %s: %s", file.id, path, s)
						}
						if wrong >= 10 {
							t.Fatalf("%d failures in %s, going on no further", wrong, kind)
						}
					}
				})
			}
			t.Logf("%d files, %d of %d changes tried, %d of them made a chunk%s", len(files), n/every, total, made, first)
		})
	}
}

// fileOf is one file of the game with the name of its kind, its id and the dimension that reads it.
type fileOf struct {
	path, id, dimension string
}

// walk lists the files below worldgen/kind, with their ids and the dimension that reads them. It returns none for a kind that has no folder.
func walk(t *testing.T, kind string) []fileOf {
	t.Helper()
	root := filepath.Join(where, version, "data", "minecraft", "worldgen", kind)
	var l []fileOf
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		id := "minecraft:" + strings.TrimSuffix(filepath.ToSlash(rel), ".json")
		l = append(l, fileOf{path: p, id: id, dimension: dimensionOf(kind, id)})
		return nil
	}); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(kind, err)
		}
	}
	return l
}

// dimensionOf names the dimension whose settings the noise settings of one file are, or the overworld for anything else.
func dimensionOf(kind, id string) string {
	if kind == "noise_settings" {
		switch path := id[strings.LastIndexByte(id, ':')+1:]; path {
		case "nether", "end":
			return path
		}
	}
	return "overworld"
}

func countChanges(t *testing.T, f fileOf) int {
	t.Helper()
	raw, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, is := doc.(map[string]any); !is {
		t.Logf("%s is no object", f.id)
		return 0
	}
	n := 0
	changeEach(doc, func(string) { n++ })
	return n
}
