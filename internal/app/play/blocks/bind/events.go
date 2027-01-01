// Package bind connects blocks with entities and with the events of plugins.
package bind

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Events implements blocks.Listener with the events that plugins hear.
type Events struct {
	Bus event.Bus
	// Data names the effects of beacons.
	Data *registry.Data
	// Holder returns the number plugins know the inventory of a block by. Nil leaves out the events of hoppers.
	Holder func(blocks.Place) int32
	// Whole is Holder for both halves of a large chest. Named returns the content of the inventory with a number.
	Whole func(blocks.Place) int32
	Named func(int32) []blocks.Inventory
	// Yields shows plugins the items of a broken block, which are in no level yet, and returns those that they leave. Nil leaves that out.
	Yields func(by *entity.Entity, was blocks.Place, items []*entity.Entity) []*entity.Entity
}

var _ blocks.Listener = Events{}

// Numbers of the plugin API.
const (
	rightClickBlock = 1
	physical        = 4

	resultDeny  = 0
	resultPlay  = 1
	resultAllow = 2

	nobody = -1
	none   = 255 // neither a hand nor a side
)

func hand(off bool) uint8 {
	if off {
		return 1
	}
	return 0
}

// idOf also notes that the plugins know the entity now, so that they are told when it goes.
func idOf(e *entity.Entity) int32 {
	if e == nil {
		return nobody
	}
	e.Seen = true
	return int32(e.ID)
}

// asks tells plugins about something that by is doing, and reports whether by is still there and alive: otherwise its items lie around or are saved, and nothing may come of them any more.
func (l Events) asks(e event.Event, by *entity.Entity) bool {
	x := entities.LivingOf(by)
	lives := x != nil && !x.Dead()
	l.Bus.Fire(e)
	return !lives || !x.Dead() && by.Removed == entity.Alive
}

func idOfPlayer(p blocks.Player) int32 {
	if p == nil {
		return nobody
	}
	return idOf(p.Body())
}

func (l Events) Wants() (f blocks.Frequent) {
	if l.Bus.Wants(event.KindBlockPhysics) {
		f |= blocks.Updates
	}
	if l.Bus.Wants(event.KindBlockRedstone) {
		f |= blocks.Currents
	}
	if l.Bus.Wants(event.KindCook) || l.Bus.Wants(event.KindBrew) || l.Bus.Wants(event.KindWorkBegins) {
		f |= blocks.Works
	}
	if l.Bus.Wants(event.KindGameNoise) {
		f |= blocks.Noises
	}
	if l.Bus.Wants(event.KindBlockHears) {
		f |= blocks.Hearings
	}
	if l.Bus.Wants(event.KindInsideBlock) {
		f |= blocks.Insides
	}
	if l.Yields != nil && l.Bus.Wants(event.KindBlockDrops) {
		f |= blocks.Yields
	}
	if l.Bus.Wants(event.KindFluidLevel) {
		f |= blocks.Levels
	}
	if l.Holder != nil && l.Bus.Wants(event.KindInventoryMoveItem) {
		f |= blocks.Transfers
	}
	if l.Named != nil && l.Bus.Wants(event.KindHopperSearch) {
		f |= blocks.Searches
	}
	if l.Whole != nil && l.Bus.Wants(event.KindHopperChoice) {
		f |= blocks.Offers
	}
	if l.Bus.Wants(event.KindGeyserLifts) {
		f |= blocks.Geysers
	}
	return f
}

func (l Events) Lifted(at blocks.Place, e *entity.Entity, from geom.Vec3, gain float64) {
	l.Bus.Fire(&event.GeyserLifts{ID: idOf(e), W: int32(at.Level.Index), Block: at.Pos, From: from, V: geom.Vec3{Y: gain}})
}

func (l Events) Updating(at blocks.Place, from geom.BlockPos) bool {
	if !l.Bus.Wants(event.KindBlockPhysics) {
		return true
	}
	e := event.BlockPhysics{W: int32(at.Level.Index), Block: at.Pos, Changed: at.State, From: from}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Powering(at blocks.Place, old int, now *int) {
	if !l.Bus.Wants(event.KindBlockRedstone) {
		return
	}
	e := event.BlockRedstone{W: int32(at.Level.Index), Block: at.Pos, Old: uint8(old), Now: uint8(*now)}
	l.Bus.Fire(&e)
	*now = int(e.Now)
}

func (l Events) Damaging(p blocks.Player, at blocks.Place, side geom.Face, instant *bool) bool {
	if !l.Bus.Wants(event.KindBlockDamage) {
		return true
	}
	e := event.BlockDamage{P: idOfPlayer(p), Block: at.Pos, Face: uint8(side), Held: p.Held(false), Instant: *instant}
	l.Bus.Fire(&e)
	*instant = e.Instant
	return !e.Cancelled
}

func (l Events) Breaking(p blocks.Player, b *blocks.Break) bool {
	if !l.Bus.Wants(event.KindBlockBreak) {
		return true
	}
	e := event.BlockBreak{P: idOfPlayer(p), W: int32(b.Level.Index), Block: b.Pos, S: b.State, XP: b.Experience, Drops: b.Drops}
	l.Bus.Fire(&e)
	b.Experience, b.Drops = e.XP, e.Drops
	return !e.Cancelled
}

func (l Events) Placing(p blocks.Player, at blocks.Place, old registry.State, more []blocks.Change, against geom.BlockPos, off bool) bool {
	if !l.Bus.Wants(event.KindBlockPlace) {
		return true
	}
	e := event.BlockPlace{
		P: idOfPlayer(p), W: int32(at.Level.Index), Block: at.Pos, Old: old, S: at.State, More: toSets(more), Against: against, Held: p.Held(off),
		Hand: hand(off), Build: true,
	}
	return l.asks(&e, p.Body()) && !e.Cancelled && e.Build
}

func (l Events) Using(p blocks.Player, at blocks.Place, c *blocks.Click) (block, item bool) {
	if !l.Bus.Wants(event.KindPlayerInteract) {
		return true, true
	}
	e := event.PlayerInteract{
		P: idOfPlayer(p), Action: rightClickBlock, Hand: hand(c.Off), Held: c.Stack, Block: at.Pos, Face: uint8(c.Side), At: c.Cursor,
		UseBlock: resultAllow, UseItem: resultPlay,
	}
	if !l.asks(&e, p.Body()) || e.Cancelled {
		return false, false
	}
	return e.UseBlock != resultDeny, e.UseItem != resultDeny
}

func (l Events) Bursting(p blocks.Player, bed blocks.Place, bang bool) bool {
	why := entities.NotHere
	if bang {
		why = entities.BedExplodes
	}
	if l.Bus.Wants(event.KindPlayerBedEnter) {
		e := event.PlayerBedEnter{P: idOf(p.Body()), Bed: bed.Pos, Result: uint8(why), Use: resultPlay}
		if !l.asks(&e, p.Body()) {
			return false
		}
		if e.Cancelled || e.Use != resultPlay {
			return false
		}
	}
	if !l.Bus.Wants(event.KindBedFail) {
		return true
	}
	e := event.BedFail{P: idOf(p.Body()), Bed: bed.Pos, Result: uint8(why), Explodes: bang}
	if !l.asks(&e, p.Body()) || e.Cancelled {
		return false
	}
	if who, ok := p.Body().Logic.(*entities.Player); ok && e.Note != nil {
		who.Tell(*e.Note, true)
	}
	return e.Explodes || !bang
}

func (l Events) Filling(p blocks.Player, at blocks.Place, clicked geom.BlockPos, side geom.Face, take, off bool, left *item.Stack) bool {
	if !l.Bus.Wants(event.KindPlayerBucket) {
		return true
	}
	e := event.PlayerBucket{P: idOfPlayer(p), Block: at.Pos, Clicked: clicked, Face: uint8(side), Fill: take, Bucket: p.Held(off), Hand: hand(off), Result: *left}
	ok := l.asks(&e, p.Body()) && !e.Cancelled
	*left = e.Result
	return ok
}

func (l Events) Writing(p blocks.Player, at blocks.Place, front bool, lines *[4]text.Text) bool {
	if !l.Bus.Wants(event.KindSignChange) {
		return true
	}
	e := event.SignChange{P: idOfPlayer(p), W: int32(at.Level.Index), Block: at.Pos, Front: front, Lines: lines[:]}
	l.Bus.Fire(&e)
	now := [4]text.Text{}
	copy(now[:], e.Lines)
	*lines = now
	return !e.Cancelled
}

func (l Events) Becoming(at blocks.Place, to registry.State, why blocks.Reason, from geom.BlockPos) bool {
	w := int32(at.Level.Index)
	switch why {
	case blocks.Fades:
		if l.Bus.Wants(event.KindBlockFade) {
			e := event.BlockFade{W: w, Block: at.Pos, S: at.State, To: to}
			l.Bus.Fire(&e)
			return !e.Cancelled
		}
	case blocks.Forms:
		if l.Bus.Wants(event.KindBlockForm) {
			e := event.BlockForm{W: w, Block: at.Pos, S: at.State, To: to, By: nobody}
			l.Bus.Fire(&e)
			return !e.Cancelled
		}
	case blocks.Grows:
		if l.Bus.Wants(event.KindBlockGrow) {
			e := event.BlockGrow{W: w, Block: at.Pos, S: at.State, To: to}
			l.Bus.Fire(&e)
			return !e.Cancelled
		}
	case blocks.Spreads:
		if l.Bus.Wants(event.KindBlockSpread) {
			e := event.BlockSpread{W: w, Block: at.Pos, From: from, To: to}
			l.Bus.Fire(&e)
			return !e.Cancelled
		}
	case blocks.Dries:
		if l.Bus.Wants(event.KindMoisture) {
			e := event.Moisture{W: w, Block: at.Pos, To: to}
			l.Bus.Fire(&e)
			return !e.Cancelled
		}
	}
	return true
}

func (l Events) Forming(at blocks.Place, to registry.State, by *entity.Entity) bool {
	if !l.Bus.Wants(event.KindBlockForm) {
		return true
	}
	e := event.BlockForm{W: int32(at.Level.Index), Block: at.Pos, S: at.State, To: to, By: idOf(by)}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Flowing(at blocks.Place, to geom.BlockPos, side geom.Face) bool {
	if !l.Bus.Wants(event.KindBlockFromTo) {
		return true
	}
	e := event.BlockFromTo{W: int32(at.Level.Index), Block: at.Pos, S: at.State, Face: uint8(side), To: to}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Decaying(at blocks.Place) bool {
	if !l.Bus.Wants(event.KindLeavesDecay) {
		return true
	}
	e := event.LeavesDecay{W: int32(at.Level.Index), Block: at.Pos, S: at.State}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Burning(at blocks.Place, from geom.BlockPos) bool {
	if !l.Bus.Wants(event.KindBlockBurn) {
		return true
	}
	e := event.BlockBurn{W: int32(at.Level.Index), Block: at.Pos, S: at.State, From: from}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Igniting(at blocks.Place, why blocks.Spark, by *entity.Entity, from geom.BlockPos) bool {
	if !l.Bus.Wants(event.KindBlockIgnite) {
		return true
	}
	e := event.BlockIgnite{W: int32(at.Level.Index), Block: at.Pos, Cause: uint8(why), By: idOf(by), From: from}
	return l.asks(&e, by) && !e.Cancelled
}

func locationOf(at blocks.Place) event.Loc {
	return event.Loc{W: int32(at.Level.Index), X: float64(at.Pos.X), Y: float64(at.Pos.Y), Z: float64(at.Pos.Z)}
}

func toSets(changes []blocks.Change) []event.BlockSet {
	list := make([]event.BlockSet, len(changes))
	for i, c := range changes {
		list[i] = event.BlockSet{X: c.Pos.X, Y: c.Pos.Y, Z: c.Pos.Z, S: c.State}
	}
	return list
}

func fromSets(list []event.BlockSet) []blocks.Change {
	changes := make([]blocks.Change, len(list))
	for i, s := range list {
		changes[i] = blocks.Change{Pos: geom.BlockPos{X: s.X, Y: s.Y, Z: s.Z}, State: s.S}
	}
	return changes
}

func (l Events) Growing(g *blocks.Growth) bool {
	if !l.Bus.Wants(event.KindStructureGrow) {
		return true
	}
	e := event.StructureGrow{At: locationOf(g.Place), Species: uint8(g.Species), Bonemeal: g.Fed, P: idOfPlayer(g.By), Blocks: toSets(g.Changes)}
	l.Bus.Fire(&e)
	g.Changes = fromSets(e.Blocks)
	return !e.Cancelled
}

func (l Events) Fertilizing(p blocks.Player, at blocks.Place, changes *[]blocks.Change) bool {
	if !l.Bus.Wants(event.KindBlockFertilize) {
		return true
	}
	e := event.BlockFertilize{P: idOfPlayer(p), W: int32(at.Level.Index), Block: at.Pos, Blocks: toSets(*changes)}
	l.Bus.Fire(&e)
	*changes = fromSets(e.Blocks)
	return !e.Cancelled
}

func (l Events) Moving(at blocks.Place, way geom.Face, extend bool, list []geom.BlockPos) bool {
	if !l.Bus.Wants(event.KindPistonMove) {
		return true
	}
	e := event.PistonMove{W: int32(at.Level.Index), Block: at.Pos, S: at.State, Face: uint8(way), Extend: extend, Blocks: list}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Exploding(b *blocks.Blast) bool {
	w := int32(b.Level.Index)
	if b.Source != nil {
		if !l.Bus.Wants(event.KindEntityExplode) {
			return true
		}
		e := event.EntityExplode{ID: idOf(b.Source), At: event.Loc{W: w, X: b.At.X, Y: b.At.Y, Z: b.At.Z}, Blocks: b.Blocks, Yield: b.Yield, Result: uint8(b.How)}
		l.Bus.Fire(&e)
		b.Blocks, b.Yield = e.Blocks, e.Yield
		return !e.Cancelled
	}
	if !l.Bus.Wants(event.KindBlockExplode) {
		return true
	}
	at := geom.BlockPos{X: floor(b.At.X), Y: floor(b.At.Y), Z: floor(b.At.Z)}
	e := event.BlockExplode{W: w, Block: at, S: b.Block, Result: uint8(b.How), Blocks: b.Blocks, Yield: b.Yield}
	l.Bus.Fire(&e)
	b.Blocks, b.Yield = e.Blocks, e.Yield
	return !e.Cancelled
}

func (l Events) Priming(by *entity.Entity, radius *float32, fire *bool) bool {
	if !l.Bus.Wants(event.KindExplosionPrime) {
		return true
	}
	e := event.ExplosionPrime{ID: idOf(by), Radius: *radius, Fire: *fire}
	l.Bus.Fire(&e)
	*radius, *fire = e.Radius, e.Fire
	return !e.Cancelled
}

func (l Events) Touching(by *entity.Entity, at blocks.Place, to registry.State) bool {
	if by == nil || !l.Bus.Wants(event.KindEntityChangeBlock) {
		return true
	}
	e := event.EntityChangeBlock{ID: idOf(by), W: int32(at.Level.Index), Block: at.Pos, To: to}
	return l.asks(&e, by) && !e.Cancelled
}

func (l Events) Triggering(by *entity.Entity, at blocks.Place) bool {
	if _, ok := by.Logic.(*entities.Player); ok {
		return l.treading(by, at)
	}
	if !l.Bus.Wants(event.KindEntityInteract) {
		return true
	}
	e := event.EntityInteract{ID: idOf(by), W: int32(at.Level.Index), Block: at.Pos}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

// treading is Triggering for players.
func (l Events) treading(by *entity.Entity, at blocks.Place) bool {
	if !l.Bus.Wants(event.KindPlayerInteract) {
		return true
	}
	e := event.PlayerInteract{P: idOf(by), Action: physical, Hand: none, Block: at.Pos, Face: none, UseBlock: resultAllow, UseItem: resultPlay}
	return l.asks(&e, by) && !e.Cancelled && e.UseBlock != resultDeny
}

func (l Events) Dispensing(at blocks.Place, onto *entity.Entity, s *item.Stack, speed *geom.Vec3) bool {
	if !l.Bus.Wants(event.KindBlockDispense) {
		return true
	}
	e := event.BlockDispense{W: int32(at.Level.Index), Block: at.Pos, Onto: idOf(onto), It: *s, Vel: *speed}
	l.Bus.Fire(&e)
	*s, *speed = e.It, e.Vel
	return !e.Cancelled
}

func (l Events) Refilling(at blocks.Place, by *entity.Entity, allowed bool) bool {
	if !l.Bus.Wants(event.KindLootRefill) {
		return allowed
	}
	e := event.LootRefill{P: idOf(by), ID: idOf(nil), W: int32(at.Level.Index), Block: at.Pos, Allowed: allowed}
	l.Bus.Fire(&e)
	return e.Allowed
}

func (l Events) Cooking(at blocks.Place, food item.Stack, meal *item.Stack, recipe key.Key) bool {
	if !l.Bus.Wants(event.KindBlockCook) {
		return true
	}
	e := event.BlockCook{W: int32(at.Level.Index), Block: at.Pos, Source: food, Result: *meal, Recipe: string(recipe)}
	l.Bus.Fire(&e)
	*meal = e.Result
	return !e.Cancelled
}

func (l Events) Transferring(from, to blocks.Place, s *item.Stack, pull bool) bool {
	if l.Holder == nil || !l.Bus.Wants(event.KindInventoryMoveItem) {
		return true
	}
	e := event.InventoryMoveItem{From: numberOf(from, l.Holder), To: numberOf(to, l.Holder), It: *s, Pull: pull}
	l.Bus.Fire(&e)
	*s = e.It
	return !e.Cancelled
}

// numberOf returns the number of an inventory, also of one that a plugin has put in place of another.
func numberOf(at blocks.Place, usual func(blocks.Place) int32) int32 {
	if at.Stash != 0 {
		return at.Stash - 1
	}
	return usual(at)
}

func (l Events) Searching(hopper blocks.Place, at *blocks.Place, pull, found bool) ([]blocks.Inventory, bool) {
	was := int32(nobody)
	if found {
		was = l.Whole(*at)
	}
	e := event.HopperSearch{W: int32(hopper.Level.Index), Hopper: hopper.Pos, At: at.Pos, Pull: pull, I: was}
	if l.Bus.Fire(&e); e.I == was {
		return nil, false
	}
	list := l.Named(e.I)
	if len(list) > 0 {
		at.Stash = e.I + 1
	}
	return list, true
}

func (l Events) Offering(from, to blocks.Place, pull bool, barred *uint64) {
	e := event.HopperChoice{From: numberOf(from, l.Whole), To: numberOf(to, l.Whole), Pull: pull}
	if e.From == nobody || e.To == nobody { // a composter
		return
	}
	l.Bus.Fire(&e)
	*barred = uint64(e.Barred)
}

func (l Events) Advancing(at, list blocks.Place, slot int, next, now item.Stack) bool {
	if l.Whole == nil || !l.Bus.Wants(event.KindPlaylistTurn) {
		return true
	}
	e := event.PlaylistTurn{W: int32(at.Level.Index), Block: at.Pos, List: l.Whole(list), Slot: int32(slot), Next: next, Now: now}
	l.Bus.Fire(&e)
	return !e.Cancelled
}

func (l Events) Storing(p blocks.Player, at blocks.Place, book *item.Stack) bool {
	if !l.Bus.Wants(event.KindLecternInsert) {
		return true
	}
	e := event.LecternInsert{P: idOfPlayer(p), Block: at.Pos, It: *book}
	lives := l.asks(&e, p.Body())
	*book = e.It
	return lives && !e.Cancelled
}

func (l Events) Crafting(at blocks.Place, recipe key.Key, made *item.Stack) bool {
	if !l.Bus.Wants(event.KindCrafterCraft) {
		return true
	}
	e := event.CrafterCraft{W: int32(at.Level.Index), Block: at.Pos, Recipe: string(recipe), Result: *made}
	l.Bus.Fire(&e)
	*made = e.Result
	return !e.Cancelled
}

func (l Events) Collecting(at blocks.Place, dropped *entity.Entity) bool {
	if l.Holder == nil || !l.Bus.Wants(event.KindInventoryPickupItem) {
		return true
	}
	e := event.InventoryPickupItem{I: l.Holder(at), It: idOf(dropped)}
	l.Bus.Fire(&e)
	return !e.Cancelled
}
