package entities

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// villagerPart is what one file adds to villagers. Each may be nil.
type villagerPart struct {
	goals  []goal
	learn  func(s *Entities) // at the start and whenever the tags change
	load   func(s *Entities, x *Villager, c *nbt.Compound)
	save   func(s *Entities, x *Villager, c *nbt.Compound)
	renews func(x, was *Villager) // a command or a plugin has rewritten it: takes over from its former state what save leaves out

	// On a worker.
	act   func(t *thought, x *Villager)                // in every tick after the goals, also while it dozes where villagers never rest
	turns func(t *thought, x *Villager, from, to Duty) // it has something else to do now; before act, and from Idle after it was loaded

	// On the tick goroutine.
	born    func(s *Entities, e *entity.Entity, x *Villager, b *birth)  // it is new or was just cured, and in no level yet
	parts   func(s *Entities, e *entity.Entity, x *Villager, dies bool) // it leaves for good; once more when the body of a dead one goes
	wounded func(s *Entities, e *entity.Entity, m *Mob, h *Hit)         // m may be dead
	talks   func(s *Entities, e, o *entity.Entity)                      // it has begun to talk to o, another villager, for whom there is no call
	toils   func(s *Entities, e *entity.Entity, x *Villager)            // it has just worked at its block
}

// villagerParts returns all parts. Of two goals with the same rank the one of the earlier part comes first.
func villagerParts() []villagerPart {
	return []villagerPart{
		claiming(), hiring(), working(), daily(), sleeping(), gathering(), fearing(), alarming(),
		carrying(), farming(), courting(), playing(), gossiping(), pricing(), calling(), thanking(), presenting(),
	}
}

// Villager is what only villagers have.
type Villager struct {
	Type, Job registry.ID
	Trader    container.Trader
	Mind      recall

	settled  bool            // its job is one that it had before it was a zombie
	stocked  bool            // its offers were made
	unread   []*nbt.Compound // saved offers that this version cannot make sense of
	customer entity.ID
	learns   bool  // has sold enough for the next level
	wait     int32 // ticks until it rises to the next level

	// Each belongs to the file of a part.
	search  search
	seeks   seeks
	stock   stocks
	day     routine
	slumber slumber
	meets   bellVisit
	fears   fears
	alarm   alarm
	larder  larder
	field   tillage
	court   romance
	games   games
	gossip
	thanks  thanks
	showing showing
}

func villagerKind() *species {
	k := &species{
		goals: []goal{staysAfloat(0), trades(1), opensDoors(1), watchesAt(7, 8, rareLooks)},
		costs: path.Plain, voice: "villager", loud: 1, calls: 80,
		nature: func() nature {
			return &Villager{stock: stocks{day: sometime}, Trader: container.Trader{Level: 1, Villager: true}}
		},
	}
	k.costs[path.WoodenDoor], k.costs[path.Fire], k.dreads, k.choosy = 0, -1, everyDread, true
	return k
}

// villagers joins the parts of villagers.
func villagers() batch {
	parts := villagerParts()
	return batch{learns: func(s *Entities) {
		s.learnClaims()
		for i := range parts {
			if f := parts[i].learn; f != nil {
				f(s)
			}
		}
	}, alters: func(s *Entities, kinds map[string]*species) {
		s.folk = parts
		k := kinds["Villager"]
		for i := range parts {
			k.goals = append(k.goals, parts[i].goals...)
		}
		slices.SortStableFunc(k.goals, func(a, b goal) int { return cmp.Compare(a.rank, b.rank) })
		k.act = villagerActs
		k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) { s.folkBorn(e, m.Nature.(*Villager), b) }
		k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
			for i := range parts {
				if f := parts[i].wounded; f != nil {
					f(s, e, m, h)
				}
			}
			deadInfects(s, e, m, h)
		}
	}}
}

func (t *thought) villager() *Villager { return t.m.Nature.(*Villager) }

// villagerOf returns the villager that an entity is, or nil. Wandering traders are none.
func villagerOf(e *entity.Entity) *Villager {
	if m, ok := e.Logic.(*Mob); ok {
		x, _ := m.Nature.(*Villager)
		return x
	}
	return nil
}

func villagerActs(t *thought) {
	x, parts := t.villager(), t.w.s.folk
	if from := x.day.now; (t.e.Age+int32(t.e.ID))%dutyEvery == 0 {
		if x.day.now = t.dutyOf(x); x.day.now != from {
			for i := range parts {
				if f := parts[i].turns; f != nil {
					f(t, x, from, x.day.now)
				}
			}
		}
	}
	for i := range parts {
		if f := parts[i].act; f != nil {
			f(t, x)
		}
	}
}

func (s *Entities) folkBorn(e *entity.Entity, x *Villager, b *birth) {
	for i := range s.folk {
		if f := s.folk[i].born; f != nil {
			f(s, e, x, b)
		}
	}
}

// folkParts tells the parts that a villager leaves for good. Others may be told nothing about it.
func (s *Entities) folkParts(e *entity.Entity, dies bool) {
	x := villagerOf(e)
	if x == nil {
		return
	}
	for i := range s.folk {
		if f := s.folk[i].parts; f != nil {
			f(s, e, x, dies)
		}
	}
}

// folkTalks tells the parts that a villager has begun to talk to another one.
func (s *Entities) folkTalks(e, o *entity.Entity) {
	for i := range s.folk {
		if f := s.folk[i].talks; f != nil && alive(e) && alive(o) {
			f(s, e, o)
		}
	}
}

// folkToils says that a villager has worked at its block.
func (s *Entities) folkToils(e *entity.Entity, x *Villager) {
	for i := range s.folk {
		if f := s.folk[i].toils; f != nil {
			f(s, e, x)
		}
	}
}

const tossSpeed = 0.3 // blocks per tick

// tosses lets a villager throw something to somebody.
func (s *Entities) tosses(e, to *entity.Entity, st item.Stack) *entity.Entity {
	way := geom.Vec3{X: to.Body.Pos.X - e.Body.Pos.X, Y: to.Body.Pos.Y - e.Body.Pos.Y, Z: to.Body.Pos.Z - e.Body.Pos.Z}
	if far := math.Sqrt(way.Squared()); far > 0 {
		way = overlay(way, tossSpeed/far, tossSpeed/far, tossSpeed/far)
	}
	o := s.DropItem(s.Level(e), s.mouth(e), way, st, pickedAfter)
	if o != nil {
		o.Logic.(*Item).Thrower = e.UUID
	}
	return o
}
