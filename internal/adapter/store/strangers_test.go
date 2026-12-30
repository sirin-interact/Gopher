package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestDimensionsStayInTheWorld: the names in a world can come from anybody who has made it.
func TestDimensionsStayInTheWorld(t *testing.T) {
	names := []key.Key{"minecraft:../../../../private/deep", "minecraft:x/../../../../../private/deep", "a/../../../../private:deep", "a/../private:deep", "minecraft:the_end/../the_nether",
		"minecraft:..", "minecraft:.", "minecraft:", "nothing", `minecraft:..\..\..\..\private`}
	for _, version := range []int32{4671, 5141} {
		for _, lost := range []bool{false, true} {
			top := t.TempDir()
			dir := filepath.Join(top, "some", "where", "on", "the", "disk")
			o := Options{Dir: filepath.Join(dir, "world"), Data: testData(t, version), New: &NewWorld{Seed: 5}}
			l, info := openLevel(t, o)
			settings, err := l.Saved(nil, genSettings)
			must(t, err)
			settings = settings.Clone()
			dims, _ := settings.Compound("dimensions")
			for _, name := range names {
				dims.Put(string(name), nbt.NewCompound().Put("type", string(overworld)))
			}
			must(t, l.PutSaved(nil, genSettings, settings))
			must(t, l.Save(info))
			must(t, l.Close())
			if lost {
				must(t, os.Remove(levelFile(o.Dir)))
				must(t, os.Remove(levelFile(o.Dir)+"_old"))
			}
			l, info = openLevel(t, o)
			must(t, l.Save(info))
			must(t, l.Close())
			if len(info.Dimensions) != 3 {
				t.Errorf("version %d: the dimensions are %v", version, info.WorldIDs)
			}
			for _, name := range filesBelow(t, top) {
				if !strings.HasPrefix(name, "some/where/on/the/disk/world/") && !strings.HasPrefix(name, "some/where/on/the/disk/world_") || strings.Contains(name, "private") {
					t.Errorf("version %d, without level.dat %v: %s was written", version, lost, name)
				}
			}
		}
	}
}

func TestFoldersOfDimensions(t *testing.T) {
	for _, name := range []key.Key{overworld, "minecraft:arena", "maps:one/two", "a.b:c-d/e_f.g"} {
		if !HasFolder(name) {
			t.Errorf("%s has no folder", name)
		}
	}
}
