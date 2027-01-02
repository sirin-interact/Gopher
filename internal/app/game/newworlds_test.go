package game

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// latecomer makes land like a guide and knows where players begin, but only once the gate is open.
type latecomer struct {
	guide
	gate chan struct{}
}

var surveyed = geom.ChunkPos{X: 40, Z: -3}

func (s *latecomer) Origin(ctx context.Context, _ *world.Dimension) (geom.ChunkPos, error) {
	select {
	case <-s.gate:
		return surveyed, nil
	case <-ctx.Done():
		return geom.ChunkPos{}, ctx.Err()
	}
}

func (s *latecomer) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c, mobs, err := s.guide.Generate(ctx, d, p)
	if err == nil {
		c.BuildHeights()
	}
	return c, mobs, err
}

func startWithLatecomer(t *testing.T) (*rig, *atlas, *host, *latecomer) {
	d := newDisk(testData())
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	s, h := &latecomer{guide{bedrock: stateOf(d.data, "minecraft:stone")}, make(chan struct{})}, &host{}
	return startWithHost(t, d, h, func(o *Options) { o.Levels, o.Terrain = a, s }), a, h, s
}

// openSoon opens the gate while the tick goroutine waits.
func (s *latecomer) openSoon() { time.AfterFunc(20*time.Millisecond, func() { close(s.gate) }) }

// createQuickly makes a world with land of the game, for which nobody may have to wait.
func (r *rig) createQuickly(h *host, s *latecomer) (l *tick.Level) {
	r.Helper()
	w, made := arena("normal"), make(chan struct{})
	w.Structures = true
	go func() {
		defer close(made)
		_ = r.server.Engine().Ask(context.Background(), func() {
			info, err := h.core.WorldCreate(w)
			if err != nil {
				r.Error(err)
				return
			}
			l = r.lands[info.W].level
		})
	}()
	select {
	case <-made:
	case <-time.After(patience):
		close(s.gate)
		<-made
		r.Fatal("the server stood still until the land could be made")
	}
	if l == nil {
		r.Fatal("there is no world")
	}
	return l
}

// TestNewWorldsHoldNobodyUp: the process that makes the land of the game may take many seconds to start.
func TestNewWorldsHoldNobodyUp(t *testing.T) {
	r, a, h, s := startWithLatecomer(t)
	c := r.join("Steve")
	l := r.createQuickly(h, s)
	r.do(func() {
		r.sessions.ByName("Steve").Teleport(session.Place{Level: l, Pos: geom.Vec3{X: 8, Y: 8, Z: 8}}, "PLUGIN")
	})
	c.settle()
	if m := last[*out.SpawnPoint](c); m.World != "minecraft:arena" || m.Pos.Chunk() == surveyed {
		t.Errorf("the client knows the spawn %+v too early", m)
	}
	close(s.gate)
	r.until("the client hears of the spawn", func() bool { return last[*out.SpawnPoint](c).Pos.Chunk() == surveyed })
	r.do(func() {
		if at, err := h.core.WorldSpawnPoint(int32(l.Index)); err != nil || placeOf(at).Chunk() != surveyed || at.Y <= 0 {
			t.Errorf("the spawn is at %+v, %v", at, err)
		}
	})
	r.stop(server.ExitOK)
	if state := a.worlds["minecraft:arena"].State; !state.Begun || state.Spawn.Chunk() != surveyed {
		t.Errorf("the state is %+v", state)
	}
}

func placeOf(at event.Loc) geom.BlockPos { return geom.Vec3{X: at.X, Y: at.Y, Z: at.Z}.Block() }

func TestWhoeverAsksForTheSpawnWaits(t *testing.T) {
	r, _, h, s := startWithLatecomer(t)
	l := r.createQuickly(h, s)
	r.do(func() {
		s.openSoon()
		if at, err := h.core.WorldSpawnPoint(int32(l.Index)); err != nil || placeOf(at).Chunk() != surveyed {
			t.Errorf("the spawn is at %+v, %v", at, err)
		}
	})
	r.stop(server.ExitOK)
}

// TestPluginsSayWhereANewWorldBegins, and then nobody looks for a place or puts a chest there.
func TestPluginsSayWhereANewWorldBegins(t *testing.T) {
	r, a, h, s := startWithLatecomer(t)
	w, want := arena("normal"), geom.BlockPos{X: -4, Y: 7, Z: 8}
	w.BonusChest, w.Spawn = true, &event.Loc{X: -3.5, Y: 7, Z: 8.25, Yaw: 90, Pitch: 10}
	heard := 0
	h.added = func(string) {
		if at, err := h.core.WorldSpawnPoint(int32(len(r.lands) - 1)); err != nil || placeOf(at) != want {
			t.Errorf("the plugins hear of a world that begins at %+v, %v", at, err)
		}
		if begun, err := h.core.WorldGet(int32(len(r.lands)-1), "begun"); begun != int8(1) || err != nil {
			t.Errorf("the spawn has been chosen: %v, %v", begun, err)
		}
		heard++
	}
	begins := func(what string) (l *tick.Level) {
		t.Helper()
		r.do(func() {
			info, err := h.core.WorldCreate(w)
			if err != nil {
				t.Error(err)
				return
			}
			l = r.lands[info.W].level
			if n, err := h.core.WorldCounts(info.W); r.land(l).search != nil || n.Chunks != 0 || err != nil {
				t.Errorf("%s: somebody looks for the spawn, with %d chunks, %v", what, n.Chunks, err)
			}
			if at, look := (realm{r.Game}).Spawn(l); at != want || look != (geom.Rot{Yaw: 90, Pitch: 10}) {
				t.Errorf("%s the world begins at %v, %v", what, at, look)
			}
			if _, err := r.chunks.Load(t.Context(), l, want.Chunk(), true); err != nil {
				t.Error(err)
			}
		})
		return l
	}
	l := begins("new")
	if n, _ := r.around(l, "minecraft:chest"); n != 0 {
		t.Errorf("%d chests", n)
	}
	r.do(func() {
		if gone, err := h.core.WorldUnload(int32(l.Index), true); !gone || err != nil {
			t.Errorf("the world is gone: %t, %v", gone, err)
		}
	})
	a.mu.Lock()
	state := a.worlds["minecraft:arena"].State
	a.mu.Unlock()
	if !state.Begun || state.Spawn != want || state.SpawnRot.Yaw != 90 {
		t.Errorf("the state is %+v", state)
	}
	w.Spawn = &event.Loc{X: 1, Y: 2, Z: 3} // which only counts for a new one
	if begins("opened again"); heard != 2 {
		t.Errorf("the plugins heard of %d worlds", heard)
	}
	close(s.gate)
}

// TestThreadsOfPluginsAskForTheSpawn: they are served while the tick waits for something else, so it may not wait for them as well.
func TestThreadsOfPluginsAskForTheSpawn(t *testing.T) {
	r, _, h, s := startWithLatecomer(t)
	w := int32(r.createQuickly(h, s).Index)
	answer := make(chan error, 1)
	r.server.Engine().Reenter(func() {
		_, err := r.API().Async().WorldSpawnPoint(w)
		answer <- err
	})
	var later *plugapi.Retry
	select {
	case err := <-answer:
		if s.openSoon(); !errors.As(err, &later) {
			t.Fatalf("the answer is %v", err)
		}
	case <-time.After(patience):
		close(s.gate)
		t.Fatal("the server stands still for a thread of a plugin")
	}
	if at, err := later.With.WorldSpawnPoint(w); err != nil || placeOf(at).Chunk() != surveyed {
		t.Errorf("the spawn is at %+v, %v", at, err)
	}
	r.do(func() {
		if at, err := r.API().Async().WorldSpawnPoint(w); err != nil || placeOf(at).Chunk() != surveyed {
			t.Errorf("later the spawn is at %+v, %v", at, err)
		}
	})
}

// TestGeneratorsAskForTheSpawn has plugins that want to know where players begin before the first chunk is made.
func TestGeneratorsAskForTheSpawn(t *testing.T) {
	for _, gen := range []string{"plugin", "plugin;normal"} {
		r, a, h, s := startWithLatecomer(t)
		close(s.gate)
		h.On(event.KindChunkGenerate, func(e event.Event) {
			answer := make(chan error, 1)
			r.server.Engine().Reenter(func() {
				_, err := r.API().Async().WorldSpawnPoint(e.(*event.ChunkGenerate).W)
				answer <- err
			})
			select {
			case err := <-answer:
				if err != nil {
					t.Errorf("%s: %v", gen, err)
				}
			case <-time.After(patience):
				t.Errorf("%s: the generator waits for its own chunk", gen)
			}
		})
		h.added = func(string) {
			if begun, err := h.core.WorldGet(int32(len(r.lands)-1), "begun"); begun != int8(0) || err != nil {
				t.Errorf("%s: the spawn of a new world has been chosen: %v, %v", gen, begun, err)
			}
		}
		r.create(arena(gen))
		r.stop(server.ExitOK)
		if n := r.log.count("is in the air"); n > 0 || !a.worlds["minecraft:arena"].State.Begun {
			t.Errorf("%s: %d warnings, and the state is %+v", gen, n, a.worlds["minecraft:arena"].State)
		}
	}
}

// gardener makes land that can do without some of its parts.
type gardener struct {
	latecomer
	made    atomic.Int32
	without atomic.Uint32
}

func (g *gardener) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	g.made.Add(1)
	return g.latecomer.Generate(ctx, d, p)
}

func (g *gardener) Trim(_ key.Key, without port.Parts) error {
	g.without.Store(uint32(without))
	return nil
}

func (g *gardener) Grows() port.Parts { return port.Mobs | port.Structures }

func (g *gardener) Grow(ctx context.Context, d *world.Dimension, p geom.ChunkPos, shape port.Shaper) (*world.Column, []*nbt.Compound, error) {
	g.made.Add(1)
	c, err := shape(ctx, d, p)
	return c, nil, err
}

// TestPluginsChooseThePartsOfTheGame after their world is there, but before its first chunk.
func TestPluginsChooseThePartsOfTheGame(t *testing.T) {
	for _, x := range []struct {
		gen     string
		parts   any // nil for a plugin that says nothing
		asked   bool
		without port.Parts
		made    port.Parts
	}{
		{"plugin", nil, false, 0, 0},
		{"plugin;normal", nil, true, 0, port.AllParts},
		{"plugin;normal", int32(port.Noise | port.Mobs), true, port.AllParts &^ (port.Noise | port.Mobs), port.Noise | port.Mobs},
		{"plugin;normal", int32(port.Mobs | port.Caves), true, port.AllParts &^ port.Mobs, port.Mobs},
		{"plugin;normal", int32(port.Caves), false, 0, 0},
		{"plugin;" + stoneFloor, int32(port.Noise), false, 0, port.Noise},
		{"plugin;" + stoneFloor, int32(port.Mobs), false, 0, 0},
	} {
		d := newDisk(testData())
		a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
		g, h := &gardener{latecomer: latecomer{guide{bedrock: stateOf(d.data, "minecraft:stone")}, make(chan struct{})}}, &host{}
		close(g.gate)
		r := startWithHost(t, d, h, func(o *Options) { o.Levels, o.Terrain = a, g })
		h.On(event.KindChunkGenerate, func(event.Event) {})
		var before int32
		h.added = func(string) {
			if before = g.made.Load(); x.parts != nil {
				if err := h.core.WorldSet(int32(len(r.lands)-1), "parts", x.parts); err != nil {
					t.Error(err)
				}
			}
			if made, err := h.core.WorldGet(int32(len(r.lands)-1), "parts"); made != int32(x.made) || err != nil {
				t.Errorf("%s with the parts %v: the game makes %v, %v", x.gen, x.parts, made, err)
			}
		}
		l := r.create(arena(x.gen))
		r.do(func() {
			if _, err := h.core.BlockGet(int32(l.Index), geom.BlockPos{X: 1000, Y: 1, Z: 1000}); err != nil {
				t.Errorf("%s: %v", x.gen, err)
			}
		})
		if asked := g.made.Load() > before; asked != x.asked || port.Parts(g.without.Load()) != x.without {
			t.Errorf("%s with the parts %v: the game makes land is %v, without %b", x.gen, x.parts, asked, g.without.Load())
		}
		r.do(func() {
			maker, err := r.levels.maker(l.Dim)
			if err != nil {
				t.Fatal(err)
			}
			place := r.lands[l.Index]
			r.lands[l.Index] = nil // somebody closes the world before its last chunk is made
			c, _, err := maker.Generate(t.Context(), l.Dim, geom.ChunkPos{X: 99})
			if r.lands[l.Index] = place; err != nil {
				t.Fatal(err)
			}
			c.Release()
		})
		r.stop(server.ExitOK)
	}
}

// TestWhoeverNeedsNewLandWaits: plugins ask only once, and nothing can be made or found before the other process has started.
func TestWhoeverNeedsNewLandWaits(t *testing.T) {
	for name, need := range map[string]func(plugapi.Core, int32) error{
		"a block": func(c plugapi.Core, w int32) error {
			_, err := c.BlockGet(w, geom.BlockPos{X: 1000, Y: 1, Z: 1000})
			return err
		},
		"a village": func(c plugapi.Core, w int32) error {
			_, err := c.WorldFind(plugapi.Loc{W: w}, "structure", nbt.NewCompound().Put("names", nbt.NewList(nbt.String, "minecraft:village_plains")))
			return err
		},
	} {
		r, _, h, s := startWithLatecomer(t)
		l := r.createQuickly(h, s)
		r.do(func() {
			s.openSoon()
			if err := need(h.core, int32(l.Index)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			if r.land(l).search != nil {
				t.Errorf("%s is wanted before there is any land", name)
			}
		})
		r.stop(server.ExitOK)
	}
}

// TestPluginsChooseTheSpawnOfFlatWorlds has one that does so as soon as it hears of a chunk.
func TestPluginsChooseTheSpawnOfFlatWorlds(t *testing.T) {
	r, _, h, _ := startWithLatecomer(t)
	chosen := geom.BlockPos{X: 3, Y: 11, Z: 4}
	h.On(event.KindChunkLoad, func(e event.Event) {
		if l := r.lands[e.(*event.ChunkLoad).W]; l.name == "Arena" {
			spawns{r.Game}.SetWorldSpawn(l.level, chosen, geom.Rot{})
		}
	})
	l := r.create(arena(stoneFloor))
	r.do(func() {
		if at, _ := (realm{r.Game}).Spawn(l); at != chosen {
			t.Errorf("the spawn is at %v", at)
		}
	})
}

func TestPluginsChooseTheSpawnThemselves(t *testing.T) {
	for _, heard := range []bool{false, true} { // whether somebody wants to know where it was
		r, a, h, s := startWithLatecomer(t)
		chosen := geom.BlockPos{X: 3, Y: 11, Z: 4}
		var moves *[]event.SpawnMoved
		l := r.createQuickly(h, s)
		r.do(func() {
			if heard {
				moves = hear[event.SpawnMoved](h, nil)
				s.openSoon()
			}
			spawns{r.Game}.SetWorldSpawn(l, chosen, geom.Rot{})
			if heard && (len(*moves) != 1 || placeOf((*moves)[0].Was).Chunk() != surveyed) {
				t.Errorf("the plugins have heard %+v", *moves)
			}
			if !heard {
				close(s.gate)
			}
		})
		r.join("Alex").settle()
		r.do(func() {
			if at, _ := (realm{r.Game}).Spawn(l); at != chosen {
				t.Errorf("heard %t: the spawn has gone to %v", heard, at)
			}
		})
		r.stop(server.ExitOK)
		if state := a.worlds["minecraft:arena"].State; !state.Begun || state.Spawn != chosen {
			t.Errorf("heard %t: the state is %+v", heard, state)
		}
	}
}

func TestANewWorldGoesBeforeItHasASpawn(t *testing.T) {
	r, a, h, s := startWithLatecomer(t)
	l := r.createQuickly(h, s)
	r.do(func() {
		if err := (realm{r.Game}).Unload(l, true); err != nil {
			t.Error(err)
		}
	})
	r.until("the end of the world", func() (gone bool) {
		r.do(func() { gone = r.lands[l.Index] == nil })
		return gone
	})
	if n := r.log.count("is in the air"); n > 0 || a.worlds["minecraft:arena"].State.Begun {
		t.Errorf("%d warnings, and the state is %+v", n, a.worlds["minecraft:arena"].State)
	}
	s.openSoon()
	again := r.create(arena("normal"))
	r.do(func() {
		if at, _ := (realm{r.Game}).Spawn(again); at.Chunk() != surveyed {
			t.Errorf("the next time the spawn is at %v", at)
		}
	})
	r.stop(server.ExitOK)
}
