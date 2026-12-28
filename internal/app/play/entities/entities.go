// Package entities runs what moves in the worlds: players, dropped items and experience orbs.
//
// All methods belong to the tick goroutine unless they say otherwise. A listener may change the world during a call, so
// callers look entities up again afterwards or check Entity.Removed.
package entities

import (
	"fmt"
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Env is what the package needs from the rest of the server. Workers call Items and Active at the same time.
type Env struct {
	Data     *registry.Data
	Items    Items
	Rules    Rules
	Audience Audience
	Listener Listener // nil when nobody listens
	Armor    Armor    // nil when worn items never wear off and have no enchantments
	// Active tells in which loaded chunks entities move. Nil stands for all of them.
	Active func(*tick.Level, geom.ChunkPos) bool
	// Merge is how far apart equal items flow together, sideways between their boxes.
	Merge float64
	Seed  uint64
}

// Items answers questions about stacks. The item catalog implements it.
type Items interface {
	StackSize(item.Stack) int32
	Encode(item.Stack) *nbt.Compound
	Decode(*nbt.Compound) (item.Stack, error)
}

// Armor answers what enchantments and durability of worn items do.
type Armor interface {
	// Wear returns what is left of a worn piece after it took a hit.
	Wear(s item.Stack, points int32) item.Stack
	// Protection returns the protection points of a worn piece against a damage type.
	Protection(s item.Stack, damage registry.ID) float32
}

type Rules interface {
	Rule(l *tick.Level, name key.Key) int32
	Difficulty(*tick.Level) uint8 // 0 is peaceful, 3 is hard
}

// Audience sends messages to players. A message is only valid during the call.
type Audience interface {
	// Watchers reaches everybody who sees e, except e.
	Watchers(e *entity.Entity, m out.Message)
	// Near reaches all players of a level within a distance, except one of them unless it is nil.
	Near(l *tick.Level, at geom.Vec3, distance float64, except *entity.Entity, m out.Message)
	Everyone(m out.Message)
}

// Entities is the state of the package.
type Entities struct {
	Types *entity.Types

	env     Env
	data    *registry.Data
	shapes  *entity.Shapes
	known   known
	hurts   []hurt
	gear    [][]modifier // attribute modifiers of the plain items
	touches []touch      // by block
	rooms   []*room      // by level index
	byName  map[key.Key]*room
	players []*Player
	byBody  map[entity.ID]*Player
	workers []worker
	rand    *rand.Rand
	last    entity.ID
	turn    []*Player        // buffer
	near    []*entity.Entity // buffer
}

// room is one level with what it takes to move things in it.
type room struct {
	*tick.Level
	ents     *entity.Index
	space    *entity.Space
	players  []*Player
	fastLava bool
}

func New(env Env) (*Entities, error) {
	types, err := entity.NewTypes(env.Data)
	if err != nil {
		return nil, err
	}
	s := &Entities{
		Types: types, env: env, data: env.Data, shapes: entity.NewShapes(env.Data),
		byName: map[key.Key]*room{}, byBody: map[entity.ID]*Player{}, rand: rand.New(rand.NewPCG(env.Seed, 0)),
	}
	if env.Listener == nil {
		s.env.Listener = Quiet{}
	}
	if s.known, err = s.findKnown(); err != nil {
		return nil, fmt.Errorf("entities of version %s: %w", env.Data.Version.Name, err)
	}
	s.readDamageTypes()
	s.readGear()
	s.readTouches()
	return s, nil
}

// NewID returns the next network id.
func (s *Entities) NewID() entity.ID {
	s.last++
	return s.last
}

func (s *Entities) newUUID() entity.UUID {
	var u entity.UUID
	a, b := s.rand.Uint64(), s.rand.Uint64()
	for i := range 8 {
		u[i], u[i+8] = byte(a>>(8*i)), byte(b>>(8*i))
	}
	u[6], u[8] = u[6]&0x0F|0x40, u[8]&0x3F|0x80
	return u
}

// AddLevel gives l its entity store. The engine must know the level already.
func (s *Entities) AddLevel(l *tick.Level) {
	r := &room{Level: l, ents: entity.NewIndex(l.Dim.Key), space: s.shapes.Space(l.Blocks), fastLava: s.fastLava(l.Dim.Type)}
	l.Ents = r.ents
	for len(s.rooms) <= int(l.Index) {
		s.rooms = append(s.rooms, nil)
	}
	s.rooms[l.Index] = r
	s.byName[l.Dim.Key] = r
}

// RemoveLevel forgets a level that nobody is in any more.
func (s *Entities) RemoveLevel(l *tick.Level) {
	r := s.rooms[l.Index]
	if s.rooms[l.Index] = nil; s.byName[l.Dim.Key] == r {
		delete(s.byName, l.Dim.Key)
	}
}

func (s *Entities) fastLava(dimension registry.ID) bool {
	r := s.data.Reg["minecraft:dimension_type"]
	if r == nil || dimension < 0 || int(dimension) >= len(r.Values) {
		return false
	}
	attributes, _ := r.Values[dimension].Compound("attributes")
	fast, _ := attributes.Bool("minecraft:gameplay/fast_lava")
	return fast
}

// Level returns the level e is in.
func (s *Entities) Level(e *entity.Entity) *tick.Level {
	if r := s.byName[e.Dim]; r != nil {
		return r.Level
	}
	return nil
}

func (s *Entities) roomOf(e *entity.Entity) *room { return s.byName[e.Dim] }

// Install adds the systems and rules of the package to the engine, which has the given number of workers.
func (s *Entities) Install(e *tick.Engine, workers int) {
	s.workers = make([]worker, workers)
	e.SetRule(tick.MoveEntity, tick.Rule{Apply: s.applyMove, Commit: s.commitMove})
	e.SetRule(tick.Damage, tick.Rule{Commit: s.commitDamage})
	e.SetRule(tick.RemoveEntity, tick.Rule{Commit: s.commitRemoval})
	e.AddParallel(tick.Entities, motion{s})
	e.AddCommit(tick.Entities, system{"players", s.tickPlayers})
	e.AddEnd(system{"removed entities", s.sweep})
}

type system struct {
	name string
	run  func(*tick.Tick)
}

func (s system) Name() string     { return s.name }
func (s system) Run(t *tick.Tick) { s.run(t) }

func (s *Entities) sweep(*tick.Tick) {
	for _, r := range s.rooms {
		if r != nil {
			r.ents.Sweep()
		}
	}
}

func (s *Entities) rule(l *tick.Level, name key.Key) bool { return s.env.Rules.Rule(l, name) != 0 }

func alive(e *entity.Entity) bool { return e != nil && e.Removed == entity.Alive }
