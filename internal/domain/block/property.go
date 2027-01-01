package block

import (
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Property names something that states can tell, independent of the block they belong to.
type Property uint8

const (
	Age Property = iota
	Attached
	Attachment
	Axis
	Berries
	Bites
	Bloom
	Bottom
	CanSummon
	Candles
	Charges
	Conditional
	Cracked
	Crafting
	Delay
	Disarmed
	Distance
	Down
	Drag
	Dusted
	East
	Eggs
	Enabled
	Extended
	Eye
	Facing
	Flowers
	Half
	Hanging
	HasBook
	HasBottle0
	HasBottle1
	HasBottle2
	HasRecord
	Hatch
	Hinge
	Honey
	Hydration
	InWall
	Instrument
	Inverted
	Layers
	Leaves
	Level
	Lit
	Locked
	Mode
	Moisture
	Mount
	Natural
	North
	Note
	Occupied
	Open
	Ominous
	Orientation
	Part
	Persistent
	Phase
	Pickles
	PlaylistMode
	Pose
	Power
	Powered
	Rotation
	Segments
	Shape
	Short
	Shrieking
	SideChain
	SignalFire
	Slot0
	Slot1
	Slot2
	Slot3
	Slot4
	Slot5
	Snowy
	Source
	South
	Stage
	Thickness
	Tilt
	Tip
	TrialState
	Triggered
	Type
	Unstable
	Up
	VaultState
	Vent
	Vertical
	Waterlogged
	West
	properties
)

var propertyNames = [properties]string{
	Age: "age", Attached: "attached", Attachment: "attachment", Axis: "axis", Berries: "berries", Bites: "bites", Bloom: "bloom", Bottom: "bottom", CanSummon: "can_summon",
	Candles: "candles", Charges: "charges", Conditional: "conditional", Cracked: "cracked", Crafting: "crafting", Delay: "delay", Disarmed: "disarmed",
	Distance: "distance", Down: "down", Drag: "drag", Dusted: "dusted", East: "east", Eggs: "eggs", Enabled: "enabled",
	Extended: "extended", Eye: "eye", Facing: "facing", Flowers: "flower_amount", Half: "half", Hanging: "hanging", HasBook: "has_book",
	HasBottle0: "has_bottle_0", HasBottle1: "has_bottle_1", HasBottle2: "has_bottle_2", HasRecord: "has_record", Hatch: "hatch",
	Hinge: "hinge", Honey: "honey_level", Hydration: "hydration", InWall: "in_wall", Instrument: "instrument", Inverted: "inverted",
	Layers: "layers", Leaves: "leaves", Level: "level", Lit: "lit", Locked: "locked", Mode: "mode", Moisture: "moisture", Mount: "face",
	Natural: "natural", North: "north", Note: "note", Occupied: "occupied", Open: "open", Ominous: "ominous", Orientation: "orientation", Part: "part",
	Persistent: "persistent", Phase: "sculk_sensor_phase", Pickles: "pickles", PlaylistMode: "playlist_mode", Pose: "copper_golem_pose", Power: "power", Powered: "powered", Rotation: "rotation",
	Segments: "segment_amount", Shape: "shape", Short: "short", Shrieking: "shrieking", SideChain: "side_chain", SignalFire: "signal_fire", Slot0: "slot_0_occupied",
	Slot1: "slot_1_occupied", Slot2: "slot_2_occupied", Slot3: "slot_3_occupied", Slot4: "slot_4_occupied", Slot5: "slot_5_occupied",
	Snowy: "snowy", Source: "source", South: "south", Stage: "stage", Thickness: "thickness", Tilt: "tilt", Tip: "tip", TrialState: "trial_spawner_state", Triggered: "triggered",
	Type: "type", Unstable: "unstable", Up: "up", VaultState: "vault_state", Vent: "potent_sulfur_state", Vertical: "vertical_direction", Waterlogged: "waterlogged", West: "west",
}

// Values of Axis.
const (
	AxisX = iota
	AxisY
	AxisZ
)

// Values of Half, for doors and plants as well as for stairs and trapdoors.
const (
	Lower = iota
	Upper
)

// Values of Phase.
const (
	PhaseInactive = iota
	PhaseActive
	PhaseCooldown
)

// Values of Type for slabs.
const (
	SlabBottom = iota
	SlabTop
	SlabDouble
)

// Values of Type for chests.
const (
	ChestSingle = iota
	ChestLeft
	ChestRight
)

// Values of Type for pistons and of Mode for comparators.
const (
	PistonNormal = iota
	PistonSticky

	Compare  = 0
	Subtract = 1
)

// Values of Hinge and Part.
const (
	HingeLeft = iota
	HingeRight

	Foot = 0
	Head = 1
)

// Values of Mount.
const (
	OnFloor = iota
	OnWall
	OnCeiling
)

// Values of Attachment.
const (
	BellFloor = iota
	BellCeiling
	BellWall
	BellBetween
)

// Values of the four sides of redstone wire and of walls.
const (
	WireNone = iota
	WireSide
	WireUp

	WallNone = 0
	WallLow  = 1
	WallTall = 2
)

// Values of Shape for stairs.
const (
	StairStraight = iota
	StairInnerLeft
	StairInnerRight
	StairOuterLeft
	StairOuterRight
)

// Values of Shape for rails.
const (
	RailNorthSouth = iota
	RailEastWest
	RailUpEast
	RailUpWest
	RailUpNorth
	RailUpSouth
	RailSouthEast
	RailSouthWest
	RailNorthWest
	RailNorthEast
)

// Values of Thickness.
const (
	SpikeMerged = iota
	SpikeTip
	SpikeFrustum
	SpikeMiddle
	SpikeBase
)

// Values of Leaves of bamboo.
const (
	BambooBare = iota
	BambooSmall
	BambooLarge
)

// Values of Tilt.
const (
	TiltNone = iota
	TiltUnstable
	TiltPartial
	TiltFull
)

// Values of Vent.
const (
	VentDry = iota
	VentWet
	VentDormant
	VentErupting
	VentContinuous
)

// Values of VaultState and TrialState.
const (
	VaultInactive = iota
	VaultActive
	VaultUnlocking
	VaultEjecting

	TrialInactive = 0
	TrialWaiting  = 1
	TrialActive   = 2
	TrialEmptied  = 3
	TrialRewards  = 4
	TrialCooling  = 5
)

// Values of SideChain.
const (
	Unconnected = iota
	ChainRight
	ChainCenter
	ChainLeft
)

type words map[string]uint8

var faceWords = words{
	"down": uint8(geom.Down), "up": uint8(geom.Up), "north": uint8(geom.North), "south": uint8(geom.South), "west": uint8(geom.West), "east": uint8(geom.East),
}

var sideWords = words{"true": 1, "none": WireNone, "side": WireSide, "up": WireUp, "low": WallLow, "tall": WallTall}

// vocabulary holds the numbers of values that are neither numbers nor true and false.
var vocabulary = map[Property]words{
	Attachment: {"floor": BellFloor, "ceiling": BellCeiling, "single_wall": BellWall, "double_wall": BellBetween},
	Axis:       {"x": AxisX, "y": AxisY, "z": AxisZ},
	Facing:     faceWords,
	Vertical:   faceWords,
	Half:       {"lower": Lower, "bottom": Lower, "upper": Upper, "top": Upper},
	Hinge:      {"left": HingeLeft, "right": HingeRight},
	Part:       {"foot": Foot, "head": Head},
	Mount:      {"floor": OnFloor, "wall": OnWall, "ceiling": OnCeiling},
	Mode:       {"compare": Compare, "subtract": Subtract},
	East:       sideWords, North: sideWords, South: sideWords, West: sideWords,
	Type: {
		"bottom": SlabBottom, "top": SlabTop, "double": SlabDouble,
		"single": ChestSingle, "left": ChestLeft, "right": ChestRight,
		"normal": PistonNormal, "sticky": PistonSticky,
	},
	Shape: {
		"straight": StairStraight, "inner_left": StairInnerLeft, "inner_right": StairInnerRight, "outer_left": StairOuterLeft, "outer_right": StairOuterRight,
		"north_south": RailNorthSouth, "east_west": RailEastWest, "ascending_east": RailUpEast, "ascending_west": RailUpWest,
		"ascending_north": RailUpNorth, "ascending_south": RailUpSouth, "south_east": RailSouthEast, "south_west": RailSouthWest,
		"north_west": RailNorthWest, "north_east": RailNorthEast,
	},
	Thickness:  {"tip_merge": SpikeMerged, "tip": SpikeTip, "frustum": SpikeFrustum, "middle": SpikeMiddle, "base": SpikeBase},
	Leaves:     {"none": BambooBare, "small": BambooSmall, "large": BambooLarge},
	Tilt:       {"none": TiltNone, "unstable": TiltUnstable, "partial": TiltPartial, "full": TiltFull},
	Vent:       {"dry": VentDry, "wet": VentWet, "dormant": VentDormant, "erupting": VentErupting, "continuous": VentContinuous},
	Phase:      {"inactive": PhaseInactive, "active": PhaseActive, "cooldown": PhaseCooldown},
	VaultState: {"inactive": VaultInactive, "active": VaultActive, "unlocking": VaultUnlocking, "ejecting": VaultEjecting},
	TrialState: {
		"inactive": TrialInactive, "waiting_for_players": TrialWaiting, "active": TrialActive, "waiting_for_reward_ejection": TrialEmptied,
		"ejecting_reward": TrialRewards, "cooldown": TrialCooling,
	},
	SideChain: {"unconnected": Unconnected, "right": ChainRight, "center": ChainCenter, "left": ChainLeft},
}

const (
	mostValues = 32
	unused     = 0xFF
)

// coding translates between the values of a property in this package and their places in the version.
type coding struct {
	value [mostValues]uint8 // by place
	place [mostValues]uint8 // by value, unused for values the block does not have
}

func newCoding(p Property, values []string) *coding {
	c := &coding{}
	for i := range c.place {
		c.place[i] = unused
	}
	for i, word := range values {
		v := uint8(i)
		if n, ok := vocabulary[p][word]; ok {
			v = n
		} else if word == "true" || word == "false" {
			v = 0
			if word == "true" {
				v = 1
			}
		} else if n, err := strconv.ParseUint(word, 10, 8); err == nil && n < mostValues {
			v = uint8(n)
		}
		c.value[i], c.place[v] = v, uint8(i)
	}
	return c
}

// field is one property in the layout of a block. Size is zero when the block lacks it.
type field struct {
	stride, size uint32
	turn         uint32 // 2^32 / (stride * size), rounded up
	code         *coding
}

func newField(stride, size uint32, code *coding) field {
	run := uint64(stride) * uint64(size)
	return field{stride, size, uint32((1<<32 + run - 1) / run), code}
}

// digit is n / stride % size without a division: n * turn keeps, as a share of 2^32, how far n is in its run of stride * size states.
// Blocks have at most 2^16 states, for which this is exact.
func (f *field) digit(n uint32) uint32 { return uint32(uint64(n*f.turn) * uint64(f.size) >> 32) }

// layout tells where the properties of a block are. Blocks with the same ones share it.
type layout struct {
	fields   [properties]field
	has      []Property
	complete bool // has lists all properties of the block
}

func newLayout(b *registry.Block) (*layout, bool) {
	l := &layout{}
	for i := range b.Props {
		p := &b.Props[i]
		if len(p.Values) > mostValues {
			return nil, false
		}
		for name, word := range propertyNames {
			if word == p.Name {
				l.fields[name] = newField(uint32(p.Stride), uint32(len(p.Values)), newCoding(Property(name), p.Values))
				l.has = append(l.has, Property(name))
			}
		}
	}
	l.complete = len(l.has) == len(b.Props)
	return l, true
}
