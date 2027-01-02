// Package game puts the parts of the server together: it answers what they ask each other and carries out what players do.
//
// Everything here belongs to the tick goroutine unless it says otherwise.
package game

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/blocks/bind"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/app/play/cartography"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// World holds the settings of one dimension.
type World struct {
	Simulation int    // chunks around a player that run
	AutoSave   int    // ticks between two saves of a chunk, 0 for never
	RestsAlone bool   // nothing runs while no player is there
	Linger     int    // ticks that a chunk stays when nobody needs it any more
	Generator  string // the plugin that makes the chunks, empty for none
	// BiomeProvider is the plugin that chooses the biomes, empty for none.
	BiomeProvider string
	// PortalSearch is how many blocks away a nether portal belongs to another one.
	PortalSearch int
	// Reach returns how many chunks away an entity type is visible.
	Reach func(registry.ID) int32
	// Height returns how many blocks up and down an entity type is visible, 0 for any number. nil stands for no limits.
	Height func(registry.ID) int32
	Bosses encounters.Settings
	// WideSearch also finds structures outside of the world border.
	WideSearch bool
	// FlatBedrock makes a single layer of it in new chunks.
	FlatBedrock bool
	// TreeSnow lets snow lie on all trees of new chunks and below them, also where they reach over from the chunk beside.
	TreeSnow bool
	// TeamNames lets names in chat look as the team of the player says.
	TeamNames bool
	// Radius is where the world ends at the latest, in blocks from its middle. 0 stands for what the game allows.
	Radius int
	// Frames is about maps in item frames.
	Frames cartography.Frames
	// NoTreasure keeps maps in chests from leading somewhere, and villagers from selling such maps.
	NoTreasure bool
	// NoCredits keeps those who leave the End for the first time from seeing the end of the game.
	NoCredits bool
	// EveryDragonEgg lets all dragons leave an egg, not only the first one.
	EveryDragonEgg bool
	// OldTreasures lets them also lead to where somebody has been, OldWares those that villagers sell.
	OldTreasures, OldWares bool
	// OpenSigns lets everybody use the signs near the spawn.
	OpenSigns bool
	// Beings and Blocks are what the owner has decided about them.
	Beings entities.Settings
	Blocks blocks.Settings
	// PortalFar lets the search for a portal reach as far in the nether as elsewhere, although a block there is worth eight.
	PortalFar bool
	Orders    Orders
	Twins     Twins
	// OnlyPlayerTeams takes all other beings for ones without a team.
	OnlyPlayerTeams bool
	// ToldSigns lets players read why the command of a sign did not work.
	ToldSigns bool
	// WindowPause is how many ticks lie between two looks for changes in the windows of players. Less than 1 stands for 1.
	WindowPause int
	// AntiXray says which blocks clients do not learn about.
	AntiXray publish.AntiXray
}

// Twins says what happens to an entity of a chunk whose UUID is in the world already.
type Twins struct {
	Drop   bool    // it goes, however far away the other one is
	Within float64 // blocks of the other one, within which it goes. Elsewhere it gets a UUID of its own
	Quiet  bool    // the log does not say so
}

// Orders is what the commands in blocks and minecarts may do.
type Orders struct {
	Level *int                   // of the operator they stand for, nil for the usual one
	All   bool                   // they may everything that operators may
	Stamp func(time.Time) string // the time before what they say; nil for the usual one
}

type Options struct {
	Engine  *tick.Engine
	Stop    func() // ends the server
	Restart func() // ends the server and starts it again; nil when nobody can
	// Reload reads the settings again and calls Reconfigure and then done on the tick goroutine. It is nil when nobody can.
	Reload     func(done func(error))
	Clock      func() time.Duration
	Pool       work.Pool
	Background work.Background
	Workers    int // of Background
	Slots      world.Slots
	Memory     func() (used, limit int64) // behind Slots
	Usage      func() plugapi.Usage       // of the whole server but the plugin host, on any goroutine; may be nil
	Machine    func() cmds.Machine        // may be nil like Profiler
	Profiler   cmds.Profiler
	Blame      func() string // names who is at work on the tick goroutine; may be nil
	Log        tick.Logger
	Version    string        // of Gopher
	Newer      func() string // tells about a newer release; may be nil

	Data    *registry.Data
	Codec   port.Codec
	Framer  port.Framer
	Network port.Network
	Encode  func(out.Message) ([]byte, error) // makes a frame, on any goroutine
	// Component turns an item component from its network form into the saved one.
	Component func(t registry.ID, wire []byte) (any, error)
	// Refuse tells what is wrong with the saved form of an item component, so that commands do not make it. May be nil.
	Refuse func(t registry.ID, saved any) error
	Levels port.LevelStore
	// Datapacks may be nil. Then the data stays as it is.
	Datapacks port.DatapackStore
	Chunks    port.ChunkStore
	Players   port.PlayerStore
	Lists     session.Access

	Sessions  session.Settings
	World     func(dim key.Key, name string) World // settings of a dimension
	Frozen    []string                             // classes of blocks that do not follow those next to them
	Terrain   port.Generator                       // for all worlds that Gopher cannot make itself, nil when nobody can
	Closed    map[key.Key]bool                     // dimensions that stay out of the game
	SendRate  float32                              // chunks per second for one player, 0 for no limit
	Chained   int                                  // longest chain of neighbour updates, negative for no limit
	MakeRate  float32                              // new chunks per second for one player, 0 for no limit
	SaveEvery uint64                               // ticks between two saves of the level data, 0 for never
	Mode      uint8                                // of new players
	ForceMode bool                                 // also for those who come back
	// SpawnProtection is how many blocks around the spawn only operators change, 0 for none.
	SpawnProtection int
	BonusChest      bool // near the spawn of a new world
	OpLevel         int  // of new operators
	FunctionLevel   *int // operator level of functions, nil for the usual one

	NoCollisions bool       // between players
	Unknown      *text.Text // answers a command that nobody knows; nil for the message of the game

	// Operators do not read what these do.
	QuietConsole, QuietRemote bool

	Permissions *cmds.Permissions
	Aliases     cmds.Aliases
	Namespaces  bool                        // clients also learn commands with their namespace
	Statistics  bool                        // what players do is counted and saved
	Forced      map[key.Key]int32           // custom statistics that always have the same number
	Enforced    bool                        // the whitelist also counts for those who are in already
	Relist      func() error                // reads the whitelist again
	Keep        func(setting, value string) // writes a setting into server.properties, nil when nothing outlasts the server

	VanillaOrders []string // commands of which blocks run the one of the game although a plugin has one of the same name, * for all
	SilentOrders  bool     // the log does not tell what commands in blocks do

	Advancements Advancements
	Books        container.BookLimit // the zero value for the usual one
	Obituaries   Obituaries
	SharedTime   bool // all worlds follow one clock
	LuckyLoot    bool // luck counts for all loot
	Ways         cmds.Ways
	NoEmptyTeams bool         // are saved
	VisitAll     bool         // phantoms, patrols and the like also come to dimensions of datapacks that are like the overworld
	Hidden       *HiddenItems // nil when everybody sees all of what others hold and wear
	// DoublingPortals keep the bug of the game that lets farms for sand and gravel work.
	DoublingPortals bool
	PauseAfter      int // seconds without players after which the worlds stand still, not more than 0 for never

	// Known finds a player who has been here, by name or id, without waiting. Lookup may wait and runs on any goroutine; nil
	// when nobody can be asked. Joined hears of everybody who comes in.
	Known  func(nameOrID string) (port.Profile, bool)
	Lookup func(ctx context.Context, name string) (port.Profile, error)
	Notary port.Notary // of signed chat, nil for none
	Joined func(port.Profile)

	Plugins *Plugins // nil without a plugin host
}

// Advancements holds the settings of advancements.
type Advancements struct {
	Disabled []string // names that are left out, "minecraft:*" or "*"
	Strict   bool     // worlds of plugins do not count as the dimension whose type they have
	Unsaved  bool     // they are forgotten when a player leaves
}

// HiddenItems says what nobody sees of what others hold and wear. Models have rules of their own.
type HiddenItems struct {
	All    item.Hidden
	Models map[string]item.Hidden
}

// Game is the whole server behind its ports.
type Game struct {
	opt  Options
	log  tick.Logger
	data *registry.Data

	lang   *command.Lang
	pulse  pulse
	goods  *bind.Goods
	items  *item.Catalog // of goods, like the book
	veil   *item.Veil    // nil when nothing is hidden
	book   *recipe.Book
	shapes *entity.Shapes
	rand   *rand.Rand

	api       *plugapi.API // nil without a plugin host
	credits   []credit
	chunks    *chunks.Service
	entities  *entities.Entities
	progress  *progress.Service
	blocks    *blocks.Blocks
	hands     *bind.Hands
	windows   bind.Screens
	publisher *publish.Publisher
	boards    *boards.Boards
	atlas     *cartography.Atlas
	sought    sought
	templates *templates
	packs     *packs           // nil when nobody keeps the datapacks
	ambience  *ambience.Reader // nil after a reload until a datapack asks
	skyLight  *ambience.Attribute
	seas      seas
	beings    *bind.Beings
	sessions  *session.Service
	commands  *cmds.Commands

	encounters *encounters.Service

	now    uint64 // number of the last simulated tick
	levels *levels
	lands  []*land // by level index
	spawn  *chunks.Ticket
	haven  haven
	people []*person // in the order they joined. Whoever leaves makes a new list, because others may be going through this one
	keyed  bool      // an operator changes its mode with its keys
	turn   []*person // buffer
	quiet  []bool    // by turn, those for whom there is nothing to do at the end of a tick

	strollers []stroller // by worker
	byBody    map[entity.ID]*person
	saves     savings
	online    []cmds.Player // the same people for commands

	armor        registry.ID // the attribute
	hears, sends registry.ID // the attributes that say how far locator bars reach
	softBoots    registry.ID // of leather, which carry over powder snow
	crouching    uint8       // the pose
	sharedFlags  entity.Slot
	boardEdition int                    // of the boards that the next two fields are about
	followed     []int                  // indices of the gauges that objectives ask for
	timed        []scoreboard.Criterion // statistics that grow every tick and that objectives ask for
	portals      portals
	leaving      []func() // what portals do at the end of the simulation

	rest      rest
	limits    limits
	returning map[entity.ID]uint64 // the dead who wait for the land around their bed, with the tick in which they began

	toldSwings bool // clients report every swing of an arm
}

// New builds the game and registers its systems with the engine.
func New(o Options) (*Game, error) {
	g := &Game{opt: o, log: o.Log, data: o.Data, byBody: map[entity.ID]*person{}, shapes: entity.NewShapes(o.Data), rand: rand.New(rand.NewPCG(rand.Uint64(), 0)),
		limits: usualLimits, rest: rest{after: o.PauseAfter}, returning: map[entity.ID]uint64{}}
	g.levels, g.templates = &levels{LevelStore: o.Levels, game: g}, newTemplates(g)
	if o.Datapacks != nil {
		g.packs = &packs{Game: g, store: o.Datapacks}
	}
	table, err := g.readData()
	if err != nil {
		return nil, err
	}
	listeners := g.addPlugins()
	g.progress = g.newProgress()
	if g.chunks, err = chunks.New(chunks.Options{
		Engine: o.Engine, Pool: o.Pool, Background: o.Background, Workers: o.Workers, Clock: o.Clock, Log: o.Log, Data: o.Data,
		Slots: o.Slots, Memory: o.Memory, Store: o.Chunks, Levels: g.levels, Generator: g.levels.maker, Entities: &herds{game: g}, Listener: listeners.chunks,
		AutoSave: func(d *world.Dimension) int { return g.landOf(d).settings.AutoSave },
		Linger:   func(d *world.Dimension) int { return g.landOf(d).settings.Linger },
		Settle:   func(l *tick.Level, places []geom.BlockPos) { g.blocks.Finish(l, places) },
		Blame:    o.Blame,
		Narrow:   func(view int32) { g.sessions.Narrow(view) },
	}); err != nil {
		return nil, err
	}
	g.chunks.SetMakeRate(float64(o.MakeRate))
	if err = g.addEncounters(); err != nil {
		return nil, err
	}
	if err = g.addEntities(listeners.entities); err != nil {
		return nil, err
	}
	g.publisher = publish.New(publish.Options{
		Data: o.Data, Codec: o.Codec, Framer: o.Framer, Network: o.Network, Looks: looks{g.entities}, Workers: o.Pool.Workers(), SendRate: o.SendRate, Log: o.Log,
		Chunks: g.chunks.Viewers(func(l *tick.Level) int {
			view, simulation := realm{g}.Reach(l)
			return int(min(view, simulation))
		}),
		Reach: func(l *tick.Level, kind registry.ID) int32 { return g.land(l).settings.Reach(kind) },
		Height: func(l *tick.Level, kind registry.ID) int32 {
			if height := g.land(l).settings.Height; height != nil {
				return height(kind)
			}
			return 0
		},
		Explores: func(l *tick.Level) bool { return rules{g}.on(l, "minecraft:spectators_generate_chunks") },
		Signal:   g.signal,
		Beacons:  g.entities.Beacons,
		AntiXray: func(l *tick.Level) publish.AntiXray { return g.land(l).settings.AntiXray },
		Trusted: func(e *entity.Entity) bool {
			p := g.sessions.Of(e.ID)
			return p != nil && p.May(command.Moderator, "paper.antixray.bypass")
		},
	})
	g.sharedFlags = g.entities.Types.Slot("Entity", "DATA_SHARED_FLAGS_ID")
	g.addBoards()
	g.addAtlas()
	g.sessions = session.New(session.Options{
		Loop: o.Engine, Now: o.Clock, Left: o.Engine.Left, Data: o.Data, Publisher: g.publisher, Encode: o.Encode, Store: o.Players,
		Access: g.opt.Lists, Game: bodies{g}, Worlds: scenery{g}, Commands: listeners.commands, Notary: o.Notary, Events: listeners.sessions, Plain: g.lang.Coded, Static: g.greetings(),
		NameOf: func(p *session.Player) text.Text { return g.decorated(g.personOf(p.Body())) },
		TeamNames: func(p *session.Player) bool {
			return g.personOf(p.Body()) != nil && g.land(p.Level()).settings.TeamNames
		},
		May: func(p *session.Player, level int, permission string) bool {
			return g.opt.Permissions.May(p.Op(), level, permission)
		},
		Settings: o.Sessions, WorldName: func(l *tick.Level) string { return g.land(l).name }, Changed: g.switched, Log: o.Log,
	})
	if err := g.addBlocks(table); err != nil {
		return nil, err
	}
	g.handle()
	g.strollers = make([]stroller, o.Pool.Workers())
	g.sessions.Attach(o.Engine)
	o.Engine.AddInput(system{"rest", g.turnRest})
	o.Engine.AddSerial(tick.Resting(system{"functions", g.turnFunctions}))
	o.Engine.AddSerial(tick.Resting(system{"clocks, weather and borders", g.turnSky}))
	o.Engine.AddSerial(system{"sleepers", g.turnNight})
	o.Engine.AddSerial(system{"ender pearls", g.turnPearls})
	if g.api != nil {
		g.api.Install(o.Engine)
	}
	g.blocks.Install(o.Engine, o.Pool.Workers())
	g.entities.Install(o.Engine, o.Pool.Workers())
	g.encounters.Install(o.Engine)
	o.Engine.AddCommit(tick.BlockEntities, doorways{g})
	o.Engine.AddCommit(tick.BlockEntities, evenings{g})
	o.Engine.AddCommit(tick.BlockEntities, system{"scoreboards", g.turnBoards})
	o.Engine.AddCommit(tick.BlockEntities, system{"maps", g.atlas.Turn})
	o.Engine.AddEnd(system{"level data", g.levels.autosave})
	o.Engine.AddEnd(system{"closed worlds", g.clearWorlds})
	for _, step := range g.atlas.Steps() {
		o.Engine.AddPublish(step)
	}
	g.publisher.Attach(o.Engine)
	g.addCommands()
	if g.api != nil {
		g.attachPlugins()
	}
	return g, nil
}

type system struct {
	name string
	run  func(*tick.Tick)
}

func (s system) Name() string     { return s.name }
func (s system) Run(t *tick.Tick) { s.run(t) }

func (g *Game) readData() (table *block.Table, err error) {
	english, ok := g.data.File("assets/minecraft/lang/en_us.json")
	if !ok {
		return nil, errors.New("the version data has no language file")
	}
	renamed, ok := g.data.File("assets/minecraft/lang/deprecated.json")
	if !ok {
		renamed = nil
	}
	if g.lang, err = command.ParseLang(english, renamed); err != nil {
		return nil, err
	}
	if table, err = block.New(g.data); err != nil {
		return nil, fmt.Errorf("blocks: %w", err)
	}
	types, err := entity.NewTypes(g.data)
	if err != nil {
		return nil, fmt.Errorf("entities: %w", err)
	}
	if g.goods, err = bind.NewGoods(table, types, g.log, g.rand.Uint64()); err != nil {
		return nil, fmt.Errorf("items: %w", err)
	}
	g.goods.Loot.Server, g.goods.Loot.Warn = facts{g}, func(err error) { g.log.Warnf("%v", err) }
	g.items, g.book, g.armor = g.goods.Items, g.goods.Book, g.data.ID("minecraft:attribute", "minecraft:armor")
	g.hears, g.sends = g.data.ID("minecraft:attribute", "minecraft:waypoint_receive_range"), g.data.ID("minecraft:attribute", "minecraft:waypoint_transmit_range")
	g.softBoots, g.crouching = g.items.Item("minecraft:leather_boots"), types.Pose("crouching")
	g.ambience = ambience.New(g.data)
	g.skyLight = g.ambience.Attribute("minecraft:gameplay/sky_light_level")
	return table, nil
}

// greetings are the messages that every client gets once after the login.
func (g *Game) greetings() []out.Message {
	cuttings := g.book.Cuttings()
	stonecutter := make([]out.StonecutterRecipe, len(cuttings))
	for i, c := range cuttings {
		stonecutter[i] = out.StonecutterRecipe{Input: c.Inputs(), Result: c.Result}
	}
	return []out.Message{&out.Recipes{Data: out.RecipeData{Sets: g.book.Sets(), Stonecutter: stonecutter}}}
}

// Door lets connections in. Any goroutine.
func (g *Game) Door() port.Door { return g.sessions }

// Parts returns what the life cycle of the server drives.
func (g *Game) Parts() (port.LevelStore, server.Worlds, server.Players) {
	return g.levels, worlds{g.chunks, g}, g.sessions
}

// looks tells clients what entities look like. All publish workers use it at once.
type looks struct{ *entities.Entities }

func (o looks) Data(e *entity.Entity) int32 {
	if f, ok := e.Logic.(*blocks.Falling); ok {
		return int32(f.State)
	}
	return o.Entities.Data(e)
}

func (o looks) Details(e *entity.Entity, dst []out.Message) []out.Message {
	if lead := o.LeadOf(e); lead != nil {
		dst = append(dst, lead)
	}
	l := entities.LivingOf(e)
	if l == nil {
		return dst
	}
	attributes, worn := l.Traits()
	if len(attributes) > 0 {
		dst = append(dst, &out.Attributes{ID: int32(e.ID), Values: attributes})
	}
	if len(worn) > 0 {
		dst = append(dst, &out.Equipment{ID: int32(e.ID), Slots: o.Seen(worn)})
	}
	return dst
}

// audience carries messages of the entities to players.
type audience struct{ *Game }

func (a audience) Watchers(e *entity.Entity, m out.Message) { a.publisher.Entity(e, m, false) }

func (a audience) Near(l *tick.Level, at geom.Vec3, distance float64, except *entity.Entity, m out.Message) {
	var id entity.ID
	if except != nil {
		id = except.ID
	}
	a.publisher.Nearby(l, at, distance, id, m)
}

func (a audience) Everyone(m out.Message) {
	if said, ok := m.(*out.SystemChat); ok {
		a.log.Infof("%s", a.lang.Coded(said.Text))
	}
	a.publisher.Everyone(m)
}
