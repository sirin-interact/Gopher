package loot

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	defaultUses = 4
	defaultXP   = 1
)

type trade struct {
	first, second, result item.Stack
	price                 number // of the first item, may be 0 when only an enchantment has a price
	secondPrice           number
	apply                 modifier
	when                  condition
	uses, xp, factor      number
	doubled               []registry.ID // enchantments that double the extra price
}

type tradeSet struct {
	amount number
	repeat bool
	trades []trade
}

// Offers rolls the trades of a set such as minecraft:farmer/level_1. This is the merchant in the context.
func (t *Tables) Offers(set key.Key, x *Context) ([]item.Offer, error) {
	p := t.parser
	n, err := p.file("trade_set", set)
	if err != nil {
		return nil, fmt.Errorf("trade set %s: %w", set, err)
	}
	s := p.tradeSet(n)
	if err := n.Err(); err != nil {
		return nil, fmt.Errorf("trade set %s: %w", set, err)
	}
	x.effort = 0
	var offers []item.Offer
	for wanted := int(s.amount.whole(x)); len(offers) < wanted && len(s.trades) > 0; {
		at := x.Rand.IntN(len(s.trades))
		o, ok := p.offer(&s.trades[at], x)
		if ok {
			offers = append(offers, o)
		}
		if !ok || !s.repeat {
			s.trades = slices.Delete(s.trades, at, at+1)
		}
	}
	return offers, nil
}

func (p *parser) tradeSet(n datafile.Node) tradeSet {
	s := tradeSet{amount: p.count(n.Field("amount")), repeat: n.Field("allow_duplicates").BoolOr(false)}
	for _, v := range n.Field("trades").List() {
		names := []string{v.Name()}
		if tag, ok := strings.CutPrefix(names[0], "#"); ok {
			names = p.tagged(v, "villager_trade", key.Key(tag))
		}
		for _, name := range names {
			doc, err := p.file("villager_trade", key.Key(name))
			if err == nil {
				s.trades = append(s.trades, p.trade(doc))
				err = doc.Err()
			}
			if err != nil {
				v.Failf("trade %s: %v", name, err)
			}
		}
	}
	return s
}

// tagged reads the names in a tag file, each once. Trades and loot tables are no registries, so their tags are not in the version data.
func (p *parser) tagged(at datafile.Node, kind string, tag key.Key) (names []string) {
	open := map[string]bool{} // what was seen, and whether it is a tag that is still being read
	var read func(key.Key)
	read = func(tag key.Key) {
		doc, err := p.file("tags/"+kind, tag)
		if err != nil {
			at.Failf("%s tag %s cannot be read", kind, tag)
			return
		}
		open["#"+string(tag)] = true
		for _, v := range doc.Field("values").List() {
			needed := true
			if v.IsObject() {
				needed, v = v.Field("required").BoolOr(true), v.Field("id")
			}
			name, folder := v.Name(), kind
			inner, nested := strings.CutPrefix(name, "#")
			if nested {
				folder = "tags/" + kind
			}
			if loop, seen := open[name]; seen {
				if loop && needed {
					at.Failf("%s tag %s leads back to itself", kind, inner)
				}
				continue
			}
			if _, there := p.document(folder, key.Key(inner)); !needed && !there {
				continue
			}
			if nested {
				read(key.Key(inner))
			} else {
				names = append(names, name)
			}
			open[name] = false
		}
		if doc.Err() != nil {
			at.Failf("%s tag %s: %v", kind, tag, doc.Err())
		}
	}
	read(tag)
	return names
}

func (p *parser) trade(n datafile.Node) trade {
	or := func(v datafile.Node, fallback float32) number {
		if v.Present() {
			return p.number(v)
		}
		return constant(fallback)
	}
	wants := n.Field("wants")
	t := trade{
		first: wants.Item(p.items), price: or(wants.Field("count"), 1), result: n.Field("gives").Stack(p.items),
		apply: p.modifiers(n.Field("given_item_modifier", "given_item_modifiers")), when: p.condition(n.Field("merchant_predicate")),
		uses: or(n.Field("max_uses"), defaultUses), xp: or(n.Field("xp"), defaultXP), factor: or(n.Field("reputation_discount"), 0),
	}
	if second := n.Field("additional_wants"); second.Present() {
		t.second, t.secondPrice = second.Item(p.items), or(second.Field("count"), 1)
	}
	if doubled := n.Field("double_trade_price_enchantments"); doubled.Present() {
		t.doubled = doubled.Set(p.items, enchant.Registry)
	}
	return t
}

func (p *parser) offer(t *trade, x *Context) (item.Offer, bool) {
	if t.when != nil && !t.when(x) {
		return item.Offer{}, false
	}
	o := item.Offer{Result: t.result}
	x.surcharge = 0
	if t.apply != nil {
		if o.Result = p.items.Clean(t.apply(x, o.Result)); o.Result.Empty() {
			return item.Offer{}, false
		}
	}
	extra := x.surcharge
	for _, l := range p.enchantments.On(o.Result) {
		if has(t.doubled, l.ID) {
			extra *= 2
			break
		}
	}
	if o.First = p.cost(t.first, t.price.whole(x)+extra); o.First.Empty() {
		return item.Offer{}, false
	}
	if !t.second.Empty() {
		if o.Second = p.cost(t.second, t.secondPrice.whole(x)); o.Second.Empty() {
			return item.Offer{}, false
		}
	}
	o.MaxUses, o.XP, o.PriceFactor = max(t.uses.whole(x), 1), max(t.xp.whole(x), 0), max(t.factor.real(x), 0)
	return o, true
}

// cost is empty when there would be nothing to pay.
func (p *parser) cost(s item.Stack, n int32) item.Stack {
	return s.WithCount(min(n, p.items.StackSize(s)))
}
