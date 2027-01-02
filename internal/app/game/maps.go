package game

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/cartography"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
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
		Frames: func(dim key.Key) cartography.Frames {
			for l := range g.all() {
				if l.dim.Key == dim && l.settings.Frames.Every > 0 {
					return l.settings.Frames
				}
			}
			return cartography.UsualFrames
		},
		Read:       func(name key.Key) (*nbt.Compound, error) { return g.levels.Saved(g.levels.first, name) },
		Background: g.opt.Background, Post: g.opt.Engine.Post,
	}
	if g.api != nil {
		o.Listener = g.api.Charts()
	}
	if t, ok := g.opt.Terrain.(port.Treasurer); ok {
		o.Seek = g.seeker(t)
		g.goods.Treasure = func(at blocks.Place, st item.Stack, want loot.Treasure) item.Stack {
			return g.treasure(at.Level, at.Pos, st, want, g.land(at.Level).settings.OldTreasures)
		}
	}
	g.atlas = cartography.New(o)
	g.book.Grows, g.book.Finish = g.atlas.Grows, g.atlas.Finish
}

// shelf has the maps for cartography tables.
type shelf struct{ *cartography.Atlas }

func (s shelf) Map(id int32) (scale int32, locked, ok bool) {
	m := s.Known(id)
	if m == nil || m.Quest != nil && !m.Quest.Done {
		return 0, false, false
	}
	return int32(m.Scale), m.Locked, true
}

const longestQuest = 5 * time.Minute

// seeker asks the generator of the game, on a goroutine of its own because that takes long.
func (g *Game) seeker(t port.Treasurer) func(key.Key, uint8, chart.Quest, func(*port.Found)) {
	return func(name key.Key, zoom uint8, q chart.Quest, done func(*port.Found)) {
		var dim *world.Dimension
		for l := range g.all() {
			if l.dim.Key == name {
				dim = l.dim
			}
		}
		if dim == nil {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), longestQuest)
			defer cancel()
			found, err := t.Treasure(ctx, dim, port.Treasure{From: q.From, Destination: q.Destination, Radius: q.Radius, Fresh: q.Fresh, Zoom: zoom})
			if err != nil {
				g.log.Warnf("A map finds no treasure for now: %v", err)
				return
			}
			g.opt.Engine.Post(func() {
				if l := g.landOf(dim); found != nil && l != nil && !g.allows(l.level, geom.BlockPos{X: found.At.X, Z: found.At.Z}) {
					found = nil
				}
				done(found)
			})
		}()
	}
}

// treasure makes a map lead somewhere, in worlds that have structures. With old that may be where somebody has been.
func (g *Game) treasure(l *tick.Level, at geom.BlockPos, st item.Stack, want loot.Treasure, old bool) item.Stack {
	name, place := g.data.Items[st.Item].Key, g.land(l)
	if maker, _ := g.levels.generator(l.Dim); !place.structures || place.settings.NoTreasure || maker != g.opt.Terrain || !strings.HasSuffix(string(name), "map") {
		return st
	}
	q := chart.Quest{From: at, Destination: want.Destination, Decoration: want.Decoration, Radius: want.Radius, Fresh: want.Fresh && !old}
	a := g.asks(l, at, tagged(want.Destination), want.Radius, q.Fresh)
	q.Radius, q.Fresh = min(a.radius, max(want.Radius, farSearch)), a.fresh // a search without end would keep the generator busy
	switch {
	case a.at != nil:
		return g.atlas.Point(st, l.Dim.Key, want.Zoom, q, *a.at)
	case a.decided:
		return st
	}
	return g.atlas.Lead(st, l.Dim.Key, want.Zoom, q)
}

// soldMap makes the maps of villagers.
func (g *Game) soldMap(l *tick.Level, at geom.BlockPos, st item.Stack, want loot.Treasure) item.Stack {
	if _, ok := g.opt.Terrain.(port.Treasurer); !ok {
		return st
	}
	return g.treasure(l, at, st, want, g.land(l).settings.OldWares)
}

// vain reports whether a map leads nowhere, because there is nothing near enough.
func (g *Game) vain(st item.Stack) bool {
	m := g.atlas.Of(st)
	return m != nil && m.Quest != nil && m.Quest.Done && m.Quest.Goal == nil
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
	if !p.alive() {
		return true
	}
	if now := p.screen.Inv.Get(slot); now.Empty() || now.Item != st.Item { // a plugin has heard of the map and taken the empty one away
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
	fromBeings          = 6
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

// seekers asks the generator of the game for structures and biomes.
type seekers struct {
	*Game
	port.Locator
}

// sought is the last structure that somebody has looked for.
type sought struct {
	level *tick.Level
	from  geom.ChunkPos
	tag   key.Key
	at    *geom.BlockPos
}

// seek finds the nearest structure with a tag. Many look for the same one from the same place.
func (g *Game) seek(l *tick.Level, from geom.BlockPos, tag key.Key, done func(*geom.BlockPos)) {
	a := g.asks(l, from, "#"+string(tag), quickSearch, false)
	if last := &g.sought; !a.decided && !a.other && last.level == l && last.from == from.Chunk() && last.tag == tag {
		done(last.at)
		return
	}
	finder, ok := g.opt.Terrain.(port.Locator)
	if a.decided || !ok {
		done(a.at)
		return
	}
	seekers{g, finder}.searchFor(l, from, false, a.names, a.within(from, func(at *geom.BlockPos, _ key.Key) {
		if at != nil && !a.other {
			g.sought = sought{l, from.Chunk(), tag, at}
		}
		done(at)
	}))
}

func (g *Game) locator() cmds.Locator {
	if l, ok := g.opt.Terrain.(port.Locator); ok {
		return seekers{g, l}
	}
	return nil
}

// has reports whether the generator of the game makes a world, with structures if they are wanted.
func (s seekers) has(l *tick.Level, biome bool) bool {
	maker, _ := s.levels.generator(l.Dim)
	return maker == s.opt.Terrain && (biome || s.land(l).structures)
}

// inLayers answers a search for a biome in a world made of layers, which has the same one everywhere. known is false for all other searches.
func (s seekers) inLayers(l *tick.Level, biome bool, from geom.BlockPos, names []string) (at *port.Spot, known bool) {
	maker, _ := s.levels.generator(l.Dim)
	flat, ok := maker.(*chunks.Flat)
	if !biome || !ok {
		return nil, false
	}
	const biomes = "minecraft:worldgen/biome"
	here := s.data.Reg[biomes].Key(flat.Biome())
	for _, name := range names {
		tag, tagged := strings.CutPrefix(name, "#")
		if tagged && s.data.Tagged(biomes, key.Named(tag), flat.Biome()) || !tagged && key.Named(name) == here {
			return &port.Spot{At: from, Name: here}, true
		}
	}
	return nil, true
}

// allows reports whether somebody may learn about a structure at a place. Those outside of the world border do not count, and none
// does in a world that has been closed since.
func (g *Game) allows(l *tick.Level, at geom.BlockPos) bool {
	land := g.landOf(l.Dim)
	return land != nil && (land.settings.WideSearch || land.holds(at))
}

// askTerrain is Locate for plugins, which wait for the answer.
func (g *Game) askTerrain() func(context.Context, *tick.Level, port.Search) (*port.Spot, error) {
	l, ok := g.opt.Terrain.(port.Locator)
	if !ok {
		return nil
	}
	s := seekers{g, l}
	return func(ctx context.Context, l *tick.Level, x port.Search) (*port.Spot, error) {
		if at, known := s.inLayers(l, x.Biome, x.From, []string{x.Name}); known {
			return at, nil
		}
		if !s.has(l, x.Biome) {
			return nil, nil
		}
		return s.Locator.Locate(ctx, l.Dim, x)
	}
}

// askTreasure is askTerrain for maps.
func (g *Game) askTreasure() func(context.Context, *tick.Level, port.Treasure) (*port.Found, error) {
	t, ok := g.opt.Terrain.(port.Treasurer)
	if !ok {
		return nil
	}
	s := seekers{Game: g}
	return func(ctx context.Context, l *tick.Level, w port.Treasure) (*port.Found, error) {
		if !s.has(l, false) {
			return nil, nil
		}
		return t.Treasure(ctx, l.Dim, w)
	}
}

// asked is what comes of a question about a search for structures.
type asked struct {
	names   []string // to look for
	other   bool     // that somebody else has chosen
	nearer  bool     // no farther than radius, which somebody else has chosen
	radius  int32    // chunks
	fresh   bool     // only where nobody has been, as far as the search knows that
	decided bool     // there is no search, and at is its result
	at      *geom.BlockPos
	what    key.Key
}

const (
	farSearch   = 100 // chunks
	quickSearch = 50
)

// within forgets what is farther away than somebody wants it. The search itself goes as far as always.
func (a *asked) within(from geom.BlockPos, done func(*geom.BlockPos, key.Key)) func(*geom.BlockPos, key.Key) {
	if !a.nearer {
		return done
	}
	return func(at *geom.BlockPos, what key.Key) {
		if at != nil && apartFrom(from, *at) > 16*float64(a.radius) {
			at, what = nil, ""
		}
		done(at, what)
	}
}

// asks lets plugins decide about a search for structures by their name or tag.
func (g *Game) asks(l *tick.Level, from geom.BlockPos, name string, radius int32, fresh bool) asked {
	usual := asked{names: []string{name}, radius: radius, fresh: fresh}
	if g.api == nil || !g.api.Searches() {
		return usual
	}
	names := usual.names
	if tag, ok := strings.CutPrefix(name, "#"); ok {
		names = nil
		for _, id := range g.data.TagsOf(structures)[key.Key(tag)] {
			names = append(names, string(g.data.Reg[structures].Key(id)))
		}
	}
	x := plugapi.Search{Names: names, Radius: radius, Fresh: fresh}
	if !g.api.Searching(l, from, &x) {
		return asked{decided: true}
	}
	if x.Found != nil {
		return asked{decided: true, at: x.Found, what: x.What}
	}
	nearer := x.Radius != radius
	if slices.Equal(x.Names, names) {
		x.Names = usual.names
	}
	return asked{names: x.Names, other: nearer || !slices.Equal(x.Names, usual.names), nearer: nearer, radius: x.Radius, fresh: x.Fresh}
}

const structures = "minecraft:worldgen/structure"

func (s seekers) Locate(l *tick.Level, from geom.BlockPos, biome bool, name string, done func(*geom.BlockPos, key.Key)) {
	a := asked{names: []string{name}}
	if !biome {
		a = s.asks(l, from, name, farSearch, false)
	}
	if a.decided {
		done(a.at, a.what)
		return
	}
	s.searchFor(l, from, biome, a.names, a.within(from, done))
}

// searchFor finds nothing in worlds that the game does not make, except the biome of those made of layers.
func (s seekers) searchFor(l *tick.Level, from geom.BlockPos, biome bool, names []string, done func(*geom.BlockPos, key.Key)) {
	if at, known := s.inLayers(l, biome, from, names); known {
		if at == nil {
			done(nil, "")
		} else {
			done(&at.At, at.Name)
		}
		return
	}
	if !s.has(l, biome) {
		done(nil, "")
		return
	}
	dim := l.Dim
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), longestQuest)
		defer cancel()
		var found *port.Spot
		for _, name := range names {
			at, err := s.Locator.Locate(ctx, dim, port.Search{From: from, Biome: biome, Name: name})
			if err != nil {
				s.log.Warnf("The search for %s ends early: %v", name, err)
			}
			if at != nil && (found == nil || apartFrom(from, at.At) < apartFrom(from, found.At)) {
				found = at
			}
		}
		s.opt.Engine.Post(func() {
			if found == nil || !biome && !s.allows(l, found.At) {
				done(nil, "")
				return
			}
			done(&found.At, found.Name)
		})
	}()
}

// apartFrom returns how far two places are apart on a map.
func apartFrom(a, b geom.BlockPos) float64 {
	return math.Hypot(float64(a.X)-float64(b.X), float64(a.Z)-float64(b.Z))
}

// tagged returns the name of a tag as commands have it.
func tagged(name string) string {
	return "#" + string(key.Named(strings.TrimPrefix(name, "#")))
}
