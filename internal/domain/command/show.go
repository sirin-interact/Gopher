package command

import (
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const particleTypes = "minecraft:particle_type"

// Particle is a kind of particle with its options, nil when none were written.
type Particle struct {
	ID      registry.ID
	Options *nbt.Compound
}

type particle struct{ data *registry.Data }

// Particles accepts a particle such as flame or dust{color:[1.0,0.0,0.0],scale:1.0}. The value is a Particle.
func Particles(d *registry.Data) Type { return particle{d} }

func (particle) Spec() Spec { return Spec{Type: "minecraft:particle"} }

func (p particle) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	k, failure := readKey(r)
	if failure != nil {
		return nil, failure
	}
	x := Particle{ID: lookup(p.data, particleTypes, k)}
	if x.ID == registry.None {
		return nil, r.failAt(start, "particle.notFound", k)
	}
	if r.more() && r.peek() == '{' {
		if x.Options, failure = readCompound(r); failure != nil {
			return nil, failure
		}
	}
	return x, nil
}

func (p particle) suggest(c *Completion) { c.Keys(entries(p.data, particleTypes)) }

// Range is a span of whole numbers, both ends included.
type Range struct{ Min, Max int32 }

type span struct{}

// Ranges accepts a number, or a range such as 1..6 whose ends may be missing. The value is a Range.
func Ranges() Type { return span{} }

func (span) Spec() Spec { return Spec{Type: "minecraft:int_range"} }

func (span) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	low, high, two := strings.Cut(r.while(inNumber), "..")
	if low == "" && high == "" {
		return nil, r.failAt(start, "argument.range.empty")
	}
	x, bad := Range{math.MinInt32, math.MaxInt32}, false
	read := func(s string, to *int32) {
		if s != "" {
			v, err := strconv.ParseInt(s, 10, 32)
			*to, bad = int32(v), bad || err != nil
		}
	}
	read(low, &x.Min)
	if read(high, &x.Max); !two {
		x.Max = x.Min
	}
	switch {
	case bad:
		return nil, r.failAt(start, "argument.range.ints")
	case x.Min > x.Max:
		return nil, r.failAt(start, "argument.range.swapped")
	}
	return x, nil
}

func (span) suggest(*Completion) {}

// Numbers of the slots that commands name.
const (
	SlotEnder    = 200
	SlotMainHand = 98
	SlotOffHand  = 99
	SlotFeet     = 100
	SlotLegs     = 101
	SlotChest    = 102
	SlotHead     = 103
	SlotBody     = 105
	SlotSaddle   = 400
)

// Slot is a place for an item in a container, on a being or in the pockets of a player.
type Slot struct {
	Name   string
	Number int
}

var (
	lonelySlots = map[string]int{
		"contents": 0, "weapon": SlotMainHand, "weapon.mainhand": SlotMainHand, "weapon.offhand": SlotOffHand, "armor.feet": SlotFeet, "armor.legs": SlotLegs,
		"armor.chest": SlotChest, "armor.head": SlotHead, "armor.body": SlotBody, "saddle": SlotSaddle,
	}
	rowsOfSlots = []struct {
		name         string
		first, count int
	}{{"container", 0, 54}, {"hotbar", 0, 9}, {"inventory", 9, 27}, {"enderchest", SlotEnder, 27}}
)

type slot struct{}

// Slots accepts the name of a slot such as hotbar.0. The value is a Slot.
func Slots() Type { return slot{} }

func (slot) Spec() Spec { return Spec{Type: "minecraft:item_slot"} }

func (slot) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	name := r.while(notSpace)
	if n, ok := lonelySlots[name]; ok {
		return Slot{name, n}, nil
	}
	row, index, _ := strings.Cut(name, ".")
	for _, x := range rowsOfSlots {
		if i, err := strconv.Atoi(index); x.name == row && err == nil && i >= 0 && i < x.count {
			return Slot{name, x.first + i}, nil
		}
	}
	return nil, r.failAt(start, "slot.unknown", name)
}

func (slot) suggest(c *Completion) {
	for name := range lonelySlots {
		c.Words(name)
	}
	for _, x := range rowsOfSlots {
		for i := range x.count {
			c.Words(x.name + "." + strconv.Itoa(i))
		}
	}
}

// EntriesOf suggests the entries of a registry for an argument that also accepts other keys.
func EntriesOf(d *registry.Data, name key.Key) func(*Completion) {
	return func(c *Completion) { c.Keys(entries(d, name)) }
}

// ReadSelector reads a name, a UUID or a selector as an argument for entities would.
func ReadSelector(d *registry.Data, s string, src Source) (*Selector, bool) {
	r := &Reader{line: s}
	v, failure := Entities(d).parse(r, src)
	who, ok := v.(*Selector)
	return who, ok && failure == nil && !r.more()
}
