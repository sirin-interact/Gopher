package versionpack

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Additions is the append-only part of the two built-in registries. It is read before
// tags are resolved and before any game, codec or world can retain the tables.
type Additions struct {
	Blocks []AddedBlock
	Items  []AddedItem
}

type AddedBlock struct {
	Name           key.Key
	First, Default registry.State
	Props          []registry.Property
	States         []AddedState
}

type AddedState struct {
	Display  registry.State
	Hardness float32
	Light    uint8
}

type AddedItem struct {
	Name           key.Key
	Display, Block registry.ID
	Stack          uint8
}

func (a Additions) apply(d *registry.Data) error {
	if len(a.Blocks)+len(a.Items) == 0 {
		return nil
	}
	blocks, items := d.Reg["minecraft:block"], d.Reg["minecraft:item"]
	firstBlock, firstState, firstItem := len(d.Blocks), len(d.States), len(d.Items)
	if len(a.Blocks) > maxStates-firstBlock || len(a.Items) > maxStates-firstItem {
		return fmt.Errorf("too many additional entries: %d blocks, %d items", len(a.Blocks), len(a.Items))
	}
	// Validate the entire suffix before changing either index. In particular a number in
	// the host must never acquire the meaning of a different state in the core.
	next := firstState
	names := make(map[key.Key]bool, len(a.Blocks))
	for _, b := range a.Blocks {
		if !newKey(blocks, names, b.Name) {
			return fmt.Errorf("invalid or duplicate block %q", b.Name)
		}
		count := len(b.States)
		if int(b.First) != next || count == 0 || count > maxStates-next || uint32(b.Default-b.First) >= uint32(count) {
			return fmt.Errorf("block %s: invalid range of %d states at %d (default %d, expected start %d)", b.Name, count, b.First, b.Default, next)
		}
		if !validProperties(b.Props, count) {
			return fmt.Errorf("block %s: properties do not describe %d states", b.Name, count)
		}
		for i, s := range b.States {
			if uint32(s.Display) >= uint32(firstState) || s.Light > 15 || math.IsNaN(float64(s.Hardness)) || math.IsInf(float64(s.Hardness), 0) {
				return fmt.Errorf("block %s: invalid state %d", b.Name, i)
			}
		}
		next += count
	}
	clear(names)
	stackSize := d.ID("minecraft:data_component_type", "minecraft:max_stack_size")
	for _, it := range a.Items {
		if !newKey(items, names, it.Name) || it.Display <= 0 || int(it.Display) >= firstItem ||
			it.Block < registry.None || int(it.Block) >= firstBlock+len(a.Blocks) || it.Stack == 0 || it.Stack > 99 || stackSize == registry.None {
			return fmt.Errorf("invalid or duplicate item %q (display %d, block %d, stack %d)", it.Name, it.Display, it.Block, it.Stack)
		}
	}
	d.States = slices.Grow(d.States, next-firstState)
	d.DisplayStates = make([]uint16, 0, next-firstState)
	d.Blocks = slices.Grow(d.Blocks, len(a.Blocks))
	for _, b := range a.Blocks {
		visual := b.States[b.Default-b.First].Display
		base := d.BlockOf(visual)
		id := appendKey(blocks, b.Name, d.States[visual].Block)
		// Copy physical traits, never the dispatch class, tile entity or loot table of the disguise.
		props := slices.Clone(b.Props)
		for i, stride := len(props)-1, 1; i >= 0; i-- {
			props[i].Stride = int32(stride)
			stride *= len(props[i].Values)
		}
		d.Blocks = append(d.Blocks, registry.Block{
			Key: b.Name, Class: "Block", First: b.First, Default: b.Default, Props: props,
			Item: registry.None, Entity: registry.None, Resistance: base.Resistance, Friction: base.Friction,
			Speed: base.Speed, Jump: base.Jump, Bounce: base.Bounce, FallReduction: base.FallReduction, FallDamage: base.FallDamage,
		})
		for _, state := range b.States {
			info := d.States[state.Display]
			info.Block, info.Hardness, info.Light = id, state.Hardness, state.Light
			info.Flags &^= registry.TicksRandomly
			d.States = append(d.States, info)
			d.DisplayStates = append(d.DisplayStates, uint16(state.Display))
		}
	}
	d.Items = slices.Grow(d.Items, len(a.Items))
	d.Dispense = slices.Grow(d.Dispense, len(a.Items))
	// The only varying default sent on the wire is the stack limit. Copy components
	// only when the display item does not already supply it.
	for index, it := range a.Items {
		id := appendKey(items, it.Name, it.Display)
		components := d.Items[it.Display].Components
		i := slices.IndexFunc(components, func(c registry.Component) bool { return c.Type == stackSize })
		if i < 0 || len(components[i].Wire) != 1 || components[i].Wire[0] != it.Stack {
			components = slices.Clone(components)
			if i < 0 {
				i = len(components)
				components = append(components, registry.Component{})
			}
			components[i] = registry.Component{Type: stackSize, Wire: []byte{it.Stack}}
			if d.DisplayStacks == nil {
				d.DisplayStacks = make([]uint8, len(a.Items))
			}
			d.DisplayStacks[index] = it.Stack
		}
		d.Items = append(d.Items, registry.Item{Key: it.Name, Block: it.Block, Remainder: registry.None, Entity: registry.None,
			Dye: registry.None, Components: components})
		if len(d.Dispense) > 0 {
			d.Dispense = append(d.Dispense, registry.Dispense{Sound: registry.None})
		}
		if int(it.Block) >= firstBlock && d.Blocks[it.Block].Item == registry.None {
			d.Blocks[it.Block].Item = id
		}
	}
	return nil
}

func newKey(r *registry.Registry, seen map[key.Key]bool, k key.Key) bool {
	if len(k) > 32767 || !k.Valid() || k[0] == ':' || k[len(k)-1] == ':' || r.ID(k) != registry.None || seen[k] {
		return false
	}
	seen[k] = true
	return true
}

func appendKey(r *registry.Registry, k key.Key, display registry.ID) registry.ID {
	id := registry.ID(len(r.Keys))
	r.ByKey[k] = id
	r.Keys = append(r.Keys, k)
	r.Display = append(r.Display, display)
	return id
}

func validProperties(props []registry.Property, count int) bool {
	names := map[string]bool{}
	product := 1
	for _, p := range props {
		if !word(p.Name) || names[p.Name] || len(p.Values) < 2 || len(p.Values) > count/product {
			return false
		}
		names[p.Name] = true
		product *= len(p.Values)
		values := make(map[string]bool, len(p.Values))
		for _, v := range p.Values {
			if !word(v) || values[v] {
				return false
			}
			values[v] = true
		}
	}
	return product == count
}

func word(s string) bool {
	return len(s) > 0 && len(s) <= 32767 && !strings.ContainsAny(s, "[]=:, /") && key.MC(s).Valid()
}
