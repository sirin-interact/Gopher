package places

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	interests key.Key = "minecraft:point_of_interest_type"
	home      key.Key = "minecraft:home"
	villages  key.Key = "minecraft:village"                    // tag of the kinds that make a village
	restful   key.Key = "minecraft:villagers_can_sleep_on_bed" // tag of beds, from 26.3 on
	mostKinds         = 64
)

// seats is how many can take a place, 0 for the kinds that are not here.
var seats = map[key.Key]uint8{
	home: 1, "minecraft:meeting": 32,
	"minecraft:armorer": 1, "minecraft:butcher": 1, "minecraft:cartographer": 1, "minecraft:cleric": 1, "minecraft:farmer": 1,
	"minecraft:fisherman": 1, "minecraft:fletcher": 1, "minecraft:leatherworker": 1, "minecraft:librarian": 1, "minecraft:mason": 1,
	"minecraft:shepherd": 1, "minecraft:toolsmith": 1, "minecraft:weaponsmith": 1,
}

// Kinds is a set of kinds of places.
type Kinds uint64

func kindsOf(ids []registry.ID) (k Kinds) {
	for _, id := range ids {
		if id >= 0 && id < mostKinds {
			k |= 1 << id
		}
	}
	return k
}

func (k Kinds) Has(kind registry.ID) bool { return kind >= 0 && kind < mostKinds && k>>kind&1 != 0 }

// Book is what the data of a version says about places.
type Book struct {
	kinds   []int8 // by state
	seats   [mostKinds]uint8
	names   *registry.Registry
	tags    map[key.Key][]registry.ID
	village Kinds
	barred  map[registry.State]bool // beds that no villager takes as its home
	edition int                     // counts the calls of Renew
}

func NewBook(d *registry.Data) *Book {
	b := &Book{names: d.Reg[interests], kinds: make([]int8, len(d.States))}
	for i := range b.kinds {
		b.kinds[i] = int8(registry.None)
	}
	for kind, states := range d.Interests[:min(len(d.Interests), mostKinds)] {
		b.seats[kind] = seats[b.names.Key(registry.ID(kind))]
		for _, s := range states {
			b.kinds[s] = int8(kind)
		}
	}
	b.Renew(d)
	return b
}

// Renew follows the tags as they are now.
func (b *Book) Renew(d *registry.Data) {
	b.tags, b.barred = d.TagsOf(interests), nil
	b.village = kindsOf(b.tags[villages])
	b.edition++
	beds, limited := d.TagsOf("minecraft:block")[restful]
	id := b.names.ID(home)
	if !limited || id < 0 || int(id) >= len(d.Interests) {
		return
	}
	for _, s := range d.Interests[id] {
		if _, ok := slices.BinarySearch(beds, d.States[s].Block); !ok {
			if b.barred == nil {
				b.barred = map[registry.State]bool{}
			}
			b.barred[s] = true
		}
	}
}

// Kind returns the id in minecraft:point_of_interest_type of a block, None for no place.
func (b *Book) Kind(s registry.State) registry.ID {
	if int(s) >= len(b.kinds) {
		return registry.None
	}
	return registry.ID(b.kinds[s])
}

func (b *Book) Seats(kind registry.ID) uint8 {
	if kind < 0 || kind >= mostKinds {
		return 0
	}
	return b.seats[kind]
}

// Set returns the kinds with these names and those in tags, which begin with #. Unknown names are left out.
func (b *Book) Set(names ...key.Key) (k Kinds) {
	for _, name := range names {
		if tag, ok := strings.CutPrefix(string(name), "#"); ok {
			k |= kindsOf(b.tags[key.Key(tag)])
		} else {
			k |= kindsOf([]registry.ID{b.names.ID(name)})
		}
	}
	return k
}

// within reports whether a section may have places.
func (b *Book) within(p world.Packed) bool {
	if p.Bits == 0 {
		return b.Kind(registry.State(p.Single)) != registry.None
	}
	return p.Palette == nil || slices.ContainsFunc(p.Palette, func(s uint16) bool { return b.Kind(registry.State(s)) != registry.None })
}
