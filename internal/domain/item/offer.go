package item

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Offer is one trade of a villager. Second may be empty.
type Offer struct {
	First, Second, Result Stack
	Uses, MaxUses         int32
	XP                    int32
	Discount              int32 // added to the price of the first item, negative makes it cheaper
	Demand                int32
	PriceFactor           float32       // how strongly demand raises the price
	Extra                 *nbt.Compound // the saved form it was read from, nil for a new one
}

func (o *Offer) SoldOut() bool { return o.Uses >= o.MaxUses }

// Rewards reports whether a player gets experience for a trade.
func (o *Offer) Rewards() bool {
	on, known := o.Extra.Bool("rewardExp")
	return on || !known
}

// Price returns the first item with the count that is asked for now.
func (o *Offer) Price(c *Catalog) Stack {
	extra := max(int32(math.Floor(float64(float32(o.First.Count)*float32(max(o.Demand, 0))*o.PriceFactor))), 0)
	return o.First.WithCount(min(max(o.First.Count+extra+o.Discount, 1), c.StackSize(o.First)))
}

// Pays reports whether two stacks cover the price, in this order.
func (o *Offer) Pays(c *Catalog, first, second Stack) bool {
	return covers(first, o.Price(c)) && covers(second, o.Second)
}

func covers(have, price Stack) bool {
	if price.Empty() {
		return have.Empty()
	}
	return have.Count >= price.Count && Accepts(price, have)
}

// Accepts reports whether have is of the kind a price asks for, with every component the price names. Others do not
// matter, and neither do the counts.
func Accepts(price, have Stack) bool {
	if have.Empty() || have.Item != price.Item {
		return false
	}
	if price.Patch != nil {
		for i := range price.Patch.Set {
			v := &price.Patch.Set[i]
			if data, set, _ := have.Patch.Lookup(v.Type); !set || !equalData(data, v.Data) {
				return false
			}
		}
	}
	return true
}
