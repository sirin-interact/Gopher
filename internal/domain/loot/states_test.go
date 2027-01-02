package loot

import (
	"maps"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// packed is a world of one block, with files of a datapack.
func packed(t *testing.T, files map[string]string, f func(t *testing.T, l *Tables, state func(string) registry.State)) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		if d.Version.Protocol < 777 {
			t.Skip("the version has no such files")
		}
		was := d.Files
		d.Files = func(path string) ([]byte, bool) {
			if doc, ok := files[strings.TrimSuffix(strings.TrimPrefix(path, "data/"), ".json")]; ok {
				return []byte(doc), true
			}
			return was(path)
		}
		f(t, tables(t, d), func(text string) registry.State {
			s, err := d.ParseState(text)
			if err != nil {
				t.Fatal(err)
			}
			return s
		})
	})
}

func TestStatesOfFiles(t *testing.T) {
	files := map[string]string{"my/worldgen/block_state_provider/gold": `{"id":"minecraft:gold_block"}`, "my/worldgen/block_state_provider/round": `"my:round"`}
	packed(t, files, func(t *testing.T, l *Tables, state func(string) registry.State) {
		for _, c := range []struct {
			doc, on string
			want    []string // every state that comes up, nothing when there is none
		}{
			{`{"id":"minecraft:oak_log","properties":{"axis":"x"}}`, "stone", []string{"oak_log[axis=x]"}},
			{`"my:gold"`, "stone", []string{"gold_block"}},
			{`{"type":"minecraft:simple","state":{"id":"minecraft:dirt"}}`, "stone", []string{"dirt"}},
			{`{"type":"minecraft:copy_properties","source":{"id":"minecraft:stripped_oak_log"}}`, "oak_log[axis=z]", []string{"stripped_oak_log[axis=z]"}},
			{`{"type":"minecraft:copy_properties","source":{"id":"minecraft:oak_stairs"}}`, "oak_log[axis=z]", []string{"oak_stairs"}},
			{`{"type":"minecraft:weighted","entries":[{"data":{"id":"minecraft:dirt"},"weight":3},{"data":{"id":"minecraft:clay"}},{"data":{"id":"minecraft:sand"},"weight":0}]}`, "stone", []string{"dirt", "clay"}},
			{`{"type":"minecraft:random_block","blocks":["minecraft:dirt","minecraft:clay"]}`, "stone", []string{"dirt", "clay"}},
			{`{"type":"minecraft:random_block","blocks":[]}`, "stone", nil},
			{`{"type":"minecraft:randomized_int","source":{"id":"minecraft:wheat"},"property":"age","values":{"type":"minecraft:uniform","min_inclusive":2,"max_inclusive":4}}`, "stone",
				[]string{"wheat[age=2]", "wheat[age=3]", "wheat[age=4]"}},
			{`{"type":"minecraft:randomized_int","source":{"type":"minecraft:rule_based","rules":[]},"property":"age","values":5}`, "wheat[age=1]", []string{"wheat[age=5]"}},
			{`{"type":"minecraft:rotated","state":{"id":"minecraft:oak_log"}}`, "stone", []string{"oak_log[axis=x]", "oak_log[axis=y]", "oak_log[axis=z]"}},
			{`{"type":"minecraft:rotated","state":{"id":"minecraft:oak_log"},"direction":"north"}`, "stone", []string{"oak_log[axis=z]"}},
			{`{"type":"minecraft:rotated","state":{"id":"minecraft:furnace"},"direction":"west"}`, "stone", []string{"furnace[facing=west]"}},
			{`{"type":"minecraft:rotated","state":{"id":"minecraft:furnace"}}`, "stone", []string{"furnace[facing=north]", "furnace[facing=south]", "furnace[facing=west]", "furnace[facing=east]"}},
			{`{"type":"minecraft:rotated","state":{"id":"minecraft:furnace","properties":{"facing":"west"}},"direction":"up"}`, "stone", []string{"furnace[facing=west]"}},
			{`{"type":"minecraft:rule_based","rules":[{"if_true":{"type":"minecraft:matching_blocks","blocks":"minecraft:dirt"},"then":{"id":"minecraft:clay"}}]}`, "dirt", []string{"clay"}},
			{`{"type":"minecraft:rule_based","rules":[{"if_true":{"type":"minecraft:matching_blocks","blocks":"minecraft:dirt"},"then":{"id":"minecraft:clay"}}]}`, "stone", nil},
			{`{"type":"minecraft:rule_based","rules":[],"fallback":{"id":"minecraft:clay"}}`, "stone", []string{"clay"}},
			{`{"type":"minecraft:noise","seed":1,"noise":{"firstOctave":0,"amplitudes":[1]},"scale":1,"states":[{"id":"minecraft:dirt"},{"id":"minecraft:clay"}]}`, "stone", []string{"dirt", "clay"}},
			{`{"type":"minecraft:simple","state":"minecraft:oak_log"}`, "stone", []string{"oak_log[axis=y]"}},
			{`{"type":"minecraft:copy_properties","source":"minecraft:stripped_oak_log"}`, "oak_log[axis=z]", []string{"stripped_oak_log[axis=z]"}},
			{`{"type":"minecraft:weighted","entries":[{"data":"minecraft:gold_block","weight":1}]}`, "stone", []string{"gold_block"}},
			{`{"type":"minecraft:dual_noise","variety":2,"states":["minecraft:dirt","clay"]}`, "stone", []string{"dirt", "clay"}},
			{`{"type":"minecraft:dual_noise","variety":{"min_inclusive":1,"max_inclusive":2},"states":["minecraft:dirt","clay"]}`, "stone", []string{"dirt", "clay"}},
			{`{"type":"minecraft:noise_threshold","threshold":-0.2,"high_chance":0.5,"default_state":"minecraft:sand","low_states":["minecraft:dirt"],"high_states":["minecraft:clay"]}`, "stone", []string{"dirt", "sand", "clay"}},
		} {
			doc, err := datafile.Parse([]byte(c.doc))
			if err != nil {
				t.Fatal(err)
			}
			from := l.parser.states(doc)
			if err := doc.Err(); err != nil {
				t.Errorf("%s: %v", c.doc, err)
				continue
			}
			got, want, r := map[registry.State]bool{}, map[registry.State]bool{}, newRand()
			for i := range int32(200) {
				if s, ok := from(r, place{state: state(c.on)}, geom.BlockPos{X: 7 * i, Z: 5 * i}); ok {
					got[s] = true
				}
			}
			for _, text := range c.want {
				want[state(text)] = true
			}
			if !maps.Equal(got, want) {
				t.Errorf("%s on %s gives %d states, want %q", c.doc, c.on, len(got), c.want)
			}
		}
		for _, bad := range []string{
			`{"id":"minecraft:nothing"}`, `{"type":"minecraft:odd"}`, `"my:gone"`, `"my:round"`, `{"type":"minecraft:weighted","entries":[]}`, `{"type":"minecraft:noise","states":[]}`,
			`{"type":"minecraft:rotated","state":{"id":"minecraft:oak_log"},"direction":"left"}`, `[]`, `5`, `{}`, `{"type":"minecraft:simple","state":"minecraft:nothing"}`,
			`{"type":"minecraft:random_block","blocks":["minecraft:nothing"]}`, `{"type":"minecraft:rule_based","rules":[],"fallback":"my:gone"}`,
			`{"type":"minecraft:randomized_int","source":{"id":"minecraft:wheat"},"property":"age","values":{"type":"minecraft:uniform","min_inclusive":4,"max_inclusive":2}}`,
		} {
			doc, err := datafile.Parse([]byte(bad))
			if err != nil {
				t.Fatal(err)
			}
			from := l.parser.states(doc)
			if doc.Err() == nil {
				t.Errorf("%s is taken", bad)
			}
			if _, ok := from(newRand(), place{state: state("stone")}, geom.BlockPos{}); ok {
				t.Errorf("%s has a block", bad)
			}
		}
	})
}

// Official servers put these blocks, each version with its names for the choices. Before 26.3 they turn an axis only, and 1.21.11 knows no rules.
func TestBlocksOfEnchantments(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l, short, ruled, r := tables(t, d), d.Version.Protocol >= shortNames, d.Version.Protocol >= 775, newRand()
		state := func(text string) registry.State {
			s, err := d.ParseState(text)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		block := func(name string) string { return `{"Name":"minecraft:` + name + `"}` }
		of := func(old, now string) string {
			if short {
				return `{"type":"minecraft:` + now + `",`
			}
			return `{"type":"minecraft:` + old + `",`
		}
		drawn := func(what string, at geom.BlockPos) (map[registry.State]int, error) {
			doc, err := datafile.Parse([]byte(`{"offset":[0,0,0],"block_state":` + what + `}`))
			if err != nil {
				t.Fatal(err)
			}
			make, _ := l.parser.ground(doc, "minecraft:replace_block")
			g, n := make(1), map[registry.State]int{}
			for range 600 {
				if s, ok := g.At(r, place{state: state("stone")}, at); ok {
					n[s]++
				}
			}
			return n, doc.Err()
		}
		noise, states := `"seed":1,"scale":1,"noise":{"firstOctave":-2,"amplitudes":[1]},`, `"states":[`+block("dirt")+`,`+block("clay")+`,`+block("sand")+`]}`
		for what, want := range map[string][]string{
			of("simple_state_provider", "simple") + `"state":` + block("gold_block") + `}`:                                                                             {"gold_block"},
			of("weighted_state_provider", "weighted") + `"entries":[{"weight":1,"data":` + block("dirt") + `},{"weight":3,"data":` + block("clay") + `}]}`:             {"dirt", "clay"},
			of("rotated_block_provider", "rotated") + `"state":` + map[bool]string{true: `{"id":"minecraft:oak_log"}`, false: block("oak_log")}[short] + `}`:           {"oak_log[axis=x]", "oak_log[axis=y]", "oak_log[axis=z]"},
			of("rotated_block_provider", "rotated") + `"state":` + map[bool]string{true: `{"id":"minecraft:oak_stairs"}`, false: block("oak_stairs")}[short] + `}`:     map[bool][]string{true: {"oak_stairs[facing=north]", "oak_stairs[facing=south]", "oak_stairs[facing=west]", "oak_stairs[facing=east]"}, false: {"oak_stairs"}}[short],
			of("rule_based_state_provider", "rule_based") + `"rules":[],"fallback":` + of("simple_state_provider", "simple") + `"state":` + block("gold_block") + `}}`: map[bool][]string{true: {"gold_block"}}[ruled],
			of("rule_based_state_provider", "rule_based") + `"rules":[]}`:                                                                                              nil,
		} {
			got, err := drawn(what, geom.BlockPos{})
			if known := ruled || !strings.Contains(what, "rule_based"); len(got) != len(want) || (err == nil) != known {
				t.Errorf("%s puts %d blocks, %v", what, len(got), err)
			}
			for _, text := range want {
				if got[state(text)] == 0 {
					t.Errorf("%s never puts %s", what, text)
				}
			}
		}
		for _, kind := range [][2]string{{"noise_provider", "noise"}, {"dual_noise_provider", "dual_noise"}} {
			seen := map[registry.State]bool{}
			for i := range int32(50) {
				got, err := drawn(of(kind[0], kind[1])+noise+`"slow_scale":1,"slow_noise":{"firstOctave":-3,"amplitudes":[1]},"variety":[1,3],`+states, geom.BlockPos{X: 9 * i, Z: 5 * i})
				if err != nil || len(got) != 1 {
					t.Fatalf("%s puts %d blocks at one place, %v", kind[1], len(got), err)
				}
				for s := range got {
					seen[s] = true
				}
			}
			if len(seen) != 3 {
				t.Errorf("%s puts %d of 3 blocks", kind[1], len(seen))
			}
		}
		for _, other := range []string{`"my:file"`, `{"id":"minecraft:gold_block"}`, `{"type":"minecraft:simple","state":` + block("gold_block") + `}`} {
			doc, _ := datafile.Parse([]byte(other))
			if other != `"my:file"` || !short { // which is not there
				if l.parser.states(doc); (doc.Err() == nil) != short {
					t.Errorf("%s: %v", other, doc.Err())
				}
			}
		}
		doc, _ := datafile.Parse([]byte(of("odd", "simple_state_provider") + `"state":` + block("gold_block") + `}`))
		if l.parser.states(doc); doc.Err() == nil {
			t.Error("a name of another version is taken")
		}
	})
}

func TestStatesOfTheGame(t *testing.T) {
	packed(t, nil, func(t *testing.T, l *Tables, state func(string) registry.State) {
		d, seen := l.parser.items.Data, map[key.Key]bool{}
		files := d.List("data/minecraft/" + stateFolder + "/")
		for _, path := range files {
			doc, _ := d.File(path)
			n, err := datafile.Parse(doc)
			if err != nil {
				t.Fatal(err)
			}
			from, r := l.parser.states(n), newRand()
			if err := n.Err(); err != nil {
				t.Errorf("%s: %v", path, err)
			}
			for range 200 {
				if s, ok := from(r, place{state: state("stone")}, geom.BlockPos{}); ok {
					seen[d.BlockOf(s).Key] = true
				}
			}
		}
		for _, name := range []key.Key{"minecraft:dandelion", "minecraft:cave_vines", "minecraft:cave_vines_plant", "minecraft:dirt"} {
			if !seen[name] {
				t.Errorf("none of %d files gives %s", len(files), name)
			}
		}
	})
}

func TestNumbersOfTheGeneration(t *testing.T) {
	l := inlineTables(t)
	parse := func(doc string) datafile.Node {
		n, err := datafile.Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for doc, want := range map[string][2]int32{
		`3`: {3, 3}, `{"type":"constant","value":4}`: {4, 4}, `{"type":"uniform","min_inclusive":-1,"max_inclusive":2}`: {-1, 2}, `{"type":"biased_to_bottom","min_inclusive":1,"max_inclusive":3}`: {1, 3},
		`{"type":"clamped","source":{"type":"uniform","min_inclusive":0,"max_inclusive":9},"min_inclusive":2,"max_inclusive":5}`: {2, 5},
		`{"type":"clamped_normal","mean":3,"deviation":4,"min_inclusive":0,"max_inclusive":6}`:                                   {0, 6},
		`{"type":"weighted_list","distribution":[{"data":7,"weight":1},{"data":{"type":"constant","value":9},"weight":2}]}`:      {7, 9},
		`{"type":"uniform","min_inclusive":-2147483648,"max_inclusive":2147483647}`:                                              {-2147483648, 2147483647},
		`{"type":"very_biased_to_bottom","min_inclusive":2,"max_inclusive":5}`:                                                   {2, 5},
		`{"type":"trapezoid","min":-3,"max":3,"plateau":0}`:                                                                      {-3, 3},
		`{"type":"trapezoid","min":0,"max":4,"plateau":9}`:                                                                       {0, 4},
	} {
		n, r := parse(doc), newRand()
		f := l.parser.rolled(n)
		if err := n.Err(); err != nil {
			t.Errorf("%s: %v", doc, err)
			continue
		}
		low, high := f(r), f(r)
		for range 3000 {
			v := f(r)
			low, high = min(low, v), max(high, v)
		}
		if low < want[0] || high > want[1] || want[1]-want[0] < 100 && want[0] < want[1] && want[1]-want[0] >= 0 && (low != want[0] || high != want[1]) {
			t.Errorf("%s gives %d to %d, want %v", doc, low, high, want)
		}
	}
	for doc, want := range map[string][2]float32{
		`0.5`: {0.5, 0.5}, `{"type":"constant","value":2}`: {2, 2}, `{"type":"uniform","min_inclusive":1,"max_exclusive":2}`: {1, 2},
		`{"type":"trapezoid","min":0,"max":4,"plateau":2}`: {0, 4}, `{"type":"clamped_normal","mean":1,"deviation":3,"min":0,"max":2}`: {0, 2},
	} {
		n, r := parse(doc), newRand()
		f := l.parser.fractionOf(n)
		if err := n.Err(); err != nil {
			t.Errorf("%s: %v", doc, err)
			continue
		}
		low, high := f(r), f(r)
		for range 3000 {
			v := f(r)
			low, high = min(low, v), max(high, v)
		}
		if near := (want[1] - want[0]) / 10; low < want[0] || high > want[1] || low > want[0]+near || high < want[1]-near {
			t.Errorf("%s gives %v to %v, want %v", doc, low, high, want)
		}
	}
}

func TestBehaviourFiles(t *testing.T) {
	files := map[string]string{
		"my/dispense_behavior/throw": `[{"type":"minecraft:shoot_projectile","power":2.5,"uncertainty":3,"scale":0.9,"offset":[0.25,-0.5,1],
			"sound":{"sound":{"sound_id":"my:whizz","range":20},"volume":{"type":"minecraft:uniform","min_inclusive":2,"max_exclusive":3},"pitch":0.5}},
			{"type":"minecraft:transform_block","transformer":"my:cut"}]`,
		"my/dispense_behavior/plain":  `[{"type":"shoot_projectile","power":1,"uncertainty":0,"scale":0.7,"offset":[0,0,0]}]`,
		"my/dispense_behavior/broken": `[{"type":"minecraft:drop_item"},{"type":"minecraft:shoot_projectile","power":"much"}]`,
		"my/block_transformer/cut": `[{"block_state_provider":{"id":"minecraft:dirt"},"disallowed_faces":["up","east"],"sound":"minecraft:item.axe.strip","particle":"wax_off","loot":"my:chips",
			"drop_strategy":"clicked_face","item_damage_per_use":3,"consume_on_use":false,"update_from_neighbors":false,"transform_type":"copper_chest"},{"block_state_provider":{"id":"minecraft:clay"}}]`,
		"my/block_transformer/broken": `[{"block_state_provider":{"id":"minecraft:clay"}},{"block_state_provider":{"id":"minecraft:dirt"},"particle":"snow"}]`,
	}
	packed(t, files, func(t *testing.T, l *Tables, _ func(string) registry.State) {
		how, ok, err := l.Behaviour("my:throw")
		if err != nil || !ok || strings.Join(how.Kinds, " ") != "shoot_projectile transform_block" || how.Of("transform_block").Transformer != "my:cut" || how.Of("ignite") != nil {
			t.Fatalf("%+v %v %v", how, ok, err)
		}
		shot := how.Step(0)
		volume, pitch := shot.Heard(newRand())
		if shot.Power != 2.5 || shot.Uncertainty != 3 || shot.Scale != 0.9 || shot.OffsetX != 0.25 || shot.OffsetY != -0.5 || shot.OffsetZ != 1 ||
			shot.Sound != registry.None || shot.SoundName != "my:whizz" || shot.SoundRange != 20 || volume < 2 || volume >= 3 || pitch != 0.5 {
			t.Errorf("%+v, volume %v, pitch %v", shot, volume, pitch)
		}
		plain, _, err := l.Behaviour("my:plain")
		if err != nil {
			t.Fatal(err)
		}
		if volume, pitch := plain.Step(0).Heard(newRand()); plain.Steps[0].Sound != l.parser.items.Data.ID("minecraft:sound_event", "minecraft:block.dispenser.launch") || volume != 1 || pitch != 1.2 {
			t.Errorf("a shot without a sound: %+v, volume %v, pitch %v", plain.Steps[0], volume, pitch)
		}
		list, ok, err := l.Transformer("my:cut")
		if err != nil || !ok || len(list) != 2 {
			t.Fatalf("%+v %v %v", list, ok, err)
		}
		if a, b := list[0], list[1]; a.ForbiddenFaces != 1<<geom.Up|1<<geom.East || a.SoundName != "minecraft:item.axe.strip" || a.Loot != "my:chips" || a.Drop != "clicked_face" || a.Damage != 3 ||
			a.ConsumesItem || a.UpdateNeighbors || !a.BothHalves || a.LevelEvent.Number == 0 || !b.ConsumesItem || !b.UpdateNeighbors || b.BothHalves || b.Damage != 0 || b.Sound != registry.None {
			t.Errorf("%+v\n%+v", a, b)
		}
		for _, name := range []key.Key{"my:broken", "my:gone"} {
			how, has, err := l.Behaviour(name)
			list, had, wrong := l.Transformer(name)
			if how != nil || list != nil {
				t.Errorf("%s: %+v %+v", name, how, list)
			}
			if broken := name == "my:broken"; has != broken || had != broken || (err != nil) != broken || (wrong != nil) != broken {
				t.Errorf("%s: %v %v, %v %v", name, has, err, had, wrong)
			}
		}
	})
}

// TestWeightsTakeOneNumber draws from a list as if each thing was in it as often as its weight says.
func TestWeightsTakeOneNumber(t *testing.T) {
	n, err := datafile.Parse([]byte(`{"entries":[{"data":10,"weight":3},{"data":11},{"data":12,"weight":0},{"data":13,"weight":-2},{"data":14,"weight":5}]}`))
	if err != nil {
		t.Fatal(err)
	}
	all := []int32{10, 10, 10, 11, 14, 14, 14, 14, 14}
	pick, same, r := byWeight(n, "entries", datafile.Node.Int), newRand(), newRand()
	for range 1000 {
		if got, want := pick(r), all[same.IntN(len(all))]; got != want {
			t.Fatalf("drew %d, want %d", got, want)
		}
	}
	if byWeight(n, "nothing", datafile.Node.Int) != nil || n.Err() == nil {
		t.Error("drew from an empty list")
	}
}
