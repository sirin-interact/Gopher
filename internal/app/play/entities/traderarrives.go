package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	arrivalMinute = 1200  // ticks after which the time that is left becomes less
	arrivalEvery  = 24000 // ticks between two tries
	arrivalFirst  = 25    // percent, and as much more after each try in vain
	arrivalMost   = 75
	arrivalOdds   = 10 // one of so many tries with a player succeeds
	arrivalBell   = 48 // blocks from the player to a bell
	arrivalSide   = 48 // blocks from there to the trader
	arrivalTries  = 10 // places looked at, also for each llama
	arrivalStays  = 48000
	arrivalReach  = 16 // blocks from the place it goes to, as far as it wanders for all of its time
	arrivalLlamas = 2
	arrivalApart  = 4 // blocks from the trader to a llama
)

// arrivals is when a wandering trader comes next.
type arrivals struct {
	minute, left int32 // ticks
	chance       int32
}

// SaveTrader returns what is saved about the next trader of a level, nil where none comes.
func (s *Entities) SaveTrader(l *tick.Level) *nbt.Compound {
	if !s.visited(l) {
		return nil
	}
	x := &s.visitorsOf(int(l.Index)).trader
	return nbt.NewCompound().Put("spawn_chance", x.chance).Put("spawn_delay", x.left)
}

// LoadTrader takes what SaveTrader returned. Nil begins anew.
func (s *Entities) LoadTrader(l *tick.Level, c *nbt.Compound) {
	if !s.visited(l) {
		return
	}
	set := &s.rooms[l.Index].set.Traders
	s.visitorsOf(int(l.Index)).trader = arrivals{set.Minute, number(c, "spawn_delay", set.Every), number(c, "spawn_chance", set.First)}
}

// awaitTrader counts down to the next try, which is more likely to succeed after each one in vain.
func (s *Entities) awaitTrader(r *room, t *arrivals) {
	set := &r.set.Traders
	if t.minute--; t.minute > 0 {
		return
	}
	t.minute = set.Minute
	if !s.rule(r.Level, "minecraft:spawn_wandering_traders") {
		return
	}
	if t.left -= set.Minute; t.left > 0 {
		return
	}
	t.left = set.Every
	if !s.rule(r.Level, "minecraft:spawn_mobs") {
		return
	}
	chance := set.odds(t.chance)
	t.chance = set.odds(chance + set.More)
	if s.rand.Int32N(100) >= chance {
		return
	}
	if p := s.visitorHost(r); p == nil || s.rand.IntN(arrivalOdds) == 0 && s.traderArrives(r, p) {
		t.chance = set.First
	}
}

func (x *TraderTimes) odds(percent int32) int32 { return max(min(percent, x.Most), x.First) }

// traderArrives lets a trader appear around a player, or around a bell close to it.
func (s *Entities) traderArrives(r *room, p *Player) bool {
	kind, ok := s.visitorKind("minecraft:wandering_trader")
	if !ok {
		return false
	}
	goal := s.arrivalGoal(r, p)
	for range arrivalTries {
		at, spot, ok := s.arrivalSpot(r, kind, goal, arrivalSide)
		if !ok || s.data.Tagged(biomes, "minecraft:without_wandering_trader_spawns", r.Biome(at)) {
			continue
		}
		e := s.newMob(kind, spot)
		e.Extra.Put("DespawnDelay", int32(arrivalStays)).Put("wander_target", []int32{goal.X, goal.Y, goal.Z}).
			Put("home_pos", []int32{goal.X, goal.Y, goal.Z}).Put("home_radius", int32(arrivalReach))
		if m := e.Logic.(*Mob); m.Nature != nil {
			m.Nature.load(s, e, e.Extra)
		}
		s.finish(e, r.Level, Naturally)
		if !s.appear(e, r.Level, Naturally) {
			return false
		}
		for range arrivalLlamas {
			s.arrivalLlama(r, e)
		}
		return true
	}
	return false
}

// arrivalSpot is visitorSpot for a random column around a place.
func (s *Entities) arrivalSpot(r *room, kind registry.ID, near geom.BlockPos, side int32) (at geom.BlockPos, spot geom.Vec3, ok bool) {
	return s.visitorSpot(r, kind, near.X+s.rand.Int32N(2*side)-side, near.Z+s.rand.Int32N(2*side)-side, world.WorldSurface)
}

// arrivalGoal returns the closest bell around a player, or the place of the player.
func (s *Entities) arrivalGoal(r *room, p *Player) geom.BlockPos {
	here := blockAt(p.Body.Pos)
	bells := s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Key == "minecraft:bell" })
	t := thought{w: &worker{s: s, room: r}, b: &p.Body}
	if at, ok := t.seek(arrivalBell, arrivalBell, bells); ok && between(middle(at), middle(here)) <= arrivalBell*arrivalBell {
		return at
	}
	return here
}

// arrivalLlama lets a llama appear next to a trader who leads it.
func (s *Entities) arrivalLlama(r *room, trader *entity.Entity) {
	kind, ok := s.visitorKind("minecraft:trader_llama")
	if !ok || !s.in(r, trader) {
		return
	}
	home := blockAt(trader.Body.Pos)
	for range arrivalTries {
		// The type of a llama says nothing about the ground, so it stands where its trader could.
		_, spot, ok := s.arrivalSpot(r, trader.Type, home, arrivalApart)
		if !ok || between(spot, trader.Body.Pos) > leadPulls*leadPulls {
			continue
		}
		e := s.newMob(kind, spot)
		s.finish(e, r.Level, Naturally)
		if x, ok := e.Logic.(*Mob).Nature.(interface{ belongsTo(entity.UUID) }); ok {
			x.belongsTo(trader.UUID)
		}
		if s.appear(e, r.Level, Naturally) {
			s.Lead(e, trader)
		}
		return
	}
}
