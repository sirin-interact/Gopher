package loot

import (
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// stateSource chooses the block that comes to a place. It is false when it has none for that place.
type stateSource func(r enchant.Rand, w World, at geom.BlockPos) (registry.State, bool)

const stateFolder = "worldgen/block_state_provider"

// shortNames is the first protocol in which choices have shorter names, may be written out as the block alone and are files of their own.
const shortNames = 777

// ruledStates is the first protocol in which enchantments may choose blocks by rules.
const ruledStates = 775

var longNames = map[string]string{
	"minecraft:simple_state_provider": "minecraft:simple", "minecraft:weighted_state_provider": "minecraft:weighted", "minecraft:rotated_block_provider": "minecraft:rotated",
	"minecraft:randomized_int_state_provider": "minecraft:randomized_int", "minecraft:rule_based_state_provider": "minecraft:rule_based",
	"minecraft:noise_provider": "minecraft:noise", "minecraft:dual_noise_provider": "minecraft:dual_noise", "minecraft:noise_threshold_provider": "minecraft:noise_threshold",
}

func always(s registry.State) stateSource {
	return func(enchant.Rand, World, geom.BlockPos) (registry.State, bool) { return s, true }
}

func nowhere(enchant.Rand, World, geom.BlockPos) (registry.State, bool) { return 0, false }

// states reads a block state provider, one written out as well as the name of a file. A broken one never has a block.
func (p *parser) states(n datafile.Node) stateSource {
	if from := p.choice(n); n.Err() == nil {
		return from
	}
	return nowhere
}

func (p *parser) choice(n datafile.Node) stateSource {
	old := p.items.Data.Version.Protocol < shortNames
	if n.IsText() && !old {
		from := stateSource(nowhere)
		p.include(stateFolder, n, func(p *parser, doc datafile.Node) { from = p.states(doc) })
		return from
	}
	if n.Field("id").Present() && !old {
		return always(p.oneState(n))
	}
	kind := n.Field("type").Name()
	if old {
		kind = longNames[kind]
	}
	if kind == "minecraft:rule_based" && p.items.Data.Version.Protocol < ruledStates {
		kind = ""
	}
	switch kind {
	case "minecraft:simple":
		return always(p.oneState(n.Field("state")))
	case "minecraft:copy_properties":
		return p.copied(p.oneState(n.Field("source")))
	case "minecraft:weighted":
		return p.weightedStates(n)
	case "minecraft:random_block":
		ids, blocks := n.Field("blocks").Set(p.items, "minecraft:block"), p.items.Data.Blocks
		return func(r enchant.Rand, _ World, _ geom.BlockPos) (registry.State, bool) {
			if len(ids) == 0 {
				return 0, false
			}
			return blocks[ids[r.IntN(len(ids))]].Default, true
		}
	case "minecraft:randomized_int":
		name, value := n.Field("property").Text(), p.rolled(n.Field("values"))
		return p.altered(n.Field("source"), func(r enchant.Rand, b *registry.Block, s registry.State) registry.State {
			s, _ = b.With(s, name, strconv.Itoa(int(value(r))))
			return s
		})
	case "minecraft:rotated":
		return p.rotated(n)
	case "minecraft:rule_based":
		return p.ruled(n)
	case "minecraft:noise", "minecraft:dual_noise", "minecraft:noise_threshold":
		return p.patched(n, kind)
	default:
		n.Failf("unknown choice of a block %q", n.Field("type").Name())
		return nowhere
	}
}

// copied gives a state the properties that it has in common with what is there.
func (p *parser) copied(to registry.State) stateSource {
	d := p.items.Data
	b := d.BlockOf(to)
	return func(_ enchant.Rand, w World, at geom.BlockPos) (registry.State, bool) {
		old, ok := w.Block(at)
		if !ok {
			return 0, false
		}
		now, was := to, d.BlockOf(old)
		for i := range was.Props {
			now, _ = b.With(now, was.Props[i].Name, was.Props[i].Values[was.Index(old, i)])
		}
		return now, true
	}
}

func (p *parser) weightedStates(n datafile.Node) stateSource {
	pick := byWeight(n, "entries", p.oneState)
	if pick == nil {
		return nowhere
	}
	return func(r enchant.Rand, _ World, _ geom.BlockPos) (registry.State, bool) { return pick(r), true }
}

// byWeight reads a list of things and their weights. It returns what draws one of them, or nil when none has a weight.
func byWeight[T any](n datafile.Node, field string, read func(datafile.Node) T) func(enchant.Rand) T {
	var list []T
	var weights []int
	total := 0
	for _, one := range n.Field(field).List() {
		weight := int(max(one.Field("weight").IntOr(1), 0))
		list, weights, total = append(list, read(one.Field("data"))), append(weights, weight), total+weight
	}
	if total == 0 {
		n.Failf("want something with a weight")
		return nil
	}
	return func(r enchant.Rand) T {
		i := 0
		for at := r.IntN(total); at >= weights[i]; i++ {
			at -= weights[i]
		}
		return list[i]
	}
}

// altered changes what another choice gives. When that has nothing, it changes the block that is there.
func (p *parser) altered(n datafile.Node, change func(enchant.Rand, *registry.Block, registry.State) registry.State) stateSource {
	from, d := p.states(n), p.items.Data
	return func(r enchant.Rand, w World, at geom.BlockPos) (registry.State, bool) {
		s, ok := from(r, w, at)
		if !ok {
			s, ok = w.Block(at)
		}
		if !ok {
			return 0, false
		}
		return change(r, d.BlockOf(s), s), true
	}
}

// axes are those of the directions in their order.
var axes, sides = [...]string{"y", "y", "z", "z", "x", "x"}, [...]string{"down", "up", "north", "south", "west", "east"}

func (p *parser) rotated(n datafile.Node) stateSource {
	fixed := -1
	if to := n.Field("direction"); to.Present() {
		fixed = sideNamed(to)
	}
	from := n.Field("state")
	if d := p.items.Data; d.Version.Protocol < shortNames { // where it turns nothing but an axis
		s := p.oneState(from)
		return func(r enchant.Rand, _ World, _ geom.BlockPos) (registry.State, bool) {
			s, _ := d.BlockOf(s).With(s, "axis", axes[r.IntN(len(axes))])
			return s, true
		}
	}
	return p.altered(from, func(r enchant.Rand, b *registry.Block, s registry.State) registry.State {
		side := fixed
		if side < 0 {
			side = r.IntN(len(sides))
		}
		s, _ = b.With(s, "axis", axes[side])
		s, _ = b.With(s, "facing", sides[side]) // one that the block does not know changes nothing
		return s
	})
}

// sideNamed returns the number of a direction, as in geom.Face.
func sideNamed(n datafile.Node) int {
	name := n.Text()
	for i, side := range sides {
		if side == name {
			return i
		}
	}
	n.Failf("unknown direction %q", name)
	return 0
}

func (p *parser) ruled(n datafile.Node) stateSource {
	type rule struct {
		when groundTest
		then stateSource
	}
	var rules []rule
	for _, one := range n.Field("rules").List() {
		rules = append(rules, rule{p.groundTest(one.Field("if_true")), p.states(one.Field("then"))})
	}
	var otherwise stateSource
	if last := n.Field("fallback"); last.Present() {
		otherwise = p.states(last)
	}
	return func(r enchant.Rand, w World, at geom.BlockPos) (registry.State, bool) {
		for i := range rules {
			if rules[i].when(w, at) {
				return rules[i].then(r, w, at)
			}
		}
		if otherwise == nil {
			return 0, false
		}
		return otherwise(r, w, at)
	}
}

// rolled reads a whole number in the form that the generation of worlds has for it.
func (p *parser) rolled(n datafile.Node) func(enchant.Rand) int32 {
	if n.IsNumber() {
		v := n.Int()
		return func(enchant.Rand) int32 { return v }
	}
	low, high := n.Field("min_inclusive"), n.Field("max_inclusive")
	kind := n.Field("type").Name()
	switch kind {
	case "minecraft:constant":
		return p.rolled(n.Field("value"))
	case "minecraft:trapezoid":
		low, high = n.Field("min"), n.Field("max")
	}
	if kind == "minecraft:weighted_list" {
		pick := byWeight(n, "distribution", p.rolled)
		if pick == nil {
			return func(enchant.Rand) int32 { return 0 }
		}
		return func(r enchant.Rand) int32 { return pick(r)(r) }
	}
	a, b := low.Int(), high.Int()
	if b < a {
		high.Failf("less than the minimum")
		b = a
	}
	size := int(b) - int(a) + 1
	switch kind {
	case "minecraft:uniform":
		return func(r enchant.Rand) int32 { return a + int32(r.IntN(size)) }
	case "minecraft:biased_to_bottom":
		return func(r enchant.Rand) int32 { return a + int32(r.IntN(r.IntN(size)+1)) }
	case "minecraft:very_biased_to_bottom":
		return func(r enchant.Rand) int32 { return a + int32(r.IntN(r.IntN(r.IntN(size)+1)+1)) }
	case "minecraft:trapezoid":
		slope := max(size-1-int(max(n.Field("plateau").IntOr(0), 0)), 0) / 2
		return func(r enchant.Rand) int32 { return a + int32(r.IntN(size-slope)+r.IntN(slope+1)) }
	case "minecraft:clamped":
		inner := p.rolled(n.Field("source"))
		return func(r enchant.Rand) int32 { return min(max(inner(r), a), b) }
	case "minecraft:clamped_normal":
		mean, spread := n.Field("mean").Float(), n.Field("deviation").Float()
		return func(r enchant.Rand) int32 { return min(max(clampInt(mean+spread*normal(r)), a), b) }
	default:
		n.Failf("unknown number %q", kind)
		return func(enchant.Rand) int32 { return 0 }
	}
}

// normal is a number of the normal distribution.
func normal(r enchant.Rand) float64 {
	return math.Sqrt(-2*math.Log(1-float64(r.Float32()))) * math.Cos(2*math.Pi*float64(r.Float32()))
}

// fractionOf reads a fraction in the form that sounds have for it.
func (p *parser) fractionOf(n datafile.Node) func(enchant.Rand) float32 {
	if n.IsNumber() {
		v := float32(n.Float())
		return func(enchant.Rand) float32 { return v }
	}
	of := func(name string) float32 { return float32(n.Field(name).Float()) }
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:constant":
		return p.fractionOf(n.Field("value"))
	case "minecraft:uniform":
		low, high := of("min_inclusive"), of("max_exclusive")
		return func(r enchant.Rand) float32 { return low + r.Float32()*(high-low) }
	case "minecraft:trapezoid":
		low, high, flat := of("min"), of("max"), of("plateau")
		slope := (high - low - flat) / 2
		return func(r enchant.Rand) float32 { return low + r.Float32()*(high-low-slope) + r.Float32()*slope }
	case "minecraft:clamped_normal":
		mean, spread, low, high := of("mean"), of("deviation"), of("min"), of("max")
		return func(r enchant.Rand) float32 { return min(max(mean+spread*float32(normal(r)), low), high) }
	default:
		n.Failf("unknown number %q", kind)
		return func(enchant.Rand) float32 { return 1 }
	}
}
