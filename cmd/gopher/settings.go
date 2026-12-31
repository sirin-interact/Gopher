package main

import (
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// beingsOf translates the settings of a world for everything that moves.
func beingsOf(w *config.World, c *config.Config, dim key.Key) entities.Settings {
	arrows := int32(w.ArrowDespawnTicks)
	orUsual := func(n config.Int) int32 {
		if n.Set {
			return int32(n.Value)
		}
		return arrows
	}
	s := entities.Settings{
		Merge: w.ItemMergeRadius, MergeOrbs: w.OrbMergeRadius,
		ItemLife: int32(w.ItemDespawnTicks), ArrowLife: arrows, FreeArrowLife: orUsual(w.Arrows.Creative), MobArrows: orUsual(w.Arrows.OfMobs), TridentLife: orUsual(w.Arrows.Trident),
		Hunger: entities.Hunger{
			Hit: float32(w.Hunger.Combat), Jump: float32(w.Hunger.JumpWalk), SprintJump: float32(w.Hunger.JumpSprint), Heal: float32(w.Hunger.Regeneration),
			Sprint: float32(w.Hunger.Sprint), Swim: float32(w.Hunger.Swim), Walk: float32(w.Hunger.Other),
		},
		VoidDamage: float32(w.VoidDamage), VoidDepth: -w.VoidDamageOffset, Pushes: int32(w.MaxEntityCollisions),
		SpawnReach: int32(min(w.Spawning.Range, w.SimulationDistance)), Shared: !w.Spawning.PerPlayer, SpawnLight: int32(orElse(w.Spawning.MaxLight, -1)),
		Groups: map[string]entities.Group{},
	}
	how := &w.Behavior
	s.DullCaged, s.DullSwim, s.StillStands, s.NoCrits, s.KeepSprint = how.NerfSpawnerMobs, how.NerfedMobsSwim, !how.ArmorStandsTick, !how.PlayerCrits, !how.AttacksEndSprint
	s.DullLeaked = how.NerfPortalPiglins
	s.MildZombies, s.OnlyPlayersPush, s.LooseShots, s.CountAll = !how.ZombiesHuntVillagers, how.OnlyPlayersCollide, !how.ShotsKeepSpeed, w.Spawning.CountAll
	s.LoosePearls, s.NoArrivals, s.QuickShields, s.LazyGear = how.PearlsStay, !w.TicksChunks, c.QuickShields, !c.GearAtOnce
	s.Lead, s.BabySpeed, s.TrapOdds, s.FlatMerge, s.MostInOrb = how.LeashLength, how.BabyZombieSpeed, how.TrapHorseChance, how.ItemsMergeFlat, int32(how.MostExperience)
	s.HangingCheck, s.BiteLeast, s.BiteMost = int32(how.HangingCheck), int32(how.FishingLeast), int32(how.FishingMost)
	s.CrampedPlayers, s.CrampedClimbers, s.FreeVessels, s.Cylinder = w.CrampedPlayers, w.CrampedClimbers, !w.VehiclesCollide, w.Spawning.Cylinder
	s.StrayPearls, s.WalledMerge, s.Banned, s.Hoarding = how.StrayPearls, how.ItemsMergeWalled, how.Banned, w.WholeLoot
	s.Leniency, s.KindTraders, s.SlickBorder = c.Leniency, c.KindTraders, !how.SpidersClimbBorder
	s.OrbGroups, s.FlyingArrows = int32(orElse(c.OrbGroups, int(entities.Usual().OrbGroups))), int32(w.FlyingArrows)
	s.ZombiesTake, s.BonesTake, s.EggsLast, s.PiglinsShare = how.ZombiesTakeAll, how.SkeletonsTakeAll, !how.EggsAreTrampled, !how.PiglinsGuardChests
	s.NoPatrols, s.CreativeRest, s.Breakers = !how.Patrols, how.PhantomsSpareCreative, map[key.Key]uint8{}
	s.Patrols = entities.PatrolTimes{Every: int32(how.PatrolTimes.Every), Odds: how.PatrolTimes.Odds, Day: int32(how.PatrolTimes.Day), Apart: how.PatrolTimes.PerPlayer, Lived: how.PatrolTimes.DayPlayed}
	s.Phantoms = entities.PhantomTimes{Least: int32(how.Phantoms.Shortest), Most: int32(how.Phantoms.Longest), Awake: int32(how.Phantoms.Insomnia), Fair: how.Phantoms.SpareRested}
	s.WeakWithers, s.WeakBones, s.WeakSpiders, s.LooseGolems = !how.WithersImmune, !how.WitherSkeletonsImmune, !how.SpidersImmune, how.GolemsInAir
	s.WaterLow, s.WaterHigh = int32(orElse(how.WaterLow, int(entities.Usual().WaterLow))), int32(orElse(how.WaterHigh, int(entities.Usual().WaterHigh)))
	s.NoClouds, s.FastParrots, s.Infection = !how.CreeperClouds, how.ParrotsHoldOn, how.Infection
	if s.Infection > 0 {
		s.Infection /= 100
	}
	trader := &how.Traders
	s.Traders = entities.TraderTimes{Minute: int32(trader.MinuteLength), Every: int32(trader.DayLength), First: int32(trader.ChanceMin), More: int32(trader.Bonus), Most: int32(trader.ChanceMax)}
	for name, when := range how.DoorBreakers {
		var bits uint8
		for i, difficulty := range []string{"PEACEFUL", "EASY", "NORMAL", "HARD"} {
			if slices.Contains(when, difficulty) {
				bits |= 1 << i
			}
		}
		s.Breakers[canonical(name)] = bits
	}
	for name, life := range w.Lives {
		if s.Lives == nil {
			s.Lives = map[key.Key]int32{}
		}
		s.Lives[canonical(name)] = int32(life)
	}
	s.Slimes = entities.Slimes{Everywhere: how.Slimes.Everywhere, AntiSeedCrack: w.AntiSeedCrack, Salt: int64(how.Slimes.Salt), Deep: how.Slimes.ChunkHigh, Low: how.Slimes.SurfaceLow, High: how.Slimes.SurfaceHigh}
	for name, most := range how.SaveLimits {
		if most < 0 {
			continue
		}
		if s.Saved == nil {
			s.Saved = map[key.Key]int32{}
		}
		s.Saved[canonical(name)] = int32(most)
	}
	s.Refills, s.Lived = refillsOf(w), int64(w.Lived)
	s.Unseen, s.Tireless, s.Fearful = w.Activation.IgnoreSpectators, w.Activation.WorkingVillagers, w.Activation.FrightenVillagers
	for name, h := range w.Activation.Herds {
		s.Dozes[herds[name]] = entities.Doze{Beyond: int32(h.Range), Every: int32(h.WakeEvery), For: int32(h.WakeFor), Most: int32(h.MostAwakened)}
	}
	if dim == nether && w.NetherCeilingDamage.Set {
		height := float64(w.NetherCeilingDamage.Value)
		s.Ceiling = &height
	}
	if w.OwnDespawnTicks.Enabled {
		s.ItemLives = map[key.Key]int32{}
		for name, ticks := range w.OwnDespawnTicks.Ticks {
			s.ItemLives[canonical(name)] = int32(ticks)
		}
	}
	for name, far := range w.Spawning.Despawn {
		g := entities.Group{Limit: -1, Every: -1, Stay: int32(orElse(far.Soft, -1)), Gone: int32(orElse(far.Hard, -1)), StayUp: int32(orElse(far.SoftUp, -1)), GoneUp: int32(orElse(far.HardUp, -1))}
		if limit, ok := w.Spawning.Limits[name]; ok {
			g.Limit, g.Every = int32(limit), int32(w.Spawning.Ticks[name])
		}
		s.Groups[name] = g
	}
	return s
}

// herds leads from the names of the settings to the groups that rest at different distances.
var herds = map[string]entities.Herd{
	"animals": entities.Animals, "flying-monsters": entities.Flying, "misc": entities.Things, "monsters": entities.Monsters,
	"raiders": entities.Raiders, "villagers": entities.Villagers, "water": entities.Water,
}

func refillsOf(w *config.World) loot.Refills {
	r := &w.Refills
	if !r.Enabled {
		return loot.Refills{}
	}
	return loot.Refills{
		On: true, Most: int32(r.Most), Least: r.Least.Milliseconds(), Latest: r.Latest.Milliseconds(),
		SameLoot: !r.NewSeed, Again: !r.OncePerPlayer, AgainAfter: r.Forgets.Milliseconds(),
	}
}

func orElse(n config.Int, other int) int {
	if n.Set {
		return n.Value
	}
	return other
}

// canonical lets the settings leave out the namespace of the game.
func canonical(name string) key.Key {
	if strings.Contains(name, ":") {
		return key.Key(name)
	}
	return key.MC(name)
}

// plants leads from the names of the settings to the blocks.
var plants = map[string][]key.Key{
	"bamboo": {"minecraft:bamboo", "minecraft:bamboo_sapling"}, "beetroot": {"minecraft:beetroots"}, "cactus": {"minecraft:cactus"},
	"cane": {"minecraft:sugar_cane"}, "carrot": {"minecraft:carrots"}, "cave-vines": {"minecraft:cave_vines"}, "cocoa": {"minecraft:cocoa"},
	"glow-berry": {blocks.CaveFruit}, "kelp": {"minecraft:kelp"}, "melon": {"minecraft:melon_stem"},
	"mushroom": {"minecraft:brown_mushroom", "minecraft:red_mushroom"}, "nether-wart": {"minecraft:nether_wart"},
	"pitcher-plant": {"minecraft:pitcher_crop"}, "potato": {"minecraft:potatoes"}, "pumpkin": {"minecraft:pumpkin_stem"},
	"sapling": {blocks.AnySapling}, "sweet-berry": {"minecraft:sweet_berry_bush"}, "torch-flower": {"minecraft:torchflower_crop"},
	"twisting-vines": {"minecraft:twisting_vines"}, "vine": {"minecraft:vine"}, "weeping-vines": {"minecraft:weeping_vines"}, "wheat": {"minecraft:wheat"},
}

// chunkRate is how fast chunks come to a player. Those from the disk may be slower than those that are only sent.
func chunkRate(c *config.Config) float32 {
	rate := max(c.ChunkRate, 0)
	if rate > 0 && c.LoadRate > 0 {
		rate = min(rate, c.LoadRate)
	}
	return float32(rate)
}

const usualGrowth = 100 // percent

// blocksOf translates the settings of a world for everything that stands.
func blocksOf(w *config.World, c *config.Config) blocks.Settings {
	s := blocks.Settings{
		MostTNT: max(w.MaxTNTPerTick, 0), BlockTicks: w.BlockTicks, FluidTicks: w.FluidTicks,
		Grass: int32(w.GrassSpread), DryFarm: int32(w.DryFarmland), WetFarm: int32(w.WetFarmland),
		Cane: int32(w.Heights.Cane), Cactus: int32(w.Heights.Cactus), Bamboo: int32(w.Heights.Bamboo), Tops: int32(w.Heights.BambooLeast),
		HopperPause: int32(w.Hopper.Transfer), HopperCheck: int32(w.Hopper.Check), HopperAmount: int32(w.Hopper.Amount), HopperQuiet: w.Hopper.Silent, HopperWaits: !w.Hopper.Eager,
		NoFrost: !w.IceAndSnow, FireDelay: int32(w.FireTicks), PortalReach: int32(w.PortalCreateRadius),
		Refills: refillsOf(w), CageEvery: int32(w.SpawnerTicks), AnchoredTNT: !w.TNTSwims, NoKnockback: !w.Knockback, HopperShortens: w.Hopper.Blind, DoublingPistons: c.Exploits.PistonDuplication, BreakingPistons: c.Exploits.PermanentBlocks,
		HeadlessPistons: c.Exploits.HeadlessPistons, LooseHooks: c.Exploits.TripwireHooks, Still: !w.TicksChunks, StillEntities: !w.TicksBlockEntities,
	}
	usual := blocks.Usual()
	s.PortalHeard = usual.PortalHeard
	s.Hatch, s.WarmHatch = int32(orElse(w.Hatch, int(usual.Hatch))), int32(orElse(w.WarmHatch, int(usual.WarmHatch)))
	if w.PortalHeard > 0 {
		s.PortalHeard = w.PortalHeard
	}
	s.Wires, s.FixedCages, s.TightPortals = blocks.Wires(w.Wires), w.FixedCages, !w.Behavior.PortalPiglins
	s.HeedlessLids, s.PatientBees = !w.Behavior.CatsShutChests, w.Behavior.BeesWait
	s.LastingFrost, s.FrostLeast, s.FrostMost = !w.Frost.Ends, int32(w.Frost.Least), int32(w.Frost.Most)
	s.OverLava, s.Hoarding, s.Forgetful = int32(w.OverLava), w.WholeLoot, !w.KeepsLoot
	if w.TNTHeight.Set {
		s.TNTCeiling = &w.TNTHeight.Value
	}
	if w.FallingHeight.Set {
		s.FallCeiling = &w.FallingHeight.Value
	}
	if w.Thunder {
		s.Thunder = w.ThunderChance
	}
	for name, percent := range w.Growth {
		if percent == usualGrowth {
			continue
		}
		if s.Growth == nil {
			s.Growth = map[key.Key]int{}
		}
		for _, block := range plants[name] {
			s.Growth[block] = percent
		}
	}
	return s
}

// frozen names the classes of the blocks that the settings keep as they are.
func frozen(c *config.Config) (classes []string) {
	still := &c.FrozenBlocks
	for class, on := range map[string]bool{"ChorusPlantBlock": still.Chorus, "HugeMushroomBlock": still.Mushrooms, "NoteBlock": still.Notes, "TripWireBlock": still.Strings} {
		if on {
			classes = append(classes, class)
		}
	}
	return classes
}

// raiseLimits changes how high the values of attributes can get.
func raiseLimits(d *registry.Data, highest map[string]float64) (unknown []string) {
	for name, most := range highest {
		id := d.ID("minecraft:attribute", canonical(name))
		if id == registry.None || int(id) >= len(d.Attributes) {
			unknown = append(unknown, name)
			continue
		}
		d.Attributes[id].Max = max(most, d.Attributes[id].Min)
	}
	return unknown
}

// hiddenItems is nil when the settings hide nothing.
func hiddenItems(c *config.Config) *game.HiddenItems {
	h := &c.Hidden
	if !h.Enabled {
		return nil
	}
	x := &game.HiddenItems{All: item.Hidden(h.All), Models: map[string]item.Hidden{}}
	for model, own := range h.Models {
		x.Models[model] = item.Hidden(own)
	}
	return x
}

// ordersOf also reads how command blocks write the time.
func ordersOf(w *config.World, warnf func(string, ...any)) game.Orders {
	o := game.Orders{Level: &w.Orders.Level, All: !w.Orders.Strict}
	if w.Orders.Time != "default" {
		stamp, err := machine.Stamp(w.Orders.Time)
		if err != nil {
			warnf("command-blocks.time-format-pattern: %v, so the usual one is used", err)
		}
		o.Stamp = stamp
	}
	return o
}

func twinsOf(w *config.World) game.Twins {
	t := game.Twins{Within: float64(w.Twins.Within), Drop: w.Twins.Drop, Quiet: w.Twins.Quiet}
	return t
}

func forcedStats(c *config.Config) map[key.Key]int32 {
	forced := map[key.Key]int32{}
	for name, n := range c.ForcedStats {
		forced[canonical(name)] = int32(n)
	}
	return forced
}

// packetLimit is the stricter one of the two that the files can have.
func packetLimit(c *config.Config) (rate float64, interval time.Duration) {
	rate, interval = c.PacketLimit.Rate, c.PacketLimit.Interval
	if own := float64(c.PacketRate); own > 0 && (rate <= 0 || interval <= 0 || own < rate) {
		return own, time.Second
	}
	return rate, interval
}
