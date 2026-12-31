package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	interests key.Key = "minecraft:point_of_interest_type"

	owedEvery = 20   // ticks between two looks for chunks in which a place is free again
	owedMost  = 16   // of them that are loaded at once in a level
	owedAgain = 1200 // ticks after which one that could not be read is asked for again
)

// Places returns the beds, bells and other places of a level that villagers claim. Workers read it while the world is frozen.
func (s *Entities) Places(l *tick.Level) *places.Map { return s.rooms[l.Index].places }

// LandArrives finds the places of a chunk that was just loaded. It has to be called before its entities enter.
func (s *Entities) LandArrives(l *tick.Level, c *world.Column) { s.rooms[l.Index].places.Arrive(c) }

// placeKeeper takes over what the tick has done to places before the marks of changed blocks are gone.
type placeKeeper struct{ s *Entities }

func (placeKeeper) Name() string { return "places" }

func (k placeKeeper) Items(*tick.Tick) int {
	k.s.followPlaces()
	return 0
}

func (placeKeeper) Run(*tick.Tick, int, int) {}

func (s *Entities) followPlaces() {
	for _, r := range s.rooms {
		if r != nil {
			r.places.Follow()
		}
	}
}

// tickOwed loads chunks for a moment in which a villager had a place that has died or gone elsewhere.
func (s *Entities) tickOwed(*tick.Tick) {
	if s.env.Visit == nil || s.clock%owedEvery != 0 {
		return
	}
	for _, r := range s.rooms {
		if r == nil {
			continue
		}
		for _, p := range r.places.Owed() {
			if r.visits >= owedMost {
				break
			}
			if s.clock < r.called[p] {
				continue
			}
			if r.called == nil {
				r.called = map[geom.ChunkPos]uint64{}
			}
			r.visits++
			r.called[p] = math.MaxUint64
			s.env.Visit(r.Level, p, func(err error) {
				if r.visits--; err != nil {
					r.called[p] = s.clock + owedAgain
					return
				}
				delete(r.called, p)
				r.places.Forgive(p)
			})
		}
	}
}
