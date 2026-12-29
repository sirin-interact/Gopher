package loot

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Spells is what the enchantments of a version do in fights and to those who wear them. It never changes.
type Spells struct {
	enchantments *enchant.Table
	list         []spell // by id
}

// Quantity is a number that enchantments change.
type Quantity uint8

const (
	DamageDealt Quantity = iota
	Protection
	Knockback
	SmashDamage // for every block of a fall
	ArmorShare  // of the armor that counts
	ItemWear
	GearDrop // chance that a worn item is dropped
	Ammunition
	ProjectileCount
	ProjectileSpread
	Piercing
	ReturnSpeed
	SpinForce
	ChargeTime // seconds
	RepairByXP
	FishingLuck
	FishingTime // seconds that a fish comes earlier
	quantities
)

var quantityNames = [quantities]string{
	"minecraft:damage", "minecraft:damage_protection", "minecraft:knockback", "minecraft:smash_damage_per_fallen_block", "minecraft:armor_effectiveness",
	"minecraft:item_damage", "minecraft:equipment_drops", "minecraft:ammo_use", "minecraft:projectile_count", "minecraft:projectile_spread",
	"minecraft:projectile_piercing", "minecraft:trident_return_acceleration", "minecraft:trident_spin_attack_strength", "minecraft:crossbow_charge_time",
	"minecraft:repair_with_xp", "minecraft:fishing_luck_bonus", "minecraft:fishing_time_reduction",
}

// Boost changes an attribute of whoever wears an item.
type Boost struct {
	Attribute registry.ID
	Key       key.Key
	Amount    float64
	Op        uint8 // as in the saved form: add_value, add_multiplied_base, add_multiplied_total
}

// Side is somebody or something that has to do with a hit.
type Side uint8

const (
	Victim Side = iota
	Attacker
	Missile // what hit
)

type DeedKind uint8

const (
	Ignites  DeedKind = iota // for Amount seconds
	Hurts                    // Amount points of the type Damage
	WearsOff                 // Amount points of the item itself
	Afflicts                 // the status effect Effect of Level for Amount seconds
	Summons                  // an entity of the type Entity
	Sounds                   // the sound Sound, as loud as Amount
)

// Deed is something an enchantment does after a hit.
type Deed struct {
	Kind           DeedKind
	To             Side
	Amount         float32
	Damage, Effect registry.ID
	Entity, Sound  registry.ID
	Level          int32
	Pitch          float32
}

type spell struct {
	slots             []string
	changes           [quantities][]change
	boosts            []boost
	after             []aftermath
	flames            []aftermath // of new projectiles
	grounds           []aftermath // of a block that was hit
	binding, vanishes bool
}

type change struct {
	when condition
	do   func(v float32, x *Context) float32
}

type boost struct {
	Boost
	amount levelValue
}

type aftermath struct {
	when     condition
	by, to   Side
	outcomes []func(*Context) Deed
}

const spellFiles = "enchantment"

// Spells reads the enchantments of the version. What it does not understand is left out and named in the error.
func (t *Tables) Spells() (*Spells, error) {
	s := &Spells{enchantments: t.enchantments}
	r := t.items.Data.Reg[enchant.Registry]
	if r == nil {
		return s, nil
	}
	var problems []error
	s.list = make([]spell, len(r.Keys))
	for id, name := range r.Keys {
		n, err := t.file(spellFiles, name)
		if errors.Is(err, errNoFile) {
			continue
		}
		if err == nil {
			err = t.spell(n, &s.list[id])
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("enchantment %s: %w", name, err))
		}
	}
	return s, errors.Join(problems...)
}

func (p *parser) spell(n datafile.Node, s *spell) error {
	for _, slot := range n.Field("slots").List() {
		s.slots = append(s.slots, slot.Text())
	}
	var problems []error
	// Each entry has problems of its own, so that one that is not known here does not spoil the others.
	entries := func(n datafile.Node, read func(datafile.Node)) {
		list := []datafile.Node{n}
		if n.IsList() {
			list = n.List()
		}
		for _, one := range list {
			one = one.Apart()
			if read(one); one.Err() != nil {
				problems = append(problems, one.Err())
			}
		}
	}
	names, values := n.Field("effects").Fields()
	for i, name := range names {
		name = item.Canonical(name)
		if q := slices.Index(quantityNames[:], name); q >= 0 {
			entries(values[i], func(n datafile.Node) {
				if c := p.change(n); n.Err() == nil {
					s.changes[q] = append(s.changes[q], c)
				}
			})
			continue
		}
		switch name {
		case "minecraft:attributes":
			entries(values[i], func(n datafile.Node) {
				if b := p.boost(n); n.Err() == nil {
					s.boosts = append(s.boosts, b)
				}
			})
		case "minecraft:post_attack":
			entries(values[i], func(n datafile.Node) { s.after = p.aftermath(n, s.after) })
		case "minecraft:projectile_spawned":
			entries(values[i], func(n datafile.Node) { s.flames = p.aftermath(n, s.flames) })
		case "minecraft:hit_block":
			entries(values[i], func(n datafile.Node) { s.grounds = p.aftermath(n, s.grounds) })
		case "minecraft:prevent_armor_change":
			s.binding = true
		case "minecraft:prevent_equipment_drop":
			s.vanishes = true
		}
	}
	if err := n.Err(); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}

func (p *parser) change(n datafile.Node) change {
	effect := n
	if inner := n.Field("effect"); inner.Present() {
		effect = inner
	}
	return change{p.condition(n.Field("requirements")), readChange(effect)}
}

func readChange(n datafile.Node) func(float32, *Context) float32 {
	of := func(name string) levelValue { return readLevelValue(n.Field(name)) }
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:add":
		by := of("value")
		return func(v float32, x *Context) float32 { return v + by(x.level) }
	case "minecraft:set":
		to := of("value")
		return func(_ float32, x *Context) float32 { return to(x.level) }
	case "minecraft:multiply":
		by := of("factor")
		return func(v float32, x *Context) float32 { return v * by(x.level) }
	case "minecraft:exponential":
		base, power := of("base"), of("exponent")
		return func(v float32, x *Context) float32 {
			return v * float32(math.Pow(float64(base(x.level)), float64(power(x.level))))
		}
	case "minecraft:remove_binomial":
		chance := of("chance")
		return func(v float32, x *Context) float32 {
			odds, left := chance(x.level), v
			for i := float32(0); i < v && i < maxTrials; i++ {
				if x.Rand.Float32() < odds {
					left--
				}
			}
			return left
		}
	case "minecraft:all_of":
		var all []func(float32, *Context) float32
		for _, part := range n.Field("effects").List() {
			all = append(all, readChange(part))
		}
		return func(v float32, x *Context) float32 {
			for _, do := range all {
				v = do(v, x)
			}
			return v
		}
	default:
		n.Failf("unknown change of a value %q", kind)
		return nil
	}
}

var modifierOps = []string{"add_value", "add_multiplied_base", "add_multiplied_total"}

func (p *parser) boost(n datafile.Node) boost {
	op := slices.Index(modifierOps, n.Field("operation").Text())
	b := boost{Boost{Attribute: p.items.ID("minecraft:attribute", n.Field("attribute").Key()), Key: n.Field("id").Key(), Op: uint8(max(op, 0))}, readLevelValue(n.Field("amount"))}
	if op < 0 || b.Attribute == registry.None {
		n.Failf("unknown attribute or operation")
	}
	return b
}

func (p *parser) side(n datafile.Node, fallback Side) Side {
	if !n.Present() {
		return fallback
	}
	switch name := n.Text(); name {
	case "victim":
		return Victim
	case "attacker":
		return Attacker
	case "damaging_entity":
		return Missile
	default:
		n.Failf("unknown side %q", name)
		return fallback
	}
}

func (p *parser) aftermath(n datafile.Node, dst []aftermath) []aftermath {
	a := aftermath{by: p.side(n.Field("enchanted"), Attacker), to: p.side(n.Field("affected"), Victim)}
	if p.outcomes(n.Field("effect"), &a); len(a.outcomes) == 0 {
		return dst
	}
	if a.when = p.condition(n.Field("requirements")); n.Err() != nil {
		return dst
	}
	return append(dst, a)
}

func (p *parser) outcomes(n datafile.Node, a *aftermath) {
	to := a.to
	of := func(name string) levelValue { return readLevelValue(n.Field(name)) }
	between := func(x *Context, least, most levelValue) float32 {
		low, high := least(x.level), most(x.level)
		return low + x.Rand.Float32()*max(high-low, 0)
	}
	add := func(f func(*Context) Deed) { a.outcomes = append(a.outcomes, f) }
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:all_of":
		for _, part := range n.Field("effects").List() {
			p.outcomes(part, a)
		}
	case "minecraft:ignite":
		seconds := of("duration")
		add(func(x *Context) Deed { return Deed{Kind: Ignites, To: to, Amount: seconds(x.level)} })
	case "minecraft:damage_entity":
		least, most, damage := of("min_damage"), of("max_damage"), p.items.ID("minecraft:damage_type", n.Field("damage_type").Key())
		add(func(x *Context) Deed {
			return Deed{Kind: Hurts, To: to, Amount: between(x, least, most), Damage: damage}
		})
	case "minecraft:change_item_damage":
		points := of("amount")
		add(func(x *Context) Deed { return Deed{Kind: WearsOff, To: to, Amount: points(x.level)} })
	case "minecraft:apply_mob_effect":
		var effects []registry.ID
		if effects = n.Field("to_apply").Set(p.items, "minecraft:mob_effect"); len(effects) == 0 {
			n.Failf("no status effect")
			return
		}
		least, most, low, high := of("min_duration"), of("max_duration"), of("min_amplifier"), of("max_amplifier")
		add(func(x *Context) Deed {
			return Deed{Kind: Afflicts, To: to, Effect: effects[x.Rand.IntN(len(effects))], Amount: between(x, least, most), Level: round(between(x, low, high))}
		})
	case "minecraft:summon_entity":
		kinds := n.Field("entity").Set(p.items, "minecraft:entity_type")
		if len(kinds) == 0 {
			n.Failf("no entity type")
			return
		}
		add(func(x *Context) Deed { return Deed{Kind: Summons, To: to, Entity: kinds[x.Rand.IntN(len(kinds))]} })
	case "minecraft:play_sound":
		if kind := n.Field("sound"); kind.IsText() && n.Field("volume").IsNumber() && n.Field("pitch").IsNumber() {
			d := Deed{Kind: Sounds, To: to, Sound: p.items.ID("minecraft:sound_event", kind.Key()), Amount: float32(n.Field("volume").Float()), Pitch: float32(n.Field("pitch").Float())}
			add(func(*Context) Deed { return d })
		}
	case "minecraft:explode", "minecraft:spawn_particles":
		// They are only for show, or nobody here can do them yet.
	default:
		n.Failf("unknown effect %q", kind)
	}
}

// slotGroups are the names under which enchantments mean several slots.
var slotGroups = map[string][]string{
	"any": {"mainhand", "offhand", "feet", "legs", "chest", "head", "body", "saddle"}, "hand": {"mainhand", "offhand"}, "armor": {"feet", "legs", "chest", "head", "body"},
}

func (s *spell) worksIn(slot string) bool {
	return slices.ContainsFunc(s.slots, func(group string) bool { return group == slot || slices.Contains(slotGroups[group], slot) })
}

// each goes through the enchantments of an item that work in a slot. An empty slot stands for any.
func (s *Spells) each(slot string, st item.Stack, f func(*spell, int32)) {
	if s == nil || st.Patch == nil || st.Empty() {
		return
	}
	for _, l := range s.enchantments.Attached(st) {
		if l.Level > 0 && l.ID >= 0 && int(l.ID) < len(s.list) && (slot == "" || s.list[l.ID].worksIn(slot)) {
			f(&s.list[l.ID], l.Level)
		}
	}
}

// Change lets the enchantments of an item in a slot change a quantity.
func (s *Spells) Change(q Quantity, slot string, st item.Stack, v float32, x *Context) float32 {
	s.each(slot, st, func(m *spell, level int32) {
		for i := range m.changes[q] {
			x.level = level
			if c := &m.changes[q][i]; c.when == nil || c.when(x) {
				v = c.do(v, x)
			}
		}
	})
	return v
}

// After appends what the enchantments of an item in a slot do after a hit. by tells whose item it is.
func (s *Spells) After(dst []Deed, by Side, slot string, st item.Stack, x *Context) []Deed {
	s.each(slot, st, func(m *spell, level int32) { dst = aftermaths(dst, m.after, by, level, x) })
	return dst
}

// Launched appends what the enchantments of a weapon do to a projectile that it shoots.
func (s *Spells) Launched(dst []Deed, st item.Stack, x *Context) []Deed {
	s.each("", st, func(m *spell, level int32) { dst = aftermaths(dst, m.flames, Attacker, level, x) })
	return dst
}

// Grounded appends what the enchantments of an item do to a block that it hits.
func (s *Spells) Grounded(dst []Deed, st item.Stack, x *Context) []Deed {
	s.each("", st, func(m *spell, level int32) { dst = aftermaths(dst, m.grounds, Attacker, level, x) })
	return dst
}

func aftermaths(dst []Deed, list []aftermath, by Side, level int32, x *Context) []Deed {
	for i := range list {
		a := &list[i]
		if x.level = level; a.by != by || a.when != nil && !a.when(x) {
			continue
		}
		for _, f := range a.outcomes {
			dst = append(dst, f(x))
		}
	}
	return dst
}

// Boosts appends the attributes that an item changes in a slot.
func (s *Spells) Boosts(dst []Boost, slot string, st item.Stack) []Boost {
	s.each(slot, st, func(m *spell, level int32) {
		for i := range m.boosts {
			b := m.boosts[i].Boost
			b.Amount, b.Key = float64(m.boosts[i].amount(level)), b.Key+key.Key("/"+slot)
			dst = append(dst, b)
		}
	})
	return dst
}

// Binds reports whether an item cannot be taken off, Vanishes whether it is lost with its owner.
func (s *Spells) Binds(st item.Stack) (on bool) {
	s.each("", st, func(m *spell, _ int32) { on = on || m.binding })
	return on
}

func (s *Spells) Vanishes(st item.Stack) (on bool) {
	s.each("", st, func(m *spell, _ int32) { on = on || m.vanishes })
	return on
}
