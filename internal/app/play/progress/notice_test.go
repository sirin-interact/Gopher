package progress

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// criteria makes an advancement of every criterion, with its name. They are "trigger" or "trigger conditions".
func criteria(list map[string][2]string) map[string]string {
	files := map[string]string{}
	for name, c := range list {
		if c[1] == "" {
			c[1] = "{}"
		}
		files["data/a/advancement/"+name+".json"] = `{"criteria":{"x":{"trigger":"minecraft:` + c[0] + `","conditions":` + c[1] + `}}}`
	}
	return files
}

// noticing is a scene whose files have no mistakes.
func noticing(t testing.TB, list map[string][2]string, change func(*Env)) *scene {
	t.Helper()
	s := newScene(t, criteria(list), change)
	if len(s.warned) > 0 {
		t.Fatal(s.warned)
	}
	return s
}

// enter is join with everything still to earn.
func (s *scene) enter(name string) *person {
	p := s.join(name, nil)
	s.noticed(p)
	return p
}

// noticed returns the advancements of which a criterion was met since the last call, and opens them again.
func (s *scene) noticed(p *person) []string {
	st, list := s.players[p.ID], []string{}
	for i, c := range s.tree.criteria {
		if at := int32(i); st.queued[at] || st.met[at] != 0 {
			list = append(list, string(c.of.Name))
		}
	}
	st.pending = nil
	clear(st.queued)
	clear(st.met)
	clear(st.done)
	clear(st.open)
	for _, c := range s.tree.criteria {
		if c.trigger != nil {
			st.open[c.trigger.index]++
		}
	}
	return slices.Compact(list)
}

// expect compares what was noticed since the last time. The names are without their namespace.
func (s *scene) expect(p *person, about string, names ...string) {
	s.t.Helper()
	want := []string{}
	for _, n := range names {
		want = append(want, "a:"+n)
	}
	if got := s.noticed(p); !slices.Equal(got, want) {
		s.t.Errorf("%s: noticed %v, want %v", about, got, want)
	}
}

func (s *scene) stack(name string, n int32) item.Stack {
	s.t.Helper()
	id := s.env.Items.Item(key.MC(name))
	if id == registry.None {
		s.t.Fatalf("no item %s", name)
	}
	return item.Stack{Item: id, Count: n}
}

func (s *scene) bottle(potion string) item.Stack {
	return s.env.Items.With(s.stack("egg", 1), s.env.Items.Types.PotionContents, nbt.NewCompound().Put("potion", "minecraft:"+potion))
}

func (s *scene) state(name string) registry.State {
	s.t.Helper()
	st, err := s.data.ParseState(name)
	if err != nil {
		s.t.Fatal(err)
	}
	return st
}

// addLevel adds an empty level. A type that the data does not have is one of a plugin.
func (s *scene) addLevel(index int16, name key.Key, kind registry.ID) *tick.Level {
	l := &tick.Level{Index: index, Dim: &world.Dimension{Key: name, Type: kind, MinY: -64, Sections: 24}, Blocks: entitytest.NewBlocks(s.data, 8)}
	s.beings.AddLevel(l)
	return l
}

func (s *scene) move(p *person, l *tick.Level, x, y, z float64) {
	s.beings.Move(p.Entity, entities.Place{Level: l, Pos: geom.Vec3{X: x, Y: y, Z: z}})
}

// beast is anything alive that is no player.
type beast struct{ entities.Living }

func (s *scene) spawn(kind string, x, y, z float64) *entity.Entity {
	s.t.Helper()
	id := s.beings.Types.ID(key.MC(kind))
	if id == registry.None {
		s.t.Fatalf("no entity %s", kind)
	}
	n := s.beings.NewID()
	e := s.beings.Types.New(n, entity.UUID{1, 14: byte(n >> 8), 15: byte(n)}, id)
	e.Logic, e.Body.Pos = &beast{entities.Living{Health: 1}}, geom.Vec3{X: x, Y: y, Z: z}
	if err := s.beings.Enter(e, s.level); err != nil {
		s.t.Fatal(err)
	}
	return e
}

// Nothing is tested for somebody who has not joined, has left, or has nothing to earn by a trigger any more.
func TestWants(t *testing.T) {
	s := noticing(t, map[string][2]string{"tick": {"tick", ""}, "sleep": {"slept_in_bed", ""}, "slept": {"slept_in_bed", ""}}, nil)
	p := s.enter("Alice")
	st := s.players[p.ID]
	for i, c := range s.tree.criteria {
		if c.of.Name == "a:slept" {
			st.met[int32(i)] = 1
		}
	}
	if !s.Wants(p.Player, "minecraft:tick") || s.Wants(p.Player, "minecraft:impossible") || s.Wants(p.Player, "minecraft:no_such_thing") {
		t.Error("wants the wrong triggers")
	}
	s.Happened(p.Player, "minecraft:no_such_thing", Happening{})
	s.Happened(p.Player, "minecraft:slept_in_bed", Happening{})
	s.Happened(p.Player, "minecraft:slept_in_bed", Happening{})
	if len(st.pending) != 1 {
		t.Errorf("%d criteria wait after the same thing happened twice", len(st.pending))
	}
	s.expect(p, "after sleeping", "sleep", "slept") // the second one it had before

	st.joined = false
	s.Happened(p.Player, "minecraft:slept_in_bed", Happening{})
	st.joined = true
	s.expect(p, "before joining")

	clear(st.open)
	if s.Happened(p.Player, "minecraft:slept_in_bed", Happening{}); s.Wants(p.Player, "minecraft:slept_in_bed") || len(st.pending) > 0 {
		t.Error("something without open criteria was tested")
	}
	s.noticed(p)
	s.Service.Leave(p.Player)
	if s.Happened(p.Player, "minecraft:slept_in_bed", Happening{}); s.Wants(p.Player, "minecraft:slept_in_bed") || len(st.pending) > 0 {
		t.Error("something happened to somebody who has left")
	}
}

// A criterion with a mistake is reported once, and something that no file asks for does not meet it.
func TestBrokenCriterion(t *testing.T) {
	s := newScene(t, criteria(map[string][2]string{"broken": {"inventory_changed", `{"items":[{"items":"nothing"}]}`}}), nil)
	p := s.join("Alice", nil)
	if s.Wants(p.Player, "minecraft:tick") || s.Wants(p.Player, "minecraft:inventory_changed") || len(s.warned) != 1 {
		t.Error("wanted, or not reported:", s.warned)
	}
	s.Happened(p.Player, "minecraft:tick", Happening{})
	s.expect(p, "a tick")
}

// Criteria that name their items or recipes are only looked at for those.
func TestHappenedUsesTheLists(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"any": {"inventory_changed", ""}, "stone": {"inventory_changed", `{"items":[{"items":"stone"}]}`}, "egg": {"inventory_changed", `{"items":[{"items":["egg","coal"]}]}`},
		"many": {"inventory_changed", `{"items":[{"items":"stone","count":{"min":5}}]}`},
		"one":  {"recipe_crafted", `{"recipe_id":"a:one"}`}, "two": {"recipe_crafted", `{"recipe_id":"a:two"}`}, "unlocked": {"recipe_unlocked", `{"recipe":"a:one"}`},
	}, nil)
	p := s.enter("Alice")
	s.Happened(p.Player, "minecraft:inventory_changed", Happening{Item: s.stack("stone", 1)})
	s.expect(p, "a stone", "any", "stone")
	s.Happened(p.Player, "minecraft:inventory_changed", Happening{Item: s.stack("stone", 5)})
	s.expect(p, "five stones", "any", "many", "stone")
	s.Happened(p.Player, "minecraft:inventory_changed", Happening{})
	s.expect(p, "nothing in the slot", "any")
	s.Happened(p.Player, "minecraft:recipe_crafted", Happening{Name: "a:two"})
	s.expect(p, "the second recipe", "two")
	s.Happened(p.Player, "minecraft:recipe_unlocked", Happening{Name: "a:one"})
	s.expect(p, "a new recipe", "unlocked")
}

// Every part of a happening reaches the conditions, and distances are measured from the player.
func TestOccasion(t *testing.T) {
	const cow = `{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"minecraft:cow","distance":{"horizontal":{"min":9}}}}`
	s := noticing(t, map[string][2]string{
		"entity": {"player_interacted_with_entity", `{"entity":` + cow + `}`}, "partner": {"player_interacted_with_entity", `{"bystander":` + cow + `}`},
		"child": {"player_interacted_with_entity", `{"child":` + cow + `}`}, "victims": {"player_interacted_with_entity", `{"victims":[` + cow + `,` + cow + `]}`},
		"here":    {"player_interacted_with_entity", `{"location":{"type":"minecraft:location_check","predicate":{"block":{"blocks":"stone"}}}}`},
		"tool":    {"player_interacted_with_entity", `{"location":{"type":"minecraft:match_tool","predicate":{"items":"stick"}}}`},
		"by":      {"player_interacted_with_entity", `{"damage":{"type":{"direct_entity":{"type":"cow"},"source_entity":{"type":"cow"}}}}`},
		"through": {"player_interacted_with_entity", `{"damage":{"type":{"direct_entity":{"type":"player"},"source_entity":{"type":"cow"}}}}`},
	}, nil)
	p := s.enter("Alice")
	near, far, further := s.spawn("cow", 5, 64, 0), s.spawn("cow", 10, 64, 0), s.spawn("cow", 0, 64, 20)
	s.blocks.Put(0, 63, 0, "stone")
	s.blocks.Put(3, 63, 0, "stone")
	for _, x := range []struct {
		about string
		h     Happening
		want  []string
	}{
		{"nothing", Happening{}, nil},
		{"a cow close by", Happening{Entity: near, Partner: near, Child: near, Victims: []*entity.Entity{near, far}}, nil},
		{"a cow", Happening{Entity: far}, []string{"entity"}},
		{"a second cow", Happening{Partner: far}, []string{"partner"}},
		{"a calf", Happening{Child: far}, []string{"child"}},
		{"two cows", Happening{Victims: []*entity.Entity{near, far, further}}, []string{"victims"}},
		{"a block", Happening{At: &geom.BlockPos{X: 3, Y: 63}}, []string{"here"}},
		{"another block", Happening{At: &geom.BlockPos{X: 4, Y: 63}}, nil},
		{"an item", Happening{Item: s.stack("stick", 1)}, []string{"tool"}},
		{"a kick", Happening{Source: &entities.Source{By: far}}, []string{"by"}},
		{"a thrown player", Happening{Source: &entities.Source{By: far, Direct: p.Entity}}, []string{"through"}},
	} {
		s.Happened(p.Player, "minecraft:player_interacted_with_entity", x.h)
		s.expect(p, x.about, x.want...)
	}
	s.move(p, s.level, 0.5, 63.5, 0.5)
	s.Happened(p.Player, "minecraft:player_interacted_with_entity", Happening{})
	s.expect(p, "without a block it is the one the player is in", "here")
}

// Whether a hit was direct is found by comparing two entities, which may be described by another package.
func TestDirectHits(t *testing.T) {
	const about = `{"damage":{"type":{"source_entity":{"type":"cow"},"is_direct":`
	list := map[string][2]string{"direct": {"entity_hurt_player", about + `true}}}`}, "thrown": {"entity_hurt_player", about + `false}}}`}}
	for _, wise := range []bool{false, true} {
		var s *scene
		s = noticing(t, list, func(e *Env) {
			if wise {
				e.About = func(e *entity.Entity) loot.Entity { return s.beings.About(e) }
			}
		})
		p, cow, egg := s.enter("Alice"), s.spawn("cow", 5, 64, 0), s.spawn("egg", 2, 64, 0)
		for through, want := range map[*entity.Entity]string{nil: "direct", cow: "direct", egg: "thrown"} {
			s.Happened(p.Player, "minecraft:entity_hurt_player", Happening{Source: &entities.Source{By: cow, Direct: through}})
			s.expect(p, want, want)
		}
	}
}

// The weather counts for criteria and for the loot of rewards.
func TestWeather(t *testing.T) {
	files := criteria(map[string][2]string{
		"wet":  {"tick", `{"location":{"type":"minecraft:weather_check","raining":true}}`},
		"loud": {"tick", `{"location":{"type":"minecraft:weather_check","thundering":true}}`},
		"dry":  {"tick", `{"location":{"type":"minecraft:weather_check","raining":false,"thundering":false}}`},
	})
	files["data/a/advancement/paid.json"] = `{"criteria":{"x":{"trigger":"minecraft:impossible"}},"rewards":{"loot":["a:rain"]}}`
	files["data/a/loot_table/rain.json"] = `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"egg"}],"conditions":[{"condition":"weather_check","raining":true}]}]}`
	for _, x := range []struct {
		rain, thunder bool
		want          []string
		gifts         int
	}{{false, false, []string{"dry"}, 0}, {true, false, []string{"wet"}, 1}, {true, true, []string{"loud", "wet"}, 1}} {
		s := newScene(t, files, func(e *Env) {
			e.Weather = func(*tick.Level) (rain, thunder bool) { return x.rain, x.thunder }
		})
		p := s.enter("Alice")
		s.Happened(p.Player, "minecraft:tick", Happening{})
		s.expect(p, "a tick", x.want...)
		if s.Grant(p.Entity, "a:paid", "", false); len(s.given) != x.gifts || len(s.warned) > 0 {
			t.Errorf("rain %v: %d gifts, warnings %v", x.rain, len(s.given), s.warned)
		}
	}
	s := newScene(t, files, nil)
	p := s.enter("Alice")
	s.Happened(p.Player, "minecraft:tick", Happening{})
	s.expect(p, "without weather", "dry")
}

// Conditions about an entity look for places around the player, even when a block far away was used.
func TestPlacesOfEntities(t *testing.T) {
	const player, stone = `"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"player"}}`, `"location":{"type":"minecraft:location_check","predicate":{"block":{"blocks":"stone"}}}`
	s := noticing(t, map[string][2]string{
		"any":   {"placed_block", `{` + player + `}`},
		"block": {"placed_block", `{` + stone + `}`},
		"both":  {"placed_block", `{` + player + `,` + stone + `}`},
		"mine":  {"placed_block", `{"player":{"type":"minecraft:location_check","predicate":{"block":{"blocks":"stone"}}}}`},
		"exact": {"placed_block", `{"player":{"type":"minecraft:location_check","predicate":{"position":{"x":0.25,"y":{"max":64}}}}}`},
		"above": {"placed_block", `{"player":{"type":"minecraft:location_check","predicate":{"position":{"y":{"min":64.3}}}}}`},
		"far":   {"placed_block", `{"location":{"type":"minecraft:location_check","predicate":{"position":{"x":4.5,"y":64.5}}}}`},
	}, nil)
	p := s.enter("Alice")
	s.move(p, s.level, 0.25, 64, 0.5)
	s.blocks.Put(0, 64, 0, "stone")
	s.Happened(p.Player, "minecraft:placed_block", Happening{At: &geom.BlockPos{X: 4, Y: 64}})
	s.expect(p, "a stone at the player", "any", "exact", "far", "mine")
	s.Happened(p.Player, "minecraft:placed_block", Happening{At: &geom.BlockPos{Y: 64}})
	s.expect(p, "a stone at both", "any", "block", "both", "exact", "mine")
	s.blocks.Put(0, 64, 0, "air")
	s.blocks.Put(4, 64, 0, "stone")
	s.Happened(p.Player, "minecraft:placed_block", Happening{At: &geom.BlockPos{X: 4, Y: 64}})
	s.expect(p, "a stone at the block", "any", "block", "both", "exact", "far")
}

// Some criteria describe a block before the click and some after it, through its state or through the place.
func TestUsed(t *testing.T) {
	const tool, none = `{"type":"minecraft:match_tool","predicate":{"items":"stick"}}`, `{"type":"minecraft:match_tool","predicate":{"count":{"max":0}}}`
	state := func(layers string) string {
		return `{"type":"minecraft:match_block","blocks":"snow","state":{"layers":"` + layers + `"}}`
	}
	place := func(layers string) string {
		return `{"type":"minecraft:location_check","predicate":{"block":{"blocks":"snow","state":{"layers":"` + layers + `"}}}}`
	}
	both := func(a, b string) string {
		return `{"location":{"type":"minecraft:all_of","terms":[` + a + `,` + b + `]}}`
	}
	s := noticing(t, map[string][2]string{
		"state3": {"item_used_on_block", both(state("3"), tool)}, "state4": {"item_used_on_block", both(state("4"), tool)},
		"place3": {"any_block_use", both(place("3"), tool)}, "place4": {"any_block_use", both(place("4"), tool)},
		"mixed": {"item_used_on_block", both(state("3"), place("4"))}, "same": {"item_used_on_block", both(state("4"), place("4"))},
		"nothing": {"any_block_use", `{"location":{"type":"minecraft:match_block","blocks":"air"}}`},
		"any":     {"any_block_use", ""}, "by_item": {"item_used_on_block", ""}, "by_block": {"default_block_use", ""},
		"told": {"default_block_use", `{"location":` + tool + `}`}, "bare": {"any_block_use", `{"location":` + none + `}`}, "bare_block": {"default_block_use", `{"location":` + none + `}`},
		"under": {"default_block_use", `{"location":{"type":"minecraft:location_check","offsetY":-1,"predicate":{"block":{"blocks":"snow"}}}}`},
	}, nil)
	p := s.enter("Alice")
	at, stick := geom.BlockPos{X: 2, Y: 64}, s.stack("stick", 1)
	s.blocks.Put(2, 64, 0, "snow[layers=4]")
	s.Used(p.Player, at, s.state("snow[layers=3]"), stick, blocks.ByItem)
	s.expect(p, "from three layers to four", "any", "by_item", "place3", "place4", "same", "state3", "state4")
	s.Used(p.Player, at, s.state("snow[layers=2]"), stick, blocks.ByItem)
	s.expect(p, "from two layers to four", "any", "by_item", "place4", "same", "state4")
	s.Used(p.Player, at, s.state("snow[layers=3]"), s.stack("coal", 1), blocks.ByItem)
	s.expect(p, "with something else", "any", "by_item", "same")
	s.Used(p.Player, at, s.state("snow[layers=3]"), item.Stack{}, blocks.ByBlock)
	s.expect(p, "with an empty hand", "any", "bare", "by_block")
	s.Used(p.Player, at, s.state("snow[layers=3]"), stick, blocks.ByBlock)
	s.expect(p, "a block that needs no stick", "any", "by_block", "place3", "place4")
	for _, hand := range []int{p.Player.Held, inventory.Offhand} {
		p.inv.Set(hand, stick)
		s.turns(1, p)
		s.noticed(p)
		p.inv.Set(hand, item.Stack{})
		s.Used(p.Player, at, s.state("snow[layers=3]"), stick, blocks.ByItem)
		s.expect(p, "the last stick", "any", "bare", "by_item", "same", "state3", "state4")
		s.turns(1, p)
	}
	p.inv.Set(inventory.Offhand, stick) // nobody has looked since
	s.Used(p.Player, at, s.state("snow[layers=3]"), item.Stack{}, blocks.ByBlock)
	s.expect(p, "with an empty hand and something new in the other one", "any", "bare", "by_block")
	for _, nothing := range []blocks.Reaction{blocks.Passed, blocks.Denied} {
		s.Used(p.Player, at, s.state("snow[layers=3]"), stick, nothing)
		s.expect(p, "without an effect")
	}
	s.blocks.Put(2, 64, 0, "air")
	s.Used(p.Player, at, s.state("snow[layers=3]"), stick, blocks.ByItem)
	s.expect(p, "a block that is gone", "any", "by_item", "nothing", "place3", "state3")
	s.Used(p.Player, geom.BlockPos{X: 4000}, s.state("stone"), stick, blocks.ByItem)
	s.expect(p, "a block that is not loaded", "any", "by_item")
	home := p.Dim
	p.Dim = "a:gone"
	s.Used(p.Player, at, s.state("stone"), stick, blocks.ByItem)
	s.expect(p, "in a level that is gone")
	p.Dim = home
	s.Service.Leave(p.Player)
	s.Used(p.Player, at, s.state("stone"), stick, blocks.ByItem) // a plugin may have kicked the player
}

// What a player makes in a window counts.
func TestHooks(t *testing.T) {
	files := criteria(map[string][2]string{
		"planks": {"recipe_crafted", `{"recipe_id":"minecraft:stick","ingredients":[{"items":"oak_planks"},{"items":"oak_planks"}]}`},
		"coal":   {"recipe_crafted", `{"recipe_id":"minecraft:stick","ingredients":[{"items":"coal"}]}`},
		"cooked": {"recipe_crafted", `{"recipe_id":"minecraft:coal"}`}, "invented": {"recipe_crafted", `{"recipe_id":"my:unknown"}`},
		"cheap": {"enchanted_item", `{"item":{"items":"stick"},"levels":{"max":2}}`}, "dear": {"enchanted_item", `{"levels":{"min":3}}`},
		"swift": {"brewed_potion", `{"potion":"minecraft:swiftness"}`}, "brewed": {"brewed_potion", ""},
	})
	files["data/minecraft/recipe/stick.json"] = `{"type":"crafting_shaped","key":{"#":"oak_planks"},"pattern":["#","#"],"result":{"id":"stick","count":4}}`
	files["data/minecraft/recipe/coal.json"] = `{"type":"smelting","ingredient":"oak_planks","result":{"id":"coal"},"cookingtime":10}`
	s := newScene(t, files, nil)
	p := s.enter("Alice")
	w := p.screen.CraftingTable(container.Station{})
	if !p.screen.Open(w, text.Text{}) {
		t.Fatal("the window did not open")
	}
	p.inv.Set(0, s.stack("oak_planks", 2))
	click := func(slot int16, button int8) {
		p.screen.Click(in.Click{Container: 1, Slot: slot, Button: button, Mode: in.Pickup})
	}
	click(37, 0)
	click(1, 1)
	click(4, 1)
	s.expect(p, "before the result is taken")
	click(0, 0)
	s.expect(p, "four sticks", "planks")

	h := s.hooks(s.players[p.ID])
	h.Enchanted(s.stack("stick", 1), 1)
	s.expect(p, "one level", "cheap")
	h.Enchanted(s.stack("coal", 1), 3)
	s.expect(p, "three levels", "dear")
	h.Brewed(s.bottle("water"))
	s.expect(p, "water", "brewed")
	h.Brewed(s.bottle("swiftness"))
	s.expect(p, "a potion", "brewed", "swift")
	h.Cooked([]key.Key{"minecraft:coal", "my:unknown"})
	s.expect(p, "coal from a furnace", "cooked")
	s.Service.Leave(p.Player)
	h.Brewed(s.bottle("water"))
	p.screen.Close(container.Disconnected)
}
