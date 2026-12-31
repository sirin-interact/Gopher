package plugapi

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// Yielding shows plugins the items that somebody has got out of a block. They are in no level yet, and plugins may add ones that they
// have made themselves. It returns what is to drop.
func (a *API) Yielding(by *entity.Entity, was blocks.Place, items []*entity.Entity) []*entity.Entity {
	if !a.open(was.Level) { // another plugin has closed it since the block broke
		for _, e := range items {
			a.abort(e)
		}
		return nil
	}
	x := event.BlockDrops{P: idOf(by), W: int32(was.Level.Index), Block: was.Pos, S: was.State, Items: make([]int32, len(items))}
	for i, e := range items {
		x.Items[i] = idOf(e)
	}
	a.arriving = append(a.arriving, items...)
	a.bus.Fire(&x)
	a.arriving = slices.DeleteFunc(a.arriving, func(e *entity.Entity) bool { return slices.Contains(items, e) })
	var left []*entity.Entity
	if !x.Cancelled {
		for _, id := range x.Items {
			is := func(e *entity.Entity) bool { return int32(e.ID) == id }
			if i := slices.IndexFunc(items, is); i >= 0 && !slices.ContainsFunc(left, is) {
				left = append(left, items[i])
			} else if i := slices.IndexFunc(a.unborn, is); i >= 0 {
				if _, ok := a.unborn[i].Logic.(*entities.Item); ok {
					left = append(left, a.unborn[i])
					a.unborn = slices.Delete(a.unborn, i, i+1)
				}
			}
		}
	}
	for _, e := range items {
		if !slices.Contains(left, e) {
			a.abort(e)
		}
	}
	return left
}
