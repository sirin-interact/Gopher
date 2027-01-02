package bind

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Windows shows blocks to players.
type Windows interface {
	Open(p *entities.Player, at blocks.Place, w blocks.Window)
	Sleep(p *entities.Player, at geom.BlockPos)
}

// Hands makes the players of the entity package fit for blocks.
type Hands struct {
	Beings  *Beings
	Windows Windows
	// Allows tells whether a player may touch a block at all. Nil allows it always.
	Allows func(p *entities.Player, at geom.BlockPos) bool
	// Fits tells whether an item is made for a block, as can_place_on or can_break says. Nil forbids everything to adventurers.
	Fits func(l *tick.Level, s item.Stack, breaks bool, at geom.BlockPos) bool
	// Master tells whether somebody may place and break command blocks and the like in creative mode. Nil forbids it always.
	Master func(p *entities.Player) bool
	// Pace returns the levels of haste and mining fatigue, 0 without. It may be nil.
	Pace func(p *entities.Player) (haste, fatigue int)

	masters                             block.Set
	reach, efficiency, speed, submerged registry.ID // attributes
	shapes                              *entity.Shapes
	table                               *block.Table
	spaces                              map[*tick.Level]*entity.Space
}

func NewHands(t *block.Table, b *Beings, w Windows) *Hands {
	d := t.Data
	attribute := func(name string) registry.ID { return d.ID("minecraft:attribute", key.MC(name)) }
	h := &Hands{
		Beings: b, Windows: w, reach: attribute("block_interaction_range"), efficiency: attribute("mining_efficiency"),
		speed: attribute("block_break_speed"), submerged: attribute("submerged_mining_speed"), shapes: entity.NewShapes(d), spaces: map[*tick.Level]*entity.Space{},
		table: t, masters: t.Class("CommandBlock", "JigsawBlock", "StructureBlock", "TestBlock", "TestInstanceBlock"),
	}
	b.hands = h
	return h
}

// Of returns the player as blocks see it.
func (h *Hands) Of(p *entities.Player) blocks.Player { return player{h, p} }

type player struct {
	h *Hands
	p *entities.Player
}

func (x player) slot(off bool) int {
	if off {
		return inventory.Offhand
	}
	return x.p.Held
}

func (x player) Body() *entity.Entity { return x.p.Entity }
func (x player) Level() *tick.Level   { return x.h.Beings.Ents.Level(x.p.Entity) }

func (x player) Eyes() geom.Vec3 {
	at := x.p.Entity.Body.Pos
	at.Y += float64(x.h.Beings.Describe(x.p.Entity).Eyes)
	return at
}

func (x player) Sneaking() bool { return x.p.Entity.Flag(x.h.Beings.flags, sneakingFlag) }

func (x player) value(id registry.ID, fallback float64) float64 {
	if id == registry.None {
		return fallback
	}
	return x.p.Value(id)
}

func (x player) Reach() float64  { return x.value(x.h.reach, 4.5) }
func (x player) Faced() float32  { return x.p.Faced() }
func (x player) Creative() bool  { return x.p.Mode == entities.Creative }
func (x player) Spectator() bool { return x.p.Mode == entities.Spectator }
func (x player) Gone() bool      { return x.p.Dead() || x.p.Entity.Removed != entity.Alive }

func (x player) Builds(at geom.BlockPos, s registry.State) bool {
	return x.p.Mode != entities.Adventure && x.Allowed(at, s)
}

func (x player) Fits(off bool, on geom.BlockPos) bool { return x.fits(off, false, on) }
func (x player) Digs(at geom.BlockPos) bool {
	return x.Allowed(at, block.Air) && x.fits(false, true, at)
}

func (x player) fits(off, breaks bool, at geom.BlockPos) bool {
	return x.p.Mode != entities.Adventure || x.h.Fits != nil && x.h.Fits(x.Level(), x.Held(off), breaks, at)
}

func (x player) Allowed(at geom.BlockPos, s registry.State) bool {
	return x.Touches(at) && x.Puts(at, s)
}

func (x player) Touches(at geom.BlockPos) bool {
	return x.p.Mode != entities.Spectator && (x.h.Allows == nil || x.h.Allows(x.p, at))
}

func (x player) Puts(at geom.BlockPos, s registry.State) bool {
	now, _ := x.Level().Blocks.Get(at)
	if x.h.table.In(s, x.h.masters) || x.h.table.In(now, x.h.masters) {
		return x.Master()
	}
	return true
}

func (x player) Master() bool { return x.Creative() && x.h.Master != nil && x.h.Master(x.p) }

func (x player) Hand() int                      { return x.p.Held }
func (x player) Held(off bool) item.Stack       { return x.p.Inventory.Get(x.slot(off)) }
func (x player) SetHeld(off bool, s item.Stack) { x.p.Inventory.Set(x.slot(off), s) }

func (x player) Slot(i int) item.Stack       { return x.p.Inventory.Get(i) }
func (x player) SetSlot(i int, s item.Stack) { x.p.Inventory.Set(i, s) }

func (x player) Give(s item.Stack) {
	if left := x.p.Inventory.Give(s, x.p.Held); left.Count > 0 {
		x.h.Beings.Throw(x.Level(), x.Eyes(), geom.Vec3{}, left)
	}
}

func (x player) Has(s item.Stack) bool {
	for i := range inventory.PlayerSize {
		if item.Same(x.p.Inventory.Get(i), s) {
			return true
		}
	}
	return false
}

func (x player) Digging() blocks.Digging {
	e := x.p.Entity
	eyes := x.h.Beings.Ents.Eyes(e)
	l := x.Level()
	space := x.h.spaces[l]
	if space == nil {
		space = x.h.shapes.Space(l.Blocks)
		x.h.spaces[l] = space
	}
	wet := space.Immerse(&e.Body, eyes)
	haste, fatigue := 0, 0
	if x.h.Pace != nil {
		haste, fatigue = x.h.Pace(x.p)
	}
	return blocks.Digging{
		Haste: haste, Fatigue: fatigue,
		Efficiency: float32(x.value(x.h.efficiency, 0)), Speed: float32(x.value(x.h.speed, 1)), Submerged: float32(x.value(x.h.submerged, 0.2)),
		UnderWater: wet.EyesWet, OnGround: e.Body.OnGround,
	}
}

func (x player) Tire(exhaustion float32) { x.h.Beings.Ents.Tire(x.p, exhaustion, entities.Mining) }

const fullStomach = 20

func (x player) Feed(points int32, saturation float32) bool {
	if x.p.Food.Level >= fullStomach && x.p.Mode != entities.Creative {
		return false
	}
	x.h.Beings.Ents.Feed(x.p, points, saturation)
	return true
}

func (x player) Send(m out.Message) {
	if x.p.Client != nil {
		x.p.Client.Send(m)
	}
}

func (x player) Open(at blocks.Place, w blocks.Window) { x.h.Windows.Open(x.p, at, w) }
func (x player) Sleep(at geom.BlockPos)                { x.h.Windows.Sleep(x.p, at) }

func (x player) SetHome(l *tick.Level, at geom.BlockPos) bool {
	was, spot := x.p.Home, entities.Spot{Dim: l.Dim.Key, Pos: at}
	return x.h.Beings.Ents.SetHome(x.p, &entities.Home{Spot: spot, Rot: x.p.Entity.Body.Rot}, entities.HomeByAnchor) && (was == nil || was.Spot != spot)
}
