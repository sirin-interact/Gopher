package container

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

type saved interface {
	Read(*nbt.Compound)
	Write(*nbt.Compound)
}

// rewriter is a plugin that marks a block whenever its machine asks, and so writes all that is in there once more.
type rewriter struct{ block saved }

func (r rewriter) write() {
	c := nbt.NewCompound()
	r.block.Write(c)
	r.block.Read(c)
}

func (r rewriter) Burning(_ item.Stack, ticks int32) (int32, bool, bool) {
	r.write()
	return ticks, true, true
}

func (r rewriter) Starting(_ item.Stack, _ key.Key, ticks int32) int32 {
	r.write()
	return ticks
}

func (r rewriter) Cooking(_ item.Stack, _ key.Key, made item.Stack) (item.Stack, bool) {
	r.write()
	return made, true
}

func (r rewriter) Fueling(_ item.Stack, times int32) (int32, bool, bool) {
	r.write()
	return times, true, true
}

func (r rewriter) Mixing(_ item.Stack, ticks int32) int32 {
	r.write()
	return ticks
}

func (r rewriter) Brewing([]item.Stack, int32) bool {
	r.write()
	return true
}

// TestMachinesGoOnWhenTheyAreWrittenAnew: they do the same as without the plugin.
func TestMachinesGoOnWhenTheyAreWrittenAnew(t *testing.T) {
	p := newTest(t)
	named := func(name string, n int32) item.Stack { return p.with(p.of(name, n), p.c.Types.CustomName, "Mine") }
	type machine struct {
		slots *inventory.Inventory
		tick  func()
	}
	for name, c := range map[string]struct {
		make func(asks bool) machine
		in   []item.Stack
	}{
		"furnace": {func(asks bool) machine {
			f := NewFurnace(p.book, recipe.Furnace)
			if asks {
				f.Listener = rewriter{f}
			}
			return machine{f.Slots, func() { f.Tick() }}
		}, []item.Stack{named("raw_iron", 3), named("coal", 2)}},
		"brewing stand": {func(asks bool) machine {
			b := NewBrewing(p.book)
			if asks {
				b.Listener = rewriter{b}
			}
			return machine{b.Slots, func() { b.Tick() }}
		}, []item.Stack{p.potion("potion", "water"), p.potion("potion", "water"), {}, p.of("nether_wart", 2), named("blaze_powder", 2)}},
		"crafter": {func(asks bool) machine {
			c := NewCrafter(p.book)
			return machine{c.Slots, func() {
				c.Craft(func(key.Key, *item.Stack) bool {
					if asks {
						rewriter{c}.write()
					}
					return true
				})
			}}
		}, []item.Stack{named("milk_bucket", 1), p.of("oak_planks", 2)}},
	} {
		t.Run(name, func(t *testing.T) {
			alone, marked := c.make(false), c.make(true)
			for i, s := range c.in {
				alone.slots.Set(i, s)
				marked.slots.Set(i, s)
			}
			for n := range 45 {
				alone.tick()
				marked.tick()
				if want, got := alone.slots.All(), marked.slots.All(); !slices.EqualFunc(want, got, item.Equal) {
					t.Fatalf("after %d ticks there is %q, not %q", n+1, p.list(got), p.list(want))
				}
			}
			if marked.slots.Holds(c.in) {
				t.Error("nothing was made")
			}
		})
	}
}
