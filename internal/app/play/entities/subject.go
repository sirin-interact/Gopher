package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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

func (s *Entities) warn(err error) {
	if s.env.Warn != nil {
		s.env.Warn(err)
	}
}

// context describes an occasion in the words of the loot tables.
func (s *Entities) context(e *entity.Entity, x Occasion) *loot.Context {
	c := &s.rolling
	*c = loot.Context{
		Rand: s.rand, Luck: x.Luck, Tool: x.Tool, ByPlayer: x.ByPlayer, This: subject{s, e}, Damage: x.Damage, DamageType: x.Source.Type, At: blockAt(e.Body.Pos), World: s.roomOf(e),
	}
	if s.env.Sky != nil {
		if l := s.Level(e); l != nil {
			c.Rain, c.Thunder = s.env.Sky.Raining(l), s.env.Sky.Raining(l) && s.env.Sky.Thundering(l)
		}
	}
	if by := x.Source.By; by != nil {
		c.Attacker, c.Direct = subject{s, by}, subject{s, by}
	}
	if d := x.Source.Direct; d != nil {
		c.Direct = subject{s, d}
	}
	return c
}

// Block and Biome make a room the world of a loot table.
func (r *room) Block(p geom.BlockPos) (registry.State, bool) { return r.Blocks.Get(p) }

func (r *room) Biome(p geom.BlockPos) registry.ID {
	if c := r.Blocks.Column(p.Chunk()); c != nil {
		return c.Biome(p.X, p.Y, p.Z)
	}
	return registry.None
}

// subject answers what loot tables ask about an entity.
type subject struct {
	s *Entities
	e *entity.Entity
}

// About returns an entity in the form that loot tables and predicates understand.
func (s *Entities) About(e *entity.Entity) loot.Entity { return subject{s, e} }

func (x subject) Type() registry.ID { return x.e.Type }

func (x subject) Vehicle() loot.Entity {
	if r := x.s.roomOf(x.e); r != nil && x.e.Vehicle != 0 {
		if v := r.ents.ByID(x.e.Vehicle); v != nil {
			return subject{x.s, v}
		}
	}
	return nil
}

func (x subject) Place() (w loot.World, at, origin geom.Vec3) {
	if r := x.s.roomOf(x.e); r != nil {
		w = r
	}
	return w, x.e.Body.Pos, x.e.Body.Pos
}

func (x subject) Passengers() (list []loot.Entity) {
	if r := x.s.roomOf(x.e); r != nil {
		for _, id := range x.e.Riders {
			if e := r.ents.ByID(id); e != nil {
				list = append(list, subject{x.s, e})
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
		return e.Flag(k.flags, flagBurning)
	case "is_sneaking":
		return e.Flag(k.flags, flagSneaking)
	case "is_sprinting":
		return e.Flag(k.flags, flagSprinting)
	case "is_swimming":
		return e.Flag(k.flags, flagSwimming)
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

// Component reads a variant. It is spelled as in the saved form.
func (x subject) Component(name key.Key) any {
	m, _ := x.e.Logic.(*Mob)
	_, path, _ := strings.Cut(string(name), ":")
	_, about, ok := strings.Cut(path, "/")
	if !ok {
		return nil
	}
	if about == "color" && m != nil {
		if sheep, ok := m.Nature.(*Sheep); ok {
			return x.s.dye(sheep.Color)
		}
	}
	for _, saved := range [...]string{about, strings.ToUpper(about[:1]) + about[1:]} {
		if v, ok := x.e.Extra.Get(saved); ok {
			return v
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
	if b, ok := x.e.Logic.(*Bolt); ok && name == "blocks_set_on_fire" {
		return b.fires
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
	}
	return nil
}
