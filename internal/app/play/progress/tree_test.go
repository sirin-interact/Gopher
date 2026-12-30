package progress

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle, Layouts: codec.Layouts})
}

func newReader(t testing.TB, d *registry.Data) reader {
	items, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	table, _ := enchant.Load(items)
	book, _ := recipe.Load(items, table)
	return reader{items: items, loot: loot.New(book)}
}

// Vanilla files have no mistakes, and no two advancements of a tab share a place.
func TestPackTree(t *testing.T) {
	counts := map[string][3]int{ // advancements, those that are drawn, criteria
		"1.21.11": {1584, 125, 3477}, "26.1.2": {1617, 125, 3546}, "26.2": {1688, 126, 3689}, "26.3": {1866, 126, 4045}, "26.4.1": {1919, 127, 4153},
	}
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		r := newReader(t, d)
		tr, err := r.tree(nil)
		if err != nil {
			t.Fatal(err)
		}
		drawn := 0
		type spot struct {
			root *advancement
			x, y float32
		}
		taken := map[spot]key.Key{}
		for i, a := range tr.all {
			if a.index != i || a.end <= i || a.parent != nil && (i <= a.parent.index || a.end > a.parent.end) {
				t.Fatalf("%s: %d to %d", a.Name, a.index, a.end)
			}
			if a.Display == nil {
				continue
			}
			drawn++
			at := spot{a, a.X, a.Y}
			for at.root.parent != nil {
				at.root = at.root.parent
			}
			if other := taken[at]; other != "" || a.Y < 0 || a.parent != nil && a.X != a.parent.X+1 {
				t.Errorf("%s is at %v %v, like %s", a.Name, a.X, a.Y, other)
			}
			taken[at] = a.Name
		}
		if got, want := [3]int{len(tr.all), drawn, len(tr.criteria)}, counts[d.Version.Name]; got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}

// file is an advancement with one criterion. An empty parent makes a root, undrawn leaves out the display.
func file(parent string, drawn bool) string {
	s := `{"criteria":{"x":{"trigger":"minecraft:impossible"}}`
	if parent != "" {
		s += `,"parent":"` + parent + `"`
	}
	if drawn {
		s += `,"display":{"title":"t","description":"d","icon":{"id":"minecraft:stone"}}`
	}
	return s + "}"
}

func TestMissingParents(t *testing.T) {
	files := map[string]string{}
	for name, parent := range map[string]string{"root": "", "child": "a:root", "grandchild": "a:child", "last": "a:grandchild",
		"lost": "a:nowhere", "lost2": "a:lost", "ring1": "a:ring2", "ring2": "a:ring1", "tail": "a:ring1"} {
		files["data/a/advancement/"+name+".json"] = file(parent, true)
	}
	r := newReader(t, testData(files))
	for _, c := range []struct {
		disabled []string
		want     []key.Key
	}{
		{nil, []key.Key{"a:root", "a:child", "a:grandchild", "a:last"}},
		{[]string{"a:grandchild"}, []key.Key{"a:root", "a:child"}},
		{[]string{"a:root"}, nil},
	} {
		tr, err := r.tree(c.disabled)
		var got []key.Key
		for _, a := range tr.all {
			got = append(got, a.Name)
		}
		if !slices.Equal(got, c.want) || len(tr.byName) != len(c.want) {
			t.Errorf("without %v: got %v, %d names", c.disabled, got, len(tr.byName))
		}
		const mistakes = `advancement a:lost: a:nowhere above it is missing
advancement a:lost2: a:nowhere above it is missing
advancement a:ring1: its parents lead in a circle
advancement a:ring2: its parents lead in a circle
advancement a:tail: its parents lead in a circle`
		if err == nil || err.Error() != mistakes {
			t.Errorf("without %v: %v", c.disabled, err)
		}
	}
	if tr, err := r.tree([]string{"a:*"}); err != nil || len(tr.all) != 0 {
		t.Error(len(tr.all), err)
	}
}

// A mistake in the structure drops the file and nothing else.
func TestMistakes(t *testing.T) {
	const one = `"criteria":{"x":{"trigger":"tick"}}`
	drawn := func(display string) string { return `{` + one + `,"display":{` + display + `}}` }
	styled := func(style string) string {
		return drawn(`"title":{"text":"t",` + style + `},"description":"d","icon":"stone"`)
	}
	const words = `"title":"t","description":"d"`
	long := strings.Repeat("a", 40000)
	for _, c := range []struct{ doc, mistake string }{
		{`{`, "unexpected EOF"},
		{`{` + one + `} {}`, "unexpected data"},
		{`[]`, "no criteria"},
		{`{}`, "no criteria"},
		{`{"criteria":{}}`, "no criteria"},
		{`{"criteria":["x"]}`, "want an object"},
		{`{` + one + `,"requirements":[["x"],["y"]]}`, "there is no criterion y"},
		{`{"criteria":{"x":{"trigger":"tick"},"y":{"trigger":"tick"}},"requirements":[["x"]]}`, "criterion y is not required"},
		{`{` + one + `,"requirements":[]}`, "criterion x is not required"},
		{`{` + one + `,"parent":5}`, "want text"},
		{`{` + one + `,"parent":"a:A b"}`, "is not a name"},
		{`{` + one + `,"parent":"a:` + long + `"}`, "is not a name"},
		{`{"criteria":{"` + long + `":{"trigger":"tick"}}}`, "is too long"},
		{`{` + one + `,"sends_telemetry_event":1}`, "want true or false"},
		{`{` + one + `,"rewards":{"experience":1.5}}`, "want a whole number"},
		{`{` + one + `,"rewards":{"recipes":["#a:b"]}}`, "is not a name"},
		{`{` + one + `,"rewards":{"loot":[5]}}`, "want text"},
		{`{` + one + `,"rewards":{"loot":["a:b","#a:b"]}}`, "a tag has to be alone"},
		{`{` + one + `,"rewards":{"loot":"#a:none"}}`, "loot_table tag a:none cannot be read"},
		{`{` + one + `,"rewards":{"loot":{"pools":5}}}`, "rewards.loot.pools.rolls"},
		{`{` + one + `,"rewards":{"function":"#a:b"}}`, "is not a name"},
		{drawn(`"title":"t","icon":"stone"`), "description: want text"},
		{drawn(`"description":"d","icon":"stone"`), "title: want text"},
		{drawn(`"title":5,"description":"d","icon":"stone"`), "title: want text"},
		{drawn(`"title":{},"description":"d","icon":"stone"`), "title: want text"},
		{drawn(`"title":{"text":5},"description":"d","icon":"stone"`), "title.text: want text"},
		{drawn(`"title":{"color":"red"},"description":"d","icon":"stone"`), "title: want text"},
		{drawn(`"title":{"text":"t","extra":["a",true]},"description":"d","icon":"stone"`), "title.extra[1]: want text"},
		{drawn(`"title":"t","description":{"translate":"d","with":[1,{"text":true}]},"icon":"stone"`), "description.with[1].text: want text"},
		{drawn(`"title":"t","description":[],"icon":"stone"`), "description: want text"},
		{drawn(`"title":"t","description":[{"text":"d"},[5]],"icon":"stone"`), "description[1][0]: want text"},
		{styled(`"color":"grean"`), "title.color: unknown color"},
		{styled(`"color":"#12345g"`), "title.color: unknown color"},
		{styled(`"color":"#1234567"`), "title.color: unknown color"},
		{styled(`"color":5`), "title.color: want text"},
		{styled(`"bold":"yes"`), "title.bold: want true or false"},
		{styled(`"obfuscated":1`), "title.obfuscated: want true or false"},
		{styled(`"font":"A B"`), "is not a name"},
		{styled(`"insertion":5`), "title.insertion: want text"},
		{styled(`"extra":[]`), "title.extra: want text"},
		{styled(`"extra":"a"`), "title.extra: want a list"},
		{styled(`"with":"a"`), "title.with: want a list"},
		{styled(`"extra":["a",{"text":"b","color":"grean"}]`), "title.extra[1].color: unknown color"},
		{styled(`"click_event":"stone"`), "title.click_event.action: want text"},
		{styled(`"click_event":{"action":"show_text","value":"a"}`), "title.click_event.action: unknown action"},
		{styled(`"click_event":{"action":"open_url","value":"https://a.b"}`), "title.click_event.url: want text"},
		{styled(`"click_event":{"action":"open_url","url":"www.a.b"}`), "title.click_event.url: want an address"},
		{styled(`"click_event":{"action":"open_url","url":"https://a.b/{c}"}`), "title.click_event.url: want an address"},
		{styled(`"click_event":{"action":"run_command","value":"a"}`), "title.click_event.command: want text"},
		{styled(`"click_event":{"action":"copy_to_clipboard","value":5}`), "title.click_event.value: want text"},
		{styled(`"click_event":{"action":"change_page","page":"2"}`), "title.click_event.page: want a number"},
		{styled(`"click_event":{"action":"change_page","page":0}`), "title.click_event.page: want 1 or more"},
		{styled(`"click_event":{"action":"run_command","command":"a\nb"}`), "title.click_event.command: want one line"},
		{styled(`"click_event":{"action":"suggest_command","command":"§a"}`), "title.click_event.command: want one line"},
		{styled(`"click_event":{"action":"show_dialog","dialog":"A b"}`), "is not a name"},
		{styled(`"click_event":{"action":"show_dialog","dialog":"nothing"}`), "title.click_event.dialog: unknown name"},
		{styled(`"click_event":{"action":"show_dialog","dialog":{}}`), "title.click_event.dialog.type: want text"},
		{styled(`"click_event":{"action":"custom"}`), "title.click_event.id: want text"},
		{styled(`"hover_event":5`), "title.hover_event.action: want text"},
		{styled(`"hover_event":{"action":"show_item"}`), "title.hover_event.id: want text"},
		{styled(`"hover_event":{"action":"show_item","id":"stoen"}`), "title.hover_event.id: unknown item"},
		{styled(`"hover_event":{"action":"show_item","id":"stone","count":0}`), "title.hover_event: count 0"},
		{styled(`"hover_event":{"action":"show_item","id":"stone","count":100}`), "title.hover_event.count: want 99 or less"},
		{styled(`"hover_event":{"action":"show_item","id":"stone","count":"x"}`), "title.hover_event.count: want a number"},
		{styled(`"hover_event":{"action":"show_item","id":"stone","components":{"nothing":1}}`), "title.hover_event.components: "},
		{styled(`"hover_event":{"action":"show_entity","id":"cow"}`), "title.hover_event.uuid: want a UUID"},
		{styled(`"hover_event":{"action":"show_entity","id":"cow","uuid":"x"}`), "title.hover_event.uuid: want a UUID"},
		{styled(`"hover_event":{"action":"show_entity","id":"cow","uuid":[1,2]}`), "title.hover_event.uuid: want a UUID"},
		{styled(`"hover_event":{"action":"show_entity","id":"cwo","uuid":[1,2,3,4]}`), "title.hover_event.id: unknown name"},
		{styled(`"hover_event":{"action":"show_entity","id":"cow","uuid":[1,2,3,4],"name":{"text":"a","color":"grean"}}`), "title.hover_event.name.color: unknown color"},
		{styled(`"hover_event":{"action":"open_url","url":"https://a.b"}`), "title.hover_event.action: unknown action"},
		{styled(`"shadow_color":"red"`), "title.shadow_color: want a color"},
		{styled(`"shadow_color":[1,"a",0,0]`), "title.shadow_color: want a color"},
		{styled(`"hover_event":{"action":"show_text","value":{"text":"a","italic":"no"}}`), "title.hover_event.value.italic: want true or false"},
		{drawn(`"title":{"object":"atlas"},"description":"d","icon":"stone"`), "title: want text"},
		{drawn(`"title":{"sprite":5},"description":"d","icon":"stone"`), "title.sprite: want text"},
		{drawn(`"title":{"sprite":"A B"},"description":"d","icon":"stone"`), "is not a name"},
		{drawn(`"title":{"sprite":"a","atlas":"A B"},"description":"d","icon":"stone"`), "is not a name"},
		{drawn(`"title":{"player":5},"description":"d","icon":"stone"`), "title.player: want text"},
		{drawn(`"title":{"player":{"name":5}},"description":"d","icon":"stone"`), "title.player.name: want text"},
		{drawn(`"title":{"translate":"t","fallback":5},"description":"d","icon":"stone"`), "title.fallback: want text"},
		{drawn(`"title":{"nbt":"a"},"description":"d","icon":"stone"`), "title.entity: want text"},
		{drawn(`"title":{"nbt":"a","block":5},"description":"d","icon":"stone"`), "title.block: want text"},
		{drawn(`"title":{"score":5},"description":"d","icon":"stone"`), "title.score.name: want text"},
		{drawn(`"title":{"score":{"name":"a"}},"description":"d","icon":"stone"`), "title.score.objective: want text"},
		{drawn(words), "icon"},
		{drawn(words + `,"icon":"nothing"`), "unknown item"},
		{drawn(words + `,"icon":"air"`), "want an item"},
		{drawn(words + `,"icon":{"id":"stone","count":0}`), "count 0"},
		{drawn(words + `,"icon":"stone","frame":"round"`), "unknown frame"},
		{drawn(words + `,"icon":"stone","background":"Blue"`), "is not a name"},
		{drawn(words + `,"icon":"stone","hidden":"no"`), "want true or false"},
	} {
		r := newReader(t, testData(map[string]string{
			"data/a/advancement/bad.json": c.doc, "data/a/advancement/child.json": file("a:bad", true), "data/a/advancement/good.json": file("", true),
		}))
		tr, err := r.tree(nil)
		if len(tr.all) != 1 || tr.byName["a:good"] == nil {
			t.Errorf("%s: %d advancements", c.doc, len(tr.all))
		}
		if err == nil || !strings.HasPrefix(err.Error(), "data/a/advancement/bad.json: ") || !strings.Contains(err.Error(), c.mistake) ||
			!strings.HasSuffix(err.Error(), "advancement a:child: a:bad above it is missing") {
			t.Errorf("%s: %v", c.doc, err)
		}
	}
}

// A mistake in one criterion only makes this one impossible.
func TestImpossibleCriteria(t *testing.T) {
	for _, c := range []struct{ criterion, mistake string }{
		{`{}`, "trigger: want text"},
		{`null`, "trigger: want text"},
		{`{"trigger":"dance"}`, "unknown trigger"},
		{`{"trigger":"tick","conditions":5}`, "want an object"},
		{`{"trigger":"tick","conditions":{"player":[{"type":"mood"}]}}`, "unknown condition"},
		{`{"trigger":"tick","conditions":{"player":{"mood":"good"}}}`, "unknown entity condition"},
		{`{"trigger":"tick","conditions":{"location":{"type":"all_of"}}}`, "terms: want conditions"},
		{`{"trigger":"tick","conditions":{"item":{"items":"nothing"}}}`, `no "nothing"`},
		{`{"trigger":"tick","conditions":{"block":"nothing"}}`, `no "nothing"`},
		{`{"trigger":"tick","conditions":{"effects":{"nothing":{}}}}`, "unknown effect"},
		{`{"trigger":"tick","conditions":{"effects":{"speed":{"visible":1}}}}`, "visible: want true or false"},
		{`{"trigger":"tick","conditions":{"effects":{"speed":5}}}`, "speed: want an object"},
		{`{"trigger":"tick","conditions":{"potion":{"potions":"a:b"}}}`, `no "a:b"`},
		{`{"trigger":"tick","conditions":{"potion":5}}`, "potion: want"},
		{`{"trigger":"tick","conditions":{"distance":5}}`, "want an object"},
		{`{"trigger":"tick","conditions":{"level":"5.."}}`, "want a number or a range"},
		{`{"trigger":"tick","conditions":{"recipes":"#a:b"}}`, "is not a name"},
		{`{"trigger":"tick","conditions":{"from":["overworld"]}}`, "want text"},
	} {
		d := testData(map[string]string{"data/a/advancement/a.json": `{"criteria":{"bad":` + c.criterion + `,"good":{"trigger":"tick"}}}`})
		itemtest.Registry(d, "trigger_type", []string{"tick", "impossible"})
		r := newReader(t, d)
		tr, err := r.tree(nil)
		if err == nil || !strings.HasPrefix(err.Error(), "data/a/advancement/a.json: criterion bad: ") || !strings.Contains(err.Error(), c.mistake) {
			t.Errorf("%s: %v", c.criterion, err)
		}
		if len(tr.criteria) != 2 || len(tr.triggers) != 1 || !slices.Equal(tr.triggers["minecraft:tick"].any, []int32{1}) {
			t.Fatalf("%s: %d criteria, %d triggers", c.criterion, len(tr.criteria), len(tr.triggers))
		}
		if bad, good := tr.criteria[0], tr.criteria[1]; bad.trigger != nil || bad.test.meets(seen(Happening{})) || good.trigger == nil || !good.test.meets(seen(Happening{})) {
			t.Errorf("%s: %v %v", c.criterion, bad, good)
		}
	}
}

// The game does without fields that nobody knows, and popular datapacks have some of them.
func TestStrangeFields(t *testing.T) {
	for _, c := range []struct{ doc, field string }{
		{`{"mood":"good","item":{"items":"egg"}}`, "mood"},
		{`{"item":{"items":"egg","mood":"good"}}`, "item.mood"},
		{`{"item":{"items":"egg"},"player":{"mood":"good"}}`, "player.mood"},
		{`{"item":{"items":"egg"},"player":{"type_specific":{"type":"player","mood":"good"}}}`, "player.type_specific.mood"},
		{`{"item":{"items":"egg"},"player":{"type_specific":{"type":"lightning","mood":"good"}}}`, "player.type_specific.mood"},
		{`{"item":{"items":"egg"},"location":{"type":"location_check","predicate":{"mood":"good"}}}`, "location.predicate.mood"},
		{`{"item":{"items":"egg"},"location":{"type":"location_check","predicate":{"position":{"dimension":"a:b"}}}}`, "location.predicate.position.dimension"},
	} {
		d := testData(map[string]string{"data/a/advancement/a.json": `{"criteria":{"x":{"trigger":"tick","conditions":` + c.doc + `}}}`})
		if strings.HasPrefix(c.field, "player") {
			d.Version.Protocol = 775 // since 776 the names of these fields are looked up
		}
		n := finder{t, newReader(t, d)}
		tr, err := n.r.tree(nil)
		if want := "data/a/advancement/a.json: criterion x: criteria.x.conditions." + c.field + " is unknown, and the rest still counts"; err == nil || err.Error() != want {
			t.Errorf("%s: %v", c.doc, err)
		}
		holds := func(what string) bool {
			x := seen(Happening{Item: n.stack(what, 1)}, n.puppet("player"))
			x.World = &stage{}
			return tr.criteria[0].test.meets(x)
		}
		if !holds("egg") || holds("stick") {
			t.Errorf("%s: met with an egg: %v, with a stick: %v", c.doc, holds("egg"), holds("stick"))
		}
	}
}

func TestNamesOfFiles(t *testing.T) {
	r := newReader(t, testData(map[string]string{
		"data/a/advancement/deep/er/x.json": file("", true), "data/a/advancement/Big.json": file("", true), "data/a/advancement/x.txt": "",
		"data/a/advancements/x.json": "", "data/a/recipe/advancement/x.json": "", "data/b_-.1/advancement/x_-.1.json": file("a:deep/er/x", false),
	}))
	tr, err := r.tree(nil)
	if err == nil || err.Error() != "data/a/advancement/Big.json: clients cannot read this name" {
		t.Error(err)
	}
	if got := slices.Sorted(maps.Keys(tr.byName)); !slices.Equal(got, []key.Key{"a:deep/er/x", "b_-.1:x_-.1"}) {
		t.Error(got)
	}
}

func TestFields(t *testing.T) {
	r := newReader(t, testData(map[string]string{
		"data/a/advancement/plain.json": `{"criteria":{"x":{"trigger":"tick"},"y":{"trigger":"tick"}},"display":{"title":"t","description":{"text":"d"},"icon":"stone"}}`,
		"data/a/advancement/full.json": `{"parent":"a:plain","criteria":{"x":{"trigger":"tick"},"y":{"trigger":"tick"},"z":{"trigger":"tick"}},
			"requirements":[["z","x"],["y"],[]],"sends_telemetry_event":true,
			"display":{"title":["t"],"description":"d","icon":{"id":"egg","count":3},"frame":"goal","background":"gui/stone","show_toast":false,"announce_to_chat":false,"hidden":true},
			"rewards":{"experience":7,"recipes":["stick","a:b"],"loot":["a:c"],"function":"a:d"}}`,
		"data/a/advancement/challenge.json": `{"parent":"a:plain","criteria":{"x":{"trigger":"tick"}},"display":{"title":"t","description":"d","icon":"stone","frame":"challenge"}}`,
	}))
	tr, err := r.tree(nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, full := tr.byName["a:plain"], tr.byName["a:full"]
	d := plain.Display
	if plain.Parent != "" || plain.Telemetry || d.Title != text.Plain("t") || d.Frame != 0 || d.Background != "" || !d.Toast || d.Hidden || !plain.announced ||
		!reflect.DeepEqual(plain.Requirements, [][]string{{"x"}, {"y"}}) || !reflect.DeepEqual(plain.needs, [][]int{{0}, {1}}) || !reflect.DeepEqual(plain.reward, reward{}) {
		t.Errorf("%+v %+v", plain, d)
	}
	d = full.Display
	if full.Parent != "a:plain" || !full.Telemetry || d.Icon.Count != 3 || d.Icon.Item != r.items.Item("minecraft:egg") || d.Frame != 2 || d.Background != "minecraft:gui/stone" ||
		d.Toast || !d.Hidden || full.announced || !reflect.DeepEqual(full.Requirements, [][]string{{"z", "x"}, {"y"}, {}}) || !reflect.DeepEqual(full.needs, [][]int{{2, 0}, {1}, nil}) ||
		!reflect.DeepEqual(full.reward, reward{7, []key.Key{"minecraft:stick", "a:b"}, []any{key.Key("a:c")}, "a:d"}) {
		t.Errorf("%+v %+v", full, d)
	}
	challenge := tr.byName["a:challenge"]
	if got := challenge.Display.Frame; got != 1 {
		t.Error("the frame of a challenge is", got)
	}
	if plain.X != 0 || plain.Y != 0.5 || challenge.X != 1 || challenge.Y != 0 || full.X != 1 || full.Y != 1 {
		t.Error("places:", plain.X, plain.Y, challenge.X, challenge.Y, full.X, full.Y)
	}
}

// Datapacks have advancements with a criterion for every item. Twice as many are twice the work, not four times.
func TestManyCriteria(t *testing.T) {
	r := newReader(t, testData(nil))
	work := func(criteria int) float64 {
		doc := ""
		for i := range criteria {
			doc += fmt.Sprintf(`,"%d":{"trigger":"tick"}`, i)
		}
		return testing.AllocsPerRun(1, func() {
			if a, err := r.read("a:a", []byte(`{"criteria":{`+doc[1:]+`}}`)); err != nil || len(a.criteria) != criteria {
				t.Error(err)
			}
		})
	}
	if few, many := work(100), work(200); many > 3*few {
		t.Errorf("%v allocations for 100 criteria, %v for 200", few, many)
	}
}

// Every style that clients know is let through.
func TestStyles(t *testing.T) {
	for _, style := range []string{
		`"color":"dark_aqua","bold":true,"italic":false,"font":"uniform","insertion":"a"`, `"color":"#12aBcD"`, `"color":"#f","shadow_color":[1,0,0,0.5]`, `"extra":["a",{"text":"b"}],"with":[1,"a"]`,
		`"click_event":{"action":"change_page","page":2}`, `"click_event":{"action":"run_command","command":"say hi"}`, `"click_event":{"action":"copy_to_clipboard","value":"a"}`,
		`"click_event":{"action":"open_url","url":"https://a.b/c?d=e"}`, `"click_event":{"action":"show_dialog","dialog":"links"}`, `"click_event":{"action":"custom","id":"a:b"}`,
		`"click_event":{"action":"show_dialog","dialog":{"type":"notice","title":"a"}}`, `"click_event":{"action":"suggest_command","command":"/say hi"}`, `"shadow_color":5`,
		`"hover_event":{"action":"show_item","id":"iron_chestplate","count":2,"components":{"damage":5}}`, `"hover_event":{"action":"show_entity","id":"cow","uuid":"1-2-3-4-5","name":["a"]}`,
		`"hover_event":{"action":"show_text","value":["a",{"text":"b","color":"red"}]}`, `"hover_event":{"action":"show_entity","id":"cow","uuid":[1,2,3,4]}`,
		`"sprite":"block/stone","atlas":"blocks"`, `"player":"Steve"`, `"player":{"name":"Steve"},"translate":"t","fallback":"f"`,
		`"nbt":"a"`, `"extra":[{"nbt":"a","entity":"@s"},{"nbt":"a","block":"0 0 0"},{"nbt":"a","storage":"a:b"},{"nbt":"a","sprite":"b"}]`,
	} {
		r := newReader(t, testData(map[string]string{"data/a/advancement/a.json": `{"criteria":{"x":{"trigger":"tick"}},"display":{"title":{"text":"t",` + style + `},"description":"d","icon":"stone"}}`}))
		if tr, err := r.tree(nil); err != nil || len(tr.all) != 1 {
			t.Errorf("%s: %v", style, err)
		}
	}
}

// A criterion is found by what it is about, and once.
func TestIndex(t *testing.T) {
	conditions := []string{
		`"inventory_changed","conditions":{"items":[{"items":["egg","stone"]}]}`,
		`"inventory_changed","conditions":{"items":[{"items":"#food"}],"slots":{"empty":0}}`,
		`"inventory_changed","conditions":{"items":[{"count":5}]}`,
		`"inventory_changed","conditions":{"items":[{"items":"egg"},{"items":"stone"}]}`,
		`"inventory_changed"`,
		`"consume_item","conditions":{"item":{"items":"egg"}}`,
		`"recipe_unlocked","conditions":{"recipe":"stick"}`,
		`"recipe_crafted","conditions":{"recipes":["stick","a:b"]}`,
		`"player_generates_container_loot","conditions":{"loot_table":"a:c"}`,
		`"changed_dimension","conditions":{"to":"the_end"}`,
	}
	doc := ""
	for i, c := range conditions {
		doc += fmt.Sprintf(`,"%d":{"trigger":%s}`, i, c)
	}
	d := testData(map[string]string{"data/a/advancement/a.json": `{"criteria":{` + doc[1:] + `}}`})
	itemtest.Tag(d, "item", "food", "egg")
	r := newReader(t, d)
	tr, err := r.tree(nil)
	if err != nil {
		t.Fatal(err)
	}
	egg, stone := r.items.Item("minecraft:egg"), r.items.Item("minecraft:stone")
	for name, want := range map[key.Key]trigger{
		"inventory_changed":               {any: []int32{2, 3, 4}, byItem: map[registry.ID][]int32{egg: {0, 1}, stone: {0}}},
		"consume_item":                    {any: []int32{5}},
		"recipe_unlocked":                 {byName: map[key.Key][]int32{"minecraft:stick": {6}}},
		"recipe_crafted":                  {byName: map[key.Key][]int32{"minecraft:stick": {7}, "a:b": {7}}},
		"player_generates_container_loot": {byName: map[key.Key][]int32{"a:c": {8}}},
		"changed_dimension":               {any: []int32{9}},
	} {
		got := tr.triggers[key.MC(string(name))]
		if got == nil || !slices.Equal(got.any, want.any) || !maps.EqualFunc(got.byItem, want.byItem, slices.Equal) || !maps.EqualFunc(got.byName, want.byName, slices.Equal) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
