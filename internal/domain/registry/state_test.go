package registry

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func testData() *Data {
	flags := []string{"true", "false"}
	d := &Data{
		Blocks: []Block{
			{Key: "minecraft:air", Class: "AirBlock"},
			{Key: "minecraft:oak_stairs", Class: "StairBlock", First: 1, Default: 8, Props: []Property{
				{Name: "facing", Values: []string{"north", "south", "west", "east"}, Stride: 4},
				{Name: "half", Values: []string{"top", "bottom"}, Stride: 2},
				{Name: "waterlogged", Values: flags, Stride: 1},
			}},
			{Key: "minecraft:cobweb", Class: "WebBlock", First: 17, Default: 17},
			{Key: "minecraft:oak_leaves", Class: "LeavesBlock", First: 18, Default: 18},
		},
		Tags: map[key.Key]map[key.Key][]ID{"minecraft:block": {"minecraft:some": {0, 2}}},
	}
	blocks := &Registry{Name: "minecraft:block", ByKey: map[key.Key]ID{}}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		blocks.Keys = append(blocks.Keys, b.Key)
		blocks.ByKey[b.Key] = ID(i)
		for range b.Count() {
			d.States = append(d.States, StateInfo{Block: ID(i)})
		}
	}
	d.Reg = map[key.Key]*Registry{"minecraft:block": blocks}
	return d
}

func TestStateArithmetic(t *testing.T) {
	d := testData()
	b := &d.Blocks[1]
	if b.Count() != 16 || d.Blocks[0].Count() != 1 {
		t.Fatalf("counts %d and %d", b.Count(), d.Blocks[0].Count())
	}
	for s := b.First; s < b.First+b.Count(); s++ {
		again := b.Default
		for i, p := range b.Props {
			v, ok := b.Value(s, p.Name)
			if !ok || v != p.Values[b.Index(s, i)] {
				t.Fatalf("state %d: %s is %q", s, p.Name, v)
			}
			if again, ok = b.With(again, p.Name, v); !ok {
				t.Fatalf("state %d: cannot set %s to %s", s, p.Name, v)
			}
		}
		text := string(d.AppendState(nil, s))
		parsed, err := d.ParseState(text)
		if again != s || parsed != s || err != nil || d.BlockOf(s) != b {
			t.Fatalf("state %d gives %d by properties, %d from %q (%v)", s, again, parsed, text, err)
		}
	}
	if _, ok := b.With(1, "facing", "up"); ok {
		t.Error("facing=up was accepted")
	}
	if _, ok := b.With(1, "axis", "x"); ok {
		t.Error("axis was accepted")
	}
	if _, ok := b.Value(1, "axis"); ok {
		t.Error("axis has a value")
	}
}

func TestParseState(t *testing.T) {
	d := testData()
	for text, want := range map[string]string{
		"air":                                   "minecraft:air",
		"minecraft:air[]":                       "minecraft:air",
		"oak_stairs":                            "minecraft:oak_stairs[facing=south,half=bottom,waterlogged=false]",
		"oak_stairs[ half = top , facing=east]": "minecraft:oak_stairs[facing=east,half=top,waterlogged=false]",
	} {
		s, err := d.ParseState(text)
		if got := string(d.AppendState(nil, s)); err != nil || got != want {
			t.Errorf("%q is %s (%v), want %s", text, got, err, want)
		}
	}
	for text, part := range map[string]string{
		"":                                      "unknown block",
		"other:air":                             "other:air",
		"oak_stairs[half=top":                   "]",
		"oak_stairs[half=side]":                 "side",
		"oak_stairs[axis=x]":                    "axis",
		"oak_stairs[half=top,half=top]":         "twice",
		"oak_stairs[half]":                      "no value",
		"oak_stairs[half=top]]":                 "top]",
		"oak_stairs[facing=east,,waterlogged=]": "no property",
	} {
		if _, err := d.ParseState(text); err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("%q gives %v, want an error with %q", text, err, part)
		}
	}
}

func TestLookups(t *testing.T) {
	d := testData()
	blocks := d.Reg["minecraft:block"]
	if d.ID("minecraft:block", "minecraft:cobweb") != 2 || d.ID("minecraft:block", "a:b") != None || d.ID("a:b", "minecraft:air") != None {
		t.Error("wrong ids")
	}
	if blocks.Key(2) != "minecraft:cobweb" || blocks.Key(None) != "" || blocks.Key(4) != "" || (*Registry)(nil).Key(0) != "" {
		t.Error("wrong keys")
	}
	if !d.Tagged("minecraft:block", "minecraft:some", 2) || d.Tagged("minecraft:block", "minecraft:some", 1) || d.Tagged("a:b", "a:b", 0) {
		t.Error("wrong tags")
	}
}

func TestFreshTags(t *testing.T) {
	d := testData()
	is := func(when string, sorted, listed []ID) {
		t.Helper()
		if got := d.TagsOf("minecraft:block")["minecraft:some"]; !slices.Equal(got, sorted) {
			t.Errorf("%s the tag holds %v, want %v", when, got, sorted)
		}
		if got := d.InOrder("minecraft:block", "minecraft:some"); !slices.Equal(got, listed) {
			t.Errorf("%s the tag lists %v, want %v", when, got, listed)
		}
	}
	is("at first", []ID{0, 2}, []ID{0, 2})
	tags := func(ids ...ID) map[key.Key]map[key.Key][]ID {
		return map[key.Key]map[key.Key][]ID{"minecraft:block": {"minecraft:some": ids}}
	}
	d.Renew(&Fresh{Order: tags(2, 0)})
	is("with an order", []ID{0, 2}, []ID{2, 0})
	d.Renew(&Fresh{Tags: tags(1, 2, 3), Order: tags(3, 1, 2)})
	is("read again", []ID{1, 2, 3}, []ID{3, 1, 2})
	if !d.Tagged("minecraft:block", "minecraft:some", 3) || d.Tagged("minecraft:block", "minecraft:some", 0) {
		t.Error("the wrong blocks are tagged")
	}
	d.Renew(&Fresh{Tags: tags(1, 3)})
	is("sorted in its files", []ID{1, 3}, []ID{1, 3})
}

func TestDefaultClock(t *testing.T) {
	d := testData()
	if d.DefaultClock(0) != None {
		t.Error("a clock without any registry")
	}
	d.Reg["minecraft:dimension_type"] = &Registry{Values: []*nbt.Compound{nbt.NewCompound().Put("default_clock", "a:sun"), nbt.NewCompound(), nil, nbt.NewCompound().Put("default_clock", "a:none")}}
	if d.DefaultClock(0) != None {
		t.Error("a clock without their registry")
	}
	d.Reg["minecraft:world_clock"] = &Registry{ByKey: map[key.Key]ID{"a:moon": 0, "a:sun": 1}}
	for dimension, want := range map[ID]ID{0: 1, 1: None, 2: None, 3: None, 4: None, None: None} {
		if got := d.DefaultClock(dimension); got != want {
			t.Errorf("dimension %d follows clock %d, want %d", dimension, got, want)
		}
	}
}

func TestRuleLookups(t *testing.T) {
	d := &Data{
		Fuels:        []Fuel{{Item: 2, Ticks: 100}, {Item: 5, Ticks: 300}, {Item: 9, Ticks: 1600}},
		Composts:     []Compost{{Item: 5, Chance: 0.3}},
		BrewingFuels: []BrewingFuel{{Item: 7, Uses: 20}},
	}
	for item := range ID(11) {
		f, ok := d.Fuel(item)
		if want := map[ID]int32{2: 100, 5: 300, 9: 1600}[item]; f.Ticks != want || ok != (want != 0) {
			t.Errorf("item %d burns for %d ticks (%v), want %d", item, f.Ticks, ok, want)
		}
	}
	if c, ok := d.Compost(5); !ok || c.Chance != 0.3 {
		t.Errorf("compost %v %v", c, ok)
	}
	if f, ok := d.BrewingFuel(7); !ok || f.Uses != 20 {
		t.Errorf("brewing fuel %v %v", f, ok)
	}
	if _, ok := d.Compost(None); ok {
		t.Error("no item composts")
	}
	axe := Transform{Changes: []BlockChange{{From: 1, To: 10}, {From: 4, To: 40}}}
	if c, ok := axe.Change(4); !ok || c.To != 40 {
		t.Errorf("change of block 4 is %v %v", c, ok)
	}
	if _, ok := axe.Change(3); ok {
		t.Error("block 3 changes")
	}
	if n := testing.AllocsPerRun(100, func() { d.Fuel(5); axe.Change(4) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestStateHelpersDoNotAllocate(t *testing.T) {
	d := testData()
	buf := make([]byte, 0, 128)
	sum := 0
	allocs := testing.AllocsPerRun(100, func() {
		for s := range State(len(d.States)) {
			b := d.BlockOf(s)
			if next, ok := b.With(s, "half", "top"); ok {
				v, _ := b.Value(next, "facing")
				sum += len(v) + b.Index(next, 0)
			}
			if d.Tagged("minecraft:block", "minecraft:some", d.States[s].Block) {
				sum++
			}
			buf = d.AppendState(buf[:0], s)
			sum += len(buf) + int(d.ID("minecraft:block", b.Key))
		}
	})
	if allocs != 0 || sum == 0 {
		t.Errorf("%v allocations", allocs)
	}
}

func BenchmarkWithIndex(b *testing.B) {
	d := testData()
	stairs := &d.Blocks[1]
	s := stairs.Default
	for i := 0; b.Loop(); i++ {
		s = stairs.WithIndex(s, 0, i&3)
	}
}
