// Package in holds what a client can ask for, independent of the protocol version.
package in

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
)

// Message is one decoded packet. It owns its memory.
type Message interface{ in() }

type base struct{}

func (base) in() {}

type (
	// Move covers the four movement packets. Has tells which parts were sent. The numbers need not be finite.
	Move struct {
		base
		Pos              geom.Vec3
		Rot              geom.Rot
		HasPos, HasRot   bool
		OnGround, Bumped bool
	}
	TeleportDone struct {
		base
		ID  int32
		Pos geom.Vec3 // zero before 26.3
		Rot geom.Rot
	}
	TickEnd struct{ base }
	Loaded  struct{ base }
	Input   struct {
		base
		Flags uint8 // 1 forward, 2 back, 4 left, 8 right, 16 jump, 32 sneak, 64 sprint
	}
	VehicleMove struct {
		base
		Pos      geom.Vec3
		Rot      geom.Rot
		OnGround bool
	}
	Command struct { // player command: sprint, sleep, glide ...
		base
		Action PlayerAction
		Data   int32
	}
	Dig struct {
		base
		Action DigAction
		Pos    geom.BlockPos
		Face   geom.Face
		Seq    int32
	}
	UseOn struct {
		base
		Off               bool
		Pos               geom.BlockPos
		Face              geom.Face
		Cursor            [3]float32
		Inside, BorderHit bool
		Seq               int32
	}
	Use struct {
		base
		Off bool
		Rot geom.Rot
		Seq int32
	}
	Attack struct {
		base
		Entity int32
	}
	Interact struct {
		base
		Entity   int32
		Off      bool
		At       geom.Vec3
		Sneaking bool
	}
	Swing struct { // up to 26.2 clients also report the swings of what they use
		base
		Off bool
	}
	HeldSlot struct {
		base
		Slot int16
	}
	Click struct {
		base
		Container, State int32
		Slot             int16
		Button           int8
		Mode             ClickMode
		Changed          map[int16]Claim
		Carried          Claim
	}
	CloseContainer struct {
		base
		Container int32
	}
	ContainerButton struct {
		base
		Container, Button int32
	}
	ToggleSlot struct { // of a crafter
		base
		Slot, Container int32
		On              bool
	}
	CreativeSlot struct {
		base
		Slot int16
		Item item.Stack
	}
	Rename struct {
		base
		Name string
	}
	SignText struct {
		base
		Pos   geom.BlockPos
		Front bool
		Lines [4]string
	}
	BookText struct { // Signed ends the changes to the book and gives it the title
		base
		Slot   int32 // in the inventory of the player, not in a window
		Pages  []string
		Title  string
		Signed bool
	}
	CommandBlock struct {
		base
		Pos                        geom.BlockPos
		Command                    string
		Mode                       uint8 // chain, repeat or impulse
		Track, Conditional, Always bool
	}
	CommandCart struct {
		base
		Entity  int32
		Command string
		Track   bool
	}
	Chat struct {
		base
		Text      string
		Time      int64
		Salt      int64
		Signature *signed.Signature // nil when it is not signed
		Seen      signed.Seen
	}
	RunCommand struct {
		base
		Line   string
		Signed *Signed // nil for a command without a chat message in it
	}
	ChatSession struct {
		base
		signed.Session
	}
	ChatSeen struct { // chat_ack
		base
		Passed int32
	}
	Suggest struct {
		base
		ID   int32
		Line string
	}
	Settings struct {
		base
		Locale         string
		ViewDistance   int8
		ChatMode       uint8
		ChatColors     bool
		SkinParts      uint8
		LeftHanded     bool
		Filter, Listed bool
		Particles      uint8
	}
	Payload struct {
		base
		Channel key.Key
		Data    []byte
	}
	KeepAlive struct {
		base
		ID int64
	}
	Pong struct {
		base
		ID int32
	}
	Ping struct {
		base
		Time int64
	}
	BatchDone struct {
		base
		ChunksPerTick float32
	}
	Abilities struct {
		base
		Flying bool
	}
	Respawn      struct{ base }
	WantStats    struct{ base }
	WantRules    struct{ base }
	ResourcePack struct {
		base
		ID     [16]byte
		Status uint8
	}
	Reconfigured struct{ base } // configuration_acknowledged
	Recipe       struct {
		base
		Container, Display int32
		All                bool
	}
	RecipeBook struct { // the player opened, closed or filtered one of its recipe books
		base
		Book            uint8 // 0 crafting, 1 furnace, 2 blast furnace, 3 smoker
		Open, Filtering bool
	}
	RecipeSeen struct { // the player has looked at a recipe that stood out
		base
		Display int32
	}
	AdvancementTab struct {
		base
		Tab key.Key // "" when the player closed the advancements
	}
	Trade struct {
		base
		Index int32
	}
	Beacon struct {
		base
		Primary, Secondary registry.ID
	}
	PickBlock struct {
		base
		Pos  geom.BlockPos
		Data bool
	}
	PickEntity struct {
		base
		Entity int32
		Data   bool
	}
	BundleItem struct { // the item that a bundle gives out next, -1 for the first one
		base
		Slot, Item int32
	}
	ChooseMode struct { // with the keys of the client
		base
		Mode uint8
	}
	ChooseDifficulty struct {
		base
		Difficulty uint8
	}
	LockDifficulty struct {
		base
		On bool
	}
	SetRules struct { // of the game, as an operator has typed them
		base
		Rules []Rule
	}
	Visit struct { // a spectator goes to somebody
		base
		Who [16]byte
	}
	Spectate struct { // a click of a spectator
		base
		Entity int32
		Named  bool // it hit an entity
	}
	AskBlock struct { // for the data of a block entity
		base
		ID  int32
		Pos geom.BlockPos
	}
	AskEntity struct {
		base
		ID, Entity int32
	}
	StructureBlock struct {
		base
		Pos                 geom.BlockPos
		Deed                uint8 // 0 only changes it, 1 saves, 2 loads, 3 looks for the corners
		Mode                uint8 // save, load, corner, data
		Name, Data          string
		Offset, Size        [3]int8
		Mirror, Turn        uint8
		Integrity           float32
		Seed                int64
		Beings, Air, Strict bool // saves entities, shows air, puts blocks down without shaping them
		Box                 bool // is shown
	}
	Jigsaw struct {
		base
		Pos                geom.BlockPos
		Name, Target, Pool key.Key
		Final, Joint       string
		Selected, Placed   int32 // priorities
	}
	JigsawGenerate struct { // lets the structure of a jigsaw block grow
		base
		Pos    geom.BlockPos
		Levels int32
		Keeps  bool // the jigsaw blocks stay
	}
	TestBlock struct {
		base
		Pos  geom.BlockPos
		Mode uint8 // start, log, fail, accept
		Text string
	}
	CookieReply struct {
		base
		Key  key.Key
		Data []byte
	}
	ClickAction struct {
		base
		ID   key.Key
		Data any
	}
	// Ignored is a valid packet this server has no use for. It still counts for the packet limiter.
	Ignored struct {
		base
		Name string
	}
)

// Claim is what the client believes a slot holds. Hashes are CRC32C component hashes.
type Claim struct {
	Item    registry.ID
	Count   int32
	Added   map[registry.ID]int32
	Removed []registry.ID
}

type ClickMode uint8

const (
	Pickup ClickMode = iota
	QuickMove
	Swap
	Clone
	Throw
	QuickCraft
	PickupAll
)

// DigAction and PlayerAction are neutral. The dialect maps wire ordinals to them by constant name from registry.Data.Enums.
type DigAction uint8

const (
	StartDig DigAction = iota
	ChangeDigDirection
	AbortDig
	FinishDig
	DropStack
	DropOne
	ReleaseUse
	CancelUse
	SwapHands
	Stab
)

type PlayerAction uint8

const (
	StopSleeping PlayerAction = iota
	StartSprint
	StopSprint
	StartRidingJump
	StopRidingJump
	OpenVehicleInventory
	StartGliding
)

// Signed holds the signatures of the chat messages in a command, none when the client has no key.
type Signed struct {
	Time, Salt int64
	Signatures []*signed.Signature
	Seen       signed.Seen
}

// Rule is a game rule with its value as a text.
type Rule struct {
	Name  key.Key
	Value string
}
