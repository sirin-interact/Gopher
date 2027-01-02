package loot

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// spot is a mob that knows where it is.
type spot struct {
	mob
	w      World
	at     geom.Vec3
	riders []Entity
}

func (s spot) Place() (w World, at, origin geom.Vec3) { return s.w, s.at, geom.Vec3{X: 100} }
func (s spot) Passengers() []Entity                   { return s.riders }

// layers is a world of stone below the height 64 and air above it.
type layers struct{ stone registry.State }

func (l layers) Block(p geom.BlockPos) (registry.State, bool) {
	if p.Y < 64 {
		return l.stone, true
	}
	return 0, p.Y < 320
}
func (l layers) Biome(geom.BlockPos) registry.ID { return 1 }
func (l layers) Open(p geom.BlockPos) bool       { return p.Y >= 64 }

// land is such a world that knows more.
type land struct{ layers }

func (land) Dimension() key.Key          { return "a:b" }
func (land) Smokey(p geom.BlockPos) bool { return p.X == 5 }
func (land) Within(p geom.BlockPos, structures []registry.ID) bool {
	return p.X == 5 && has(structures, 1)
}

func hills(t testing.TB) (*Tables, layers) {
	d := entitytest.New()
	items := itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "egg"})
	for _, name := range []key.Key{"minecraft:item", "minecraft:data_component_type"} {
		d.Reg[name] = items.Reg[name]
	}
	d.Items = items.Items
	itemtest.Registry(d, "enchantment", nil)
	itemtest.Registry(d, "worldgen/biome", []string{"plains", "desert"})
	itemtest.Registry(d, "worldgen/structure", []string{"mineshaft", "fortress"})
	itemtest.Files(d, map[string]string{"data/a/predicate/nothing.json": `null`, "data/a/predicate/egg.json": `{"type":"match_tool","predicate":{"items":"egg"}}`})
	stone, err := d.ParseState("stone")
	if err != nil {
		t.Fatal(err)
	}
	return tables(t, d), layers{stone}
}

func parse(t testing.TB, doc string) datafile.Node {
	t.Helper()
	n, err := datafile.Parse([]byte(doc))
	if err != nil {
		t.Fatal(doc, err)
	}
	return n
}

// What only some entities and worlds know is met by those, and never by the others.
func TestEntitiesInTheirPlace(t *testing.T) {
	l, plain := hills(t)
	full := land{plain}
	cow := func(at geom.Vec3, w World, riders ...Entity) spot {
		return spot{mob: mob{kind: l.items.ID("minecraft:entity_type", "minecraft:cow"), flags: map[string]bool{"is_on_ground": true}}, w: w, at: at, riders: riders}
	}
	player := mob{kind: l.items.ID("minecraft:entity_type", "minecraft:player")}
	feet, five := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}
	jumping := cow(feet, plain)
	jumping.flags = nil
	mounted := cow(feet, plain)
	mounted.mount = cow(feet, plain, player)

	for _, c := range []struct {
		doc     string
		yes, no Entity
	}{
		{`{"location":{"position":{"x":{"min":0,"max":1},"y":64,"z":0.5}}}`, cow(feet, plain), cow(five, plain)},
		{`{"location":{"position":{"y":{"min":64}}}}`, cow(feet, plain), cow(geom.Vec3{Y: 63.99}, plain)},
		{`{"location":{"position":{"y":{"min":64}}}}`, cow(feet, plain), cow(feet, nil)},
		{`{"location":{"biomes":"desert"}}`, cow(feet, plain), cow(feet, nil)},
		{`{"location":{"block":{"blocks":"stone"}}}`, cow(geom.Vec3{Y: 63.9}, plain), cow(feet, plain)},
		{`{"location":{"block":{"blocks":"air"}}}`, cow(feet, plain), cow(geom.Vec3{Y: 320}, plain)},
		{`{"location":{"can_see_sky":true}}`, cow(feet, plain), cow(geom.Vec3{Y: 63.9}, plain)},
		{`{"location":{"dimension":"a:b"}}`, cow(feet, full), cow(feet, plain)},
		{`{"location":{"smokey":true}}`, cow(five, full), cow(feet, full)},
		{`{"location":{"smokey":true}}`, cow(five, full), cow(five, plain)},
		{`{"location":{"smokey":false}}`, cow(feet, full), cow(feet, plain)},
		{`{"location":{"structures":["mineshaft","fortress"]}}`, cow(five, full), cow(five, plain)},
		{`{"location":{"structures":"fortress"}}`, cow(five, full), cow(feet, full)},
		{`{"stepping_on":{"block":{"blocks":"stone"}}}`, cow(feet, plain), jumping},
		{`{"minecraft:stepping_on":{"block":{"blocks":"stone"}}}`, cow(feet, plain), cow(geom.Vec3{Y: 64.5}, plain)},
		{`{"stepping_on":{"dimension":"a:b"}}`, cow(feet, full), cow(feet, plain)},
		{`{"distance":{"x":99.5,"horizontal":{"max":100}}}`, cow(feet, nil), cow(five, nil)},
		{`{"distance":{"horizontal":50,"z":30}}`, cow(geom.Vec3{X: 60, Y: 9, Z: 30}, nil), cow(geom.Vec3{X: 50, Z: 30}, nil)},
		{`{"minecraft:distance":{"absolute":{"min":64},"y":{"max":64}}}`, cow(feet, nil), cow(geom.Vec3{X: 100, Y: 63}, nil)},
		{`{"distance":{"absolute":{"max":30}}}`, cow(geom.Vec3{X: 120, Y: 5}, nil), cow(geom.Vec3{X: 120, Y: 25}, nil)},
		{`{"distance":{"x":{"min":5}}}`, cow(geom.Vec3{X: 106}, nil), cow(geom.Vec3{X: 104}, nil)},
		{`{"passenger":{"type":"player"}}`, cow(feet, plain, cow(feet, plain), player), cow(feet, plain, cow(feet, plain))},
		{`{"vehicle":{"type":"cow","passenger":{"type":"player"}}}`, mounted, cow(feet, plain, player)},
	} {
		n := parse(t, c.doc)
		test := l.Entity(n)
		if n.Err() != nil {
			t.Errorf("%s: %v", c.doc, n.Err())
			continue
		}
		if !test(c.yes) || test(c.no) || test(mob{}) {
			t.Errorf("%s: met by the right one: %v, by the other: %v, by one without a place: %v", c.doc, test(c.yes), test(c.no), test(mob{}))
		}
	}

	for _, doc := range []string{`{"type_specific":{"type":"player","looking_at":{"type":"cow"}}}`, `{"type_specific/player":{"looking_at":{"type":"cow"}}}`} {
		n := parse(t, doc)
		if test := l.Entity(n); n.Err() != nil || test(cow(feet, full)) {
			t.Errorf("%s: %v", doc, n.Err())
		}
	}
}

func TestPlacesAndStates(t *testing.T) {
	l, w := hills(t)
	n := parse(t, `{"block":{"blocks":"stone"},"position":{"x":{"max":3}}}`)
	if place := l.Place(n); n.Err() != nil || !place(w, geom.Vec3{X: 3, Y: 63}) || place(w, geom.Vec3{X: 4, Y: 63}) || place(w, geom.Vec3{X: 3, Y: 64}) {
		t.Error("place", n.Err())
	}
	n = parse(t, `{"type":"location_check","offsetX":3,"offsetY":-2,"offsetZ":7,"predicate":{"position":{"x":{"min":3.4,"max":3.6},"y":{"min":61.4,"max":61.6},"z":{"min":7.4,"max":7.6}}}}`)
	if holds := l.When(n); n.Err() != nil || !holds(&Context{World: w, At: geom.BlockPos{Y: 63}}) || holds(&Context{World: w, At: geom.BlockPos{X: 1, Y: 63}}) {
		t.Error("the middle of a block further away", n.Err())
	}
	n = parse(t, `{"blocks":["snow","stone"],"state":{"layers":{"min":"2","max":"3"}}}`)
	snow := func(layers string) registry.State {
		s, err := l.items.Data.ParseState("snow[layers=" + layers + "]")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if fits := l.State(n.Field("blocks"), n.Field("state")); n.Err() != nil || fits(snow("1")) || !fits(snow("2")) || !fits(snow("3")) || fits(snow("4")) || fits(w.stone) {
		t.Error("state", n.Err())
	}
	if fits := l.State(n.Field("missing"), n.Field("missing")); !fits(w.stone) {
		t.Error("a state without conditions")
	}
	n = parse(t, `{"items":"egg","count":{"min":2}}`)
	if fits := l.Item(n); n.Err() != nil || !fits(l.stack("egg", 2)) || fits(l.stack("egg", 1)) || fits(l.stack("stone", 2)) || fits(item.Stack{}) {
		t.Error("item", n.Err())
	}
	n = parse(t, `{"tags":[{"id":"is_fall"}],"direct_entity":{"type":"cow"}}`)
	x := &Context{Damage: true, DamageType: l.items.ID("minecraft:damage_type", "minecraft:fall"), Direct: mob{kind: l.items.ID("minecraft:entity_type", "minecraft:cow")}}
	hurts := l.Hurts(n)
	met := hurts(x)
	x.Direct = nil
	if n.Err() != nil || !met || hurts(x) || hurts(&Context{}) {
		t.Error("damage", n.Err())
	}
}

// A place is the middle of a block, unless somebody knows it better.
func TestExactPlace(t *testing.T) {
	l, w := hills(t)
	n := parse(t, `{"type":"location_check","offsetY":-1,"predicate":{"position":{"x":{"max":3.4},"y":{"min":63.5}}}}`)
	holds := l.When(n)
	for _, c := range []struct {
		x    Context
		want bool
	}{
		{Context{At: geom.BlockPos{X: 2, Y: 64}}, true},
		{Context{At: geom.BlockPos{X: 3, Y: 64}}, false},
		{Context{At: geom.BlockPos{X: 3, Y: 64}, Exact: geom.Vec3{X: 3.4, Y: 64.5}}, false},
		{Context{At: geom.BlockPos{X: 3, Y: 64}, Exact: geom.Vec3{X: 3.4, Y: 64.5}, IsExact: true}, true},
		{Context{At: geom.BlockPos{X: 2, Y: 64}, Exact: geom.Vec3{X: 2, Y: 64.4}, IsExact: true}, false},
	} {
		c.x.World = w
		if got := holds(&c.x); n.Err() != nil || got != c.want {
			t.Errorf("%v, %v: %v, %v", c.x.At, c.x.Exact, got, n.Err())
		}
	}
}

func TestRanges(t *testing.T) {
	for _, c := range []struct {
		doc     string
		yes, no float64
	}{
		{`5`, 5, 5.1}, {`{"min":5}`, 5, 4.9}, {`{"max":-5}`, -5, -4}, {`{"min":1,"max":2}`, 1.5, 3}, {`{"min":1,"max":2}`, 1, 0},
	} {
		n := parse(t, c.doc)
		if within := Within(n); n.Err() != nil || !within(c.yes) || within(c.no) {
			t.Errorf("%s: %v", c.doc, n.Err())
		}
	}
	n := parse(t, `{"b":3}`)
	if r := Ranges(n, "a", "b"); n.Err() != nil || !r[0](-1e9) || !r[1](3) || r[1](4) {
		t.Error("one of two ranges", n.Err())
	}
}

func TestAnyOf(t *testing.T) {
	l, _ := hills(t)
	n := parse(t, `{"type":"any_of","terms":[{"type":"killed_by_player"},{"type":"match_tool","predicate":{"items":"egg"}}]}`)
	holds, egg := l.When(n), l.stack("egg", 1)
	if n.Err() != nil || !holds(&Context{ByPlayer: true}) || !holds(&Context{Tool: egg}) || !holds(&Context{ByPlayer: true, Tool: egg}) || holds(&Context{Tool: l.stack("stone", 1)}) {
		t.Error(n.Err())
	}
}

func TestWhomLightningStruck(t *testing.T) {
	l, _ := hills(t)
	small, large := mob{details: map[string]any{"cube_mob/size": int32(1)}}, mob{details: map[string]any{"cube_mob/size": int32(4)}}
	for _, doc := range []string{
		`{"type_specific":{"type":"lightning","entity_struck":{"type_specific":{"type":"slime","size":1}}}}`,
		`{"minecraft:type_specific/lightning":{"entity_struck":{"minecraft:type_specific/cube_mob":{"size":1}}}}`,
	} {
		n := parse(t, doc)
		fits := l.Entity(n)
		for _, c := range []struct {
			what   string
			struck any
			want   bool
		}{{"nobody", nil, false}, {"another one", []Entity{large}, false}, {"the right one, too", []Entity{large, small}, true}} {
			if got := fits(mob{details: map[string]any{"lightning/entity_struck": c.struck}}); n.Err() != nil || got != c.want {
				t.Errorf("%s: %s: %v (%v)", doc, c.what, got, n.Err())
			}
		}
	}
}

// TestPotionsOfBeings reads what is in a cloud, by names as up to 26.2, and with its effects.
func TestPotionsOfBeings(t *testing.T) {
	l, _ := hills(t)
	cloud := mob{components: map[key.Key]any{"minecraft:potion_contents": nbt.NewCompound().Put("potion", "minecraft:swiftness")}}
	for doc, want := range map[string]bool{
		`{"predicates":{"potion_contents":"swiftness"}}`:                               true,
		`{"predicates":{"minecraft:potion_contents":["water","minecraft:swiftness"]}}`: true,
		`{"predicates":{"potion_contents":"water"}}`:                                   false,
		`{"predicates":{"potion_contents":{"potions":"swiftness"}}}`:                   true,
		`{"predicates":{"potion_contents":{"potions":["water"]}}}`:                     false,
	} {
		n := parse(t, doc)
		if fits := l.Entity(n); n.Err() != nil || fits(cloud) != want || fits(mob{}) {
			t.Errorf("%s: %v (%v)", doc, !want, n.Err())
		}
	}
}

// TestSpellingsOfComponents: some components may be written in a short way, and mean the same then.
func TestSpellingsOfComponents(t *testing.T) {
	l, _ := hills(t)
	kinds := l.items.Data.Reg[componentTypes]
	for name := range shortForms {
		if _, ok := kinds.ByKey[name]; !ok {
			kinds.ByKey[name], kinds.Keys = registry.ID(len(kinds.Keys)), append(kinds.Keys, name)
		}
	}
	of := func(name key.Key, v any) mob { return mob{components: map[key.Key]any{name: v}} }
	named := nbt.NewCompound().Put("name", "Eve")
	block := nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1))
	for _, c := range []struct {
		have mob
		doc  string
		want bool
	}{
		{of("minecraft:custom_name", "Eve"), `{"custom_name":{"text":"Eve"}}`, true}, {of("minecraft:custom_name", nbt.NewCompound().Put("text", "Eve")), `{"custom_name":"Eve"}`, true},
		{of("minecraft:custom_name", "Eve"), `{"custom_name":{"text":"Eve","bold":true}}`, false}, {of("minecraft:profile", named), `{"profile":"Eve"}`, true}, {of("minecraft:profile", named), `{"profile":"Eva"}`, false},
		{of("minecraft:sulfur_cube_content", block), `{"sulfur_cube_content":{"id":"minecraft:stone"}}`, true}, {of("minecraft:sulfur_cube_content", block), `{"sulfur_cube_content":{"id":"minecraft:stone","count":2}}`, false},
	} {
		n := parse(t, `{"components":`+c.doc+`}`)
		if got := l.Entity(n)(c.have); n.Err() != nil || got != c.want {
			t.Errorf("%s: %v (%v)", c.doc, got, n.Err())
		}
	}
}

// Files with mistakes are reported, also where something is missing that would be a crash or be met by everything.
func TestMistakes(t *testing.T) {
	l, _ := hills(t)
	when := func(n datafile.Node) { l.When(n) }
	entity := func(n datafile.Node) { l.Entity(n) }
	place := func(n datafile.Node) { l.Place(n) }
	thing := func(n datafile.Node) { l.Item(n) }
	for _, c := range []struct {
		read         func(datafile.Node)
		doc, mistake string
	}{
		{when, `null`, "want a condition"},
		{when, `[null]`, "[0]: null has no meaning here"},
		{when, `{"type":"all_of","terms":[null]}`, "terms[0]: null has no meaning here"},
		{when, `{"type":"any_of","terms":[null]}`, "terms[0]: null has no meaning here"},
		{when, `{"type":"all_of"}`, "terms: want conditions"},
		{when, `{"type":"any_of","term":[]}`, "terms: want conditions"},
		{when, `{"type":"inverted"}`, "term: want a condition"},
		{when, `"a:nothing"`, "there is nothing in it"},
		{when, `"a:missing"`, "no such file"},
		{when, `{"type":"mood"}`, "unknown condition"},
		{when, `{"type":"entity_properties","entity":"nobody","predicate":{}}`, "unknown entity"},
		{when, `{"type":"match_block","blocks":"stone","nbt":"{"}`, "nbt: snbt: expected"},
		{when, `{"type":"match_block","blocks":"stone","nbt":"[]"}`, "nbt: want an object"},
		{place, `{"block":{"predicates":{"mood":{}}}}`, "block.predicates.mood: unknown component"},
		{place, `{"position":{"x":"5.."}}`, "position.x: want a number or a range"},
		{place, `{"dimension":5}`, "dimension: want text"},
		{place, `{"smokey":1}`, "smokey: want true or false"},
		{place, `{"structures":"castle"}`, `no "castle"`},
		{entity, `{"distance":5}`, "distance: want an object"},
		{entity, `{"stepping_on":{"block":{"blocks":"nothing"}}}`, `no "nothing"`},
		{entity, `{"passenger":{"mood":5}}`, "passenger.mood: unknown entity condition"},
		{entity, `{"components":{"sheep/":"x"}}`, "components.sheep/: unknown component"},
		{entity, `{"predicates":{"minecraft:cow/varient":"x"}}`, "predicates.minecraft:cow/varient: unknown component"},
		{thing, `{"count":{"min":5,"max":2}}`, "count: min is above max"},
		{thing, `{"components":{"!damage":{}}}`, "components.!damage: want the name of a component"},
		{thing, `{"predicates":{"damage":{"damage":{"min":7,"max":3}}}}`, "predicates.damage.damage: min is above max"},
		{thing, `{"predicates":{"damage":5}}`, "predicates.damage: want an object"},
		{thing, `{"predicates":{"enchantments":{}}}`, "predicates.enchantments: want a list"},
		{thing, `{"predicates":{"enchantments":["sharpness"]}}`, "predicates.enchantments[0]: want an object"},
		{thing, `{"predicates":{"custom_data":"{a:"}}`, "predicates.custom_data: snbt"},
		{thing, `{"predicates":{"custom_data":"[]"}}`, "predicates.custom_data: want an object"},
		{thing, `{"predicates":{"container":{"items":[]}}}`, "predicates.container.items: want an object"},
		{thing, `{"predicates":{"container":{"items":{"contains":{}}}}}`, "items.contains: want a list"},
		{thing, `{"predicates":{"container":{"items":{"count":[{"count":1}]}}}}`, "items.count[0]: want test and count"},
		{thing, `{"predicates":{"firework_explosion":{"shape":"moon"}}}`, "firework_explosion.shape: want one of small_ball"},
		{thing, `{"predicates":{"max_stack_size":5}}`, "predicates.max_stack_size: want an object"},
	} {
		n := parse(t, c.doc)
		if c.read(n); n.Err() == nil || !strings.Contains(n.Err().Error(), c.mistake) {
			t.Errorf("%s: %v", c.doc, n.Err())
		}
	}
	n := parse(t, `["a:egg",{"type":"inverted","term":{"type":"killed_by_player"}}]`)
	if holds := l.When(n); n.Err() != nil || !holds(&Context{Tool: l.stack("egg", 1)}) || holds(&Context{Tool: l.stack("egg", 1), ByPlayer: true}) || holds(&Context{}) {
		t.Error("a file and an inverted condition", n.Err())
	}
}

// A file that names itself twice is not read again and again.
func TestFilesInACircle(t *testing.T) {
	l, _ := hills(t)
	reads := 0
	l.items.Data.Files = func(string) ([]byte, bool) {
		if reads++; reads > 2*maxDepth {
			t.Fatal("reading does not end")
		}
		return []byte(`{"type":"any_of","terms":["a:ring","a:ring"]}`), true
	}
	n := parse(t, `"a:ring"`)
	if l.When(n); n.Err() == nil || !strings.Contains(n.Err().Error(), "files include each other") {
		t.Error(n.Err())
	}
}

// Only files that include each other count together, however many there are.
func TestManyReferences(t *testing.T) {
	l, _ := hills(t)
	l.items.Data.Files = func(name string) ([]byte, bool) {
		if strings.Contains(name, "/predicate/") {
			return []byte(`{"type":"any_of","terms":[]}`), true
		}
		return []byte(`3`), true
	}
	for what, read := range map[string]func() error{
		"conditions": func() error { n := parse(t, `"a:never"`); l.When(n); return n.Err() },
		"rewards": func() error {
			n := parse(t, `[{"pools":[{"rolls":"a:three","entries":[{"type":"empty"}]}]}]`)
			l.Several(n)
			return n.Err()
		},
		"numbers": func() error { _, _, err := l.Number(snbt(t, `"a:three"`), intFolder); return err },
	} {
		for i := range maxFiles + 1 {
			if err := read(); err != nil {
				t.Errorf("%s, time %d: %v", what, i+1, err)
				break
			}
		}
	}
}

// A potion is known by its name, and since 26.3 also by its effects together with those that the item adds.
func TestPotions(t *testing.T) {
	l, _ := hills(t)
	bottle := func(contents string) item.Stack {
		return l.items.With(l.stack("egg", 1), l.items.Types.PotionContents, snbt(t, contents))
	}
	bottles := map[string]item.Stack{
		"water": bottle(`{potion:"minecraft:water"}`), "swift": bottle(`{potion:"minecraft:swiftness"}`), "own": bottle(`{custom_effects:[{id:"minecraft:speed",duration:50,amplifier:2b,show_particles:0b}]}`),
		"both": bottle(`{potion:"minecraft:swiftness",custom_effects:[{id:"minecraft:poison",duration:50}]}`), "none": l.stack("egg", 1),
	}
	const refused = "refused"
	for protocol, docs := range map[int32]map[string]string{
		potionsHaveEffects - 1: {`"swiftness"`: "both swift", `["water","swiftness"]`: "both swift water", `[]`: "", `{}`: refused, `{"potions":"water"}`: refused, `"nothing"`: refused, `5`: refused},
		potionsHaveEffects: {
			`"swiftness"`: refused, `["water"]`: refused, `{}`: "both own swift water", `{"potions":"water"}`: "water", `{"potions":[]}`: "", `{"potions":"nothing"}`: refused,
			`{"effects":{"contains":[{"speed":{}}]}}`: "both own swift", `{"effects":{"contains":[{"speed":{"duration":{"min":100}}}]}}`: "both swift",
			`{"effects":{"contains":[{"speed":{"amplifier":2,"visible":false}}]}}`: "own", `{"effects":{"contains":[{"speed":{}},{"poison":{"visible":true}}]}}`: "both",
			`{"effects":{"contains":[{"speed":{"amplifier":2},"poison":{}}]}}`: "both own", `{"effects":{"contains":[{}]}}`: "", `{"effects":{"size":1}}`: "own swift",
			`{"effects":{"count":[{"test":{"speed":{}},"count":0}]}}`: "water", `{"potions":"swiftness","effects":{"size":2}}`: "both", `{"effects":[]}`: refused,
			`{"effects":{"contains":{"speed":{}}}}`: refused, `{"effects":{"contains":["speed"]}}`: refused, `{"effects":{"count":[{"test":{"speed":{}}}]}}`: refused, `{"effects":{"size":{"min":2,"max":1}}}`: refused,
		},
	} {
		l.items.Data.Version.Protocol = protocol
		for doc, want := range docs {
			n := parse(t, `{"predicates":{"potion_contents":`+doc+`}}`)
			fits := l.Item(n)
			if n.Err() != nil || want == refused {
				if n.Err() == nil || want != refused {
					t.Errorf("%d: %s: %v, want %s", protocol, doc, n.Err(), want)
				}
				continue
			}
			trigger := parse(t, doc)
			if same := l.Potion(trigger); trigger.Err() != nil || same(bottles["swift"]) != fits(bottles["swift"]) {
				t.Errorf("%d: %s of an advancement: %v", protocol, doc, trigger.Err())
			}
			var got []string
			for name, s := range bottles {
				if fits(s) {
					got = append(got, name)
				}
			}
			slices.Sort(got)
			if strings.Join(got, " ") != want {
				t.Errorf("%d: %s fits %v, want %s", protocol, doc, got, want)
			}
		}
	}
}
