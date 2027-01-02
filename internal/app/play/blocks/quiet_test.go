package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestInertBlocksDoNothing asks each state of each version that the table takes for one that does not answer. Nothing may come of it, whatever is beside it.
func TestInertBlocksDoNothing(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 3, 0)
		var beside []state
		for _, text := range []string{"air", "stone", "water", "lava", "fire", "redstone_block", "redstone_torch", "redstone_wire", "snow_block", "oak_fence", "sand", "observer", "piston[extended=true]", "oak_leaves", "chest", "ice"} {
			if got, err := d.ParseState(text); err == nil {
				beside = append(beside, got)
			}
		}
		inert := map[registry.ID]bool{}
		for i := range d.States {
			if now := state(i); s.b.reactions[i]&answers == 0 {
				inert[s.b.table.Block(now)] = true
				s.l.world.Set(at, now)
				for _, side := range updateOrder {
					for _, other := range beside {
						u := update{at: at, from: block.Next(at, side), side: side, beside: other, block: s.b.table.Block(other), depth: deepest}
						s.l.react(at, &u, u.from)
						s.l.reshape(&u)
					}
				}
				if left := s.waiting(); len(left) > 0 || s.l.get(at) != now || s.l.updates.count != 0 {
					t.Fatalf("%s: %v waits, and the block is %s", d.AppendState(nil, now), left, s.text(at))
				}
			}
		}
		for name, want := range map[string]bool{
			"stone": true, "air": true, "dirt": true, "oak_planks": true, "glass": true, "diamond_ore": true, "white_wool": true,
			"sand": false, "water": false, "lava": false, "redstone_wire": false, "redstone_lamp": false, "observer": false, "comparator": false, "repeater": false, "oak_fence": false, "cobblestone_wall": false,
			"glass_pane": false, "torch": false, "oak_stairs": false, "rail": false, "oak_leaves": false, "lantern": false, "ladder": false, "vine": false, "snow": false, "cactus": false, "tnt": false,
			"piston": false, "hopper": false, "chest": false, "oak_door[half=lower]": false, "fire": false, "farmland": false, "pointed_dripstone": false, "oak_slab[waterlogged=true]": false,
		} {
			if got, err := d.ParseState(name); err == nil && (s.b.reactions[got]&answers == 0) != want {
				t.Errorf("%s is inert: %t, want %t", name, !want, want)
			}
		}
		if len(inert) < len(d.Blocks)/5 {
			t.Errorf("only %d of %d blocks are inert", len(inert), len(d.Blocks))
		}
	})
}

// told hears of every update and lets it happen.
type told struct{ Quiet }

func (told) Wants() Frequent { return Updates }

// TestQuietNeighboursChangeNothing builds the same at random where everybody is asked and where those are left out who take no notice, and wants the same blocks, the same news
// for all others in the same order, and the same work for later.
func TestQuietNeighboursChangeNothing(t *testing.T) {
	seeds := uint64(60)
	if testing.Short() {
		seeds = 6
	}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for seed := range seeds {
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				build := func(listener Listener) (*scene, *diary) {
					s := sceneOf(t, d, "minecraft:overworld", func(e *Env) {
						e.Listener, e.Settings = listener, func(*tick.Level) Settings { return Usual() }
						e.Chained = []int{100000, 150, -1}[seed%3]
					}).floor()
					s.b.hot = listener.Wants()
					return s, s.keepDiary()
				}
				asked, all := build(told{})
				quiet, some := build(Quiet{})
				r := rand.New(rand.NewPCG(seed, 9))
				low := []pos{p3(-3, 1, -3), p3(12, 14, 5), p3(size*16-5, 1, 0)}[seed%3] // at the corner of chunks and sections, and at the edge of what is loaded
				left := 0
				for i := range 250 {
					at := block.Add(low, r.Int32N(5), r.Int32N(4), r.Int32N(5))
					what, how, ticks := state(r.IntN(len(d.States))), []change{notify, notify, 0, rigid, notify | rigid, rigid | unplaced}[r.IntN(6)], r.IntN(3)
					switch r.IntN(4) {
					case 0:
						what = asked.state([]string{"air", "stone", "dirt"}[r.IntN(3)])
					case 1:
						if b := d.BlockOf(asked.l.get(at)); b != nil { // the same block in another state
							what = b.First + what%b.Count()
						}
					}
					if quiet.l.quiet(at) {
						left++
					}
					for _, s := range []*scene{asked, quiet} {
						s.l.set(at, what, how)
						s.run(ticks)
					}
					step := fmt.Sprintf("step %d, %s at %v", i, d.AppendState(nil, what), at)
					if !slices.Equal(*some, *all) {
						t.Fatalf("%s: the news are\n%v, want\n%v", step, *some, *all)
					}
					if got, want := quiet.waiting(), asked.waiting(); !slices.Equal(got, want) {
						t.Fatalf("%s: what waits is\n%v, want\n%v", step, got, want)
					}
					for x := low.X - 3; x < low.X+8; x++ {
						for y := low.Y - 2; y < low.Y+7; y++ {
							for z := low.Z - 3; z < low.Z+8; z++ {
								if p := p3(x, y, z); quiet.l.get(p) != asked.l.get(p) {
									t.Fatalf("%s: %v is %s, want %s", step, p, quiet.text(p), asked.text(p))
								}
							}
						}
					}
					*some, *all = (*some)[:0], (*all)[:0]
				}
				if left < 5 {
					t.Errorf("only %d changes of 250 had quiet neighbours: that is no good test", left)
				}
			})
		}
	})
}

// Who listens hears of all six neighbours, whatever they are.
func TestListenersHearOfInertNeighbours(t *testing.T) {
	a := &asked{}
	s := newScene(t, func(e *Env) { e.Listener = a }).floor()
	s.b.hot = Updates
	s.l.set(p3(0, 1, 0), s.state("stone"), notify)
	if a.n != 6 {
		t.Errorf("a listener hears of %d neighbours, want 6", a.n)
	}
	s.b.hot = 0
	s.l.set(p3(0, 1, 0), block.Air, notify)
	if a.n != 6 {
		t.Errorf("%d calls for a listener that does not want to hear of it", a.n-6)
	}
}

// While updates wait their turn, somebody may still put a block beside a change that does notice it.
func TestWhoComesAmidAChainHearsOfWhatWaits(t *testing.T) {
	for _, listener := range []Listener{told{}, Quiet{}} {
		s := newScene(t, func(e *Env) { e.Listener = listener }).floor()
		s.b.hot = listener.Wants()
		target, lamp := &s.b.kinds[s.b.table.Block(s.state("target"))], &s.b.kinds[s.b.table.Block(s.state("redstone_lamp"))]
		free, beside := p3(4, 2, 0), p3(5, 2, 0)
		heard := 0
		lamp.update = func(*level, pos, state, registry.ID, bool) { heard++ }
		target.update = func(l *level, _ pos, _ state, _ registry.ID, _ bool) {
			if l.get(free) == block.Air {
				l.set(free, s.state("stone"), notify)
				l.set(beside, s.state("redstone_lamp"), notify)
				l.set(block.Next(free, geom.West), s.state("oak_fence"), notify)
			}
		}
		s.b.learnReactions()
		s.put(p3(0, 1, 0), "target")
		heard = 0
		s.put(p3(1, 1, 0), "stone") // which the target hears of
		if heard != 1 {
			t.Errorf("%T: the lamp hears %d times of the block that came before it, want 1", listener, heard)
		}
		s.expect(block.Next(free, geom.West), "oak_fence[east=true]")
	}
}
