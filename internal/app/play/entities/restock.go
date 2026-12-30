package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	restocksDaily = 2
	restockPause  = 2400
	stockEvery    = 100
	sometime      = -1 // day of a villager that was just loaded
)

// stocks is how often a villager has filled up its offers.
type stocks struct {
	restocks int   // today
	day      int64 // of the last look
	last     int64 // time of the last one
}

func loadStock(_ *Entities, x *Villager, c *nbt.Compound) {
	x.stock.restocks, x.stock.day = int(number(c, "RestocksToday", 0)), sometime
}

func saveStock(_ *Entities, x *Villager, c *nbt.Compound) {
	c.Put("RestocksToday", int32(x.stock.restocks))
}

// fillsUp brings sold out offers back, at most twice a day.
func fillsUp(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, now := m.Nature.(*Villager), int64(e.Age)
	if s.env.Sky != nil {
		now = s.DayTime(s.Level(e), Days)
	}
	if day := now / dayLength; day != x.stock.day {
		if x.stock.day != sometime {
			x.stock.restocks = 0
		}
		x.stock.day, x.stock.last = day, now-restockPause
	}
	if x.customer != 0 || x.stock.restocks >= restocksDaily || now < x.stock.last+restockPause {
		return
	}
	used := false
	for i := range x.Trader.Offers {
		used = used || x.Trader.Offers[i].Uses > 0
	}
	if !used {
		return
	}
	for i := range x.Trader.Offers {
		if !alive(e) || i >= len(x.Trader.Offers) {
			return // somebody who was asked about the last one has removed it, or its offers
		}
		o := x.Trader.Offers[i]
		if o.Demand += o.Uses - (o.MaxUses - o.Uses); s.roomOf(e).set.KindTraders {
			o.Demand = max(o.Demand, 0)
		}
		if used := o.Uses > 0; used && !s.env.Listener.Offering(e, &o, true) {
			continue
		}
		o.Uses = 0
		if i < len(x.Trader.Offers) {
			x.Trader.Offers[i] = o
		}
	}
	x.stock.restocks, x.stock.last = x.stock.restocks+1, now
	_, name, _ := strings.Cut(string(s.data.Reg[professions].Key(x.Job)), ":")
	s.call(e, "work_"+name)
}

// Restock brings back everything that a villager has sold.
func (s *Entities) Restock(e *entity.Entity) bool {
	x := villagerIn(e)
	if x == nil {
		return false
	}
	for i := range s.Trader(e).Offers {
		o := &x.Trader.Offers[i]
		o.Demand += o.Uses - (o.MaxUses - o.Uses)
		o.Uses = 0
	}
	x.stock.restocks++
	return true
}
