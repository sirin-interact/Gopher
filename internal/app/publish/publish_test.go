package publish

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestAreaIsASquareWithoutCorners(t *testing.T) {
	for radius := int32(4); radius <= maxView; radius++ {
		a := area{geom.ChunkPos{X: -7, Z: 1000}, radius}
		order := inOrder(radius)
		seen := map[geom.ChunkPos]bool{}
		set := newChunkSet(radius)
		for i, p := range order {
			if i > 0 && p.X*p.X+p.Z*p.Z < order[i-1].X*order[i-1].X+order[i-1].Z*order[i-1].Z {
				t.Fatalf("radius %d: %v comes too late", radius, p)
			}
			p = geom.ChunkPos{X: p.X + a.center.X, Z: p.Z + a.center.Z}
			if seen[p] || !a.has(p) || set.has(p) {
				t.Fatalf("radius %d: %v", radius, p)
			}
			seen[p] = true
			set.add(p)
		}
		n := 0
		a.each(func(p geom.ChunkPos) {
			if n++; !seen[p] {
				t.Fatalf("radius %d: %v is missing", radius, p)
			}
		})
		if n != len(order) || !a.has(geom.ChunkPos{X: a.center.X + radius, Z: a.center.Z}) || a.has(geom.ChunkPos{X: a.center.X + radius, Z: a.center.Z + radius}) {
			t.Fatalf("radius %d has %d chunks", radius, n)
		}
	}
}

func TestChunksComeInBatchesAsFastAsTheClientWants(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 6)
	c := r.join(l, 8, 8, 5)
	c.silent = true
	r.step()
	if len(c.chunks) != firstRate || c.batches != 1 {
		t.Fatalf("%d chunks in %d batches at first", len(c.chunks), c.batches)
	}
	for p := range c.chunks {
		if distance(p, geom.ChunkPos{}) > 1 {
			t.Errorf("%v came before the closest chunks", p)
		}
	}
	r.step()
	if c.batches != 1 {
		t.Fatal("a second batch came without an answer to the first")
	}
	for _, step := range []struct {
		rate float32
		most int
	}{{4, 4}, {float32(math.NaN()), 1}, {0.5, 1}, {-3, 1}, {1000, 64}} {
		before := len(c.chunks)
		c.Answered(step.rate)
		c.quota = 0
		for range 2 {
			r.step()
		}
		if got := len(c.chunks) - before; got > 2*step.most {
			t.Errorf("%d chunks in two ticks at a rate of %v", got, step.rate)
		}
	}
	c.silent = false
	c.Answered(64)
	r.settled()
	if len(c.chunks) != len(inOrder(5)) {
		t.Errorf("%d chunks", len(c.chunks))
	}
	if r.tickets[c.link.Num] != (area{geom.ChunkPos{}, 5}) {
		t.Errorf("asked for %v", r.tickets[c.link.Num])
	}
}

// A client that has said nothing may still be in the middle of its switch to the play state, where it cannot answer a batch.
func TestTheFirstChunksComeWithoutABatch(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	r.loadAround(l, 9)
	r.mute = true
	c := r.join(l, 8, 8, 8)
	c.silent = true
	for range 40 {
		r.step()
	}
	early := len(c.chunks)
	if c.batches != 0 || early < mostEarly || early >= mostEarly+firstRate {
		t.Errorf("%d chunks and %d batches before the client says anything", early, c.batches)
	}
	c.silent = false
	c.Awake()
	r.settled()
	if all := len(c.chunks); c.batches == 0 || all != len(inOrder(8)) {
		t.Errorf("%d chunks and %d batches at the end", all, c.batches)
	}
}

func TestSendRateIsLimited(t *testing.T) {
	r := newRig(t, 1, func(o *Options) { o.SendRate = 30 })
	l := r.addLevel(1)
	r.loadAround(l, 6)
	c := r.join(l, 0, 0, 5)
	for range 20 {
		r.step()
	}
	if n := len(c.chunks); n < 28 || n > 32 {
		t.Errorf("%d chunks in one second", n)
	}
}

func TestOnlyFinishedChunksAreSent(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	c := r.join(l, 0, 0, 2)
	r.step()
	if len(c.chunks) != 0 {
		t.Fatal("got chunks that are not loaded")
	}
	partial := l.Dim.NewColumn(geom.ChunkPos{X: 1})
	partial.Status = world.Partial
	if err := l.Blocks.(*world.World).Add(partial); err != nil {
		t.Fatal(err)
	}
	dark := l.Dim.NewColumn(geom.ChunkPos{Z: 1})
	if err := l.Blocks.(*world.World).Add(dark); err != nil {
		t.Fatal(err)
	}
	r.load(l, geom.ChunkPos{})
	for range 3 {
		r.step()
	}
	if len(c.chunks) != 1 {
		t.Fatalf("%d chunks", len(c.chunks))
	}
	dark.Relit()
	r.step()
	if len(c.chunks) != 2 {
		t.Fatalf("%d chunks", len(c.chunks))
	}
}

func TestWalkingMovesTheArea(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	r.loadAround(l, 18)
	c := r.join(l, 0, 0, 4)
	r.settled()
	for step := range 60 {
		r.moveTo(l, c.body, float64(step)*3, float64(step)*-2)
		if step == 30 {
			c.SetView(7)
		}
		if step == 40 {
			c.SetView(3)
		}
		r.step()
		c.check()
	}
	r.settled()
	c.check()
	if want := len(inOrder(3)); len(c.chunks) != want || len(r.levels[0].cells) != want {
		t.Errorf("%d chunks and %d cells, not %d", len(c.chunks), len(r.levels[0].cells), want)
	}
}

// TestNarrowCutsTheLongestViews lets a full server show less. Who sees little anyway keeps all of it, and everybody gets back what he had.
func TestNarrowCutsTheLongestViews(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	r.loadAround(l, 30)
	far, near := r.join(l, 0, 0, 7), r.join(l, 0, 0, 3)
	sees := func(what string, a, b int32) {
		t.Helper()
		r.settled()
		far.check()
		near.check()
		if len(far.chunks) != len(inOrder(a)) || len(near.chunks) != len(inOrder(b)) {
			t.Errorf("%s: %d and %d chunks, want %d and %d", what, len(far.chunks), len(near.chunks), len(inOrder(a)), len(inOrder(b)))
		}
	}
	sees("at first", 7, 3)
	r.Narrow(5)
	sees("a full server", 5, 3)
	r.moveTo(l, far.body, 100, 0)
	sees("who walks", 5, 3)
	far.SetView(9)
	sees("who wants to see more", 5, 3)
	r.Narrow(1)
	sees("with no room at all", minView, minView)
	r.Narrow(0)
	sees("with room again", 9, 3)
}

func TestBlockChanges(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(2)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	set := func(x, y, z int32, s registry.State) { l.Blocks.Set(geom.BlockPos{X: x, Y: y, Z: z}, s) }
	set(3, 5, 7, 9)
	r.step()
	if s := c.chunks[geom.ChunkPos{}][geom.BlockPos{X: 3, Y: 5, Z: 7}]; s != 9 {
		t.Errorf("one block: got %d", s)
	}
	set(-1, 0, -16, 1)
	set(-16, 15, -1, 2)
	set(-5, 31, -9, 3)
	r.step()
	for p, want := range map[geom.BlockPos]registry.State{{X: -1, Z: -16}: 1, {X: -16, Y: 15, Z: -1}: 2, {X: -5, Y: 31, Z: -9}: 3} {
		if got := c.chunks[geom.ChunkPos{X: -1, Z: -1}][p]; got != want {
			t.Errorf("%v is %d, not %d", p, got, want)
		}
	}
	late := r.join(l, 0, 0, 2)
	r.settled()
	if s := late.chunks[geom.ChunkPos{}][geom.BlockPos{X: 3, Y: 5, Z: 7}]; s != 9 {
		t.Errorf("the cached chunk is too old: got %d", s)
	}
	if len(l.Blocks.(*world.World).Changed()) != 0 {
		t.Error("the changes were not cleared")
	}
}

func TestHushedBlocks(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(2)
	r.loadAround(l, 4)
	c := r.join(l, 0, 0, 2)
	r.settled()
	at, beside := geom.BlockPos{X: -3, Y: 18, Z: -2}, geom.BlockPos{X: -4, Y: 18, Z: -2}
	set := func(p geom.BlockPos, s registry.State, hush bool) {
		if l.Blocks.Set(p, s); hush {
			r.Hush(l, p)
		}
	}
	has := func(what string, c *client, want ...registry.State) {
		t.Helper()
		for i, p := range []geom.BlockPos{at, beside} {
			if got := c.chunks[p.Chunk()][p]; got != want[i] {
				t.Errorf("%s: the client has %d at %v, want %d", what, got, p, want[i])
			}
		}
	}

	set(at, 5, true)
	set(beside, 6, false)
	l.Blocks.Column(at.Chunk()).PutEntity(&world.BlockEntity{Pos: at, Type: 7, Data: sign{"moves"}})
	r.step()
	has("hushed", c, 0, 6)
	if n := count[*out.BlockEntityData](c.other); n != 0 {
		t.Error("the client gets the data of a block that it does not know")
	}
	late := r.join(l, 0, 0, 2)
	r.settled()
	has("a chunk that comes later", late, 5, 6)
	set(at, 7, false)
	r.step()
	has("the next change", c, 7, 6)
	has("the next change, after a chunk that came later", late, 7, 6)

	set(at, 5, true)
	set(at, 8, false)
	r.step()
	has("changed again at once", c, 8, 6)
	set(at, 5, false)
	r.step()
	has("not hushed this time", c, 5, 6)

	now := r.join(l, 0, 0, 2)
	set(at, 9, true)
	set(beside, 10, true)
	r.settled()
	has("only hushed blocks", c, 5, 6)
	has("a chunk that comes at the same time", now, 9, 10)
	set(at, 11, false)
	set(beside, 12, false)
	r.step()
	has("the end", c, 11, 12)
	has("the end, after a chunk that came at the same time", now, 11, 12)
}

type sign struct{ text string }

func (s sign) ClientData() *nbt.Compound { return nbt.NewCompound().Put("text", s.text) }

func TestBlockEntityFollowsItsBlock(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	at := geom.BlockPos{X: 1, Y: 2, Z: 3}
	l.Blocks.Set(at, 5)
	l.Blocks.Column(geom.ChunkPos{}).PutEntity(&world.BlockEntity{Pos: at, Type: 7, Data: sign{"hi"}})
	r.step()
	if len(c.other) != 1 {
		t.Fatalf("got %d messages", len(c.other))
	}
	m := c.other[0].(*out.BlockEntityData)
	if text, _ := m.Data.(*nbt.Compound).String("text"); m.Pos != at || m.Type != 7 || text != "hi" {
		t.Errorf("got %+v", m)
	}
}

type blank bool

func (blank) ClientData() *nbt.Compound { return nil }
func (b blank) Shown() bool             { return bool(b) }

func TestNewBlocksWithoutDataAreTold(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	for x, shown := range []blank{true, false} {
		at := geom.BlockPos{X: int32(x), Y: 2, Z: 3}
		l.Blocks.Set(at, 5)
		l.Blocks.Column(geom.ChunkPos{}).PutEntity(&world.BlockEntity{Pos: at, Type: 7, Data: shown})
	}
	r.step()
	if len(c.other) != 1 {
		t.Fatalf("got %d messages", len(c.other))
	}
	if m := c.other[0].(*out.BlockEntityData); m.Pos.X != 0 || m.Type != 7 || m.Data == nil || m.Data.(*nbt.Compound).Len() != 0 {
		t.Errorf("got %+v", m)
	}
}

type untold struct{ sign }

func (untold) Untold() {}

// TestUntoldDataStaysInTheChunk: whoever has the chunk gets the block alone.
func TestUntoldDataStaysInTheChunk(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	for x, data := range []any{untold{sign{"moving"}}, sign{"hi"}} {
		at := geom.BlockPos{X: int32(x), Y: 2, Z: 3}
		l.Blocks.Set(at, 5)
		l.Blocks.Column(geom.ChunkPos{}).PutEntity(&world.BlockEntity{Pos: at, Type: 7, Data: data})
	}
	r.step()
	for x := range int32(2) {
		if got := c.chunks[geom.ChunkPos{}][geom.BlockPos{X: x, Y: 2, Z: 3}]; got != 5 {
			t.Errorf("the client has %d at %d, want the new block", got, x)
		}
	}
	if len(c.other) != 1 {
		t.Fatalf("got %d messages about data, want that of the sign alone", len(c.other))
	}
	if m := c.other[0].(*out.BlockEntityData); m.Pos.X != 1 {
		t.Errorf("got %+v", m)
	}
}

// TestDataOfANewBlockComesOnce has a plugin that places a sign and writes on it at once.
func TestDataOfANewBlockComesOnce(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	at := geom.BlockPos{X: 1, Y: 2, Z: 3}
	l.Blocks.Set(at, 5)
	l.Blocks.Column(geom.ChunkPos{}).PutEntity(&world.BlockEntity{Pos: at, Type: 7, Data: sign{"new"}})
	r.Chunk(l, geom.ChunkPos{}, &out.BlockEntityData{Pos: at, Type: 7, Data: sign{"new"}.ClientData()})
	r.step()
	if len(c.other) != 1 {
		t.Errorf("the client got %d messages about the data", len(c.other))
	}
}

func TestOldDataComesBeforeTheNewBlock(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	at := geom.BlockPos{X: 1, Y: 2, Z: 3}
	r.Chunk(l, geom.ChunkPos{}, &out.BlockEntityData{Pos: at, Type: 7, Data: sign{"old"}.ClientData()})
	l.Blocks.Set(at, 5)
	l.Blocks.Column(geom.ChunkPos{}).PutEntity(&world.BlockEntity{Pos: at, Type: 7, Data: sign{"new"}})
	r.step()
	if len(c.other) != 2 {
		t.Fatalf("got %d messages", len(c.other))
	}
	if text, _ := c.other[1].(*out.BlockEntityData).Data.(*nbt.Compound).String("text"); text != "new" {
		t.Errorf("the client ends with the %s data", text)
	}
}

func TestLightGoesToTheEdgeOnly(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 8)
	near, far := r.join(l, 0, 0, 4), r.join(l, 0, 48, 4)
	r.settled()
	p := geom.ChunkPos{Z: -1}
	if near.area.atEdge(p) || !far.area.has(p) || !far.area.atEdge(p) {
		t.Fatal("the chunk is not where the test needs it")
	}
	col := l.Blocks.Column(p)
	col.Unlit()
	var levels world.Levels
	levels.Set(5, 7)
	if err := col.SetLevels(world.Glow, 1, &levels); err != nil {
		t.Fatal(err)
	}
	col.Relit()
	r.step()
	if n := count[*out.Light](near.other); n != 0 {
		t.Errorf("%d light messages for somebody who can compute it", n)
	}
	if n := count[*out.Light](far.other); n != 1 {
		t.Fatalf("%d light messages at the edge", n)
	}
	m := far.other[0].(*out.Light)
	if len(m.Glow) != 1 || m.GlowMask[0] != 2 || m.Pos != p {
		t.Errorf("got %+v", m)
	}
}

func TestUsualLooksAreNotTold(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 2)
	r.data.Enums = map[string][]string{"EntityDataSerializer": {"byte", "int", "float", "boolean", "optional_unsigned_int", "long"}}
	r.data.Entities[cowType].Fields = []registry.MetaField{
		{Index: 0, Default: []byte{0}}, {Index: 1, Serializer: 1, Default: []byte{0xac, 2}}, {Index: 2, Serializer: 2, Default: []byte{0x3f, 0x80, 0, 0}},
		{Index: 3, Serializer: 3, Default: []byte{0}}, {Index: 4, Serializer: 4, Default: []byte{0}},
		{Index: 5, Serializer: 5, Default: binary.AppendUvarint(nil, math.MaxUint64)},
	}
	usual, unusual := r.spawn(l, cowType, 5, 5), r.spawn(l, cowType, 5, 7)
	usual.Meta = []any{int8(0), int32(300), float32(1), false, int32(0), int64(-1)}
	unusual.Meta = []any{int8(1), int32(299), float32(2), true, nil, int64(5)}
	c := r.join(l, 0, 0, 2)
	r.settled()
	if got := c.entities[int32(usual.ID)].meta; len(got) != 1 || got[4] != int32(0) {
		t.Errorf("a usual cow comes with %v", got)
	}
	if got := c.entities[int32(unusual.ID)].meta; len(got) != 5 {
		t.Errorf("an unusual cow comes with %v", got)
	}
	usual.Set(0, int8(1))
	r.step()
	usual.Set(0, int8(0))
	r.step()
	if got := c.entities[int32(usual.ID)].meta; got[0] != int8(0) {
		t.Errorf("clients do not hear that something is as usual again: %v", got)
	}
}

func TestSpawnComesBeforeTheFirstStep(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	r.loadAround(l, 8)
	cow := r.spawn(l, cowType, 5, 5)
	c := r.join(l, 0, 0, 6)
	for step := range 200 {
		r.moveTo(l, cow, 5+math.Sin(float64(step)/9)*80, 5)
		cow.Body.Rot.Yaw = float32(step * 7)
		cow.Body.HeadYaw = float32(step * -5)
		r.step()
		c.check()
	}
}

func TestEverybodySeesWhatTheyShould(t *testing.T) { crowded(t, nil) }

// TestHeightsLimitSight lets everything move up and down as well.
func TestHeightsLimitSight(t *testing.T) {
	crowded(t, func(_ *tick.Level, kind registry.ID) int32 {
		return []int32{playerType: 20, cowType: 7, arrowType: 0, markerType: 5}[kind]
	})
}

func crowded(t *testing.T, height func(*tick.Level, registry.ID) int32) {
	for _, workers := range []int{1, 4} {
		r := newRig(t, workers, func(o *Options) { o.Height = height })
		levels := []*tick.Level{r.addLevel(1), r.addLevel(1)}
		for i, l := range levels {
			if r.loadAround(l, 14); workers == 1 || i == 0 {
				r.index(l)
			}
		}
		coordinate := func() float64 { return (r.rand.Float64() - 0.5) * 20 * 16 }
		level := func() *tick.Level { return levels[r.rand.IntN(3)/2] }
		type mob struct {
			*entity.Entity
			level *tick.Level
		}
		var mobs []mob
		rounds := 1500
		if testing.Short() || raceEnabled {
			rounds = 300
		}
		act := func(action int) {
			switch {
			case action < 6 && len(r.clients) < 8:
				r.join(level(), coordinate(), coordinate(), int32(2+r.rand.IntN(8)))
			case action < 8 && len(r.clients) > 1:
				r.leave(r.clients[r.rand.IntN(len(r.clients))])
			case action < 20:
				l := level()
				e := r.spawn(l, registry.ID(r.rand.IntN(4)), coordinate(), coordinate())
				mobs = append(mobs, mob{e, l})
				if r.rand.IntN(3) == 0 {
					r.Entity(e, &out.EntityStatus{ID: int32(e.ID), Code: registry.EntityEvent{Number: 9}}, false)
					e.Body.Pos.X += 40
					l.Ents.Moved(e)
				}
			case action < 28 && len(mobs) > 0:
				i := r.rand.IntN(len(mobs))
				m := mobs[i]
				r.Entity(m.Entity, &out.EntityStatus{ID: int32(m.ID), Code: registry.EntityEvent{Number: 3}}, true)
				m.level.Ents.Remove(m.ID, entity.Killed)
				mobs = slices.Delete(mobs, i, i+1)
			case len(r.clients) == 0:
			case action < 32:
				c := r.clients[r.rand.IntN(len(r.clients))]
				other := r.clients[r.rand.IntN(len(r.clients))]
				if c.Hides(other.body.UUID) {
					c.Show(other.body.UUID)
				} else {
					c.Hide(other.body.UUID)
				}
			case action < 35:
				r.clients[r.rand.IntN(len(r.clients))].SetSpectator(r.rand.IntN(2) == 0)
			case action < 37:
				r.clients[r.rand.IntN(len(r.clients))].SetView(int32(2 + r.rand.IntN(8)))
			case action < 40:
				c := r.clients[r.rand.IntN(len(r.clients))]
				c.travel(level())
			case action < 50:
				c := r.clients[r.rand.IntN(len(r.clients))]
				r.moveTo(c.level, c.body, coordinate(), coordinate())
			}
		}
		event := func() {
			at := geom.ChunkPos{X: r.rand.Int32N(20) - 10, Z: r.rand.Int32N(20) - 10}
			r.Chunk(level(), at, &out.BlockEvent{Pos: geom.BlockPos{X: at.X * 16, Z: at.Z * 16}})
		}
		for round := range rounds {
			for range 6 {
				act(r.rand.IntN(100))
			}
			for _, c := range r.clients {
				at := c.body.Body.Pos
				r.moveTo(c.level, c.body, at.X+r.rand.Float64()*4-2, at.Z+r.rand.Float64()*4-2)
				c.body.Body.OnGround = r.rand.IntN(5) == 0
				if height != nil {
					c.body.Body.Pos.Y = 64 + r.rand.Float64()*30
				}
			}
			for _, m := range mobs {
				if height != nil && r.rand.IntN(8) == 0 {
					m.Body.Pos.Y = 64 + r.rand.Float64()*30
				}
				if r.rand.IntN(2) == 0 {
					at := m.Body.Pos
					r.moveTo(m.level, m.Entity, at.X+r.rand.Float64()*3-1.5, at.Z+r.rand.Float64()*3-1.5)
				}
				if r.rand.IntN(4) == 0 {
					m.Body.Rot = geom.Rot{Yaw: r.rand.Float32()*720 - 360, Pitch: r.rand.Float32()*180 - 90}
					m.Body.HeadYaw = r.rand.Float32()*720 - 360
				}
				if r.rand.IntN(4) == 0 {
					i := r.rand.IntN(20)
					for len(m.Meta) <= i {
						m.Meta = append(m.Meta, nil)
					}
					m.Meta[i] = round
					m.MetaDirt |= 1 << i
				}
			}
			if r.rand.IntN(4) == 0 {
				event()
			}
			if r.rand.IntN(8) == 0 { // as plugins do from threads of their own
				r.between = func(step int) {
					if step == 1 {
						r.checkLists()
					}
					act(28 + r.rand.IntN(22))
					event()
				}
				r.step()
				r.between = nil
			}
			r.step()
			for _, c := range r.clients {
				c.check()
			}
			for _, l := range r.levels {
				for i, c := range l.list {
					if c.stale || c.differs(l.Ents.InChunk(c.pos)) || len(c.events) > 0 {
						t.Fatalf("round %d: cell %v was not looked at", round, c.pos)
					}
					if filled := l.filled[i/cellsPerItem]>>(i%cellsPerItem)&1 != 0; filled != (len(c.list) > 0) {
						t.Fatalf("round %d: cell %v with %d entities is filled: %t", round, c.pos, len(c.list), filled)
					}
				}
			}
		}
		r.checkBooks()
		for len(r.clients) > 0 {
			r.leave(r.clients[0])
		}
		r.step()
		r.checkEmpty()
	}
}

// checkLists looks for entities that two workers would encode at the same time.
func (r *rig) checkLists() {
	r.Helper()
	in := map[*entity.Entity]geom.ChunkPos{}
	for _, l := range r.levels {
		for _, c := range l.list {
			for _, t := range c.list {
				if at, twice := in[t.entity]; twice {
					r.Fatalf("entity %d is in %v and in %v", t.id, at, c.pos)
				}
				in[t.entity] = c.pos
			}
		}
	}
}

// checkBooks compares the counters with what they count.
func (r *rig) checkBooks() {
	r.Helper()
	for _, l := range r.levels {
		watchers := map[geom.ChunkPos]int32{}
		for _, v := range r.viewers {
			if v.level != l {
				continue
			}
			missing := 0
			v.area.each(func(p geom.ChunkPos) {
				watchers[p]++
				if !v.sent.has(p) {
					missing++
				}
			})
			if missing != v.missing {
				r.Errorf("%d chunks are missing, not %d", missing, v.missing)
			}
		}
		for i, c := range l.list {
			if c.index != i || c.watchers != watchers[c.pos] || l.cells[c.pos] != c {
				r.Errorf("cell %v: index %d at %d, %d watchers, not %d", c.pos, c.index, i, c.watchers, watchers[c.pos])
			}
		}
		if len(l.list) != len(watchers) || len(l.cells) != len(watchers) {
			r.Errorf("%d cells for %d watched chunks", len(l.list), len(watchers))
		}
		if len(l.bySlot) != len(l.free)+len(l.entities) {
			r.Errorf("%d slots, %d free and %d in use", len(l.bySlot), len(l.free), len(l.entities))
		}
	}
	var bytes int64
	for _, c := range r.cached {
		if c.chunk.frame != nil {
			bytes += int64(cap(c.chunk.frame.B))
		}
	}
	if bytes != r.cachedBytes {
		r.Errorf("%d bytes of chunk frames, not %d", bytes, r.cachedBytes)
	}
}

func (r *rig) checkEmpty() {
	r.Helper()
	for _, l := range r.levels {
		if len(l.cells)+len(l.list)+len(l.entities)+l.viewers+len(l.gone) != 0 || len(l.free) != len(l.bySlot) {
			r.Errorf("left behind: %d cells, %d entities, %d viewers, %d of %d slots", len(l.cells), len(l.entities), l.viewers, len(l.bySlot)-len(l.free), len(l.bySlot))
		}
	}
	if len(r.viewers)+len(r.bodies)+len(r.tickets) != 0 || r.cachedBytes != 0 {
		r.Errorf("left behind: %d viewers, %d bodies, %d tickets, %d bytes", len(r.viewers), len(r.bodies), len(r.tickets), r.cachedBytes)
	}
}

func TestHiddenEntitiesSendNothing(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 4)
	a, b := r.join(l, 1, 1, 3), r.join(l, 2, 2, 3)
	r.settled()
	if !a.Sees(b.body) || !b.Sees(a.body) {
		t.Fatal("they do not see each other")
	}
	a.Hide(b.body.UUID)
	b.body.Meta = []any{int8(0)}
	r.step()
	if a.Sees(b.body) || len(a.entities) != 0 {
		t.Fatal("the entity is still there")
	}
	a.bytes = 0
	for i := range 100 {
		r.moveTo(l, b.body, 2+float64(i)/3, 2)
		b.body.Body.Rot.Yaw = float32(10 * i)
		b.body.Meta[0], b.body.MetaDirt = int8(i), 1
		r.Entity(b.body, &out.EntityStatus{ID: int32(b.body.ID), Code: registry.EntityEvent{Number: 2}}, true)
		r.step()
	}
	r.leave(b)
	r.step()
	if a.bytes != 0 {
		t.Errorf("a hidden player cost %d bytes", a.bytes)
	}
	if b.bytes == 0 {
		t.Error("the hidden player got nothing about itself")
	}
}

func TestSpectatorsSeeEachOtherOnly(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 4)
	a, b := r.join(l, 1, 1, 3), r.join(l, 2, 2, 3)
	r.settled()
	sees := func(ab, ba bool) {
		t.Helper()
		r.step()
		if a.Sees(b.body) != ab || b.Sees(a.body) != ba {
			t.Errorf("a sees b: %v, b sees a: %v", a.Sees(b.body), b.Sees(a.body))
		}
		a.check()
		b.check()
	}
	a.SetSpectator(true)
	sees(true, false)
	b.SetSpectator(true)
	sees(true, true)
	a.SetSpectator(false)
	sees(false, true)
	b.SetSpectator(false)
	sees(true, true)
}

// TestChangedBeforeItEnters: plugins may change a player whose body is in a level already, but whose client is not.
func TestChangedBeforeItEnters(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 4)
	b := r.join(l, 2, 2, 3)
	r.settled()
	e := r.spawn(l, playerType, 1, 1)
	v := r.Publisher.Add(&fake.Link{Num: uint32(e.ID)}, e, 3)
	r.Entity(e, &out.EntityStatus{ID: int32(e.ID)}, true)
	v.SetSpectator(true)
	v.Enter(l)
	if r.step(); b.Sees(e) {
		t.Error("b sees a spectator")
	}
	v.SetSpectator(false)
	if r.step(); !b.Sees(e) || v.own == nil {
		t.Error("b does not see the player, or it does not know itself")
	}
}

func TestEventsReachThoseConcerned(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	r.loadAround(l, 12)
	a, b, far := r.join(l, 0, 0, 3), r.join(l, 20, 0, 3), r.join(l, 150, 0, 3)
	r.settled()
	count := func(c *client) (n int) {
		n = len(c.other) + len(c.own)
		c.other, c.own = nil, nil
		return n
	}
	for _, c := range r.clients {
		count(c)
	}
	status := &out.EntityStatus{ID: int32(a.body.ID), Code: registry.EntityEvent{Number: 2}}
	for _, test := range []struct {
		name    string
		send    func()
		a, b, c int
	}{
		{"others", func() { r.Entity(a.body, status, false) }, 0, 1, 0},
		{"all", func() { r.Entity(a.body, status, true) }, 1, 1, 0},
		{"chunk", func() { r.Chunk(l, geom.ChunkPos{}, &out.BlockEvent{}) }, 1, 1, 0},
		{"unwatched chunk", func() { r.Chunk(l, geom.ChunkPos{X: 99}, &out.BlockEvent{}) }, 0, 0, 0},
		{"near", func() { r.Nearby(l, geom.Vec3{Y: 64}, 16, 0, &out.Sound{}) }, 1, 0, 0},
		{"near, except", func() { r.Nearby(l, geom.Vec3{Y: 64}, 25, a.body.ID, &out.Sound{}) }, 0, 1, 0},
		{"level", func() { r.Everywhere(l, &out.Event{}) }, 1, 1, 1},
		{"everyone", func() { r.Everyone(&out.Event{}) }, 1, 1, 1},
		{"one", func() { b.Send(&out.Event{}) }, 0, 1, 0},
	} {
		test.send()
		r.step()
		if x, y, z := count(a), count(b), count(far); x != test.a || y != test.b || z != test.c {
			t.Errorf("%s: %d, %d and %d messages", test.name, x, y, z)
		}
		r.step()
		if count(a)+count(b)+count(far) != 0 {
			t.Errorf("%s: came twice", test.name)
		}
	}
}

func TestLastEventComesBeforeTheRemoval(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	cow := r.spawn(l, cowType, 3, 3)
	r.settled()
	r.Entity(cow, &out.EntityStatus{ID: int32(cow.ID), Code: registry.EntityEvent{Number: 3}}, false)
	l.Ents.Remove(cow.ID, entity.Killed)
	r.step()
	if len(c.other) != 1 || len(c.entities) != 0 {
		t.Errorf("%d messages, %d entities", len(c.other), len(c.entities))
	}
}

func TestAcknowledgesOnceAfterTheBlocks(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	l.Blocks.Set(geom.BlockPos{X: 1}, 4)
	c.Acknowledge(3)
	c.Acknowledge(7)
	c.Acknowledge(5)
	r.publish()
	var list []out.Message
	for _, b := range c.link.Take() {
		list = append(list, r.tape.Read(b)...)
	}
	if len(list) != 2 {
		t.Fatalf("got %d messages", len(list))
	}
	if ack, ok := list[1].(*out.BlockAck); !ok || ack.Seq != 7 {
		t.Errorf("got %+v at the end", list[1])
	}
}

// detour is a link through plugins.
type detour struct {
	*fake.Link
	queued, before int  // frames, and how many of them came before the last trail
	passed, direct bool // the plugins are done with the trail, or not there at all
}

func (d *detour) QueueOwn(b []byte) {
	d.queued++
	d.Link.QueueOwn(b)
}

func (d *detour) Trail() func() bool {
	if d.direct {
		return nil
	}
	d.before = d.queued
	return func() bool { return d.passed }
}

// TestAcknowledgesBehindPlugins: a client that forgets what it did before plugins let it see the new blocks shows the old ones.
func TestAcknowledgesBehindPlugins(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	d := &detour{Link: &fake.Link{}}
	v := r.Add(d, r.spawn(l, playerType, 0, 0), 2)
	v.Enter(l)
	for range 20 {
		r.publish()
	}
	if v.missing > 0 {
		t.Fatalf("%d chunks are missing", v.missing)
	}
	d.Take()
	publish := func(want ...string) {
		t.Helper()
		r.publish()
		var got []string
		for _, m := range r.tape.Read(d.Take()...) {
			switch m := m.(type) {
			case *out.BlockChange:
				got = append(got, fmt.Sprintf("block %d", m.State))
			case *out.BlockAck:
				got = append(got, fmt.Sprintf("ack %d", m.Seq))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	at := geom.BlockPos{X: 1}

	l.Blocks.Set(at, 4)
	v.Acknowledge(1)
	publish("block 4")
	if d.before != d.queued {
		t.Error("the trail begins before the blocks")
	}
	l.Blocks.Set(at, 5)
	v.Acknowledge(2)
	publish("block 5")
	v.Acknowledge(3)
	publish()
	d.passed = true
	publish("ack 1")
	d.passed = false
	publish()
	d.passed = true
	publish("ack 3")
	publish()

	d.direct = true
	l.Blocks.Set(at, 6)
	v.Acknowledge(4)
	publish("block 6", "ack 4")
}

func TestLocatorBar(t *testing.T) {
	signals := map[entity.ID]Signal{}
	r := newRig(t, 2, func(o *Options) { o.Signal = func(e *entity.Entity) Signal { return signals[e.ID] } })
	l, other := r.addLevel(1), r.addLevel(1)
	r.loadAround(l, 30)
	r.loadAround(other, 3)
	a, b := r.join(l, 0, 0, 3), r.join(l, 20, 0, 3)
	signals[a.body.ID], signals[b.body.ID] = Signal{Hears: 1000, Color: -1}, Signal{Sends: 1000, Color: -1}
	seen := func(what string, want ...out.Waypoint) {
		t.Helper()
		a.other, b.other = nil, nil
		for range 2 * locatorPause {
			r.step()
		}
		var got []out.Waypoint
		for _, m := range a.other {
			if m, ok := m.(*out.Waypoint); ok {
				x := *m
				x.ID = [16]byte{}
				got = append(got, x)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", what, got, want)
		}
		for _, m := range b.other {
			if _, ok := m.(*out.Waypoint); ok {
				t.Errorf("%s: b sees who sends nothing", what)
			}
		}
	}
	seen("near", out.Waypoint{Kind: waypointBlock, Color: -1, Place: geom.BlockPos{X: 20, Y: 64}})
	seen("still there")
	r.moveTo(l, b.body, 25.5, 0)
	seen("a step", out.Waypoint{Op: moveWaypoint, Kind: waypointBlock, Color: -1, Place: geom.BlockPos{X: 25, Y: 64}})
	r.moveTo(l, b.body, 100, 0)
	seen("out of sight", out.Waypoint{Kind: waypointChunk, Color: -1, Place: geom.BlockPos{X: 6}})
	r.moveTo(l, b.body, 400, 0)
	seen("far away", out.Waypoint{Kind: waypointAngle, Color: -1, Angle: -math.Pi / 2})
	signals[b.body.ID] = Signal{Sends: 1000, Color: 0xFF0000}
	seen("in a team", out.Waypoint{Kind: waypointAngle, Color: 0xFF0000, Angle: -math.Pi / 2})
	b.SetSpectator(true)
	seen("a spectator", out.Waypoint{Op: forgetWaypoint, Color: -1})
	b.SetSpectator(false)
	seen("no spectator", out.Waypoint{Kind: waypointAngle, Color: 0xFF0000, Angle: -math.Pi / 2})
	a.Hide(b.body.UUID)
	seen("hidden", out.Waypoint{Op: forgetWaypoint, Color: -1})
	a.Show(b.body.UUID)
	signals[b.body.ID] = Signal{Sends: 300, Color: -1}
	seen("out of reach")
	signals[b.body.ID] = Signal{Sends: 1000, Color: -1}
	seen("back", out.Waypoint{Kind: waypointAngle, Color: -1, Angle: -math.Pi / 2})
	signals[a.body.ID] = Signal{Hears: 300, Color: -1}
	seen("too far to hear", out.Waypoint{Op: forgetWaypoint, Color: -1})
	a.SetSpectator(true)
	seen("to a spectator nothing is too far", out.Waypoint{Kind: waypointAngle, Color: -1, Angle: -math.Pi / 2})
	signals[a.body.ID] = Signal{Color: -1}
	seen("a spectator without a locator bar", out.Waypoint{Op: forgetWaypoint, Color: -1})
	a.SetSpectator(false)
	signals[a.body.ID] = Signal{Hears: 1000, Color: -1}
	seen("back again", out.Waypoint{Kind: waypointAngle, Color: -1, Angle: -math.Pi / 2})
	r.leave(b)
	seen("gone", out.Waypoint{Op: forgetWaypoint, Color: -1})
}

func TestBeacons(t *testing.T) {
	var pig, marked *entity.Entity
	signals := map[entity.ID]Signal{}
	var l *tick.Level
	r := newRig(t, 2, func(o *Options) {
		o.Signal = func(e *entity.Entity) Signal { return signals[e.ID] }
		o.Beacons = func(of *tick.Level) (list []*entity.Entity) {
			if of == l && pig != nil {
				list = append(list, pig, marked)
			}
			return list
		}
	})
	l = r.addLevel(1)
	other := r.addLevel(1)
	r.loadAround(l, 6)
	r.loadAround(other, 6)
	near, away := r.join(l, 0, 0, 3), r.join(other, 0, 0, 3)
	signals[near.body.ID], signals[away.body.ID] = Signal{Hears: 1000, Color: -1}, Signal{Hears: 1000, Color: -1}
	pig, marked = r.spawn(l, 1, 20, 0), r.spawn(l, 1, 5, 0)
	signals[pig.ID] = Signal{Sends: 1000, Color: 0xFF0000, Style: "minecraft:bowtie"}
	seen := func(what string, want ...out.Waypoint) {
		t.Helper()
		near.other, away.other = nil, nil
		for range 2 * locatorPause {
			r.step()
		}
		var got []out.Waypoint
		for _, m := range near.other {
			if m, ok := m.(*out.Waypoint); ok {
				got = append(got, *m)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", what, got, want)
		}
		if slices.ContainsFunc(away.other, func(m out.Message) bool { _, ok := m.(*out.Waypoint); return ok }) {
			t.Errorf("%s: another level hears of it", what)
		}
	}
	there := geom.BlockPos{X: 20, Y: 64}
	seen("a pig", out.Waypoint{ID: pig.UUID, Kind: waypointBlock, Color: 0xFF0000, Style: "minecraft:bowtie", Place: there})
	near.SetSpectator(true)
	seen("a spectator sees what sends nothing", out.Waypoint{ID: marked.UUID, Kind: waypointBlock, Place: geom.BlockPos{X: 5, Y: 64}})
	near.SetSpectator(false)
	seen("others do not", out.Waypoint{ID: marked.UUID, Op: forgetWaypoint, Color: -1})
	was := pig.UUID
	pig = nil
	seen("no pig", out.Waypoint{ID: was, Op: forgetWaypoint, Color: -1})
}

// Clients play what a block does with the blocks they still have.
func TestBlockEventsComeBeforeTheBlocks(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.settled()
	l.Blocks.Set(geom.BlockPos{X: 1}, 4)
	r.Nearby(l, geom.Vec3{}, 64, 0, &out.Sound{})
	r.Nearby(l, geom.Vec3{}, 64, 0, &out.BlockEvent{})
	r.publish()
	var kinds []string
	for _, b := range c.link.Take() {
		for _, m := range r.tape.Read(b) {
			kinds = append(kinds, fmt.Sprintf("%T", m))
		}
	}
	if want := []string{"*out.BlockEvent", "*out.BlockChange", "*out.Sound"}; !slices.Equal(kinds, want) {
		t.Errorf("got %v, want %v", kinds, want)
	}
}

func TestMovementPackets(t *testing.T) {
	r := newRig(t, 1, func(o *Options) { o.Data.Entities[cowType].Interval = 3 })
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	cow := r.spawn(l, cowType, 3, 3)
	r.settled()
	next := func() (list []out.Message) {
		for range 3 {
			r.publish()
			for _, b := range c.link.Take() {
				list = append(list, r.tape.Read(b)...)
			}
		}
		return list
	}
	one := func(what string, list []out.Message) out.Message {
		t.Helper()
		if len(list) != 1 {
			t.Fatalf("%s: %d messages", what, len(list))
		}
		return list[0]
	}
	if list := next(); len(list) != 0 {
		t.Fatalf("a cow that stands still sends %d messages", len(list))
	}
	cow.Body.Pos.X += 1
	if m := one("step", next()).(*out.EntityMove); m.DX != 4096 || m.DY != 0 || !m.HasPos || m.HasRot {
		t.Errorf("step: %+v", m)
	}
	cow.Body.Rot.Yaw = 90
	if m := one("turn", next()).(*out.EntityMove); m.HasPos || !m.HasRot || angle(m.Rot.Yaw) != 64 {
		t.Errorf("turn: %+v", m)
	}
	cow.Body.HeadYaw = -90
	if m := one("head", next()).(*out.EntityHead); angle(m.Yaw) != -64 {
		t.Errorf("head: %+v", m)
	}
	cow.Body.Pos.Y += 0.0005
	if list := next(); len(list) != 0 {
		t.Errorf("a tiny step sends %d messages", len(list))
	}
	cow.Body.Pos.Y += 9
	if m := one("leap", next()).(*out.EntitySync); math.Abs(m.Pos.Y-73.0005) > 1e-3 {
		t.Errorf("leap: %+v", m)
	}
	cow.Body.OnGround = true
	if m := one("landing", next()).(*out.EntitySync); !m.OnGround {
		t.Errorf("landing: %+v", m)
	}
	cow.Body.Vel.Y = 0.2
	if m := one("speed", next()).(*out.EntityVelocity); m.Vel.Y != 0.2 {
		t.Errorf("speed: %+v", m)
	}
	cow.Body.Vel = geom.Vec3{}
	one("stop", next())

	cow.Body.Pos.X += 1
	r.Push(cow)
	r.publish()
	if len(c.link.Take()) == 0 {
		t.Error("a pushed entity waits for its interval")
	}
}

// TestSpeedOfWithers shows that clients hear of the speed of a wither only when something has pushed it.
func TestSpeedOfWithers(t *testing.T) {
	r := newRig(t, 1, func(o *Options) { o.Data.Entities[cowType].Key = "minecraft:wither" })
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	wither := r.spawn(l, cowType, 3, 3)
	r.settled()
	speeds := func() (n int) {
		r.publish()
		for _, b := range c.link.Take() {
			for _, m := range r.tape.Read(b) {
				if _, ok := m.(*out.EntityVelocity); ok {
					n++
				}
			}
		}
		return n
	}
	wither.Body.Vel.Y = 0.2
	if n := speeds(); n != 0 {
		t.Errorf("%d messages about its own speed", n)
	}
	r.Push(wither)
	if n := speeds(); n != 1 {
		t.Errorf("%d messages about a push", n)
	}
}

func TestRiders(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 8)
	c, late := r.join(l, 0, 0, 2), r.join(l, 80, 0, 2)
	cow, rider := r.spawn(l, cowType, 3, 3), r.spawn(l, cowType, 3, 3)
	r.settled()
	cow.Riders, rider.Vehicle = []entity.ID{rider.ID, c.body.ID}, cow.ID
	r.step()
	if got := c.entities[int32(cow.ID)].riders; !slices.Equal(got, []int32{int32(rider.ID), int32(c.body.ID)}) {
		t.Errorf("riders: %v", got)
	}
	before := c.entities[int32(rider.ID)].pose
	r.moveTo(l, cow, 5, 3)
	r.moveTo(l, rider, 5, 3)
	r.step()
	if c.entities[int32(rider.ID)].pose != before {
		t.Error("a rider sends its own position")
	}
	r.moveTo(l, late.body, 0, 0)
	r.settled()
	if got := late.entities[int32(cow.ID)].riders; len(got) != 2 {
		t.Errorf("a new viewer gets the riders %v", got)
	}
	cow.Riders, rider.Vehicle = nil, 0
	r.moveTo(l, rider, 6, 3)
	r.step()
	c.check()
	if len(c.entities[int32(cow.ID)].riders) != 0 {
		t.Error("the riders are still there")
	}
}

func TestSpawnDetailsAndBrokenMessages(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	c := r.join(l, 0, 0, 2)
	r.looks.details = func(e *entity.Entity) []out.Message {
		return []out.Message{&out.Equipment{ID: int32(e.ID), Slots: []out.EquipmentSlot{{Slot: 5}}}}
	}
	r.spawn(l, cowType, 3, 3)
	r.settled()
	if n := count[*out.Equipment](c.other); n != 1 {
		t.Errorf("%d equipment messages", n)
	}
	r.tape.Refuse = func(m out.Message) error {
		if _, ok := m.(*out.Bundle); ok {
			return errors.New("broken item")
		}
		return nil
	}
	cow := r.spawn(l, cowType, 4, 4)
	r.step()
	if c.entities[int32(cow.ID)] == nil {
		t.Error("an entity with a broken item is invisible")
	}
	if r.log.errors != 1 {
		t.Errorf("%d errors logged", r.log.errors)
	}
}

func TestChunkFramesAreShared(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 4)
	for range 10 {
		r.join(l, 0, 0, 3)
	}
	r.settled()
	if n := count[*publishtest.Chunk](r.tape.Record()); n != len(inOrder(3)) {
		t.Errorf("%d chunks were encoded for %d positions", n, len(inOrder(3)))
	}
	r.checkBooks()
	r.tick.Number += cacheTicks
	r.step()
	if r.cachedBytes != 0 || len(r.cached) != 0 {
		t.Errorf("%d old frames with %d bytes", len(r.cached), r.cachedBytes)
	}
}

func TestOneTickEncodesALimitedNumberOfChunks(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 20)
	for i := range 16 {
		c := r.join(l, float64(i%4)*160-240, float64(i/4)*160-240, 3)
		c.Answered(64)
	}
	r.step()
	if n := count[*publishtest.Chunk](r.tape.Record()); n != maxEncodes {
		t.Errorf("%d chunks in one tick", n)
	}
	r.settled()
	for _, c := range r.clients {
		if len(c.chunks) != len(inOrder(3)) {
			t.Errorf("%d chunks", len(c.chunks))
		}
	}
}

func TestFarTeleports(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 5)
	c := r.join(l, 0, 0, 4)
	cow := r.spawn(l, cowType, 5, 5)
	r.settled()
	for _, chunks := range []float64{46_341, 50_000, 65_536, 65_537, 131_072, 1_800_000, 3_750_000} {
		for _, way := range []geom.Vec3{{X: 1}, {Z: -1}, {X: -0.8, Z: 0.9}} {
			r.moveTo(l, c.body, way.X*chunks*16, way.Z*chunks*16)
			r.step()
			c.check()
			if c.Sees(cow) || len(c.chunks) != 0 || c.missing != len(inOrder(4)) {
				t.Fatalf("%v chunks away: %d chunks, %d missing, sees the cow: %v", chunks, len(c.chunks), c.missing, c.Sees(cow))
			}
			r.moveTo(l, c.body, 0, 0)
			r.settled()
			c.check()
			if !c.Sees(cow) {
				t.Fatal("the cow is gone after the return")
			}
		}
	}
	r.checkBooks()
}

// A dead player has no body in the world until it respawns.
func TestEventsForAPlayerWithoutABody(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	a, b := r.join(l, 0, 0, 2), r.join(l, 1, 1, 2)
	r.settled()
	status := &out.EntityStatus{ID: int32(a.body.ID), Code: registry.EntityEvent{Number: 3}}
	a.own = nil
	r.Entity(a.body, status, true)
	l.Ents.Remove(a.body.ID, entity.Killed)
	r.step()
	if count[*out.EntityStatus](a.own) != 1 || count[*out.EntityStatus](b.other) != 1 {
		t.Errorf("in the tick of the removal: %d for the player, %d for the other one", count[*out.EntityStatus](a.own), count[*out.EntityStatus](b.other))
	}
	a.own, b.other = nil, nil
	r.Entity(a.body, status, true)
	r.step()
	if count[*out.EntityStatus](a.own) != 1 || len(b.other) != 0 {
		t.Errorf("later: %d for the player, %d for the other one", count[*out.EntityStatus](a.own), len(b.other))
	}
	if len(b.entities) != 0 || len(r.levels[0].entities) != 1 {
		t.Errorf("%d entities are shown, %d followed", len(b.entities), len(r.levels[0].entities))
	}
}

func TestAChunkThatCannotBeEncodedIsTriedOnce(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	tries, broken := 0, true
	r.tape.Refuse = func(m out.Message) error {
		if c, ok := m.(*publishtest.Chunk); ok && broken && c.Pos == (geom.ChunkPos{X: 1}) {
			tries++
			return errors.New("too large")
		}
		return nil
	}
	clients := []*client{r.join(l, 0, 0, 2), r.join(l, 8, 8, 2), r.join(l, 0, 8, 2)}
	for range 20 {
		r.step()
	}
	if tries != 1 {
		t.Errorf("tried %d times", tries)
	}
	broken = false
	l.Blocks.Set(geom.BlockPos{X: 16}, 3)
	r.settled()
	for _, c := range clients {
		if c.chunks[geom.ChunkPos{X: 1}] == nil {
			t.Error("the chunk does not come after it changed")
		}
	}
}

type slowLink struct {
	fake.Link
	pending int
}

func (l *slowLink) Pending() int { return l.pending }

func TestSlowClientsGetNoMoreChunks(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 8)
	e := r.spawn(l, playerType, 0, 0)
	cow := r.spawn(l, cowType, 3, 3)
	link := &slowLink{Link: fake.Link{Num: 99}, pending: farBehind + 1}
	v := r.Publisher.Add(link, e, 5)
	v.Awake()
	v.Enter(l)
	read := func(ticks int) (chunks, moves int) {
		for range ticks {
			v.Answered(20)
			cow.Body.Pos.X += 0.5
			l.Ents.Moved(cow)
			r.publish()
			list := r.tape.Read(link.Take()...)
			chunks += count[*publishtest.Chunk](list)
			moves += count[*out.EntityMove](list)
		}
		return chunks, moves
	}
	if chunks, _ := read(10); chunks != 0 {
		t.Errorf("%d chunks for a client that is far behind", chunks)
	}
	link.pending = 0
	if chunks, _ := read(2); chunks == 0 || chunks > 40 {
		t.Errorf("%d chunks in the first two ticks", chunks)
	}
	link.pending = farBehind + 1
	if chunks, moves := read(10); chunks != 0 || moves == 0 {
		t.Errorf("%d chunks and %d moves for a client that fell behind", chunks, moves)
	}
	link.pending = farBehind
	if read(20); v.missing != 0 {
		t.Errorf("%d chunks are still missing", v.missing)
	}
}

// TestRefreshOfManyChunks asks for more chunks, and more often, than one tick can encode.
func TestRefreshOfManyChunks(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	r.loadAround(l, 6)
	near := r.join(l, 8, 8, 4)
	r.settled()
	const side = 3
	mark := geom.BlockPos{Y: 9999} // is gone with the old chunk
	area := func(f func(at geom.ChunkPos)) {
		for x := range int32(2*side + 1) {
			for z := range int32(2*side + 1) {
				f(geom.ChunkPos{X: x - side, Z: z - side})
			}
		}
	}
	area(func(at geom.ChunkPos) { near.chunks[at][mark] = 1 })
	for turn := range registry.State(5) {
		area(func(at geom.ChunkPos) {
			l.Blocks.Set(geom.BlockPos{X: at.X << 4, Y: 1, Z: at.Z << 4}, turn&1+1)
			r.Refresh(l, at)
		})
	}
	if n := len(r.stale); n != (2*side+1)*(2*side+1) {
		t.Errorf("%d chunks wait", n)
	}
	for range 4 {
		r.step()
	}
	area(func(at geom.ChunkPos) {
		if near.chunks[at][mark] != 0 {
			t.Errorf("chunk %v did not come again", at)
		}
	})
	if len(r.stale) != 0 {
		t.Errorf("%d chunks come for ever", len(r.stale))
	}
	near.check()
}

func TestRefresh(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(1)
	r.loadAround(l, 3)
	near := r.join(l, 8, 8, 2)
	r.settled()
	far := r.join(l, 1000, 8, 2)
	at := geom.ChunkPos{X: 1}
	near.chunks[at] = nil
	r.Refresh(l, at)
	r.Refresh(l, geom.ChunkPos{X: 99})
	r.step()
	if near.chunks[at] == nil {
		t.Error("the chunk did not come again")
	}
	if len(far.chunks) != 0 {
		t.Error("somebody got a chunk that is far away")
	}
	near.check()
	r.step()
	if len(r.stale) != 0 {
		t.Error("the chunk comes for ever")
	}
}

func TestOldNewsIsNotSentAgain(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 5)
	a := r.join(l, 40, 0, 2) // two chunks away, because a chunk with entities has news in every tick
	r.settled()
	home := geom.ChunkPos{}
	news := func(times int) {
		for range times {
			r.Chunk(l, home, &out.BlockEntityData{})
		}
		r.step()
		r.step()
	}
	news(1)
	b := r.join(l, 40, 0, 2)
	r.settled()
	if got, late := count[*out.BlockEntityData](a.other), count[*out.BlockEntityData](b.other); got != 1 || late != 0 {
		t.Errorf("%d messages, %d for somebody who came later", got, late)
	}
	news(keptBuffer/4 + 1) // so much that the buffer is given up
	r.join(l, 40, 0, 2)
	r.settled()
}

// Edits of whole areas come as chunks, at the speed at which clients take chunks, or they would lose the connection.
func TestLargeEditsComeAsChunks(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.addLevel(16)
	r.loadAround(l, 6)
	near := r.join(l, 8, 8, 4)
	r.settled()
	cow := r.spawn(l, cowType, 20, 8)
	r.step()
	var cells [world.Volume]uint16
	for turn := range 3 {
		for i := range cells {
			cells[i] = uint16(1 + (i+turn)%60)
		}
		before := near.bytes
		for z := int32(-4); z <= 4; z++ {
			for x := int32(-4); x <= 4; x++ {
				c := l.Blocks.Column(geom.ChunkPos{X: x, Z: z})
				for section := 1; section < 15; section++ {
					if n, ok := c.Replace(section, &cells); n == 0 || !ok {
						t.Fatal("nothing changed")
					}
				}
			}
		}
		r.step()
		if sent := near.bytes - before; sent > 1<<20 {
			t.Errorf("%d bytes in one tick", sent)
		}
		l.Blocks.Set(geom.BlockPos{X: 17, Y: 3, Z: 1}, registry.State(7+turn)) // while chunks still wait
		r.moveTo(l, cow, 20+float64(turn), 9)
	}
	for range 100 {
		r.step()
	}
	if near.again != 0 {
		t.Errorf("%d chunks come for ever", near.again)
	}
	near.check()
	r.moveTo(l, near.body, 40, 8)
	r.settled()
	near.check()
}

// names encodes a tree as the names of its commands, so that equal trees are equal packets.
type names struct{ *publishtest.Tape }

func (n names) Append(dst []byte, m out.Message) ([]byte, error) {
	tree, ok := m.(*out.Commands)
	if !ok {
		return n.Tape.Append(dst, m)
	}
	for _, x := range tree.Nodes {
		dst = append(append(dst, x.Name...), ' ')
	}
	return dst, nil
}

// press counts what it compresses.
type press struct {
	publishtest.Plain
	runs *int
}

func (p press) Append(worker int, dst, packet []byte) ([]byte, error) {
	*p.runs++
	return p.Plain.Append(worker, append(dst, '>'), packet)
}

func TestEqualTreesAreCompressedOnce(t *testing.T) {
	runs := 0
	r := newRig(t, 1, func(o *Options) { o.Codec, o.Framer = names{o.Codec.(*publishtest.Tape)}, press{runs: &runs} })
	link := &fake.Link{Num: 1}
	v := r.Add(link, r.spawn(r.addLevel(1), playerType, 0, 0), 2)
	runs = 0
	for i, x := range []struct {
		name string
		runs int
	}{{"home", 1}, {"home", 1}, {"warp", 2}, {"home", 2}, {"a", 3}, {"b", 4}, {"c", 5}, {"warp", 5}, {"home", 6}, {"home", 6}} {
		v.Send(&out.Commands{Nodes: []out.CommandNode{{Name: x.name}, {Name: "end"}}})
		if got, want := string(bytes.Join(link.Take(), nil)), ">"+x.name+" end "; got != want || runs != x.runs {
			t.Errorf("message %d: %q after %d runs, want %q after %d", i, got, runs, want, x.runs)
		}
	}
}

func TestSomebodyDecidesWhoSeesAnEntity(t *testing.T) {
	r := newRig(t, 1, nil)
	l := r.addLevel(1)
	r.loadAround(l, 6)
	a, b, c := r.join(l, 1, 1, 3), r.join(l, 2, 2, 3), r.join(l, 3, 3, 3)
	r.Asks = true
	r.settled()
	if a.Sees(b.body) || a.Sees(c.body) || !a.Ignores(b.body.UUID) || len(a.entities) != 0 {
		t.Fatal("she sees them before anybody has allowed it")
	}
	asked := a.Sights()
	if len(asked) != 2 || !asked[0].On || !asked[1].On {
		t.Fatalf("asked about %v", asked)
	}
	a.Admit(b.body.UUID)
	b.Sights()
	b.body.Meta, c.body.Meta = []any{int8(0)}, []any{int8(0)}
	for i := range 20 {
		r.moveTo(l, b.body, 2+float64(i)/3, 2)
		r.moveTo(l, c.body, 3+float64(i)/3, 3)
		c.body.Meta[0], c.body.MetaDirt = int8(i), 1
		r.step()
	}
	if !a.Sees(b.body) || a.Ignores(b.body.UUID) || a.Sees(c.body) || len(a.entities) != 1 {
		t.Fatal("she does not see just the one who was allowed")
	}
	if len(a.Sights()) != 0 {
		t.Error("asked again about somebody who was refused and stays")
	}
	for _, x := range []*client{b, c} {
		r.moveTo(l, x.body, 90, 90)
	}
	r.step()
	if gone := a.Sights(); len(gone) != 1 || gone[0].On || gone[0].Entity != b.body {
		t.Fatalf("lost sight of %v", gone)
	}
	r.moveTo(l, c.body, 3, 3)
	r.step()
	if again := a.Sights(); len(again) != 1 || !again[0].On || again[0].Entity != c.body {
		t.Fatalf("asked about %v when he came back", again)
	}
	r.Asks = false
	a.AdmitAll()
	r.step()
	if !a.Sees(c.body) {
		t.Error("he is still not there")
	}
	for _, x := range []*client{a, b, c} {
		r.leave(x)
	}
	r.step()
	r.checkEmpty()
}

// Calls of plugins come between the steps, too, also for a chunk that everybody has just left.
func TestEventInAChunkThatIsDropped(t *testing.T) {
	r := newRig(t, 2, nil)
	l := r.index(r.addLevel(1))
	r.loadAround(l, 20)
	c := r.join(l, 0, 0, 6)
	r.settled()
	r.moveTo(l, c.body, 200, 0)
	c.SetView(2) // so that there are fewer chunks than before
	r.tick.Number++
	for i, s := range r.steps {
		if n := s.items(&r.tick); n > 0 {
			r.pool.Do(n, r.pool.Workers(), s.run)
		}
		s.Settle(&r.tick)
		if i == 0 {
			for z := int32(-3); z <= 3; z++ {
				for x := int32(-3); x <= 3; x++ {
					r.Chunk(l, geom.ChunkPos{X: x, Z: z}, &out.BlockEvent{})
				}
			}
		}
	}
	c.read()
	r.step()
	c.check()
	r.leave(c)
	r.step()
	r.checkEmpty()
}
