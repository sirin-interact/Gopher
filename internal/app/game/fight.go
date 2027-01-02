package game

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	heard "github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// addEntities connects the beings with the rest of the game. The blocks and sessions they ask come later.
func (g *Game) addEntities(listener entities.Listener) (err error) {
	spells, err := g.goods.Loot.Spells()
	if err != nil {
		g.log.Warnf("Some enchantments do less than they should: %v", err)
	}
	complained := map[string]bool{}
	g.entities, err = entities.New(entities.Env{
		Data: g.data, Items: g.items, Rules: rules{g}, Audience: audience{g}, Listener: g.encounters.Beings(g.progress.Beings(factions{listener, g})), Spells: spells, Loot: g.goods.Loot, Shops: shops{g}, Stores: stores{g}, Machines: orders{g}, Feats: g.feats, Count: g.counts,
		Sky: heavens{g}, Blasts: ground{g}, Ground: ground{g}, Active: g.chunks.Active, Runs: g.runsAround, Settings: func(l *tick.Level) entities.Settings { return g.land(l).settings.Beings }, Component: g.opt.Component, Travel: g.travel, Parting: g.part, Mourn: g.mourn, Title: g.titled,
		Framed: func(e *entity.Entity, st item.Stack) { g.atlas.Framed(e, st) }, Seek: g.seek,
		Edges:   func(l *tick.Level) (west, north, east, south float64) { return g.land(l).edges() },
		Touches: g.mayTouch,
		NewMode: func() entities.Mode { return entities.Mode(g.opt.Mode) },
		Call: func(e *entity.Entity, function key.Key) {
			if l := g.entities.Level(e); l != nil && g.commands != nil {
				g.commands.RunFunction(g.commands.EntitySource(e, l), function)
			}
		},
		Open: g.openBook,
		Seen: func(st item.Stack) item.Stack { return g.veil.Over(st) },
		Wild: g.wild(), Seed: g.rand.Uint64(), Warn: func(err error) {
			if said := err.Error(); !complained[said] {
				complained[said] = true
				g.log.Warnf("%s", said)
			}
		},
	})
	if err == nil {
		g.hide()
	}
	return err
}

func (g *Game) openBook(p *entities.Player, book item.Stack) (item.Stack, bool) {
	content, _ := g.items.Get(book, g.items.Types.WrittenBookContent)
	written, _ := content.(*nbt.Compound)
	reader, level := g.byBody[p.ID], g.entities.Level(p.Entity)
	if written == nil || reader == nil || level == nil {
		return book, false
	}
	now, changed := g.commands.Book(player{reader}, level, written)
	if !changed {
		return book, false
	}
	return g.items.With(book, g.items.Types.WrittenBookContent, now), true
}

// bookAt fills in a book on a lectern.
func (g *Game) bookAt(at blocks.Place, book item.Stack) item.Stack {
	content, _ := g.items.Get(book, g.items.Types.WrittenBookContent)
	written, _ := content.(*nbt.Compound)
	if now, changed := g.commands.BookAt(at.Level, at.Pos, written); changed {
		return g.items.With(book, g.items.Types.WrittenBookContent, now)
	}
	return book
}

// hide prepares what others do not see of items.
func (g *Game) hide() {
	if g.veil = nil; g.opt.Hidden == nil {
		return
	}
	veil, unknown := g.items.NewVeil(g.opt.Hidden.All, g.opt.Hidden.Models, g.entities.Tint)
	if g.veil = veil; len(unknown) > 0 {
		g.log.Warnf("The settings name data of items that Minecraft %s does not have: %s", g.data.Version.Name, strings.Join(unknown, ", "))
	}
}

// ground is what beings do to blocks.
type ground struct{ *Game }

func (w ground) Change(l *tick.Level, at geom.BlockPos, to registry.State) bool {
	return w.blocks.Set(l, at, to, true)
}

func (w ground) Form(l *tick.Level, at geom.BlockPos, to registry.State, by *entity.Entity, event key.Key) bool {
	return w.blocks.Form(l, at, to, by, event)
}

func (w ground) Measured(l *tick.Level, at geom.BlockPos) { w.blocks.Measured(l, at) }

func (w ground) Explode(l *tick.Level, x entities.Blast) {
	if x.Decay == "" && x.Source != nil {
		x.Decay = w.decayOf(x.Source)
	}
	w.blocks.Explode(l, blocks.Explosion{
		At: x.At, Power: x.Power, Fire: x.Fire, Spares: x.Spares, Source: x.Source, By: x.By, Gust: x.Push, Decay: x.Decay != "" && rules(w).on(l, x.Decay),
		Works: x.Works, Walls: x.Walls, Harm: x.Harm, Small: x.Small, Large: x.Large, Sound: x.Sound,
	})
}

// decayOf names the rule about how much is left of what an entity blows up.
func (w ground) decayOf(source *entity.Entity) key.Key {
	switch w.data.Entities[source.Type].Key {
	case "minecraft:tnt", "minecraft:tnt_minecart":
		return "minecraft:tnt_explosion_drop_decay"
	case "minecraft:end_crystal":
		return "minecraft:block_explosion_drop_decay"
	}
	return "minecraft:mob_explosion_drop_decay"
}

// stores are the chests and hoppers on vehicles.
type stores struct{ *Game }

func (w stores) Hold(slots int) entities.Hold { return inventory.New(w.items, slots) }

func (w stores) Fill(l *tick.Level, vehicle *entity.Entity, table key.Key, seed int64, by *entity.Entity, into entities.Hold) {
	w.goods.Fill(blocks.Place{Level: l, Pos: block.At(vehicle.Body.Pos), Cart: vehicle}, table, seed, by, into)
}

func (w stores) Show(p *entities.Player, vehicle *entity.Entity, v entities.Hold) bool {
	who, content := w.personOf(p.Entity), v.(*inventory.Inventory)
	if who == nil {
		return false
	}
	if w.api != nil {
		w.api.CargoOf(vehicle)
	}
	st := container.Station{Valid: func() bool { return w.entities.Handles(p, vehicle) }}
	title := w.entities.NameOf(vehicle)
	if content.Len() == hopperSlots {
		return who.screen.Open(who.screen.Hopper(st, content), title)
	}
	if p.Mode != entities.Spectator {
		st.Closed = func() { w.rattles(p, vehicle, heard.ContainerClose) }
	}
	window, err := who.screen.Chest(st, content)
	if err != nil || !who.screen.Open(window, title) {
		return false
	}
	if st.Closed != nil {
		w.rattles(p, vehicle, heard.ContainerOpen)
		w.entities.AngerPiglins(p, block.At(vehicle.Body.Pos), true)
	}
	return true
}

// rattles lets sculk hear the chest of a vehicle. Of one that is gone nobody hears anything.
func (w stores) rattles(p *entities.Player, vehicle *entity.Entity, what heard.Event) {
	if l := w.entities.Level(vehicle); l != nil && vehicle.Removed == entity.Alive {
		w.blocks.Noise(l, what, vehicle.Body.Pos, p.Entity, 0)
	}
}

const hopperSlots = 5

// shops shows players what villagers offer.
type shops struct{ *Game }

func (w shops) Open(p *entities.Player, trader *entity.Entity, t *container.Trader) bool {
	who := w.personOf(p.Entity)
	if who == nil {
		return false
	}
	pay := t.Traded
	t.Traded = func(o *item.Offer, gives bool) {
		pay(o, gives)
		w.counts(p.Entity, custom, "minecraft:traded_with_villager", 1)
		w.progress.Happened(p, "minecraft:villager_trade", progress.Happening{Item: o.Result, Entity: trader})
	}
	undo := w.encounters.Haggle(p, t)
	window := who.screen.Merchant(container.Station{
		Valid:  func() bool { return w.entities.Serves(p, trader) },
		Closed: func() { undo(); w.entities.EndTrade(p, trader) },
	}, t)
	if window == nil || !who.screen.Open(window, w.entities.NameOf(trader)) {
		undo()
		return false
	}
	return true
}

// travel takes a player to another place together with its client.
func (g *Game) travel(p *entities.Player, to entities.Place, cause string) bool {
	who := g.personOf(p.Entity)
	if who == nil || who.session == nil {
		return false
	}
	at := session.Place{Level: to.Level, Pos: to.Pos, Rot: to.Rot}
	if to.Nudge {
		at.Relative = session.AllRelative
	}
	return who.session.Teleport(at, cause)
}

// part takes a dying player away from its window, before anybody counts what it leaves.
func (g *Game) part(p *entities.Player) {
	if who := g.personOf(p.Entity); who != nil {
		who.screen.Close(container.Died)
	}
}

// watchesApart is the first protocol in which spectators do not attack what they want to look through.
const watchesApart = 775

func (g *Game) attack(p *person, m in.Attack) {
	p.busy = g.thisTick()
	e := p.session.Level().Ents.ByID(entity.ID(m.Entity))
	if g.meetsItself(p, e) {
		return
	}
	if e != nil && g.entities.Unstrikable(p.body, e) && (!p.Spectator() || g.data.Version.Protocol < watchesApart) {
		g.log.Warnf("Player %s tried to attack an invalid entity", p.body.Name)
		p.session.Kick(command.Translate("multiplayer.disconnect.invalid_entity_attacked"))
		return
	}
	if p.Spectator() {
		g.spectate(p, in.Spectate{Entity: m.Entity, Named: true})
		return
	}
	if e == nil {
		g.encounters.Attack(p.body, entity.ID(m.Entity)) // perhaps a part of a dragon
	} else if !p.session.Viewer().Ignores(e.UUID) && !g.spares(p, e) {
		g.entities.Attack(p.body, e)
	}
}

// meetsItself throws out who hits or clicks itself, which no client does.
func (g *Game) meetsItself(p *person, e *entity.Entity) bool {
	if e != p.body.Entity || p.Spectator() {
		return false
	}
	p.session.Kick(plugapi.WithSelf)
	return true
}

// meet lets a player use an entity, once the plugins have had their say.
func (g *Game) meet(p *person, m in.Interact) {
	e := p.session.Level().Ents.ByID(entity.ID(m.Entity))
	if p.busy = g.thisTick(); g.meetsItself(p, e) || e == nil || e == p.body.Entity || p.Spectator() && !entities.Carries(e) || !g.entities.Reaches(p.body, e) || p.session.Viewer().Ignores(e.UUID) {
		return
	}
	held := p.hand.Held(m.Off)
	if g.api != nil && !g.api.Meeting(p.body, e, m) {
		p.screen.Resend()
		g.missed(p, e, held)
		return
	}
	if e.Removed == entity.Alive && p.alive() && g.entities.Interact(p.body, e, entities.Touch{Off: m.Off, Sneaks: m.Sneaking, At: m.At}) {
		g.used(p, m.Off)
		g.progress.Touched(p.body, e, held)
	} else {
		g.missed(p, e, held)
	}
}

// missed shows a being again that the client of a player has put into its bucket already.
func (g *Game) missed(p *person, e *entity.Entity, held item.Stack) {
	if held.Empty() || e.Removed != entity.Alive {
		return
	}
	if _, _, ok := g.entities.Catches(held, e); ok {
		g.publisher.Renew(g.entities.Level(e), e)
		p.screen.Resend()
	}
}

// steer takes over what the keys of a player ask for.
func (g *Game) steer(p *person, m in.Input) {
	const steering = entities.WantsAhead | entities.WantsBack | entities.WantsLeft | entities.WantsRight | entities.WantsUp | entities.WantsOff
	const sprint = 1 << 6
	keys := m.Flags & (steering | sprint)
	if body := p.body; body.Keys != keys {
		if g.api != nil {
			g.api.Pressing(body, keys)
			if p.body != body || !p.alive() {
				return
			}
		}
		g.entities.SetInput(body, keys)
		if p.body != body {
			return
		}
		p.session.ReportInput(body.Keys)
		if !p.alive() {
			return
		}
	}
	p.tally.sneak(p.body.Flag(g.sharedFlags, bitSneaking), g.now)
	if keys&keyboardDown != 0 && p.camera.of != 0 {
		g.watch(p, nil)
	}
	g.entities.Steer(p.body, keys&steering)
}

// drive follows the vehicle that the client of a player moves, and corrects the client where that cannot be.
func (g *Game) drive(p *person, m in.VehicleMove) {
	v := p.session.Level().Ents.ByID(p.body.Vehicle)
	if v == nil {
		return
	}
	beyond := g.land(p.session.Level()).leaves(v.Body.Pos, m.Pos)
	if beyond {
		g.entities.SetVelocity(v, geom.Vec3{}) // or it drifts on by itself
	}
	if !beyond && g.entities.Drive(p.body, m.Pos, m.Rot, m.OnGround) {
		return
	}
	p.Send(&out.VehicleMove{Pos: v.Body.Pos, Rot: v.Body.Rot})
}
