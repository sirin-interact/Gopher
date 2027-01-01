package terrain

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// conditionWorld makes a world by hand for the conditions of rules.go: the ground starts at 0 and nothing is near a limit, as w.near
// is 0. No file of the game and no oracle is needed.
func conditionWorld() *World { return &World{Bottom: 0, Top: 256, SeaLevel: 63} }

// conditionRules makes rules by hand for the conditions: a world, a noise for the columns that ask a second one, and four slots for
// the conditions of a whole column.
func conditionRules() *Rules {
	return &Rules{w: conditionWorld(), slots: 4, secondary: conditionNoise(19)}
}

// conditionPainter makes a painter by hand for one block, as paint does it before the rules of a ground are asked: one biome over the
// whole chunk (so that biome() reads p.here and needs no p.biomes), nothing of the columns asked and no rule answered yet.
func conditionPainter(r *Rules, here uint16) *painter {
	p := &painter{Rules: r}
	p.here, p.known, p.knownTo = here, math.MinInt32, math.MaxInt32
	p.until = -1 << 30
	return p
}

// conditionDice is the random stream of fading.
func conditionDice() random.Places { return random.ByValue(random.NewXoroshiro(5).ForkPositional()) }

// conditionNoise is a noise for the conditions that ask one.
func conditionNoise(seed int64) *noise.Normal {
	return noise.NewNormal(random.NewXoroshiro(seed), noise.Params{BaseAmplitude: 1, BaseOctave: 1, Modifiers: []float64{1}})
}

// holdsFrom says whether a height is in an inclusive range. An empty range is one where lo is above hi.
func holdsFrom(lo, hi int32) func(int32) bool {
	if lo > hi {
		return func(int32) bool { return false }
	}
	return func(y int32) bool { return lo <= y && y <= hi }
}

// askConditions asks c for every block of the ground from lo to hi with the values that set gives it, and checks that it holds exactly
// where want says. It names the first block that is wrong and counts them all.
func askConditions(t *testing.T, name string, c condition, set func(p *painter, y int32), lo, hi int32, want func(int32) bool) {
	t.Helper()
	p := conditionPainter(conditionRules(), 1)
	for wrong, y := 0, lo; y <= hi; y++ {
		p.y = y
		set(p, y)
		if got := c.holds(p); got != want(y) {
			if wrong == 0 {
				t.Errorf("%s at y %d: holds %v, want %v", name, y, got, want(y))
			}
			wrong++
		}
	}
}

// conditionCase is one condition with the ground of the blocks it is asked for and the blocks for which it holds.
type conditionCase struct {
	name   string
	c      condition
	set    func(p *painter, y int32)
	lo, hi int32
	want   func(int32) bool
}

const (
	groundBottom = int32(0)
	groundTop    = int32(9)
)

// ground sets the painter for the block y of the ground from groundBottom to groundTop, which has as many blocks of ground above it
// as there are up to groundTop and below it as far as groundBottom.
func ground(set func(p *painter)) func(p *painter, y int32) {
	return func(p *painter, y int32) {
		set(p)
		p.above, p.below = groundTop-y+1, y-groundBottom+1
	}
}

// TestConditions asks every condition of rules.go for a whole ground and checks the exact limits: the last block for which it holds
// and the first for which it does not. Each of them is asked again turned around by not.
func TestConditions(t *testing.T) {
	const sea, deep, thick = int32(100), int32(3), int32(5)
	waterSet := func(p *painter, y int32) { p.water, p.depth, p.above, p.below = sea, deep, thick, y-groundBottom+1 }
	aboveSet := func(p *painter, y int32) { p.depth, p.above, p.below = deep, thick, y-groundBottom+1 }
	var cases []conditionCase

	for _, d := range []int32{-1, 0, 1} {
		cases = append(cases, conditionCase{
			name: fmt.Sprintf("bare with depth %d", d),
			c:    bare{},
			set:  ground(func(p *painter) { p.depth = d }),
			lo:   groundBottom, hi: groundTop,
			want: always(d <= 0),
		})
	}
	for _, isSteep := range []bool{false, true} {
		cases = append(cases, conditionCase{
			name: fmt.Sprintf("steep is %v", isSteep),
			c:    steep{},
			set:  ground(func(p *painter) { p.steep = isSteep }),
			lo:   groundBottom, hi: groundTop,
			want: always(isSteep),
		})
	}
	// aboveSurface holds over the preliminary surface, and says so down to it.
	cases = append(cases, conditionCase{
		name: "above surface 64",
		c:    aboveSurface{},
		set:  ground(func(p *painter) { p.level = 64 }),
		lo:   groundBottom, hi: 200,
		want: holdsFrom(64, 200),
	})
	for _, here := range []uint16{0, 1} {
		cases = append(cases, conditionCase{
			name: fmt.Sprintf("biome %d of a hole and a meadow", here),
			c:    &inBiome{[]bool{false, true}},
			set:  ground(func(p *painter) { p.here = here }),
			lo:   groundBottom, hi: groundTop,
			want: always(here == 1),
		})
	}
	for _, ceiling := range []bool{false, true} {
		for _, addDepth := range []bool{false, true} {
			for _, most := range []int32{0, 3} {
				for _, d := range []int32{-1, 0, 4} {
					// most of the reader is 1+offset, and addSurfaceDepth adds the depth of the surface here. At the floor the ground
					// holds `hold` blocks counted from the top, at the ceiling `hold` blocks counted from the bottom.
					hold := most
					if addDepth {
						hold += d
					}
					var lo, hi int32
					if ceiling {
						lo, hi = groundBottom, groundBottom+hold-1
					} else {
						lo, hi = groundTop-hold+1, groundTop
					}
					cases = append(cases, conditionCase{
						name: fmt.Sprintf("stone depth %v most %d add depth %v with depth %d", ceiling, most, addDepth, d),
						c:    &stoneDepth{ceiling: ceiling, addDepth: addDepth, most: most},
						set:  ground(func(p *painter) { p.depth = d }),
						lo:   groundBottom, hi: groundTop,
						want: holdsFrom(lo, hi),
					})
				}
			}
		}
	}
	for _, addStone := range []bool{false, true} {
		for _, offset := range []int32{-1, 0, 2} {
			for _, multiplier := range []int32{0, 1, -6} {
				// it holds at a height and above, which is the least height less the stone of the ground when the stone counts.
				hold := sea + offset + deep*multiplier
				if addStone {
					hold -= thick
				}
				name := fmt.Sprintf("water %d %d%+d, add stone %v", sea, offset, deep*multiplier, addStone)
				cases = append(cases, conditionCase{
					name: name,
					c:    &water{addStone: addStone, offset: offset, multiplier: multiplier},
					set:  waterSet,
					lo:   0, hi: 200,
					want: holdsFrom(hold, 200),
				})
				cases = append(cases, conditionCase{
					name: name + ", no water",
					c:    &water{addStone: addStone, offset: offset, multiplier: multiplier},
					set:  ground(func(p *painter) { p.water, p.depth, p.above = none, deep, thick }),
					lo:   0, hi: 200,
					want: holdsFrom(0, 200),
				})
				at, hold := int32(60)+offset, int32(60)+offset+deep*multiplier
				if addStone {
					hold -= thick
				}
				cases = append(cases, conditionCase{
					name: fmt.Sprintf("above %d%+d, add stone %v", at, deep*multiplier, addStone),
					c:    &above{addStone: addStone, at: at, multiplier: multiplier},
					set:  aboveSet,
					lo:   0, hi: 200,
					want: holdsFrom(hold, 200),
				})
			}
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			askConditions(t, c.name, c.c, c.set, c.lo, c.hi, c.want)
			askConditions(t, c.name+"/not", &not{c.c}, c.set, c.lo, c.hi, notOf(c.want))
		})
	}

	t.Run("fading", func(t *testing.T) {
		const yes, no = int32(40), int32(70)
		f := &fading{yes: yes, no: no, dice: conditionDice()}
		r := rand.New(rand.NewPCG(1, 2))
		p := conditionPainter(conditionRules(), 1)
		ask := func(y int32) bool {
			p.y, p.x, p.z = y, r.Int32N(4000)-2000, r.Int32N(4000)-2000
			return f.holds(p)
		}
		for y := int32(0); y <= 100; y++ {
			switch {
			case y <= yes: // below `true at and below` it holds always, at it as well
				for range 32 {
					if got := ask(y); !got {
						t.Fatalf("fading at y %d: %v, want true", y, got)
					}
				}
			case y >= no: // above `false at and above` it never holds, at it as well
				for range 32 {
					if got := ask(y); got {
						t.Fatalf("fading at y %d: %v, want false", y, got)
					}
				}
			default: // between them it is by chance, which is neither always true nor always false
				true_, false_ := 0, 0
				for range 256 {
					if ask(y) {
						true_++
					} else {
						false_++
					}
				}
				if true_ == 0 || false_ == 0 {
					t.Errorf("fading at y %d is %d true and %d false of 256, never between true and false", y, true_, false_)
				}
			}
		}
	})

	// sequence gives the first answer, when gives nothing where its condition does not hold, and block always gives its state.
	for _, k := range []struct {
		name  string
		r     rule
		steep bool
		want  uint16
		ok    bool
	}{
		{"a block", block(7), false, 7, true},
		{"when that holds", &when{steep{}, block(1)}, true, 1, true},
		{"when that does not hold", &when{steep{}, block(1)}, false, 0, false},
		{"the first of a sequence", sequence{&when{steep{}, block(1)}, block(2)}, true, 1, true},
		{"the next of a sequence", sequence{&when{steep{}, block(1)}, block(2)}, false, 2, true},
		{"a sequence without an answer", sequence{&when{steep{}, block(1)}}, false, 0, false},
		{"an empty sequence", sequence{}, true, 0, false},
		{"sequences in a sequence", sequence{sequence{&when{steep{}, block(1)}, block(2)}, block(3)}, true, 1, true},
	} {
		p := conditionPainter(conditionRules(), 1)
		p.steep = k.steep
		if got, ok := k.r.at(p); got != k.want || ok != k.ok {
			t.Errorf("%s: %d %v, want %d %v", k.name, got, ok, k.want, k.ok)
		}
	}
}

// always says whether a condition that does not depend on the height holds at all.
func always(ok bool) func(int32) bool { return func(int32) bool { return ok } }

func notOf(want func(int32) bool) func(int32) bool { return func(y int32) bool { return !want(y) } }

// describe names a rule for a failing test.
func describe(r rule) string {
	switch r := r.(type) {
	case block:
		return "block " + strconv.FormatUint(uint64(r), 10)
	case sequence:
		l := make([]string, len(r))
		for i, one := range r {
			l[i] = describe(one)
		}
		return "sequence(" + strings.Join(l, ", ") + ")"
	case *when:
		return "when " + describeCondition(r.c) + " then " + describe(r.then)
	}
	return "?"
}

// describeCondition names a condition for a failing test.
func describeCondition(c condition) string {
	switch c := c.(type) {
	case bare:
		return "bare"
	case steep:
		return "steep"
	case aboveSurface:
		return "above surface"
	case *inBiome:
		return fmt.Sprintf("in biome %v", c.of)
	case *not:
		return "not " + describeCondition(c.c)
	case *stoneDepth:
		return fmt.Sprintf("stone depth ceiling %v add depth %v most %d range %g", c.ceiling, c.addDepth, c.most, c.secondary)
	case *water:
		return fmt.Sprintf("water add stone %v offset %d multiplier %d", c.addStone, c.offset, c.multiplier)
	case *above:
		return fmt.Sprintf("above add stone %v at %d multiplier %d", c.addStone, c.at, c.multiplier)
	case *fading:
		return fmt.Sprintf("fading %d %d", c.yes, c.no)
	case *columnThreshold:
		return fmt.Sprintf("column of %s", describeCondition(&c.threshold))
	case *threshold:
		return fmt.Sprintf("threshold %g %g", c.low, c.high)
	}
	return "?"
}

// randomRule makes a rule out of the kinds of rules.go, nested up to depth, with small random numbers.
func randomRule(r *rand.Rand, norm *noise.Normal, depth int) rule {
	if depth == 0 || r.IntN(4) == 0 {
		return block(uint16(r.IntN(6)))
	}
	switch r.IntN(3) {
	case 0:
		s := make(sequence, 1+r.IntN(3))
		for i := range s {
			s[i] = randomRule(r, norm, depth-1)
		}
		return s
	case 1:
		return &when{randomCondition(r, norm), randomRule(r, norm, depth-1)}
	}
	return &when{&not{randomCondition(r, norm)}, randomRule(r, norm, depth-1)}
}

// randomCondition makes one of the conditions of rules.go with small random numbers. Conditions do not hold other conditions, so it
// has no depth.
func randomCondition(r *rand.Rand, norm *noise.Normal) condition {
	small := func() int32 { return r.Int32N(9) - 4 }
	bounded := func() float64 { return float64(r.IntN(21)-10) / 10 }
	switch r.IntN(10) {
	case 0:
		return bare{}
	case 1:
		return steep{}
	case 2:
		return aboveSurface{}
	case 3:
		return &inBiome{[]bool{r.IntN(2) == 0, r.IntN(2) == 0}}
	case 4:
		return &stoneDepth{ceiling: r.IntN(2) == 0, addDepth: r.IntN(2) == 0, most: small(), secondary: bounded()}
	case 5:
		return &water{addStone: r.IntN(2) == 0, offset: small(), multiplier: small()}
	case 6:
		return &above{addStone: r.IntN(2) == 0, at: small(), multiplier: small()}
	case 7, 8:
		low, high := bounded(), bounded()
		return &threshold{n: norm, low: min(low, high), high: max(low, high)}
	}
	return &columnThreshold{threshold{n: norm, low: -0.1, high: 0.1}, r.IntN(4)}
}

// TestAnswersHoldDownToUntil answers a random rule at the top block of a random ground, remembers how far down the rule says that
// answer holds, and asks it again with a painter of the values of every block below in that ground. The two must agree, because
// paint uses one answer for all of them.
func TestAnswersHoldDownToUntil(t *testing.T) {
	rules := conditionRules()
	norm := rules.secondary
	r := rand.New(rand.NewPCG(7, 11))
	const n = 20_000
	total, usedAgain, blocks := 0, 0, 0
	for range n {
		rule := randomRule(r, norm, 1+r.IntN(3))
		// the ground: `long` blocks from top down, all of them with the same water, depth, level and steep.
		long := 1 + r.IntN(40)
		top := r.Int32N(200) - 60
		g := struct {
			x, z, water, depth, level int32
			steep                     bool
		}{
			x: r.Int32N(4000) - 2000, z: r.Int32N(4000) - 2000,
			water: int32(none), depth: r.Int32N(12) - 3, level: top - r.Int32N(10), steep: r.IntN(2) == 0,
		}
		if r.IntN(2) == 0 {
			g.water = top + int32(r.IntN(10))
		}
		ask := func(y, above, below int32) (uint16, bool, int32) {
			p := conditionPainter(rules, 1)
			p.slots = make([]uint8, rules.slots)
			p.x, p.z, p.y, p.above, p.below = g.x, g.z, y, above, below
			p.water, p.depth, p.level, p.steep = g.water, g.depth, g.level, g.steep
			b, ok := rule.at(p)
			return b, ok, p.until
		}
		b, ok, until := ask(top, 1, int32(long))
		total++
		again := false
		for i := 1; i < long; i++ {
			y := top - int32(i)
			if y < until { // paint asks no rule of the blocks below, because the answer holds down to until
				break
			}
			if got, also, _ := ask(y, int32(i)+1, int32(long)-int32(i)); got != b || also != ok {
				t.Fatalf("%s at the block %d of a ground from %d to %d, x %d z %d, depth %d, level %d, water %d, steep %v: %d %v, want %d %v",
					describe(rule), y, top-int32(long)+1, top, g.x, g.z, g.depth, g.level, g.water, g.steep, got, also, b, ok)
			}
			blocks, again = blocks+1, true
		}
		if again { // the answer of the top block was used again for at least one block below
			usedAgain++
		}
	}
	t.Logf("%d of %d rules answered down to another block, and %d blocks in all asked the rule twice", usedAgain, total, blocks)
	if usedAgain*10 < total {
		t.Errorf("an answer was used again for another block only %d of %d rules", usedAgain, total)
	}
}

// TestColumnThresholdAsksOnce checks that a column threshold of a noise gives what a threshold gives at the same column, and that it
// remembers the answer for the blocks below.
func TestColumnThresholdAsksOnce(t *testing.T) {
	rules := conditionRules()
	norm := conditionNoise(13)
	asked := &columnThreshold{threshold{n: norm, low: -0.1, high: 0.1}, 0}
	askAll := &threshold{n: norm, low: -0.1, high: 0.1}
	r := rand.New(rand.NewPCG(3, 4))
	for range 2_000 {
		p := conditionPainter(rules, 1)
		p.slots = make([]uint8, 1)
		p.x, p.z = r.Int32N(4000)-2000, r.Int32N(4000)-2000
		got, want := asked.holds(p), askAll.holds(p)
		if got != want {
			t.Fatalf("column %d %d at y 0: %v, want %v", p.x, p.z, got, want)
		}
		if p.slots[0] == 0 {
			t.Fatalf("column %d %d: nothing remembered, want the answer", p.x, p.z)
		}
		p.y = 100 // the answer of the column does not change below the block it was asked at
		if got := asked.holds(p); got != want {
			t.Fatalf("column %d %d at y 100: %v, want %v", p.x, p.z, got, want)
		}
	}
}

// TestConditionsDoNotAllocate asks every condition and rule of rules.go once in a loop and checks that nothing is allocated.
func TestConditionsDoNotAllocate(t *testing.T) {
	rules := conditionRules()
	norm := conditionNoise(17)
	p := conditionPainter(rules, 1)
	p.slots = make([]uint8, 4)
	p.x, p.y, p.z, p.above, p.below = 100, 40, -250, 7, 3
	p.water, p.depth, p.level, p.steep = 62, 3, 30, true
	th := &threshold{n: norm, low: -0.1, high: 0.1}
	for _, c := range []struct {
		name string
		ask  func(p *painter) (uint16, bool)
	}{
		{"block", block(3).at},
		{"not", asRule((&not{bare{}}).holds)},
		{"inBiome", asRule((&inBiome{[]bool{false, true}}).holds)},
		{"bare", asRule(bare{}.holds)},
		{"steep", asRule(steep{}.holds)},
		{"aboveSurface", asRule(aboveSurface{}.holds)},
		{"stoneDepth", asRule((&stoneDepth{most: 3, addDepth: true}).holds)},
		{"stoneDepth with a range", asRule((&stoneDepth{most: 3, secondary: 1}).holds)},
		{"water", asRule((&water{offset: 1}).holds)},
		{"above", asRule((&above{at: 60}).holds)},
		{"threshold", asRule(th.holds)},
		{"columnThreshold", asRule((&columnThreshold{*th, 0}).holds)},
		{"fading", asRule((&fading{yes: 20, no: 60, dice: conditionDice()}).holds)},
		{"sequence", sequence{&when{steep{}, block(1)}, block(2)}.at},
		{"when", (&when{steep{}, block(1)}).at},
	} {
		ask := c.ask
		if got := testing.AllocsPerRun(200, func() { _, _ = ask(p) }); got != 0 {
			t.Errorf("%s: %v allocations per run", c.name, got)
		}
	}
}

// asRule gives a condition the shape of a rule, so that one loop can ask both.
func asRule(c func(p *painter) bool) func(p *painter) (uint16, bool) {
	return func(p *painter) (uint16, bool) {
		if c(p) {
			return 1, true
		}
		return 0, false
	}
}

// BenchmarkConditions answers a rule of the kinds of rules.go for the blocks of a chunk, as paint does: one painter for the whole
// chunk, the rules of every column from the top block down.
func BenchmarkConditions(b *testing.B) {
	rules := conditionRules()
	rule := sequence{
		&when{&stoneDepth{most: 3, addDepth: true}, block(2)},
		&when{&water{offset: -1, multiplier: 2}, block(3)},
		&when{&columnThreshold{threshold{n: rules.secondary, low: -0.1, high: 0.1}, 0}, block(4)},
		&when{aboveSurface{}, block(5)},
		block(6),
	}
	p := conditionPainter(rules, 1)
	p.slots = make([]uint8, rules.slots)
	b.ReportAllocs()
	for b.Loop() {
		for x := range int32(16) {
			p.x, p.z = x*37, -x*53
			clear(p.slots)
			for y := int32(80); y >= 64; y-- {
				p.y, p.above, p.below, p.until = y, 81-y, y-63, 64 // as paint does for every block of a ground
				p.water, p.depth, p.level, p.steep = 63, 3, 70, x%4 == 0
				if _, ok := rule.at(p); ok {
					y = p.until - 1 // as paint does when a rule answers
				}
			}
		}
	}
}
