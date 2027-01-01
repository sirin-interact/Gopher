package entities

import (
	"encoding/binary"
	"iter"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Places for equipment, in the order of out.EquipmentSlot.
const (
	MainHand uint8 = iota
	OffHand
	Feet
	Legs
	Chest
	Head
	BodyArmor
	Saddle
	gearSlots
)

var gearNames = [gearSlots]string{"mainhand", "offhand", "feet", "legs", "chest", "head", "body", "saddle"}

// slotGroups are the places a modifier can be meant for, in wire order.
var slotGroups = [...]struct {
	name  string
	slots uint16
}{
	{"any", 1<<gearSlots - 1},
	{"mainhand", 1 << MainHand},
	{"offhand", 1 << OffHand},
	{"hand", 1<<MainHand | 1<<OffHand},
	{"feet", 1 << Feet},
	{"legs", 1 << Legs},
	{"chest", 1 << Chest},
	{"head", 1 << Head},
	{"armor", 1<<Feet | 1<<Legs | 1<<Chest | 1<<Head | 1<<BodyArmor},
	{"body", 1 << BodyArmor},
	{"saddle", 1 << Saddle},
}

const (
	modifiersComponent = "minecraft:attribute_modifiers"
	resistantComponent = "minecraft:damage_resistant"
	gliderComponent    = "minecraft:glider"
)

// readGear decodes the attribute modifiers that items have without any changes.
func (s *Entities) readGear() {
	t := s.data.ID(components, modifiersComponent)
	s.gear = make([][]modifier, len(s.data.Items))
	for i := range s.data.Items {
		for _, c := range s.data.Items[i].Components {
			if c.Type == t && t != registry.None {
				s.gear[i] = s.wireModifiers(c.Wire)
			}
		}
	}
}

// wire reads the network form of a component and turns every fault into failed.
type wire struct {
	b      []byte
	failed bool
}

func (w *wire) take(n int) []byte {
	if n < 0 || n > len(w.b) {
		w.b, w.failed = nil, true
		return nil
	}
	b := w.b[:n]
	w.b = w.b[n:]
	return b
}

func (w *wire) varInt() int32 {
	v, n := binary.Uvarint(w.b)
	if n <= 0 || n > 5 {
		w.take(-1)
		return 0
	}
	w.take(n)
	return int32(uint32(v))
}

func (w *wire) double() float64 {
	if b := w.take(8); b != nil {
		return math.Float64frombits(binary.BigEndian.Uint64(b))
	}
	return 0
}

func (w *wire) text() string { return string(w.take(int(w.varInt()))) }

const plainDisplay = 1 // displays up to this one have no content

func (s *Entities) wireModifiers(b []byte) []modifier {
	w := wire{b: b}
	var list []modifier
	for n := w.varInt(); n > 0 && !w.failed; n-- {
		m := modifier{id: registry.ID(w.varInt())}
		m.Key, m.Amount, m.Op = key.Key(w.text()), w.double(), uint8(w.varInt())
		group, display := w.varInt(), w.varInt()
		if w.failed || m.id < 0 || int(m.id) >= len(s.data.Attributes) || m.Op > addTotal || group < 0 || int(group) >= len(slotGroups) {
			break
		}
		m.slots = slotGroups[group].slots
		list = append(list, m)
		if display > plainDisplay {
			break
		}
	}
	return list
}

func (s *Entities) savedModifiers(data any) []modifier {
	l, _ := data.(*nbt.List)
	var list []modifier
	for c := range compounds(l) {
		o, ok := readModifier(c)
		name, _ := c.String("type")
		id := s.data.ID(attributes, key.Full(name))
		group, given := c.String("slot")
		if !given {
			group = slotGroups[0].name
		}
		for _, g := range slotGroups {
			if ok && g.name == group && id != registry.None && int(id) < len(s.data.Attributes) {
				list = append(list, modifier{Modifier: o, id: id, slots: g.slots})
			}
		}
	}
	return list
}

// component returns the changed data of a component. plain is true when the item has it as it was made.
func (s *Entities) component(st item.Stack, name key.Key) (data any, plain bool) {
	return changed(st, s.data.ID(components, name))
}

func changed(st item.Stack, t registry.ID) (data any, plain bool) {
	if t == registry.None {
		return nil, false
	}
	if st.Patch != nil {
		for i := range st.Patch.Set {
			if st.Patch.Set[i].Type == t {
				return st.Patch.Set[i].Data, false
			}
		}
		if slices.Contains(st.Patch.Removed, t) {
			return nil, false
		}
	}
	return nil, true
}

// carries reports whether a stack has a component.
func (s *Entities) carries(st item.Stack, name key.Key) bool {
	if st.Count <= 0 || st.Item < 0 || int(st.Item) >= len(s.data.Items) {
		return false
	}
	t := s.data.ID(components, name)
	data, plain := changed(st, t)
	if !plain {
		return data != nil
	}
	return slices.ContainsFunc(s.data.Items[st.Item].Components, func(c registry.Component) bool { return c.Type == t })
}

func (s *Entities) modifiersOf(st item.Stack) []modifier {
	if st.Count <= 0 || st.Item < 0 || int(st.Item) >= len(s.gear) {
		return nil
	}
	data, plain := s.component(st, modifiersComponent)
	if plain {
		return s.gear[st.Item]
	}
	return s.savedModifiers(data)
}

// resists reports whether a damage type cannot destroy an item.
func (s *Entities) resists(st item.Stack, damage registry.ID) bool {
	if st.Count <= 0 || st.Item < 0 || int(st.Item) >= len(s.data.Items) {
		return false
	}
	t := s.data.ID(components, resistantComponent)
	data, plain := changed(st, t)
	if !plain {
		c, _ := data.(*nbt.Compound)
		name, _ := c.String("types")
		return s.oneOf(name, damage)
	}
	for _, c := range s.data.Items[st.Item].Components {
		if c.Type == t {
			return s.wireSetHas(c.Wire, damage)
		}
	}
	return false
}

func (s *Entities) oneOf(name string, damage registry.ID) bool {
	if tag, ok := strings.CutPrefix(name, "#"); ok {
		return s.data.Tagged(damageTypes, key.Full(tag), damage)
	}
	return name != "" && s.data.ID(damageTypes, key.Full(name)) == damage
}

// wireSetHas reads a set of damage types: a tag, which some versions mark with a zero, or a list of ids.
func (s *Entities) wireSetHas(b []byte, damage registry.ID) bool {
	tagged := wire{b: b}
	if len(b) > 0 && b[0] == 0 {
		tagged.take(1)
	}
	if name := tagged.text(); !tagged.failed && len(tagged.b) == 0 && name != "" {
		return s.oneOf("#"+name, damage)
	}
	w := wire{b: b}
	for n := w.varInt() - 1; n > 0 && !w.failed; n-- {
		if registry.ID(w.varInt()) == damage && !w.failed {
			return true
		}
	}
	return false
}

// dress puts on what a being wears now and shows it to others.
func (s *Entities) dress(e *entity.Entity, l *Living, now func(slot uint8) item.Stack) {
	var changed, seen []out.EquipmentSlot
	var before []item.Stack
	told := s.env.Listener.Dresses()
	for slot := range gearSlots {
		st := now(slot)
		if st == l.Gear[slot] {
			continue
		}
		if item.Equal(st, l.Gear[slot]) { // another one of the same kind
			l.Gear[slot] = st
			continue
		}
		if told {
			before = append(before, l.Gear[slot])
		}
		if l.dressed && st.Count > 0 && st.Item != l.Gear[slot].Item && s.Level(e) != nil {
			s.rustle(e, slot, st)
		}
		l.strip(slot)
		for _, m := range s.modifiersOf(st) {
			if m.slots>>slot&1 != 0 {
				m.worn = slot + 1
				l.modify(m)
			}
		}
		if st.Patch != nil {
			for _, b := range s.env.Spells.Boosts(nil, gearNames[slot], st) {
				l.modify(modifier{Modifier: out.Modifier{Key: b.Key, Amount: b.Amount, Op: b.Op}, id: b.Attribute, worn: slot + 1})
			}
		}
		old := l.Gear[slot]
		l.Gear[slot] = st
		s.charm(l, slot, st)
		changed = append(changed, out.EquipmentSlot{Slot: slot, Item: st})
		if s.env.Seen == nil {
			seen = changed
		} else if look := s.env.Seen(st); !item.Equal(look, s.env.Seen(old)) {
			seen = append(seen, out.EquipmentSlot{Slot: slot, Item: look})
		}
	}
	l.dressed = true
	if r := s.roomOf(e); changed != nil && r != nil && r.ents.ByID(e.ID) == e {
		if len(seen) > 0 {
			s.env.Audience.Watchers(e, &out.Equipment{ID: int32(e.ID), Slots: seen})
		}
		for _, x := range changed {
			switch {
			case x.Slot == MainHand || x.Slot == OffHand:
			case x.Item.Count > 0:
				s.noise(e, noise.Equip)
			default:
				s.noise(e, noise.Unequip)
			}
		}
		if told && alive(e) {
			slots, now := make([]uint8, len(changed)), make([]item.Stack, len(changed))
			for i, x := range changed {
				slots[i], now[i] = x.Slot, x.Item
			}
			s.env.Listener.Dressed(e, slots, before, now)
		}
	}
}

// Seen returns what others see of the equipment of a being. Any goroutine.
func (s *Entities) Seen(worn []out.EquipmentSlot) []out.EquipmentSlot {
	if s.env.Seen != nil {
		for i := range worn {
			worn[i].Item = s.env.Seen(worn[i].Item)
		}
	}
	return worn
}

// rustle is the sound of something that is worn where it belongs. Nobody hears those who are still on their way into a level.
func (s *Entities) rustle(e *entity.Entity, slot uint8, st item.Stack) {
	about, r := s.compoundPart(st, wornPart), s.roomOf(e)
	if about == nil || r == nil || r.ents.ByID(e.ID) != e {
		return
	}
	if place, _ := about.String("slot"); place != gearNames[slot] {
		return
	}
	name, ok := soundOf(first(about.Get("equip_sound")))
	if !ok {
		name = "minecraft:item.armor.equip_generic"
	}
	name, volume, pitch := s.saddles(e, slot, name)
	s.play(e, name, volume, pitch, true)
}

func compounds(l *nbt.List) iter.Seq[*nbt.Compound] {
	return func(yield func(*nbt.Compound) bool) {
		if l == nil {
			return
		}
		for _, v := range l.Items {
			if c, ok := v.(*nbt.Compound); ok && !yield(c) {
				return
			}
		}
	}
}
