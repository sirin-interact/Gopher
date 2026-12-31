package game

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	debugStick    key.Key = "minecraft:debug_stick"
	knowledgeBook key.Key = "minecraft:knowledge_book"
)

func (g *Game) holds(p *person, off bool, name key.Key) bool {
	st := p.hand.Held(off)
	return !st.Empty() && g.data.Items[st.Item].Key == name
}

// pokes lets an operator look at the state of a block with a debug stick: a hit chooses a property, a click changes it. It reports
// whether the block may react to nothing else.
func (g *Game) pokes(p *person, off bool, at geom.BlockPos, changes bool) bool {
	if !g.holds(p, off, debugStick) || p.Spectator() {
		return false
	}
	if !p.hand.Master() || !g.blocks.Reaches(p.hand, at) {
		return !changes // it never digs
	}
	l := p.session.Level()
	state, ok := l.Blocks.Get(at)
	if !ok {
		return true
	}
	b := g.data.BlockOf(state)
	say := func(what string, with ...string) {
		list := nbt.NewList(nbt.String)
		for _, w := range with {
			list.Append(w)
		}
		p.body.Tell(text.Text{Value: nbt.NewCompound().Put("translate", "item.minecraft.debug_stick."+what).Put("with", list)}, true)
	}
	if len(b.Props) == 0 {
		say("empty", string(b.Key))
		return true
	}
	next := func(i, n int) int {
		if p.hand.Sneaking() {
			return (i + n - 1) % n
		}
		return (i + 1) % n
	}
	chosen := b.Property(g.entities.Poked(p.body, off, b.Key))
	if !changes {
		chosen = next(chosen, len(b.Props))
		if chosen < 0 {
			chosen = 0
		}
		value, _ := b.Value(state, b.Props[chosen].Name)
		g.entities.Poke(p.body, off, b.Key, b.Props[chosen].Name)
		say("select", b.Props[chosen].Name, value)
		return true
	}
	chosen = max(chosen, 0)
	about := b.Props[chosen]
	value := next(b.Index(state, chosen), len(about.Values))
	g.blocks.Set(l, at, b.WithIndex(state, chosen, value), false)
	say("update", about.Name, about.Values[value])
	return true
}

// studies lets a player learn the recipes of a knowledge book, which it uses up. One with a recipe that does not exist teaches nothing.
func (g *Game) studies(p *person, off bool) bool {
	if !g.holds(p, off, knowledgeBook) || p.Spectator() {
		return false
	}
	st := p.hand.Held(off)
	recipes, known := g.entities.Recipes(st), g.progress.Recipes()
	if !p.Creative() {
		p.hand.SetHeld(off, st.WithCount(st.Count-1))
	}
	if !slices.ContainsFunc(recipes, func(name key.Key) bool { return !slices.Contains(known, name) }) {
		g.progress.Learn(p.body.Entity, recipes)
	}
	return true
}
