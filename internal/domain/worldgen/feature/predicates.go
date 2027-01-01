package feature

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const fluids key.Key = "minecraft:fluid"

// predicate asks about a place. It never changes anything and draws no numbers, so the order of questions does not matter.
type predicate interface {
	test(a *Area, x, y, z int32) bool
}

// The predicates. Whatever depends on the state of one block alone becomes a set while it is read, also not, all_of and any_of of such.
type (
	always bool
	// is holds where the state some steps away is in a set.
	is struct {
		in         *Set
		dx, dy, dz int32
		picky      bool // tells kinds of air apart
	}
	not   struct{ p predicate }
	allOf []predicate
	anyOf []predicate
	// moved asks a predicate about another place.
	moved struct {
		p          predicate
		dx, dy, dz int32
	}
	inWorld     struct{}
	heightRange struct{ low, high anchor }
	belowMap    struct{ kind int }
	volumeMatch struct {
		p         predicate
		low, high [3]int32
	}
	wouldSurvive struct{ s State }
)

func (p always) test(*Area, int32, int32, int32) bool { return bool(p) }

func (p *is) test(a *Area, x, y, z int32) bool {
	x, y, z = x+p.dx, y+p.dy, z+p.dz
	s := a.Get(x, y, z)
	if p.picky {
		s = a.seen(s, x, y, z)
	}
	return p.in.Has(s)
}

func (p *not) test(a *Area, x, y, z int32) bool { return !p.p.test(a, x, y, z) }

func (l allOf) test(a *Area, x, y, z int32) bool {
	for _, p := range l {
		if !p.test(a, x, y, z) {
			return false
		}
	}
	return true
}

func (l anyOf) test(a *Area, x, y, z int32) bool {
	for _, p := range l {
		if p.test(a, x, y, z) {
			return true
		}
	}
	return false
}

func (p *moved) test(a *Area, x, y, z int32) bool { return p.p.test(a, x+p.dx, y+p.dy, z+p.dz) }

func (inWorld) test(a *Area, _, y, _ int32) bool {
	is := y >= a.Bottom && y < a.Top
	a.Beyond = a.Beyond || !is
	return is
}

func (p *heightRange) test(a *Area, _, y, _ int32) bool { return y >= p.low.in(a) && y <= p.high.in(a) }

func (p belowMap) test(a *Area, x, y, z int32) bool { return y < a.Height(p.kind, x, z) }

func (p *volumeMatch) test(a *Area, x, y, z int32) bool {
	for v := y + p.low[1]; v <= y+p.high[1]; v++ {
		for w := z + p.low[2]; w <= z+p.high[2]; w++ {
			for u := x + p.low[0]; u <= x+p.high[0]; u++ {
				if !p.p.test(a, u, v, w) {
					return false
				}
			}
		}
	}
	return true
}

func (p wouldSurvive) test(a *Area, x, y, z int32) bool { return a.survives(p.s, x, y, z) }

// is asks whether the state some steps away is in a set.
func (b *Book) is(in *Set, dx, dy, dz int32) *is { return &is{in, dx, dy, dz, b.picky(in)} }

// predicate reads one.
func (b *Book) predicate(raw json.RawMessage) (predicate, error) {
	var yes bool
	if json.Unmarshal(raw, &yes) == nil {
		return always(yes), nil
	}
	o := open(raw, "type")
	var p predicate
	switch o.kind {
	case "true":
		p = always(true)
	case "not":
		p = b.not(b.predicateOf(o, "predicate", nil))
	case "all_of":
		p = b.join(b.predicates(o), true)
	case "any_of":
		p = b.join(b.predicates(o), false)
	case "matching_blocks":
		p = b.is(b.named(o, "blocks"), 0, 0, 0)
	case "matching_block_tag":
		p = b.is(b.Tag(key.Key(o.text("tag"))), 0, 0, 0)
	case "matching_fluids":
		p = b.is(b.fluidsOf(o), 0, 0, 0)
	case "has_sturdy_face":
		side := slices.Index([]string{"down", "up", "north", "south", "west", "east"}, o.text("direction"))
		if side < 0 {
			o.fail(fmt.Errorf("has_sturdy_face: no such direction"))
			side = 0
		}
		p = b.is(b.Where(func(s *registry.StateInfo) bool { return s.Sturdy>>(3*side)&1 != 0 }), 0, 0, 0)
	case "solid":
		p = b.is(b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Solid != 0 }), 0, 0, 0)
	case "replaceable":
		p = b.is(b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Replaceable != 0 }), 0, 0, 0)
	case "inside_world_bounds":
		p = inWorld{}
	case "height_range":
		p = &heightRange{o.anchor("min_inclusive"), o.anchor("max_inclusive")}
	case "below_heightmap":
		p = belowMap{o.heightMap("heightmap")}
	case "volume_match":
		p = &volumeMatch{b.predicateOf(o, "match", nil), o.place("min"), o.place("max")}
	case "would_survive":
		p = wouldSurvive{b.stateOf(o, "state")}
	default:
		return nil, o.unknown("predicate")
	}
	if d := o.place("offset", [3]int32{}); d != [3]int32{} {
		if one, ok := p.(*is); ok {
			one.dx, one.dy, one.dz = d[0], d[1], d[2]
		} else {
			p = &moved{p, d[0], d[1], d[2]}
		}
	}
	return p, o.end()
}

// predicateOf takes a field. A missing one is usual, or a mistake if that is nil.
func (b *Book) predicateOf(o *object, name string, usual predicate) predicate {
	if usual != nil && !o.has(name) {
		return usual
	}
	raw := o.raw(name)
	if o.err != nil {
		return always(false)
	}
	p, err := b.predicate(raw)
	o.fail(err)
	return p
}

func (b *Book) predicates(o *object) (l []predicate) {
	for _, raw := range o.list("predicates") {
		p, err := b.predicate(raw)
		o.fail(err)
		l = append(l, p)
	}
	return l
}

func (b *Book) not(p predicate) predicate {
	switch p := p.(type) {
	case always:
		return !p
	case *not:
		return p.p
	case *is:
		return b.is(b.merge(p.in, p.in, func(a, _ uint64) uint64 { return ^a }), p.dx, p.dy, p.dz)
	}
	return &not{p}
}

// join makes one of all or of any. Questions about the same block become one.
func (b *Book) join(l []predicate, every bool) predicate {
	var out []predicate
	var add func(l []predicate) (settled bool)
	add = func(l []predicate) bool {
	next:
		for _, p := range l {
			switch p := p.(type) {
			case always:
				if bool(p) != every {
					return true
				}
				continue
			case allOf:
				if every {
					if add(p) {
						return true
					}
					continue
				}
			case anyOf:
				if !every {
					if add(p) {
						return true
					}
					continue
				}
			case *is:
				for i, q := range out {
					if q, ok := q.(*is); ok && q.dx == p.dx && q.dy == p.dy && q.dz == p.dz {
						out[i] = b.is(b.merge(q.in, p.in, func(a, b uint64) uint64 {
							if every {
								return a & b
							}
							return a | b
						}), p.dx, p.dy, p.dz)
						continue next
					}
				}
			}
			out = append(out, p)
		}
		return false
	}
	switch settled := add(l); {
	case settled:
		return always(!every)
	case len(out) == 0:
		return always(every)
	case len(out) == 1:
		return out[0]
	case every:
		return allOf(out)
	}
	return anyOf(out)
}

// merge makes a set of two others.
func (f *Facts) merge(p, q *Set, how func(a, b uint64) uint64) *Set {
	s := &Set{make([]uint64, len(p.words))}
	for i := range s.words {
		s.words[i] = how(p.words[i], q.words[i])
	}
	return f.one(s)
}

// Where returns the states that something holds for.
func (f *Facts) Where(holds func(s *registry.StateInfo) bool) *Set {
	s := f.empty()
	for i := range f.Data.States {
		if holds(&f.Data.States[i]) {
			s.words[i>>6] |= 1 << (i & 63)
		}
	}
	return f.one(s)
}

// Only returns a set of one state.
func (f *Facts) Only(b State) *Set {
	s := f.empty()
	s.words[b>>6] |= 1 << (b & 63)
	return f.one(s)
}

// named takes a field with a block, a list of blocks or a tag.
func (b *Book) named(o *object, name string) *Set {
	s, err := b.Named(o.names(name)...)
	if o.fail(err); err != nil {
		return b.Blocks(nil)
	}
	return s
}

// fluidsOf takes the fluids of matching_fluids.
func (b *Book) fluidsOf(o *object) *Set {
	wanted := map[registry.ID]bool{}
	for _, n := range o.names("fluids") {
		if strings.HasPrefix(n, "#") {
			for _, id := range b.Data.TagsOf(fluids)[key.Key(n[1:])] {
				wanted[id] = true
			}
			continue
		}
		id := b.Data.ID(fluids, key.Key(n))
		if id == registry.None {
			o.fail(fmt.Errorf("unknown fluid %q", n))
		}
		wanted[id] = true
	}
	source, asked := false, false
	if o.has("state") {
		s := open(o.raw("state"), "")
		if asked = s.has("source"); asked {
			source = s.text("source") == "true"
		}
		o.fail(s.end())
	}
	return b.Where(func(s *registry.StateInfo) bool {
		f := &b.Data.Fluids[s.Fluid]
		return wanted[f.Fluid] && (!asked || f.Source == source)
	})
}

// state reads a block state: the name of a block with its usual state, or an object with some properties.
func (b *Book) state(raw json.RawMessage) (State, error) {
	if id, ok := name(raw); ok {
		return b.Parse(id)
	}
	o := open(raw, "")
	id, list := o.text("id"), []string(nil)
	if o.has("properties") {
		var properties map[string]string
		o.fail(json.Unmarshal(o.raw("properties"), &properties))
		for k, v := range properties {
			list = append(list, k+"="+v)
		}
	}
	if err := o.end(); err != nil {
		return 0, err
	}
	if slices.Sort(list); len(list) > 0 {
		id += "[" + strings.Join(list, ",") + "]"
	}
	return b.Parse(id)
}

// stateOf takes a field with a block state.
func (b *Book) stateOf(o *object, name string) State {
	raw := o.raw(name)
	if o.err != nil {
		return b.Air
	}
	s, err := b.state(raw)
	o.fail(err)
	return s
}

// heightMap takes a field with the name of a height map.
func (o *object) heightMap(name string) int {
	kind := slices.Index([]string{"WORLD_SURFACE_WG", "WORLD_SURFACE", "OCEAN_FLOOR_WG", "OCEAN_FLOOR", "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES"}, o.text(name))
	if kind < 0 {
		o.fail(fmt.Errorf("%w: the height map of %s", ErrUnsupported, o.kind))
		return 0
	}
	return kind
}
