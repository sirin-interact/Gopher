package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// Settings is what the owner of a server decides about the blocks of one level.
type Settings struct {
	// MostTNT is how much lit TNT moves or explodes in one tick, the rest waits. 0 means no limit.
	MostTNT                int
	BlockTicks, FluidTicks int // scheduled ticks in one tick, the rest waits

	// Growth is how fast plants grow, in percent. Those that are missing have 100. AnySapling and CaveFruit are
	// names too.
	Growth                     map[key.Key]int
	Grass, DryFarm, WetFarm    int32 // every how many random ticks grass spreads and farmland changes, 0 for never
	Cane, Cactus, Bamboo, Tops int32 // heights of plants; bamboo may stop growing from Tops on

	Refills loot.Refills // of chests

	HopperPause  int32 // ticks after a hopper has moved something
	HopperCheck  int32 // and after it had nothing to do
	HopperAmount int32 // items that move together
	HopperQuiet  bool  // plugins do not hear of it
	HopperWaits  bool  // a hopper also pauses when there is no room for what it has

	Thunder   int   // ticks of a chunk in a thunderstorm between two flashes, 0 for never
	NoFrost   bool  // water does not freeze and snow does not lie
	FireDelay int32 // ticks until fire spreads

	CageEvery      int32 // ticks between two turns of a spawner, less than 1 for never
	TNTCeiling     *int  // height above which lit TNT vanishes, nil for none
	FallCeiling    *int  // height above which falling blocks break, nil for none
	AnchoredTNT    bool  // water does not carry it away
	NoKnockback    bool  // explosions push no beings
	HopperShortens bool  // it does not look for vehicles inside of full blocks

	DoublingPistons bool // a block that goes in the middle of a stroke is moved all the same, as in the game
	BreakingPistons bool // one that retracts takes away whatever is in the place of its head, as in the game

	HeadlessPistons bool // one may lose its head without breaking, as in the game
	LooseHooks      bool // tripwire hooks appear again that go while they look at their string, as in the game
	Wires           Wires
	FixedCages      bool // eggs do not change what spawners make

	Hatch, WarmHatch      int32 // ticks that the egg of a sniffer takes, and on moss
	LastingFrost          bool  // the ice of frost walkers stays
	FrostLeast, FrostMost int32 // ticks between two steps of its end
	OverLava              int32 // ticks that water takes for each block above lava
	Hoarding              bool  // loot comes in stacks that are larger than usual when its table says so
	Forgetful             bool  // a shulker box that nobody has opened loses its loot when no player breaks it

	Still, StillEntities bool // no random ticks, weather and lightning; block entities do nothing

	PortalHeard float64 // blocks within which players hear that a portal to the end opens, when not everybody does
	PortalReach int32   // blocks from a traveller within which a new portal is made

	TightPortals bool // no zombified piglins come out of them
	HeedlessLids bool // cats do not keep chests shut
	PatientBees  bool // those that cannot leave their hive try it again after a while, not in the next tick
}

// Usual are the settings of the game.
func Usual() Settings {
	return Settings{
		BlockTicks: 65536, FluidTicks: 65536, Grass: 1, DryFarm: 1, WetFarm: 1, Cane: 3, Cactus: 3, Bamboo: 16, Tops: 11,
		HopperPause: 8, HopperCheck: 1, HopperAmount: 1, HopperWaits: true, Thunder: usualThunder, FireDelay: 30, PortalReach: 16, CageEvery: 1,
		Hatch: 24000, WarmHatch: 12000, FrostLeast: 20, FrostMost: 40, OverLava: 5, PortalHeard: farther,
	}
}

const (
	// Names in Settings.Growth besides those of blocks: all saplings, and the fruit of cave vines.
	AnySapling = "sapling"
	CaveFruit  = "berries"
)

var saplingClasses = []string{"SaplingBlock", "MangrovePropaguleBlock"}

// Reconfigure takes over the settings of all levels as they are now.
func (b *Blocks) Reconfigure() {
	b.plan.live = false
	if b.env.Settings != nil {
		b.each(func(l *level) { l.obey(b.env.Settings(l.Level)) })
	}
}

// obey takes over the settings of the level.
func (l *level) obey(set Settings) {
	l.wakeAll()
	l.settings, l.paces, l.fruit = set, nil, 1
	if set.Growth == nil && set.Grass == 1 {
		return
	}
	l.paces = slices.Repeat([]float32{1}, len(l.b.data.Blocks))
	for id := range l.b.data.Blocks {
		about := &l.b.data.Blocks[id]
		name := about.Key
		switch {
		case slices.Contains(saplingClasses, about.Class):
			name = AnySapling
		case about.Class == "GrassBlock", about.Class == "MyceliumBlock":
			l.paces[id] = 0
			if set.Grass > 0 {
				l.paces[id] = 1 / float32(set.Grass)
			}
		}
		if percent, ok := set.Growth[name]; ok {
			l.paces[id] = float32(min(max(percent, 0), fastest)) / 100
		}
	}
	if percent, ok := set.Growth[CaveFruit]; ok {
		l.fruit = float32(percent) / 100
	}
}

const fastest = 10000 // percent

// ripen gives a block its random tick, more or fewer of them when the settings say so.
func (l *level) ripen(p pos, s state) {
	k := l.kind(s)
	if l.paces == nil || l.paces[k.id] == 1 {
		k.random(l, p, s)
		return
	}
	for left := l.paces[k.id]; left > 0 && (left >= 1 || l.chance(left)); left-- {
		if now := l.get(p); l.kind(now) != k || k.idle != nil && k.idle(l, p, now) {
			return
		}
		k.random(l, p, l.get(p))
	}
}
