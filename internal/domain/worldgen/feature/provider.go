package feature

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// provider says which block a feature puts at a place. It may know of none.
type provider interface {
	at(a *Area, r random.Source, x, y, z int32) (State, bool)
}

type (
	// single is one state.
	single State
	// mixed draws one of several.
	mixed struct{ weighted[provider] }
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

// provider reads one: a state, one of the types, or the name of a file with one. Names of blocks are no names of files.
func (b *Book) provider(raw json.RawMessage) (provider, error) {
	if id, ok := name(raw); ok {
		if s, err := b.Parse(id); err == nil {
			return single(s), nil
		}
		file, err := b.files.JSON("block_state_provider", id)
		if err != nil {
			return nil, err
		}
		return b.provider(file)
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
			m.sum += m.entries[len(m.entries)-1].weight
			o.fail(e.end())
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
	}
	return nil, o.unknown("provider of blocks")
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
