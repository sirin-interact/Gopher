// Package blocks runs what blocks do: placing, breaking, using, spreading, falling, redstone, fluids and explosions.
//
// Behaviour is chosen by the class of a block. All methods belong to the tick goroutine unless they say otherwise. A
// listener may change the world during a call, so callers read blocks again afterwards.
package blocks

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type (
	pos   = geom.BlockPos
	face  = geom.Face
	state = registry.State
	being = *entity.Entity
)

// Env is what the package needs from the rest of the server.
type Env struct {
	Data     *registry.Data
	Items    Items
	Rules    Rules
	Sky      Sky
	Audience Audience
	Beings   Beings
	Spoils   Spoils         // nil when blocks never leave anything behind
	Flora    Flora          // nil when saplings and mushrooms never become big
	Goods    Goods          // nil when containers stay empty
	Listener Listener       // nil when nobody listens
	Machines machine.Runner // runs the commands in blocks
	Log      Logger
	// Active tells in which loaded chunks blocks tick. Nil stands for all of them. Workers call it too.
	Active func(*tick.Level, geom.ChunkPos) bool
	// Works is the same for what needs no entities and no luck: scheduled ticks, block events and block entities. Nil stands for Active.
	Works func(*tick.Level, geom.ChunkPos) bool
	// Regions appends the regions that have active chunks, so that nobody has to go through all of them. It may be nil. Otherwise those
	// chunks are Awake, too.
	Regions func(*tick.Level, []tick.RegionKey) []tick.RegionKey
	// Settings returns what the owner has decided about a level. Nil stands for the usual settings everywhere.
	Settings func(*tick.Level) Settings
	// Edges returns where the border of a level is. Nil stands for levels without one.
	Edges func(*tick.Level) (west, north, east, south float64)
	// Sea returns how high the sea of a level is. Nil stands for 63 everywhere.
	Sea func(*tick.Level) int32
	// Chained is the longest chain of neighbour updates one change may start. Negative means no limit.
	Chained int
	// Conceals names places that clients must not learn about. It may be nil.
	Conceals func(*tick.Level, geom.BlockPos) bool
	// Feats hears of what players do that advancements ask for.
	Feats feat.Hear
	Count feat.Count
	// Frozen are the classes of blocks that keep their state, whatever is next to them.
	Frozen []string
	// Feat hears of what players can be proud of. by is who or what is at work, nil for a machine. It may be nil.
	Feat func(at Place, what Feat, by *entity.Entity, name key.Key, n int, of []item.Stack)
	// Signs does what a click on a line of a sign asks for. It may be nil.
	Signs func(p Player, at Place, front bool, click *nbt.Compound)
	// SignsAsk lets clicks on signs do nothing in versions that have allow_op_features, unless a sign says that they may. Without it
	// this is so only for signs that were placed from items.
	SignsAsk bool
	// Texts puts names, scores and data into a text of a sign that gets new data. It may be nil.
	Texts func(at Place, t any) any
	// Books does that with a book that somebody puts on a lectern. It may be nil.
	Books func(at Place, book item.Stack) item.Stack
	// Loud lets all players of the server hear a level event. It is false when only those near shall hear it. It may be nil.
	Loud func(l *tick.Level, event string, at geom.BlockPos) bool
	// Structures works a structure block that got power. It may be nil.
	Structures func(l *tick.Level, at geom.BlockPos)
	Seed       uint64
}

const usualSea = 63

type Logger interface {
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
}

type Rules interface {
	Rule(l *tick.Level, name key.Key) int32
	Difficulty(*tick.Level) uint8 // 0 is peaceful, 3 is hard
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

// Audience sends messages to players. A message is only valid during the call. The publisher implements it.
type Audience interface {
	Nearby(l *tick.Level, at geom.Vec3, radius float64, except entity.ID, m out.Message)
	Chunk(l *tick.Level, at geom.ChunkPos, m out.Message)
	// Hush keeps what a block is now from those who have its chunk. They hear of its next change.
	Hush(l *tick.Level, at geom.BlockPos)
}

// Beings does to entities what blocks cause.
type Beings interface {
	Hearts
	Describe(*entity.Entity) Being
	// PlayerOf returns a player as blocks see it, or nil for everybody else.
	PlayerOf(*entity.Entity) Player
	// ShotMayGrief reports whether a shot may change blocks. What a mob has shot may only do so under a rule. It is not for mobs themselves.
	ShotMayGrief(*entity.Entity) bool
	// Spawn makes a new entity of a kind with its own logic. It returns nil when that failed.
	Spawn(l *tick.Level, kind registry.ID, at, speed geom.Vec3, logic any) *entity.Entity
	// Fall makes a block that leaves its place an entity. Plugins see it while they are asked whether the block may become to. leave takes the block away then, before they are
	// asked whether the entity may appear. So the block is gone when they only refuse that. It returns nil when nothing falls.
	Fall(at Place, kind registry.ID, to registry.State, logic any, leave func()) *entity.Entity
	// Hatch lets an animal or monster appear. why is a reason in the words of the plugin API. It fails when a plugin objects.
	Hatch(l *tick.Level, kind key.Key, at geom.Vec3, why string) bool
	// Build is Hatch for a being that is made of blocks, also of those that have to be empty.
	Build(l *tick.Level, kind key.Key, at geom.Vec3, why string, of []geom.BlockPos) bool
	// Pour lets the being out of a bucket.
	Pour(l *tick.Level, at geom.BlockPos, bucket item.Stack)
	// Revive lets a copper golem out of its statue. name is nil when it has none.
	Revive(l *tick.Level, at geom.Vec3, yaw float32, name any) bool
	// Release lets one being out of a spawner when there is room for it.
	Release(at Place, b *Brood) Birth
	// Hang shows an item in the air that is going to fall after some ticks. It returns nil in versions that do not have this.
	Hang(l *tick.Level, at geom.Vec3, s item.Stack, after int64) *entity.Entity
	// LetGo shoots or drops what hangs in the air. how tells what a dispenser would do with it. It returns false when nothing hangs there.
	LetGo(e *entity.Entity, how func(item.Stack) *registry.Dispense) bool
	// Pop drops an item somewhere inside of a block.
	Pop(l *tick.Level, p geom.BlockPos, s item.Stack)
	// Withhold collects what Pop, Throw and Serve make in a level during a call instead of dropping it. Let drops such items.
	Withhold(l *tick.Level, do func()) []*entity.Entity
	Let(l *tick.Level, items []*entity.Entity)
	// Throw makes an item that flies. Serve is the same for one that can be picked up at once.
	Throw(l *tick.Level, at, speed geom.Vec3, s item.Stack)
	Serve(l *tick.Level, at, speed geom.Vec3, s item.Stack)
	// Award leaves experience.
	Award(l *tick.Level, at geom.Vec3, points int32)
	// Stack returns what a dropped item is, and the empty stack for all other entities.
	Stack(*entity.Entity) item.Stack
	// SetStack changes a dropped item, which goes away with the empty stack.
	SetStack(l *tick.Level, e *entity.Entity, s item.Stack)

	// Hurt takes the name of a damage type. by is nil when no being is to blame.
	// by is who is to blame, direct what has hit. Both may be nil.
	Hurt(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity)
	// Blow is Hurt by an explosion. It reports whether the explosion may push e. from is where a block burst, or nil.
	Blow(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity, from *geom.Vec3) bool
	// Scald is what the lava in a block does to whoever gets into it.
	Scald(e *entity.Entity, block geom.BlockPos)
	// Afflict gives a being a status effect. Level counts from 0. The cause is one in the words of the plugin API.
	Afflict(e *entity.Entity, effect key.Key, level, ticks int32, ambient bool, cause string)
	// Omen reports whether a being brings a bad omen to a trial. A plain bad omen becomes one of trials.
	Omen(e *entity.Entity) bool
	// Dismiss takes a being out of the world, without its loot.
	Dismiss(e *entity.Entity)
	// Erase takes something out of the world for a reason in the words of the plugin API.
	Erase(e *entity.Entity, why string)
	// Catch keeps a being from falling any farther.
	Catch(*entity.Entity)
	// Skid tells in every tick that something slides down honey, which others hear and see now and then.
	Skid(*entity.Entity)
	// Push changes the speed of an entity. The client of a player is told.
	Push(e *entity.Entity, speed geom.Vec3)
	// Lift moves an entity up a little, so that it does not get stuck in a block that grew.
	Lift(e *entity.Entity, up float64)
	// Douse puts out the flames of an entity, and reports false when there were none.
	Douse(*entity.Entity) bool
	// InPortal tells that an entity is inside of a portal block.
	InPortal(e *entity.Entity, at Place)
	// Dispense does what dispensers do with entities: shooting, dressing, shearing, spawning. It returns what is left of
	// the stack, and false when this kind has nothing to do here.
	Dispense(at Place, way geom.Face, kind string, s item.Stack, how *registry.Dispense) (item.Stack, bool)
	// Wearer returns who would get a piece of armor from a dispenser, or nil.
	Wearer(at Place, way geom.Face, s item.Stack) *entity.Entity
	// PlayerNear is true for anybody in the level who is no spectator when the distance is below 0. With draws those do not count because of whom
	// a plugin wants no mobs.
	PlayerNear(l *tick.Level, at geom.Vec3, distance float64, draws bool) bool
	// PlayerAround is PlayerNear for players at any height.
	PlayerAround(l *tick.Level, x, z, distance float64) bool
	// Thunder lets lightning of a thunderstorm strike. rod says whether that is on top of a lightning rod.
	Thunder(l *tick.Level, at geom.BlockPos, rod bool)
	// Smashes reports whether something that flies may break a pot or another fragile block. may tells whether an item lets adventurers do so.
	Smashes(e *entity.Entity, may func(item.Stack) bool) bool
	// PlayerBehind returns the player who is to blame for what an entity does, or 0.
	PlayerBehind(*entity.Entity) entity.ID
	// MayTouch reports whether a player may change a block with his hands. It is true for all others.
	MayTouch(e *entity.Entity, at geom.BlockPos) bool
	// Warn makes a shrieker warn a player and those around, and returns how often they have been. It fails when it is too soon.
	Warn(l *tick.Level, at geom.BlockPos, who *entity.Entity) (level int32, ok bool)
	// Darken is the answer to that: darkness, a sound from the deep, and a warden in the end.
	Darken(l *tick.Level, at geom.BlockPos, level int32)
	// Signal returns what a comparator reads from the item frame in a block that looks to a side, or -1 without one.
	Signal(l *tick.Level, at geom.BlockPos, side geom.Face) int
	// Dislodge takes something off its wall, or a cushion off the ground. It returns false for everything else.
	Dislodge(*entity.Entity) bool
	// Shatter shows how what a player holds breaks.
	Shatter(e *entity.Entity, off bool)
	// Tie lets a player tie what it leads to a fence. It returns false when there is nothing.
	Tie(by *entity.Entity, at geom.BlockPos, off bool) bool
	// CargoIn returns a vehicle inside of a box that carries something, and what that is, or nil. Cargo asks one vehicle.
	CargoIn(l *tick.Level, in geom.AABB) (*entity.Entity, Inventory)
	// OrderIn returns how often the command of a minecart inside of a box has worked the last time, or false when none there has one.
	OrderIn(l *tick.Level, in geom.AABB) (int32, bool)
	Cargo(*entity.Entity) Inventory
	// Blasted shows an explosion to the players near. by is what exploded, nil for a block, and pushed what that did to the speed of everybody. It
	// belongs to the blocks afterwards.
	Blasted(l *tick.Level, m *out.Burst, by *entity.Entity, pushed map[entity.ID]geom.Vec3)
	Keen
	Wildlife
}

// Wildlife is what animals have to do with blocks.
type Wildlife interface {
	CatOn(l *tick.Level, at geom.BlockPos) bool
	// LeaveHive lets a bee out in front of its hive. It is false when there is no room, or a plugin objects.
	LeaveHive(l *tick.Level, front geom.BlockPos, bee *nbt.Compound, angryAt *entity.Entity) bool
	// AngerBees turns the bees around a hive against the players near it.
	AngerBees(l *tick.Level, at geom.BlockPos)
	HearNote(l *tick.Level, at geom.BlockPos)
	// HearMusic comes every second from a jukebox that plays, HearSong when a song begins.
	HearMusic(l *tick.Level, at geom.BlockPos)
	HearSong(l *tick.Level, at geom.BlockPos)
	// LandArrives finds the beds, bells and other places in a chunk that villagers claim.
	LandArrives(l *tick.Level, c *world.Column)
	WorldSeed(l *tick.Level) int64
}

// Being is what blocks have to know about an entity besides its body.
type Being struct {
	Eyes     float32 // height above its feet
	Living   bool
	Dead     bool // it falls over
	Sneaking bool
	Burning  bool
	InTheWay bool    // no block may be put where it is
	Weighs   bool    // presses plates and strings
	BlastOff bool    // explosions do nothing to it
	Creative bool    // plays in creative mode
	Flies    bool    // does so in the air, where no explosion pushes it
	Noisy    bool    // sculk hears it
	Soft     bool    // it is an item of wool, of which sculk feels only the weight
	Firm     float64 // share of the push of an explosion it resists
	Hangs    bool    // on a block, where an explosion in water does nothing to it
}

// Items answers questions about stacks.
type Items interface {
	StackSize(item.Stack) int32
	// Tool returns how a stack digs.
	Tool(item.Stack) Tool
	// Wear returns what is left of a tool that was used, after its enchantments had their say.
	// Wear returns how many of some points an item loses, as far as its enchantments do not prevent it, Worn what is left then.
	Wear(s item.Stack, points int32) int32
	Worn(s item.Stack, points int32) item.Stack
	// Bottled returns a bottle of water, and IsWater recognises its content in any item.
	Bottled() item.Stack
	IsWater(item.Stack) bool
	// Parries reports whether somebody can block attacks with a stack, as with a shield.
	Parries(item.Stack) bool
	// Compost, Dispense and Transformer tell what a stack is good for in a composter, in a dispenser and on blocks.
	// Dispense returns nil for what is only thrown out, Transformer "" for what changes no blocks. The name of a Transformer has a namespace
	// when the item names a file, and none when it stands for a table of the version.
	Compost(item.Stack) (registry.Compost, bool)
	Dispense(item.Stack) *registry.Dispense
	Transformer(item.Stack) string
	// Layers works out how much a stack adds to the composter at a place. It is false where Compost says all.
	Layers(at Place, sky Sky, by *entity.Entity, s item.Stack) (int32, bool)
	// Behaviour is Dispense for a name, or nil without a file of that name that works.
	Behaviour(name key.Key) *registry.Dispense
	// Transforms returns what a file with the name of a Transformer does to blocks, in its order. It is false without such a file, or when it is broken.
	Transforms(name key.Key) ([]Transform, bool)
	// FitsInBox is false for what may not go into a shulker box, such as another one.
	FitsInBox(item.Stack) bool
	// Imprint returns what a stack carries for the block entity it becomes, such as a name or the content of a shulker
	// box, in the saved form of a block entity of a kind. Nil stands for nothing. With bare set, raw data of a block entity is left out.
	Imprint(s item.Stack, kind registry.ID, bare bool) *nbt.Compound
	// Properties returns what a stack says about the state of its block, such as the level of a light. Nil stands for nothing.
	Properties(s item.Stack) *nbt.Compound
	// Washed returns a stack of dyed things without their color, or the first shulker box or banner of a stack without its color or
	// its last pattern. It reports false for everything else.
	Washed(item.Stack) (item.Stack, bool)
	// Breaks reports whether an item lets adventurers break the block at a place.
	Breaks(l *tick.Level, s item.Stack, at geom.BlockPos) bool
}

// Transform is one of the things that an item does to blocks.
type Transform struct {
	*registry.Transform // without Changes
	// Becomes returns what comes to the place of a block. It is false when the next Transform counts.
	Becomes func(b *Blocks, l *tick.Level, at geom.BlockPos) (registry.State, bool)
}

// Spoils decides what broken blocks leave behind.
type Spoils interface {
	Drops(l *tick.Level, dst []item.Stack, b *Broken) []item.Stack
	// Roll uses another table than the one of the block.
	Roll(l *tick.Level, dst []item.Stack, table key.Key, b *Broken) []item.Stack
	// Entire returns a hive as an item with its bees and its honey.
	Entire(b *Broken) item.Stack
	// Experience returns what is left of the experience in a block when it is broken with a tool.
	Experience(tool item.Stack, points int32) int32
	// Enchanted reports whether a tool has an enchantment with a tag.
	Enchanted(tool item.Stack, tag key.Key) bool
}

// Broken is a block that was destroyed.
type Broken struct {
	Pos    geom.BlockPos
	State  registry.State
	Entity *world.BlockEntity // nil without one
	Tool   item.Stack
	By     *entity.Entity // nil when nobody did it
	Blast  float32        // radius of the explosion, 0 without one
	Seed   int64          // makes a table give the same again, 0 for luck
}

// Flora grows features of the terrain, such as trees.
type Flora interface {
	// Grow plans a feature and returns the changed blocks. It fails when there is no room.
	Grow(l *tick.Level, feature key.Key, at geom.BlockPos, r *rand.Rand) ([]Change, bool)
	Knows(feature key.Key) bool
	// Flower returns one of the flowers that grow in the biome of a place. It is false where there are none.
	Flower(l *tick.Level, at geom.BlockPos, r *rand.Rand) (registry.State, bool)
}

// Change is one block of a bigger change.
type Change struct {
	Pos   geom.BlockPos
	State registry.State
}

// Blocks is the state of the package.
type Blocks struct {
	env               Env
	data              *registry.Data
	table             *block.Table
	kinds             []kind       // by block
	rates             []blockRates // by state
	tags              tags
	spawnFluids       []bool // by fluid: frogs lay on it
	caneFluids        []bool // cane stands beside it
	bubbleFluids      []bool // bubbles rise in it
	known             known
	portals           *world.BlockSet
	says              attributes
	drives            [len(driveBlocks)]registry.ID // the kinds of command blocks
	deed              deed
	noises            noise.IDs       // game events
	audible, stealthy []bool          // game events that sensors hear, and those that sneaking avoids
	alarming, shrill  []bool          // game events that wardens and shriekers hear
	echoes            [15]registry.ID // of amethyst, by frequency
	sounds            sounds
	levels            []*level // by level index
	gone              *level   // stands in for those that were removed
	rand              *rand.Rand
	shapes            *entity.Shapes
	barren            bool // nothing falls out of what breaks just now, nor out of what that breaks

	fitsInBox            func(item.Stack) bool
	transforms           map[string][]Transform // of the tables, by tool
	ownUse               []bool                 // by item: it does something else to blocks
	hanging              []registry.ID          // by item: the block for walls
	candleCakes          []state                // by the block of the candle
	potted               []state                // by the block of the plant
	emptyPot             state
	buds                 [4]state  // of amethyst, the smallest first
	meadow               []state   // flowers that sprout from bone meal
	tips                 block.Set // of vines and kelp
	webs                 block.Set
	enders               block.Set // ender chests
	unsung               block.Set // blocks that count items put into them in their own way
	older                []registry.ID
	younger              []registry.ID // what older leads from
	waxed                []bool
	agedness             []uint8  // of copper, 1 for new, 0 for everything else
	dyes                 []string // names of the colors
	vegetation           block.Set
	snow                 block.Set
	small, large         registry.ID // particles of explosions
	breath, storm        registry.ID // and of gusts
	arrows, carts, boats []bool      // by entity type
	directed             bool        // power flows through wires the way of the redstone experiment
	brushFailed          bool        // a dispenser has tried in vain to brush since the start

	diggers  map[entity.ID]*digger
	turn     []entity.ID // buffer
	picks    []picks     // random ticks found by each worker
	picked   []picked    // the chunks of all of them, in order
	survey   survey
	hot      Frequent             // events somebody waits for
	spurned  map[footing]struct{} // whom listeners have refused in this tick
	messages messages
	drops    []item.Stack            // buffer
	reached  []uint64                // buffer
	nearby   []being                 // buffer
	pushed   map[entity.ID]geom.Vec3 // buffer
	before   Cells                   // buffer
	owners   []uint16                // buffer

	lays       []*laying // structures on their way into the world, the first one at work
	laid       int       // blocks of them in this tick
	busyLaying bool

	reactions []reaction // by state
	signals   []signal   // by state
	kept      uint32     // how often the power in a comparator has changed
	recipes   uint64     // what Goods said of them when the machines last looked
}

func New(env Env) (*Blocks, error) {
	table, err := block.New(env.Data)
	if err != nil {
		return nil, err
	}
	b := &Blocks{
		env: env, data: env.Data, table: table, diggers: map[entity.ID]*digger{},
		rand: rand.New(rand.NewPCG(env.Seed, 0)), shapes: entity.NewShapes(env.Data), fitsInBox: env.Items.FitsInBox,
	}
	b.directed = slices.Contains(env.Data.Features, flowFeature)
	if env.Listener == nil {
		b.env.Listener = Quiet{}
	}
	if err := b.findKnown(); err != nil {
		return nil, fmt.Errorf("blocks of version %s: %w", env.Data.Version.Name, err)
	}
	b.portals = world.NewBlockSet(b.data, func(b *registry.Block, _ registry.ID) bool { return b.Key == "minecraft:nether_portal" })
	b.findAttributes()
	b.findTags()
	b.findSounds()
	b.learnNoises()
	b.learnKinds()
	b.learnRates()
	b.learnTransforms()
	b.learnReactions()
	b.learnSignals()
	return b, nil
}

// Neighbourhood searches ask for these values repeatedly. They change
// only when the block definitions or their tags change.
type blockRates struct {
	ignite, burn uint8
	soil         uint8
	distance     uint8 // leaves to the nearest log
	air          bool
	dam          bool // neither liquid can flow into this dry block
}

func (b *Blocks) learnRates() {
	t := b.table
	b.rates = make([]blockRates, len(b.data.States))
	for i := range b.rates {
		s, r := state(i), &b.rates[i]
		r.air = t.Any(s, registry.Air)
		r.dam = t.Liquid(s) == block.Dry && !t.In(s, b.tags.Washes)
		switch {
		case t.In(s, b.tags.StopsLeafDecay):
			r.distance = 0
		case b.kinds[t.Block(s)].is(leaves):
			r.distance = uint8(t.Get(s, block.Distance))
		default:
			r.distance = farFromLog
		}
		if !t.Is(s, block.Waterlogged) {
			info := &b.data.Blocks[t.Block(s)]
			r.ignite, r.burn = info.IgniteOdds, info.BurnOdds
		}
		if t.In(s, b.tags.GrowsCrops) {
			r.soil = 1
			if t.Get(s, block.Moisture) > 0 {
				r.soil = 3
			}
		}
	}
}

// Barren says whether something falls out of what breaks from now on, and returns what was said before. Whoever acts for himself in the middle of
// a break, such as a listener, says that it does.
func (b *Blocks) Barren(now bool) (before bool) {
	before, b.barren = b.barren, now
	return before
}

// Renew follows the tags as they are now. No worker may be at work.
func (b *Blocks) Renew() {
	b.survey.clear()
	b.shapes.Renew()
	b.findTags()
	b.learnRates()
	b.learnNoises()
	b.learnSupport()
	b.learnBeings()
	b.snow = b.group("snow")
	b.each((*level).learn)
	b.each((*level).wakeAll)
}

// AddLevel makes blocks of l live. The engine must know the level already.
func (b *Blocks) AddLevel(l *tick.Level, w *world.World) {
	lvl := &level{Level: l, b: b, world: w, space: b.shapes.Space(l.Blocks), ends: entity.NoBorder, announced: map[blockEvent]struct{}{}, burnouts: map[pos]*burnout{}, ears: map[geom.ChunkPos][]*ear{}}
	if lvl.space.Beings, _ = l.Ents.(*entity.Index); lvl.space.Beings != nil {
		lvl.space.Beings.Moving = lvl.appendMoving
	}
	lvl.ticks, lvl.tickBlock, lvl.tickFluid, lvl.findLying = lvl.works, lvl.runBlock, lvl.runFluid, lvl.addLying
	lvl.findVisitor = lvl.meet
	lvl.space.Border, lvl.clock = &lvl.ends, lvl.timeOf
	w.Heed(lvl.mindful())
	lvl.learn()
	if lvl.sea = usualSea; b.env.Sea != nil {
		lvl.sea = b.env.Sea(l)
	}
	if lvl.obey(Usual()); b.env.Settings != nil {
		lvl.obey(b.env.Settings(l))
	}
	for len(b.levels) <= int(l.Index) {
		b.levels = append(b.levels, nil)
	}
	b.levels[l.Index] = lvl
}

// RemoveLevel forgets a level whose chunks are gone. Who still asks for its blocks, such as an open window, finds none.
func (b *Blocks) RemoveLevel(l *tick.Level) {
	if b.gone == nil {
		b.gone = b.levels[l.Index]
	}
	b.levels[l.Index] = nil
}

func (b *Blocks) of(l *tick.Level) *level {
	if lvl := b.levels[l.Index]; lvl != nil {
		return lvl
	}
	return b.gone
}

// Engine runs the systems of the package.
type Engine interface {
	AddSerial(tick.Serial)
	AddParallel(tick.Stage, tick.Parallel)
	AddCommit(tick.Stage, tick.Serial)
}

// Install adds the systems of the package to the engine, which has the given number of workers.
func (b *Blocks) Install(e Engine, workers int) {
	b.picks = make([]picks, workers)
	b.survey.flows = make([]flow, min(workers, maxSearches))
	e.AddSerial(system{"listeners", func(*tick.Tick) { b.hot = b.env.Listener.Wants() }})
	e.AddSerial(system{"borders", func(*tick.Tick) { b.each((*level).findEnds) }})
	e.AddSerial(surveyed{system{"block ticks", b.runBlockTicks}, b, perLevel((*level).surveyBlocks)})
	e.AddSerial(surveyed{system{"fluid ticks", b.runFluidTicks}, b, perLevel((*level).surveyFluids)})
	e.AddSerial(system{"digging", b.advanceDigging})
	e.AddSerial(system{"structures", b.runLays})
	e.AddParallel(tick.RandomTicks, tick.RestingWorkers(randomTicks{b}))
	e.AddCommit(tick.RandomTicks, surveyed{system{"random ticks", b.runRandomTicks}, b, (*Blocks).surveyPlants})
	e.AddCommit(tick.BlockEvents, surveyed{system{"block events", b.runBlockEvents}, b, perLevel((*level).surveyPistons)})
	e.AddCommit(tick.Entities, tick.Resting(system{"falling blocks", b.runBodies}))
	e.AddCommit(tick.BlockEntities, surveyed{system{"block entities", b.runBlockEntities}, b, perLevel((*level).surveyEntities)})
	e.AddCommit(tick.BlockEntities, surveyed{system{"vibrations", b.runVibrations}, b, perLevel((*level).surveyCharges)})
}

type system struct {
	name string
	run  func(*tick.Tick)
}

func (s system) Name() string     { return s.name }
func (s system) Run(t *tick.Tick) { s.run(t) }

func (b *Blocks) active(l *tick.Level, p geom.ChunkPos) bool {
	return b.env.Active == nil || b.env.Active(l, p)
}

func (b *Blocks) works(l *tick.Level, p geom.ChunkPos) bool {
	if b.env.Works == nil {
		return b.active(l, p)
	}
	return b.env.Works(l, p)
}

// each calls f with every level the package knows.
func (b *Blocks) each(f func(*level)) {
	for _, l := range b.levels {
		if l != nil {
			f(l)
		}
	}
}

// Attach reads the block entities of a chunk that was just loaded. It has to be called before the entities of the chunk enter.
func (b *Blocks) Attach(l *tick.Level, c *world.Column) {
	b.env.Beings.LandArrives(l, c)
	lvl := b.of(l)
	maps.DeleteFunc(lvl.lids, func(p pos, _ enderLid) bool { return p.Chunk() == c.Pos || !lvl.loaded(p) })
	places := make([]uint32, 0, len(c.Entities))
	for at := range c.Entities {
		places = append(places, at)
	}
	slices.Sort(places)
	for _, at := range places {
		lvl.adopt(c.Entities[at])
	}
}
