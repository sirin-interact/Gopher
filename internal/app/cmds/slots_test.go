package cmds

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestPockets(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src := c.ConsoleSource(false)
	at := geom.BlockPos{X: 1, Y: 2, Z: 3}
	_, err := c.blockPocket(src, at, "target")
	fails(t, "air", err, "commands.item.target.not_a_container")
	c.Run(src, "setblock 1 2 3 chest")
	chest, err := c.blockPocket(src, at, "source")
	if err != nil {
		t.Fatal(err)
	}
	alice := g.join("Alice", 0, 0, 0, 0)
	stone := item.Stack{Item: 1, Count: 5}
	for _, x := range []struct {
		name  string
		p     loot.Pocket
		slots map[int]bool
	}{
		{"chest", chest, map[int]bool{-1: false, 0: true, 26: true, 27: false, command.SlotMainHand: false}},
		{"player", c.entityPocket(alice.body), map[int]bool{-1: false, 0: true, 35: true, 36: false, command.SlotOffHand: true, command.SlotHead: true, 41: false, 42: false, command.SlotEnder + 26: true, command.SlotHorse + 3: true, command.SlotHorse + 4: false}},
		{"cow", c.entityPocket(g.spawn(0, 0, 0, 0, 0)), map[int]bool{0: false, command.SlotMainHand: true, command.SlotFeet: true, command.SlotEnder: false}},
		{"lightning", c.entityPocket(g.spawn(5, 0, 0, 0, 0)), map[int]bool{0: false, command.SlotMainHand: false}},
	} {
		for n, want := range x.slots {
			equal(t, x.name+" takes it", x.p.Set(n, stone), want)
			s, ok := x.p.Get(n)
			equal(t, x.name+" has the slot", ok, want)
			equal(t, x.name+" has it", s == stone, want)
		}
	}
	for _, n := range []int{command.SlotBody, command.SlotSaddle} {
		p := c.entityPocket(alice.body)
		_, ok := p.Get(n)
		equal(t, "player equipment slot", ok, true)
		equal(t, "refuses stone", p.Set(n, stone), false)
		equal(t, "accepts an empty stack", p.Set(n, item.Stack{}), true)
	}
	equal(t, "in the hand", alice.bag.Get(0), stone)
	g.refuse = true
	equal(t, "refused", c.entityPocket(alice.body).Set(0, item.Stack{}), false)
	equal(t, "still there", alice.bag.Get(0), stone)
}

func TestItemThatNobodyTakes(t *testing.T) {
	g := newGame()
	g.spawn(0, 0, 0, 0, 0)
	c := New(g.env())
	g.says(t, c, "item replace entity @e hotbar.3 with stone", "commands.item.target.no_such_slot(hotbar.3)")
	g.refuse = true
	g.says(t, c, "item replace entity @e weapon with stone 3", "commands.item.target.failed.known_item(3 minecraft:stone)")
	g.says(t, c, "item replace entity @e weapon from entity @e[type=cow] weapon", "commands.item.target.failed")
}

// Before 26.3 answers have the numbers of slots, and all but 26.3 change empty slots.
func TestSlotsThatAreNotThere(t *testing.T) {
	const modify = "item modify block 4 4 4 container.0 {%s:set_count,count:2}"
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		protocol := g.data.Version.Protocol
		g.spawn(0, 0, 0, 0, 0)
		c.Run(c.ConsoleSource(true), "setblock 4 4 4 chest")
		for name, number := range map[string]string{"container.30": "30", "horse.0": "500", "saddle": "106"} {
			if protocol >= changedRecipes {
				number = name
			}
			g.console = nil
			c.Run(c.ConsoleSource(false), "item replace block 4 4 4 "+name+" with stone")
			c.Run(c.ConsoleSource(false), "item replace block 4 4 4 container.0 from entity @e[limit=1] "+name)
			for i, key := range []string{"target", "source"} {
				equal(t, name, g.console[i], c.env.Lang.Plain(command.Translate("commands.item."+key+".no_such_slot", number)))
			}
		}
		if protocol >= changedRecipes {
			g.install(map[string]string{"data/test/slot_source/none.json": `{"type":"slot_range","slots":"horse.*"}`})
			for _, name := range []string{"test:none", `"test:none"`, `["test:none"]`, `{type:empty}`} {
				said := func(role string) string {
					if name == "test:none" {
						return c.env.Lang.Plain(command.Translate("commands.item."+role+".no_such_slot", name))
					}
					return c.env.Lang.Plain(command.Translate("commands.item." + role + ".no_such_slot.unnamed"))
				}
				g.says(t, c, "item replace block 4 4 4 "+name+" with stone", said("target"))
				g.says(t, c, "item replace block 4 4 4 container.0 from entity @e[limit=1] "+name, said("source"))
				g.says(t, c, "item modify block 4 4 4 "+name+" {type:set_count,count:2}", said("target"))
			}
		}
		kind := "function"
		if protocol >= protocol26_4 {
			kind = "type"
		}
		n, _ := c.Run(c.ConsoleSource(false), fmt.Sprintf(modify, kind))
		equal(t, "an empty slot changes", n == 1, protocol < changedRecipes || protocol >= protocol26_4)
	})
}

// Whole numbers of lines lose their fractions.
func TestFractionsOfLimits(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		if g.data.Version.Protocol < changedRecipes {
			t.Skip("slots have only names")
		}
		c.Run(c.ConsoleSource(true), "setblock 4 4 4 chest")
		c.Run(c.ConsoleSource(true), "item fill block 4 4 4 container.* with stone")
		few := "want at least 1"
		for limit, want := range map[string]string{"1": ": 1", "1.5": ": 1", "2.9": ": 2", "3e9": ": 27", "2.5f": ": 2", "0.9": few, "-1.5": few} {
			g.console = nil
			c.Run(c.ConsoleSource(true), `execute if slots block 4 4 4 {type:limit_slots,limit:`+limit+`,slot_source:{type:slot_range,slots:"container.*"}}`)
			if got := strings.Join(g.console, " "); !strings.HasSuffix(got, want) && !strings.Contains(got, want+" ") {
				t.Errorf("limit %s: %q, want %q", limit, got, want)
			}
		}
	})
}

// catalogComponents are the components of the real items.
type catalogComponents struct{ *item.Catalog }

func (c catalogComponents) Check(id registry.ID, v any) (any, error) {
	p, err := c.DecodePatch(nbt.NewCompound().Put(string(c.Name("minecraft:data_component_type", id)), v))
	if err != nil {
		return nil, err
	}
	return p.Set[0].Data, nil
}

// What an item has anyway leaves no trace, but for the sounds of horns in 1.21.11.
func TestUsualComponents(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, _ *Commands) {
		env := g.withLedger()
		env.Components = catalogComponents{g.items}
		c := New(env)
		c.Run(c.ConsoleSource(true), "setblock 4 4 4 chest")
		for with, want := range map[string]bool{
			"stone[max_stack_size=64]": false, "stone[max_stack_size=63]": true, "stone[!damage]": false, "stone[!max_stack_size]": true, "diamond_sword[damage=0,max_stack_size=1]": false,
			`goat_horn[instrument="ponder_goat_horn"]`: g.data.Version.Protocol < 775, `goat_horn[instrument="sing_goat_horn"]`: true, "goat_horn[!instrument]": true,
		} {
			g.console = nil
			if n, _ := c.Run(c.ConsoleSource(true), "item replace block 4 4 4 container.0 with "+with); n != 1 {
				t.Errorf("%s: %q", with, g.console)
			}
			equal(t, with+" differs from usual ones", g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4}).Get(0).Patch != nil, want)
		}
	})
}

// Boxes in boxes are paid for before they are there. The last of these lines would fill 16,777,216 slots. What did not fit into the budget
// is not half done.
func TestLimitOfNestedSlots(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		if g.data.Version.Protocol < changedRecipes {
			t.Skip("slots have only names")
		}
		inside := func(from string) string { return `{type:contents,component:"container",slot_source:` + from + `}` }
		first := `{type:slot_range,slots:"container.0"}`
		run := func(line string) int {
			g.console = nil
			n, _ := c.Run(c.ConsoleSource(true), line)
			return n
		}
		run("setblock 4 4 4 chest")
		equal(t, "a box", run("item replace block 4 4 4 container.0 with shulker_box"), 1)
		equal(t, "boxes in it", run("item fill block 4 4 4 "+inside(first)+" with shulker_box"), 256)
		equal(t, "boxes in those", run("item fill block 4 4 4 "+inside(inside(first))+" with shulker_box"), 1<<16)
		before := g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4}).Get(0)
		var was, is runtime.MemStats
		runtime.ReadMemStats(&was)
		equal(t, "too many boxes", run("item fill block 4 4 4 "+inside(inside(inside(first)))+" with shulker_box"), 0)
		runtime.ReadMemStats(&is)
		equal(t, "says", fmt.Sprint(g.console), "["+tooLarge+"]")
		if made := (is.TotalAlloc - was.TotalAlloc) >> 20; made > 2048 {
			t.Errorf("it took %d MB", made)
		}
		equal(t, "the box is as before", item.Equal(g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4}).Get(0), before), true)
		equal(t, "slots in the boxes", run("execute if slots block 4 4 4 "+inside(inside(first))), 1<<16)

		// With less work left than a line needs nothing happens, and whoever only looks pays, too.
		src := c.ConsoleSource(true)
		for _, line := range []string{"item fill block 4 4 4 " + inside(inside(first)) + " with stone", "item fill block 4 4 4 container.1 from block 4 4 4 " + inside(inside(first)),
			"execute if slots block 4 4 4 " + inside(inside(first)), "execute if items block 4 4 4 " + inside(inside(first)) + " *"} {
			box := g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})
			if box.Set(0, before); run(line) == 0 {
				t.Fatalf("%s says %q", line, g.console)
			}
			needs := usualEffort - c.effort
			box.Set(0, before)
			box.Set(1, item.Stack{})
			end := c.begin(src)
			c.effort = needs * 9 / 10
			n := run(line)
			end()
			if n != 0 || needs < 1<<12 || !strings.Contains(fmt.Sprint(g.console), "led to too much") {
				t.Errorf("%s needs %d. With less it gives %d and says %q", line, needs, n, g.console)
			}
			equal(t, line+" leaves the box", item.Equal(box.Get(0), before), true)
			equal(t, line+" leaves the slot beside it", box.Get(1).Empty(), true)
		}
	})
}

// What many sources take grows with their number, not with its square.
func TestManySources(t *testing.T) {
	g, c := stageGame()
	g.join("Alice", 0, 0, 0, 4)
	const cows = 5000
	for range cows {
		g.spawn(0, 0, 0, 0, 0)
	}
	for _, line := range []string{
		"item fill entity Alice hotbar.* from entity @e[type=cow] weapon.mainhand", "item fill entity Alice hotbar.* from entity @e[type=cow] weapon.mainhand {type:set_count,count:1}",
		"item fill entity Alice hotbar.* from entity @e[type=cow] weapon.* {type:set_count,count:1}", "item override entity Alice hotbar.* from entity @e[type=cow] container.*",
	} {
		g.console = nil
		if n, _ := c.Run(c.ConsoleSource(true), line); n != 9 {
			t.Errorf("%s gives %d: %q", line, n, g.console)
		}
	}
}

const (
	bundled = `{type:contents,component:"bundle_contents",slot_source:{type:slot_range,slots:"container.0"}}`
	boxed   = `{type:contents,component:"container",slot_source:{type:slot_range,slots:"container.3"}}`
)

func filtered(items, from string) string {
	return `{type:filtered,item_filter:{items:` + items + `},slot_source:` + from + `}`
}

func limited(n int, from string) string {
	return fmt.Sprintf(`{type:limit_slots,limit:%d,slot_source:%s}`, n, from)
}

// What the official servers did with a bundle of 2 stone and 5 dirt, 3 apples, a box with a stone and 2 apples, and 7 dirt. The
// other chest has 3 emeralds, a box, 64 diamonds, nothing and a gold ingot.
func TestSlotSources(t *testing.T) {
	const (
		all  = `{type:slot_range,slots:"container.*"}`
		same = `[` + bundled + `,` + bundled + `]`
	)
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		if g.data.Version.Protocol < changedRecipes {
			t.Skip("slots have only names")
		}
		g.install(map[string]string{
			"data/test/slot_source/all.json": `{"type":"slot_range","slots":"container.*"}`, "data/test/slot_source/bundle.json": `{"type":"slot_range","slots":"container.0"}`,
			"data/test/slot_source/hand.json": `{"type":"slot_range","source":"this","slots":"weapon.mainhand"}`,
			"data/test/loot_table/all.json":   `{"pools":[{"rolls":1,"entries":[{"type":"slots","slot_source":"test:all"}]}]}`,
		})
		g.join("Alice", 0, 0, 0, 0)
		newest := g.data.Version.Protocol >= protocol26_4
		either := func(before, now int) int {
			if newest {
				return now
			}
			return before
		}
		for _, x := range []struct {
			line  string
			want  int
			where string // of the slot that is shown
			after string
		}{
			{"execute if slots block 4 4 4 container.*", 27, "", ""}, {"execute if slots block 4 4 4 " + all, 27, "", ""}, {"execute if slots block 4 4 4 test:all", 27, "", ""},
			{"execute if slots block 4 4 4 " + bundled, 2, "", ""}, {"execute if slots block 4 4 4 " + boxed, 5, "", ""}, {"execute if slots block 4 4 4 " + same, 4, "", ""},
			{`execute if slots block 4 4 4 "test:all"`, 27, "", ""}, {`execute if slots block 4 4 4 ["test:all","test:bundle"]`, 28, "", ""}, {`execute if slots block 4 4 4 {type:group,terms:["test:all"]}`, 27, "", ""},
			{"execute if slots block 4 4 4 " + limited(3, `"test:all"`), 3, "", ""}, {"execute if slots block 4 4 4 " + filtered(`"dirt"`, `"test:all"`), 1, "", ""},
			{`execute if slots block 4 4 4 {type:contents,component:"bundle_contents",slot_source:"test:bundle"}`, 2, "", ""}, {`execute if slots block 4 4 4 ["test:nothing"]`, 0, "", ""},
			{"execute if slots block 4 4 4 test:hand", 0, "", ""}, {"execute as Alice if slots block 4 4 4 test:hand", 1, "", ""},
			{`execute if slots block 4 4 4 {type:filtered,item_filter:{},slot_source:` + all + `}`, 27, "", ""},
			{"execute if slots block 4 4 4 " + filtered(`"dirt"`, "["+all+","+bundled+"]"), 2, "", ""}, {"execute if items block 4 4 4 [" + all + "," + bundled + "] dirt", 12, "", ""},
			{"execute if items block 4 4 4 " + limited(3, all) + " *", 4, "", ""}, {"execute if slots block 4 4 4 {type:slot_range,source:\"this\",slots:\"container.*\"}", 0, "", ""},

			{"item fill block 4 4 4 " + bundled + " with emerald 3", 21, "0", `[{id:"minecraft:emerald",count:63}]`},
			{"item replace block 4 4 4 " + bundled + " with emerald 3", 1, "0", `[{id:"minecraft:emerald",count:3},{id:"minecraft:dirt",count:5}]`},
			{"item fill block 4 4 4 " + bundled + " with air", 2, "0", ``},
			{"item override block 4 4 4 " + bundled + " from block 6 4 4 container.0", 2, "0", `[{id:"minecraft:emerald",count:3}]`},
			{"item fill block 4 4 4 " + bundled + " from block 6 4 4 container.*", 1, "0", `[{id:"minecraft:emerald",count:3},{id:"minecraft:dirt",count:5}]`},
			{"item fill block 4 4 4 " + bundled + ` from block 6 4 4 [{type:slot_range,slots:"container.0"},{type:slot_range,slots:"container.2"}]`, 2, "0", `[{id:"minecraft:dirt",count:5},{id:"minecraft:emerald",count:6}]`},
			{"item fill block 4 4 4 " + bundled + ` from block 6 4 4 [{type:slot_range,slots:"container.0"},{type:slot_range,slots:"container.4"}]`, 32, "0", `[{id:"minecraft:emerald",count:48},{id:"minecraft:gold_ingot",count:16}]`},
			{"item fill block 4 4 4 " + bundled + ` from block 6 4 4 [{type:slot_range,slots:"container.0"},{type:slot_range,slots:"container.5"}]`, 22, "0", `[{id:"minecraft:emerald",count:63}]`},
			{"item fill block 4 4 4 " + limited(5, bundled) + " with emerald 3", 5, "0", `[{id:"minecraft:emerald",count:15}]`},
			{"item fill block 4 4 4 " + filtered(`"dirt"`, bundled) + " with emerald 3", 1, "0", `[{id:"minecraft:stone",count:2},{id:"minecraft:emerald",count:3}]`},
			{"item fill block 4 4 4 " + same + " with emerald 3", 42, "0", `[{id:"minecraft:emerald",count:63}]`},
			{"item modify block 4 4 4 " + bundled + " {type:set_count,count:1,add:true}", 2, "0", `[{id:"minecraft:stone",count:3},{id:"minecraft:dirt",count:6}]`},
			{"item fill block 4 4 4 " + boxed + " with emerald", 256, "", ""},
			{"item fill block 4 4 4 " + boxed + " with air", 256, "3", ``},
			{"item override block 4 4 4 " + boxed + " from block 6 4 4 container.0", 256, "3", `[{slot:0,item:{id:"minecraft:emerald",count:3}}]`},
			{"item replace block 4 4 4 " + boxed + " with emerald 3", 1, "3", `[{slot:0,item:{id:"minecraft:emerald",count:3}},{slot:4,item:{id:"minecraft:apple",count:2}}]`},
			{"item modify block 4 4 4 " + boxed + " {type:set_count,count:1,add:true}", either(2, 5), "3", `[{slot:0,item:{id:"minecraft:stone",count:2}},{slot:4,item:{id:"minecraft:apple",count:3}}]`},
			{"item modify block 4 4 4 container.* {type:set_count,count:1,add:true}", either(4, 27), "", ""},
			{"item override block 4 4 4 container.* from block 6 4 4 container.40", either(0, 27), "", ""},
			{"item override block 4 4 4 container.* from block 6 4 4 {type:empty}", either(0, 27), "", ""},
		} {
			for _, line := range []string{
				`setblock 4 4 4 air`, `setblock 6 4 4 air`, `setblock 4 4 4 chest`, `setblock 6 4 4 chest`, `item replace block 4 4 4 container.0 with bundle[bundle_contents=[{id:"stone",count:2},{id:"dirt",count:5}]]`, `item replace block 4 4 4 container.2 with apple 3`,
				`item replace block 4 4 4 container.3 with shulker_box[container=[{slot:0,item:{id:"stone"}},{slot:4,item:{id:"apple",count:2}}]]`, `item replace block 4 4 4 container.5 with dirt 7`,
				`item replace block 6 4 4 container.0 with emerald 3`, `item replace block 6 4 4 container.1 with shulker_box`, `item replace block 6 4 4 container.2 with diamond 64`, `item replace block 6 4 4 container.4 with gold_ingot`,
			} {
				c.Run(c.ConsoleSource(true), line)
			}
			g.console = nil
			if n, _ := c.Run(c.ConsoleSource(false), x.line); n != x.want {
				t.Errorf("%s gives %d, want %d; %q", x.line, n, x.want, g.console)
			}
			if x.where == "" {
				continue
			}
			slot, _ := strconv.Atoi(x.where)
			outer := g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4}).Get(slot)
			kind := g.items.Types.BundleContents
			if slot == 3 {
				kind = g.items.Types.Container
			}
			got := ""
			if v, _ := g.items.Get(outer, kind); command.Size(v) > command.Size(&nbt.List{}) {
				got = nbt.Format(v)
			}
			want := x.after
			if want != "" {
				v, err := nbt.Parse(want)
				if err != nil {
					t.Fatal(err)
				}
				want = nbt.Format(v)
			}
			equal(t, x.line, got, want)
		}
	})
}

// Names in quotes, tags and one part instead of a list are for versions since 26.3, and lists in the place of a condition for those before.
func TestDocumentsOfEveryVersion(t *testing.T) {
	const table, five = `loot spawn 1 2 3 loot {pools:[{rolls:1,entries:[{type:"item",name:"stone",%s}]}]}`, `{%s:"set_count",count:5}`
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		g.install(map[string]string{
			"data/test/item_modifier/five.json": `{"function":"set_count","count":5}`, "data/test/tags/item_modifier/some.json": `{"values":["test:five"]}`,
			"data/test/predicate/yes.json": `{"condition":"random_chance","chance":1}`, "data/test/tags/predicate/some.json": `{"values":["test:yes"]}`,
		})
		c.Run(c.ConsoleSource(true), "setblock 4 4 4 chest")
		later, kind, changes, when := g.data.Version.Protocol >= changedRecipes, "function", "functions", "conditions"
		if later {
			kind, changes, when = "type", "modifier", "condition"
		}
		one, yes := fmt.Sprintf(five, kind), `{condition:"random_chance",type:"random_chance",chance:1}`
		for line, want := range map[string]bool{
			"item modify block 4 4 4 container.0 test:five": true, `item modify block 4 4 4 container.0 "test:five"`: later, `item modify block 4 4 4 container.0 "#test:some"`: later,
			"item modify block 4 4 4 container.0 [[" + one + "]]": false, "item modify block 4 4 4 container.0 [" + one + "]": true,
			fmt.Sprintf(table, changes+":["+one+"]"): true, fmt.Sprintf(table, changes+":"+one): later, fmt.Sprintf(table, changes+`:"#test:some"`): later, fmt.Sprintf(table, changes+":[["+one+"]]"): !later,
			fmt.Sprintf(table, when+":"+yes): later, fmt.Sprintf(table, when+":["+yes+"]"): !later,
			"execute if predicate " + yes: true, "execute if predicate [" + yes + "]": !later, `execute if predicate "test:yes"`: false, "execute if predicate test:yes": true,
			`execute if predicate {condition:"all_of",type:"all_of",terms:"#test:some"}`: later, `execute if predicate {condition:"all_of",type:"all_of",terms:[[` + yes + "]]}": !later,
		} {
			c.Run(c.ConsoleSource(true), "item replace block 4 4 4 container.0 with stone 9")
			g.console = nil
			c.Run(c.ConsoleSource(false), line)
			if refused := len(g.console) == 0 || strings.HasPrefix(g.console[0], "Failed to parse"); refused == want {
				t.Errorf("%s: %q", line, g.console)
			}
		}
	})
}
