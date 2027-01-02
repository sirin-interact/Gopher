// Package plugapi connects plugins with the game: it carries out what they ask for and tells them what happens.
package plugapi

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/app/play/cartography"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Loop is what the API needs from the tick engine.
type Loop interface {
	TickTimes() []int64
	Ticking() bool // the worlds are at work
	Post(f func())
	TryReenter(f func()) bool
	// WaitFor says in the log what everybody waits for when it takes long.
	WaitFor(ctx context.Context, done <-chan struct{}, what func() string) error
}

// Options holds what exists before the game does.
type Options struct {
	Data *registry.Data
	Loop Loop
	Now  func() time.Duration
	Bus  event.Bus // of the server package, which refuses events while no plugin can see them
	// Host returns the plugin host as it is now. Touch counts a change of a section, see pluginhost.Host.
	Host  func() Host
	Touch func(world, x, y, z int32) uint32
	// Worlds lists the loaded chunks of all worlds for the plugin host, which then reads blocks without an op. It may be nil.
	Worlds *world.Directory
	Log    tick.Logger
}

// Game is what the plugins act on. Blocks, Effects, Private, Recipes and Statistic may be nil, then their ops answer ErrUnsupported.
type Game struct {
	Entities  *entities.Entities
	Sessions  *session.Service
	Publisher *publish.Publisher
	Encode    func(out.Message) ([]byte, error) // makes a frame, on any goroutine
	// PostEffects changes how the client of a player draws everything.
	PostEffects func(*entity.Entity, []key.Key)
	Items       *item.Catalog
	Recipes     *recipe.Book
	Screen      func(*entities.Player) *container.Screen
	Mount       func(p *entities.Player, mount *entity.Entity, title text.Text) bool // opens the window of an animal; may be nil
	Sleep       func(p *entities.Player, bed geom.BlockPos, forced bool) bool        // may be nil
	Home        func(p *entities.Player) (entities.Place, bool)                      // where a player would come back now, false for no such place
	Revive      func(p *entities.Player)                                             // brings somebody back from the dead at once, as far as the land is there
	Entered     func(*tick.Level, *entity.Entity)                                    // hears of entities that plugins have put into a level; may be nil
	Statistic   func(p *entities.Player, kind, name key.Key) int32
	// SetStatistic reports false for a statistic that the version does not have.
	SetStatistic func(p *entities.Player, kind, name key.Key, value int32) bool
	// RecipesChanged hears that plugins have changed Recipes; may be nil.
	RecipesChanged func()
	Progress       *progress.Service // may be nil like Recipes
	Encounters     *encounters.Service

	Pace   cmds.Pace          // nil when time always passes the same way
	Atlas  *cartography.Atlas // nil when there are no maps
	Maps   container.Maps     // for cartography tables, which only make copies without them
	Boards *boards.Boards
	// Structures and Nature may be nil.
	Structures Structures
	Nature     Nature
	Data       DataFiles // nil when the datapacks stay as they are
	// Spectated returns through whose eyes a player looks, nil for its own. Spectate changes that.
	Spectated func(*entities.Player) *entity.Entity
	Spectate  func(*entities.Player, *entity.Entity) bool
	Seat      func(*entities.Player) boards.Seat // who sees a board

	Level  func() *port.LevelInfo // while a level is open
	Worlds Worlds
	Sea    func(*tick.Level) int32
	// Seek looks for the nearest structure or biome, on any goroutine. It returns nil when there is none. nil when nobody can.
	Seek func(ctx context.Context, l *tick.Level, s port.Search) (*port.Spot, error)
	// Treasure is Seek for structures with a tag, and also paints the land around what it finds.
	Treasure func(ctx context.Context, l *tick.Level, w port.Treasure) (*port.Found, error)
	Players  port.PlayerStore
	Access   session.Access
	OpLevel  int
	// Known finds a player who has been here, by name or id, without waiting.
	Known      func(nameOrID string) (port.Profile, bool)
	Properties func() Properties
	Enforce    func(whitelist bool)  // also against those who are in already
	WelcomeAs  func(m entities.Mode) // new players
	Protect    func(blocks int)      // the spawn
	PauseAfter func(seconds int)     // without players
	Awake      func(on bool)         // the server does not pause at all

	Chunks  Chunks
	Blocks  Blocks
	Works   Works // may be nil like Blocks
	Effects Effects

	Commands   *cmds.Commands
	Crowd      cmds.Players
	Rules      Rules
	Difficulty cmds.Difficulty
	Clocks     cmds.Clocks
	Sky        Sky
	Private    PrivateSky
	Spawns     cmds.Spawns
	Borders    cmds.Borders
	Saver      cmds.Saver
	Usage      func() Usage // of everything but the plugin host, on any goroutine; may be nil
	Stop       func()       // on any goroutine
	Restart    func()       // like Stop, and the server comes back when its owner has a script for that
	// QuietRemote keeps operators from reading what senders from outside do.
	QuietRemote bool
	// Unknown answers a command that nobody knows, nil for the message of the game. An empty one is not sent.
	Unknown *text.Text
	Lang    *command.Lang // the English texts
}

// Worlds makes worlds and knows what each of them has of its own.
type Worlds interface {
	Create(NewWorld) (*tick.Level, error)
	Unload(l *tick.Level, save bool) error
	// Save writes everything in a world. Without flush it does not wait for the chunks.
	Save(l *tick.Level, flush bool) error
	// Haven is where players come back who have no bed, nil while no world is open. SetHaven does not wait for the spawn of a new world.
	Haven() *tick.Level
	SetHaven(*tick.Level)
	About(*tick.Level) About
	// Spawn waits for that of a new world, which may still be looked for.
	Spawn(*tick.Level) (geom.BlockPos, geom.Rot)
	// Seeking returns what is closed when that is known, nil when nobody looks for it.
	Seeking(*tick.Level) <-chan struct{}
	// Values returns what plugins keep with a world, nil when there is nothing.
	Values(*tick.Level) *nbt.Compound
	SetValues(*tick.Level, *nbt.Compound)
	// Reach returns how many chunks away players see a world, and how many around them are alive.
	Reach(*tick.Level) (view, simulation int32)
	SetReach(l *tick.Level, view, simulation int32)
	AutoSave(*tick.Level) bool
	SetAutoSave(l *tick.Level, on bool)
	// Hardcore is a setting of each world that a plugin has made, and one for all worlds of the level.
	Hardcore(*tick.Level) bool
	SetHardcore(l *tick.Level, on bool)
	// SetParts says what the generator of a plugin leaves to the game. It comes before the first chunk.
	SetParts(l *tick.Level, parts port.Parts)
}

type About struct {
	Name   string
	Kind   key.Key // the dimension of the game that it is like, or its own name
	ID     [16]byte
	Seed   int64
	Folder string
	Type   string // of the land: normal, flat, large_biomes or amplified

	Structures, BonusChest bool // whether new land gets them
	Begun                  bool // the spawn has been chosen
	Natural                bool // the game makes the land, and no plugin

	BiomeProvider string // the plugin that the settings name for the biomes, empty for none
}

// Properties are settings of the server that nothing else in the game knows.
type Properties struct {
	ProxyOnline, EnforceWhitelist, AllowNether, AllowEnd bool
	Velocity, Bungee                                     bool // the proxy that players come through
	Port, SpawnProtection                                int32
	PauseAfter                                           int32 // seconds without players
	Paused                                               bool
	Mode                                                 uint8 // of new players
	IP, MOTD                                             string
}

// Chunks loads chunks. ChunksOf makes it from the chunk service.
type Chunks interface {
	// Load waits for a chunk and serves plugin threads meanwhile. Without create it fails when the chunk was never generated.
	Load(ctx context.Context, l *tick.Level, p geom.ChunkPos, create bool) (*world.Column, error)
	// Request calls done on the tick goroutine once the chunk is there or has failed.
	Request(l *tick.Level, p geom.ChunkPos, create bool, done func(error))
	// Peek returns a copy of a chunk that is not loaded, which the caller releases. Not for the tick goroutine.
	Peek(ctx context.Context, l *tick.Level, p geom.ChunkPos, create bool) (*world.Column, error)
	// Unload reports false when the chunk has to stay.
	Unload(l *tick.Level, p geom.ChunkPos) bool
	// Hold keeps a chunk loaded and running until release is called.
	Hold(l *tick.Level, p geom.ChunkPos) (release func())
	// Force keeps a chunk loaded like the command of the game, also after a restart. It reports false when that was so already.
	Force(l *tick.Level, p geom.ChunkPos, on bool) bool
	IsForced(l *tick.Level, p geom.ChunkPos) bool
	Forced(l *tick.Level) []geom.ChunkPos
	// WriteLevel waits until the files have every change of a level. SaveAll does so for all of them and calls done later.
	WriteLevel(ctx context.Context, l *tick.Level) error
	SaveAll(sync bool, done func(error))
}

// Blocks changes blocks by the rules of the game.
type Blocks interface {
	// Set reports false when nothing changed. Without physics neither the block nor its neighbours react.
	Set(l *tick.Level, at geom.BlockPos, s registry.State, physics bool) bool
	SetAll(l *tick.Level, changes []BlockSet, physics bool) int
	// Edit gives a section new blocks without physics. It reports false when nothing changed.
	Edit(l *tick.Level, c *world.Column, section int, cells *[world.Volume]uint16) bool
	// React lets the new blocks settle and their neighbours answer after an edit of these cells, which had the states olds.
	React(l *tick.Level, c *world.Column, section int, cells *world.Cells, olds *[world.Volume]uint16, settle, neighbours bool)
	// Notices lists for each state whether it answers to changes next to it (1) and does something itself when it comes or goes (2).
	Notices() []byte
	// Unsettled reports whether updates of blocks wait their turn, which reach what a plugin changes meanwhile.
	Unsettled() bool
	// Fit returns what a block turns into at a place because of its neighbours.
	Fit(l *tick.Level, at geom.BlockPos, s registry.State) registry.State
	// Saved returns the data of the block entity at a place, or nil. SetSaved reports false when there is none.
	Saved(l *tick.Level, at geom.BlockPos) *nbt.Compound
	SetSaved(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool
	// Writer is who may write on a sign now, and Lend decides it. Both know nobody as zero.
	Writer(l *tick.Level, at geom.BlockPos) entity.UUID
	Lend(l *tick.Level, at geom.BlockPos, who entity.UUID) bool
	// Break destroys a block with the drops a tool gets from it, or one that suits. It is false when the block stays or the tool gets nothing.
	Break(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool) bool
	Drops(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool, by *entity.Entity) []item.Stack
	// Explode reports false when nothing happened. The source is only hurt when hurts is set.
	Explode(l *tick.Level, at geom.Vec3, power float32, fire, breaks bool, source *entity.Entity, hurts bool) bool
	// EnchantingPower counts the bookshelves around a place.
	EnchantingPower(l *tick.Level, at geom.BlockPos) int32
	// Inventory returns what the container at a place holds, or nil. A large chest has two parts, of which only one
	// belongs to the place unless whole is set.
	Inventory(l *tick.Level, at geom.BlockPos, whole bool) []*inventory.Inventory
	// Held is Inventory without a look inside, which leaves loot hidden. It returns only the part at the place, or nil.
	Held(l *tick.Level, at geom.BlockPos) *inventory.Inventory
}

// Effect is a status effect. Ticks is -1 for one that does not end.
type Effect struct {
	Type      registry.ID
	Ticks     int32
	Amplifier int32
	Flags     uint8 // one bit for each EffectFlag
}

type Effects interface {
	Add(*entity.Entity, Effect) bool
	Remove(*entity.Entity, registry.ID)
	All(*entity.Entity) []Effect
}

// Weather is what the sky does. RainFor and ThunderFor count the ticks until rain and thunder start or stop, ClearFor those
// in which neither can start.
type Weather struct {
	Raining, Thundering           bool
	RainFor, ThunderFor, ClearFor int32
}

// Rules are the game rules. Plugins ask for one after the other by its name.
type Rules interface {
	cmds.Rules
	// Find is false for a rule that is hidden, too.
	Find(name key.Key) (cmds.Rule, bool)
}

type Sky interface {
	Weather(*tick.Level) Weather
	SetWeather(*tick.Level, Weather)
	// Darkness is what night and weather take away from the light of the sky, 0 to 11.
	Darkness(*tick.Level) uint8
}

// PrivateSky shows a player another sky than the one of its world.
type PrivateSky interface {
	// SetTime adds ticks to the time of the world, or stops the time there when it is fixed.
	SetTime(p *session.Player, ticks int64, fixed bool)
	SetWeather(p *session.Player, raining bool)
	ResetTime(*session.Player)
	ResetWeather(*session.Player)
}

// API carries out what plugins ask for and tells them what happens in the game. Methods belong to the tick goroutine unless
// they say otherwise.
type API struct {
	opt    Options
	data   *registry.Data
	log    tick.Logger
	bus    event.Bus
	game   Game
	known  known
	levels atomic.Pointer[[]*tick.Level] // by index

	main, others Core
	peers        peers
	bars         bars
	guests       guests
	visitors     visitors
	shelves      shelves
	panels       panels
	merchants    map[int32]*container.Trader // of plugins
	tickets      map[ticketKey]func()
	unborn       []*entity.Entity // made by plugins and in no level yet
	expected     *peer            // whose client has no world yet
	arriving     []*entity.Entity // plugins are being asked whether they may appear
	awaited      []*entity.Entity // no plugin minds that they appear in this tick
	parted       []*entity.Entity // gone, but events of this tick are about them
	discarded    []sectionKey     // the lowest sections of chunks that leave without being saved
	era          int              // counts the plugin hosts
	rights       map[string]string
	farewells    farewells
	chores       chores
	readings     map[int64]rereading
	search       *Search // of which plugins are hearing
	lastReading  int64
	motd         *string          // that a plugin has set
	ambience     *ambience.Reader // nil until a plugin asks what a world is like

	counts       countReports
	revisions    revisions
	section      section
	wanted       [world.Volume]uint16 // buffer for edits
	moves        tick.Spare[event.PlayerMove]
	hits         tick.Spare[event.EntityDamage]
	steps        tick.Spare[event.EntityMove]
	clientTicks  tick.Spare[event.ClientTick]
	airChanges   tick.Spare[event.EntityAirChange]
	arrowCounts  tick.Spare[event.ArrowBodyCount]
	hops         tick.Spare[event.MobHops]
	rolls        tick.Spare[event.VehicleMove]
	bumps        tick.Spare[event.VehicleBlockCollision]
	meetings     tick.Spare[event.VehicleEntityCollision]
	vehicleTicks tick.Spare[event.VehicleTick]
	byPlugin     int // ops that run now and cause events which name their cause
}

// New returns an API without a game. Its listeners can be handed out before Attach.
func New(o Options) *API {
	a := &API{opt: o, data: o.Data, log: o.Log, bus: o.Bus}
	a.levels.Store(&[]*tick.Level{})
	a.forget()
	direct := voice{api: a, deliver: (*API).tell, reused: &reused{}}
	distant := voice{api: a, deliver: (*API).tellFromAnywhere, distant: true}
	a.main = serverThread{ops{api: a}, direct}
	a.others = pluginThread{ops{api: a}, distant, &Retry{With: detached{ops{api: a}}}}
	return a
}

// Attach hands over the game. It must come before a plugin host starts.
func (a *API) Attach(g Game) {
	a.game = g
	a.known = a.findKnown()
}

// Install adds the end-of-tick work to the engine. It must come after the chunk service, which unloads there, and before
// the entities are installed, which forget who is gone.
func (a *API) Install(e interface{ AddEnd(tick.Serial) }) { e.AddEnd(endOfTick{a}) }

// Core serves the server thread of the plugin host, Async every other thread.
func (a *API) Core() Core  { return a.main }
func (a *API) Async() Core { return a.others }

// Reset forgets everything that belonged to the plugins of a host that is gone. Call it before the next one starts.
func (a *API) Reset() {
	for _, release := range a.tickets {
		release()
	}
	if a.game.Recipes != nil {
		a.game.Recipes.Restore()
		a.recipesChanged()
	}
	a.game.Boards.Reset()
	if a.game.Atlas != nil {
		a.game.Atlas.Reset()
	}
	a.forget()
}

func (a *API) recipesChanged() {
	if tell := a.game.RecipesChanged; tell != nil {
		tell()
	}
}

func (a *API) forget() {
	a.tickets, a.unborn, a.arriving, a.awaited, a.parted, a.expected, a.byPlugin = map[ticketKey]func(){}, nil, nil, nil, nil, nil, 0
	a.merchants = map[int32]*container.Trader{}
	a.readings = map[int64]rereading{}
	a.era++
	a.shelves = shelves{byID: map[int32]*shelf{}, byContent: map[content]*shelf{}, byHolder: map[int32][]*shelf{}, byChunk: map[sectionKey][]*shelf{}, last: a.shelves.last}
	a.panels = panels{byID: map[int32]*boards.Board{}, last: a.panels.last}
	a.peers.clear()
	a.bars.clear()
}

type endOfTick struct{ *API }

func (endOfTick) Name() string { return "plugins" }

func (e endOfTick) Run(t *tick.Tick) {
	for _, p := range e.peers.arrivals() { // everything they got until now has been sent
		e.welcome(p)
	}
	e.sendTrees()
	e.tellChunks()
	e.tellSights()
	e.missAny()
	e.sayGoodbye()
	e.parted = nil
	e.guests.deliver()
	if e.shelves.sweep(t.Number); t.Number%sweepEvery == 0 && len(e.shelves.byID) > manyShelves {
		e.log.Warnf("The plugins keep %d inventories. One of them may create them again and again without letting go", len(e.shelves.byID))
	}
}

// ops are the calls that need the tick goroutine.
type ops struct {
	Unsupported
	api *API
}

// serverThread puts the ops together that need the tick goroutine and those that only send something.
type serverThread struct {
	ops
	voice
}
