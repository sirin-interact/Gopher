package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

const (
	FixedPrice = "Paper.IgnoreDiscounts" // in an offer, by plugins
	HeroNote   = "Gopher.Hero"           // in an offer: how much cheaper it is for a hero of the village

	pricesStay = 777 // protocol from which on special prices are made anew after each trade and are kept
)

func pricing() villagerPart { return villagerPart{} }

// haggle makes prices for somebody out of what is known about them.
func (s *Entities) haggle(x *Villager, by entity.UUID) {
	if !x.Trader.Villager {
		return
	}
	known := float32(x.reputation(by))
	for i := range x.Trader.Offers {
		o := &x.Trader.Offers[i]
		if fixed, _ := o.Extra.Bool(FixedPrice); fixed {
			continue
		}
		if s.data.Version.Protocol >= pricesStay {
			less, _ := o.Extra.Int32(HeroNote)
			o.Discount = -less
		}
		o.Discount -= int32(math.Floor(float64(o.PriceFactor * known)))
	}
}

// reprices makes the prices anew after the opinion of a villager about its customer has changed.
func (s *Entities) reprices(x *Villager) {
	if p := s.byBody[x.customer]; p != nil && s.data.Version.Protocol >= pricesStay && x.Trader.Changed != nil {
		s.haggle(x, p.UUID)
		x.Trader.Changed()
	}
}

// retells shows a customer offers that have changed.
func (s *Entities) retells(x *Villager) {
	if s.byBody[x.customer] != nil && x.Trader.Changed != nil {
		x.Trader.Changed()
	}
}

// haggled ends the special prices of a customer.
func (s *Entities) haggled(x *Villager) {
	if !x.Trader.Villager || s.data.Version.Protocol >= pricesStay {
		return
	}
	for i := range x.Trader.Offers {
		if fixed, _ := x.Trader.Offers[i].Extra.Bool(FixedPrice); !fixed {
			x.Trader.Offers[i].Discount = 0
		}
	}
}
