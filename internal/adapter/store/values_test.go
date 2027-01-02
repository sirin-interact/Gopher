package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestEachWorldHasItsOwnValues: what plugins keep with the worlds, in the four layouts and where the first versions of Gopher left it.
func TestEachWorldHasItsOwnValues(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		for _, vanilla := range []bool{false, true} {
			t.Run(fmt.Sprint(version, " vanilla ", vanilla), func(t *testing.T) {
				o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}}
				if vanilla {
					settings := nbt.NewCompound().Put("seed", int64(3)).Put("dimensions", normalTerrain())
					data := nbt.NewCompound().Put("DataVersion", version)
					if version < NewFolders {
						intoLevel(data, genSettings, settings)
						must(t, os.MkdirAll(filepath.Join(o.Dir, "DIM-1"), 0o755))
					} else {
						must(t, writeNBT(dataPath(o.Dir, genSettings), "", nbt.NewCompound().Put("data", settings)))
					}
					must(t, writeNBT(levelFile(o.Dir), "", nbt.NewCompound().Put("Data", data)))
				}
				l, info := openLevel(t, o)
				must(t, l.PutSaved(info.Dimensions[1], container, snbt(t, `{"a:new":"nether","a:both":"nether"}`)))
				// Versions before have put this there.
				main := l.levels[o.Dir].Clone()
				if !main.Has(valuesOfOthers) {
					main.Put(valuesOfOthers, snbt(t, `{"minecraft:the_nether":{BukkitValues:{"a:old":1,"a:both":"old"}},"minecraft:the_end":{BukkitValues:{"a:end":2}}}`))
				}
				main.Put("BukkitValues", snbt(t, `{"a:over":3}`))
				done := l.change()
				err := l.writeLevel(o.Dir, main)
				done()
				must(t, err)
				must(t, l.Close())
				want := map[key.Key]string{overworld: `{"a:over":3}`, nether: `{"a:both":"nether","a:new":"nether","a:old":1}`, end: `{"a:end":2}`}
				if vanilla && version < NewFolders { // there the values stay where they are
					want[nether], want[end] = `{"a:both":"nether","a:new":"nether"}`, ""
				}
				for range 2 {
					l, info = openLevel(t, o)
					for _, d := range info.Dimensions {
						got, err := l.Saved(d, container)
						if text := nbt.Sorted(got); err != nil || got == nil && want[d.Key] != "" || got != nil && text != want[d.Key] {
							t.Errorf("%s has %s, %v, want %s", d.Key, text, err, want[d.Key])
						}
					}
					must(t, l.PutSaved(info.Dimensions[2], container, snbt(t, `{}`)))
					want[end] = "{}"
					must(t, l.Save(info))
					must(t, l.Close())
				}
			})
		}
	}
}
