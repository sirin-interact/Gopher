package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Spares reports whether some damage does nothing to an entity.
func (s *Entities) Spares(e *entity.Entity, src Source) bool {
	about := s.hurtOf(src.Type)
	if l := LivingOf(e); l != nil {
		return s.spared(e, l, &src, about)
	}
	if x, ok := e.Logic.(thing); ok && (about.fire && s.Types.Info(e.Type).FireImmune || x.survives(s, src.Type)) {
		return true
	}
	by, _ := s.playerOf(src.By)
	lasts, _ := e.Extra.Bool("Invulnerable")
	return lasts && !about.ignoresInvulnerable && (by == nil || by.Mode != Creative)
}

// Stream returns how high a fluid stands that is in a block, and where it runs. f is an index into the fluids of the version.
func (s *Entities) Stream(l *tick.Level, f uint16, p geom.BlockPos) (height float32, flow geom.Vec3) {
	return s.rooms[l.Index].space.Stream(f, p)
}

// Finish ends the use of an item as if its time was over.
func (s *Entities) Finish(p *Player) {
	if p.using.what == consumes {
		s.finishMeal(p)
	} else {
		s.StopUsing(p)
	}
}

// Dread is how often shriekers have warned a player, the ticks since then, and those in which nothing warns it again.
type Dread struct{ Level, Since, Pause int32 }

func (p *Player) Dread() Dread { return Dread{p.dread.level, p.dread.since, p.dread.pause} }

func (p *Player) SetDread(d Dread) {
	p.dread = dread{level: min(max(d.Level, 0), mostDread), since: max(d.Since, 0), pause: max(d.Pause, 0)}
}

// OrbPause returns the ticks in which a player takes no experience.
func (p *Player) OrbPause() int32         { return p.orbPause }
func (p *Player) SetOrbPause(ticks int32) { p.orbPause = max(ticks, 0) }

// AddTrades gives a villager more of the offers that belong to its level.
func (s *Entities) AddTrades(e *entity.Entity, count int) bool {
	x := villagerIn(e)
	if x == nil || s.jobless(x) {
		return false
	}
	had := len(s.Trader(e).Offers)
	s.stock(e, x, x.Trader.Level)
	if most := had + max(count, 0); len(x.Trader.Offers) > most {
		x.Trader.Offers = x.Trader.Offers[:most]
	}
	return len(x.Trader.Offers) > had
}

// ForgetTrades makes a trader choose its offers anew when somebody asks for them.
func (s *Entities) ForgetTrades(e *entity.Entity) bool {
	x := villagerIn(e)
	if x == nil {
		return false
	}
	x.stocked, x.Trader.Offers, x.unread = false, nil, nil
	return true
}

// Flits lets an enderman jump to somewhere near, or towards somebody. It returns false when there is no room.
func (s *Entities) Flits(e, to *entity.Entity) bool {
	r := s.roomOf(e)
	if r == nil || s.Types.Info(e.Type).Class != "Enderman" {
		return false
	}
	at := plus(e.Body.Pos, geom.Vec3{X: (s.rand.Float64() - 0.5) * 2 * jumpSide, Y: float64(s.rand.Int32N(jumpUp) - jumpUp/2), Z: (s.rand.Float64() - 0.5) * 2 * jumpSide})
	if to != nil {
		way := geom.Vec3{X: to.Body.Pos.X - e.Body.Pos.X, Y: to.Body.Pos.Y - e.Body.Pos.Y, Z: to.Body.Pos.Z - e.Body.Pos.Z}
		if far := math.Sqrt(way.Squared()); far > 0 {
			at = plus(e.Body.Pos, overlay(way, jumpAhead/far, jumpAhead/far, jumpAhead/far))
		}
	}
	spot, ok := s.landing(r, r.space, e.Body.Size, at)
	if ok {
		jumpsAway(s, e, nil, &deed{at: spot})
	}
	return ok
}

const jumpAhead = 16.0 // blocks

// Detonate lets the TNT on a minecart explode at once, with its own power when power is 0.
func (s *Entities) Detonate(e *entity.Entity, power float64) bool {
	x, ok := e.Logic.(*Cart)
	if !ok || x.bomb == nil {
		return false
	}
	if power > 0 {
		x.bomb.power, x.bomb.factor = power, 0
	}
	s.burst(e, x, 0)
	return true
}

// Light lets the TNT on a minecart burn for so many ticks, unless somebody objects.
func (s *Entities) Light(e *entity.Entity, ticks int32) bool {
	x, ok := e.Logic.(*Cart)
	if !ok || x.bomb == nil {
		return false
	}
	s.light(e, x, ticks)
	return true
}

// noteClick keeps who has clicked an interaction last. Files have it, too.
func (s *Entities) noteClick(p *Player, e *entity.Entity, how string) {
	if s.Types.Info(e.Type).Class != "Interaction" {
		return
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	now := int64(s.clock)
	if w, ok := s.Level(e).Blocks.(*world.World); ok {
		now = w.Time
	}
	e.Extra.Put(how, nbt.NewCompound().Put("player", uuidInts(p.UUID)).Put("timestamp", now))
}

// silent reports whether something is an interaction that only notes who hits it: no sound, and no pause before the next hit.
func (s *Entities) silent(e *entity.Entity) bool {
	slot := s.Types.Of(e.Type, "Interaction", "DATA_RESPONSE_ID")
	if slot == entity.NoSlot {
		return false
	}
	responds, _ := e.Meta[slot].(bool)
	return !responds
}

// StuckIn returns the block that an arrow sticks in.
func StuckIn(e *entity.Entity) (at geom.BlockPos, ok bool) {
	x, ok := e.Logic.(*Projectile)
	if !ok || !x.stuck || x.returning {
		return at, false
	}
	return x.in, true
}

// TakeUp shows how something flies to whoever picks it up.
func (s *Entities) TakeUp(e, by *entity.Entity, count int32) { s.taken(e, by, count) }

// Tilt shows a being that is hurt from a side.
func (s *Entities) Tilt(e *entity.Entity, yaw float32) {
	s.show(e, &out.HurtTilt{ID: int32(e.ID), Yaw: yaw})
}

const blockWeight = 0.04 // of falling blocks and lit TNT

// Weight is the speed that an entity loses in every tick when nothing holds it, also while it hovers.
func (s *Entities) Weight(e *entity.Entity) float64 {
	switch x := e.Logic.(type) {
	case *Item:
		return itemGravity
	case *Orb:
		return orbGravity
	case *Boat:
		return boatWeight
	case *Bobber:
		return bobberGravity
	case *Cart:
		if x.wet {
			return wetWeight
		}
		return cartWeight
	case *Projectile:
		if x.flight.steers != nil {
			return shulkerBulletFalls
		}
		return x.flight.gravity
	}
	if l := LivingOf(e); l != nil {
		return l.Value(s.known.gravity)
	}
	switch s.Types.Info(e.Type).Class {
	case "FallingBlockEntity", "PrimedTnt":
		return blockWeight
	}
	return 0
}

// BreathesWater reports whether beings of a kind never drown. An effect that lets one hold its breath does not count.
func (s *Entities) BreathesWater(e *entity.Entity) bool {
	return LivingOf(e) != nil && s.data.Tagged(entityTypes, "minecraft:can_breathe_under_water", e.Type)
}

// LeftAlone returns the ticks since a player was close to a mob or somebody hurt it. Some kinds count three for each. What has no mind counts from
// its first tick. ok is false for what does not live.
func LeftAlone(e *entity.Entity) (ticks int32, ok bool) {
	if m, ok := e.Logic.(*Mob); ok {
		return m.mind.idle, true
	}
	l := LivingOf(e)
	if l == nil {
		return 0, false
	}
	return int32(min(max(int64(e.Age)-int64(l.acted), 0), math.MaxInt32)), true
}

func SetLeftAlone(e *entity.Entity, ticks int32) bool {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.idle = max(ticks, 0)
		return true
	}
	l := LivingOf(e)
	if l != nil {
		l.acted = e.Age - max(ticks, 0)
	}
	return l != nil
}

// Heading returns where a mob wanted to go in the last tick, as shares of its pace: ahead, to its left and up. Those with a way of their own to swim
// or fly want to go nowhere.
func Heading(e *entity.Entity) (ahead, left, up float32, ok bool) {
	m, ok := e.Logic.(*Mob)
	if !ok || m.strode.pace <= 0 {
		return 0, 0, 0, ok
	}
	share := func(speed float64) float32 { return float32(min(max(speed/float64(m.strode.pace), -1), 1)) }
	return share(m.strode.ahead), share(m.strode.side), share(m.strode.rise), true
}

// natureIn returns what a mob knows of its own kind.
func natureIn[T any](e *entity.Entity) (x T, ok bool) {
	if m, is := e.Logic.(*Mob); is {
		x, ok = any(m.Nature).(T)
	}
	return x, ok
}

// Beam returns for how many ticks a guardian has aimed at somebody, which begins below 0, and after how many its beam hurts.
func (s *Entities) Beam(e *entity.Entity) (ticks, lasts int32, ok bool) {
	x, ok := natureIn[*Guardian](e)
	if !ok {
		return 0, 0, false
	}
	if lasts = guardianCharge; s.Types.Info(e.Type).Class == "ElderGuardian" {
		lasts = elderCharge
	}
	if x.aims == 0 && x.whom == 0 { // it has never aimed
		return 0, lasts, true
	}
	return lasts - x.aims, lasts, true
}

// ShowBeam lets the beam of a guardian shine at its prey, or go out. It reports false without prey.
func (s *Entities) ShowBeam(e *entity.Entity, on bool) bool {
	x, ok := natureIn[*Guardian](e)
	if !ok {
		return false
	}
	var at int32
	if on {
		if at = int32(TargetOf(e)); at == 0 {
			return false
		}
	}
	x.lit = on
	s.mark(e, "Guardian", "DATA_ID_ATTACK_TARGET", at)
	return true
}

// SetBeam changes for how long a guardian has aimed. Its beam hurts in the next tick when that is long enough.
func (s *Entities) SetBeam(e *entity.Entity, ticks int32) bool {
	_, lasts, ok := s.Beam(e)
	if ok {
		x, _ := natureIn[*Guardian](e)
		x.aims = max(lasts-max(ticks, -guardianAims-1), 1)
	}
	return ok
}

// Soaked reports whether the fur of a wolf is wet, which it is until the wolf has shaken itself.
func Soaked(e *entity.Entity) (wet, ok bool) {
	x, ok := natureIn[*Wolf](e)
	return ok && (x.wet || x.shakes > 0), ok
}

// DancesTo returns the jukebox that lets an allay dance.
func DancesTo(e *entity.Entity) (at geom.BlockPos, ok bool) {
	if x, is := natureIn[*Allay](e); is && x.dances {
		return x.music, true
	}
	return at, false
}

// ParrotDances reports whether a parrot dances to a jukebox.
func (s *Entities) ParrotDances(e *entity.Entity) (dances, ok bool) {
	x, ok := natureIn[*Parrot](e)
	if !ok || !x.dances {
		return false, ok
	}
	box, music := s.feeling.(jukeboxes)
	return music && between(middle(x.music), e.Body.Pos) <= parrotMusic*parrotMusic && box.Plays(s.Level(e), x.music), true
}

// Igniter returns who has lit a creeper, nil if nobody has or that one is not here.
func (s *Entities) Igniter(e *entity.Entity) *entity.Entity {
	if x, ok := natureIn[*Creeper](e); ok && x.Lit {
		return s.anyone(x.igniter)
	}
	return nil
}

// SetIgniter says who has lit a creeper, nil for nobody.
func SetIgniter(e, by *entity.Entity) bool {
	x, ok := natureIn[*Creeper](e)
	if ok {
		if x.igniter = (entity.UUID{}); by != nil {
			x.igniter = by.UUID
		}
	}
	return ok
}

// InSnowFor returns for how many ticks a being has been in powder snow that can change it, also those since it has begun to turn.
func InSnowFor(e *entity.Entity) (ticks int32, ok bool) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return 0, false
	}
	x := turningOf(m)
	switch {
	case x == nil:
		return 0, false
	case x.Turns >= 0:
		return turnIces + max(turnLasts-x.Turns, 0), true
	}
	return x.Iced, true
}

// SinceSting returns the ticks since a bee has stung. The more there are, the sooner it dies.
func SinceSting(e *entity.Entity) (ticks int32, ok bool) {
	x, ok := natureIn[*Bee](e)
	if !ok {
		return 0, false
	}
	return x.stung, true
}

func SetSinceSting(e *entity.Entity, ticks int32) bool {
	x, ok := natureIn[*Bee](e)
	if ok {
		x.stung = max(ticks, 0)
	}
	return ok
}

// AirDrag returns the share of its speed up and down that an entity keeps in each tick in the air.
func (s *Entities) AirDrag(e *entity.Entity) float64 {
	if l := LivingOf(e); l != nil {
		able := l.losses(&s.known)
		_, up := able.keeps(1)
		return up
	}
	switch x := e.Logic.(type) {
	case *Projectile:
		if x.Drag > 0 {
			return x.Drag
		}
		return x.flight.drag
	case *Cart:
		return flyDrag
	case *Bobber:
		return bobberDrag
	case *Item, *Orb:
		return float64(thingDrag)
	}
	if class := s.Types.Info(e.Type).Class; class == "PrimedTnt" || class == "FallingBlockEntity" {
		return float64(thingDrag)
	}
	return 1
}
