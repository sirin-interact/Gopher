package cmds

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

type itemCondition struct{ component, wants, fits string }

const (
	refused = "refused"
	fitsAll = "everything"
)

var predicateItems = map[string]string{
	"worn":     `diamond_sword[damage=5]`,
	"sword":    `diamond_sword`,
	"stick":    `stick`,
	"solid":    `diamond_sword[unbreakable={},damage=7]`,
	"odd":      `stick[damage=3]`,
	"sharp":    `diamond_sword[enchantments={sharpness:3,unbreaking:1}]`,
	"book":     `enchanted_book[stored_enchantments={sharpness:5,mending:1}]`,
	"swift":    `potion[potion_contents={potion:"swiftness"}]`,
	"mixed":    `potion[potion_contents={potion:"strong_healing",custom_effects:[{id:"speed",duration:100,amplifier:2,ambient:1b,show_particles:0b},{id:"slowness",duration:-1}],custom_color:5}]`,
	"potion":   `potion`,
	"box":      `shulker_box[container=[{slot:0,item:{id:"stone",count:5}},{slot:3,item:{id:"dirt",count:1}},{slot:5,item:{id:"stone",count:64}}]]`,
	"empty":    `shulker_box`,
	"bundle":   `bundle[bundle_contents=[{id:"stone",count:5},{id:"diamond_sword",count:1,components:{damage:3}}]]`,
	"star":     `firework_star[firework_explosion={shape:"star",colors:[I;1],has_trail:1b}]`,
	"rocket":   `firework_rocket[fireworks={flight_duration:2,explosions:[{shape:"star",has_trail:1b},{shape:"burst",has_twinkle:1b},{shape:"star"}]}]`,
	"plain":    `firework_rocket`,
	"draft":    `writable_book[writable_book_content={pages:["a","b",{raw:"c",filtered:"d"}]}]`,
	"novel":    `written_book[written_book_content={title:"T",author:"A",generation:2,pages:["x",{text:"y",color:"red"},[{text:"z"},"w"]],resolved:1b}]`,
	"censored": `written_book[written_book_content={title:{raw:"T",filtered:"U"},author:"B",pages:[{raw:"x",filtered:"q"}]}]`,
	"charm":    `stick[attribute_modifiers=[{type:"attack_damage",id:"a:b",amount:2.5,operation:"add_value",slot:"mainhand"},{type:"armor",id:"a:c",amount:-1,operation:"add_multiplied_base"}]]`,
	"gold":     `diamond_chestplate[trim={material:"gold",pattern:"coast"}]`,
	"cat":      `music_disc_cat`,
	"data":     `stick[custom_data={a:1,b:{c:"x"},l:[1,2,3],m:[{a:1,b:2},{a:2}],e:[],f:1.5d}]`,
	"desert":   `villager_spawn_egg[villager/variant="desert"]`,
	"cold":     `cow_spawn_egg[cow/variant="cold"]`,
}

// itemConditions and those below are what the official servers answered about these items, all versions the same.
var itemConditions = []itemCondition{
	{"damage", `{}`, "gold odd sharp solid sword worn"},
	{"damage", `{damage:5.7d}`, "worn"},
	{"damage", `{damage:{min:3,max:7}}`, "odd solid worn"},
	{"damage", `{damage:{min:5.5,max:6.5}}`, "worn"},
	{"damage", `{damage:{min:7,max:3}}`, "refused"},
	{"damage", `{damage:{min:"x"}}`, "refused"},
	{"damage", `{damage:[1]}`, "refused"},
	{"damage", `{durability:{min:1}}`, "gold sharp solid sword worn"},
	{"damage", `{durability:-3}`, "odd"},
	{"damage", `{foo:1}`, "gold odd sharp solid sword worn"},
	{"damage", `5`, "refused"},
	{"enchantments", `[]`, "everything"},
	{"enchantments", `{}`, "refused"},
	{"enchantments", `[{}]`, "sharp"},
	{"enchantments", `[{enchantments:"minecraft:sharpness",levels:{min:3}}]`, "sharp"},
	{"enchantments", `[{enchantments:["sharpness","smite"],levels:2}]`, ""},
	{"enchantments", `[{enchantments:"#in_enchanting_table"}]`, "sharp"},
	{"enchantments", `[{enchantments:["#curse"]}]`, "refused"},
	{"enchantments", `[{enchantments:[]}]`, ""},
	{"enchantments", `[{enchantments:"sharpness"},{enchantments:"unbreaking"}]`, "sharp"},
	{"enchantments", `[{enchantments:"sharpness"},{enchantments:"mending"}]`, ""},
	{"enchantments", `[{enchantments:"nothing"}]`, "refused"},
	{"enchantments", `[{enchantments:5}]`, "refused"},
	{"enchantments", `[1]`, "refused"},
	{"stored_enchantments", `[]`, "book"},
	{"stored_enchantments", `[{enchantments:"sharpness",levels:{min:5}},{enchantments:"mending"}]`, "book"},
	{"trim", `{}`, "gold"},
	{"trim", `{material:"minecraft:gold",pattern:"coast"}`, "gold"},
	{"trim", `{material:"gold",pattern:"rib"}`, ""},
	{"trim", `{material:["gold","redstone"]}`, "gold"},
	{"trim", `{pattern:[]}`, ""},
	{"trim", `{material:"nothing"}`, "refused"},
	{"trim", `"gold"`, "refused"},
	{"jukebox_playable", `{}`, "cat"},
	{"jukebox_playable", `{song:["cat","13"]}`, "cat"},
	{"jukebox_playable", `"cat"`, "refused"},
	{"custom_data", `{}`, "everything"},
	{"custom_data", `"{}"`, "everything"},
	{"custom_data", `{a:1}`, "data"},
	{"custom_data", `{a:1b}`, ""},
	{"custom_data", `"{b:{c:'x'}}"`, "data"},
	{"custom_data", `{l:[3,1]}`, "data"},
	{"custom_data", `{l:[I;1,2,3]}`, ""},
	{"custom_data", `{l:[]}`, ""},
	{"custom_data", `"x"`, "refused"},
	{"custom_data", `"{a:"`, "refused"},
	{"custom_data", `[]`, "refused"},
	{"container", `{}`, "box empty"},
	{"container", `{items:{size:3}}`, "box"},
	{"container", `{items:{size:0}}`, "empty"},
	{"container", `{items:{contains:[{items:"stone",count:{min:6,max:7}}]}}`, ""},
	{"container", `{items:{contains:[{items:["stone","dirt"]}]}}`, "box"},
	{"container", `{items:{contains:{items:"stone"}}}`, "refused"},
	{"container", `{items:{contains:["stone"]}}`, "refused"},
	{"container", `{items:{count:[{test:{items:"stone"},count:2}]}}`, "box"},
	{"container", `{items:{count:[{test:{items:"stone"},count:{max:1}}]}}`, "empty"},
	{"container", `{items:{count:[{test:{items:"stone"}}]}}`, "refused"},
	{"container", `{items:{count:[{count:2}]}}`, "refused"},
	{"container", `{items:[]}`, "refused"},
	{"container", `[]`, "refused"},
	{"bundle_contents", `{}`, "bundle"},
	{"bundle_contents", `{items:{contains:[{items:"diamond_sword",predicates:{damage:{damage:3}}}]}}`, "bundle"},
	{"bundle_contents", `{items:{contains:[{items:"diamond_sword",components:{damage:4}}]}}`, ""},
	{"bundle_contents", `{items:{contains:[{components:{max_stack_size:1}}]}}`, "bundle"},
	{"bundle_contents", `{items:{contains:[{components:{"!damage":{}}}]}}`, "refused"},
	{"bundle_contents", `{items:{contains:[{predicates:{max_damage:{}}}]}}`, "bundle"},
	{"bundle_contents", `{items:{contains:[{predicates:{max_damage:5}}]}}`, "refused"},
	{"bundle_contents", `{items:{contains:[{predicates:{nothing:{}}}]}}`, "refused"},
	{"firework_explosion", `{}`, "star"},
	{"firework_explosion", `{has_trail:false}`, ""},
	{"firework_explosion", `{shape:"nothing"}`, "refused"},
	{"firework_explosion", `{has_trail:"x"}`, "refused"},
	{"fireworks", `{}`, "plain rocket"},
	{"fireworks", `{flight_duration:{min:1,max:1}}`, "plain"},
	{"fireworks", `{explosions:{size:0}}`, "plain"},
	{"fireworks", `{explosions:{contains:[{shape:"star"},{shape:"burst",has_twinkle:1b}]}}`, "rocket"},
	{"fireworks", `{explosions:{contains:[{has_trail:1b,has_twinkle:1b}]}}`, ""},
	{"fireworks", `{explosions:5}`, "refused"},
	{"attribute_modifiers", `{modifiers:{contains:[{}]}}`, "charm gold sharp solid sword worn"},
	{"attribute_modifiers", `{modifiers:{contains:[{attribute:"attack_damage"}]}}`, "charm sharp solid sword worn"},
	{"attribute_modifiers", `{modifiers:{contains:[{attribute:"nothing"}]}}`, "refused"},
	{"attribute_modifiers", `{modifiers:{contains:[{id:"base_attack_damage"}]}}`, "sharp solid sword worn"},
	{"attribute_modifiers", `{modifiers:{contains:[{id:"A B"}]}}`, "refused"},
	{"attribute_modifiers", `{modifiers:{contains:[{amount:{min:-2,max:0}}]}}`, "charm"},
	{"attribute_modifiers", `{modifiers:{contains:[{operation:"add"}]}}`, "refused"},
	{"attribute_modifiers", `{modifiers:{contains:[{slot:"any"}]}}`, "charm"},
	{"attribute_modifiers", `{modifiers:{contains:[{slot:"chest"}]}}`, "gold"},
	{"attribute_modifiers", `{modifiers:{contains:[{slot:"nothing"}]}}`, "refused"},
	{"attribute_modifiers", `{modifiers:{count:[{test:{operation:"add_value"},count:2}]}}`, "gold sharp solid sword worn"},
	{"writable_book_content", `{pages:{size:3}}`, "draft"},
	{"writable_book_content", `{pages:{contains:["a","c"]}}`, "draft"},
	{"writable_book_content", `{pages:{contains:["d"]}}`, ""},
	{"writable_book_content", `{pages:{contains:[{raw:"a"}]}}`, "refused"},
	{"writable_book_content", `{pages:"a"}`, "refused"},
	{"written_book_content", `{}`, "censored novel"},
	{"written_book_content", `{title:"U"}`, ""},
	{"written_book_content", `{author:5}`, "refused"},
	{"written_book_content", `{generation:{max:1}}`, "censored"},
	{"written_book_content", `{resolved:true}`, "novel"},
	{"written_book_content", `{resolved:0b}`, "censored"},
	{"written_book_content", `{resolved:"x"}`, "refused"},
	{"written_book_content", `{pages:{contains:[{text:"x"}]}}`, "censored novel"},
	{"written_book_content", `{pages:{contains:["q"]}}`, ""},
	{"written_book_content", `{pages:{contains:[{text:"y",color:"#FF5555"}]}}`, "novel"},
	{"written_book_content", `{pages:{contains:["y"]}}`, ""},
	{"written_book_content", `{pages:{contains:[["z","w"]]}}`, "novel"},
	{"written_book_content", `{pages:{contains:[{text:"z",extra:["w"]}]}}`, "novel"},
	{"written_book_content", `{pages:{contains:[{text:"x",bold:false}]}}`, ""},
	{"written_book_content", `{pages:{contains:[{foo:1}]}}`, "refused"},
	{"written_book_content", `{pages:{contains:[5]}}`, "refused"},
	{"cow/variant", `{}`, "cold"},
	{"cow/variant", `"cold"`, "refused"},
	{"max_stack_size", `{a:1}`, "everything"},
	{"max_stack_size", `1`, "refused"},
	{"unbreakable", `{}`, "solid"},
	{"nothing", `{}`, "refused"},
}

// Up to 26.2 the condition about a potion is its name. Up to 1.21.11 there is none about the types of villagers.
var namedPotions = []itemCondition{
	{"potion_contents", `["swiftness","strong_healing"]`, "mixed swift"},
	{"potion_contents", `[]`, ""},
	{"potion_contents", `"nothing"`, "refused"},
	{"potion_contents", `{}`, "refused"},
	{"potion_contents", `{potions:"swiftness"}`, "refused"},
}

var potionObjects = []itemCondition{
	{"potion_contents", `"swiftness"`, "refused"},
	{"potion_contents", `{}`, "mixed potion swift"},
	{"potion_contents", `{potions:["swiftness","long_poison"]}`, "swift"},
	{"potion_contents", `{potions:[]}`, ""},
	{"potion_contents", `{effects:{size:{min:2}}}`, "mixed"},
	{"potion_contents", `{effects:{contains:[{speed:{},slowness:{}}]}}`, "mixed swift"},
	{"potion_contents", `{effects:{contains:[{speed:{amplifier:0}}]}}`, "swift"},
	{"potion_contents", `{effects:{count:[{test:{speed:{}},count:0}]}}`, "potion"},
	{"potion_contents", `{effects:{contains:[{speed:5}]}}`, "refused"},
}

func TestItemConditions(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, _ *Commands) {
		env := g.withLedger()
		env.Components = catalogComponents{g.items}
		c := New(env)
		var names []string
		for name := range predicateItems {
			names = append(names, name)
		}
		slices.Sort(names)
		run := func(line string) int {
			g.console = nil
			n, _ := c.Run(c.ConsoleSource(true), line)
			return n
		}
		run("setblock 4 4 4 chest")
		for i, name := range names {
			if run("item replace block 4 4 4 container."+strconv.Itoa(i)+" with "+predicateItems[name]) != 1 {
				t.Fatal(name, g.console)
			}
		}
		rows, protocol := slices.Clone(itemConditions), g.data.Version.Protocol
		if protocol < changedRecipes {
			rows = append(rows, namedPotions...)
		} else {
			rows = append(rows, potionObjects...)
		}
		if protocol < protocol26_1 {
			rows = append(rows, itemCondition{"villager/variant", `{}`, "desert"}, itemCondition{"villager/variant", `"desert"`, refused})
		} else {
			rows = append(rows, itemCondition{"villager/variant", `{}`, refused}, itemCondition{"villager/variant", `["desert","plains"]`, "desert"}, itemCondition{"villager/variant", `"plains"`, ""})
		}
		for _, x := range rows {
			var fits []string
			line := "execute if items block 4 4 4 container.* *[" + x.component + "~" + x.wants + "]"
			run(line)
			said := strings.Join(g.console, " ")
			if wrong := strings.Contains(said, "arguments.item."); wrong || x.fits == refused {
				if !wrong || x.fits != refused {
					t.Errorf("%s~%s: %s, want %s", x.component, x.wants, said, x.fits)
				}
				continue
			}
			for i, name := range names {
				if run(strings.Replace(line, ".*", "."+strconv.Itoa(i), 1)) > 0 {
					fits = append(fits, name)
				}
			}
			got := strings.Join(fits, " ")
			if len(fits) == len(names) {
				got = fitsAll
			}
			if got != x.fits {
				t.Errorf("%s~%s fits %q, want %q", x.component, x.wants, got, x.fits)
			}
		}
	})
}

// A condition that asks for no component is met by every block, but no NBT at all is still NBT that has to be there.
func TestEmptyConditions(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		c.Run(c.ConsoleSource(true), "setblock 4 4 4 stone")
		for _, inside := range []string{"components:{}", "predicates:{}"} {
			line := `execute positioned 4 4 4 if predicate {condition:"location_check",type:"location_check",predicate:{block:{` + inside + `}}}`
			if n, ok := c.Run(c.ConsoleSource(true), line); !ok || n != 1 {
				t.Errorf("%s: %q", inside, g.console)
			}
		}
		if n, _ := c.Run(c.ConsoleSource(true), `execute positioned 4 4 4 if predicate {condition:"location_check",type:"location_check",predicate:{block:{nbt:{}}}}`); n != 0 {
			t.Error("stone has data")
		}
	})
}

// Long conditions about long components count as work, also when they are inside of each other.
func TestWorkOfConditions(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, _ *Commands) {
		env := g.withLedger()
		env.Components = catalogComponents{g.items}
		c := New(env)
		inside := func(count int, tests string) string {
			return "container~{items:{contains:[" + strings.Repeat(tests, count) + "]}}"
		}
		stone := `{slot:1,item:{id:"stone"}},`
		full := "stone[container=[" + strings.Repeat(stone, 27) + "]]"
		boxes := "stone[container=[" + strings.Repeat(`{slot:1,item:{id:"stone",components:{container:[`+strings.Repeat(stone, 27)+"]}}},", 27) + "]]"
		for _, x := range []struct {
			with, wants string
			least       int
		}{
			{boxes, "container~{}", 27 * 27}, {full, inside(1000, "{},"), 1000 * 27}, {boxes, inside(100, "{predicates:{container:{items:{contains:[{}]}}}},"), 100 * 27 * 27},
			{"stone[custom_data={l:[" + strings.Repeat("1,", 100) + "]}]", `custom_data~"{l:[` + strings.Repeat("1,", 100) + `]}"`, 100 * 100},
			{"writable_book[writable_book_content={pages:[" + strings.Repeat(`"x",`, 100) + "]}]", "writable_book_content~{pages:{contains:[" + strings.Repeat(`"x",`, 100) + "]}}", 100 * 100},
		} {
			g.console = nil
			c.Run(c.ConsoleSource(true), "setblock 4 4 4 air")
			c.Run(c.ConsoleSource(true), "setblock 4 4 4 chest")
			if n, _ := c.Run(c.ConsoleSource(true), "item replace block 4 4 4 container.0 with "+x.with); n != 1 {
				t.Fatalf("%.60s: %.200q", x.with, g.console)
			}
			src := c.ConsoleSource(true)
			end := c.begin(src)
			n, _ := c.Run(src, "execute if items block 4 4 4 container.0 *["+x.wants+"]")
			effort := usualEffort - c.effort
			end()
			if n != 1 || effort < x.least/reachedPerWork {
				t.Errorf("%.60s of %.60s: %d is %d work, want %d, says %.200q", x.wants, x.with, n, effort, x.least/reachedPerWork, g.console)
			}
		}
	})
}

// A function loads with all conditions that the version knows, also when many are read side by side.
func TestFunctionsWithConditions(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, _ *Commands) {
		rows := slices.Clone(itemConditions)
		if g.data.Version.Protocol < changedRecipes {
			rows = append(rows, namedPotions...)
		} else {
			rows = append(rows, potionObjects...)
		}
		files, want := map[string]string{}, map[string]bool{}
		for i := range 4 * len(rows) {
			x := rows[i%len(rows)]
			name := "conditions/" + strconv.Itoa(i)
			files["data/test/function/"+name+".mcfunction"] = "execute if items block 4 4 4 container.* *[" + x.component + "~" + x.wants + "]\n"
			want["test:"+name] = x.fits != refused
		}
		g.install(files)
		c := New(g.withLedger())
		for name, there := range want {
			if _, ok := c.library.functions[key.Key(name)]; ok != there {
				t.Errorf("%s: %v, want %v", files["data/test/function/"+strings.TrimPrefix(name, "test:")+".mcfunction"], ok, there)
			}
		}
	})
}
