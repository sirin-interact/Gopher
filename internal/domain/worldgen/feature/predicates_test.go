package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestReadPredicatesOfTheGame reads every predicate and every rule in the features of the game.
func TestReadPredicatesOfTheGame(t *testing.T) {
	b := realBook(t)
	predicates, rules := map[string]int{}, map[string]int{}
	fields := map[string]bool{"predicate": true, "if_true": true, "can_place_on": true, "can_replace": true, "target_condition": true, "allowed_search_condition": true, "predicates": true}
	for _, kind := range []string{"feature", "placed_feature"} {
		walk(t, kind, func(file, field string, raw json.RawMessage) {
			var o struct {
				Type string
				Rule string `json:"predicate_type"`
			}
			if json.Unmarshal(raw, &o) != nil {
				return
			}
			if o.Rule != "" {
				rules[o.Rule]++
				if _, err := b.rule(raw); err != nil {
					t.Errorf("%s: %v", file, err)
				}
			} else if fields[field] && o.Type != "" {
				predicates[o.Type]++
				if _, err := b.predicate(raw); err != nil {
					t.Errorf("%s: %s: %v", file, field, err)
				}
			}
		})
	}
	if len(predicates) < 8 || len(rules) < 3 {
		t.Errorf("found only %v and %v", predicates, rules)
	}
}

func TestPredicates(t *testing.T) {
	b := realBook(t)
	a := flatArea(b.Facts, 0)
	for at, name := range map[[3]int32]string{
		{1, 0, 1}: "water[level=0]", {2, 0, 1}: "water[level=3]", {3, 0, 1}: "oak_slab[type=top]", {4, 0, 1}: "short_grass", {5, 0, 1}: "grass_block",
	} {
		a.Set(at[0], at[1], at[2], parse(t, b.Facts, "minecraft:"+name))
	}
	for _, c := range []struct {
		raw     string
		x, y, z int32
		want    bool
	}{
		{`{"type":"true"}`, 0, 0, 0, true},
		{`{"type":"minecraft:matching_blocks","blocks":"stone"}`, 0, -1, 0, true},
		{`{"type":"matching_blocks","blocks":["minecraft:stone","minecraft:dirt"],"offset":[0,-1,0]}`, 0, 0, 0, true},
		{`{"type":"matching_blocks","blocks":"minecraft:stone","offset":[0,-1,0]}`, 0, 1, 0, false},
		{`{"type":"matching_block_tag","tag":"minecraft:air"}`, 0, 0, 0, true},
		{`{"type":"matching_block_tag","tag":"minecraft:air"}`, 0, 400, 0, true},
		{`{"type":"matching_blocks","blocks":"minecraft:air"}`, 0, 400, 0, false}, // void_air
		{`{"type":"matching_fluids","fluids":"minecraft:water"}`, 1, 0, 1, true},
		{`{"type":"matching_fluids","fluids":"minecraft:water"}`, 2, 0, 1, true},
		{`{"type":"matching_fluids","fluids":["minecraft:lava"]}`, 2, 0, 1, false},
		{`{"type":"matching_fluids","fluids":"#minecraft:water","state":{"source":"true"}}`, 2, 0, 1, false},
		{`{"type":"matching_fluids","fluids":"#minecraft:water","state":{"source":"true"}}`, 1, 0, 1, true},
		{`{"type":"matching_fluids","fluids":"#minecraft:water"}`, 0, 0, 1, false},
		{`{"type":"has_sturdy_face","direction":"up"}`, 3, 0, 1, true},
		{`{"type":"has_sturdy_face","direction":"down"}`, 3, 0, 1, false},
		{`{"type":"has_sturdy_face","direction":"north","offset":[2,0,0]}`, 3, 0, 1, true},
		{`{"type":"solid"}`, 4, 0, 1, false},
		{`{"type":"solid"}`, 5, 0, 1, true},
		{`{"type":"replaceable"}`, 4, 0, 1, true},
		{`{"type":"replaceable"}`, 5, 0, 1, false},
		{`{"type":"inside_world_bounds","offset":[0,-1,0]}`, 0, -64, 0, false},
		{`{"type":"inside_world_bounds","offset":[0,-1,0]}`, 0, 320, 0, true},
		{`{"type":"height_range","min_inclusive":{"above_bottom":4},"max_inclusive":{"absolute":10}}`, 0, -60, 0, true},
		{`{"type":"height_range","min_inclusive":{"above_bottom":4},"max_inclusive":{"absolute":10}}`, 0, 11, 0, false},
		{`{"type":"below_heightmap","heightmap":"OCEAN_FLOOR"}`, 5, 0, 1, true},
		{`{"type":"below_heightmap","heightmap":"OCEAN_FLOOR"}`, 5, 1, 1, false},
		{`{"type":"below_heightmap","heightmap":"OCEAN_FLOOR_WG"}`, 5, 0, 1, false},
		{`{"type":"volume_match","match":{"type":"matching_blocks","blocks":"stone"},"min":[-1,-2,-1],"max":[1,-1,1]}`, 0, 0, 0, true},
		{`{"type":"volume_match","match":{"type":"matching_blocks","blocks":"stone"},"min":[-1,-2,-1],"max":[1,0,1]}`, 0, 0, 0, false},
		{`{"type":"not","predicate":{"type":"solid"}}`, 5, 0, 1, false},
		{`{"type":"not","predicate":{"type":"solid","offset":[1,0,0]}}`, 5, 0, 1, true},
		{`{"type":"not","predicate":{"type":"inside_world_bounds"}}`, 5, 0, 1, false},
		{`{"type":"all_of","predicates":[]}`, 0, 0, 0, true},
		{`{"type":"any_of","predicates":[]}`, 0, 0, 0, false},
		{`{"type":"all_of","predicates":[{"type":"solid"},{"type":"matching_blocks","blocks":"grass_block"},{"type":"inside_world_bounds"}]}`, 5, 0, 1, true},
		{`{"type":"all_of","predicates":[{"type":"solid"},{"type":"matching_blocks","blocks":"stone"},{"type":"inside_world_bounds"}]}`, 5, 0, 1, false},
		{`{"type":"any_of","predicates":[{"type":"replaceable"},{"type":"matching_blocks","blocks":"stone"},{"type":"matching_blocks","blocks":"stone","offset":[0,-1,0]}]}`, 5, 0, 1, true},
		{`{"type":"any_of","predicates":[{"type":"replaceable"},{"type":"all_of","predicates":[{"type":"solid"},{"type":"solid","offset":[0,1,0]}]}]}`, 5, 0, 1, false},
	} {
		p, err := b.predicate(json.RawMessage(c.raw))
		if err != nil {
			t.Errorf("%s: %v", c.raw, err)
			continue
		}
		if got := p.test(a, c.x, c.y, c.z); got != c.want {
			t.Errorf("%s at %d %d %d: got %v", c.raw, c.x, c.y, c.z, got)
		}
		if n := testing.AllocsPerRun(10, func() { p.test(a, c.x, c.y, c.z) }); n > 0 {
			t.Errorf("%s: %v allocations", c.raw, n)
		}
	}
	for _, raw := range []string{
		`{"type":"luck"}`, `{"type":"solid","blocks":"stone"}`, `{"type":"matching_blocks","blocks":"cheese"}`, `{"type":"has_sturdy_face","direction":"in"}`,
		`{"type":"below_heightmap","heightmap":"X"}`, `{"type":"not"}`, `{"type":"all_of","predicates":[{"type":"luck"}]}`, `{"type":"matching_fluids","fluids":"milk"}`,
	} {
		if _, err := b.predicate(json.RawMessage(raw)); err == nil {
			t.Errorf("%s is no mistake", raw)
		}
	}
}

// numbers is a source that gives always the same and counts how often it is asked.
type numbers struct {
	random.Source
	value float32
	asked int
}

func (n *numbers) Float() float32 { n.asked++; return n.value }

func TestRules(t *testing.T) {
	b := realBook(t)
	a := flatArea(b.Facts, 0)
	stone, deep := parse(t, b.Facts, "minecraft:stone"), parse(t, b.Facts, "minecraft:deepslate[axis=x]")
	for _, c := range []struct {
		raw   string
		s     State
		want  bool
		asked int
	}{
		{`{"predicate_type":"minecraft:always_true"}`, stone, true, 0},
		{`{"predicate_type":"block_match","block":"minecraft:stone"}`, stone, true, 0},
		{`{"predicate_type":"block_match","block":"minecraft:deepslate"}`, deep, true, 0},
		{`{"predicate_type":"blockstate_match","block_state":"minecraft:deepslate"}`, deep, false, 0},
		{`{"predicate_type":"blockstate_match","block_state":{"id":"minecraft:deepslate","properties":{"axis":"x"}}}`, deep, true, 0},
		{`{"predicate_type":"tag_match","tag":"minecraft:deepslate_ore_replaceables"}`, deep, true, 0},
		{`{"predicate_type":"random_block_match","block":"minecraft:stone","probability":0.5}`, stone, false, 1},
		{`{"predicate_type":"random_block_match","block":"minecraft:stone","probability":0.6}`, stone, true, 1},
		{`{"predicate_type":"random_block_match","block":"minecraft:stone","probability":0.6}`, deep, false, 0},
		{`{"predicate_type":"random_blockstate_match","block_state":"minecraft:stone","probability":1}`, stone, true, 1},
		{`{"predicate_type":"height_match","min_inclusive":{"absolute":5},"max_inclusive":{"below_top":0}}`, stone, true, 0},
		{`{"predicate_type":"height_match","min_inclusive":{"absolute":6},"max_inclusive":{"below_top":0}}`, stone, false, 0},
		{`{"predicate_type":"not","rule":{"predicate_type":"block_match","block":"minecraft:stone"}}`, stone, false, 0},
		{`{"predicate_type":"not","rule":{"predicate_type":"random_block_match","block":"minecraft:stone","probability":0.6}}`, stone, false, 1},
		{`{"predicate_type":"any_of","rules":[{"predicate_type":"always_true"},{"predicate_type":"random_block_match","block":"minecraft:stone","probability":0.6}]}`, stone, true, 0},
		{`{"predicate_type":"all_of","rules":[{"predicate_type":"block_match","block":"minecraft:dirt"},{"predicate_type":"random_block_match","block":"minecraft:stone","probability":0.6}]}`, stone, false, 0},
	} {
		r, err := b.rule(json.RawMessage(c.raw))
		if err != nil {
			t.Errorf("%s: %v", c.raw, err)
			continue
		}
		d := &numbers{value: 0.5}
		if got := r.matches(a, c.s, 5, d); got != c.want || d.asked != c.asked {
			t.Errorf("%s: got %v with %d numbers, want %v with %d", c.raw, got, d.asked, c.want, c.asked)
		}
	}
}
