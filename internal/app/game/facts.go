package game

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// facts are what the datapacks may ask about the server.
type facts struct{ *Game }

var _ loot.Server = facts{}

func (f facts) Score(e *entity.Entity, objective string) (int32, bool) {
	return population{f.Game}.Score(e, objective)
}

func (f facts) ScoreOf(holder, objective string) (int32, bool) {
	return f.commands.ScoreOf(holder, objective)
}

func (f facts) Storage(name key.Key) *nbt.Compound          { return f.commands.Storage(name) }
func (f facts) Save(e *entity.Entity) *nbt.Compound         { return population{f.Game}.Save(e) }
func (f facts) Team(e *entity.Entity) string                { return population{f.Game}.Team(e) }
func (f facts) Luck(e *entity.Entity) float32               { return f.entities.Luck(e) }
func (f facts) About(e *entity.Entity) loot.Entity          { return f.entities.About(e) }
func (f facts) Learned(e *entity.Entity, name key.Key) bool { return f.progress.Knows(e, name) }

func (f facts) Advanced(e *entity.Entity, advancement key.Key, criterion string) bool {
	return f.progress.Has(e, advancement, criterion)
}

func (f facts) Name(e *entity.Entity) any {
	if name, ok := (population{f.Game}).CustomName(e); ok {
		return name.Value
	}
	return nil
}

func (f facts) Profile(e *entity.Entity) *nbt.Compound {
	p := f.personOf(e)
	if p == nil {
		return nil
	}
	who := p.session.Profile()
	c := nbt.NewCompound().Put("id", entity.UUID(who.ID).Ints()).Put("name", who.Name)
	if len(who.Properties) > 0 {
		list := nbt.NewList(nbt.CompoundKind)
		for _, q := range who.Properties {
			one := nbt.NewCompound().Put("name", q.Name).Put("value", q.Value)
			if q.Signature != "" {
				one.Put("signature", q.Signature)
			}
			list.Append(one)
		}
		c.Put("properties", list)
	}
	return c
}

func (f facts) Effect(e *entity.Entity, id registry.ID) (level, ticks int32, ambient, visible, ok bool) {
	l := entities.LivingOf(e)
	if l == nil {
		return 0, 0, false, false, false
	}
	x, ok := l.Affected(id)
	return x.Level, x.Ticks, x.Flags&entities.Ambient != 0, x.Flags&entities.Visible != 0, ok
}

func (f facts) Speed(e *entity.Entity) (geom.Vec3, float64) {
	fallen := 0.0
	if l := entities.LivingOf(e); l != nil {
		fallen = l.Fallen
	}
	if p, ok := e.Logic.(*entities.Player); ok {
		return p.Pace(), fallen
	}
	return e.Body.Vel, fallen
}

func (f facts) Target(e *entity.Entity) *entity.Entity {
	if l := f.entities.Level(e); l != nil {
		return l.Ents.ByID(entities.TargetOf(e))
	}
	return nil
}

func (f facts) Slot(e *entity.Entity, n int) (item.Stack, bool) { return gear{f.Game}.Slot(e, n) }

func (f facts) Statistic(e *entity.Entity, kind, name key.Key) int32 {
	if p, ok := e.Logic.(*entities.Player); ok && f.personOf(e) != nil {
		return f.statistic(p, kind, name)
	}
	return 0
}

// levelOf returns the level that a condition looks at, or nil.
func levelOf(w loot.World) *tick.Level {
	if s, ok := w.(interface{ Place() *tick.Level }); ok {
		return s.Place()
	}
	return nil
}

func (f facts) Time(w loot.World, clock key.Key) (int64, bool) {
	l := levelOf(w)
	if l == nil {
		return 0, false
	}
	if clock == "" {
		return heavens{f.Game}.DayTime(l), true
	}
	at := f.land(l)
	for i, name := range f.clockNames() {
		if name == clock && i < len(at.clocks) {
			return at.clocks[i].Ticks, true
		}
	}
	return 0, false
}

func (f facts) Light(w loot.World, at geom.BlockPos) int32 {
	l := levelOf(w)
	if l == nil {
		return 0
	}
	c := l.Blocks.Column(at.Chunk())
	if c == nil {
		return 0
	}
	sky := int32(c.LightAt(world.Sky, at.X, at.Y, at.Z)) - int32(heavens{f.Game}.Darkness(l))
	return max(sky, int32(c.LightAt(world.Glow, at.X, at.Y, at.Z)))
}

func (f facts) BlockData(w loot.World, at geom.BlockPos) *nbt.Compound {
	if l := levelOf(w); l != nil {
		return f.blocks.Saved(l, at)
	}
	return nil
}

func (f facts) Resolve(text any, as *entity.Entity) any {
	var l *tick.Level
	if as != nil {
		l = f.entities.Level(as)
	}
	return f.commands.Resolve(text, as, l)
}

// Attribute returns what the surroundings of a place say at this time and in this weather.
func (f facts) Attribute(w loot.World, at geom.Vec3, name key.Key) any {
	l := levelOf(w)
	if l == nil {
		return nil
	}
	if f.ambience == nil {
		f.ambience = ambience.New(f.data)
	}
	now := f.present(l)
	now.Biome = (sites.Site{Level: l, Data: f.data}).Biome(command.BlockAt(at))
	return f.ambience.Attribute(name).Value(&now)
}

// present is a dimension at this time and in this weather, as far as that has come.
func (g *Game) present(l *tick.Level) ambience.Scene {
	sky := &g.land(l).sky
	return ambience.Scene{Dimension: l.Dim.Type, Biome: registry.None, Rain: float64(sky.wet), Thunder: float64(sky.dark),
		Clock: func(clock key.Key) int64 { return g.entities.DayTime(l, clock) }}
}

// darkness is what is missing of the light of the sky.
func (g *Game) darkness(l *tick.Level) uint8 {
	now := g.present(l)
	return ambience.Darkness(g.skyLight.Number(&now))
}
