package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// curious wants to hear of every new current and changes none.
type curious struct{ Quiet }

func (curious) Wants() Frequent { return Currents }

// diary holds what blocks other than wires hear, in order, and what they see when they do.
type diary []string

// keepDiary lets all blocks write down what they are told.
func (s *scene) keepDiary() *diary {
	d := &diary{}
	for i := range s.b.kinds {
		k := &s.b.kinds[i]
		if k.is(wire) || k.update == nil {
			continue
		}
		update := k.update
		k.update = func(l *level, p pos, st state, source registry.ID, moved bool) {
			*d = append(*d, fmt.Sprint(l.world.Time, p, st, source, moved, l.supply(p), len(l.world.Column(p.Chunk()).BlockTicks)))
			update(l, p, st, source, moved)
		}
	}
	return d
}

// meddle makes targets change a block near them whenever they hear of something, as plugins and machines do in the middle of the news of a wire.
func (s *scene) meddle(seed uint64) {
	r, left := rand.New(rand.NewPCG(seed, 5)), 0
	target := &s.b.kinds[s.b.table.Block(s.state("target"))]
	target.update = func(l *level, p pos, _ state, _ registry.ID, _ bool) {
		if l.updates.count == 1 {
			left = 3 // for each chain
		}
		if left--; left < 0 {
			return
		}
		part := [...]string{"redstone_lamp", "stone", "air", "redstone_block", "observer", "glass", "redstone_wire"}[r.IntN(7)]
		how := [...]change{notify, rigid, 0}[r.IntN(3)]
		if at := block.Add(p, r.Int32N(5)-2, r.Int32N(3)-1, r.Int32N(5)-2); at != p {
			l.set(at, s.state(part), how)
		}
	}
	s.b.learnReactions() // now they answer
}

// waiting lists all scheduled ticks and block events in their order.
func (s *scene) waiting() (list []string) {
	for c := range s.l.world.All() {
		for _, queue := range [][]world.ScheduledTick{c.BlockTicks, c.FluidTicks} {
			for _, t := range queue {
				list = append(list, fmt.Sprint(t))
			}
		}
	}
	for _, e := range s.l.events {
		list = append(list, fmt.Sprint(e))
	}
	return list
}

// circuitry is what random machines consist of. Wires are the most frequent.
var circuitry = []string{
	"stone", "glass", "air", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_wire",
	"redstone_block", "redstone_lamp", "copper_bulb", "oak_slab[type=top]", "oak_slab[type=double]", "oak_slab[type=bottom,waterlogged=true]", "oak_stairs[facing=%f]", "oak_fence", "slime_block", "target",
	"repeater[facing=%f,delay=1]", "repeater[facing=%f,delay=2]", "comparator[facing=%f]", "comparator[facing=%f,mode=subtract]", "observer[facing=%f]",
	"redstone_torch", "redstone_wall_torch[facing=%f]", "lever[face=wall,facing=%f,powered=true]", "lever[face=floor]", "stone_button[face=wall,facing=%f]", "piston[facing=%f]", "sticky_piston[facing=%f]", "piston[facing=up]",
	"hopper", "dropper[facing=%f]", "note_block", "tnt", "oak_door[facing=%f]", "oak_trapdoor[facing=%f]", "oak_fence_gate[facing=%f]", "powered_rail", "rail", "activator_rail", "daylight_detector",
	"trapped_chest", "jukebox", "sand", "water", "composter[level=5]", "cauldron", "tripwire_hook[facing=%f]", "oak_pressure_plate", "heavy_core",
}

// TestKnotsChangeNothing builds the same random machines where blocks remember what is around them and where they do not, and wants everybody to
// hear the same.
func TestKnotsChangeNothing(t *testing.T) {
	seeds := uint64(120)
	if testing.Short() {
		seeds = 12
	}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for seed := range seeds {
			t.Run(fmt.Sprint(seed), func(t *testing.T) { // which gives the memory of the worlds back
				set, limit := Usual(), 100000
				set.Wires.Quick = seed%4 == 2
				if seed%5 == 0 {
					limit = 150
				}
				build := func(listener Listener) *scene {
					if seed%4 == 3 {
						defer func(was []key.Key) { d.Features = was }(d.Features)
						d.Features = append(slices.Clip(d.Features), flowFeature)
					}
					s := sceneOf(t, d, "minecraft:overworld", func(e *Env) {
						e.Chained, e.Listener, e.Settings = limit, listener, func(*tick.Level) Settings { return set }
					}).floor()
					s.b.hot = listener.Wants()
					s.meddle(seed)
					return s
				}
				usual, knotted, heard := build(Quiet{}), build(Quiet{}), build(curious{})
				usual.l.world.Heed(world.Mindful{}) // so that nobody can remember anything
				scenes := [...]*scene{usual, knotted, heard}
				diaries := [...]*diary{usual.keepDiary(), knotted.keepDiary(), heard.keepDiary()}
				r := rand.New(rand.NewPCG(seed, 3))
				// At the corner of chunks and sections, and at the edge of what is loaded.
				low := []pos{p3(-3, 1, -3), p3(12, 14, 5), p3(size*16-6, 1, 0)}[seed%3]
				wide := pos{X: 6, Y: 3, Z: 6}
				for _, s := range scenes {
					if low.Y > 1 {
						s.fill(p3(low.X-2, low.Y-1, low.Z-2), p3(low.X+8, low.Y-1, low.Z+8), "stone")
					}
				}
				check := func(i int, step string) {
					t.Helper()
					other := scenes[i]
					if a, b := *diaries[0], *diaries[i]; !slices.Equal(a, b) {
						n := 0
						for n < min(len(a), len(b)) && a[n] == b[n] {
							n++
						}
						t.Fatalf("seed %d, %s: news %d differ:\n%v\nwant\n%v", seed, step, n, b[n:min(n+3, len(b))], a[n:min(n+3, len(a))])
					}
					if a, b := usual.waiting(), other.waiting(); !slices.Equal(a, b) {
						t.Fatalf("seed %d, %s: other ticks wait:\n%v\nwant\n%v", seed, step, b, a)
					}
					for x := low.X - 4; x < low.X+wide.X+4; x++ {
						for y := low.Y - 1; y < low.Y+wide.Y+3; y++ {
							for z := low.Z - 4; z < low.Z+wide.Z+4; z++ {
								if at := p3(x, y, z); usual.l.get(at) != other.l.get(at) {
									t.Fatalf("seed %d, %s: %v is %s, want %s", seed, step, at, other.text(at), usual.text(at))
								}
							}
						}
					}
				}
				for i := range 160 {
					at := block.Add(low, r.Int32N(wide.X), r.Int32N(wide.Y), r.Int32N(wide.Z))
					part, way, how, ticks, another := circuitry[r.IntN(len(circuitry))], block.Sides[r.IntN(4)], r.IntN(18), r.IntN(4), r.Uint32()
					part = strings.ReplaceAll(part, "%f", [...]string{geom.North: "north", geom.South: "south", geom.West: "west", geom.East: "east"}[way])
					if _, err := d.ParseState(part); err != nil {
						part = "stone" // the version has no such block
					}
					for _, s := range scenes {
						switch {
						case how == 0:
							s.raw(at, part) // as a structure or a plugin does, so that some things float and some wires go nowhere
						case how < 6: // the same block in another state, also one that it does not come to by itself
							was := s.l.get(at)
							b := s.data.BlockOf(was)
							s.l.set(at, b.First+state(another)%b.Count(), [...]change{0, notify, notify, rigid, notify | rigid}[how-1])
						case how == 6:
							s.b.Reconfigure()
							s.l.set(at, s.state(part), rigid)
						default:
							s.put(at, part)
						}
						s.run(ticks)
					}
					for n, who := range []string{1: "alone", 2: "with a listener"} {
						if n > 0 {
							check(n, fmt.Sprintf("%s, %d: %s at %v", who, i, part, at))
						}
					}
					for _, d := range diaries {
						*d = (*d)[:0]
					}
				}
				for i, s := range scenes {
					if slices.ContainsFunc(s.l.knots.list, func(k knot) bool { return k.knows != 0 }) != (i > 0) {
						t.Fatalf("seed %d: scene %d is the wrong one to remember something", seed, i)
					}
				}
				for i, k := range knotted.l.knots.list {
					if k.busy != 0 {
						t.Fatalf("seed %d: knot %d stays busy", seed, i)
					}
				}
			})
		}
	})
}

// Not all that a wire depends on is another block at a place next to it.
func TestWiresNoticeSmallChanges(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	power := func(want int) {
		t.Helper()
		if got := s.b.table.Get(s.l.get(at), block.Power); got != want {
			t.Errorf("the wire has power %d, want %d", got, want)
		}
	}
	twice := func(what string, f func()) {
		t.Run(what, func(t *testing.T) {
			s.t = t
			s.put(at, "redstone_wire")
			f() // when nobody knows the wire
			f() // when it knows all that is around
			for _, side := range []geom.Face{geom.West, geom.East, geom.Up} {
				s.put(block.Next(at, side), "air")
			}
			power(0)
		})
	}
	twice("the power of a comparator", func() {
		s.put(p3(1, 1, 0), "comparator[facing=east]")
		for _, level := range []int{3, 6, 2} {
			s.put(p3(2, 1, 0), fmt.Sprintf("composter[level=%d]", level))
			s.run(3)
			power(level)
		}
	})
	s.put(p3(2, 1, 0), "air")
	twice("who looks into a chest", func() {
		s.put(p3(1, 1, 0), "trapped_chest")
		d := s.l.storageAt(p3(1, 1, 0))
		for _, viewers := range []int{1, 3, 0} {
			s.l.moveLid(p3(1, 1, 0), s.l.get(p3(1, 1, 0)), d, viewers-d.viewers, false, false)
			power(viewers)
		}
	})
	twice("a half block that becomes a whole one", func() {
		s.put(p3(1, 1, 0), "oak_slab[type=double]")
		s.put(p3(1, 2, 0), "redstone_wire")
		s.put(p3(2, 2, 0), "redstone_block")
		power(14)
		s.put(p3(1, 1, 0), "oak_slab[type=top]") // power comes down from a whole block only
		power(0)
		s.put(p3(1, 1, 0), "oak_slab[type=double]")
		power(14)
		s.put(p3(2, 2, 0), "air")
		s.put(p3(1, 2, 0), "air")
	})
}

// What the table says about a state has to be true wherever a block of it is.
func TestSignals(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 0)
		for i := range s.b.kinds {
			k := &s.b.kinds[i]
			if k.power == nil && k.strong == nil || k.is(wire) {
				continue
			}
			for st := d.Blocks[i].First; st < d.Blocks[i].First+d.Blocks[i].Count(); st++ {
				s.l.world.Set(at, st)
				for side := geom.Down; side <= geom.East; side++ {
					weak, strong := 0, 0
					if k.power != nil {
						weak = k.power(s.l, at, st, side)
					}
					if k.strong != nil {
						strong = k.strong(s.l, at, st, side)
					}
					if l := s.l; l.strong(at, side) != strong || l.b.signals[st].about&conducts == 0 && l.weak(at, side) != weak || l.weak(at, side) < weak {
						t.Fatalf("%s gives %d and %d to side %d, want %d and %d", s.text(at), l.weak(at, side), l.strong(at, side), side, weak, strong)
					}
				}
			}
		}
	})
}

func TestRegister(t *testing.T) {
	var r register
	want, dice := map[pos]int32{}, rand.New(rand.NewPCG(1, 2))
	for i := range int32(40000) {
		p := pos{X: dice.Int32N(40) - 20, Y: dice.Int32N(40) - 20, Z: dice.Int32N(40) - 20}
		number, known := want[p]
		if !known {
			number = -1
		}
		if got := r.find(p); got != number {
			t.Fatalf("%v has %d, want %d", p, got, number)
		}
		if r.add(p, i) == known {
			t.Fatalf("%v is added: %v", p, !known)
		}
		if !known {
			want[p] = i
		}
		if dice.IntN(3000) == 0 {
			if r.clear(); dice.IntN(2) == 0 {
				r.round = ^uint32(0) // the last one
				clear(r.entries)
			}
			clear(want)
		}
	}
}

// Chunks come and go beside wires, and structures replace whole sections.
func TestKnotsForgetChunks(t *testing.T) {
	s := newScene(t).floor()
	at := p3(14, 1, 5)
	for x := int32(8); x < 16; x++ {
		s.put(p3(x, 1, 5), "redstone_wire")
	}
	lit := func(want int) {
		t.Helper()
		s.l.around(p3(8, 1, 5), registry.None, noFace)
		if got := s.b.table.Get(s.l.get(p3(8, 1, 5)), block.Power); got != want {
			t.Errorf("the end of the wire has power %d, want %d", got, want)
		}
	}
	s.put(p3(16, 1, 5), "redstone_block")
	lit(8)
	pos, w := geom.ChunkPos{X: 1}, s.l.world
	w.Remove(pos)
	s.l.around(p3(16, 1, 5), registry.None, noFace)
	lit(0)
	c := s.l.Dim.NewColumn(pos)
	c.Status = world.Full
	if err := w.Add(c); err != nil {
		t.Fatal(err)
	}
	s.put(p3(16, 1, 5), "redstone_block")
	lit(8)
	var cells Cells
	c = w.Column(at.Chunk())
	section := int(at.Y-s.l.Dim.MinY)>>4 + 1
	c.Blocks(section).Unpack(cells[:])
	for i := range cells {
		if x := i & 15; i>>8 >= 1 {
			if cells[i] = uint16(s.state("stone")); i>>8 == 1 && i>>4&15 == 5 && x >= 8 {
				cells[i] = uint16(s.state("redstone_wire[east=side,west=side]"))
			}
		}
	}
	s.b.Edit(s.l.Level, c, section, &cells)
	s.l.around(p3(16, 1, 5), registry.None, noFace)
	lit(8)
}

// A structure may bring wires that go where nothing is. They notice when a wire beside them, also a step down, gets another power.
func TestWiresCorrectOthers(t *testing.T) {
	s := newScene(t).floor()
	at, source := p3(0, 1, 0), p3(-1, 1, 0)
	s.put(at, "redstone_wire")
	for _, beside := range []pos{p3(1, 1, 0), p3(1, 0, 0)} {
		s.l.set(p3(1, 0, 0), s.state("stone"), rigid)
		s.l.set(p3(1, 1, 0), block.Air, rigid)
		s.l.set(p3(1, -1, 0), s.state("stone"), rigid)
		for range 3 { // not only when the first wire looks around for the first time
			wrong := s.state("redstone_wire[north=side,south=side]")
			s.l.set(beside, wrong, rigid)
			s.put(at, "redstone_wire[east=side,west=side]")
			s.l.set(beside, s.b.table.With(wrong, block.Power, s.b.table.Get(s.l.get(beside), block.Power)), rigid)
			s.put(source, "redstone_block")
			s.expect(beside, "redstone_wire[power=14,east=side,west="+map[int32]string{1: "side", 0: "up"}[beside.Y]+",north=none,south=none]")
			s.put(source, "air")
			s.expect(beside, "redstone_wire[power=0]")
		}
	}
}

// A block that comes while the news of a wire spread hears the rest of them.
func TestNewcomersHear(t *testing.T) {
	lit := func(remember bool) (list []int32) {
		s := newScene(t).floor()
		if !remember {
			s.l.world.Heed(world.Mindful{})
		}
		target := &s.b.kinds[s.b.table.Block(s.state("target"))]
		for x := int32(-40); x < 40; x += 4 { // the order of the news depends on the place
			at := p3(x, 1, 0)
			s.put(at, "redstone_wire")
			s.put(p3(x-1, 1, 0), "target")
			target.update = func(l *level, _ pos, _ state, _ registry.ID, _ bool) {
				l.set(p3(x+1, 0, 0), s.state("redstone_lamp"), rigid)
			}
			s.put(p3(x, 1, 1), "redstone_block")
			target.update = nil
			if s.is(p3(x+1, 0, 0), block.Lit) {
				list = append(list, x)
			}
		}
		return list
	}
	if want, got := lit(false), lit(true); len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("the lamps at %v are on, want %v", got, want)
	}
}

// entangle makes knots at random places of some chunks.
func (l *level) entangle(n int, chunks int32, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 1))
	for range n {
		l.tie(pos{X: r.Int32N(16*chunks) - 8*chunks, Y: r.Int32N(300) - 60, Z: r.Int32N(16*chunks) - 8*chunks}, 0)
	}
}

// TestUntieFindsAllKnotsNear wants a chunk to untie all knots that reach into it and no others.
func TestUntieFindsAllKnotsNear(t *testing.T) {
	s := newScene(t)
	for round := range uint64(3) { // the later ones use what clear has left
		s.l.entangle(3000, 6, round)
		touched, all := 0, 0
		for x := int32(-5); x <= 5; x++ {
			for z := int32(-5); z <= 5; z++ {
				c := geom.ChunkPos{X: x, Z: z}
				for i := range s.l.knots.list {
					s.l.knots.list[i].knows = minded
				}
				s.l.untie(c)
				for i := range s.l.knots.list {
					k := &s.l.knots.list[i]
					near := k.at.X+knotReach >= x*16 && k.at.X-knotReach <= x*16+15 && k.at.Z+knotReach >= z*16 && k.at.Z-knotReach <= z*16+15
					if all++; near {
						touched++
					}
					if (k.knows == 0) != near {
						t.Fatalf("round %d: the knot at %v knows %b after chunk %v has gone", round, k.at, k.knows, c)
					}
				}
			}
		}
		if touched == 0 || touched == all {
			t.Fatalf("%d of %d knots were untied", touched, all)
		}
		s.l.knots.clear()
		if s.l.untie(geom.ChunkPos{}); s.l.knots.find(pos{}) >= 0 {
			t.Fatal("there are still knots")
		}
	}
}

// BenchmarkUntie is what a level with many machines pays for a chunk that goes away.
func BenchmarkUntie(b *testing.B) {
	for _, n := range []int{300, 30000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s := newScene(b)
			s.l.entangle(n, 12, 1)
			for b.Loop() {
				s.l.untie(geom.ChunkPos{})
			}
		})
	}
}
