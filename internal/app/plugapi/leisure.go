package plugapi

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// aloneView is for how many ticks a being has done nothing. Players count from their last key, like those whom the server throws out for it.
func (a *API) aloneView(e *entity.Entity) any {
	if s := a.sessionOf(e); s != nil {
		return int32(min(s.Idle(), math.MaxInt32))
	}
	return ticksIn(entities.LeftAlone(e))
}

func (a *API) setAlone(e *entity.Entity, v *nbt.Compound) bool {
	n, ok := v.Int32(theValue)
	if s := a.sessionOf(e); ok && s != nil {
		s.Rest(uint32(max(n, 0)))
		return true
	}
	return ok && entities.SetLeftAlone(e, n)
}

// headingView is where a mob wants to go: ahead, to its left and up, each from -1 to 1.
func headingView(_ *API, e *entity.Entity) any {
	ahead, left, up, ok := entities.Heading(e)
	if !ok {
		return nil
	}
	return nbt.NewCompound().Put("ahead", ahead).Put("left", left).Put("up", up)
}

func hurtView(_ *API, e *entity.Entity) any {
	if l := entities.LivingOf(e); l != nil {
		return l.HurtFrom
	}
	return nil
}

func setHurt(_ *API, e *entity.Entity, v *nbt.Compound) bool {
	yaw, ok := v.Float64(theValue)
	l := entities.LivingOf(e)
	if ok = ok && finite(yaw) && l != nil; ok {
		l.HurtFrom = float32(yaw)
	}
	return ok
}
