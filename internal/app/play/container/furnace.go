package container

import (
	"maps"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Since this protocol fuel has a speed, brewing stands show four numbers instead of two, and all are saved as ints.
const fuelHasSpeed = 777

const (
	furnaceInput = iota
	furnaceFuel
	furnaceResult
	furnaceSlots
)

const (
	coolingSpeed    = 2
	slowestBoost    = 1e-3
	savedBoost      = "Paper.CookSpeedMultiplier"
	usualCookTicks  = 200
	bottomTakeables = "minecraft:furnace_fuel_bottom_takeable"
)

// Worker is asked about what a furnace or brewing stand is about to do, and may change it. It returns false to forbid it.
type Worker interface {
	Burning(fuel item.Stack, ticks int32) (lasts int32, uses, ok bool)
	Starting(in item.Stack, recipe key.Key, ticks int32) int32
	Cooking(in item.Stack, recipe key.Key, made item.Stack) (item.Stack, bool)
	Fueling(fuel item.Stack, times int32) (lasts int32, uses, ok bool)
	Mixing(reagent item.Stack, ticks int32) int32
	Brewing(made []item.Stack, fuel int32) bool
}

// Meter works out how long a fuel lasts and how fast it is, where that depends on more than the item. Otherwise it is false.
type Meter func(fuel item.Stack) (lasts int32, speed float32, ok bool)

// Furnace is the state of one furnace, blast furnace or smoker.
type Furnace struct {
	Slots    *inventory.Inventory
	Listener Worker // may be nil
	Meter    Meter  // may be nil
	// Spill receives what has no place in the furnace: the empty bucket of a fuel of which more is left, and what is ready when somebody has
	// just broken the furnace.
	Spill func(item.Stack)

	book         *recipe.Book
	at           recipe.Station
	lit, burn    int32 // ticks the fuel lasts from now and altogether
	done, needed int32 // ticks of cooking
	speed        float32
	boost        float64             // how much faster it cooks because of a plugin
	input        item.Stack          // what done counts for
	owed         map[key.Key]int32   // results without experience so far, by recipe
	idle         uint64              // revision of the slots with which nothing can happen
	retry        bool                // the fuel does not burn, but it may do so later
	recipes      uint64              // revision of the book for which idle holds
	reach        [3][]inventory.Slot // up, down, sides
}

func NewFurnace(b *recipe.Book, at recipe.Station) *Furnace {
	f := &Furnace{Slots: inventory.New(b.Items, furnaceSlots), book: b, at: at, speed: 1, boost: 1, owed: map[key.Key]int32{}}
	all := f.slots()
	below := []inventory.Slot{all[furnaceResult], all[furnaceFuel]}
	below[1].Locked = func() bool { return !f.fallsOut(f.Slots.Get(furnaceFuel)) }
	f.reach = [...][]inventory.Slot{all[furnaceInput:furnaceFuel], below, all[furnaceFuel:furnaceResult]}
	return f
}

func (f *Furnace) slots() []inventory.Slot {
	all := inventory.Slots(nil, f.Slots)
	all[furnaceFuel].Accept, all[furnaceFuel].Single = f.takesFuel, f.bucket
	all[furnaceResult].Accept = nothing
	return all
}

func (f *Furnace) Burning() bool { return f.lit > 0 }

// Tick cooks for one tick and reports whether there was anything to do.
func (f *Furnace) Tick() bool {
	return f.TickHeated(nil)
}

// TickHeated uses a worker's recipe only if the input and book still match.
func (f *Furnace) TickHeated(h *Heat) bool {
	if rev := f.book.Rev(); f.recipes != rev {
		f.recipes, f.idle = rev, 0
	}
	if f.lit == 0 && f.done == 0 && f.idle == f.Slots.Rev() {
		return false
	}
	f.lit, f.retry = max(f.lit-1, 0), false
	in := f.Slots.Get(furnaceInput)
	var r *recipe.Cooking
	if h.valid(f.book, f.Slots) && !h.brewing && h.at == f.at {
		r = h.cooking
	} else {
		r = f.book.Cook(f.at, in)
	}
	if !item.Same(in, f.input) {
		f.input, f.done, f.needed = in, 0, f.ticks(r)
	} else if f.needed == 0 && r != nil { // saved without it
		f.needed = f.ticks(r)
	}
	fits := r != nil && f.fits(r.Result)
	if fits && f.lit == 0 {
		f.ignite(r)
		fits = item.Same(f.Slots.Get(furnaceInput), in)
	}
	if fits && f.lit > 0 && f.done == 0 && f.Listener != nil {
		f.needed = max(f.Listener.Starting(in, r.Name, f.needed), 1)
		fits = item.Same(f.Slots.Get(furnaceInput), in)
	}
	switch {
	case fits && f.lit > 0:
		if f.done++; f.done >= f.needed {
			f.finish(r)
		}
	case f.lit > 0 || !in.Empty() && !f.Slots.Get(furnaceFuel).Empty():
		f.done = 0
	default:
		f.done = max(f.done-coolingSpeed, 0)
	}
	if f.lit == 0 && f.done == 0 && !f.retry {
		f.idle = f.Slots.Rev()
	}
	return true
}

func (f *Furnace) ticks(r *recipe.Cooking) int32 {
	if r == nil {
		return usualCookTicks
	}
	ticks := float64(r.Ticks)
	if f.speed > 0 {
		ticks = float64(float32(r.Ticks) / f.speed)
	}
	if f.boost != 1 {
		ticks = max(ticks/max(f.boost, slowestBoost), 1)
	}
	return int32(math.Ceil(min(ticks, math.MaxInt16)))
}

func (f *Furnace) fits(result item.Stack) bool {
	have := f.Slots.Get(furnaceResult)
	return have.Empty() || item.Same(have, result) && have.Count+result.Count <= f.Slots.Size(have)
}

// fuel tells how long s burns. measured says that it may last for another time when it is asked again.
func (f *Furnace) fuel(s item.Stack) (ticks int32, speed float32, measured bool) {
	if f.Meter != nil {
		if ticks, speed, measured = f.Meter(s); measured {
			return ticks, speed, true
		}
	}
	fuel, _ := f.book.Fuel(s)
	if f.at == recipe.Furnace {
		return fuel.Ticks, fuel.Speed, false
	}
	return fuel.FastTicks, fuel.FastSpeed, false
}

func (f *Furnace) ignite(r *recipe.Cooking) {
	ticks, speed, measured := f.fuel(f.Slots.Get(furnaceFuel))
	if ticks <= 0 {
		if measured {
			f.lit, f.burn, f.retry = ticks, ticks, true
		}
		return
	}
	uses := true
	if f.Listener != nil {
		have := f.Slots.Get(furnaceFuel)
		var ok bool
		if ticks, uses, ok = f.Listener.Burning(have, ticks); !ok || ticks <= 0 || !item.Equal(f.Slots.Get(furnaceFuel), have) {
			f.retry = true
			return
		}
	}
	if uses {
		used := f.Slots.Take(furnaceFuel, 1)
		if left := f.Slots.Put(furnaceFuel, remainder(f.book.Items, used)); !left.Empty() && f.Spill != nil {
			f.Spill(left)
		}
	}
	before := f.needed
	f.lit, f.burn, f.speed = ticks, ticks, speed
	f.needed = f.ticks(r)
	if f.done < before && before != f.needed {
		f.done = int32((int64(f.done)*int64(f.needed) + int64(before) - 1) / int64(before))
	}
}

// remainder returns what is left of a used up item, such as the bucket of lava.
func remainder(c *item.Catalog, s item.Stack) item.Stack {
	if s.Empty() {
		return item.Stack{}
	}
	id := c.Data.Items[s.Item].Remainder
	if id == registry.None {
		return item.Stack{}
	}
	return item.Stack{Item: id, Count: 1}
}

func (f *Furnace) finish(r *recipe.Cooking) {
	c := f.book.Items
	f.done = 0
	made := r.Result
	if f.Listener != nil {
		have := f.Slots.Get(furnaceInput)
		var ok bool
		if made, ok = f.Listener.Cooking(have, r.Name, made); !ok || !made.Empty() && !f.fits(made) || !item.Equal(f.Slots.Get(furnaceInput), have) {
			return
		}
	}
	in := f.Slots.Take(furnaceInput, 1)
	if left := f.Slots.Put(furnaceResult, made); !left.Empty() && f.Spill != nil {
		f.Spill(left)
	}
	f.owed[r.Name]++
	bucket := f.Slots.Get(furnaceFuel)
	if in.Item == c.Item("minecraft:wet_sponge") && f.bucket(bucket) && bucket.Count == 1 {
		f.Slots.Set(furnaceFuel, item.Stack{Item: c.Item("minecraft:water_bucket"), Count: 1})
	}
}

func (f *Furnace) bucket(s item.Stack) bool {
	return !s.Empty() && s.Item == f.book.Items.Item("minecraft:bucket")
}

func (f *Furnace) takesFuel(s item.Stack) bool {
	return f.book.Burns(s) || f.bucket(s)
}

// Experience returns what everything cooked since the last call is worth. It is paid once.
func (f *Furnace) Experience(r enchant.Rand) (total int32) {
	for _, points := range f.pay(r) {
		total += points
	}
	return total
}

// pay returns the experience for each recipe since the last time.
func (f *Furnace) pay(r enchant.Rand) (points []int32) {
	for _, name := range slices.Sorted(maps.Keys(f.owed)) {
		if c := f.book.Cooking(name); c != nil {
			points = append(points, roundByChance(r, float32(f.owed[name])*c.Experience))
		}
	}
	clear(f.owed)
	return points
}

// roundByChance rounds up as often as the fraction says.
func roundByChance(r enchant.Rand, v float32) int32 {
	whole := float32(math.Floor(float64(v)))
	if fraction := v - whole; fraction > 0 && r.Float32() < fraction {
		whole++
	}
	return int32(whole)
}

func nothing(item.Stack) bool { return false }

// Reach returns the slots hoppers use through a face.
func (f *Furnace) Reach(face geom.Face) []inventory.Slot { return byFace(f.reach, face) }

func byFace(reach [3][]inventory.Slot, face geom.Face) []inventory.Slot {
	switch face {
	case geom.Up:
		return reach[0]
	case geom.Down:
		return reach[1]
	}
	return reach[2]
}

// fallsOut reports whether a hopper below takes s from the fuel slot.
func (f *Furnace) fallsOut(s item.Stack) bool {
	c := f.book.Items
	if ids, tagged := c.Data.TagsOf("minecraft:item")[bottomTakeables]; tagged {
		_, ok := slices.BinarySearch(ids, s.Item)
		return ok
	}
	return f.bucket(s) || s.Item == c.Item("minecraft:water_bucket")
}

// Read takes over the saved state.
func (f *Furnace) Read(c *nbt.Compound) {
	items, _ := c.List("Items")
	f.Slots.Read(items)
	f.input = f.Slots.Get(furnaceInput)
	f.lit, f.burn = counter(c, "lit_time_remaining", 0), counter(c, "lit_total_time", 0)
	f.done, f.needed = counter(c, "cooking_time_spent", 0), counter(c, "cooking_total_time", 0)
	f.speed, f.boost = savedSpeed(c), 1
	if boost, ok := c.Float64(savedBoost); ok && boost >= 0 {
		f.boost = boost
	}
	clear(f.owed)
	owed, _ := c.Compound("RecipesUsed")
	for name, v := range owed.All() {
		if n, ok := nbt.AsInt64(v); ok && n > 0 {
			f.owed[key.Key(item.Canonical(name))] = int32(min(n, math.MaxInt32))
		}
	}
}

// Write adds the saved state to c.
func (f *Furnace) Write(c *nbt.Compound) {
	number := savedNumber(f.book.Items)
	c.Put("Items", f.Slots.Write())
	c.Put("lit_time_remaining", number(f.lit)).Put("lit_total_time", number(f.burn))
	c.Put("cooking_time_spent", number(f.done)).Put("cooking_total_time", number(f.needed))
	if f.book.Items.Data.Version.Protocol >= fuelHasSpeed {
		c.Put("speed_multiplier", f.speed)
	}
	if f.boost != 1 {
		c.Put(savedBoost, f.boost)
	}
	owed := nbt.NewCompound()
	for _, name := range slices.Sorted(maps.Keys(f.owed)) {
		owed.Put(string(name), f.owed[name])
	}
	c.Put("RecipesUsed", owed)
}

// savedNumber gives counters the type the version saves them with.
func savedNumber(c *item.Catalog) func(int32) any {
	if c.Data.Version.Protocol < fuelHasSpeed {
		return func(n int32) any { return int16(n) }
	}
	return func(n int32) any { return n }
}

// Furnace returns the window of any kind of furnace.
func (s *Screen) Furnace(st Station, f *Furnace) *Window {
	w := newWindow(s, [...]string{recipe.Furnace: "furnace", recipe.BlastFurnace: "blast_furnace", recipe.Smoker: "smoker"}[f.at], st)
	w.cooks = f
	slots := f.slots()
	slots[furnaceResult].Taken = func(x item.Stack) {
		s.countMade(x)
		if s.hooks.Cooked != nil && len(f.owed) > 0 {
			s.hooks.Cooked(slices.Sorted(maps.Keys(f.owed)))
		}
		for _, points := range f.pay(s.player.Rand()) {
			if s.listener != nil {
				s.listener.Emptying(w, x, &points)
			}
			if points > 0 {
				s.player.Reward(points)
			}
		}
	}
	w.add(slots...)
	w.addPlayer()
	w.Route = func(at int, x item.Stack) []inventory.Range {
		switch {
		case at < furnaceSlots:
			return w.toPlayer(at == furnaceResult)
		case s.book.Cook(f.at, x) != nil:
			return w.to(slotAt(furnaceInput))
		case s.book.Burns(x):
			return w.to(slotAt(furnaceFuel))
		}
		return w.to(w.otherRow(at))
	}
	w.props = func(p *properties) { p.add(int16(f.lit), int16(f.burn), int16(f.done), int16(f.needed)) }
	w.numbers = func() []int32 { return []int32{f.lit, f.burn, f.done, f.needed} }
	w.tune = func(what int, v int32) bool { return tuned(f.Slots, what, v, &f.lit, &f.burn, &f.done, &f.needed) }
	return w
}

// counter reads a saved number that is never negative.
func counter(c *nbt.Compound, name string, fallback int32) int32 {
	if n, ok := c.Int32(name); ok {
		return max(n, 0)
	}
	return fallback
}

func savedSpeed(c *nbt.Compound) float32 {
	if v, ok := c.Float64("speed_multiplier"); ok {
		return float32(v)
	}
	return 1
}
