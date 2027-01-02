package entities

import (
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Settings is what the owner of a server decides about the beings and things of one level.
type Settings struct {
	// Merge is how far apart equal items flow together, sideways between their boxes. MergeOrbs is the same for new
	// experience, 0 to leave that to the orbs.
	Merge, MergeOrbs float64

	// What lies around vanishes after so many ticks.
	ItemLife                            int32
	ItemLives                           map[key.Key]int32 // of some items
	ArrowLife, FreeArrowLife, MobArrows int32             // those of players, from creative mode and of everybody else
	TridentLife                         int32
	FlyingArrows                        int32             // ticks after which one ages as if it was stuck, below 0 for never
	Lives                               map[key.Key]int32 // of entities of other types

	Hunger Hunger

	VoidDamage float32  // 0 for none
	VoidDepth  float64  // blocks below the level where it begins
	Ceiling    *float64 // height from which on there is void too, nil for none
	NoVoid     bool     // nothing ends there

	NoAnimals bool // nothing peaceful appears by itself

	Leniency float64 // blocks that a player may touch beyond its reach, because its client is ahead

	Pushes          int32 // beings that push one in a tick
	CrampedPlayers  bool  // too many beings in one place hurt players too
	CrampedClimbers bool  // and those that hold on to a ladder
	FreeVessels     bool  // boats and minecarts obey OnlyPlayersPush too

	SpawnReach int32 // beings appear up to so many times 16 blocks from a player, where its surroundings run
	Shared     bool  // all players share one limit instead of having their own
	SpawnLight int32 // most light of blocks that monsters stand, below 0 for that of the dimension
	Groups     map[string]Group
	Cylinder   bool // the distances in Groups count apart for the height, not as an ellipsoid
	NoArrivals bool // nothing appears by itself

	QuickShields bool // a hit that a shield stops is not followed by a pause
	LazyGear     bool // what somebody holds counts from the next tick on, not at once

	DullCaged, DullSwim bool     // what comes out of a spawner has no will of its own, but keeps its head above water
	DullLeaked          bool     // the same for what comes out of a portal by itself
	StillStands         bool     // armor stands never move
	NoCrits, KeepSprint bool     // when players hit
	MildZombies         bool     // that leave villagers alone
	OnlyPlayersPush     bool     // beings
	LooseShots          bool     // that do not get the speed of whoever shoots
	LoosePearls         bool     // ender pearls belong to their chunks, as up to 1.21.1
	StrayPearls         bool     // and forget with them who threw them
	Lead                float64  // blocks at which one breaks
	BabySpeed           float64  // that small zombies have more, as a share
	TrapOdds            float64  // of a skeleton horse in lightning, for each point of difficulty
	FlatMerge           bool     // items flow together sideways only
	WalledMerge         bool     // and not where a block is between them
	SlickBorder         bool     // spiders do not climb the border of the world
	OrbGroups           int32    // orbs of different ones never flow together
	Banned              []string // NBT paths that items say nothing about to the beings that come out of them
	MostInOrb           int32    // experience, below 1 for no limit
	HangingCheck        int32    // ticks between two looks whether a wall is still there
	BiteLeast, BiteMost int32    // ticks until a fish comes
	CountAll            bool     // those that did not appear by themselves fill the limits too
	Slimes              Slimes
	Lived               int64             // ticks that players spent near any chunk, below 0 to count them
	Refills             loot.Refills      // of what vehicles carry
	KindTraders         bool              // prices never fall because nobody buys something
	Hoarding            bool              // loot comes in stacks that are larger than usual when its table says so
	Saved               map[key.Key]int32 // the most entities of a type that are saved with one chunk

	Breakers     map[key.Key]uint8 // difficulties in which beings of some types break doors, one bit each; others do so as in the game
	ZombiesTake  bool              // all of them pick things up
	BonesTake    bool              // all skeletons do
	EggsLast     bool              // zombies leave those of turtles alone
	PiglinsShare bool              // they do not mind who opens or breaks what is theirs
	Infection    float64           // share of the villagers killed by zombies that become ones, below 0 for that of the difficulty
	WeakWithers  bool              // the wither effect works on withers
	WeakBones    bool              // and on wither skeletons
	WeakSpiders  bool              // poison works on spiders
	LooseGolems  bool              // villagers also call iron golems to places where no block bears them
	WaterLow     int32             // heights between which squid, dolphins and fish appear
	WaterHigh    int32
	NoClouds     bool // creepers take their effects with them
	FastParrots  bool // they stay on the shoulders of players who move, until these crouch
	NoPatrols    bool
	Patrols      PatrolTimes
	CreativeRest bool // no phantoms come to players in creative mode
	Phantoms     PhantomTimes
	Traders      TraderTimes

	Dozes    [Herds]Doze
	Unseen   bool // spectators keep nothing awake
	Tireless bool // villagers go on with their work while they doze
	Fearful  bool // and wake up when a zombie comes
}

// Slimes says where they live.
type Slimes struct {
	Everywhere      bool
	Salt            int64   // of the chunks that have them
	Deep, Low, High float64 // below the first in those chunks, between the others in swamps
}

// PatrolTimes says when patrols come.
type PatrolTimes struct {
	Every int32   // ticks between two tries, and up to a minute more
	Odds  float64 // of a try
	Day   int32   // on which the first one comes
	// Each player waits for patrols of its own, and has to play until Day itself.
	Apart, Lived bool
}

// PhantomTimes says when phantoms come and whom they hunt.
type PhantomTimes struct {
	Least, Most int32 // seconds between two tries
	Awake       int32 // ticks without sleep before they come, below 0 for never
	Fair        bool  // they spare players who have slept
}

// TraderTimes says when wandering traders come. The odds are in percent.
type TraderTimes struct {
	Minute, Every     int32 // ticks after which the time that is left becomes less, and between two tries
	First, More, Most int32 // odds of the first try, what each one in vain adds, and where that ends
}

// Group is a category of mobs, such as "monster". Values below 0 stand for those of the game.
type Group struct {
	Limit      int32 // for each player
	Every      int32 // ticks between the attempts, 0 for never
	Stay, Gone int32 // blocks from a player: they never vanish within the first, and at once beyond the second
	// The same upwards and downwards.
	StayUp, GoneUp int32
}

// breaksDoors reports whether beings of a type break doors in a level as it is now. usual are the difficulties in which the game lets them.
func (r *room) breaksDoors(info *registry.EntityType, usual uint8) bool {
	if own, ok := r.set.Breakers[info.Key]; ok {
		usual = own
	}
	return usual>>r.difficulty&1 != 0
}

// Hunger is the exhaustion that actions cost.
type Hunger struct {
	Hit, Jump, SprintJump, Heal float32
	Sprint, Swim, Walk          float32 // per block
}

// Usual are the settings of the game.
func Usual() Settings {
	return Settings{
		Merge: 0.5, ItemLife: thingLife, ArrowLife: arrowLife, FreeArrowLife: arrowLife, MobArrows: arrowLife, TridentLife: arrowLife, FlyingArrows: flyingArrows,
		Hunger:     Hunger{Hit: attackCost, Jump: jumpCost, SprintJump: sprintJumpCost, Heal: healCost, Sprint: sprintCost, Swim: swimCost},
		VoidDamage: voidDamage, VoidDepth: voidDepth, Pushes: mostPushes, Leniency: lagReach, SpawnReach: spawnReach, SpawnLight: -1, Lived: -1,
		Lead: leadBreaks, BabySpeed: babySpeed, TrapOdds: trapOdds, MostInOrb: -1, HangingCheck: looksEvery, BiteLeast: 100, BiteMost: 600, OrbGroups: orbGroups,
		Banned:   []string{"Pos", "Motion", "sleeping_pos"},
		Slimes:   Slimes{Salt: slimeSalt, Deep: deepSlime, Low: 50, High: 70},
		WaterLow: seaBottom, WaterHigh: seaTop, Infection: -1,
		Patrols:  PatrolTimes{Every: patrolsEvery, Odds: patrolsOdds, Day: patrolsDay},
		Phantoms: PhantomTimes{Least: 60, Most: 119, Awake: phantomsAwake},
		Traders:  TraderTimes{Minute: arrivalMinute, Every: arrivalEvery, First: arrivalFirst, More: arrivalFirst, Most: arrivalMost},
	}
}

// Decided returns what the owner has decided about a level that is open.
func (s *Entities) Decided(l *tick.Level) *Settings { return &s.rooms[l.Index].set }

func (s *Entities) settingsOf(l *tick.Level) Settings {
	if s.env.Settings == nil {
		return Usual()
	}
	return s.env.Settings(l)
}

// Reconfigure takes over the settings of all levels as they are now.
func (s *Entities) Reconfigure() {
	for _, r := range s.rooms {
		if r != nil {
			r.gloom = s.gloomOf(r.Dim.Type)
			r.settle(s, s.settingsOf(r.Level))
		}
	}
	s.hurryVisitors()
}

// settle takes over the settings of a level.
func (r *room) settle(s *Entities, set Settings) {
	r.set = set
	r.set.SpawnReach = min(set.SpawnReach, spawnReach) // nothing appears further away
	if set.SpawnLight >= 0 {
		r.gloom.blocks = uint8(min(set.SpawnLight, 15))
	}
	r.saved = nil
	for name, most := range set.Saved {
		if id := s.Types.ID(name); id != registry.None && most >= 0 {
			if r.saved == nil {
				r.saved = map[registry.ID]int32{}
			}
			r.saved[id] = most
		}
	}
	r.ages = nil
	for name, life := range set.Lives {
		if id := s.Types.ID(name); id != registry.None && id != s.known.player && life >= 0 {
			if r.ages == nil {
				r.ages = make([]int32, len(s.data.Entities))
				for i := range r.ages {
					r.ages[i] = math.MaxInt32
				}
			}
			r.ages[id] = life
		}
	}
	r.banned = nil
	for _, text := range set.Banned {
		path, err := command.ParsePath(text)
		if err != nil {
			s.warn(fmt.Errorf("%q is no path to data of entities: %w", text, err))
			continue
		}
		r.banned = append(r.banned, path)
	}
	r.doze = 0
	for _, d := range set.Dozes {
		if d.Beyond > 0 {
			r.doze = max(r.doze, float64(d.Beyond)+widestDozer)
		}
	}
	r.lives = nil
	for name, life := range set.ItemLives {
		if id := s.data.ID("minecraft:item", name); id != registry.None {
			if r.lives == nil {
				r.lives = map[registry.ID]int32{}
			}
			r.lives[id] = life
		}
	}
	r.groups = append(r.groups[:0], s.data.Categories...)
	r.every, r.heights, r.round = make([]int32, len(r.groups)), make([][2]int32, len(r.groups)), !set.Cylinder
	for i := range r.groups {
		c := &r.groups[i]
		r.heights[i] = [2]int32{c.Stay, c.Vanish}
		r.settleGroup(s, i)
		own, ok := set.Groups[c.Name]
		if !ok {
			continue
		}
		if own.Stay >= 0 {
			c.Stay = own.Stay
		}
		if own.Gone >= 0 {
			c.Vanish = own.Gone
		}
		if own.StayUp >= 0 {
			r.heights[i][0] = own.StayUp
		}
		if own.GoneUp >= 0 {
			r.heights[i][1] = own.GoneUp
		}
		r.round = r.round && r.heights[i] == [2]int32{c.Stay, c.Vanish}
	}
}

// beyond reports whether a player is further away than the distances of a group.
func (r *room) beyond(p *Player, at geom.Vec3, side, up int32) bool {
	x, y, z := p.Body.Pos.X-at.X, p.Body.Pos.Y-at.Y, p.Body.Pos.Z-at.Z
	if r.set.Cylinder {
		return x*x+z*z > sq(side) || y*y > sq(up)
	}
	return (x*x+z*z)/sq(max(side, 1))+y*y/sq(max(up, 1)) > 1
}

// settleGroup gives a category of mobs the limit and the pace that the owner wants.
func (r *room) settleGroup(s *Entities, i int) {
	c := &r.groups[i]
	c.Cap = s.data.Categories[i].Cap
	if r.every[i] = 1; c.Persistent {
		r.every[i] = animalsEvery
	}
	own, ok := r.set.Groups[c.Name]
	if ok && own.Limit >= 0 && c.Cap >= 0 {
		c.Cap = own.Limit
	}
	if ok && own.Every >= 0 {
		r.every[i] = own.Every
	}
}

// Quota returns how many mobs of a category may appear by themselves for each player, and the ticks between the attempts. ok is
// false for a category that never does.
func (s *Entities) Quota(l *tick.Level, category string) (limit, every int32, ok bool) {
	r := s.rooms[l.Index]
	i := slices.IndexFunc(r.groups, func(c registry.Category) bool { return c.Name == category })
	if i < 0 || r.groups[i].Cap < 0 {
		return 0, 0, false
	}
	return r.groups[i].Cap, r.every[i], true
}

// SetLimit and SetPace change what Quota returns until the server stops. Below 0 they bring back what the owner wants.
func (s *Entities) SetLimit(l *tick.Level, category string, limit int32) bool {
	return s.requote(l, category, func(r *room, i int) {
		if limit >= 0 {
			r.groups[i].Cap = limit
			return
		}
		every := r.every[i]
		r.settleGroup(s, i)
		r.every[i] = every
	})
}

func (s *Entities) SetPace(l *tick.Level, category string, every int32) bool {
	return s.requote(l, category, func(r *room, i int) {
		if every >= 0 {
			r.every[i] = every
			return
		}
		limit := r.groups[i].Cap
		r.settleGroup(s, i)
		r.groups[i].Cap = limit
	})
}

func (s *Entities) requote(l *tick.Level, category string, change func(r *room, i int)) bool {
	if _, _, ok := s.Quota(l, category); !ok {
		return false
	}
	r := s.rooms[l.Index]
	change(r, slices.IndexFunc(r.groups, func(c registry.Category) bool { return c.Name == category }))
	return true
}

// attempts is how often a category has its turn in the ticks that a chunk makes up for.
func (r *room) attempts(group int, now uint64) (n int) {
	every := uint64(r.every[group])
	if every == 0 {
		return 0
	}
	now += spawnTurns * every // which keeps the difference and is never less than 0 below
	return int(now/every - (now-spawnTurns)/every)
}

// void reports whether a height is so far outside of the level that everything ends there.
func (r *room) void(y float64) bool {
	return (y < float64(r.Dim.MinY)-r.set.VoidDepth || r.set.Ceiling != nil && y >= *r.set.Ceiling) && !r.set.NoVoid
}

// Void returns the damage that a height does because it is too far outside of a level, for beings that somebody else moves.
func (s *Entities) Void(l *tick.Level, y float64) (damage float32, ok bool) {
	r := s.rooms[l.Index]
	return r.set.VoidDamage, r.set.VoidDamage > 0 && r.void(y)
}

func (r *room) itemLife(item registry.ID) int32 {
	if life, ok := r.lives[item]; ok {
		return life
	}
	return r.set.ItemLife
}

// hunger is what the level of a player says about exhaustion.
func (s *Entities) hunger(p *Player) *Hunger { return &s.roomOf(p.Entity).set.Hunger }

// absorb takes the orbs around a place away, where the settings want one large orb instead, and returns their points.
func (s *Entities) absorb(r *room, at geom.Vec3) (points int32) {
	reach := r.set.MergeOrbs
	if reach <= 0 {
		return 0
	}
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(geom.AABB{Min: at, Max: at}, reach, reach, reach), func(x *entity.Entity) bool {
		if o, ok := x.Logic.(*Orb); ok && !o.given && o.Value > 0 && o.Count > 0 && int64(points)+int64(o.Value)*int64(o.Count) <= int64(r.mostInOrb()) {
			points += o.Value * o.Count
			near = append(near, x)
		}
		return true
	})
	for _, x := range near {
		s.exitAs(x, entity.Discarded, Merged)
	}
	return points
}

const mostInOrb = 32767 // that a saved orb can hold

func (r *room) mostInOrb() int32 {
	if most := r.set.MostInOrb; most > 0 {
		return min(most, mostInOrb)
	}
	return mostInOrb
}
