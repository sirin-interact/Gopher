package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hearer writes down what there is to hear and every new current, at which it may build something once.
type hearer struct {
	Quiet
	heard []string
	build func()
}

func (*hearer) Wants() Frequent { return Noises | Currents }
func (h *hearer) Noising(_ *tick.Level, what registry.ID, at geom.Vec3, _ *entity.Entity, _ *int32) bool {
	h.heard = append(h.heard, fmt.Sprint("noise ", what, at))
	return true
}
func (h *hearer) Powering(at Place, was int, now *int) {
	h.heard = append(h.heard, fmt.Sprint("current ", at.Pos, was, *now))
	if build := h.build; build != nil {
		h.build = nil
		build()
	}
}

// twoWays are two scenes that are changed alike, one of them with physics and the other one without as soon as the table says that nobody notices.
type twoWays struct {
	t          *testing.T
	table      []byte
	full, fast *scene
	ears       [2]*hearer
	diaries    [2]*diary
	spared     int
}

func inTwoWays(t *testing.T, d *registry.Data) *twoWays {
	w := &twoWays{t: t}
	for i, s := range []**scene{&w.full, &w.fast} {
		w.ears[i] = &hearer{}
		*s = sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = w.ears[i] }).floor()
		(*s).b.hot = w.ears[i].Wants()
		w.diaries[i] = (*s).keepDiary()
	}
	w.table = w.fast.b.Notices()
	return w
}

// unnoticed is the rule that the plugin host goes by.
func (w *twoWays) unnoticed(p pos, now state) bool {
	if w.fast.b.Unsettled() || (w.table[w.fast.l.get(p)]|w.table[now])&Acts != 0 {
		return false
	}
	return !slices.ContainsFunc(updateOrder[:], func(side face) bool { return w.table[w.fast.l.get(block.Next(p, side))]&Answers != 0 })
}

func (w *twoWays) set(p pos, now state) {
	w.setFull(p, now)
	w.setFast(p, now)
}

func (w *twoWays) setFull(p pos, now state) { w.full.b.Set(w.full.l.Level, p, now, true) }

func (w *twoWays) setFast(p pos, now state) {
	if !w.unnoticed(p, now) {
		w.fast.b.Set(w.fast.l.Level, p, now, true)
		return
	}
	w.spared++
	c := w.fast.l.world.Column(p.Chunk())
	section := int(p.Y-c.Dim.MinY)>>4 + 1
	var cells Cells
	c.Blocks(section).Unpack(cells[:])
	cells[(p.Y&15)<<8|(p.Z&15)<<4|p.X&15] = uint16(now)
	w.fast.b.Edit(w.fast.l.Level, c, section, &cells)
}

func (w *twoWays) run(ticks int) {
	w.full.run(ticks)
	w.fast.run(ticks)
}

func (w *twoWays) compare(step string, low, high pos) {
	w.t.Helper()
	if got, want := *w.diaries[1], *w.diaries[0]; !slices.Equal(got, want) {
		w.t.Fatalf("%s: the news are\n%v, want\n%v", step, got, want)
	}
	if got, want := w.ears[1].heard, w.ears[0].heard; !slices.Equal(got, want) {
		w.t.Fatalf("%s: there is to hear\n%v, want\n%v", step, got, want)
	}
	if got, want := w.fast.waiting(), w.full.waiting(); !slices.Equal(got, want) {
		w.t.Fatalf("%s: what waits is\n%v, want\n%v", step, got, want)
	}
	if got, want := *w.fast.news, *w.full.news; !slices.Equal(got.sounds, want.sounds) || len(got.happens) != len(want.happens) || len(got.events) != len(want.events) || len(got.specks) != len(want.specks) {
		w.t.Fatalf("%s: players hear or see\n%v, want\n%v", step, got, want)
	}
	for x := low.X; x <= high.X; x++ {
		for y := low.Y; y <= high.Y; y++ {
			for z := low.Z; z <= high.Z; z++ {
				if p := p3(x, y, z); w.fast.l.get(p) != w.full.l.get(p) {
					w.t.Fatalf("%s: %v is %s, want %s", step, p, w.fast.text(p), w.full.text(p))
				}
			}
		}
	}
	for c := range w.full.l.world.All() {
		got := w.fast.l.world.Column(c.Pos)
		if len(got.Entities) != len(c.Entities) {
			w.t.Fatalf("%s: %d blocks have data, want %d", step, len(got.Entities), len(c.Entities))
		}
		if got.Heights != c.Heights {
			w.t.Fatalf("%s: chunk %v has other heights", step, c.Pos)
		}
		changed, relit := c.ChangedSections(), c.RelightSections()
		if got.ChangedSections() != changed || got.RelightSections() != relit {
			w.t.Fatalf("%s: clients or light hear of sections %v and %v of chunk %v, want %v and %v", step, got.ChangedSections(), got.RelightSections(), c.Pos, changed, relit)
		}
		for i := range c.Sec {
			a, b := &got.Sec[i], &c.Sec[i]
			if a.NonAir != b.NonAir || a.WithFluid != b.WithFluid || a.Ticking != b.Ticking {
				w.t.Fatalf("%s: section %d of chunk %v counts %d blocks, %d with a fluid and %d that tick, want %d, %d and %d", step, i, c.Pos, a.NonAir, a.WithFluid, a.Ticking, b.NonAir, b.WithFluid, b.Ticking)
			}
			if changed.Has(i) && *got.ChangedCells(i) != *c.ChangedCells(i) || relit.Has(i) && *got.RelightCells(i) != *c.RelightCells(i) {
				w.t.Fatalf("%s: clients or light hear of other blocks in section %d of chunk %v", step, i, c.Pos)
			}
		}
	}
	for i := range w.ears {
		w.ears[i].heard, *w.diaries[i] = nil, nil
	}
	*w.fast.news, *w.full.news = news{}, news{}
}

// TestUnnoticedPhysicsLeavesNothingOut puts each state of each version into the open and takes it away again.
func TestUnnoticedPhysicsLeavesNothingOut(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		w := inTwoWays(t, d)
		at := p3(0, 3, 0)
		stone := w.fast.state("stone")
		for i := range d.States {
			now := state(i)
			if w.table[now]&Acts != 0 {
				continue
			}
			b := d.BlockOf(now)
			for _, next := range []state{now, b.First + (now-b.First+1)%b.Count(), stone, now, block.Air} {
				w.set(at, next)
			}
			w.compare(string(d.AppendState(nil, now)), p3(-1, 2, -1), p3(1, 4, 1))
		}
		if w.spared < len(d.States) {
			t.Errorf("only %d changes went the short way", w.spared)
		}
	})
}

// TestUnnoticedPhysicsInRandomPlaces does so in the middle of everything else.
func TestUnnoticedPhysicsInRandomPlaces(t *testing.T) {
	seeds := uint64(40)
	if testing.Short() {
		seeds = 5
	}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for seed := range seeds {
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				w := inTwoWays(t, d)
				r := rand.New(rand.NewPCG(seed, 21))
				low := []pos{p3(-3, 1, -3), p3(12, 14, 5), p3(size*16-5, 1, 0)}[seed%3]
				for i := range 250 {
					at, now := block.Add(low, r.Int32N(5), r.Int32N(4), r.Int32N(5)), state(r.IntN(len(d.States)))
					switch r.IntN(5) {
					case 0, 1:
						now = w.full.state([]string{"air", "stone", "dirt", "glass"}[r.IntN(4)])
					case 2:
						b := d.BlockOf(w.full.l.get(at))
						now = b.First + now%b.Count()
					}
					w.set(at, now)
					w.run(r.IntN(3))
					w.compare(fmt.Sprintf("step %d, %s at %v", i, d.AppendState(nil, now), at), block.Add(low, -3, -2, -3), block.Add(low, 7, 6, 7))
				}
				if w.spared < 5 {
					t.Errorf("only %d changes of 250 went the short way: that is no good test", w.spared)
				}
			})
		}
	})
}

// TestPhysicsAmidAChainIsNoticed lets a plugin build when it hears of a current. The updates of its plain block wait their turn then, and reach what it puts beside that block.
func TestPhysicsAmidAChainIsNoticed(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		w := inTwoWays(t, d)
		free := p3(4, 2, 0)
		for i, set := range []func(pos, state){w.setFull, w.setFast} {
			w.ears[i].build = func() {
				set(free, w.full.state("stone"))
				set(block.Next(free, geom.West), w.full.state("oak_fence"))
			}
		}
		w.set(p3(0, 1, 0), w.full.state("redstone_lamp"))
		w.set(p3(0, 2, 0), w.full.state("redstone_wire"))
		w.set(p3(1, 2, 0), w.full.state("redstone_block"))
		if w.ears[0].build != nil || w.ears[1].build != nil {
			t.Fatal("nobody has heard of a current")
		}
		w.compare("a fence beside a stone", p3(-2, 0, -2), p3(7, 5, 3))
		w.full.expect(block.Next(free, geom.West), "oak_fence[east=true]")
		if w.fast.b.Unsettled() {
			t.Error("updates still wait after the chain")
		}
	})
}
