package migrate

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// Whoever has made a world decides what is in its files.

func TestDimensionsStayInTheWorld(t *testing.T) {
	evil := func(name string) string {
		return `{DataVersion:5023,data:{seed:77L,` + strings.Replace(dimensionsOf, "}}", fmt.Sprintf(`},%q:{type:"minecraft:overworld"}}`, name), 1) + `}}`
	}
	for _, name := range []string{"minecraft:../../../../../private", "a/../private:deep", "minecraft:x/../the_end"} {
		for place, make := range map[string]func(string){
			"level.dat": func(dir string) {
				levelOf(t, dir, v1211, 1, `,WorldGenSettings:`+strings.TrimSuffix(strings.TrimPrefix(evil(name), `{DataVersion:5023,data:`), "}"))
			},
			"vanilla": func(dir string) {
				newVanilla(t, dir, v263)
				writeSNBT(t, filepath.Join(dir, savedFile("world_gen_settings")), evil(name))
			},
			"Paper": func(dir string) {
				newPaper(t, dir, v263)
				writeSNBT(t, filepath.Join(dir, overworld, savedFile("world_gen_settings")), evil(name))
			},
			"hidden": func(dir string) {
				newVanilla(t, dir, v263)
				levelOf(t, dir, v263, 1, oldSettings)
				writeSNBT(t, filepath.Join(dir, savedFile("world_gen_settings")), evil(name))
			},
		} {
			for _, version := range []string{"same", "newer"} {
				top := t.TempDir()
				o := options(filepath.Join(top, "some", "where"), v2641)
				if version == "same" {
					if o.Version = v263; place == "level.dat" {
						o.Version = v1211
					}
				}
				make(o.Dir)
				before := contentOf(t, top)
				if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "a folder of their own") {
					t.Errorf("%s in %s, %s version: got %v", name, place, version, err)
				}
				if after := contentOf(t, top); !maps.Equal(before, after) {
					t.Errorf("%s in %s, %s version: the files are now %q", name, place, version, namesOf(after))
				}
			}
		}
	}
}
