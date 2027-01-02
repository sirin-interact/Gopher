package loot

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const orderFolder = "enchantment_provider"

// Smith enchants what beings bring along or drop, each time as the file of that name says. The files are read when the server starts.
type Smith struct {
	spells *enchant.Table
	orders map[string]order
}

type order struct {
	single bool // one enchantment with a level, whatever it is for, and not those that a table would give for so many levels
	ids    []registry.ID
	levels func(r enchant.Rand, harsh float32) int32
}

// NewSmith reads files of the version. Things stay as they are where one is missing or broken.
func NewSmith(items *item.Catalog, spells *enchant.Table, names ...string) (*Smith, error) {
	s := &Smith{spells: spells, orders: map[string]order{}}
	p := &parser{items: items, enchantments: spells, tables: &Tables{}, early: true}
	var problems []error
	for _, name := range names {
		n, err := p.file(orderFolder, key.MC(name))
		if errors.Is(err, errNoFile) {
			continue
		}
		if err == nil {
			x := p.order(n)
			if err = n.Err(); err == nil {
				s.orders[name] = x
			}
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s %s: %w", orderFolder, name, err))
		}
	}
	return s, errors.Join(problems...)
}

func (p *parser) order(n datafile.Node) (o order) {
	always := func(n datafile.Node) func(enchant.Rand, float32) int32 {
		amount := p.rolled(n)
		return func(r enchant.Rand, _ float32) int32 { return amount(r) }
	}
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:single":
		o.single, o.ids, o.levels = true, []registry.ID{p.items.ID(enchant.Registry, n.Field("enchantment").Key())}, always(n.Field("level"))
		if o.ids[0] == registry.None {
			n.Field("enchantment").Failf("unknown enchantment")
		}
	case "minecraft:by_cost":
		o.ids, o.levels = p.set(n.Field("enchantments"), enchant.Registry), always(n.Field("cost"))
	case "minecraft:by_cost_with_difficulty":
		least, span := n.Field("min_cost").Int(), n.Field("max_cost_span").Int()
		o.ids = p.set(n.Field("enchantments"), enchant.Registry)
		o.levels = func(r enchant.Rand, harsh float32) int32 {
			return least + int32(r.IntN(int(float32(max(span, 0))*harsh)+1))
		}
	default:
		n.Failf("unknown type %q", kind)
	}
	return o
}

// Enchant follows a file. Some want more of harder places, from 0 to 1.
func (s *Smith) Enchant(r enchant.Rand, name string, st item.Stack, harsh float32) item.Stack {
	o, ok := s.orders[name]
	if !ok || st.Empty() {
		return st
	}
	levels := o.levels(r, harsh)
	if !o.single {
		return s.spells.Enchant(st, s.spells.Select(r, st, levels, o.ids))
	}
	return s.spells.Enchant(st, []enchant.Level{{ID: o.ids[0], Level: min(max(levels, 1), s.spells.Get(o.ids[0]).Levels)}})
}
