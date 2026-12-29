package command

import (
	"slices"
	"strconv"
	"strings"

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
	SlotEnder     = 200 // 27
	SlotVillager  = 300 // 8
	SlotSaddle    = 400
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

func slotsOf(d *registry.Data) *slotNames {
	n := &slotNames{lists: map[string][]int{}}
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
func ItemSlot(d *registry.Data) Type {
	return slotsOf(d).typed(Spec{Type: "minecraft:item_slot"}, false)
}

func ItemSlots(d *registry.Data) Type {
	spec := Spec{Type: "minecraft:item_slots"}
	if HasType(d, "slot_source") {
		spec = Spec{Type: "minecraft:slot_source", Registry: "minecraft:command_slot_source"}
	}
	return slotsOf(d).typed(spec, true)
}

func (n *slotNames) typed(spec Spec, many bool) Type {
	return simple{spec, func(r *Reader) (any, *Error) {
		start := r.pos
		name := r.while(notSpace)
		list, ok := n.lists[name]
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
