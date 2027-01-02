package plugapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// searches are what world.find knows. All take a radius in blocks, and answer with one {name, pos} or a list of them.
var searches = map[string]func(a *API, l *tick.Level, at geom.BlockPos, v *nbt.Compound) (any, error){
	"structure": func(a *API, l *tick.Level, at geom.BlockPos, v *nbt.Compound) (any, error) {
		return a.seek(l, at, v, false)
	},
	"biome": func(a *API, l *tick.Level, at geom.BlockPos, v *nbt.Compound) (any, error) {
		return a.seek(l, at, v, true)
	},
	"ruins":     (*API).ruins,
	"interests": (*API).interests,
	"rod":       (*API).rodNear,
	"bounds":    (*API).bounds,
}

// longestSearch is how long the server waits for one search of a plugin.
const longestSearch = patience * 9 / 10

func namesIn(c *nbt.Compound) (list []string) {
	all, _ := c.List("names")
	if all != nil {
		for _, v := range all.Items {
			if name, ok := v.(string); ok {
				list = append(list, name)
			}
		}
	}
	return list
}

func spotAt(at geom.BlockPos, name string) *nbt.Compound {
	return nbt.NewCompound().Put("pos", []int32{at.X, at.Y, at.Z}).Put("name", name)
}

// seek asks the generator, which takes a while. The tick waits for it, as plugins expect.
func (a *API) seek(l *tick.Level, at geom.BlockPos, v *nbt.Compound, biome bool) (any, error) {
	if a.game.Seek == nil {
		return nil, nil
	}
	reach, ok := v.Float64("radius")
	if !ok || math.IsNaN(reach) {
		reach = math.MaxInt32
	}
	a.awaitLand(l)
	spot, err := aside(a, "a search in the land", func(ctx context.Context) (best *port.Spot, err error) {
		ctx, cancel := context.WithTimeout(ctx, longestSearch)
		defer cancel()
		nearest := reach
		for _, name := range namesIn(v) {
			s, err := a.game.Seek(ctx, l, port.Search{From: at, Biome: biome, Name: name})
			if errors.Is(err, context.DeadlineExceeded) {
				break
			} else if err != nil {
				return nil, err
			}
			if s == nil {
				continue
			}
			if far := math.Hypot(float64(s.At.X)-float64(at.X), float64(s.At.Z)-float64(at.Z)); far <= nearest {
				best, nearest = s, far
			}
		}
		return best, nil
	})
	if spot == nil || err != nil {
		return nil, err
	}
	return spotAt(spot.At, string(spot.Name)), nil
}

// ruins returns the structures at a place, or those that begin in or reach into its chunk with chunk.
func (a *API) ruins(l *tick.Level, at geom.BlockPos, v *nbt.Compound) (any, error) {
	var list []world.Ruin
	wanted := namesIn(v)
	ok := func(name string) bool { return len(wanted) == 0 || slices.Contains(wanted, name) }
	if whole, _ := v.Bool("chunk"); !whole {
		if _, _, err := a.chunk(int32(l.Index), at.Chunk()); err != nil {
			return nil, err
		}
		list = world.RuinsAt(l.Blocks, at, ok)
	} else {
		_, c, err := a.chunk(int32(l.Index), at.Chunk())
		if err != nil {
			return nil, err
		}
		type start struct {
			name string
			at   geom.ChunkPos
		}
		var starts []start
		for name, p := range c.RuinsAround(ok) {
			starts = append(starts, start{name, p})
		}
		for _, x := range starts {
			_, from, err := a.chunk(int32(l.Index), x.at)
			if err != nil {
				continue // it was cut out of the world
			}
			if r, ok := from.Ruin(x.name); ok {
				list = append(list, r)
			}
		}
	}
	box := func(b world.Extent) []int32 { return []int32{b.Min.X, b.Min.Y, b.Min.Z, b.Max.X, b.Max.Y, b.Max.Z} }
	all := nbt.NewList(nbt.CompoundKind)
	for _, r := range list {
		pieces := nbt.NewList(nbt.IntArray)
		for _, p := range r.Pieces {
			pieces.Append(box(p))
		}
		all.Append(nbt.NewCompound().Put("name", r.Name).Put("box", box(r.Box)).Put("pieces", pieces))
	}
	return all, nil
}

const (
	interestTypes  = "minecraft:point_of_interest_type"
	farthestSearch = 256 // blocks, in which the loaded chunks are looked through
	mostFound      = 4096
)

// interests lists the points of interest in loaded chunks, the nearest first. occupancy may say that they have to be free or taken.
func (a *API) interests(l *tick.Level, at geom.BlockPos, v *nbt.Compound) (any, error) {
	kinds := map[registry.State]registry.ID{}
	for _, name := range namesIn(v) {
		id := a.data.ID(interestTypes, key.Key(name))
		if id == registry.None || int(id) >= len(a.data.Interests) {
			return nil, fmt.Errorf("%w: no point of interest %q", ErrArgument, name)
		}
		for _, s := range a.data.Interests[id] {
			kinds[s] = id
		}
	}
	reach := int32(farthestSearch)
	if n, ok := v.Int32("radius"); ok {
		reach = min(max(n, 0), farthestSearch)
	}
	type spot struct {
		at   geom.BlockPos
		kind registry.ID
		far  int64
	}
	var list []spot
	square := func(v int32) int64 { return int64(v) * int64(v) }
	occupancy, _ := v.String("occupancy")
	suits := func(p geom.BlockPos) bool {
		taken, most := a.game.Entities.Places(l).Tickets(p)
		return occupancy == "" || occupancy == "free" && taken < most || occupancy == "taken" && taken > 0
	}
	a.eachBlock(l, at, reach, func(s registry.State) bool { _, ok := kinds[s]; return ok }, func(p geom.BlockPos, s registry.State) bool {
		if far := square(p.X-at.X) + square(p.Y-at.Y) + square(p.Z-at.Z); far <= square(reach) && suits(p) {
			list = append(list, spot{p, kinds[s], far})
		}
		return len(list) < mostFound
	})
	slices.SortFunc(list, func(a, b spot) int { return int(a.far - b.far) })
	all := nbt.NewList(nbt.CompoundKind)
	for _, x := range list {
		all.Append(spotAt(x.at, string(a.data.Reg[interestTypes].Key(x.kind))))
	}
	return all, nil
}

// eachBlock calls f for the wanted blocks in loaded chunks around a place until it returns false.
func (a *API) eachBlock(l *tick.Level, at geom.BlockPos, reach int32, wanted func(registry.State) bool, f func(geom.BlockPos, registry.State) bool) {
	var cells [world.Volume]uint16
	is := func(s uint16) bool { return wanted(registry.State(s)) }
	for x := (at.X - reach) >> 4; x <= (at.X+reach)>>4; x++ {
		for z := (at.Z - reach) >> 4; z <= (at.Z+reach)>>4; z++ {
			c := l.Blocks.Column(geom.ChunkPos{X: x, Z: z})
			if c == nil {
				continue
			}
			for i := 1; i <= int(c.Dim.Sections); i++ {
				bottom, b := c.Dim.MinY+int32(i-1)<<4, c.Blocks(i)
				if bottom > at.Y+reach || bottom+15 < at.Y-reach || !b.May(is) {
					continue
				}
				b.Unpack(cells[:])
				for n, s := range cells {
					if is(s) && !f(c.Spot(i, n), registry.State(s)) {
						return
					}
				}
			}
		}
	}
}

const rodReach = 128 // blocks from which a lightning rod draws lightning

// rodNear finds the lightning rod that lightning above a place would strike.
func (a *API) rodNear(l *tick.Level, at geom.BlockPos, _ *nbt.Compound) (any, error) {
	var best *geom.BlockPos
	nearest := int64(math.MaxInt64)
	a.eachBlock(l, at, rodReach, func(s registry.State) bool { return strings.HasSuffix(string(a.data.BlockOf(s).Key), "lightning_rod") }, func(p geom.BlockPos, _ registry.State) bool {
		x, z := int64(p.X-at.X), int64(p.Z-at.Z)
		if c := l.Blocks.Column(p.Chunk()); x*x+z*z < nearest && c.Height(world.WorldSurface, p.X, p.Z) == p.Y+1 {
			best, nearest = &p, x*x+z*z
		}
		return true
	})
	if best == nil || nearest > rodReach*rodReach {
		return nil, nil
	}
	return spotAt(*best, "minecraft:lightning_rod"), nil
}

// Search is a search for structures that is about to begin.
type Search struct {
	Names  []string
	Radius int32 // chunks
	Fresh  bool  // only those where nobody has been
	Found  *geom.BlockPos
	What   key.Key // the structure there
}

// bounds takes over how far and for what the search goes of which plugins are hearing at this moment.
func (a *API) bounds(_ *tick.Level, _ geom.BlockPos, v *nbt.Compound) (any, error) {
	radius, ok := v.Int32("radius")
	fresh, _ := v.Bool("fresh")
	if a.search == nil || !ok {
		return nil, ErrArgument
	}
	a.search.Radius, a.search.Fresh = radius, fresh
	return nil, nil
}

// Searches reports whether anybody wants to hear of searches for structures.
func (a *API) Searches() bool { return a.bus.Wants(event.KindStructureSearch) }

// Searching is asked before a search for structures. A place in Found is its result.
func (a *API) Searching(l *tick.Level, from geom.BlockPos, s *Search) bool {
	if !a.Searches() {
		return true
	}
	x := event.StructureSearch{W: int32(l.Index), From: from, Names: s.Names, Radius: s.Radius, Fresh: s.Fresh}
	was := a.search
	a.search = s
	a.bus.Fire(&x)
	a.search = was
	s.Names, s.Found, s.What = x.Names, x.Found, key.Key(x.What)
	return !x.Cancelled
}
