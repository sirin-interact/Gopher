package blocks

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// castPlainly is findBroken as it is easiest to read: every step of a ray looks at its block anew.
func (l *level) castPlainly(x *explosion) {
	const last = raySide - 1
	reach := int32(x.power*1.3/rayLoss*rayStep) + 2
	x.corner, x.side = block.Add(block.At(x.at), -reach, -reach, -reach), 2*reach+1
	x.seen = make([]uint64, int(x.side*x.side*x.side+63)/64)
	for i := range raySide {
		for j := range raySide {
			for k := range raySide {
				if i != 0 && i != last && j != 0 && j != last && k != 0 && k != last {
					continue
				}
				dx, dy, dz := float64(i)/last*2-1, float64(j)/last*2-1, float64(k)/last*2-1
				n := math.Sqrt(dx*dx + dy*dy + dz*dz)
				step := geom.Vec3{X: dx / n * rayStep, Y: dy / n * rayStep, Z: dz / n * rayStep}
				at := x.at
				for force := x.power * (0.7 + l.b.rand.Float32()*0.6); force > 0; force -= rayLoss {
					p := block.At(at)
					s, ok := l.world.Get(p)
					if !ok || !l.inside(p) {
						break
					}
					switch {
					case x.works || x.walls != nil:
						if slices.Contains(x.walls, l.b.table.Block(s)) {
							force = 0
						}
					case !l.b.table.Any(s, registry.Air):
						firm := l.toughness(s)
						if x.resists != nil {
							firm = x.resists(s, firm)
						}
						force -= (firm + 0.3) * 0.3
					}
					if force > 0 && x.reach(p) {
						if x.reached++; !l.b.table.Any(s, registry.Air) {
							x.broken = append(x.broken, p)
							l.behead(x, p)
						}
					}
					at = geom.Vec3{X: at.X + step.X, Y: at.Y + step.Y, Z: at.Z + step.Z}
				}
			}
		}
	}
}

// places are those that the rays have reached, one bit each, wherever they were noted down.
func (x *explosion) places() []uint64 {
	if x.crater == nil {
		return x.seen
	}
	seen := make([]uint64, (len(x.crater.spots)+63)/64)
	for i := range x.crater.spots {
		if x.crater.spots[i].found == x.crater.found {
			seen[i>>6] |= 1 << (i & 63)
		}
	}
	return seen
}

// rough fills the world with patches of all kinds of blocks, among them the heads of pistons on their way.
func (s *scene) rough(r *rand.Rand) {
	names := []string{"stone", "dirt", "sand", "obsidian", "water", "bedrock", "oak_leaves", "glass", "oak_slab[waterlogged=true]", "tnt", "air", "air", "air"}
	around := func(n int32) int32 { return r.Int32N(2*n+1) - n }
	for range 60 {
		a := p3(around(40), r.Int32N(70)-14, around(40))
		s.fill(a, block.Add(a, around(9), around(9), around(9)), names[r.IntN(len(names))])
	}
	for range 300 {
		s.raw(p3(around(40), r.Int32N(70)-14, around(40)), names[r.IntN(len(names))])
	}
	for range 200 {
		at, way := p3(around(30), r.Int32N(60)-10, around(30)), face(r.IntN(6))
		s.l.world.Set(at, s.b.table.Put(s.b.table.Turn(s.state("piston"), way), block.Extended, true))
		s.l.world.Set(block.Next(at, way), s.b.known.mover)
		s.l.adoptData(block.Next(at, way), s.b.known.pistonEntity, &movingData{state: s.b.known.pistonHead, facing: way, extending: true, source: true})
	}
}

func TestRaysBreakTheSameAsWithALookAtEveryStep(t *testing.T) {
	s := newScene(t)
	r := dice(3)
	weak := func(st state, usual float32) float32 { return min(usual, 0.8) + float32(st%7)/8 }
	broken, headless := 0, 0
	for round := range 8 {
		s.rough(r)
		for n := range 120 {
			x := explosion{
				at:    geom.Vec3{X: r.Float64()*100 - 50, Y: r.Float64()*100 - 20, Z: r.Float64()*100 - 50}, // also at the end of the loaded land
				power: r.Float32() * 9,
			}
			switch n % 6 {
			case 0:
				x.at = geom.Vec3{X: math.Floor(x.at.X), Y: math.Floor(x.at.Y), Z: math.Floor(x.at.Z)} // on an edge of four blocks
			case 1:
				x.resists = weak
			case 2:
				x.works, x.walls = true, []registry.ID{s.b.table.Block(s.state("stone")), s.b.table.Block(s.state("glass"))}
			case 3:
				x.walls = []registry.ID{s.b.table.Block(s.state("dirt"))}
			case 4:
				x.power *= 3
			}
			seed, want := uint64(round*1000+n), x
			s.b.rand = dice(seed)
			s.l.castPlainly(&want)
			next := s.b.rand.Uint64()
			s.b.rand = dice(seed)
			s.l.findBroken(&x)
			if s.b.rand.Uint64() != next {
				t.Fatalf("round %d, explosion %d draws other numbers", round, n)
			}
			if !slices.Equal(x.broken, want.broken) || x.reached != want.reached || !slices.Equal(x.places(), want.seen) {
				t.Fatalf("round %d, explosion %d of %v at %v breaks %d blocks of %d places, want %d of %d", round, n, x.power, x.at, len(x.broken), x.reached, len(want.broken), want.reached)
			}
			broken += len(x.broken)
			for _, p := range x.broken {
				if _, ok := s.l.beheaded(p); ok {
					headless++
				}
			}
		}
	}
	if broken < 10000 || headless < 10 {
		t.Errorf("only %d blocks break and %d pistons lose their head", broken, headless)
	}
}

// Explosions in the same place find what is there now, whether a block has changed since the last one or not.
func TestRaysFollowEveryChange(t *testing.T) {
	s := newScene(t)
	r := dice(8)
	s.rough(r)
	places := []geom.Vec3{{X: 0.5, Y: 4.0625, Z: 0.5}, {X: 1.25, Y: 4.0625, Z: 0.5}, {X: -20.5, Y: 9, Z: 3.75}}
	kept, broken := 0, 0
	for n := range 1500 {
		x := explosion{at: places[n/10%len(places)], power: []float32{4, 4, 6, 3}[n/10%4], fire: n%7 == 0}
		if n/10%len(places) == 0 {
			x.at.X += r.Float64()/2 - 0.25
		}
		if r.IntN(3) == 0 {
			p := block.Add(block.At(x.at), r.Int32N(13)-6, r.Int32N(13)-6, r.Int32N(13)-6)
			s.raw(p, []string{"stone", "air", "dirt", "obsidian", "water"}[r.IntN(5)])
		}
		want, far := x, x
		s.b.rand = dice(uint64(n))
		s.l.castPlainly(&want)
		s.b.rand = dice(uint64(n))
		far.corner, far.side = want.corner, want.side
		s.l.castFar(&far, nil)
		if c := &s.l.crater; c.edits == s.l.world.Edits() && c.corner == want.corner && c.side == want.side {
			kept++
		}
		s.b.rand = dice(uint64(n))
		s.l.findBroken(&x)
		if !slices.Equal(x.broken, want.broken) || x.reached != want.reached || !slices.Equal(x.places(), want.seen) {
			t.Fatalf("explosion %d at %v breaks %d blocks of %d places, want %d of %d", n, x.at, len(x.broken), x.reached, len(want.broken), want.reached)
		}
		if broken += len(x.broken); !slices.Equal(x.empty, far.empty) || !slices.Equal(x.broken, far.broken) || x.fire == (len(x.empty) == 0) {
			t.Fatalf("explosion %d: fire may burn at %d places, want %d", n, len(x.empty), len(far.empty))
		}
	}
	if kept < 200 || broken < 10000 {
		t.Errorf("only %d of 1500 explosions could use what was kept, and %d blocks break: that is no good test", kept, broken)
	}
}

// BenchmarkHeapOfTnt is one of the hundred explosions of a tick in which many lie close together, in the air and on the ground.
func BenchmarkHeapOfTnt(b *testing.B) {
	for _, where := range []string{"air", "ground"} {
		b.Run(where, func(b *testing.B) {
			s := newScene(b).floor()
			y := 20.0
			if where == "ground" {
				y = 1
			}
			r := dice(5)
			for range 400 {
				e := s.crowd.add("tnt", geom.Vec3{X: r.Float64()*4 - 2, Y: y + r.Float64(), Z: r.Float64()*4 - 2})
				e.Logic = &Primed{Fuse: 80}
			}
			for n := 0; b.Loop(); n++ {
				s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: float64(n%40)/10 - 2, Y: y + 0.0625, Z: float64(n%7)/4 - 1}, Power: 4, Spares: true})
			}
		})
	}
}

func BenchmarkRays(b *testing.B) {
	s := newScene(b)
	s.rough(dice(3))
	places := make([]geom.Vec3, 64)
	r := dice(4)
	for i := range places {
		places[i] = geom.Vec3{X: r.Float64()*50 - 25, Y: r.Float64()*40 - 5, Z: r.Float64()*50 - 25}
	}
	for n := 0; b.Loop(); n++ {
		s.l.findBroken(&explosion{at: places[n%len(places)], power: 4})
	}
}
