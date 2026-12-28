package game

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/cartography"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (g *Game) addAtlas() {
	o := cartography.Options{
		Data: g.data, Items: g.items, Log: g.log, Encode: g.publisher.FrameOn, Watchers: g.publisher.Watchers,
		Level: func(dim key.Key) *tick.Level {
			for l := range g.all() {
				if l.dim.Key == dim {
					return l.level
				}
			}
			return nil
		},
		Read:       func(name key.Key) (*nbt.Compound, error) { return g.levels.Saved(g.levels.first, name) },
		Background: g.opt.Background, Post: g.opt.Engine.Post,
	}
	if g.api != nil {
		o.Listener = g.api.Charts()
	}
	g.atlas = cartography.New(o)
	g.book.Grows, g.book.Finish = g.atlas.Grows, g.atlas.Finish
}

// Pending, HidesAnybody and Hides make a person somebody who looks at maps.
func (p *person) Pending() int              { return p.session.Link().Pending() }
func (p *person) HidesAnybody() bool        { return p.session.Viewer().HidesAnybody() }
func (p *person) Hides(id entity.UUID) bool { return p.session.Viewer().Hides(id) }

func slotOf(p *person, off bool) int {
	if off {
		return inventory.Offhand
	}
	return p.body.Held
}

// beginMap turns an empty map into one of the land around the player.
func (g *Game) beginMap(p *person, off bool) bool {
	slot := slotOf(p, off)
	st := p.screen.Inv.Get(slot)
	if st.Empty() || g.data.Items[st.Item].Key != "minecraft:map" || p.Spectator() {
		return false
	}
	at := p.body.Body.Pos
	made := g.atlas.Item(g.atlas.Create(p.body.Dim, at.X, at.Z, 0, true, false))
	if g.api != nil {
		made = g.api.Filled(p.body, st.WithCount(1), made)
	}
	if now := p.screen.Inv.Get(slot); !item.Equal(now, st) { // a plugin has heard of the map
		p.screen.Give(made)
		return true
	}
	if !p.Creative() {
		p.screen.Inv.Take(slot, 1)
	}
	g.publisher.Nearby(p.session.Level(), at, soundReach, 0, &out.Sound{ID: g.data.ID("minecraft:sound_event", takesMap), At: at, Entity: -1,
		Source: fromPlayers, Volume: 1, Pitch: 1, Seed: g.rand.Int64()})
	if left := p.screen.Inv.Get(slot); left.Empty() {
		p.screen.Inv.Set(slot, made)
	} else {
		p.screen.Give(made)
	}
	return true
}

const (
	takesMap    key.Key = "minecraft:ui.cartography_table.take_result"
	soundReach          = 16
	fromPlayers         = 7
)

// markBanner puts a banner that somebody clicks on the map in his hand.
func (g *Game) markBanner(p *person, m *in.UseOn) bool {
	st := p.screen.Inv.Get(slotOf(p, m.Off))
	if st.Empty() || m.Face > geom.East || p.Spectator() || !g.blocks.Reaches(p.hand, m.Pos) {
		return false
	}
	_, done := g.atlas.MarkBanner(st, p.session.Level(), m.Pos)
	return done
}
