package loot

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Spells is what the enchantments of a version do in fights, to blocks and to those who wear them. It never changes.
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
	MobExperience
	BlockExperience
	quantities
)

var quantityNames = [quantities]string{
	"minecraft:damage", "minecraft:damage_protection", "minecraft:knockback", "minecraft:smash_damage_per_fallen_block", "minecraft:armor_effectiveness",
	"minecraft:item_damage", "minecraft:equipment_drops", "minecraft:ammo_use", "minecraft:projectile_count", "minecraft:projectile_spread",
	"minecraft:projectile_piercing", "minecraft:trident_return_acceleration", "minecraft:trident_spin_attack_strength", "minecraft:crossbow_charge_time",
	"minecraft:repair_with_xp", "minecraft:fishing_luck_bonus", "minecraft:fishing_time_reduction",
	"minecraft:mob_experience", "minecraft:block_experience",
}

// Voice is a sound that enchantments replace.
type Voice uint8

const (
	CrossbowStart Voice = iota
	CrossbowMiddle
	CrossbowEnd
	SpinSound
	voices
)

var voiceNames = [voices]string{"start", "mid", "end", ""}

// Tone is a sound by its name, which only the resource packs of the players may know.
type Tone struct {
	Name  key.Key // empty for none
	Range float32 // blocks in which it is heard, 0 for the usual ones
}

// Particle is something that clients draw, with what its type asks for, such as a color.
type Particle struct {
	Type    registry.ID
	Options any // a compound, nil for none
}

// Piece is a particle that flies where an explosion finds air, one of several by its weight.
type Piece struct {
	Particle
	Scaling, Speed float32
	Weight         int32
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
	Explodes                 // as Blast says
	Pushes                   // towards Way, relative to where somebody looks, Amount blocks per tick strong
	Tires                    // Amount points of exhaustion
	Shows                    // the particle Particle, as Spray says
	Builds                   // as Ground says
	Calls                    // the function Name
	Boosts                   // the attribute as Boost says, until the same deed comes with Ends
)

// Deed is something an enchantment does after a hit.
type Deed struct {
	Kind           DeedKind
	To             Side
	Amount         float32
	Damage, Effect registry.ID
	Entity         registry.ID
	Joins          bool // what is summoned gets into the team of whom this works on
	Sound          Tone
	Level          int32
	Pitch          float32
	Way, Scale     geom.Vec3
	Particle       *Particle
	Name           key.Key

	Blast  *Blast
	Ground *Ground
	Spray  *Spray
	Boost  *Boost
	Ends   bool

	Strength *Strength // Amount of a push at other levels, nil for all others
}

// Strength tells how strong something is at a level.
type Strength struct{ At func(level int32) float32 }

// Blast is an explosion that an enchantment makes.
type Blast struct {
	Offset       geom.Vec3
	Radius       float32
	Push         float32     // how much harder than usual it pushes
	Damage       registry.ID // None when it hurts nobody
	Own          bool        // whoever the deed is for explodes, and is not pushed
	Fire         bool
	Breaks       key.Key       // game rule about what is left of the blocks it breaks, empty when it breaks none
	Works        bool          // such as buttons and doors
	Immune       []registry.ID // only these let nothing through, no block when it is empty; nil for the usual ones
	Small, Large *Particle     // nil for none
	Pieces       []Piece
	Sound        Tone
}

// Spray is how particles fly.
type Spray struct {
	Inside   [2]bool    // anywhere in the body, along the ground and upwards, and not at the feet
	Scale    [2]float64 // how much of the body, around its middle
	Offset   [2]float64
	Base     [3]float64 // speed
	Movement [2]float64 // share of the speed of the being
	Speed    float32
}

type spell struct {
	slots             []string
	changes           [quantities][]change
	boosts            []boost
	after             []aftermath
	flames            []aftermath // of new projectiles
	grounds           []aftermath // of a block that was hit
	moves             []aftermath // of whoever comes to another block
	ticks             []aftermath
	stabs             []aftermath    // of a spear
	immune            []condition    // to damage; nil for always
	voices            [voices][]Tone // by level, the last one also for higher ones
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
		case "minecraft:location_changed":
			entries(values[i], func(n datafile.Node) { s.moves = p.aftermath(n, s.moves) })
		case "minecraft:tick":
			entries(values[i], func(n datafile.Node) { s.ticks = p.aftermath(n, s.ticks) })
		case "minecraft:post_piercing_attack":
			entries(values[i], func(n datafile.Node) { s.stabs = p.aftermath(n, s.stabs) })
		case "minecraft:damage_immunity":
			entries(values[i], func(n datafile.Node) {
				if when := p.condition(n.Field("requirements")); n.Err() == nil {
					s.immune = append(s.immune, when)
				}
			})
		case "minecraft:crossbow_charging_sounds":
			for _, one := range values[i].List() {
				for v := CrossbowStart; v <= CrossbowEnd; v++ {
					s.voices[v] = append(s.voices[v], p.soundOf(one.Field(voiceNames[v])))
				}
			}
		case "minecraft:trident_sound":
			for _, one := range values[i].List() {
				s.voices[SpinSound] = append(s.voices[SpinSound], p.soundOf(one))
			}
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

func (p *parser) boost(n datafile.Node) boost {
	op := slices.Index(registry.Operations[:], n.Field("operation").Text())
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
		joins := n.Field("join_team").BoolOr(false)
		add(func(x *Context) Deed {
			return Deed{Kind: Summons, To: to, Entity: kinds[x.Rand.IntN(len(kinds))], Joins: joins}
		})
	case "minecraft:play_sound":
		var byLevel []Tone
		for _, one := range n.Field("sound").List() {
			byLevel = append(byLevel, p.soundOf(one))
		}
		volume, pitch := p.number(n.Field("volume")), p.number(n.Field("pitch"))
		if len(byLevel) == 0 {
			n.Failf("no sound")
			return
		}
		add(func(x *Context) Deed {
			return Deed{Kind: Sounds, To: to, Sound: atLevel(byLevel, x.level), Amount: volume.real(x), Pitch: pitch.real(x)}
		})
	case "minecraft:explode":
		p.explode(n, to, add)
	case "minecraft:apply_impulse":
		way, scale, strength := readVec(n.Field("direction")), readVec(n.Field("coordinate_scale")), &Strength{of("magnitude")}
		add(func(x *Context) Deed {
			return Deed{Kind: Pushes, To: to, Way: way, Scale: scale, Amount: strength.At(x.level), Level: x.level, Strength: strength}
		})
	case "minecraft:apply_exhaustion":
		points := of("amount")
		add(func(x *Context) Deed { return Deed{Kind: Tires, To: to, Amount: points(x.level)} })
	case "minecraft:replace_disk", "minecraft:replace_block", "minecraft:set_block_properties":
		if ground, ok := p.ground(n, kind); ok {
			add(func(x *Context) Deed { return Deed{Kind: Builds, To: to, Ground: ground(x.level)} })
		}
	case "minecraft:run_function":
		name := n.Field("function").Key()
		add(func(*Context) Deed { return Deed{Kind: Calls, To: to, Name: name} })
	case "minecraft:attribute":
		b := p.boost(n)
		add(func(x *Context) Deed {
			now := b.Boost
			now.Amount = float64(b.amount(x.level))
			return Deed{Kind: Boosts, To: to, Boost: &now}
		})
	case "minecraft:spawn_particles":
		p.spray(n, to, add)
	default:
		n.Failf("unknown effect %q", kind)
	}
}

func (p *parser) soundOf(n datafile.Node) (t Tone) {
	if n.Present() {
		_, t.Name, t.Range = p.noise(n)
	}
	return t
}

// atLevel returns the entry for a level, or the last one for higher levels.
func atLevel(list []Tone, level int32) Tone {
	return list[min(max(int(level), 1), len(list))-1]
}

func readVec(n datafile.Node) (v geom.Vec3) {
	list := n.List()
	if len(list) != 3 {
		n.Failf("want three numbers")
		return v
	}
	return geom.Vec3{X: list[0].Float(), Y: list[1].Float(), Z: list[2].Float()}
}

func (p *parser) particle(n datafile.Node) *Particle {
	if !n.Present() {
		return nil
	}
	x := &Particle{Type: p.items.ID("minecraft:particle_type", n.Field("type").Key())}
	if x.Type == registry.None {
		n.Failf("unknown particle")
	}
	if options := n.Compound(); options.Len() > 1 {
		x.Options = options
	}
	return x
}

// quietBursts is the first protocol in which an explosion may have no particle and no sound.
const quietBursts = 779

func (p *parser) explode(n datafile.Node, to Side, add func(func(*Context) Deed)) {
	x := Blast{Damage: registry.None, Sound: p.soundOf(n.Field("sound")), Small: p.particle(n.Field("small_particle")), Large: p.particle(n.Field("large_particle"))}
	x.Own, x.Fire = n.Field("attribute_to_user").BoolOr(false), n.Field("create_fire").BoolOr(false)
	if at := n.Field("offset"); at.Present() {
		x.Offset = readVec(at)
	}
	if p.items.Data.Version.Protocol < quietBursts {
		for _, name := range [...]string{"small_particle", "large_particle", "sound"} {
			if !n.Field(name).Present() {
				n.Failf("want %s", name)
			}
		}
	}
	for _, one := range n.Field("block_particles").List() {
		if particle := p.particle(one.Field("particle")); particle != nil {
			x.Pieces = append(x.Pieces, Piece{*particle, float32(one.Field("scaling").FloatOr(1)), float32(one.Field("speed").FloatOr(1)), one.Field("weight").IntOr(1)})
		}
	}
	if damage := n.Field("damage_type"); damage.Present() {
		x.Damage = p.items.ID("minecraft:damage_type", damage.Key())
	}
	if immune := n.Field("immune_blocks"); immune.Present() {
		x.Immune = append([]registry.ID{}, immune.Set(p.items, "minecraft:block")...)
	}
	switch how := n.Field("block_interaction").Text(); how {
	case "none":
	case "trigger":
		x.Works = true
	case "block", "mob", "tnt":
		x.Breaks = key.MC(how + "_explosion_drop_decay")
	default:
		n.Failf("unknown block interaction %q", how)
	}
	radius, push := readLevelValue(n.Field("radius")), func(int32) float32 { return 1 }
	if by := n.Field("knockback_multiplier"); by.Present() {
		push = readLevelValue(by)
	}
	add(func(c *Context) Deed {
		now := x
		now.Radius, now.Push = max(radius(c.level), 0), push(c.level)
		return Deed{Kind: Explodes, To: to, Blast: &now}
	})
}

func (p *parser) spray(n datafile.Node, to Side, add func(func(*Context) Deed)) {
	x, kind := Spray{}, p.particle(n.Field("particle"))
	if kind == nil {
		n.Failf("want a particle")
		return
	}
	or := func(n datafile.Node) number {
		if !n.Present() {
			return constant(0)
		}
		return p.number(n)
	}
	speed, bases := or(n.Field("speed")), [2]number{}
	for i, way := range [...]string{"horizontal", "vertical"} {
		at, flies := n.Field(way+"_position"), n.Field(way+"_velocity")
		x.Inside[i], x.Offset[i] = at.Field("type").Text() == "in_bounding_box", at.Field("offset").FloatOr(0)
		x.Scale[i] = at.Field("scale").FloatOr(1)
		bases[i], x.Movement[i] = or(flies.Field("base")), flies.Field("movement_scale").FloatOr(0)
	}
	add(func(c *Context) Deed {
		now := x
		now.Speed = speed.real(c)
		now.Base = [3]float64{float64(bases[0].real(c)), float64(bases[1].real(c)), float64(bases[0].real(c))}
		return Deed{Kind: Shows, To: to, Particle: kind, Spray: &now}
	})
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
	s.numbered(slot, st, func(_ int, m *spell, level int32) { f(m, level) })
}

func (s *Spells) numbered(slot string, st item.Stack, f func(int, *spell, int32)) {
	if s == nil || st.Patch == nil || st.Empty() {
		return
	}
	var few [8]enchant.Level
	for _, l := range s.enchantments.AppendAttached(few[:0], st) {
		if l.Level > 0 && l.ID >= 0 && int(l.ID) < len(s.list) && (slot == "" || s.list[l.ID].worksIn(slot)) {
			f(int(l.ID), &s.list[l.ID], l.Level)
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

// Stabbed appends what the enchantments of an item do after a stab with it.
func (s *Spells) Stabbed(dst []Deed, slot string, st item.Stack, x *Context) []Deed {
	s.each(slot, st, func(m *spell, level int32) { dst = aftermaths(dst, m.stabs, Attacker, level, x) })
	return dst
}

// Ticked appends what the enchantments of an item in a slot do in every tick.
func (s *Spells) Ticked(dst []Deed, slot string, st item.Stack, x *Context) []Deed {
	s.each(slot, st, func(m *spell, level int32) { dst = aftermaths(dst, m.ticks, Attacker, level, x) })
	return dst
}

// Lives reports whether an item in a slot does something by itself, as Moved and Ticked say.
func (s *Spells) Lives(slot string, st item.Stack) (moves, ticks bool) {
	s.each(slot, st, func(m *spell, _ int32) { moves, ticks = moves || len(m.moves) > 0, ticks || len(m.ticks) > 0 })
	return moves, ticks
}

// Immune reports whether an item in a slot keeps some damage away.
func (s *Spells) Immune(slot string, st item.Stack, x *Context) (immune bool) {
	s.each(slot, st, func(m *spell, level int32) {
		x.level = level
		immune = immune || slices.ContainsFunc(m.immune, func(when condition) bool { return when == nil || when(x) })
	})
	return immune
}

// Voice returns the sound that the strongest enchantment of an item has for something. It is false without one.
func (s *Spells) Voice(v Voice, st item.Stack) (sound Tone, ok bool) {
	best := int32(0)
	s.each("", st, func(m *spell, level int32) {
		if list := m.voices[v]; len(list) > 0 && level > best {
			best, sound, ok = level, atLevel(list, level), true
		}
	})
	return sound, ok
}

// Active is an effect of an enchantment that works where somebody is.
type Active struct {
	spell, effect int
	level         int32
}

// Moved appends what the enchantments of an item in a slot do when its owner comes to another block. active are the effects that worked
// before, and works those that do now.
func (s *Spells) Moved(dst []Deed, slot string, st item.Stack, x *Context, active []Active) (deeds []Deed, works []Active) {
	if s == nil {
		return dst, nil
	}
	s.numbered(slot, st, func(id int, m *spell, level int32) {
		dst, works = moved(dst, works, m.moves, Active{spell: id, level: level}, x, active)
	})
	for _, was := range active {
		if !slices.Contains(works, was) {
			dst = ended(dst, &s.list[was.spell].moves[was.effect], was.level, x)
		}
	}
	return dst, works
}

// moved asks each of several effects for what it does, and whether it works. of names whose they are.
func moved(dst []Deed, works []Active, moves []aftermath, of Active, x *Context, active []Active) ([]Deed, []Active) {
	for i := range moves {
		a := &moves[i]
		of.effect = i
		had := slices.Contains(active, of)
		if x.level, x.Active = of.level, &had; a.when != nil && !a.when(x) {
			continue
		}
		works = append(works, of)
		for _, f := range a.outcomes {
			if d := f(x); d.Kind != Boosts || !had {
				dst = append(dst, d)
			}
		}
	}
	return dst, works
}

// ended takes back what an effect has changed for as long as it works.
func ended(dst []Deed, a *aftermath, level int32, x *Context) []Deed {
	x.level = level
	for _, f := range a.outcomes {
		if d := f(x); d.Kind == Boosts {
			d.Ends = true
			dst = append(dst, d)
		}
	}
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
