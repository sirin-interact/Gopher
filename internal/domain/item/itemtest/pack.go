package itemtest

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Versions are the versions this server supports.
var Versions = []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}

// EachPack runs f with the version pack of every version, or skips the test when GOPHER_PACK_DIR is not set.
func EachPack(t *testing.T, load func(pack, bundle string) (*registry.Data, error), f func(*testing.T, *registry.Data)) {
	dir := packDir(t)
	for _, v := range Versions {
		t.Run(v, func(t *testing.T) {
			path := filepath.Join(dir, v)
			d, err := load(path+".gvp", path+".gvpd")
			if err != nil {
				t.Fatal(err)
			}
			f(t, d)
		})
	}
}

func packDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	return dir
}

// Table reads columns of a pack table from the JSON dump beside the pack, or skips the test when there is no dump.
func Table(t *testing.T, d *registry.Data, name string, columns any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(packDir(t), d.Version.Name+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("the pack of %s has no JSON dump", d.Version.Name)
	}
	var tables map[string]json.RawMessage
	if err == nil {
		err = json.Unmarshal(b, &tables)
	}
	if err == nil {
		err = json.Unmarshal(tables[name], columns)
	}
	if err != nil {
		t.Fatal(err)
	}
}
