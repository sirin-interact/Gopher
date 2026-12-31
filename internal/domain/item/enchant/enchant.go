// Package enchant chooses, compares and applies enchantments.
package enchant

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const Registry key.Key = "minecraft:enchantment"

// MaxLevel is the highest level an item can store.
const MaxLevel = 255

// Rand is a source of random numbers.
type Rand interface {
	IntN(n int) int
	Float32() float32
}

// Cost is a level range that grows with the level of the enchantment.
type Cost struct{ Base, PerLevel int32 }

func (c Cost) At(level int32) int32 { return c.Base + c.PerLevel*(level-1) }

type Enchantment struct {
	Name                        string
	Levels, Weight, AnvilCost   int32
	Min, Max                    Cost
	Effects                     *nbt.Compound // by effect component, in the form of the data files
	supported, primary, exclude []registry.ID
}

type Level struct {
	ID    registry.ID
	Level int32
}

// Table holds the enchantments of one version.
type Table struct {
	items *item.Catalog
	list  []Enchantment
	book  registry.ID // the plain book
	full  registry.ID // the book that stores enchantments
}

func Load(c *item.Catalog) (*Table, error) {
	t := &Table{items: c, book: c.Item("minecraft:book"), full: c.Item("minecraft:enchanted_book")}
	reg := c.Data.Reg[Registry]
	if reg == nil {
		return t, nil
	}
	t.list = make([]Enchantment, len(reg.Keys))
	for i := range t.list {
		if i >= len(reg.Values) || reg.Values[i] == nil {
			return nil, fmt.Errorf("enchantment %s has no data", reg.Keys[i])
		}
		if err := t.list[i].read(c, string(reg.Keys[i]), reg.Values[i]); err != nil {
			return nil, fmt.Errorf("enchantment %s: %w", reg.Keys[i], err)
		}
	}
	return t, nil
}

func (e *Enchantment) read(c *item.Catalog, name string, v *nbt.Compound) (err error) {
	number := func(name string) int32 { n, _ := v.Int32(name); return n }
	cost := func(name string) Cost {
		m, _ := v.Compound(name)
		base, _ := m.Int32("base")
		step, _ := m.Int32("per_level_above_first")
		return Cost{base, step}
	}
	effects, _ := v.Compound("effects")
	*e = Enchantment{Effects: effects, Name: name, Levels: number("max_level"), Weight: number("weight"), AnvilCost: number("anvil_cost"), Min: cost("min_cost"), Max: cost("max_cost")}
	set := func(name string, reg key.Key) []registry.ID {
		x, ok := v.Get(name)
		if !ok || err != nil {
			return nil
		}
		var ids []registry.ID
		ids, err = c.Set(reg, x)
		return ids
	}
	e.supported, e.primary = set("supported_items", "minecraft:item"), set("primary_items", "minecraft:item")
	e.exclude = set("exclusive_set", Registry)
	if e.primary == nil {
		e.primary = e.supported
	}
	return err
}

func contains(ids []registry.ID, id registry.ID) bool {
	_, ok := slices.BinarySearch(ids, id)
	return ok
}

// Get returns an enchantment, or nil.
func (t *Table) Get(id registry.ID) *Enchantment {
	if id < 0 || int(id) >= len(t.list) {
		return nil
	}
	return &t.list[id]
}

// Fits reports whether an enchantment may be put on s.
func (t *Table) Fits(id registry.ID, s item.Stack) bool {
	e := t.Get(id)
	return e != nil && contains(e.supported, s.Item)
}

// Compatible reports whether two enchantments may be on the same item.
func (t *Table) Compatible(a, b registry.ID) bool {
	x, y := t.Get(a), t.Get(b)
	return a != b && x != nil && y != nil && !contains(x.exclude, b) && !contains(y.exclude, a)
}

func (t *Table) Curse(id registry.ID) bool { return t.items.Tagged(Registry, "minecraft:curse", id) }

// component returns where s keeps its enchantments.
func (t *Table) component(s item.Stack) registry.ID {
	if s.Item == t.full {
		return t.items.Types.StoredEnchantments
	}
	return t.items.Types.Enchantments
}

// On returns the enchantments of s, for books the stored ones, ordered by id. Enchantments this version lacks are not listed.
func (t *Table) On(s item.Stack) []Level { return t.read(nil, s, t.component(s)) }

// Attached returns the enchantments that work, so not those a book only stores.
func (t *Table) Attached(s item.Stack) []Level { return t.AppendAttached(nil, s) }

// AppendAttached appends what Attached returns.
func (t *Table) AppendAttached(dst []Level, s item.Stack) []Level {
	return t.read(dst, s, t.items.Types.Enchantments)
}

func (t *Table) Stored(s item.Stack) []Level { return t.read(nil, s, t.items.Types.StoredEnchantments) }

// Active returns the level of an enchantment that works, or 0.
func (t *Table) Active(s item.Stack, id registry.ID) int32 {
	v, _ := t.items.Get(s, t.items.Types.Enchantments)
	e := t.Get(id)
	if c, ok := v.(*nbt.Compound); ok && e != nil {
		n, _ := c.Int32(e.Name)
		return min(n, MaxLevel)
	}
	return 0
}

// Affects reports whether a working enchantment of s has an effect such as minecraft:prevent_armor_change.
func (t *Table) Affects(s item.Stack, effect string) bool {
	return slices.ContainsFunc(t.Attached(s), func(l Level) bool { return t.list[l.ID].Effects.Has(effect) })
}

func (t *Table) read(dst []Level, s item.Stack, component registry.ID) []Level {
	v, _ := t.items.Get(s, component)
	c, _ := v.(*nbt.Compound)
	if c.Len() == 0 {
		return dst
	}
	first, dst := len(dst), slices.Grow(dst, c.Len())
	for i := range c.Len() { // not a range over All, for which dst would have to be on the heap
		name, v := c.At(i)
		n, _ := nbt.AsInt64(v)
		if id := t.items.ID(Registry, key.Key(item.Canonical(name))); id != registry.None && n > 0 {
			dst = append(dst, Level{id, int32(min(n, MaxLevel))})
		}
	}
	slices.SortFunc(dst[first:], func(a, b Level) int { return cmp.Compare(a.ID, b.ID) })
	return dst
}

// With replaces the enchantments of s.
func (t *Table) With(s item.Stack, levels []Level) item.Stack {
	c := nbt.NewCompound()
	for _, l := range levels {
		if e := t.Get(l.ID); e != nil && l.Level > 0 {
			c.Put(e.Name, min(l.Level, MaxLevel))
		}
	}
	return t.items.With(s, t.component(s), c)
}

// Enchant adds enchantments to s and turns a plain book into an enchanted one.
func (t *Table) Enchant(s item.Stack, add []Level) item.Stack {
	if s.Item == t.book && len(add) > 0 {
		s = t.items.Transmute(s, t.full, s.Count)
	}
	levels := t.On(s)
	for _, l := range add {
		levels = Raise(levels, l)
	}
	return t.With(s, levels)
}

// Holds reports whether s can have enchantments at all.
func (t *Table) Holds(s item.Stack) bool { return t.items.Has(s, t.component(s)) }

// Strip returns s with only its curses. An enchanted book without any becomes a plain one.
func (t *Table) Strip(s item.Stack) item.Stack {
	curses := slices.DeleteFunc(t.On(s), func(l Level) bool { return !t.Curse(l.ID) })
	s = t.With(s, curses)
	if s.Item == t.full && len(curses) == 0 {
		s = t.items.Transmute(s, t.book, s.Count)
	}
	work := int32(0)
	for range curses {
		work = PriorWork(work)
	}
	return t.items.With(s, t.items.Types.RepairCost, work)
}

// PriorWork returns the anvil penalty after one more use.
func PriorWork(n int32) int32 { return int32(min(int64(n)*2+1, math.MaxInt32)) }

// Worth adds up the lowest table costs of the enchantments of s, curses excepted.
func (t *Table) Worth(s item.Stack) int32 {
	total := int32(0)
	for _, l := range t.On(s) {
		if !t.Curse(l.ID) {
			total += t.list[l.ID].Min.At(l.Level)
		}
	}
	return total
}

// Raise adds l to levels, or lifts the level that is already there.
func Raise(levels []Level, l Level) []Level {
	for i := range levels {
		if levels[i].ID == l.ID {
			levels[i].Level = max(levels[i].Level, l.Level)
			return levels
		}
	}
	return append(levels, l)
}

// Enchantable returns how well s takes enchantments, or 0.
func (t *Table) Enchantable(s item.Stack) int32 {
	v, _ := t.items.Get(s, t.items.Types.Enchantable)
	c, _ := v.(*nbt.Compound)
	n, _ := c.Int32("value")
	return n
}

// Offers returns the levels the three buttons of an enchanting table ask for. 0 means no offer.
func (t *Table) Offers(r Rand, shelves int32, s item.Stack) [3]int32 {
	var out [3]int32
	for i := range out {
		if t.Enchantable(s) <= 0 {
			break
		}
		shelves = min(shelves, 15)
		base := int32(r.IntN(8)) + 1 + shelves/2 + int32(r.IntN(int(shelves)+1))
		switch i {
		case 0:
			out[i] = max(base/3, 1)
		case 1:
			out[i] = base*2/3 + 1
		case 2:
			out[i] = max(base, shelves*2)
		}
		if out[i] < int32(i)+1 {
			out[i] = 0
		}
	}
	return out
}

// Select rolls enchantments for s that are worth the given number of levels.
func (t *Table) Select(r Rand, s item.Stack, levels int32, allowed []registry.ID) []Level {
	value := t.Enchantable(s)
	if value <= 0 {
		return nil
	}
	levels += 1 + int32(r.IntN(int(value/4)+1)) + int32(r.IntN(int(value/4)+1))
	spread := (r.Float32() + r.Float32() - 1) * 0.15
	levels = max(int32(math.Floor(float64(float32(levels)+float32(levels)*spread)+0.5)), 1)
	pool := t.pool(s, levels, allowed)
	var picked []Level
	for {
		l, ok := t.pick(r, pool)
		if !ok {
			return picked
		}
		picked = append(picked, l)
		if int32(r.IntN(50)) > levels {
			return picked
		}
		pool = slices.DeleteFunc(pool, func(x Level) bool { return !t.Compatible(l.ID, x.ID) })
		levels /= 2
	}
}

func (t *Table) pool(s item.Stack, levels int32, allowed []registry.ID) []Level {
	var pool []Level
	for _, id := range allowed {
		e := t.Get(id)
		if e == nil || s.Item != t.book && !contains(e.primary, s.Item) {
			continue
		}
		for n := e.Levels; n >= 1; n-- {
			if levels >= e.Min.At(n) && levels <= e.Max.At(n) {
				pool = append(pool, Level{id, n})
				break
			}
		}
	}
	return pool
}

func (t *Table) pick(r Rand, pool []Level) (Level, bool) {
	total := 0
	for _, l := range pool {
		total += int(t.list[l.ID].Weight)
	}
	if total <= 0 {
		return Level{}, false
	}
	at := r.IntN(total)
	for _, l := range pool {
		if at -= int(t.list[l.ID].Weight); at < 0 {
			return l, true
		}
	}
	return Level{}, false
}

// Renew takes over the enchantments of a table that was loaded from newer files.
func (t *Table) Renew(fresh *Table) { t.list = fresh.list }
