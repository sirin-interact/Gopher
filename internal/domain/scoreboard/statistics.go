package scoreboard

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const statisticTypes = "minecraft:stat_type"

// Counted names the registry whose entries a type of statistic counts.
func Counted(kind key.Key) key.Key {
	switch kind {
	case "minecraft:custom":
		return "minecraft:custom_stat"
	case "minecraft:mined":
		return "minecraft:block"
	case "minecraft:killed", "minecraft:killed_by":
		return "minecraft:entity_type"
	}
	return "minecraft:item"
}

// StatisticOf returns the numbers of a statistic and of its type. ok is false for one that the version does not have.
func StatisticOf(d *registry.Data, kind, name key.Key) (typeID, entry registry.ID, ok bool) {
	typeID, entry = d.ID(statisticTypes, kind), d.ID(Counted(kind), name)
	return typeID, entry, typeID != registry.None && entry != registry.None
}

// Known reads the name of a criterion that the version has.
func Known(d *registry.Data, s string) (c Criterion, ok bool) {
	c, ok = ParseCriterion(s)
	if ok && c.Kind != "" {
		_, _, ok = StatisticOf(d, c.Kind, c.Name)
	}
	return c, ok
}

// Names lists every criterion of the version.
func Names(d *registry.Data) (names []string) {
	for _, k := range simple {
		names = append(names, string(k))
	}
	types := d.Reg[statisticTypes]
	if types == nil {
		return names
	}
	for _, kind := range types.Keys {
		r := d.Reg[Counted(kind)]
		if r == nil {
			continue
		}
		names = slices.Grow(names, len(r.Keys))
		for _, name := range r.Keys {
			names = append(names, Criterion{kind, name}.String())
		}
	}
	return names
}
