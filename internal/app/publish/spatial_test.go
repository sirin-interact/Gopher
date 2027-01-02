package publish

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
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

func TestCellIndexIsInOrder(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	var s cellIndex
	for _, n := range []int{0, 1, 63, 64, 65, 700, 64} {
		for _, span := range []int64{1 << 8, 1 << 12, 1 << 32} {
			at := map[geom.ChunkPos]bool{}
			for len(at) < n {
				at[geom.ChunkPos{X: int32(random.Int64N(span) - span/2), Z: int32(random.Int64N(span) - span/2)}] = true
			}
			if n > 2 {
				at[geom.ChunkPos{X: int32(-span / 2), Z: int32(span/2 - 1)}], at[geom.ChunkPos{X: int32(span/2 - 1), Z: int32(-span / 2)}] = true, true
			}
			for p := range at {
				s.add(&cell{pos: p})
			}
			s.build()
			if len(s.cells) != len(at) || !slices.IsSortedFunc(s.cells, func(a, b *cell) int {
				return cmp.Or(cmp.Compare(a.pos.Z, b.pos.Z), cmp.Compare(a.pos.X, b.pos.X))
			}) {
				t.Fatalf("%d of %d cells within %d, or in the wrong order", len(s.cells), len(at), span)
			}
			for _, c := range s.cells {
				if !at[c.pos] {
					t.Fatalf("%v is there twice", c.pos)
				}
				delete(at, c.pos)
			}
			s.reset()
		}
	}
}

// Plugins may send players away or elsewhere after it is clear which chunks they need, and before somebody asks for these.
func TestChunksOfThoseWhoLeaveMeanwhile(t *testing.T) {
	r := newRig(t, 4, nil)
	l, other := r.addLevel(1), r.addLevel(1)
	r.loadAround(l, 12)
	r.loadAround(other, 12)
	a, b, c := r.join(l, 0, 0, 3), r.join(l, 0, 0, 3), r.join(l, 0, 0, 3)
	r.settled()
	wanted := r.chunks.(tickets)
	for i := range len(r.steps) - 1 {
		for _, x := range []*client{a, b, c} {
			r.moveTo(l, x.body, 40, 0)
			r.step()
			if want := (area{geom.ChunkPos{X: 2}, 3}); wanted[x.link.ID()] != want {
				t.Fatalf("asked for %v, want %v", wanted[x.link.ID()], want)
			}
			r.moveTo(l, x.body, 80, 0)
		}
		r.between = func(step int) {
			if step == i {
				r.leave(b)
				c.travel(other)
			}
		}
		r.step()
		r.between = nil
		r.step()
		if _, left := wanted[b.link.ID()]; left {
			t.Errorf("somebody who left after step %d still has chunks", i)
		}
		if want := (area{geom.ChunkPos{X: 5}, 3}); wanted[a.link.ID()] != want || wanted[c.link.ID()] != want {
			t.Errorf("step %d: asked for %v and %v, want %v", i, wanted[a.link.ID()], wanted[c.link.ID()], want)
		}
		r.settled()
		c.travel(l)
		b = r.join(l, 0, 0, 3)
		r.settled()
	}
}

// asked is what every viewer has asked for last.
type asked map[uint32]ask

type ask struct {
	level         *tick.Level
	center        geom.ChunkPos
	radius, alive int32
	makes         bool
}

func (a asked) View(id uint32, l *tick.Level, center geom.ChunkPos, radius, alive int32, makes bool) {
	a[id] = ask{l, center, radius, alive, makes}
}
func (a asked) Forget(id uint32) { delete(a, id) }

// Whatever plugins do between the steps, every viewer ends up with the chunks that it would have if it asked while it is moved.
func TestEverybodyAsksForTheOwnChunks(t *testing.T) {
	got := asked{}
	r := newRig(t, 4, func(o *Options) {
		o.Chunks, o.Explores = got, func(l *tick.Level) bool { return l.Index == 0 }
	})
	levels := []*tick.Level{r.addLevel(1), r.addLevel(1)}
	want := func(c *client) ask {
		return ask{c.Viewer.level.Level, c.area.center, max(c.area.radius, min(c.loaded, maxView)), c.alive, !c.idle}
	}
	elsewhere := map[*client]bool{} // since it is clear who needs which chunks
	act := func() {
		at := func() float64 { return r.rand.Float64()*160 - 80 }
		if n := len(r.clients); n < 3 || n < 30 && r.rand.IntN(8) == 0 {
			elsewhere[r.join(levels[r.rand.IntN(2)], at(), at(), 2+r.rand.Int32N(5))] = true
			return
		}
		switch c := r.clients[r.rand.IntN(len(r.clients))]; r.rand.IntN(12) {
		case 0:
			r.leave(c)
			if _, left := got[c.link.ID()]; left {
				t.Fatal("somebody who has left still has chunks")
			}
		case 1, 2:
			c.travel(levels[r.rand.IntN(2)])
			elsewhere[c] = true
		case 3:
			c.SetView(2 + r.rand.Int32N(5))
		case 4:
			c.SetLoaded(r.rand.Int32N(9))
		case 5:
			c.SetAlive(r.rand.Int32N(5))
		case 6:
			c.SetSpectator(r.rand.IntN(2) == 0)
		default:
			r.moveTo(c.level, c.body, at(), at())
		}
	}
	rounds := 3000
	if raceEnabled {
		rounds = 500
	}
	for round := range rounds {
		for range 5 {
			act()
		}
		if r.rand.IntN(2) == 0 {
			r.between = func(int) {
				for range r.rand.IntN(4) {
					act()
				}
			}
		}
		clear(elsewhere)
		r.publish()
		r.between = nil
		for quiet := range 2 {
			for _, c := range r.clients {
				now, asks := got[c.link.ID()]
				if !elsewhere[c] && now != want(c) {
					t.Fatalf("round %d, %t: asked for %v, want %v", round, quiet > 0, now, want(c))
				}
				if asks && now.radius < minView {
					t.Fatalf("round %d: somebody who is nowhere has asked for %v", round, now)
				}
				c.link.Take()
			}
			clear(elsewhere)
			r.publish()
		}
		if len(got) != len(r.clients) {
			t.Fatalf("%d viewers have chunks, want %d", len(got), len(r.clients))
		}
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

func heardEvents(c *client) (ids []int) {
	for _, m := range c.other {
		switch m := m.(type) {
		case *out.BlockEvent:
			ids = append(ids, -int(m.A))
		case *out.Sound:
			ids = append(ids, int(m.Seed))
		}
	}
	c.other = c.other[:0]
	return ids
}

func TestNearbyMatchesDistanceInOrder(t *testing.T) {
	r := newRig(t, 4, nil)
	l := r.addLevel(1)
	for _, x := range []float64{-256, -128.5, -128, -1, -1e-15, 0, 127.5, 128, 256, 65536} {
		r.join(l, x, -x, 2)
	}
	// Spread the listeners across every chunk of one crowded tile as well.
	sources := slices.Clone(r.clients)
	for i := range splitAt {
		r.join(l, float64(i%8)*8, float64(i/8%8)*8, 2)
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
		for _, c := range sources {
			at := c.body.Body.Pos
			queue(at, 0, 0)
			queue(at, math.Inf(1), c.body.ID)
			queue(at.Plus(geom.Vec3{X: 16}), -16, 0)
			queue(at.Plus(geom.Vec3{Y: 17}), 16, 0)
			queue(at, math.NaN(), 0)
			queue(at, 513, 0)
			queue(at, 127.5, c.body.ID)
		}
		for i := range 16 {
			at := geom.Vec3{X: float64(i%4) * 16, Y: 64, Z: float64(i/4) * 16}
			queue(at, 16, 0)
		}
		// Fill several batches at one chunk edge. The last one is short,
		// and both height and exclusions leave gaps in what is heard.
		for i := range 137 {
			at := geom.Vec3{X: 16, Y: 64 + float64(i%19), Z: 16}
			queue(at, 16, r.clients[i%len(r.clients)].body.ID)
		}
		// Cross a tile after the events were queued.
		c := r.clients[turn%len(r.clients)]
		r.moveTo(l, c.body, c.body.Body.Pos.X+128, c.body.Body.Pos.Z-128)
		r.step()
		for _, c := range r.clients {
			got := heardEvents(c)
			var want []int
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

// A sound that misses most of a tile should not be tested by every
// listener. A player can change chunks after follow and still hear it.
func TestCrowdedSounds(t *testing.T) {
	r := newRig(t, 4, nil)
	l := r.addLevel(1)
	a := r.join(l, -63, -63, 2)
	b := r.join(l, -63, -63, 2)
	for i := 2; i < splitAt; i++ {
		r.join(l, -float64(i%8*8+1), -float64(i/8%8*8+1), 2)
	}
	r.step()
	at := geom.Vec3{X: -1, Y: 64, Z: -1}
	play := func(seed int64, radius float64, except entity.ID) {
		r.Nearby(l, at, radius, except, &out.Sound{Seed: seed})
	}
	check := func(c *client, want ...int) {
		t.Helper()
		got := heardEvents(c)
		if !slices.Equal(got, want) {
			t.Fatalf("at %v heard %v, want %v", c.body.Body.Pos, got, want)
		}
	}
	// A sound covering the whole tile needs no per-chunk lists. A
	// later local sound must keep the shared prefix in both phases.
	for _, split := range []bool{false, true} {
		r.Nearby(l, at, 128, 0, &out.BlockEvent{A: 13})
		play(14, 128, 0)
		if split {
			play(15, 0, 0)
		}
		r.step()
		check(a, -13, 14)
		check(b, -13, 14)
		if !split && a.group.chunks != nil {
			t.Error("a sound covering the whole tile split it")
		}
	}

	play(1, 600, 0)
	play(2, 0, 0)
	r.Nearby(l, at, 1, 0, &out.BlockEvent{A: 3})
	play(4, 600, 0)
	play(5, 1, a.body.ID)
	r.between = func(step int) {
		switch step {
		case 1:
			r.moveTo(l, a.body, at.X, at.Z)
		case 2:
			for _, ahead := range []bool{true, false} {
				if local, ok := b.soundIndices(ahead); !ok || len(local) != 0 {
					t.Error("the far corner checks events local to the opposite chunk")
				}
			}
		}
	}
	r.step()
	r.between = nil
	check(a, -3, 1, 2, 4)
	check(b, 1, 4)

	// The middle two indices are consecutive, but they must not
	// bring the rest of the level's events with them.
	play(16, 0, 0)
	r.Nearby(l, b.body.Body.Pos, 0, 0, &out.Sound{Seed: 17})
	r.Nearby(l, b.body.Body.Pos, 0, 0, &out.Sound{Seed: 18})
	play(19, 0, 0)
	r.step()
	check(a, 16, 19)
	check(b, 17, 18)

	// Nobody routes a local event to this tile in the next tick. Its
	// old indices must not be merged with a new far-reaching event.
	r.Nearby(l, geom.Vec3{X: 512, Y: 64}, 1, 0, &out.Sound{Seed: 20})
	play(21, 600, b.body.ID)
	r.step()
	check(a, 21)
	check(b)

	// Drop the extra lists when the crowd leaves, even without another event.
	g := a.group
	if g.chunks == nil {
		t.Fatal("the crowded tile was not split")
	}
	r.leave(r.clients[len(r.clients)-1])
	if g.chunks == nil {
		t.Fatal("one departure discarded the lists")
	}
	for len(r.clients) > 2 {
		r.leave(r.clients[len(r.clients)-1])
	}
	if g.chunks != nil {
		t.Fatal("the tile kept its per-chunk lists after the crowd left")
	}

	// Two runs are separated by a block event and exclusions. No bytes
	// from those gaps can come with either run.
	play(6, 600, 0)
	play(7, 600, 0)
	r.Nearby(l, at, 600, 0, &out.BlockEvent{A: 8})
	play(9, 600, a.body.ID)
	play(10, 600, 0)
	r.Nearby(l, at.Plus(geom.Vec3{Y: 601}), 600, 0, &out.Sound{Seed: 11})
	play(12, 600, b.body.ID)
	r.step()
	check(a, -8, 6, 7, 10, 12)
	check(b, -8, 6, 7, 9, 10)
	r.step()
	check(a)
	check(b)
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

// What a plugin changes after the news of a tick were put together has to come with the next tick.
func TestNewsBetweenTheStepsAreNotLost(t *testing.T) {
	for after := range 3 {
		r := newRig(t, 2, nil)
		l := r.addLevel(1)
		r.loadAround(l, 4)
		c := r.join(l, 0, 0, 2)
		r.settled()
		old, beside, far := geom.BlockPos{X: 1, Y: 2, Z: 3}, geom.BlockPos{X: 2, Y: 2, Z: 3}, geom.BlockPos{X: 20, Y: 2, Z: 3}
		write := func(line string) *nbt.Compound {
			l.Blocks.Column(old.Chunk()).PutEntity(&world.BlockEntity{Pos: old, Type: 7, Data: sign{line}})
			return sign{line}.ClientData()
		}
		l.Blocks.Set(old, 5) // the chunk has news in this tick anyway
		write("early")
		c.other = nil
		r.between = func(step int) {
			if step != after {
				return
			}
			l.Blocks.Set(beside, 6)
			l.Blocks.Set(far, 7)
			r.Chunk(l, old.Chunk(), &out.BlockEntityData{Pos: old, Type: 7, Data: write("late")})
			r.Chunk(l, old.Chunk(), &out.BlockEvent{A: 1})
			r.Nearby(l, c.body.Body.Pos, 16, 0, &out.BlockEvent{A: 2})
			r.Nearby(l, c.body.Body.Pos, 16, 0, &out.Sound{Seed: 3})
			cow := r.spawn(l, cowType, 5, 5)
			r.Entity(cow, &out.EntityStatus{ID: int32(cow.ID), Code: registry.EntityEvent{Number: 2}}, false)
		}
		r.step()
		r.between = nil
		r.step()
		for p, want := range map[geom.BlockPos]registry.State{old: 5, beside: 6, far: 7} {
			if got := c.chunks[p.Chunk()][p]; got != want {
				t.Errorf("step %d: the client has %d at %v, want %d", after, got, p, want)
			}
		}
		line := ""
		for _, m := range c.other {
			if data, ok := m.(*out.BlockEntityData); ok {
				line, _ = data.Data.(*nbt.Compound).String("text")
			}
		}
		if line != "late" {
			t.Errorf("step %d: the client reads %q", after, line)
		}
		if n := count[*out.EntityStatus](c.other); n != 1 {
			t.Errorf("step %d: %d messages about somebody who has just come", after, n)
		}
		heard := heardEvents(c)
		if slices.Sort(heard); !slices.Equal(heard, []int{-2, -1, 3}) {
			t.Errorf("step %d: heard %v", after, heard)
		}
		c.check()
		c.other = nil
		if r.step(); len(c.other) != 0 || len(l.Blocks.(*world.World).Changed()) != 0 {
			t.Errorf("step %d: something comes twice", after)
		}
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
