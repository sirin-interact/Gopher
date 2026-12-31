package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	restocksDaily = 2
	restockPause  = 2400
	restockLate   = 12000 // ticks after which it is a new day at any hour
	sometime      = -1    // day of a villager that has not seen a new one yet
)

// stocks is when a villager works, and how often it has filled up its offers.
type stocks struct {
	due      int32 // its age when it wants to work again
	strolls  int32 // its age when it may take a stroll again
	strolled bool  // since it has worked last
	restocks int   // today
	day      int64 // on which it has counted the restocks of the day before last
	last     int64 // age of the world when it did that or filled them up last
}

func loadStock(_ *Entities, x *Villager, c *nbt.Compound) {
	x.stock.restocks, x.stock.day = int(number(c, "RestocksToday", 0)), sometime
	x.stock.last, _ = c.Int64("LastRestock")
}

func saveStock(_ *Entities, x *Villager, c *nbt.Compound) {
	c.Put("RestocksToday", int32(x.stock.restocks)).Put("LastRestock", x.stock.last)
}

// fillsUp brings sold out offers back when a villager works, at most twice a day.
func fillsUp(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, l := m.Nature.(*Villager), s.Level(e)
	if x.customer != 0 {
		return
	}
	now := s.now(l, e)
	day := now / dayLength
	if s.env.Sky != nil {
		day = s.DayTime(l, Days) / dayLength
	}
	if now > x.stock.last+restockLate || x.stock.day != sometime && day > x.stock.day {
		missed := restocksDaily - x.stock.restocks
		x.stock.day, x.stock.last, x.stock.restocks = day, now, 0
		if missed > 0 {
			s.refills(e, x, missed)
			return
		}
	} else if x.stock.day == sometime {
		x.stock.day = day
	}
	if n := x.stock.restocks; n >= restocksDaily || n > 0 && now < x.stock.last+restockPause {
		return
	}
	for i := range x.Trader.Offers {
		if x.Trader.Offers[i].Uses > 0 {
			x.stock.restocks, x.stock.last = x.stock.restocks+1, now
			s.refills(e, x, 0)
			return
		}
	}
}

// refills makes all offers new and changes how much they are wanted. On a new day that counts for each time that nobody has filled them up on the
// day before, and as if nobody had bought anything.
func (s *Entities) refills(e *entity.Entity, x *Villager, missed int) {
	for i := range x.Trader.Offers {
		if !alive(e) || i >= len(x.Trader.Offers) {
			return // somebody who was asked about the last one has removed it, or its offers
		}
		o := x.Trader.Offers[i]
		used := o.Uses > 0
		if missed > 0 {
			o.Demand -= int32(missed) * o.MaxUses
		} else {
			o.Demand += 2*o.Uses - o.MaxUses
		}
		if o.Uses = 0; s.roomOf(e).set.KindTraders {
			o.Demand = max(o.Demand, 0)
		}
		if used && !s.env.Listener.Offering(e, &o, true) {
			continue
		}
		if i < len(x.Trader.Offers) {
			x.Trader.Offers[i] = o
		}
	}
}

// Restock brings back everything that a villager has sold.
func (s *Entities) Restock(e *entity.Entity) bool {
	x := villagerIn(e)
	if x == nil {
		return false
	}
	for i := range s.Trader(e).Offers {
		o := &x.Trader.Offers[i]
		o.Demand += 2*o.Uses - o.MaxUses
		o.Uses = 0
	}
	x.stock.restocks, x.stock.last = x.stock.restocks+1, s.now(s.Level(e), e)
	return true
}
