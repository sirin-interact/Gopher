package publish

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestCellIndexMatchesView(t *testing.T) {
	var s cellIndex
	for pass := range 3 {
		cells := map[geom.ChunkPos]*cell{}
		for z := int32(50); z >= -50; z-- {
			for x := int32(70); x >= -70; x-- {
				if z != 0 && (pass == 0 || (x*x+3*z)%int32(4+pass) != 0) {
					continue
				}
				p := geom.ChunkPos{X: x, Z: z}
				c := &cell{pos: p}
				cells[p] = c
				s.add(c)
			}
		}
		s.build()
		var got, want []*cell
		for r := int32(0); r <= maxView; r++ {
			for _, p := range []geom.ChunkPos{{}, {X: -34, Z: 13}, {X: 70, Z: -50}, {X: -102}, {Z: 101}} {
				a := area{p, r}
				got, want = got[:0], want[:0]
				scanArea(a, func(p geom.ChunkPos) {
					if c := cells[p]; c != nil {
						want = append(want, c)
					}
				})
				s.each(a, func(c *cell) { got = append(got, c) })
				if !slices.Equal(got, want) {
					t.Fatalf("different cells or order for %v, pass %d", a, pass)
				}
			}
		}
		s.reset()
	}
}

func TestWatchersFollowThePublishedView(t *testing.T) {
	r := newRig(t, 4, nil)
	l, other := r.addLevel(1), r.addLevel(1)
	r.loadAround(l, 16)
	a := r.join(l, -129, 0, 6)
	b := r.join(l, -128, 0, 6)
	c := r.join(l, -127, 0, 6)
	d := r.join(l, 127, 0, 6)
	r.join(other, -129, 0, 6)
	e := r.spawn(l, cowType, -129, 0)
	check := func(want ...entity.ID) {
		t.Helper()
		var got []entity.ID
		r.Watchers(e, func(id entity.ID) { got = append(got, id) })
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("watchers %v, want %v", got, want)
		}
	}
	check()
	for range 10 {
		r.step()
	}
	check(a.body.ID, b.body.ID, c.body.ID)
	r.leave(b) // swap the other member into the empty slot
	c.Hide(e.UUID)
	r.moveTo(l, e, 128, 0)
	r.moveTo(l, a.body, 128, 0)
	check(a.body.ID, c.body.ID) // the clients have not moved yet
	r.step()
	check(a.body.ID, d.body.ID)
	r.Renew(l, e)
	check()
	r.step()
	check(a.body.ID, d.body.ID)
	a.Leave()
	check(d.body.ID)
	r.leave(c)
	r.leave(d)
	check()
	if groups := len(r.levelOf(l).audiences); groups != 0 {
		t.Fatalf("%d groups remain on the empty level", groups)
	}
}

func TestWatchersAcrossWordsAndViewerSwaps(t *testing.T) {
	r := newRig(t, 4, nil)
	l := r.addLevel(1)
	r.load(l, geom.ChunkPos{})
	e := r.spawn(l, cowType, 1, 1)
	for i := range 140 {
		c := r.join(l, 0, 0, 2)
		if i%3 == 1 {
			c.Hide(e.UUID)
		}
	}
	check := func() {
		t.Helper()
		var got, want []entity.ID
		for _, v := range r.viewers {
			if v.Sees(e) {
				want = append(want, v.body.ID)
			}
		}
		r.Watchers(e, func(id entity.ID) { got = append(got, id) })
		if !slices.Equal(got, want) {
			t.Fatalf("got watchers %v, want %v", got, want)
		}
	}
	r.step()
	check()
	for len(r.clients) > 0 {
		r.leave(r.clients[r.rand.IntN(len(r.clients))])
		check()
		if len(r.clients)%21 == 0 {
			r.Renew(l, e)
			check()
			r.step()
			check()
		}
	}
}

func TestUnreadyChunksKeepTheirTurnOnlyInTheSameView(t *testing.T) {
	r := newRig(t, 3, nil)
	r.Watch = true
	l := r.addLevel(1)
	c := r.join(l, 0, 0, 2)
	r.step() // no columns are ready
	if len(c.retry) != len(c.order) || c.next != len(c.order) {
		t.Fatal("not all missing chunks were saved for retry")
	}
	want := func(p geom.ChunkPos) {
		t.Helper()
		c.Answered(1) // at most one fresh chunk
		r.step()
		var got []geom.ChunkPos
		for _, event := range c.News() {
			if event.On {
				got = append(got, event.Pos)
			}
		}
		if !slices.Equal(got, []geom.ChunkPos{p}) {
			t.Fatalf("got %v, want only %v", got, p)
		}
	}
	for _, i := range []int{6, 4, 2} {
		r.load(l, c.order[i])
	}
	want(c.order[2])
	r.load(l, c.order[0])
	want(c.order[0])
	want(c.order[4])
	want(c.order[6])

	// An old candidate becomes ready just as the client teleports.
	r.load(l, c.order[1])
	at := geom.ChunkPos{X: 128, Z: -128}
	r.load(l, at)
	r.moveTo(l, c.body, 2048, -2048)
	want(at)
	r.step()
	if len(c.retry) == 0 {
		t.Fatal("missing chunks in the new view were lost")
	}
	c.Leave()
	if c.retry != nil {
		t.Fatal("detached viewer retained old cells")
	}
}

func TestHeightCrossingWithoutMovementPacket(t *testing.T) {
	r := newRig(t, 2, func(o *Options) {
		o.Data.Entities[cowType].Interval = 1000
		o.Height = func(_ *tick.Level, kind registry.ID) int32 {
			if kind == cowType {
				return 4
			}
			return 0
		}
	})
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	r.Asks = true
	e := r.spawn(l, cowType, 1, 1)
	check := func(seen, asked bool) {
		t.Helper()
		r.step()
		if c.Sees(e) != seen || (c.entities[int32(e.ID)] != nil) != seen {
			t.Fatalf("wrong visibility at entity Y %f, viewer Y %f", e.Body.Pos.Y, c.body.Body.Pos.Y)
		}
		sights := c.Sights()
		if got := slices.Contains(sights, Sight{Entity: e, On: true}); got != asked {
			t.Fatalf("got %v, want request %v", sights, asked)
		}
	}
	e.Body.Pos.Y = 68
	check(false, true)
	e.Body.Pos.Y += 0.001
	check(false, false)
	if c.Ignores(e.UUID) {
		t.Fatal("still waiting for an entity outside the height limit")
	}
	c.body.Body.Pos.Y++
	check(false, true)
	c.Admit(e.UUID)
	check(true, false)
	e.Body.Pos.Y += 1
	check(false, false)
	e.Body.Pos.Y -= 1
	check(false, true)
	c.Admit(e.UUID)
	check(true, false)
	c.body.Body.Pos.Y--
	check(false, false)
	l.Ents.Remove(e.ID, entity.Killed)
	r.step()
	if r.levelOf(l).cells[geom.ChunkPos{}].limits != nil {
		t.Fatal("the cell still has a height limit")
	}
}

func TestNearbyMatchesDistanceInOrder(t *testing.T) {
	r := newRig(t, 4, nil)
	l := r.addLevel(1)
	for _, x := range []float64{-256, -128.5, -128, -1, -1e-15, 0, 127.5, 128, 256, 65536} {
		r.join(l, x, -x, 2)
	}
	r.step()
	for turn := range 12 {
		var events []nearby
		queue := func(at geom.Vec3, radius float64, except entity.ID) {
			events = append(events, nearby{at: at, radius: radius * radius, except: except})
			id := len(events)
			r.Nearby(l, at, radius, except, &out.Sound{Seed: int64(id)})
			r.Nearby(l, at, radius, except, &out.BlockEvent{A: uint8(id)})
		}
		for _, c := range r.clients {
			at := c.body.Body.Pos
			queue(at, 0, 0)
			queue(at, math.Inf(1), c.body.ID)
			queue(at.Plus(geom.Vec3{X: 16}), -16, 0)
			queue(at.Plus(geom.Vec3{Y: 17}), 16, 0)
			queue(at, math.NaN(), 0)
			queue(at, 513, 0)
			queue(at, 127.5, c.body.ID)
		}
		// Cross a tile after the events were queued.
		c := r.clients[turn%len(r.clients)]
		r.moveTo(l, c.body, c.body.Body.Pos.X+128, c.body.Body.Pos.Z-128)
		r.step()
		for _, c := range r.clients {
			var got, want []int
			for _, m := range c.other {
				switch m := m.(type) {
				case *out.BlockEvent:
					got = append(got, -int(m.A))
				case *out.Sound:
					got = append(got, int(m.Seed))
				}
			}
			c.other = c.other[:0]
			for _, sign := range []int{-1, 1} {
				for i := range events {
					if events[i].concerns(c.body) {
						want = append(want, sign*(i+1))
					}
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("turn %d at %v got %v, want %v", turn, c.body.Body.Pos, got, want)
			}
		}
	}
}

// Plugins call from threads of their own, and the engine lets them between all steps.
func TestCallsBetweenTheSteps(t *testing.T) {
	for after := range 2 {
		r := newRig(t, 2, nil)
		l, other := r.addLevel(1), r.addLevel(1)
		r.loadAround(l, 16)
		r.loadAround(other, 6)
		a, b := r.join(l, 0, 0, 3), r.join(l, 20, 0, 3)
		cow := r.spawn(l, cowType, 5, 5)
		a.Hide(cow.UUID)
		r.settled()
		during := func(call func()) {
			r.between = func(step int) {
				if step == after {
					call()
				}
			}
			r.step()
			r.between = nil
		}
		during(func() { a.Show(cow.UUID) })
		if a.entities[int32(cow.ID)] == nil {
			t.Errorf("step %d: who was shown is not there", after)
		}
		a.other = nil
		r.Nearby(l, geom.Vec3{X: 180, Y: 64}, 16, 0, &out.Sound{})
		during(func() { r.moveTo(l, a.body, 180, 0) })
		if !slices.ContainsFunc(a.other, func(m out.Message) bool { _, ok := m.(*out.Sound); return ok }) {
			t.Errorf("step %d: a sound at the new place is missing", after)
		}
		during(func() { b.travel(other) })
		r.settled()
		a.check()
		b.check()
	}
}

// Somebody whom a plugin moves after the search may come to a chunk that is looked at for another reason, or to another level.
func TestMovedAfterTheSearch(t *testing.T) {
	for _, indexed := range []bool{false, true} {
		r := newRig(t, 2, nil)
		l, other := r.addLevel(1), r.addLevel(1)
		for _, l := range []*tick.Level{l, other} {
			if r.loadAround(l, 6); indexed {
				r.index(l)
			}
		}
		a, b := r.join(l, 0, 0, 3), r.join(other, 0, 0, 3)
		cow, second := r.spawn(l, cowType, 5, 5), r.spawn(l, cowType, 5, 21)
		r.settled()
		r.moveTo(l, second, 21, 5) // so that the search finds the chunks where both will be
		r.spawn(other, cowType, 1, 1)
		r.between = func(step int) {
			switch step {
			case 0:
				r.moveTo(l, cow, 21, 5)
				a.travel(other)
			case 1:
				r.checkLists()
			}
		}
		r.step()
		r.between = nil
		r.settled()
		a.check()
		b.check()
	}
}
