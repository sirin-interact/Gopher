package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	lavaCushion = 0.5  // share of a fall that lava lets count
	fallAllowed = 1e-6 // rounding that never hurts
	spikeExtra  = 2.5  // blocks a fall on a spike counts more
	spikeDamage = 2
	bigFall     = 4 // damage of falls with the loud sound

	dustWhole = 779 // first protocol in which the last move of a fall counts for the dust
	dustLeast = 30  // bits of the ground that fly up after a long fall
	dustMore  = 10  // for each block that is more than one bears
	dustMost  = 375
	dustSpeed = 0.15

	countedFall = 2 // blocks from which on a fall is one for the statistics

	glideDrop  = 0.5 // blocks per tick, a flight that sinks more slowly is no fall
	glideCount = 1   // blocks that it counts all the same

	EveryBlast = 776 // first protocol in which any explosion counts, and until the next fall is over instead of for a while
	windOnly   = 775 // the protocol in which only a wind charge counts
	blastLasts = 40  // ticks after which a player on the ground forgets it before that, and that the wind breaks no fall any more
)

// BlownBy remembers an explosion that has reached a player.
func (s *Entities) BlownBy(p *Player, by *entity.Entity) {
	p.Blown = nil
	now, wind := s.data.Version.Protocol, by != nil && s.Types.Info(by.Type).Key == "minecraft:wind_charge"
	if now >= EveryBlast || by != nil && (now != windOnly || wind) {
		p.Blown = &Blown{At: p.Body.Pos, By: by, Amid: p.Fallen > 0, age: p.Age}
	}
	switch {
	case wind:
		p.cushion = &cushion{height: p.Body.Pos.Y, until: p.Age + blastLasts}
	case now < windOnly:
		p.cushion = nil
	case p.cushion != nil && by == nil: // as after a wind burst
		p.cushion.until = 0
	}
}

// cushion is what breaks a fall: only what is below height counts.
type cushion struct {
	height float64
	until  int32 // age of the player from which on it goes with the next touch of the ground
}

// spent reports whether something that broke a fall down to depth blocks below it does so no more.
func (s *Entities) spent(p *Player, depth float64) bool {
	return p.Fallen > 0 && (depth <= 0 || depth >= p.Value(s.known.safeFall)+1)
}

// fades reports whether a player forgets an explosion while it is on the ground.
func (s *Entities) fades(p *Player) bool {
	return p.Blown != nil && s.data.Version.Protocol < EveryBlast
}

// fall follows a being that has moved by d, and hurts it when it lands.
func (s *Entities) fall(r *room, e *entity.Entity, l *Living, d geom.Vec3) {
	l.felt = -1
	if p, ok := e.Logic.(*Player); ok && (p.Mode == Spectator || p.Abilities.Flying) {
		l.Fallen, l.clung = 0, cling{}
		return
	}
	if len(l.ailments) > 0 && (l.Effect(s.known.softFall) > 0 || l.Effect(s.known.lift) > 0) {
		l.Fallen = 0
		if s.clutches(r.Blocks, l, e.Body.Pos, l.fluids.Water > 0); e.Body.OnGround {
			l.clung = cling{}
		}
		return
	}
	wet := l.fluids.Water > 0
	if d.Y < 0 {
		from := geom.Vec3{X: e.Body.Pos.X - d.X, Y: e.Body.Pos.Y - d.Y, Z: e.Body.Pos.Z - d.Z}
		f := s.feel(r.space, newWay(e.Body.Size, from, e.Body.Pos, d), l.Fallen)
		if f.caught {
			l.Fallen = 0
		}
		l.Fallen -= d.Y
		wet = wet || f.wet
	}
	s.clutches(r.Blocks, l, e.Body.Pos, wet)
	if wet {
		l.Fallen = 0
	} else if l.fluids.Lava > 0 {
		l.Fallen *= lavaCushion
	}
	dust := int32(0) // of a fall that something has broken
	if p, ok := e.Logic.(*Player); ok && e.Body.OnGround {
		if b := p.Blown; s.fades(p) {
			if p.Age-b.age >= blastLasts || s.spent(p, b.At.Y-e.Body.Pos.Y) {
				p.Blown = nil
			}
		}
		if c := p.cushion; c != nil {
			depth := c.height - e.Body.Pos.Y
			if p.Age >= c.until || s.spent(p, depth) {
				p.cushion = nil
			}
			if depth = max(depth, 0); depth < l.Fallen {
				if !p.floats() {
					dust = s.dustOf(l, l.Fallen+d.Y)
				}
				l.Fallen = depth
			}
		}
	}
	if dust > 0 {
		s.raiseDust(e, dust)
	}
	if e.Body.OnGround && l.Fallen > 0 {
		l.charms.again()
	}
	if e.Body.OnGround && l.Fallen > 0 && s.feelsFall(e, l) {
		s.land(r, e, &e.Body, l, d, dust == 0)
	}
	if e.Body.OnGround || d.Y > 0 {
		l.Fallen = 0
	}
	if e.Body.OnGround {
		l.clung = cling{}
	}
}

// floats reports whether no fall hurts a player because it may fly.
func (p *Player) floats() bool { return p.Abilities.MayFly && p.FlightFall != FlightFallHurts }

// land hurts a being that has come to the ground on the way d, with its own body or that of what it rides.
func (s *Entities) land(r *room, e *entity.Entity, body *entity.Body, l *Living, d geom.Vec3, dusty bool) {
	if p, ok := e.Logic.(*Player); ok && p.floats() {
		return
	}
	if l.Fallen >= countedFall {
		s.env.Count.Add(e, feat.Custom, "minecraft:fall_one_cm", int64(math.Round(min(l.Fallen, math.MaxInt32)*100)))
	}
	_, player := e.Logic.(*Player)
	if player && dusty {
		s.raiseDust(e, s.dustOf(l, l.Fallen+d.Y))
	}
	damage, points, on := s.impact(r.space, e, body, l, d)
	if points <= 0 {
		return
	}
	if player {
		s.thump(e, points)
	}
	if s.jolts(r, e, body, l.Fallen); s.in(r, e) {
		s.Hurt(e, s.ends(damage, on), points)
	}
}

// jolts lets those who sit on somebody whom a fall hurts feel it as well, each as if it had fallen itself.
func (s *Entities) jolts(r *room, e *entity.Entity, body *entity.Body, deep float64) {
	for _, id := range slices.Clone(e.Riders) {
		o := r.ents.ByID(id)
		l := LivingOf(o)
		if l == nil || !s.in(r, o) || o.Vehicle != e.ID {
			continue
		}
		if p, ok := o.Logic.(*Player); ok && p.floats() {
			continue
		}
		l.Fallen = deep
		damage, points, on := s.impact(r.space, o, body, l, geom.Vec3{Y: -deep})
		if l.Fallen = 0; points <= 0 {
			continue
		}
		if s.jolts(r, o, body, deep); s.in(r, o) {
			s.Hurt(o, s.ends(damage, on), points)
		}
	}
}

// ends is what hurts somebody who falls onto a block. Plugins hear of the block only when it has a spike.
func (s *Entities) ends(damage key.Key, on geom.BlockPos) Source {
	if damage == stalagmite {
		return s.Damage(damage).touching(on)
	}
	return s.Damage(damage)
}

// impact returns the damage that a being takes when it comes to the ground on the way d, and the block there. Workers use it too.
func (s *Entities) impact(sp *entity.Space, e *entity.Entity, body *entity.Body, l *Living, d geom.Vec3) (damage key.Key, points float32, on geom.BlockPos) {
	if s.data.Tagged(entityTypes, "minecraft:fall_damage_immune", e.Type) {
		return "", 0, on
	}
	on, state := sp.Below(body, d, s.feet(e, l))
	b := s.data.BlockOf(state)
	depth, share, damage := l.Fallen*(1-float64(b.FallReduction)), float64(b.FallDamage), Fall
	switch b.Class {
	case "PowderSnowBlock":
		return "", 0, on
	case "PointedDripstoneBlock", "IcicleBlock":
		// The table has what the tip of a spike does to a fall of ten blocks.
		depth, share = l.Fallen, 1
		if s.isSpike(b, state) {
			depth, share, damage = depth+spikeExtra, spikeDamage, stalagmite
		}
	}
	power := math.Floor((depth + fallAllowed - l.Value(s.known.safeFall)) * share * l.Value(s.known.fallDamage))
	if !(power > 0) {
		return "", 0, on
	}
	return damage, float32(power), on
}

// glide keeps a flight from counting as a fall and ends it where nobody can glide. It wears off the wings.
func (s *Entities) glide(p *Player) {
	if !p.Flag(s.known.flags, flagGliding) {
		p.glided, p.flew = 0, geom.Vec3{}
		return
	}
	if p.glided++; p.glided%perSecond == 0 {
		var worn [gearSlots]uint8
		n := 0
		for gear := Feet; gear < gearSlots; gear++ {
			if s.wings(p.equipment(gear)) {
				worn[n] = gear
				n++
			}
		}
		if n > 0 {
			gear := worn[s.rand.IntN(n)]
			s.wearSlot(p, inventorySlots[gear], gear, p.equipment(gear), 1)
		}
	}
	if p.went.Y > -glideDrop {
		p.Fallen = min(p.Fallen, glideCount)
	}
	if at := s.climbable(s.roomOf(p.Entity).Blocks, blockAt(p.Body.Pos)); at != nil && !at.airy || !s.canGlide(p) {
		s.SetGliding(p, false)
	}
}

func (s *Entities) canGlide(p *Player) bool {
	if p.Body.OnGround || p.Vehicle != 0 || p.Abilities.Flying {
		return false
	}
	return slices.ContainsFunc(p.Gear[Feet:], s.wings)
}

// wings reports whether an item carries somebody who wears it. The last use of one is not for flying.
func (s *Entities) wings(st item.Stack) bool {
	return s.carries(st, gliderComponent) && (!s.env.Items.Damageable(st) || s.env.Items.Damage(st) < s.env.Items.MaxDamage(st)-1)
}

const (
	crashShare = 10 // damage for each block per tick that a wall takes away
	crashSpare = 3
	crashGap   = 0.05 // blocks between somebody and the wall that stops it
)

// crash hurts somebody whose flight ends at a wall. d is its last move.
func (s *Entities) crash(r *room, p *Player, d geom.Vec3) {
	was := p.flew
	if p.flew = (geom.Vec3{X: d.X, Z: d.Z}); !p.Flag(s.known.flags, flagGliding) {
		return
	}
	points := (math.Hypot(was.X, was.Z)-math.Hypot(d.X, d.Z))*crashShare - crashSpare
	if points <= 0 {
		return
	}
	box := entity.Grow(p.Body.Box(), -boxMargin, -boxMargin, -boxMargin)
	hits := func(gap geom.Vec3) bool {
		return gap != (geom.Vec3{}) && !r.space.Free(geom.AABB{Min: plus(box.Min, gap), Max: plus(box.Max, gap)}, entity.Stance{})
	}
	if !hits(geom.Vec3{X: sign(was.X) * crashGap}) && !hits(geom.Vec3{Z: sign(was.Z) * crashGap}) {
		return
	}
	s.thump(p.Entity, float32(points))
	s.Hurt(p.Entity, s.Damage(intoWall), float32(points))
}

// thump is the sound of somebody that falls or flies against something.
func (s *Entities) thump(e *entity.Entity, points float32) {
	size := ".small_fall"
	if points > bigFall {
		size = ".big_fall"
	}
	s.play(e, "minecraft:entity."+s.kin(e)+key.Key(size), 1, 1, false)
}

// kin is by which name the sounds go that many beings share.
func (s *Entities) kin(e *entity.Entity) key.Key {
	switch info := s.Types.Info(e.Type); {
	case isPlayer(e):
		return "player"
	case info.Is("Monster"):
		return "hostile"
	}
	return "generic"
}

// thuds is what is heard and seen of a mob that hurts itself in a fall.
func (s *Entities) thuds(e *entity.Entity, dust int32, points float32) {
	s.raiseDust(e, dust)
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil {
		points -= m.kind.soft
	}
	if points <= 0 {
		return
	}
	if !s.Types.Info(e.Type).Is("AbstractHorse") {
		s.thump(e, points)
	}
	if own := s.soundOf(s.floorOf(e)); own != nil && own.Fall != registry.None {
		s.play(e, s.data.Reg[sounds].Key(own.Fall), own.Volume*0.5, own.Pitch*0.75, false)
	}
}

// dustOf is how many bits of the ground fly up under one who lands. before is how far it had fallen until its last move, which old
// versions leave out.
func (s *Entities) dustOf(l *Living, before float64) int32 {
	fallen := l.Fallen
	if s.data.Version.Protocol < dustWhole {
		fallen = before
	}
	blocks := math.Floor(fallen - l.Value(s.known.safeFall) + fallAllowed)
	if blocks < 1 {
		return 0
	}
	return int32(min(dustLeast+dustMore*blocks, dustMost))
}

func raisesDust(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.raiseDust(e, int32(d.n)) }

func (s *Entities) raiseDust(e *entity.Entity, n int32) {
	r := s.roomOf(e)
	ground := s.floorOf(e)
	if kind := s.data.ID("minecraft:particle_type", "minecraft:block"); n > 0 && kind != registry.None && s.data.States[ground].Flags&registry.Air == 0 {
		s.env.Audience.Near(r.Level, e.Body.Pos, particleReach, nil, &out.Particles{Type: kind, Options: ground, At: e.Body.Pos, Speed: dustSpeed, Count: n})
	}
}

func (s *Entities) isSpike(b *registry.Block, state registry.State) bool {
	way, _ := b.Value(state, "vertical_direction")
	thickness, _ := b.Value(state, "thickness")
	return way == "up" && thickness == "tip"
}
