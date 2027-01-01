package versionpack

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func pluginEntries() Additions {
	return Additions{
		Blocks: []AddedBlock{{
			Name: "example:lamp", First: 11, Default: 13,
			Props:  []registry.Property{{Name: "axis", Values: []string{"x", "y", "z"}}, {Name: "lit", Values: []string{"true", "false"}}},
			States: []AddedState{{1, 4, 10}, {1, 4, 0}, {2, 4, 12}, {2, 4, 0}, {3, 4, 14}, {3, 4, 0}},
		}},
		Items: []AddedItem{{"example:lamp", 1, 4, 16}, {"example:wand", 1, registry.None, 7}},
	}
}

func TestPluginEntries(t *testing.T) {
	files := smallBundle()
	files["data/example/tags/block/lamps.json"] = `{"values":["example:lamp"]}`
	files["data/example/tags/item/lights.json"] = `{"values":["example:wand","example:lamp","oak_log"]}`
	o := writeOptions(t, smallPack().encode(), encodeBundle(files))
	o.Added = pluginEntries()
	d, err := Load(o)
	if err != nil {
		t.Fatal(err)
	}
	b := d.BlockOf(16)
	equal(t, "block", b.Key, key.Key("example:lamp"))
	equal(t, "item", b.Item, registry.ID(2))
	equal(t, "placed block", d.Items[2].Block, registry.ID(4))
	equal(t, "standalone item", d.Items[3].Block, registry.None)
	equal(t, "components", d.Items[2].Components, d.Items[1].Components)
	equal(t, "original limit", d.Items[1].Components[0].Wire, []byte{16})
	equal(t, "wand limit", d.Items[3].Components[0].Wire, []byte{7})
	equal(t, "override", d.DisplayStacks, []uint8{0, 7})
	equal(t, "no inherited behavior", d.Items[3].Transformer, "")
	equal(t, "default", b.Default, registry.State(13))
	equal(t, "new light", d.States[13].Light, uint8(12))
	equal(t, "new hardness", d.States[13].Hardness, float32(4))
	equal(t, "original light", d.States[2].Light, uint8(0))
	equal(t, "original state", string(d.AppendState(nil, 7)), "minecraft:chest[axis=y,waterlogged=false]")
	equal(t, "added state", string(d.AppendState(nil, 16)), "example:lamp[axis=z,lit=false]")
	for i := b.First; i < b.First+b.Count(); i++ {
		s, err := d.ParseState(string(d.AppendState(nil, i)))
		if err != nil || s != i {
			t.Fatalf("state %d came back as %d, %v", i, s, err)
		}
		equal(t, "untransformed", d.Turns.Turn(i), i)
		equal(t, "display", d.ClientState(i), o.Added.Blocks[0].States[i-b.First].Display)
	}
	equal(t, "client bits after passing 16 states", d.StateBits, uint8(4))
	equal(t, "vanilla log", d.ClientState(1), registry.State(1))
	equal(t, "client item count", d.Reg["minecraft:item"].ClientCount(), 2)
	equal(t, "client item", d.Reg["minecraft:item"].ClientID(3), registry.ID(1))
	equal(t, "client block", d.Reg["minecraft:block"].ClientID(4), registry.ID(1))
	equal(t, "blocks tag", d.TagsOf("minecraft:block")["example:lamps"], []registry.ID{4})
	fresh, err := Reload(o, d)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "items after reload", fresh.Tags["minecraft:item"]["example:lights"], []registry.ID{1, 2, 3})
	equal(t, "reload never appends twice", len(d.States), 17)
}

func TestBadPluginEntriesAreAtomic(t *testing.T) {
	d, err := loadSmall(t, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Additions){
		"malformed":          func(a *Additions) { a.Blocks[0].Name = "BAD:Key" },
		"vanilla":            func(a *Additions) { a.Blocks[0].Name = "minecraft:oak_log" },
		"repeated":           func(a *Additions) { a.Items[1].Name = a.Items[0].Name },
		"gap":                func(a *Additions) { a.Blocks[0].First++ },
		"overlap":            func(a *Additions) { a.Blocks[0].First-- },
		"default":            func(a *Additions) { a.Blocks[0].Default = 10 },
		"missing states":     func(a *Additions) { a.Blocks[0].States = nil },
		"wrong product":      func(a *Additions) { a.Blocks[0].Props = a.Blocks[0].Props[:1] },
		"duplicate property": func(a *Additions) { a.Blocks[0].Props[0].Name = "lit" },
		"duplicate value":    func(a *Additions) { a.Blocks[0].Props[0].Values[1] = "x" },
		"invalid value":      func(a *Additions) { a.Blocks[0].Props[0].Values[1] = "x,lit=" },
		"loop":               func(a *Additions) { a.Blocks[0].States[0].Display = 11 },
		"light":              func(a *Additions) { a.Blocks[0].States[0].Light = 16 },
		"hardness":           func(a *Additions) { a.Blocks[0].States[0].Hardness = float32(math.NaN()) },
		"no stack":           func(a *Additions) { a.Items[0].Stack = 0 },
		"too many":           func(a *Additions) { a.Items[1].Stack = 100 },
		"air":                func(a *Additions) { a.Items[1].Display = 0 },
		"no item":            func(a *Additions) { a.Items[1].Display = 2 },
		"no block":           func(a *Additions) { a.Items[1].Block = 5 },
		"negative":           func(a *Additions) { a.Items[1].Block = -2 },
	} {
		t.Run(name, func(t *testing.T) {
			a := pluginEntries()
			change(&a)
			if err := a.apply(d); err == nil {
				t.Fatal("accepted invalid addition")
			}
			equal(t, "states", len(d.States), 11)
			equal(t, "blocks", len(d.Blocks), 4)
			equal(t, "items", len(d.Items), 2)
			equal(t, "block id", d.ID("minecraft:block", "example:lamp"), registry.None)
			equal(t, "item id", d.ID("minecraft:item", "example:lamp"), registry.None)
		})
	}
}

func TestLastPluginState(t *testing.T) {
	d, err := loadSmall(t, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.States = append(d.States, make([]registry.StateInfo, maxStates-1-len(d.States))...)
	a := Additions{Blocks: []AddedBlock{{Name: "example:last", First: maxStates - 1, Default: maxStates - 1, States: []AddedState{{Display: 1}}}}}
	if err := a.apply(d); err != nil {
		t.Fatal(err)
	}
	equal(t, "last", d.ClientState(maxStates-1), registry.State(1))
	a.Blocks[0].Name, a.Blocks[0].First, a.Blocks[0].Default = "example:overflow", maxStates, maxStates
	if err := a.apply(d); err == nil {
		t.Fatal("accepted 65537 states")
	}
}
