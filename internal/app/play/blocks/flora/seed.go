package flora

import (
	"encoding/json"
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// seed plans what bone meal lets sprout: grass, flowers, vines or a patch of moss. It is false when nothing fits.
type seed func(g *growth, at geom.BlockPos) bool

type node = map[string]any

const (
	deepest    = 12 // features inside of features
	mostTries  = 256
	vineOldest = 25
)

// state returns what is planned for a place, or what is there. It is false outside of the loaded world.
func (g *growth) state(p geom.BlockPos) (registry.State, bool) {
	if s, ok := g.planned[p]; ok {
		return s, true
	}
	return g.get(p)
}

func (g *growth) isAir(p geom.BlockPos) bool {
	s, ok := g.state(p)
	return ok && g.table.Any(s, registry.Air)
}

// replace is put for a place that may have a plan already.
func (g *growth) replace(p geom.BlockPos, s registry.State) {
	if _, taken := g.planned[p]; !taken {
		g.put(p, s)
		return
	}
	for i := range g.changes {
		if g.changes[i].Pos == p {
			g.changes[i].State = s
		}
	}
	g.planned[p] = s
}

func (g *growth) chance(share float64) bool { return share > 0 && g.rand.Float64() < share }

func (f *Flora) doc(name string, folders ...string) (v any) {
	for _, folder := range folders {
		if doc, ok := f.table.Data.File("data/minecraft/worldgen/" + folder + "/" + plain(name) + ".json"); ok {
			if json.Unmarshal(doc, &v) != nil {
				return nil
			}
			return v
		}
	}
	return nil
}

// about returns the type of something and its settings, which older versions keep in a compound of their own.
func about(v any) (string, node) {
	c, _ := v.(node)
	kind, _ := c["type"].(string)
	if inner, ok := c["config"].(node); ok {
		c = inner
	}
	return plain(kind), c
}

// feature reads one by its name or as a whole. It returns nil when we do not know a part of it.
func (f *Flora) feature(v any, depth int) seed {
	if name, ok := v.(string); ok {
		v = f.doc(name, "feature", "configured_feature")
	}
	kind, c := about(v)
	if c == nil || depth > deepest {
		return nil
	}
	switch kind {
	case "no_op":
		return func(*growth, geom.BlockPos) bool { return true }
	case "simple_block":
		if states := f.provider(c["to_place"]); len(states) > 0 {
			return func(g *growth, at geom.BlockPos) bool { return g.plantOne(at, states[g.rand.IntN(len(states))]) }
		}
	case "nether_forest_vegetation":
		states, wide, high := f.provider(c["state_provider"]), max(whole(c["spread_width"], 1), 1), max(whole(c["spread_height"], 1), 1)
		if len(states) > 0 {
			return scattered(wide*wide, triangle(1-wide, wide-1), triangle(1-high, high-1), func(g *growth, at geom.BlockPos) bool {
				return g.plantOne(at, states[g.rand.IntN(len(states))])
			})
		}
	case "twisting_vines":
		wide, high, most := max(whole(c["spread_width"], 1), 1), max(whole(c["spread_height"], 1), 1), max(whole(c["max_height"], 1), 1)
		return scattered(wide*wide, span(-wide, wide), span(-high, high), func(g *growth, at geom.BlockPos) bool { return g.twist(at, most) })
	case "vegetation_patch":
		return f.patch(c, depth)
	case "overlay":
		var all []seed
		for _, one := range several(c["features"]) {
			s := f.placed(one, depth+1)
			if s == nil {
				return nil
			}
			all = append(all, s)
		}
		return func(g *growth, at geom.BlockPos) (any bool) {
			for _, s := range all {
				any = s(g, at) || any
			}
			return any
		}
	case "weighted_random_selector":
		return f.lottery(c, depth)
	case "block_column":
		return f.column(c)
	}
	return nil
}

func several(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{v}
}

// lottery chooses one of some features.
func (f *Flora) lottery(c node, depth int) seed {
	var all []seed
	var weights []int32
	total := int32(0)
	for _, one := range several(c["features"]) {
		x, _ := one.(node)
		s := f.placed(x["data"], depth+1)
		if s == nil {
			return nil
		}
		w := max(whole(x["weight"], 1), 0)
		all, weights, total = append(all, s), append(weights, w), total+w
	}
	if total <= 0 {
		return nil
	}
	return func(g *growth, at geom.BlockPos) bool {
		n := g.rand.Int32N(total)
		for i, w := range weights {
			if n -= w; n < 0 {
				return all[i](g, at)
			}
		}
		return false
	}
}

// plantOne puts one plant into the air. High ones need two blocks.
func (g *growth) plantOne(at geom.BlockPos, s registry.State) bool {
	if !g.isAir(at) {
		return false
	}
	if up := block.Next(at, geom.Up); g.table.Has(s, block.Half) {
		if !g.isAir(up) {
			return false
		}
		g.replace(up, g.table.With(s, block.Half, block.Upper))
		s = g.table.With(s, block.Half, block.Lower)
	}
	g.replace(at, s)
	return true
}

func scattered(tries int32, flat, up number, f seed) seed {
	return func(g *growth, at geom.BlockPos) (any bool) {
		for range min(tries, mostTries) {
			any = f(g, block.Add(at, flat(g.rand), up(g.rand), flat(g.rand))) || any
		}
		return any
	}
}

// patch covers the ground around a place with another block, on which something grows here and there.
func (f *Flora) patch(c node, depth int) seed {
	ground, on, plants := f.provider(c["ground_state"]), f.setOf(c["replaceable"]), f.placed(c["vegetation_feature"], depth+1)
	thick, steep, radius := numberOf(c["depth"], 1), whole(c["vertical_range"], 1), numberOf(c["xz_radius"], 1)
	edge, share := real(c["extra_edge_column_chance"]), real(c["vegetation_chance"])
	if len(ground) == 0 || on == nil || plants == nil || c["surface"] != "floor" {
		return nil
	}
	return func(g *growth, at geom.BlockPos) bool {
		var covered []geom.BlockPos
		wide, long := min(radius(g.rand), 16)+1, min(radius(g.rand), 16)+1
		for x := -wide; x <= wide; x++ {
			for z := -long; z <= long; z++ {
				sideX, sideZ := x == wide || x == -wide, z == long || z == -long
				if sideX && sideZ || (sideX || sideZ) && !g.chance(edge) {
					continue
				}
				p := block.Add(at, x, 0, z)
				for i := int32(0); i < steep && g.isAir(p); i++ {
					p = block.Next(p, geom.Down)
				}
				for i := int32(0); i < steep && !g.isAir(p); i++ {
					p = block.Next(p, geom.Up)
				}
				under := block.Next(p, geom.Down)
				if s, ok := g.state(under); !ok || !g.isAir(p) || !g.table.Sturdy(s, geom.Up, block.Full) {
					continue
				}
				deep := thick(g.rand)
				for i := range deep {
					low := block.Add(under, 0, -i, 0)
					s, ok := g.state(low)
					if !ok || !g.table.In(s, on) {
						break
					}
					if i == 0 {
						covered = append(covered, p)
					}
					if next := ground[g.rand.IntN(len(ground))]; next != s {
						g.replace(low, next)
					}
				}
			}
		}
		for _, p := range covered {
			if g.chance(share) {
				plants(g, p)
			}
		}
		return len(covered) > 0
	}
}

// twist lets a vine climb from the ground below a place.
func (g *growth) twist(at geom.BlockPos, most int32) bool {
	for g.isAir(block.Next(at, geom.Down)) {
		at = block.Next(at, geom.Down)
	}
	under, _ := g.state(block.Next(at, geom.Down))
	if !g.isAir(at) || !g.table.In(under, g.warped) {
		return false
	}
	length := 1 + g.rand.Int32N(most)
	if g.rand.IntN(6) == 0 {
		length *= 2
	}
	if g.rand.IntN(5) == 0 {
		length = 1
	}
	head, ok := g.table.Find("minecraft:twisting_vines")
	body, both := g.table.Find("minecraft:twisting_vines_plant")
	if !ok || !both {
		return false
	}
	for i := range length {
		p := block.Add(at, 0, i, 0)
		if last := i == length-1 || !g.isAir(block.Next(p, geom.Up)); last {
			g.replace(p, g.table.With(head, block.Age, vineOldest-g.rand.IntN(9)))
			break
		}
		g.replace(p, body)
	}
	return true
}

// column puts layers of blocks on top of each other. The last ones come first when there is not enough room for all.
func (f *Flora) column(c node) seed {
	type layer struct {
		height number
		states []registry.State
		age    number
	}
	var layers []layer
	for _, one := range several(c["layers"]) {
		x, _ := one.(node)
		l := layer{height: numberOf(x["height"], 1), states: f.provider(x["provider"])}
		if kind, made := about(x["provider"]); kind == "randomized_int" && made["property"] == "age" {
			l.age = numberOf(made["values"], 0)
		}
		if len(l.states) == 0 {
			return nil
		}
		layers = append(layers, l)
	}
	free, tip := f.condition(c["allowed_placement"]), c["prioritize_tip"] == true
	if free == nil || c["direction"] != "up" || len(layers) == 0 {
		return nil
	}
	return func(g *growth, at geom.BlockPos) bool {
		heights, all := make([]int32, len(layers)), int32(0)
		for i, l := range layers {
			heights[i] = min(max(l.height(g.rand), 0), tallest)
			all += heights[i]
		}
		room := int32(0)
		for room < all && free(g, block.Add(at, 0, room, 0)) {
			room++
		}
		for i := range heights {
			if !tip {
				i = len(heights) - 1 - i
			}
			less := min(heights[i], all-room)
			heights[i], all = heights[i]-less, all-less
		}
		for i, l := range layers {
			for range heights[i] {
				s := l.states[g.rand.IntN(len(l.states))]
				if l.age != nil {
					s = g.table.With(s, block.Age, int(l.age(g.rand)))
				}
				g.replace(at, s)
				at = block.Next(at, geom.Up)
			}
		}
		return room > 0
	}
}

// placed is a feature together with where it goes from the place it is asked for.
func (f *Flora) placed(v any, depth int) seed {
	if name, ok := v.(string); ok {
		v = f.doc(name, "placed_feature")
	}
	c, _ := v.(node)
	s := f.feature(c["feature"], depth)
	if s == nil {
		return nil
	}
	list, _ := c["placement"].([]any)
	for i := len(list) - 1; i >= 0; i-- {
		if s = f.moved(list[i], s); s == nil {
			return nil
		}
	}
	return s
}

func (f *Flora) moved(v any, next seed) seed {
	c, _ := v.(node)
	kind, _ := c["type"].(string)
	switch plain(kind) {
	case "count":
		n := numberOf(c["count"], 1)
		return func(g *growth, at geom.BlockPos) (any bool) {
			for range min(n(g.rand), mostTries) {
				any = next(g, at) || any
			}
			return any
		}
	case "offset":
		x, y, z := numberOf(c["x"], 0), numberOf(c["y"], 0), numberOf(c["z"], 0)
		return func(g *growth, at geom.BlockPos) bool { return next(g, block.Add(at, x(g.rand), y(g.rand), z(g.rand))) }
	case "random_offset":
		flat, up := numberOf(c["xz_spread"], 0), numberOf(c["y_spread"], 0)
		return func(g *growth, at geom.BlockPos) bool {
			return next(g, block.Add(at, flat(g.rand), up(g.rand), flat(g.rand)))
		}
	case "random_chance":
		share := real(c["chance"])
		return func(g *growth, at geom.BlockPos) bool { return g.chance(share) && next(g, at) }
	case "block_predicate_filter":
		if holds := f.condition(c["predicate"]); holds != nil {
			return func(g *growth, at geom.BlockPos) bool { return holds(g, at) && next(g, at) }
		}
	case "environment_scan":
		way, most := geom.Down, min(whole(c["max_steps"], 1), 32)
		if c["direction_of_search"] == "up" {
			way = geom.Up
		}
		holds, through := f.condition(c["target_condition"]), func(*growth, geom.BlockPos) bool { return true }
		if c["allowed_search_condition"] != nil {
			through = f.condition(c["allowed_search_condition"])
		}
		if holds == nil || through == nil {
			return nil
		}
		return func(g *growth, at geom.BlockPos) bool {
			for range most + 1 {
				if holds(g, at) {
					return next(g, at)
				}
				if !through(g, at) {
					return false
				}
				at = block.Next(at, way)
			}
			return false
		}
	}
	return nil
}

type condition func(g *growth, at geom.BlockPos) bool

func (f *Flora) condition(v any) condition {
	c, _ := v.(node)
	kind, _ := c["type"].(string)
	var at geom.BlockPos
	if list, _ := c["offset"].([]any); len(list) == 3 {
		at = geom.BlockPos{X: whole(list[0], 0), Y: whole(list[1], 0), Z: whole(list[2], 0)}
	}
	all := func(want bool) condition { // whether one of them is not what we want decides
		var tests []condition
		for _, one := range several(c["predicates"]) {
			test := f.condition(one)
			if test == nil {
				return nil
			}
			tests = append(tests, test)
		}
		return func(g *growth, at geom.BlockPos) bool {
			for _, test := range tests {
				if test(g, at) != want {
					return !want
				}
			}
			return want
		}
	}
	switch plain(kind) {
	case "true":
		return func(*growth, geom.BlockPos) bool { return true }
	case "all_of":
		return all(true)
	case "any_of":
		return all(false)
	case "not":
		if test := f.condition(c["predicate"]); test != nil {
			return func(g *growth, p geom.BlockPos) bool { return !test(g, p) }
		}
	case "matching_blocks", "matching_block_tag":
		names := c["blocks"]
		if tag, ok := c["tag"].(string); ok {
			names = "#" + tag
		}
		if set := f.setOf(names); set != nil {
			return func(g *growth, p geom.BlockPos) bool {
				s, ok := g.state(block.Add(p, at.X, at.Y, at.Z))
				return ok && g.table.In(s, set)
			}
		}
	}
	return nil
}

// setOf reads the name of a block, a tag, or a list of names.
func (f *Flora) setOf(v any) block.Set {
	set := f.table.NewSet()
	for _, one := range several(v) {
		name, ok := one.(string)
		if !ok {
			return nil
		}
		if name != "" && name[0] == '#' {
			more, known := f.table.Tag(key.Key("minecraft:" + plain(name[1:])))
			if !known {
				return nil
			}
			for i := range set {
				set[i] |= more[i]
			}
		} else if s, known := f.table.Find(key.Key("minecraft:" + plain(name))); known {
			set.Add(f.table.Block(s))
		}
	}
	return set
}

// provider returns the states that one may give, as often as it does. We do not know its noise, so that any flower of a meadow may come.
func (f *Flora) provider(v any) (list []registry.State) {
	if name, ok := v.(string); ok {
		if made := f.doc(name, "block_state_provider"); made != nil {
			v = made
		}
	}
	f.collect(v, 1, &list)
	return list
}

type number func(r *rand.Rand) int32

func span(low, high int32) number {
	return func(r *rand.Rand) int32 { return low + r.Int32N(min(max(high-low, 0), 1<<30)+1) }
}

// triangle prefers the middle.
func triangle(low, high int32) number {
	half := max(high-low, 0) / 2
	return func(r *rand.Rand) int32 { return low + r.Int32N(max(high-low, 0)-half+1) + r.Int32N(half+1) }
}

func whole(v any, fallback int32) int32 {
	if n, ok := v.(float64); ok {
		return int32(n)
	}
	return fallback
}

func real(v any) float64 {
	n, _ := v.(float64)
	return n
}

func numberOf(v any, fallback int32) number {
	c, _ := v.(node)
	if c == nil {
		n := whole(v, fallback)
		return func(*rand.Rand) int32 { return n }
	}
	if inner, ok := c["value"].(node); ok {
		c = inner
	}
	kind, _ := c["type"].(string)
	switch plain(kind) {
	case "constant":
		return numberOf(c["value"], fallback)
	case "trapezoid":
		return triangle(whole(c["min"], fallback), whole(c["max"], fallback))
	case "weighted_list":
		var all []number
		for _, one := range several(c["distribution"]) {
			x, _ := one.(node)
			n := numberOf(x["data"], fallback)
			for range min(max(whole(x["weight"], 1), 0), 64) {
				all = append(all, n)
			}
		}
		if len(all) > 0 {
			return func(r *rand.Rand) int32 { return all[r.IntN(len(all))](r) }
		}
	}
	return span(whole(c["min_inclusive"], fallback), whole(c["max_inclusive"], fallback))
}

const biomes = "minecraft:worldgen/biome"

// Flower returns one of the flowers that grow in the biome of a place. It is false where there are none.
func (f *Flora) Flower(l *tick.Level, at geom.BlockPos, r *rand.Rand) (registry.State, bool) {
	c := l.Blocks.Column(at.Chunk())
	if c == nil || at.Y < l.Dim.MinY || at.Y >= l.Dim.MinY+16*l.Dim.Sections {
		return 0, false
	}
	biome := c.Biome(at.X, at.Y, at.Z)
	beds, known := f.flowers[biome]
	if !known {
		beds = f.flowersOf(biome)
		f.flowers[biome] = beds
	}
	if len(beds) == 0 {
		return 0, false
	}
	bed := beds[r.IntN(len(beds))]
	return bed[r.IntN(len(bed))], true
}

func (f *Flora) flowersOf(biome registry.ID) (beds [][]registry.State) {
	r := f.table.Data.Reg[biomes]
	if r == nil || biome < 0 || int(biome) >= len(r.Keys) {
		return nil
	}
	file, _ := f.doc(string(r.Key(biome)), "biome").(node)
	steps, _ := file["features"].([]any)
	for _, step := range steps {
		for _, one := range several(step) {
			c := node{"feature": one}
			if name, ok := one.(string); ok {
				c, _ = f.doc(name, "placed_feature").(node)
			}
			name, _ := c["feature"].(string)
			if states := f.bed(name, c["feature"]); len(states) > 0 {
				beds = append(beds, states)
			}
		}
	}
	return beds
}

// bed returns what a feature with flowers plants, and nothing for all others. Older versions have a type for it, newer ones a tag.
func (f *Flora) bed(name string, v any) []registry.State {
	if name != "" {
		v = f.doc(name, "feature", "configured_feature")
	}
	kind, c := about(v)
	if kind == "flower" {
		inner, _ := c["feature"].(node)
		kind, c = about(inner["feature"])
	} else if !f.tagged(plain(name)) {
		return nil
	}
	if kind != "simple_block" {
		return nil
	}
	return f.provider(c["to_place"])
}

func (f *Flora) tagged(name string) bool {
	if f.sprouts == nil {
		f.sprouts = map[string]bool{}
		for _, folder := range [...]string{"feature", "configured_feature"} {
			doc, _ := f.table.Data.File("data/minecraft/tags/worldgen/" + folder + "/can_spawn_from_bone_meal.json")
			var tag struct{ Values []string }
			if json.Unmarshal(doc, &tag) == nil {
				for _, one := range tag.Values {
					f.sprouts[plain(one)] = true
				}
			}
		}
	}
	return f.sprouts[name]
}
