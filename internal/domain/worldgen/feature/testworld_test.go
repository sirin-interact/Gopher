package feature

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

const version = "26.4.1"

var loadFacts = sync.OnceValues(func() (*Facts, error) {
	dir := filepath.Join(os.Getenv("GOPHER_WORLDGEN_ORACLE"), "gvp")
	d, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, version+".gvp"), Bundle: filepath.Join(dir, version+".gvpd")})
	if err != nil {
		return nil, err
	}
	return NewFacts(d)
})

// realFacts returns the blocks of the game.
func realFacts(tb testing.TB) *Facts {
	tb.Helper()
	oracle.Dir(tb)
	f, err := loadFacts()
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// dataFiles reads the worldgen files of the game.
type dataFiles struct{ dir string }

func (d dataFiles) JSON(kind, id string) ([]byte, error) {
	return os.ReadFile(filepath.Join(d.dir, kind, strings.TrimPrefix(id, "minecraft:")+".json"))
}

// Structure reads the blocks of a structure of the game.
func (d dataFiles) Structure(id string) ([]byte, error) {
	return os.ReadFile(filepath.Join(d.dir, "..", "structure", strings.TrimPrefix(id, "minecraft:")+".nbt"))
}

// realBook returns a book of the features of the game.
func realBook(tb testing.TB) *Book {
	f := realFacts(tb)
	return NewBook(f, dataFiles{filepath.Join(oracle.Dir(tb), version, "data", "minecraft", "worldgen")})
}

// flatArea returns nine chunks from -64 to 320 with stone up to below ground and air above.
func flatArea(f *Facts, ground int32) *Area {
	stone, _ := f.Parse("minecraft:stone")
	var chunks [9]*Chunk
	for i := range chunks {
		c := &Chunk{X: int32(i%3) - 1, Z: int32(i/3) - 1, States: make([]State, 384<<8), Biomes: make([]uint16, 384<<8)}
		for k := range c.States {
			c.States[k] = f.Air
			if int32(k>>8)-64 < ground {
				c.States[k] = stone
			}
		}
		f.Measure(c, -64)
		chunks[i] = c
	}
	return NewArea(f, 1, -64, 320, 63, chunks)
}

// walk calls do for every object and every value in the JSON of all files below a folder of worldgen, with the name of the field.
func walk(tb testing.TB, kind string, do func(file, field string, raw json.RawMessage)) {
	tb.Helper()
	root := filepath.Join(oracle.Dir(tb), version, "data", "minecraft", "worldgen", kind)
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var visit func(field string, raw json.RawMessage)
		visit = func(field string, raw json.RawMessage) {
			do(filepath.Base(path), field, raw)
			var o map[string]json.RawMessage
			var l []json.RawMessage
			if json.Unmarshal(raw, &o) == nil {
				for k, v := range o {
					visit(k, v)
				}
			} else if json.Unmarshal(raw, &l) == nil {
				for _, v := range l {
					visit(field, v)
				}
			}
		}
		visit("", data)
		return nil
	})
	if err != nil || files == 0 {
		tb.Fatalf("%d files of %s: %v", files, kind, err)
	}
}

func parse(tb testing.TB, f *Facts, name string) State {
	tb.Helper()
	s, err := f.Parse(name)
	if err != nil {
		tb.Fatal(err)
	}
	return s
}
