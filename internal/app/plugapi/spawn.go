package plugapi

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/entity"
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
	saved.Put("id", string(a.data.Entities[kind].Key)).Put("Pos", nbt.NewList(nbt.Double, p.X, p.Y, p.Z))
	saved.Put("Rotation", nbt.NewList(nbt.Float, r.Yaw, r.Pitch))
	e, err := a.game.Entities.Load(saved)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArgument, err)
	}
	e.Dim = l.Dim.Key
	return e, nil
}

// WorldAdd puts an entity that was made before into its level. It reports false when another plugin refused.
func (o ops) WorldAdd(id int32, reason string) (bool, error) {
	i := slices.IndexFunc(o.api.unborn, func(e *entity.Entity) bool { return e.ID == entity.ID(id) })
	if i < 0 {
		if _, err := o.api.entity(id); err != nil {
			return false, err
		}
		return false, fmt.Errorf("%w: the entity is in a world already", ErrState)
	}
	return o.api.add(o.api.unborn[i], reason)
}

// WorldSpawn returns -1 when another plugin refused.
func (o ops) WorldSpawn(where Loc, kind int32, data any, reason string) (int32, error) {
	e, err := o.api.make(where, kind, data)
	if err != nil {
		return nobody, err
	}
	if ok, err := o.api.add(e, reason); !ok || err != nil {
		return nobody, err
	}
	return idOf(e), nil
}

// add puts an entity into its level unless another plugin refuses.
func (a *API) add(e *entity.Entity, reason string) (bool, error) {
	if !a.spawning(e, reason) {
		a.abort(e)
		return false, nil
	}
	a.unborn = remove(a.unborn, e)
	l := a.game.Entities.Level(e)
	if l == nil {
		return false, ErrGone
	}
	if err := a.game.Entities.Enter(e, l); err != nil {
		return false, fmt.Errorf("%w: %w", ErrState, err)
	}
	return true, nil
}

func (a *API) spawning(e *entity.Entity, reason string) (ok bool) {
	if !a.known.kinds[e.Type].living || !a.bus.Wants(event.KindCreatureSpawn) {
		return true
	}
	a.introducing(e, func() {
		x := event.CreatureSpawn{Info: a.infoOf(e), Reason: reason}
		a.bus.Fire(&x)
		ok = !x.Cancelled
	})
	return ok
}

// introducing makes an entity known that is about to appear, so that the handlers of an event can look at it.
func (a *API) introducing(e *entity.Entity, f func()) {
	if slices.Contains(a.unborn, e) {
		f()
		return
	}
	a.unborn = append(a.unborn, e)
	f()
	a.unborn = remove(a.unborn, e)
}

// abort gives up an entity that never got into a level.
func (a *API) abort(e *entity.Entity) {
	a.unborn = remove(a.unborn, e)
	e.Removed = entity.Discarded
	a.goodbye(e)
}

func remove(list []*entity.Entity, e *entity.Entity) []*entity.Entity {
	return slices.DeleteFunc(list, func(o *entity.Entity) bool { return o == e })
}
