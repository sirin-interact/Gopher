package feature

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// The recorder is a test feature and the spy a test Source: both write what
// happens into eventLog, so that the order of draws and places can be seen.

var eventLog []string

func init() {
	kinds["recorder"] = func(b *Book, o *object) (Feature, error) { return recorder{}, o.end() }
}

type recorder struct{}

func (recorder) Place(a *Area, r random.Source, x, y, z int32) bool {
	eventLog = append(eventLog, fmt.Sprintf("place %d %d %d", x, y, z))
	r.Float()
	return true
}

// spy is a Source that writes every draw to the same log.
type spy struct{ random.Source }

func (s *spy) IntN(n int32) int32 { eventLog = append(eventLog, "int"); return s.Source.IntN(n) }
func (s *spy) Float() float32     { eventLog = append(eventLog, "float"); return s.Source.Float() }
func (s *spy) Bool() bool         { eventLog = append(eventLog, "bool"); return s.Source.Bool() }

func testBook(tb testing.TB) *Book { return NewBook(realFacts(tb), dataFiles{}) }

func testPlaced(tb testing.TB, raw string) *Placed {
	tb.Helper()
	eventLog = nil
	p, err := testBook(tb).Placed(json.RawMessage(raw))
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

func TestPlacementDepthFirst(t *testing.T) {
	p := testPlaced(t, `{"feature":{"type":"recorder"},"placement":[
		{"type":"count","count":2},
		{"type":"offset","x":{"type":"uniform","min_inclusive":1,"max_inclusive":1}}]}`)
	s := &spy{Source: random.NewXoroshiro(7)}
	eventLog = nil
	p.PlaceFor(flatArea(realFacts(t), 36), s, 0, 0, 0)
	// The draws of the second place come after the feature of the first.
	want := []string{"int", "place 1 0 0", "float", "int", "place 1 0 0", "float"}
	if !slices.Equal(eventLog, want) {
		t.Errorf("the log is %v, want %v", eventLog, want)
	}
}

func TestEnvironmentScan(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 36) // stone up to y = 99, air above
	w := random.NewXoroshiro(3)
	run := func(name, dir string, y0 int32, target, allowed, steps, want string) {
		t.Run(name, func(t *testing.T) {
			eventLog = nil
			raw := `{"feature":{"type":"recorder"},"placement":[{"type":"environment_scan","direction_of_search":"` + dir +
				`","target_condition":` + target + `,"allowed_search_condition":` + allowed + `,"max_steps":` + steps + `}]}`
			p := testPlaced(t, raw)
			p.PlaceFor(a, w, 0, y0, 0)
			if want == "" {
				if len(eventLog) != 0 {
					t.Errorf("placed %v, want nothing", eventLog)
				}
				return
			}
			if len(eventLog) != 1 || eventLog[0] != want {
				t.Errorf("placed %v, want [%s]", eventLog, want)
			}
		})
	}
	above := `{"type":"height_range","min_inclusive":95,"max_inclusive":105}`
	near := `{"type":"height_range","min_inclusive":95,"max_inclusive":99}`
	always := `{"type":"true"}`
	sky := `{"type":"height_range","min_inclusive":321,"max_inclusive":330}`
	shallow := `{"type":"height_range","min_inclusive":-64,"max_inclusive":70}`
	run("up", "up", 64, above, always, "300", "place 0 95 0")
	run("down", "down", 110, near, always, "300", "place 0 99 0")
	run("starts there", "up", 95, above, always, "300", "place 0 95 0")
	run("up out of the world", "up", 64, sky, always, "300", "")
	run("allowed fails", "up", 64, above, shallow, "300", "")
}

// All the placements and features that run per place, on an area made once.

var placementSteps = []string{
	`{"type":"count","count":2}`,
	`{"type":"in_square"}`,
	`{"type":"height_range","height":{"type":"uniform","min_inclusive":0,"max_inclusive":64}}`,
	`{"type":"heightmap","heightmap":"OCEAN_FLOOR"}`,
	`{"type":"rarity_filter","chance":4}`,
	`{"type":"random_chance","chance":0.5}`,
	`{"type":"biome"}`,
	`{"type":"block_predicate_filter","predicate":{"type":"matching_blocks","blocks":["minecraft:stone"]}}`,
	`{"type":"surface_water_depth_filter","max_water_depth":4}`,
	`{"type":"surface_relative_threshold_filter","heightmap":"OCEAN_FLOOR","min_inclusive":-2,"max_inclusive":2}`,
	`{"type":"environment_scan","direction_of_search":"up","target_condition":{"type":"height_range","min_inclusive":95,"max_inclusive":105},"allowed_search_condition":{"type":"inside_world_bounds"},"max_steps":300}`,
	`{"type":"offset","x":{"type":"uniform","min_inclusive":-1,"max_inclusive":1},"y":{"type":"uniform","min_inclusive":-1,"max_inclusive":1},"z":{"type":"uniform","min_inclusive":-1,"max_inclusive":1}}`,
	`{"type":"noise_based_count","noise_to_count_ratio":1,"noise_factor":0.5,"noise_offset":0.3}`,
	`{"type":"noise_threshold_count","noise_level":0.0,"below_noise":1,"above_noise":2}`,
	`{"type":"count_on_every_layer","count":1}`,
	`{"type":"fixed_placement","positions":[[0,10,0],[16,10,0],[8,20,8]]}`,
	`{"type":"cuboid","xz_size":4,"y_size":4,"include_edges":false,"include_interior":false}`, // one that stays unsupported
}

var chooseFeatures = []string{
	`{"type":"no_op"}`,
	`{"type":"sequence","features":[{"feature":{"type":"no_op"},"placement":[]},{"feature":{"type":"no_op"},"placement":[]}]}`,
	`{"type":"overlay","features":[{"feature":{"type":"no_op"},"placement":[]}]}`,
	`{"type":"simple_random_selector","features":[{"feature":{"type":"no_op"},"placement":[]},{"feature":{"type":"no_op"},"placement":[]}]}`,
	`{"type":"random_boolean_selector","feature_true":{"feature":{"type":"no_op"},"placement":[]},"feature_false":{"feature":{"type":"no_op"},"placement":[]}}`,
	`{"type":"weighted_random_selector","features":[{"data":{"feature":{"type":"no_op"},"placement":[]},"weight":2}]}`,
	`{"type":"random_selector","features":[{"feature":{"feature":{"type":"no_op"},"placement":[]},"chance":0.25}],"default":{"feature":{"type":"no_op"},"placement":[]}}`,
}

// kindOf is the type of a JSON of one of the lists above.
func kindOf(raw string) string {
	s := strings.TrimPrefix(raw, `{"type":"`)
	return s[:strings.IndexByte(s, '"')]
}

// testStep reads one placement step with a no_op feature.
func testStep(tb testing.TB, step string) *Placed {
	tb.Helper()
	p, err := testBook(tb).Placed(json.RawMessage(`{"feature":{"type":"no_op"},"placement":[` + step + `]}`))
	if err != nil && !errors.Is(err, ErrUnsupported) {
		tb.Fatal(err)
	}
	return p // nil when the step stays unsupported
}

func TestPlacementAllocs(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 36)
	w := random.NewXoroshiro(5)
	for _, step := range placementSteps {
		p := testStep(t, step)
		if p == nil {
			continue
		}
		p.PlaceFor(a, w, 8, 64, 8) // warm up the scratch of the Area
		if n := testing.AllocsPerRun(200, func() { p.PlaceFor(a, w, 8, 64, 8) }); n != 0 {
			t.Errorf("%s: %v allocs per place", step, n)
		}
	}
}

func TestChooseAllocs(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 36)
	w := random.NewXoroshiro(5)
	b := testBook(t)
	for _, raw := range chooseFeatures {
		feat, err := b.Feature(json.RawMessage(raw))
		if err != nil {
			t.Fatal(raw, err)
		}
		feat.Place(a, w, 8, 64, 8) // warm up
		if n := testing.AllocsPerRun(200, func() { feat.Place(a, w, 8, 64, 8) }); n != 0 {
			t.Errorf("%s: %v allocs", raw, n)
		}
	}
}

func BenchmarkPlacementSteps(b *testing.B) {
	f := realFacts(b)
	a := flatArea(f, 36)
	w := random.NewXoroshiro(5)
	for _, step := range placementSteps {
		step := step
		b.Run(kindOf(step), func(b *testing.B) {
			p, err := testBook(b).Placed(json.RawMessage(`{"feature":{"type":"no_op"},"placement":[` + step + `]}`))
			if err != nil && !errors.Is(err, ErrUnsupported) {
				b.Fatal(err)
			}
			if err != nil {
				b.Skip("unsupported")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				p.PlaceFor(a, w, 8, 64, 8)
			}
		})
	}
}

func BenchmarkChooseFeatures(b *testing.B) {
	f := realFacts(b)
	a := flatArea(f, 36)
	w := random.NewXoroshiro(5)
	bk := testBook(b)
	for _, raw := range chooseFeatures {
		raw := raw
		b.Run(kindOf(raw), func(b *testing.B) {
			feat, err := bk.Feature(json.RawMessage(raw))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				feat.Place(a, w, 8, 64, 8)
			}
		})
	}
}

func TestPlacedFeaturesRead(t *testing.T) {
	b := realBook(t)
	root := filepath.Join(oracle.Dir(t), version, "data", "minecraft", "worldgen", "placed_feature")
	known, skipped := 0, 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, ".mcfunction") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		id := "minecraft:" + strings.TrimSuffix(rel, ".json")
		if _, err := b.Placed(json.RawMessage(`"` + id + `"`)); errors.Is(err, ErrUnsupported) {
			skipped++
		} else if err != nil {
			t.Errorf("%s: %v", id, err)
		} else {
			known++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d read, %d unsupported", known, skipped)
}
