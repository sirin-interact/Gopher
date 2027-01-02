package entities

import (
	"cmp"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Loot rolls loot tables and trades. The tables of package loot implement it.
type Loot interface {
	Roll(dst []item.Stack, table key.Key, x *loot.Context) ([]item.Stack, error)
	Offers(set key.Key, x *loot.Context) ([]item.Offer, error)
}

// Occasion is what the result of a loot table may depend on.
type Occasion struct {
	Source   Source
	Damage   bool // Source says what killed the being
	ByPlayer bool // a player had a part in it
	Tool     item.Stack
	Luck     float32
}

// roll returns what a loot table about a being gives.
func (s *Entities) roll(e *entity.Entity, table key.Key, x Occasion) []item.Stack {
	if s.env.Loot == nil || table == "" {
		return nil
	}
	drops, err := s.env.Loot.Roll(nil, table, s.context(e, x))
	if err != nil {
		s.warn(err)
	}
	return drops
}

// warn may be called by workers, which look at items, too.
func (s *Entities) warn(err error) {
	if s.env.Warn != nil {
		s.warning.Lock()
		defer s.warning.Unlock()
		s.env.Warn(err)
	}
}

// context describes an occasion in the words of the loot tables.
func (s *Entities) context(e *entity.Entity, x Occasion) *loot.Context {
	c := &s.rolling
	*c = loot.Context{
		Rand: s.rand, Luck: x.Luck, Tool: x.Tool, ByPlayer: x.ByPlayer, This: subject{s: s, e: e}, Damage: x.Damage, DamageType: x.Source.Type, At: blockAt(e.Body.Pos), World: s.roomOf(e),
		Hoarding: s.roomOf(e).set.Hoarding,
	}
	if s.env.Sky != nil {
		if l := s.Level(e); l != nil {
			c.Rain, c.Thunder = s.env.Sky.Raining(l), s.env.Sky.Raining(l) && s.env.Sky.Thundering(l)
		}
	}
	if by := x.Source.By; by != nil {
		c.Attacker = subject{s, by, e}
		c.Direct = c.Attacker
	}
	if x.ByPlayer {
		if p := s.slayer(e, x.Source.By); p != nil {
			c.Player, c.Luck = subject{s, p, e}, c.Luck+s.Luck(p)
		}
	}
	if d := x.Source.Direct; d != nil {
		c.Direct = subject{s, d, e}
	}
	return c
}

// subject answers what loot tables ask about an entity.
type subject struct {
	s  *Entities
	e  *entity.Entity
	to *entity.Entity // whom it did something to, whose place is the one that counts, nil for others
}

// About returns an entity in the form that loot tables and predicates understand.
func (s *Entities) About(e *entity.Entity) loot.Entity { return subject{s: s, e: e} }

func (x subject) Type() registry.ID     { return x.e.Type }
func (x subject) Being() *entity.Entity { return x.e }

func (x subject) Vehicle() loot.Entity {
	if r := x.s.roomOf(x.e); r != nil && x.e.Vehicle != 0 {
		if v := r.ents.ByID(x.e.Vehicle); v != nil {
			return subject{x.s, v, x.to}
		}
	}
	return nil
}

func (x subject) Place() (w loot.World, at, origin geom.Vec3) {
	from := x.e
	if x.to != nil {
		from = x.to
	}
	if r := x.s.roomOf(from); r != nil {
		w = r
	}
	return w, x.e.Body.Pos, from.Body.Pos
}

func (x subject) Passengers() (list []loot.Entity) {
	if r := x.s.roomOf(x.e); r != nil {
		for _, id := range x.e.Riders {
			if e := r.ents.ByID(id); e != nil {
				list = append(list, subject{x.s, e, x.to})
			}
		}
	}
	return list
}

func (x subject) Equipment(slot string) item.Stack {
	l := LivingOf(x.e)
	if l == nil {
		return item.Stack{}
	}
	for i, name := range gearNames {
		if name == slot {
			if p, ok := x.e.Logic.(*Player); ok {
				return p.equipment(uint8(i))
			}
			return l.Gear[i]
		}
	}
	return item.Stack{}
}

func (x subject) Flag(name string) bool {
	k, e := &x.s.known, x.e
	switch name {
	case "is_on_fire":
		if l := LivingOf(e); l != nil {
			return l.Fire > 0
		}
		if d, _ := loose(e); d != nil {
			return d.fire > 0 || e.Alight
		}
		return e.Flag(k.flags, flagBurning)
	case "is_sneaking":
		return e.Flag(k.flags, flagSneaking)
	case "is_sprinting":
		return e.Flag(k.flags, flagSprinting)
	case "is_swimming":
		return e.Flag(k.flags, flagSwimming)
	case "is_fall_flying":
		return e.Flag(k.flags, flagGliding)
	case "is_in_water":
		if l := LivingOf(e); l != nil {
			return l.fluids.Water > 0
		}
		return false
	case "is_flying":
		p, ok := e.Logic.(*Player)
		return ok && p.Abilities.Flying || e.Flag(k.flags, flagGliding)
	case "is_on_ground":
		return e.Body.OnGround
	case "is_baby":
		m, ok := e.Logic.(*Mob)
		return ok && m.Baby()
	}
	return false
}

// Component reads what tells the kinds of a mob apart, such as a variant.
func (x subject) Component(name key.Key) any {
	_, path, _ := strings.Cut(string(name), ":")
	kind, about, ok := strings.Cut(path, "/")
	switch {
	case !ok:
		return x.common(path)
	case kind != x.s.species(x.e.Type):
		return nil
	case name == "minecraft:painting/variant", name == "minecraft:cushion/color":
		return x.s.shown(x.e, about)
	}
	h := hintOf(name)
	m, _ := x.e.Logic.(*Mob)
	if h == nil || m == nil {
		return nil
	}
	if sheep, ok := m.Nature.(*Sheep); ok {
		return x.s.dye(sheep.Color)
	}
	if v := x.kept(m, h.name); v != nil {
		return h.take(x.s, v)
	}
	return nil
}

// relatives have the components of another species.
var relatives = map[string]string{"trader_llama": "llama", "zombie_villager": "villager"}

// species returns what the names of the components of a type begin with.
func (s *Entities) species(kind registry.ID) string {
	name := strings.TrimPrefix(string(s.Types.Info(kind).Key), "minecraft:")
	return cmp.Or(relatives[name], name)
}

// kept returns a part of the saved form of a mob, also one that a file does without because it is as usual.
func (x subject) kept(m *Mob, name string) any {
	if m.Nature != nil {
		own := nbt.NewCompound()
		m.Nature.save(x.s, own)
		if v, ok := own.Get(name); ok {
			return v
		}
	}
	if v, ok := x.e.Extra.Get(name); ok {
		return v
	}
	if v, ok := x.s.usualLook(x.e.Type, name); ok {
		return v
	}
	v, _ := x.s.usual[x.e.Type].Get(name)
	return v
}

// shown returns a part of the saved form that clients see.
func (s *Entities) shown(e *entity.Entity, name string) any {
	for _, l := range s.looks[e.Type] {
		if l.key == name {
			return l.write(s, e.Meta[l.slot])
		}
	}
	return nil
}

// common returns a component that is not about how a kind of being looks.
func (x subject) common(name string) any {
	switch name {
	case "custom_name":
		if given, ok := x.e.Meta[x.s.known.customName].(*text.Text); ok && given != nil {
			return given.Value
		}
		return nil
	case "custom_data":
		if v, ok := x.e.Extra.Get("data"); ok {
			return v
		}
		return nbt.NewCompound()
	}
	switch l := x.e.Logic.(type) {
	case *Cloud:
		switch {
		case name == "potion_duration_scale":
			return float32(l.scale)
		case name == "potion_contents" && l.contents != nil:
			return l.contents
		case name == "potion_contents":
			return nbt.NewCompound()
		}
	case *Mannequin:
		if name == "profile" {
			return x.s.profileOf(x.e)
		}
	case *Mob:
		if block := l.Gear[BodyArmor]; name == "sulfur_cube_content" && block.Count > 0 && x.s.Types.Info(x.e.Type).Is("SulfurCube") {
			return x.s.env.Items.Encode(block)
		}
	}
	return nil
}

// dye returns the name of a color as data files spell it.
func (s *Entities) dye(color uint8) string {
	if names := s.data.Enums["DyeColor"]; int(color) < len(names) {
		return strings.ToLower(names[color])
	}
	return ""
}

func (x subject) Detail(kind, name string) any {
	if h, ok := x.e.Logic.(*Bobber); ok && name == "in_open_water" {
		return h.open
	}
	if b, ok := x.e.Logic.(*Bolt); ok {
		if name != "entity_struck" {
			return b.fires
		}
		list := make([]loot.Entity, len(b.struck))
		for i, e := range b.struck {
			list[i] = subject{s: x.s, e: e}
		}
		return list
	}
	if p, ok := x.e.Logic.(*Player); ok && kind == "player" {
		return x.player(p, name)
	}
	m, ok := x.e.Logic.(*Mob)
	if !ok {
		return nil
	}
	switch n := m.Nature.(type) {
	case *Sheep:
		if kind == "sheep" && name == "sheared" {
			return n.Sheared
		}
	case *Slime:
		if name == "size" {
			return n.Size
		}
	case interface{ raider() *Raider }:
		switch {
		case kind == "raider" && name == "is_captain":
			return n.raider().Leads && item.Same(m.Gear[Head], x.s.OminousBanner())
		case kind == "raider" && name == "has_raid":
			return x.s.raids(x.e, n.raider())
		}
	case interface{ detail(kind, name string) any }:
		return n.detail(kind, name)
	}
	return nil
}

// slayer returns the player that had a part in the end of a being, or nil.
func (s *Entities) slayer(e, by *entity.Entity) *entity.Entity {
	if by != nil {
		if _, ok := by.Logic.(*Player); ok {
			return by
		}
	}
	if l, r := LivingOf(e), s.roomOf(e); l != nil && l.byPlayer && r != nil {
		if p := r.ents.ByID(l.attacker); p != nil {
			if _, ok := p.Logic.(*Player); ok {
				return p
			}
		}
	}
	return nil
}

// Pace is how far the player went in the last tick.
func (p *Player) Pace() geom.Vec3 { return p.pace }

// inputs are the keys that a client tells of, by their bits.
var inputs = [...]string{"forward", "backward", "left", "right", "jump", "sneak", "sprint"}

func (x subject) player(p *Player, name string) any {
	switch name {
	case "level":
		return p.XP.Level
	case "gamemode":
		if int(p.Mode) < len(registry.GameModes) {
			return registry.GameModes[p.Mode]
		}
	case "food_level":
		return p.Food.Level
	case "food_saturation":
		return p.Food.Saturation
	case "looking_at":
		if seen := x.s.lookedAt(p); seen != nil {
			return loot.Entity(subject{s: x.s, e: seen})
		}
	}
	if pressed, ok := strings.CutPrefix(name, "input_"); ok {
		for i, key := range inputs {
			if key == pressed {
				return p.Keys&(1<<i) != 0
			}
		}
	}
	return nil
}

// lookedAt returns the nearest entity that a player looks at with nothing solid in between, or nil.
func (s *Entities) lookedAt(p *Player) (seen *entity.Entity) {
	const far = 100
	r := s.roomOf(p.Entity)
	if r == nil {
		return nil
	}
	from, way := p.Body.Pos, p.Body.Rot.Direction()
	from.Y += float64(s.eye(p.Entity))
	to := geom.Vec3{X: from.X + way.X*far, Y: from.Y + way.Y*far, Z: from.Z + way.Z*far}
	nearest := 1.0
	box := geom.AABB{Min: geom.Vec3{X: min(from.X, to.X), Y: min(from.Y, to.Y), Z: min(from.Z, to.Z)}, Max: geom.Vec3{X: max(from.X, to.X), Y: max(from.Y, to.Y), Z: max(from.Z, to.Z)}}
	r.ents.InBox(box, func(e *entity.Entity) bool {
		if e != p.Entity {
			if at, _, ok := entity.Clip(e.Body.Box(), from, to); ok && at < nearest {
				seen, nearest = e, at
			}
		}
		return true
	})
	if seen == nil {
		return nil
	}
	if hit, ok := r.space.Trace(from, to); ok && between(from, hit.At) < nearest*nearest*far*far {
		return nil
	}
	return seen
}
