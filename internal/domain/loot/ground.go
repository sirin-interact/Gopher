package loot

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Roomy is a World that knows where beings stand in the way of blocks.
type Roomy interface{ Unobstructed(geom.BlockPos) bool }

// Ground is what an enchantment puts in the place of blocks.
type Ground struct {
	Offset geom.BlockPos
	Disk   bool    // all blocks within Radius, else a single one
	Radius int32   // blocks
	Height int32   // 1 or more for a single layer, and each step below 1 adds one underneath
	Event  key.Key // that sculk hears, may be empty

	becomes stateSource
	fits    groundTest // nil for everywhere
}

type groundTest func(w World, at geom.BlockPos) bool

// At returns what becomes of a block at a place. It is false when that stays as it is.
func (g *Ground) At(r enchant.Rand, w World, at geom.BlockPos) (registry.State, bool) {
	old, ok := w.Block(at)
	if !ok || g.fits != nil && !g.fits(w, at) {
		return 0, false
	}
	now, ok := g.becomes(r, w, at)
	return now, ok && now != old
}

func readSpot(n datafile.Node) (p geom.BlockPos) {
	if list := n.List(); n.Present() && len(list) == 3 {
		p = geom.BlockPos{X: list[0].Int(), Y: list[1].Int(), Z: list[2].Int()}
	} else if n.Present() {
		n.Failf("want three numbers")
	}
	return p
}

// oneState reads the state of a block, which may be just the name of that block.
func (p *parser) oneState(n datafile.Node) registry.State {
	d, name, more := p.items.Data, n, datafile.Node{}
	if !n.IsText() {
		name, more = n.Field("id", "Name"), n.Field("properties", "Properties")
	}
	id := d.ID("minecraft:block", name.Key())
	if id == registry.None {
		name.Failf("unknown block")
		return 0
	}
	b := &d.Blocks[id]
	return p.withProperties(b, b.Default, more)
}

func (p *parser) withProperties(b *registry.Block, s registry.State, n datafile.Node) registry.State {
	if !n.Present() {
		return s
	}
	names, values := n.Fields()
	for i, name := range names {
		now, ok := b.With(s, name, values[i].Text())
		if !ok {
			values[i].Failf("unknown property")
		}
		s = now
	}
	return s
}

func (p *parser) ground(n datafile.Node, kind string) (func(level int32) *Ground, bool) {
	g := Ground{Offset: readSpot(n.Field("offset"))}
	if event := n.Field("trigger_game_event"); event.Present() {
		g.Event = event.Key()
	}
	if test := n.Field("predicate"); test.Present() {
		g.fits = p.groundTest(test)
	}
	if kind == "minecraft:set_block_properties" {
		type property struct{ name, value string }
		var set []property
		names, values := n.Field("properties").Fields()
		for i, name := range names {
			set = append(set, property{name, values[i].Text()})
		}
		d := p.items.Data
		g.becomes = func(_ enchant.Rand, w World, at geom.BlockPos) (registry.State, bool) {
			s, ok := w.Block(at)
			for _, x := range set {
				s, _ = d.BlockOf(s).With(s, x.name, x.value)
			}
			return s, ok
		}
	} else {
		g.becomes = p.states(n.Field("block_state"))
	}
	radius, height := func(int32) float32 { return 0 }, func(int32) float32 { return 0 }
	if g.Disk = kind == "minecraft:replace_disk"; g.Disk {
		radius, height = readLevelValue(n.Field("radius")), readLevelValue(n.Field("height"))
	}
	return func(level int32) *Ground {
		x := g
		x.Radius, x.Height = min(int32(radius(level)), widestDisk), max(int32(height(level)), -widestDisk)
		return &x
	}, n.Err() == nil
}

const widestDisk = 16 // blocks

func (p *parser) groundTest(n datafile.Node) groundTest {
	kind := n.Field("type").Name()
	if p.items.Data.Version.Protocol < newTests[kind] {
		kind = "" // as one that nobody knows
	}
	offset := readSpot(n.Field("offset"))
	at := func(p geom.BlockPos) geom.BlockPos {
		return geom.BlockPos{X: p.X + offset.X, Y: p.Y + offset.Y, Z: p.Z + offset.Z}
	}
	of := func(test func(registry.State) bool) groundTest {
		return func(w World, p geom.BlockPos) bool { s, ok := w.Block(at(p)); return ok && test(s) }
	}
	d := p.items.Data
	marked := func(flag registry.StateFlag) groundTest {
		return of(func(s registry.State) bool { return d.States[s].Flags&flag != 0 })
	}
	parts := func() (list []groundTest) {
		for _, one := range n.Field("predicates").List() {
			list = append(list, p.groundTest(one))
		}
		return list
	}
	switch kind {
	case "minecraft:true":
		return func(World, geom.BlockPos) bool { return true }
	case "minecraft:all_of":
		list := parts()
		return func(w World, p geom.BlockPos) bool {
			return !slices.ContainsFunc(list, func(t groundTest) bool { return !t(w, p) })
		}
	case "minecraft:any_of":
		list := parts()
		return func(w World, p geom.BlockPos) bool {
			return slices.ContainsFunc(list, func(t groundTest) bool { return t(w, p) })
		}
	case "minecraft:not":
		inner := p.groundTest(n.Field("predicate"))
		return func(w World, p geom.BlockPos) bool { return !inner(w, p) }
	case "minecraft:matching_blocks":
		ids := n.Field("blocks").Set(p.items, "minecraft:block")
		return of(func(s registry.State) bool { return has(ids, d.States[s].Block) })
	case "minecraft:matching_block_tag":
		tag := n.Field("tag").Key()
		return of(func(s registry.State) bool { return d.Tagged("minecraft:block", tag, d.States[s].Block) })
	case "minecraft:matching_fluids":
		ids := n.Field("fluids").Set(p.items, "minecraft:fluid")
		fits := p.fluidState(n.Field("state"))
		return of(func(s registry.State) bool {
			f := &d.Fluids[d.States[s].Fluid]
			return has(ids, f.Fluid) && fits(f)
		})
	case "minecraft:solid":
		return marked(registry.Solid)
	case "minecraft:replaceable":
		return marked(registry.Replaceable)
	case "minecraft:unobstructed":
		return func(w World, p geom.BlockPos) bool { r, ok := w.(Roomy); return !ok || r.Unobstructed(at(p)) }
	case "minecraft:has_sturdy_face":
		side := 3 * uint(sideNamed(n.Field("direction")))
		return of(func(s registry.State) bool { return d.States[s].Sturdy>>side&1 != 0 })
	case "minecraft:would_survive":
		s := p.oneState(n.Field("state"))
		return func(w World, p geom.BlockPos) bool { f, ok := w.(Fertile); return ok && f.Stands(at(p), s) }
	case "minecraft:matching_biomes":
		ids := n.Field("biomes").Set(p.items, "minecraft:worldgen/biome")
		return func(w World, p geom.BlockPos) bool { return has(ids, w.Biome(p)) }
	case "minecraft:volume_match":
		return p.volumeTest(n)
	case "minecraft:inside_world_bounds", "minecraft:height_range", "minecraft:below_heightmap":
		test := p.heightTest(n, kind)
		return func(w World, p geom.BlockPos) bool { b, ok := w.(Bounded); return ok && test(b, at(p)) }
	default:
		n.Failf("unknown condition for a block %q", n.Field("type").Name())
		return func(World, geom.BlockPos) bool { return false }
	}
}
