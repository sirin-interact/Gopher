package feature

import (
	"encoding/json"
	"errors"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// BiomeFeatures is what one biome lists: the ids of the placed features of each
// step, in the order of the step. A step may be one string instead of a list:
// the caller sorts that out.
type BiomeFeatures struct {
	Biome uint16
	Steps [][]string
}

// Plan says what is placed in which biome, in the order of the game. Once made
// it does not change, so many goroutines may use it.
type Plan struct {
	feats  []*Placed // the features, by the number they first appeared with
	featOf []int     // of each node, the number of its feature
	nextOf [][]int   // of each node, the nodes after it, ascending
	index  []int32   // of each node, its place among the nodes of its step
	byStep [][]int   // the nodes of each step, by ascending index
	biomes []*Set    // per biome, the numbers of the features it lists
	nSteps int       // of the whole plan
}

// Plan reads the features of the biomes and finds the order in which the game
// would put them.
func (b *Book) Plan(biomes []BiomeFeatures) (*Plan, error) {
	// Number the features by the time they are first seen.
	number := map[string]int{}
	var feats []*Placed
	for _, bf := range biomes {
		for _, step := range bf.Steps {
			for _, id := range step {
				if _, ok := number[id]; ok {
					continue
				}
				p, err := b.Placed(json.RawMessage(`"` + id + `"`))
				if err != nil {
					return nil, err
				}
				number[id] = len(feats)
				p.planned = len(feats)
				feats = append(feats, p)
			}
		}
	}
	if len(feats) == 0 {
		return &Plan{feats: feats, biomes: biomeSets(biomes, nil)}, nil
	}
	p := &Plan{feats: feats, biomes: biomeSets(biomes, number)}

	// A node is a feature in a step. The nodes are numbered by step, then by
	// the number of the feature, so that walking them in order walks the plan.
	type pair struct{ step, feat int }
	nodeOf := map[pair]int{}
	var nodes []pair
	for _, bf := range biomes {
		for st, step := range bf.Steps {
			for _, id := range step {
				k := pair{st, number[id]}
				if _, ok := nodeOf[k]; !ok {
					nodeOf[k] = len(nodes)
					nodes = append(nodes, k)
				}
			}
		}
	}
	slices.SortFunc(nodes, func(a, b pair) int {
		if a.step != b.step {
			return a.step - b.step
		}
		return a.feat - b.feat
	})
	for i, k := range nodes {
		nodeOf[k] = i
	}

	// Each biome makes a chain of its nodes: each points to the next one.
	p.nextOf = make([][]int, len(nodes))
	for _, bf := range biomes {
		previous := -1
		for st, step := range bf.Steps {
			for _, id := range step {
				current := nodeOf[pair{st, number[id]}]
				if previous >= 0 && !slices.Contains(p.nextOf[previous], current) {
					p.nextOf[previous] = append(p.nextOf[previous], current)
				}
				previous = current
			}
		}
	}
	for n := range p.nextOf {
		slices.Sort(p.nextOf[n])
	}

	// A depth-first search that visits the successors in ascending order and
	// appends a node after its successors. Reversed, that is the order of the
	// game: a node comes after all that must come before it.
	var (
		order   = make([]int, 0, len(nodes))
		seen    = make([]int8, len(nodes)) // 0 before, 1 on the way, 2 after
		circle  = errors.New("a circle of steps")
		walkOne func(n int) error
	)
	walkOne = func(n int) error {
		if seen[n] == 2 {
			return nil
		}
		if seen[n] == 1 {
			return circle
		}
		seen[n] = 1
		for _, s := range p.nextOf[n] {
			if err := walkOne(s); err != nil {
				return err
			}
		}
		seen[n] = 2
		order = append(order, n)
		return nil
	}
	for n := range nodes {
		if err := walkOne(n); err != nil {
			return nil, err
		}
	}
	slices.Reverse(order)

	// The place of a feature in its step is its place among the nodes of that
	// step in the reversed list.
	p.index = make([]int32, len(nodes))
	p.featOf = make([]int, len(nodes))
	for n, k := range nodes {
		p.featOf[n] = k.feat
	}
	for _, bf := range biomes {
		p.nSteps = max(p.nSteps, len(bf.Steps))
	}
	p.byStep = make([][]int, p.nSteps)
	for _, n := range order {
		st := int(nodes[n].step)
		p.byStep[st] = append(p.byStep[st], n)
		p.index[n] = int32(len(p.byStep[st]) - 1)
	}
	return p, nil
}

// biomeSets makes a set of the feature numbers of each biome.
func biomeSets(biomes []BiomeFeatures, number map[string]int) []*Set {
	var top uint16
	for _, bf := range biomes {
		top = max(top, bf.Biome)
	}
	sets := make([]*Set, int(top)+1)
	if len(number) == 0 {
		return sets
	}
	words := (len(number) + 63) / 64
	for _, bf := range biomes {
		s := sets[bf.Biome]
		if s == nil {
			s = &Set{make([]uint64, words)}
			sets[bf.Biome] = s
		}
		for _, step := range bf.Steps {
			for _, id := range step {
				n := number[id]
				s.words[n>>6] |= 1 << (n & 63)
			}
		}
	}
	return sets
}

// decorationSteps are the steps of the game. Structures come in some of them even where no biome has features.
const decorationSteps = 11

// Decorate puts the features of the chunk in the middle into the area, in the
// order of the game. before, when it is not nil, runs for each step before its
// features, so that structures can come there later.
func (p *Plan) Decorate(a *Area, before func(step int, w *random.WorldGen, seed int64)) {
	w := random.NewWorldGen(random.NewXoroshiro(0))
	seed := w.SetDecorationSeed(a.Seed, a.X*16, a.Z*16)

	// The biomes that occur in any of the nine chunks, and the features that
	// any of them lists.
	words := (len(p.feats) + 63) / 64
	present := &Set{make([]uint64, (len(p.biomes)+63)/64)}
	for _, c := range a.Chunks {
		if s := c.biomeSet(); s != nil {
			for i, set := range s.words[:min(len(present.words), len(s.words))] {
				present.words[i] |= set
			}
		}
	}
	listed := &Set{make([]uint64, words)}
	for i, set := range present.words {
		for set != 0 {
			b := i<<6 + bits.TrailingZeros64(set)
			set &= set - 1
			if b < len(p.biomes) {
				if s := p.biomes[b]; s != nil {
					for i, s64 := range s.words {
						listed.words[i] |= s64
					}
				}
			}
		}
	}
	a.Lists = func(biome uint16, pl *Placed) bool {
		if int(biome) < len(p.biomes) {
			if s := p.biomes[biome]; s != nil {
				return s.Has(State(pl.planned))
			}
		}
		return false
	}

	x, z := a.X*16, a.Z*16
	for step := range max(p.nSteps, decorationSteps) {
		if before != nil {
			before(step, w, seed)
		}
		if step >= p.nSteps {
			continue
		}
		for _, n := range p.byStep[step] {
			if listed.Has(State(p.featOf[n])) {
				w.SetFeatureSeed(seed, p.index[n], int32(step))
				p.feats[p.featOf[n]].PlaceFor(a, w, x, a.Bottom, z)
			}
		}
	}
}
