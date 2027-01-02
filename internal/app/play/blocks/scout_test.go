package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// onlooker lets nothing change and remembers where something would have.
type onlooker struct {
	Quiet
	seen map[pos]int
}

func (w *onlooker) Becoming(at Place, _ state, _ Reason, _ pos) bool { w.seen[at.Pos]++; return false }

func (w *onlooker) Igniting(at Place, _ Spark, _ *entity.Entity, _ pos) bool {
	w.seen[at.Pos]++
	return false
}

func TestSpotsAreWhereTheyWere(t *testing.T) {
	p, seen := p3(-17, 40, 31), map[stride]bool{}
	for x := int32(-2); x <= 2; x++ {
		for y := int32(-3); y <= 2; y++ {
			for z := int32(-2); z <= 2; z++ {
				s := strideTo(x, y, z)
				if seen[s] = true; s.from(p) != block.Add(p, x, y, z) {
					t.Errorf("%d,%d,%d becomes %v", x, y, z, s.from(p))
				}
			}
		}
	}
	if len(seen) != 150 {
		t.Errorf("%d different spots", len(seen))
	}
}

// TestScoutedGrassSpreadsAsGrassDoes compares what workers find with the random tick itself, on rough land.
func TestScoutedGrassSpreadsAsGrassDoes(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		w := &onlooker{}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = w })
		r, list := dice(9), []string{"dirt", "dirt", "dirt", "air", "air", "glass", "stone", "water", "snow[layers=1]", "oak_slab[type=bottom]", "grass_block"}
		const tries = 3000
		some := 0
		for range 60 {
			p := p3(r.Int32N(40)-20, 5, r.Int32N(40)-20)
			for x := int32(-1); x <= 1; x++ {
				for y := int32(-3); y <= 2; y++ {
					for z := int32(-1); z <= 1; z++ {
						s.raw(block.Add(p, x, y, z), list[r.IntN(len(list))])
					}
				}
			}
			s.raw(p, "grass_block")
			grass := s.l.get(p)
			w.seen = map[pos]int{}
			for range tries {
				randomGrass(s.l, p, grass)
			}
			want := w.seen
			w.seen = map[pos]int{}
			for range tries {
				for _, x := range scoutGrass(s.l, p, grass, r.Uint64(), nil) {
					s.l.runPick(x)
				}
			}
			for at := range want {
				some++
				if w.seen[at] == 0 {
					t.Errorf("workers never find %v from %v", at, p)
				}
			}
			for at, n := range w.seen {
				if was := want[at]; n < was*2/3 || n > was*3/2 {
					t.Errorf("workers find %v from %v %d times, the grass %d times", at, p, n, was)
				}
			}
		}
		if some < 100 {
			t.Errorf("only %d places", some)
		}
	})
}

// TestLavaLightsWhatBurns: in one of three turns lava looks at three of the nine blocks around it, else one or two blocks up.
func TestLavaLightsWhatBurns(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		w := &onlooker{}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = w })
		p, lava := p3(0, 5, 0), s.state("lava")
		const tries = 54000
		for name, c := range map[string]struct {
			at    []pos
			put   string
			wants map[pos]int
		}{
			"nothing":             {nil, "", map[pos]int{}},
			"stone":               {[]pos{p3(1, 5, 0)}, "stone", map[pos]int{}},
			"planks beside":       {[]pos{p3(1, 5, 0)}, "oak_planks", map[pos]int{p3(1, 6, 0): tries / 3 * 3 / 9, p3(0, 6, 0): 0}},
			"planks far above":    {[]pos{p3(2, 8, 2)}, "oak_planks", map[pos]int{p3(2, 7, 2): tries / 3 / 81}},
			"planks below a roof": {[]pos{p3(1, 5, 0), p3(1, 6, 0)}, "oak_planks", nil},
		} {
			s.fill(p3(-3, 3, -3), p3(3, 9, 3), "air")
			s.raw(p, "lava")
			for _, at := range c.at {
				s.raw(at, c.put)
			}
			w.seen = map[pos]int{}
			r := dice(3)
			for range tries {
				for _, x := range s.l.scoutLava(p, lava, r.Uint64(), nil) {
					s.l.runPick(x)
				}
			}
			for at, n := range w.seen {
				if !s.l.air(at) || !s.l.lavaIgnites(at) || at.Y <= p.Y {
					t.Errorf("%s: fire at %v", name, at)
				}
				if want, known := c.wants[at]; c.wants != nil && known && want > 0 && (n < want*4/5 || n > want*9/5) {
					t.Errorf("%s: %d fires at %v, want about %d", name, n, at, want)
				}
			}
			if name == "nothing" || name == "stone" {
				continue
			}
			if len(w.seen) == 0 {
				t.Errorf("%s: no fire", name)
			}
			s.rules["minecraft:fire_spread_radius_around_player"] = 0
			w.seen = map[pos]int{}
			s.l.scorch(p, block.Next(c.at[0], geom.Up))
			s.rules["minecraft:fire_spread_radius_around_player"] = -1
			if len(w.seen) != 0 {
				t.Errorf("%s: fire against the rules", name)
			}
		}
	})
}
