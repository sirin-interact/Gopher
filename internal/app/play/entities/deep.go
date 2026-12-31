package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// dread is how often shriekers have warned a player.
type dread struct {
	level int32
	since int32 // ticks after the last warning
	pause int32 // ticks in which nothing warns it again
}

const (
	savedDread  = "warden_spawn_tracker"
	mostDread   = 4
	dreadFades  = 12000 // ticks until a warning is forgotten
	dreadPause  = 200
	dreadReach  = 16.0 // blocks around a shrieker in which it warns players
	wardenReach = 24.0 // blocks from a warden in which no other one comes

	gloomReach = 40.0
	gloomTicks = 260
	replyReach = 10

	wardenTries = 20
	wardenSide  = 5
	wardenUp    = 6

	warden   key.Key = "minecraft:warden"
	darkness key.Key = "minecraft:darkness"
	agitated key.Key = "minecraft:entity.warden.agitated"

	ByWarden Dose = "WARDEN"
)

func (d *dread) turn() {
	if d.since++; d.since >= dreadFades {
		d.level, d.since = max(d.level-1, 0), 0
	}
	d.pause = max(d.pause-1, 0)
}

func (d *dread) load(c *nbt.Compound) {
	d.level, d.since, d.pause = min(max(number(c, "warning_level", 0), 0), mostDread), number(c, "ticks_since_last_warning", 0), number(c, "cooldown_ticks", 0)
}

func (d *dread) save() *nbt.Compound {
	return nbt.NewCompound().Put("warning_level", d.level).Put("ticks_since_last_warning", d.since).Put("cooldown_ticks", d.pause)
}

// Warn makes a shrieker warn a player and those around, and returns how often they have been by now. It fails while a warden is
// near, or the last warning was only just.
func (s *Entities) Warn(l *tick.Level, at geom.BlockPos, who *entity.Entity) (level int32, ok bool) {
	r, spot := s.rooms[l.Index], middle(at)
	p, isPlayer := s.playerOf(who)
	if !isPlayer || s.wardenNear(r, spot) {
		return 0, false
	}
	warned := []*Player{p}
	for _, o := range r.players {
		if o != p && alive(o.Entity) && !o.Dead() && o.Mode != Spectator && between(o.Body.Pos, spot) <= dreadReach*dreadReach {
			warned = append(warned, o)
		}
	}
	for _, o := range warned {
		if o.dread.pause > 0 {
			return 0, false
		}
		level = max(level, o.dread.level)
	}
	level = min(level+1, mostDread)
	for _, o := range warned {
		o.dread = dread{level: level, pause: dreadPause}
	}
	return level, true
}

func (s *Entities) wardenNear(r *room, at geom.Vec3) (near bool) {
	kind := s.Types.ID(warden)
	r.ents.InBox(entity.Grow(geom.AABB{Min: at, Max: at}, wardenReach, wardenReach, wardenReach), func(e *entity.Entity) bool {
		near = e.Type == kind
		return !near
	})
	return near
}

var replies = [mostDread]key.Key{
	"minecraft:entity.warden.nearby_close", "minecraft:entity.warden.nearby_closer", "minecraft:entity.warden.nearby_closest", "minecraft:entity.warden.listening_angry",
}

// Darken is what follows a warning: darkness, and a sound from the deep, or the warden itself after the last one.
func (s *Entities) Darken(l *tick.Level, at geom.BlockPos, level int32) {
	spot := middle(at)
	if level < mostDread || !s.raiseWarden(l, at) {
		away := func() float64 { return float64(s.rand.IntN(2*replyReach+1) - replyReach) }
		s.sound(l, plus(spot, geom.Vec3{X: away(), Y: away(), Z: away()}), replies[min(max(level, 1), mostDread)-1], sourceHostile, 5, 1)
	}
	effect := s.data.ID(effectTypes, darkness)
	if effect == registry.None {
		return
	}
	for _, p := range append([]*Player(nil), s.rooms[l.Index].players...) {
		if alive(p.Entity) && !p.Dead() && p.Mode != Spectator && p.Mode != Creative && between(p.Body.Pos, spot) <= gloomReach*gloomReach {
			s.AddEffect(p.Entity, Effect{ID: effect, Ticks: gloomTicks}, ByWarden, nil)
		}
	}
}

// raiseWarden lets a warden come out of the ground near a place.
func (s *Entities) raiseWarden(l *tick.Level, near geom.BlockPos) bool {
	kind := s.Types.ID(warden)
	if kind == registry.None || s.kinds[kind] == nil {
		return false
	}
	r := s.rooms[l.Index]
	size, _ := s.Types.Size(kind, s.known.standing, false)
	for range wardenTries {
		x, z := near.X+s.rand.Int32N(2*wardenSide+1)-wardenSide, near.Z+s.rand.Int32N(2*wardenSide+1)-wardenSide
		for y := near.Y + wardenUp; y >= near.Y-wardenUp; y-- {
			spot := middle(geom.BlockPos{X: x, Y: y, Z: z})
			below, ok := r.Blocks.Get(geom.BlockPos{X: x, Y: y - 1, Z: z})
			if !ok || s.data.States[below].Sturdy>>(3*uint(geom.Up))&1 == 0 || !r.space.Free(size.At(spot), entity.Stance{}) {
				continue
			}
			if s.wetAt(r.Blocks, spot) { // it calls from there, but does not come
				s.sound(l, spot, agitated, sourceHostile, 5, 1)
				break
			}
			e := s.Spawn(l, kind, spot, Naturally)
			if e != nil {
				s.play(e, agitated, 5, 1, true)
			}
			return e != nil
		}
	}
	return false
}

// PlayerBehind returns the player who is to blame for what an entity does, or 0.
func (s *Entities) PlayerBehind(e *entity.Entity) entity.ID {
	r := s.roomOf(e)
	if r == nil {
		return 0
	}
	var by *entity.Entity
	switch x := e.Logic.(type) {
	case *Player:
		return e.ID
	case *Projectile:
		by = s.shooterOf(e, x)
	case *Item:
		by = r.ents.ByUUID(x.Thrower)
	default: // who only rides along is not to blame
		if len(e.Riders) == 0 {
			break
		}
		if p, ok := s.playerOf(r.ents.ByID(e.Riders[0])); ok {
			if m, _ := x.(*Mob); s.reinsOf(p, e) != nil || m != nil && s.steeredBy(p, e, m) {
				by = p.Entity
			}
		}
	}
	if isPlayerEntity(by) {
		return by.ID
	}
	return 0
}

func isPlayerEntity(e *entity.Entity) bool { return e != nil && isPlayer(e) }
