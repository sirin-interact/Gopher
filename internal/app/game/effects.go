package game

import (
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// ailments is what plugins do with status effects.
type ailments struct{ *Game }

func (a ailments) Add(e *entity.Entity, x plugapi.Effect) bool {
	return a.entities.AddEffect(e, entities.Effect{ID: x.Type, Level: x.Amplifier, Ticks: x.Ticks, Flags: x.Flags}, entities.FromPlugin, nil)
}

func (a ailments) Remove(e *entity.Entity, id registry.ID) {
	a.entities.RemoveEffect(e, id, entities.FromPlugin)
}

func (a ailments) All(e *entity.Entity) []plugapi.Effect {
	l := entities.LivingOf(e)
	if l == nil {
		return nil
	}
	list := l.Effects()
	all := make([]plugapi.Effect, len(list))
	for i, x := range list {
		all[i] = plugapi.Effect{Type: x.ID, Ticks: x.Ticks, Amplifier: x.Level, Flags: x.Flags}
	}
	return all
}

// vitals is what commands do to the condition of beings.
type vitals struct{ *Game }

func (v vitals) Kill(e *entity.Entity) { v.entities.Kill(e) }

func (v vitals) AddEffect(e *entity.Entity, x cmds.Effect) bool {
	var flags uint8
	if x.Particles {
		flags = entities.Visible | entities.Icon
	}
	return v.entities.AddEffect(e, entities.Effect{ID: x.ID, Level: int32(x.Amplifier), Ticks: x.Ticks, Flags: flags}, entities.ByOrder, x.Source)
}

func (v vitals) RemoveEffect(e *entity.Entity, id registry.ID) bool {
	return v.entities.RemoveEffect(e, id, entities.ByOrder)
}
func (v vitals) ClearEffects(e *entity.Entity) bool {
	return v.entities.ClearEffects(e, entities.ByOrder)
}
func (v vitals) Instant(id registry.ID) bool { return v.entities.WorksAtOnce(id) }
