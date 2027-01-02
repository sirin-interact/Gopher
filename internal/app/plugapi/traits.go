package plugapi

import (
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Saved keys of what the game does not model.
const (
	savedPicksUp  = "CanPickUpLoot"
	savedCooldown = "PortalCooldown"
	savedHidden   = "Bukkit.invisible"
)

// shared are the flags of the schema that are bits of the flags every entity has.
var shared = [...]struct {
	flag Flag
	bit  uint8
}{
	{FlagSneaking, bitSneaking}, {FlagSprinting, bitSprinting}, {FlagSwimming, bitSwimming}, {FlagGliding, bitGliding},
	{FlagInvisible, bitInvisible}, {FlagGlowing, bitGlowing}, {FlagBurning, bitBurning},
}

func (a *API) extra(e *entity.Entity, name string) bool {
	v, _ := saved(e).Bool(name)
	return v
}

func (a *API) flagsOf(e *entity.Entity) uint32 {
	var v uint32
	put := func(f Flag, on bool) {
		if on {
			v |= 1 << f
		}
	}
	for _, s := range shared {
		put(s.flag, e.Flag(a.known.flags, s.bit))
	}
	put(FlagOnGround, e.Body.OnGround)
	put(FlagSilent, meta[bool](e, a.known.silent))
	put(FlagNoGravity, meta[bool](e, a.known.noGravity))
	put(FlagNameShown, meta[bool](e, a.known.nameShown))
	put(FlagDead, e.Removed != entity.Alive)
	k := &a.known.kinds[e.Type]
	l := entities.LivingOf(e)
	if l != nil {
		put(FlagDead, l.Dead())
		put(FlagInvulnerable, l.Invulnerable)
	} else {
		put(FlagInvulnerable, a.extra(e, savedInvulnerable))
	}
	if k.living {
		put(FlagSleeping, e.Body.Pose == a.known.sleeping && a.known.sleeping != 0)
		put(FlagUsesItem, e.Flag(k.hand, bitUsesItem))
		put(FlagCollides, l == nil || !l.Aloof)
		put(FlagBaby, meta[bool](e, k.baby))
		put(FlagSitting, e.Flag(k.tame, bitSitting))
		put(FlagTamed, e.Flag(k.tame, bitTamed))
	}
	p, isPlayer := e.Logic.(*entities.Player)
	switch {
	case isPlayer:
		hand, chosen := meta[any](e, a.known.mainHand).(uint8)
		put(FlagLeftHanded, chosen && hand == leftHand)
		put(FlagBlocking, p.Blocking())
		put(FlagFlying, p.Abilities.Flying)
		put(FlagMayFly, p.Abilities.MayFly)
		x := a.peers.find(int32(e.ID))
		put(FlagPicksUp, x == nil || !x.leavesItems)
	case k.mob != entity.NoSlot:
		put(FlagNoAi, e.Flag(k.mob, bitNoAI))
		put(FlagLeftHanded, e.Flag(k.mob, bitLeftHanded))
		put(FlagAggressive, e.Flag(k.mob, bitAggressive))
		put(FlagPicksUp, a.extra(e, savedPicksUp))
	}
	put(FlagPersistent, !entities.Fleeting(e))
	a.putSurroundings(e, l, put)
	return v
}

// putSurroundings finds out what an entity stands in.
func (a *API) putSurroundings(e *entity.Entity, l *entities.Living, put func(Flag, bool)) {
	level := a.game.Entities.Level(e)
	if level == nil {
		return
	}
	at := blockAt(e.Body.Pos)
	s, ok := level.Blocks.Get(at)
	if !ok {
		return
	}
	if l != nil {
		put(FlagInWater, l.Fluids().Water > 0)
		put(FlagInLava, l.Fluids().Lava > 0)
	} else if f := &a.data.Fluids[a.data.States[s].Fluid]; f.Amount > 0 && e.Body.Pos.Y < float64(at.Y)+float64(f.Height) {
		put(FlagInWater, a.fluidIs(f, "water"))
		put(FlagInLava, a.fluidIs(f, "lava"))
	}
	put(FlagInPowder, a.data.BlockOf(s).Key == "minecraft:powder_snow")
	put(FlagInRain, a.rainsAt(level, at))
}

func (a *API) fluidIs(f *registry.FluidState, tag key.Key) bool {
	return a.data.Tagged("minecraft:fluid", "minecraft:"+tag, f.Fluid)
}

// rainsAt leaves out that it never rains in some biomes.
func (a *API) rainsAt(l *tick.Level, at geom.BlockPos) bool {
	if !l.Dim.SkyLight || a.game.Sky == nil || !a.game.Sky.Weather(l).Raining {
		return false
	}
	c := l.Blocks.Column(at.Chunk())
	return c != nil && c.Height(world.MotionBlocking, at.X, at.Z) <= at.Y
}

// settable are the flags that do not follow from something else.
const settable = 1<<FlagBurning | 1<<FlagSneaking | 1<<FlagSprinting | 1<<FlagSwimming | 1<<FlagInvisible | 1<<FlagGlowing | 1<<FlagGliding |
	1<<FlagSilent | 1<<FlagNoGravity | 1<<FlagInvulnerable | 1<<FlagPersistent | 1<<FlagNameShown | 1<<FlagNoAi | 1<<FlagLeftHanded |
	1<<FlagAggressive | 1<<FlagPicksUp | 1<<FlagCollides | 1<<FlagMayFly | 1<<FlagFlying | 1<<FlagSitting | 1<<FlagTamed | 1<<FlagBaby

const wings = 1<<FlagFlying | 1<<FlagMayFly

// EntitySetFlags changes the flags in mask. Like in the plugin API no event tells of it.
func (o ops) EntitySetFlags(id int32, mask, value uint32) error {
	a := o.api
	e, err := a.entity(id)
	if err != nil {
		return err
	}
	if mask&^settable != 0 {
		return fmt.Errorf("%w: flags %#x cannot be set", ErrUnsupported, mask&^settable)
	}
	each := func(flag Flag, set func(on bool)) {
		if mask>>flag&1 != 0 {
			set(value>>flag&1 != 0)
		}
	}
	p, isPlayer := e.Logic.(*entities.Player)
	m, isMob := e.Logic.(*entities.Mob)
	if mask&wings != 0 && !isPlayer {
		return fmt.Errorf("%w: only players fly", ErrArgument)
	}
	if mask&^value&(1<<FlagPersistent) != 0 && isPlayer {
		return fmt.Errorf("%w: players are always saved", ErrUnsupported)
	}
	for _, s := range shared {
		each(s.flag, func(on bool) {
			if s.flag == FlagSprinting && isPlayer {
				a.game.Entities.Sprint(p, on)
			} else {
				e.SetFlag(a.known.flags, s.bit, on)
			}
			if s.flag == FlagInvisible && !isPlayer {
				kept(e).PutBool(savedHidden, on)
			}
		})
	}
	each(FlagSilent, func(on bool) { e.Set(a.known.silent, on) })
	each(FlagNoGravity, func(on bool) { e.Set(a.known.noGravity, on) })
	each(FlagNameShown, func(on bool) { e.Set(a.known.nameShown, on) })
	each(FlagInvulnerable, func(on bool) {
		if l := entities.LivingOf(e); l != nil {
			l.Invulnerable = on
		} else {
			kept(e).PutBool(savedInvulnerable, on)
		}
	})
	k := &a.known.kinds[e.Type]
	each(FlagPersistent, func(on bool) { entities.SetFleeting(e, !on) })
	each(FlagPicksUp, func(on bool) {
		if x := a.peers.find(id); isPlayer && x != nil {
			x.leavesItems = !on
		} else if !isPlayer {
			kept(e).PutBool(savedPicksUp, on)
		}
	})
	each(FlagCollides, func(on bool) {
		if l := entities.LivingOf(e); l != nil {
			l.Aloof = !on
		}
	})
	each(FlagNoAi, func(on bool) {
		if e.SetFlag(k.mob, bitNoAI, on); isMob {
			m.Still = on
		}
	})
	each(FlagLeftHanded, func(on bool) { e.SetFlag(k.mob, bitLeftHanded, on); kept(e).PutBool("LeftHanded", on) })
	each(FlagAggressive, func(on bool) { e.SetFlag(k.mob, bitAggressive, on) })
	each(FlagSitting, func(on bool) { e.SetFlag(k.tame, bitSitting, on); kept(e).PutBool("Sitting", on) })
	each(FlagTamed, func(on bool) { e.SetFlag(k.tame, bitTamed, on) })
	if mask&(1<<FlagSitting|1<<FlagTamed) != 0 {
		a.game.Entities.Heed(e)
	}
	each(FlagBaby, func(on bool) {
		if isMob && m.Baby() != on {
			a.game.Entities.SetGrowth(e, childhood*map[bool]int32{true: -1}[on])
		}
	})
	if mask&wings == 0 {
		return nil
	}
	each(FlagMayFly, func(on bool) {
		p.Abilities.MayFly = on
		p.Abilities.Flying = p.Abilities.Flying && on
	})
	each(FlagFlying, func(on bool) { p.Abilities.Flying = on && p.Abilities.MayFly })
	a.tellAbilities(p)
	return nil
}

func (a *API) tellAbilities(p *entities.Player) {
	if s := a.game.Sessions.Of(p.ID); s != nil {
		s.Viewer().Send(p.Abilities.Message())
	}
}

const (
	fullAir    = 300
	childhood  = 24000 // ticks
	hurtPause  = 20
	mostShock  = 72000
	mostFood   = 20
	hotbar     = 9
	speedOfAPI = 2 // times the speed that the game has
)

func (o ops) EntityGetNumber(id int32, what uint16) (float64, error) {
	e, err := o.api.look(id)
	if err != nil {
		return 0, err
	}
	n := Num(what)
	for _, find := range [...]func(*entity.Entity, Num) (float64, bool){o.api.bodyNumber, o.api.thingNumber, o.api.livingNumber, o.api.playerNumber} {
		if v, ok := find(e, n); ok {
			return v, nil
		}
	}
	return 0, fmt.Errorf("%w: %s has no %v", ErrArgument, o.api.data.Entities[e.Type].Key, n)
}

// bodyNumber knows what every entity has.
func (a *API) bodyNumber(e *entity.Entity, n Num) (float64, bool) {
	switch n {
	case NumFlags:
		return float64(a.flagsOf(e)), true
	case NumFire:
		return float64(entities.Fire(e)), true
	case NumFallen:
		return entities.Fallen(e), true
	case NumFrozen:
		return float64(meta[int32](e, a.known.frozen)), true
	case NumAge:
		return float64(e.Age), true
	case NumPortalCooldown:
		v, _ := saved(e).Float64(savedCooldown)
		return v, true
	case NumWidth:
		return float64(e.Body.Size.Width), true
	case NumHeight:
		return float64(e.Body.Size.Height), true
	case NumEyeHeight:
		return float64(a.game.Entities.Eyes(e)), true
	case NumHeadYaw:
		return float64(e.Body.HeadYaw), true
	case NumBodyYaw:
		return float64(entities.BodyYaw(e)), true
	case NumPose:
		return float64(e.Body.Pose), true
	case NumVehicle:
		return float64(idOf(a.riding(e))), true
	case NumKiller, NumTarget, NumLeashHolder, NumSpectated:
		return float64(a.companion(e, n)), true
	}
	return 0, false
}

// companion returns the entity that a number names, or nobody.
func (a *API) companion(e *entity.Entity, n Num) int32 {
	if p, ok := e.Logic.(*entities.Player); ok && n == NumSpectated && a.game.Spectated != nil {
		return idOf(a.game.Spectated(p))
	}
	if n == NumLeashHolder {
		return idOf(a.game.Entities.HolderOf(e))
	}
	l, level := entities.LivingOf(e), a.game.Entities.Level(e)
	if l == nil || level == nil || level.Ents == nil {
		return nobody
	}
	if n == NumTarget {
		if x := a.game.Encounters; x != nil {
			if o, ok := x.Prey(e, 0); ok {
				return idOf(o)
			}
		}
		return idOf(level.Ents.ByID(entities.TargetOf(e)))
	}
	if n != NumKiller {
		return nobody
	}
	if by := a.game.Entities.Credited(e); by != e { // nobody gets a kill for its own death
		return idOf(by)
	}
	return nobody
}

func (a *API) riding(e *entity.Entity) *entity.Entity {
	l := a.game.Entities.Level(e)
	if e.Vehicle == 0 || l == nil {
		return nil
	}
	return l.Ents.ByID(e.Vehicle)
}

func (a *API) thingNumber(e *entity.Entity, n Num) (float64, bool) {
	switch x := e.Logic.(type) {
	case *entities.Item:
		switch n {
		case NumPickupDelay:
			return float64(x.Delay), true
		case NumHealth:
			return float64(x.Health), true
		}
	case *entities.Orb:
		switch n {
		case NumExperience:
			return float64(x.Value), true
		case NumHealth:
			return float64(x.Health), true
		}
	}
	return 0, false
}

func (a *API) livingNumber(e *entity.Entity, n Num) (float64, bool) {
	k := &a.known.kinds[e.Type]
	if !k.living {
		return 0, false
	}
	l := entities.LivingOf(e)
	switch n {
	case NumArrows:
		return float64(meta[int32](e, k.arrows)), true
	case NumStingers:
		return float64(meta[int32](e, k.stingers)), true
	case NumMaxAir:
		if l != nil {
			return float64(l.MostAir()), true
		}
		return fullAir, true
	case NumMaxImmuneFor:
		if l != nil {
			return float64(l.MostPause()), true
		}
		return hurtPause, true
	case NumBreedingAge, NumInLove:
		m, ok := e.Logic.(*entities.Mob)
		if !ok || k.baby == entity.NoSlot {
			return 0, k.baby != entity.NoSlot
		}
		if n == NumInLove {
			return float64(m.Love), true
		}
		return float64(m.Growth), true
	case NumUsedFor, NumUseLeft:
		ticks, left := a.game.Entities.InUse(e)
		if n == NumUseLeft {
			return float64(left), true
		}
		return float64(ticks), true
	case NumHurtFor:
		return 0, true
	}
	if l == nil {
		return a.savedHealth(e, n)
	}
	switch n {
	case NumArrowCooldown:
		return float64(l.ArrowCooldown), true
	case NumStingerCooldown:
		return float64(l.StingerCooldown), true
	case NumJumping:
		if l.Jumping {
			return 1, true
		}
		return 0, true
	case NumHealth:
		return float64(l.Health), true
	case NumMaxHealth:
		return l.Value(a.known.maxHealth), true
	case NumAbsorption:
		return float64(l.Absorption), true
	case NumAir:
		return float64(l.Air), true
	case NumImmuneFor:
		return float64(l.Pause()), true
	case NumLastDamage:
		return float64(l.LastHurt()), true
	case NumDeathAge:
		return float64(l.DeadFor), true
	}
	return 0, false
}

// savedHealth answers for mobs that only stand there, whose state is what the disk said.
func (a *API) savedHealth(e *entity.Entity, n Num) (float64, bool) {
	most := a.data.Entities[e.Type].Attributes[a.known.maxHealth]
	name, usual := "", 0.0
	switch n {
	case NumHealth:
		name, usual = "Health", most
	case NumMaxHealth:
		return most, true
	case NumAbsorption:
		name = "AbsorptionAmount"
	case NumAir:
		name, usual = "Air", fullAir
	case NumDeathAge:
		name = "DeathTime"
	case NumImmuneFor, NumLastDamage:
		return 0, true
	default:
		return 0, false
	}
	if v, ok := saved(e).Float64(name); ok {
		return v, true
	}
	return usual, true
}

func (a *API) playerNumber(e *entity.Entity, n Num) (float64, bool) {
	p, ok := e.Logic.(*entities.Player)
	if !ok {
		return 0, false
	}
	switch n {
	case NumFood:
		return float64(p.Food.Level), true
	case NumSaturation:
		return float64(p.Food.Saturation), true
	case NumExhaustion:
		return float64(p.Food.Exhaustion), true
	case NumMode:
		return float64(p.Mode), true
	case NumPreviousMode:
		return float64(p.Previous), true
	case NumLevel:
		return float64(p.XP.Level), true
	case NumLevelBar:
		return float64(p.XP.Progress), true
	case NumTotalExperience:
		return float64(p.XP.Total), true
	case NumHeldSlot:
		return float64(p.Held), true
	case NumFlySpeed:
		return float64(p.Abilities.FlySpeed * speedOfAPI), true
	case NumWalkSpeed:
		return float64(p.Abilities.WalkSpeed * speedOfAPI), true
	case NumFlightFall:
		return float64(p.FlightFall), true
	case NumAttackCooldown:
		return float64(a.game.Entities.Force(p)), true
	case NumInputKeys:
		return float64(p.Keys), true
	case NumSleptFor:
		return float64(p.Slept()), true
	}
	s := a.game.Sessions.Of(e.ID)
	if s == nil {
		return 0, false
	}
	switch n {
	case NumPing:
		return float64(s.Latency().Milliseconds()), true
	case NumViewDistance:
		return float64(s.View()), true
	case NumSimulationDistance:
		return float64(s.Simulation()), true
	}
	return 0, false
}

func whole(v, low, high float64) (int32, error) {
	if !(v >= low && v <= high) {
		return 0, fmt.Errorf("%w: %v is not between %v and %v", ErrArgument, v, low, high)
	}
	return int32(v), nil
}

func finite(v ...float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

// EntitySetNumber changes a number the way the setters of the plugin API do, without the events of the game.
func (o ops) EntitySetNumber(id int32, what uint16, v float64) error {
	a := o.api
	e, err := a.entity(id)
	if err != nil {
		return err
	}
	if !finite(v) {
		return fmt.Errorf("%w: %v", ErrArgument, v)
	}
	for _, set := range [...]func(*entity.Entity, Num, float64) (bool, error){a.setBody, a.setThing, a.setLiving, a.setPlayer} {
		if done, err := set(e, Num(what), v); done || err != nil {
			return err
		}
	}
	return fmt.Errorf("%w: the %v of %s cannot be set", ErrUnsupported, Num(what), a.data.Entities[e.Type].Key)
}

func (a *API) setBody(e *entity.Entity, n Num, v float64) (bool, error) {
	switch n {
	case NumFlags:
		mask := uint32(settable)
		if _, isPlayer := e.Logic.(*entities.Player); !isPlayer {
			mask &^= wings
		} else {
			mask &^= 1 << FlagPersistent
		}
		return true, a.main.EntitySetFlags(int32(e.ID), mask, uint32(int64(v))&mask)
	case NumFire:
		ticks, err := whole(v, math.MinInt32, math.MaxInt32)
		return err == nil && entities.SetFire(e, ticks), err
	case NumFallen:
		return entities.SetFallen(e, v), nil
	case NumFrozen:
		ticks, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			e.SetInt(a.known.frozen, ticks)
		}
		return true, err
	case NumAge:
		age, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			e.Age = age
			if it, ok := e.Logic.(*entities.Item); ok {
				it.SetAge(age)
			}
		}
		return true, err
	case NumPortalCooldown:
		ticks, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			kept(e).Put(savedCooldown, ticks)
		}
		return true, err
	case NumBodyYaw:
		a.game.Entities.TurnBody(e, float32(v))
		return true, nil
	case NumHeadYaw:
		a.game.Entities.Look(e, geom.Rot{Yaw: float32(v), Pitch: e.Body.Rot.Pitch})
		return true, nil
	}
	return false, nil
}

func (a *API) setThing(e *entity.Entity, n Num, v float64) (bool, error) {
	switch x := e.Logic.(type) {
	case *entities.Item:
		switch n {
		case NumPickupDelay:
			ticks, err := whole(v, 0, math.MaxInt16)
			if err == nil {
				x.SetDelay(ticks)
			}
			return true, err
		case NumHealth:
			health, err := whole(v, 1, math.MaxInt16)
			if err == nil {
				x.Health = health
			}
			return true, err
		}
	case *entities.Orb:
		if n == NumExperience {
			points, err := whole(v, math.MinInt32, math.MaxInt32)
			if err == nil {
				x.Value = points
				e.SetInt(a.known.orb, points)
			}
			return true, err
		}
	}
	return false, nil
}

func (a *API) setLiving(e *entity.Entity, n Num, v float64) (bool, error) {
	k := &a.known.kinds[e.Type]
	count := func(slot entity.Slot) (bool, error) {
		n, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			e.SetInt(slot, n)
		}
		return true, err
	}
	switch {
	case !k.living:
		return false, nil
	case n == NumArrows:
		return count(k.arrows)
	case n == NumStingers:
		return count(k.stingers)
	case n == NumBreedingAge && k.baby != entity.NoSlot:
		age, err := whole(v, math.MinInt32, math.MaxInt32)
		if err == nil {
			a.game.Entities.SetGrowth(e, age)
		}
		return true, err
	case n == NumInLove && k.baby != entity.NoSlot:
		ticks, err := whole(v, 0, math.MaxInt32)
		if m, ok := e.Logic.(*entities.Mob); err == nil && ok {
			m.Love = ticks
		}
		return true, err
	}
	l := entities.LivingOf(e)
	if l == nil {
		return false, nil
	}
	switch n {
	case NumArrowCooldown, NumStingerCooldown:
		if v != math.Trunc(v) {
			return true, ErrArgument
		}
		ticks, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			if n == NumArrowCooldown {
				l.ArrowCooldown = ticks
			} else {
				l.StingerCooldown = ticks
			}
		}
		return true, err
	case NumJumping:
		if v != 0 && v != 1 {
			return true, ErrArgument
		}
		entities.SetJumping(e, v == 1)
		return true, nil
	case NumHealth:
		return true, a.setHealth(e, l, v)
	case NumMaxHealth:
		if v <= 0 {
			return true, fmt.Errorf("%w: nobody lives with %v health", ErrArgument, v)
		}
		l.SetBase(a.known.maxHealth, v)
		a.game.Entities.SetHealth(e, l.Health)
		return true, nil
	case NumAbsorption:
		if v < 0 {
			return true, fmt.Errorf("%w: %v is no absorption", ErrArgument, v)
		}
		a.game.Entities.SetAbsorption(e, float32(v))
		return true, nil
	case NumUseLeft:
		ticks, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			a.game.Entities.SetLeft(e, ticks)
		}
		return true, err
	case NumAir:
		ticks, err := whole(v, math.MinInt16, math.MaxInt16)
		if err == nil {
			l.Air = ticks
		}
		return true, err
	case NumImmuneFor:
		ticks, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			l.SetPause(ticks)
		}
		return true, err
	case NumLastDamage:
		l.SetLastHurt(float32(v))
		return true, nil
	case NumMaxAir:
		ticks, err := whole(v, 1, math.MaxInt16)
		if err == nil {
			l.Lungs = ticks
		}
		return true, err
	case NumMaxImmuneFor:
		ticks, err := whole(v, 0, mostShock)
		if err == nil {
			if l.Shock = ticks; ticks == 0 {
				l.Shock = -1
			}
		}
		return true, err
	case NumKiller:
		by, err := a.optional(int32(v))
		if err == nil {
			entities.Blame(e, by)
		}
		return true, err
	}
	return false, nil
}

// setHealth kills when nothing is left. It brings nobody back to life, which is no failure: a plugin that heals everybody in a loop
// would stop at the first one who is dead.
func (a *API) setHealth(e *entity.Entity, l *entities.Living, v float64) error {
	most := l.Value(a.known.maxHealth)
	switch {
	case v < 0 || v > most:
		return fmt.Errorf("%w: health must be between 0 and %v, not %v", ErrArgument, most, v)
	case l.Final():
	case v == 0:
		a.game.Entities.Die(e) // nothing happens to the dead
	default:
		a.game.Entities.SetHealth(e, float32(v))
	}
	return nil
}

func (a *API) setPlayer(e *entity.Entity, n Num, v float64) (bool, error) {
	p, ok := e.Logic.(*entities.Player)
	if !ok {
		return false, nil
	}
	speeds := func(fly, walk float32) (bool, error) {
		return true, a.main.PlayerFly(int32(e.ID), p.Abilities.MayFly, p.Abilities.Flying, fly, walk)
	}
	switch n {
	case NumFood:
		points, err := whole(v, 0, mostFood)
		if err == nil {
			p.Food.Level = points
		}
		return true, err
	case NumSaturation:
		p.Food.Saturation = float32(max(v, 0))
	case NumExhaustion:
		p.Food.Exhaustion = float32(max(v, 0))
	case NumLevel:
		level, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			p.XP.Level = level
		}
		return true, err
	case NumLevelBar:
		if v < 0 || v > 1 {
			return true, fmt.Errorf("%w: %v of a level", ErrArgument, v)
		}
		p.XP.Progress = float32(v)
	case NumTotalExperience:
		points, err := whole(v, 0, math.MaxInt32)
		if err == nil {
			p.XP.Total = points
		}
		return true, err
	case NumHeldSlot:
		slot, err := whole(v, 0, hotbar-1)
		if err != nil {
			return true, err
		}
		a.game.Entities.Select(p, int(slot))
		if s := a.game.Sessions.Of(e.ID); s != nil {
			s.Viewer().Send(&out.HeldSlot{Slot: slot})
		}
	case NumSpectated:
		if a.game.Spectate == nil {
			return true, ErrUnsupported
		}
		of, err := a.optional(int32(v))
		if err == nil {
			a.game.Spectate(p, of)
		}
		return true, err
	case NumViewDistance:
		chunks, err := whole(v, 2, farthest)
		if s := a.game.Sessions.Of(e.ID); err == nil && s != nil {
			s.SetView(chunks)
		}
		return true, err
	case NumSimulationDistance:
		chunks, err := whole(v, 2, farthest)
		if s := a.game.Sessions.Of(e.ID); err == nil && s != nil {
			s.SetSimulation(chunks)
		}
		return true, err
	case NumFlySpeed:
		return speeds(float32(v), p.Abilities.WalkSpeed*speedOfAPI)
	case NumWalkSpeed:
		return speeds(p.Abilities.FlySpeed*speedOfAPI, float32(v))
	case NumFlightFall:
		answer, err := whole(v, 0, float64(entities.FlightFallHurts))
		if err == nil {
			p.FlightFall = entities.FlightFall(answer)
		}
		return true, err
	default:
		return false, nil
	}
	return true, nil
}
