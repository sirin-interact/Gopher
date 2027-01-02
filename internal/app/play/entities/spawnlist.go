package entities

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// habitat is what appears by itself in a biome.
type habitat struct {
	spawns [][]spawn // by category
	totals []int32   // sum of the weights, by category
	costs  map[registry.ID]spawnCost
}

type spawn struct {
	kind        registry.ID
	weight      int32
	least, most int32
}

// spawnCost keeps beings apart: each one takes up a part of the budget of its surroundings.
type spawnCost struct{ charge, budget float64 }

// amount is a number in a data file, plain or a range.
type amount struct{ least, most int32 }

func (a *amount) UnmarshalJSON(b []byte) error {
	if json.Unmarshal(b, &a.least) == nil {
		a.most = a.least
		return nil
	}
	var span struct {
		Value json.RawMessage
		Least *int32 `json:"min_inclusive"`
		Most  *int32 `json:"max_inclusive"`
	}
	if err := json.Unmarshal(b, &span); err != nil {
		return err
	}
	if span.Least == nil && span.Value != nil {
		return a.UnmarshalJSON(span.Value)
	}
	if span.Least == nil || span.Most == nil {
		return errors.New("neither a number nor a range")
	}
	a.least, a.most = *span.Least, *span.Most
	return nil
}

type spawnEntry struct {
	Type     string
	Weight   int32
	Count    *amount // since 26.3
	MinCount int32   `json:"minCount"`
	MaxCount int32   `json:"maxCount"`
}

type spawnFile struct {
	Spawners map[string][]spawnEntry // up to 26.2
	Costs    map[string]costEntry    `json:"spawn_costs"`
	// Since 26.3 they are one of the attributes.
	Attributes map[string]json.RawMessage
}

type costEntry struct {
	Budget float64 `json:"energy_budget"`
	Charge float64
}

type spawnAttribute struct {
	Argument json.RawMessage
	Groups   map[string][]spawnEntry `json:"spawns_by_category"`
	Costs    map[string]costEntry    `json:"spawn_costs"`
}

const spawnsAttribute = "minecraft:gameplay/natural_mob_spawns"

// season is a dimension type at a time of its timelines.
type season struct {
	dimension registry.ID
	hour      int
}

// readHabitats reads which beings appear in each biome. Only those that behave are kept: the others would stand around
// forever.
func (s *Entities) readHabitats() error {
	r := s.data.Reg[biomes]
	if r == nil || s.data.Files == nil {
		return nil
	}
	s.habitats = make([]habitat, len(r.Keys))
	for i, name := range r.Keys {
		file := registry.PathOf("worldgen/biome", name, ".json")
		b, ok := s.data.File(file)
		if !ok {
			continue
		}
		h, err := s.readHabitat(b)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		s.habitats[i] = h
	}
	return nil
}

// inhabit finds out who appears in the biomes of a level now, if not only the biomes say so.
func (s *Entities) inhabit(r *room) {
	said := s.says.spawns
	if r.habitats = nil; len(s.habitats) == 0 || !said.Beyond(r.Dim.Type) {
		return
	}
	now := season{r.Dim.Type, said.Hour(&r.now)}
	list, ok := s.seasons[now]
	if !ok {
		list = make([]habitat, len(s.habitats))
		for i := range list {
			x := r.now
			x.Biome = registry.ID(i)
			var err error
			if list[i], err = s.habitatNow(said.Value(&x)); err != nil {
				s.warn(fmt.Errorf("beings of %s: %w", s.data.Reg[biomes].Key(x.Biome), err))
			}
		}
		if s.seasons == nil {
			s.seasons = map[season][]habitat{}
		}
		s.seasons[now] = list
	}
	r.habitats = list
}

func (s *Entities) habitatNow(said any) (h habitat, err error) {
	b, err := json.Marshal(map[string]any{"attributes": map[string]any{spawnsAttribute: said}})
	if err != nil {
		return h, err
	}
	return s.readHabitat(b)
}

func (s *Entities) readHabitat(b []byte) (h habitat, err error) {
	var f spawnFile
	if err := json.Unmarshal(b, &f); err != nil {
		return h, err
	}
	groups, costs := f.Spawners, f.Costs
	if raw := f.Attributes[spawnsAttribute]; raw != nil {
		var a spawnAttribute
		if err := json.Unmarshal(raw, &a); err != nil {
			return h, err
		}
		if a.Argument != nil {
			if err := json.Unmarshal(a.Argument, &a); err != nil {
				return h, err
			}
		}
		groups, costs = a.Groups, a.Costs
	}
	h = s.habitatOf(groups)
	h.costs = map[registry.ID]spawnCost{}
	for name, c := range costs {
		if kind := s.Types.ID(key.Full(name)); kind != registry.None {
			h.costs[kind] = spawnCost{c.Charge, c.Budget}
			s.spaced[kind] = true
		}
	}
	return h, nil
}

func (s *Entities) habitatOf(groups map[string][]spawnEntry) (h habitat) {
	h.spawns, h.totals = make([][]spawn, len(s.data.Categories)), make([]int32, len(s.data.Categories))
	for name, list := range groups {
		group := slices.IndexFunc(s.data.Categories, func(c registry.Category) bool { return c.Name == name })
		if group < 0 {
			continue
		}
		for _, x := range list {
			kind := s.Types.ID(key.Full(x.Type))
			if kind == registry.None || x.Weight <= 0 {
				continue
			}
			h.totals[group] += x.Weight
			if k := s.kinds[kind]; k == nil || k.lurks {
				kind = registry.None // it takes its share of the attempts all the same
			}
			if x.Count != nil {
				x.MinCount, x.MaxCount = x.Count.least, x.Count.most
			}
			most := max(x.MaxCount, x.MinCount, 1)
			s.largest = max(s.largest, most)
			h.spawns[group] = append(h.spawns[group], spawn{kind, x.Weight, max(x.MinCount, 1), most})
		}
		if !slices.ContainsFunc(h.spawns[group], func(x spawn) bool { return x.kind != registry.None }) {
			h.spawns[group] = nil
		}
	}
	return h
}

// gloom says how dark it has to be for monsters in a dimension.
type gloom struct {
	least, most int32 // level of light, drawn anew each time
	blocks      uint8 // most light of blocks
}

func (s *Entities) gloomOf(dimension registry.ID) gloom {
	g := gloom{most: 7}
	r := s.data.Reg["minecraft:dimension_type"]
	if r == nil || dimension < 0 || int(dimension) >= len(r.Values) {
		return g
	}
	about := r.Values[dimension]
	g.blocks = uint8(min(max(number(about, "monster_spawn_block_light_limit", 0), 0), 15))
	if n, ok := about.Int32("monster_spawn_light_level"); ok {
		g.least, g.most = n, n
	} else if span, ok := about.Compound("monster_spawn_light_level"); ok {
		if inner, ok := span.Compound("value"); ok {
			span = inner
		}
		g.least, g.most = number(span, "min_inclusive", 0), number(span, "max_inclusive", 7)
	}
	g.most = max(g.most, g.least)
	return g
}

// slimy reports whether slimes live deep below a chunk.
func slimy(seed, salt int64, x, z int32) bool {
	start := seed + int64(x*x*4987142) + int64(x*5947611) + int64(z*z)*4392871 + int64(z*389711) ^ salt
	r := newJavaRandom(start)
	return r.below(10) == 0
}

// javaRandom draws the numbers of java.util.Random, which the shape of worlds depends on.
type javaRandom uint64

const (
	javaFactor = 0x5DEECE66D
	javaMask   = 1<<48 - 1
)

func newJavaRandom(seed int64) javaRandom { return javaRandom((uint64(seed) ^ javaFactor) & javaMask) }

func (r *javaRandom) bits31() int32 {
	*r = (*r*javaFactor + 0xB) & javaMask
	return int32(*r >> 17)
}

// share draws a number from 0 to 1.
func (r *javaRandom) share() float64 {
	*r = (*r*javaFactor + 0xB) & javaMask
	return float64(*r>>24) / (1 << 24)
}

func (r *javaRandom) below(n int32) int32 {
	for {
		v := r.bits31()
		if x := v % n; v-x+(n-1) >= 0 {
			return x
		}
	}
}
