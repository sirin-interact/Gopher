package main

import (
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

// attempt is a packet with an item that may be impossible.
type attempt struct {
	what  string
	body  []byte
	parts int // components
}

// largest keeps attempts below the size of one component from which on this server leaves it out.
const largest = 1 << 20

// take is how a client in creative mode puts a stack into its first slot.
func (s shop) take(x stack) []byte {
	var w wire.Writer
	w.VarInt(int32(slices.Index(s.d.Packets["play.serverbound"], "set_creative_mode_slot")))
	w.I16(36)
	s.pack(&w, x)
	return w.B
}

// attempts changes every component of the version in each place, one value after the other and then several at once.
func (s shop) attempts() (list []attempt) {
	dice := rand.New(rand.NewPCG(1, uint64(s.d.Version.Protocol)))
	add := func(what string, x stack) {
		if b := s.take(x); len(b) < largest {
			list = append(list, attempt{what, b, len(x.set)})
		}
	}
	for _, x := range s.samples() {
		try := func(how string, parts []part) {
			add(x.component+" "+how, stack{count: 1, item: "stone", set: []sample{{x.component, parts}}})
		}
		try("as it is", x.parts)
		s.vary("", x.parts, func(path string, other part, parts []part) {
			try(fmt.Sprintf("with %.60s at %s", fmt.Sprint(other), path), parts)
		})
		for n := range 60 {
			parts := x.parts
			for range 2 + n%3 {
				parts = s.change(dice, parts)
			}
			try("with several changes", parts)
		}
	}
	for _, x := range s.stacks() {
		add(x.what, x)
	}
	return list
}

// TestMadeUpItems sends items with impossible values, as a changed client in creative mode could. The server has to refuse what the game
// refuses, because other code relies on that, and nothing else, because it ends the connection.
func TestMadeUpItems(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		c, err := mini.NewCodec(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range d.Reg["minecraft:data_component_type"].Keys {
			if !slices.ContainsFunc(shop{d}.samples(), func(x sample) bool { return key.Named(x.component) == name }) {
				t.Errorf("nothing shows %s to the game", name)
			}
		}
		list := shop{d}.attempts()
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			configure(t, d, true, w)
			for _, a := range list {
				w.Record("play", false, a.body)
			}
		})
		results = results[len(results)-len(list):]
		both, neither, bare, strict := 0, 0, 0, 0
		for i, a := range list {
			m, err := c.Decode(a.body)
			theirs := results[i].Error
			switch slot, _ := m.(in.CreativeSlot); {
			case theirs != "" && err != nil:
				both++
			case err == nil && a.parts > 0 && slot.Item.Patch == nil: // nobody here can check that component, so nobody gets it
				bare++
			case theirs == "" && err == nil:
				neither++
			case err != nil:
				strict++
				t.Logf("%s: only the server refuses %.300x: %v", a.what, a.body, err)
			default:
				t.Errorf("%s: the server takes %.300x, but the game says %.300s", a.what, a.body, theirs)
			}
		}
		t.Logf("%d items: %d refused by both, %d by none, %d without a component, %d only by the server", len(list), both, neither, bare, strict)
		if both < len(list)/5 || neither < len(list)/5 {
			t.Error("the items say too little")
		}
		// One of them has an impossible component and then another one of the same kind, and the game only looks at the last.
		if strict > 1 {
			t.Errorf("the server refuses %d items that the game takes", strict)
		}
	})
}

// TestCreativeMenu takes every item of the creative inventory, one of it and a full stack, with the packets of the game.
func TestCreativeMenu(t *testing.T) {
	t.Setenv("CONFORMANCE_MENU", "1")
	oneByOne(t, func(t *testing.T, g game, d *registry.Data) {
		c, err := mini.NewCodec(d)
		if err != nil {
			t.Fatal(err)
		}
		var menu []string
		for _, r := range record(t, g, d.Version.Protocol, func(w *capture.Writer) { configure(t, d, true, w) }) {
			menu = append(menu, r.Menu...)
		}
		if len(menu) < len(d.Items) {
			t.Errorf("only %d stacks in the menu", len(menu))
		}
		for _, h := range menu {
			b, err := hex.DecodeString(h)
			if err != nil {
				t.Fatal(err)
			}
			m, err := c.Decode(b)
			if err != nil {
				t.Errorf("%.300s: %v", h, err)
				continue
			}
			r := wire.NewReader(b)
			r.VarInt()
			r.I16()
			count, id, added, removed := r.VarInt(), registry.ID(r.VarInt()), int(r.VarInt()), int(r.VarInt())
			got := m.(in.CreativeSlot).Item
			if got.Count != count || got.Item != id || (got.Patch == nil) != (added+removed == 0) || got.Patch != nil && (len(got.Patch.Set) != added || len(got.Patch.Removed) != removed) {
				t.Errorf("%.300s became %+v", h, got)
			}
		}
	})
}

// pluginItems have what plugins put on items for menus, weapons, heads, books and boxes, in the saved form.
var pluginItems = []string{
	`{custom_name:{text:"",italic:0b,extra:[{text:"Shop",color:"#ffaa00",bold:1b},{text:" (1/3)",color:"gray"}]},lore:["",{text:"",extra:[{text:"Click",color:"yellow",italic:0b}]}],enchantment_glint_override:1b,
		custom_data:{PublicBukkitValues:{"shop:page":2,"shop:owner":[I;1,-2,3,-4],"shop:data":[B;1b,2b],"shop:tags":["a","b"]},display:{x:1.5d}},tooltip_display:{hidden_components:["minecraft:attribute_modifiers","minecraft:enchantments"]}}`,
	`{unbreakable:{},item_model:"rpg:sword",rarity:"epic",max_damage:5000,damage:12,repair_cost:39,enchantments:{"minecraft:sharpness":10,"minecraft:fire_aspect":255},custom_model_data:{floats:[10001f],flags:[1b],strings:["rpg:sword"],colors:[16711935]},
		attribute_modifiers:[{type:"minecraft:attack_damage",id:"rpg:damage",amount:12.5d,operation:"add_value",slot:"mainhand"},{type:"minecraft:movement_speed",id:"rpg:speed",amount:-0.15d,operation:"add_multiplied_total",slot:"armor"}]}`,
	`{profile:{id:[I;1122867,1146447479,-2003195205,-857870593],properties:[{name:"textures",value:"eyJ0ZXh0dXJlcyI6eyJTS0lOIjp7InVybCI6Imh0dHA6Ly90ZXh0dXJlcy5taW5lY3JhZnQubmV0L3RleHR1cmUvMCJ9fX0="}]},custom_name:{text:"Head",italic:0b}}`,
	`{profile:{name:"Steve"},note_block_sound:"minecraft:block.note_block.bell"}`,
	`{potion_contents:{custom_color:5,custom_effects:[{id:"minecraft:speed",amplifier:4b,duration:-1,show_particles:0b,show_icon:0b},{id:"minecraft:poison",duration:200,show_icon:1b}]},max_stack_size:16}`,
	`{written_book_content:{title:{raw:"Guide"},author:"Server",resolved:1b,pages:[{raw:{text:"Spawn",click_event:{action:"run_command",command:"/spawn"},hover_event:{action:"show_text",value:{text:"Go there"}}}},{raw:{text:"Site",underlined:1b,click_event:{action:"open_url",url:"https://example.com/a?b=c"}}}]}}`,
	`{container:[{slot:0,item:{id:"minecraft:diamond_sword",count:1,components:{"minecraft:custom_name":{text:"Kit",color:"red"},"minecraft:enchantments":{"minecraft:sharpness":5}}}},{slot:26,item:{id:"minecraft:cooked_beef",count:64}}],custom_name:"Kit"}`,
	`{food:{nutrition:4,saturation:2.4f,can_always_eat:1b},consumable:{consume_seconds:0.05f,on_consume_effects:[{type:"minecraft:apply_effects",effects:[{id:"minecraft:speed",duration:100,show_icon:1b}],probability:0.5f}]},use_cooldown:{seconds:0.05f,cooldown_group:"rpg:food"},max_stack_size:99}`,
	`{dyed_color:16711680,trim:{material:"minecraft:gold",pattern:"minecraft:coast"},equippable:{slot:"head",asset_id:"rpg:crown",swappable:0b},glider:{},item_name:{translate:"item.minecraft.elytra",fallback:"Wings"}}`,
	`{fireworks:{flight_duration:3b,explosions:[{shape:"star",colors:[16711680],fade_colors:[255],has_trail:1b}]},banner_patterns:[{pattern:"minecraft:creeper",color:"red"}],lodestone_tracker:{target:{dimension:"rpg:dungeon",pos:[I;1,2,3]},tracked:0b},map_id:7}`,
	`{tool:{rules:[{blocks:"#minecraft:logs",speed:20f,correct_for_drops:1b}],default_mining_speed:5f,damage_per_block:0},weapon:{item_damage_per_attack:0},use_remainder:{id:"minecraft:bowl",count:1},bundle_contents:[{id:"minecraft:stone",count:99}]}`,
}

// TestItemsOfPlugins has clients in creative mode give back the items of plugins.
func TestItemsOfPlugins(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		c, err := mini.NewCodec(d)
		if err != nil {
			t.Fatal(err)
		}
		catalog, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		stone := registry.ID(shop{d}.id("item", "stone"))
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			configure(t, d, true, w)
			for _, text := range pluginItems {
				v, err := nbt.Parse(text)
				if err != nil {
					t.Fatal(err)
				}
				patch, err := catalog.DecodePatch(v.(*nbt.Compound))
				if err != nil {
					t.Fatalf("%.100s: %v", text, err)
				}
				x := stack{count: 1, item: "stone"}
				for _, one := range patch.Set {
					b, err := c.Append(nil, &out.CursorItem{Item: item.Stack{Item: stone, Count: 1, Patch: &item.Patch{Set: []item.Value{one}}}})
					if err != nil {
						t.Fatal(err)
					}
					r := wire.NewReader(b)
					for range 6 { // the packet, the count, the item, the numbers of components, and which one it is
						r.VarInt()
					}
					x.set = append(x.set, sample{strings.TrimPrefix(string(d.Reg["minecraft:data_component_type"].Keys[one.Type]), "minecraft:"), []part{raw(r.Rest())}})
				}
				b := shop{d}.take(x)
				w.Record("play", false, b)
				m, err := c.Decode(b)
				if slot, _ := m.(in.CreativeSlot); err != nil || !slot.Item.Patch.Equal(patch) {
					t.Errorf("%.100s: came back as %+v, %v", text, slot.Item.Patch, err)
				}
			}
		})
		if err := summarize(t.Output(), "items of plugins", results); err != nil {
			t.Error(err)
		}
	})
}
