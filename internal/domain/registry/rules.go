package registry

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Fuel says how long an item burns and by what the cooking time is divided. The fast values are for blast furnaces and smokers.
type Fuel struct {
	Item             ID
	Ticks, FastTicks int32
	Speed, FastSpeed float32
}

// Compost holds the chance of an item to add a layer. The first layer of a composter always succeeds.
type Compost struct {
	Item   ID
	Chance float32
	Layers int32 // at once, 0 stands for one
}

type BrewingFuel struct {
	Item  ID
	Uses  int32
	Speed float32
}

// Brewing is one recipe of the brewing stand.
type Brewing struct {
	Container, Potion, Reagent ID // Potion is None when any will do
	Result, ResultPotion       ID // ResultPotion is None when the potion stays
}

// Transform is something a tool does to blocks, such as stripping logs or tilling soil.
type Transform struct {
	Tool            string // Item.Transformer
	Changes         []BlockChange
	BothHalves      bool // of a double chest
	UpdateNeighbors bool
	ForbiddenFaces  uint8 // bit per direction
	Sound           ID
	SoundName       key.Key    // when Sound is None
	SoundRange      float32    // 0 for the usual one
	LevelEvent      LevelEvent // zero for none
	Loot            key.Key    // "" for none
	Drop            string     // where the loot appears
	ConsumesItem    bool       // when the item stacks
	Damage          int32      // when the item does not stack
}

type BlockChange struct {
	From           ID
	To             State
	KeepProperties bool // copy those that both blocks have
	NeedsAirAbove  bool
}

// Dispense is what a dispenser does with an item.
type Dispense struct {
	Kinds []string // tried in this order
	// Steps say more about each of the kinds, where files do. Without them the rest here is for all kinds.
	Steps []Dispense
	// Projectiles only.
	Power, Uncertainty, Scale, OffsetY float32
	OffsetX, OffsetZ                   float32
	Sound                              ID // None when only SoundName tells it
	SoundName                          key.Key
	SoundRange                         float32                              // 0 for the usual one
	Heard                              func(Random) (volume, pitch float32) // nil: as always for this sound

	Transformer key.Key // a file of transform_block, "" for that of the item
}

// Random is a source of random numbers.
type Random interface {
	IntN(n int) int
	Float32() float32
}

// Step returns what is said about one of the kinds.
func (d *Dispense) Step(i int) *Dispense {
	if i < len(d.Steps) {
		return &d.Steps[i]
	}
	return d
}

// Of returns what is said about a kind, or nil when that does not happen.
func (d *Dispense) Of(kind string) *Dispense {
	if i := slices.Index(d.Kinds, kind); i >= 0 {
		return d.Step(i)
	}
	return nil
}

// Is reports whether an entity type has or extends a class.
func (t *EntityType) Is(class string) bool {
	return t.Class == class || slices.Contains(t.Classes, class)
}

// Hatches returns the mob that comes out of a spawn egg, or None for everything else.
func (d *Data) Hatches(item ID) ID { return d.mobIn(item, false) }

// InBucket returns the mob in a bucket, or None for everything else.
func (d *Data) InBucket(item ID) ID { return d.mobIn(item, true) }

func (d *Data) mobIn(item ID, bucket bool) ID {
	if item < 0 || int(item) >= len(d.Items) {
		return None
	}
	about := &d.Items[item]
	if kind := about.Entity; kind > 0 && int(kind) < len(d.Entities) && d.Entities[kind].Is("Mob") && strings.HasSuffix(string(about.Key), "_bucket") == bucket {
		return kind
	}
	return None
}

// Fuel returns what item does as fuel, or false when it does not burn.
func (d *Data) Fuel(item ID) (Fuel, bool) {
	return find(d.Fuels, item, func(f Fuel) ID { return f.Item })
}

// Compost returns how item composts, or false when it does not.
func (d *Data) Compost(item ID) (Compost, bool) {
	return find(d.Composts, item, func(c Compost) ID { return c.Item })
}

// BrewingFuel returns what item does as fuel of a brewing stand, or false when it is none.
func (d *Data) BrewingFuel(item ID) (BrewingFuel, bool) {
	return find(d.BrewingFuels, item, func(f BrewingFuel) ID { return f.Item })
}

func find[T any](rows []T, id ID, of func(T) ID) (row T, ok bool) {
	i, ok := slices.BinarySearchFunc(rows, id, func(row T, id ID) int { return cmp.Compare(of(row), id) })
	if ok {
		row = rows[i]
	}
	return row, ok
}

// Change returns what t does to a block, or false when it does nothing.
func (t *Transform) Change(block ID) (BlockChange, bool) {
	return find(t.Changes, block, func(c BlockChange) ID { return c.From })
}
