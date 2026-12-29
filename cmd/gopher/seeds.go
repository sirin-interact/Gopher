package main

import (
	"maps"
	"math/rand/v2"
	"os"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	structureSets = "worldgen/structure_set/"
	strongholds   = "minecraft:strongholds" // whose seed may have 64 bits
	oldLayout     = "1.21.11"               // the last version with the files of a world in the folder of its name
)

func (l *lands) seeds(dim key.Key, name string) helper.Seeds {
	w := l.orUsual(dim, name)
	return helper.Seeds{Structures: w.Seeds.Structures, Features: w.Seeds.Features}
}

// drawSeeds gives a world the seeds that its owner leaves to chance, and keeps them in one of its files for the next run.
func (s *site) drawSeeds(have *config.Seeds, name string, files []string) {
	structures, features := map[string]int64{}, map[string]int64{}
	if have.AllStructures {
		for _, set := range entriesOf(s.data, structureSets) {
			if _, ok := have.Structures[set]; ok {
				continue
			}
			if structures[set] = int64(rand.Int32()); set == strongholds {
				structures[set] = rand.Int64()
			}
		}
	}
	if have.AllFeatures {
		for _, feature := range entriesOf(s.data, "worldgen/configured_feature/", "worldgen/feature/") {
			if _, ok := have.Features[feature]; !ok {
				features[feature] = rand.Int64()
			}
		}
	}
	if len(structures)+len(features) == 0 {
		return
	}
	file := files[0]
	if s.terminal.version == oldLayout {
		file = files[1]
	}
	for _, f := range files {
		if _, err := os.Stat(f); err == nil {
			file = f
			break
		}
	}
	if err := s.settings.KeepSeeds(file, structures, features); err != nil {
		s.log.Errorf("What has no seed of its own in %s takes that of the world: %v", name, err)
		return
	}
	s.log.Infof("Drew %d seeds for structures and features of %s and wrote them to %s", len(structures)+len(features), name, file)
	maps.Copy(structures, have.Structures)
	maps.Copy(features, have.Features)
	have.Structures, have.Features = structures, features
}

// entriesOf names what the data packs have in some folders.
func entriesOf(d *registry.Data, folders ...string) (names []string) {
	for _, path := range d.Dir("data/") {
		space, rest, _ := strings.Cut(strings.TrimPrefix(path, "data/"), "/")
		for _, folder := range folders {
			name, ok := strings.CutPrefix(rest, folder)
			if name, isJSON := strings.CutSuffix(name, ".json"); ok && isJSON {
				names = append(names, space+":"+name)
			}
		}
	}
	return names
}
