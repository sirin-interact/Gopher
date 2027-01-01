package chunks_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// known counts what is wrong in the structures that are not finished.
type known struct {
	m     *chunks.Maker
	rough map[string]string
	count map[string]int
}

func newKnown(m *chunks.Maker) *known {
	return &known{m: m, rough: building.Unfinished(), count: map[string]int{}}
}

// has reports whether a place belongs to such a structure, and counts it. One with a piece at the place comes before those that are only near: what
// they put down reaches a little farther than their pieces, as sand that falls and sculk that spreads do, and ruins lie lower than they say.
func (k *known) has(x, y, z int32) bool {
	const around = 16
	beside := func(b building.Box, n int32) bool { return x >= b.X0-n && x <= b.X1+n && z >= b.Z0-n && z <= b.Z1+n }
	in := func(p building.Piece) bool { b := p.Box(); return beside(b, 0) && y >= b.Y0 && y <= b.Y1 }
	near := ""
	for i := x>>4 - 1; i <= x>>4+1; i++ {
		for j := z>>4 - 1; j <= z>>4+1; j++ {
			for _, s := range k.m.Structures(i, j) {
				if _, is := k.rough[s.ID]; !is || !beside(s.Box, around) {
					continue
				}
				if near = s.ID; slices.ContainsFunc(s.Pieces, in) {
					k.count[s.ID]++
					return true
				}
			}
		}
	}
	if near != "" {
		k.count[near]++
	}
	return near != ""
}

// row adds it to the row of a test, and how many blocks the game changed.
func (k *known) row(t *testing.T, changed int) {
	count(t, func(r *row) {
		r.Changed += changed
		for _, n := range k.count {
			r.Rough += n
		}
	})
}

// rough is what the comparisons of all kinds together have found.
type rough struct {
	sync.Mutex
	wrong   map[string]int
	samples map[string]bool // the kinds that were compared
}

func (r *rough) add(wrong map[string]int, kind string) {
	r.Lock()
	defer r.Unlock()
	if r.wrong == nil {
		r.wrong, r.samples = map[string]int{}, map[string]bool{}
	}
	r.samples[kind] = true
	for id, n := range wrong {
		r.wrong[id] += n
	}
}

// shownElsewhere are the kinds on the list that are right in the samples of TestStructures, with the test whose samples show what is wrong.
var shownElsewhere = map[string]string{"minecraft:mansion": "TestCollectedStructures"}

// judge looks for kinds on the list that are finished, once all samples were compared.
func (r *rough) judge(t *testing.T, all int) {
	r.Lock()
	defer r.Unlock()
	for id := range building.Unfinished() {
		switch {
		case r.wrong[id] > 0, shownElsewhere[id] != "":
		case len(r.samples) == all && r.samples[id]:
			t.Errorf("%s is the same as in the game in all samples now: take it off the list in building/unfinished.go", id)
		case len(r.samples) == all:
			t.Errorf("%s is on the list in building/unfinished.go without a sample that could tell when it is right", id)
		case r.samples[id]:
			t.Logf("%s may be finished: nothing is wrong in the samples that were compared now", id)
		}
	}
}

// mayBeIn reports whether a structure may be in one of some biomes.
func mayBeIn(t *testing.T, o chunks.Options, id string) bool {
	t.Helper()
	raw, err := o.Files.JSON("structure", id)
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Biomes string }
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	_, used, err := chunks.Biomes(o)
	if err != nil {
		t.Fatal(err)
	}
	const biomes = "minecraft:worldgen/biome"
	return slices.ContainsFunc(namesIn(o.Data, biomes, f.Biomes), func(name string) bool {
		return slices.Contains(used, uint16(o.Data.ID(biomes, key.Key(name))))
	})
}

// TestUnfinishedStructuresAreRefused opens every dimension as the server does.
func TestUnfinishedStructuresAreRefused(t *testing.T) {
	data(t)
	for _, dimension := range []string{"overworld", "nether", "end"} {
		o := options(t, dimension, "bare")
		o.Structures = setsOf(t, "")
		o.Unfinished = false // the other tests open everything
		_, err := chunks.New(o)
		refused := false
		for id := range building.Unfinished() {
			if !mayBeIn(t, o, id) {
				continue
			}
			refused = true
			if !errors.Is(err, feature.ErrUnsupported) || !strings.Contains(err.Error(), strings.TrimPrefix(id, "minecraft:")+" (") {
				t.Errorf("%s may have %s and says %v", dimension, id, err)
			}
		}
		if !refused && err != nil {
			t.Errorf("%s: %v", dimension, err)
		}
		o.Structures = nil
		if _, err := chunks.New(o); err != nil {
			t.Errorf("%s without structures: %v", dimension, err)
		}
	}
}
