package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	savedBag      = "Inventory"
	savedChested  = "ChestedHorse"
	savedStrength = "Strength"

	donkeySlots = 15
	llamaRows   = 3 // slots per point of strength
)

// bags are the slots of beings that keep what they pick up.
var bags = map[string]int{"Villager": 8, "WanderingTrader": 8, "Piglin": 8, "Pillager": 5, "Allay": 1}

// bagOf returns how many slots a being has besides its equipment, and where they are saved. A list without numbers has no empty places.
func (s *Entities) bagOf(e *entity.Entity) (slots int, key string, numbered bool) {
	info := s.Types.Info(e.Type)
	if n := bags[info.Class]; n > 0 {
		return n, savedBag, false
	}
	if chested, _ := e.Extra.Bool(savedChested); !chested || !info.Is("AbstractChestedHorse") {
		return 0, "", false
	}
	if info.Is("Llama") {
		return int(min(max(number(e.Extra, savedStrength, 0), 1), 5)) * llamaRows, savedItems, true
	}
	return donkeySlots, savedItems, true
}

// Saddled reports whether an animal has a place for a saddle and one for armor.
func (s *Entities) Saddled(kind registry.ID) bool {
	info := s.Types.Info(kind)
	return info.Is("AbstractHorse") || info.Is("AbstractNautilus")
}

// Bag returns what a being carries besides its equipment, or nil. It is read from the saved form when somebody asks for the first time.
func (s *Entities) Bag(e *entity.Entity) Hold {
	m, ok := e.Logic.(*Mob)
	if !ok || s.env.Stores == nil {
		return nil
	}
	n, key, numbered := s.bagOf(e)
	if m.bag != nil && m.bag.Len() == n {
		return m.bag
	}
	before := m.bag
	if m.bag = nil; n == 0 {
		return nil
	}
	m.bag = s.env.Stores.Hold(n)
	if before != nil {
		for i := range min(n, before.Len()) {
			m.bag.Set(i, before.Get(i))
		}
		before.Retire()
		return m.bag
	}
	m.bag.Read(s.packed(e.Extra, key, numbered))
	return m.bag
}

func (s *Entities) packed(c *nbt.Compound, key string, numbered bool) *nbt.List {
	list, _ := c.List(key)
	if numbered {
		return list
	}
	all := nbt.NewList(nbt.CompoundKind)
	for entry := range compounds(list) {
		all.Append(entry.Clone().Put("Slot", int8(all.Len())))
	}
	return all
}

// saveBag writes what a being carries if somebody has looked at it. Otherwise the file still says so.
func (m *Mob) saveBag(s *Entities, e *entity.Entity, c *nbt.Compound) {
	if s.packable(e) {
		c.PutBool(savedChested, s.chested(e))
	}
	if m.bag == nil {
		return
	}
	_, key, numbered := s.bagOf(e)
	if key == "" {
		c.Delete(savedItems)
		return
	}
	list := m.bag.Write()
	if !numbered {
		all := nbt.NewList(nbt.CompoundKind)
		for entry := range compounds(list) {
			entry = entry.Clone()
			entry.Delete("Slot")
			all.Append(entry)
		}
		list = all
	}
	note(c, key, list, list.Len() == 0)
}

// losesBag is for an animal without its chest. What was in it must not be there again with the next one.
func (m *Mob) losesBag(e *entity.Entity) {
	if e.Extra.Delete(savedItems); m.bag != nil {
		m.bag.Retire()
		m.bag = nil
	}
}

// keepBag lets a being whose state is replaced go on with the slots that others know.
func (m *Mob) keepBag(s *Entities, e *entity.Entity, was *Mob) {
	if was.bag == nil {
		return
	}
	if n, key, numbered := s.bagOf(e); n == was.bag.Len() {
		m.bag = was.bag
		m.bag.Read(s.packed(e.Extra, key, numbered))
	}
}

// emptied are the beings that leave what they carry when they die.
var emptied = []string{"Allay", "Piglin", "AbstractChestedHorse"}

// emptyBag calls f for every slot with something in it, or does nothing for a being that keeps what it has.
func (s *Entities) emptyBag(e *entity.Entity, f func(v Hold, slot int)) {
	info := s.Types.Info(e.Type)
	if !slices.ContainsFunc(emptied, info.Is) {
		return
	}
	v := s.Bag(e)
	if v == nil {
		return
	}
	for i := range v.Len() {
		if v.Get(i).Count > 0 {
			f(v, i)
		}
	}
}

// Harness puts a saddle or armor on an animal. It leaves both when it dies.
func (s *Entities) Harness(e *entity.Entity, gear uint8, st item.Stack) {
	m, ok := e.Logic.(*Mob)
	if !ok || gear >= gearSlots {
		return
	}
	SetDropChance(e, gear, alwaysDropped) // before anybody hears of it, who may kill
	s.wear(e, &m.Living, gear, st)
}

// SetDropChance changes how probable it is that a mob leaves a piece of its equipment when a player kills it. With more than 1
// it always does, and the piece is as good as it was.
func SetDropChance(e *entity.Entity, gear uint8, chance float32) {
	if e.Extra == nil || gear >= gearSlots {
		return
	}
	c, _ := e.Extra.Compound(savedChances)
	if c = c.Clone(); c == nil {
		c = nbt.NewCompound()
	}
	if c.Delete(gearNames[gear]); chance != usualDrop {
		c.Put(gearNames[gear], chance)
	}
	if e.Extra.Delete(savedChances); c.Len() > 0 {
		e.Extra.Put(savedChances, c)
	}
}

// DropChance is what SetDropChance has changed.
func DropChance(e *entity.Entity, gear uint8) float32 {
	c, _ := e.Extra.Compound(savedChances)
	return float32(decimal(c, gearNames[min(gear, gearSlots-1)], usualDrop))
}

const savedChances = "drop_chances"
