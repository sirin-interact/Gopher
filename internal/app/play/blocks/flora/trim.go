package flora

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// trimming is what a tree brings along besides its trunk and its crown.
type trimming func(g *growth)

const (
	podzolTries  = 5    // patches farther away from each foot of a trunk, most of which fail
	cocoaHigh    = 2    // blocks above the foot of a trunk up to which cocoa hangs
	shelvesHigh  = 4    // logs above the lowest one that carry shelf mushrooms
	shelvesShare = 0.25 // for each of two sides of such a log
)

// trimmings reads the decorators of a tree.
func (f *Flora) trimmings(c node) (list []trimming) {
	for _, one := range several(c["decorators"]) {
		kind, d := about(one)
		share := real(d["probability"])
		switch kind {
		case "leave_vine":
			list = append(list, func(g *growth) { g.hangVines(share) })
		case "trunk_vine":
			list = append(list, (*growth).climbTrunk)
		case "cocoa":
			list = append(list, func(g *growth) { g.hangCocoa(share) })
		case "alter_ground":
			ground := f.provider(d["provider"])
			if len(ground) == 0 {
				if s, ok := f.table.Find("minecraft:podzol"); ok {
					ground = append(ground, s)
				}
			}
			if len(ground) > 0 {
				list = append(list, func(g *growth) { g.cover(ground[0]) })
			}
		case "attached_to_leaves":
			if fruit := f.provider(d["block_provider"]); len(fruit) > 0 {
				room, apart := whole(d["required_empty_blocks"], 1), whole(d["exclusion_radius_xz"], 0)
				list = append(list, func(g *growth) { g.hangFruit(fruit[0], share, room, apart) })
			}
		case "beehive":
			if nest, ok := f.table.Find("minecraft:bee_nest"); ok {
				list = append(list, func(g *growth) { g.hangNest(f.table.Turn(nest, geom.South), share) })
			}
		case "shelf_mushroom":
			if shelf, ok := f.table.Find("minecraft:shelf_mushroom"); ok {
				list = append(list, func(g *growth) { g.hangShelves(shelf, share) })
			}
		}
	}
	return list
}

// logs and crownOf return a copy of what is planned so far.
func (g *growth) logs() (list []blocks.Change)    { return g.those(true) }
func (g *growth) crownOf() (list []blocks.Change) { return g.those(false) }

func (g *growth) those(wood bool) (list []blocks.Change) {
	for _, c := range g.changes {
		if kind := g.table.Block(c.State); wood && kind == g.table.Block(g.log[0]) || !wood && g.isLeaf(kind) {
			list = append(list, c)
		}
	}
	return list
}

func (g *growth) isLeaf(kind registry.ID) bool {
	for _, s := range g.leaf {
		if g.table.Block(s) == kind {
			return true
		}
	}
	return false
}

// vineAt returns a vine that hangs on the block at a side of its place.
func (g *growth) vineAt(side geom.Face) (registry.State, bool) {
	vine, ok := g.table.Find("minecraft:vine")
	return g.table.Put(vine, block.SideProperty(side), true), ok
}

// fromBelow sorts blocks from the lowest up and from south to north, which is close to the order in which the game hangs vines on them.
func (g *growth) fromBelow(list []blocks.Change) []blocks.Change {
	slices.SortStableFunc(list, func(a, b blocks.Change) int { return cmp.Or(lower(a, b), int(b.Pos.Z-a.Pos.Z)) })
	return list
}

func (g *growth) climbTrunk() {
	for _, c := range g.fromBelow(g.logs()) {
		for _, side := range block.Sides {
			p := block.Next(c.Pos, side)
			if s, ok := g.vineAt(block.Opposite(side)); ok && g.rand.IntN(3) > 0 && g.isAir(p) {
				g.put(p, s)
			}
		}
	}
}

func (g *growth) hangCocoa(share float64) {
	cocoa, ok := g.table.Find("minecraft:cocoa")
	if !ok || !g.chance(share) {
		return
	}
	for _, c := range g.logs() {
		if c.Pos.Y-g.lowest() > cocoaHigh {
			continue
		}
		for _, side := range block.Sides {
			if p := block.Next(c.Pos, side); g.rand.IntN(4) == 0 && g.isAir(p) {
				g.put(p, g.table.With(g.table.Turn(cocoa, block.Opposite(side)), block.Age, g.rand.IntN(3)))
			}
		}
	}
}

// cover turns the soil around each foot of the trunk into another one: in four patches beside it and in some farther away.
func (g *growth) cover(ground registry.State) {
	for x := range g.width() {
		for z := range g.width() {
			foot := block.Add(g.at, x, 0, z)
			for _, at := range [][2]int32{{-1, -1}, {2, -1}, {-1, 2}, {2, 2}} {
				g.patch(block.Add(foot, at[0], 0, at[1]), ground)
			}
			for range podzolTries {
				dx, dz := g.rand.Int32N(8)-3, g.rand.Int32N(8)-3
				if dx == -3 || dx == 4 || dz == -3 || dz == 4 {
					g.patch(block.Add(foot, dx, 0, dz), ground)
				}
			}
		}
	}
}

// patch covers five by five blocks without the corners.
func (g *growth) patch(at geom.BlockPos, ground registry.State) {
	for x := int32(-2); x <= 2; x++ {
		for z := int32(-2); z <= 2; z++ {
			for y := int32(1); y >= -4 && x*x+z*z < 8; y-- {
				p := block.Add(at, x, y, z)
				s, ok := g.state(p)
				if ok && g.table.In(s, g.litter) {
					g.replace(p, g.table.Copy(s, ground))
					break
				}
				if !ok || y < -1 && !g.table.Any(s, registry.Air) { // higher up nothing is in the way
					break
				}
			}
		}
	}
}

// hangFruit lets something hang below some of the leaves, never two of them close to each other.
func (g *growth) hangFruit(fruit registry.State, share float64, room, apart int32) {
	var hung []geom.BlockPos
leaves:
	for _, c := range g.crownOf() {
		if !g.chance(share) {
			continue
		}
		p := block.Next(c.Pos, geom.Down)
		for i := range room {
			if !g.isAir(block.Far(p, geom.Down, i)) {
				continue leaves
			}
		}
		for _, o := range hung {
			if o.Y == p.Y && max(o.X-p.X, p.X-o.X, o.Z-p.Z, p.Z-o.Z) <= apart {
				continue leaves
			}
		}
		hung = append(hung, p)
		if g.table.Has(fruit, block.Hanging) {
			fruit = g.table.Put(fruit, block.Hanging, true)
		}
		g.put(p, g.table.With(fruit, block.Age, g.rand.IntN(5)))
	}
}

// lowest is the height at which the trunk begins. Soil that the tree has turned into dirt belongs to it.
func (g *growth) lowest() int32 {
	low := g.at.Y
	if g.rooted {
		low--
	}
	return low
}

// hangNest hangs a nest beside a log right below the crown. It needs air there and in front of it.
func (g *growth) hangNest(nest registry.State, share float64) {
	crown := g.crownOf()
	if len(crown) == 0 || !g.chance(share) {
		return
	}
	high := slices.MinFunc(crown, lower).Pos.Y - 1
	high = max(high, g.lowest()+1)
	var free []geom.BlockPos
	for _, c := range g.logs() {
		for _, side := range block.Sides {
			if p := block.Next(c.Pos, side); p.Y == high && g.isAir(p) && g.isAir(block.Next(p, geom.South)) {
				free = append(free, p)
			}
		}
	}
	if len(free) > 0 {
		g.put(free[g.rand.IntN(len(free))], nest)
	}
}

func lower(a, b blocks.Change) int { return int(a.Pos.Y - b.Pos.Y) }

// hangShelves lets mushrooms grow at two neighbouring sides of the lowest logs, never two of them right above each other.
func (g *growth) hangShelves(shelf registry.State, share float64) {
	if !g.chance(share) {
		return
	}
	first := block.Sides[g.rand.IntN(4)]
	logs := g.logs()
	slices.SortStableFunc(logs, lower)
	for _, c := range logs {
		if high := c.Pos.Y - g.lowest(); high < 1 || high > shelvesHigh {
			continue
		}
		for _, side := range [...]geom.Face{first, block.Right(first)} {
			p := block.Next(c.Pos, side)
			if below, _ := g.state(block.Next(p, geom.Down)); g.chance(shelvesShare) && g.givesWay(p) && g.table.Block(below) != g.table.Block(shelf) {
				g.put(p, g.table.With(g.table.Turn(shelf, side), block.Age, g.rand.IntN(2)))
				break
			}
		}
	}
}

// givesWay reports whether something may take the place of air, plants or lava, but not of water.
func (g *growth) givesWay(p geom.BlockPos) bool {
	s, ok := g.state(p)
	water, _ := g.table.Find("minecraft:water")
	return ok && g.table.Any(s, registry.Air|registry.Replaceable) && g.table.Block(s) != g.table.Block(water)
}

// stilts are the roots on which a mangrove stands above the ground.
type stilts struct {
	lift        number // of the trunk
	root, muddy registry.State
	carpet      registry.State
	carpets     float64
	through     block.Set // what roots grow through
	mud         block.Set
	longest     int32
	widest      int32
	skew        float64
}

func (f *Flora) stiltsOf(v any) *stilts {
	kind, c := about(v)
	how, _ := c["mangrove_root_placement"].(node)
	root := f.provider(c["root_provider"])
	if kind != "mangrove_root_placer" || how == nil || len(root) == 0 {
		return nil
	}
	x := &stilts{
		lift: numberOf(c["trunk_offset_y"], 1), root: root[0], muddy: root[0], through: f.setOf(how["can_grow_through"]), mud: f.setOf(how["muddy_roots_in"]),
		longest: min(whole(how["max_root_length"], 15), 32), widest: min(whole(how["max_root_width"], 8), 16), skew: real(how["random_skew_chance"]),
	}
	if muddy := f.provider(how["muddy_roots_provider"]); len(muddy) > 0 {
		x.muddy = muddy[0]
	}
	if above, ok := c["above_root_placement"].(node); ok {
		if carpet := f.provider(above["above_root_provider"]); len(carpet) > 0 {
			x.carpet, x.carpets = carpet[0], real(above["above_root_placement_chance"])
		}
	}
	if x.through == nil || x.mud == nil {
		return nil
	}
	return x
}

// stand lets roots grow from the foot of the raised trunk to the ground on all sides and returns their places.
func (g *growth) stand(x *stilts, lift int32) ([]geom.BlockPos, bool) {
	passes := func(p geom.BlockPos) bool {
		s, ok := g.get(p)
		return ok && (g.fits(p) || g.table.In(s, x.through) || g.table.Liquid(s) == block.Water)
	}
	places := []geom.BlockPos{block.Next(g.at, geom.Down)}
	for i := range lift {
		if !passes(block.Far(g.at, geom.Down, i+1)) {
			return nil, false
		}
	}
	for _, side := range block.Sides {
		if p := block.Next(g.at, side); passes(p) {
			way, ok := g.root(x, []geom.BlockPos{p}, 1, p, side, passes)
			if !ok {
				return nil, false
			}
			places = append(places, way...)
		}
	}
	for _, p := range places {
		if there, _ := g.get(p); g.table.In(there, x.mud) {
			g.put(p, x.muddy)
		} else {
			g.put(p, g.soaked(p, x.root))
		}
	}
	return places, true
}

// carpets lie on some of the roots.
func (g *growth) carpets(x *stilts, roots []geom.BlockPos) {
	for _, p := range roots {
		if up := block.Next(p, geom.Up); x.carpet != block.Air && g.chance(x.carpets) && g.isAir(up) {
			g.put(up, x.carpet)
		}
	}
}

// root adds the way of a root from p, after some steps, to the ground. Near the trunk it goes sideways as often as down, then it only
// parts at times. It fails when the way is too long.
func (g *growth) root(x *stilts, way []geom.BlockPos, steps int32, p geom.BlockPos, side geom.Face, passes func(geom.BlockPos) bool) ([]geom.BlockPos, bool) {
	down, aside := block.Next(p, geom.Down), block.Next(p, side)
	next, far := []geom.BlockPos{down}, max(p.X-g.at.X, g.at.X-p.X, p.Z-g.at.Z, g.at.Z-p.Z)+g.at.Y-p.Y
	switch skewed := g.chance(x.skew); {
	case far > x.widest:
	case far > x.widest-3:
		if skewed {
			next = append(next, block.Next(aside, geom.Down))
		}
	case !skewed && g.rand.IntN(2) == 0:
		next[0] = aside
	}
	for _, q := range next {
		if !passes(q) {
			continue
		}
		if steps >= x.longest || int32(len(way)) > x.longest {
			return nil, false
		}
		var ok bool
		if way, ok = g.root(x, append(way, q), steps+1, q, side, passes); !ok {
			return nil, false
		}
	}
	return way, true
}
