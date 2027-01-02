package main

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// part is a piece of a packet: int is a VarInt, int32 four bytes, int64 eight bytes, float32, float64, bool, string, or one of the types below.
type part any

type (
	name  string // an identifier
	raw   []byte
	entry struct{ reg, name string } // the id of a registry entry
	held  entry                      // the same with room for a value of its own, which is 0
	set   struct {                   // a tag or entries
		reg, tag string
		names    []string
	}
	tree struct { // a value that travels as NBT, with other values for its place
		snbt   string
		others []string
	}
	built struct{ v any } // a value that travels as NBT
	many  struct {        // a count and as many elements
		n    int
		each func(i int) []part
	}
	some struct { // a count and these elements
		items [][]part
	}
)

func one(parts ...part) many { return many{1, func(int) []part { return parts }} }

type sample struct {
	component string
	parts     []part
}

type shop struct {
	d *registry.Data
}

func (s shop) id(reg, name string) int32 {
	id := s.d.ID(key.MC(reg), key.Named(name))
	if id == registry.None {
		panic("no " + reg + " " + name)
	}
	return int32(id)
}

func (s shop) size(reg string) int { return len(s.d.Reg[key.MC(reg)].Keys) }

func (s shop) write(w *wire.Writer, parts []part) {
	for _, p := range parts {
		switch p := p.(type) {
		case int:
			w.VarInt(int32(p))
		case int32:
			w.I32(p)
		case int64:
			w.I64(p)
		case float32:
			w.F32(p)
		case float64:
			w.F64(p)
		case bool:
			w.Bool(p)
		case string:
			w.String(p)
		case name:
			w.String(string(p))
		case raw:
			w.Raw(p)
		case entry:
			w.VarInt(s.id(p.reg, p.name))
		case held:
			w.VarInt(s.id(p.reg, p.name) + 1)
		case set:
			if p.tag != "" {
				w.VarInt(0)
				w.String(p.tag)
				break
			}
			w.VarInt(int32(len(p.names)) + 1)
			for _, n := range p.names {
				w.VarInt(s.id(p.reg, n))
			}
		case tree:
			v, err := nbt.Parse(p.snbt)
			if err != nil {
				panic(p.snbt + ": " + err.Error())
			}
			w.NBT(v)
		case built:
			w.NBT(p.v)
		case many:
			w.VarInt(int32(p.n))
			for i := range p.n {
				s.write(w, p.each(i))
			}
		case some:
			w.VarInt(int32(len(p.items)))
			for _, x := range p.items {
				s.write(w, x)
			}
		default:
			panic(p)
		}
	}
}

var (
	wholes = []int{math.MinInt32, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 31, 32, 33, 63, 64, 65, 98, 99, 100, 101, 127, 128, 254, 255, 256, 257,
		511, 512, 513, 768, 1023, 1024, 1025, 1280, 1281, 4095, 4096, 4097, 9999, 10000, 32767, 32768, 65535, 65536, 72000, 72001, 1 << 20, 1<<20 + 1, 1 << 24, math.MaxInt32 - 1, math.MaxInt32}
	halves = []float64{math.NaN(), math.Inf(-1), -math.MaxFloat32, -1e9, -181, -180, -100, -1, -1e-9, math.Copysign(0, -1), 0, 1e-45, 1e-9, 0.1, 0.5, 0.999, 1, 1.001, 2, 5, 8, 10, 16, 20, 32, 63, 64, 64.01, 65,
		90, 99, 100, 101, 127, 128, 128.01, 129, 180, 180.01, 181, 255, 256, 257, 360, 361, 512, 1000, 1024, 1024.1, 1025, 2048, 3600, 72000, 86400, 1e6, 1e7, 1e9, 1e10, math.MaxFloat32, math.Inf(1)}
	counts = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 15, 16, 17, 31, 32, 33, 63, 64, 65, 99, 100, 101, 127, 128, 129, 255, 256, 257, 511, 512, 513, 1023, 1024, 1025, 2048, 2049, 4095, 4096, 4097, 8193, 16385}
	words  = []string{"", " ", "a", "a b", strings.Repeat("a", 16), strings.Repeat("a", 17), strings.Repeat("a", 32), strings.Repeat("a", 33), strings.Repeat("a", 64), strings.Repeat("a", 65),
		strings.Repeat("a", 128), strings.Repeat("a", 129), strings.Repeat("a", 255), strings.Repeat("a", 256), strings.Repeat("a", 257), strings.Repeat("a", 1024), strings.Repeat("a", 1025),
		strings.Repeat("a", 32767), strings.Repeat("a", 32768), "\x00", "\n", "é", "\u7530", "\U0001F480", "\xff", "\u00a7c", "\x7f", "A_9", strings.Repeat("\U0001F480", 16), strings.Repeat("\U0001F480", 17)}
	keys = []string{"", ":", "a", "a:b", ":b", "a:", "A:b", "a:B", "a:b:c", "a/b:c", "a:b/c", "a:b c", "a.b-c_d:e.f-g_h/i", "a:é", "minecraft:stone", "#a:b", "a:" + strings.Repeat("b", 32765),
		"a:" + strings.Repeat("b", 32766)}
)

// others lists what may stand in the place of a part.
func (s shop) others(p part) (list []part) {
	switch p := p.(type) {
	case int:
		for _, n := range wholes {
			list = append(list, n)
		}
	case int32:
		for _, n := range wholes {
			list = append(list, int32(n))
		}
	case float32:
		for _, x := range halves {
			list = append(list, float32(x))
		}
	case float64:
		for _, x := range halves {
			list = append(list, x)
		}
		list = append(list, math.MaxFloat64, -math.MaxFloat64)
	case string:
		for _, x := range words {
			list = append(list, x)
		}
	case name:
		for _, x := range keys {
			list = append(list, name(x))
		}
	case entry:
		for _, n := range []int{-1, 0, s.size(p.reg) - 1, s.size(p.reg), s.size(p.reg) + 1, math.MaxInt32, math.MinInt32} {
			list = append(list, n)
		}
	case held:
		for _, n := range []int{-1, 1, s.size(p.reg), s.size(p.reg) + 1, math.MaxInt32, math.MinInt32} {
			list = append(list, n)
		}
	case set:
		list = append(list, set{reg: p.reg}, 0, -1, math.MinInt32, math.MaxInt32, set{reg: p.reg, tag: "a:unknown"}, set{reg: p.reg, tag: "A"})
		for tag := range s.d.TagsOf(key.MC(p.reg)) {
			list = append(list, set{reg: p.reg, tag: string(tag)})
			break
		}
		first := s.d.Reg[key.MC(p.reg)].Keys
		list = append(list, set{reg: p.reg, names: []string{string(first[0])}}, set{reg: p.reg, names: []string{string(first[0]), string(first[1])}},
			set{reg: p.reg, names: []string{string(first[0]), string(first[0])}})
		for _, n := range []int{255, 256, 257, 1024, 4096, 4097, 8192} {
			list = append(list, set{reg: p.reg, names: slices.Repeat([]string{string(first[0])}, n)})
		}
		list = append(list, raw{2, 0xff, 0xff, 0xff, 0xff, 0x0f}, raw(wire.AppendVarInt([]byte{2}, int32(s.size(p.reg)))))
	case tree:
		for _, x := range p.others {
			list = append(list, tree{snbt: x})
		}
	case many:
		for _, n := range counts {
			list = append(list, many{n, p.each})
		}
		list = append(list, -1, math.MaxInt32, math.MinInt32)
	case some:
		list = append(list, some{}, -1, math.MaxInt32, math.MinInt32)
	}
	return list
}

// vary calls emit with every sample that differs in one place.
func (s shop) vary(path string, parts []part, emit func(path string, other part, parts []part)) {
	for i, p := range parts {
		at := path + "/" + string(rune('a'+i))
		put := func(x part) []part {
			c := slices.Clone(parts)
			c[i] = x
			return c
		}
		for _, x := range s.others(p) {
			emit(at, x, put(x))
		}
		var inside [][]part
		switch p := p.(type) {
		case many:
			for k := range p.n {
				inside = append(inside, p.each(k))
			}
		case some:
			inside = p.items
		}
		for k, x := range inside {
			s.vary(at+"["+string(rune('0'+k))+"]", x, func(path string, other part, element []part) {
				c := slices.Clone(inside)
				c[k] = element
				emit(path, other, put(some{c}))
			})
		}
	}
}

// change puts something else in a random place.
func (s shop) change(r *rand.Rand, parts []part) []part {
	if len(parts) == 0 {
		return parts
	}
	parts = slices.Clone(parts)
	i := r.IntN(len(parts))
	var inside [][]part
	switch p := parts[i].(type) {
	case many:
		for k := range min(p.n, 20) {
			inside = append(inside, p.each(k))
		}
	case some:
		inside = slices.Clone(p.items)
	}
	if len(inside) > 0 && r.IntN(4) > 0 {
		k := r.IntN(len(inside))
		inside[k] = s.change(r, inside[k])
		parts[i] = some{inside}
	} else if others := s.others(parts[i]); len(others) > 0 {
		parts[i] = others[r.IntN(len(others))]
	}
	return parts
}

var texts = tree{`{text:"a"}`, []string{`""`, `"a"`, "5", "1b", "1.5d", "[]", `[""]`, `["a",5]`, `["a","b"]`, "{}", "{text:5}", `{text:"a",x:1}`, `{text:"a",color:"red"}`,
	`{text:"a",color:"RED"}`, `{text:"a",color:"#12ab9F"}`,
	`{text:"a",color:"#1234567"}`, `{text:"a",color:"#12"}`, `{text:"a",color:"#"}`, `{text:"a",color:"#-12"}`, `{text:"a",color:"#+12"}`, `{text:"a",color:"mauve"}`, `{text:"a",color:5}`,
	`{text:"a",color:"reset"}`, `{text:"a",bold:"yes"}`, `{text:"a",bold:2b}`, `{text:"a",bold:1}`, `{text:"a",bold:1.5f}`, `{text:"a",bold:-1b}`,
	`{text:"a",extra:[]}`, `{text:"a",extra:[{}]}`, `{text:"a",extra:["b"]}`, `{text:"a",extra:"b"}`, `{text:"a",extra:[[]]}`, `{text:"a",extra:[["b"]]}`, `{text:"a",extra:[5]}`,
	`{text:"a",font:"Not A Font"}`, `{text:"a",font:"a:b"}`, `{text:"a",font:5}`, `{text:"a",insertion:"x"}`, `{text:"a",insertion:5}`,
	`{text:"a",click_event:{}}`, `{text:"a",click_event:{action:"open_url",url:"javascript:x"}}`, `{text:"a",click_event:{action:"open_url",url:"https://a.b"}}`,
	`{text:"a",click_event:{action:"open_url",url:"https://a b"}}`, `{text:"a",click_event:{action:"open_url",url:""}}`,
	`{text:"a",click_event:{action:"open_url",url:"http://"}}`, `{text:"a",click_event:{action:"open_url",url:"HTTPS://a.b"}}`,
	`{text:"a",click_event:{action:"open_url",url:"https://a.b/%zz"}}`, `{text:"a",click_event:{action:"open_url",url:"https://a.b/%20#x"}}`,
	`{text:"a",click_event:{action:"open_url",url:"https://a.b//c"}}`, `{text:"a",click_event:{action:"open_url",url:"https:///c"}}`,
	`{text:"a",click_event:{action:"open_url",url:"https://a_b"}}`, `{text:"a",click_event:{action:"open_url",url:"https://a.b:x"}}`,
	`{text:"a",click_event:{action:"open_url",url:"https://?"}}`, `{text:"a",click_event:{action:"open_url",url:"https:a"}}`,
	`{text:"a",click_event:{action:"open_url",url:"https://a.b/[c]"}}`, `{text:"a",click_event:{action:"open_url",url:"https://[c]"}}`,
	`{text:"a",click_event:{action:"open_file",path:"x"}}`, `{text:"a",click_event:{action:"run_command",command:"\n"}}`, `{text:"a",click_event:{action:"run_command",command:"/help"}}`,
	`{text:"a",click_event:{action:"run_command",command:"§"}}`, `{text:"a",click_event:{action:"run_command"}}`, `{text:"a",click_event:{action:"suggest_command",command:"§"}}`,
	`{text:"a",click_event:{action:"suggest_command",command:"x"}}`,
	`{text:"a",click_event:{action:"change_page",page:0}}`, `{text:"a",click_event:{action:"change_page",page:1}}`, `{text:"a",click_event:{action:"change_page",page:-1}}`,
	`{text:"a",click_event:{action:"change_page",page:"1"}}`, `{text:"a",click_event:{action:"change_page",page:2147483647}}`, `{text:"a",click_event:{action:"change_page",page:1.5f}}`,
	`{text:"a",click_event:{action:"change_page",page:4294967297L}}`,
	`{text:"a",click_event:{action:"show_dialog",dialog:{type:"notice",title:"b"}}}`, `{text:"a",click_event:{action:"show_dialog",dialog:{type:"notice"}}}`,
	`{text:"a",click_event:{action:"show_dialog",dialog:"a:b"}}`, `{text:"a",click_event:{action:"copy_to_clipboard",value:"x"}}`,
	`{text:"a",click_event:{action:"copy_to_clipboard",value:5}}`, `{text:"a",click_event:{action:"custom",id:"a:b"}}`, `{text:"a",click_event:{action:"custom",id:"A"}}`,
	`{text:"a",click_event:{action:"custom",id:"a:b",payload:{}}}`, `{text:"a",click_event:{action:"nonsense"}}`, `{text:"a",click_event:"x"}`,
	`{text:"a",hover_event:{action:"show_text",value:{text:"b"}}}`, `{text:"a",hover_event:{action:"show_text",value:{}}}`, `{text:"a",hover_event:{action:"show_text"}}`,
	`{text:"a",hover_event:{action:"nonsense"}}`, `{text:"a",hover_event:{action:"show_item",id:"nonsense"}}`, `{text:"a",hover_event:{action:"show_item",id:"stone"}}`,
	`{text:"a",hover_event:{action:"show_item",id:"air"}}`, `{text:"a",hover_event:{action:"show_item",id:"stone",count:0}}`, `{text:"a",hover_event:{action:"show_item",id:"stone",count:1}}`,
	`{text:"a",hover_event:{action:"show_item",id:"stone",count:99}}`, `{text:"a",hover_event:{action:"show_item",id:"stone",count:100}}`,
	`{text:"a",hover_event:{action:"show_item",id:"stone",count:"x"}}`,
	`{text:"a",hover_event:{action:"show_item",id:"stone",components:{damage:1}}}`, `{text:"a",hover_event:{action:"show_item",id:"stone",components:{damage:-1}}}`,
	`{text:"a",hover_event:{action:"show_item",id:"stone",components:{nonsense:1}}}`, `{text:"a",hover_event:{action:"show_item",id:"stone",components:5}}`,
	`{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:[I;1,2,3,4],name:"x"}}`, `{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:"00112233-4455-6677-8899-aabbccddeeff"}}`,
	`{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:"x"}}`, `{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:[I;1,2,3]}}`,
	`{text:"a",hover_event:{action:"show_entity",id:"nonsense",uuid:[I;1,2,3,4]}}`, `{text:"a",hover_event:{action:"show_entity",id:"pig"}}`,
	`{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:["a","b","c","d"]}}`, `{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:[1,2,3,4]}}`,
	`{score:{name:"@s",objective:"x"}}`, `{score:{name:"@",objective:"x"}}`, `{score:{name:"x"}}`, `{score:{name:"*",objective:"x"}}`, `{score:5}`, `{selector:"@a"}`, `{selector:"@"}`,
	`{selector:""}`, `{selector:"@a",separator:","}`, `{nbt:"a",entity:"@s"}`, `{nbt:"a",storage:"a:b"}`, `{nbt:"a",block:"0 0 0"}`, `{nbt:"a"}`, `{nbt:"[",storage:"a:b"}`,
	`{nbt:"a",storage:"A"}`, `{nbt:"a",storage:"a:b",interpret:1b}`, `{nbt:"a",storage:"a:b",plain:1b}`,
	`{translate:"c"}`, `{translate:5}`, `{translate:"c",fallback:"f"}`, `{translate:"c",fallback:5}`, `{translate:"c",with:[]}`, `{translate:"c",with:[1,"d",{text:"e"}]}`,
	`{translate:"c",with:[{}]}`, `{translate:"c",with:"x"}`, `{translate:"c",with:[1b,1.5d]}`, `{translate:"c",with:[[]]}`, `{translate:"c",with:[["a"]]}`, `{translate:"c",with:[I;1,2]}`,
	`{translate:"%5$s",with:[]}`,
	`{keybind:"key.jump"}`, `{keybind:"x"}`, `{keybind:5}`, `{sprite:"block/stone"}`, `{sprite:"block/stone",atlas:"blocks"}`, `{sprite:"Not A Key"}`,
	`{sprite:"block/stone",atlas:"Not A Key"}`, `{sprite:"block/stone",object:"atlas"}`, `{sprite:"block/stone",object:"player"}`, `{sprite:"block/stone",atlas:"blocks",fallback:{text:"a"}}`,
	`{sprite:"block/stone",fallback:{}}`, `{player:"Steve"}`, `{player:"Steve",hat:1b}`, `{player:"Steve",hat:"x"}`, `{player:{name:"Steve"}}`, `{player:{name:"12345678901234567"}}`,
	`{player:{}}`, `{player:5}`, `{player:"a b"}`, `{player:{id:[I;1,2,3,4]}}`, `{player:{id:[I;1,2]}}`,
	`{text:"a",type:"text"}`, `{text:"a",type:"translatable"}`, `{text:"a",type:"nonsense"}`, `{type:"text"}`, `{type:"object",object:"atlas",sprite:"a:b"}`, `{text:"a",nbt:"["}`,
	`{text:"a",translate:5}`, `{text:"a",shadow_color:5}`, `{text:"a",shadow_color:[1f,1f,1f,1f]}`, `{text:"a",shadow_color:[1f,1f,1f]}`, `{text:"a",shadow_color:[2f,1f,1f,1f]}`,
	`{text:"a",shadow_color:[-1f,1f,1f,1f]}`, `{text:"a",shadow_color:"x"}`, `{text:"a",shadow_color:5000000000L}`, `{text:"a",shadow_color:1.5f}`,
	`{text:"a",italic:0b,underlined:1b,strikethrough:0b,obfuscated:1b}`, `{text:"a",obfuscated:"x"}`, `[{"":"a"},{text:"b"}]`, `{"":"a"}`}}

// samples has every component of the version with all fields that it can have.
func (s shop) samples() []sample {
	since := func(p int32) bool { return s.d.Version.Protocol >= p }
	either := func(p int32, then, otherwise []part) []part {
		if since(p) {
			return then
		}
		return otherwise
	}
	join := func(lists ...[]part) []part { return slices.Concat(lists...) }
	p := func(parts ...part) []part { return parts }
	sound, ownSound := p(held{"sound_event", "entity.item.break"}), p(0, name("a:b"), true, float32(16))
	optional := func(parts []part) []part { return join(p(true), parts) }
	maybeSound := func(parts []part) []part { return either(779, optional(parts), parts) }
	stone := func(rest ...part) []part {
		if len(rest) == 0 {
			rest = p(0, 0)
		}
		return join(either(775, p(entry{"item", "stone"}, 1), p(1, entry{"item", "stone"})), rest)
	}
	slot := func(parts []part) []part { return either(775, join(p(true), parts), parts) }
	damaged := stone(1, 1, entry{"data_component_type", "damage"}, 20, entry{"data_component_type", "unbreakable"})
	enchanted := stone(1, 0, entry{"data_component_type", "enchantments"}, one(entry{"enchantment", "sharpness"}, 5))
	effect := p(entry{"mob_effect", "speed"}, 1, 600, false, true, true, false)
	hidden := p(entry{"mob_effect", "speed"}, 1, 600, false, true, true, true, 1, 600, false, true, true, false)
	kind := func(name string) entry { return entry{"consume_effect_type", name} }
	burst := p(2, one(int32(0xff)), one(int32(0xff)), true, false)
	tagged := func(reg, tag string) []part {
		return either(775, p(set{reg: reg, tag: "minecraft:" + tag}), p(name("minecraft:"+tag)))
	}
	condition := p(true, 20, float32(1), float32(2))
	orName := func(reg, first string) []part { return either(775, p(entry{reg, first}), p(true, entry{reg, first})) }
	orHeld := func(reg, first string) []part { return either(775, p(held{reg, first}), p(true, held{reg, first})) }
	own := func(parts ...part) []part { return join(either(775, p(0), p(true, 0)), parts) }
	predicate := func(rest ...part) []part {
		return p(one(join(p(true, set{reg: "block", names: []string{"stone"}}, true, one("waterlogged", true, "true"), true, tree{"{n:7}", nil}), rest)...))
	}
	trimmed := p(0, "a_suffix", one(name("minecraft:diamond"), "darker"), texts)
	if since(777) {
		trimmed = p(0, name("a:b"), texts)
	}
	texts4 := p(texts, tree{snbt: `"b"`}, tree{snbt: `"c"`}, tree{snbt: `"d"`})
	list := []sample{
		{"custom_data", p(tree{"{a:1}", []string{"{}", "5", `"{a:1}"`, `"{"`, "[]", "{id:5}"}})},
		{"max_stack_size", p(16)},
		{"max_damage", p(100)},
		{"damage", p(5)},
		{"unbreakable", nil},
		{"use_effects", p(true, false, float32(0.5))},
		{"custom_name", p(texts)},
		{"minimum_attack_charge", p(float32(0.5))},
		{"damage_type", orName("damage_type", "arrow")},
		{"item_name", p(texts)},
		{"item_model", p(name("a:b"))},
		{"lore", p(one(texts))},
		{"rarity", p(3)},
		{"enchantments", p(many{1, func(i int) []part { return p(i, 5) }})},
		{"stored_enchantments", p(many{1, func(i int) []part { return p(i, 5) }})},
		{"enchantments", p(many{2, func(i int) []part { return p(3, 5) }})},
		{"can_place_on", predicate(0, 0)},
		{"can_break", predicate(one(entry{"data_component_type", "damage"}, 5), 0)},
		{"can_break", predicate(0, one(true, entry{"data_component_predicate_type", "damage"}, tree{"{damage:{min:3}}", []string{"{}", "5", "{damage:5}", "{damage:{min:5,max:3}}", "{x:1}",
			`{damage:"x"}`, "{damage:{min:-1}}"}}))},
		{"can_break", p(one(true, set{reg: "block", names: []string{"stone"}}, true, one("a", false, true, "1", true, "2"), false, 0, 0))},
		{"can_break", p(one(false, false, false, 0, 0))},
		{"can_break", predicate(one(entry{"data_component_type", "creative_slot_lock"}), 0)},
		{"attribute_modifiers", p(many{1, func(i int) []part { return p(0, name("a:b"), 2.5, 1, 1, 0) }})},
		{"attribute_modifiers", p(one(entry{"attribute", "attack_damage"}, name("a:b"), 2.5, 1, 1, 2, texts))},
		{"custom_model_data", p(one(float32(1)), one(true), one("s"), one(int32(5)))},
		{"tooltip_display", join(either(779, p(true), nil), p(false, many{1, func(i int) []part { return p(3) }}))},
		{"tooltip_display", join(either(779, p(true), nil), p(false, many{1, func(i int) []part { return p(i % 60) }}))},
		{"repair_cost", p(5)},
		{"creative_slot_lock", nil},
		{"enchantment_glint_override", p(true)},
		{"intangible_projectile", p(tree{"{}", []string{"{a:1}", "5", "[]"}})},
		{"food", p(4, float32(2.4), true)},
		{"consumable", join(p(float32(1.6), 1), maybeSound(sound), p(true, many{1, func(int) []part { return p(kind("clear_all_effects")) }}))},
		{"consumable", join(p(float32(1.6), 1), maybeSound(ownSound), p(true, one(kind("apply_effects"), one(effect...), float32(0.5))))},
		{"consumable", join(p(float32(1.6), 1), maybeSound(sound), p(true, one(kind("remove_effects"), set{reg: "mob_effect", names: []string{"poison"}})))},
		{"consumable", join(p(float32(1.6), 1), maybeSound(sound), p(true, one(join(p(kind("teleport_randomly"), float32(16)), either(777, p(true), nil))...)))},
		{"consumable", join(p(float32(1.6), 1), maybeSound(sound), p(true, one(join(p(kind("play_sound")), ownSound)...)))},
		{"death_protection", p(one(kind("apply_effects"), one(hidden...), float32(0.5)))},
		{"death_protection", p(one(join(p(kind("teleport_randomly"), float32(16)), either(777, p(true), nil))...))},
		{"use_remainder", stone()},
		{"use_remainder", damaged},
		{"use_remainder", enchanted},
		{"use_cooldown", p(float32(1.5), true, name("a:b"))},
		{"damage_resistant", tagged("damage_type", "is_fire")},
		{"tool", p(one(set{reg: "block", names: []string{"stone"}}, true, float32(5), true, true), float32(1), 1, true)},
		{"weapon", p(1, float32(1))},
		{"attack_range", p(float32(0), float32(3), float32(0), float32(5), float32(0.3), float32(1))},
		{"enchantable", p(10)},
		{"equippable", join(p(4), maybeSound(sound), p(true, name("a:b"), true, name("a:b"), true, set{reg: "entity_type", names: []string{"pig"}}, true, true, true, true, true), maybeSound(ownSound))},
		{"repairable", p(set{reg: "item", names: []string{"stone"}})},
		{"glider", nil},
		{"tooltip_style", p(name("a:b"))},
		{"blocks_attacks", join(p(float32(0.25), float32(1), one(float32(90), true, set{reg: "damage_type", names: []string{"arrow"}}, float32(1), float32(1)), float32(3), float32(1), float32(1),
			true), tagged("damage_type", "bypasses_shield"), optional(sound), optional(ownSound))},
		{"piercing_weapon", join(p(true, false), optional(sound), optional(ownSound))},
		{"kinetic_weapon", join(p(10, 5), condition, condition, condition, p(float32(0.5), float32(1.5)), optional(sound), optional(ownSound))},
		{"swing_animation", p(2, 8)},
		{"attack_animation", p(2, 8)},
		{"interact_animation", p(2, 8)},
		{"additional_trade_cost", p(3)},
		{"villager_food", p(3)},
		{"dispense_behavior", p(tree{s.first("dispense_behavior"), []string{`"a:b"`, "5", "{}", "[]", `["a:b"]`, `"A"`}})},
		{"dye", p(3)},
		{"dyed_color", p(int32(5))},
		{"map_color", p(int32(5))},
		{"map_id", p(5)},
		{"map_decorations", p(tree{`{a:{type:"player",x:1d,z:2d,rotation:3f}}`, []string{"{}", "5", "{a:{}}", `{a:{type:"nonsense",x:1d,z:2d,rotation:3f}}`,
			`{a:{type:"player",x:"1",z:2d,rotation:3f}}`, `{a:{type:"player",x:1,z:2,rotation:3}}`,
			`{a:{type:"player",x:1d,z:2d}}`, `{a:{type:"player",x:1e300d,z:-1e300d,rotation:1e30f}}`, `{"":{type:"player",x:1d,z:2d,rotation:3f}}`, `{"é b":{type:"player",x:1d,z:2d,rotation:3f}}`,
			`{a:{type:"player",x:1d,z:2d,rotation:3f,y:1}}`}})},
		{"map_post_processing", p(1)},
		{"charged_projectiles", p(one(stone()...))},
		{"charged_projectiles", p(one(enchanted...))},
		{"bundle_contents", p(one(stone()...))},
		{"bundle_contents", p(one(damaged...))},
		{"bundle_contents", p(one(enchanted...))},
		{"bundle_contents", p(one(stone(1, 0, entry{"data_component_type", "creative_slot_lock"})...))},
		{"potion_contents", p(true, entry{"potion", "swiftness"}, true, int32(5), many{1, func(i int) []part { return p(i%30, 1, 600, false, true, true, false) }}, true, "n")},
		{"potion_contents", p(false, false, one(hidden...), false)},
		{"potion_duration_scale", p(float32(0.5))},
		{"suspicious_stew_effects", p(one(entry{"mob_effect", "speed"}, 160))},
		{"writable_book_content", p(one("p1", true, "p2"))},
		{"written_book_content", p("T", true, "t", "author", 1, one(texts, true, texts), true)},
		{"trim", p(held{"trim_material", "gold"}, held{"trim_pattern", "coast"})},
		{"trim", join(trimmed, p(0, name("a:b"), texts, true))},
		{"debug_stick_state", p(tree{`{"minecraft:oak_log":"axis"}`, []string{"{}", "5", `{"minecraft:oak_log":"nonsense"}`, `{nonsense:"axis"}`, `{"minecraft:stone":"axis"}`, `{oak_log:"axis"}`,
			`{oak_log:5}`, `{air:"x"}`}})},
		{"entity_data", p(entry{"entity_type", "pig"}, tree{"{a:1}", []string{"{}", "5", `{id:"minecraft:cow"}`, "[]", "{id:5}"}})},
		{"bucket_entity_data", p(tree{"{a:1}", []string{"{}", "5", "[]", `{id:"x"}`}})},
		{"block_entity_data", p(entry{"block_entity_type", "chest"}, tree{"{a:1}", []string{"{}", "5", `{id:"minecraft:sign"}`, "[]", `{Items:[{id:"stone",count:1000}]}`, "{x:1,y:2,z:3}"}})},
		{"instrument", orHeld("instrument", "ponder_goat_horn")},
		{"instrument", own(join(ownSound, p(float32(7), float32(256)), either(777, p(1), nil), p(texts))...)},
		{"provides_trim_material", orHeld("trim_material", "gold")},
		{"provides_trim_material", join(either(775, nil, p(true)), trimmed)},
		{"ominous_bottle_amplifier", p(3)},
		{"jukebox_playable", orHeld("jukebox_song", "cat")},
		{"jukebox_playable", own(join(ownSound, p(texts, float32(5), 3))...)},
		{"provides_banner_patterns", tagged("banner_pattern", "pattern_item/creeper")},
		{"recipes", p(tree{`["a:b"]`, []string{"[]", "5", "[5]", `["A"]`, `"a:b"`, `["a:b","a:b"]`, `["a"]`, `["minecraft:stone_slab"]`}})},
		{"lodestone_tracker", p(true, name("minecraft:overworld"), int64(1<<38|3<<12|2), true)},
		{"lodestone_tracker", p(false, true)},
		{"firework_explosion", burst},
		{"fireworks", p(2, one(burst...))},
		{"profile", join(p(true, raw(make([]byte, 16)), "Steve", one("textures", "dg==", true, "c2ln"), true, name("a:b"), true, name("a:b"), true, name("a:b"), true, true))},
		{"profile", p(false, true, "Steve", true, raw(make([]byte, 16)), 0, false, false, false, false)},
		{"profile", p(false, false, false, 0, false, false, false, false)},
		{"note_block_sound", p(name("a:b"))},
		{"banner_patterns", p(one(held{"banner_pattern", "creeper"}, 14))},
		{"banner_patterns", p(one(0, name("a:b"), "key", 14))},
		{"base_color", p(3)},
		{"container", p(one(slot(stone())...))},
		{"container", p(one(slot(damaged)...))},
		{"container", p(one(slot(enchanted)...))},
		{"block_state", p(many{1, func(i int) []part { return p("a"+strconv.Itoa(i), "b") }})},
		{"bees", p(one(entry{"entity_type", "bee"}, tree{"{a:1}", []string{"{}", "5"}}, 1, 600))},
		{"sulfur_cube_content", stone()},
		{"sulfur_cube_content", enchanted},
		{"lock", p(tree{`{items:"stone"}`, []string{"{}", "5", `{items:"nonsense"}`, `{items:"#logs"}`, `{items:"#nonsense"}`, `{items:[]}`, `{items:["stone","dirt"]}`,
			`{items:["stone","stone"]}`, `{items:5}`, `{count:5}`, `{count:{min:3}}`, `{count:{min:5,max:3}}`, `{count:"x"}`, `{count:-1}`, `{components:{damage:5}}`, `{components:{damage:-5}}`,
			`{components:{nonsense:5}}`, `{predicates:{damage:{}}}`, `{predicates:{damage:{damage:5}}}`, `{predicates:{nonsense:{}}}`, `{predicates:{damage:5}}`, `{x:1}`}})},
		{"container_loot", p(tree{`{loot_table:"a:b",seed:5L}`, []string{"{}", "5", `{loot_table:"a:b"}`, `{loot_table:"A"}`, `{loot_table:5}`, `{loot_table:"a:b",seed:"x"}`,
			`{loot_table:"a:b",seed:5}`, `{loot_table:"a:b",seed:1.5d}`, `{loot_table:"a:b",x:1}`}})},
		{"break_sound", sound},
		{"break_sound", ownSound},
		{"compostable", p(true, int32(7))},
		{"compostable", p(false, name("minecraft:compostable/low"))},
		{"cooking_fuel", p(true, int32(7), true, float32(1))},
		{"cooking_fuel", p(false, name("a:b"), false, name("a:b"))},
		{"brewing_fuel", p(true, int32(7), true, float32(1))},
		{"mob_visibility", p(set{reg: "entity_type", names: []string{"pig"}}, float32(0.5))},
		{"tropical_fish/pattern", p(1)},
		{"painting/variant", p(0, 1, 2, name("a:b"), true, texts, true, texts)},
		{"painting/variant", p(held{"painting_variant", strings.Trim(s.first("painting_variant"), `"`)})},
		{"sign_text_front", join(texts4, p(true), texts4, p(14, true))},
		{"sign_text_back", join(texts4, p(false), p(14, true))},
		{"waxed", nil},
	}
	if since(777) {
		quarter := join(p(true), stone())
		list = append(list, sample{"pot_decorations", join(quarter, quarter, join(p(true), enchanted), quarter)}, sample{"pot_decorations", p(false, false, false, false)})
	} else {
		list = append(list, sample{"pot_decorations", p(one(entry{"item", "brick"}))})
	}
	for _, name := range []string{"fox/variant", "salmon/size", "parrot/variant", "tropical_fish/base_color", "tropical_fish/pattern_color", "mooshroom/variant", "rabbit/variant",
		"horse/variant", "llama/variant", "axolotl/variant", "cat/collar", "wolf/collar", "sheep/color", "shulker/color", "cushion/color"} {
		list = append(list, sample{name, p(1)})
	}
	for name, reg := range map[string]string{"block_transformer": "block_transformer", "villager/variant": "villager_type", "wolf/variant": "wolf_variant",
		"wolf/sound_variant": "wolf_sound_variant", "pig/variant": "pig_variant",
		"pig/sound_variant": "pig_sound_variant", "cow/variant": "cow_variant", "cow/sound_variant": "cow_sound_variant", "chicken/sound_variant": "chicken_sound_variant", "frog/variant": "frog_variant",
		"cat/variant": "cat_variant", "cat/sound_variant": "cat_sound_variant", "provides_pottery_pattern": "decorated_pot_pattern"} {
		if first := strings.Trim(s.first(reg), `"`); first != "" {
			list = append(list, sample{name, p(entry{reg, first})})
		}
	}
	for _, animal := range []string{"chicken", "zombie_nautilus"} {
		list = append(list, sample{animal + "/variant", orName(animal+"_variant", strings.Trim(s.first(animal+"_variant"), `"`))})
	}
	if !since(775) {
		list = append(list, sample{"damage_type", p(false, name("a:b"))}, sample{"jukebox_playable", p(false, name("a:b"))}, sample{"chicken/variant", p(false, name("a:b"))},
			sample{"instrument", p(false, name("a:b"))}, sample{"provides_trim_material", p(false, name("a:b"))})
	}
	return slices.DeleteFunc(list, func(x sample) bool {
		return s.d.ID("minecraft:data_component_type", key.Named(x.component)) == registry.None
	})
}

func (s shop) first(reg string) string {
	r := s.d.Reg[key.MC(reg)]
	if r == nil || len(r.Keys) == 0 {
		return ""
	}
	return `"` + string(r.Keys[0]) + `"`
}
