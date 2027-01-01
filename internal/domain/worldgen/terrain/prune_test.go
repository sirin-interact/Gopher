package terrain

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// unpruned returns the same rules, which ask all of them for every block.
func (r *Rules) unpruned() *Rules {
	all := *r
	all.sides = [2]trees{{asks: true, of: slices.Repeat([]rule{r.first}, len(r.biomes))}, {of: []rule{r.first}}}
	return &all
}

// TestPrunedRulesAnswerTheSame paints ground with the pruned rules and with all of them. The ground is the one of the world with other
// biomes in every 4 blocks, and with holes and water in it, so that the rules of all biomes are asked everywhere.
func TestPrunedRulesAnswerTheSame(t *testing.T) {
	for _, name := range []string{"overworld", "nether", "end"} {
		t.Run(name, func(t *testing.T) {
			d, _ := dimension(t, name)
			m, err := d.NewMaker()
			if err != nil {
				t.Fatal(err)
			}
			all := d.rules.unpruned().newPainter(&m.caves)
			r, painted := rand.New(rand.NewPCG(1, 2)), 0
			for range 24 {
				cx, cz := r.Int32N(4000)-2000, r.Int32N(4000)-2000
				m.Make(cx, cz, nil)
				ground, biomes := slices.Clone(m.before), make([]uint16, len(m.before))
				var some [6]uint16
				for i := range some {
					some[i] = uint16(r.IntN(len(d.rules.biomes)))
				}
				salt := r.Uint32()
				for i := range biomes {
					cell := uint32(i>>10)<<8 | uint32(i>>6&3)<<4 | uint32(i>>2&3)
					biomes[i] = some[(cell*2654435761^salt)>>16%uint32(len(some))]
				}
				for range 300 {
					at, s := r.IntN(len(ground)), d.Air
					if r.IntN(3) == 0 {
						s = d.Water
					}
					for i := at; i >= 0 && i > at-256*r.IntN(12); i -= 256 {
						ground[i] = s
					}
				}
				var results [2][]uint16
				for i, p := range []*painter{all, m.painter} {
					blocks := slices.Clone(ground)
					var height [256]int32
					d.measure(blocks, &height)
					m.context.Reset()
					p.prepare(&m.context, cx, cz, false)
					p.paint(cx, cz, blocks, biomes, &height, &m.level)
					results[i] = blocks
				}
				for i, want := range results[0] {
					if want != ground[i] {
						painted++
					}
					if got := results[1][i]; got != want {
						t.Fatalf("chunk %d %d, block %d %d %d of biome %d: %d, want %d", cx, cz, i&15, int(d.Bottom)+i>>8, i>>4&15, biomes[i], got, want)
					}
				}
			}
			if painted == 0 {
				t.Error("nothing was painted")
			}
		})
	}
}

func TestPrune(t *testing.T) {
	yes, no := &inBiome{[]bool{true}}, &inBiome{[]bool{false}}
	sure := func(c condition) (holds, sure bool) {
		in, ok := c.(*inBiome)
		return ok && in.of[0], ok
	}
	for name, c := range map[string]struct{ r, want rule }{
		"holds":            {&when{yes, block(1)}, block(1)},
		"never holds":      {&when{no, block(1)}, nil},
		"not":              {&when{&not{no}, block(1)}, block(1)},
		"not not":          {&when{&not{&not{no}}, block(1)}, nil},
		"nothing to do":    {&when{steep{}, &when{no, block(1)}}, nil},
		"an empty list":    {sequence{&when{no, block(1)}}, nil},
		"one is left":      {sequence{&when{no, block(1)}, block(2)}, block(2)},
		"lists in a list":  {sequence{sequence{&when{steep{}, block(1)}, &when{bare{}, block(2)}}, block(3)}, sequence{&when{steep{}, block(1)}, &when{bare{}, block(2)}, block(3)}},
		"after an answer":  {sequence{&when{yes, block(1)}, block(2)}, block(1)},
		"an answer inside": {sequence{sequence{&when{steep{}, block(1)}, block(2)}, block(3)}, sequence{&when{steep{}, block(1)}, block(2)}},
	} {
		if got := prune(c.r, sure); !sameRule(got, c.want) {
			t.Errorf("%s: %#v, want %#v", name, got, c.want)
		}
	}
}

func sameRule(a, b rule) bool {
	switch a := a.(type) {
	case sequence:
		b, ok := b.(sequence)
		return ok && slices.EqualFunc(a, b, sameRule)
	case *when:
		b, ok := b.(*when)
		return ok && a.c == b.c && sameRule(a.then, b.then)
	}
	_, list := b.(sequence)
	return !list && a == b
}

func BenchmarkPaint(b *testing.B) {
	for _, name := range []string{"overworld", "nether", "end"} {
		d, _ := dimension(b, name)
		m, err := d.NewMaker()
		if err != nil {
			b.Fatal(err)
		}
		for _, k := range []struct {
			name string
			p    *painter
		}{{"pruned", m.painter}, {"all", d.rules.unpruned().newPainter(&m.caves)}} {
			b.Run(name+"/"+k.name, func(b *testing.B) {
				type chunk struct {
					blocks, biomes []uint16
					level, height  [256]int32
				}
				var l []chunk
				for i := range int32(8) {
					g := m.Make(i*37, i*-53, nil)
					c := chunk{blocks: slices.Clone(m.before), biomes: g.Biomes, level: m.level}
					d.measure(c.blocks, &c.height)
					l = append(l, c)
				}
				blocks := make([]uint16, len(m.before))
				m.context.Reset()
				k.p.prepare(&m.context, 0, 0, false)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					c := &l[i%len(l)]
					copy(blocks, c.blocks)
					height := c.height
					k.p.paint(0, 0, blocks, c.biomes, &height, &c.level)
				}
			})
		}
	}
}
