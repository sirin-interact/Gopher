package feature

import (
	"encoding/json"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// rule decides whether a state may be replaced, for ores. Unlike a predicate it may draw numbers, so the order of questions matters.
type rule interface {
	matches(a *Area, s State, y int32, r random.Source) bool
}

type (
	// stateRule holds for the states of a set. Most rules are nothing else.
	stateRule struct{ in *Set }
	// chanceRule holds for some of the states of a set. It draws only for those.
	chanceRule struct {
		in     *Set
		chance float32
	}
	heightRule struct{ low, high anchor }
	allRules   []rule
	anyRule    []rule
	notRule    struct{ rule }
)

func (r stateRule) matches(_ *Area, s State, _ int32, _ random.Source) bool { return r.in.Has(s) }

func (r *chanceRule) matches(_ *Area, s State, _ int32, d random.Source) bool {
	return r.in.Has(s) && d.Float() < r.chance
}

func (r *heightRule) matches(a *Area, _ State, y int32, _ random.Source) bool {
	return y >= r.low.in(a) && y <= r.high.in(a)
}

func (l allRules) matches(a *Area, s State, y int32, d random.Source) bool {
	for _, r := range l {
		if !r.matches(a, s, y, d) {
			return false
		}
	}
	return true
}

func (l anyRule) matches(a *Area, s State, y int32, d random.Source) bool {
	for _, r := range l {
		if r.matches(a, s, y, d) {
			return true
		}
	}
	return false
}

func (r notRule) matches(a *Area, s State, y int32, d random.Source) bool {
	return !r.rule.matches(a, s, y, d)
}

// tellsAirs reports whether the answer of a rule may be another one for another kind of air.
func (b *Book) tellsAirs(r rule) bool {
	switch r := r.(type) {
	case stateRule:
		return b.picky(r.in)
	case *chanceRule:
		return b.picky(r.in)
	case allRules:
		return slices.ContainsFunc(r, b.tellsAirs)
	case anyRule:
		return slices.ContainsFunc(r, b.tellsAirs)
	case notRule:
		return b.tellsAirs(r.rule)
	}
	return false
}

// rule reads one.
func (b *Book) rule(raw json.RawMessage) (rule, error) {
	o := open(raw, "predicate_type")
	var r rule
	switch o.kind {
	case "always_true":
		s := b.Blocks(nil)
		r = stateRule{b.merge(s, s, func(uint64, uint64) uint64 { return ^uint64(0) })}
	case "block_match":
		r = stateRule{b.named(o, "block")}
	case "tag_match":
		r = stateRule{b.Tag(key.Key(o.text("tag")))}
	case "blockstate_match":
		r = stateRule{b.Only(b.stateOf(o, "block_state"))}
	case "random_block_match":
		r = &chanceRule{b.named(o, "block"), float32(o.number("probability"))}
	case "random_blockstate_match":
		r = &chanceRule{b.Only(b.stateOf(o, "block_state")), float32(o.number("probability"))}
	case "height_match":
		r = &heightRule{o.anchor("min_inclusive"), o.anchor("max_inclusive")}
	case "all_of":
		r = allRules(b.rules(o))
	case "any_of":
		r = anyRule(b.rules(o))
	case "not":
		inner := b.ruleOf(o, "rule")
		if s, ok := inner.(stateRule); ok {
			r = stateRule{b.merge(s.in, s.in, func(a, _ uint64) uint64 { return ^a })}
		} else {
			r = notRule{inner}
		}
	default:
		return nil, o.unknown("rule")
	}
	return r, o.end()
}

func (b *Book) rules(o *object) (l []rule) {
	for _, raw := range o.list("rules") {
		r, err := b.rule(raw)
		o.fail(err)
		l = append(l, r)
	}
	return l
}

// ruleOf takes a field with a rule.
func (b *Book) ruleOf(o *object, name string) rule {
	raw := o.raw(name)
	if o.err != nil {
		return stateRule{b.Blocks(nil)}
	}
	r, err := b.rule(raw)
	o.fail(err)
	return r
}

// Rule decides about the blocks of structures.
type Rule struct{ of rule }

// Matches asks about a state.
func (r Rule) Matches(a *Area, s State, y int32, d random.Source) bool {
	return r.of.matches(a, s, y, d)
}

// Rule reads a rule for others.
func (b *Book) Rule(raw json.RawMessage) (Rule, error) {
	r, err := b.rule(raw)
	return Rule{r}, err
}

// State reads a block state for others.
func (b *Book) State(raw json.RawMessage) (State, error) { return b.state(raw) }

// Named takes a name, a tag or a list of them for others.
func (b *Book) NamedIn(raw json.RawMessage) (*Set, error) {
	o := &object{fields: map[string]json.RawMessage{"blocks": raw}}
	s := b.named(o, "blocks")
	return s, o.err
}

// Matching holds for the states of a set, or for some of them.
func Matching(in *Set, chance float32) Rule {
	if chance >= 1 {
		return Rule{stateRule{in}}
	}
	return Rule{&chanceRule{in, chance}}
}

// Anything holds always.
func Anything(f *Facts) Rule {
	s := f.Blocks(nil)
	return Rule{stateRule{f.merge(s, s, func(uint64, uint64) uint64 { return ^uint64(0) })}}
}

// Within returns the states that a rule may hold for. It takes no random number for others.
func (b *Book) Within(r Rule) *Set {
	switch of := r.of.(type) {
	case stateRule:
		return of.in
	case *chanceRule:
		return of.in
	}
	return b.Blocks(nil).not()
}

// Always reports whether a rule holds for every state, without a random number.
func (b *Book) Always(r Rule) bool {
	of, ok := r.of.(stateRule)
	return ok && !slices.ContainsFunc(of.in.words, func(w uint64) bool { return ^w != 0 })
}

// Either returns the states of both sets.
func (b *Book) Either(p, q *Set) *Set {
	return b.merge(p, q, func(a, c uint64) uint64 { return a | c })
}

// not returns all states that are not in a set.
func (s *Set) not() *Set {
	n := &Set{make([]uint64, len(s.words))}
	for i, w := range s.words {
		n.words[i] = ^w
	}
	return n
}
