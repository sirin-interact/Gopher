// Package flora grows trees, huge mushrooms and huge fungi from the feature files of the version. Sizes and materials
// come from the files, the forms of crowns and branches are our own and only close to those of the game.
package flora

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Flora implements blocks.Flora.
type Flora struct {
	table  *block.Table
	mu     sync.Mutex         // new land grows its trees on any goroutine
	plants map[key.Key]*plant // nil entries cannot grow
	open   block.Set          // what trees grow through
	wooden block.Set          // logs, which do not stop trees
	stays  block.Set          // soil that trunks do not turn into dirt
	litter block.Set          // soil that becomes podzol around large spruces
	dirt   registry.State
	warped block.Set // where twisting vines begin
	leafy  block.Set // what the stems of huge mushrooms grow through
	capped block.Set // what their caps replace

	seeds   map[key.Key]seed // nil entries cannot grow
	flowers map[registry.ID][][]registry.State
	sprouts map[string]bool
}

type plant struct {
	kind         string
	trunk, crown placer
	log, leaf    []registry.State // one of them is chosen for each tree and each leaf
	foot         registry.State   // below the trunk, air for dirt
	forced       bool             // the foot replaces any soil
	needs        registry.ID      // block it stands on, or None
	stands       block.Set        // blocks that a huge mushroom grows on
	reach        int32            // of the cap of a mushroom
	decor        registry.State
	square       bool
	trim         []trimming
	stilts       *stilts // nil when the trunk stands on the ground
	room         space
	through      block.Set // what else the trunk or stem may replace
}

type placer struct {
	Type   string          `json:"type"`
	Base   int32           `json:"base_height"`
	RandA  int32           `json:"height_rand_a"`
	RandB  int32           `json:"height_rand_b"`
	Radius json.RawMessage `json:"radius"`
	Offset json.RawMessage `json:"offset"`
	Height json.RawMessage `json:"height"`
	Trunk  json.RawMessage `json:"trunk_height"`
	Crown  json.RawMessage `json:"crown_height"`
}

func New(table *block.Table) *Flora {
	f := &Flora{table: table, plants: map[key.Key]*plant{}, seeds: map[key.Key]seed{}, flowers: map[registry.ID][][]registry.State{}}
	f.warped = f.setOf([]any{"netherrack", "warped_nylium", "warped_wart_block"})
	f.dirt, _ = table.Find("minecraft:dirt")
	var ok bool
	if f.open, ok = table.Tag("minecraft:replaceable_by_trees"); !ok {
		f.open = table.NewSet()
	}
	for _, tag := range []key.Key{"minecraft:leaves", "minecraft:air"} {
		more, _ := table.Tag(tag)
		for i := range f.open {
			f.open[i] |= more[i]
		}
	}
	earth, _ := table.Tag("minecraft:dirt")
	green := f.setOf([]any{"grass_block", "mycelium"})
	f.wooden, _ = table.Tag("minecraft:logs")
	if f.stays, ok = table.Tag("minecraft:cannot_replace_below_tree_trunk"); !ok {
		f.stays = table.NewSet()
		for i := range f.stays {
			f.stays[i] = earth[i] &^ green[i]
		}
	}
	if f.litter, ok = table.Tag("minecraft:beneath_tree_podzol_replaceable"); !ok {
		f.litter = earth
	}
	f.leafy, _ = table.Tag("minecraft:leaves")
	if f.capped, ok = table.Tag("minecraft:replaceable_by_mushrooms"); !ok {
		f.capped = f.leafy
	}
	return f
}

// Grow plans a feature with its foot at a place.
func (f *Flora) Grow(l *tick.Level, feature key.Key, at geom.BlockPos, r *rand.Rand) ([]blocks.Change, bool) {
	p := f.plant(feature)
	g := &growth{Flora: f, plant: p, level: l, at: at, rand: r, planned: map[geom.BlockPos]registry.State{}}
	if p == nil {
		s := f.seed(feature)
		ok := s != nil && s(g, at)
		return g.changes, ok
	}
	ok := false
	switch p.kind {
	case "tree":
		ok = g.tree()
	case "huge_brown_mushroom", "huge_red_mushroom":
		ok = g.mushroom()
	case "huge_fungus":
		ok = g.fungus()
	}
	return g.changes, ok
}

// Knows reports whether a feature is there and can grow.
func (f *Flora) Knows(feature key.Key) bool { return f.plant(feature) != nil || f.seed(feature) != nil }

func (f *Flora) seed(feature key.Key) seed {
	s, known := f.seeds[feature]
	if !known {
		s = f.feature(string(feature), 0)
		f.seeds[feature] = s
	}
	return s
}

func (f *Flora) plant(feature key.Key) *plant {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, known := f.plants[feature]
	if !known {
		p = f.read(feature)
		f.plants[feature] = p
	}
	return p
}

func plain(name string) string { return strings.TrimPrefix(name, "minecraft:") }

// read takes the parts we use from a feature file. Versions differ in the folder and in whether a config is inside.
func (f *Flora) read(feature key.Key) *plant {
	name := plain(string(feature))
	doc, ok := f.table.Data.File("data/minecraft/worldgen/feature/" + name + ".json")
	if !ok {
		doc, ok = f.table.Data.File("data/minecraft/worldgen/configured_feature/" + name + ".json")
	}
	if !ok {
		return nil
	}
	var outer struct {
		Type   string          `json:"type"`
		Config json.RawMessage `json:"config"`
	}
	if json.Unmarshal(doc, &outer) != nil {
		return nil
	}
	if len(outer.Config) > 0 {
		doc = outer.Config
	}
	var c struct {
		TrunkPlacer   placer          `json:"trunk_placer"`
		FoliagePlacer placer          `json:"foliage_placer"`
		Trunk         json.RawMessage `json:"trunk_provider"`
		Foliage       json.RawMessage `json:"foliage_provider"`
		Below         json.RawMessage `json:"below_trunk_provider"`
		Dirt          json.RawMessage `json:"dirt_provider"`
		Force         bool            `json:"force_dirt"`
		Cap           json.RawMessage `json:"cap_provider"`
		Stem          json.RawMessage `json:"stem_provider"`
		FungusStem    json.RawMessage `json:"stem_state"`
		Hat           json.RawMessage `json:"hat_state"`
		Decor         json.RawMessage `json:"decor_state"`
		Ground        json.RawMessage `json:"valid_base_block"`
		Reach         int32           `json:"foliage_radius"`
	}
	if json.Unmarshal(doc, &c) != nil {
		return nil
	}
	p := &plant{kind: plain(outer.Type), trunk: c.TrunkPlacer, crown: c.FoliagePlacer, needs: registry.None, reach: c.Reach}
	p.log = f.states(c.Trunk, c.Stem, c.FungusStem)
	p.leaf = f.states(c.Foliage, c.Cap, c.Hat)
	if below := f.states(c.Below); len(below) > 0 {
		p.foot, p.forced = below[0], true
	} else if below = f.states(c.Dirt); len(below) > 0 {
		p.foot, p.forced = below[0], c.Force
	}
	if decor := f.states(c.Decor); len(decor) > 0 {
		p.decor = decor[0]
	}
	if ground := f.states(c.Ground); len(ground) > 0 {
		p.needs = f.table.Block(ground[0])
	}
	var whole node
	if json.Unmarshal(doc, &whole) == nil {
		p.trim, p.stilts = f.trimmings(whole), f.stiltsOf(whole["root_placer"])
		p.room = spaceOf(whole)
		_, trunk := about(whole["trunk_placer"])
		p.through = f.setOf(trunk["can_grow_through"])
		if c, _ := whole["replaceable_blocks"].(node); c != nil {
			p.through = f.setOf(c["blocks"])
		}
		p.stands = f.standsOn(whole["can_place_on"])
	}
	if p.through == nil {
		p.through = f.table.NewSet()
	}
	if len(p.log) == 0 || len(p.leaf) == 0 {
		return nil
	}
	p.square = slices.Contains([]string{"giant_trunk_placer", "mega_jungle_trunk_placer", "dark_oak_trunk_placer"}, plain(p.trunk.Type))
	return p
}

// standsOn returns what a huge mushroom grows on. Old versions do not say it in their files.
func (f *Flora) standsOn(v any) block.Set {
	c, _ := v.(node)
	if tag, ok := c["tag"].(string); ok {
		set, _ := f.table.Tag(key.Key(tag))
		return set
	}
	set, _ := f.table.Tag("minecraft:dirt")
	more, _ := f.table.Tag("minecraft:mushroom_grow_block")
	for i := range more {
		set[i] |= more[i]
	}
	return set
}

// states reads the first provider that names blocks: one state, or a weighted list of them.
func (f *Flora) states(docs ...json.RawMessage) (list []registry.State) {
	for _, doc := range docs {
		var v any
		if len(doc) == 0 || json.Unmarshal(doc, &v) != nil {
			continue
		}
		if f.collect(v, 1, &list); len(list) > 0 {
			return list
		}
	}
	return nil
}

func (f *Flora) collect(v any, weight int, list *[]registry.State) {
	switch v := v.(type) {
	case string:
		if s, ok := f.table.Find(key.Key(v)); ok {
			for range weight {
				*list = append(*list, s)
			}
		}
	case map[string]any:
		if n, ok := v["weight"].(float64); ok {
			weight = min(max(int(n), 1), 64)
		}
		name, ok := v["Name"].(string)
		if !ok {
			name, ok = v["id"].(string)
		}
		if ok {
			s, found := f.table.Find(key.Key(name))
			if !found {
				return
			}
			props, _ := v["Properties"].(map[string]any)
			if props == nil {
				props, _ = v["properties"].(map[string]any)
			}
			for prop, value := range props {
				if word, ok := value.(string); ok {
					s, _ = f.table.Data.BlockOf(s).With(s, prop, word)
				}
			}
			for range weight {
				*list = append(*list, s)
			}
			return
		}
		for _, inner := range []string{"state", "data", "entries", "source", "states", "low_states", "high_states", "default_state"} {
			if x, ok := v[inner]; ok {
				f.collect(x, weight, list)
			}
		}
	case []any:
		for _, x := range v {
			f.collect(x, weight, list)
		}
	}
}

// roll reads a number, or a provider with a lowest and a highest value.
func roll(doc json.RawMessage, r *rand.Rand, fallback int32) int32 {
	if len(doc) == 0 {
		return fallback
	}
	var n float64
	if json.Unmarshal(doc, &n) == nil {
		return int32(n)
	}
	var span struct {
		Low  int32 `json:"min_inclusive"`
		High int32 `json:"max_inclusive"`
		List []struct {
			Data   int32 `json:"data"`
			Weight int32 `json:"weight"`
		} `json:"distribution"`
		Value *struct {
			Low  int32 `json:"min_inclusive"`
			High int32 `json:"max_inclusive"`
		} `json:"value"`
	}
	if json.Unmarshal(doc, &span) != nil {
		return fallback
	}
	if span.Value != nil {
		span.Low, span.High = span.Value.Low, span.Value.High
	}
	total := int32(0)
	for _, e := range span.List {
		total += max(e.Weight, 0)
	}
	if total > 0 {
		at := r.Int32N(total)
		for _, e := range span.List {
			if at -= max(e.Weight, 0); at < 0 {
				return e.Data
			}
		}
	}
	return span.Low + r.Int32N(max(span.High-span.Low, 0)+1)
}
