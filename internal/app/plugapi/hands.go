package plugapi

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const noHand = math.MaxUint8

func handOf(off bool) uint8 {
	if off {
		return 1
	}
	return 0
}

func heldBy(p *entities.Player, off bool) item.Stack {
	if off {
		return p.Inventory.Get(inventory.Offhand)
	}
	return p.Inventory.Get(p.Held)
}

// Holding asks before a player selects another slot of the hotbar.
func (a *API) Holding(p *entities.Player, slot int) bool {
	if !a.bus.Wants(event.KindPlayerItemHeld) {
		return true
	}
	e := event.PlayerItemHeld{P: idOf(p.Entity), From: int8(p.Held), To: int8(slot)}
	a.bus.Fire(&e)
	return !e.Cancelled
}

// Swapping asks before a player exchanges what its hands hold. main and off are what they will hold then.
func (a *API) Swapping(p *entities.Player, main, off *item.Stack) bool {
	if !a.bus.Wants(event.KindPlayerSwapHands) {
		return true
	}
	e := event.PlayerSwapHands{P: idOf(p.Entity), Main: *main, Off: *off}
	a.bus.Fire(&e)
	*main, *off = e.Main, e.Off
	return !e.Cancelled
}

// Striking asks before a player begins to hit a block. It reports whether the block may be broken.
func (a *API) Striking(p *entities.Player, at geom.BlockPos, face geom.Face) bool {
	if !a.bus.Wants(event.KindPlayerInteract) {
		return true
	}
	e := event.PlayerInteract{P: idOf(p.Entity), Action: uint8(ActionLeftClickBlock), Held: heldBy(p, false), Block: at, Face: uint8(face),
		UseBlock: uint8(ResultAllow), UseItem: uint8(ResultDefault)}
	a.bus.Fire(&e)
	return !e.Cancelled && e.UseBlock != uint8(ResultDeny)
}

// Waving asks before a player uses an item in the air, or hits the air with it. It reports whether the item does something.
func (a *API) Waving(p *entities.Player, off, hit bool) bool {
	if !a.bus.Wants(event.KindPlayerInteract) {
		return true
	}
	e := event.PlayerInteract{P: idOf(p.Entity), Action: uint8(ActionRightClickAir), Hand: handOf(off), Held: heldBy(p, off), Block: noBlock, Face: noFace,
		UseBlock: uint8(ResultDeny), UseItem: uint8(ResultDefault)}
	if hit {
		e.Action = uint8(ActionLeftClickAir)
	}
	a.bus.Fire(&e)
	return !e.Cancelled && e.UseItem != uint8(ResultDeny)
}

// Meeting asks before a player uses an entity. The plugin API has two events for that, of which listeners to one do not hear the
// other: the first knows the place of the click.
func (a *API) Meeting(p *entities.Player, e *entity.Entity, m in.Interact) bool {
	if !a.bus.Wants(event.KindPlayerInteractEntity) {
		return true
	}
	ok := true
	for _, precise := range [...]bool{true, false} {
		if e.Removed != entity.Alive || a.game.Sessions.Of(p.ID) == nil {
			return false
		}
		x := event.PlayerInteractEntity{P: idOf(p.Entity), ID: idOf(e), Hand: handOf(m.Off), At: m.At, Precise: precise}
		a.bus.Fire(&x)
		ok = ok && !x.Cancelled
	}
	return ok
}

// Pick is an item that a player asks for by pointing at a block or an entity. From is -1 when the player does not have it.
type Pick struct {
	Block    geom.BlockPos
	Entity   *entity.Entity // nil for a block
	Whole    bool           // with everything that the block knows
	From, To int            // slots of the inventory
}

// Picking asks before a picked item comes into the hand.
func (a *API) Picking(p *entities.Player, x item.Stack, about *Pick) bool {
	if !a.bus.Wants(event.KindPlayerPick) {
		return true
	}
	e := event.PlayerPick{P: idOf(p.Entity), Block: about.Block, ID: nobody, It: x, Data: about.Whole, From: int8(about.From), To: int8(about.To)}
	if about.Entity != nil {
		e.ID, e.Block = idOf(about.Entity), noBlock
	}
	a.bus.Fire(&e)
	about.From, about.To = int(e.From), int(e.To)
	return !e.Cancelled
}

// Clicked passes on that a player has used something a plugin has made clickable, such as a button of a dialog.
func (a *API) Clicked(p *entities.Player, m in.ClickAction) {
	if a.bus.Wants(event.KindPlayerCustomClick) {
		a.bus.Fire(&event.PlayerCustomClick{P: idOf(p.Entity), ID: string(m.ID), Data: m.Data})
	}
}

// Passage is what a player finds behind a portal.
type Passage struct {
	To     entities.Place
	Create bool  // a portal is built when there is none
	Search int32 // blocks around the place in which one is looked for
	Reach  int32 // blocks around it in which there may be ground for a new one
}

// Porting asks before a portal takes a player away.
func (a *API) Porting(p *entities.Player, w *Passage, cause string) bool {
	if !a.bus.Wants(event.KindPlayerPortal) {
		return true
	}
	x := event.PlayerPortal{P: idOf(p.Entity), From: a.locOf(p.Entity), To: at(int32(w.To.Level.Index), w.To.Pos, w.To.Rot), Cause: cause, Create: w.Create, Search: w.Search, Reach: w.Reach}
	before := x.To
	a.bus.Fire(&x)
	w.Create, w.Search, w.Reach = x.Create, x.Search, x.Reach
	return !x.Cancelled && a.leads(w, before, x.To)
}

// Sending is Porting for everything that is no player. It comes before anybody looks for the other side.
func (a *API) Sending(e *entity.Entity, w *Passage, cause string) bool {
	if !a.bus.Wants(event.KindEntityPortal) {
		return true
	}
	x := event.EntityPortal{ID: idOf(e), From: a.locOf(e), To: at(int32(w.To.Level.Index), w.To.Pos, w.To.Rot), Through: true, End: cause == entities.ThroughEnd,
		Create: w.Create || cause == entities.ThroughEnd, Search: w.Search, Reach: w.Reach}
	before := x.To
	a.bus.Fire(&x)
	w.Create, w.Search, w.Reach = x.Create, x.Search, x.Reach
	return !x.Cancelled && a.leads(w, before, x.To)
}

// leads takes over where a plugin wants a passage to lead. It fails when nobody can go there, or somebody has closed the world meanwhile.
func (a *API) leads(w *Passage, before, now Loc) bool {
	if now == before {
		return a.open(w.To.Level)
	}
	l, pos, rot, err := a.place(now)
	if err != nil {
		return false
	}
	w.To = entities.Place{Level: l, Pos: pos, Rot: rot}
	return true
}

// Received passes on what a client sends on a channel of plugins.
func (a *API) Received(p *entities.Player, m in.Payload) {
	if a.bus.Wants(event.KindPluginMessage) {
		a.bus.Fire(&event.PluginMessage{P: idOf(p.Entity), Channel: string(m.Channel), Data: m.Data})
	}
}

// Editing is a book with what a player wants to write into it.
type Editing struct {
	Slot     int // -1 for the off hand
	Old, New item.Stack
	Signs    bool
}

// Writing asks before a player changes or signs a book.
func (a *API) Writing(p *entities.Player, x *Editing) bool {
	if !a.bus.Wants(event.KindPlayerEditBook) {
		return true
	}
	e := event.PlayerEditBook{P: idOf(p.Entity), Slot: int32(x.Slot), Old: x.Old, Now: x.New, Signs: x.Signs}
	a.bus.Fire(&e)
	x.New, x.Signs = e.Now, e.Signs
	return !e.Cancelled
}

func (b beings) Naming(p *entities.Player, x *entities.Naming) bool {
	if !b.bus.Wants(event.KindPlayerNameEntity) {
		return true
	}
	e := event.PlayerNameEntity{P: idOf(p.Entity), ID: idOf(x.Of), Name: x.Name, Target: idOf(x.Of), Keeps: x.Stays}
	b.bus.Fire(&e)
	x.Name, x.Stays = e.Name, e.Keeps
	if e.Target != e.ID {
		x.Of, _ = b.entity(e.Target)
	}
	return !e.Cancelled && x.Of != nil
}
