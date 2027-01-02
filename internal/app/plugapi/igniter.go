package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (a *API) igniterView(e *entity.Entity) any {
	if by := a.game.Entities.Igniter(e); by != nil {
		return idOf(by)
	}
	return nil
}

func (a *API) setIgniter(e *entity.Entity, v *nbt.Compound) bool {
	by, err := a.optional(number(v, theValue))
	return err == nil && entities.SetIgniter(e, by)
}

func (a *API) swaysView(e *entity.Entity) any {
	if dances, ok := a.game.Entities.ParrotDances(e); ok {
		return truth(dances)
	}
	return nil
}
