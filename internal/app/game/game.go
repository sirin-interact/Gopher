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
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// World holds the settings of one dimension.
type World struct {
	Simulation int // chunks around a player that run
	AutoSave   int // ticks between two saves of a chunk, 0 for never
	// Refusal is why the world gets no new chunks, nil when nothing speaks against them.
	Refusal error
	// Reach returns how many chunks away an entity type is visible.
	Reach func(registry.ID) int32
}

type Options struct {
	Engine     *tick.Engine
	Stop       func() // ends the server
	Clock      func() time.Duration
	Pool       work.Pool
	Background work.Background
	Workers    int // of Background
	Slots      world.Slots
	Memory     func() (used, limit int64) // behind Slots
	Log        tick.Logger
	Version    string // of Gopher

	Data    *registry.Data
	Codec   port.Codec
	Framer  port.Framer
	Network port.Network
	Encode  func(out.Message) ([]byte, error) // makes a frame, on any goroutine
	Levels  port.LevelStore
	Chunks  port.ChunkStore
	Players port.PlayerStore
	Lists   session.Access

	Sessions   session.Settings
	World      func(key.Key) World // settings of a dimension
	Terrain    port.Generator      // for all worlds that are not flat, nil when nobody can make it
	Closed     map[key.Key]bool    // dimensions that stay out of the game
	SendRate   float32             // chunks per second for one player, 0 for no limit
	ItemMerge  float64             // blocks between equal items that flow together
	SaveEvery  uint64              // ticks between two saves of the level data, 0 for never
	Mode       uint8               // of new players
	ForceMode  bool                // also for those who come back
	Difficulty uint8
	OpLevel    int // of new operators

	Permissions *cmds.Permissions
	Aliases     cmds.Aliases
	Namespaces  bool // clients also learn commands with their namespace
	Enforced    bool // the whitelist also counts for those who are in already
	Reload      func() error

	// Known finds a player who has been here, by name or id, without waiting. Lookup may wait and runs on any goroutine; nil
	// when nobody can be asked. Joined hears of everybody who comes in.
	Known  func(nameOrID string) (port.Profile, bool)
	Lookup func(ctx context.Context, name string) (port.Profile, error)
	Joined func(port.Profile)
}

// Game is the whole server behind its ports.
type Game struct {
	opt  Options
	log  tick.Logger
	data *registry.Data

	lang   *command.Lang
	items  *item.Catalog
	book   *recipe.Book
	loot   *loot.Tables
	shapes *entity.Shapes
	rand   *rand.Rand

	chunks    *chunks.Service
	entities  *entities.Entities
	publisher *publish.Publisher
	sessions  *session.Service
	commands  *cmds.Commands

	now    uint64 // number of the last simulated tick
	levels *levels
	lands  []*land      // by level index
	clocks []worldClock // by registry id, or the time of day alone
	spawn  *chunks.Ticket
	people []*person // in the order they joined
	byBody map[entity.ID]*person
	online []cmds.Player // the same people for commands

	toldSwings bool // clients report every swing of an arm
	builder
}

// New builds the game and registers its systems with the engine.
func New(o Options) (*Game, error) {
	g := &Game{opt: o, log: o.Log, data: o.Data, byBody: map[entity.ID]*person{}, shapes: entity.NewShapes(o.Data), rand: rand.New(rand.NewPCG(rand.Uint64(), 0))}
	g.levels = &levels{LevelStore: o.Levels, game: g}
	if err := g.readData(); err != nil {
		return nil, err
	}
	var err error
	if g.chunks, err = chunks.New(chunks.Options{
		Engine: o.Engine, Pool: o.Pool, Background: o.Background, Workers: o.Workers, Clock: o.Clock, Log: o.Log, Data: o.Data,
		Slots: o.Slots, Memory: o.Memory, Store: o.Chunks, Levels: g.levels, Generator: g.levels.generator, Entities: &herds{game: g},
		AutoSave: func(d *world.Dimension) int { return o.World(d.Key).AutoSave },
	}); err != nil {
		return nil, err
	}
	if g.entities, err = entities.New(entities.Env{
		Data: o.Data, Items: g.items, Rules: rules{g}, Audience: audience{g}, Active: g.chunks.Active, Merge: o.ItemMerge, Seed: g.rand.Uint64(),
	}); err != nil {
		return nil, err
	}
	g.publisher = publish.New(publish.Options{
		Data: o.Data, Codec: o.Codec, Framer: o.Framer, Network: o.Network, Looks: looks{}, Workers: o.Pool.Workers(), SendRate: o.SendRate, Log: o.Log,
		Chunks: g.chunks.Viewers(func(l *tick.Level) int { return o.World(l.Dim.Key).Simulation }),
		Reach:  func(l *tick.Level, kind registry.ID) int32 { return o.World(l.Dim.Key).Reach(kind) },
	})
	g.sessions = session.New(session.Options{
		Loop: o.Engine, Now: o.Clock, Data: o.Data, Publisher: g.publisher, Encode: o.Encode, Store: o.Players,
		Access: o.Lists, Game: bodies{g}, Worlds: scenery{g}, Commands: typed{g}, Plain: g.lang.Plain, Static: g.greetings(),
		May: func(p *session.Player, level int, permission string) bool {
			return o.Permissions.May(p.Op(), level, permission)
		},
		Settings: o.Sessions, Log: o.Log,
	})
	if err := g.builder.prepare(g); err != nil {
		return nil, err
	}
	g.handle()
	g.sessions.Attach(o.Engine)
	o.Engine.AddSerial(system{"clocks, weather and borders", g.turnSky})
	g.entities.Install(o.Engine, o.Pool.Workers())
	o.Engine.AddCommit(tick.BlockEntities, system{"windows", g.turnPeople})
	o.Engine.AddEnd(system{"level data", g.levels.autosave})
	g.publisher.Attach(o.Engine)
	return g, g.addCommands()
}

type system struct {
	name string
	run  func(*tick.Tick)
}

func (s system) Name() string     { return s.name }
func (s system) Run(t *tick.Tick) { s.run(t) }

func (g *Game) readData() (err error) {
	english, ok := g.data.Files("assets/minecraft/lang/en_us.json")
	if !ok {
		return errors.New("the version data has no language file")
	}
	renamed, ok := g.data.Files("assets/minecraft/lang/deprecated.json")
	if !ok {
		renamed = nil
	}
	if g.lang, err = command.ParseLang(english, renamed); err != nil {
		return err
	}
	if g.items, err = item.NewCatalog(g.data); err != nil {
		return fmt.Errorf("items: %w", err)
	}
	enchantments, err := enchant.Load(g.items)
	if err != nil {
		return fmt.Errorf("enchantments: %w", err)
	}
	if g.book, err = recipe.Load(g.items, enchantments); g.book == nil {
		return fmt.Errorf("recipes: %w", err)
	} else if err != nil {
		g.log.Warnf("Some recipes are left out: %v", err)
	}
	g.loot = loot.New(g.book)
	return nil
}

// greetings are the messages that every client gets once after the login.
func (g *Game) greetings() []out.Message {
	cuttings := g.book.Cuttings()
	stonecutter := make([]out.StonecutterRecipe, len(cuttings))
	for i, c := range cuttings {
		stonecutter[i] = out.StonecutterRecipe{Input: c.Input, Result: c.Result}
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
type looks struct{}

func (looks) Data(*entity.Entity) int32 { return 0 }

func (looks) Details(e *entity.Entity, dst []out.Message) []out.Message {
	l := entities.LivingOf(e)
	if l == nil {
		return dst
	}
	attributes, worn := l.Traits()
	if len(attributes) > 0 {
		dst = append(dst, &out.Attributes{ID: int32(e.ID), Values: attributes})
	}
	if len(worn) > 0 {
		dst = append(dst, &out.Equipment{ID: int32(e.ID), Slots: worn})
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
		a.log.Infof("%s", a.lang.Plain(said.Text))
	}
	a.publisher.Everyone(m)
}
