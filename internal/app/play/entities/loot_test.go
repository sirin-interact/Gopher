package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

func (l *testLoot) Roll(dst []item.Stack, table key.Key, x *loot.Context) ([]item.Stack, error) {
	l.seen = append(l.seen, table)
	l.last = lootView{
		byPlayer: x.ByPlayer, fire: x.This.Flag("is_on_fire"), baby: x.This.Flag("is_baby"), color: x.This.Component("minecraft:sheep/color"), size: x.This.Detail("cube_mob", "size"),
	}
	return append(dst, l.b.stack("stone", 1)), nil
}

func (l *testLoot) Offers(set key.Key, _ *loot.Context) ([]item.Offer, error) {
	l.seen = append(l.seen, set)
	return []item.Offer{{First: l.b.stack("wheat", 20), Result: l.b.stack("emerald", 1), MaxUses: 2, XP: 5, PriceFactor: 0.05}}, nil
}
