package command

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// written shows the value of an argument in a short way.
func written(v any) string {
	switch v := v.(type) {
	case Bounds[int32]:
		return bounds(v)
	case Bounds[float64]:
		return bounds(v)
	case Owners:
		return fmt.Sprintf("%q %v %v", v.Name, v.Who != nil, v.All)
	case *nbt.Compound, *nbt.List:
		return nbt.Format(v)
	}
	return fmt.Sprint(v)
}

func bounds[T int32 | float64](b Bounds[T]) string {
	end := func(v *T) string {
		if v == nil {
			return ""
		}
		return fmt.Sprint(*v)
	}
	return end(b.Min) + ".." + end(b.Max)
}

func namesOf(names ...key.Key) func() []key.Key { return func() []key.Key { return names } }

// recipes are a kind of document that is read as its name or as what is written out.
var recipes = Document{Type: "recipe", Context: "test:cook", Registry: "test:recipe", Names: namesOf("test:soup", "test:bread"), Read: func(v any) (any, bool, error) {
	switch v {
	case key.Key("test:nothing"), key.Key("minecraft:weapon.x"), key.Key("minecraft:5"):
		return nil, false, nil
	case key.Key("test:mud"):
		return nil, true, errors.New("not to be eaten")
	case key.Key("test:sand"):
		return nil, true, Fail("test.sandy")
	}
	return v, true, nil
}}

func TestTypes(t *testing.T) {
	d, recent := testData(), testData()
	recent.Version.Protocol = documentedSlots
	for _, x := range []struct {
		name string
		kind Type
		// good has inputs and values, bad inputs and the key and the place of the failure.
		good, bad map[string]string
	}{
		{"int range", IntRange(), map[string]string{"5": "5..5", "5..": "5..", "..5": "..5", "-1..5": "-1..5", "3..3": "3..3"},
			map[string]string{"": "argument.range.empty 0", "..": "argument.range.empty 0", "5..1": "argument.range.swapped 0", "x": "argument.range.empty 0"}},
		{"float range", FloatRange(), map[string]string{"0.5": "0.5..0.5", "..0.25": "..0.25", "-1.5..5": "-1.5..5"}, map[string]string{"1.5..1": "argument.range.swapped 0"}},
		{"axes", Swizzle(), map[string]string{"x": "1", "xyz": "7", "zy": "6"}, map[string]string{"xx": "arguments.swizzle.invalid 2", "w": "arguments.swizzle.invalid 1", "xyzx": "arguments.swizzle.invalid 4"}},
		{"dimension", Dimensions(namesOf()), map[string]string{"the_end": "minecraft:the_end", "a:b/c": "a:b/c"}, map[string]string{"a:b:c": "argument.id.invalid 0"}},
		{"heightmap", Heightmaps(), map[string]string{"world_surface": "0", "motion_blocking_no_leaves": "3"}, map[string]string{"sea": "argument.enum.invalid 0", "": "argument.enum.invalid 0"}},
		{"score holder", ScoreHolder(d), map[string]string{"Alice": `"Alice" false false`, "#fake,name": `"#fake,name" false false`, "*": `"*" false true`, "@s": `"" true false`, "@e[limit=1]": `"" true false`},
			map[string]string{"@e": "argument.entity.toomany 2", "@x": "argument.entity.selector.unknown 1"}},
		{"score holders", ScoreHolders(d), map[string]string{"*": `"*" false true`, "@e": `"" true false`, "**": `"**" false false`}, nil},
		{"objective", Objective(func() []string { return nil }), map[string]string{"kills": "kills", "a.b-c": "a.b-c"}, nil},
		{"slot", ItemSlot(d), map[string]string{"container.53": "{container.53 [53]}", "hotbar.8": "{hotbar.8 [8]}", "inventory.0": "{inventory.0 [9]}", "weapon": "{weapon [98]}", "weapon.offhand": "{weapon.offhand [99]}",
			"armor.feet": "{armor.feet [100]}", "armor.head": "{armor.head [103]}", "armor.body": "{armor.body [105]}", "enderchest.26": "{enderchest.26 [226]}", "villager.7": "{villager.7 [307]}", "saddle": "{saddle [106]}",
			"horse.chest": "{horse.chest [499]}", "player.cursor": "{player.cursor [499]}", "horse.14": "{horse.14 [514]}", "player.crafting.3": "{player.crafting.3 [503]}", "contents": "{contents [0]}"},
			map[string]string{"container.54": "slot.unknown 12", "": "slot.unknown 0", "weapon.*": "slot.only_single_allowed 8", "mob.inventory.0": "slot.unknown 15", "5": "slot.unknown 1"}},
		{"slot since 26.3", ItemSlot(recent), map[string]string{"weapon": "{weapon [98]}"}, map[string]string{"container.54": "slot.unknown 0", "weapon.*": "slot.only_single_allowed 0"}},
		{"slots", ItemSlots(d), map[string]string{"weapon.*": "{weapon.* [98 99]}", "armor.*": "{armor.* [103 102 101 100 105]}", "player.crafting.*": "{player.crafting.* [500 501 502 503]}", "hotbar.*": "{hotbar.* [0 1 2 3 4 5 6 7 8]}", "saddle": "{saddle [106]}"},
			map[string]string{"*": "slot.unknown 1"}},
		{"function", Functions(namesOf(), namesOf()), map[string]string{"a:b/c": "a:b/c", "#load": "#minecraft:load", "x": "minecraft:x"}, map[string]string{"##x": "command.expected.separator 1", "a:b:c": "argument.id.invalid 0"}},
		{"document", Documents(recipes), map[string]string{"test:soup": "test:soup", "{a:1,b:[1,2]}": "{a:1,b:[1,2]}", "[1]": "[1]", `"test:soup"`: "test:soup", "+5": "5"},
			map[string]string{"test:nothing": "argument.resource_or_id.no_such_element 12", "test:mud run": "argument.resource_or_id.failed_to_parse 8", "test:sand": "test.sandy -1", "{a:": "snbt.parser.expected_unquoted_string 3", "5": "argument.resource_or_id.no_such_element 1", "#a": "snbt.parser.expected_unquoted_string 0"}},
		{"slot source", SlotSources(d, recipes), map[string]string{"weapon.*": "{weapon.* [98 99]}", "test:soup": "test:soup", "{a:1}": "{a:1}"},
			map[string]string{"weapon.x": "argument.resource_or_id.no_such_element 8"}},
		{"tag", Tag(), map[string]string{"5": "5", "{a:1}": "{a:1}", "'x y'": "x y", "[1,2]": "[1,2]"},
			map[string]string{"": "snbt.parser.expected_unquoted_string 0", "{a:1": "argument.literal.incorrect 4", `{"":1}`: "argument.literal.incorrect 5", "{a:{'' :1 }}": "argument.literal.incorrect 10", `{"":"x" ,a:2}`: "snbt.parser.empty_key 7", `{"":-1.5,a:2}`: "argument.literal.incorrect 8", `{"":x}`: "argument.literal.incorrect 5",
				`{"":1b}`: "snbt.parser.empty_key 6", `{"":{a:1}}`: "snbt.parser.empty_key 9", `{"":[I;1]}`: "snbt.parser.empty_key 9", `{"":true}`: "argument.literal.incorrect 8", `{"":0x1}`: "argument.literal.incorrect 7"}},
		{"path", Paths(), map[string]string{"a.b[0]": "a.b[0]", `"a b".c{d:1}`: `"a b".c{d:1}`, "a[{x:1}].": "a[{x:1}]"}, map[string]string{
			"": "arguments.nbtpath.node.invalid 0", `""`: "arguments.nbtpath.node.invalid 2", "a..b": "arguments.nbtpath.node.invalid 2", "a[0]b": "parsing.expected 4", "a{": "argument.literal.incorrect 2"}},
	} {
		root := Root().Then(Word("x").Then(Arg("v", x.kind).Do(func(*Context) (int, error) { return 0, nil })))
		for input, want := range x.good {
			c, err := Parse(root, "x "+input, level(4))
			if err != nil {
				t.Errorf("%s %q: %v", x.name, input, err)
				continue
			}
			equal(t, x.name+" "+input, written(Value[any](c, "v")), want)
		}
		for input, want := range x.bad {
			r := &Reader{line: input}
			_, failure := Arg("v", x.kind).read(r, level(4))
			if failure == nil {
				t.Errorf("%s takes %q", x.name, input)
				continue
			}
			equal(t, x.name+" "+input, fmt.Sprint(failure.Key, " ", failure.At), want)
		}
	}
}

func TestSuggestionsOfTypes(t *testing.T) {
	d := testData()
	some := func() []string { return []string{"kills", "deaths"} }
	for _, x := range []struct {
		kind        Type
		input, want string
		asks        bool // whether clients have to ask the server
	}{
		{IntRange(), "", "", false}, {Swizzle(), "", "", false}, {Heightmaps(), "mo", "motion_blocking motion_blocking_no_leaves", false}, {Dimensions(namesOf("minecraft:overworld", "a:void")), "", "a:void minecraft:overworld", false},
		{Dimensions(namesOf("minecraft:overworld", "a:void")), "ov", "minecraft:overworld", false}, {Objective(some), "", "deaths kills", false}, {Objective(some), "k", "kills", false},
		{Functions(namesOf("a:b", "c:d"), namesOf("e:f")), "", "#e:f a:b c:d", true}, {Functions(namesOf("a:b", "c:d"), namesOf("e:f")), "#", "#e:f", true}, {Functions(namesOf("a:b", "c:d"), namesOf("e:f")), "c", "c:d", true},
		{Documents(recipes), "test:", "test:bread test:soup", true}, {ScoreHolder(d), "Al", "Alice", true}, {ScoreHolders(d), "Al", "Alice", true},
		{ItemSlot(d), "weapo", "weapon weapon.mainhand weapon.offhand", false}, {ItemSlots(d), "weapo", "weapon weapon.* weapon.mainhand weapon.offhand", false},
	} {
		node := Arg("v", x.kind)
		_, list := Suggest(Root().Then(Word("x").Then(node)), "x "+x.input, level(4), []string{"Alice", "Bob"})
		words := make([]string, len(list))
		for i, s := range list {
			words[i] = s.Text
		}
		equal(t, string(x.kind.Spec().Type)+" "+x.input, strings.Join(words, " "), x.want)
		equal(t, string(x.kind.Spec().Type)+" asks", node.Hinted(), x.asks)
	}
	if !Arg("v", Int()).Hint(func(*Completion) {}).Hinted() || Arg("v", Int()).Hinted() {
		t.Error("a hint asks the server")
	}
}

// What clients of some versions do not know may not be in the tree they get.
func TestTypesOfVersions(t *testing.T) {
	d := testData()
	equal(t, "without a registry", HasType(d, "item_slots"), false)
	equal(t, "before 26.3", ItemSlots(d).Spec(), Spec{Type: "minecraft:item_slots"})
	const types = "minecraft:command_argument_type"
	d.Reg[types] = &registry.Registry{Name: types, ByKey: map[key.Key]registry.ID{"minecraft:slot_source": 0}}
	equal(t, "a known type", HasType(d, "slot_source"), true)
	equal(t, "an unknown type", HasType(d, "item_slots"), false)
	equal(t, "since 26.3", SlotSources(d, Document{Type: "slot_source", Context: "minecraft:command_slot_source"}).Spec(), Spec{Type: "minecraft:slot_source", Registry: "minecraft:command_slot_source"})
	equal(t, "one slot", ItemSlot(d).Spec(), Spec{Type: "minecraft:item_slot"})
	for protocol, want := range map[int32]string{movedVillagers - 1: "villager.0", movedVillagers: "mob.inventory.0"} {
		d.Version.Protocol = protocol
		names := slotsOf(d)
		equal(t, "a villager", slices.Contains(names.names, want), true)
		equal(t, "one name for it", slices.Contains(names.names, "villager.0") != slices.Contains(names.names, "mob.inventory.0"), true)
	}
	equal(t, "one holder", ScoreHolder(d).Spec().Flags, 0)
	equal(t, "several holders", ScoreHolders(d).Spec().Flags, 1)
	equal(t, "document", Documents(recipes).Spec(), Spec{Type: "minecraft:recipe", Registry: "test:cook"})
}

func TestWhole(t *testing.T) {
	for v, want := range map[float64][2]int64{
		1.9: {1, 1}, -1.5: {-1, -2}, 0: {0, 0}, 1e10: {1e10, math.MaxInt32}, -1e10: {-1e10, math.MinInt32}, 1e300: {math.MaxInt64, math.MaxInt32}, -1e300: {math.MinInt64, math.MinInt32},
		math.Inf(1): {math.MaxInt64, math.MaxInt32}, math.Inf(-1): {math.MinInt64, math.MinInt32}, 1 << 63: {math.MaxInt64, math.MaxInt32}, 2147483647.5: {math.MaxInt32, math.MaxInt32},
	} {
		equal(t, fmt.Sprint("whole ", v), Whole(v), want[0])
		equal(t, fmt.Sprint("floor ", v), int64(Floor(v)), want[1])
	}
	equal(t, "what is no number", Whole(math.NaN()), 0)
	equal(t, "what is no number", Floor(math.NaN()), 0)
}
