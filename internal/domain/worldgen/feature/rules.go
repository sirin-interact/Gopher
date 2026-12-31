package feature

import (
	"encoding/json"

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
