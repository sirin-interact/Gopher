package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Spells answers what the enchantments of items do. An empty slot stands for any. *loot.Spells implements it.
type Spells interface {
	Change(q loot.Quantity, slot string, st item.Stack, v float32, x *loot.Context) float32
	Grounded(dst []loot.Deed, st item.Stack, x *loot.Context) []loot.Deed
	After(dst []loot.Deed, by loot.Side, slot string, st item.Stack, x *loot.Context) []loot.Deed
	Launched(dst []loot.Deed, weapon item.Stack, x *loot.Context) []loot.Deed
	Boosts(dst []loot.Boost, slot string, st item.Stack) []loot.Boost
	Binds(st item.Stack) bool
	Vanishes(st item.Stack) bool
	Stabbed(dst []loot.Deed, slot string, st item.Stack, x *loot.Context) []loot.Deed
	Ticked(dst []loot.Deed, slot string, st item.Stack, x *loot.Context) []loot.Deed
	Moved(dst []loot.Deed, slot string, st item.Stack, x *loot.Context, active []loot.Active) ([]loot.Deed, []loot.Active)
	Lives(slot string, st item.Stack) (moves, ticks bool)
	Immune(slot string, st item.Stack, x *loot.Context) bool
	Voice(v loot.Voice, st item.Stack) (registry.ID, bool)
}

// noSpells is a world without enchantments.
type noSpells struct{}

func (noSpells) Change(_ loot.Quantity, _ string, _ item.Stack, v float32, _ *loot.Context) float32 {
	return v
}
func (noSpells) After(dst []loot.Deed, _ loot.Side, _ string, _ item.Stack, _ *loot.Context) []loot.Deed {
	return dst
}
func (noSpells) Grounded(dst []loot.Deed, _ item.Stack, _ *loot.Context) []loot.Deed { return dst }
func (noSpells) Launched(dst []loot.Deed, _ item.Stack, _ *loot.Context) []loot.Deed { return dst }
func (noSpells) Boosts(dst []loot.Boost, _ string, _ item.Stack) []loot.Boost        { return dst }
func (noSpells) Binds(item.Stack) bool                                               { return false }
func (noSpells) Vanishes(item.Stack) bool                                            { return false }
func (noSpells) Stabbed(dst []loot.Deed, _ string, _ item.Stack, _ *loot.Context) []loot.Deed {
	return dst
}
func (noSpells) Ticked(dst []loot.Deed, _ string, _ item.Stack, _ *loot.Context) []loot.Deed {
	return dst
}
func (noSpells) Moved(dst []loot.Deed, _ string, _ item.Stack, _ *loot.Context, _ []loot.Active) ([]loot.Deed, []loot.Active) {
	return dst, nil
}
func (noSpells) Lives(string, item.Stack) (moves, ticks bool)     { return false, false }
func (noSpells) Immune(string, item.Stack, *loot.Context) bool    { return false }
func (noSpells) Voice(loot.Voice, item.Stack) (registry.ID, bool) { return registry.None, false }

// part is a component of items that the package reads.
type part uint8

const (
	foodPart part = iota
	consumablePart
	remainderPart
	cooldownPart
	shieldPart
	weaponPart
	wornPart
	totemPart
	potionPart
	stewPart
	loadedPart
	scalePart
	bookPart
	namePart
	rocketPart
	rangePart
	piercingPart
	kineticPart
	readyPart
	hornPart
	omenPart
	bundlePart
	cushionPart
	lodestonePart
	containerPart
	recipesPart
	debugPart
	damagePart
	effectsPart
	hidingPart
	rarityPart
	chickPart
	mealPart
	itemParts
)

var partNames = [itemParts]key.Key{
	"minecraft:food", "minecraft:consumable", "minecraft:use_remainder", "minecraft:use_cooldown", "minecraft:blocks_attacks", "minecraft:weapon", "minecraft:equippable",
	"minecraft:death_protection", "minecraft:potion_contents", "minecraft:suspicious_stew_effects", "minecraft:charged_projectiles", "minecraft:potion_duration_scale",
	"minecraft:written_book_content", "minecraft:custom_name", "minecraft:fireworks",
	"minecraft:attack_range", "minecraft:piercing_weapon", "minecraft:kinetic_weapon", "minecraft:minimum_attack_charge",
	"minecraft:instrument", "minecraft:ominous_bottle_amplifier", "minecraft:bundle_contents", "minecraft:cushion/color",
	"minecraft:lodestone_tracker", "minecraft:container", "minecraft:recipes", "minecraft:debug_stick_state",
	"minecraft:damage_type", "minecraft:use_effects", "minecraft:mob_visibility",
	"minecraft:rarity", "minecraft:chicken/variant", "minecraft:villager_food",
}

// readParts finds the components of the plain items.
func (s *Entities) readParts() {
	for i, name := range partNames {
		s.partTypes[i] = s.data.ID(components, name)
	}
	s.parts = make([][]any, len(s.data.Items))
	for i := range s.data.Items {
		for _, c := range s.data.Items[i].Components {
			for p, t := range s.partTypes {
				if t == registry.None || c.Type != t {
					continue
				}
				v, err := s.savedPart(c.Type, c.Value, c.Wire)
				if err != nil {
					s.warn(err)
					continue
				}
				if s.parts[i] == nil {
					s.parts[i] = make([]any, itemParts)
				}
				s.parts[i][p] = v
			}
		}
	}
}

func (s *Entities) savedPart(t registry.ID, saved any, wire []byte) (any, error) {
	if saved != nil || s.env.Component == nil {
		return saved, nil
	}
	return s.env.Component(t, wire)
}

// part returns a component of a stack in its saved form, or nil.
func (s *Entities) part(st item.Stack, p part) any {
	if st.Count <= 0 || st.Item < 0 || int(st.Item) >= len(s.parts) {
		return nil
	}
	if st.Patch != nil {
		for i := range st.Patch.Set {
			if v := &st.Patch.Set[i]; v.Type == s.partTypes[p] {
				return s.saved(v)
			}
		}
		for _, t := range st.Patch.Removed {
			if t == s.partTypes[p] {
				return nil
			}
		}
	}
	if all := s.parts[st.Item]; all != nil {
		return all[p]
	}
	return nil
}

// saved returns what a patch sets in its saved form, or nil.
func (s *Entities) saved(v *item.Value) any {
	wire, ok := v.Data.(item.Opaque)
	if !ok {
		return v.Data
	}
	saved, err := s.savedPart(v.Type, nil, wire)
	if err != nil {
		s.warn(err)
	}
	return saved
}

func (s *Entities) compoundPart(st item.Stack, p part) *nbt.Compound {
	c, _ := s.part(st, p).(*nbt.Compound)
	return c
}

// damageOf returns the kind of damage that a hit with a weapon does, which is the usual one unless the weapon has its own.
func (s *Entities) damageOf(weapon item.Stack, usual key.Key) registry.ID {
	if name, ok := s.part(weapon, damagePart).(string); ok {
		if own := s.Damage(canonical(name)).Type; own != registry.None {
			return own
		}
	}
	return s.Damage(usual).Type
}

// breakings are the events that show how a worn or held item breaks.
var breakings = [gearSlots]string{"MAINHAND_BREAK", "OFFHAND_BREAK", "FEET_BREAK", "LEGS_BREAK", "CHEST_BREAK", "HEAD_BREAK", "BODY_BREAK", "SADDLE_BREAK"}

// wearOf returns how many points an item loses by some use, as far as its enchantments do not prevent it.
func (s *Entities) wearOf(st item.Stack, points int32) int32 {
	if points <= 0 || st.Count <= 0 || !s.env.Items.Damageable(st) {
		return 0
	}
	x := &loot.Context{Rand: s.rand, Tool: st}
	return int32(min(s.env.Spells.Change(loot.ItemWear, "", st, float32(points), x), math.MaxInt32/2))
}

// wornDown returns what is left of an item after some use, and whether it broke.
func (s *Entities) wornDown(st item.Stack, points int32) (left item.Stack, broke bool) {
	return s.lessened(st, s.wearOf(st, points))
}

func (s *Entities) lessened(st item.Stack, points int32) (left item.Stack, broke bool) {
	if points <= 0 {
		return st, false
	}
	if n := s.env.Items.Damage(st) + points; n < s.env.Items.MaxDamage(st) {
		return s.env.Items.WithDamage(st, n), false
	}
	st.Count--
	if st.Count <= 0 {
		st = item.Stack{}
	}
	return st, true
}

// wearSlot wears off what a player has in a slot of its inventory, unless a listener has put something else there. gear is the
// place that others see break. It returns whether that has happened.
func (s *Entities) wearSlot(p *Player, slot int, gear uint8, was item.Stack, points int32) (broke bool) {
	st := p.Inventory.Get(slot)
	if p.Abilities.Instabuild || st.Count <= 0 || st.Item != was.Item {
		return false
	}
	lost := s.wearOf(st, points)
	if lost <= 0 {
		return false
	}
	if lost = s.env.Listener.Wearing(p, st, gear, points, lost); p.Inventory.Get(slot) != st {
		// The listener may have changed the item, but only the same kind of tool wears off.
		if now := p.Inventory.Get(slot); now.Item != st.Item || now.Count <= 0 {
			return false
		}
		st = p.Inventory.Get(slot)
	}
	left, broke := s.lessened(st, min(lost, math.MaxInt32/2))
	if left != st {
		p.Inventory.Set(slot, left) // before anybody hears of it, who may kill the player
	}
	most, was32 := s.env.Items.MaxDamage(st), s.env.Items.Damage(st)
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:item_durability_changed", Item: st, Number: feat.Num(float64(-lost)), Durability: feat.Num(float64(most - was32 - lost))})
	if broke {
		s.env.Count.Add(p.Entity, feat.Broken, s.data.Items[st.Item].Key, 1)
		s.shatter(p.Entity, gear)
	}
	return broke
}

// Shatter shows how an item breaks that a being holds or wears.
func (s *Entities) Shatter(e *entity.Entity, gear uint8) { s.shatter(e, gear) }

func (s *Entities) shatter(e *entity.Entity, gear uint8) {
	if code, err := s.data.EntityEvent(breakings[gear]); err == nil {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: code})
	}
}

// blunt wears off what a player holds in a hand, and returns whether that is the end of it.
func (s *Entities) blunt(p *Player, slot int, was item.Stack, points int32) (broke bool) {
	gear := MainHand
	if slot == inventorySlots[OffHand] {
		gear = OffHand
	}
	return s.wearSlot(p, slot, gear, was, points)
}

// hitContext describes a hit for enchantments.
func (s *Entities) hitContext(victim *entity.Entity, src Source) *loot.Context {
	return s.context(victim, Occasion{Source: src, Damage: true})
}

// sharpened returns the damage of a weapon with its enchantments.
func (s *Entities) sharpened(weapon item.Stack, victim *entity.Entity, src Source, damage float32) float32 {
	if weapon.Patch == nil {
		return damage
	}
	return s.env.Spells.Change(loot.DamageDealt, gearNames[MainHand], weapon, damage, s.hitContext(victim, src))
}

// punch returns how hard a weapon pushes its victim beyond what is usual.
func (s *Entities) punch(weapon item.Stack, victim *entity.Entity, src Source, points float32) float32 {
	if weapon.Patch == nil {
		return points
	}
	return s.env.Spells.Change(loot.Knockback, gearNames[MainHand], weapon, points, s.hitContext(victim, src))
}

// deedOf is something an enchantment does, with the item it is on.
type deedOf struct {
	loot.Deed
	owner *entity.Entity
	gear  uint8
	st    item.Stack
}

// aftermath lets the enchantments of both sides of a hit do what they do once it has hurt.
func (s *Entities) aftermath(victim *entity.Entity, src Source, weapon item.Stack) {
	l := LivingOf(victim)
	if src.By == nil || l == nil {
		return
	}
	var list []deedOf
	var deeds []loot.Deed
	collect := func(owner *entity.Entity, side loot.Side, gear uint8, st item.Stack) {
		if st.Patch == nil || st.Count <= 0 {
			return
		}
		deeds = s.env.Spells.After(deeds[:0], side, gearNames[gear], st, s.hitContext(victim, src))
		for _, d := range deeds {
			list = append(list, deedOf{d, owner, gear, st})
		}
	}
	for slot, st := range l.Gear {
		collect(victim, loot.Victim, uint8(slot), st)
	}
	collect(src.By, loot.Attacker, MainHand, weapon)
	r := s.roomOf(victim)
	for _, d := range list {
		to := victim
		switch d.To {
		case loot.Attacker:
			to = src.By
		case loot.Missile:
			if to = src.Direct; to == nil {
				to = src.By
			}
		}
		if r == nil || !s.in(r, to) {
			continue
		}
		s.enact(r, to, &d)
	}
}
