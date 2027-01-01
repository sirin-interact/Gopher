package codec

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var componentVectors = []struct{ name, hex, persistent string }{
	{"custom_data", "0a08000173000268690300016e0000000700", `{s:"hi",n:7}`},
	{"max_stack_size", "10", "16"},
	{"unbreakable", "", "{}"},
	{"use_effects", "01003e4ccccd", "{can_sprint:1b,interact_vibrations:0b}"},
	{"custom_name", "080005426c616465", `"Blade"`},
	{"minimum_attack_charge", "3f000000", "0.5f"},
	{"damage_type", "00", `"minecraft:arrow"`},
	{"lore", "020800026c310800026c32", `["l1","l2"]`},
	{"lore", "020800026c310a010004626f6c640108000474657874000000", `[{"":"l1"},{bold:1b,text:""}]`},
	{"rarity", "03", `"epic"`},
	{"enchantments", "0221051701", `{"minecraft:sharpness":5,"minecraft:mending":1}`},
	{"can_place_on", "010102f50101010b77617465726c6f676765640104747275650" + "10a0300016e00000007000000", `{blocks:"minecraft:chest",state:{waterlogged:"true"},nbt:"{n:7}"}`},
	{"can_break", "0101000e6d696e6563726166743a6c6f677300000103050101000a0a000664616d6167650300036d696e000000030000",
		`{blocks:"#minecraft:logs",components:{"minecraft:damage":5},predicates:{"minecraft:damage":{damage:{min:3}}}}`},
	{"attribute_modifiers", "020303613a624004000000000000000100" + "0103613a6240040000000000000007020800016f",
		`[{type:"minecraft:attack_damage",id:"a:b",amount:2.5d,operation:"add_value",slot:"mainhand"},{type:"minecraft:armor",id:"a:b",amount:2.5d,operation:"add_value",slot:"head",display:{type:"override",value:"o"}}]`},
	{"custom_model_data", "013fc000000201000101730100ff00ff", `{floats:[1.5f],flags:[1b,0b],strings:["s"],colors:[16711935]}`},
	{"tooltip_display", "01000103", `{hidden_components:["minecraft:damage"]}`},
	{"enchantment_glint_override", "01", "1b"},
	{"intangible_projectile", "0a00", "{}"},
	{"food", "044019999a01", "{nutrition:4,saturation:2.4f,can_always_eat:1b}"},
	{"consumable", "3fcccccd0101f503010500010001d804000101003f00000001021202034180000001048e05",
		`{sound:"minecraft:entity.generic.eat",on_consume_effects:[{effects:[{id:"minecraft:speed",amplifier:1b,duration:600,show_icon:1b}],probability:0.5f,type:"minecraft:apply_effects"},{effects:"minecraft:poison",type:"minecraft:remove_effects"},{type:"minecraft:clear_all_effects"},{type:"minecraft:teleport_randomly"},{sound:"minecraft:entity.item.break",type:"minecraft:play_sound"}]}`},
	{"use_remainder", "01030000", `{id:"minecraft:stone",count:3}`},
	{"use_cooldown", "3fc000000103613a62", `{seconds:1.5f,cooldown_group:"a:b"}`},
	{"attack_range", "00000000404000000000000040a000003e99999a3f800000", "{}"},
	{"equippable", "04018e0501116d696e6563726166743a6469616d6f6e640103613a62010267010101000000",
		`{slot:"head",equip_sound:"minecraft:entity.item.break",asset_id:"minecraft:diamond",camera_overlay:"a:b",allowed_entities:"minecraft:pig"}`},
	{"blocks_attacks", "3e8000003f8000000142b4000000000000003f800000404000003f8000003f8000000100196d696e6563726166743a62797061737365735f736869656c64018e0500",
		`{block_delay_seconds:0.25f,item_damage:{threshold:3f,base:1f,factor:1f},bypassed_by:"#minecraft:bypasses_shield",block_sound:"minecraft:entity.item.break"}`},
	{"kinetic_weapon", "0a0501143f8000004000000000003f0000003fc000000000",
		"{delay_ticks:5,dismount_conditions:{max_duration_ticks:20,min_speed:1f,min_relative_speed:2f},forward_movement:0.5f,damage_multiplier:1.5f}"},
	{"attack_animation", "0208", `{type:"stab",duration:8}`},
	{"dyed_color", "00123456", "1193046"},
	{"potion_contents", "010d0100123456010001d8040001010001016e",
		`{potion:"minecraft:swiftness",custom_color:1193046,custom_effects:[{id:"minecraft:speed",amplifier:1b,duration:600,show_icon:1b}],custom_name:"n"}`},
	{"suspicious_stew_effects", "0100a001", `[{id:"minecraft:speed"}]`},
	{"writable_book_content", "020270310003726177010166", `{pages:[{raw:"p1"},{raw:"raw",filtered:"f"}]}`},
	{"written_book_content", "01540001410101080001700001", `{title:{raw:"T"},author:"A",generation:1,pages:[{raw:"p"}],resolved:1b}`},
	{"trim", "0502", `{material:"minecraft:gold",pattern:"minecraft:coast"}`},
	{"entity_data", "670a08000173000268690300016e0000000700", `{s:"hi",n:7,id:"minecraft:pig"}`},
	{"instrument", "05", `"minecraft:ponder_goat_horn"`},
	{"instrument", "008e0540e00000438000000108000164", `{sound_event:"minecraft:entity.item.break",use_duration:7f,range:256f,durability_damage:1,description:"d"}`},
	{"lodestone_tracker", "01136d696e6563726166743a6f766572776f726c64000000400000300201", `{target:{dimension:"minecraft:overworld",pos:[I;1,2,3]}}`},
	{"fireworks", "c80100", `{flight_duration:-56b}`},
	{"fireworks", "0201020100ff0000000100", `{flight_duration:2b,explosions:[{shape:"star",colors:[16711680],has_trail:1b}]}`},
	{"profile", "0100112233445566778899aabbccddeeff055374657665010874657874757265730464673d3d010463326c6e00000000",
		`{id:[I;1122867,1146447479,-2003195205,-857870593],name:"Steve",properties:[{name:"textures",value:"dg==",signature:"c2ln"}]}`},
	{"profile", "000105537465766500000103613a62000001" + "01", `{name:"Steve",texture:"a:b",model:"slim"}`},
	{"banner_patterns", "01050e", `[{pattern:"minecraft:creeper",color:"red"}]`},
	{"pot_decorations", "00018e090100000000", `{left:{id:"minecraft:brick"}}`},
	{"container", "030101010000000143400000", `[{slot:0,item:{id:"minecraft:stone"}},{slot:2,item:{id:"minecraft:dirt",count:64}}]`},
	{"bundle_contents", "0101030101031405", `[{id:"minecraft:stone",count:3,components:{"minecraft:damage":20,"!minecraft:use_effects":{}}}]`},
	{"block_state", "0106666163696e67056e6f727468", `{facing:"north"}`},
	{"bees", "010b0a08000173000268690300016e000000070001d804", `[{entity_data:{s:"hi",n:7,id:"minecraft:bee"},ticks_in_hive:1,min_ticks_in_hive:600}]`},
	{"break_sound", "00086d793a736f756e640141800000", `{sound_id:"my:sound",range:16f}`},
	{"compostable", "00196d696e6563726166743a636f6d706f737461626c652f6c6f77", `{layers:"minecraft:compostable/low"}`},
	{"compostable", "0100000007", "{layers:7}"},
	{"sign_text_front", "08000161080001620800016308000164000e01", `{messages:["a","b","c","d"],color:"red",has_glowing_text:1b}`},
	{"tropical_fish/pattern", "8106", `"blockfish"`},
	{"rabbit/variant", "63", `"evil"`},
	{"waxed", "", "{}"},
}

func TestComponentVectors(t *testing.T) {
	c := small(t)
	for _, v := range componentVectors {
		checkComponent(t, c, v.name, v.hex, v.persistent)
	}
}

func checkComponent(t *testing.T, c *Codec, name, wire, persistent string) {
	t.Helper()
	s, version := shapeOf(t, c, name), c.data.Version.Name
	want, err := nbt.Parse(persistent)
	if err != nil {
		t.Fatal(name, err)
	}
	d := decoder(c, unhex(t, wire))
	if got := item.Plain(s.Read(d)); d.Close() != nil || !nbt.Equal(got, want) {
		t.Errorf("%s: %s: read %s, %v, want %s", version, name, nbt.Format(got), d.Err(), persistent)
	}
	if b, err := encoded(c, func(e *Encoder) { s.Write(e, want) }); err != nil || hex.EncodeToString(b) != wire {
		t.Errorf("%s: %s: wrote %x, %v, want %s", version, name, b, err, wire)
	}
}

func TestCheckComponent(t *testing.T) {
	c := small(t)
	for _, v := range componentVectors {
		saved, err := nbt.Parse(v.persistent)
		if err != nil {
			t.Fatal(v.name, err)
		}
		if err := c.CheckComponent(must(c.lookup(componentTypes, v.name)), saved); err != nil {
			t.Errorf("%s: %v", v.persistent, err)
		}
	}
	for name, text := range map[string]string{"pot_decorations": `["minecraft:brick","minecraft:brick"]`, "damage_type": "5", "container": "{}"} {
		saved, _ := nbt.Parse(text)
		if err := c.CheckComponent(must(c.lookup(componentTypes, name)), saved); err == nil {
			t.Errorf("%s: %s passes", name, text)
		}
	}
}

func shapeOf(t *testing.T, c *Codec, component string) Shape {
	t.Helper()
	id, ok := c.lookup(componentTypes, component)
	if !ok || c.components[id].Read == nil {
		t.Fatalf("no layout for %s", component)
	}
	return c.components[id]
}

func TestShortPersistentForms(t *testing.T) {
	c := small(t)
	for _, v := range []struct{ component, short, long string }{
		{"use_remainder", `"stone"`, `{id:"minecraft:stone"}`},
		{"potion_contents", `"swiftness"`, `{potion:"minecraft:swiftness"}`},
		{"profile", `"Steve"`, `{name:"Steve"}`},
		{"profile", `{name:"Steve",properties:{textures:["dg=="]}}`, `{name:"Steve",properties:[{name:"textures",value:"dg=="}]}`},
		{"writable_book_content", `{pages:["a"]}`, `{pages:[{raw:"a"}]}`},
		{"can_break", `[{blocks:["chest"]}]`, `{blocks:"minecraft:chest"}`},
		{"dyed_color", "[1f,0f,0f]", "-65536"},
		{"sign_text_front", `{messages:["a","b","c","d"]}`, `{messages:["a","b","c","d"],color:"black",has_glowing_text:0b}`},
		{"potion_contents", `{custom_effects:[{id:"speed",show_particles:0b}]}`, `{custom_effects:[{id:"minecraft:speed",show_particles:0b,show_icon:0b}]}`},
		{"potion_contents", `{custom_effects:[{id:"speed",hidden_effect:{amplifier:2b,ambient:1b}}]}`,
			`{custom_effects:[{id:"minecraft:speed",show_icon:1b,hidden_effect:{amplifier:2b,ambient:1b,show_icon:1b}}]}`},
	} {
		s := shapeOf(t, c, v.component)
		var forms [2][]byte
		for i, text := range []string{v.short, v.long} {
			x, err := nbt.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			if forms[i], err = encoded(c, func(e *Encoder) { s.Write(e, x) }); err != nil {
				t.Errorf("%s %s: %v", v.component, text, err)
			}
		}
		if !bytes.Equal(forms[0], forms[1]) {
			t.Errorf("%s: %s gives %x, %s gives %x", v.component, v.short, forms[0], v.long, forms[1])
		}
		d := decoder(c, forms[0])
		if got := nbt.Format(item.Plain(s.Read(d))); got != v.long {
			t.Errorf("%s: read back as %s", v.component, got)
		}
	}
}

func TestBrokenPersistentValues(t *testing.T) {
	c := small(t)
	for component, values := range map[string][]string{
		"damage":        {`"five"`},
		"rarity":        {`"legendary"`, "1"},
		"enchantments":  {`{sharpness:"high"}`, "{nonsense:1}", "{sharpness:256}", "[]"},
		"use_remainder": {`{count:2}`, `{id:"nonsense"}`, `{id:"stone",components:{nonsense:1}}`, "7", `{id:"air"}`, `{id:"stone",count:0}`},
		"container":     {`[{slot:256,item:{id:"stone"}}]`, `[{slot:0}]`, "{}", `[{slot:0,item:{id:"stone",count:-1}}]`},
		"custom_name": {"5", "{}", "[]", "[[]]", `{color:"red"}`, "{translate:1b}", `{text:"a",extra:[]}`, `{text:"a",extra:["b",{}]}`, `{translate:"a",with:[1,{}]}`,
			`{text:"a",color:"grean"}`, `{text:"a",bold:"yes"}`, `{text:"a",insertion:5}`, `{text:"a",font:"A B"}`, `{text:"a",shadow_color:[1f]}`,
			`{text:"a",extra:[{text:"b",color:"grean"}]}`, `{text:"a",hover_event:{action:"show_text",value:{text:"b",color:"grean"}}}`,
			`{text:"a",click_event:{action:"nonsense"}}`, `{text:"a",click_event:{action:"run_command",command:"\n"}}`,
			`{text:"a",click_event:{action:"open_url",url:"www.a.b"}}`, `{text:"a",click_event:{action:"open_url",url:"https://a.b/c d"}}`,
			`{text:"a",click_event:{action:"open_url",url:"https://a.b/{c}"}}`,
			`{text:"a",click_event:{action:"show_dialog",dialog:"nonsense"}}`,
			`{text:"a",hover_event:{action:"show_item",id:"nonsense"}}`, `{text:"a",hover_event:{action:"show_item",id:"stone",count:0}}`,
			`{text:"a",hover_event:{action:"show_item",id:"stone",components:5}}`, `{text:"a",hover_event:{action:"show_item",id:"stone",components:{damage:"five"}}}`,
			`{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:"x"}}`, `{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:"1-2-3-4-5",name:{}}}`},
		"lore":                     {"[[]]", `["a",{}]`, `["a",{text:"b",bold:"grean"}]`},
		"lock":                     {"0", `{items:"nonsense"}`},
		"map_decorations":          {"0", `{a:{type:"nonsense",x:1d,z:1d,rotation:0f}}`},
		"container_loot":           {"0", "{seed:5L}"},
		"debug_stick_state":        {"0", `{lamp:"facing"}`},
		"recipes":                  {"0", "[1]"},
		"ominous_bottle_amplifier": {"5", "-1"},
		"food":                     {"{nutrition:1}"},
		"trim":                     {"{}"},
		"lodestone_tracker":        {`{target:{dimension:"a:b",pos:[I;1,2]}}`},
		"custom_data":              {`"text"`, `"{"`, "5"},
		"item_model":               {`"Not A Key"`, "5"},
		"damage_resistant":         {`{types:"#Not A Tag"}`, "{types:5}", `{types:["nonsense"]}`},
		"compostable":              {`{layers:"Not A Key"}`, "{layers:[]}"},
		"consumable":               {`{on_consume_effects:[{type:"nonsense"}]}`},
		"tropical_fish/pattern":    {`"whale"`},
		"sign_text_front":          {`{messages:["one"]}`},
		"can_place_on":             {`{nbt:"{"}`, "5"},
		"block_state":              {`"lit"`},
		"attribute_modifiers":      {`[{type:"armor",id:"a",amount:1d,operation:"add"}]`},
	} {
		for _, text := range values {
			v, err := nbt.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			if b, err := encoded(c, func(e *Encoder) { shapeOf(t, c, component).Write(e, v) }); err == nil {
				t.Errorf("%s accepted %s as %x", component, text, b)
			}
		}
	}
}

// The server may send valid content that is refused when it comes from a client, because it cannot be checked.
func TestPersistentValuesOfTheServer(t *testing.T) {
	c := small(t)
	for _, v := range []struct{ component, value string }{
		{"custom_name", `{selector:"@s",separator:{text:","}}`},
		{"custom_name", `{nbt:"a",storage:"a:b"}`},
		{"custom_name", `{text:"a",with:5,unknown:1b,click_event:{action:"run_command",command:"/a"}}`},
		{"custom_name", `{keybind:"key.jump",color:"#f",shadow_color:5,insertion:"` + strings.Repeat("a", 40000) + `"}`},
		{"custom_name", `{text:"a",shadow_color:[{"":0},{"":1},{"":0},{"":0.5d}]}`},
		{"custom_name", `{text:"a",click_event:{action:"open_url",url:"HTTPS://a.b/%20#c"}}`},
		{"custom_name", `{text:"a",click_event:{action:"show_dialog",dialog:{type:"notice",title:"b"}}}`},
		{"custom_name", `{text:"a",hover_event:{action:"show_item",id:"stone",count:2,components:{damage:5}}}`},
		{"custom_name", `{text:"a",hover_event:{action:"show_item",id:"air"}}`},
		{"custom_name", `{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:"1-2-3-4-5",name:{selector:"@s",bold:1b}}}`},
		{"custom_name", `["a",{score:{name:"@s",objective:"x"},extra:[{sprite:"a"}]},{translate:"b",with:[1,"c",{player:"Steve"}]}]`},
		{"lock", `{items:"stone",count:{min:2},components:{custom_name:"Key"},predicates:{damage:{}}}`},
		{"container_loot", `{loot_table:"a:b"}`},
		{"debug_stick_state", `{lamp:"lit"}`},
		{"recipes", `["a:b"]`},
	} {
		x, err := nbt.Parse(v.value)
		if err != nil {
			t.Fatal(v.value, err)
		}
		b, err := encoded(c, func(e *Encoder) { shapeOf(t, c, v.component).Write(e, x) })
		if err != nil || !bytes.Equal(b, nbt.EncodeNetwork(nil, x)) {
			t.Errorf("%s: %s: wrote %x, %v", v.component, v.value, b, err)
		}
	}
}

// A text is checked at every level of a hover text, so checking must not write what is below.
func TestNestedTextsAreWrittenOnce(t *testing.T) {
	c := small(t)
	for field, hover := range map[string]string{"value": `{action:"show_text"}`, "name": `{action:"show_entity",id:"pig",uuid:"1-2-3-4-5"}`} {
		v := any(strings.Repeat("a", 1<<15))
		for range 250 {
			x, err := nbt.Parse(hover)
			if err != nil {
				t.Fatal(err)
			}
			v = nbt.NewCompound().Put("text", "a").Put("hover_event", x.(*nbt.Compound).Put(field, v))
		}
		e := &Encoder{codec: c}
		if checkText(e, v); e.err != nil || cap(e.B) > 1<<10 {
			t.Errorf("%s: checking took %d bytes, %v", hover, cap(e.B), e.err)
		}
	}
}

func nestedItemText(v any) any {
	for range 48 {
		components := nbt.NewCompound().Put("custom_name", v)
		hover := nbt.NewCompound().Put("action", "show_item").Put("id", "stone").Put("components", components)
		v = nbt.NewCompound().Put("text", "a").Put("hover_event", hover)
	}
	return v
}

func TestNestedItemText(t *testing.T) {
	e := &Encoder{codec: small(t)}
	v := nestedItemText(strings.Repeat("a", 1<<15))
	if checkText(e, v); e.err != nil || len(e.B) != 0 || cap(e.B) > 1<<10 {
		t.Errorf("checking took %d bytes, %v", cap(e.B), e.err)
	}
	want := nbt.EncodeNetwork([]byte{42}, v)
	for _, write := range []func(){
		func() { Text.Write(e, v) },
		func() { e.Component(text.Text{Value: v}) },
	} {
		e.B = []byte{42}
		write()
		if e.err != nil || !bytes.Equal(e.B, want) {
			t.Errorf("wrote %d bytes, want %d, %v", len(e.B), len(want), e.err)
		}
	}
	Text.Write(e, nestedItemText(nbt.NewCompound().Put("text", int32(1))))
	if e.err == nil || !bytes.Equal(e.B, want) {
		t.Error("a bad name inside a shown item must fail without writing it")
	}
}

func BenchmarkNestedItemText(b *testing.B) {
	e := &Encoder{codec: small(b)}
	v := nestedItemText(strings.Repeat("a", 1<<15))
	b.ReportAllocs()
	for b.Loop() {
		e.B = e.B[:0]
		Text.Write(e, v)
	}
	if e.err != nil {
		b.Fatal(e.err)
	}
}

func TestErrorsAreShort(t *testing.T) {
	c := small(t)
	for _, v := range []any{strings.Repeat("x", 1<<16), make([]byte, 1<<16), make([]int64, 1<<16), nbt.NewList(nbt.Byte, slices.Repeat([]any{int8(1)}, 1<<16)...)} {
		_, err := encoded(c, func(e *Encoder) { shapeOf(t, c, "damage").Write(e, v) })
		if n := len(fmt.Sprint(err)); err == nil || n > 200 {
			t.Errorf("%T: an error of %d bytes", v, n)
		}
	}
}

func TestGoldenComponents(t *testing.T) { eachRelease(t, goldenComponents) }

func goldenComponents(t *testing.T, r release, c *Codec) {
	seen := map[int32]bool{}
	for _, v := range vectors(t, r, "play/components.json") {
		if v.ID == nil {
			continue
		}
		seen[*v.ID] = true
		s := c.components[*v.ID]
		d := decoder(c, unhex(t, v.Hex))
		got := s.Read(d)
		if err := d.Close(); err != nil {
			t.Errorf("%s: %v", v.Name, err)
			continue
		}
		b, err := encoded(c, func(e *Encoder) { s.Write(e, got) })
		name, isName := got.(string)
		short := r.protocol == 774 && isName && strings.HasSuffix(v.Hex, hex.EncodeToString([]byte(name))) // this server refers to known entries by id
		if again := s.Read(decoder(c, b)); err != nil || len(b) != len(v.Hex)/2 && !short || render(item.Plain(again)) != render(item.Plain(got)) {
			t.Errorf("%s: wrote %x, %v, want %s", v.Name, b, err, v.Hex)
		}
		if _, transient := got.(item.Opaque); transient {
			continue
		}
		if want := asJSON(v.Persistent); render(item.Plain(got)) != render(want) {
			t.Errorf("%s: read %s, want %s", v.Name, render(item.Plain(got)), render(want))
		}
		if hash, ok := v.CRC.(float64); ok && !slices.Contains(hashes(item.Plain(got)), uint32(int32(hash))) {
			t.Errorf("%s: %s does not hash to %d", v.Name, nbt.Format(item.Plain(got)), int32(hash))
		}
	}
	for id := range c.components {
		if !seen[int32(id)] {
			t.Errorf("no vector for %s", c.data.Reg[componentTypes].Keys[id])
		}
	}
}

var needsBlocks = map[string]bool{"block": true, "block_marker": true, "falling_dust": true, "dust_pillar": true, "block_crumble": true}

// lossy lists random values that the persistent form of the game cannot hold either, some only in one version.
var lossy = map[string][]string{
	"names a property twice":                         {"1.21.11 can_break #3", "26.1.2 can_break #4", "26.2 can_break #4", "26.3 can_break #4", "26.4.1 can_place_on #2"},
	"a component and a predicate share their name":   {"can_break #1"},
	"requires a component twice, or one never saved": {"26.1.2 can_break #2", "26.2 can_break #2", "26.4.1 can_break #2"},
	"is a partial profile with name and id":          {"profile #2", "profile #4"},
	"has an empty last slot":                         {"container #1", "container #4", "1.21.11 container #2", "26.3 container #3"},
	"contains an item with a component never saved":  {"sulfur_cube_content #0", "item #0", "26.2 charged_projectiles #1"},
}

func isLossy(r release, name string) bool {
	for _, names := range lossy {
		if slices.Contains(names, name) || slices.Contains(names, r.name+" "+name) {
			return true
		}
	}
	return false
}

// TestGoldenRoundTrips feeds values that the official decoder accepted through the persistent form and back.
func TestGoldenRoundTrips(t *testing.T) { eachRelease(t, goldenRoundTrips) }

func goldenRoundTrips(t *testing.T, r release, c *Codec) {
	for _, group := range []struct {
		file  string
		shape func(registry.ID) Shape
	}{
		{"fuzz/data_component_type.json", func(id registry.ID) Shape { return c.components[id] }},
		{"fuzz/particle_type.json", func(id registry.ID) Shape { return c.particles[id] }},
	} {
		for _, v := range vectors(t, r, group.file) {
			s := group.shape(registry.ID(*v.ID))
			if name, _, _ := strings.Cut(v.Name, " "); needsBlocks[name] || isLossy(r, v.Name) || s.Read == nil && v.Hex == "" {
				continue
			}
			if s.Read == nil {
				t.Errorf("%s has no layout but data %s", v.Name, v.Hex)
				continue
			}
			d := decoder(c, unhex(t, v.Hex))
			got := s.Read(d)
			if err := d.Close(); err != nil {
				t.Errorf("%s: %v, %s", v.Name, err, v.Hex)
				continue
			}
			if b, err := encoded(c, func(e *Encoder) { s.Write(e, got) }); err != nil || hex.EncodeToString(b) != v.Hex {
				t.Errorf("%s: wrote %x, %v, want %s", v.Name, b, err, v.Hex)
			}
		}
	}
}

func asJSON(v any) any {
	switch v := v.(type) {
	case map[string]any:
		c := nbt.NewCompound()
		for k, x := range v {
			c.Put(k, asJSON(x))
		}
		return c
	case []any:
		l := &nbt.List{}
		for _, x := range v {
			l.Items = append(l.Items, asJSON(x))
		}
		return l
	case bool:
		return flag(v)
	}
	return v
}

// render compares values without their numeric types, which JSON does not keep.
func render(v any) string {
	if n := item.Length(v); n >= 0 {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = render(item.Element(v, i))
		}
		return "[" + strings.Join(parts, " ") + "]"
	}
	if c, ok := v.(*nbt.Compound); ok {
		var parts []string
		for k, x := range c.All() {
			parts = append(parts, k+"="+render(x))
		}
		slices.Sort(parts)
		return "{" + strings.Join(parts, " ") + "}"
	}
	if f, ok := nbt.AsFloat64(v); ok {
		return fmt.Sprint(float32(f))
	}
	return fmt.Sprintf("%q", v)
}

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// hashes returns the component hashes v can have. NBT does not tell a boolean from a byte, so both are tried.
func hashes(v any) []uint32 {
	sum := func(b []byte) uint32 { return crc32.Checksum(b, castagnoli) }
	le := binary.LittleEndian
	switch v := v.(type) {
	case int8:
		if v&^1 != 0 {
			return []uint32{sum([]byte{6, byte(v)})}
		}
		return []uint32{sum([]byte{6, byte(v)}), sum([]byte{13, byte(v)})}
	case int32:
		return []uint32{sum(le.AppendUint32([]byte{8}, uint32(v)))}
	case int64:
		return []uint32{sum(le.AppendUint64([]byte{9}, uint64(v)))}
	case float32:
		return []uint32{sum(le.AppendUint32([]byte{10}, math.Float32bits(v)))}
	case float64:
		return []uint32{sum(le.AppendUint64([]byte{11}, math.Float64bits(v)))}
	case string:
		units := utf16.Encode([]rune(v))
		b := le.AppendUint32([]byte{12}, uint32(len(units)))
		for _, u := range units {
			b = le.AppendUint16(b, u)
		}
		return []uint32{sum(b)}
	case *nbt.Compound:
		type entry struct{ key, value uint32 }
		forms := [][]entry{nil}
		for k, x := range v.All() {
			var next [][]entry
			for _, h := range hashes(x) {
				for _, f := range forms {
					next = append(next, append(slices.Clone(f), entry{hashes(k)[0], h}))
				}
			}
			forms = next
		}
		var out []uint32
		for _, f := range forms {
			slices.SortFunc(f, func(a, b entry) int { return int(int64(a.key) - int64(b.key)) })
			b := []byte{2}
			for _, e := range f {
				b = le.AppendUint32(le.AppendUint32(b, e.key), e.value)
			}
			out = append(out, sum(append(b, 3)))
		}
		return out
	}
	n := item.Length(v)
	forms := [][]byte{{4}}
	for i := range n {
		var next [][]byte
		for _, h := range hashes(item.Element(v, i)) {
			for _, f := range forms {
				next = append(next, le.AppendUint32(slices.Clone(f), h))
			}
		}
		forms = next
	}
	var out []uint32
	for _, f := range forms {
		out = append(out, sum(append(f, 5)))
	}
	if ints, ok := v.([]int32); ok {
		b := []byte{16}
		for _, x := range ints {
			b = le.AppendUint32(b, uint32(x))
		}
		out = append(out, sum(append(b, 17)))
	}
	return out
}
