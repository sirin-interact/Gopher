package game

import (
	"errors"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/blocks/bind"
	"github.com/sirin-interact/gopher/internal/app/play/blocks/flora"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const gamemasters = 2 // operator level from which on command blocks can be placed

func (g *Game) addBlocks(table *block.Table) (err error) {
	o := &g.opt
	g.beings = bind.NewBeings(o.Data, g.entities, others{g}, g.rand.Uint64())
	env := blocks.Env{
		Data: o.Data, Items: g.goods, Goods: g.goods, Spoils: g.goods, Flora: flora.New(table), Rules: rules{g}, Sky: heavens{g}, Audience: g.publisher,
		Beings: g.beings, Machines: orders{g}, Log: g.log, Active: g.chunks.Active, Regions: g.chunks.Regions, Settings: func(l *tick.Level) blocks.Settings { return g.landOf(l.Dim).settings.Blocks }, Chained: o.Chained, Frozen: o.Frozen, Seed: g.rand.Uint64(), Conceals: g.publisher.Conceals, Structures: g.workStructure, Signs: g.signed, Loud: g.loud,
		SignsAsk: true, Books: g.bookAt, Texts: func(at blocks.Place, t any) any { return g.commands.TextAt(at.Level, at.Pos, t) },
		Feat: g.progress.Feat, Feats: g.feats, Count: g.counts,
		Edges: func(l *tick.Level) (west, north, east, south float64) { return g.landOf(l.Dim).edges() },
	}
	g.goods.Loot.Lucky = o.LuckyLoot
	g.goods.Decided = func(l *tick.Level) *blocks.Settings { return &g.landOf(l.Dim).settings.Blocks }
	env.Listener = mining{blocks.Quiet{}, g}
	if g.api != nil {
		env.Listener = mining{clicks{g.blockEvents(), g}, g}
	}
	env.Listener = g.encounters.Ground(g.progress.Ground(env.Listener))
	if g.blocks, err = blocks.New(env); err != nil {
		return err
	}
	g.entities.SetFeeling(g.blocks)
	g.windows = bind.Screens{Blocks: g.blocks, Ents: g.entities, Log: g.log, Unlocks: g.goods.Unlocks, Rest: furniture{g}, Maps: shelf{g.atlas}, Count: g.counts, Of: func(p *entities.Player) *container.Screen {
		if who := g.byBody[p.ID]; who != nil {
			return who.screen
		}
		return nil
	}}
	if g.opt.Plugins != nil {
		g.windows.Bus = g.opt.Plugins.Bus
	}
	if g.api != nil {
		g.windows.Worn = g.api.Worn
	}
	g.hands = bind.NewHands(g.blocks.Table(), g.beings, windows{g})
	g.hands.Master = func(p *entities.Player) bool {
		s := g.sessions.Of(p.ID)
		return s != nil && s.May(gamemasters, "")
	}
	g.hands.Pace, g.hands.Allows, g.hands.Fits = g.entities.Pace, g.mayTouch, g.goods.Fits
	return nil
}

// windows shows blocks to players.
type windows struct{ *Game }

func (w windows) Open(p *entities.Player, at blocks.Place, what blocks.Window) {
	if w.api != nil && what.Kind == blocks.Container {
		fill := what.Fill
		what.Fill = func() [2]*world.BlockEntity {
			found := fill()
			w.api.HolderOf(at.Level, at.Pos, true)
			return found
		}
	}
	w.Game.windows.Open(p, at, what)
}

func (w windows) Sleep(p *entities.Player, at geom.BlockPos) { w.Game.windows.Sleep(p, at) }

// furniture are the beds, and the windows that do nothing yet.
type furniture struct{ *Game }

func (furniture) Open(*entities.Player, blocks.Place, blocks.Window) {}
func (f furniture) Sleep(p *entities.Player, at geom.BlockPos)       { f.sleep(p, at) }

// others is what blocks do to entities beyond the entity package.
type others struct{ *Game }

// newborns says what is special about beings that blocks bring out.
var newborns = map[key.Key]func() *nbt.Compound{
	"minecraft:sniffer":     func() *nbt.Compound { return nbt.NewCompound().Put("Age", int32(-48000)) },
	"minecraft:happy_ghast": func() *nbt.Compound { return nbt.NewCompound().Put("Age", int32(-24000)) },
	"minecraft:iron_golem":  func() *nbt.Compound { return nbt.NewCompound().PutBool("PlayerCreated", true) },
}

func (o others) Hatch(l *tick.Level, kind key.Key, at geom.Vec3, why string) bool {
	id := o.data.ID("minecraft:entity_type", kind)
	if id == registry.None {
		return false
	}
	if why == blocks.ByPortal {
		return o.leak(l, id, at)
	}
	var data *nbt.Compound
	if special := newborns[kind]; special != nil {
		data = special()
	}
	switch kind {
	case "minecraft:turtle":
		return o.entities.HatchTurtle(l, block.At(at)) != nil
	case "minecraft:copper_golem":
		copper, _ := o.blocks.CopperOf(l, block.At(at))
		data = nbt.NewCompound().Put("weather_state", o.weathered(copper))
	}
	_, err := spawner{o.Game}.bring(l, id, at, geom.Rot{}, data, entities.Reason(why))
	if err != nil && !errors.Is(err, cmds.ErrSummon) {
		o.log.Warnf("%s does not appear: %v", kind, err)
	}
	return err == nil
}

func (o others) Revive(l *tick.Level, at geom.Vec3, yaw float32, name any) bool {
	id := o.data.ID("minecraft:entity_type", "minecraft:copper_golem")
	if id == registry.None {
		return false
	}
	data := nbt.NewCompound()
	if name != nil {
		data.Put("CustomName", name)
	}
	e, err := spawner{o.Game}.bring(l, id, at, geom.Rot{Yaw: yaw}, data, "REANIMATE")
	if err != nil {
		return false
	}
	o.publisher.Nearby(l, e.Body.Pos, soundReach, 0, &out.Sound{ID: o.data.ID("minecraft:sound_event", "minecraft:entity.copper_golem.spawn"), At: at, Entity: -1,
		Range: -1, Source: fromBeings, Volume: 1, Pitch: 1, Seed: o.rand.Int64()})
	return true
}

// weathered tells how old the copper is that a golem is made of.
func (o others) weathered(s registry.State) string {
	name := string(o.data.BlockOf(s).Key)
	for _, age := range [...]string{"exposed", "weathered", "oxidized"} {
		if strings.Contains(name, age) {
			return age
		}
	}
	return "unaffected"
}

func (o others) Release(at blocks.Place, b *blocks.Brood) blocks.Birth {
	why := entities.FromCage
	if b.Trial {
		why = entities.FromTrial
	}
	c := entities.Caged{Being: b.Being, Rules: b.Rules, Reach: b.Reach, Crowd: b.Crowd, Why: why}
	e, crowded := o.entities.Uncage(at.Level, at.Pos, &c)
	switch {
	case c.Refused:
		return blocks.Refused
	case crowded:
		return blocks.Crowded
	case e == nil:
		return blocks.NoRoom
	}
	o.blocks.Track(at.Level, e)
	b.Born = e
	return blocks.Born
}

func (o others) Dispense(at blocks.Place, way geom.Face, kind string, s item.Stack, how *registry.Dispense) (item.Stack, bool) {
	if kind == "spawn_wither_from_wither_skeleton_skull" {
		return s.WithCount(s.Count - 1), o.encounters.DispenseSkull(at, way)
	}
	return o.entities.Dispense(kind, entities.Dispenser{Level: at.Level, At: at.Pos, Way: way, Item: s, How: how})
}

// heavens tells blocks about weather and time.
type heavens struct{ *Game }

func (h heavens) Raining(l *tick.Level) bool    { return h.land(l).sky.raining }
func (h heavens) Thundering(l *tick.Level) bool { return h.land(l).sky.thundering }
func (h heavens) Darkness(l *tick.Level) uint8  { return h.land(l).sky.darkness }

func (h heavens) DayTime(l *tick.Level) int64 {
	if at := h.land(l); at.timed {
		return at.clockOf(at.clock).Ticks
	}
	return 0
}

const (
	dayTicks    = 24000
	mostDark    = 11
	weatherDims = 5.0 / 16 // share of the light of the sky that rain takes away, and thunder once more
)

// darknessAt is what is missing of the light of the sky.
func darknessAt(dayTime int64, wet, dark float32) uint8 {
	day := float64((dayTime%dayTicks+dayTicks)%dayTicks)/dayTicks - 0.25 // 0 at noon
	if day < 0 {
		day++
	}
	// The sun moves faster at dawn and dusk than at noon and midnight.
	turn := day + (0.5-math.Cos(day*math.Pi)/2-day)/3
	light := 0.5 + 2*min(max(math.Cos(turn*2*math.Pi), -0.25), 0.25)
	light *= (1 - float64(wet)*weatherDims) * (1 - float64(dark)*weatherDims)
	return uint8((1 - light) * mostDark)
}

// thisTick is for the input phase, which comes before the simulation counts the tick.
func (g *Game) thisTick() uint64 { return g.now + 1 }

func (g *Game) dig(p *person, m in.Dig) {
	switch m.Action {
	case in.DropOne, in.DropStack:
		p.screen.DropHeld(m.Action == in.DropStack)
	case in.SwapHands:
		g.swapHands(p)
	case in.ReleaseUse:
		if !g.entities.Release(p.body) {
			p.screen.Resend()
		}
	case in.Stab:
		if g.entities.Stab(p.body) {
			g.used(p, false)
		}
	case in.CancelUse:
		g.entities.StopUsing(p.body)
	case in.StartDig:
		l := p.session.Level()
		if p.busy = g.thisTick(); g.api != nil && g.blocks.Reaches(p.hand, m.Pos) && !g.api.Striking(p.body, m.Pos, m.Face) {
			g.blocks.StopDigging(p.hand)
			g.showBlock(p, m.Pos)
			return
		}
		if !p.alive() || p.session.Level() != l { // the client means a block of the world where it was
			return
		}
		if g.pokes(p, false, m.Pos, false) {
			g.blocks.StopDigging(p.hand)
			g.showBlock(p, m.Pos)
			return
		}
		g.blocks.Dig(p.hand, &m)
	default:
		g.blocks.Dig(p.hand, &m)
	}
}

// showBlock corrects a client that has guessed wrong.
func (g *Game) showBlock(p *person, at geom.BlockPos) {
	if s, ok := p.session.Level().Blocks.Get(at); ok && p.session.Viewer().Has(at.Chunk()) && !g.publisher.Conceals(p.session.Level(), at) {
		p.Send(&out.BlockChange{Pos: at, State: s})
	}
}

func (g *Game) swapHands(p *person) {
	if g.api == nil || p.Spectator() {
		p.screen.SwapHands()
		return
	}
	inv, held := p.screen.Inv, p.body.Held
	wasOff, wasMain := inv.Get(inventory.Offhand), inv.Get(held)
	main, off := wasOff, wasMain
	if !g.api.Swapping(p.body, &main, &off) || !p.alive() || held != p.body.Held {
		return
	}
	// What a listener has taken away or changed in the hands themselves must not come back.
	if item.Equal(main, wasOff) {
		main = inv.Get(inventory.Offhand)
	}
	if item.Equal(off, wasMain) {
		off = inv.Get(held)
	}
	inv.Set(held, main)
	inv.Set(inventory.Offhand, off)
}

// useOn lets a player click a block. The client has already used up what it wanted to place.
func (g *Game) useOn(p *person, m in.UseOn) {
	p.click = click{tick: g.thisTick(), off: m.Off, item: true}
	if p.busy = g.thisTick(); g.untouchable(p, &m) {
		return
	}
	held := p.hand.Held(m.Off)
	before, known := p.session.Level().Blocks.Get(m.Pos)
	by := g.blocks.ClickOn(p.hand, &m)
	if by == blocks.Passed && p.click.item && p.alive() && p.hand.Fits(m.Off, m.Pos) && (g.markBanner(p, &m) || g.pokes(p, m.Off, m.Pos, true) || m.Face <= geom.East && g.blocks.Reaches(p.hand, m.Pos) && g.entities.UseOn(p.body, m.Off, m.Pos, m.Face, m.Cursor)) {
		by = blocks.ByItem
		g.counts(p.body.Entity, feat.Used, g.data.Items[held.Item].Key, 1)
	}
	if by != blocks.Passed {
		g.used(p, m.Off)
	}
	if known {
		g.progress.Used(p.body, m.Pos, before, held, p.hand.Held(m.Off), by)
	}
	if !held.Empty() && g.data.Items[held.Item].Block > 0 && item.Equal(held, p.hand.Held(m.Off)) {
		p.screen.Resend()
	}
}

// use lets a player use what it holds. Clients send that also after a click on a block that led to nothing.
func (g *Game) use(p *person, m in.Use) {
	p.busy = g.thisTick()
	if same := p.click.tick == g.thisTick() && p.click.off == m.Off; same && !p.click.item ||
		!same && g.api != nil && !g.api.Waving(p.body, m.Off, false) {
		p.screen.Resend()
		return
	}
	held := p.hand.Held(m.Off)
	if g.blocks.Use(p.hand, m.Off) || p.alive() && (g.beginMap(p, m.Off) || g.studies(p, m.Off) || g.entities.UseItem(p.body, m.Off)) {
		g.used(p, m.Off)
	} else if !held.Empty() {
		p.screen.Resend() // the client may have used it up
	}
}

// click is the last block that a player has clicked.
type click struct {
	tick uint64
	off  bool
	item bool // may be used
}

// clicks remembers whether plugins let a player use an item on a block.
type clicks struct {
	bind.Events
	game *Game
}

func (l clicks) Using(p blocks.Player, at blocks.Place, c *blocks.Click) (block, item bool) {
	block, item = l.Events.Using(p, at, c)
	if who := l.game.personOf(p.Body()); who != nil {
		who.click.item = item
	}
	return block, item
}

// touch lets blocks feel a player who has moved. fallen is how far it was falling before.
func (g *Game) touch(p *person, fallen float64) {
	e, l := p.body.Entity, g.entities.Level(p.body.Entity)
	g.blocks.Inside(l, e)
	if !e.Body.OnGround || !p.alive() || g.entities.Level(e) != l {
		return
	}
	below := block.At(geom.Vec3{X: e.Body.Pos.X, Y: e.Body.Pos.Y - soles, Z: e.Body.Pos.Z})
	if fallen > 0 {
		g.blocks.Land(l, below, e, fallen)
	}
	if e.Removed == entity.Alive && g.entities.Level(e) == l {
		g.blocks.Step(l, below, e)
	}
}

const soles = 0.2 // how far below the feet the block is that carries somebody
