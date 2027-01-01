package progress

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// puppet is an entity that is whatever a test says.
type puppet struct {
	kind   registry.ID
	stage  *stage
	at     geom.Vec3
	gear   map[string]item.Stack
	ground bool
	baby   bool
	mount  *puppet
	riders []loot.Entity
}

func (p *puppet) Type() registry.ID                { return p.kind }
func (p *puppet) Equipment(slot string) item.Stack { return p.gear[slot] }
func (p *puppet) Component(key.Key) any            { return nil }
func (p *puppet) Detail(string, string) any        { return nil }
func (p *puppet) Passengers() []loot.Entity        { return p.riders }

func (p *puppet) Flag(name string) bool {
	return name == "is_on_ground" && p.ground || name == "is_baby" && p.baby
}

func (p *puppet) Vehicle() loot.Entity {
	if p.mount == nil {
		return nil
	}
	return p.mount
}

func (p *puppet) Place() (w loot.World, at, origin geom.Vec3) {
	if p.stage != nil {
		w = p.stage
	}
	return w, p.at, geom.Vec3{}
}

// stage is a world of one block and one biome.
type stage struct {
	name  key.Key
	at    geom.BlockPos
	state registry.State
	biome registry.ID
}

func (s *stage) Block(p geom.BlockPos) (registry.State, bool) {
	if p == s.at {
		return s.state, true
	}
	return 0, true
}
func (s *stage) Biome(geom.BlockPos) registry.ID          { return s.biome }
func (s *stage) Open(geom.BlockPos) bool                  { return true }
func (s *stage) Dimension() key.Key                       { return s.name }
func (s *stage) Smokey(geom.BlockPos) bool                { return false }
func (s *stage) Within(geom.BlockPos, []registry.ID) bool { return false }

// seen is a happening with the player, the entity, its partner and the child.
func seen(h Happening, who ...*puppet) *occasion {
	x := &occasion{what: &h}
	x.Tool, x.State = h.Item, h.State
	for i, to := range []*loot.Entity{&x.This, &x.entity, &x.partner, &x.child} {
		if i < len(who) && who[i] != nil {
			*to = who[i]
		}
	}
	return x
}

// finder looks up things of a version by name.
type finder struct {
	t testing.TB
	r reader
}

func (n finder) id(reg, name string) registry.ID {
	id := n.r.items.ID(key.MC(reg), key.MC(name))
	if id == registry.None {
		n.t.Fatalf("no %s in %s", name, reg)
	}
	return id
}

func (n finder) stack(name string, count int32) item.Stack {
	return item.Stack{Item: n.id("item", name), Count: count}
}
func (n finder) puppet(name string) *puppet { return &puppet{kind: n.id("entity_type", name)} }

func (n finder) state(name string) *registry.State {
	s, err := n.r.items.Data.ParseState(name)
	if err != nil {
		n.t.Fatal(err)
	}
	return &s
}

func number(v float64) *float64 { return &v }

// read returns the test of a condition without mistakes.
func (n finder) read(kind key.Key, doc string) test {
	n.t.Helper()
	f, err := datafile.Parse([]byte(doc))
	if err != nil {
		n.t.Fatal(doc, err)
	}
	c := n.r.conditions(kind, f)
	if f.Err() != nil {
		n.t.Fatal(doc, f.Err())
	}
	return c
}

// matched agrees with trying every order.
func TestMatched(t *testing.T) {
	var tries func(fits [][]bool, used []bool) bool
	tries = func(fits [][]bool, used []bool) bool {
		if len(fits) == 0 {
			return true
		}
		for i := range used {
			if fits[0][i] && !used[i] {
				used[i] = true
				ok := tries(fits[1:], used)
				used[i] = false
				if ok {
					return true
				}
			}
		}
		return false
	}
	r := rand.New(rand.NewPCG(1, 2))
	var found [2]int
	for range 2000 {
		have := make([]int, r.IntN(6))
		fits, tests := make([][]bool, r.IntN(6)), []func(int, *occasion) bool(nil)
		for i := range have {
			have[i] = i
		}
		for i := range fits {
			fits[i] = make([]bool, len(have))
			for k := range have {
				fits[i][k] = r.IntN(3) == 0
			}
			tests = append(tests, func(v int, _ *occasion) bool { return fits[i][v] })
		}
		want := tries(fits, make([]bool, len(have)))
		if got := matched(tests, have, nil); got != want {
			t.Fatalf("%v: got %v", fits, got)
		}
		if want {
			found[1]++
		} else {
			found[0]++
		}
	}
	if min(found[0], found[1]) < 200 {
		t.Errorf("%d matched, %d did not", found[1], found[0])
	}
}

// Nine conditions of which the last fits nothing: trying every order would take 9! steps.
func TestMatchedIsQuick(t *testing.T) {
	asked, tests := 0, []func(int, *occasion) bool(nil)
	for i := range 9 {
		tests = append(tests, func(v int, _ *occasion) bool { asked++; return i < 8 && v < 8 })
	}
	if matched(tests, make([]int, 9), nil) || asked > 9*9*9 {
		t.Errorf("asked %d times", asked)
	}
}

// A condition that is null is a mistake in the file, not a crash later.
func TestNothingAsCondition(t *testing.T) {
	r := newReader(t, testData(nil))
	for _, doc := range []string{`{"location":null}`, `{"location":[null]}`, `{"player":[null]}`,
		`{"location":{"condition":"any_of","terms":[null]}}`, `{"location":{"condition":"inverted","term":null}}`} {
		n, err := datafile.Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if r.conditions("minecraft:tick", n); n.Err() == nil {
			t.Error(doc, "has no mistake")
		}
	}
	for _, name := range []string{"player", "entity", "item", "items", "block", "damage", "killing_blow", "distance", "effects", "slots", "victims", "ingredients", "recipes", "level", "start_position", "from"} {
		n, err := datafile.Parse(fmt.Appendf(nil, `{%q:null}`, name))
		if err != nil {
			t.Fatal(err)
		}
		r.conditions("minecraft:tick", n).meets(&occasion{what: &Happening{}})
	}
}

// What somebody stands on is just below the feet, also when it is no whole block.
func TestSteppingOn(t *testing.T) {
	s := newScene(t, nil, nil)
	p := s.join("Alice", nil)
	n, err := datafile.Parse([]byte(`{"player":{"stepping_on":{"block":{"blocks":"minecraft:stone"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := newReader(t, s.data)
	c := r.conditions("minecraft:location", n)
	if n.Err() != nil {
		t.Fatal(n.Err())
	}
	s.blocks.Put(0, 70, 0, "stone")
	for _, x := range []struct {
		y            float64
		ground, want bool
	}{{71, true, true}, {70.5, true, true}, {71, false, false}, {72, true, false}, {70, true, false}} {
		p.Body.Pos, p.Body.OnGround = geom.Vec3{X: 0.5, Y: x.y, Z: 0.5}, x.ground
		o := &occasion{what: &Happening{}}
		o.This = s.being(p.Entity, s.env.Entities().Level(p.Entity), p.Body.Pos)
		if got := c.meets(o); got != x.want {
			t.Errorf("at %v, on ground %v: %v", x.y, x.ground, got)
		}
	}
}

// Every field compares what the happening says, and nothing is met by what it leaves out.
func TestConditions(t *testing.T) {
	for _, protocol := range []int32{776, 777} {
		d := testData(map[string]string{"data/a/tags/loot_table/some.json": `{"values":["a:b","a:c"]}`})
		d.Version.Protocol = protocol
		n := finder{t, newReader(t, d)}
		cow, orb, place := `{"type":"cow"}`, `{"type":"experience_orb"}`, `[{"condition":"location_check","predicate":{"block":{"blocks":"stone"}}},{"condition":"match_tool","predicate":{"items":"egg"}}]`
		if protocol == 777 {
			cow, orb, place = `{"entity_type":"cow"}`, `{"minecraft:entity_type":"experience_orb"}`, `{"type":"all_of","terms":[{"type":"location_check","predicate":{"block":{"blocks":"stone"}}},{"type":"match_tool","predicate":{"items":"egg"}}]}`
		}
		egg, stone, none := n.stack("egg", 1), n.stack("stone", 1), item.Stack{}
		bottle := func(potion string) item.Stack {
			c := n.r.items
			return c.With(egg, c.Types.PotionContents, nbt.NewCompound().Put("potion", "minecraft:"+potion))
		}
		water, swift := bottle("water"), bottle("swiftness")
		moo, ball, me := n.puppet("cow"), n.puppet("experience_orb"), n.puppet("player")
		far := *me
		far.at = geom.Vec3{X: 30, Y: 5, Z: 40}
		in := func(state string, x *occasion) *occasion {
			x.World = &stage{state: *n.state(state)}
			return x
		}
		hurt := func(h Happening, kind string, by *puppet) *occasion {
			x := seen(h, me)
			x.Damage, x.DamageType, x.Attacker, x.Direct = true, n.id("damage_type", kind), by, ball
			return x
		}
		victims := func(list ...loot.Entity) *occasion {
			x := seen(Happening{}, me)
			x.victims = list
			return x
		}
		works := func(name string, e Effect) *occasion {
			x := seen(Happening{}, me)
			x.effect = func(id registry.ID) (Effect, bool) { return e, id == n.id("mob_effect", name) }
			return x
		}
		effect := func(name string, amplifier, ticks int32) *occasion {
			return works(name, Effect{Amplifier: amplifier, Ticks: ticks})
		}
		type row struct {
			doc     string
			yes, no *occasion
		}
		rows := []row{
			{`{"item":{"items":"egg"}}`, seen(Happening{Item: egg}), seen(Happening{Item: stone})},
			{`{"fired_from_weapon":{"items":"egg"}}`, seen(Happening{Item: egg}), seen(Happening{Item: stone})},
			{`{"rod":{"items":"stick"},"item":{"items":"egg"}}`, seen(Happening{Item: egg, Items: []item.Stack{n.stack("stick", 1)}}), seen(Happening{Item: egg})},
			{`{"items":[{"items":"egg"}]}`, seen(Happening{Item: egg}), seen(Happening{Item: stone, Items: []item.Stack{egg}})},
			{`{"items":[{"items":"egg"},{"items":"stone"}]}`, seen(Happening{Item: stone, Items: []item.Stack{none, stone, egg}}), seen(Happening{Item: egg, Items: []item.Stack{egg}})},
			{`{"items":[{"items":"egg"},{"count":1}]}`, seen(Happening{Item: egg, Items: []item.Stack{egg}}), seen(Happening{Item: egg, Items: []item.Stack{none}})},
			{`{"ingredients":[{"items":"egg"},{"count":1}]}`, seen(Happening{Items: []item.Stack{egg, stone}}), seen(Happening{Items: []item.Stack{egg, none}})},
			{`{"slots":{"occupied":2,"full":1,"empty":{"min":1}}}`, seen(Happening{Items: []item.Stack{n.stack("egg", 16), stone, none}}), seen(Happening{Items: []item.Stack{egg, stone, none}})},
			{`{"slots":{"occupied":{"max":1}}}`, seen(Happening{Item: egg, Items: []item.Stack{egg}}), seen(Happening{Items: []item.Stack{egg, stone}})},
			{`{"location":` + place + `}`, in("stone", seen(Happening{Item: egg}, me)), in("stone", seen(Happening{Item: stone}, me))},
			{`{"location":` + place + `}`, in("stone", seen(Happening{Item: egg}, me)), in("glass", seen(Happening{Item: egg}, me))},
			{`{"block":"snow","state":{"layers":"2"}}`, seen(Happening{State: n.state("snow[layers=2]")}), seen(Happening{State: n.state("snow[layers=3]")})},
			{`{"blocks":["stone","snow"],"state":{"layers":{"min":"3"}}}`, seen(Happening{State: n.state("snow[layers=3]")}), seen(Happening{State: n.state("stone")})},
			{`{"blocks":"#fences"}`, seen(Happening{State: n.state("oak_fence")}), seen(Happening{State: n.state("cobblestone_wall")})},
			{`{"state":{"layers":"2"}}`, seen(Happening{State: n.state("snow[layers=2]")}), seen(Happening{State: n.state("snow[layers=1]")})},
			{`{"from":"overworld","to":"the_nether"}`, seen(Happening{Name: nether, From: overworld}), seen(Happening{Name: nether, From: end})},
			{`{"from":"overworld","to":"the_nether"}`, seen(Happening{Name: nether, From: overworld}), seen(Happening{Name: end, From: overworld})},
			{`{"potion":"swiftness"}`, seen(Happening{Item: swift}), seen(Happening{Item: water})},
			{`{"potion":{"potions":["water","strong_healing"]}}`, seen(Happening{Item: water}), seen(Happening{Item: swift})},
			{`{"potion":{"effects":{"contains":[{"speed":{}}]}}}`, seen(Happening{Item: swift}), seen(Happening{Item: water})},
			{`{"potion":{}}`, seen(Happening{Item: water}), seen(Happening{Item: egg})},
			{`{"recipe":"stick"}`, seen(Happening{Name: "minecraft:stick"}), seen(Happening{Name: "a:stick"})},
			{`{"recipe_id":"stick"}`, seen(Happening{Name: "minecraft:stick"}), seen(Happening{Name: "a:stick"})},
			{`{"recipes":["a:b","a:c"]}`, seen(Happening{Name: "a:c"}), seen(Happening{Name: "a:d"})},
			{`{"loot_table":"a:b"}`, seen(Happening{Name: "a:b"}), seen(Happening{Name: "a:c"})},
			{`{"loot_tables":["a:b"]}`, seen(Happening{Name: "a:b"}), seen(Happening{Name: "a:c"})},
			{`{"loot_tables":"#a:some"}`, seen(Happening{Name: "a:c"}), seen(Happening{Name: "a:d"})},
			{`{"durability":{"max":3}}`, seen(Happening{Durability: number(3)}), seen(Happening{Durability: number(4), Number: number(1)})},
			{`{"delta":{"max":-2}}`, seen(Happening{Number: number(-2)}), seen(Happening{Number: number(-1), Durability: number(-3)})},
			{`{"distance":{"horizontal":{"min":50},"y":5}}`, seen(Happening{Start: &geom.Vec3{}}, &far), seen(Happening{Start: &geom.Vec3{X: 1}}, &far)},
			{`{"start_position":{"position":{"y":{"min":10}}}}`, in("stone", seen(Happening{Start: &geom.Vec3{Y: 10}}, me)), in("stone", seen(Happening{Start: &geom.Vec3{Y: 9}}, me))},
			{`{"damage":{}}`, hurt(Happening{}, "fall", moo), seen(Happening{Dealt: 5}, me)},
			{`{"damage":{"type":{"tags":[{"id":"is_fire","expected":true}]}}}`, hurt(Happening{}, "lava", moo), hurt(Happening{}, "fall", moo)},
			{`{"damage":{"type":{"tags":[{"id":"#is_fire","expected":false}],"direct_entity":` + orb + `}}}`, hurt(Happening{}, "fall", moo), hurt(Happening{}, "lava", moo)},
			{`{"damage":{"type":{"tags":[{"id":"a:nothing","expected":false},{"id":"is_fall"}]}}}`, hurt(Happening{}, "fall", moo), hurt(Happening{}, "lava", moo)},
			{`{"damage":{"source_entity":` + cow + `}}`, hurt(Happening{}, "fall", moo), hurt(Happening{}, "fall", ball)},
			{`{"damage":{"blocked":true}}`, hurt(Happening{Blocked: true}, "fall", moo), hurt(Happening{}, "fall", moo)},
			{`{"damage":{"blocked":false}}`, hurt(Happening{}, "fall", moo), hurt(Happening{Blocked: true}, "fall", moo)},
			{`{"damage":{"dealt":{"min":100}}}`, hurt(Happening{Dealt: 100}, "fall", moo), hurt(Happening{Dealt: 99, Taken: 100}, "fall", moo)},
			{`{"damage":{"taken":{"min":100}}}`, hurt(Happening{Taken: 100}, "fall", moo), hurt(Happening{Dealt: 100, Taken: 99}, "fall", moo)},
			{`{"killing_blow":{"tags":[{"id":"is_fall"}],"source_entity":` + cow + `}}`, hurt(Happening{}, "fall", moo), hurt(Happening{}, "fall", ball)},
			{`{"effects":{"speed":{"amplifier":{"min":1},"duration":{"max":60}}}}`, effect("speed", 1, 60), effect("speed", 0, 60)},
			{`{"effects":{"minecraft:speed":{"duration":60}}}`, effect("speed", 3, 60), effect("speed", 3, 61)},
			{`{"effects":{"speed":{}}}`, effect("speed", 0, 1), effect("levitation", 0, 1)},
			{`{"effects":{"speed":{"ambient":true}}}`, works("speed", Effect{Ambient: true}), works("speed", Effect{Visible: true})},
			{`{"effects":{"speed":{"visible":false,"amplifier":0}}}`, works("speed", Effect{Ambient: true}), works("speed", Effect{Visible: true})},
			{`{"victims":[` + cow + `,` + orb + `]}`, victims(ball, me, moo), victims(moo, moo)},
			{`{"victims":[` + cow + `,` + cow + `]}`, victims(moo, moo), victims(moo, ball)},
			{`{"player":` + cow + `}`, seen(Happening{}, moo, me), seen(Happening{}, me, moo)},
			{`{"child":` + cow + `}`, seen(Happening{}, me, me, me, moo), seen(Happening{}, me, moo, moo, me)},
		}
		for _, name := range []string{"entity", "source", "cause", "projectile", "lightning", "villager"} {
			rows = append(rows, row{`{"` + name + `":` + cow + `}`, seen(Happening{}, me, moo), seen(Happening{}, moo, me, moo, moo)})
		}
		rows = append(rows, row{`{"zombie":` + cow + `}`, seen(Happening{}, me, me, moo), seen(Happening{}, moo, moo, me, moo)})
		for _, name := range []string{"level", "levels", "signal_strength", "num_bees_inside", "unique_entity_types", "duration"} {
			rows = append(rows, row{`{"` + name + `":5}`, seen(Happening{Number: number(5)}), seen(Happening{Number: number(4)})},
				row{`{"` + name + `":{"min":3,"max":4}}`, seen(Happening{Number: number(3)}), seen(Happening{Number: number(5)})})
		}
		rows = append(rows, row{`{"count":5}`, seen(Happening{Number: number(6)}), seen(Happening{Number: number(4)})})
		for _, name := range []string{"parent", "partner"} { // each can be any of the two
			rows = append(rows, row{`{"` + name + `":` + cow + `}`, seen(Happening{}, me, moo, ball), seen(Happening{}, moo, ball, ball, moo)},
				row{`{"` + name + `":` + cow + `}`, seen(Happening{}, me, ball, moo), seen(Happening{}, moo, me, nil, moo)})
		}
		both := `{"parent":` + cow + `,"partner":` + orb + `,"child":` + cow + `}`
		rows = append(rows, row{both, seen(Happening{}, me, moo, ball, moo), seen(Happening{}, me, moo, moo, moo)},
			row{both, seen(Happening{}, me, ball, moo, moo), seen(Happening{}, me, ball, ball, moo)}, row{both, seen(Happening{}, me, ball, moo, moo), seen(Happening{}, me, ball, moo, ball)})

		for _, r := range rows {
			c := n.read("minecraft:tick", r.doc)
			for i, x := range []*occasion{r.no, r.yes, seen(Happening{})} {
				if before := x.This; c.meets(x) != (i == 1) || x.This != before {
					t.Errorf("%d: %s: occasion %d: met is %v", protocol, r.doc, i, i != 1)
				}
			}
		}
	}
}

// Some fields mean something else for one trigger.
func TestConditionsOfOneTrigger(t *testing.T) {
	n := finder{t, newReader(t, testData(nil))}
	cow, ball, me := n.puppet("cow"), n.puppet("experience_orb"), n.puppet("player")
	struck := func(list ...loot.Entity) *occasion {
		x := seen(Happening{}, me)
		x.victims = list
		return x
	}
	const moo = `{"type":"entity_properties","entity":"this","predicate":{"type":"cow"}}`
	for _, c := range []struct {
		trigger key.Key
		doc     string
		yes, no *occasion
	}{
		{"minecraft:channeled_lightning", `{"victims":[` + moo + `,` + moo + `]}`, struck(ball, cow), struck(ball, ball)},
		{"minecraft:channeled_lightning", `{"victims":[` + moo + `,{"entity_type":"experience_orb"}]}`, struck(ball, cow), struck(cow, cow)},
		{"minecraft:killed_by_arrow", `{"victims":[` + moo + `,` + moo + `]}`, struck(cow, cow), struck(ball, cow)},
		{"minecraft:lightning_strike", `{"bystander":` + moo + `}`, struck(ball, cow), struck(ball, ball)}, {"minecraft:lightning_strike", `{"bystander":` + moo + `}`, struck(cow), struck()},
		{"minecraft:used_ender_eye", `{"distance":{"min":5}}`, seen(Happening{Number: number(5)}, me), seen(Happening{Number: number(4)}, me)},
		{"minecraft:used_ender_eye", `{"distance":5}`, seen(Happening{Number: number(5)}, me), seen(Happening{Start: &geom.Vec3{X: 5}}, me)},
	} {
		if m := n.read(c.trigger, c.doc).meets; !m(c.yes) || m(c.no) || m(seen(Happening{})) {
			t.Errorf("%s: %s: met by the right one: %v, by the other: %v", c.trigger, c.doc, m(c.yes), m(c.no))
		}
	}
}

// Conditions about an entity come as a list, as one condition, as the name of a file or as a predicate alone.
func TestSpellings(t *testing.T) {
	files := map[string]string{
		"data/a/predicate/old.json": `{"condition":"entity_properties","entity":"this","predicate":{"type":"cow"}}`,
		"data/a/predicate/new.json": `{"type":"entity_properties","entity":"this","predicate":{"entity_type":"cow"}}`,
	}
	for _, c := range []struct {
		protocol int32
		doc      string
		mistake  string
	}{
		{776, `[{"condition":"entity_properties","entity":"this","predicate":{"type":"cow"}}]`, ""},
		{776, `{"condition":"entity_properties","entity":"this","predicate":{"type":"cow"}}`, ""},
		{776, `{"type":"cow"}`, ""},
		{776, `"a:old"`, ""},
		{776, `["a:old"]`, ""},
		{776, `{"type":"entity_properties","entity":"this","predicate":{"type":"cow"}}`, `has no "entity_properties"`},
		{777, `[{"type":"entity_properties","entity":"this","predicate":{"entity_type":"cow"}}]`, ""},
		{777, `{"type":"minecraft:entity_properties","entity":"this","predicate":{"minecraft:entity_type":"cow"}}`, ""},
		{777, `{"entity_type":"cow"}`, ""},
		{777, `"a:new"`, ""},
		{777, `{"type":"cow"}`, `unknown condition "minecraft:cow"`},
		{777, `{"condition":"entity_properties","entity":"this","predicate":{"entity_type":"cow"}}`, "unknown entity condition"},
		{777, `"a:missing"`, "no such file"},
	} {
		d := testData(files)
		d.Version.Protocol = c.protocol
		n := finder{t, newReader(t, d)}
		f, err := datafile.Parse([]byte(`{"entity":` + c.doc + `}`))
		if err != nil {
			t.Fatal(err)
		}
		got := n.r.conditions("minecraft:tick", f)
		if c.mistake != "" {
			if f.Err() == nil || !strings.Contains(f.Err().Error(), c.mistake) {
				t.Errorf("%d: %s: %v", c.protocol, c.doc, f.Err())
			}
			continue
		}
		cow, me := n.puppet("cow"), n.puppet("player")
		if f.Err() != nil || !got.meets(seen(Happening{}, me, cow)) || got.meets(seen(Happening{}, cow, me)) {
			t.Errorf("%d: %s: wrong answer, %v", c.protocol, c.doc, f.Err())
		}
	}
}

// Real criteria of every version with what meets them, and with what comes close.
func TestPackConditions(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		n := finder{t, newReader(t, d)}
		tr, err := n.r.tree(nil)
		if err != nil {
			t.Fatal(err)
		}
		me, far := n.puppet("player"), n.puppet("skeleton")
		far.at = geom.Vec3{X: 30, Y: 3, Z: 40}
		at := func(p *puppet, where key.Key, y float64) *puppet {
			q := *p
			q.stage, q.at.Y = &stage{name: where, biome: n.id("worldgen/biome", "plains")}, y
			return &q
		}
		wearing := func(slot, name string) *puppet {
			q := at(me, overworld, 65)
			q.gear, q.ground, q.stage.at, q.stage.state = map[string]item.Stack{slot: n.stack(name, 1)}, true, geom.BlockPos{Y: 64}, *n.state("powder_snow")
			return q
		}
		click := func(state, with string) *occasion {
			x := seen(Happening{Item: n.stack(with, 1), State: n.state(state)}, me)
			x.World = &stage{state: *n.state(state)}
			return x
		}
		hit := func(h Happening, kind string, direct string, who ...*puppet) *occasion {
			x := seen(h, append([]*puppet{me}, who...)...)
			x.Damage, x.DamageType, x.Attacker, x.Direct = true, n.id("damage_type", kind), me, n.puppet(direct)
			return x
		}
		shot := func(names ...string) *occasion {
			x := seen(Happening{Item: n.stack("crossbow", 1), Number: number(1)}, me)
			for _, name := range names {
				x.victims = append(x.victims, n.puppet(name))
			}
			return x
		}
		riding := func(vehicle string, others ...string) *occasion {
			p := *me
			p.mount = n.puppet(vehicle)
			for _, name := range others {
				p.mount.riders = append(p.mount.riders, n.puppet(name))
			}
			return seen(Happening{}, &p)
		}
		made := func(recipe key.Key, items ...string) *occasion {
			h := Happening{Name: recipe}
			for _, name := range items {
				h.Items = append(h.Items, n.stack(name, 1))
			}
			return seen(h, me)
		}
		affected := func(without registry.ID) *occasion {
			x := seen(Happening{}, me)
			x.effect = func(id registry.ID) (Effect, bool) { return Effect{Ticks: 1}, id != without }
			return x
		}
		baby := *n.puppet("piglin")
		baby.baby = true
		calm := n.puppet("piglin")

		for _, c := range []struct {
			advancement key.Key
			criterion   string
			yes, no     *occasion
		}{
			{"story/mine_stone", "get_stone", seen(Happening{Item: n.stack("cobblestone", 1)}, me), seen(Happening{Item: n.stack("dirt", 1)}, me)},
			{"story/enter_the_nether", "entered_nether", seen(Happening{Name: nether, From: overworld}, me), seen(Happening{Name: end, From: overworld}, me)},
			{"story/deflect_arrow", "deflected_projectile", hit(Happening{Blocked: true}, "arrow", "arrow"), hit(Happening{Taken: 3}, "arrow", "arrow")},
			{"story/deflect_arrow", "deflected_projectile", hit(Happening{Blocked: true}, "arrow", "arrow"), hit(Happening{Blocked: true}, "mob_attack", "zombie")},
			{"nether/return_to_sender", "killed_ghast", hit(Happening{}, "fireball", "fireball", n.puppet("ghast")), hit(Happening{}, "arrow", "arrow", n.puppet("ghast"))},
			{"nether/uneasy_alliance", "killed_ghast", seen(Happening{}, me, at(n.puppet("ghast"), overworld, 70)), seen(Happening{}, me, at(n.puppet("ghast"), nether, 70))},
			{"nether/fast_travel", "travelled", seen(Happening{Start: &geom.Vec3{X: 7000}}, me), seen(Happening{Start: &geom.Vec3{X: 6999, Y: 6999}}, me)},
			{"nether/charge_respawn_anchor", "charge_respawn_anchor", click("respawn_anchor[charges=4]", "glowstone"), click("respawn_anchor[charges=3]", "glowstone")},
			{"nether/distract_piglin", "distract_piglin_directly", seen(Happening{Item: n.stack("gold_ingot", 1)}, me, calm), seen(Happening{Item: n.stack("gold_ingot", 1)}, me, &baby)},
			{"nether/distract_piglin", "distract_piglin_directly", seen(Happening{Item: n.stack("gold_ingot", 1)}, wearing("head", "iron_helmet"), calm), seen(Happening{Item: n.stack("gold_ingot", 1)}, wearing("head", "golden_helmet"), calm)},
			{"nether/all_effects", "all_effects", affected(registry.None), affected(n.id("mob_effect", "speed"))},
			{"end/levitate", "levitated", seen(Happening{Start: &geom.Vec3{Y: 50}}, me), seen(Happening{Start: &geom.Vec3{X: 90, Y: 49}}, me)},
			{"adventure/sniper_duel", "killed_skeleton", hit(Happening{}, "arrow", "arrow", far), hit(Happening{}, "arrow", "arrow", n.puppet("skeleton"))},
			{"adventure/bullseye", "bullseye", seen(Happening{Number: number(15)}, me, far), seen(Happening{Number: number(14)}, me, far)},
			{"adventure/two_birds_one_arrow", "two_birds", shot("phantom", "cow", "phantom"), shot("phantom", "cow")},
			{"adventure/walk_on_powder_snow_with_leather_boots", "walk_on_powder_snow_with_leather_boots", seen(Happening{}, wearing("feet", "leather_boots")), seen(Happening{}, wearing("feet", "iron_boots"))},
			{"adventure/overoverkill", "overoverkill", smash(n, 100, "mace"), smash(n, 100, "stick")},
			{"adventure/overoverkill", "overoverkill", smash(n, 100, "mace"), smash(n, 99, "mace")},
			{"adventure/heart_transplanter", "place_creaking_heart_awake", click("creaking_heart[creaking_heart_state=awake]", "creaking_heart"), click("creaking_heart[creaking_heart_state=dormant]", "creaking_heart")},
			{"adventure/trade_at_world_height", "trade_at_world_height", seen(Happening{}, at(me, overworld, 319)), seen(Happening{}, at(me, overworld, 318))},
			{"adventure/fall_from_world_height", "fall_from_world_height", falling(at(me, overworld, -60), 320), falling(at(me, overworld, -58), 330)},
			{"adventure/craft_decorated_pot_using_only_sherds", "pot_crafted_using_only_sherds", made("minecraft:decorated_pot", "angler_pottery_sherd", "angler_pottery_sherd", "arms_up_pottery_sherd", "brewer_pottery_sherd"),
				made("minecraft:decorated_pot", "angler_pottery_sherd", "angler_pottery_sherd", "arms_up_pottery_sherd", "brick")},
			{"adventure/salvage_sherd", "desert_well", seen(Happening{Name: "minecraft:archaeology/desert_well"}, me), seen(Happening{Name: "minecraft:archaeology/desert_pyramid"}, me)},
			{"husbandry/wax_on", "wax_on", click("copper_block", "honeycomb"), click("waxed_copper_block", "honeycomb")},
			{"husbandry/ride_a_boat_with_a_goat", "ride_a_boat_with_a_goat", riding("oak_boat", "player", "goat"), riding("oak_boat", "player")},
			{"husbandry/froglights", "froglights", made("", "ochre_froglight", "verdant_froglight", "pearlescent_froglight"), made("", "ochre_froglight", "verdant_froglight")},
			{"husbandry/fishy_business", "cod", seen(Happening{Item: n.stack("cod", 1), Items: []item.Stack{n.stack("fishing_rod", 1)}}, me), seen(Happening{Item: n.stack("stick", 1)}, me)},
		} {
			a := tr.byName[key.MC(string(c.advancement))]
			if a == nil {
				t.Errorf("no advancement %s", c.advancement)
				continue
			}
			i := slices.IndexFunc(a.criteria, func(x criterion) bool { return x.name == c.criterion })
			if i < 0 {
				t.Errorf("%s has no criterion %s", c.advancement, c.criterion)
			} else if m := a.criteria[i].test.meets; !m(c.yes) || m(c.no) {
				t.Errorf("%s: met by the right one: %v, by the other: %v", c.advancement, m(c.yes), m(c.no))
			}
		}

		nothing, bare := seen(Happening{}), 0
		for _, c := range tr.criteria {
			if c.test.meets(nothing) {
				bare++
				doc, _ := d.Files("data/minecraft/advancement/" + strings.TrimPrefix(string(c.of.Name), "minecraft:") + ".json")
				if f, err := datafile.Parse(doc); err != nil || f.Field("criteria").Field(c.name).Field("conditions").Present() {
					t.Errorf("%s: %s is met by nothing", c.of.Name, c.name)
				}
			}
		}
		if bare == 0 {
			t.Error("every criterion has conditions")
		}
	})
}

func smash(n finder, dealt float32, with string) *occasion {
	me := n.puppet("player")
	me.gear = map[string]item.Stack{"mainhand": n.stack(with, 1)}
	x := seen(Happening{Dealt: dealt}, me)
	x.Damage, x.DamageType, x.Attacker, x.Direct = true, n.id("damage_type", "mace_smash"), me, me
	return x
}

func falling(p *puppet, from float64) *occasion {
	x := seen(Happening{Start: &geom.Vec3{Y: from}}, p)
	x.World = p.stage
	return x
}
