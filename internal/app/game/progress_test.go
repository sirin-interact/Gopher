package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// TestAdvancements has one advancement for everything that the game tells about.
func TestAdvancements(t *testing.T) {
	var (
		r   *rig
		a   *client
		who *person
	)
	chest := geom.BlockPos{X: 9, Y: 4, Z: 9}
	ways := []struct {
		name, trigger, conditions string
		do                        func()
	}{
		{"turn", "tick", ``, func() {}},
		{"stones", "inventory_changed", `"items":[{"items":"stone"}]`, func() { r.hold(who, 0, "minecraft:stone", 5) }},
		{"place", "placed_block", ``, func() { a.push(in.UseOn{Pos: geom.BlockPos{X: 10, Y: 3, Z: 8}, Face: geom.Up}) }},
		{"click", "default_block_use", `"location":{"type":"location_check","predicate":{"block":{"blocks":"chest"}}}`, func() {
			r.run("setblock 9 4 9 minecraft:chest")
			a.push(in.UseOn{Pos: chest, Face: geom.Up})
		}},
		{"last", "any_block_use", `"location":{"type":"match_tool","predicate":{"count":{"max":0}}}`, func() { // which it did not hold a moment ago
			r.do(func() {
				who.body.Inventory.Set(inventory.Offhand, item.Stack{Item: itemOf(r.data, "minecraft:stone"), Count: 1})
				r.useOn(who, in.UseOn{Pos: geom.BlockPos{X: 10, Y: 3, Z: 9}, Face: geom.Up, Off: true})
			})
		}},
		{"kill", "player_killed_entity", `"entity":{"type":"entity_properties","entity":"this","predicate":{"minecraft:flags":{"is_baby":true}}}`, func() {
			r.run("summon minecraft:cow 8 4 10 {Age:-24000}")
			calf := r.of("minecraft:cow")[0]
			r.do(func() { r.entities.Attack(who.body, calf) })
			r.do(func() { r.entities.Kill(calf) })
		}},
		{"trade", "villager_trade", `"item":{"items":"glass"}`, func() {
			r.do(func() {
				shop := container.Trader{Traded: func(*item.Offer, bool) {}}
				shops{r.Game}.Open(who.body, who.body.Entity, &shop)
				shop.Traded(&item.Offer{Result: item.Stack{Item: itemOf(r.data, "minecraft:glass"), Count: 1}}, true)
			})
		}},
		{"portal", "enter_block", `"block":"obsidian"`, func() {
			r.do(func() {
				r.enterPortal(who.body.ID, blocks.Place{Level: r.main().level, Pos: chest, State: stateOf(r.data, "minecraft:obsidian")}, false)
			})
		}},
		{"speed", "effects_changed", `"effects":{"speed":{"amplifier":1}}`, func() { r.run("effect give Alice minecraft:speed 100 1") }},
		{"rain", "tick", `"location":{"type":"weather_check","raining":true}`, func() { r.run("weather rain") }},
	}
	files := map[string]string{
		"data/a/advancement/off.json": `{"criteria":{"x":{"trigger":"tick"}}}`,
		"data/a/recipe/glass.json":    `{"type":"crafting_shaped","key":{"#":"stone"},"pattern":["#"],"result":{"id":"glass"}}`,
	}
	for _, w := range ways {
		files["data/a/advancement/"+w.name+".json"] = fmt.Sprintf(`{"criteria":{"x":{"trigger":%q,"conditions":{%s}}},"display":{"title":"By %s","description":"","icon":{"id":"stone"}}}`, w.trigger, w.conditions, w.name)
	}
	d, h := newDisk(testData(files)), &host{}
	r = startWithHost(t, d, h, func(o *Options) { o.Advancements.Disabled = []string{"a:off"} })
	a = r.join("Alice")
	who = a.person()
	for _, w := range ways {
		w.do()
		r.until(w.name, func() bool {
			return has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "By "+w.name) })
		})
	}
	if n := len(r.progress.Advancements()); n != len(ways) {
		t.Errorf("there are %d advancements, want %d", n, len(ways))
	}

	r.run("recipe give Alice a:glass")
	if answer := r.run(`execute if entity @a[nbt={recipeBook:{recipes:["a:glass"]}}]`); !strings.Contains(answer, "conditional.pass") {
		t.Errorf("commands do not see what Alice has learned: %s", answer)
	}
	a.push(in.CloseContainer{}, in.Recipe{}, in.RecipeSeen{}, in.RecipeBook{Book: 1, Open: true}, in.AdvancementTab{Tab: "a:turn"})
	r.until("the tab", func() bool { return has(a, func(m *out.AdvancementTab) bool { return m.Tab == "a:turn" }) })
	r.do(func() {
		if made := who.screen.Window().Slots[0].Get(); made.Item != itemOf(r.data, "minecraft:glass") {
			t.Errorf("the book makes %+v", made)
		}
	})
	r.run("advancement revoke @a[advancements={a:turn=true}] only a:trade")
	r.do(func() { who.session.Kick(text.Plain("bye")) })
	a = r.join("Alice")
	who = a.person()
	r.do(func() {
		if !r.progress.Has(who.body.Entity, "a:kill", "") || r.progress.Has(who.body.Entity, "a:trade", "") {
			t.Error("Alice comes back with other advancements")
		}
	})
	if book := last[*out.RecipeBook](a); len(book.Added) != 1 || book.Added[0].New || !last[*out.RecipeSettings](a).Books[1].Open {
		t.Errorf("Alice comes back with the recipes %+v", book.Added)
	}
	r.do(func() {
		if err := h.core.RecipeRemove("a:glass"); err != nil {
			t.Error(err)
		}
	})
	r.until("the loss", func() bool { return has(a, func(*out.RecipesLost) bool { return true }) })
}

// TestKickedByAReward is about plugins that put out whoever drops what it has no room for, while everybody has a turn.
func TestKickedByAReward(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData(map[string]string{
		"data/a/advancement/full.json": `{"criteria":{"x":{"trigger":"inventory_changed","conditions":{"items":[{"items":"glass"}]}}},"rewards":{"loot":["blocks/stone"]}}`,
	})))
	alice, bob := r.join("Alice").person(), r.join("Bob")
	hear(h, func(*event.PlayerDropItem) { alice.session.Kick(text.Plain("full")) })
	r.do(func() {
		for i := range alice.screen.Inv.Len() {
			alice.screen.Inv.Set(i, item.Stack{Item: itemOf(r.data, "minecraft:glass"), Count: 64})
		}
	})
	r.until("the end of Alice", func() bool { return r.log.count("Alice left the game") > 0 })
	bob.settle()
	r.do(func() {
		if r.progress.Has(alice.body.Entity, "a:full", "") {
			t.Error("Alice is not forgotten")
		}
	})
}
