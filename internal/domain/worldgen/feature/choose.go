package feature

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// The features that only choose others. Each one holds placed features and
// gives one of them its turn, or says whether any or all of them worked.

// weights is the mistake of a list of weights out of which nothing can be drawn.
func weights(o *object) error {
	return fmt.Errorf("%s: weights that nothing can be drawn with", o.kind)
}

func init() {
	kinds["random_selector"] = (*Book).randomSelector
	kinds["simple_random_selector"] = (*Book).simpleRandomSelector
	kinds["random_boolean_selector"] = (*Book).randomBooleanSelector
	kinds["weighted_random_selector"] = (*Book).weightedRandomSelector
	kinds["sequence"] = (*Book).sequence
	kinds["overlay"] = (*Book).overlay
	kinds["no_op"] = (*Book).noOp
}

// placedList takes a list of placed features, or a single one, as nylium_bonemeal has it.
func (b *Book) placedList(o *object, name string) []*Placed {
	var l []*Placed
	for _, raw := range o.oneOrMore(name) {
		p, err := b.Placed(raw)
		o.fail(err)
		l = append(l, p)
	}
	return l
}

type (
	// randomSelector gives each of the features a turn with a chance, and the last one a place of its own.
	randomSelector struct {
		entries  []selectorEntry
		fallback *Placed
	}
	selectorEntry struct {
		p      *Placed
		chance float32
	}
	// simpleRandomSelector gives one of the features a turn at random.
	simpleRandomSelector struct{ all []*Placed }
	// randomBooleanSelector picks by a drawn coin.
	randomBooleanSelector struct{ truth, lie *Placed }
	// weightedRandomSelector gives each of the features a turn with its weight.
	weightedRandomSelector struct{ weighted[*Placed] }
	// sequence runs the features one after the other, until one says no.
	sequence []*Placed
	// overlay runs all of the features and says whether any worked.
	overlay []*Placed
	// noOp places nothing and always works.
	noOp struct{}
)

func (s randomSelector) Place(a *Area, r random.Source, x, y, z int32) bool {
	for i := range s.entries {
		if e := &s.entries[i]; r.Float() < e.chance {
			return e.p.Place(a, r, x, y, z)
		}
	}
	return s.fallback.Place(a, r, x, y, z)
}

func (s simpleRandomSelector) Place(a *Area, r random.Source, x, y, z int32) bool {
	if len(s.all) == 0 {
		return false
	}
	return s.all[r.IntN(int32(len(s.all)))].Place(a, r, x, y, z)
}

func (s randomBooleanSelector) Place(a *Area, r random.Source, x, y, z int32) bool {
	if r.Bool() {
		return s.truth.Place(a, r, x, y, z)
	}
	return s.lie.Place(a, r, x, y, z)
}

func (s weightedRandomSelector) Place(a *Area, r random.Source, x, y, z int32) bool {
	if len(s.entries) == 0 {
		return false
	}
	return s.entries[s.pick(r)].data.Place(a, r, x, y, z)
}

func (s sequence) Place(a *Area, r random.Source, x, y, z int32) bool {
	for _, p := range s {
		if !p.Place(a, r, x, y, z) {
			return false
		}
	}
	return true
}

func (s overlay) Place(a *Area, r random.Source, x, y, z int32) bool {
	any := false
	for _, p := range s {
		any = p.Place(a, r, x, y, z) || any
	}
	return any
}

func (noOp) Place(*Area, random.Source, int32, int32, int32) bool { return true }

func (b *Book) randomSelector(o *object) (Feature, error) {
	var s randomSelector
	for _, raw := range o.list("features") {
		e := open(raw, "")
		var in selectorEntry
		if in.p, e.err = b.Placed(e.raw("feature")); e.err == nil {
			in.chance = float32(e.number("chance", 1))
		}
		if err := e.end(); err != nil {
			o.fail(err)
			continue
		}
		s.entries = append(s.entries, in)
	}
	p, err := b.Placed(o.raw("default"))
	o.fail(err)
	s.fallback = p
	return s, o.end()
}

func (b *Book) simpleRandomSelector(o *object) (Feature, error) {
	return simpleRandomSelector{all: b.placedList(o, "features")}, o.end()
}

func (b *Book) randomBooleanSelector(o *object) (Feature, error) {
	var s randomBooleanSelector
	var p *Placed
	var err error
	if p, err = b.Placed(o.raw("feature_true")); err == nil {
		s.truth = p
	} else {
		o.fail(err)
	}
	if p, err = b.Placed(o.raw("feature_false")); err == nil {
		s.lie = p
	} else {
		o.fail(err)
	}
	return s, o.end()
}

func (b *Book) weightedRandomSelector(o *object) (Feature, error) {
	var s weightedRandomSelector
	for _, raw := range o.list("features") {
		e := open(raw, "")
		var in entry[*Placed]
		if in.data, e.err = b.Placed(e.raw("data")); e.err == nil {
			in.weight = e.integer("weight", 1)
		}
		if err := e.end(); err != nil {
			o.fail(err)
			continue
		}
		s.entries = append(s.entries, in)
		s.sum += in.weight
		if in.weight < 0 {
			o.fail(weights(o))
		}
	}
	if len(s.entries) > 0 && s.sum <= 0 {
		o.fail(weights(o))
	}
	return s, o.end()
}

func (b *Book) sequence(o *object) (Feature, error) {
	return sequence(b.placedList(o, "features")), o.end()
}

func (b *Book) overlay(o *object) (Feature, error) {
	return overlay(b.placedList(o, "features")), o.end()
}

func (b *Book) noOp(o *object) (Feature, error) { return noOp{}, o.end() }
