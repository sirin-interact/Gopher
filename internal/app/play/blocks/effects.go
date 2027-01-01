package blocks

import (
	"reflect"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// messages are used again and again, because a message is only valid while it is sent.
type messages struct {
	sound    out.Sound
	happened out.WorldEvent
	event    out.BlockEvent
	cracks   out.BreakProgress
	data     out.BlockEntityData
	blast    out.Burst
	smoke    out.Particles
}

// sounds are numbers of the version. soundNames has an entry for every field.
type sounds struct {
	SignWaxFail, GlowInk, Ink, Dye, Wax, Launch                                                                                                                                                  registry.ID
	LeverClick, TripwireAttach, TripwireDetach, TripwireClickOn, TripwireClickOff, ComparatorClick, PistonExtend                                                                                 registry.ID
	PistonContract, FireExtinguish, CandleExtinguish, BottleFill, BottleEmpty, BucketFill, BucketEmpty                                                                                           registry.ID
	BucketFillLava, BucketEmptyLava, BucketFillSnow, BucketEmptySnow, BucketEmptyFish, BucketEmptyAxolotl, BucketEmptyTadpole, BucketEmptyCube, FlintUse, ChargeUse, AnchorCharge, AnchorDeplete registry.ID
	SpongeAbsorb, SpongeDry, TntPrimed, Explode, ComposterEmpty, ComposterReady, BellUse                                                                                                         registry.ID
	DripleafDown, DripleafUp, BerriesPick, CaveVinesPick, HiveShear, HiveHums, ChestOpen, ChestClose                                                                                             registry.ID
	BarrelOpen, BarrelClose, ShulkerOpen, ShulkerClose, BulbOn, BulbOff, PumpkinCarve                                                                                                            registry.ID
	CakeCandle, TurtleCrack, TurtleBreak, EggHatch, IceCrack, GeyserErupts, WindBurst, AmethystHit, AmethystChime                                                                                registry.ID
	BookIn, BookInMagic, BookOut, BookOutMagic, PotFill, PotFull, ShelfPlace, ShelfTake, ShelfSwap, ShelfSwapAll, ShelfOn, ShelfOff, BeaconOn, BeaconOff, BeaconHums, BeaconChosen, ConduitHits  registry.ID
	BloomOpens, BloomOpensAll, BloomCloses, BloomClosesAll, SnifferCracks, SnifferHatches, SpawnHatches, GhastPlaced, GhastSoaks, GhastChanges, GhastRises, GolemRises, MushroomBounces          registry.ID
	VaultWakes, VaultSleeps, VaultOpens, VaultShuts, VaultEjects, VaultTakesKey, VaultRefuses, VaultKnows                                                                                        registry.ID
	SensorClicks, SensorStops, Resonate, CatalystBlooms                                                                                                                                          registry.ID
	EnderOpen, EnderClose, HangingWaxFail, StatuePoses, AnchorSet, Enchants, ConduitOn, ConduitOff, ConduitHums, ConduitMurmurs, VineCrop, Splash                                                registry.ID
	TrialSees, TrialSpawns, TrialOpens, TrialShuts, TrialEjects                                                                                                                                  registry.ID
}

var soundNames = map[string]string{
	"SignWaxFail": "block.sign.waxed_interact_fail", "GlowInk": "item.glow_ink_sac.use", "Ink": "item.ink_sac.use", "Dye": "item.dye.use",
	"LeverClick": "block.lever.click", "TripwireAttach": "block.tripwire.attach", "TripwireDetach": "block.tripwire.detach",
	"TripwireClickOn": "block.tripwire.click_on", "TripwireClickOff": "block.tripwire.click_off", "ComparatorClick": "block.comparator.click",
	"PistonExtend": "block.piston.extend", "PistonContract": "block.piston.contract", "FireExtinguish": "block.fire.extinguish", "CandleExtinguish": "block.candle.extinguish", "BottleFill": "item.bottle.fill",
	"BottleEmpty": "item.bottle.empty", "BucketFill": "item.bucket.fill", "BucketEmpty": "item.bucket.empty", "BucketFillLava": "item.bucket.fill_lava",
	"BucketEmptyLava": "item.bucket.empty_lava", "BucketFillSnow": "item.bucket.fill_powder_snow", "BucketEmptySnow": "item.bucket.empty_powder_snow",
	"BucketEmptyFish": "item.bucket.empty_fish", "BucketEmptyAxolotl": "item.bucket.empty_axolotl", "BucketEmptyTadpole": "item.bucket.empty_tadpole", "BucketEmptyCube": "item.bucket.empty_sulfur_cube",
	"FlintUse": "item.flintandsteel.use", "Wax": "item.honeycomb.wax_on", "Launch": "block.dispenser.launch", "ChargeUse": "item.firecharge.use", "AnchorCharge": "block.respawn_anchor.charge", "AnchorDeplete": "block.respawn_anchor.deplete",
	"SpongeAbsorb": "block.sponge.absorb", "SpongeDry": "block.wet_sponge.dries",
	"TntPrimed": "entity.tnt.primed", "Explode": "entity.generic.explode", "ComposterEmpty": "block.composter.empty", "ComposterReady": "block.composter.ready", "BellUse": "block.bell.use",
	"DripleafDown": "block.big_dripleaf.tilt_down",
	"DripleafUp":   "block.big_dripleaf.tilt_up", "BerriesPick": "block.sweet_berry_bush.pick_berries", "CaveVinesPick": "block.cave_vines.pick_berries",
	"HiveShear": "block.beehive.shear", "HiveHums": "block.beehive.work", "ChestOpen": "block.chest.open", "ChestClose": "block.chest.close",
	"BarrelOpen": "block.barrel.open", "BarrelClose": "block.barrel.close", "ShulkerOpen": "block.shulker_box.open", "ShulkerClose": "block.shulker_box.close",
	"BulbOn": "block.copper_bulb.turn_on", "BulbOff": "block.copper_bulb.turn_off", "PumpkinCarve": "block.pumpkin.carve",
	"IceCrack": "block.brittle_ice.crack", "GeyserErupts": "block.potent_sulfur.geyser_eruption",
	"BeaconOn": "block.beacon.activate", "BeaconOff": "block.beacon.deactivate", "BeaconHums": "block.beacon.ambient", "BeaconChosen": "block.beacon.power_select",
	"ConduitHits": "block.conduit.attack.target",
	"BloomOpens":  "block.eyeblossom.open", "BloomOpensAll": "block.eyeblossom.open_long",
	"BloomCloses": "block.eyeblossom.close", "BloomClosesAll": "block.eyeblossom.close_long",
	"SnifferCracks": "block.sniffer_egg.crack", "SnifferHatches": "block.sniffer_egg.hatch", "SpawnHatches": "block.frogspawn.hatch",
	"GhastPlaced": "block.dried_ghast.place", "GhastSoaks": "block.dried_ghast.place_in_water", "GhastChanges": "block.dried_ghast.transition", "GhastRises": "entity.ghastling.spawn", "GolemRises": "entity.copper_golem.spawn", "MushroomBounces": "block.shelf_mushroom.bounce",
	"VaultWakes": "block.vault.activate", "VaultSleeps": "block.vault.deactivate", "VaultOpens": "block.vault.open_shutter", "VaultShuts": "block.vault.close_shutter",
	"VaultEjects": "block.vault.eject_item", "VaultTakesKey": "block.vault.insert_item", "VaultRefuses": "block.vault.insert_item_fail",
	"VaultKnows": "block.vault.reject_rewarded_player",
	"EnderOpen":  "block.ender_chest.open", "EnderClose": "block.ender_chest.close", "HangingWaxFail": "block.hanging_sign.waxed_interact_fail",
	"AnchorSet": "block.respawn_anchor.set_spawn", "Enchants": "block.enchantment_table.use", "ConduitOn": "block.conduit.activate",
	"ConduitOff": "block.conduit.deactivate", "ConduitHums": "block.conduit.ambient", "ConduitMurmurs": "block.conduit.ambient.short",
	"StatuePoses": "entity.copper_golem_become_statue",
	"VineCrop":    "block.growing_plant.crop", "Splash": "entity.generic.splash",
	"TrialSees": "block.trial_spawner.detect_player", "TrialSpawns": "block.trial_spawner.spawn_mob", "TrialOpens": "block.trial_spawner.open_shutter",
	"TrialShuts": "block.trial_spawner.close_shutter", "TrialEjects": "block.trial_spawner.eject_item",
	"BookIn": "block.chiseled_bookshelf.insert", "BookInMagic": "block.chiseled_bookshelf.insert.enchanted",
	"BookOut": "block.chiseled_bookshelf.pickup", "BookOutMagic": "block.chiseled_bookshelf.pickup.enchanted",
	"PotFill": "block.decorated_pot.insert", "PotFull": "block.decorated_pot.insert_fail",
	"ShelfPlace": "block.shelf.place_item", "ShelfTake": "block.shelf.take_item", "ShelfSwap": "block.shelf.single_swap",
	"ShelfSwapAll": "block.shelf.multi_swap", "ShelfOn": "block.shelf.activate", "ShelfOff": "block.shelf.deactivate",
	"SensorClicks": "block.sculk_sensor.clicking", "SensorStops": "block.sculk_sensor.clicking_stop", "Resonate": "block.amethyst_block.resonate",
	"CatalystBlooms": "block.sculk_catalyst.bloom",
	"CakeCandle":     "block.cake.add_candle", "TurtleCrack": "entity.turtle.egg_crack",
	"WindBurst":   "entity.wind_charge.wind_burst",
	"AmethystHit": "block.amethyst_block.hit", "AmethystChime": "block.amethyst_block.chime",
	"TurtleBreak": "entity.turtle.egg_break", "EggHatch": "entity.turtle.egg_hatch"}

func (b *Blocks) findSounds() {
	fields := reflect.ValueOf(&b.sounds).Elem()
	for i := range fields.NumField() {
		fields.Field(i).SetInt(int64(b.data.ID("minecraft:sound_event", key.MC(soundNames[fields.Type().Field(i).Name]))))
	}
}

const (
	// Numbers of out.Sound.Source.
	blockSounds   = 4
	neutralSounds = 6
	playerSounds  = 7

	near    = 16
	farther = 64
)

// sound plays at the middle of a block for everybody near, except for one entity that hears it already.
func (l *level) sound(p pos, id registry.ID, volume, pitch float32, except entity.ID) {
	l.soundAt(block.Middle(p), id, volume, pitch, except)
}

func (l *level) soundAt(at geom.Vec3, id registry.ID, volume, pitch float32, except entity.ID) {
	l.soundFrom(blockSounds, at, id, volume, pitch, except)
}

func (l *level) soundFrom(source uint8, at geom.Vec3, id registry.ID, volume, pitch float32, except entity.ID) {
	if id == registry.None {
		return
	}
	m := &l.b.messages.sound
	*m = out.Sound{ID: id, Range: -1, Source: source, At: at, Entity: -1, Volume: volume, Pitch: pitch, Seed: l.b.rand.Int64()}
	l.b.env.Audience.Nearby(l.Level, at, near*float64(max(volume, 1)), except, m)
}

// Sound lets everybody near its place hear a sound, in any of its variants.
func (b *Blocks) Sound(l *tick.Level, m *out.Sound) {
	m.Seed = b.rand.Int64()
	b.env.Audience.Nearby(l, m.At, near*float64(max(m.Volume, 1)), 0, m)
}

// ownSound plays one of the sounds a block has for itself, the way placing and breaking do.
func (l *level) ownSound(p pos, s state, pick func(*registry.BlockSound) registry.ID, except entity.ID) {
	info := l.b.table.Info(s)
	if int(info.Sound) >= len(l.b.data.Sounds) {
		return
	}
	own := &l.b.data.Sounds[info.Sound]
	l.sound(p, pick(own), (own.Volume+1)/2, own.Pitch*0.8, except)
}

func placeSound(s *registry.BlockSound) registry.ID { return s.Place }

// happen shows one of the numbered effects. A name the version lacks shows nothing.
func (l *level) happen(p pos, name string, data int32, except entity.ID) {
	e, ok := l.b.data.LevelEvents[name]
	if !ok {
		return
	}
	l.showEvent(p, e, data, except)
}

func (l *level) showEvent(p pos, e registry.LevelEvent, data int32, except entity.ID) {
	m := &l.b.messages.happened
	*m = out.WorldEvent{Code: e, Pos: p, Data: data}
	l.b.env.Audience.Nearby(l.Level, p.Corner(), farther, except, m) // measured from there, not from the middle
}

func (b *Blocks) showBreak(l *level, p pos, s state, except entity.ID) {
	l.happen(p, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(s), except)
}

// blockEvent is an animation that starts at the end of the tick, when the block still wants it.
type blockEvent struct {
	at   pos
	id   registry.ID
	a, b uint8
}

func (l *level) announce(p pos, s state, a, b uint8) {
	e := blockEvent{p, l.b.table.Block(s), a, b}
	if _, waits := l.announced[e]; !waits {
		l.announced[e] = struct{}{}
		l.events = append(l.events, e)
	}
}

// show tells everybody near about a block event. A block that is new in this tick
// has to come first.
func (l *level) show(e blockEvent, s state, unseen bool) {
	if unseen {
		l.b.env.Audience.Nearby(l.Level, block.Middle(e.at), farther, 0, &out.BlockChange{Pos: e.at, State: s})
	}
	m := &l.b.messages.event
	*m = out.BlockEvent{Pos: e.at, A: e.a, B: e.b, Block: e.id}
	l.b.env.Audience.Nearby(l.Level, block.Middle(e.at), farther, 0, m)
}

func (l *level) smoke(at geom.Vec3, name string, count int32, spread float32, speed float32) {
	l.particles(at, name, count, [3]float32{spread, spread, spread}, speed)
}

// flies shows a particle that reaches a place in some ticks.
func (l *level) flies(at, to geom.Vec3, color, ticks int32, seen float64, always bool) {
	way := nbt.NewCompound().Put("target", nbt.NewList(nbt.Double, to.X, to.Y, to.Z)).Put("color", color).Put("duration", ticks)
	l.b.env.Audience.Nearby(l.Level, at, seen, 0, &out.Particles{Type: l.b.data.ID("minecraft:particle_type", "minecraft:trail"), Options: way, Force: always, Always: always, At: at, Count: 1})
}

func (l *level) particles(at geom.Vec3, name string, count int32, spread [3]float32, speed float32) {
	id := l.b.data.ID("minecraft:particle_type", key.MC(strings.ToLower(name)))
	if id == registry.None {
		return
	}
	m := &l.b.messages.smoke
	*m = out.Particles{Type: id, At: at, Spread: spread, Speed: speed, Count: count}
	l.b.env.Audience.Nearby(l.Level, at, 32, 0, m)
}
