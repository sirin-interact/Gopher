package progress

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Wants reports whether a player can still earn something by a trigger. It is cheap, for callers that would have to gather a lot.
func (s *Service) Wants(p *entities.Player, trigger key.Key) bool {
	st := s.players[p.ID]
	return st != nil && s.asks(st, trigger)
}

func (s *Service) asks(st *state, trigger key.Key) bool {
	return st.awaits(s.tree.triggers[trigger])
}

func (st *state) awaits(t *trigger) bool { return t != nil && st.joined && st.open[t.index] > 0 }

const nearCatalyst key.Key = "minecraft:kill_mob_near_sculk_catalyst"

// Happened tests the criteria of a trigger. What is met is granted in the next Turn, so nothing changes in the middle of an action.
func (s *Service) Happened(p *entities.Player, trigger key.Key, h Happening) {
	st := s.players[p.ID]
	if st == nil {
		return
	}
	if trigger == nearCatalyst && h.Source == nil { // its blow is one of the player, whatever has killed the mob
		src := s.env.Entities().Damage("minecraft:player_attack")
		src.By, h.Source = p.Entity, &src
	}
	s.happened(st, trigger, h)
}

func (s *Service) happened(st *state, trigger key.Key, h Happening) {
	if s.asks(st, trigger) {
		what := h
		s.try(st, trigger, s.occasion(st, &what), nil)
	}
}

// Used is called after a click on a block. before is the block as it was, with what the player held then, and left what the same
// hand holds now.
func (s *Service) Used(p *entities.Player, at geom.BlockPos, before registry.State, with, left item.Stack, by blocks.Reaction) {
	var use key.Key
	switch by {
	case blocks.ByItem:
		use = "minecraft:item_used_on_block"
	case blocks.ByBlock:
		use = "minecraft:default_block_use"
	}
	l := s.env.Entities().Level(p.Entity)
	if use == "" || l == nil {
		return
	}
	for _, trigger := range [...]key.Key{use, "minecraft:any_block_use"} {
		if !s.Wants(p, trigger) {
			continue
		}
		// Some criteria describe the block before the click, such as one without wax, and some the block after it.
		st := s.players[p.ID]
		x := s.occasion(st, &Happening{Item: with, At: &at, State: &before})
		switch trigger {
		case "minecraft:default_block_use": // tells of no tool
			x.Tool = item.Stack{}
		case "minecraft:any_block_use":
			x.Tool, x.Bare = left, true
		}
		here := s.site(l)
		here.at, here.was = at, &before
		x.World = here
		if now, ok := l.Blocks.Get(at); ok {
			after, what := *x, *x.what
			what.State, after.what, after.State, after.World = &now, &what, &now, s.site(l)
			s.try(st, trigger, x, &after)
		} else {
			s.try(st, trigger, x, nil)
		}
	}
}

// occasion describes a happening to conditions.
func (s *Service) occasion(st *state, h *Happening) *occasion {
	p, l, at := st.p, s.env.Entities().Level(st.p.Entity), st.p.Body.Pos
	x := &occasion{what: h, entity: s.being(h.Entity, l, at), partner: s.being(h.Partner, l, at), child: s.being(h.Child, l, at)}
	x.Rand, x.Tool, x.State, x.This, x.At = s.env.Rand, h.Item, h.State, s.being(p.Entity, l, at), command.BlockAt(at)
	if l != nil {
		s.locate(&x.Context, l)
	}
	if h.At != nil {
		x.At = *h.At
	}
	for _, e := range h.Victims {
		x.victims = append(x.victims, s.being(e, l, at))
	}
	if d := h.Source; d != nil {
		x.Damage, x.DamageType, x.Attacker = true, d.Type, s.being(d.By, l, at)
		if x.Direct = x.Attacker; d.Direct != nil {
			x.Direct = s.being(d.Direct, l, at)
		}
	}
	if s.env.Effect != nil {
		x.effect = func(id registry.ID) (Effect, bool) { return s.env.Effect(p, id) }
	}
	return x
}

// try meets each criterion at most once, even if a block fits both before and after a click.
func (s *Service) try(st *state, trigger key.Key, x, after *occasion) {
	g := s.tree.triggers[trigger]
	try := func(at int32) {
		c := s.tree.criteria[at]
		if st.wants(c, at) && (c.test.meets(x) || after != nil && c.test.meets(after)) {
			st.meet(at)
		}
	}
	if len(g.byBlock) == 0 {
		for _, at := range g.any {
			try(at)
		}
	} else {
		list := func(v *occasion) []int32 {
			if v == nil || v.State == nil || int(*v.State) >= len(s.env.Items.Data.States) {
				return nil
			}
			return g.byBlock[s.env.Items.Data.States[*v.State].Block]
		}
		s.tree.blocks(g.any, list(x), list(after), try)
	}
	for _, at := range g.byName[x.what.Name] {
		try(at)
	}
	if !x.Tool.Empty() {
		for _, at := range g.byItem[x.Tool.Item] {
			try(at)
		}
	}
}

// blocks merges the three lists in registration order. A tag can include both blocks.
func (t *tree) blocks(any, before, after []int32, visit func(int32)) {
	lists := [3][]int32{any, before, after}
	for {
		var next int32 = -1
		for _, list := range lists {
			if len(list) > 0 && (next < 0 || t.criteria[list[0]].order < t.criteria[next].order) {
				next = list[0]
			}
		}
		if next < 0 {
			return
		}
		visit(next)
		for i, list := range lists {
			if len(list) > 0 && list[0] == next {
				lists[i] = list[1:]
			}
		}
	}
}

func (s *Service) hooks(st *state) container.Hooks {
	return container.Hooks{
		May: func(name key.Key) bool { return s.may(st, name) },
		Crafted: func(name key.Key, used []item.Stack) {
			st.made([]key.Key{name})
			s.Happened(st.p, "minecraft:recipe_crafted", Happening{Name: name, Items: used})
		},
		Cooked: func(names []key.Key) { // which the furnace took from its item, so they may be invented
			names = slices.DeleteFunc(names, func(name key.Key) bool { return s.current().byName[name] == nil })
			st.made(names)
			for _, name := range names {
				s.Happened(st.p, "minecraft:recipe_crafted", Happening{Name: name})
			}
		},
		Enchanted: func(made item.Stack, levels int32) {
			n := float64(levels)
			s.Happened(st.p, "minecraft:enchanted_item", Happening{Item: made, Number: &n})
		},
		Brewed: func(bottle item.Stack) { s.Happened(st.p, "minecraft:brewed_potion", Happening{Item: bottle}) },
		Opened: func() { st.watch.opened, st.watch.rev = true, 0 },
	}
}
