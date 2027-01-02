package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// behavior is what the blocks of one class do. A missing function means that nothing happens.
type behavior struct {
	// place returns the state a player puts down. False means that the block does not fit there.
	place func(l *level, c *placing, s state) (state, bool)
	// merges tells whether one more of the item goes into a block that is there already.
	merges func(l *level, c *placing, s state) bool
	// followed runs after a player placed the block, for the other half of it.
	followed func(l *level, p pos, s state, c *placing)

	stands func(l *level, p pos, s state) bool
	needs  sides                        // where stands looks, all sides when it is zero
	leans  func(l *level, s state) face // instead of needs where the state tells the side
	slow   bool                         // it falls a tick after it lost its hold

	placed   func(l *level, p pos, s, old state, moved bool)
	removed  func(l *level, p pos, s state, moved bool)
	shape    func(l *level, p pos, s state, side face, beside state) state
	diagonal func(l *level, p pos, s state, how change, depth int)
	update   func(l *level, p pos, s state, source registry.ID, moved bool)

	tick      func(l *level, p pos, s state)
	random    func(l *level, p pos, s state)
	tickRead  query // neighbourhood read made by a scheduled tick
	fieldRead query // neighbourhood read made by a random tick
	// idle tells that a random tick changes nothing. Workers call it while the world does not change.
	idle func(l *level, p pos, s state) bool
	// scout is random for workers: it adds only what n, a number drawn by lot, lets the block do.
	scout func(l *level, p pos, s state, n uint64, list []pick) []pick

	use       func(l *level, p pos, s state, c *Click) result
	useWith   func(l *level, p pos, s state, c *Click) result // with the item in the hand
	views     bool                                            // use only opens a window, which spectators may look into
	attacked  func(l *level, p pos, s state, by Player)
	fertilize func(l *level, p pos, s state, by Player) bool // bone meal, reports whether it was used up
	dug       func(l *level, p pos, s state, broken *Broken, by Player)

	power   func(l *level, p pos, s state, side face) int // toward the block on the other side
	strong  func(l *level, p pos, s state, side face) int
	stores  bool // power and strong look into its block entity
	measure func(l *level, p pos, s state) int
	backed  bool // only a comparator at its back can measure it
	event   func(l *level, p pos, s state, a, b uint8) bool

	inside  func(l *level, p pos, s state, e *entity.Entity)
	stepOn  func(l *level, p pos, s state, e *entity.Entity)
	landed  func(l *level, p pos, s state, e *entity.Entity, fallen float64)
	struck  func(l *level, p pos, s state, by *entity.Entity, side face, at geom.Vec3)
	blown   func(l *level, p pos, s state, broken *Broken) // by an explosion that destroyed it
	wrecked func(l *level, p pos, s state, broken *Broken) // by anything else but a player, with its drops
	gusted  func(l *level, p pos, s state)                 // by one that only works blocks

	entity  func(l *level, p pos, s state) entityData
	emptied func(l *level, p pos, s state, e *world.BlockEntity) // when the block and its entity e are gone
	stored  func(l *level, p pos, s state, slot int)             // after a change of its inventory
	read    func(b *Blocks, saved *nbt.Compound) entityData
	run     func(l *level, p pos, s state, e *world.BlockEntity)
	runs    func(l *level, p pos, s state) // power of a rail

	traits  traits
	cabinet cabinet
	grows   face // of vines and the like
	hears   int  // how many blocks away, 0 for nothing
}

// traits tell what a block is to other blocks.
type traits uint64

const (
	keepsEntity traits = 1 << iota // its block entity survives a change between such blocks
	rail
	straightRail
	wire
	diode
	comparator
	observer
	liquid // nothing but a fluid
	fire
	snowLayer
	movingPiston
	pistonBase
	pistonHead
	scaffold
	dripleaf
	dripleafStem
	chorus
	spike
	submerged // grows only in water
	gate
	stairs
	slab
	pane
	wall
	fence
	door
	chest
	leaves
	portal
	powderSnow
	shulkerBox
	hopper
	tripwire
	tripwireHook
	aloof // fences do not reach out to it
	bed
	sign
	skull
	onWallForm  // hangs on a wall while another block of the same item stands
	ceilingForm // hangs from the ceiling
	copperChest
	trapdoor
	bamboo
	bambooSapling
	campfire
	burnable // has a flame that can be lit and put out
	bubbles
	waterPlant
	floating // plants put on water
	explosive
	anvil
	concretePowder
	dragonEgg
	portalFrameBlock
	powerBlock
	sticky
	tall // two blocks high
	cane
	composter
	anchor
	hive
	nylium
	reef // living coral blocks
)

func (b *behavior) is(t traits) bool { return b.traits&t != 0 }

// sides is a set of directions.
type sides uint8

func (s sides) has(f face) bool { return s == 0 || s>>f&1 != 0 }

// watches reports whether a change at a side can take the hold of a block away.
func (k *kind) watches(l *level, s state, side face) bool {
	if k.stands == nil || k.leans != nil && k.leans(l, s) != side {
		return false
	}
	return k.leans != nil || k.needs.has(side)
}

const everyDoor = sides(1<<(geom.East+1) - 1)

const (
	below   = sides(1 << geom.Down)
	above   = sides(1 << geom.Up)
	flat    = sides(1<<geom.North | 1<<geom.South | 1<<geom.West | 1<<geom.East)
	nowhere = sides(1 << 7) // no side: only who places the block asks whether it stands
)

// kind is one block of the version.
type kind struct {
	behavior
	id         registry.ID
	base       state
	entityType registry.ID
	wood       wood
	support    block.Set // what it grows or stands on
	soil       block.Set // what its fruit lies on
	// into is what the block turns into: dead coral, hard concrete, plain dirt, the broken form of an infested stone.
	into state
	// partner is the other block it is made with: head or body of a plant, the fruit of a stem, the wall form of a torch.
	partner, second  state
	other            registry.ID // the head of a body or the body of a head
	bloom            bloomKind
	root             state // the rock that a spike grows from
	thud             string
	number           float32
	delay            int32
	feature          key.Key
	switches         bool // it gives power when something works it
	unheard          bool // sculk does not feel it when hands change it
	shown            bool // clients draw it with the data of its block entity
	bare             bool // and hear of a new one that has none
	lidOpen, lidShut registry.ID
}

func (b *Blocks) learnKinds() {
	b.kinds = make([]kind, len(b.data.Blocks))
	unknown := map[string]bool{}
	for i := range b.data.Blocks {
		info, k := &b.data.Blocks[i], &b.kinds[i]
		behave, ok := classes[info.Class]
		if !ok && !unknown[info.Class] {
			unknown[info.Class] = true
			b.env.Log.Warnf("Blocks of class %s have no behaviour yet, %s and others like it only stand still", info.Class, info.Key)
		}
		if slices.Contains(b.env.Frozen, info.Class) {
			freeze(&behave)
		}
		k.behavior, k.id, k.base, k.entityType = behave, registry.ID(i), info.Default, info.Entity
		if k.entity == nil && info.Entity != registry.None {
			k.entity = plainEntity
		}
		k.shown, k.switches, k.unheard = slices.Contains(shownClasses, info.Class), switches[info.Class], unheard[info.Class]
		k.bare = k.shown && info.Class != "JigsawBlock" && info.Class != "StructureBlock" // these two are never without data
		b.learnExtra(info, k)
	}
	b.learnSupport()
	b.learnAging()
	b.learnForms()
	b.learnBlooms()
}

// freeze takes away what makes a block react to those next to it.
func freeze(b *behavior) {
	b.place, b.shape, b.update, b.stands, b.placed, b.removed, b.tick, b.inside = nil, nil, nil, nil, nil, nil, nil, nil
}

func (b *Blocks) stateOf(name any, fallback state) state {
	if s, ok := name.(string); ok {
		if found, ok := b.table.Find(key.Key(s)); ok {
			return found
		}
	}
	return fallback
}

// wood is what buttons, doors and the like take from their material.
type wood struct {
	byHand, byArrow, everything bool // everything presses the plate, not only mobs

	doorOpen, doorClose, trapOpen, trapClose, plateOn, plateOff, buttonOn, buttonOff, gateOpen, gateClose registry.ID
}

func (b *Blocks) learnExtra(info *registry.Block, k *kind) {
	x := info.Extra
	k.into = k.base
	switch info.Class {
	case "GrassBlock", "MyceliumBlock", "FarmlandBlock", "PathBlock":
		k.into = b.stateOf("minecraft:dirt", k.base) // versions before 26.3 do not name it
	}
	for _, name := range [...]string{"deadBlock", "concrete", "hostBlock", "turnsInto", "baseBlock", "candleBlock", "potted"} {
		k.into = b.stateOf(x[name], k.into)
	}
	k.partner = b.stateOf(x["fruit"], b.stateOf(x["plant"], block.Air))
	k.second = b.stateOf(x["attachedStem"], b.stateOf(x["stem"], block.Air))
	k.number = number(x["growPerTickProbability"], number(x["maxWeight"], number(x["fireDamage"], 0)))
	k.delay = int32(number(x["ticksToStayPressed"], 0))
	k.lidOpen, k.lidShut = b.soundNamed(x["openSound"]), b.soundNamed(x["closeSound"])
	if k.is(spike) {
		k.root, k.thud = b.stateNumber(x["blockToGrowOn"]), spikeThuds[info.Class]
		if k.root == block.Air {
			k.root = b.known.dripstone
		}
	}
	if x["isSticky"] == true {
		k.traits |= sticky
	}
	if s, ok := x["feature"].(string); ok {
		k.feature = key.Key(s)
	}
	set, _ := x["type"].(map[string]any)
	if set == nil {
		return
	}
	gate := set
	if inner, ok := set["setType"].(map[string]any); ok {
		set = inner
	}
	sound := func(from map[string]any, name string) registry.ID { return b.soundNamed(from[name]) }
	k.wood = wood{
		doorOpen: sound(set, "doorOpen"), doorClose: sound(set, "doorClose"), trapOpen: sound(set, "trapdoorOpen"), trapClose: sound(set, "trapdoorClose"),
		plateOn: sound(set, "pressurePlateClickOn"), plateOff: sound(set, "pressurePlateClickOff"),
		buttonOn: sound(set, "buttonClickOn"), buttonOff: sound(set, "buttonClickOff"),
		gateOpen: sound(gate, "fenceGateOpen"), gateClose: sound(gate, "fenceGateClose"),
	}
	k.wood.byHand, _ = set["canOpenByHand"].(bool)
	k.wood.byArrow, _ = set["canButtonBeActivatedByArrows"].(bool)
	k.wood.everything = set["pressurePlateSensitivity"] == "everything"
}

func (b *Blocks) soundNamed(name any) registry.ID {
	s, _ := name.(string)
	return b.data.ID("minecraft:sound_event", key.Key(s))
}

// number reads a number of a document.
func number(v any, fallback float32) float32 {
	switch n := v.(type) {
	case float64:
		return float32(n)
	case int64:
		return float32(n)
	case int:
		return float32(n)
	}
	return fallback
}
