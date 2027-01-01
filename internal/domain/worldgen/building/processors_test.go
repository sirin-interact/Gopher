package building

import (
	"encoding/json"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestChanceThatIsTheNumber asks for three places of a world of the game where the number of the place is exactly the chance (jig_proc2.py and jig64.py).
// Only these tell whether a chance holds below its number or also at it.
func TestChanceThatIsTheNumber(t *testing.T) {
	p := drawnPlanner(t)
	bricks, err := p.book.Parse("minecraft:stone_bricks")
	if err != nil {
		t.Fatal(err)
	}
	j := &job{p: p, a: flatArea(p.book.Facts, 200)}
	for _, c := range []struct {
		list  string
		at    geom.BlockPos
		stays bool // the stone brick
	}{
		{`{"processor_type":"minecraft:rule","rules":[{"input_predicate":{"predicate_type":"minecraft:random_block_match","block":"minecraft:stone_bricks","probability":0.5000396966934204},
			"location_predicate":{"predicate_type":"minecraft:always_true"},"output_state":"minecraft:gold_block"}]}`, geom.BlockPos{X: -254, Y: 60, Z: -200}, true},
		{`{"processor_type":"minecraft:block_rot","integrity":0.49925798177719116}`, geom.BlockPos{X: -156, Y: 60, Z: -245}, true},
		{`{"processor_type":"minecraft:rule","rules":[{"input_predicate":{"predicate_type":"minecraft:block_match","block":"minecraft:stone_bricks"},
			"location_predicate":{"predicate_type":"minecraft:always_true"},"output_state":"minecraft:gold_block","position_predicate":
			{"predicate_type":"minecraft:axis_aligned_linear_pos","axis":"y","min_chance":0.5000426173210144,"max_chance":0.5000426173210144,"max_dist":5}}]}`, geom.BlockPos{X: -149, Y: 60, Z: -199}, false},
	} {
		one, err := p.processor(json.RawMessage(c.list))
		if err != nil {
			t.Fatal(err)
		}
		b := tileBlock{at: c.at, state: bricks}
		if stays := one.process(j, geom.BlockPos{}, &b) && b.state == bricks; stays != c.stays {
			t.Errorf("%.60s...: the block stays: %v, want %v", c.list, stays, c.stays)
		}
	}
}

// slowly does what rules do, without looking at what a rule may hold for.
func (p *rules) slowly(j *job, b *tileBlock) {
	r := random.NewLegacy(random.BlockSeed(b.at.X, b.at.Y, b.at.Z))
	for _, k := range p.list {
		if k.input.Matches(j.a, b.state, b.at.Y, r) && k.place.Matches(j.a, j.a.Get(b.at.X, b.at.Y, b.at.Z), b.at.Y, r) && (k.near == nil || k.near.holds(b.at, j.middle, r)) {
			b.state = k.out
			return
		}
	}
}

// lists reads all lists of processors that the game has.
func lists(tb testing.TB, p *Planner) map[string][]processor {
	tb.Helper()
	files, _ := filepath.Glob(filepath.Join(oracle.Dir(tb), version, "data", "minecraft", "worldgen", "processor_list", "*.json"))
	p.lists = map[string][]processor{}
	l := map[string][]processor{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		one, err := p.processors(json.RawMessage(`"minecraft:` + name + `"`))
		if err != nil {
			tb.Fatal(err)
		}
		l[name] = one
	}
	return l
}

// TestRulesLeaveOutNothing gives every state to all rules of the game and compares them with the slow way.
func TestRulesLeaveOutNothing(t *testing.T) {
	p := drawnPlanner(t)
	a := flatArea(p.book.Facts, 200)
	j := &job{p: p, a: a, middle: geom.BlockPos{Y: 90}}
	water, err := p.book.Parse("minecraft:water")
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(5, 6))
	for range 400 {
		a.Set(r.Int32N(16), 90+r.Int32N(100), r.Int32N(16), water)
	}
	changed := 0
	for name, l := range lists(t, p) {
		for _, one := range l {
			rule, ok := one.(*rules)
			if !ok {
				continue
			}
			for s := range p.Data.States {
				b := tileBlock{at: geom.BlockPos{X: r.Int32N(16), Y: 90 + r.Int32N(100), Z: r.Int32N(16)}, state: uint16(s)}
				want := b
				rule.slowly(j, &want)
				if !rule.process(j, geom.BlockPos{}, &b) || b.state != want.state {
					t.Fatalf("%s makes %d of %d at %v, want %d", name, b.state, s, b.at, want.state)
				}
				if b.state != uint16(s) {
					changed++
				}
			}
		}
	}
	if changed < 1000 {
		t.Errorf("only %d blocks were changed", changed)
	}
}

// TestCapped has a capped processor change as many blocks as it is allowed to, and no others.
func TestCapped(t *testing.T) {
	p := drawnPlanner(t)
	a := flatArea(p.book.Facts, 200)
	j := &job{p: p, a: a}
	stone, _ := p.book.Parse("minecraft:stone")
	dirt, _ := p.book.Parse("minecraft:dirt")
	rule := `{"processor_type":"minecraft:rule","rules":[{"input_predicate":{"predicate_type":"minecraft:block_match","block":"minecraft:stone"},"location_predicate":{"predicate_type":"minecraft:always_true"},"output_state":"minecraft:gold_block"}]}`
	for limit, span := range map[string][2]int{"7": {7, 7}, "0": {0, 0}, "500": {50, 50}, `{"type":"minecraft:uniform","min_inclusive":3,"max_inclusive":9}`: {3, 9}} {
		one, err := p.processor(json.RawMessage(`{"processor_type":"minecraft:capped","limit":` + limit + `,"delegate":` + rule + `}`))
		if err != nil {
			t.Fatal(err)
		}
		for corner := range int32(40) {
			j.at = geom.BlockPos{X: corner, Y: 64, Z: 3}
			l, from := make([]placed, 100), make([]geom.BlockPos, 100)
			for i := range l {
				l[i] = placed{at: geom.BlockPos{X: int32(i % 16), Y: 64, Z: int32(i / 16)}, state: [2]uint16{stone, dirt}[i%2]}
			}
			one.(finisher).finish(j, from, l)
			n := 0
			for i, b := range l {
				if i%2 == 1 && b.state != dirt {
					t.Fatal("dirt has changed")
				}
				if i%2 == 0 && b.state != stone {
					n++
				}
			}
			if n < span[0] || n > span[1] {
				t.Errorf("limit %s: %d blocks have changed", limit, n)
			}
		}
	}
}

// BenchmarkRules sends the blocks of a house through the list of the game with the most rules, quickly and slowly.
func BenchmarkRules(b *testing.B) {
	p, l := layTemplates(b)
	house := l[2]
	files := dataFiles{filepath.Join(oracle.Dir(b), version, "data", "minecraft", "worldgen")}
	p.Files = files
	rule := lists(b, p)["zombie_plains"][0].(*rules)
	j := &job{p: p, a: flatArea(p.book.Facts, 200)}
	for _, way := range []struct {
		name string
		do   func(k *tileBlock)
	}{{"quick", func(k *tileBlock) { rule.process(j, geom.BlockPos{}, k) }}, {"slow", func(k *tileBlock) { rule.slowly(j, k) }}} {
		b.Run(way.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for i, kind := range house.cells.kinds {
					k := &j.scratch.block
					*k = tileBlock{at: house.cells.place(i), state: uint16(house.Palettes[0][kind])}
					way.do(k)
				}
			}
		})
	}
}
