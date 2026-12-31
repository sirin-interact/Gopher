package command

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Numbers of the slots that only some holders have. Those of containers and of the bag of a player start at 0.
const (
	SlotMainHand  = 98
	SlotOffHand   = 99
	SlotFeet      = 100
	SlotLegs      = 101
	SlotChest     = 102
	SlotHead      = 103
	SlotBody      = 105
	SlotSaddle    = 106
	SlotEnder     = 200 // 27
	SlotVillager  = 300 // 8
	SlotCarried   = 499 // the chest of a donkey, or what a player has at the cursor
	SlotHorse     = 500 // 15 in the chest of a donkey, or 4 where a player crafts
	mostContainer = 54
)

// Slots are places for items that one name stands for.
type Slots struct {
	Name string
	List []int
}

type slotNames struct {
	names []string // in the order they are suggested
	lists map[string][]int
	late  bool // failures point behind the name
}

func (n *slotNames) add(name string, list ...int) {
	n.names = append(n.names, name)
	n.lists[name] = list
}

func (n *slotNames) group(name string, first, count int) {
	all := make([]int, count)
	for i := range all {
		all[i] = first + i
		n.add(name+"."+strconv.Itoa(i), first+i)
	}
	n.add(name+".*", all...)
}

// movedVillagers is the first protocol where the slots of villagers have the name of all mobs with an inventory.
const movedVillagers = 775

const documentedSlots = 777 // the first protocol where a document can say which slots

func slotsOf(d *registry.Data) *slotNames {
	n := &slotNames{lists: map[string][]int{}, late: d.Version.Protocol < documentedSlots}
	villager := "mob.inventory"
	if d.Version.Protocol < movedVillagers {
		villager = "villager"
	}
	n.add("contents", 0)
	n.group("container", 0, mostContainer)
	n.group("hotbar", 0, 9)
	n.group("inventory", 9, 27)
	n.group("enderchest", SlotEnder, 27)
	n.group(villager, SlotVillager, 8)
	n.group("horse", SlotHorse, 15)
	n.add("weapon", SlotMainHand)
	n.add("weapon.mainhand", SlotMainHand)
	n.add("weapon.offhand", SlotOffHand)
	n.add("weapon.*", SlotMainHand, SlotOffHand)
	n.add("armor.head", SlotHead)
	n.add("armor.chest", SlotChest)
	n.add("armor.legs", SlotLegs)
	n.add("armor.feet", SlotFeet)
	n.add("armor.body", SlotBody)
	n.add("armor.*", SlotHead, SlotChest, SlotLegs, SlotFeet, SlotBody)
	n.add("saddle", SlotSaddle)
	n.add("horse.chest", SlotCarried)
	n.add("player.cursor", SlotCarried)
	n.group("player.crafting", SlotHorse, 4)
	return n
}

// SlotsNamed returns the numbers of the slots that a name such as armor.* stands for.
func SlotsNamed(d *registry.Data, name string) ([]int, bool) {
	list, ok := slotsOf(d).lists[name]
	return list, ok
}

// ItemSlot accepts the name of one slot, ItemSlots also those that stand for several. The value is a Slots.
func ItemSlot(d *registry.Data) Type  { return slotsOf(d).typed("minecraft:item_slot", false) }
func ItemSlots(d *registry.Data) Type { return slotsOf(d).typed("minecraft:item_slots", true) }

// SlotSources is ItemSlots for versions where a document can say which slots.
func SlotSources(d *registry.Data, source Document) Type {
	n, document := slotsOf(d), Documents(source)
	return asking{simple{document.Spec(), func(r *Reader) (any, *Error) {
		start := r.pos
		if name := r.while(notSpace); n.lists[name] != nil {
			return Slots{name, n.lists[name]}, nil
		}
		r.pos = start
		return document.parse(r, nil)
	}, func(c *Completion) {
		c.Words(n.names...)
		document.suggest(c)
	}}}
}

func (n *slotNames) typed(name key.Key, many bool) Type {
	return simple{Spec{Type: name}, func(r *Reader) (any, *Error) {
		start := r.pos
		name := r.while(notSpace)
		list, ok := n.lists[name]
		if n.late {
			start = r.pos
		}
		switch {
		case !ok:
			return nil, r.failAt(start, "slot.unknown", name)
		case len(list) > 1 && !many:
			return nil, r.failAt(start, "slot.only_single_allowed", name)
		}
		return Slots{name, list}, nil
	}, func(c *Completion) {
		names := n.names
		if !many {
			names = slices.DeleteFunc(slices.Clone(names), func(s string) bool { return strings.HasSuffix(s, "*") })
		}
		c.Words(names...)
	}}
}
