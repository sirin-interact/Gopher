package game

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/blocks/bind"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Plugins is what connects the game with a plugin host.
type Plugins struct {
	Bus   event.Bus                         // of the server, which refuses events while no plugin can see them
	Host  func() plugapi.Host               // as it is now
	Touch func(world, x, y, z int32) uint32 // counts a change of a section

	Properties plugapi.Properties
}

// listeners are nil where nobody listens.
type listeners struct {
	chunks   chunks.Listener
	entities entities.Listener
	sessions session.Events
	commands session.Commands
}

// addPlugins runs before the parts of the game exist, because they take their listeners when they are made.
func (g *Game) addPlugins() listeners {
	p := g.opt.Plugins
	if p == nil {
		return listeners{entities: entities.Quiet{}, commands: typed{g}}
	}
	g.api = plugapi.New(plugapi.Options{Data: g.data, Loop: g.opt.Engine, Now: g.opt.Clock, Bus: p.Bus, Host: p.Host, Touch: p.Touch, Log: g.log})
	g.opt.Lists.Ops = g.api.Operators(g.opt.Lists.Ops)
	return listeners{g.api.Lands(), g.api.Beings(), g.api.Sessions(), g.api.Commands(typed{g})}
}

// API is what the plugin host talks to, nil without one.
func (g *Game) API() *plugapi.API { return g.api }

func (g *Game) attachPlugins() {
	o := &g.opt
	a := plugapi.Game{
		Entities: g.entities, Sessions: g.sessions, Publisher: g.publisher, Encode: o.Encode, Items: g.items, Recipes: g.book,
		Screen:  func(p *entities.Player) *container.Screen { return g.byBody[p.ID].screen },
		Entered: g.blocks.Track,
		Level:   func() *port.LevelInfo { return g.levels.info },
		Sea:     func(l *tick.Level) int32 { return g.seaLevel(g.land(l)) },
		Players: o.Players, Access: o.Lists, OpLevel: o.OpLevel, Known: o.Known, Properties: func() plugapi.Properties { return o.Plugins.Properties },
		Chunks: plugapi.ChunksOf(g.chunks), Blocks: yard{g}, Effects: ailments{g}, Commands: g.commands, Crowd: crowd{g}, Rules: rules{g}, Difficulty: rules{g},
		Sky: skies{g}, Private: curtains{g}, Spawns: spawns{g}, Borders: borders{g}, Saver: saver{g}, Stop: o.Stop,
		Statistic: g.statistic,
	}
	if g.data.Reg[clockRegistry] != nil {
		a.Clocks = timepiece{g}
	}
	g.api.Attach(a)
}

func (g *Game) windowsOf(p *entities.Player) container.Listener {
	if g.api == nil {
		return nil
	}
	return g.api.Windows(p)
}

func (g *Game) blockEvents() bind.Events {
	return bind.Events{Bus: g.opt.Plugins.Bus, Holder: func(at blocks.Place) int32 { return g.api.HolderOf(at.Level, at.Pos, false) }}
}

// yard is what plugins do to blocks.
type yard struct{ *Game }

func (y yard) Set(l *tick.Level, at geom.BlockPos, s registry.State, physics bool) bool {
	return y.blocks.Set(l, at, s, physics)
}

func (y yard) SetAll(l *tick.Level, list []plugapi.BlockSet, physics bool) int {
	changes := make([]blocks.Change, len(list))
	for i, b := range list {
		changes[i] = blocks.Change{Pos: geom.BlockPos{X: b.X, Y: b.Y, Z: b.Z}, State: b.S}
	}
	return y.blocks.SetAll(l, changes, physics)
}

func (y yard) Saved(l *tick.Level, at geom.BlockPos) *nbt.Compound { return y.blocks.Saved(l, at) }

func (y yard) SetSaved(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool {
	return y.blocks.SetEntityData(l, at, data)
}

func (y yard) Drops(l *tick.Level, at geom.BlockPos, tool item.Stack, by *entity.Entity) []item.Stack {
	s, ok := l.Blocks.Get(at)
	if !ok || !y.blocks.Harvests(tool, s) {
		return nil
	}
	return y.goods.Drops(l, nil, &blocks.Broken{Pos: at, State: s, Entity: l.Blocks.Column(at.Chunk()).Entity(at), Tool: tool, By: by})
}

func (y yard) Break(l *tick.Level, at geom.BlockPos, tool item.Stack) bool {
	drops := y.Drops(l, at, tool, nil)
	if !y.blocks.BreakAt(l, at, false, nil) {
		return false
	}
	for _, s := range drops {
		y.entities.Pop(l, at, s)
	}
	return true
}

func (y yard) Explode(l *tick.Level, at geom.Vec3, power float32, fire, breaks bool, source *entity.Entity) bool {
	return y.blocks.Explode(l, blocks.Explosion{At: at, Power: power, Fire: fire, Spares: !breaks, Source: source})
}

func (y yard) EnchantingPower(l *tick.Level, at geom.BlockPos) int32 {
	return y.blocks.EnchantingPower(l, at)
}

func (y yard) Inventory(l *tick.Level, at geom.BlockPos, whole bool) (parts []*inventory.Inventory) {
	for _, v := range y.blocks.Inventories(l, at, whole) {
		part, ok := v.(*inventory.Inventory)
		if !ok {
			return nil
		}
		parts = append(parts, part)
	}
	return parts
}

// skies is the weather as plugins see it.
type skies struct{ *Game }

func (w skies) Weather(l *tick.Level) plugapi.Weather {
	s := &w.land(l).sky
	return plugapi.Weather{Raining: s.raining, Thundering: s.thundering, RainFor: s.rain, ThunderFor: s.thunder, ClearFor: s.clear}
}

func (w skies) SetWeather(l *tick.Level, to plugapi.Weather) {
	s := &w.land(l).sky
	if !s.open {
		return
	}
	s.raining, s.thundering, s.rain, s.thunder, s.clear = to.Raining, to.Thundering, to.RainFor, to.ThunderFor, to.ClearFor
}

// curtain is a sky that only one player sees.
type curtain struct {
	timed, fixed bool
	ticks        int64 // ahead of the world, or the time when it is fixed
	weathered    bool
	raining      bool
}

type curtains struct{ *Game }

func (c curtains) SetTime(s *session.Player, ticks int64, fixed bool) {
	p := c.personOf(s.Body())
	p.curtain.timed, p.curtain.fixed, p.curtain.ticks = true, fixed, ticks
	c.drawTime(p)
}

func (c curtains) ResetTime(s *session.Player) {
	p := c.personOf(s.Body())
	p.curtain.timed = false
	p.Send(c.allClocks())
}

// drawTime comes after every message about the clocks of the world.
func (g *Game) drawTime(p *person) {
	if !p.curtain.timed {
		return
	}
	id := g.land(p.session.Level()).clock
	if id < 0 || int(id) >= len(g.clocks) {
		return
	}
	m := g.clockMessage(int(id))
	if p.curtain.fixed {
		m.Ticks, m.Partial, m.Rate = p.curtain.ticks, 0, 0
	} else {
		m.Ticks += p.curtain.ticks
	}
	p.Send(&out.Time{Game: g.levels.info.GameTime, Clocks: []out.Clock{m}})
}

func (c curtains) SetWeather(s *session.Player, raining bool) {
	p := c.personOf(s.Body())
	p.curtain.weathered, p.curtain.raining = true, raining
	c.drawWeather(p)
}

func (c curtains) ResetWeather(s *session.Player) {
	p := c.personOf(s.Body())
	p.curtain.weathered = false
	sky := &c.land(s.Level()).sky
	sendRain(p, sky.wet, sky.dark)
}

// drawWeather comes after every message about the weather of the world.
func (g *Game) drawWeather(p *person) {
	if p.curtain.weathered {
		level := float32(0)
		if p.curtain.raining {
			level = 1
		}
		sendRain(p, level, 0)
	}
}

func sendRain(p *person, wet, dark float32) {
	code := uint8(eventNoRain)
	if wet > 0 {
		code = eventRain
	}
	p.Send(&out.Event{Code: code})
	p.Send(&out.Event{Code: eventRainLevel, Value: wet})
	p.Send(&out.Event{Code: eventThunderLevel, Value: dark})
}

// drawCurtains keeps what single players see apart from what everybody was just told.
func (g *Game) drawCurtains(draw func(*person)) {
	if g.api == nil {
		return
	}
	for _, p := range g.people {
		draw(p)
	}
}

const meetingReach = 6 // blocks between the eyes of a player and the box of what it uses

// meet asks the plugins about a click on an entity.
func (g *Game) meet(p *person, m in.Interact) {
	e := p.session.Level().Ents.ByID(entity.ID(m.Entity))
	if p.busy = g.thisTick(); e == nil || e == p.body.Entity || p.Spectator() {
		return
	}
	eyes, box := p.hand.Eyes(), e.Body.Box()
	gap := func(v, low, high float64) float64 { return max(low-v, v-high, 0) }
	x, y, z := gap(eyes.X, box.Min.X, box.Max.X), gap(eyes.Y, box.Min.Y, box.Max.Y), gap(eyes.Z, box.Min.Z, box.Max.Z)
	if x*x+y*y+z*z <= meetingReach*meetingReach {
		g.api.Meeting(p.body, e, m)
	}
}

// hitAir tells the plugins about a swing that is not for a block, an entity or an item.
func (g *Game) hitAir(p *person) {
	if p.busy == g.thisTick() || !g.opt.Plugins.Bus.Wants(event.KindPlayerInteract) || g.facesSomething(p) {
		return
	}
	g.api.Waving(p.body, false, true)
}

func (g *Game) facesSomething(p *person) (found bool) {
	from, way, reach := p.hand.Eyes(), block.Gazing(p.body.Body.Rot), p.hand.Reach()
	to := geom.Vec3{X: from.X + way.X*reach, Y: from.Y + way.Y*reach, Z: from.Z + way.Z*reach}
	l, nearest := p.session.Level(), math.Inf(1)
	block.Walk(from, to, func(at geom.BlockPos) bool {
		s, ok := l.Blocks.Get(at)
		if !ok {
			return false
		}
		for _, box := range g.data.Shapes[g.data.States[s].Outline] {
			if t, _, hit := block.Clip(block.Placed(box, at), from, to); hit {
				nearest = min(nearest, t)
			}
		}
		return math.IsInf(nearest, 1)
	})
	return !math.IsInf(nearest, 1)
}

const (
	stopCommand  = "stop"
	pluginAnswer = "The plugins have answered in the log of the server"
)

// labelOf is the name of the command in a line.
func labelOf(line string) string {
	label, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "/"), " ")
	return strings.ToLower(label)
}

// execute runs a line of the console. The server stops even when the plugins do not answer any more.
func (g *Game) execute(line string) {
	if g.api != nil && labelOf(line) != stopCommand {
		g.api.ConsoleRun(line)
		return
	}
	g.commands.Run(g.commands.ConsoleSource(false), line)
}

func (g *Game) complete(line string) []string {
	if g.api != nil {
		return g.api.ConsoleComplete(line)
	}
	return g.commands.Complete(line)
}

// answer runs a line for somebody far away and returns what was said to it.
func (g *Game) answer(line string) string {
	r := &remote{game: g}
	src := g.commands.ConsoleSource(false)
	src.Sender = r
	if g.api != nil && !knows(g.commands, r, labelOf(line)) {
		g.api.ConsoleRun(line)
		return pluginAnswer
	}
	g.commands.Run(src, line)
	return r.said.String()
}

func knows(c *cmds.Commands, who cmds.Sender, label string) bool {
	return slices.ContainsFunc(c.Names(who), func(name string) bool {
		_, bare, _ := strings.Cut(name, ":")
		return name == label || bare == label
	})
}
