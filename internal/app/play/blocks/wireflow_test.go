package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// order notes who hears of a change, one after the other.
type order struct {
	Quiet
	list []pos
}

func (*order) Wants() Frequent                          { return Updates }
func (o *order) Updating(_ Place, p geom.BlockPos) bool { o.list = append(o.list, p); return true }

// flowing is a scene with the redstone experiment, if it is on.
func flowing(t *testing.T, on bool, seed uint64) (*scene, *order) {
	d, o := *usualVersion(t), &order{}
	if on {
		d.Features = append(slices.Clip(d.Features), flowFeature)
	}
	return sceneOf(t, &d, "minecraft:overworld", func(e *Env) { e.Listener, e.Seed = o, seed }).floor(), o
}

// toward returns the place so many blocks ahead, to the right and up from the origin of somebody who looks to a side.
func toward(way face, ahead, right, up int32) pos {
	p := p3(0, 1+up, 0)
	for range ahead {
		p = block.Next(p, way)
	}
	side := block.Right(way)
	if right < 0 {
		side, right = block.Left(way), -right
	}
	for range right {
		p = block.Next(p, side)
	}
	return p
}

// relative is the opposite of toward for a list. It names each place once and leaves out the source and what is around it.
func relative(way face, list []pos) (seen []string) {
	names := map[pos]string{}
	for ahead := int32(2); ahead < 9; ahead++ {
		for right := int32(-6); right <= 6; right++ {
			for up := int32(-1); up <= 4; up++ {
				names[toward(way, ahead, right, up)] = fmt.Sprint(ahead, right, up)
			}
		}
	}
	for _, p := range list {
		if n := names[p]; n != "" && !slices.Contains(seen, n) {
			seen = append(seen, n)
		}
	}
	return seen
}

// TestFlowsGoByTheirSource builds the same machine to all four sides. The order in which its blocks hear of a change must turn with it.
func TestFlowsGoByTheirSource(t *testing.T) {
	name := func(f face) string { return [...]string{"down", "up", "north", "south", "west", "east"}[f] }
	arms := func(s *scene, way face, from, up int32) {
		for _, at := range [][2]int32{{0, 0}, {1, 0}, {2, 0}, {1, 1}, {1, -1}, {1, 2}, {1, -2}} {
			if p := toward(way, from+at[0], at[1], up-1); s.name(p) == "air" {
				s.put(p, "glass")
			}
			s.put(toward(way, from+at[0], at[1], up), "redstone_wire")
		}
	}
	for what, x := range map[string]struct {
		build func(s *scene, way face)
		set   func(s *scene, way face)
	}{
		"a block behind": {
			func(s *scene, way face) { arms(s, way, 1, 0) },
			func(s *scene, way face) { s.put(toward(way, 0, 0, 0), "redstone_block") },
		},
		"a repeater into the block below": {
			func(s *scene, way face) {
				s.put(toward(way, 3, 0, 0), "stone")
				s.put(toward(way, 2, 0, 0), "repeater[facing="+name(block.Opposite(way))+"]")
				arms(s, way, 3, 1)
			},
			func(s *scene, way face) { s.put(toward(way, 1, 0, 0), "redstone_block") },
		},
		"a lever at the block below": {
			func(s *scene, way face) {
				s.put(toward(way, 3, 0, 0), "stone")
				s.put(toward(way, 2, 0, 0), "lever[face=wall,facing="+name(block.Opposite(way))+"]")
				arms(s, way, 3, 1)
			},
			func(s *scene, way face) {
				at, p := toward(way, 2, 0, 0), s.player()
				p.stand(float64(at.X)+0.5, float64(at.Y)+3, float64(at.Z)+0.5, 0, 90)
				p.click(at, block.Opposite(way))
			},
		},
	} {
		play := func(on bool, way face) []string {
			s, o := flowing(t, on, uint64(way))
			x.build(s, way)
			s.run(20)
			o.list = nil
			x.set(s, way)
			s.run(4)
			if n := power(s, toward(way, 3, 0, map[bool]int32{true: 0, false: 1}[what == "a block behind"])); n < 13 {
				t.Fatalf("%s: the wire has a power of %d", what, n)
			}
			return relative(way, o.list)
		}
		want := play(true, geom.East)
		usual, turns := play(false, geom.East), true
		for _, way := range []face{geom.South, geom.West, geom.North} {
			if got := play(true, way); !slices.Equal(got, want) {
				t.Errorf("%s, to the %s:\n got %v\nwant %v", what, name(way), got, want)
			}
			turns = turns && slices.Equal(play(false, way), usual)
		}
		if turns {
			t.Errorf("%s: the usual order turns, too, so this shows nothing", what)
		}
	}
}

// TestWiresOfAllKindsAgree builds the same machines with the usual wires, the experiment and quick wires.
func TestWiresOfAllKindsAgree(t *testing.T) {
	for seed := range uint64(100) {
		usual, _ := flowing(t, false, seed)
		flow, _ := flowing(t, true, seed)
		quick, _ := wired(t, Wires{Quick: true})
		r := rand.New(rand.NewPCG(seed, 2))
		parts := []string{"stone", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_block", "glass", "air", "air", "oak_slab[type=top]", "redstone_torch"}
		size := p3(6, 3, 6)
		for i := range 250 {
			at := p3(r.Int32N(size.X), 1+r.Int32N(size.Y), r.Int32N(size.Z))
			part := parts[r.IntN(len(parts))]
			for _, s := range []*scene{usual, flow, quick} {
				if name, _, _ := strings.Cut(part, "["); s.name(at) != name {
					s.l.set(at, s.l.settle(at, s.state(part)), notify)
				}
			}
			for x := range size.X {
				for y := range size.Y {
					for z := range size.Z {
						p := p3(x, 1+y, z)
						for what, s := range map[string]*scene{"in the experiment": flow, "with quick wires": quick} {
							if s.text(p) != usual.text(p) {
								t.Fatalf("seed %d, step %d, %s at %v: %s %v is %s, want %s", seed, i, part, at, what, p, s.text(p), usual.text(p))
							}
						}
					}
				}
			}
		}
	}
}

// holder is a plugin that gives some wires a power of its own, or replaces them.
type holder struct {
	Quiet
	power func(p pos, old, now int) int
}

func (*holder) Wants() Frequent                        { return Currents }
func (h *holder) Powering(at Place, old int, now *int) { *now = h.power(at.Pos, old, *now) }

// holding is a scene with the experiment, if it is on, and with a plugin.
func holding(t *testing.T, on bool, power func(p pos, old, now int) int) *scene {
	d := *usualVersion(t)
	if on {
		d.Features = append(slices.Clip(d.Features), flowFeature)
	}
	s := sceneOf(t, &d, "minecraft:overworld", func(e *Env) { e.Listener = &holder{power: power} }).floor()
	s.run(1) // only from now on plugins are asked
	return s
}

func TestWiresBehindOneThatAPluginHolds(t *testing.T) {
	third := p3(3, 1, 0)
	for what, x := range map[string]struct {
		power   func(old, now int) int
		on, off []int
	}{
		"off":       {func(int, int) int { return 0 }, []int{15, 14, 0, 0, 0, 0, 0, 0}, []int{0, 0, 0, 0, 0, 0, 0, 0}},
		"as it was": {func(old, _ int) int { return old }, []int{15, 14, 0, 0, 0, 0, 0, 0}, []int{0, 0, 0, 0, 0, 0, 0, 0}},
		"weaker":    {func(int, int) int { return 5 }, []int{15, 14, 5, 4, 3, 2, 1, 0}, []int{3, 4, 5, 4, 3, 2, 1, 0}},
		"full":      {func(int, int) int { return 15 }, []int{15, 14, 15, 14, 13, 12, 11, 10}, []int{13, 14, 15, 14, 13, 12, 11, 10}},
	} {
		asked := map[pos]int{}
		s := holding(t, true, func(p pos, old, now int) int {
			if asked[p]++; p == third {
				return x.power(old, now)
			}
			return now
		})
		for i := range int32(8) {
			s.put(p3(1+i, 1, 0), "redstone_wire")
		}
		s.put(p3(6, 0, 0), "redstone_lamp")
		wants := func(when string, want []int) {
			t.Helper()
			s.run(20)
			got := make([]int, len(want))
			for i := range got {
				got[i] = power(s, p3(1+int32(i), 1, 0))
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s, %s: the wires have %v, want %v", what, when, got, want)
			}
			if lit := s.is(p3(6, 0, 0), block.Lit); lit != (want[5] > 0) {
				t.Errorf("%s, %s: the lamp shines: %v", what, when, lit)
			}
		}
		clear(asked)
		s.put(p3(0, 1, 0), "redstone_block")
		wants("with power", x.on)
		if asked[third] != 1 {
			t.Errorf("%s: plugins are asked %d times about the wire that one holds", what, asked[third])
		}
		s.put(p3(0, 1, 0), "air")
		wants("without power", x.off)
	}
}

// TestWiresSettleAroundHeldOnes builds machines while a plugin keeps some wires off and replaces others.
func TestWiresSettleAroundHeldOnes(t *testing.T) {
	size := p3(6, 3, 6)
	parts := []string{"stone", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_block", "glass", "air", "air", "oak_slab[type=top]", "redstone_torch"}
	for seed := range uint64(60) {
		held := func(p pos) bool { return (uint64(p.X)+2*uint64(p.Y)+3*uint64(p.Z)+seed)%7 == 0 }
		var flow *scene
		breaks := false
		keep := func(p pos, _, now int) int {
			if held(p) {
				return 0
			}
			if breaks && (uint64(p.X)+5*uint64(p.Z)+seed)%11 == 0 {
				flow.l.set(p, flow.state("air"), notify)
			}
			return now
		}
		usual := holding(t, false, keep)
		flow = holding(t, true, keep)
		r := rand.New(rand.NewPCG(seed, 3))
		for i := range 250 {
			at, part := p3(r.Int32N(size.X), 1+r.Int32N(size.Y), r.Int32N(size.Z)), parts[r.IntN(len(parts))]
			for _, s := range []*scene{usual, flow} {
				if name, _, _ := strings.Cut(part, "["); s.name(at) != name {
					breaks = s == flow && seed%2 == 1
					s.l.set(at, s.l.settle(at, s.state(part)), notify)
					breaks = false
				}
			}
			for x := range size.X {
				for y := range size.Y {
					for z := range size.Z {
						p := p3(x, 1+y, z)
						if seed%2 == 0 && flow.text(p) != usual.text(p) {
							t.Fatalf("seed %d, step %d, %s at %v: %v is %s, without the experiment %s", seed, i, part, at, p, flow.text(p), usual.text(p))
						}
						if flow.name(p) == "redstone_wire" && !held(p) && power(flow, p) != flow.l.wireStrength(p) {
							t.Fatalf("seed %d, step %d, %s at %v: %v is %s, but gets a power of %d", seed, i, part, at, p, flow.text(p), flow.l.wireStrength(p))
						}
					}
				}
			}
		}
	}
}

func TestFlowsNeedTheExperiment(t *testing.T) {
	d := *usualVersion(t)
	for _, on := range []bool{false, true} {
		if on {
			d.Features = append(slices.Clone(d.Features), key.Key("minecraft:redstone_experiments"))
		}
		if s := sceneOf(t, &d, "minecraft:overworld"); s.b.directed != on {
			t.Errorf("the flow is %v", s.b.directed)
		}
	}
}
