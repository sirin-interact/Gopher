package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

const zombieDread = 8.0

type scare struct {
	class string
	reach float64
}

// villagerScares are the monsters besides zombies that villagers run from, and from how many blocks.
var villagerScares = [...]scare{{"Pillager", 15}, {"Evoker", 12}, {"Illusioner", 12}, {"Ravager", 12}, {"Vindicator", 10}, {"Zoglin", 10}, {"Vex", 8}}

// fears is what a villager runs from.
type fears struct{}

// fearing lets villagers run from monsters and from what has hurt them.
func fearing() villagerPart {
	goals := []goal{shuns(1, "Zombie", zombieDread, 0.5, 0.6)}
	for _, w := range villagerScares {
		goals = append(goals, farmRarely(10, shuns(1, w.class, w.reach, 0.5, 0.6)))
	}
	return villagerPart{goals: append(goals, panics(1, 0.75))}
}

// panicking reports whether a villager has just been hurt or is afraid of a monster.
func (t *thought) panicking() bool { return t.e.Age < t.m.scared || t.dreads() }

// dreads reports whether a villager sees a monster that is close enough to be afraid of.
func (t *thought) dreads() bool {
	sees := func(class string, reach float64) bool {
		return t.closestOf(t.w.s.classes[class], reach, reach, func(o *entity.Entity, m *Mob) bool {
			return !contains(t.w.s.classes["ZombifiedPiglin"], o.Type) && !m.harmless() && between(o.Body.Pos, t.b.Pos) <= reach*reach && t.sees(o)
		}) != nil
	}
	return sees("Zombie", zombieDread) || slices.ContainsFunc(villagerScares[:], func(x scare) bool { return sees(x.class, x.reach) })
}
