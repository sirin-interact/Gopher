package progress

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// being is an entity as conditions see it, for as long as something happens.
type being struct {
	loot.Entity
	s      *Service
	e      *entity.Entity
	level  *tick.Level
	world  loot.World // where its places are looked up, which need not be its own level, nil without one
	origin geom.Vec3  // distances are measured from here
}

var _ loot.Placed = being{}

// being returns an entity as seen from a place of a level, or nil for nobody.
func (s *Service) being(e *entity.Entity, from *tick.Level, origin geom.Vec3) loot.Entity {
	if e == nil {
		return nil
	}
	b := being{Entity: simple{e}, s: s, e: e, level: s.env.Entities().Level(e), origin: origin}
	if s.env.About != nil {
		b.Entity = s.env.About(e)
	}
	if from != nil {
		b.world = s.site(from)
	}
	return b
}

func (b being) Place() (w loot.World, at, origin geom.Vec3) { return b.world, b.e.Body.Pos, b.origin }

func (b being) Being() *entity.Entity { return b.e }

// like returns another entity of its level as seen from the same place.
func (b being) like(e *entity.Entity) loot.Entity {
	if e == nil {
		return nil
	}
	o := b.s.being(e, nil, b.origin).(being)
	o.world = b.world
	return o
}

func (b being) Vehicle() loot.Entity {
	if b.level == nil || b.e.Vehicle == 0 {
		return nil
	}
	return b.like(b.level.Ents.ByID(b.e.Vehicle))
}

func (b being) Passengers() (list []loot.Entity) {
	if b.level == nil {
		return nil
	}
	for _, id := range b.e.Riders {
		if e := b.level.Ents.ByID(id); e != nil {
			list = append(list, b.like(e))
		}
	}
	return list
}

// simple knows only what every entity has.
type simple struct{ e *entity.Entity }

var gearNames = [...]string{entities.MainHand: "mainhand", entities.OffHand: "offhand", entities.Feet: "feet", entities.Legs: "legs",
	entities.Chest: "chest", entities.Head: "head", entities.BodyArmor: "body", entities.Saddle: "saddle"}

func (x simple) Type() registry.ID    { return x.e.Type }
func (x simple) Vehicle() loot.Entity { return nil }

func (x simple) Equipment(slot string) item.Stack {
	if l := entities.LivingOf(x.e); l != nil {
		for i, name := range gearNames {
			if name == slot {
				return l.Gear[i]
			}
		}
	}
	return item.Stack{}
}

func (x simple) Flag(name string) bool {
	switch name {
	case "is_on_ground":
		return x.e.Body.OnGround
	case "is_on_fire":
		l := entities.LivingOf(x.e)
		return l != nil && l.Fire > 0
	}
	return false
}

func (simple) Component(key.Key) any     { return nil }
func (simple) Detail(string, string) any { return nil }

// site is a level as the conditions of advancements see it. One block can be shown as it was before.
type site struct {
	sites.Site
	s   *Service
	at  geom.BlockPos
	was *registry.State
}

func (s *Service) site(l *tick.Level) site {
	return site{Site: sites.Site{Level: l, Data: s.env.Items.Data}, s: s}
}

func (w site) Block(p geom.BlockPos) (registry.State, bool) {
	if w.was != nil && p == w.at {
		return *w.was, true
	}
	return w.Site.Block(p)
}

func (w site) Dimension() key.Key { return w.s.dimension(w.Level) }

// locate tells conditions about the level where something happens.
func (s *Service) locate(x *loot.Context, l *tick.Level) {
	x.World = s.site(l)
	if s.env.Weather != nil {
		x.Rain, x.Thunder = s.env.Weather(l)
	}
}

// dimension names a level the way conditions do. Levels of plugins count as the dimension whose type they have.
func (s *Service) dimension(l *tick.Level) key.Key {
	types := s.env.Items.Data.Reg["minecraft:dimension_type"]
	if s.env.Strict || types == nil || l.Dim.Type < 0 || int(l.Dim.Type) >= len(types.Keys) {
		return l.Dim.Key
	}
	switch name := types.Keys[l.Dim.Type]; name {
	case overworld, nether, end:
		return name
	}
	return l.Dim.Key
}

const (
	overworld key.Key = "minecraft:overworld"
	nether    key.Key = "minecraft:the_nether"
	end       key.Key = "minecraft:the_end"
)
