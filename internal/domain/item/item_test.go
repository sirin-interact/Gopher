package item_test

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func testCatalog(t testing.TB) *item.Catalog {
	bundle := map[string]any{"bundle_contents": &nbt.List{}}
	return catalog(t, itemtest.Data(
		itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "ender_pearl", Stack: 16}, itemtest.Spec{Name: "sword", Durability: 250},
		itemtest.Spec{Name: "bundle", Stack: 1, Components: bundle}, itemtest.Spec{Name: "red_bundle", Stack: 1, Components: bundle},
	))
}

func stack(c *item.Catalog, name string, n int32) item.Stack {
	return item.Stack{Item: c.Item(key.MC(name)), Count: n}
}

// A list may name the same long tag again and again.
func TestSetWithRepeats(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "sword"})
	const long = 1000
	tag := make([]registry.ID, long)
	for i := range tag {
		tag[i] = registry.ID(i + 1)
	}
	d.Tags = map[key.Key]map[key.Key][]registry.ID{"minecraft:item": {"mod:all": tag}}
	names := nbt.NewList(nbt.String)
	for range 1000 {
		names.Append("#mod:all")
	}
	names.Append("stone")
	c := catalog(t, d)
	ids, err := c.Set("minecraft:item", names)
	if err != nil || !slices.IsSorted(ids) || !slices.Contains(ids, c.Item("minecraft:stone")) || len(ids) < long || len(ids) > long+1 || cap(ids) > 4*long {
		t.Errorf("%d ids with room for %d, %v", len(ids), cap(ids), err)
	}
}

func TestSplit(t *testing.T) {
	c := testCatalog(t)
	s := stack(c, "stone", 10)
	if got := s.Split(4); got.Count != 4 || s.Count != 6 {
		t.Errorf("split 4 of 10: %v and %v", got, s)
	}
	if got := s.Split(-1); !got.Empty() || s.Count != 6 {
		t.Errorf("split -1: %v and %v", got, s)
	}
	if got := s.Split(9); got.Count != 6 || s != (item.Stack{}) {
		t.Errorf("split 9 of 6: %v and %v", got, s)
	}
	if got := s.WithCount(3); got != (item.Stack{}) {
		t.Errorf("nothing became %v", got)
	}
}

func TestPatchDropsDefaults(t *testing.T) {
	c := testCatalog(t)
	sword := stack(c, "sword", 1)
	worn := c.WithDamage(sword, 7)
	named := c.With(worn, c.Types.CustomName, "Blade")
	if c.Damage(worn) != 7 || c.MaxDamage(worn) != 250 || !c.Damageable(worn) || c.StackSize(worn) != 1 {
		t.Errorf("worn sword: %+v", worn.Patch)
	}
	if name, ok := c.PlainName(named); !ok || name != "Blade" || item.Same(named, worn) {
		t.Errorf("name %q %v", name, ok)
	}
	if back := c.WithDamage(c.Without(named, c.Types.CustomName), 0); back.Patch != nil || !item.Equal(back, sword) {
		t.Errorf("the patch did not vanish: %+v", back.Patch)
	}
	bare := c.Without(sword, c.Types.MaxDamage)
	if c.Damageable(bare) || c.Has(bare, c.Types.MaxDamage) || len(bare.Patch.Removed) != 1 {
		t.Errorf("removed default: %+v", bare.Patch)
	}
	if again := c.With(bare, c.Types.MaxDamage, int32(250)); again.Patch != nil {
		t.Errorf("the default came back as a patch: %+v", again.Patch)
	}
	if c.Damage(c.WithDamage(sword, 9999)) != 250 {
		t.Error("damage above the maximum")
	}
	if got := c.Transmute(named, c.Item("minecraft:stone"), 3); got.Count != 3 || c.Damage(got) != 0 || !c.Has(got, c.Types.CustomName) {
		t.Errorf("transmuted: %+v", got)
	}
	if s := c.With(sword, registry.None, int32(1)); s.Patch != nil {
		t.Error("a component this version lacks was stored")
	}
}

func TestSavedForm(t *testing.T) {
	c := testCatalog(t)
	in, err := nbt.Parse(`{id:sword,components:{damage:3b,enchantment_glint_override:1b,"minecraft:custom_name":{text:"Blade"},"!repair_cost":{}}}`)
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.Decode(in.(*nbt.Compound))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := c.Get(s, component(c, "enchantment_glint_override")); v != true {
		t.Errorf("glint is %T %v", v, v)
	}
	if v, _ := c.Get(s, c.Types.Damage); v != int32(3) {
		t.Errorf("damage is %T %v", v, v)
	}
	want := `{id:"minecraft:sword",count:1,components:{"minecraft:damage":3,"minecraft:custom_name":"Blade","minecraft:enchantment_glint_override":1b,"!minecraft:repair_cost":{}}}`
	expect, _ := nbt.Parse(want)
	if got := c.Encode(s); !nbt.Equal(got, expect) {
		t.Errorf("saved as %s", nbt.Format(got))
	}
	if again, err := c.Decode(c.Encode(s)); err != nil || !item.Equal(again, s) {
		t.Errorf("round trip gives %+v (%v)", again, err)
	}
	for _, bad := range []string{`{}`, `{id:"nothing"}`, `{id:stone,components:{unheard_of:1}}`} {
		v, _ := nbt.Parse(bad)
		if _, err := c.Decode(v.(*nbt.Compound)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	for data, want := range map[string]item.Stack{`{id:air}`: {}, `{id:stone,count:99}`: stack(c, "stone", 99), `{id:stone,count:0}`: stack(c, "stone", 1), `{id:stone,count:100}`: stack(c, "stone", 1)} {
		v, _ := nbt.Parse(data)
		if s, err := c.Decode(v.(*nbt.Compound)); err != nil || s != want {
			t.Errorf("%s is %v (%v)", data, s, err)
		}
	}
	if c.EncodeNested(stack(c, "stone", 1)).Has("count") || !c.EncodeNested(stack(c, "stone", 2)).Has("count") {
		t.Error("nested counts are wrong")
	}
}

// Whole numbers of components lose their fraction, as on the official servers. Only too large fractions become the closest number.
func TestNumbersOfComponents(t *testing.T) {
	c := testCatalog(t)
	for _, x := range []struct {
		in    any
		whole int32
		small int8
	}{
		{-1.5, -1, -1}, {-0.5, 0, 0}, {float32(-1.5), -1, -1}, {1.9, 1, 1}, {300.7, 300, 44}, {-129.0, -129, 127},
		{3e9, math.MaxInt32, -1}, {float32(3e9), math.MaxInt32, -1}, {1e30, math.MaxInt32, -1}, {-3e9, math.MinInt32, 0}, {-1e30, math.MinInt32, 0},
		{int64(3e9), -1294967296, 0}, {int32(300), 300, 44},
	} {
		p, err := c.DecodePatch(nbt.NewCompound().Put("dyed_color", x.in).Put("fireworks", nbt.NewCompound().Put("flight_duration", x.in)))
		if err != nil {
			t.Errorf("%v: %v", x.in, err)
			continue
		}
		s := stack(c, "stone", 1)
		s.Patch = p
		if v, _ := c.Get(s, c.Types.DyedColor); v != x.whole {
			t.Errorf("%v is the color %v, want %d", x.in, v, x.whole)
		}
		v, _ := c.Get(s, component(c, "fireworks"))
		if n, _ := v.(*nbt.Compound).Int64("flight_duration"); n != int64(x.small) {
			t.Errorf("%v is the duration %d, want %d", x.in, n, x.small)
		}
	}
}

func TestSongsOfRecords(t *testing.T) {
	for _, v := range []struct {
		protocol int32
		wire     string
		want     any
	}{
		{774, "\x01\x02", "minecraft:cat"}, {774, "\x00\x0dminecraft:cat", "minecraft:cat"}, {775, "\x02", "minecraft:cat"},
		{775, "\x04", item.Opaque("\x04")}, {775, "\x00\x01", item.Opaque("\x00\x01")},
	} {
		d := itemtest.Data(itemtest.Spec{Name: "disc", Components: map[string]any{"jukebox_playable": nil}})
		d.Version.Protocol = v.protocol
		itemtest.Registry(d, "jukebox_song", []string{"13", "cat"})
		disc := d.Items[1].Components
		disc[len(disc)-1].Wire = []byte(v.wire)
		c := catalog(t, d)
		if got, _ := c.Get(stack(c, "disc", 1), c.Types.JukeboxPlayable); !reflect.DeepEqual(got, v.want) {
			t.Errorf("%q of protocol %d is the song %v", v.wire, v.protocol, got)
		}
	}
}

func TestFilesGiveExactTypes(t *testing.T) {
	c := testCatalog(t)
	doc, err := datafile.Parse([]byte(`{"id":"stone","count":2,"components":{"potion_contents":{"potion":"water","custom_effects":[{"id":"speed","duration":3.0}]},
		"food":{"nutrition":1.0,"saturation":2,"can_always_eat":false},"lore":["a",{"text":"b","bold":true}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := doc.Stack(c)
	if doc.Err() != nil {
		t.Fatal(doc.Err())
	}
	want, _ := nbt.Parse(`{id:"minecraft:stone",count:2,components:{"minecraft:potion_contents":{potion:"minecraft:water",custom_effects:[{id:"minecraft:speed",duration:3}]},
		"minecraft:food":{nutrition:1,saturation:2f},"minecraft:lore":[{"":"a"},{text:"b",bold:1b}]}}`)
	if got := c.Encode(s); !nbt.Equal(got, want) {
		t.Errorf("got %s", nbt.Format(got))
	}
	for _, bad := range []string{`{"id":"nothing"}`, `{"id":"stone","count":0}`, `{"id":"stone","count":1.5}`, `{"id":"stone","components":{"x":1}}`, `{"id":"stone","components":[]}`, `[]`} {
		doc, err := datafile.Parse([]byte(bad))
		if err != nil {
			t.Fatal(err)
		}
		if doc.Stack(c); doc.Err() == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	if _, err := datafile.Parse([]byte(`{} {}`)); err == nil {
		t.Error("two documents were accepted")
	}
}

// The official servers save the first of these colors as -32961.
func TestColorsOfFiles(t *testing.T) {
	c := testCatalog(t)
	for written, want := range map[string]int32{"[1.0,0.5,0.25]": -32961, "[1,0.5,0.25]": -32961, "[1.0,0.5,0.25,0]": 0xFF7F3F, "[0,0.1,1]": -16770561, "[0,0,0]": -1 << 24} {
		doc, err := datafile.Parse([]byte(`{"id":"stone","components":{"dyed_color":` + written + `,"custom_name":{"text":"a","shadow_color":` + written + `}}}`))
		if err != nil {
			t.Fatal(err)
		}
		s := doc.Stack(c)
		if doc.Err() != nil {
			t.Fatal(doc.Err())
		}
		for name, want := range map[string]any{"dyed_color": want, "custom_name": nbt.NewCompound().Put("text", "a").Put("shadow_color", want)} {
			got, _ := c.Get(s, component(c, name))
			if _, ok := c.Hash(component(c, name), got); !ok || !nbt.Equal(got, want) {
				t.Errorf("%s from %s is %s", name, written, nbt.Format(got))
			}
		}
	}
}

func TestMatches(t *testing.T) {
	c := testCatalog(t)
	h := item.NewHashes(c)
	s := c.With(c.WithDamage(stack(c, "sword", 1), 5), c.Types.CustomName, "Blade")
	hashes := map[registry.ID]int32{c.Types.Damage: 0x2672e6ef, c.Types.CustomName: -1613705431}
	if !h.Matches(s, s.Item, 1, hashes, nil) || !h.Matches(item.Stack{}, 0, 0, nil, nil) {
		t.Error("a correct claim was refused")
	}
	if h.Matches(s, s.Item, 2, hashes, nil) || h.Matches(s, s.Item+1, 1, hashes, nil) || h.Matches(s, s.Item, 1, nil, nil) ||
		h.Matches(s, s.Item, 1, map[registry.ID]int32{c.Types.Damage: 1, c.Types.CustomName: -1613705431}, nil) ||
		h.Matches(item.Stack{}, s.Item, 1, nil, nil) || h.Matches(s, s.Item, 1, hashes, []registry.ID{1}) {
		t.Error("a wrong claim was accepted")
	}
	opaque := c.With(stack(c, "stone", 1), component(c, "creative_slot_lock"), item.Opaque{})
	if h.Matches(opaque, opaque.Item, 1, map[registry.ID]int32{component(c, "creative_slot_lock"): 0}, nil) {
		t.Error("a component without a hash was trusted")
	}
	if n := testing.AllocsPerRun(100, func() { h.Matches(s, s.Item, 1, hashes, nil) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
	for i := range int32(1000) {
		x := c.WithDamage(stack(c, "sword", 1), i%200+1)
		hash, _ := c.Hash(c.Types.Damage, i%200+1)
		if claim := map[registry.ID]int32{c.Types.Damage: hash}; !h.Matches(x, x.Item, 1, claim, nil) || h.Matches(x, x.Item, 1, map[registry.ID]int32{c.Types.Damage: hash + 1}, nil) {
			t.Fatalf("wrong answer for sword %d", i)
		}
	}
}

func TestSameByHash(t *testing.T) {
	c := testCatalog(t)
	h, stone, sword := item.NewHashes(c), stack(c, "stone", 1), stack(c, "sword", 1)
	var all []item.Stack
	for range 2 { // equal ones that share nothing
		all = append(all, item.Stack{}, stone, stone.WithCount(3), sword, c.WithDamage(sword, 5), c.WithDamage(sword, 6),
			c.With(stone, c.Types.CustomName, "Blade"), c.With(sword, c.Types.CustomName, "Blade"), c.With(c.WithDamage(sword, 5), c.Types.CustomName, "Blade"),
			c.With(stone, component(c, "custom_data"), nbt.NewCompound().Put("a", int32(1)).Put("b", int32(2))),
			c.With(stone, component(c, "custom_data"), nbt.NewCompound().Put("b", int32(2)).Put("a", int32(1))),
			c.With(stone, component(c, "creative_slot_lock"), item.Opaque{1}), c.With(stone, component(c, "creative_slot_lock"), item.Opaque{2})) // without a hash
	}
	for i, a := range all {
		for j, b := range all {
			if want := item.Same(a, b); h.Same(a, b) != want {
				t.Errorf("%d and %d are the same: want %v", i, j, want)
			}
		}
	}
}

func TestBundles(t *testing.T) {
	c := testCatalog(t)
	stone, pearl, bundle := stack(c, "stone", 64), stack(c, "ender_pearl", 16), stack(c, "bundle", 1)
	if n := c.BundleRoom(nil, stone); n != 64 {
		t.Errorf("%d stones fit into an empty bundle", n)
	}
	half := []item.Stack{stone.WithCount(32)}
	if n := c.BundleRoom(half, pearl); n != 8 {
		t.Errorf("%d pearls fit into half a bundle", n)
	}
	inner := c.WithNested(stack(c, "red_bundle", 1), c.Types.BundleContents, half)
	if n := c.BundleRoom([]item.Stack{inner}, stone); n != 28 {
		t.Errorf("%d stones fit beside a half full bundle", n)
	}
	if n := c.BundleRoom([]item.Stack{stone}, pearl); n != 0 {
		t.Errorf("%d pearls fit into a full bundle", n)
	}
	got, ok := c.Nested(c.WithNested(bundle, c.Types.BundleContents, []item.Stack{inner, pearl}), c.Types.BundleContents)
	if !ok || len(got) != 2 || !item.Equal(got[0], inner) || !item.Equal(got[1], pearl) {
		t.Errorf("content %v %v", got, ok)
	}
	broken := c.With(bundle, c.Types.BundleContents, nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "gone")))
	if _, ok := c.Nested(broken, c.Types.BundleContents); ok {
		t.Error("a bundle with an unknown item may be changed")
	}
	odd := make([]item.Stack, 0, 40)
	for size := int32(97); size > 57; size-- {
		odd = append(odd, c.With(stone.WithCount(1), c.Types.MaxStackSize, size))
	}
	for _, s := range odd {
		if n := c.BundleRoom(odd, s); n < 0 || n > 1 {
			t.Errorf("%d items fit beside odd ones", n)
		}
	}
}

func TestPackColumns(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		c := catalog(t, d)
		var items struct {
			Sizes []int32 `json:"max_stack"`
			Fits  []int   `json:"fits_in_containers"`
		}
		itemtest.Table(t, d, "item", &items)
		if len(items.Sizes) != len(d.Items) || len(items.Fits) != len(d.Items) {
			t.Fatalf("%d and %d rows for %d items", len(items.Sizes), len(items.Fits), len(d.Items))
		}
		for i := 1; i < len(d.Items); i++ {
			s := item.Stack{Item: registry.ID(i), Count: 1}
			if c.StackSize(s) != items.Sizes[i] || c.FitsInContainers(s) != (items.Fits[i] != 0) {
				t.Errorf("%s stacks to %d and fits into containers: %v", d.Items[i].Key, c.StackSize(s), c.FitsInContainers(s))
			}
		}
	})
}

// The reports of the game list the default components of every item in their saved form.
func TestPackReports(t *testing.T) {
	reports := os.Getenv("GOPHER_REPORTS")
	if reports == "" {
		t.Skip("GOPHER_REPORTS is not set")
	}
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		c := catalog(t, d)
		known := 0
		for i := 1; i < len(d.Items); i++ {
			name := strings.TrimPrefix(string(d.Items[i].Key), "minecraft:")
			b, err := os.ReadFile(filepath.Join(reports, d.Version.Name, "minecraft", "components", "item", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := datafile.Parse(b)
			if err != nil {
				t.Fatal(err)
			}
			s, err := c.WithSaved(item.Stack{Item: registry.ID(i), Count: 1}, doc.Field("components").Compound())
			if err != nil {
				t.Fatal(err)
			}
			known += len(d.Items[i].Components) - len(s.Patch.Set)
			for _, v := range s.Patch.Set {
				if _, ok := c.Hash(v.Type, v.Data); !ok {
					t.Errorf("%s: no hash for %+v", name, v)
				}
				if own, ok := c.Default(s.Item, v.Type); !ok {
					t.Errorf("%s has no default for %s", name, d.Reg["minecraft:data_component_type"].Key(v.Type))
				} else if _, raw := own.(item.Opaque); !raw && (v.Type != c.Types.Instrument || d.Version.Protocol >= 775) {
					t.Errorf("%s: the default of %s is %v, want %v", name, d.Reg["minecraft:data_component_type"].Key(v.Type), own, v.Data)
				}
			}
		}
		if known < 3*len(d.Items) {
			t.Errorf("only %d defaults were read", known)
		}
	})
}

// length is -1 for what is no list.
func length(v any) int {
	if l, ok := v.(*nbt.List); ok {
		return l.Len()
	}
	return -1
}

func TestPackDefaults(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		c := catalog(t, d)
		for i := range d.Items {
			name := string(d.Items[i].Key)
			dye, isDye := strings.CutSuffix(strings.TrimPrefix(name, "minecraft:"), "_dye")
			if !isDye {
				dye = ""
			}
			if got := c.Color(item.Stack{Item: registry.ID(i), Count: 1}); got != dye {
				t.Errorf("%s has the colour %q", name, got)
			}
		}
		for i := range d.Items {
			if v, _ := c.Default(registry.ID(i), component(c, "attribute_modifiers")); i > 0 && length(v) < 0 {
				t.Errorf("%s has the modifiers %v", d.Items[i].Key, v)
			}
		}
		if v, _ := c.Get(stack(c, "iron_leggings", 1), component(c, "attribute_modifiers")); !nbt.Equal(v, value(t, `[{type:"minecraft:armor",id:"minecraft:armor.leggings",amount:5d,operation:"add_value",slot:"legs"},
			{type:"minecraft:armor_toughness",id:"minecraft:armor.leggings",amount:0d,operation:"add_value",slot:"legs"}]`)) {
			t.Errorf("iron leggings have the modifiers %v", v)
		}
		if got := c.BlockColor(stack(c, "light_blue_banner", 1)); got != "light_blue" {
			t.Errorf("a light blue banner has the colour %q", got)
		}
		helmet, ingot := stack(c, "iron_helmet", 1), stack(c, "iron_ingot", 1)
		if c.EquipmentSlot(helmet) != "head" || c.EquipmentSlot(ingot) != "" || c.EquipmentSlot(stack(c, "shield", 1)) != "offhand" {
			t.Error("wrong equipment slots")
		}
		v, _ := c.Get(helmet, c.Types.Repairable)
		repair, ok := v.(*nbt.Compound)
		if items, _ := repair.Get("items"); !ok || items != "#minecraft:repairs_iron_armor" {
			t.Errorf("a helmet is repaired with %v", v)
		}
		if v, _ := c.Get(ingot, c.Types.ProvidesTrimMaterial); v != "minecraft:iron" {
			t.Errorf("iron is the trim material %v", v)
		}
		if v, _ := c.Get(stack(c, "flower_banner_pattern", 1), c.Types.ProvidesBannerPatterns); v != "#minecraft:pattern_item/flower" {
			t.Errorf("the flower pattern provides %v", v)
		}
		horn := c.With(stack(c, "goat_horn", 1), c.Types.Instrument, "minecraft:ponder_goat_horn")
		if kept, before := horn.Patch != nil, d.Version.Protocol < 775; kept != before {
			t.Errorf("a horn with its usual sound keeps it: %v", kept)
		}
		for name, want := range map[string]string{"beehive": `{honey_level:"0"}`, "copper_golem_statue": `{copper_golem_pose:"standing"}`} {
			v, _ := c.Default(stack(c, name, 1).Item, component(c, "block_state"))
			if state, ok := v.(*nbt.Compound); !ok || nbt.Format(state) != want {
				t.Errorf("a new %s has the state %v, want %s", name, v, want)
			}
		}
		for name, want := range map[string]registry.ID{"damage": c.Types.Damage, "potion_contents": c.Types.PotionContents, "map_id": c.Types.MapID} {
			if component(c, name) != want || want == registry.None {
				t.Errorf("type %s is %d", name, want)
			}
		}
	})
}
