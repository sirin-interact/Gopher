// Package out holds what the server can tell a client, independent of the protocol version.
package out

import (
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Message is always passed as a pointer so that hot messages can be reused by a worker.
type Message interface{ out() }

type base struct{}

func (*base) out() {}

type (
	Login struct {
		base
		Entity                              int32
		Hardcore                            bool
		Worlds                              []key.Key
		MaxPlayers, View, Simulation        int32
		ReducedDebug, DeathScreen, Crafting bool
		Spawn                               Spawn
		Online, SecureChat                  bool
	}
	Respawn struct {
		base
		Spawn Spawn
		Keep  uint8 // 1 attributes, 2 metadata
	}
	Event struct { // game_event
		base
		Code  uint8
		Value float32
	}
	Position struct {
		base
		ID       int32
		Pos, Vel geom.Vec3
		Rot      geom.Rot
		Relative int32
	}
	Abilities struct {
		base
		Flags     uint8
		Fly, Walk float32
	}
	Center struct {
		base
		X, Z int32
	}
	ViewDistance struct {
		base
		Chunks int32
	}
	SimulationDistance struct {
		base
		Chunks int32
	}
	BatchStart struct{ base }
	BatchEnd   struct {
		base
		Chunks int32
	}
	ForgetChunk struct {
		base
		Pos geom.ChunkPos
	}
	BlockChange struct {
		base
		Pos   geom.BlockPos
		State registry.State
	}
	SectionChange struct {
		base
		X, Y, Z int32
		Cells   []Cell
	}
	BlockAck struct {
		base
		Seq int32
	}
	BlockEntityData struct {
		base
		Pos  geom.BlockPos
		Type registry.ID
		Data any
	}
	BlockEvent struct {
		base
		Pos   geom.BlockPos
		A, B  uint8
		Block registry.ID
	}
	BreakProgress struct {
		base
		Entity int32
		Pos    geom.BlockPos
		Stage  int8
	}
	WorldEvent struct {
		base
		Code   registry.LevelEvent
		Pos    geom.BlockPos
		Data   int32
		Global bool
	}
	Light struct {
		base
		Pos                 geom.ChunkPos
		SkyMask, GlowMask   []uint64
		SkyEmpty, GlowEmpty []uint64
		Sky, Glow           [][]byte
	}
	AddEntity struct {
		base
		ID      int32
		UUID    [16]byte
		Type    registry.ID
		Pos     geom.Vec3
		Vel     geom.Vec3
		Rot     geom.Rot
		HeadYaw float32
		Data    int32
	}
	RemoveEntities struct {
		base
		IDs []int32
	}
	EntityMove struct { // linear form only
		base
		ID         int32
		DX, DY, DZ int16
		Rot        geom.Rot
		HasPos     bool
		HasRot     bool
		OnGround   bool
	}
	EntitySync struct {
		base
		ID       int32
		Pos, Vel geom.Vec3
		Rot      geom.Rot
		HeadYaw  float32
		OnGround bool
	}
	EntityHead struct {
		base
		ID  int32
		Yaw float32
	}
	EntityVelocity struct {
		base
		ID  int32
		Vel geom.Vec3
	}
	EntityImpulse struct { // explosion knockback for its own player; a field of Explosion before 26.4
		base
		ID  int32
		Vel geom.Vec3
	}
	EntityData struct {
		base
		ID     int32
		Type   registry.ID // selects the metadata table
		Fields []Field
	}
	EntityStatus struct {
		base
		ID   int32
		Code registry.EntityEvent
	}
	Equipment struct {
		base
		ID    int32
		Slots []EquipmentSlot
	}
	Attributes struct {
		base
		ID     int32
		Values []Attribute
	}
	Passengers struct {
		base
		ID     int32
		Riders []int32
	}
	Leash struct {
		base
		ID     int32
		Holder int32 // 0 for nobody
	}
	Animation struct {
		base
		ID   int32
		Code uint8 // SwingMain and following
	}
	Hurt struct {
		base
		ID            int32
		Type          registry.ID
		Cause, Direct int32 // entity ids, -1 = none
		At            *geom.Vec3
	}
	HurtTilt struct { // shakes the view of a player that is hit
		base
		ID  int32
		Yaw float32 // where the hit comes from, relative to the view
	}
	Dying struct { // what the screen of a dead player says
		base
		ID      int32
		Message text.Text
	}
	CombatBegins struct{ base } // a being has hurt the player
	CombatEnds   struct {       // because nothing has hurt it for a while, or it has died
		base
		Ticks int32 // that it took
	}
	Difficulty struct {
		base
		Level  uint8
		Locked bool
	}
	ServerInfo struct {
		base
		MOTD text.Text
		Icon []byte // PNG, may be empty
	}
	Effect struct {
		base
		ID        int32
		Effect    registry.ID
		Amplifier int32
		Duration  int32
		Flags     uint8
	}
	RemoveEffect struct {
		base
		ID     int32
		Effect registry.ID
	}
	// Cooldown keeps the items of a group from being used for some ticks, 0 ends that.
	Cooldown struct {
		base
		Group key.Key
		Ticks int32
	}
	// VehicleMove corrects a client that moves the vehicle of its player.
	VehicleMove struct {
		base
		Pos geom.Vec3
		Rot geom.Rot
	}
	Pickup struct {
		base
		Item, By, Count int32
	}
	Health struct {
		base
		Health, Saturation float32
		Food               int32
	}
	Experience struct {
		base
		Bar          float32
		Level, Total int32
	}
	HeldSlot struct {
		base
		Slot int32
	}
	OpenScreen struct {
		base
		Container int32
		Menu      registry.ID
		Title     text.Text
	}
	MountScreen struct { // mount_screen_open
		base
		Container, Columns, Mount int32 // columns of three slots
	}
	CloseScreen struct {
		base
		Container int32
	}
	Contents struct {
		base
		Container, State int32
		Items            []item.Stack
		Carried          item.Stack
	}
	Slot struct {
		base
		Container, State int32
		Slot             int16
		Item             item.Stack
	}
	CursorItem struct {
		base
		Item item.Stack
	}
	ContainerProperty struct {
		base
		Container   int32
		Prop, Value int16
	}
	Offers struct { // merchant_offers
		base
		Container         int32
		List              []item.Offer
		Level, XP         int32
		Progress, Restock bool // show the level bar, sold out offers come back
	}
	SystemChat struct {
		base
		Text      text.Text
		ActionBar bool
	}
	ActionBar struct {
		base
		Text text.Text
	}
	// PlayerChat has a type of None when Shown is the whole line. The network adapter puts in what is different for every connection.
	PlayerChat struct {
		base
		Proof   *signed.Message // that the player has said this, nil when nobody can check it
		Sender  [16]byte
		Content string
		Time    int64
		Salt    int64
		Shown   *text.Text
		Type    registry.ID
		Name    text.Text
		Target  *text.Text
	}
	DisguisedChat struct { // looks like chat, but a client does not ask for a signature
		base
		Text   text.Text
		Type   registry.ID
		Name   text.Text
		Target *text.Text
	}
	DeleteChat struct {
		base
		Signature *signed.Signature
	}
	Title struct {
		base
		Title, Subtitle *text.Text
		In, Stay, Out   int32
		Times, Clear    bool
		Reset           bool
	}
	TabHeader struct {
		base
		Header, Footer text.Text
	}
	PlayerInfo struct {
		base
		Mask    uint8
		Entries []InfoEntry
	}
	PlayerInfoRemove struct {
		base
		IDs [][16]byte
	}
	BossBar struct {
		base
		ID    [16]byte
		Op    uint8 // 0 add, 1 remove, 2 progress, 3 title, 4 style, 5 flags
		Title text.Text
		Value float32
		Color uint8
		Style uint8
		Flags uint8
	}
	Commands struct {
		base
		Nodes []CommandNode
		Root  int32
	}
	Suggestions struct {
		base
		ID, Start, Length int32
		List              []Suggestion
	}
	Sound struct {
		base
		ID            registry.ID // None: use Name
		Name          key.Key
		Range         float32 // < 0: default
		Source        uint8
		At            geom.Vec3
		Entity        int32 // >= 0: follows the entity, At is ignored
		Volume, Pitch float32
		Seed          int64
	}
	// Waypoint is a mark on the locator bar.
	Waypoint struct {
		base
		ID    [16]byte
		Op    uint8   // 0 track, 1 forget, 2 update
		Kind  uint8   // of Place: 0 nothing, 1 a block, 2 a chunk, 3 only the angle
		Color int32   // RGB, below 0 for the usual one
		Style key.Key // empty for the usual one
		Place geom.BlockPos
		Angle float32
	}
	LookAt struct {
		base
		FromEyes, ToEyes bool
		At               geom.Vec3
		Entity           int32 // -1 for none
	}
	ChatWords struct { // that a client completes
		base
		Op   uint8 // 0 add, 1 remove, 2 replace
		List []string
	}
	PostEffects struct { // change how a client draws everything
		base
		List []key.Key
	}
	StopSound struct {
		base
		Source int8 // -1 = all
		Name   key.Key
	}
	Particles struct {
		base
		Type    registry.ID
		Options any
		Force   bool
		Always  bool
		At      geom.Vec3
		Spread  [3]float32
		Speed   float32
		Count   int32
	}
	Explosion struct {
		base
		At       geom.Vec3
		Radius   float32
		Blocks   int32
		Knock    *geom.Vec3
		Particle registry.ID
		Sound    registry.ID
		Debris   bool // smoke where blocks were, which gusts of wind do not leave
	}
	Time struct {
		base
		Game   int64
		Clocks []Clock // empty: heartbeat
	}
	SpawnPoint struct {
		base
		World key.Key
		Pos   geom.BlockPos
		Rot   geom.Rot
	}
	Border struct {
		base
		X, Z, From, To float64
		Millis         int64
		MaxSize        int32
		Warn, WarnTime int32
	}
	Objective struct {
		base
		Name   string
		Op     uint8
		Title  text.Text
		Hearts bool
		Format *nbt.Compound // of numbers as in files, nil for the usual one
	}
	Score struct {
		base
		Owner, Objective string
		Value            int32
		Remove           bool
		Shown            *text.Text
		Format           *nbt.Compound // as in Objective
	}
	ShowObjective struct {
		base
		Slot int32
		Name string
	}
	Team struct {
		base
		Name                   string
		Op                     uint8
		Title, Prefix, Suffix  text.Text
		Flags, Tags, Collision uint8
		Color                  int8
		Members                []string
	}
	Recipes struct { // stonecutter and property sets
		base
		Data any // RecipeData
	}
	Advancements struct {
		base
		Reset    bool           // the client forgets all others
		Toasts   bool           // those that are done now pop up
		Added    []*Advancement // parents first
		Removed  []key.Key
		Progress []AdvancementProgress
	}
	AdvancementTab struct {
		base
		Tab key.Key // "" for the first one
	}
	RecipeBook struct { // recipes a player has learned
		base
		Reset bool // the client forgets all others
		Added []BookRecipe
	}
	RecipesLost struct {
		base
		IDs []int32
	}
	RecipeSettings struct {
		base
		Books [4]BookState // by in.RecipeBook.Book
	}
	GhostRecipe struct { // shows in the grid what a recipe needs
		base
		Container int32
		Recipe    *recipe.View
	}
	KeepAlive struct {
		base
		ID int64
	}
	Pong struct {
		base
		Time int64
	}
	Payload struct {
		base
		Channel key.Key
		Data    []byte
	}
	Pack struct { // resource pack push; URL empty = pop
		base
		ID       [16]byte
		URL      string
		SHA1     string
		Required bool
		Prompt   *text.Text
	}
	Disconnect struct {
		base
		Reason text.Text
	}
	Reconfigure struct{ base }
	QueriedData struct { // for a client that asked for it
		base
		ID   int32
		Data *nbt.Compound // nil for none
	}
	TickRate struct { // how fast clients move what they move themselves
		base
		Rate   float32
		Frozen bool
	}
	TickSteps struct { // that follow although time stands still
		base
		Steps int32
	}
	Tags struct { // of all registries that clients know
		base
		Tags map[key.Key]map[key.Key][]registry.ID
	}
	Camera struct { // the entity through whose eyes a client looks
		base
		ID int32
	}
	OpenBook struct {
		base
		Off bool
	}
	OpenSign struct {
		base
		Pos   geom.BlockPos
		Front bool
	}
	// Raw carries bytes a plugin encoded itself: packet id and body of this exact version.
	Raw struct {
		base
		Data []byte
	}
	Dialog struct { // without a body it closes what is open
		base
		ID   registry.ID // None: use Body
		Body *nbt.Compound
	}
	// StoreCookie lets a client keep something that every server it is sent to with a transfer can ask for.
	StoreCookie struct {
		base
		Key  key.Key
		Data []byte
	}
	AskCookie struct {
		base
		Key key.Key
	}
	Transfer struct { // to another server
		base
		Host string
		Port int32
	}
	Links struct { // in the pause menu
		base
		List []Link
	}
	ReportDetails struct { // go into the crash reports of a client
		base
		List []Detail
	}
	ClearChat struct{ base } // only while the client is being configured
	LowDisk   struct{ base } // a notice in the corner of the screen
	// Rules are the values of the game rules by name, for a screen of operators.
	Rules struct {
		base
		Values []Rule
	}
	Statistics struct {
		base
		Values []Statistic
	}
	// MapData changes a map that a client knows, one packet for each area. A client that does not know it yet makes a new one.
	MapData struct {
		base
		ID     int32
		Scale  uint8
		Locked bool
		Marked bool // Marks take the place of those from before
		Marks  []chart.Mark
		Areas  []chart.Area
		Pixels *chart.Pixels // of the whole map
	}
	Bundle struct {
		base
		Items []Message
	}
)

type Spawn struct {
	Dimension      registry.ID
	World          key.Key
	Seed           int64 // hashed, dropped by 26.4
	Mode, Previous int8
	Debug, Flat    bool
	Death          *Death
	PortalCooldown int32
	SeaLevel       int32
}

type Link struct {
	Kind  int32 // of those that the game knows, when there is no title
	Title *text.Text
	URL   string
}

type Detail struct{ Title, Text string }

type Death struct {
	World key.Key
	Pos   geom.BlockPos
}

type Cell struct {
	Index uint16 // x<<8 | z<<4 | y
	State registry.State
}

type Field struct {
	Index uint8
	Value any // nil sends the default of the field
}

type EquipmentSlot struct {
	Slot uint8 // 0 main, 1 off, 2 feet, 3 legs, 4 chest, 5 head, 6 body, 7 saddle
	Item item.Stack
}

type Attribute struct {
	ID        registry.ID
	Base      float64
	Modifiers []Modifier
}

type Modifier struct {
	Key    key.Key
	Amount float64
	Op     uint8
}

type InfoEntry struct {
	ID         [16]byte
	Name       string
	Properties []Property
	Mode       int32
	Listed     bool
	Latency    int32
	Shown      *text.Text
	Order      int32
	Hat        bool
	Session    *signed.Session // for chat, or nil
}

type Property struct {
	Name, Value, Signature string
}

type Statistic struct {
	Kind, Entry registry.ID // the entry is one of the registry that belongs to the kind
	Value       int32
}

type Clock struct {
	ID            registry.ID // None is the time of day of 1.21.11, which has no other clock
	Ticks         int64
	Partial, Rate float32
}

type CommandNode struct {
	Kind       uint8 // 0 root, 1 literal, 2 argument
	Name       string
	Executable bool
	Restricted bool
	Children   []int32
	Redirect   int32 // -1 = none
	Parser     Parser
	AskServer  bool
	Literals   []string // fixed suggestions, sent as ask_server before 26.4
}

// Parser names the 26.4.1 argument type. The dialect maps it to what the version has.
type Parser struct {
	Type     key.Key
	Min, Max *float64
	Flags    uint8
	Registry key.Key
}

type Suggestion struct {
	Text string
	Tip  *text.Text
}

const (
	SwingMain uint8 = iota
	SwingOff
	WakeUp
	CriticalHit
	MagicCriticalHit
)

type RecipeData struct {
	Sets        map[key.Key][]registry.ID // items that fit an input slot, by property set
	Stonecutter []StonecutterRecipe
}

type StonecutterRecipe struct {
	Input  []registry.ID
	Result item.Stack
}

// Advancement is not changed any more once it was sent.
type Advancement struct {
	Name, Parent key.Key             // no parent: a tab of its own
	Display      *AdvancementDisplay // nil when it is never drawn
	Requirements [][]string          // one criterion of each group is needed
	Telemetry    bool
	X, Y         float32 // place in the tab
}

type AdvancementDisplay struct {
	Title, Description text.Text
	Icon               item.Stack
	Frame              uint8   // 0 task, 1 challenge, 2 goal
	Background         key.Key // "" for none
	Toast, Hidden      bool
}

type AdvancementProgress struct {
	Name     key.Key
	Criteria []Criterion
}

type Criterion struct {
	Name string
	At   int64 // milliseconds since 1970, 0 while it is not met
}

type BookRecipe struct {
	ID     int32 // what the client calls the recipe
	Group  int32 // recipes with the same number share a button, 0 for none
	Recipe *recipe.View
	Toast  bool
	New    bool // stands out until the player has looked at it
}

type BookState struct{ Open, Filtering bool }

// Rule is a game rule with its value as a text.
type Rule struct {
	Name  key.Key
	Value string
}
