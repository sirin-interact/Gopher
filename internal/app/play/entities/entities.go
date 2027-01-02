// Package entities runs what moves in the worlds: players, mobs, projectiles, vehicles, dropped items and experience orbs.
//
// All methods belong to the tick goroutine unless they say otherwise. A listener may change the world during a call, so
// callers look entities up again afterwards or check Entity.Removed.
package entities

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Env is what the package needs from the rest of the server. Workers call Items, Rules, Sky and Active at the same time.
type Env struct {
	Data     *registry.Data
	Items    Items
	Rules    Rules
	Audience Audience
	Listener Listener       // nil when nobody listens
	Spells   Spells         // nil when enchantments do nothing
	Loot     Loot           // nil when beings leave nothing
	Shops    Shops          // nil when nobody can trade
	Machines machine.Runner // runs the commands in minecarts; may be nil
	Stores   Stores         // nil when vehicles carry nothing
	Sky      Sky            // nil for a sunny day that never ends
	Blasts   Blasts         // nil when nothing explodes
	Ground   Ground         // nil when changed blocks concern nobody
	Warn     func(error)    // hears of broken loot tables; may be nil
	// Open fills in what a written book leaves open when a player reads it, and tells whether it has changed. It may be nil.
	Open func(p *Player, book item.Stack) (item.Stack, bool)
	// Seen returns what others see of something that a being wears or holds. Nil stands for all of it.
	Seen func(item.Stack) item.Stack
	// Component turns a component from its network form into the saved one. It may be nil when all items have the saved form.
	Component func(t registry.ID, wire []byte) (any, error)
	// Active tells in which loaded chunks entities move. Nil stands for all of them.
	Active func(*tick.Level, geom.ChunkPos) bool
	// Runs returns how many chunks around a player run, and in how many of them beings appear. Nil stands for as many as those in
	// which beings appear usually.
	Runs func(*Player) (all, spawn int32)
	// Travel takes a player to another place together with its client. Nil lets the entities move it alone.
	Travel func(p *Player, to Place, cause string) bool
	// Call runs a function for an entity. It may be nil.
	Call func(e *entity.Entity, function key.Key)
	// Seek finds the nearest structure with a tag and calls done with its place, or nil, on the tick goroutine some time later. It may be nil.
	Seek func(l *tick.Level, from geom.BlockPos, tag key.Key, done func(*geom.BlockPos))
	// Framed hears of every item frame that comes into a level with an item or gets another one. It may be nil.
	Framed func(e *entity.Entity, st item.Stack)
	// Parting gives a player who is about to die what it holds in its windows. It may be nil.
	Parting func(p *Player)
	// Mourn hears that a being that is no player has died. named says whether somebody gave it a name. It may be nil.
	Mourn func(e *entity.Entity, named bool, why func() text.Text)
	// Title adds to a name what the team of its owner has for that. It may be nil.
	Title func(e *entity.Entity, name text.Text) text.Text
	// Settings returns what the owner has decided about a level. Nil stands for the usual settings everywhere.
	Settings func(*tick.Level) Settings
	// Edges returns where the border of a level is. Nil stands for levels without one.
	Edges func(*tick.Level) (west, north, east, south float64)
	// Touches reports whether a player may use a block, which it may not near the spawn and beyond the border. Nil stands for yes.
	Touches func(p *Player, at geom.BlockPos) bool
	// NewMode returns the game mode in which new players start. Nil stands for survival.
	NewMode func() Mode
	// Feats hears of what players do that advancements ask for.
	Feats feat.Hear
	Count feat.Count
	Seed  uint64

	Wild
}

// Items answers questions about stacks. The item catalog implements it.
type Items interface {
	StackSize(item.Stack) int32
	Damageable(item.Stack) bool
	Damage(item.Stack) int32
	MaxDamage(item.Stack) int32
	WithDamage(st item.Stack, points int32) item.Stack
	With(st item.Stack, component registry.ID, saved any) item.Stack
	Encode(item.Stack) *nbt.Compound
	Decode(*nbt.Compound) (item.Stack, error)
	// Unpack takes the first stack out of a bundle. It is false when there is none.
	Unpack(bundle item.Stack) (left, out item.Stack, ok bool)
}

// Sky knows weather and time.
type Sky interface {
	Raining(*tick.Level) bool
	Thundering(*tick.Level) bool
	DayTime(*tick.Level) int64
	// Clock is what a clock shows in a level. Each level has all of them for itself, as on Paper.
	Clock(l *tick.Level, name key.Key) int64
	// Darkness is what night and weather take away from the light of the sky, 0 to 11.
	Darkness(*tick.Level) uint8
}

// Ground changes blocks and lets everything around react to it. It returns false when nothing changed.
type Ground interface {
	Change(l *tick.Level, at geom.BlockPos, to registry.State) bool
	// Form lets a being turn a block into another one. sculk hears an event of the name unless it is empty.
	Form(l *tick.Level, at geom.BlockPos, to registry.State, by *entity.Entity, event key.Key) bool
	// Measured lets the comparators around a place look again.
	Measured(l *tick.Level, at geom.BlockPos)
}

// Feeling lets blocks react to the entities that touch them.
type Feeling interface {
	Ears
	// Reacts tells whether a block wants to hear of what is inside of it, stands on it, or falls on it.
	Reacts(block registry.ID) (inside, under, hit bool)
	Inside(l *tick.Level, e *entity.Entity)
	// Through tells the strings on a straight way that an entity has gone along it within one tick.
	Through(l *tick.Level, e *entity.Entity, from, to geom.Vec3)
	Step(l *tick.Level, at geom.BlockPos, e *entity.Entity)
	Land(l *tick.Level, at geom.BlockPos, e *entity.Entity, fallen float64)
	// Strike tells a block that a projectile has hit it.
	Strike(l *tick.Level, at geom.BlockPos, side geom.Face, where geom.Vec3, by *entity.Entity)
	// Brush takes dust off a block. It reports whether something came out, which wears off the brush.
	Brush(l *tick.Level, at geom.BlockPos, side geom.Face, by *entity.Entity, tool item.Stack) bool
	// Siphon lets a minecart with a hopper take one item from the container above, or from the ground.
	Siphon(l *tick.Level, cart *entity.Entity) bool
	// Kindle lights a fire at a place that is empty.
	Kindle(l *tick.Level, at geom.BlockPos, by *entity.Entity)
	// Douse puts out the fire, candle or campfire at a place.
	Douse(l *tick.Level, at geom.BlockPos, by *entity.Entity)
	// Discharge lets lightning hit a block: rods give power and copper gets its color back.
	Discharge(l *tick.Level, at geom.BlockPos, bolt *entity.Entity)
	// Scorch lights the fires of lightning, at a place and as many more around it, and counts them.
	Scorch(l *tick.Level, at geom.BlockPos, more int, bolt *entity.Entity) int
	// Settles returns what becomes of a block that is put somewhere, air when it breaks at once, and whether it can be there.
	Settles(l *tick.Level, at geom.BlockPos, state registry.State) (registry.State, bool)
	// Powered reports whether redstone lights TNT at a place, or what is there gives power itself.
	Powered(l *tick.Level, at geom.BlockPos) bool
}

type Rules interface {
	Rule(l *tick.Level, name key.Key) int32
	Difficulty(*tick.Level) uint8 // 0 is peaceful, 3 is hard
}

// Audience sends messages to players. A message is only valid during the call.
type Audience interface {
	// Watchers reaches everybody who sees e, except e.
	Watchers(e *entity.Entity, m out.Message)
	// Near reaches all players of a level within a distance, except one of them unless it is nil.
	Near(l *tick.Level, at geom.Vec3, distance float64, except *entity.Entity, m out.Message)
	Everyone(m out.Message)
}

// Entities is the state of the package.
type Entities struct {
	Types *entity.Types

	partTypes [itemParts]registry.ID
	feeling   Feeling // nil when blocks feel nothing
	visits    visits
	smith     smith
	mimics    mimicry
	harm      harm
	strained  [2]bool // which sounds of crossbows that somebody draws have been heard
	lore      []batch
	says      environmentRules
	env       Env
	warning   sync.Mutex // held while Env.Warn runs
	data      *registry.Data
	shapes    *entity.Shapes
	terrain   *path.Terrain
	unseen    *entity.Entity // does not fly to whoever takes it now
	known     known
	hurts     []hurt
	gear      [][]modifier // attribute modifiers of the plain items
	touches   []touch      // by block
	chokes    []bool       // by state: eyes in it suffocate
	kinds     []*species   // by entity type, nil for those that only stand there
	herds     []Herd       // by entity type
	flights   []*flight    // by entity type, nil for those that do not fly
	looks     [][]seen     // by entity type
	babies    []entity.Slot
	locks     []entity.Slot // of babies that never grow up
	tames     []entity.Slot // of the flags of pets
	dances    []entity.Slot
	feigns    []entity.Slot   // of who can play dead
	unsaid    [][]bool        // the metadata of each type that no file has
	usual     []*nbt.Compound // by entity type, see readUsual
	breeds    map[registry.ID]*breed
	classes   map[string][]registry.ID // entity types that extend a class
	warmed    []bool                   // never freeze, by entity type
	snowfeet  []bool                   // powder snow carries them, by entity type
	lawn      []bool                   // grass, by block
	pasture   []bool                   // and mycelium
	fodder    []bool                   // what sheep eat, by block
	tracks    []*track                 // by state
	glides    bool                     // the experiment for minecarts is on
	living    entity.Kinds             // types of all that can push a minecart then
	buoys     bool                     // beings float in water
	swims     bool                     // players swim in it
	lures     bool                     // axolotls look for it
	villagers entity.Kinds
	carriers  []registry.ID               // entity types that carry something
	buckets   map[registry.ID]registry.ID // items that beings of a type fit into
	customs   customs                     // of villagers
	book      *places.Book
	bells     *world.BlockSet
	claimed   [claimKinds]places.Kinds // what villagers claim, by claim
	folk      []villagerPart
	village   folkBlocks // what villagers look for
	habitats  []habitat  // by biome
	seasons   map[season][]habitat
	haunts    map[string]*haunt // by the name of the structure
	doser     *entity.Entity    // the cloud, potion or arrow that gives effects at the moment
	siegeHour int64             // tick of a day at which sieges are drawn, or -1
	largest   int32             // most beings of a kind that appear together
	spaced    []bool            // by type, whether any biome wants them to keep away from each other
	counted   *room             // whose beings the workers count
	headcount func()            // lets them do so, nil without an engine
	shoal     shoal             // those who appear together now
	rolling   loot.Context
	parts     [][]any          // components of the plain items, by item and part
	remedies  []remedy         // by status effect
	ailing    []*entity.Entity // that have effects, in the order they got the first one
	handlers  []handler        // that use something because of a plugin
	rooms     []*room          // by level index
	byName    map[key.Key]*room
	opened    uint32                // levels
	met       map[entity.UUID]visit // villagers who have been in any level
	players   []*Player
	going     []departure // of whom the listener hears right now
	files     map[lot][]*filed
	filings   uint64
	adrift    []*filed         // in no file, although they have been in one
	wanted    map[lot]struct{} // files that somebody adrift belongs to
	late      []*Player        // whose files are to be written
	stale     []lot            // chunks whose files are older than those that others have been saved to
	hears     Frequent         // events somebody waits for
	moves     tick.Spare[struct{ from, to Place }]
	breaths   tick.Spare[int32]
	protected *entity.Entity            // the last one that the listener let nobody hurt
	raided    func(*entity.Entity) bool // or nil
	byBody    map[entity.ID]*Player
	byProfile map[entity.UUID]*Player
	traps     []trap
	hangings  hangings
	stands    stands
	mannequins
	workers  []worker
	scout    worker // of the tick goroutine
	turns    int32  // of the beings that look for a way
	clock    uint64 // ticks since the start
	frozen   bool   // only players move in this tick
	listened uint64 // the same without those in which time stood still
	rand     *rand.Rand
	striking bool // a player hits somebody right now
	amid     bool // in a tick, after the plugins' turn
	last     entity.ID
	frame    []geom.BlockPos // of what is about to appear
	kit      *nbt.Compound   // the loot table for what a spawner is about to let out
	withheld withheld
	turn     []*Player                   // buffer
	quiet    []bool                      // by turn, the players to whom nothing happens
	left     []leftovers                 // by turn, what workers leave over
	whirling []whirling                  // who spins with a trident
	perched  [len(shoulders)]entity.Slot // what clients know of their shoulders
	vehicles []*entity.Entity            // in the order in which plugins hear of them
	near     []*entity.Entity            // buffer
	asked    []*Player                   // buffer
}

// room is one level with what it takes to move things in it.
type room struct {
	sites.Site
	ents     *entity.Index
	space    *entity.Space
	ends     entity.Border
	players  []*Player
	beacons  beacons
	where    whereabouts // all of them by place, in this tick
	humans   []human     // those of them whom beings notice
	unseen   []geom.Vec3 // where the others are
	set      Settings
	seed     int64                 // of the terrain
	doze     float64               // blocks from a player to where everything dozes, 0 when nothing does
	tired    [Herds]int32          // that wanted to wake up in the last tick
	groups   []registry.Category   // with the limits of the settings
	every    []int32               // ticks between the attempts of each group
	lives    map[registry.ID]int32 // of items that do not last as long as others
	saved    map[registry.ID]int32 // the most of a type that a chunk may have on the disk
	heights  [][2]int32            // Stay and Vanish of each group upwards and downwards
	round    bool                  // they are the same as sideways
	ages     []int32               // that an entity of a type reaches, nil when none has a limit
	banned   []*command.Path       // what items say nothing about
	fastLava bool
	heals    bool  // food heals players
	feasts   bool  // players get healthy and fed without doing anything
	around   int32 // as mostAround says in this tick

	// What holds in the present tick, for the workers.
	difficulty     uint8
	darkness       uint8
	raining, sunny bool    // it is sunny by day in any weather but a thunderstorm, and never where the time stands still
	scorch         float64 // chance of the sun to set on fire in a tick
	now            ambience.Scene
	cramming       int32
	storms         bool    // there is a thunderstorm, in which monsters appear by day
	griefs         bool    // beings may change blocks and pick things up
	cartPace       float64 // blocks per tick in the experiment for minecarts
	border         border

	moon float64

	ridden        []entity.ID      // everything with riders
	still         []*entity.Entity // happy ghasts that carry everything
	leads         map[entity.ID]*lead
	tied          []*lead // the same in the order they came
	gloom         gloom
	habitats      []habitat // by biome, when not only those have a say
	habited       []uint64  // by category, as findHabited says
	zone          zone
	census        census
	comers        []tick.Intent // who wants to appear in this tick
	keen, raiders *entity.Group

	places *places.Map
	number uint32                   // of this level among all that there have been, from 1
	called map[geom.ChunkPos]uint64 // chunks to visit because a place in them is free, with the tick from which on they may be asked for
	visits int                      // that are on their way

	stopped stopped
	start   geom.Vec3 // around which nobody appears by itself
	begins  bool      // players do so there
	held    bool      // nobody goes to another level, because the files have everybody
	shut    bool      // nobody comes from another level, because this one is closed
}

func New(env Env) (*Entities, error) {
	types, err := entity.NewTypes(env.Data)
	if err != nil {
		return nil, err
	}
	s := &Entities{
		Types: types, env: env, data: env.Data, shapes: entity.NewShapes(env.Data), terrain: path.NewTerrain(env.Data),
		byName: map[key.Key]*room{}, met: map[entity.UUID]visit{}, byBody: map[entity.ID]*Player{}, byProfile: map[entity.UUID]*Player{},
		files: map[lot][]*filed{}, wanted: map[lot]struct{}{}, turns: 1, rand: rand.New(rand.NewPCG(env.Seed, 0)),
		spaced: make([]bool, len(env.Data.Entities)),
	}
	if env.Listener == nil {
		s.env.Listener = Quiet{}
	}
	if s.known, err = s.findKnown(); err != nil {
		return nil, fmt.Errorf("entities of version %s: %w", env.Data.Version.Name, err)
	}
	if env.Spells == nil {
		s.env.Spells = noSpells{}
	}
	s.book = places.NewBook(env.Data)
	s.bells = world.NewBlockSet(s.data, func(b *registry.Block, _ registry.ID) bool { return b.Key == "minecraft:bell" })
	s.findAttributes()
	s.readDamageTypes()
	s.readGear()
	s.readParts()
	s.readTouches()
	s.readFrost()
	s.readKinds()
	s.readHerds()
	s.readEffects()
	s.readLooks()
	if err := s.readUsual(); err != nil {
		return nil, err
	}
	s.readHangings()
	s.readStands()
	s.readFluids()
	s.readMannequins()
	s.readTracks()
	s.glides, s.living = slices.Contains(env.Data.Features, cartFeature), entity.KindsOf(s.classes["LivingEntity"])
	s.villagers = entity.KindsOf(s.classes["Villager"])
	s.readBuckets()
	s.readSiegeHour()
	if err := s.readBreeds(); err != nil {
		return nil, fmt.Errorf("animals of version %s: %w", env.Data.Version.Name, err)
	}
	if err := s.readHabitats(); err != nil {
		return nil, fmt.Errorf("biomes of version %s: %w", env.Data.Version.Name, err)
	}
	s.readHaunts()
	return s, nil
}

// Renew follows the tags as they are now. No worker may be at work.
func (s *Entities) Renew() {
	s.book.Renew(s.data)
	s.shapes.Renew()
	s.terrain.Renew()
	s.readDamageTypes()
	s.readTouches()
	s.readFrost()
	s.readEffects()
	s.readFluids()
	if s.feeling != nil {
		s.SetFeeling(s.feeling)
	}
	for _, k := range s.kinds {
		if k != nil {
			k.food = s.data.TagsOf(itemTypes)[k.diet]
		}
	}
	s.learn()
	for i := range s.data.Blocks {
		s.fodder[i] = s.data.Blocks[i].Key == "minecraft:short_grass" || s.data.Tagged(blocks, "minecraft:edible_for_sheep", registry.ID(i))
	}
}

// SetFeeling connects the blocks, which are made after the entities.
func (s *Entities) SetFeeling(f Feeling) {
	s.feeling = f
	for i := range s.touches {
		t := &s.touches[i]
		t.inside, t.under, t.hit = f.Reacts(registry.ID(i))
	}
}

// SetWorldSeed names the seed of the terrain of a level that was just added.
func (s *Entities) SetWorldSeed(l *tick.Level, seed int64) { s.rooms[l.Index].seed = seed }

// WorldSeed is what SetWorldSeed has named.
func (s *Entities) WorldSeed(l *tick.Level) int64 { return s.rooms[l.Index].seed }

// NewID returns the next network id.
func (s *Entities) NewID() entity.ID {
	s.last++
	return s.last
}

func (s *Entities) newUUID() entity.UUID {
	var u entity.UUID
	a, b := s.rand.Uint64(), s.rand.Uint64()
	for i := range 8 {
		u[i], u[i+8] = byte(a>>(8*i)), byte(b>>(8*i))
	}
	u[6], u[8] = u[6]&0x0F|0x40, u[8]&0x3F|0x80
	return u
}

// Rename gives an entity that is in no level another UUID.
func (s *Entities) Rename(e *entity.Entity) { e.UUID = s.newUUID() }

// AddLevel gives l its entity store. The engine must know the level already.
func (s *Entities) AddLevel(l *tick.Level) {
	r := &room{Site: sites.Site{Level: l, Data: s.data}, ents: entity.NewIndex(l.Dim.Key), space: s.shapes.Space(l.Blocks), gloom: s.gloomOf(l.Dim.Type), ends: entity.NoBorder, beacons: beacons{reach: s.known.waypoints}}
	s.opened++
	r.number = s.opened
	r.ents.Common, r.space.Beings, r.space.Border = s.known.player, r.ents, &r.ends
	r.ents.Firm, r.ents.Blunt, r.ents.Stops = s.known.firm, s.known.vessels, r.stops
	r.keen, r.raiders = r.ents.Track(s.classes["Warden"]), r.ents.Track(s.classes["Raider"])
	r.places = places.NewMap(s.book, l.Blocks)
	if w, ok := l.Blocks.(*world.World); ok {
		w.BeforeClear(r.places.Follow)
	}
	r.now.Clock = func(clock key.Key) int64 { return s.DayTime(l, clock) }
	r.learnNow(s)
	r.settle(s, s.settingsOf(l))
	l.Ents = r.ents
	for len(s.rooms) <= int(l.Index) {
		s.rooms = append(s.rooms, nil)
	}
	s.rooms[l.Index] = r
	s.byName[l.Dim.Key] = r
}

// Empty takes everybody but players out of a level whose chunks are gone.
func (s *Entities) Empty(l *tick.Level) {
	s.rooms[l.Index].shut = true
	for _, e := range slices.Collect(s.rooms[l.Index].ents.All()) {
		if !isPlayer(e) {
			s.exit(e, entity.Unloaded)
		}
	}
}

// RemoveLevel forgets a level, and who has got into it since its chunks are gone. Players have to leave it before.
func (s *Entities) RemoveLevel(l *tick.Level) {
	r := s.rooms[l.Index]
	for _, e := range slices.Collect(r.ents.All()) {
		r.ents.Remove(e.ID, entity.Unloaded)
	}
	maps.DeleteFunc(s.met, func(_ entity.UUID, v visit) bool { return v.in == r.number })
	if s.rooms[l.Index] = nil; s.byName[l.Dim.Key] == r {
		delete(s.byName, l.Dim.Key)
	}
}

// Level returns the level e is in.
func (s *Entities) Level(e *entity.Entity) *tick.Level {
	if r := s.byName[e.Dim]; r != nil {
		return r.Level
	}
	return nil
}

func (s *Entities) roomOf(e *entity.Entity) *room { return s.byName[e.Dim] }

// Install adds the systems and rules of the package to the engine, which has the given number of workers.
func (s *Entities) Install(e *tick.Engine, workers int) {
	s.workers = make([]worker, workers)
	e.SetRule(tick.MoveEntity, tick.Rule{Apply: s.applyMove, Commit: s.commitMove})
	e.SetRule(tick.Damage, tick.Rule{Commit: s.commitDamage})
	e.SetRule(tick.RemoveEntity, tick.Rule{Commit: s.commitRemoval})
	e.SetRule(tick.SpawnEntity, tick.Rule{Commit: s.noteSpawn})
	e.AddSerial(system{"hearers", func(*tick.Tick) { s.hears, s.amid = s.env.Listener.Wants(), true }})
	e.AddSerial(system{"borders", s.findEnds})
	e.AddSerial(tick.Resting(system{"lures", s.askLures}))
	e.AddSerial(tick.Resting(system{"leads", s.tickLeads}))
	s.headcount = e.Together(counting{s})
	e.AddParallel(tick.RandomTicks, tick.RestingWorkers(spawning{s}))
	e.AddCommit(tick.RandomTicks, tick.Resting(system{"newcomers", s.settleSpawns}))
	e.AddParallel(tick.Entities, tick.RestingWorkers(motion{s}))
	e.AddCommit(tick.Entities, turns{s})
	e.AddCommit(tick.Entities, system{"riders", s.tickRiders})
	e.AddCommit(tick.Entities, tick.Resting(system{"vehicles", s.tickVehicles}))
	e.AddCommit(tick.Entities, system{"status effects", s.tickEffects})
	e.AddCommit(tick.Entities, tick.Resting(system{"handling", s.tickHandling}))
	e.AddCommit(tick.Entities, tick.Resting(system{"noises", s.tickNoises}))
	e.AddCommit(tick.Entities, tick.Resting(system{"traps", s.tickTraps}))
	e.AddCommit(tick.Entities, perches{s})
	e.AddCommit(tick.Entities, tick.Resting(system{"visitors", s.tickVisitors}))
	e.AddCommit(tick.Entities, system{"owed places", s.tickOwed})
	e.AddEnd(system{"removed entities", s.sweep})
}

type system struct {
	name string
	run  func(*tick.Tick)
}

func (s system) Name() string     { return s.name }
func (s system) Run(t *tick.Tick) { s.run(t) }

func (s *Entities) sweep(*tick.Tick) {
	s.clock++
	s.amid = false
	for _, r := range s.rooms {
		if r == nil {
			continue
		}
		for _, e := range r.ents.Gone() {
			// Blocks and plugins take entities out of the store without a word to their riders.
			if !alive(e) && (e.Vehicle != 0 || len(e.Riders) > 0) {
				s.letGo(r, e)
			}
		}
		r.ents.Sweep()
	}
}

func (s *Entities) rule(l *tick.Level, name key.Key) bool { return s.env.Rules.Rule(l, name) != 0 }

func alive(e *entity.Entity) bool { return e != nil && e.Removed == entity.Alive }
