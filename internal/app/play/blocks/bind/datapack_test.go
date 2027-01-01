package bind

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// eachPacked runs a test in some versions with a datapack.
func eachPacked(t *testing.T, versions []string, files map[string]string, f func(*testing.T, *shop), change ...func(*blocks.Env)) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			fs := fstest.MapFS{"pack.mcmeta": {Data: []byte(`{"pack":{"min_format":1,"max_format":999}}`)}}
			for name, doc := range files {
				fs["data/"+name+".json"] = &fstest.MapFile{Data: []byte(doc)}
			}
			path := filepath.Join(dir, v)
			d, err := versionpack.Load(versionpack.Options{
				Pack: path + ".gvp", Bundle: path + ".gvpd", Datapacks: []versionpack.Datapack{{Name: "test", FS: fs}}, Warn: func(err error) { t.Error(err) },
			})
			if err != nil {
				t.Fatal(err)
			}
			table, err := block.New(d)
			if err != nil {
				t.Fatal(err)
			}
			types, err := entity.NewTypes(d)
			if err != nil {
				t.Fatal(err)
			}
			goods, err := NewGoods(table, types, quietLog{t}, 1)
			if err != nil {
				t.Fatal(err)
			}
			f(t, newShop(t, goods, change...))
		})
	}
}

var filed, behaving = []string{"26.3", "26.4.1"}, []string{"26.4.1"}

// some returns a stack from its form in a command, such as stick[lore=["x"]].
func (s *shop) some(text string, n int32) item.Stack {
	s.t.Helper()
	name, more, _ := strings.Cut(text, "[")
	parts := nbt.NewCompound()
	if more = strings.TrimSuffix(more, "]"); more != "" {
		v, err := nbt.Parse("{" + more + "}")
		if err != nil {
			s.t.Fatalf("%s: %v", text, err)
		}
		parts = v.(*nbt.Compound)
	}
	st, err := s.goods.Items.Decode(nbt.NewCompound().Put("id", "minecraft:"+name).Put("count", n).Put("components", parts))
	if err != nil {
		s.t.Fatalf("%s: %v", text, err)
	}
	return st
}

func (s *shop) storage(p geom.BlockPos) blocks.Inventory {
	s.t.Helper()
	d, ok := s.world.Column(p.Chunk()).Entity(p).Data.(*blocks.Storage)
	if !ok {
		s.t.Fatalf("%s holds nothing", s.name(p))
	}
	return d.Inventory
}

func (s *shop) gauge(p geom.BlockPos, field string) float64 {
	s.t.Helper()
	v, _ := blocks.SavedEntity(s.world.Column(p.Chunk()).Entity(p)).Get(field)
	n, ok := nbt.AsFloat64(v)
	if !ok {
		s.t.Fatalf("%s has no %s", s.name(p), field)
	}
	return n
}

func (s *shop) look(p geom.BlockPos) string {
	now, _ := s.world.Get(p)
	return strings.TrimPrefix(string(s.d.AppendState(nil, now)), "minecraft:")
}

const pick = `{"type":"minecraft:conditional","condition":{"type":"minecraft:match_block","blocks":"minecraft:blast_furnace"},"on_true":7,"on_false":70}`

func TestFuelOfDatapacks(t *testing.T) {
	eachPacked(t, filed, map[string]string{
		"minecraft/context_int_provider/cooking/time_coal": `40`,
		"my/context_int_provider/by_block":                 pick,
		"my/context_float_provider/fast":                   `4`,
		"my/context_int_provider/wild":                     `{"type":"minecraft:uniform","min_inclusive":100,"max_inclusive":200}`,
	}, func(t *testing.T, s *shop) {
		for _, c := range []struct {
			oven, fuel  string
			lasts, cook float64
			left        int32
		}{
			{"furnace", "coal", 40, 200, 1},
			{"furnace", `stick[cooking_fuel:{burn_time:"my:by_block",speed_multiplier:"my:fast"}]`, 70, 50, 1},
			{"blast_furnace", `stick[cooking_fuel:{burn_time:"my:by_block",speed_multiplier:1.0f}]`, 7, 200, 1},
			{"furnace", `stick[cooking_fuel:{burn_time:30,speed_multiplier:3.0f}]`, 30, 67, 1},
			{"furnace", `stick[cooking_fuel:{burn_time:30,speed_multiplier:-1.0f}]`, 30, 200, 1},
			{"furnace", `stick[cooking_fuel:{burn_time:30,speed_multiplier:"my:gone"}]`, 30, 200, 1},
			{"furnace", `stick[cooking_fuel:{burn_time:0,speed_multiplier:1.0f}]`, 0, 200, 2},
			{"furnace", `stick[cooking_fuel:{burn_time:-5,speed_multiplier:1.0f}]`, -5, 200, 2},
			{"furnace", `stick[cooking_fuel:{burn_time:"my:gone",speed_multiplier:1.0f}]`, 0, 200, 2},
		} {
			s.put(at, "air")
			s.put(at, c.oven)
			in := s.storage(at)
			in.Set(0, s.some("raw_iron", 8))
			fuel := s.some(c.fuel, 2)
			if left := in.Put(1, fuel); !left.Empty() {
				t.Errorf("%s has no room for %s", c.oven, c.fuel)
			}
			in.Set(1, fuel)
			s.tick()
			s.tick()
			if lasts, cook, left := s.gauge(at, "lit_total_time"), s.gauge(at, "cooking_total_time"), in.Get(1).Count; lasts != c.lasts || cook != c.cook || left != c.left {
				t.Errorf("%s in a %s burns for %v ticks and cooks in %v, and %d are left, want %v, %v and %d", c.fuel, c.oven, lasts, cook, left, c.lasts, c.cook, c.left)
			}
			if shown := strings.Contains(s.look(at), "lit=true"); shown != (c.lasts > 0) {
				t.Errorf("%s: %s", c.fuel, s.look(at))
			}
		}
		seen := map[float64]bool{}
		for range 40 {
			s.put(at, "air")
			s.put(at, "furnace")
			s.storage(at).Set(0, s.some("raw_iron", 1))
			s.storage(at).Set(1, s.some(`stick[cooking_fuel:{burn_time:"my:wild",speed_multiplier:1.0f}]`, 1))
			s.tick()
			lasts := s.gauge(at, "lit_total_time")
			if seen[lasts] = true; lasts < 100 || lasts > 200 {
				t.Fatalf("a wild fuel burns for %v ticks", lasts)
			}
		}
		if len(seen) < 10 {
			t.Errorf("a wild fuel burns for %d different times", len(seen))
		}

		// Whatever has the component has its place among the fuel.
		for text, takes := range map[string]bool{`stick[cooking_fuel:{burn_time:0,speed_multiplier:1.0f}]`: true, "coal": true, `coal["!cooking_fuel":{}]`: false, "dirt": false} {
			if got := s.goods.Book.Burns(s.some(text, 1)); got != takes {
				t.Errorf("%s has a place among the fuel: %v", text, got)
			}
		}
	})
}

// As seen on the official server: numbers follow a reload, and a name without a file counts as 0.
func TestNumbersFollowAReload(t *testing.T) {
	const coal = "data/minecraft/context_int_provider/cooking/time_coal.json"
	eachPacked(t, filed, nil, func(t *testing.T, s *shop) {
		complaints := &complaints{}
		s.goods.Log = complaints
		for _, c := range []struct {
			doc      string
			lasts    float64
			reported int
		}{{"", 1600, 0}, {"50", 50, 0}, {"gone", 0, 0}, {"{", 0, 1}, {`{"type":"minecraft:nothing"}`, 0, 2}, {"70", 70, 2}} {
			if c.doc != "" {
				d := s.d
				fresh := &registry.Fresh{Tags: d.AllTags(), List: d.Dir, File: func(path string) ([]byte, bool) {
					if path == coal {
						return []byte(c.doc), c.doc != "gone"
					}
					return d.Files(path)
				}}
				_, take, err := s.goods.Prepare(d.With(fresh))
				if err != nil {
					t.Fatal(err)
				}
				d.Renew(fresh)
				take()
			}
			s.put(at, "air")
			s.put(at, "furnace")
			s.storage(at).Set(0, s.some("raw_iron", 1))
			s.storage(at).Set(1, s.some("coal", 1))
			s.tick()
			if lasts := s.gauge(at, "lit_total_time"); lasts != c.lasts || complaints.n != c.reported {
				t.Errorf("with %q coal burns for %v ticks and %d files are reported, want %v and %d", c.doc, lasts, complaints.n, c.lasts, c.reported)
			}
		}
	})
}

// Clients in creative mode may name as many files as they like.
func TestNamesWithoutFilesAreNotKept(t *testing.T) {
	eachPacked(t, filed, nil, func(t *testing.T, s *shop) {
		s.put(at, "composter")
		for i := range 300 {
			s.me.SetHeld(false, s.some(fmt.Sprintf(`stick[compostable:{layers:"my:gone_%d"}]`, i), 1))
			s.click(at)
			if s.d.Version.Name == "26.4.1" {
				s.goods.Dispense(s.some(fmt.Sprintf(`stick[dispense_behavior:"my:gone_%d"]`, i), 1))
			}
		}
		if g := s.goods; len(g.numbers)+len(g.behaves)+len(g.changes) > 0 {
			t.Errorf("%d numbers, %d behaviours and %d transformers are kept", len(g.numbers), len(g.behaves), len(g.changes))
		}
	})
}

type complaints struct{ n int }

func (c *complaints) Warnf(string, ...any)  { c.n++ }
func (c *complaints) Errorf(string, ...any) { c.n++ }

func TestBrewingFuelOfDatapacks(t *testing.T) {
	eachPacked(t, filed, map[string]string{
		"minecraft/context_int_provider/brewing/uses_default":    `5`,
		"minecraft/context_float_provider/brewing/speed_default": `2`,
	}, func(t *testing.T, s *shop) {
		for _, c := range []struct {
			fuel       string
			uses, brew float64 // one is used up at once
			left       int32   // of two after two ticks
			lies       string
		}{
			{"blaze_powder", 4, 200, 1, ""},
			{`stick[brewing_fuel:{uses:3,speed_multiplier:3.0f}]`, 2, 134, 1, ""},
			{`stick[brewing_fuel:{uses:300,speed_multiplier:0.0f}]`, 299, 400, 1, ""},
			{`stick[brewing_fuel:{uses:0,speed_multiplier:1.0f}]`, 0, 400, 0, ""},
			{`stick[brewing_fuel:{uses:-5,speed_multiplier:1.0f}]`, -5, 400, 0, ""},
			{`stick[brewing_fuel:{uses:"my:gone",speed_multiplier:1.0f}]`, 0, 400, 0, ""},
			{`lava_bucket[max_stack_size:2,brewing_fuel:{uses:3,speed_multiplier:1.0f}]`, 2, 400, 1, "bucket"},
		} {
			s.clean()
			s.put(at, "air")
			s.put(at, "brewing_stand")
			in := s.storage(at)
			in.Set(0, s.some(`potion[potion_contents:{potion:"water"}]`, 1))
			in.Set(3, s.some("nether_wart", 1))
			in.Set(4, s.some(c.fuel, 2))
			s.tick()
			s.tick()
			uses, left := s.gauge(at, "Fuel"), in.Get(4).Count
			if brew := s.gauge(at, "total_brew_time"); uses != c.uses || brew != c.brew || left != c.left {
				t.Errorf("%s: %v uses, %v ticks, %d left, want %v, %v and %d", c.fuel, uses, brew, left, c.uses, c.brew, c.left)
			}
			if got := s.lying(); len(got) > 1 || got[c.lies] != int32(min(len(c.lies), 1)) {
				t.Errorf("%s leaves %v on the ground, want %q", c.fuel, got, c.lies)
			}
		}
		s.put(at, "air")
		s.put(at, "brewing_stand")
		s.storage(at).Set(4, s.some(`lava_bucket[brewing_fuel:{uses:3,speed_multiplier:1.0f}]`, 1))
		if s.tick(); s.storage(at).Get(4).Item != s.goods.Items.Item("minecraft:bucket") {
			t.Error("the bucket of a fuel is gone")
		}
	})
}

func TestCompostOfDatapacks(t *testing.T) {
	eachPacked(t, filed, map[string]string{
		"minecraft/context_int_provider/compostable/low": `2`,
		"my/context_int_provider/player":                 `{"type":"minecraft:conditional","condition":{"type":"minecraft:entity_properties","entity":"interacting_entity","predicate":{}},"on_true":5,"on_false":1}`,
	}, func(t *testing.T, s *shop) {
		top := block.Next(at, geom.Up)
		for _, c := range []struct {
			waste        string
			from, player int
			hopper       int
			takes        bool
		}{
			{"wheat_seeds", 1, 3, 3, true},
			{`stick[compostable:{layers:3}]`, 0, 3, 3, true},
			{`stick[compostable:{layers:99}]`, 2, 7, 7, true},
			{`stick[compostable:{layers:0}]`, 0, 0, 0, true},
			{`stick[compostable:{layers:-4}]`, 3, 3, 3, true},
			{`stick[compostable:{layers:"my:gone"}]`, 0, 0, 0, true},
			{`stick[compostable:{layers:"my:player"}]`, 1, 6, 2, true},
			{"stick", 1, 1, 1, false},
			{`wheat_seeds["!compostable":{}]`, 1, 1, 1, false},
		} {
			s.put(top, "air")
			s.put(at, fmt.Sprintf("composter[level=%d]", c.from))
			s.me.SetHeld(false, s.some(c.waste, 2))
			s.click(at)
			left := int32(2)
			if c.takes {
				left = 1
			}
			if got, want := s.look(at), fmt.Sprintf("composter[level=%d]", c.player); got != want || s.me.Held(false).Count != left {
				t.Errorf("%s in the hand makes %s with %d left, want %s and %d", c.waste, got, s.me.Held(false).Count, want, left)
			}
			s.put(at, fmt.Sprintf("composter[level=%d]", c.from))
			s.put(top, "hopper")
			in := s.storage(top)
			in.Set(0, s.some(c.waste, 2))
			for range 6 {
				s.tick()
			}
			if got, want := s.look(at), fmt.Sprintf("composter[level=%d]", c.hopper); got != want || in.Get(0).Count != left {
				t.Errorf("%s in a hopper makes %s with %d left, want %s and %d", c.waste, got, in.Get(0).Count, want, left)
			}
		}
	})
}

// The tables were taken from the same files as the game has them, so without a datapack both give the same.
func TestFilesAndTablesAgree(t *testing.T) {
	eachPacked(t, filed, nil, func(t *testing.T, s *shop) {
		g, d := s.goods, s.d
		types, place := &g.Items.Types, func(text string) *spot {
			s.put(at, "air")
			s.put(at, text)
			now, _ := s.world.Get(at)
			return &spot{blocks.Place{Level: s.level, Pos: at, State: now}, sky{}}
		}
		n := map[string]int{}
		for i := range d.Items {
			st := item.Stack{Item: registry.ID(i), Count: 1}
			name := d.Items[i].Key
			for _, oven := range []string{"furnace", "blast_furnace", "smoker"} {
				ticks, speed, ok := g.meter(place(oven), types.CookingFuel, "burn_time")(st)
				want, burns := d.Fuel(st.Item)
				if oven != "furnace" {
					want.Ticks, want.Speed = want.FastTicks, want.FastSpeed
				}
				if ok != burns || ticks != want.Ticks || speed != want.Speed {
					t.Errorf("%s in a %s: %d ticks, speed %v %v, want %+v %v", name, oven, ticks, speed, ok, want, burns)
				}
				n["fuel"] += len(oven) * min(int(ticks), 1)
			}
			uses, speed, ok := g.meter(place("brewing_stand"), types.BrewingFuel, "uses")(st)
			if want, burns := d.BrewingFuel(st.Item); ok != burns || uses != want.Uses || speed != want.Speed {
				t.Errorf("%s in a brewing stand: %d uses, speed %v %v, want %+v %v", name, uses, speed, ok, want, burns)
			}
			want, rots := d.Compost(st.Item)
			if _, takes := g.Compost(st); takes != rots {
				t.Errorf("%s in a composter: %v, want %v", name, takes, rots)
			}
			if !rots {
				continue
			}
			n["compost"]++
			if layers, _ := g.Layers(place("composter").at, sky{}, nil, st); layers != 1 {
				t.Errorf("%s makes %d first layers", name, layers)
			}
			sum, later := int32(0), place("composter[level=3]").at
			for range 2000 {
				layers, _ := g.Layers(later, sky{}, nil, st)
				sum += layers
			}
			if share := float64(sum) / 2000; math.Abs(share-float64(want.Chance)) > 0.05 {
				t.Errorf("%s makes a layer in %v of all cases, want %v", name, share, want.Chance)
			}
		}
		if n["fuel"] == 0 || n["compost"] < 50 {
			t.Errorf("only %v", n)
		}
	})
}

func TestBehavioursAndTablesAgree(t *testing.T) {
	eachPacked(t, behaving, nil, func(t *testing.T, s *shop) {
		for i := range s.d.Items {
			if s.d.Items[i].Key == "minecraft:air" {
				continue
			}
			got, want := s.goods.Dispense(item.Stack{Item: registry.ID(i), Count: 1}), &s.d.Dispense[i]
			name := s.d.Items[i].Key
			if got == nil || len(got.Steps) != len(got.Kinds) || strings.Join(got.Kinds, " ") != strings.Join(want.Kinds, " ") {
				t.Fatalf("%s: %+v, want %+v", name, got, want)
			}
			if shot := got.Of("shoot_projectile"); shot != nil && (shot.Power != want.Power || shot.Uncertainty != want.Uncertainty || shot.Scale != want.Scale || shot.OffsetY != want.OffsetY ||
				want.Sound != registry.None && shot.Sound != want.Sound || shot.Heard == nil) {
				t.Errorf("%s: %+v, want %+v", name, shot, want)
			}
		}
		if how := s.goods.Behaviour("minecraft:dropper"); how == nil || strings.Join(how.Kinds, " ") != "insert_into_container drop_item" {
			t.Errorf("droppers do %+v", how)
		}
		if how := s.goods.Behaviour("minecraft:gone"); how != nil {
			t.Errorf("there is a behaviour without a file: %+v", how)
		}
	})
}

func TestTransformersAndTablesAgree(t *testing.T) {
	eachPacked(t, filed, nil, func(t *testing.T, s *shop) {
		top := block.Next(at, geom.Up)
		for _, tool := range []string{"axe", "hoe", "shovel", "honeycomb"} {
			files, ok := s.goods.Transforms(key.MC(tool))
			if !ok {
				if tool != "honeycomb" || s.d.Version.Name != "26.3" {
					t.Errorf("there is no file for the %s", tool)
				}
				continue
			}
			changed := 0
			for _, above := range []string{"air", "stone"} {
				s.world.Set(top, s.state(above))
				for i := range s.d.States {
					now := registry.State(i)
					s.world.Set(at, now)
					var want registry.State
					var by *registry.Transform
					for j := range s.d.Transforms {
						one := &s.d.Transforms[j]
						if to, ok := one.Change(s.d.States[i].Block); by == nil && one.Tool == tool && ok && !(to.NeedsAirAbove && above != "air") {
							by, want = one, to.To
							if to.KeepProperties {
								want = s.goods.table.Copy(now, want)
							}
						}
					}
					var got registry.State
					var with *registry.Transform
					for _, one := range files {
						if next, ok := one.Becomes(s.blocks, s.level, at); ok {
							got, with = next, one.Transform
							break
						}
					}
					if got != want || (by == nil) != (with == nil) {
						t.Fatalf("%s below %s: the %s makes %s, want %s", s.look(at), above, tool, s.d.AppendState(nil, got), s.d.AppendState(nil, want))
					}
					if by == nil {
						continue
					}
					changed++
					if with.BothHalves != by.BothHalves || with.UpdateNeighbors != by.UpdateNeighbors || with.ForbiddenFaces != by.ForbiddenFaces || with.LevelEvent != by.LevelEvent ||
						with.Loot != by.Loot || with.Loot != "" && with.Drop != by.Drop || with.ConsumesItem != by.ConsumesItem || with.Damage != by.Damage || by.Sound != registry.None && with.Sound != by.Sound {
						t.Fatalf("%s: the %s works with %+v, want %+v", s.look(at), tool, with, by)
					}
				}
			}
			if changed < 5 {
				t.Errorf("the %s changes %d states", tool, changed)
			}
		}
	})
}

// noted tells what everybody nearby has heard and seen since the last call.
func (s *shop) noted() (list []string) {
	for _, m := range s.hall.near {
		switch m := m.(type) {
		case out.WorldEvent:
			for name, about := range s.d.LevelEvents {
				if about == m.Code {
					list = append(list, name)
				}
			}
		case out.Sound:
			name := m.Name
			if name == "" {
				name = s.d.Reg["minecraft:sound_event"].Key(m.ID)
			}
			list = append(list, strings.TrimPrefix(string(name), "minecraft:"))
		}
	}
	s.hall.near = nil
	slices.Sort(list)
	return slices.Compact(list)
}

// fires lets a dispenser or dropper use two of an item once and returns what is left of them.
func (s *shop) fires(machine, facing, what string) item.Stack {
	s.t.Helper()
	s.clean()
	s.put(at, "air")
	s.put(at, machine+"[facing="+facing+"]")
	st := s.some(what, 1)
	if st.Count = 2; s.goods.StackSize(st) == 1 {
		st.Count = 1
	}
	s.storage(at).Set(0, st)
	s.noted()
	s.put(block.Next(at, geom.North), "redstone_block")
	for range 5 {
		s.tick()
	}
	left := s.storage(at).Get(0)
	s.put(block.Next(at, geom.North), "air")
	s.tick()
	return left
}

const smoke, click, fail = "PARTICLES_SHOOT_SMOKE", "SOUND_DISPENSER_DISPENSE", "SOUND_DISPENSER_FAIL"

func TestBehavioursOfDatapacks(t *testing.T) {
	eachPacked(t, behaving, map[string]string{
		"minecraft/dispense_behavior/default_projectile": `[{"type":"minecraft:drop_item"}]`,
		"my/dispense_behavior/tries":                     `[{"type":"minecraft:charge_respawn_anchor"},{"type":"minecraft:transform_block","transformer":"my:cut"},{"type":"minecraft:drop_item"}]`,
		"my/dispense_behavior/never":                     `[{"type":"minecraft:grow_plant"}]`,
		"my/dispense_behavior/stow":                      `[{"type":"minecraft:insert_into_container"},{"type":"minecraft:drop_item"}]`,
		"my/block_transformer/cut":                       `[{"block_state_provider":{"type":"minecraft:rule_based","rules":[{"if_true":{"type":"minecraft:matching_blocks","blocks":"minecraft:stone"},"then":{"id":"minecraft:gold_block"}}]},"sound":"minecraft:item.axe.strip","particle":"scrape"}]`,
	}, func(t *testing.T, s *shop) {
		front := block.Next(at, geom.East)
		for _, c := range []struct {
			item, front, after string
			left, lies         int32
			noted              []string
		}{
			{"arrow", "air", "air", 1, 1, []string{smoke, click}},
			{`stick[dispense_behavior:"my:tries"]`, "respawn_anchor[charges=0]", "respawn_anchor[charges=1]", 1, 0, []string{smoke, click, "block.respawn_anchor.charge"}},
			{`stick[dispense_behavior:"my:tries"]`, "respawn_anchor[charges=4]", "respawn_anchor[charges=4]", 2, 0, []string{smoke, fail}},
			{`stick[dispense_behavior:"my:tries"]`, "stone", "gold_block", 1, 0, []string{smoke, click, "item.axe.strip", "PARTICLES_SCRAPE"}},
			{`stick[dispense_behavior:"my:tries"]`, "dirt", "dirt", 1, 1, []string{smoke, click}},
			{`stick[dispense_behavior:"my:never"]`, "stone", "stone", 2, 0, []string{smoke, fail}},
			{`stick[dispense_behavior:"my:gone"]`, "air", "air", 2, 0, []string{smoke, fail}},
			{`stick[dispense_behavior:[{type:"minecraft:grow_plant"},{type:"minecraft:drop_item"}]]`, "stone", "stone", 1, 1, []string{smoke, click}},
			{`stick[dispense_behavior:[{type:"minecraft:fill_bucket"}]]`, "water", "air", 1, 0, []string{smoke, click, "item.bucket.fill"}},
			{`stick[dispense_behavior:"minecraft:flint_and_steel"]`, "campfire[lit=false]", "campfire[lit=true]", 2, 0, []string{smoke, "item.flintandsteel.use"}},
			{`stick[dispense_behavior:[{type:"minecraft:place_block"}]]`, "air", "air", 2, 0, []string{smoke, fail}},
			{`gold_block[dispense_behavior:[{type:"minecraft:place_block"}]]`, "air", "gold_block", 1, 0, []string{smoke, click, "block.metal.place"}},
			{`dirt[dispense_behavior:"my:stow"]`, "chest", "chest", 1, 0, nil},
			{`dirt[dispense_behavior:"my:stow"]`, "stone", "stone", 1, 1, []string{smoke, click}},
			{`stick[dispense_behavior:[{type:"minecraft:spawn_tnt"}]]`, "air", "air", 1, 0, []string{smoke, click, "entity.tnt.primed"}},
		} {
			s.put(front, "air")
			s.put(front, c.front)
			if c.front == "chest" {
				defer s.put(front, "air")
			}
			left := s.fires("dispenser", "east", c.item)
			want := key.MC(strings.Split(c.after, "[")[0])
			if got, _ := s.world.Get(front); s.d.BlockOf(got).Key != want || strings.Contains(c.after, "[") && !strings.Contains(s.look(front), strings.Trim(c.after[strings.Index(c.after, "["):], "[]")) {
				t.Errorf("%s makes %s of %s, want %s", c.item, s.look(front), c.front, c.after)
			}
			lies := int32(0)
			for _, n := range s.lying() {
				lies += n
			}
			n := left.Count
			if left.Item != s.some(c.item, 1).Item {
				n = 0
			}
			slices.Sort(c.noted)
			if noted := s.noted(); n != c.left || lies != c.lies || !slices.Equal(noted, c.noted) {
				t.Errorf("%s in front of %s: %d left, %d thrown, noted %q, want %d, %d and %q", c.item, c.front, n, lies, noted, c.left, c.lies, c.noted)
			}
		}

		s.put(front, "chest")
		for i := range 27 {
			s.storage(front).Set(i, s.some("stone", 64))
		}
		if left := s.fires("dispenser", "east", `dirt[dispense_behavior:"my:stow"]`); left.Count != 2 || len(s.lying()) > 0 || len(s.noted()) > 0 {
			t.Errorf("a full chest: %d left, %v lie", left.Count, s.lying())
		}
	})
}

// As seen on the official server, apart from the names.
func TestTransformersOfDatapacks(t *testing.T) {
	const gold = `[block_transformer:"my:gold"]`
	eachPacked(t, filed, map[string]string{
		"my/block_transformer/gold": `[{"block_state_provider":{"type":"minecraft:simple","state":{"id":"minecraft:gold_block"}}}]`,
		"my/block_transformer/sides": `[{"block_state_provider":{"id":"minecraft:gold_block"},"disallowed_faces":["up"]},
			{"block_state_provider":{"id":"minecraft:iron_block"},"consume_on_use":false,"item_damage_per_use":3}]`,
		"my/block_transformer/same":  `[{"block_state_provider":{"id":"minecraft:stone"}},{"block_state_provider":{"id":"minecraft:glass"}}]`,
		"my/block_transformer/loot":  `[{"block_state_provider":{"id":"minecraft:glass"},"loot":"my:asks"}]`,
		"my/block_transformer/quiet": `[{"block_state_provider":{"id":"minecraft:gold_block"},"particle":"wax_on"}]`,
		"my/block_transformer/loud":  `[{"block_state_provider":{"id":"minecraft:gold_block"},"sound":{"sound_id":"my:own","range":16.0},"particle":"wax_off"}]`,
		"my/loot_table/asks": `{"type":"minecraft:block_interact","pools":[
			{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:emerald"}],"condition":{"type":"minecraft:match_block","blocks":"minecraft:stone"}},
			{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:coal"}],"condition":{"type":"minecraft:match_block","blocks":"minecraft:glass"}},
			{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:diamond"}],"condition":{"type":"minecraft:entity_properties","entity":"interacting_entity","predicate":{}}}]}`,
	}, func(t *testing.T, s *shop) {
		top := block.Next(at, geom.Up)
		for _, c := range []struct {
			item, block, after string
			left, damage       int32
			lies               string
		}{
			{"stick" + gold, "stone", "gold_block", 2, 0, ""},
			{`stick[block_transformer:"my:sides"]`, "stone", "iron_block", 3, 0, ""},
			{`iron_axe[block_transformer:"my:sides"]`, "stone", "iron_block", 1, 3, ""},
			{`stick[block_transformer:"my:same"]`, "stone", "stone", 2, 0, ""},
			{`stick[block_transformer:"my:loot"]`, "stone", "glass", 2, 0, "diamond emerald"},
			{`stick[block_transformer:"my:gone"]`, "stone", "stone", 3, 0, ""},
			{"iron_axe" + gold, "stone", "gold_block", 1, 0, ""},
			{"iron_axe" + gold, "oak_log", "gold_block", 1, 0, ""},
			{`iron_axe["!block_transformer":{}]`, "oak_log", "oak_log[axis=y]", 1, 0, ""},
			{"iron_shovel" + gold, "campfire", "campfire[facing=north,lit=false,signal_fire=false,waterlogged=false]", 1, 1, ""},
			{"honeycomb" + gold, "copper_block", "waxed_copper_block", 2, 0, ""},
			{"honeycomb" + gold, "stone", "stone", 3, 0, ""},
			{"shears" + gold, "pumpkin", "carved_pumpkin[facing=north]", 1, 1, "pumpkin_seeds"},
			{"oak_boat" + gold, "stone", "gold_block", 1, 0, ""},
			{"water_bucket" + gold, "stone", "gold_block", 1, 0, ""},
			{"string" + gold, "stone", "stone", 2, 0, ""},
			{"oak_sapling" + gold, "stone", "gold_block", 2, 0, ""},
			{"compass" + gold, "stone", "gold_block", 2, 0, ""},
			{"lead" + gold, "stone", "stone", 3, 0, ""},
			{"bone_meal" + gold, "stone", "stone", 3, 0, ""},
			{"ender_eye" + gold, "stone", "stone", 3, 0, ""},
			{"minecart" + gold, "stone", "stone", 1, 0, ""},
			{"brush" + gold, "stone", "stone", 1, 0, ""},
			{"potion" + gold, "stone", "stone", 1, 0, ""},
			{"debug_stick" + gold, "stone", "stone", 1, 0, ""},
		} {
			s.clean()
			s.put(top, "air")
			s.put(at, "air")
			s.put(at, c.block)
			st := s.some(c.item, 1)
			st.Count = min(3, s.goods.StackSize(st))
			s.me.SetHeld(false, st)
			s.click(at)
			held := s.me.Held(false)
			damage := s.goods.Items.Damage(held)
			var lies []string
			for name := range s.lying() {
				lies = append(lies, name)
			}
			slices.Sort(lies)
			if got := s.look(at); got != c.after || strings.Join(lies, " ") != c.lies {
				t.Errorf("%s on %s makes %s and %v, want %s and %s", c.item, c.block, got, lies, c.after, c.lies)
			}
			if held.Count != c.left || damage != c.damage {
				t.Errorf("%s on %s: %d left with damage %d, want %d and %d", c.item, c.block, held.Count, damage, c.left, c.damage)
			}
		}

		// Blocks are placed first, and change others only where they have no room.
		for above, want := range map[string]string{"air": "stone dirt", "stone": "gold_block stone"} {
			s.put(at, "stone")
			s.put(top, above)
			s.me.SetHeld(false, s.some("dirt"+gold, 3))
			s.click(at)
			if got := s.look(at) + " " + s.look(top); got != want || s.me.Held(false).Count != 2 {
				t.Errorf("dirt below %s makes %s with %d left, want %s", above, got, s.me.Held(false).Count, want)
			}
		}
		s.put(top, "air")

		s.put(at, "stone")
		s.me.SetHeld(false, s.some(`stick[block_transformer:"my:loud"]`, 3))
		s.noted()
		if s.click(at); !slices.Equal(s.noted(), []string{"PARTICLES_WAX_OFF", "my:own"}) {
			t.Error("the sound or the particles of a file are missing")
		}
		for text, want := range map[string][]string{`stick[block_transformer:"my:quiet"]`: {"PARTICLES_WAX_ON"}, "honeycomb": {"PARTICLES_WAX_ON", "item.honeycomb.wax_on"}} {
			s.put(at, "copper_block")
			s.me.SetHeld(false, s.some(text, 3))
			s.noted()
			if s.click(at); !slices.Equal(s.noted(), want) {
				t.Errorf("%s is not heard and seen as %q", text, want)
			}
		}

		// From 26.4 on shears cut vines first.
		s.put(top, "stone")
		s.put(at, "weeping_vines")
		s.me.SetHeld(false, s.some("shears"+gold, 1))
		want := "gold_block"
		if s.d.Version.Name == "26.4.1" {
			want = "weeping_vines[age=25]"
		}
		if s.click(at); s.look(at) != want {
			t.Errorf("shears on vines make %s, want %s", s.look(at), want)
		}
		s.put(at, "air")
		s.put(top, "air")
	})
}

func TestTransformersAskForTheirPlace(t *testing.T) {
	asks := func(predicate string) string {
		return `[{"block_state_provider":{"type":"minecraft:rule_based","rules":[{"if_true":` + predicate + `,"then":{"id":"minecraft:gold_block"}}],"fallback":{"id":"minecraft:iron_block"}}}]`
	}
	eachPacked(t, []string{"26.4.1"}, map[string]string{
		"my/block_transformer/flower": asks(`{"type":"minecraft:would_survive","offset":[0,1,0],"state":{"id":"minecraft:poppy"}}`),
		"my/block_transformer/roof":   asks(`{"type":"minecraft:below_heightmap","offset":[0,1,0],"heightmap":"MOTION_BLOCKING"}`),
	}, func(t *testing.T, s *shop) {
		for _, c := range []struct{ name, block, above, want string }{
			{"flower", "grass_block", "air", "gold_block"}, {"flower", "stone", "air", "iron_block"}, {"flower", "grass_block", "stone", "gold_block"},
			{"roof", "stone", "air", "iron_block"}, {"roof", "stone", "stone", "gold_block"}, {"roof", "stone", "torch", "iron_block"},
		} {
			s.put(block.Next(at, geom.Up), "air")
			s.put(at, c.block)
			s.put(block.Next(at, geom.Up), c.above)
			s.me.SetHeld(false, s.some(`stick[block_transformer:"my:`+c.name+`"]`, 3))
			if s.click(at); s.look(at) != c.want {
				t.Errorf("%s: %s below %s becomes %s, want %s", c.name, c.block, c.above, s.look(at), c.want)
			}
		}
	})
}

// Broken files count as if they were not there.
func TestBrokenFilesOfDatapacks(t *testing.T) {
	for _, doc := range []string{`[{"block_state_provider":{"id":"minecraft:gold_blok"}}]`, `[{"block_state_provider":"my:gone"}]`, `[{"block_state_provider":{"id":"minecraft:gold_block"},"particle":"snow"}]`, `{}`} {
		eachPacked(t, filed, map[string]string{"minecraft/block_transformer/axe": doc, "my/block_transformer/broken": doc}, func(t *testing.T, s *shop) {
			complaints := &complaints{}
			s.goods.Log = complaints
			for _, c := range [][3]string{{"iron_axe", "stone", "stone"}, {"iron_axe", "bedrock", "bedrock"}, {"iron_axe", "oak_log", "stripped_oak_log[axis=y]"}, {`stick[block_transformer:"my:broken"]`, "stone", "stone"}} {
				s.put(at, "air")
				s.put(at, c[1])
				s.me.SetHeld(false, s.some(c[0], 1))
				if s.click(at); s.look(at) != c[2] {
					t.Errorf("%s: %s makes %s of %s, want %s", doc, c[0], s.look(at), c[1], c[2])
				}
			}
			if complaints.n != 2 {
				t.Errorf("%s: %d reports", doc, complaints.n)
			}
		})
	}
	const broken = `[{"type":"minecraft:spawn_tnt"},{"type":"minecraft:shoot_projectile","power":"much"}]`
	eachPacked(t, behaving, map[string]string{"minecraft/dispense_behavior/dropper": broken, "minecraft/dispense_behavior/default": broken, "my/dispense_behavior/broken": broken}, func(t *testing.T, s *shop) {
		s.goods.Log = &complaints{}
		s.put(block.Next(at, geom.East), "air")
		for _, c := range []struct {
			machine, item string
			lies          int32
		}{{"dropper", "dirt", 1}, {"dispenser", "dirt", 1}, {"dispenser", `dirt[dispense_behavior:"my:broken"]`, 0}} {
			if left := s.fires(c.machine, "east", c.item); left.Count != 2-c.lies || s.lying()["dirt"] != c.lies {
				t.Errorf("%s in a %s: %d are left, %v on the ground", c.item, c.machine, left.Count, s.lying())
			}
		}
	})
}

// One datapack may be meant for several versions.
func TestFilesOfLaterVersionsDoNotCount(t *testing.T) {
	const gold = `[{"block_state_provider":{"id":"minecraft:gold_block"}}]`
	eachPacked(t, []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}, map[string]string{
		"minecraft/block_transformer/axe": gold, "minecraft/block_transformer/honeycomb": gold, "minecraft/dispense_behavior/dropper": `[{"type":"minecraft:spawn_tnt"}]`,
		"minecraft/dispense_behavior/default": `[{"type":"minecraft:spawn_tnt"}]`, "minecraft/context_int_provider/cooking/time_coal": `40`,
	}, func(t *testing.T, s *shop) {
		tools, dispensers := slices.Contains(filed, s.d.Version.Name), slices.Contains(behaving, s.d.Version.Name)
		pick := func(newer bool, yes, no string) string {
			if newer {
				return yes
			}
			return no
		}
		s.put(at, "stone")
		s.hold("iron_axe")
		if s.click(at); s.look(at) != pick(tools, "gold_block", "stone") {
			t.Errorf("an axe makes %s", s.look(at))
		}
		front := block.Next(at, geom.East)
		for _, c := range [][2]string{{"stone", "stone"}, {"copper_block", "waxed_copper_block"}} {
			s.put(front, "air")
			s.put(front, c[0])
			s.fires("dispenser", "east", "honeycomb")
			if want := pick(dispensers, "gold_block", c[1]); s.look(front) != want {
				t.Errorf("a dispenser with honeycomb makes %s of %s, want %s", s.look(front), c[0], want)
			}
		}
		s.put(front, "air")
		for _, machine := range []string{"dropper", "dispenser"} {
			s.fires(machine, "east", "dirt")
			if thrown := s.lying()["dirt"] == 1; thrown == dispensers {
				t.Errorf("a %s throws dirt: %v", machine, thrown)
			}
		}
	})
}

// guard refuses blocks of players and counts how often it is asked.
type guard struct {
	blocks.Listener
	refuses bool
	asked   int
}

func (g *guard) Placing(blocks.Player, blocks.Place, registry.State, []blocks.Change, geom.BlockPos, bool) bool {
	g.asked++
	return !g.refuses
}

func TestPluginsKeepBlocksWithTransformersAway(t *testing.T) {
	g := &guard{}
	eachPacked(t, filed, map[string]string{
		"my/block_transformer/gold":  `[{"block_state_provider":{"id":"minecraft:gold_block"}}]`,
		"my/block_transformer/never": `[{"block_state_provider":{"type":"minecraft:rule_based","rules":[]}}]`,
	}, func(t *testing.T, s *shop) {
		top := block.Next(at, geom.Up)
		for _, c := range []struct {
			item, above string
			refuses     bool
			after       string
			left        int32
			asked       int
		}{
			{"dirt", "air", true, "stone air", 3, 1},
			{`dirt[block_transformer:"my:gold"]`, "air", true, "stone air", 3, 1},
			{`dirt[block_transformer:"my:never"]`, "air", true, "stone air", 3, 1},
			{`dirt[block_transformer:"my:never"]`, "air", false, "stone dirt", 2, 1},
			{`dirt[block_transformer:"my:gold"]`, "stone", true, "stone stone", 3, 1},
			{`dirt[block_transformer:"my:gold"]`, "stone", false, "gold_block stone", 2, 1},
			{`dirt[block_transformer:"my:never"]`, "stone", false, "stone stone", 3, 0},
			{`powder_snow_bucket[block_transformer:"my:gold"]`, "air", true, "stone air", 1, 1},
			{`powder_snow_bucket[block_transformer:"my:never"]`, "stone", false, "stone stone", 1, 0},
		} {
			s.put(at, "air")
			s.put(at, "stone")
			s.put(top, "air")
			s.put(top, c.above)
			st := s.some(c.item, 1)
			st.Count = min(3, s.goods.StackSize(st))
			s.me.SetHeld(false, st)
			g.refuses, g.asked = c.refuses, 0
			s.click(at)
			if got := s.look(at) + " " + s.look(top); got != c.after || s.me.Held(false).Count != c.left || g.asked != c.asked {
				t.Errorf("%s below %s, refused %v: %s with %d left, asked %d times, want %s, %d and %d", c.item, c.above, c.refuses, got, s.me.Held(false).Count, g.asked, c.after, c.left, c.asked)
			}
		}
		s.put(top, "air")
	}, func(e *blocks.Env) { g.Listener, e.Listener = e.Listener, g })
}

func TestDroppersOfDatapacks(t *testing.T) {
	eachPacked(t, behaving, map[string]string{"minecraft/dispense_behavior/dropper": `[{"type":"minecraft:spawn_tnt"}]`}, func(t *testing.T, s *shop) {
		front := block.Next(at, geom.East)
		s.put(front, "chest")
		if left := s.fires("dropper", "east", "dirt"); left.Count != 1 || s.held(front, 0) != 0 || len(s.lying()) > 0 {
			t.Errorf("%d are left, %d in the chest, %v on the ground", left.Count, s.held(front, 0), s.lying())
		}
	})
	eachPacked(t, behaving, nil, func(t *testing.T, s *shop) {
		front := block.Next(at, geom.East)
		s.put(front, "chest")
		if left := s.fires("dropper", "east", "arrow"); left.Count != 1 || s.held(front, 0) != 1 || len(s.lying()) > 0 {
			t.Errorf("%d are left, %d in the chest, %v on the ground", left.Count, s.held(front, 0), s.lying())
		}
		s.put(front, "air")
		if left := s.fires("dropper", "east", "arrow"); left.Count != 1 || s.lying()["arrow"] != 1 {
			t.Errorf("%d are left, %v on the ground", left.Count, s.lying())
		}
	})
}

// As seen on the official server: x and z are 0 for the block in front, and the floor is below it or not.
func TestDispensersPlaceBlocks(t *testing.T) {
	const place = `[dispense_behavior:[{type:"minecraft:place_block"}]]`
	eachPacked(t, behaving, nil, func(t *testing.T, s *shop) {
		faces := map[string]geom.Face{"up": geom.Up, "down": geom.Down, "south": geom.South, "east": geom.East, "west": geom.West}
		for _, c := range []struct{ facing, below, item, want string }{
			{"east", "stone", "oak_log", "axis=y"}, {"east", "air", "oak_log", "axis=x"},
			{"east", "stone", "chest", "facing=west"}, {"south", "stone", "furnace", "facing=north"}, {"up", "stone", "furnace", "facing=south"},
			{"east", "stone", "oak_stairs", "facing=east"}, {"up", "stone", "oak_stairs", "facing=north"},
			{"east", "stone", "observer", "facing=down"}, {"south", "stone", "piston", "facing=up"}, {"up", "air", "crafter", "orientation=up_north"},
			{"up", "stone", "anvil", "facing=east"}, {"south", "stone", "anvil", "facing=west"}, {"west", "stone", "anvil", "facing=north"},
			{"up", "stone", "skeleton_skull", "rotation=12"}, {"south", "stone", "skeleton_skull", "rotation=0"}, {"west", "stone", "skeleton_skull", "rotation=4"}, {"east", "stone", "skeleton_skull", "rotation=12"},
			{"up", "stone", "oak_sign", "rotation=4"}, {"south", "stone", "oak_sign", "rotation=8"}, {"west", "stone", "oak_sign", "rotation=12"},
			{"east", "stone", "oak_door", "facing=east"}, {"south", "stone", "red_bed", "facing=south"},
		} {
			way := faces[c.facing]
			front := block.Next(at, way)
			under, was := block.Next(front, geom.Down), s.look(block.Next(front, geom.Down))
			if under != at {
				s.put(under, c.below)
			}
			s.put(front, "air")
			left := s.fires("dispenser", c.facing, c.item+place)
			if got := s.look(front); !strings.HasPrefix(got, strings.TrimSuffix(c.item, "_sign")) || !strings.Contains(got, c.want) {
				t.Errorf("%s to the %s above %s: %s, want %s", c.item, c.facing, c.below, got, c.want)
			}
			if s.goods.StackSize(left) > 1 && left.Count != 1 || s.goods.StackSize(left) == 1 && !left.Empty() {
				t.Errorf("%d %s are left", left.Count, c.item)
			}
			if c.item == "oak_door" && !strings.Contains(s.look(block.Next(front, geom.Up)), "half=upper") || c.item == "red_bed" && !strings.Contains(s.look(block.Next(front, geom.South)), "part=head") {
				t.Errorf("%s has one half", c.item)
			}
			s.put(front, "air")
			if under != at {
				s.put(under, was)
			}
		}
	})
}
