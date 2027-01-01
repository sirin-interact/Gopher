// Package chunks makes the chunks of a dimension from the seed alone, as Minecraft does.
package chunks

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/older"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/terrain"
)

const biomes key.Key = "minecraft:worldgen/biome"

// Files finds the JSON of data packs. The kind is a folder below worldgen, the id has a namespace.
type Files interface {
	JSON(kind, id string) ([]byte, error)
	Structure(id string) ([]byte, error) // the blocks of a structure
}

// Options describes a dimension.
type Options struct {
	Seed           int64
	Data           *registry.Data
	Files          Files
	Settings       string // id of the noise settings
	Biomes         string // overworld and nether for the presets of those names, the_end, or the id of the only biome
	Bottom, Height int32
	Structures     []string // ids of the sets of structures, in the order of the game; none for land without
	Unfinished     bool     // also makes structures that are not the same as in the game yet, which New refuses otherwise, see Maker.Doubtful
}

// Generator makes the chunks of one dimension. Many goroutines may use it, each with a Maker of its own.
type Generator struct {
	o      Options
	facts  *feature.Facts
	ground *terrain.Dimension
	plan   *feature.Plan
	biomes []biome // by number
	used   []uint16
	cubes  bool  // chunks keep the biomes of cubes of four blocks
	mixed  int64 // the seed as it spreads those to the blocks

	planner *building.Planner // nil without structures
	drawer  *Drawer
	starts  [startsWide * startsWide]atomic.Pointer[begun]
}

// Neighbours ask for the same structures, so those of so many chunks in each direction are kept.
const startsWide = 64

// begun are the structures that begin in a chunk.
type begun struct {
	x, z int32
	all  []*building.Start
}

// biome is what a biome says about its land.
type biome struct {
	carvers []*terrain.Carver
	warmth  float32
	freezes bool
}

type biomeFile struct {
	Temperature float32           `json:"temperature"`
	Modifier    string            `json:"temperature_modifier"`
	Carvers     json.RawMessage   `json:"carvers"`
	Features    []json.RawMessage `json:"features"`
}

// Names reads one name or a list of them, as the files of a data pack give the names of features and of carvers.
func Names(raw json.RawMessage) ([]string, error) {
	var one string
	if len(raw) == 0 {
		return nil, nil
	}
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}, nil
	}
	var all []string
	err := json.Unmarshal(raw, &all)
	return all, err
}

// Palette finds block states for the readers of the terrain: a name like minecraft:stone stands for the usual state of the block.
type Palette struct{ *feature.Facts }

func (p Palette) State(name string, properties map[string]string) (uint16, bool) {
	s, err := p.Parse(name)
	if err != nil {
		return 0, false
	}
	for k, v := range properties {
		n, ok := p.Data.BlockOf(registry.State(s)).With(registry.State(s), k, v)
		if !ok {
			return 0, false
		}
		s = uint16(n)
	}
	return s, true
}

// Tagged finds the blocks with a tag, for the carvers of old versions.
func (p Palette) Tagged(name string) (func(state uint16) bool, error) {
	s, err := p.Named(name)
	if err != nil {
		return nil, err
	}
	return s.Has, nil
}

// New reads everything that a dimension needs. An error that wraps feature.ErrUnsupported means that its land has something this package
// cannot make yet.
func New(o Options) (*Generator, error) {
	g, err := open(o)
	if errors.Is(err, older.ErrUnsupported) {
		err = fmt.Errorf("%w: %w", feature.ErrUnsupported, err)
	}
	return g, err
}

func open(o Options) (*Generator, error) {
	facts, err := feature.NewFacts(o.Data)
	if err != nil {
		return nil, err
	}
	if o.Files, err = older.Open(o.Files, o.Settings); err != nil {
		return nil, err
	}
	w, err := terrain.Open(o.Seed, o.Settings, o.Files, Palette{facts})
	if err != nil {
		return nil, err
	}
	source, used, err := o.source(w)
	if err != nil {
		return nil, err
	}
	g := &Generator{o: o, facts: facts, used: used, cubes: older.Is(o.Files), mixed: climate.Scramble(o.Seed)}
	reg := o.Data.Reg[biomes]
	g.biomes = make([]biome, len(reg.Keys))
	all := make([]string, len(reg.Keys))
	for i, k := range reg.Keys {
		all[i] = string(k)
	}
	book := feature.NewBook(facts, o.Files)
	carvers := map[string]*terrain.Carver{}
	var lists []feature.BiomeFeatures
	for _, id := range used {
		raw, err := o.Files.JSON("biome", all[id])
		if err != nil {
			return nil, err
		}
		var f biomeFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", all[id], err)
		}
		b := &g.biomes[id]
		b.warmth, b.freezes = f.Temperature, f.Modifier == "frozen"
		digging, err := Names(f.Carvers)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", all[id], err)
		}
		for _, n := range digging {
			if carvers[n] == nil {
				if carvers[n], err = w.Carver(n); err != nil {
					return nil, err
				}
			}
			b.carvers = append(b.carvers, carvers[n])
		}
		list := feature.BiomeFeatures{Biome: id}
		for _, step := range f.Features {
			l, err := Names(step)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", all[id], err)
			}
			list.Steps = append(list.Steps, l)
		}
		lists = append(lists, list)
	}
	g.otherBiomes(all)
	if g.plan, err = book.Plan(lists); err != nil {
		return nil, err
	}
	if g.ground, err = w.NewDimension(o.Height, source, all, func(b uint16) []*terrain.Carver { return g.biomes[b].carvers }); err != nil {
		return nil, err
	}
	has := make([]bool, len(reg.Keys))
	for _, id := range used {
		has[id] = true
	}
	structures := building.Options{
		Seed: o.Seed, Data: o.Data, Files: o.Files, Book: book, Bottom: o.Bottom, Height: o.Height, Deep: min(o.Height, w.Top-w.Bottom), SeaLevel: w.SeaLevel, Biomes: func(b uint16) bool { return has[b] }, Unfinished: o.Unfinished,
	}
	g.drawer = &Drawer{o: structures, area: g.area}
	if len(o.Structures) > 0 {
		g.planner, err = building.NewPlanner(structures, o.Structures)
		if err != nil {
			return nil, err
		}
		h, err := g.ground.NewHeights()
		if err != nil {
			return nil, err
		}
		g.planner.Prepare(land{h, g})
	}
	return g, nil
}

// otherBiomes learns how warm those are that the dimension is not made with. Somebody may put them into its land later, and draw there then. One
// that cannot be read stays as if it were cold.
func (g *Generator) otherBiomes(names []string) {
	for i, name := range names {
		if slices.Contains(g.used, uint16(i)) {
			continue
		}
		var f biomeFile
		if raw, err := g.o.Files.JSON("biome", name); err == nil && json.Unmarshal(raw, &f) == nil {
			g.biomes[i].warmth, g.biomes[i].freezes = f.Temperature, f.Modifier == "frozen"
		}
	}
}

// land answers what structures ask.
type land struct {
	*terrain.Heights
	g *Generator
}

func (l land) Biome(x, y, z int32) uint16 { return l.g.ground.Source.At(x, y, z) }

func (l land) Squares() func(x, z, wide int32, out []uint16) {
	c := &density.Context{}
	return func(x, z, wide int32, out []uint16) {
		c.Reset()
		climate.Square(l.g.ground.Source, c, x, z, wide, out)
	}
}

func (l land) At(x, y, z int32) building.Matter {
	switch l.State(x, y, z) {
	case l.g.ground.Air:
		return building.Air
	case terrain.Solid:
		return building.Ground
	}
	return building.Fluid
}

func (l land) Cold(x, y, z int32) bool {
	return climate.Snows(l.g.warmth(l.Biome(x>>2, y>>2, z>>2), x, y, z))
}

// warmth returns how warm a place of a biome is.
func (g *Generator) warmth(b uint16, x, y, z int32) float32 {
	return climate.Warmth(g.biomes[b].warmth, g.biomes[b].freezes, x, y, z, g.ground.SeaLevel)
}

// Biomes returns the biomes of the dimension that o names, in the order of the game: every one of them in the first result and each one
// only once in the second, both by number in the registry of the biomes of the data. It needs the data alone, not the noise settings.
func Biomes(o Options) (all, used []uint16, err error) {
	reg := o.Data.Reg[biomes]
	switch preset := strings.TrimPrefix(o.Biomes, "minecraft:"); preset {
	case "overworld", "nether":
		list := o.Data.Climates[preset]
		if len(list) == 0 {
			return nil, nil, errors.New("the version pack has no climates for " + preset)
		}
		seen := map[uint16]bool{}
		for _, c := range list {
			b := uint16(c.Biome)
			all = append(all, b)
			if !seen[b] {
				seen[b] = true
				used = append(used, b)
			}
		}
		return all, used, nil
	case "the_end":
		for _, name := range [5]string{"minecraft:the_end", "minecraft:end_highlands", "minecraft:end_midlands", "minecraft:small_end_islands", "minecraft:end_barrens"} {
			b := uint16(reg.ID(key.Key(name)))
			all, used = append(all, b), append(used, b)
		}
		return all, used, nil
	}
	if b := reg.ID(key.Key(o.Biomes)); b != registry.None {
		return []uint16{uint16(b)}, []uint16{uint16(b)}, nil
	}
	return nil, nil, fmt.Errorf("there is no biome %q", o.Biomes)
}

// source returns where biomes are and which there are, in the order of the game.
func (o *Options) source(w *terrain.World) (climate.Source, []uint16, error) {
	all, used, err := Biomes(*o)
	if err != nil {
		return nil, nil, err
	}
	switch preset := strings.TrimPrefix(o.Biomes, "minecraft:"); preset {
	case "overworld", "nether":
		list := o.Data.Climates[preset]
		points := make([]climate.Point, len(list))
		for i, c := range list {
			for k := range c.Min {
				points[i].Min[k], points[i].Max[k] = int64(c.Min[k]), int64(c.Max[k])
			}
			points[i].Min[6], points[i].Max[6] = int64(c.Offset), int64(c.Offset)
		}
		if older.Is(o.Files) {
			return climate.NewOlderPoints(w.Climate, w.Precise, points, all), used, nil
		}
		return climate.NewPoints(w.Climate, points, all), used, nil
	case "the_end":
		id := func(name string) uint16 { return uint16(o.Data.Reg[biomes].ID(key.Key(name))) }
		e := &climate.End{
			Erosion: w.Climate[3], Middle: id("minecraft:the_end"), Highlands: id("minecraft:end_highlands"), Midlands: id("minecraft:end_midlands"),
			Small: id("minecraft:small_end_islands"), Barrens: id("minecraft:end_barrens"),
		}
		return e, used, nil
	}
	return climate.Fixed(all[0]), all, nil
}

// Maker makes chunks for one goroutine.
type Maker struct {
	g      *Generator
	ground *terrain.Maker
	land   land
	beard  building.Beard
	near   []*building.Start

	seeks  density.Context // for searches
	around []uint16
}

// NewMaker returns a maker with memory of its own.
func (g *Generator) NewMaker() (*Maker, error) {
	m, err := g.ground.NewMaker()
	if err != nil {
		return nil, err
	}
	return &Maker{g: g, ground: m, land: land{m.Heights(), g}}, nil
}

// Land answers what structures ask, for the same goroutine.
func (m *Maker) Land() building.Land { return m.land }

// Starts returns the structures that begin in a chunk.
func (m *Maker) Starts(x, z int32) []*building.Start {
	if m.g.planner == nil {
		return nil
	}
	at := &m.g.starts[x&(startsWide-1)*startsWide+z&(startsWide-1)]
	b := at.Load()
	if b == nil || b.x != x || b.z != z {
		b = &begun{x, z, m.g.planner.Starts(m.land, x, z)}
		at.Store(b)
	}
	return b.all
}

// reach is how many chunks away a structure may begin that a chunk has something of.
const reach = 8

// Structures returns those that a chunk has something of, until the next call.
func (m *Maker) Structures(x, z int32) []*building.Start {
	m.near = m.near[:0]
	if m.g.planner == nil {
		return nil
	}
	for i := x - reach; i <= x+reach; i++ {
		for k := z - reach; k <= z+reach; k++ {
			for _, s := range m.Starts(i, k) {
				if s.Touches(x, z) {
					m.near = append(m.near, s)
				}
			}
		}
	}
	building.Order(m.near)
	return m.near
}

// Rough returns the kinds of structures of the dimension that are not the same as in the game yet, with what is wrong, or nothing. With lone
// Maker.Doubtful knows the chunks that may differ, otherwise any of the dimension may.
func (g *Generator) Rough() (names string, lone bool) {
	if g.planner == nil {
		return "", true
	}
	return g.planner.Rough()
}

// doubt is how many chunks beside a structure that stands alone may have something else because the structure is not right. A feature looks at blocks
// of the chunks around it and puts some into them, which makes two. In the game more than one was never seen.
const doubt = 3

// Doubtful reports whether a chunk is so near to a structure that is not the same as in the game yet that it may differ, too. See Generator.Rough.
func (m *Maker) Doubtful(x, z int32) bool {
	if names, _ := m.g.Rough(); names == "" {
		return false
	}
	for i := x - reach - doubt; i <= x+reach+doubt; i++ {
		for k := z - reach - doubt; k <= z+reach+doubt; k++ {
			for _, s := range m.Starts(i, k) {
				if b := &s.Box; s.IsRough() && b.X1>>4 >= x-doubt && b.X0>>4 <= x+doubt && b.Z1>>4 >= z-doubt && b.Z0>>4 <= z+doubt {
					return true
				}
			}
		}
	}
	return false
}

// Ruins returns what a chunk is saved with about structures: those that begin in it, and for those that it has something of the chunks where
// they begin, each as x in the lower and z in the upper half of a number.
func (m *Maker) Ruins(x, z int32) *nbt.Compound {
	starts, references := nbt.NewCompound(), nbt.NewCompound()
	for _, s := range m.Structures(x, z) {
		if s.X == x && s.Z == z {
			starts.Put(s.ID, s.Save())
		}
		old, _ := references.Get(s.ID)
		all, _ := old.([]int64)
		references.Put(s.ID, append(all, int64(s.Z)<<32|int64(uint32(s.X))))
	}
	return nbt.NewCompound().Put("starts", starts).Put("References", references)
}

// Ground returns a chunk with nothing on its ground.
func (m *Maker) Ground(x, z int32) *feature.Chunk {
	var beard density.Beard
	if m.beard.Set(x, z, m.Structures(x, z)) {
		beard = &m.beard
	}
	made := m.ground.Make(x, z, beard)
	c := &feature.Chunk{X: x, Z: z, States: made.States, Biomes: made.Biomes, Plain: made.Plain, Above: m.g.ground.Top}
	if m.g.cubes {
		c.Cubes = m.ground.Cubes()
	}
	m.g.facts.Measure(c, m.g.o.Bottom)
	return c
}

func (g *Generator) area(chunks [9]*feature.Chunk) *feature.Area {
	a := feature.NewArea(g.facts, g.o.Seed, g.o.Bottom, g.o.Bottom+g.o.Height, g.ground.SeaLevel, chunks)
	a.Warm = g.warmth
	a.Roof = min(a.Top, g.ground.Top)
	a.Oldest = g.ground.Oldest()
	a.Scrambled = g.mixed
	a.Older = g.cubes
	a.Bright = g.cubes && !a.Oldest // not measured: a world with a sky and the oldest generator, or the other way round
	return a
}

// Fit lets those blocks of the middle chunk look at their neighbours that have to, once everything around it is there.
func (m *Maker) Fit(chunks [9]*feature.Chunk) {
	c := chunks[4]
	c.WakeOnce()
	if len(c.Loose) == 0 {
		return
	}
	a := m.g.area(chunks)
	for _, p := range c.Loose {
		a.Fit(p.X, p.Y, p.Z)
	}
	c.Loose = nil
}

// Decorate puts the features of the middle chunk into it and those around. chunks has them by z and x from the lowest.
func (m *Maker) Decorate(chunks [9]*feature.Chunk) {
	g := m.g
	a := g.area(chunks)
	var before func(step int, w *random.WorldGen, seed int64)
	if g.planner != nil {
		starts := m.Structures(a.X, a.Z)
		before = func(step int, w *random.WorldGen, seed int64) { g.planner.Place(a, starts, step, w, seed) }
	}
	g.plan.Decorate(a, before)
}
