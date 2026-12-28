package plugapi

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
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
	e, err := o.api.entity(id)
	if err != nil {
		return false, err
	}
	if !slices.Contains(o.api.unborn, e) || slices.Contains(o.api.arriving, e) {
		return false, fmt.Errorf("%w: the entity is in a world or on its way there", ErrState)
	}
	return o.api.add(e, reason)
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

// add puts an entity into its level unless another plugin refuses or removes it. The chunk is loaded first, because an
// entity outside of the loaded chunks would neither move nor be saved.
func (a *API) add(e *entity.Entity, reason string) (bool, error) {
	l := a.game.Entities.Level(e)
	if l == nil {
		return false, ErrGone
	}
	if _, _, err := a.chunk(int32(l.Index), blockAt(e.Body.Pos).Chunk()); err != nil {
		return false, err
	}
	if e.Removed != entity.Alive || !a.spawning(e, reason) || e.Removed != entity.Alive {
		return false, nil
	}
	a.unborn = remove(a.unborn, e)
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
	if !a.known.kinds[e.Type].living || !a.bus.Wants(event.KindCreatureSpawn) {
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
// whether they accept it.
func (a *API) introducing(e *entity.Entity, ask func() bool) bool {
	a.arriving = append(a.arriving, e)
	ok := ask()
	a.arriving = remove(a.arriving, e)
	if !ok {
		a.abort(e)
	}
	return ok
}

// abort gives up an entity that never got into a level.
func (a *API) abort(e *entity.Entity) {
	a.unborn, a.arriving = remove(a.unborn, e), remove(a.arriving, e)
	e.Removed = entity.Discarded
	a.goodbye(e)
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
