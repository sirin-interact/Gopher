package loot

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Habits are what a file of a data pack lets a being do by itself: to the place where it gets to, and to whoever touches it.
type Habits struct {
	moves  []aftermath
	harm   registry.ID // damage type
	points func(enchant.Rand) float32
	Owned  bool // the harm counts as that of the being
}

// Habits reads the parts of an archetype of sulfur cubes that say so. It returns nil when there are none.
// Places is whether this version knows the effects of the place, which the others do not even look at.
func (t *Tables) Habits(doc []byte, places bool) (*Habits, error) {
	n, err := datafile.Parse(doc)
	if err != nil {
		return nil, err
	}
	p, h := t.parser, &Habits{harm: registry.None}
	p.early = true
	if places {
		for _, one := range n.Field("location_based_effects").List() {
			h.moves = p.aftermath(one, h.moves)
		}
	}
	if harm := n.Field("contact_damage"); harm.Present() {
		h.points, h.Owned = p.fractionOf(harm.Field("amount")), harm.Field("attribute_to_source").BoolOr(false)
		if h.harm = p.items.ID("minecraft:damage_type", harm.Field("damage_type").Key()); h.harm == registry.None {
			harm.Field("damage_type").Failf("unknown damage type")
		}
	}
	if err := n.Err(); err != nil || h.moves == nil && h.harm == registry.None {
		return nil, err
	}
	return h, nil
}

// Harms reports whether somebody who touches the being gets hurt.
func (h *Habits) Harms() bool { return h.harm != registry.None }

// Moves reports whether anything happens where the being gets to.
func (h *Habits) Moves() bool { return len(h.moves) > 0 }

// Moved is Spells.Moved without an item. All of it has level 1.
func (h *Habits) Moved(dst []Deed, x *Context, active []Active) (deeds []Deed, works []Active) {
	dst, works = moved(dst, nil, h.moves, Active{level: 1}, x, active)
	for _, was := range active {
		if !slices.Contains(works, was) {
			dst = ended(dst, &h.moves[was.effect], was.level, x)
		}
	}
	return dst, works
}

// Touch draws the damage for whoever touches it. It is false when it does none.
func (h *Habits) Touch(r enchant.Rand) (damage registry.ID, points float32, ok bool) {
	if h.harm == registry.None {
		return registry.None, 0, false
	}
	return h.harm, h.points(r), true
}
