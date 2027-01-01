package plugapi

import (
	"cmp"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const clockField = "clock:" // with the name of a clock behind it

// dimension tells what a world is like. Nothing of it changes while the world is open. Attributes count as they are without a biome.
func (a *API) dimension(l *tick.Level) any {
	if a.ambience == nil {
		a.ambience = ambience.New(a.data)
	}
	scene := ambience.Scene{Dimension: l.Dim.Type, Biome: registry.None}
	is := func(name key.Key) bool { return a.ambience.Attribute("minecraft:gameplay/" + name).Is(&scene) }
	about := a.game.Worlds.About(l)
	c := nbt.NewCompound().Put("scale", cmp.Or(l.Dim.Coord, 1)).Put("logical", cmp.Or(l.Dim.Logical, l.Dim.Height())).PutBool("sky", l.Dim.SkyLight).
		PutBool("anchors", is("respawn_anchor_works")).PutBool("raids", is("can_start_raid")).PutBool("zombifies", is("piglins_zombify")).
		PutBool("hot", is("water_evaporates") && is("fast_lava")).PutBool("structures", about.Structures).PutBool("bonusChest", about.BonusChest)
	if types := a.data.Reg["minecraft:dimension_type"]; types != nil && l.Dim.Type >= 0 && int(l.Dim.Type) < len(types.Values) {
		said := types.Values[l.Dim.Type]
		roof, _ := said.Bool("has_ceiling")
		still, _ := said.Bool("has_fixed_time")
		eternal, _ := said.String("infiniburn")
		c.PutBool("ceiling", roof).PutBool("still", still).Put("infiniburn", strings.TrimPrefix(eternal, "#"))
	}
	features := nbt.NewList(nbt.String)
	for _, name := range a.data.Features {
		features.Append(string(name))
	}
	return c.Put("features", features)
}

// makeNoise posts a game event, which sculk and plugins hear.
func makeNoise(a *API, l *tick.Level, v any) bool {
	about, ok := v.(*nbt.Compound)
	if !ok || a.game.Works == nil {
		return false
	}
	x, _ := about.Float64("x")
	y, _ := about.Float64("y")
	z, _ := about.Float64("z")
	if !finite(x, y, z) {
		return false
	}
	_, ok = a.game.Works.Order(l, blockAt(geom.Vec3{X: x, Y: y, Z: z}), "noise", about)
	return ok
}

// defaultClock is the name of the clock that day and night follow in a world.
func (a *API) defaultClock(l *tick.Level) any {
	if id, err := a.clock(l, -1); err == nil && id != registry.None {
		return string(a.data.Reg[clockRegistry].Key(id))
	}
	return nbt.NewCompound()
}

// clockOf is about one clock in a world. A change leaves alone what it does not name.
func (a *API) clockOf(name key.Key) worldField {
	id := a.data.ID(clockRegistry, name)
	if id == registry.None {
		return worldField{get: func(*API, *tick.Level) any { return nbt.NewCompound() }}
	}
	return worldField{
		func(a *API, l *tick.Level) any {
			c := a.game.Clocks.Clock(l, id)
			return nbt.NewCompound().Put("ticks", c.Ticks).Put("rate", c.Rate).PutBool("paused", c.Paused)
		},
		func(a *API, l *tick.Level, v any) bool {
			change, ok := v.(*nbt.Compound)
			if !ok {
				return false
			}
			c := a.game.Clocks.Clock(l, id)
			if ticks, named := change.Int64("ticks"); named {
				c.Ticks, ok = ticks, ticks >= 0
			}
			if rate, named := change.Float64("rate"); named {
				c.Rate = float32(rate)
				ok = ok && c.Rate > 0 && c.Rate <= math.MaxInt32
			}
			if paused, named := change.Bool("paused"); named {
				c.Paused = paused
			}
			if ok {
				a.game.Clocks.SetClock(l, id, c)
			}
			return ok
		},
	}
}
