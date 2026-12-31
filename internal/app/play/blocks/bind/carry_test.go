package bind

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func parsed(t testing.TB, text string) *nbt.Compound {
	t.Helper()
	v, err := nbt.Parse(text)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return v.(*nbt.Compound)
}

// made returns an item with components in their saved form.
func (s *shop) made(name, components string, count int32) item.Stack {
	s.t.Helper()
	st, err := s.goods.Items.Decode(parsed(s.t, `{id:"minecraft:`+name+`",components:{`+components+`}}`).Put("count", count))
	if err != nil {
		s.t.Fatalf("%s with %s: %v", name, components, err)
	}
	return st
}

func (s *shop) entity(p geom.BlockPos) *world.BlockEntity { return s.world.Column(p.Chunk()).Entity(p) }

// lay places an item at at.
func (s *shop) lay(st item.Stack) *nbt.Compound {
	s.put(at, "air")
	s.me.SetHeld(false, st)
	s.click(block.Next(at, geom.Down))
	s.me.SetHeld(false, item.Stack{})
	return s.blocks.EntityData(s.level, at)
}

func (s *shop) text(st item.Stack) string { return nbt.Format(s.goods.Items.Encode(st)) }

const more = `"minecraft:lore":["old"],"minecraft:rarity":"epic","minecraft:enchantments":{"minecraft:sharpness":2},"minecraft:repair_cost":3,` +
	`"minecraft:enchantment_glint_override":0b,"minecraft:unbreakable":{},"minecraft:custom_data":{a:1}`

// What a block entity does not know waits in its components, and all of it comes back.
func TestBlocksKeepTheirComponents(t *testing.T) {
	const name, lock = `"minecraft:custom_name":"N"`, `"minecraft:lock":{items:"minecraft:stick"}`
	const inside = `"minecraft:container":[{slot:0,item:{id:"minecraft:book",count:1}}]`
	const loot = `"minecraft:container_loot":{loot_table:"minecraft:chests/igloo_chest",seed:5L}`
	eachShop(t, func(t *testing.T, s *shop) {
		sherds, sides := `["minecraft:brick","minecraft:arms_up_pottery_sherd","minecraft:brick","minecraft:brick"]`, "sherds"
		if s.d.Version.Protocol >= 777 {
			sherds = `{back:{id:"minecraft:brick"},left:{id:"minecraft:arms_up_pottery_sherd"},right:{id:"minecraft:brick"},front:{id:"minecraft:brick"}}`
		}
		for _, c := range []struct {
			block, components string
			own, rest         []string // fields and components
		}{
			{"player_head", name + `,"minecraft:note_block_sound":"minecraft:entity.cow.ambient","minecraft:profile":{name:"Bob"}`, []string{"custom_name", "note_block_sound", "profile"}, nil},
			{"white_banner", name + `,"minecraft:banner_patterns":[{pattern:"minecraft:cross",color:"red"}],` + lock, []string{"CustomName", "patterns"}, []string{"lock"}},
			{"chest", name + "," + lock + "," + inside, []string{"CustomName", "lock", "Items"}, nil},
			{"barrel", name + "," + lock + "," + loot, []string{"CustomName", "lock", "LootTable", "LootTableSeed"}, nil},
			{"red_shulker_box", name + "," + lock + "," + inside, []string{"CustomName", "lock", "Items"}, nil},
			{"crafter", name + "," + lock + "," + inside, []string{"CustomName", "lock", "Items"}, nil},
			{"furnace", name + "," + lock + "," + inside + "," + loot, []string{"CustomName", "lock", "Items"}, []string{"container_loot"}},
			{"brewing_stand", name + "," + lock, []string{"CustomName", "lock"}, nil},
			{"beacon", name + "," + lock, []string{"CustomName", "lock"}, nil},
			{"enchanting_table", name + "," + lock, []string{"CustomName"}, []string{"lock"}},
			{"beehive", name + `,"minecraft:bees":[{entity_data:{id:"minecraft:bee"},ticks_in_hive:1,min_ticks_in_hive:600}]`, []string{"bees"}, []string{"custom_name"}},
			{"chiseled_bookshelf", name + "," + inside, []string{"Items"}, []string{"custom_name"}},
			{"campfire", name + "," + strings.ReplaceAll(inside, "book", "beef"), []string{"Items"}, []string{"custom_name"}},
			{"decorated_pot", name + "," + inside + `,"minecraft:pot_decorations":` + sherds, []string{sides, "item"}, []string{"custom_name"}},
			{"jukebox", name + "," + inside, nil, []string{"custom_name", "container"}},
			{"lectern", name + "," + inside, nil, []string{"custom_name", "container"}},
			{"conduit", name, nil, []string{"custom_name"}},
			{"oak_sign", name + "," + lock, nil, []string{"custom_name", "lock"}},
		} {
			st := s.made(c.block, c.components+","+more, 1)
			data := s.lay(st)
			rest, _ := data.Compound("components")
			for _, field := range c.own {
				if !data.Has(field) {
					t.Errorf("%s lacks %s: %s", c.block, field, nbt.Format(data))
				}
			}
			for _, component := range append(c.rest, "lore", "rarity", "enchantments", "repair_cost", "enchantment_glint_override", "unbreakable", "custom_data") {
				if !rest.Has("minecraft:" + component) {
					t.Errorf("%s has lost %s: %s", c.block, component, nbt.Format(data))
				}
			}
			if want := len(c.rest) + 7; rest.Len() != want {
				t.Errorf("%s keeps %d components, want %d: %s", c.block, rest.Len(), want, nbt.Format(rest))
			}
			if data.Has("CustomName") && !slices.Contains(c.own, "CustomName") {
				t.Errorf("%s has a name that it does not know: %s", c.block, nbt.Format(data))
			}
			got := s.goods.Pick(s.blocks, s.level, at, true)
			got = s.goods.Items.Without(got, s.goods.Items.ID(componentTypes, rawData))
			if !item.Same(got, st) {
				t.Errorf("%s comes back as\n%s, was\n%s", c.block, s.text(got), s.text(st))
			}
		}
	})
}

func TestHeadsKeepTheirSound(t *testing.T) {
	const cow, name = `"minecraft:note_block_sound":"minecraft:entity.cow.ambient"`, `"minecraft:custom_name":"Bessie"`
	eachShop(t, func(t *testing.T, s *shop) {
		head := s.made("player_head", cow+","+name+`,"minecraft:profile":{name:"Bob"}`, 1)
		s.lay(head)
		s.put(block.Next(at, geom.Down), "note_block[instrument=custom_head]")
		if s.name(at) != "minecraft:player_head" {
			t.Fatal("the head has gone")
		}
		s.hall.near = nil
		s.click(block.Next(at, geom.Down))
		s.tick()
		if !slices.ContainsFunc(s.hall.near, func(m any) bool {
			sound, ok := m.(out.Sound)
			return ok && (sound.Name == "minecraft:entity.cow.ambient" || sound.ID == s.d.ID("minecraft:sound_event", "minecraft:entity.cow.ambient"))
		}) {
			t.Errorf("a note block under the head plays %v", s.hall.near)
		}
		drop := func() item.Stack {
			s.clean()
			s.blocks.BreakAt(s.level, at, true, nil)
			for e := range s.items() {
				return s.hands.Beings.Stack(e)
			}
			return item.Stack{}
		}
		if got := drop(); !item.Same(got, head) {
			t.Errorf("the head falls as %s, was %s", s.text(got), s.text(head))
		}
		s.put(block.Next(at, geom.Down), "stone")
		s.lay(s.made("skeleton_skull", cow+","+name, 1))
		if got, want := drop(), s.made("skeleton_skull", name, 1); !item.Same(got, want) {
			t.Errorf("a skull falls as %s, want %s", s.text(got), s.text(want))
		}
		// Heads that an older Gopher has placed.
		s.put(at, "player_head")
		s.blocks.SetEntityData(s.level, at, parsed(t, `{CustomName:"Bessie",components:{`+cow+`}}`))
		if got, want := drop(), s.made("player_head", cow+","+name, 1); !item.Same(got, want) {
			t.Errorf("an old head falls as %s, want %s", s.text(got), s.text(want))
		}
	})
}

// Components decide about what they stand for, also those that an item lacks. Data of another block counts for nothing.
func TestComponentsCountMoreThanData(t *testing.T) {
	const data = `CustomName:"x",lock:{items:"minecraft:stick"},Items:[{Slot:3b,id:"minecraft:dirt",count:2}]`
	eachShop(t, func(t *testing.T, s *shop) {
		now := s.lay(s.made("chest", `"minecraft:block_entity_data":{id:"minecraft:chest",`+data+`},"minecraft:rarity":"epic"`, 1))
		if items, _ := now.List("Items"); now.Has("CustomName") || now.Has("lock") || items.Len() != 0 {
			t.Errorf("a chest has %s", nbt.Format(now))
		}
		now = s.lay(s.made("chest", `"minecraft:block_entity_data":{id:"minecraft:chest",LootTable:"minecraft:chests/igloo_chest"},"minecraft:custom_name":"n"`, 1))
		if name, _ := now.String("CustomName"); name != "n" || !now.Has("LootTable") {
			t.Errorf("a chest with loot has %s", nbt.Format(now))
		}
		now = s.lay(s.made("chest", `"minecraft:block_entity_data":{id:"minecraft:barrel",LootTable:"minecraft:chests/igloo_chest"}`, 1))
		if now.Has("LootTable") {
			t.Errorf("a chest takes the data of a barrel: %s", nbt.Format(now))
		}
		if now = s.lay(s.made("jukebox", `"!minecraft:rarity":{},"minecraft:custom_name":"n"`, 1)); strings.Contains(nbt.Format(now), "rarity") {
			t.Errorf("a jukebox remembers what its item lacked: %s", nbt.Format(now))
		}
		s.hands.Master = func(*entities.Player) bool { return true }
		s.ents.Players()[0].Mode = entities.Creative
		now = s.lay(s.made("jukebox", `"minecraft:block_entity_data":{id:"minecraft:jukebox",RecordItem:{id:"minecraft:music_disc_13",count:1}}`, 1))
		if !now.Has("RecordItem") {
			t.Errorf("a jukebox has %s", nbt.Format(now))
		}
	})
}

func TestPickedBlocks(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		pick := func(whole bool) string { return s.text(s.goods.Pick(s.blocks, s.level, at, whole)) }
		for _, c := range []struct{ block, components, plain string }{
			{"player_head", `"minecraft:note_block_sound":"minecraft:entity.cow.ambient"`, ""},
			{"chest", more, ""},
			{"white_banner", `"minecraft:banner_patterns":[{pattern:"minecraft:cross",color:"red"}],` + more, "same"},
			{"copper_golem_statue", `"minecraft:custom_name":"G","minecraft:block_state":{copper_golem_pose:"star"}`, "same"},
		} {
			st := s.made(c.block, c.components, 1)
			s.lay(st)
			want := s.text(s.made(c.block, "", 1))
			if c.plain == "same" {
				want = s.text(st)
			}
			if got := pick(false); got != want {
				t.Errorf("%s is picked as %s, want %s", c.block, got, want)
			}
		}
		for honey, want := range map[string]bool{"0": false, "5": true} {
			s.put(at, "beehive[honey_level="+honey+"]")
			if got := pick(true); strings.Contains(got, "honey_level") != want {
				t.Errorf("a hive with %s honey is picked as %s", honey, got)
			}
		}
		s.put(at, "chest")
		s.entity(at).Extra = parsed(t, `{CustomName:"B",lock:{items:"minecraft:stick"},components:{"minecraft:custom_name":"A","minecraft:lock":{items:"minecraft:stone"}}}`)
		if got, want := pick(true), s.text(s.made("chest", `"minecraft:custom_name":"B","minecraft:lock":{items:"minecraft:stick"}`, 1)); got != want {
			t.Errorf("a chest is picked as %s, want %s", got, want)
		}
		s.put(at, "oak_sign[rotation=8]")
		if got := pick(true); strings.Contains(got, "front_text") != (s.d.Version.Protocol < 777) || strings.Contains(got, "sign_text") {
			t.Errorf("an empty sign is picked as %s", got)
		}
	})
}

func TestCauldronsWash(t *testing.T) {
	const dyed = `"minecraft:dyed_color":255`
	const cross, creeper = `{pattern:"minecraft:cross",color:"red"}`, `{pattern:"minecraft:creeper",color:"blue"}`
	const content = `"minecraft:custom_name":"Mine","minecraft:lore":["old"],"minecraft:lock":{items:"minecraft:stick"},"minecraft:container":[{slot:3,item:{id:"minecraft:dirt",count:5}}]`
	var counted []string
	eachShop(t, func(t *testing.T, s *shop) {
		for _, c := range []struct {
			name, item, from string
			count            int32
			to, washed       string
			all              bool // at once
			counts           string
		}{
			{"a box", "red_shulker_box", content, 1, "shulker_box", content, false, "clean_shulker_box"},
			{"boxes", "lime_shulker_box", `"minecraft:max_stack_size":8`, 3, "shulker_box", `"minecraft:max_stack_size":8`, false, "clean_shulker_box"},
			{"banners", "white_banner", `"minecraft:banner_patterns":[` + cross + `,` + creeper + `]`, 3, "white_banner", `"minecraft:banner_patterns":[` + cross + `]`, false, "clean_banner"},
			{"boots", "leather_boots", dyed + `,"minecraft:custom_name":"B"`, 1, "leather_boots", `"minecraft:custom_name":"B"`, true, "clean_armor"},
			{"boots that stack", "leather_boots", dyed + `,"!minecraft:max_damage":{},"!minecraft:damage":{},"minecraft:max_stack_size":4`, 3, "leather_boots",
				`"!minecraft:max_damage":{},"!minecraft:damage":{},"minecraft:max_stack_size":4`, true, "clean_armor"},
			{"a plain box", "shulker_box", "", 1, "", "", false, ""},
			{"a plain banner", "white_banner", "", 1, "", "", false, ""},
			{"a shield", "shield", `"minecraft:banner_patterns":[` + cross + `]`, 1, "", "", false, ""},
			{"a dyed stone", "stone", dyed, 1, "", "", false, ""},
			{"a stone with a pattern", "stone", `"minecraft:banner_patterns":[` + cross + `]`, 1, "", "", false, ""},
		} {
			for _, mode := range [...]entities.Mode{entities.Survival, entities.Creative} {
				s.ents.Players()[0].Mode, counted = mode, nil
				s.own.Clear()
				s.put(block.Next(at, geom.Up), "air")
				s.put(at, "water_cauldron[level=1]")
				st := s.made(c.item, c.from, c.count)
				s.me.SetHeld(false, st)
				s.click(at)
				if c.to == "" {
					if s.name(at) != "minecraft:water_cauldron" || len(counted) != 0 {
						t.Errorf("mode %d: %s takes water, counted %v", mode, c.name, counted)
					}
					continue
				}
				washed, left := s.made(c.to, c.washed, 1), st.WithCount(c.count-1)
				switch {
				case c.all:
					washed, left = washed.WithCount(c.count), item.Stack{}
				case mode == entities.Creative:
					left = st
				}
				var want, got []string
				for _, st := range []item.Stack{left, washed} {
					if !st.Empty() {
						want = append(want, s.text(st))
					}
				}
				for _, st := range s.own.All() {
					if !st.Empty() {
						got = append(got, s.text(st))
					}
				}
				if slices.Sort(want); !slices.Equal(got, want) && !slices.Equal(sorted(got), want) {
					t.Errorf("mode %d: %s leaves\n%v, want\n%v", mode, c.name, got, want)
				}
				if s.name(at) != "minecraft:cauldron" || !slices.Equal(counted, []string{"minecraft:" + c.counts}) {
					t.Errorf("mode %d: after %s there is %s, counted %v", mode, c.name, s.name(at), counted)
				}
			}
		}
	}, func(e *blocks.Env) {
		e.Count = func(_ *entity.Entity, _, name key.Key, _ int64) {
			if strings.HasPrefix(string(name), "minecraft:clean_") {
				counted = append(counted, string(name))
			}
		}
	})
}

// thief is a plugin that changes what is in the hand while a cauldron is about to lose water.
type thief struct {
	blocks.Listener
	take func()
}

func (x thief) Pouring(at blocks.Place, to *registry.State, why blocks.Pour, by *entity.Entity) bool {
	x.take()
	return x.Listener.Pouring(at, to, why, by)
}

func TestWashingDoublesNothing(t *testing.T) {
	var take func()
	eachShop(t, func(t *testing.T, s *shop) {
		dirt := s.made("dirt", "", 5)
		for _, name := range []string{"red_shulker_box", "leather_boots", "white_banner"} {
			for _, left := range []item.Stack{{}, dirt} {
				s.own.Clear()
				s.put(at, "water_cauldron[level=2]")
				s.me.SetHeld(false, s.made(name, `"minecraft:dyed_color":255,"minecraft:banner_patterns":[{pattern:"minecraft:cross",color:"red"}]`, 1))
				take = func() { s.me.SetHeld(false, left) }
				s.click(at)
				var got []item.Stack
				for _, st := range s.own.All() {
					if !st.Empty() {
						got = append(got, st)
					}
				}
				if len(got) > 1 || len(got) == 1 && !item.Equal(got[0], left) || len(got) == 0 && !left.Empty() {
					t.Errorf("%s that a plugin has taken away comes back: %v", name, got)
				}
			}
		}
	}, func(e *blocks.Env) { e.Listener = thief{e.Listener, func() { take() }} })
}

func sorted(list []string) []string {
	slices.Sort(list)
	return list
}

// Signs of versions with their text in components say what the item says, and open when somebody could write on them.
func TestSignsFromItems(t *testing.T) {
	const front, back = `"minecraft:sign_text_front":{messages:`, `"minecraft:sign_text_back":{messages:`
	const click = `{text:"a",click_event:{action:"run_command",command:"say hi"}}`
	for _, strict := range []bool{false, true} {
		asked := 0
		eachShop(t, func(t *testing.T, s *shop) {
			parts, p := s.d.Version.Protocol >= 777, s.ents.Players()[0]
			for _, c := range []struct {
				name, components string
				master           bool
				opens            bool
				line             string // the first one on the front
				runs             bool
				parts            bool // needs components for texts
			}{
				{"a plain sign", ``, false, true, "", false, false},
				{"a sign with a name", `"minecraft:custom_name":"n"`, false, true, "", false, false},
				{"data", `"minecraft:block_entity_data":{id:"minecraft:sign",front_text:{messages:["a","","",""]}}`, true, parts, map[bool]string{false: "a"}[parts], false, false},
				{"data of a stranger", `"minecraft:block_entity_data":{id:"minecraft:sign",front_text:{messages:["a","","",""]}}`, false, true, "", false, false},
				{"data that changes nothing", `"minecraft:block_entity_data":{id:"minecraft:sign",is_waxed:0b}`, true, true, "", false, false},
				{"a front", front + `["a","","",""]}`, false, true, "a", false, true},
				{"a back", back + `["a","","",""],color:"red"}`, false, true, "", false, true},
				{"wax", `"minecraft:waxed":{}`, false, false, "", false, true},
				{"a translated line", front + `["a",{translate:"b"},"",""]}`, false, false, "a", false, true},
				{"styled lines", front + `["a",{text:"b",color:"red",extra:[{translate:"c"}]},"",""]}`, false, true, "a", false, true},
				{"a command", front + `[` + click + `,"","",""]}`, false, true, nbt.Format(parsed(t, click)), false, true},
				{"a command that an operator allows", front + `[` + click + `,"","",""]},"minecraft:block_entity_data":{id:"minecraft:sign",allow_op_features:1b}`, true, true,
					nbt.Format(parsed(t, click)), true, true},
				{"a command that a stranger allows", front + `[` + click + `,"","",""]},"minecraft:block_entity_data":{id:"minecraft:sign",allow_op_features:1b}`, false, true,
					nbt.Format(parsed(t, click)), false, true},
			} {
				if c.parts && !parts {
					continue
				}
				s.hands.Master = func(*entities.Player) bool { return c.master }
				p.Mode, s.hall.heard, asked = entities.Creative, nil, 0
				st := s.made("oak_sign", c.components, 1)
				data := s.lay(st)
				if opens := s.opened(); opens != c.opens {
					t.Errorf("%s: the sign opens: %t", c.name, opens)
				}
				side, _ := data.Compound("front_text")
				lines, _ := side.List("messages")
				if got := nbt.Unwrap(lines.Items[0]); lines.Len() != 4 || said(got) != c.line {
					t.Errorf("%s: the sign says %s", c.name, nbt.Format(side))
				}
				if s.click(at); (asked > 0) != c.runs {
					t.Errorf("%s: %d clicks work", c.name, asked)
				}
				if c.parts {
					got := s.goods.Pick(s.blocks, s.level, at, true)
					if want := s.kept(st, c.master); !item.Same(got, want) {
						t.Errorf("%s: picked as\n%s, want\n%s", c.name, s.text(got), s.text(want))
					}
				}
			}
			for _, allowed := range []string{"", "allow_op_features:0b,", "allow_op_features:1b,"} {
				s.hall.heard, asked = nil, 0
				s.put(at, "air")
				s.put(at, "oak_sign[rotation=8]")
				s.blocks.SetEntityData(s.level, at, parsed(t, `{`+allowed+`front_text:{messages:[`+click+`,{text:""},{text:""},{text:""}]}}`))
				s.click(at)
				want := !parts || strings.Contains(allowed, "1b") || allowed == "" && !strict
				if (asked == 1) != want || s.refuses() == want || s.opened() {
					t.Errorf("strict %t: a sign with %q asks %d times, refuses %t, opens %t", strict, allowed, asked, s.refuses(), s.opened())
				}
			}
		}, func(e *blocks.Env) {
			e.SignsAsk, e.Signs = strict, func(blocks.Player, blocks.Place, bool, *nbt.Compound) { asked++ }
		})
	}
}

// A sign whose item brought no text is like one from a plain item when a plugin or a command writes on it later.
func TestLaterCommandsOnSignsFromItems(t *testing.T) {
	asked := 0
	eachShop(t, func(t *testing.T, s *shop) {
		for components, want := range map[string]bool{
			``:                               true,
			`"minecraft:custom_name":"Shop"`: true,
			`"minecraft:lore":["Shop"]`:      true,
			`"minecraft:sign_text_back":{messages:["a","","",""]}`: false,
		} {
			if !want && s.d.Version.Protocol < 777 {
				continue
			}
			data := s.lay(s.made("oak_sign", components, 1))
			line := parsed(t, `{messages:[{text:"a",click_event:{action:"run_command",command:"say hi"}},{text:""},{text:""},{text:""}]}`)
			s.blocks.SetEntityData(s.level, at, data.Put("front_text", line).Put("back_text", line.Clone()))
			s.hall.heard, asked = nil, 0
			if s.click(at); (asked == 1) != want || s.refuses() == want {
				t.Errorf("a sign from an item with %q asks %d times, refuses %t", components, asked, s.refuses())
			}
		}
	}, func(e *blocks.Env) { e.Signs = func(blocks.Player, blocks.Place, bool, *nbt.Compound) { asked++ } })
}

func said(line any) string {
	if word, ok := line.(string); ok {
		return word
	}
	if c, ok := line.(*nbt.Compound); ok && c.Len() == 1 {
		word, _ := c.String("text")
		return word
	}
	return nbt.Format(line)
}

// kept is a sign without what its block does not take over.
func (s *shop) kept(st item.Stack, master bool) item.Stack {
	if !master {
		st = s.goods.Items.Without(st, s.goods.Items.ID(componentTypes, rawData))
	}
	return st
}

func TestOnlySomeClicksOnSignsWork(t *testing.T) {
	asked := 0
	eachShop(t, func(t *testing.T, s *shop) {
		for line, want := range map[string]struct{ runs, opens bool }{
			`{text:"a",click_event:{action:"run_command",command:"say"}}`:      {true, false},
			`{text:"a",click_event:{action:"custom",id:"a:b"}}`:                {true, false},
			`{text:"a",click_event:{action:"open_url",url:"https://a.b"}}`:     {false, true},
			`{text:"a",click_event:{action:"suggest_command",command:"say"}}`:  {false, true},
			`{text:"a",extra:[{text:"b",click_event:{action:"run_command"}}]}`: {false, true},
			`{translate:"a"}`:     {false, false},
			`{keybind:"key.use"}`: {false, false},
		} {
			asked, s.hall.heard = 0, nil
			s.put(block.Next(at, geom.Up), "air")
			s.put(at, "air")
			s.put(at, "oak_sign[rotation=8]")
			s.blocks.SetEntityData(s.level, at, parsed(t, `{allow_op_features:1b,front_text:{messages:[{text:""},{text:""},{text:""},`+line+`]}}`))
			s.hold("stone")
			s.click(at)
			if asked > 0 != want.runs || s.opened() != want.opens {
				t.Errorf("%s: asks %d times, opens %t", line, asked, s.opened())
			}
			if built := s.name(block.Next(at, geom.Up)) == "minecraft:stone"; built == (want.runs || want.opens) {
				t.Errorf("%s: a stone is placed: %t", line, built)
			}
		}
	}, func(e *blocks.Env) { e.Signs = func(blocks.Player, blocks.Place, bool, *nbt.Compound) { asked++ } })
}

// Texts of signs and books on lecterns are filled in when they come into the world.
func TestTextsAreFilledIn(t *testing.T) {
	var goods *Goods
	fill := func(e *blocks.Env) {
		e.Texts = func(_ blocks.Place, v any) any {
			if c, ok := v.(*nbt.Compound); ok && c.Has("selector") {
				return nbt.NewCompound().Put("text", "Anna")
			}
			return v
		}
		e.Books = func(at blocks.Place, book item.Stack) item.Stack {
			items := goods.Items
			return items.With(book, items.ID(componentTypes, customName), fmt.Sprint("read at ", at.Pos.X))
		}
	}
	eachShop(t, func(t *testing.T, s *shop) {
		goods = s.goods
		parts := s.d.Version.Protocol >= 777
		for allowed, want := range map[string]bool{"": !parts, "allow_op_features:1b,": true} {
			s.put(at, "air")
			s.put(at, "oak_sign[rotation=8]")
			s.blocks.SetEntityData(s.level, at, parsed(t, `{`+allowed+`front_text:{messages:[{selector:"@p"},"","",{text:"b"}]}}`))
			if got := nbt.Format(s.blocks.EntityData(s.level, at)); strings.Contains(got, "Anna") != want || strings.Contains(got, "selector") == want {
				t.Errorf("a sign with %q says %s", allowed, got)
			}
		}
		const name = `"minecraft:custom_name":"read at 1"`
		s.put(at, "lectern")
		s.me.SetHeld(false, s.made("written_book", "", 2))
		s.click(at)
		on := func() string { return s.text(s.entity(at).Data.(*blocks.Storage).Inventory.Get(0)) }
		if got, want := on(), s.text(s.made("written_book", name, 1)); got != want {
			t.Errorf("on the lectern is %s, want %s", got, want)
		}
		if got, want := s.text(s.me.Held(false)), s.text(s.made("written_book", "", 1)); got != want {
			t.Errorf("in the hand stays %s, want %s", got, want)
		}
		s.put(at, "air")
		s.put(at, "lectern[has_book=true]")
		s.blocks.SetEntityData(s.level, at, parsed(t, `{Book:{id:"minecraft:written_book",count:1}}`))
		if got, want := on(), s.text(s.made("written_book", name, 1)); got != want {
			t.Errorf("a command puts %s on the lectern, want %s", got, want)
		}
	}, fill)
}

// A plugin or a command that sets the page of a book opens it there, also when the book is filled in only now.
func TestFilledBooksKeepTheirPage(t *testing.T) {
	var goods *Goods
	eachShop(t, func(t *testing.T, s *shop) {
		goods = s.goods
		s.put(at, "lectern[has_book=true]")
		const book = `Book:{id:"minecraft:written_book",count:1,components:{"minecraft:written_book_content":{title:"T",author:"A",pages:["a","b","c"]}}}`
		s.blocks.SetEntityData(s.level, at, parsed(t, `{`+book+`,Page:2}`))
		lectern := LecternIn(s.blocks.Machine(s.level, at))
		if said := s.text(lectern.Slots.Get(0)); lectern.Page() != 2 || !strings.Contains(said, "resolved") {
			t.Errorf("page %d of %s is open", lectern.Page(), said)
		}
	}, func(e *blocks.Env) {
		e.Books = func(_ blocks.Place, book item.Stack) item.Stack {
			content, _ := goods.Items.Get(book, goods.Items.Types.WrittenBookContent)
			return goods.Items.With(book, goods.Items.Types.WrittenBookContent, content.(*nbt.Compound).Clone().Put("resolved", int8(1)))
		}
	})
}

func (s *shop) opened() bool {
	return slices.ContainsFunc(s.hall.heard, func(m out.Message) bool { _, ok := m.(*out.OpenSign); return ok })
}

// refuses reports whether the player has read above its hotbar that a sign may do nothing.
func (s *shop) refuses() bool {
	return slices.ContainsFunc(s.hall.heard, func(m out.Message) bool {
		chat, ok := m.(*out.SystemChat)
		return ok && chat.ActionBar && strings.Contains(nbt.Format(chat.Text.Value), "sign.click_actions_disabled")
	})
}

// TestLootedBoxesStayLooted: where containers get new loot, the item of one that was looted must not be full again wherever it is put down.
func TestLootedBoxesStayLooted(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		const loot = `"minecraft:container_loot":{loot_table:"minecraft:chests/igloo_chest",seed:5L}`
		s.lay(s.made("red_shulker_box", loot, 1))
		table := s.goods.Items.ID(componentTypes, "minecraft:container_loot")
		if got := s.goods.Pick(s.blocks, s.level, at, true); !s.goods.Items.Has(got, table) {
			t.Error("a box that nobody has opened loses its loot")
		}
		saved := s.blocks.EntityData(s.level, at)
		saved.Put("Items", nbt.NewList(nbt.CompoundKind)).Put("Paper.LootableData", nbt.NewCompound().Put("lastFill", int64(1)).Put("nextRefill", int64(1<<60)).Put("numRefills", int32(1)))
		s.blocks.SetEntityData(s.level, at, saved)
		if d := s.entity(at).Data.(*blocks.Storage); d.Unrolled() {
			t.Fatal("the box waits for its first look")
		}
		if got := s.goods.Pick(s.blocks, s.level, at, true); s.goods.Items.Has(got, table) {
			t.Errorf("a looted box is %s", s.text(got))
		}
	})
}

// swindler is a plugin that exchanges what is in the hand while it is placed.
type swindler struct {
	blocks.Listener
	swap func()
}

func (x swindler) Placing(p blocks.Player, at blocks.Place, old registry.State, more []blocks.Change, against geom.BlockPos, off bool) bool {
	x.swap()
	return x.Listener.Placing(p, at, old, more, against, off)
}

// TestTheBoxThatIsTakenIsPlaced: the full box is in another slot by then, and must not be on the ground as well.
func TestTheBoxThatIsTakenIsPlaced(t *testing.T) {
	var swap func()
	eachShop(t, func(t *testing.T, s *shop) {
		full := s.made("red_shulker_box", `"minecraft:container":[{slot:0,item:{id:"minecraft:book",count:1}}]`, 1)
		s.put(at, "air")
		s.me.SetHeld(false, full)
		swap = func() {
			s.own.Set(20, full)
			s.me.SetHeld(false, s.made("red_shulker_box", "", 1))
		}
		s.click(block.Next(at, geom.Down))
		if !s.me.Held(false).Empty() || s.entity(at) == nil {
			t.Fatalf("the hand has %+v", s.me.Held(false))
		}
		if got := s.stored(at); len(got) != 0 {
			t.Errorf("the box in the world has %v, and that in the inventory as well", got)
		}
	}, func(e *blocks.Env) { e.Listener = swindler{e.Listener, func() { swap() }} })
}

// miser is a plugin that lets nothing fall out of what breaks.
type miser struct{ blocks.Listener }

func (x miser) Breaking(p blocks.Player, b *blocks.Break) bool {
	b.Drops = false
	return x.Listener.Breaking(p, b)
}

func TestNothingFallsOutOfAnyContainer(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for name, content := range map[string]string{"chest": "diamond", "jukebox": "music_disc_13", "lectern": "written_book", "barrel": "diamond"} {
			s.put(at, name)
			s.fill(at, 0, content, 1)
			s.ticks(2)
			s.dig(at)
			if now, _ := s.world.Get(at); now != block.Air {
				t.Fatalf("the %s is still there", name)
			}
			if got := s.lying(); len(got) != 0 {
				t.Errorf("out of a %s come %v", name, got)
			}
		}
	}, func(e *blocks.Env) { e.Listener = miser{e.Listener} })
}
