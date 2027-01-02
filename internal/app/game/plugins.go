package game

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/blocks/bind"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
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
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Plugins is what connects the game with a plugin host.
type Plugins struct {
	Bus   event.Bus                         // of the server, which refuses events while no plugin can see them
	Host  func() plugapi.Host               // as it is now
	Touch func(world, x, y, z int32) uint32 // counts a change of a section
	// Worlds is where plugins find the blocks of loaded chunks by themselves. It may be nil.
	Worlds *world.Directory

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
	if g.opt.Plugins == nil {
		return listeners{entities: entities.Quiet{}, commands: typed{g}}
	}
	p := *g.opt.Plugins
	p.Bus = bind.Aside{Bus: p.Bus, Blocks: func() *blocks.Blocks { return g.blocks }}
	g.opt.Plugins = &p
	g.api = plugapi.New(plugapi.Options{Data: g.data, Loop: g.opt.Engine, Now: g.opt.Clock, Bus: p.Bus, Host: p.Host, Touch: p.Touch, Worlds: p.Worlds, Log: g.log})
	g.goods.Found = g.api.Looting
	g.opt.Lists.Ops, g.opt.Lists.Whitelist = g.api.Operators(g.opt.Lists.Ops), g.api.Whitelist(g.opt.Lists.Whitelist)
	return listeners{g.api.Lands(), g.api.Beings(), g.api.Sessions(), g.api.Commands(typed{g})}
}

// PluginsLost gives the players back what they have put into inventories that nobody knows any more.
func (g *Game) PluginsLost() {
	screens := make([]*container.Screen, len(g.people))
	for i, p := range g.people {
		screens[i] = p.screen
	}
	container.Reclaim(screens...)
}

// API is what the plugin host talks to, nil without one.
func (g *Game) API() *plugapi.API { return g.api }

func (g *Game) attachPlugins() {
	o := &g.opt
	g.api.Attach(plugapi.Game{
		Entities: g.entities, Sessions: g.sessions, Publisher: g.publisher, Encode: o.Encode, PostEffects: g.showPostEffects, Items: g.items, Recipes: g.book, RecipesChanged: g.progress.RecipesChanged, Progress: g.progress, Encounters: g.encounters,
		Screen:  func(p *entities.Player) *container.Screen { return g.byBody[p.ID].screen },
		Mount:   g.letOpenMount,
		Sleep:   g.sleep,
		Home:    func(p *entities.Player) (entities.Place, bool) { to, ok, _ := g.home(p); return to, ok },
		Revive:  g.raise,
		Entered: g.blocks.Track,
		Level:   func() *port.LevelInfo { return g.levels.info },
		Worlds:  realm{g},
		Sea:     func(l *tick.Level) int32 { return g.seaLevel(g.land(l)) },
		Seek:    g.askTerrain(), Treasure: g.askTreasure(),
		Players: o.Players, Access: o.Lists, OpLevel: o.OpLevel, Known: o.Known, Properties: g.properties,
		Enforce: g.enforce, WelcomeAs: func(m entities.Mode) { o.Mode = uint8(m) }, Protect: func(blocks int) { o.SpawnProtection = blocks }, PauseAfter: func(seconds int) { g.rest.after = seconds }, Awake: func(on bool) { g.rest.awake = on },
		QuietRemote: o.QuietRemote, Unknown: o.Unknown, Lang: g.lang, Chunks: plugapi.ChunksOf(g.chunks), Blocks: yard{g}, Works: works{g}, Effects: ailments{g}, Commands: g.commands, Crowd: crowd{g}, Rules: rules{g}, Difficulty: rules{g},
		Clocks: timepiece{g, plugapi.SkipCustom}, Sky: skies{g}, Private: curtains{g}, Spawns: spawns{g}, Borders: borders{g}, Saver: saver{g}, Usage: o.Usage, Stop: o.Stop, Restart: o.Restart,
		Statistic: g.statistic, SetStatistic: g.setStatistic,
		Pace: o.Engine, Atlas: g.atlas, Structures: shapes{g}, Nature: nature{g}, Data: g.packsForPlugins(), Spectated: g.spectatedBy, Spectate: g.letSpectate, Maps: shelf{g.atlas}, Boards: g.boards, Seat: func(p *entities.Player) boards.Seat { return g.byBody[p.ID] },
	})
}

func (g *Game) properties() plugapi.Properties {
	p := g.opt.Plugins.Properties
	p.PauseAfter, p.Paused = int32(g.rest.after), g.rest.paused
	p.EnforceWhitelist, p.Mode, p.SpawnProtection = g.opt.Enforced, g.opt.Mode, int32(g.opt.SpawnProtection)
	return p
}

// announceSave tells the plugins about every world that is saved now.
func (g *Game) announceSave() {
	if g.api == nil {
		return
	}
	for _, l := range g.openLevels() {
		g.api.Lands().WorldSaving(l)
	}
}

func (g *Game) windowsOf(p *entities.Player) container.Listener {
	if g.api == nil {
		return nil
	}
	return g.api.Windows(p)
}

func (g *Game) blockEvents() bind.Events {
	holder := func(whole bool) func(blocks.Place) int32 {
		return func(at blocks.Place) int32 {
			if at.Cart != nil {
				return g.api.CargoOf(at.Cart)
			}
			return g.api.HolderOf(at.Level, at.Pos, whole)
		}
	}
	return bind.Events{Bus: g.opt.Plugins.Bus, Data: g.data, Holder: holder(false), Whole: holder(true), Named: func(number int32) (list []blocks.Inventory) {
		for _, v := range g.api.Contents(number) {
			list = append(list, v)
		}
		return list
	}, Yields: g.api.Yielding}
}

// yard is what plugins do to blocks.
type yard struct{ *Game }

func (y yard) Set(l *tick.Level, at geom.BlockPos, s registry.State, physics bool) bool {
	return y.blocks.SetByPlugin(l, at, s, physics)
}

func (y yard) SetAll(l *tick.Level, list []plugapi.BlockSet, physics bool) int {
	changes := make([]blocks.Change, len(list))
	for i, b := range list {
		changes[i] = blocks.Change{Pos: geom.BlockPos{X: b.X, Y: b.Y, Z: b.Z}, State: b.S}
	}
	return y.blocks.SetAll(l, changes, physics)
}

func (y yard) Edit(l *tick.Level, c *world.Column, section int, cells *blocks.Cells) bool {
	return y.blocks.Edit(l, c, section, cells)
}

func (y yard) React(l *tick.Level, c *world.Column, section int, cells *world.Cells, olds *blocks.Cells, settle, neighbours bool) {
	y.blocks.React(l, c, section, cells, olds, settle, neighbours)
}

func (y yard) Notices() []byte { return y.blocks.Notices() }

func (y yard) Unsettled() bool { return y.blocks.Unsettled() }

func (y yard) Fit(l *tick.Level, at geom.BlockPos, s registry.State) registry.State {
	return y.blocks.Fit(l, at, s)
}

func (y yard) Saved(l *tick.Level, at geom.BlockPos) *nbt.Compound { return y.blocks.Saved(l, at) }

func (y yard) Writer(l *tick.Level, at geom.BlockPos) entity.UUID { return y.blocks.Writer(l, at) }

func (y yard) Lend(l *tick.Level, at geom.BlockPos, who entity.UUID) bool {
	return y.blocks.Lend(l, at, who)
}

func (y yard) SetSaved(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool {
	return y.blocks.SetEntityData(l, at, data)
}

func (y yard) Drops(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool, by *entity.Entity) []item.Stack {
	s, ok := l.Blocks.Get(at)
	if !ok || !suits && !y.blocks.Harvests(tool, s) {
		return nil
	}
	return y.goods.Drops(l, nil, &blocks.Broken{Pos: at, State: s, Entity: l.Blocks.Column(at.Chunk()).Entity(at), Tool: tool, By: by})
}

func (y yard) Break(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool) bool {
	return y.blocks.BreakWith(l, at, tool, suits)
}

func (y yard) Explode(l *tick.Level, at geom.Vec3, power float32, fire, breaks bool, source *entity.Entity, hurts bool) bool {
	return y.blocks.Explode(l, blocks.Explosion{At: at, Power: power, Fire: fire, Spares: !breaks, Source: source, Hurts: hurts})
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

func (y yard) Held(l *tick.Level, at geom.BlockPos) *inventory.Inventory {
	held, _ := y.blocks.Held(l, at).(*inventory.Inventory)
	return held
}

func (y yard) Stow(l *tick.Level, at geom.BlockPos, s item.Stack) item.Stack {
	return y.blocks.Stow(l, at, s)
}

// works are what plugins do with blocks and loot besides changing the world.
type works struct{ *Game }

func (w works) Power(l *tick.Level, at geom.BlockPos, side uint8, strong bool) int32 {
	return int32(w.blocks.Power(l, at, geom.Face(side), strong))
}

func (w works) Mine(p *entities.Player, at geom.BlockPos) bool {
	return w.blocks.Mine(w.hands.Of(p), at)
}

func (w works) BreakWhole(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool) bool {
	points := w.blocks.Worth(l, at, tool, suits)
	if !(yard{w.Game}).Break(l, at, tool, suits) {
		return false
	}
	w.entities.Award(l, block.Middle(at), points)
	return true
}

func (w works) Lid(l *tick.Level, at geom.BlockPos, open bool) bool {
	return w.blocks.HoldLid(l, at, open)
}
func (w works) Look(l *tick.Level, at geom.BlockPos, begins bool) {
	if begins {
		w.blocks.Opened(l, at)
	} else {
		w.blocks.Closed(l, at)
	}
}
func (w works) Order(l *tick.Level, at geom.BlockPos, what string, v *nbt.Compound) (any, bool) {
	return w.blocks.Order(l, at, what, v)
}

func (w works) Fertilize(l *tick.Level, at geom.BlockPos) bool { return w.blocks.Fertilize(l, at) }

func (w works) Tree(l *tick.Level, at geom.BlockPos, species uint8, seed int64) ([]plugapi.BlockSet, error) {
	changes, known := w.blocks.Tree(l, at, int(species), rand.New(rand.NewPCG(uint64(seed), 0)))
	if !known {
		return nil, fmt.Errorf("%w: %v is no tree that can grow in this version", plugapi.ErrUnsupported, plugapi.Tree(species))
	}
	list := make([]plugapi.BlockSet, len(changes))
	for i, c := range changes {
		list[i] = plugapi.BlockSet{X: c.Pos.X, Y: c.Pos.Y, Z: c.Pos.Z, S: c.State}
	}
	return list, nil
}

func (w works) EditSign(p *entities.Player, at geom.BlockPos, front bool) bool {
	return w.blocks.EditSign(w.byBody[p.ID].hand, at, front)
}

func (w works) Lectern(l *tick.Level, at geom.BlockPos) *container.Lectern {
	return bind.LecternIn(w.blocks.Machine(l, at))
}

func (w works) HasLoot(table key.Key) bool {
	_, err := w.goods.Loot.Table(table)
	return err == nil
}

func (w works) LootValues(table key.Key) (values []string, known bool) {
	return w.goods.Loot.Values(table)
}

func (w works) Loot(l *tick.Level, at geom.BlockPos, table key.Key, o plugapi.LootOf) ([]item.Stack, error) {
	x := loot.Context{Luck: o.Luck}
	if o.Looted != nil {
		x.This = w.entities.About(o.Looted)
	}
	if o.Killer != nil {
		x.Attacker = w.entities.About(o.Killer)
		_, x.ByPlayer = o.Killer.Logic.(*entities.Player)
	}
	return w.goods.Sample(l, at, table, o.Seed, x)
}

// skies is the weather as plugins see it.
type skies struct{ *Game }

func (w skies) Weather(l *tick.Level) plugapi.Weather {
	s := &w.land(l).sky
	return plugapi.Weather{Raining: s.raining, Thundering: s.thundering, RainFor: s.rain, ThunderFor: s.thunder, ClearFor: s.clear}
}

func (w skies) Darkness(l *tick.Level) uint8 { return w.land(l).sky.darkness }

func (w skies) SetWeather(l *tick.Level, to plugapi.Weather) {
	at := w.land(l)
	s, was := &at.sky, at.sky
	if !s.open {
		return
	}
	defer func() { w.askWeather(at, &was, "PLUGIN") }()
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
	p.Send(c.allClocks(c.land(s.Level())))
}

// drawTime comes after every message about the clocks of the world.
func (g *Game) drawTime(p *person) {
	l := g.land(p.session.Level())
	if !p.curtain.timed || !l.timed {
		return
	}
	m := g.clockMessage(l, l.clock)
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

const stopCommand = "stop"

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
