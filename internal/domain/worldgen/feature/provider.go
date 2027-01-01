package feature

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// provider says which block a feature puts at a place. It may know of none.
type provider interface {
	at(a *Area, r random.Source, x, y, z int32) (State, bool)
}

type (
	// numbered is a block of which one property is a random number.
	numbered struct {
		source provider
		values ints
		of     [][]State // by the number, which begins with least, and by the state of the source, which begins with first
		least  int32
		first  State
	}
	// single is one state.
	single State
	// mixed draws one of several.
	mixed struct{ weighted[provider] }
	// even draws one of some states, all as likely (measured with 400 corals: a tag is counted in the order of its file).
	even []State
	// turned is a provider whose states all look to one side.
	turned struct {
		source provider
		to     []State // by state
	}
	// ruled takes the first state whose rule holds.
	ruled struct {
		rules    []ruledEntry
		fallback provider // or nil
	}
	ruledEntry struct {
		holds predicate
		then  provider
	}
)

func (s single) at(*Area, random.Source, int32, int32, int32) (State, bool) { return State(s), true }

func (s *mixed) at(a *Area, r random.Source, x, y, z int32) (State, bool) {
	return s.entries[s.pick(r)].data.at(a, r, x, y, z)
}

func (s even) at(_ *Area, r random.Source, _, _, _ int32) (State, bool) {
	return s[r.IntN(int32(len(s)))], true
}

func (t *turned) at(a *Area, r random.Source, x, y, z int32) (State, bool) {
	s, ok := t.source.at(a, r, x, y, z)
	return t.to[s], ok
}

func (n *numbered) at(a *Area, r random.Source, x, y, z int32) (State, bool) {
	s, ok := n.source.at(a, r, x, y, z)
	if !ok {
		return 0, false
	}
	return n.of[min(max(n.values.draw(r)-n.least, 0), int32(len(n.of)-1))][s-n.first], true
}

// statesOf lists what a provider may give, when it can be listed.
func statesOf(p provider) ([]State, bool) {
	switch p := p.(type) {
	case single:
		return []State{State(p)}, true
	case even:
		return p, true
	case *mixed:
		var all []State
		for i := range p.entries {
			l, ok := statesOf(p.entries[i].data)
			if !ok {
				return nil, false
			}
			all = append(all, l...)
		}
		return all, len(all) > 0
	}
	return nil, false
}

func (s *ruled) at(a *Area, r random.Source, x, y, z int32) (State, bool) {
	for i := range s.rules {
		if e := &s.rules[i]; e.holds.test(a, x, y, z) {
			return e.then.at(a, r, x, y, z)
		}
	}
	if s.fallback == nil {
		return 0, false
	}
	return s.fallback.at(a, r, x, y, z)
}

// provider reads one: a state, one of the types, or the name of a file with one or of a block. The file comes
// first: minecraft:mangrove_propagule is both.
func (b *Book) provider(raw json.RawMessage) (provider, error) {
	if id, ok := name(raw); ok {
		if file, err := b.files.JSON("block_state_provider", id); err == nil {
			return b.provider(file)
		}
		s, err := b.Parse(id)
		return single(s), err
	}
	var is struct{ Type string }
	if json.Unmarshal(raw, &is) == nil && is.Type == "" {
		s, err := b.state(raw)
		return single(s), err
	}
	o := open(raw, "type")
	switch o.kind {
	case "weighted":
		m := &mixed{}
		for _, raw := range o.list("entries") {
			e := open(raw, "")
			p, err := b.provider(e.raw("data"))
			e.fail(err)
			m.entries = append(m.entries, entry[provider]{data: p, weight: e.integer("weight", 1)})
			if m.entries[len(m.entries)-1].weight < 0 {
				o.fail(weights(o))
			}
			m.sum += m.entries[len(m.entries)-1].weight
			o.fail(e.end())
		}
		if len(m.entries) == 0 || m.sum <= 0 {
			o.fail(weights(o))
		}
		return m, o.end()
	case "rule_based":
		s := &ruled{}
		if o.has("fallback") {
			s.fallback = b.providerOf(o, "fallback")
		}
		for _, raw := range o.list("rules") {
			e := open(raw, "")
			s.rules = append(s.rules, ruledEntry{b.predicateOf(e, "if_true", nil), b.providerOf(e, "then")})
			o.fail(e.end())
		}
		return s, o.end()
	case "random_block":
		var l even
		for _, n := range o.names("blocks") {
			ids, err := b.idsOf(n)
			o.fail(err)
			for _, id := range ids {
				l = append(l, State(b.Data.Blocks[id].Default))
			}
		}
		if len(l) == 0 {
			o.fail(fmt.Errorf("random_block: no blocks to choose from"))
		}
		return l, o.end()
	case "rotated":
		if !o.has("direction") {
			return b.tumbled(o)
		}
		t := &turned{source: b.providerOf(o, "state"), to: make([]State, len(b.Data.States))}
		side := o.text("direction")
		all, ok := statesOf(t.source)
		if !ok {
			return nil, o.unknown("source of rotated")
		}
		for _, s := range all {
			if t.to[s] = b.With(s, "facing", side); b.Value(t.to[s], "facing") != side {
				return nil, fmt.Errorf("rotated: a block that does not look %s: %w", side, ErrUnsupported)
			}
		}
		return t, o.end()
	case "noise", "dual_noise", "noise_threshold":
		return b.flowers(o)
	case "randomized_int":
		n := &numbered{source: b.providerOf(o, "source"), values: o.ints("values")}
		property := o.text("property")
		if o.err != nil {
			return nil, o.err
		}
		all, ok := statesOf(n.source)
		if !ok {
			return nil, o.unknown("source of randomized_int")
		}
		n.first = all[0]
		for _, s := range all {
			n.first = min(n.first, s)
		}
		for v := range int32(32) {
			var l []State
			for _, one := range all {
				s := b.With(one, property, strconv.Itoa(int(v)))
				if b.Value(s, property) != strconv.Itoa(int(v)) {
					break
				}
				for len(l) <= int(one-n.first) {
					l = append(l, 0)
				}
				l[one-n.first] = s
			}
			if l == nil {
				continue
			}
			if n.of == nil {
				n.least = v
			}
			n.of = append(n.of, l)
		}
		if n.of == nil {
			return nil, fmt.Errorf("%s: the block has no number %s", o.kind, property)
		}
		return n, o.end()
	}
	return nil, o.unknown("provider of blocks")
}

// tumbled is a block that lies along an axis, which comes from one of the six directions: 5,182 bales of hay in piles (jig49.py).
type tumbled struct{ along []State }

// tumbled reads the provider rotated without a direction. Not measured: blocks that look to a side instead.
func (b *Book) tumbled(o *object) (provider, error) {
	source := b.providerOf(o, "state")
	if o.err != nil {
		return nil, o.end()
	}
	one, ok := source.(single)
	if !ok {
		return nil, o.unknown("source of rotated")
	}
	t := tumbled{}
	axes := []string{"y", "y", "z", "z", "x", "x"}
	if b.coded {
		axes = []string{"x", "y", "z"} // 259 of 259 blocks of hay in villages of 26.2 (ost_hay.py)
	}
	for _, axis := range axes {
		s := b.With(State(one), "axis", axis)
		if b.Value(s, "axis") != axis {
			return nil, fmt.Errorf("rotated: a block without an axis: %w", ErrUnsupported)
		}
		t.along = append(t.along, s)
	}
	return t, o.end()
}

func (t tumbled) at(_ *Area, r random.Source, _, _, _ int32) (State, bool) {
	return t.along[r.IntN(int32(len(t.along)))], true
}

// providerOf takes a field with a provider.
func (b *Book) providerOf(o *object, name string) provider {
	raw := o.raw(name)
	if o.err != nil {
		return nil
	}
	p, err := b.provider(raw)
	o.fail(err)
	return p
}
