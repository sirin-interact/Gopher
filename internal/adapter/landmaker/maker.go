// Package landmaker makes the land of the worlds of the server in Go.
package landmaker

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// most is how many unfinished chunks one world keeps in its Land. Around a player who sees 32 chunks far there are about 1000, and with fewer than that many are made
// again and again. Most of them are packed and take 45 kB, so this is at most 110 MB of a world that many players explore, and 30 MB for one of them.
const most = 2000

// Archive knows the chunks that are there already.
type Archive interface {
	// Ruins names the structures that begin in a chunk, or returns false when it is not there. An error means that nobody here can tell.
	Ruins(dim key.Key, p geom.ChunkPos) (names []string, saved bool, err error)
}

// Maker makes the chunks of the worlds of the server. Each world that Go can make has a chunks.Generator of its own; a world
// that Go cannot make yet, and everything else, goes to other, the generator of the server for the rest.
type Maker struct {
	data    *registry.Data
	other   port.Generator
	log     func(format string, args ...any)
	archive Archive // nil when nothing is there yet
	rough   bool    // also makes the chunks around structures that are not the same as in the game yet

	mu     sync.RWMutex
	worlds map[key.Key]*maker

	idle  time.Duration // a world that nobody asks for this long gives its memory back
	ticks atomic.Bool   // the timer runs, so that there is never more than one
}

// maker is what one registered world keeps: its seed and the Land that hands its chunks out.
type maker struct {
	seed int64
	gen  *chunks.Generator
	land *chunks.Land
	maps quests

	rough bool // it may have structures that are not the same as in the game yet

	asked atomic.Int64 // when somebody asked for a chunk last, in nanoseconds

	options chunks.Options
	seeding sync.Mutex
	twin    *maker // the same world with the seed that somebody asked for last, until nobody does any more
}

var (
	_ port.Generator = (*Maker)(nil)
	_ port.Locator   = (*Maker)(nil)
	_ port.Treasurer = (*Maker)(nil)
	_ port.Painter   = (*Maker)(nil)
	_ port.Fixer     = (*Maker)(nil)
	_ port.Remaker   = (*Maker)(nil)
	_ port.Renewer   = (*Maker)(nil)
)

// New returns a Maker that makes what it knows itself and gives the rest to other. log may be nil.
func New(data *registry.Data, other port.Generator, log func(format string, args ...any)) *Maker {
	if log == nil {
		log = func(string, ...any) {}
	}
	return &Maker{data: data, other: other, log: log, worlds: map[key.Key]*maker{}, idle: 20 * time.Second}
}

// Keep tells where the chunks are that have been made already. It has to come before the first search.
func (m *Maker) Keep(a Archive) { m.archive = a }

// AllowUnfinished also makes the chunks around structures that are not the same as in the game yet, which the other generator makes otherwise. It is for
// tests and experiments, and has to come before the first Register.
func (m *Maker) AllowUnfinished() { m.rough = true }

// Register prepares a world. What the land is made of comes from the settings of the generator of its dimension, which the server
// writes, and not from the key of the dimension, so that a second world with the terrain of the nether is made as the nether is.
// One that has something this package does not make goes to other for good, with a line in the log that says why.
func (m *Maker) Register(d *world.Dimension, generator *nbt.Compound, seed int64, structures bool) error {
	if d == nil {
		return errors.New("worldgen: there is no dimension to register")
	}
	settings, biomes, why := readGenerator(generator)
	if why == "" {
		why = uncompared(m.data.Version.Name, settings, structures)
	}
	if why != "" {
		m.Drop(d.Key)
		m.log("%s: the other generator makes the land: %s", d.Key, why)
		return nil
	}
	return m.register(d.Key, dimensionOptions(m.data, seed, settings, biomes, d.MinY, d.Height(), structures))
}

// compared are the noise settings of older versions whose land, without structures, is the same as in the game block by block.
var compared = map[string][]string{
	"26.3":    {"minecraft:end", "minecraft:nether"},
	"26.2":    {"minecraft:end", "minecraft:nether"},
	"26.1.2":  {"minecraft:end", "minecraft:nether"},
	"1.21.11": {"minecraft:end", "minecraft:nether"},
}

// uncompared says why the land of a version cannot be trusted yet, or nothing when it was compared with the game.
func uncompared(version, settings string, structures bool) string {
	done, old := compared[version]
	switch {
	case !old:
		return ""
	case !slices.Contains(done, settings):
		return "nobody has compared the noise settings " + settings + " of " + version + " with the game yet"
	case structures:
		return "nobody has compared the structures of " + version + " with the game yet"
	}
	return ""
}

// readGenerator reads what one dimension is made of out of the settings of its generator, as dimensionOptions makes the same
// settings by hand. It returns the id of the noise settings and the id of the biomes, or the one line that says why the land of the
// dimension is left to the other generator.
func readGenerator(generator *nbt.Compound) (settings, biomes, why string) {
	if generator == nil {
		return "", "", "there is no generator in the settings"
	}
	kind, ok := generator.String("type")
	if !ok || kind != "minecraft:noise" {
		return "", "", "the type of the generator is " + orMissing(kind)
	}
	settings, ok = generator.String("settings")
	if !ok {
		return "", "", "the settings of the generator have no name of noise settings"
	}
	switch settings {
	case "minecraft:overworld", "minecraft:nether", "minecraft:end":
	default:
		return "", "", "nobody has compared the noise settings " + settings + " with the game yet"
	}
	biomes, ok = readBiomes(generator)
	if !ok {
		return "", "", "the biomes of the generator are not those that Go makes"
	}
	return settings, biomes, ""
}

// readBiomes returns the id of the biomes of a noise generator. Only the presets of the overworld and of the nether and the single
// biome of the end are here; the biomes are named by the preset, not by the dimension.
func readBiomes(generator *nbt.Compound) (biomes string, ok bool) {
	source, ok := generator.Compound("biome_source")
	if !ok {
		return "", false
	}
	switch kind, _ := source.String("type"); kind {
	case "minecraft:multi_noise":
		switch preset, _ := source.String("preset"); preset {
		case "minecraft:overworld", "minecraft:nether":
			return strings.TrimPrefix(preset, "minecraft:"), true
		}
	case "minecraft:the_end":
		return "the_end", true
	}
	return "", false
}

// orMissing names what is there where a name was expected.
func orMissing(name string) string {
	if name == "" {
		return "nothing"
	}
	return name
}

// register makes the generator of a world with these settings. What Go cannot read is left to other, also when it looks like a mistake: the
// game knows better what a datapack may hold, and says itself what is wrong. Without another generator the error is returned.
func (m *Maker) register(k key.Key, o chunks.Options) error {
	o.Unfinished = m.rough || m.other != nil
	g, err := chunks.New(o)
	if err != nil {
		unsupported := errors.Is(err, feature.ErrUnsupported) || errors.Is(err, density.ErrUnsupported) || errors.Is(err, building.ErrUnsupported)
		if !unsupported && m.other == nil {
			return err
		}
		m.Drop(k)
		m.log("%s: the other generator makes the land: %v", k, err)
		return nil
	}
	what, lone := g.Rough()
	if !lone && !m.rough {
		m.Drop(k)
		m.log("%s: the other generator makes the land: %s", k, what)
		return nil
	}
	m.mu.Lock()
	m.worlds[k] = &maker{seed: o.Seed, gen: g, land: g.NewLand(most), rough: what != "", options: o}
	m.mu.Unlock()
	if what != "" && !m.rough {
		m.log("%s: the land is made in Go, and the other generator makes the chunks around structures that are not the same as in the game yet: %s", k, what)
	}
	return nil
}

// Elsewhere reports whether the other generator makes a chunk: all of a world that Go does not make, and those so near to a structure that is not the
// same as in the game yet that they may differ, too.
func (m *Maker) Elsewhere(d *world.Dimension, p geom.ChunkPos) bool { return m.elsewhere(m.of(d), p) }

func (m *Maker) elsewhere(w *maker, p geom.ChunkPos) (is bool) {
	if w == nil || m.rough || !w.rough {
		return w == nil
	}
	err := w.land.With(func(k *chunks.Maker) error { is = k.Doubtful(p.X, p.Z); return nil })
	return is || err != nil
}

// Parallel is how many chunks the other generator takes at once without a loss of speed.
func (m *Maker) Parallel() int {
	if o, ok := m.other.(interface{ Parallel() int }); ok {
		return o.Parallel()
	}
	return 1
}

// Drop forgets a world. Chunks that are being made go on and finish; nobody gets them any more.
func (m *Maker) Drop(k key.Key) {
	m.mu.Lock()
	delete(m.worlds, k)
	m.mu.Unlock()
}

// of returns the world of d, if it is registered.
func (m *Maker) of(d *world.Dimension) *maker {
	if d == nil {
		return nil
	}
	m.mu.RLock()
	w := m.worlds[d.Key]
	m.mu.RUnlock()
	return w
}

// Generate makes a chunk of a registered world, or asks the other generator for it.
func (m *Maker) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	w := m.of(d)
	if m.elsewhere(w, p) {
		if m.other == nil {
			return nil, nil, fmt.Errorf("worldgen: no generator for the dimension %s", d.Key)
		}
		return m.other.Generate(ctx, d, p)
	}
	return m.make(ctx, w, d, p)
}

// make makes a chunk of a world.
func (m *Maker) make(ctx context.Context, w *maker, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	w.asked.Store(time.Now().UnixNano())
	m.arm()
	var col *world.Column
	var beings []*nbt.Compound
	err := w.land.Chunk(ctx, p.X, p.Z, func(c *feature.Chunk) error {
		got, what, err := column(d, m.data, c)
		if err != nil {
			return err
		}
		col, beings = got, what
		return nil
	})
	if err != nil {
		if col != nil {
			col.Release()
		}
		return nil, nil, err
	}
	return col, beings, nil
}

// arm starts the timer, unless it runs.
func (m *Maker) arm() {
	if m.ticks.CompareAndSwap(false, true) {
		time.AfterFunc(m.idle, m.trim)
	}
}

// trim lets go of the chunks of every world that nobody asked for since idle, and comes again as long as there are others.
func (m *Maker) trim() {
	m.ticks.Store(false) // first, so that somebody who asks from now on starts the timer, when this does not
	m.mu.RLock()
	worlds := slices.Collect(maps.Values(m.worlds))
	m.mu.RUnlock()
	left := 0
	for _, w := range worlds {
		left += w.forgetTwin(m.idle)
		if time.Now().UnixNano()-w.asked.Load() < int64(m.idle) {
			left++
		} else {
			left += w.land.Trim(0)
		}
	}
	if left > 0 {
		m.arm()
	}
}

// handOver gives a call that a world of its own does not answer to the other generator when it can take it. what and then are
// what comes back when the other generator cannot do it, as the router gives them today.
func handOver[T, R any](o port.Generator, take func(T) (R, error), what R, then error) (R, error) {
	if o == nil {
		return what, then
	}
	if t, ok := o.(T); ok {
		return take(t)
	}
	return what, then
}

// seeker is the place where a world begins. Not every generator has one.
type seeker interface {
	Origin(context.Context, *world.Dimension) (geom.ChunkPos, error)
}

// Locate finds a structure or a biome of a world of Go. All others are a search for the other generator: nothing near enough when it cannot search.
func (m *Maker) Locate(ctx context.Context, d *world.Dimension, s port.Search) (*port.Spot, error) {
	if w := m.of(d); w != nil {
		if spot, err := m.locate(ctx, w, d, s); !errors.Is(err, errUnknown) {
			return spot, err
		}
	}
	return handOver(m.other, func(l port.Locator) (*port.Spot, error) { return l.Locate(ctx, d, s) }, nil, nil)
}

// Treasure finds the structure that a map leads to, and draws the map, in a world of Go. All others are a question for the other generator: nothing
// near enough when it cannot find them.
func (m *Maker) Treasure(ctx context.Context, d *world.Dimension, t port.Treasure) (*port.Found, error) {
	if w := m.of(d); w != nil {
		if found, err := m.treasure(ctx, w, d, t); !errors.Is(err, errUnknown) {
			return found, err
		}
	}
	return handOver(m.other, func(o port.Treasurer) (*port.Found, error) { return o.Treasure(ctx, d, t) }, nil, nil)
}

// Paint hands a painting to the other generator.
func (m *Maker) Paint(ctx context.Context, d *world.Dimension, o port.Painting) (*port.Painted, error) {
	return handOver(m.other, func(p port.Painter) (*port.Painted, error) { return p.Paint(ctx, d, o) }, nil, errors.ErrUnsupported)
}

// Fix hands one thing of an older version to the other generator.
func (m *Maker) Fix(ctx context.Context, kind port.OldKind, from int32, thing []byte) ([]byte, error) {
	return handOver(m.other, func(f port.Fixer) ([]byte, error) { return f.Fix(ctx, kind, from, thing) }, nil, errors.ErrUnsupported)
}

// Remake makes a chunk as if nobody had ever been there, maybe with another seed than that of the world.
func (m *Maker) Remake(ctx context.Context, d *world.Dimension, seed *int64, p geom.ChunkPos) (*world.Column, error) {
	if w := m.of(d); w != nil {
		if seed != nil && *seed != w.seed {
			var err error
			if w, err = w.seeded(*seed); err != nil {
				return nil, err
			}
		}
		if !m.elsewhere(w, p) {
			col, _, err := m.make(ctx, w, d, p)
			return col, err
		}
	}
	return handOver(m.other, func(r port.Remaker) (*world.Column, error) { return r.Remake(ctx, d, seed, p) }, nil, errors.ErrUnsupported)
}

// seeded returns the same world with another seed. Only the last one is kept, as an editor makes all of a region with one.
func (w *maker) seeded(seed int64) (*maker, error) {
	w.seeding.Lock()
	defer w.seeding.Unlock()
	if w.twin == nil || w.twin.seed != seed {
		o := w.options
		o.Seed = seed
		g, err := chunks.New(o)
		if err != nil {
			return nil, err
		}
		w.twin = &maker{seed: seed, gen: g, land: g.NewLand(0), rough: w.rough, options: o}
	}
	w.twin.asked.Store(time.Now().UnixNano())
	return w.twin, nil
}

// forgetTwin lets go of the world with the other seed when nobody asked for it that long, and counts it otherwise.
func (w *maker) forgetTwin(idle time.Duration) int {
	w.seeding.Lock()
	defer w.seeding.Unlock()
	if w.twin != nil && time.Now().UnixNano()-w.twin.asked.Load() >= int64(idle) {
		w.twin = nil
	}
	if w.twin == nil {
		return 0
	}
	return 1
}

// renewer brings the blocks of a structure of an older version up to date. Not every generator has one.
type renewer interface {
	Structure(context.Context, int32, []byte) ([]byte, error)
}

// Structure hands a structure of an older version to the other generator.
func (m *Maker) Structure(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return handOver(m.other, func(r renewer) ([]byte, error) { return r.Structure(ctx, from, data) }, nil, errors.ErrUnsupported)
}

// Origin finds the place where a world of Go begins. All others are a question for the other generator: the middle when it does not know either.
func (m *Maker) Origin(ctx context.Context, d *world.Dimension) (geom.ChunkPos, error) {
	if w := m.of(d); w != nil {
		if x, z, err := w.gen.Origin(); !errors.Is(err, feature.ErrUnsupported) {
			return geom.ChunkPos{X: x, Z: z}, err
		}
	}
	return handOver(m.other, func(s seeker) (geom.ChunkPos, error) { return s.Origin(ctx, d) }, geom.ChunkPos{}, nil)
}
