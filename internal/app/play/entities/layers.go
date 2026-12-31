package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// Layer is something that adds to a hit or takes away from it. The layers are in the order of the DamageModifier of the plugin API.
type Layer uint8

const (
	LayerBase       Layer = iota // the hit itself
	LayerPause                   // what an earlier hit has done already
	LayerCold                    // more for those who suffer from it
	LayerHelmet                  // against what falls on it
	LayerShield                  // or anything else that blocks
	LayerArmor                   // without its enchantments
	LayerResistance              // the effect
	LayerMagic                   // enchantments, and the nature of witches
	LayerAbsorption
	layerCount
)

// Layers are what every layer adds to a hit. Together they are the health it costs.
type Layers [layerCount]float64

// Until returns what the layers up to one of them have left.
func (x *Layers) Until(last Layer) float32 {
	sum := 0.0
	for _, v := range x[:last+1] {
		sum += v
	}
	return countable(float32(sum))
}

// layering is how the layers of a hit come about. It is empty for a hit on something without them.
type layering struct {
	of     *Entities // nil without layers
	victim *entity.Entity
	about  *hurt

	base         float32
	earlier      float32 // what the last hit was, during the pause after it
	cold, helmet bool
	whole        float32 // the amount that follows from these
	softened     bool    // the victim itself has changed the amount
	last         float32 // the next hit has to be harder during the pause

	layers  Layers
	known   bool
	counted float32 // the amount that the layers belong to
	guarded bool    // something blocks, maybe only a hit without damage
	fresh   bool    // nobody has seen it yet, and it is not just the rest of a harder one
	vain    bool    // it comes too soon after another one to hurt
}

func (x *layering) amount(base float32) float32 {
	if x.cold {
		base *= freezeExtra
	}
	if x.helmet {
		base *= helmetShare
	}
	return max(countable(base)-x.earlier, 0)
}

// settle takes the amount as it is when it was changed in place, as by the victim itself.
func (h *Hit) settle() {
	if x := &h.layering; h.Amount != x.whole {
		x.base, x.whole, x.earlier, x.cold, x.helmet, x.softened = h.Amount, h.Amount, 0, false, false, true
	}
}

// decide makes the pause go by what a listener has made of a hit.
func (h *Hit) decide(amount float32) {
	if amount != h.Amount && !h.softened {
		h.last = max(countable(h.earlier+amount), math.SmallestNonzeroFloat32) // it is 0 only after a shield has caught something
	}
	h.Amount, h.whole = amount, amount
}

// Layers returns what becomes of a hit, and whether its victim has any layers. Things and armor stands have none, so the hit is all there is.
func (h *Hit) Layers() (Layers, bool) {
	if h.of == nil {
		return Layers{LayerBase: float64(h.Amount)}, false
	}
	return *h.layered(), true
}

// SetBase changes how hard a hit is before any layer. The others follow from it.
func (h *Hit) SetBase(amount float32) {
	h.settle()
	h.base, h.known = countable(amount), false
	h.decide(h.layering.amount(h.base))
}

// SetLayers decides over all layers. A shield that shall take nothing does not block.
func (h *Hit) SetLayers(to Layers) {
	if h.of == nil {
		h.Amount = to.Until(layerCount - 1)
		return
	}
	h.layered()
	h.decide(to.Until(LayerHelmet))
	h.layers, h.counted = to, h.Amount
	h.guarded = h.guarded && (to[LayerShield] < 0 || h.Amount == 0)
}

func (h *Hit) layered() *Layers {
	if !h.known || h.counted != h.Amount {
		h.count()
	}
	return &h.layers
}

// count works out the layers. It changes nothing in the world.
func (h *Hit) count() {
	h.settle()
	s, e, l, about := h.of, h.victim, LivingOf(h.victim), h.about
	x := Layers{LayerBase: float64(h.base)}
	left := h.base
	becomes := func(i Layer, v float32) {
		x[i], left = float64(v)-float64(left), v
	}
	if h.cold {
		becomes(LayerCold, countable(left*freezeExtra))
	}
	if h.helmet {
		becomes(LayerHelmet, left*helmetShare)
	}
	becomes(LayerPause, countable(h.Amount))
	blocked, guarded := s.guards(e, &h.Source, about, left)
	if guarded {
		becomes(LayerShield, left-blocked)
	}
	if !about.ignoresArmor {
		becomes(LayerArmor, left*(1-s.armorShare(e, l, &h.Source, left)))
	}
	if level := l.Effect(s.known.resistance); level > 0 && !about.ignoresEffects && !about.ignoresResistance {
		becomes(LayerResistance, left*(1-float32(min(level, fullShare))/fullShare))
	}
	becomes(LayerMagic, left*s.magicShare(e, l, &h.Source, about))
	x[LayerAbsorption] = 0 - float64(min(left, l.Absorption))
	h.layers, h.known, h.counted, h.guarded = x, true, h.Amount, guarded
}

// armorShare returns the share of a hit that armor takes.
func (s *Entities) armorShare(e *entity.Entity, l *Living, src *Source, amount float32) float32 {
	armor, toughness := float32(math.Floor(l.Value(s.known.armor))), float32(l.Value(s.known.toughness))
	share := min(max(armor-amount/(2+toughness/4), armor*0.2), 20) / armorDivisor
	if weapon := weaponOf(src); weapon.Patch != nil {
		share = min(max(s.env.Spells.Change(loot.ArmorShare, gearNames[MainHand], weapon, share, s.hitContext(e, *src)), 0), 1)
	}
	return share
}

// magicShare returns the share of a hit that enchantments, or the nature of the victim, let through.
func (s *Entities) magicShare(e *entity.Entity, l *Living, src *Source, about *hurt) float32 {
	share := float32(1)
	if !about.ignoresEffects && !about.ignoresEnchantments {
		var points float32
		for slot, st := range l.Gear {
			if st.Count > 0 && st.Patch != nil {
				points = s.env.Spells.Change(loot.Protection, gearNames[slot], st, points, s.hitContext(e, *src))
			}
		}
		share = 1 - min(max(points, 0), 20)/armorDivisor
	}
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.resists != nil {
		share *= m.kind.resists(s, e, src)
	}
	return share
}
