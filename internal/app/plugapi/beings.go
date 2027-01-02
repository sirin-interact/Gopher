package plugapi

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Beings returns what tells the plugins about entities. Hand it to the entities package.
func (a *API) Beings() entities.Listener { return beings{API: a} }

type beings struct {
	entities.Quiet
	*API
}

const customDamage = "CUSTOM"

// damageCauses names the types of damage in the words of the plugin API.
var damageCauses = map[key.Key]string{
	"arrow": "PROJECTILE", "bad_respawn_point": "BLOCK_EXPLOSION", "cactus": "CONTACT", "campfire": "CAMPFIRE", "cramming": "CRAMMING",
	"dragon_breath": "DRAGON_BREATH", "drown": "DROWNING", "dry_out": "DRYOUT", "ender_pearl": "FALL", "explosion": "BLOCK_EXPLOSION",
	"fall": "FALL", "falling_anvil": "FALLING_BLOCK", "falling_block": "FALLING_BLOCK", "falling_stalactite": "FALLING_BLOCK",
	"fireball": "PROJECTILE", "fireworks": "ENTITY_EXPLOSION", "fly_into_wall": "FLY_INTO_WALL", "freeze": "FREEZE", "generic_kill": "KILL",
	"hot_floor": "HOT_FLOOR", "in_fire": "FIRE", "in_wall": "SUFFOCATION", "indirect_magic": "MAGIC", "lava": "LAVA",
	"lightning_bolt": "LIGHTNING", "mace_smash": "ENTITY_ATTACK", "magic": "MAGIC", "mob_attack": "ENTITY_ATTACK",
	"mob_attack_no_aggro": "ENTITY_ATTACK", "mob_projectile": "PROJECTILE", "on_fire": "FIRE_TICK", "out_of_world": "VOID",
	"outside_border": "WORLD_BORDER", "player_attack": "ENTITY_ATTACK", "player_explosion": "ENTITY_EXPLOSION", "sonic_boom": "SONIC_BOOM",
	"spear": "ENTITY_ATTACK", "spit": "PROJECTILE", "stalagmite": "CONTACT", "starve": "STARVATION", "sting": "ENTITY_ATTACK",
	"sulfur_cube_hot": "CONTACT", "sweet_berry_bush": "CONTACT", "thorns": "THORNS", "thrown": "PROJECTILE", "trident": "PROJECTILE", "unattributed_fireball": "PROJECTILE",
	"wind_charge": "PROJECTILE", "wither": "WITHER", "wither_skull": "PROJECTILE",
}

const vanillaPrefix = len("minecraft:")

// Protocols from which on Paper does so.
const (
	callsContact = 776 // what hot floors and campfires do
	namesFires   = 777 // that hurt somebody
)

// mannerCauses has those that the type of damage does not tell.
var mannerCauses = map[entities.Manner]string{entities.Swept: "ENTITY_SWEEP_ATTACK", entities.Poisoned: "POISON", entities.Melted: "MELTING"}

func (a *API) causeOf(s *entities.Source) string {
	if cause := mannerCauses[s.Manner]; cause != "" {
		return cause
	}
	name := a.data.Reg["minecraft:damage_type"].Key(s.Type)
	if len(name) > vanillaPrefix {
		cause := damageCauses[name[vanillaPrefix:]]
		if s.Direct != nil && (cause == "BLOCK_EXPLOSION" || cause == "ENTITY_EXPLOSION") {
			if a.data.Entities[s.Direct.Type].Key == "minecraft:tnt" {
				return "BLOCK_EXPLOSION"
			}
			return "ENTITY_EXPLOSION"
		}
		if (cause == "HOT_FLOOR" || cause == "CAMPFIRE") && a.data.Version.Protocol >= callsContact {
			return "CONTACT"
		}
		if cause != "" {
			return cause
		}
	}
	return customDamage
}

func (b beings) Hurting(e *entity.Entity, h *entities.Hit) bool {
	if !b.bus.Wants(event.KindEntityDamage) {
		return true
	}
	x := b.hits.Take()
	defer b.hits.Give(x)
	layers, living := h.Layers() // in the order of DamageModifier
	x.ID, x.Cause, x.Type, x.Block, x.Damage = idOf(e), b.causeOf(&h.Source), int32(h.Type), noBlock, layers[entities.LayerBase]
	if living {
		x.Parts = slices.Clone(layers[:])
	}
	x.Refused, x.Crit = h.Refused, h.Critical
	x.By, x.Direct = idOf(h.By), idOf(h.Direct)
	if h.Direct == nil {
		x.Direct = x.By
	}
	if h.At != nil {
		x.Block = blockAt(*h.At)
	} else if h.Manner == entities.Touched && (x.Cause != "FIRE" || b.data.Version.Protocol >= namesFires) {
		x.Block = h.Block
	}
	b.bus.Fire(x)
	if x.Cancelled {
		return false
	}
	h.Refused = false
	if len(x.Parts) == len(layers) && !slices.Equal(x.Parts, layers[:]) {
		h.SetLayers(entities.Layers(x.Parts))
	} else if x.Damage != layers[entities.LayerBase] {
		h.SetBase(float32(x.Damage))
	}
	return true
}

func (b beings) Dying(e *entity.Entity, d *entities.Death) bool {
	kind := event.KindEntityDeath
	if _, ok := e.Logic.(*entities.Player); ok {
		kind = event.KindPlayerDeath
		if x := b.peers.find(int32(e.ID)); x != nil {
			x.raised = false // a plugin may have revived it in another way while the land came
		}
	}
	if !b.bus.Wants(kind) {
		return true
	}
	by, direct := idOf(d.Source.By), idOf(d.Source.Direct)
	var where *Loc
	if d.Source.At != nil {
		where = &Loc{W: b.locOf(e).W, X: d.Source.At.X, Y: d.Source.At.Y, Z: d.Source.At.Z}
	}
	cry := DeathCry{Plays: d.Cry.Plays, Name: string(d.Cry.Name), Source: d.Cry.Source, Volume: d.Cry.Volume, Pitch: d.Cry.Pitch}
	hears := func(c DeathCry) {
		d.Cry = entities.Cry{Plays: c.Plays, Name: key.Key(c.Name), Source: c.Source, Volume: c.Volume, Pitch: c.Pitch}
	}
	if kind == event.KindEntityDeath {
		x := event.EntityDeath{ID: idOf(e), Type: int32(d.Source.Type), By: by, Direct: direct, At: where, Drops: d.Drops, XP: d.Experience, Health: d.Health, Cry: cry}
		b.bus.Fire(&x)
		d.Drops, d.Experience, d.Health = x.Drops, x.XP, x.Health
		hears(x.Cry)
		return !x.Cancelled
	}
	x := event.PlayerDeath{P: idOf(e), Type: int32(d.Source.Type), By: by, Direct: direct, At: where, Message: d.Message, Shown: d.Shown, Drops: d.Drops,
		XP: d.Experience, KeepInv: d.KeepItems, KeepLevel: d.KeepLevels, Health: d.Health, Cry: cry}
	b.bus.Fire(&x)
	d.Message, d.Screen, d.Shown, d.Drops, d.Kept, d.Experience = x.Message, x.Screen, x.Shown, x.Drops, x.Kept, x.XP
	d.KeepItems, d.KeepLevels, d.Next = x.KeepInv, x.KeepLevel, entities.Legacy{Level: x.NewLevel, Total: x.NewTotal, Points: x.NewXP}
	d.Health = x.Health
	hears(x.Cry)
	return !x.Cancelled
}

func (b beings) Healing(e *entity.Entity, amount *float32, why entities.Heal) bool {
	if !b.bus.Wants(event.KindEntityRegainHealth) {
		return true
	}
	x := event.EntityRegainHealth{ID: idOf(e), Amount: float64(*amount), Reason: string(why)}
	b.bus.Fire(&x)
	*amount = float32(x.Amount)
	return !x.Cancelled
}

func (b beings) Burning(e *entity.Entity, ticks *int32, by entities.Spark) bool {
	if !b.bus.Wants(event.KindEntityCombust) {
		return true
	}
	seconds := float32(*ticks) / ticksPerSecond
	x := event.EntityCombust{ID: idOf(e), By: idOf(by.By), Block: noBlock, Seconds: seconds}
	if by.Block != nil {
		x.Block = *by.Block
	}
	b.bus.Fire(&x)
	if x.Seconds != seconds {
		*ticks = floored(float64(x.Seconds) * ticksPerSecond)
	}
	return !x.Cancelled
}

func (b beings) FoodChanging(p *entities.Player, level *int32) bool {
	if !b.bus.Wants(event.KindFoodLevelChange) {
		return true
	}
	x := event.FoodLevelChange{P: idOf(p.Entity), Food: *level}
	if p.Meal.Count > 0 {
		meal := p.Meal
		x.It = &meal
	}
	b.bus.Fire(&x)
	*level = x.Food
	return !x.Cancelled
}

var modeCauses = [...]ModeCause{
	entities.ModeUnexplained: ModeCauseUnknown, entities.ModeByCommand: ModeCauseCommand, entities.ModeByKeys: ModeCauseGamemodeSwitcher,
	entities.ModeByDefault: ModeCauseDefaultGamemode, entities.ModeByDeath: ModeCauseHardcoreDeath,
}

func (b beings) ModeChanging(p *entities.Player, to entities.Mode) bool {
	if !b.bus.Wants(event.KindPlayerGameModeChange) {
		return true
	}
	cause := modeCauses[p.ModeWhy]
	if cause == ModeCauseUnknown && b.byPlugin > 0 {
		cause = ModeCausePlugin
	}
	x := event.PlayerGameModeChange{P: idOf(p.Entity), Mode: uint8(to), Cause: uint8(cause)}
	b.bus.Fire(&x)
	if x.Cancelled && x.Message != nil {
		p.ModeNote = *x.Message
	}
	return !x.Cancelled
}

func (b beings) Toggling(p *entities.Player, what entities.Stance, on bool) bool {
	if what == entities.Glide {
		return b.posing(p.Entity, false, on)
	}
	toggles := [...]Toggle{entities.Sneak: ToggleSneak, entities.Sprint: ToggleSprint, entities.Fly: ToggleFlight}
	if int(what) >= len(toggles) || !b.bus.Wants(event.KindPlayerToggle) {
		return true
	}
	x := event.PlayerToggle{P: idOf(p.Entity), What: uint8(toggles[what]), On: on}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Dropping(p *entities.Player, dropped *entity.Entity) bool {
	if !b.bus.Wants(event.KindPlayerDropItem) {
		return true
	}
	return b.introducing(dropped, func() bool {
		x := event.PlayerDropItem{P: idOf(p.Entity), ID: idOf(dropped), It: dropped.Logic.(*entities.Item).Stack}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Picking(e, dropped *entity.Entity, left int32) bool {
	if x := b.peers.find(int32(e.ID)); x != nil && x.leavesItems {
		return false
	}
	if !b.bus.Wants(event.KindEntityPickupItem) {
		return true
	}
	x := event.EntityPickupItem{ID: idOf(e), It: idOf(dropped), Left: left, Arrow: nobody}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Appearing(dropped *entity.Entity, st item.Stack) bool {
	return b.appearing(dropped, st)
}

// Teleporting is only about players who get off a vehicle or out of a bed, or come along on something. The rest of them is the business of the sessions.
// It refuses a world that somebody closes meanwhile.
func (b beings) Teleporting(e *entity.Entity, to *entities.Place, cause string) bool {
	return b.sending(e, to, cause) && b.open(to.Level)
}

// sending also comes for those who go through a portal, when it is known where they come out. Plugins have heard of the portal in Sending.
func (b beings) sending(e *entity.Entity, to *entities.Place, cause string) bool {
	if _, ok := e.Logic.(*entities.Player); ok {
		return b.settling(e, to, cause)
	}
	if !b.bus.Wants(event.KindEntityPortal) {
		return true
	}
	x := event.EntityPortal{ID: idOf(e), From: b.locOf(e), To: at(int32(to.Level.Index), to.Pos, to.Rot), Gateway: cause == entities.ThroughGateway}
	before := x.To
	b.bus.Fire(&x)
	if x.Cancelled || x.To == before {
		return !x.Cancelled
	}
	l, pos, rot, err := b.place(x.To)
	if err != nil {
		return false
	}
	if _, _, err := b.chunk(x.To.W, blockAt(pos).Chunk()); err != nil {
		return false
	}
	to.Level, to.Pos, to.Rot = l, pos, rot
	return true
}

// offVehicle is what the client of a player keeps who gets off something.
const offVehicle = 1<<KeepVelocityX | 1<<KeepVelocityY | 1<<KeepVelocityZ | 1<<KeepTurnVelocity

// settling is asked before a player is put beside what it leaves, or comes along on something that goes elsewhere.
func (b beings) settling(e *entity.Entity, to *entities.Place, cause string) bool {
	if !b.bus.Wants(event.KindPlayerTeleport) {
		return true
	}
	x := event.PlayerTeleport{P: idOf(e), From: b.locOf(e), To: at(int32(to.Level.Index), to.Pos, to.Rot), Cause: cause}
	if cause == entities.OffVehicle {
		x.Flags = offVehicle
	}
	before := x.To
	b.bus.Fire(&x)
	if x.Cancelled || x.To == before {
		return !x.Cancelled
	}
	if cause == entities.OffVehicle || cause == entities.OutOfBed {
		x.To.W = before.W // it stays in its world
	}
	l, pos, rot, err := b.place(x.To)
	if err != nil {
		return false
	}
	if _, _, err := b.chunk(x.To.W, blockAt(pos).Chunk()); err != nil {
		return false
	}
	to.Level, to.Pos, to.Rot = l, pos, rot
	return true
}

func (b beings) Respawning(p *entities.Player, to *entities.Place, lost bool) {
	why := "DEATH"
	if x := b.peers.find(int32(p.ID)); x != nil && x.raised {
		why, x.raised = "PLUGIN", false
	}
	b.returning(p, to, lost, true, why)
}

// ComesHome is asked where a player who leaves the End gets to, with or without the credits. lost says that its bed or anchor is gone. It fails when
// somebody closes that world.
func (a *API) ComesHome(p *entities.Player, to *entities.Place, lost, credits bool) bool {
	beings{API: a}.returning(p, to, lost, credits, entities.ThroughEnd)
	return a.open(to.Level)
}

// returning also lets plugins know when the player is there, unless it comes without the credits.
func (b beings) returning(p *entities.Player, to *entities.Place, lost, told bool, why string) {
	if !b.bus.Wants(event.KindPlayerRespawn) || to.Level == nil {
		return
	}
	x := event.PlayerRespawn{P: idOf(p.Entity), At: at(int32(to.Level.Index), to.Pos, to.Rot), Missing: lost, Reason: why, Told: told}
	if !lost {
		x.Bed, x.Anchor = b.homeOf(p, to)
	}
	b.bus.Fire(&x)
	if l, pos, rot, err := b.place(x.At); err == nil {
		to.Level, to.Pos, to.Rot = l, pos, rot
	}
}

func (b beings) Spawning(e *entity.Entity, _ *tick.Level, why entities.Reason) bool {
	return b.spawning(e, string(why))
}

func (b beings) Releasing(e *entity.Entity, l *tick.Level, cage geom.BlockPos) bool {
	if !b.bus.Wants(event.KindSpawnerSpawn) {
		return true
	}
	return b.introducing(e, func() bool {
		x := event.SpawnerSpawn{Info: b.infoOf(e), W: int32(l.Index), Block: cage}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Changing(e *entity.Entity, at geom.BlockPos, to registry.State) bool {
	if !b.bus.Wants(event.KindEntityChangeBlock) {
		return true
	}
	l := b.game.Entities.Level(e)
	ask := func() bool {
		x := event.EntityChangeBlock{ID: idOf(e), W: int32(l.Index), Block: at, To: to}
		b.bus.Fire(&x)
		return !x.Cancelled
	}
	if l.Ents.ByID(e.ID) != e { // a block that begins to fall
		return b.introducing(e, ask)
	}
	return ask()
}

func (b beings) Trampling(e *entity.Entity, at geom.BlockPos) bool {
	if !b.bus.Wants(event.KindEntityInteract) {
		return true
	}
	x := event.EntityInteract{ID: idOf(e), W: int32(b.game.Entities.Level(e).Index), Block: at}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Priming(e *entity.Entity, power *float32, fire *bool) bool {
	if !b.bus.Wants(event.KindExplosionPrime) {
		return true
	}
	x := event.ExplosionPrime{ID: idOf(e), Radius: *power, Fire: *fire}
	b.bus.Fire(&x)
	*power, *fire = x.Radius, x.Fire
	return !x.Cancelled
}

func (b beings) Launching(e, by *entity.Entity) bool {
	if !b.bus.Wants(event.KindProjectileLaunch) {
		return true
	}
	return b.introducing(e, func() bool {
		x := event.ProjectileLaunch{ID: idOf(e), By: idOf(by)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Striking(e *entity.Entity, h *entities.Impact) bool {
	if !b.bus.Wants(event.KindProjectileHit) {
		return true
	}
	x := event.ProjectileHit{ID: idOf(e), Hit: idOf(h.Entity), Block: noBlock, Face: noFace}
	if h.Entity == nil {
		x.Block, x.Face = h.Block, uint8(h.Face)
	}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Reviving(e *entity.Entity, hand uint8) bool {
	if !b.bus.Wants(event.KindEntityResurrect) {
		return hand != entities.NoTotem
	}
	x := event.EntityResurrect{ID: idOf(e), Hand: hand}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Boarding(rider, vehicle *entity.Entity) bool { return b.riding(rider, vehicle, false) }
func (b beings) Leaving(rider, vehicle *entity.Entity) bool  { return b.riding(rider, vehicle, true) }

func (b beings) riding(rider, vehicle *entity.Entity, leaves bool) bool {
	if !b.bus.Wants(event.KindVehicleEnter) {
		return true
	}
	x := event.VehicleEnter{ID: idOf(vehicle), By: idOf(rider), Exit: leaves}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Targeting(e *entity.Entity, to **entity.Entity, why entities.Aim) bool {
	if !b.bus.Wants(event.KindEntityTarget) {
		return true
	}
	x := event.EntityTarget{ID: idOf(e), Target: idOf(*to), Reason: string(why)}
	before := x.Target
	b.bus.Fire(&x)
	if x.Target != before {
		*to = nil
		if l := b.game.Entities.Level(e); l != nil && x.Target != nobody {
			*to = l.Ents.ByID(entity.ID(x.Target))
		}
	}
	return !x.Cancelled
}

func (b beings) Bending(by, arrow *entity.Entity, s *entities.BowShot) bool {
	if !b.bus.Wants(event.KindEntityShootBow) {
		return true
	}
	return b.introducing(arrow, func() bool {
		x := event.EntityShootBow{ID: idOf(by), Bow: s.Bow, Arrow: s.Arrow, Projectile: idOf(arrow), Hand: handOf(s.Off), Force: s.Force, Consume: s.Uses}
		b.bus.Fire(&x)
		s.Uses, s.Replaced = x.Consume, !x.Cancelled && x.Projectile != idOf(arrow)
		return !x.Cancelled && !s.Replaced
	}) || s.Replaced
}

// landing tells what a projectile has hit, in the form of events.
func landing(e *entity.Entity) (hit int32, at geom.BlockPos, face uint8) {
	h, ok := entities.LandingOf(e)
	if !ok || h.Entity != nil {
		return idOf(h.Entity), noBlock, noFace
	}
	return nobody, h.Block, uint8(h.Face)
}

func (b beings) Splashing(e *entity.Entity, wet []entities.Splash) bool {
	if !b.bus.Wants(event.KindPotionSplash) {
		return true
	}
	x := event.PotionSplash{ID: idOf(e)}
	x.Struck, x.Block, x.Face = landing(e)
	for _, w := range wet {
		x.Hit, x.Intensity = append(x.Hit, idOf(w.Entity)), append(x.Intensity, w.Share)
	}
	b.bus.Fire(&x)
	for i := range min(len(wet), len(x.Intensity)) {
		wet[i].Share = min(max(x.Intensity[i], 0), 1)
	}
	return !x.Cancelled
}

func (b beings) Consuming(p *entities.Player, st *item.Stack, off bool, left **item.Stack) bool {
	if !b.bus.Wants(event.KindPlayerItemConsume) {
		return true
	}
	x := event.PlayerItemConsume{P: idOf(p.Entity), It: *st, Hand: handOf(off)}
	b.bus.Fire(&x)
	*st, *left = x.It, x.Left
	return !x.Cancelled
}

func (b beings) Cracking(e, by *entity.Entity, points *float32) bool {
	if !b.bus.Wants(event.KindVehicleDamage) {
		return true
	}
	x := event.VehicleDamage{ID: idOf(e), By: idOf(by), Damage: float64(*points)}
	b.bus.Fire(&x)
	*points = float32(x.Damage)
	return !x.Cancelled
}

func (b beings) Blasting(rocket *entity.Entity) bool {
	if !b.bus.Wants(event.KindFireworkExplode) {
		return true
	}
	x := event.FireworkExplode{ID: idOf(rocket)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Boosting(p *entities.Player, rocket *entity.Entity, st item.Stack, off bool, uses *bool) bool {
	if !b.bus.Wants(event.KindPlayerElytraBoost) {
		return true
	}
	return b.introducing(rocket, func() bool {
		x := event.PlayerElytraBoost{P: idOf(p.Entity), ID: idOf(rocket), It: st, Hand: handOf(off), Consume: *uses}
		b.bus.Fire(&x)
		*uses = x.Consume
		return !x.Cancelled
	})
}

func (b beings) Fishing(p *entities.Player, c *entities.Catch) bool {
	if !b.bus.Wants(event.KindPlayerFish) {
		return true
	}
	ask := func() bool {
		x := event.PlayerFish{P: idOf(p.Entity), Hook: idOf(c.Hook), Caught: idOf(c.Got), XP: c.XP, State: uint8(c.State), Hand: noHand}
		if !c.Rod.Empty() {
			x.Hand = handOf(c.Off)
		}
		b.bus.Fire(&x)
		c.XP = x.XP
		return !x.Cancelled
	}
	switch c.State {
	case entities.Casting:
		return b.introducing(c.Hook, ask)
	case entities.CaughtFish:
		return b.introducing(c.Got, ask)
	}
	return ask()
}

func (b beings) Rolls() bool { return b.bus.Wants(event.KindVehicleMove) }

func (b beings) Rolled(e *entity.Entity, from entity.Body) {
	to := b.locOf(e)
	x := b.rolls.Take()
	defer b.rolls.Give(x)
	x.ID, x.From, x.To = idOf(e), at(to.W, from.Pos, from.Rot), to
	b.bus.Fire(x)
}

func (b beings) Resting(p *entities.Player, bed geom.BlockPos, how entities.BedResult, light bool) entities.BedResult {
	if !b.bus.Wants(event.KindPlayerBedEnter) {
		return how
	}
	x := event.PlayerBedEnter{P: idOf(p.Entity), Bed: bed, Result: uint8(how), Light: light, Use: uint8(ResultDefault)}
	b.bus.Fire(&x)
	switch {
	case x.Cancelled || x.Use == uint8(ResultDeny):
		return entities.NoReason
	case x.Use == uint8(ResultAllow) && how != entities.NotHere:
		return entities.Sleeps
	}
	return how
}

// homeOf tells what brings a player back to where it wants to live.
func (a *API) homeOf(p *entities.Player, to *entities.Place) (bed, anchor bool) {
	if p.Home == nil || p.Home.Dim != to.Level.Dim.Key || p.Home.Forced {
		return false, false
	}
	s, ok := to.Level.Blocks.Get(p.Home.Pos)
	if !ok {
		return false, false
	}
	class := a.data.BlockOf(s).Class
	return class == "BedBlock", class == "RespawnAnchorBlock"
}
