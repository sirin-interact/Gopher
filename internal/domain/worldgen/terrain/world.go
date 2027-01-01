// Package terrain makes the ground of chunks as Minecraft 26.4.1 does: stone, water and lava, the surface of each biome, ore veins
// and caves. Trees, ores in blobs and structures come later.
package terrain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Files finds the JSON of data packs. The kind is a folder below worldgen, the id has a namespace.
type Files interface {
	JSON(kind, id string) ([]byte, error)
}

// Palette numbers block states. A name like minecraft:stone stands for the usual state of the block.
type Palette interface {
	State(name string, properties map[string]string) (uint16, bool)
}

// Tagged is a Palette that also knows tags of blocks. Only the carvers of old versions ask for them.
type Tagged interface {
	// Tagged returns the states of the blocks with a tag such as #minecraft:dirt.
	Tagged(name string) (func(state uint16) bool, error)
}

// World is what all chunks of a dimension have in common. It does not change, so many goroutines may use it.
type World struct {
	Seed        int64
	Bottom, Top int32 // the lowest block and the one above the highest that has ground
	SeaLevel    int32
	Fluid       uint16 // of the sea
	Air         uint16
	Water, Lava uint16

	Builder *density.Builder
	Ground  *density.Function    // above 0 is stone
	Surface *density.Function    // the height below which the rules of the surface do not hold
	Climate [6]*density.Function // temperature, vegetation, continents, erosion, depth, ridges

	// The same with doubles for the versions that compute with them, or nil. They decide where the usual value is too close to a limit.
	Precise [6]density.Precise // of Climate
	precise density.Precise    // of Ground
	near    float32            // how close to 0 Ground has to be for that

	angles   angle.Way // of carvers
	turfOnly bool      // caves that open the ground get a new surface only below grass
	endless  bool      // what is below the world counts as ground without an end, otherwise as an open place
	hollow   uint16    // the air in caves of versions before 26.3
	files    Files
	palette  Palette
	legacy   bool
	material json.RawMessage
	aquifers json.RawMessage // nothing where the sea is the only water
	spawn    json.RawMessage // what the climate should be where a new world has its spawn
}

// noiseSettings is the file of a kind of terrain.
type noiseSettings struct {
	Aquifers json.RawMessage `json:"aquifers"`
	Fluid    json.RawMessage `json:"default_fluid"`
	Legacy   bool            `json:"legacy_random_source"`
	Material json.RawMessage `json:"material_rule"`
	Noise    struct {
		Bottom int32 `json:"min_y"`
		Height int32 `json:"height"`
	} `json:"noise"`
	Router   map[string]json.RawMessage `json:"noise_router"`
	SeaLevel int32                      `json:"sea_level"`
	Spawn    json.RawMessage            `json:"spawn_target"`
}

const tallest = 4064

// Open reads the noise settings with an id such as minecraft:overworld and everything they name.
func Open(seed int64, id string, files Files, palette Palette) (*World, error) {
	data, err := files.JSON("noise_settings", id)
	if err != nil {
		return nil, err
	}
	var s noiseSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if s.Noise.Height <= 0 || s.Noise.Height > tallest || s.Noise.Height%16 != 0 || s.Noise.Bottom%16 != 0 {
		return nil, fmt.Errorf("%s: a world from %d with a height of %d", id, s.Noise.Bottom, s.Noise.Height)
	}
	w := &World{
		Seed: seed, Bottom: s.Noise.Bottom, Top: s.Noise.Bottom + s.Noise.Height, SeaLevel: s.SeaLevel,
		Builder: density.NewBuilder(density.Config{Seed: seed, Legacy: s.Legacy, Files: files}),
		files:   files, palette: palette, legacy: s.Legacy, material: s.Material, aquifers: s.Aquifers, spawn: s.Spawn,
	}
	for name, to := range map[string]*uint16{"minecraft:air": &w.Air, "minecraft:water": &w.Water, "minecraft:lava": &w.Lava} {
		if *to, err = w.state(json.RawMessage(`"` + name + `"`)); err != nil {
			return nil, err
		}
	}
	if w.Fluid, err = w.state(s.Fluid); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	functions := map[string]**density.Function{
		"final_density": &w.Ground, "chunk_surface_level": &w.Surface, "temperature": &w.Climate[0], "vegetation": &w.Climate[1],
		"continents": &w.Climate[2], "erosion": &w.Climate[3], "depth": &w.Climate[4], "ridges": &w.Climate[5],
	}
	for name, to := range functions {
		if *to, err = w.Builder.Function(s.Router[name]); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", id, name, err)
		}
	}
	w.endless, w.hollow = true, w.Air
	if a, ok := files.(interface{ Angles() angle.Way }); ok {
		w.angles, w.turfOnly, w.endless = a.Angles(), true, false
	}
	if d, ok := files.(interface{ Doubles() bool }); ok && d.Doubles() {
		if w.precise, err = w.Builder.Precise(s.Router["final_density"]); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		for i, name := range [6]string{"temperature", "vegetation", "continents", "erosion", "depth", "ridges"} {
			if w.Precise[i], err = w.Builder.Precise(s.Router[name]); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", id, name, err)
			}
		}
		w.near = nearGround
	}
	return w, nil
}

// nearGround is twice of what rounding changes in the density of the ground: in 154,853 blocks near zero, in 3000 chunks of the overworld of 26.2, that is at most 2.6e-5, and below
// 5e-6 in 999 of 1000. In the nether and the end it stays below 1e-6.
const nearGround = 5e-5

// nearNoise is the same for a single noise, which rounding changes by less than 2e-6.
const nearNoise = 1e-5

// unsure reports whether a number of which only the whole part counts has to be computed again with doubles, because it is closer to the next one than what rounding
// may change.
func (w *World) unsure(v, rounding float64) bool {
	return w.near > 0 && math.Abs(v-math.Round(v)) < rounding
}

// state reads a block state, which is a name or an object with the name and the properties.
func (w *World) state(data json.RawMessage) (uint16, error) {
	var name string
	var properties map[string]string
	if err := json.Unmarshal(data, &name); err != nil {
		var full struct {
			ID         string            `json:"id"`
			Properties map[string]string `json:"properties"`
		}
		if err := json.Unmarshal(data, &full); err != nil || full.ID == "" {
			return 0, fmt.Errorf("the block state %s", data)
		}
		name, properties = full.ID, full.Properties
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	s, ok := w.palette.State(name, properties)
	if !ok {
		return 0, fmt.Errorf("there is no block state %s", data)
	}
	return s, nil
}

// anchor reads a height, which may count from the lowest or the highest block.
func (w *World) anchor(data json.RawMessage) (int32, error) {
	var a struct {
		Absolute *int32 `json:"absolute"`
		Above    *int32 `json:"above_bottom"`
		Below    *int32 `json:"below_top"`
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return 0, err
	}
	switch {
	case a.Absolute != nil:
		return *a.Absolute, nil
	case a.Above != nil:
		return w.Bottom + *a.Above, nil
	case a.Below != nil:
		return w.Top - 1 - *a.Below, nil
	}
	return 0, errors.New("a height without a number")
}

// positional returns the random numbers of blocks that belong to a name.
func (w *World) positional(name string) (random.Places, error) {
	return places(w.Builder.Random(name).ForkPositional())
}

// Oldest reports whether the world draws its numbers from the oldest generator.
func (w *World) Oldest() bool { return w.legacy }

// root returns the random numbers of blocks that belong to the world itself.
func (w *World) root() (random.Places, error) {
	if w.legacy {
		return places(random.NewLegacy(w.Seed).ForkPositional())
	}
	return places(random.NewXoroshiro(w.Seed).ForkPositional())
}

// places turns the streams of a name into ones whose places can be kept by value, so that a place needs no memory.
func places(of random.Positional) (random.Places, error) {
	if p := random.ByValue(of); p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("the streams of a place of %T cannot be kept by value", of)
}

// solid reports whether a block is ground, neither air nor a fluid.
func (w *World) solid(b uint16) bool { return b != w.Air && b != w.Water && b != w.Lava }
