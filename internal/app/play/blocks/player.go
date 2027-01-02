package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Player is somebody who digs, places and uses blocks.
type Player interface {
	Body() *entity.Entity
	Level() *tick.Level
	Eyes() geom.Vec3
	Sneaking() bool
	// Reach is how far away blocks may be.
	Reach() float64
	// Faced is the yaw that the player had at the end of the last tick.
	Faced() float32
	// Touches is false for blocks near the spawn and beyond the border, which the player may neither click nor dig.
	Touches(at geom.BlockPos) bool
	// Puts is false for blocks that only operators may place or replace. Nobody guards what is beside a block that the player touches.
	Puts(at geom.BlockPos, s registry.State) bool
	// Allowed is Touches and Puts.
	Allowed(at geom.BlockPos, s registry.State) bool
	// Builds is Allowed for everybody but spectators and adventurers.
	Builds(at geom.BlockPos, s registry.State) bool
	// Fits reports whether an adventurer may use what it holds on a block. It is true for others.
	Fits(off bool, on geom.BlockPos) bool
	// Digs is Allowed for breaking a block, for which adventurers need a fitting tool.
	Digs(at geom.BlockPos) bool
	Creative() bool
	Spectator() bool
	// Gone is true as soon as the player has died or left. Its items lie around or are saved then.
	Gone() bool
	// Master is true for operators in creative mode, who may use command blocks and the like.
	Master() bool
	Held(off bool) item.Stack
	SetHeld(off bool, s item.Stack)
	// Hand is the slot of the hotbar that is held.
	Hand() int
	// Slot returns what is in a slot of the hotbar.
	Slot(i int) item.Stack
	SetSlot(i int, s item.Stack)
	// Give puts a stack into the inventory, or on the ground when it is full.
	Give(item.Stack)
	// Has reports whether the inventory holds such an item.
	Has(item.Stack) bool
	Digging() Digging
	Tire(exhaustion float32)
	// Feed fills hunger and saturation, and reports false when the player is not hungry.
	Feed(points int32, saturation float32) bool
	Send(out.Message)
	// Open shows the window of a block. The block says what it is.
	Open(at Place, w Window)
	Sleep(at geom.BlockPos)
	// SetHome is false when that was the place already.
	SetHome(l *tick.Level, at geom.BlockPos) bool
}

// steady is a player whose main hand stays the slot it began with, whatever a listener selects meanwhile.
type steady struct {
	Player
	slot int
}

func (x steady) Hand() int { return x.slot }

func (x steady) Held(off bool) item.Stack {
	if off {
		return x.Player.Held(true)
	}
	return x.Slot(x.slot)
}

func (x steady) SetHeld(off bool, s item.Stack) {
	if off {
		x.Player.SetHeld(true, s)
	} else {
		x.SetSlot(x.slot, s)
	}
}

// Digging is what a player adds to the speed of a tool.
type Digging struct {
	Efficiency float32 // attribute mining_efficiency
	Speed      float32 // attribute block_break_speed
	Submerged  float32 // attribute submerged_mining_speed
	Haste      int     // level of haste or conduit power, 0 without
	Fatigue    int     // level of mining fatigue, 0 without
	UnderWater bool
	OnGround   bool
}

// Tool is how a stack digs.
type Tool struct {
	Rules  []ToolRule // the first one that fits wins
	Speed  float32    // where no rule fits, 1 for a hand
	Wear   int32      // for every block
	Gentle bool       // does not break blocks in creative mode
}

// ToolRule holds for some blocks. Speed is 0 when the rule leaves it open.
type ToolRule struct {
	Blocks block.Set
	Speed  float32
	Drops  int8 // 1 when the tool is good enough, -1 when it is not, 0 when the rule leaves it open
}

func (b *Blocks) toolSpeed(tool *Tool, s state) float32 {
	for i := range tool.Rules {
		if r := &tool.Rules[i]; r.Speed > 0 && b.table.In(s, r.Blocks) {
			return r.Speed
		}
	}
	return max(tool.Speed, 1)
}

// harvests tells whether a block drops something when it is dug with a tool.
func (b *Blocks) harvests(tool *Tool, s state) bool {
	if !b.table.Any(s, registry.NeedsTool) {
		return true
	}
	for i := range tool.Rules {
		if r := &tool.Rules[i]; r.Drops != 0 && b.table.In(s, r.Blocks) {
			return r.Drops > 0
		}
	}
	return false
}

// Window says what a block shows to a player who opens it.
type Window struct {
	Kind WindowKind
	// Entities holds the block entity, and for double chests both, the one of the first rows first.
	Entities [2]*world.BlockEntity
	// Fill lays out the loot of a container and returns its entities anew. Whoever shows the window calls it, unless the container stays shut.
	Fill  func() [2]*world.BlockEntity
	Front bool // the side of a sign
}

type WindowKind uint8

const (
	Crafting WindowKind = iota
	Anvil
	Cartography
	Enchanting
	Grindstone
	Loom
	Smithing
	Stonecutting
	EnderChest
	Container // the block entity says what it is
	Book
	Beacon
	SignText
	CommandEditor
)
