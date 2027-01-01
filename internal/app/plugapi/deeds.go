package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// none is the answer of a deed that did not happen or found nothing.
func none() any { return nbt.NewCompound() }

// EntityOrder lets an entity do something at once.
func (o ops) EntityOrder(id int32, what string, v any) (any, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return nil, err
	}
	do := entityDeeds[what]
	if do == nil {
		return nil, fmt.Errorf("%w: nobody can %q", ErrUnsupported, what)
	}
	answer, err := do(o.api, e, v)
	if answer == nil {
		answer = none()
	}
	return answer, err
}

// BlockOrder is EntityOrder for a block. Booleans come back as numbers.
func (o ops) BlockOrder(w int32, p geom.BlockPos, what string, v any) (any, error) {
	l, err := o.api.working(w, p)
	if err != nil {
		return nil, err
	}
	if what == "hums" && o.api.game.Encounters != nil {
		return o.api.game.Encounters.Hums(l, p), nil
	}
	answer, ok := o.api.game.Works.Order(l, p, what, asked(v))
	if !ok {
		return none(), nil
	}
	switch x := answer.(type) {
	case nil:
		return none(), nil
	case bool:
		return truth(x), nil
	}
	return answer, nil
}

// WorldFind looks for something around a place.
func (o ops) WorldFind(where Loc, what string, v any) (any, error) {
	look := searches[what]
	if look == nil {
		return nil, fmt.Errorf("%w: nobody can look for %q", ErrUnsupported, what)
	}
	l, at, _, err := o.api.place(where)
	if err != nil {
		return nil, err
	}
	c, _ := v.(*nbt.Compound)
	found, err := look(o.api, l, blockAt(at), c)
	if found == nil {
		found = none()
	}
	return found, err
}
