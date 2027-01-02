package plugapi

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// podiumView is where a dragon lands if a plugin has chosen that.
func podiumView(a *API, e *entity.Entity) any {
	if a.game.Encounters == nil {
		return nil
	}
	if at := a.game.Encounters.Podium(e); at != nil {
		return nbt.NewCompound().Put("x", at.X).Put("y", at.Y).Put("z", at.Z)
	}
	return nil
}

// setPodium takes an empty compound for the usual place.
func setPodium(a *API, e *entity.Entity, v *nbt.Compound) bool {
	if a.game.Encounters == nil {
		return false
	}
	if v.Len() == 0 {
		return a.game.Encounters.SetPodium(e, nil)
	}
	x, hasX := v.Float64("x")
	y, hasY := v.Float64("y")
	z, hasZ := v.Float64("z")
	return hasX && hasY && hasZ && finite(x) && finite(y) && finite(z) && a.game.Encounters.SetPodium(e, &geom.Vec3{X: x, Y: y, Z: z})
}

// limbsView is the two corners of each part of a dragon.
func limbsView(a *API, e *entity.Entity) any {
	if a.game.Encounters == nil {
		return nil
	}
	list := nbt.NewList(nbt.Double)
	for _, b := range a.game.Encounters.Limbs(e) {
		for _, x := range [...]float64{b.Min.X, b.Min.Y, b.Min.Z, b.Max.X, b.Max.Y, b.Max.Z} {
			list.Append(x)
		}
	}
	if list.Len() == 0 {
		return nil
	}
	return list
}
