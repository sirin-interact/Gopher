package loot

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func snbt(t *testing.T, s string) any {
	t.Helper()
	v, err := nbt.Parse(s)
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return v
}

func inlineTables(t *testing.T) *Tables {
	d := itemtest.Data(itemtest.Spec{Name: "apple"}, itemtest.Spec{Name: "stick"})
	itemtest.Files(d, map[string]string{
		"data/minecraft/loot_table/three.json":    `{"pools":[{"rolls":3,"entries":[{"type":"item","name":"apple"}]}]}`,
		"data/minecraft/loot_table/broken.json":   `{"pools":[{"rolls":1,"entries":[{"type":"nonsense"}]}]}`,
		"data/test/predicate/player.json":         `{"condition":"killed_by_player"}`,
		"data/test/predicate/both.json":           `[{"condition":"killed_by_player"},{"condition":"random_chance","chance":1}]`,
		"data/test/context_int_provider/two.json": `{"type":"add","inputs":[1.25,{"type":"constant","value":0.5}]}`,
		"data/test/context_int_provider/odd.json": `{"type":"nonsense"}`,
		"data/test/predicate/null.json":           `[null]`,
		"data/test/predicate/any_null.json":       `{"condition":"any_of","terms":[{"condition":"killed_by_player"},null]}`,
		"data/test/predicate/all_null.json":       `{"condition":"all_of","terms":[null]}`,
		"data/test/loot_table/null.json":          `{"pools":[{"rolls":1,"entries":[],"conditions":[null]}]}`,
		"data/test/item_modifier/two.json":        `{"function":"set_count","count":2}`,
	})
	itemtest.Tag(d, "item", "both", "apple", "stick")
	return tables(t, d)
}

func TestWrittenTables(t *testing.T) {
	l := inlineTables(t)
	for text, want := range map[string]int{
		`{}`: 0, `{pools:[{rolls:2,entries:[{type:"item",name:"apple"}]}]}`: 2, `{pools:[{rolls:2.0f,entries:[{type:"item",name:"apple"}]}]}`: 2,
		`{pools:[{rolls:{type:"uniform",min:2,max:2},entries:[{type:"loot_table",value:"three"}]}]}`:                                         6,
		`{pools:[{rolls:1,entries:[{type:"loot_table",value:{pools:[{rolls:4,entries:[{type:"item",name:"stick"}]}]}}]}]}`:                   4,
		`{pools:[{rolls:5,entries:[{type:"item",name:"apple",functions:[{function:"set_count",count:0}]}]}]}`:                                0,
		`{pools:[{rolls:1,entries:[{type:"item",name:"apple",functions:[{function:"set_count",count:2,add:1b}]}]}]}`:                         3,
		`{pools:[{rolls:1,entries:[{type:"item",name:"apple",functions:[{function:"set_count",count:2,add:false}]}]}]}`:                      2,
		`{pools:[{rolls:1,entries:[{type:"item",name:"apple"}]},{rolls:1,entries:[{type:"item",name:"stick"},{type:"item",name:"stick"}]}]}`: 2,
		`{pools:[{rolls:1,entries:[{type:"item",name:"apple"}],conditions:[{condition:"random_chance",chance:0.0f}]}]}`:                      0,
		`{pools:[{rolls:3,entries:[{type:"tag",name:"both",expand:true,functions:[{function:"set_count",count:2}]}]}]}`:                      6,
		`{pools:[{rolls:1,entries:[{type:"item",name:"stick",functions:[{function:"set_name",entity:"this"}]}]}]}`:                           1,
		`{pools:[{rolls:1,entries:[{type:"tag",name:"a:missing"}]},{rolls:{min:2,max:2},entries:[{type:"loot_table",value:"three"}]}]}`:      6,
		`{pools:[{rolls:1,entries:[{type:"item",name:"apple",weight:1.5,quality:-1.5}]}]}`:                                                   1, `{pools:[{rolls:1,entries:[{type:"item",name:"apple",weight:0.5}]}]}`: 0,
	} {
		table, err := l.Read(snbt(t, text))
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		stacks, err := l.RollTable(nil, table, &Context{Rand: newRand()})
		n := 0
		for _, s := range stacks {
			n += int(s.Count)
		}
		if n != want || err != nil {
			t.Errorf("%s gives %d items and %v, want %d", text, n, err, want)
		}
	}
	for _, text := range []string{`{pools:5}`, `{pools:[{rolls:"x",entries:[]}]}`, `{pools:[{rolls:1,entries:[{type:"nonsense"}]}]}`, `{pools:[{rolls:1,entries:[{type:"item",name:"nonsense"}]}]}`} {
		if _, err := l.Read(snbt(t, text)); err == nil {
			t.Errorf("%s is a table", text)
		}
	}

	named, err := l.Read(key.Key("minecraft:three"))
	same, _ := l.Table("minecraft:three")
	if err != nil || named != same {
		t.Error("a name does not lead to the table of that name", err)
	}
	for _, name := range []key.Key{"minecraft:broken", "minecraft:nothing", "test:null"} {
		if _, err := l.Read(name); err == nil || !strings.Contains(err.Error(), string(name)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRolls(t *testing.T) {
	l := inlineTables(t)
	x := &Context{Rand: newRand()}
	for _, c := range []struct {
		text string
		want int
	}{
		{`{pools:[{rolls:2,entries:[{type:"loot_table",value:"three"}]},{rolls:1,entries:[{type:"empty"}]}]}`, 9}, {`{}`, 0}, {`{pools:[{rolls:5,entries:[]}]}`, 5},
	} {
		table, err := l.Read(snbt(t, c.text))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.RollTable(nil, table, x); err != nil || x.Rolls() != c.want {
			t.Errorf("%s: %d rolls and %v, want %d", c.text, x.Rolls(), err, c.want)
		}
	}
}

// What a roll takes is told, and one that takes far too much is cut.
func TestEffort(t *testing.T) {
	specs, names := []itemtest.Spec{{Name: "apple"}, {Name: "stick"}, {Name: "suspicious_stew"}}, make([]string, 1000)
	for i := range names {
		names[i] = "item" + strconv.Itoa(i)
		specs = append(specs, itemtest.Spec{Name: names[i]})
	}
	d := itemtest.Data(specs...)
	itemtest.Tag(d, "item", "both", "apple", "stick")
	itemtest.Tag(d, "item", "thousand", names...)
	itemtest.Tag(d, "item", "hundred", names[:100]...)
	const noted = 10_000 // the work to read a file with this comment
	comment := `"comment":"` + strings.Repeat("x", noted*bytesPerEffort) + `"}`
	binomials := strings.TrimSuffix(strings.Repeat(`{"condition":"random_chance","chance":{"type":"binomial","n":100000,"p":0}},`, 100), ",")
	itemtest.Files(d, map[string]string{
		"data/test/predicate/long.json": `{"condition":"any_of","terms":[` + binomials + "]}", "data/test/predicate/longer.json": `{"condition":"any_of","terms":[` + strings.TrimSuffix(strings.Repeat(`"test:long",`, 1000), ",") + "]}",
		"data/test/item_modifier/tens.json": "[" + strings.TrimSuffix(strings.Repeat(`{"function":"set_count","count":1},`, 10), ",") + "]", "data/test/loot_table/big.json": `{"pools":[{"rolls":100,"entries":[]}],` + comment,
		"data/test/predicate/noted.json": `{"condition":"killed_by_player",` + comment, "data/test/item_modifier/noted.json": `{"function":"set_count","count":1,` + comment,
		"data/test/slot_source/noted.json": `{"type":"empty",` + comment,
		"data/test/loot_table/noted.json":  "{" + comment, "data/test/loot_table/hundred.json": `{"pools":[{"rolls":1,"entries":[{"type":"tag","name":"hundred"}]}],` + comment,
	})
	l := tables(t, d)
	within := func(what string, got, least, most int) {
		t.Helper()
		if got < least || got > most {
			t.Errorf("%s takes %d, want %d to %d", what, got, least, most)
		}
	}
	roll := func(v any) *Context {
		table, err := l.Read(v)
		if err != nil {
			t.Fatal(err)
		}
		x := &Context{Rand: newRand()}
		if _, err := l.RollTable(nil, table, x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	pool := func(rest string) any { return snbt(t, "{pools:[{"+rest+"}]}") }
	for _, x := range []struct {
		what        string
		table       any
		least, most int
	}{
		{"nothing", snbt(t, "{}"), 0, 0}, {"an apple", pool(`rolls:1,entries:[{type:"item",name:"apple"}]`), 1, 100},
		{"a number", pool(`rolls:{type:"binomial",n:1000,p:0},entries:[]`), 1000, 1100}, {"one function", pool(`rolls:1,entries:[{type:"item",name:"apple",functions:[{function:"set_count",count:1}]}]`), functionEffort, functionEffort + 100},
		{"a function that does not run", pool(`rolls:1,entries:[{type:"item",name:"apple",functions:[{function:"set_count",count:1,conditions:[{condition:"killed_by_player"}]}]}]`), functionEffort, functionEffort + 100},
		{"functions for each of a tag", pool(`rolls:10,entries:[{type:"tag",name:"both",functions:["test:tens"]}]`), 200 * functionEffort, 300 * functionEffort},
		{"a tag with a thousand choices", pool(`rolls:10,entries:[{type:"tag",name:"thousand",expand:true}]`), 10_000, 11_000},
		{"a file with a hundred rolls", key.Key("test:big"), 1_000_000, 1_100_000}, {"a predicate in a file", pool(`rolls:1,entries:[],conditions:["test:noted"]`), noted, noted + 100},
		{"a function in a file", pool(`rolls:1,entries:[{type:"item",name:"apple",functions:["test:noted"]}]`), noted, noted + 500}, {"a file", key.Key("test:noted"), noted, noted + 100},
		{"a slot source in a file", pool(`rolls:1,entries:[{type:"slots",slot_source:"test:noted"}]`), noted, noted + 100},
		{"a file with a hundred items", key.Key("test:hundred"), 100 * noted, 103 * noted},
		{"effects of a stew", pool(`rolls:1,entries:[{type:"item",name:"suspicious_stew",functions:[` + strings.Repeat(`{function:"set_stew_effect",effects:[{type:"night_vision",duration:1}]},`, 100) + "]}]"), 100*functionEffort + 4950*effectEffort, 100*functionEffort + 5100*effectEffort},
		{"dyes", pool(`rolls:1,entries:[{type:"item",name:"apple",functions:[{function:"set_random_dyes",number_of_dyes:1000}]}]`), 1000 * dyeEffort, 1100 * dyeEffort},
	} {
		within(x.what, roll(x.table).Effort(), x.least, x.most)
	}
	const most = maxEffort - 50*maxTrials // before that
	for name, want := range map[key.Key]int{"test:long": 100 * maxTrials, "test:longer": 50 * maxTrials} {
		holds, err := l.Predicate(name)
		if err != nil {
			t.Fatal(err)
		}
		before := 0
		if name == "test:longer" {
			before = most
		}
		x := &Context{Rand: newRand(), effort: before}
		if holds(x) {
			t.Error(name, "holds")
		}
		within(string(name), x.Effort()-before, want, 8*want)
	}
	table, err := l.Read(pool(`rolls:16384,entries:[{type:"item",name:"apple",functions:[{function:"set_count",count:{type:"binomial",n:100000,p:0}}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	x := &Context{Rand: newRand(), items: l.items, effort: most}
	table.roll(x)
	within("a roll that is cut", x.Effort()-most, 50*maxTrials, 51*maxTrials)
	within("its rolls", x.Rolls(), 40, 60)
	if table, err = l.Read(key.Key("test:hundred")); err != nil {
		t.Fatal(err)
	}
	x = &Context{Rand: newRand(), items: l.items, effort: maxEffort - 50*noted}
	table.roll(x)
	within("what is left of a hundred items", len(x.rolled), 40, 60)
}

// Files may include each other, but not without an end, and not so often that it takes one to read them.
func TestFilesInFiles(t *testing.T) {
	files := map[string]string{"data/test/predicate/self.json": `"test:self"`, "data/test/predicate/none.json": "null", "data/test/item_modifier/none.json": "null", "data/test/slot_source/none.json": "null", "data/test/slot_source/self.json": `["test:self"]`}
	for _, kind := range []struct{ folder, end string }{{"predicate", `{"condition":"killed_by_player"}`}, {"item_modifier", `{"function":"set_count","count":1}`}, {"slot_source", `{"type":"empty"}`}} {
		at := func(name string, i int) string {
			return "data/test/" + kind.folder + "/" + name + strconv.Itoa(i) + ".json"
		}
		files[at("line", 0)], files[at("twice", 0)] = "["+kind.end+"]", "["+kind.end+"]"
		for i := range 70 {
			next := strconv.Itoa(i)
			files[at("line", i+1)], files[at("twice", i+1)] = `["test:line`+next+`"]`, `["test:twice`+next+`","test:twice`+next+`"]`
		}
	}
	d := itemtest.Data(itemtest.Spec{Name: "apple"})
	itemtest.Files(d, files)
	l := tables(t, d)
	for name, fine := range map[string]bool{"line0": true, "line63": true, "line64": false, "twice0": true, "twice8": true, "twice16": false, "twice60": false, "twice70": false, "self": false, "none": false} {
		_, err := l.Predicate(key.Key("test:" + name))
		if (err == nil) != fine {
			t.Errorf("predicate %s: %v", name, err)
		}
		if _, err = l.Slots(snbt(t, `["test:`+name+`"]`)); (err == nil) != fine {
			t.Errorf("slot source %s: %v", name, err)
		}
		if name == "self" {
			continue
		}
		_, err = l.Read(snbt(t, `{functions:["test:`+name+`"]}`))
		if (err == nil) != fine {
			t.Errorf("modifier %s: %v", name, err)
		}
	}
}

func TestWrittenPredicates(t *testing.T) {
	l := inlineTables(t)
	for text, want := range map[string]bool{
		`{condition:"killed_by_player"}`: true, `{condition:"inverted",term:{condition:"killed_by_player"}}`: false, `{condition:"random_chance",chance:0}`: false,
		`[{condition:"killed_by_player"},{condition:"random_chance",chance:1}]`: true, `[{condition:"killed_by_player"},{condition:"random_chance",chance:0}]`: false, `[]`: true,
		`{condition:"location_check",predicate:{block:{state:{lit:"true"}}}}`: false, `{condition:"match_block",state:{lit:"true"}}`: false, `{condition:"block_state_property",properties:{lit:"true"}}`: false,
	} {
		holds, err := l.Predicate(snbt(t, text))
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		if got := holds(&Context{Rand: newRand(), ByPlayer: true}); got != want {
			t.Errorf("%s is %v", text, got)
		}
	}
	for _, text := range []string{
		`{condition:"nonsense"}`, `{condition:"location_check",predicate:{block:{predicates:{nonsense:{a:1}}}}}`,
	} {
		if _, err := l.Predicate(snbt(t, text)); err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Errorf("%s: %v", text, err)
		}
	}
	for _, name := range []key.Key{"test:player", "test:both"} {
		holds, err := l.Predicate(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !holds(&Context{Rand: newRand(), ByPlayer: true}) || holds(&Context{Rand: newRand()}) {
			t.Errorf("%s is wrong", name)
		}
	}
	for _, name := range []key.Key{"test:nothing", "test:null", "test:any_null", "test:all_null"} {
		if _, err := l.Predicate(name); err == nil {
			t.Errorf("%s is a predicate", name)
		}
	}
}

// Every file is counted each time it is read, except for loot tables, which are kept.
func TestBytesRead(t *testing.T) {
	l := inlineTables(t)
	size := func(path string) int { doc, _ := l.items.Data.Files("data/" + path + ".json"); return len(doc) }
	table := func(v any) error { _, err := l.Read(v); return err }
	predicate := func(v any) error { _, err := l.Predicate(v); return err }
	number := func(v any) error { _, _, err := l.Number(v, "context_int_provider"); return err }
	player := size("test/predicate/player")
	for i, x := range []struct {
		read func(v any) error
		v    any
		want int
	}{
		{table, key.Key("minecraft:three"), size("minecraft/loot_table/three")}, {table, key.Key("minecraft:three"), 0}, {predicate, key.Key("test:player"), player}, {predicate, key.Key("test:player"), player},
		{predicate, snbt(t, `["test:player","test:player"]`), 2 * player}, {table, snbt(t, `{pools:[{rolls:1,entries:[],conditions:["test:player"]}]}`), player}, {number, key.Key("test:two"), size("test/context_int_provider/two")},
		{table, snbt(t, `{pools:[{rolls:1,entries:[{type:"tag",name:"both"}]}]}`), 0}, {table, snbt(t, `{pools:[{rolls:1,entries:[{type:"tag",name:"both",expand:true}]}]}`), 2 * bytesPerItem},
		{table, snbt(t, `{pools:[{rolls:1,entries:[{type:"tag",name:"both",expand:true,functions:["test:two"]}]}]}`), 2*bytesPerItem + size("test/item_modifier/two")},
	} {
		before := l.BytesRead()
		if err := x.read(x.v); err != nil {
			t.Error(err)
		}
		if got := l.BytesRead() - before; got != x.want {
			t.Errorf("%d: read %d bytes, want %d", i, got, x.want)
		}
	}
}

func TestWrittenNumbers(t *testing.T) {
	l := inlineTables(t)
	const folder = "context_int_provider"
	for text, want := range map[string]float32{
		`5`: 5, `-2.5`: -2.5, `0.1f`: 0.1, `7L`: 7, `{type:"constant",value:1.5}`: 1.5, `{type:"minecraft:uniform",min:3,max:3}`: 3, `{type:"binomial",n:4,p:1.0f}`: 4,
		`{min:3,max:3}`: 3, `{min:{type:"constant",value:2},max:{min:2,max:2}}`: 2,
		`{type:"add",inputs:[1,2.5d,{type:"constant",value:3}]}`: 6.5, `{type:"sum",summands:[]}`: 0,
	} {
		whole, real, err := l.Number(snbt(t, text), folder)
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		x := &Context{Rand: newRand()}
		if whole(x) != round(want) || real(x) != want {
			t.Errorf("%s is %d and %v, want %v", text, whole(x), real(x), want)
		}
	}
	for _, text := range []string{`"5"`, `{}`, `{min:3}`, `[1]`, `{type:"nonsense"}`, `{type:"uniform",min:"a",max:3}`, `{type:"add",inputs:[]}`, `{type:"add"}`} {
		if _, _, err := l.Number(snbt(t, text), folder); err == nil {
			t.Errorf("%s is a number", text)
		}
	}
	whole, real, err := l.Number(key.Key("test:two"), folder)
	if err != nil {
		t.Fatal(err)
	}
	if x := (&Context{Rand: newRand()}); whole(x) != 2 || real(x) != 1.75 {
		t.Errorf("the named number is %d and %v", whole(x), real(x))
	}
	for _, name := range []key.Key{"test:odd", "test:nothing"} {
		if _, _, err := l.Number(name, folder); err == nil {
			t.Errorf("%s is a number", name)
		}
	}
	if _, _, err := l.Number(key.Key("test:two"), "context_float_provider"); err == nil {
		t.Error("found in the wrong folder")
	}
}

// Whole numbers stay as they are written, on every processor.
func TestWholeNumbers(t *testing.T) {
	l := inlineTables(t)
	for text, want := range map[string][2]int32{
		`16777217`: {16777217, 16777217}, `-123456789`: {-123456789, -123456789}, `{type:"constant",value:123456789}`: {123456789, 123456789}, `2147483647`: {math.MaxInt32, math.MaxInt32},
		`-2147483648`: {math.MinInt32, math.MinInt32}, `3000000000L`: {math.MaxInt32, math.MaxInt32}, `-1e300`: {math.MinInt32, math.MinInt32}, `{type:"sum",summands:[1e300,-1e300]}`: {0, 0},
		`{type:"uniform",min:16777217,max:16777219}`: {16777217, 16777219}, `{type:"uniform",min:0,max:2147483646}`: {0, math.MaxInt32 - 1}, `{type:"uniform",min:1,max:2147483647}`: {1, math.MaxInt32},
		`{type:"uniform",min:-5,max:2147483600}`: {-5, 2147483600}, `{type:"uniform",min:-2147483648,max:2147483647}`: {math.MinInt32, math.MaxInt32},
		`{type:"add",inputs:[16777216,1]}`: {16777217, 16777217}, `{type:"add",inputs:[100000000,1,1,1]}`: {100000003, 100000003}, `{type:"add",inputs:[2147483647,1,-1]}`: {math.MaxInt32, math.MaxInt32},
		`{type:"uniform",min:{type:"add",inputs:[16777216,1]},max:16777219}`: {16777217, 16777219}, `{type:"add",inputs:[0.5,0.5]}`: {2, 2}, `{type:"sum",summands:[0.4,0.4]}`: {1, 1},
	} {
		whole, _, err := l.Number(snbt(t, text), "context_int_provider")
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		for _, source := range []enchant.Rand{newRand(), enchant.NewSeeded(7)} {
			x, middle, low, high := &Context{Rand: source}, (int64(want[0])+int64(want[1]))/2, false, false
			for range 100 {
				n := whole(x)
				if n < want[0] || n > want[1] {
					t.Fatalf("%s gives %d", text, n)
				}
				low, high = low || int64(n) <= middle, high || int64(n) >= middle
			}
			if !low || !high || x.Invalid() {
				t.Errorf("%s gives only one half with %T, or is invalid: %v", text, source, x.Invalid())
			}
		}
	}
}

// A whole sum that does not fit is told, wherever it is.
func TestInvalidNumbers(t *testing.T) {
	l := inlineTables(t)
	for _, text := range []string{`{type:"add",inputs:[2147483647,1]}`, `{type:"add",inputs:[-2147483648,-1]}`, `{type:"uniform",min:0,max:{type:"add",inputs:[2147483647,1]}}`, `{type:"add",inputs:[{type:"add",inputs:[2147483647,1]},-5]}`} {
		whole, real, err := l.Number(snbt(t, text), "context_int_provider")
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		x := &Context{Rand: newRand()}
		if real(x); x.Invalid() {
			t.Errorf("%s is no fraction", text)
		}
		if whole(x); !x.Invalid() {
			t.Errorf("%s fits", text)
		}
	}
}

// Two dice that are rolled as whole numbers show 2 once in 36 times.
func TestDice(t *testing.T) {
	const die, rolls = `{type:"uniform",min:1,max:6}`, 36_000
	whole, _, err := inlineTables(t).Number(snbt(t, `{type:"add",inputs:[`+die+`,`+die+`]}`), "context_int_provider")
	if err != nil {
		t.Fatal(err)
	}
	x, times := &Context{Rand: newRand()}, map[int32]int{}
	for range rolls {
		times[whole(x)]++
	}
	for n, share := range map[int32]int{2: 1, 7: 6, 12: 1} {
		if want := share * rolls / 36; times[n] < want*8/10 || times[n] > want*12/10 {
			t.Errorf("%d came %d times, want about %d", n, times[n], want)
		}
	}
}

// What a command writes keeps its types where data is free, and is a number, a switch or a list where one is wanted.
func TestWrittenTypes(t *testing.T) {
	l := inlineTables(t)
	const data = `{a:5s,b:1b,c:-2b,d:1.5f,e:[I;1,2],f:7L,g:0.1d,h:[1b,2b],i:[B;1B,0B],j:[L;3L],k:[1,"x",{y:2s}],l:[],m:{},n:"\"<"}`
	table, err := l.Read(snbt(t, `{pools:[{rolls:1b,entries:[{type:"item",name:"stick",functions:[{function:"set_count",count:1b,add:1b},{function:"set_components",components:{custom_data:`+data+`}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	stacks, err := l.RollTable(nil, table, &Context{Rand: newRand()})
	if err != nil || len(stacks) != 1 || stacks[0].Count != 2 {
		t.Fatalf("%+v %v", stacks, err)
	}
	if got, _ := l.items.Get(stacks[0], l.items.ID("minecraft:data_component_type", "minecraft:custom_data")); !nbt.Equal(got, snbt(t, data)) {
		t.Errorf("the item has %s", nbt.Format(got))
	}

	x := &Context{Rand: newRand(), This: mob{details: map[string]any{"sheep/sheared": true, "cube_mob/size": int32(1)}, flags: map[string]bool{"is_baby": true}}, Tool: stacks[0]}
	of := func(predicate string) string {
		return `{condition:"entity_properties",entity:"this",predicate:` + predicate + `}`
	}
	for text, want := range map[string]bool{
		of(`{"type_specific/sheep":{sheared:true}}`): true, of(`{"type_specific/sheep":{sheared:false}}`): false, of(`{"type_specific/slime":{size:1b}}`): true, of(`{"type_specific/slime":{size:{min:2b}}}`): false,
		of(`{flags:{is_baby:1b}}`): true, of(`{flags:{is_baby:0b}}`): false, `{condition:"random_chance",chance:1b}`: true, `{condition:"random_chance",chance:0b}`: false,
		`{condition:"match_tool",predicate:{components:{custom_data:` + data + `}}}`: true, `{condition:"match_tool",predicate:{count:2s,components:{custom_data:{a:5}}}}`: false,
	} {
		holds, err := l.Predicate(snbt(t, text))
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		if holds(x) != want {
			t.Errorf("%s is %v", text, !want)
		}
	}

	for array, want := range map[string]float32{`[I;1,2]`: 3, `[B;1B,-2B]`: -1, `[L;3L]`: 3} {
		_, real, err := l.Number(snbt(t, `{type:"sum",summands:`+array+`}`), "context_int_provider")
		if err != nil {
			t.Errorf("%s is no list: %v", array, err)
		} else if got := real(x); got != want {
			t.Errorf("%s adds up to %v, want %v", array, got, want)
		}
	}
}

func TestPackNumbers(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		for folder, least := range map[string]int{"context_int_provider": 4, "context_float_provider": 3} {
			dir := "data/minecraft/" + folder + "/"
			files, good := d.Dir(dir), 0
			for _, path := range files {
				name := key.MC(strings.TrimSuffix(strings.TrimPrefix(path, dir), ".json"))
				if whole, real, err := l.Number(name, folder); err == nil {
					good++
					x := &Context{Rand: newRand()}
					_, _ = whole(x), real(x)
				}
			}
			if len(files) > 0 && good < least {
				t.Errorf("only %d of %d in %s", good, len(files), folder)
			}
		}
	})
}

// What the official 26.4.1 said when a command named tables of the game.
func TestPackTablesOfCommands(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		if d.Version.Protocol < 779 {
			t.Skip("commands give everything")
		}
		l := tables(t, d)
		for name, want := range map[string]bool{
			"blocks/bee_nest": true, "blocks/ice": true, "chests/simple_dungeon": true, "gameplay/fishing": true,
			"blocks/beehive": false, "blocks/amethyst_cluster": false, "blocks/coal_ore": false, "entities/zombie": false,
		} {
			if _, err := l.Read(key.MC(name), "origin", "this_entity"); (err == nil) != want {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

// Tables of the game ask for nothing that their kind does not have.
func TestPackTablesFitTheirKind(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l, read := tables(t, d), 0
		l.Warn = func(err error) { t.Error(err) }
		const dir = "data/minecraft/loot_table/"
		for _, path := range d.Dir(dir) {
			if _, err := l.Table(key.MC(strings.TrimSuffix(strings.TrimPrefix(path, dir), ".json"))); err != nil {
				t.Error(err)
			}
			read++
		}
		if read < 1000 {
			t.Errorf("only %d tables", read)
		}
	})
}

// The official servers warn of the same tables. Since 26.4 they do not even start with the first three.
func TestTablesOfTheWrongKind(t *testing.T) {
	const (
		named  = `"modifier":{"type":"copy_name","source":"attacker"}`
		killed = `{"type":"killed_by_player"}`
	)
	for _, x := range []struct {
		kind, part, want string
		protocol         int32
	}{
		{"chest", named, "pools[0].entries[0].modifier.source: there is no attacking_entity here", 779},
		{"block", named, "pools[0].entries[0].modifier.source: there is no attacking_entity here", 774},
		{"chest", `"modifier":["a:tool"]`, "pools[0].entries[0].modifier[0]: item_modifier a:tool: source: there is no tool here", 779},
		{"chest", `"type":"loot_table","value":"a:being"`, "pools[0].entries[0].value: loot_table a:being: pools[0].condition: this never holds here", 774},
		{"chest", `"type":"loot_table","value":"a:outer"`, "pools[0].entries[0].value: loot_table a:outer: pools[0].entries[0].value: loot_table a:being: pools[0].condition: this never holds here", 779},
		{"chest", `"modifier":{"type":"copy_name","source":"attacker","condition":` + killed + `}`, "pools[0].entries[0].modifier.condition: this never holds here", 779},
		{"chest", `"condition":{"type":"match_tool","predicate":{}}`, "pools[0].entries[0].condition: this never holds here", 779},
		{"chest", `"conditions":[{"condition":"weather_check"},{"condition":"match_tool"}]`, "pools[0].entries[0].conditions: this never holds here", 774},
		{"empty", `"condition":{"type":"location_check","predicate":{}}`, "pools[0].entries[0].condition: this never holds here", 779},
		{"command", `"condition":` + killed, "pools[0].entries[0].condition: this never holds here", 777},
		{"command", `"condition":` + killed, "", 779}, {"entity", `"condition":` + killed, "", 779}, {"entity", named, "", 779},
		{"generic", named, "", 779}, {"", named, "", 779}, {"other:kind", named, "", 779},
		{"block", `"modifier":["a:tool"]`, "", 779}, {"chest", `"condition":{"type":"weather_check"}`, "", 779},
	} {
		l := inlineTables(t)
		l.items.Data.Version.Protocol = x.protocol
		kind := `"type":"` + x.kind + `",`
		if x.kind == "" {
			kind = ""
		}
		itemtest.Files(l.items.Data, map[string]string{
			"data/a/loot_table/one.json":     `{` + kind + `"pools":[{"rolls":1,"entries":[{"type":"item","name":"apple",` + x.part + `}]}]}`,
			"data/a/item_modifier/tool.json": `{"type":"copy_components","source":"tool"}`,
			"data/a/loot_table/being.json":   `{"type":"entity","pools":[{"rolls":1,"condition":{"type":"killed_by_player","condition":"killed_by_player"},"entries":[]}]}`,
			"data/a/loot_table/outer.json":   `{"pools":[{"rolls":1,"entries":[{"type":"loot_table","value":"a:being"}]}]}`,
		})
		said := ""
		l.Warn = func(err error) { said += err.Error() }
		for range 2 {
			if _, err := l.Table("a:one"); err != nil {
				t.Errorf("%s with %s: %v", x.kind, x.part, err)
			}
		}
		if x.want != "" {
			x.want = "loot table a:one: " + x.want
		}
		if said != x.want {
			t.Errorf("%s with %s in %d: %q, want %q", x.kind, x.part, x.protocol, said, x.want)
		}
	}
}

// A document may only ask for what is given, except where a condition cannot hold without it. The official 26.4.1 decides the same.
func TestWhatIsGiven(t *testing.T) {
	const (
		score     = `{type:"score",target:"attacker",score:"a",fallback:0}`
		killed    = `{type:"killed_by_player"}`
		weather   = `{type:"weather_check"}`
		fortune   = `type:"copy_components",source:"tool"`
		scoreless = `type:"set_count",count:` + score
	)
	l := inlineTables(t)
	itemtest.Files(l.items.Data, map[string]string{
		"data/test/loot_table/score.json":  `{"pools":[{"rolls":` + strings.NewReplacer("type:", `"type":`, "target:", `"target":`, "score:", `"score":`, "fallback:", `"fallback":`).Replace(score) + `,"entries":[]}]}`,
		"data/test/loot_table/odd.json":    `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"apple","functions":[{"function":"other:unknown"}]}]}]}`,
		"data/test/slot_source/block.json": `{"type":"slot_range","source":"block_entity","slots":"container.0"}`,
		"data/test/predicate/killed.json":  `{"type":"killed_by_player"}`,
		"data/test/predicate/either.json":  `{"type":"any_of","terms":["test:killed",{"type":"weather_check"}]}`,
	})
	table := func(pool string) func(...string) error {
		return func(given ...string) error {
			_, err := l.Read(snbt(t, `{pools:[{`+pool+`}]}`), given...)
			return err
		}
	}
	entry := func(more string) func(...string) error {
		return table(`rolls:1,entries:[{type:"item",name:"apple",` + more + `}]`)
	}
	only := func(condition string) func(...string) error {
		return entry(`modifier:[{` + scoreless + `,condition:` + condition + `}]`)
	}
	not := func(condition string) string { return `{type:"inverted",term:` + condition + `}` }
	all := func(terms string) string { return `{type:"all_of",terms:[` + terms + `]}` }
	some := func(terms string) string { return `{type:"any_of",terms:[` + terms + `]}` }
	number := func(text string) func(...string) error {
		return func(given ...string) error {
			_, _, err := l.Number(snbt(t, text), intFolder, given...)
			return err
		}
	}
	for name, x := range map[string]struct {
		read func(...string) error
		ok   bool
	}{
		"a table that is written": {table(`rolls:` + score + `,entries:[]`), false},
		"a table that is named": {func(given ...string) error {
			_, err := l.Read(key.Key("test:score"), given...)
			return err
		}, false},
		"a table in a table":                    {table(`rolls:1,entries:[{type:"loot_table",value:"test:score"}]`), false},
		"a table with what is given":            {table(`rolls:{type:"score",target:"this",score:"a",fallback:0},entries:[]`), true},
		"a function":                            {entry(`modifier:[{` + scoreless + `}]`), false},
		"a function for tools":                  {entry(`modifier:[{` + fortune + `}]`), false},
		"a function that never works":           {only(killed), true},
		"one of nothing that ever is":           {only(some(killed + `,"test:killed"`)), true},
		"one of nothing":                        {only(some("")), true},
		"one of two":                            {only(some(killed + `,` + weather)), false},
		"a function that needs more things":     {only(all(weather + `,` + killed)), true},
		"a function that needs somebody given":  {only(`{type:"entity_properties",entity:"this",predicate:{}}`), false},
		"a condition by name":                   {only(`"test:killed"`), true},
		"a condition by name among others":      {only(all(weather + `,"test:killed"`)), true},
		"a condition by name that may hold":     {only(`"test:either"`), false},
		"the opposite":                          {only(not(killed)), false},
		"the opposite by name":                  {only(not(`"test:killed"`)), false},
		"the opposite of the opposite":          {only(not(not(killed))), true},
		"the opposite of what may hold":         {only(not(weather)), false},
		"the opposite of nothing":               {only(not(all(""))), true},
		"the opposite of one of nothing":        {only(not(some(""))), false},
		"the opposite of what always holds":     {only(not(some(weather + `,` + not(killed)))), true},
		"the opposite of several":               {only(not(all(weather + `,` + not(killed)))), false},
		"a function of an entry that never is":  {entry(`modifier:[{` + scoreless + `}],condition:` + killed + ``), false},
		"a pool that never is":                  {table(`rolls:` + score + `,entries:[],condition:` + killed + ``), true},
		"a pool with a condition by name":       {table(`rolls:` + score + `,entries:[],condition:"test:killed"`), true},
		"slots of a block":                      {table(`rolls:1,entries:[{type:"slots",slot_source:{type:"slot_range",source:"block_entity",slots:"container.0"}}]`), false},
		"a condition":                           {entry(`condition:{type:"any_of",terms:[` + killed + `,{type:"entity_scores",entity:"attacker",scores:{}}]}`), true},
		"a number in a condition":               {entry(`condition:{type:"value_check",value:` + score + `,range:1}`), false},
		"a number":                              {number(score), false},
		"a case that never is":                  {number(`{type:"number_dispatcher",cases:[{condition:` + killed + `,value:` + score + `}],default:1}`), true},
		"what counts otherwise":                 {number(`{type:"number_dispatcher",cases:[{condition:` + killed + `,value:1}],default:` + score + `}`), false},
		"a case by name that never is":          {number(`{type:"number_dispatcher",cases:[{condition:"test:killed",value:` + score + `}],default:1}`), true},
		"a number that never is":                {number(`{type:"conditional",condition:` + killed + `,on_true:` + score + `,on_false:1}`), true},
		"a number by name that never is":        {number(`{type:"conditional",condition:"test:killed",on_true:` + score + `,on_false:1}`), true},
		"what counts without the condition":     {number(`{type:"conditional",condition:` + killed + `,on_true:1,on_false:` + score + `}`), false},
		"a source of slots that needs a block":  {func(given ...string) error { _, err := l.Slots(key.Key("test:block"), given...); return err }, false},
		"one by name in another":                {func(given ...string) error { _, err := l.Slots(snbt(t, `["test:block"]`), given...); return err }, false},
		"a modifier that asks for the attacker": {func(given ...string) error { _, err := l.Modifier(snbt(t, `{`+scoreless+`}`), given...); return err }, false},
		"a predicate that asks for a tool": {func(given ...string) error {
			_, err := l.Predicate(snbt(t, `{type:"match_tool",predicate:{}}`), given...)
			return err
		}, true},
	} {
		if err := x.read(); err != nil {
			t.Errorf("%s: %v when anything is given", name, err)
		}
		if err := x.read("origin", "this_entity"); (err == nil) != x.ok {
			t.Errorf("%s: %v", name, err)
		}
		if err := x.read("origin", "this_entity", "attacking_entity", "tool", "block_entity"); err != nil {
			t.Errorf("%s: %v when all of it is given", name, err)
		}
	}
	if _, err := l.Read(key.Key("test:odd"), "origin"); err != nil {
		t.Errorf("a table with something unknown, which is left out: %v", err)
	}
}

// told is a source of random numbers that says what it is told, and then -1.
type told struct{ numbers []int }

func (r *told) IntN(int) int {
	if len(r.numbers) == 0 {
		return -1
	}
	next := r.numbers[0]
	r.numbers = r.numbers[1:]
	return next
}

func (r *told) Float32() float32 { return 0 }

// A number stands for the entry at that place of a list or of the file of a tag. The levels of an enchantment with only one take none.
func TestChoicesHaveAnOrder(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "apple"}, itemtest.Spec{Name: "stick"}, itemtest.Spec{Name: "suspicious_stew"})
	levels := func(n int32) *nbt.Compound { return nbt.NewCompound().Put("max_level", n) }
	itemtest.Registry(d, "enchantment", []string{"a", "b", "c", "d"}, levels(1), levels(3), levels(1), levels(1))
	itemtest.Tag(d, "enchantment", "test:inner", "a", "b", "d")
	itemtest.Tag(d, "enchantment", "test:mixed", "a", "b", "c", "d")
	itemtest.Tag(d, "enchantment", "test:no_file", "a", "c")
	itemtest.Tag(d, "item", "test:food", "apple", "stick")
	itemtest.Files(d, map[string]string{
		"data/test/tags/enchantment/inner.json": `{"values":["b","a","d"]}`, "data/test/tags/enchantment/mixed.json": `{"values":["d",{"id":"nothing","required":false},"#test:inner","c","b"]}`,
		"data/test/tags/item/food.json": `{"values":["stick","apple"]}`,
	})
	l := tables(t, d)
	roll := func(entry string, numbers ...int) string {
		t.Helper()
		table, err := l.Read(snbt(t, `{pools:[{rolls:1,entries:[{`+entry+`}]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		r := &told{numbers}
		stacks, err := l.RollTable(nil, table, &Context{Rand: r})
		if err != nil || len(stacks) != 1 || len(r.numbers) > 0 {
			t.Fatalf("%s: %v %v, %v are left", entry, stacks, err, r.numbers)
		}
		return nbt.Format(l.items.Encode(stacks[0]))
	}
	for options, want := range map[string]string{`["c","a"]`: "ca", `"#test:mixed"`: "dbac", `["a","#test:inner","c"]`: "abdc", `"#test:no_file"`: "ac"} {
		for i, name := range want {
			numbers := []int{i}
			if name == 'b' {
				numbers = append(numbers, 2)
			}
			got := roll(`type:"item",name:"stick",functions:[{function:"enchant_randomly",only_compatible:false,options:`+options+`}]`, numbers...)
			if level := map[bool]string{true: "3", false: "1"}[name == 'b']; !strings.Contains(got, `"minecraft:enchantments":{"minecraft:`+string(name)+`":`+level+`}`) {
				t.Errorf("%d of %s is %s", i, options, got)
			}
		}
	}
	for i, want := range []string{"stick", "apple"} {
		if got := roll(`type:"tag",name:"test:food",expand:true`, i); !strings.Contains(got, want) {
			t.Errorf("%d of the food is %s", i, got)
		}
	}
	// The usual time of a stew is not saved.
	for seconds, saved := range map[string]bool{"8": false, "7": true} {
		if got := roll(`type:"item",name:"suspicious_stew",functions:[{function:"set_stew_effect",effects:[{type:"poison",duration:`+seconds+`}]}]`, 0); strings.Contains(got, "duration") != saved {
			t.Errorf("a stew of %s seconds is %s", seconds, got)
		}
	}
}
