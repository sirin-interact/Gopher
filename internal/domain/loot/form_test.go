package loot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// formed returns tables that read commands as versions up to 26.2 do, or later ones.
func formed(t *testing.T, since26_3 bool) *Tables {
	d := itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "dirt"}, itemtest.Spec{Name: "sand"})
	itemtest.Tag(d, "item", "two", "dirt", "sand")
	yes, no, five, one := `{"type":"random_chance","chance":1}`, `{"type":"random_chance","chance":0}`, `{"type":"set_count","count":5}`, `{"type":"set_count","count":1,"add":true}`
	itemtest.Files(d, map[string]string{
		"data/t/predicate/yes.json": yes, "data/t/predicate/no.json": no, "data/t/item_modifier/five.json": five, "data/t/item_modifier/one.json": one,
		"data/t/slot_source/s0.json": `{"type":"slot_range","slots":"container.0"}`, "data/t/slot_source/s1.json": `{"type":"slot_range","slots":"container.1"}`,
		"data/t/tags/predicate/yn.json": `{"values":["t:yes","t:no"]}`, "data/t/tags/predicate/yy.json": `{"values":["t:yes",{"id":"t:nothing","required":false},{"id":"#t:nothing","required":false}]}`,
		"data/t/tags/item_modifier/both.json": `{"values":["t:five","t:one"]}`, "data/t/tags/slot_source/two.json": `{"values":["t:s0","#t:more"]}`, "data/t/tags/slot_source/more.json": `{"values":["t:s1"]}`,
	})
	l := tables(t, d)
	l.modern, l.lines = since26_3, oldForm
	if since26_3 {
		l.lines = newForm
	}
	return l
}

// The answers are those of the official servers. "" is a mistake, and - is something that was not asked. The names type, modifier and
// condition stand for function or condition, functions and conditions before 26.3.
func TestFormsOfConditions(t *testing.T) {
	const yes, no = `{type:"random_chance",chance:1}`, `{type:"random_chance",chance:0}`
	for _, c := range []struct{ text, before, since string }{
		{yes, "true", "true"}, {"[" + yes + "]", "true", ""}, {"[" + yes + "," + no + "]", "false", ""}, {"[[" + yes + "]]", "true", ""}, {"[]", "true", ""}, {`["t:yes"]`, "", ""}, {`["#t:yy"]`, "", ""},
		{`{type:"all_of",terms:[` + yes + "," + no + "]}", "false", "false"}, {`{type:"all_of",terms:` + yes + "}", "", "true"}, {`{type:"all_of",terms:[[` + yes + "]," + yes + "]}", "true", ""},
		{`{type:"all_of",terms:"t:yes"}`, "", "true"}, {`{type:"all_of",terms:["t:yes","t:no"]}`, "", "false"}, {`{type:"all_of",terms:["t:yes",` + yes + "]}", "", "true"},
		{`{type:"all_of",terms:"#t:yn"}`, "", "false"}, {`{type:"all_of",terms:"#t:yy"}`, "", "true"}, {`{type:"all_of",terms:["#t:yy"]}`, "", ""}, {`{type:"all_of",terms:"#t:nothing"}`, "", ""}, {`{type:"all_of",terms:[]}`, "true", "true"}, {`{type:"all_of"}`, "", ""},
		{`{type:"any_of",terms:[[` + yes + "," + no + "]," + no + "]}", "false", ""}, {`{type:"any_of",terms:"#t:yn"}`, "", "true"}, {`{type:"any_of",terms:[]}`, "false", "false"}, {`{type:"any_of"}`, "", ""},
		{`{type:"inverted",term:` + no + "}", "true", "true"}, {`{type:"inverted",term:[` + yes + "," + no + "]}", "true", ""}, {`{type:"inverted",term:"t:no"}`, "", "true"}, {`{type:"inverted",term:"#t:yn"}`, "", ""},
		{`{type:"reference",name:"t:yes"}`, "true", ""}, {`{chance:1}`, "", ""}, {`{}`, "", ""},
		{`{type:"value_check",value:1,range:1}`, "true", ""}, {`{type:"int_value_check",value:1,test:1}`, "", "true"}, {`{type:"int_value_check",value:1,range:1}`, "", ""}, {`{type:"entity_properties",entity:"this"}`, "true", "true"}, {`{type:"float_value_check",value:1,test:{min:3}}`, "", "false"},
		{`{type:"match_block"}`, "", "false"}, {`{type:"block_state_property"}`, "", ""}, {`{type:"entity_properties",entity:"killer",predicate:{}}`, "", ""}, {`{type:"entity_properties",entity:"attacker",predicate:{}}`, "false", "false"},
	} {
		for since26_3, want := range map[bool]string{false: c.before, true: c.since} {
			l := formed(t, since26_3)
			got := ""
			if holds, err := l.Predicate(snbt(t, asBefore(c.text, since26_3, "condition"))); err == nil {
				got = fmt.Sprint(holds(&Context{Rand: newRand()}))
			}
			if got != want {
				t.Errorf("%s since 26.3 %v: %q, want %q", c.text, since26_3, got, want)
			}
		}
	}
	if _, err := formed(t, false).Predicate(snbt(t, yes)); err == nil {
		t.Errorf("%s is a predicate before 26.3", yes)
	}
}

// asBefore writes a document in the form that it had up to 26.2.
func asBefore(text string, since26_3 bool, key string) string {
	if since26_3 {
		return text
	}
	return strings.NewReplacer(`{type:"random_chance"`, `{condition:"random_chance"`, `{type:"killed`, `{condition:"killed`, "{type:", "{"+key+":", "condition:", "conditions:", "modifier:", "functions:").Replace(text)
}

func TestFormsOfModifiers(t *testing.T) {
	const yes, no, five, one = `{type:"random_chance",chance:1}`, `{type:"random_chance",chance:0}`, `{type:"set_count",count:5}`, `{type:"set_count",count:1,add:true}`
	when := func(c string) string { return `{type:"set_count",count:5,condition:` + c + "}" }
	for _, c := range []struct {
		text          string
		before, since int32 // of nine stones, 0 for a mistake
	}{
		{five, 5, 5}, {"[" + five + "," + one + "]", 6, 6}, {"[[" + five + "]," + one + "]", 0, 0}, {"[]", 9, 9}, {`["t:five","t:one"]`, 0, 6}, {"[" + five + `,"t:one"]`, 0, 6}, {`["#t:both"]`, 0, 0},
		{`{type:"reference",name:"t:five"}`, 5, 0}, {`{type:"sequence",functions:` + five + "}", 0, 5}, {`{type:"sequence",functions:[` + five + "," + one + "]}", 6, 6},
		{`{type:"sequence",functions:[[` + five + "]]}", 0, 0}, {`{type:"sequence",functions:"t:five"}`, 0, 5}, {`{type:"sequence",functions:"#t:both"}`, 0, 6}, {`{type:"sequence",functions:[]}`, 9, 9},
		{`{type:"sequence",modifiers:[` + five + "]}", 0, 0}, {`{type:"sequence"}`, 0, 0},
		{`{type:"filtered",item_filter:{},on_pass:` + five + "}", 5, 5}, {`{type:"filtered",item_filter:{},on_pass:[` + five + "," + one + "]}", 6, 6}, {`{type:"filtered",item_filter:{},on_pass:[[` + five + "]]}", 0, 0},
		{`{type:"filtered",item_filter:{},on_pass:"t:five"}`, 0, 5}, {`{type:"filtered",item_filter:{},on_pass:"#t:both"}`, 0, 6}, {`{type:"modify_contents",component:"container"}`, 0, 0}, {`{type:"filtered",item_filter:{},modifier:` + five + "}", 9, 9},
		{when(yes), 0, 5}, {when(no), 0, 9}, {when("[" + yes + "]"), 5, 0}, {when("[[" + no + "]]"), 9, 0}, {when(`"t:no"`), 0, 9}, {when(`["t:no"]`), 0, 0}, {when(`"#t:yn"`), 0, 0}, {when("[]"), 5, 0},
	} {
		for since26_3, want := range map[bool]int32{false: c.before, true: c.since} {
			l := formed(t, since26_3)
			got := int32(0)
			if apply, err := l.Modifier(snbt(t, asBefore(c.text, since26_3, "function"))); err == nil {
				got = apply(&Context{Rand: newRand()}, item.Stack{Item: l.items.Item("minecraft:stone"), Count: 9}).Count
			}
			if got != want {
				t.Errorf("%s since 26.3 %v: %d, want %d", c.text, since26_3, got, want)
			}
		}
	}
	// A field of the other form says nothing.
	for since26_3, text := range map[bool]string{false: `{function:"set_count",count:5,condition:` + no + "}", true: `{type:"set_count",count:5,conditions:` + no + "}"} {
		l := formed(t, since26_3)
		apply, err := l.Modifier(snbt(t, text))
		if err != nil || apply(&Context{Rand: newRand()}, item.Stack{Item: l.items.Item("minecraft:stone"), Count: 9}).Count != 5 {
			t.Errorf("%s since 26.3 %v: %v", text, since26_3, err)
		}
	}
	// Names in quotes come from cmds, which asks for them only since 26.3.
	l := formed(t, true)
	for name, want := range map[any]int32{"t:five": 5, "#t:both": 6, key.Key("t:five"): 5} {
		apply, err := l.Modifier(name)
		if err != nil || apply(&Context{Rand: newRand()}, item.Stack{Item: l.items.Item("minecraft:stone"), Count: 9}).Count != want {
			t.Errorf("%v: %v", name, err)
		}
	}
}

func TestFormsOfTables(t *testing.T) {
	const yes, no, five, one = `{type:"random_chance",chance:1}`, `{type:"random_chance",chance:0}`, `{type:"set_count",count:5}`, `{type:"set_count",count:1,add:true}`
	for _, c := range []struct {
		field         string
		before, since int // stones, -1 for a mistake
	}{
		{"modifier:" + five, -1, 5}, {"modifier:[" + five + "," + one + "]", 6, 6}, {"modifier:[[" + five + "]," + one + "]", 6, -1}, {`modifier:"t:five"`, -1, 5}, {`modifier:["t:five","t:one"]`, -1, 6}, {`modifier:"#t:both"`, -1, 6}, {"modifier:[]", 1, 1},
	} {
		for since26_3, want := range map[bool]int{false: c.before, true: c.since} {
			for _, place := range []string{"{%s,pools:[{rolls:1,entries:[{%s}]}]}", "{pools:[{%s,rolls:1,entries:[{%s}]}]}", "{pools:[{rolls:1,entries:[{%s,%s}]}]}"} {
				text := asBefore(fmt.Sprintf(place, c.field, `name:"stone",type:"item"`), since26_3, "function")
				if got := countOf(t, formed(t, since26_3), text); got != want {
					t.Errorf("%s since 26.3 %v: %d, want %d", text, since26_3, got, want)
				}
			}
		}
	}
	const entry = `{pools:[{rolls:1,entries:[{type:"tag",%s}]}]}`
	for _, c := range []struct {
		fields        string
		before, since int
	}{
		{`name:"t:two",expand:false`, 0, -1}, {`name:"two",expand:false`, 2, -1}, {`name:"two",expand:true`, 1, -1}, {`name:"two"`, -1, -1}, {`name:"#two",expand:false`, -1, -1}, {`name:["dirt","sand"],expand:false`, -1, -1},
		{`items:"#two"`, -1, 2}, {`items:"#two",expand:true`, -1, 1}, {`items:["dirt","sand"]`, -1, 2}, {`items:"dirt"`, -1, 1}, {`items:"t:dirt"`, -1, -1},
	} {
		for since26_3, want := range map[bool]int{false: c.before, true: c.since} {
			if got := countOf(t, formed(t, since26_3), fmt.Sprintf(entry, c.fields)); got != want {
				t.Errorf("%s since 26.3 %v: %d, want %d", c.fields, since26_3, got, want)
			}
		}
	}
}

// countOf rolls a table and counts the items, or returns -1 for a mistake.
func countOf(t *testing.T, l *Tables, text string) (n int) {
	table, err := l.Read(snbt(t, text))
	if err != nil {
		return -1
	}
	stacks, err := l.RollTable(nil, table, &Context{Rand: newRand()})
	if err != nil {
		t.Errorf("%s: %v", text, err)
	}
	for _, s := range stacks {
		n += int(s.Count)
	}
	return n
}

func TestFormsOfSlotSources(t *testing.T) {
	const s0, s1 = `{type:"slot_range",slots:"container.0"}`, `{type:"slot_range",slots:"container.1"}`
	for _, c := range []struct {
		text          string
		before, since int // -1 for a mistake
	}{
		{s0, 1, 1}, {"[" + s0 + "," + s1 + "]", 2, 2}, {"[[" + s0 + "]," + s1 + "]", 2, -1}, {"[]", 0, 0}, {`["t:s0","t:s1"]`, -1, 2}, {`["t:s0",` + s1 + "]", -1, 2}, {`["#t:two"]`, -1, -1},
		{`{type:"group",terms:` + s0 + "}", -1, 1}, {`{type:"group",terms:[` + s0 + "," + s1 + "]}", 2, 2}, {`{type:"group",terms:[[` + s0 + "]]}", 1, -1}, {`{type:"group",terms:"#t:two"}`, -1, 2}, {`{type:"group"}`, -1, -1},
		{`{type:"filtered",item_filter:{},slot_source:[` + s0 + "," + s1 + "]}", 2, 2}, {`{type:"filtered",item_filter:{},slot_source:"t:s0"}`, -1, 1}, {`{type:"filtered",item_filter:{},slot_source:"#t:two"}`, -1, 2},
		{`{type:"reference",name:"t:s0"}`, -1, -1},
	} {
		for since26_3, want := range map[bool]int{false: c.before, true: c.since} {
			l := formed(t, since26_3)
			got := -1
			if from, err := l.Slots(snbt(t, c.text)); err == nil {
				got = 0
				stone := item.Stack{Item: l.items.Item("minecraft:stone"), Count: 1}
				for range from(&Context{Rand: newRand(), Container: shown{stone, stone, stone}}) {
					got++
				}
			}
			if got != want {
				t.Errorf("%s since 26.3 %v: %d, want %d", c.text, since26_3, got, want)
			}
		}
	}
	if from, err := formed(t, true).Slots("#t:two"); err != nil || from == nil {
		t.Error("a tag in quotes:", err)
	}
}

// Files may be of any version, for a datapack is often made for several.
func TestFormsOfFiles(t *testing.T) {
	for _, since26_3 := range []bool{false, true} {
		l := formed(t, since26_3)
		itemtest.Files(l.items.Data, map[string]string{
			"data/a/predicate/list.json":          `[{"condition":"random_chance","chance":1},[{"type":"random_chance","chance":1}]]`,
			"data/a/loot_table/old.json":          `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}],"functions":[[{"function":"set_count","count":4}]],"conditions":[{"condition":"value_check","value":1,"range":1}]}]}`,
			"data/a/loot_table/new.json":          `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}],"modifier":{"type":"set_count","count":4},"condition":{"type":"int_value_check","value":1,"test":1}}]}`,
			"data/a/loot_table/tag.json":          `{"pools":[{"rolls":1,"entries":[{"type":"tag","name":"two","items":"#two","expand":false}]}]}`,
			"data/a/loot_table/tag_and_list.json": `{"pools":[{"rolls":1,"entries":[{"type":"tag","name":"two","items":["dirt","sand"],"expand":false}]}]}`,
			"data/a/loot_table/two.json":          `{"functions":[{"function":"set_count","count":4}],"modifier":{"type":"set_count","count":5},"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}]}]}`,
		})
		holds, err := l.Predicate(key.Key("a:list"))
		if err != nil || !holds(&Context{Rand: newRand()}) {
			t.Errorf("since 26.3 %v: %v", since26_3, err)
		}
		both := int32(4)
		if since26_3 {
			both = 5
		}
		for _, name := range []key.Key{"a:tag", "a:tag_and_list"} {
			if stacks, err := l.Roll(nil, name, &Context{Rand: newRand()}); err != nil || len(stacks) != 2 {
				t.Errorf("%s since 26.3 %v: %+v, %v", name, since26_3, stacks, err)
			}
		}
		for name, want := range map[key.Key]int32{"a:old": 4, "a:new": 4, "a:two": both} {
			stacks, err := l.Roll(nil, name, &Context{Rand: newRand()})
			if err != nil || len(stacks) != 1 || stacks[0].Count != want {
				t.Errorf("%s since 26.3 %v: %+v, %v", name, since26_3, stacks, err)
			}
		}
	}
}

// As on the official servers of 26.3 and 26.4.1, a tag counts what it names twice once, at the first place, and none may need itself.
func TestTagsThatNameThingsTwice(t *testing.T) {
	l := formed(t, true)
	files := map[string]string{
		"data/t/item_modifier/five.json": `{"type":"set_count","count":5}`, "data/t/item_modifier/one.json": `{"type":"set_count","count":1,"add":true}`, "data/t/slot_source/s0.json": `{"type":"slot_range","slots":"container.0"}`,
		"data/t/tags/slot_source/again.json": `{"values":["t:s0","t:s0"]}`, "data/t/tags/predicate/self.json": `{"values":["#t:self","#t:self"]}`,
	}
	for name, values := range map[string]string{
		"twice": `"t:one","t:one"`, "inner": `"t:one"`, "nested": `"t:one","#t:inner"`, "nested2": `"#t:inner","#t:inner"`, "order": `"t:one","t:five","t:one"`, "maybe": `"t:one",{"id":"t:one","required":false}`,
		"self": `"#t:self"`, "self1": `"t:one","#t:self1"`, "loop1": `"t:one","#t:loop2"`, "loop2": `"t:five","#t:loop1"`, "itself": `"t:one",{"id":"#t:itself","required":false}`, "chain0": `"t:one"`,
	} {
		files["data/t/tags/item_modifier/"+name+".json"] = `{"values":[` + values + `]}`
	}
	for i := range 40 {
		files[fmt.Sprintf("data/t/tags/item_modifier/chain%d.json", i+1)] = fmt.Sprintf(`{"values":["#t:chain%d","#t:chain%[1]d"]}`, i)
	}
	itemtest.Files(l.items.Data, files)
	for name, want := range map[string]int32{"twice": 10, "nested": 10, "nested2": 10, "order": 5, "maybe": 10, "itself": 10, "chain40": 10, "self": 0, "self1": 0, "loop1": 0, "loop2": 0} {
		got := int32(0)
		if apply, err := l.Modifier("#t:" + name); err == nil {
			got = apply(&Context{Rand: newRand()}, item.Stack{Item: l.items.Item("minecraft:stone"), Count: 9}).Count
		}
		if got != want {
			t.Errorf("%s: %d of nine stones, want %d", name, got, want)
		}
	}
	if _, err := l.Predicate(snbt(t, `{type:"all_of",terms:"#t:self"}`)); err == nil {
		t.Error("a tag of predicates needs itself")
	}
	stone := item.Stack{Item: l.items.Item("minecraft:stone"), Count: 1}
	for text, want := range map[string]int{`{type:"group",terms:"#t:again"}`: 1, `["t:s0","t:s0"]`: 2} {
		from, err := l.Slots(snbt(t, text))
		if err != nil {
			t.Fatal(text, err)
		}
		n := 0
		for range from(&Context{Rand: newRand(), Container: shown{stone}}) {
			n++
		}
		if n != want {
			t.Errorf("%s: %d slots, want %d", text, n, want)
		}
	}
}

// The answers are those of the official servers: 1.21.11, 26.1.2 and 26.2 agree, 26.3 and 26.4.1 differ in one thing.
func TestEntriesAroundOthers(t *testing.T) {
	const (
		stone, dirt, never = `{"type":"item","name":"stone"}`, `{"type":"item","name":"dirt"}`, `{"type":"item","name":"sand",WHEN}`
		two                = `{"type":"item","name":"stone","FUNCTIONS":[{"KIND":"set_count","count":2}]}`
	)
	around := func(kind, children string) string {
		return `{"type":"` + kind + `","FUNCTIONS":[{"KIND":"set_count","count":3,"add":true}],"children":[` + children + `]}`
	}
	group := func(children string) string { return `{"type":"group","children":[` + children + `]}` }
	before := func(x string) string { return `{"type":"sequence","children":[` + x + "," + dirt + `]}` }
	for _, c := range []struct{ entry, upTo26_2, in26_3, since26_4 string }{
		{around("alternatives", never+","+two), "2 stone", "5 stone", "5 stone"}, {around("sequence", two), "2 stone", "5 stone", "5 stone"}, {around("group", two), "2 stone", "5 stone", "5 stone"},
		{around("group", around("group", two)), "2 stone", "8 stone", "8 stone"}, {around("group", `{"type":"loot_table","value":"t:two"}`), "2 stone", "5 stone", "5 stone"},
		{before(group(never)), "", "", "1 dirt"}, {before(group(group(never))), "", "", "1 dirt"}, {before(group(never + "," + never)), "1 dirt", "1 dirt", "1 dirt"}, {before(group("")), "1 dirt", "1 dirt", "1 dirt"},
		{before(group(stone)), "1 dirt 1 stone", "1 dirt 1 stone", "1 dirt 1 stone"}, {before(`{"type":"sequence","children":[` + never + `]}`), "", "", ""},
		{`{"type":"tag","name":"one","expand":true,"FUNCTIONS":[{"KIND":"set_count","count":4}]}`, "1 dirt", "4 dirt", "4 dirt"}, {`{"type":"tag","name":"one","expand":false,"FUNCTIONS":[{"KIND":"set_count","count":4}]}`, "4 dirt", "4 dirt", "4 dirt"},
	} {
		for version, want := range map[string]string{"26.2": c.upTo26_2, "26.3": c.in26_3, "26.4": c.since26_4} {
			words := strings.NewReplacer("FUNCTIONS", "functions", "KIND", "function", "WHEN", `"conditions":[{"condition":"random_chance","chance":0}]`)
			if version != "26.2" {
				words = strings.NewReplacer("FUNCTIONS", "modifier", "KIND", "type", "WHEN", `"condition":{"type":"random_chance","chance":0}`)
			}
			l := formed(t, version != "26.2")
			l.lonely = version != "26.4"
			itemtest.Tag(l.items.Data, "item", "one", "dirt")
			itemtest.Files(l.items.Data, map[string]string{"data/t/loot_table/two.json": words.Replace(`{"pools":[{"rolls":1,"entries":[` + two + `]}]}`), "data/t/loot_table/it.json": words.Replace(`{"pools":[{"rolls":1,"entries":[` + c.entry + `]}]}`)})
			if got := l.given(t, "t:it"); got != want {
				t.Errorf("%s in %s can give %q, want %q", c.entry, version, got, want)
			}
		}
	}
}

// given lists everything that a table can give.
func (t *Tables) given(tt *testing.T, name key.Key) string {
	tt.Helper()
	seen, x := map[string]bool{}, &Context{Rand: newRand()}
	for range 200 {
		stacks, err := t.Roll(nil, name, x)
		if err != nil {
			tt.Fatalf("%s: %v", name, err)
		}
		var list []string
		for _, s := range stacks {
			list = append(list, fmt.Sprint(s.Count, " ", strings.TrimPrefix(string(t.items.Name("minecraft:item", s.Item)), "minecraft:")))
		}
		if len(list) > 0 {
			seen[strings.Join(list, "+")] = true
		}
	}
	return strings.Join(slices.Sorted(maps.Keys(seen)), " ")
}

// Since 26.3 an entry may name several tables. The answers are those of the official servers of 26.3 and 26.4.1.
func TestSeveralTablesInAnEntry(t *testing.T) {
	l := formed(t, true)
	l.Warn = func(err error) { t.Error(err) }
	files := map[string]string{
		"data/t/loot_table/stone.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}]}]}`, "data/t/loot_table/sand.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"sand"}]}]}`,
		"data/t/tags/loot_table/both.json": `{"values":["t:stone","t:sand"]}`, "data/t/tags/loot_table/turned.json": `{"values":["t:sand","#t:both",{"id":"t:nothing","required":false}]}`,
	}
	itemtest.Files(l.items.Data, files)
	const inline = `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"sand"}]}]}`
	for value, want := range map[string][2]string{
		`"t:stone"`: {"2 stone", "2 stone"}, `["t:stone","t:sand"]`: {"2 stone+2 sand", "2 sand 2 stone"}, `"#t:both"`: {"2 stone+2 sand", "2 sand 2 stone"}, `"#t:turned"`: {"2 sand+2 stone", "2 sand 2 stone"},
		`["t:stone","t:stone"]`: {"2 stone+2 stone", "2 stone"}, `[` + inline + `,"t:stone"]`: {"2 sand+2 stone", "2 sand 2 stone"}, `[]`: {"", ""}, inline: {"2 sand", "2 sand"},
	} {
		for i, expand := range []string{"", `,"expand":true`} {
			files["data/t/loot_table/it.json"] = `{"pools":[{"rolls":1,"entries":[{"type":"loot_table","value":` + value + expand + `,"modifier":{"type":"set_count","count":2}}]}]}`
			if l.Renew(); l.given(t, "t:it") != want[i] {
				t.Errorf("%s%s can give %q, want %q", value, expand, l.given(t, "t:it"), want[i])
			}
		}
	}
	// each part has the weight of the entry, and an entry around it goes on
	table, err := l.Read(snbt(t, `{pools:[{rolls:3500,entries:[{type:"sequence",children:[{type:"loot_table",value:["t:stone","t:sand"],expand:true,weight:3},{type:"item",name:"dirt"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	stacks, err := l.RollTable(nil, table, &Context{Rand: newRand()})
	n := map[string]int{}
	for _, s := range stacks {
		n[string(l.items.Name("minecraft:item", s.Item))]++
	}
	for name, want := range map[string]int{"minecraft:stone": 1500, "minecraft:sand": 1500, "minecraft:dirt": 500} {
		if err != nil || n[name] < want-150 || n[name] > want+150 {
			t.Errorf("%d of 3500 are %s, want about %d: %v", n[name], name, want, err)
		}
	}
	for _, value := range []string{`"#t:nothing"`, `["#t:both"]`, `["t:stone",["t:sand"]]`, `["t:stone","t:nothing"]`, `5`} {
		if _, err := l.Read(snbt(t, `{pools:[{rolls:1,entries:[{type:"loot_table",value:`+value+`}]}]}`)); err == nil {
			t.Errorf("a command may ask for the tables %s", value)
		}
	}
	if _, err := formed(t, false).Read(snbt(t, `{pools:[{rolls:1,entries:[{type:"loot_table",value:["three"]}]}]}`)); err == nil {
		t.Error("several tables in an entry before 26.3")
	}
}
