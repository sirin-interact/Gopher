package feature

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/older"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// olderFiles reads the files of an older version as those of this one.
type olderFiles struct{ dir string }

func (d olderFiles) JSON(kind, id string) ([]byte, error) { return dataFiles{d.dir}.JSON(kind, id) }
func (d olderFiles) Structure(id string) ([]byte, error)  { return dataFiles{d.dir}.Structure(id) }
func worldgenOf(tb testing.TB, v string) string {
	return filepath.Join(oracle.Dir(tb), v, "data", "minecraft", "worldgen")
}

// TestOlderFormsReadTheSame reads all features of an older version and of this one, with the same blocks. Most of them did not change but for their form, so
// both have to come out the same. What is different or cannot be read is counted, and may not become more.
func TestOlderFormsReadTheSame(t *testing.T) {
	f := realFacts(t)
	for v, least := range map[string][2]int{"26.3": {202, 224}, "26.2": {174, 189}, "26.1.2": {169, 183}, "1.21.11": {115, 115}} { // how many features and how many placed ones are the same
		t.Run(v, func(t *testing.T) {
			files, err := older.Open(olderFiles{worldgenOf(t, v)}, "minecraft:overworld")
			if err != nil {
				t.Fatal(err)
			}
			for i, kind := range [2]string{"feature", "placed_feature"} {
				now, then := realBook(t), NewBook(f, files)
				now.angles, now.old = then.angles, then.old // how a version finds a sine and counts steps is no part of its files
				same, unread := 0, map[string][]string{}
				var changed []string
				names, _ := filepath.Glob(filepath.Join(worldgenOf(t, version), kind, "*.json"))
				for _, n := range names {
					id, _ := json.Marshal("minecraft:" + strings.TrimSuffix(filepath.Base(n), ".json"))
					read := func(b *Book) (any, error) {
						if kind == "feature" {
							return b.Feature(id)
						}
						return b.Placed(id)
					}
					if _, err := files.JSON(kind, strings.Trim(string(id), `"`)); err != nil {
						if !strings.Contains(err.Error(), "cannot find") && !strings.Contains(err.Error(), "no such") {
							t.Errorf("%s: %v", id, err)
						}
						continue // the older version does not have it
					}
					a, err := read(now)
					if err != nil {
						continue
					}
					b, err := read(then)
					name := strings.TrimPrefix(strings.Trim(string(id), `"`), "minecraft:")
					switch {
					case err != nil:
						unread[err.Error()] = append(unread[err.Error()], name)
					case reflect.DeepEqual(a, b):
						same++
					default:
						changed = append(changed, name)
					}
				}
				slices.Sort(changed)
				t.Logf("%s: %d are the same, %d are not: %v", kind, same, len(changed), changed)
				for why, l := range unread {
					t.Logf("  cannot read %d: %s: %v", len(l), why, l[:min(len(l), 5)])
				}
				if same < least[i] {
					t.Errorf("only %d of %s are the same, there were %d", same, kind, least[i])
				}
			}
		})
	}
}
