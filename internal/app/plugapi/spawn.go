package plugapi

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// mostUnborn is how many entities plugins may make without adding them to a world. The oldest ones are given up then.
const mostUnborn = 4096

// WorldMake creates an entity that is in no level yet.
func (o ops) WorldMake(where Loc, kind int32, data any) (int32, error) {
	e, err := o.api.make(where, kind, data)
	if err != nil {
		return nobody, err
	}
	if len(o.api.unborn) >= mostUnborn {
		o.api.abort(o.api.unborn[0])
	}
	o.api.unborn = append(o.api.unborn, e)
	return idOf(e), nil
}

func (a *API) make(where Loc, kind int32, data any) (*entity.Entity, error) {
	l, p, r, err := a.place(where)
	if err != nil {
		return nil, err
	}
	if kind < 0 || int(kind) >= len(a.data.Entities) {
		return nil, fmt.Errorf("%w: no entity type %d", ErrArgument, kind)
	}
	saved, _ := data.(*nbt.Compound)
	if saved = saved.Clone(); saved == nil {
		saved = nbt.NewCompound()
	}
	varied, _ := saved.Int32(fieldVaried)
	saved.Delete(fieldVaried)
	saved.Put("id", string(a.data.Entities[kind].Key)).Put("Pos", nbt.NewList(nbt.Double, p.X, p.Y, p.Z))
	saved.Put("Rotation", nbt.NewList(nbt.Float, r.Yaw, r.Pitch))
	a.sets(kind, r, saved)
	a.ornament(kind, entities.Place{Level: l, Pos: p}, saved)
	e, err := a.game.Entities.Load(a.named(saved))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArgument, err)
	}
	e.Dim = l.Dim.Key
	if varied != 0 {
		// The biome decides about some looks. Without the chunk there is none.
		if varied != variedInNewLand {
			if _, _, err := a.chunk(int32(l.Index), blockAt(p).Chunk()); err != nil {
				return nil, err
			}
		}
		a.game.Entities.Vary(e, l, entities.ByPlugin)
	}
	return e, nil
}

// sets gives something its first speed, as Paper does. Fireballs fly the way that the place looks.
func (a *API) sets(kind int32, look geom.Rot, saved *nbt.Compound) {
	if saved.Has("Motion") {
		return
	}
	var v geom.Vec3
	switch a.data.Entities[kind].Class {
	case "LargeFireball", "SmallFireball", "DragonFireball", "WitherSkull", "WindCharge", "BreezeWindCharge":
		v = look.Direction()
	case "PrimedTnt":
		sin, cos := math.Sincos(rand.Float64() * 2 * math.Pi)
		v = geom.Vec3{X: sin * 0.02, Y: 0.2, Z: cos * 0.02}
	case "ExperienceOrb":
		v = geom.Vec3{X: rand.Float64()*0.4 - 0.2, Y: rand.Float64() * 0.4, Z: rand.Float64()*0.4 - 0.2}
	default:
		return
	}
	saved.Put("Motion", nbt.NewList(nbt.Double, v.X, v.Y, v.Z))
}

// fieldVaried asks for a being like one that appears by itself.
const (
	fieldVaried     = "varied"
	variedInNewLand = 2
)

// LandTake ends an entity from WorldMake that is going to be part of a new chunk.
func (o ops) LandTake(id int32) (any, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(o.api.unborn, e) {
		return nil, fmt.Errorf("%w: entity %d is in a world already", ErrArgument, id)
	}
	saved := o.api.game.Entities.Save(e).Put("id", string(o.api.data.Entities[e.Type].Key))
	o.api.abort(e)
	return saved, nil
}

// WorldAdd puts an entity that was made before into its level. It reports false when another plugin refused.
func (o ops) WorldAdd(id int32, reason string) (bool, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return false, err
	}
	if !slices.Contains(o.api.unborn, e) || slices.Contains(o.api.arriving, e) {
		return false, fmt.Errorf("%w: the entity is in a world or on its way there", ErrState)
	}
	entities.Arrived(e, entities.Reason(reason))
	return o.api.add(e, func() bool { return o.api.spawning(e, reason) })
}

// WorldSpawn returns -1 when another plugin refused.
func (o ops) WorldSpawn(where Loc, kind int32, data any, reason string) (int32, error) {
	e, err := o.api.make(where, kind, data)
	if err != nil {
		return nobody, err
	}
	entities.Arrived(e, entities.Reason(reason))
	if ok, err := o.api.add(e, func() bool { return o.api.spawning(e, reason) }); !ok || err != nil {
		return nobody, err
	}
	return idOf(e), nil
}

const (
	belowEyes  = 0.1 // blocks, where things leave the hand
	usualSpeed = 1.5 // blocks per tick
)

// launchSpeeds are those of projectiles that do not fly at the usual speed.
var launchSpeeds = map[key.Key]float64{
	"minecraft:arrow": 3, "minecraft:spectral_arrow": 3, "minecraft:trident": 2.5, "minecraft:splash_potion": 0.5, "minecraft:lingering_potion": 0.5,
	"minecraft:experience_bottle": 0.7, "minecraft:firework_rocket": 0.5,
	"minecraft:fireball": 0.1, "minecraft:small_fireball": 0.1, "minecraft:wither_skull": 0.1, "minecraft:dragon_fireball": 0.1,
}

// EntityLaunch lets a being shoot or throw something. It returns -1 when another plugin refused.
func (o ops) EntityLaunch(id, kind int32, v geom.Vec3) (int32, error) {
	a := o.api
	e, err := a.being(id)
	if err != nil {
		return nobody, err
	}
	where := a.locOf(e)
	where.Y += float64(a.game.Entities.Eyes(e)) - belowEyes
	shot, err := a.make(where, kind, nbt.NewCompound().Put("Owner", e.UUID.Ints()))
	if err != nil {
		return nobody, err
	}
	if math.IsNaN(v.X) || math.IsNaN(v.Y) || math.IsNaN(v.Z) {
		speed := cmp.Or(launchSpeeds[a.data.Entities[kind].Key], usualSpeed)
		look := e.Body.Rot.Direction()
		v = geom.Vec3{X: look.X * speed, Y: look.Y * speed, Z: look.Z * speed}
	}
	if !finite(v.X, v.Y, v.Z) {
		return nobody, ErrArgument
	}
	a.game.Entities.SetVelocity(shot, v)
	a.game.Entities.SetShooter(shot, e)
	ok, err := a.add(shot, func() bool {
		return !a.bus.Wants(event.KindProjectileLaunch) || a.introducing(shot, func() bool {
			x := event.ProjectileLaunch{ID: idOf(shot), By: idOf(e)}
			a.bus.Fire(&x)
			return !x.Cancelled
		})
	})
	if !ok || err != nil {
		return nobody, err
	}
	return idOf(shot), nil
}

// EntityTarget makes a being hunt another one, or nobody. Beings that never hunt take no notice.
func (o ops) EntityTarget(id, target int32) error {
	e, err := o.api.being(id)
	if err != nil {
		return err
	}
	var victim *entity.Entity
	if target != nobody {
		if victim, err = o.api.being(target); err != nil {
			return err
		}
	}
	if x := o.api.game.Encounters; x == nil || !x.SetPrey(e, 0, victim) {
		o.api.game.Entities.SetTarget(e, victim, entities.AimByPlugin)
	}
	return nil
}

// add puts an entity into its level unless another plugin refuses or removes it. The chunk is loaded first, because an
// entity outside of the loaded chunks would neither move nor be saved.
func (a *API) add(e *entity.Entity, ask func() bool) (bool, error) {
	l := a.game.Entities.Level(e)
	if l == nil {
		return false, ErrGone
	}
	if _, _, err := a.chunk(int32(l.Index), blockAt(e.Body.Pos).Chunk()); err != nil {
		return false, err
	}
	if e.Removed != entity.Alive || !ask() || e.Removed != entity.Alive {
		return false, nil
	}
	a.unborn = remove(a.unborn, e)
	e.Stored = false
	if err := a.game.Entities.Enter(e, l); err != nil {
		a.abort(e)
		return false, fmt.Errorf("%w: %w", ErrState, err)
	}
	if entered := a.game.Entered; entered != nil {
		entered(l, e)
	}
	return true, nil
}

func (a *API) spawning(e *entity.Entity, reason string) bool {
	if it, ok := e.Logic.(*entities.Item); ok {
		return a.appearing(e, it.Stack)
	}
	if _, ok := e.Logic.(*entities.Bolt); ok {
		return a.flashing(e, entities.BoltByPlugin)
	}
	if !a.bus.Wants(event.KindCreatureSpawn) {
		return true
	}
	return a.introducing(e, func() bool {
		x := event.CreatureSpawn{Info: a.infoOf(e), Reason: reason}
		a.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (a *API) appearing(e *entity.Entity, st item.Stack) bool {
	if !a.bus.Wants(event.KindItemSpawn) {
		return true
	}
	return a.introducing(e, func() bool {
		x := event.ItemSpawn{ID: idOf(e), At: a.locOf(e), It: st}
		a.bus.Fire(&x)
		return !x.Cancelled
	})
}

// introducing makes an entity known that is about to appear, so that the handlers of an event can look at it. ask tells
// whether they accept it. Nobody appears in a world that one of them closes meanwhile, and they do not even hear of what
// comes after that, like the rest of the things in a broken chest.
func (a *API) introducing(e *entity.Entity, ask func() bool) bool {
	l := a.game.Entities.Level(e)
	if l != nil && !a.open(l) {
		a.abort(e)
		return false
	}
	a.arriving = append(a.arriving, e)
	ok := ask() && (l == nil || a.open(l))
	a.arriving = remove(a.arriving, e)
	if !ok {
		a.abort(e)
	} else {
		a.awaited = append(a.awaited, e)
	}
	return ok
}

// missAny gives up those who have not appeared in this tick although no plugin minded, because of what became of whoever brought them.
func (a *API) missAny() {
	for _, e := range a.awaited {
		if l := a.game.Entities.Level(e); e.Removed == entity.Alive && (l == nil || l.Ents.ByID(e.ID) != e) && !slices.Contains(a.unborn, e) {
			a.abort(e)
		}
	}
	clear(a.awaited)
	a.awaited = a.awaited[:0]
}

// abort gives up an entity that never got into a level.
func (a *API) abort(e *entity.Entity) {
	a.unborn, a.arriving = remove(a.unborn, e), remove(a.arriving, e)
	e.Removed = entity.Discarded
	a.goodbye(e)
}

// turnBack gives up whoever was on the way into a level that is closed now. Plugins still get to know in which world that was.
func (a *API) turnBack(l *tick.Level) {
	for _, e := range slices.Concat(a.unborn, a.arriving) {
		if a.game.Entities.Level(e) == l {
			a.abort(e)
		}
	}
}

// relocate moves an entity that is in no level yet. One that is about to appear stays in the level that expects it.
func (a *API) relocate(e *entity.Entity, to entities.Place) bool {
	if a.game.Entities.Level(e) != to.Level && slices.Contains(a.arriving, e) {
		return false
	}
	e.Dim = to.Level.Dim.Key
	a.game.Entities.Move(e, to)
	return true
}

func remove(list []*entity.Entity, e *entity.Entity) []*entity.Entity {
	return slices.DeleteFunc(list, func(o *entity.Entity) bool { return o == e })
}
