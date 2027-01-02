package game

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// atlas keeps added worlds in memory.
type atlas struct {
	*fake.Levels
	d      *disk
	mu     sync.Mutex // worlds are saved while others are made
	worlds map[key.Key]*port.StoredWorld
	open   map[key.Key]bool
	order  port.NewWorld // the last one
	late   []string      // what came for a world after it was dropped
	fail   error
}

func (a *atlas) AddWorld(w port.NewWorld) (*port.StoredWorld, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fail != nil || a.open[w.Key] {
		return nil, errors.Join(a.fail, errors.New("open already"))
	}
	s := a.worlds[w.Key]
	if s == nil {
		s = &port.StoredWorld{Seed: w.Seed, Generator: w.Generator, ID: [16]byte{byte(len(a.worlds) + 1)}, State: port.WorldState{Difficulty: w.Difficulty, Hardcore: w.Hardcore},
			Structures: w.Structures, BonusChest: w.BonusChest}
		a.worlds[w.Key] = s
	}
	a.order = w
	made := *s
	made.Dimension = a.d.dimension(w.Kind)
	made.Dimension.Key = w.Key
	a.open[w.Key] = true
	return &made, nil
}

func (a *atlas) FinishWorld(*world.Dimension) error { return nil }

func (a *atlas) PutWorld(d *world.Dimension, s port.WorldState) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.open[d.Key] {
		a.late = append(a.late, string(d.Key))
	}
	a.worlds[d.Key].State = s
	return nil
}

func (a *atlas) PutSaved(d *world.Dimension, name key.Key, c *nbt.Compound) error {
	a.mu.Lock()
	if a.worlds[d.Key] != nil && !a.open[d.Key] {
		a.late = append(a.late, string(d.Key+" "+name))
	}
	a.mu.Unlock()
	return a.Levels.PutSaved(d, name, c)
}

func (a *atlas) DropWorld(d *world.Dimension) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.open[d.Key] = false
	return nil
}

func (a *atlas) WorldFolder(d *world.Dimension) string { return "worlds/" + string(d.Key) }

func startWithAtlas(t *testing.T) (*rig, *atlas) {
	d := newDisk(testData())
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	return start(t, d, func(o *Options) { o.Levels = a }), a
}

func arena(gen string) plugapi.NewWorld {
	return plugapi.NewWorld{Key: "minecraft:arena", Name: "Arena", Seed: 5, Gen: gen}
}

const stoneFloor = `flat;{"layers":[{"block":"stone","height":10}],"biome":"plains"}`

func (r *rig) create(w plugapi.NewWorld) (l *tick.Level) {
	r.Helper()
	r.do(func() {
		var err error
		if l, err = (realm{r.Game}).Create(w); err != nil {
			r.Error(err)
		}
	})
	return l
}

func TestEveryWorldHasItsOwnTime(t *testing.T) {
	r, a := startWithAtlas(t)
	l := r.create(arena(stoneFloor))
	r.run("time set 6000")
	var main *tick.Level
	r.do(func() {
		main = r.main().level
		(rules{r.Game}).SetRule(l, "minecraft:advance_time", 0)
		timepiece{Game: r.Game}.SetClock(l, r.land(l).clock, cmds.Clock{Ticks: 13000, Rate: 1})
	})
	r.until("another tick", func() (gone bool) {
		r.do(func() { gone = (timepiece{Game: r.Game}).Clock(main, r.land(main).clock).Ticks > 6001 })
		return gone
	})
	r.do(func() {
		if at := (timepiece{Game: r.Game}).Clock(l, r.land(l).clock).Ticks; at != 13000 {
			t.Errorf("the time of the arena is %d", at)
		}
	})
	r.stop(server.ExitOK)
	saved, _ := a.Saved(l.Dim, clocksData)
	clock, _ := saved.Compound(string(overworld))
	if ticks, _ := clock.Int64("total_ticks"); ticks != 13000 {
		t.Errorf("the arena saves %v", saved)
	}
}

func TestWorldsShareTheTimeWhenTheOwnerWantsIt(t *testing.T) {
	r, _ := startWithAtlas(t)
	l := r.create(arena(stoneFloor))
	r.do(func() {
		r.opt.SharedTime = true
		main := r.main()
		(timepiece{Game: r.Game}).SetClock(main.level, main.clock, cmds.Clock{Ticks: 13000, Rate: 1})
		if at := (timepiece{Game: r.Game}).Clock(l, r.land(l).clock).Ticks; at != 13000 {
			t.Errorf("the time of the arena is %d", at)
		}
	})
}

func TestWorldsKnowWhetherTheyGetStructures(t *testing.T) {
	r, _ := startWithAtlas(t)
	bare, built := arena(stoneFloor), arena(stoneFloor)
	built.Key, built.Name, built.Structures = "minecraft:built", "Built", true
	for w, want := range map[*tick.Level]bool{r.create(bare): false, r.create(built): true} {
		r.do(func() {
			if about := (realm{r.Game}).About(w); about.Structures != want || about.BonusChest {
				t.Errorf("the world is %+v", about)
			}
		})
	}
	r.do(func() {
		if !(realm{r.Game}).About(r.main().level).Structures {
			t.Error("the first world gets none, though its settings do not say so")
		}
	})
}

// TestPluginsChooseWhichWorldsGetStructures, whatever the first world has.
func TestPluginsChooseWhichWorldsGetStructures(t *testing.T) {
	const villages = `flat;{"layers":[{"block":"stone","height":10}],"biome":"plains","structure_overrides":["villages"]}`
	for _, first := range []bool{true, false} {
		d := newDisk(testData())
		if _, err := d.levels.Open(t.Context()); err != nil {
			t.Fatal(err)
		}
		d.put(genSettings, d.saved(genSettings).PutBool("generate_structures", first))
		if err := d.levels.Close(); err != nil {
			t.Fatal(err)
		}
		a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
		r := start(t, d, func(o *Options) { o.Levels, o.Terrain = a, &guide{bedrock: stateOf(d.data, "minecraft:stone")} })
		for i, gen := range []string{villages, stoneFloor, "normal"} {
			for _, wanted := range []bool{true, false} {
				name := fmt.Sprintf("arena_%d_%t", i, wanted)
				l := r.create(plugapi.NewWorld{Key: "minecraft:" + name, Name: name, Gen: gen, Structures: wanted})
				found := make(chan bool, 1)
				r.do(func() {
					maker, err := r.levels.generator(l.Dim)
					if _, layers := maker.(*chunks.Flat); err != nil || layers != (gen != "normal" && !wanted) {
						t.Errorf("first %t, wanted %t: %s is made by %T, %v", first, wanted, gen, maker, err)
					}
					r.locator().Locate(l, geom.BlockPos{}, false, "#minecraft:village", func(at *geom.BlockPos, _ key.Key) { found <- at != nil })
				})
				if <-found != wanted {
					t.Errorf("first %t, wanted %t: somebody looks for a village in %s and is told otherwise", first, wanted, gen)
				}
			}
		}
		r.stop(server.ExitOK)
	}
}

func TestAWorldComesAndGoes(t *testing.T) {
	r, a := startWithAtlas(t)
	c := r.join("Steve")
	l := r.create(arena(stoneFloor))
	r.do(func() {
		about := realm{r.Game}.About(l)
		if about.Name != "Arena" || about.Type != "flat" || about.Seed != 5 || about.ID == [16]byte{} || about.Folder != "worlds/minecraft:arena" {
			t.Errorf("the world is %+v", about)
		}
		if at, _ := (realm{r.Game}).Spawn(l); at != (geom.BlockPos{Y: 10}) {
			t.Errorf("its spawn is at %v", at)
		}
		if d := (rules{r.Game}); d.Difficulty(l) != easy || d.Difficulty(r.main().level) == easy {
			t.Error("the difficulty belongs to all worlds")
		}
		if !slices.Contains(r.openLevels(), l) || len(r.levels.info.Dimensions) != 3 {
			t.Error("the world is not listed")
		}
		if _, err := r.chunks.Load(context.Background(), l, geom.ChunkPos{X: 90}, true); err != nil {
			t.Error(err)
		}
		if id := r.data.ID(ruleRegistry, "minecraft:respawn_radius"); true {
			rules{r.Game}.SetRule(l, "minecraft:respawn_radius", 3)
			if r.main().rules[id] == 3 {
				t.Error("a rule belongs to all worlds")
			}
		}
		spawns{r.Game}.SetWorldSpawn(l, geom.BlockPos{X: 3, Y: 11, Z: 4}, geom.Rot{Yaw: 90})
		r.sessions.ByName("Steve").Teleport(session.Place{Level: l, Pos: geom.Vec3{X: 3, Y: 10, Z: 4}}, "PLUGIN")
	})
	c.settle()
	if m := last[*out.SpawnPoint](c); m.World != "minecraft:arena" || m.Pos.X != 3 || m.Rot.Yaw != 90 {
		t.Errorf("the client knows the spawn %+v", m)
	}
	r.do(func() {
		old := r.levels.take()
		r.sessions.ByName("Steve").Teleport(session.Place{Level: r.main().level, Pos: geom.Vec3{X: 8, Y: 4, Z: 8}}, "PLUGIN")
		if err := (realm{r.Game}).Unload(l, true); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(r.openLevels(), l) || len(r.levels.info.Dimensions) != 2 || len(r.levels.info.WorldIDs) != 0 {
			t.Error("the world is still listed")
		}
		if err := (realm{r.Game}).Unload(l, true); err == nil {
			t.Error("unloaded twice")
		}
		r.levels.written = 0
		if err := r.levels.write(old); err != nil {
			t.Error(err)
		}
	})
	r.until("the end of the world", func() (gone bool) {
		r.do(func() { gone = r.lands[l.Index] == nil })
		return gone
	})
	r.do(func() { r.commands.Run(r.commands.ConsoleSource(false), "paper syncloadinfo") })
	if r.log.count("(minecraft:arena)") != 1 {
		t.Errorf("nobody has waited for the arena: %q", r.log.lines)
	}
	c.walk(0, 0, 0.2)
	if len(a.late) > 0 {
		t.Errorf("written after the end: %q", a.late)
	}
	state := a.worlds["minecraft:arena"].State
	if !state.Begun || state.Spawn != (geom.BlockPos{X: 3, Y: 11, Z: 4}) || state.Difficulty != easy {
		t.Errorf("the state is %+v", state)
	}
	if saved, _ := a.Saved(l.Dim, rulesData); saved == nil {
		t.Error("the rules are lost")
	} else if v, _ := saved.Int32("minecraft:respawn_radius"); v != 3 {
		t.Errorf("the radius is %d", v)
	}
	again := r.create(plugapi.NewWorld{Key: "minecraft:arena", Name: "Arena", Seed: 9, Gen: "normal"})
	r.do(func() {
		if about, at := (realm{r.Game}).About(again), r.land(again).own.Spawn; about.Seed != 5 || at.X != 3 || again.Index == l.Index {
			t.Errorf("the world came back as %+v", about)
		}
		if _, err := r.chunks.Load(context.Background(), again, geom.ChunkPos{X: 5}, true); err != nil {
			t.Error(err)
		}
	})
}

// TestDimensionsWithoutASpawnGetOne is about the folders of the vanilla server, whose level.dat has only the spawn of the first world.
func TestDimensionsWithoutASpawnGetOne(t *testing.T) {
	d, h := newDisk(testData()), &host{own: "greet"}
	r := startWithHost(t, d, h, nil)
	moves := hear[event.SpawnMoved](h, nil)
	at, look := geom.BlockPos{X: 3, Y: 40, Z: -5}, geom.Rot{Yaw: 90}
	var first geom.BlockPos
	check := func(r *rig, when string) {
		t.Helper()
		nether := r.lands[1].level
		if now, turned := (realm{r.Game}).Spawn(nether); now != at || turned != look || !(realm{r.Game}).About(nether).Begun {
			t.Errorf("%s the spawn is at %v, %v", when, now, turned)
		}
		if now, _ := (realm{r.Game}).Spawn(r.main().level); now != first {
			t.Errorf("%s the spawn of the first world is at %v, not at %v", when, now, first)
		}
	}
	r.do(func() {
		first, _ = realm{r.Game}.Spawn(r.main().level)
		nether := r.lands[1].level
		before, _ := realm{r.Game}.Spawn(nether)
		for range 2 {
			spawns{r.Game}.SetWorldSpawn(nether, at, look)
			check(r, "after that")
		}
		if len(*moves) != 1 || placeOf((*moves)[0].Was) != before {
			t.Errorf("the plugins have heard %+v", *moves)
		}
	})
	r.stop(server.ExitOK)
	r = start(t, d, nil)
	r.do(func() { check(r, "after a restart") })
}

// On Paper 1.21.11 and 26.4.1 the Nether and the End have spawns of their own and not that of the first world.
func TestNetherHasASpawnOfItsOwn(t *testing.T) {
	d := newDisk(testData())
	land := func(o *Options) { o.Terrain = &settler{guide{bedrock: stateOf(d.data, "minecraft:stone")}} }
	r := start(t, d, land)
	where := func() (at geom.BlockPos) {
		r.do(func() {
			nether := r.lands[1].level
			at, _ = realm{r.Game}.Spawn(nether)
			if at.Chunk() != (geom.ChunkPos{X: 40, Z: -3}) || !(realm{r.Game}).About(nether).Begun {
				t.Errorf("the spawn is at %v", at)
			}
		})
		return at
	}
	found := where()
	r.stop(server.ExitOK)
	r = start(t, d, land)
	r.do(func() {
		if r.lands[1].begins == nil {
			t.Error("nobody has kept the spawn")
		}
	})
	if at := where(); at != found {
		t.Errorf("after a restart the spawn is at %v, before at %v", at, found)
	}
}

// slowAtlas notes every file and takes its time for each.
type slowAtlas struct {
	*atlas
	mu    sync.Mutex
	pace  time.Duration
	order []string
}

func (a *slowAtlas) note(what string, d *world.Dimension) {
	a.mu.Lock()
	a.order = append(a.order, what+" "+strings.TrimPrefix(string(d.Key), "minecraft:"))
	pace := a.pace
	a.mu.Unlock()
	time.Sleep(pace)
}

// begin forgets the order and returns the old one.
func (a *slowAtlas) begin(pace time.Duration) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	order := a.order
	a.order, a.pace = nil, pace
	return order
}

func (a *slowAtlas) PutSaved(d *world.Dimension, name key.Key, c *nbt.Compound) error {
	a.note("data", d)
	return a.atlas.PutSaved(d, name, c)
}

func (a *slowAtlas) FinishWorld(d *world.Dimension) error {
	a.note("finish", d)
	return a.atlas.FinishWorld(d)
}

func (a *slowAtlas) DropWorld(d *world.Dimension) error {
	a.note("drop", d)
	return a.atlas.DropWorld(d)
}

// TestTheTickWaitsForOneWorldOnly has a single worker in the background, as small servers do.
func TestTheTickWaitsForOneWorldOnly(t *testing.T) {
	d := newDisk(testData())
	a := &slowAtlas{atlas: &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}}
	jobs := work.NewBackground(1, func(p *work.Panic) { t.Errorf("a job failed: %v", p) })
	t.Cleanup(jobs.Close)
	r := start(t, d, func(o *Options) { o.Levels, o.Background, o.Workers, o.SaveEvery = a, jobs, 1, 0 })
	settled := func() {
		t.Helper()
		done := make(chan error, 1)
		r.do(func() { r.levels.saveLater(func(err error) { done <- err }) })
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	l := r.create(arena(stoneFloor))
	settled()
	if order := a.begin(0); !slices.Contains(order, "finish arena") {
		t.Errorf("nobody has finished the new world: %q", order)
	}

	radius := func(n int32) {
		for _, place := range r.lands {
			place.rules[r.data.ID(ruleRegistry, "minecraft:respawn_radius")] = n
			place.border.Size = float64(100 * n)
		}
	}
	r.do(func() {
		radius(3)
		if err := (realm{r.Game}).Unload(l, true); err != nil {
			t.Error(err)
		}
	})
	order := a.begin(0)
	if i := slices.Index(order, "data arena"); i < 0 || order[len(order)-1] != "drop arena" || slices.ContainsFunc(order, func(s string) bool { return !strings.HasSuffix(s, " arena") }) {
		t.Errorf("closing the arena has written %q", order)
	}

	l = r.create(arena(stoneFloor))
	settled()
	saved := make(chan error, 1)
	r.do(func() {
		radius(4)
		a.begin(100 * time.Millisecond) // for each of six files and more
		r.levels.saveLater(func(err error) { saved <- err })
	})
	r.until("the save has begun", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.order) > 0
	})
	r.do(func() {
		if err := (realm{r.Game}).Unload(l, true); err != nil {
			t.Error(err)
		}
	})
	if err := <-saved; err != nil {
		t.Error(err)
	}
	order = a.begin(0)
	if i := slices.Index(order, "drop arena"); i < 0 || i == len(order)-1 || slices.ContainsFunc(order[i+1:], func(s string) bool { return strings.HasSuffix(s, " arena") }) {
		t.Errorf("the arena has waited for the whole save, or was written after its end: %q", order)
	}
	if v, _ := a.Levels.Saved(l.Dim, rulesData); v == nil {
		t.Error("the rules are lost")
	} else if n, _ := v.Int32("minecraft:respawn_radius"); n != 4 {
		t.Errorf("the radius is %d", n)
	}
	if len(a.late) > 0 {
		t.Errorf("written after the end: %q", a.late)
	}
}

func TestWorldsThatCannotBeMade(t *testing.T) {
	r, a := startWithAtlas(t)
	r.do(func() {
		for _, w := range []plugapi.NewWorld{{Key: "minecraft:a", Env: 3}, arena("round"), arena("flat;{"), arena("plugin;round")} {
			if _, err := (realm{r.Game}).Create(w); err == nil {
				t.Errorf("made %+v", w)
			}
		}
		if a.fail = errors.New("disk is full"); true {
			if _, err := (realm{r.Game}).Create(arena("void")); !errors.Is(err, a.fail) {
				t.Errorf("got %v", err)
			}
			a.fail = nil
		}
		if err := (realm{r.Game}).Unload(r.main().level, true); err == nil {
			t.Error("the overworld is gone")
		}
		if len(r.lands) != 2 || len(r.levels.info.Dimensions) != 2 {
			t.Error("a world was left behind")
		}
		// the nether has no spawn here, but it can go like any other world
		if err := (realm{r.Game}).Unload(r.lands[1].level, false); err != nil {
			t.Error(err)
		}
	})
	if n := r.log.count("may not be saved"); n > 0 {
		t.Errorf("log %q", r.log.lines)
	}
}

func TestPortalsOfAddedWorlds(t *testing.T) {
	r, _ := startWithAtlas(t)
	l := r.create(plugapi.NewWorld{Key: "minecraft:embers", Name: "embers", Env: 1, Gen: "normal"})
	r.do(func() {
		if to := r.otherSide(l, true); to != r.main() {
			t.Errorf("a portal in a world like the nether leads to %+v", to)
		}
		if to := r.otherSide(r.main().level, true); to == nil || to.dim.Key != theNether {
			t.Errorf("a portal in the overworld leads to %+v", to)
		}
	})
}

func TestTypesOfWorlds(t *testing.T) {
	for _, c := range []struct {
		env        uint8
		kind, want string
	}{
		{0, "", "minecraft:overworld"}, {0, "normal", "minecraft:overworld"}, {0, "amplified", "minecraft:amplified"}, {0, "large_biomes", "minecraft:large_biomes"},
		{1, "flat", "minecraft:nether"}, {2, "amplified", "minecraft:end"},
	} {
		if g, err := terrain(c.env, c.kind, ""); err != nil {
			t.Error(err)
		} else if _, settings := generatorOf(g); settings != c.want {
			t.Errorf("%d %s: got %s", c.env, c.kind, nbt.Format(g))
		} else if kind := typeOf(g); c.env == 0 && kind != cmp.Or(c.kind, "normal") {
			t.Errorf("%s has become %s", c.kind, kind)
		}
	}
	for dim, want := range map[key.Key]string{overworld: "lobby", theNether: "lobby_nether", theEnd: "lobby_the_end", "mod:deep/caves": "lobby_mod_deep/caves"} {
		if got := WorldName("lobby", dim); got != want {
			t.Errorf("%s is called %s", dim, got)
		}
	}
}

// TestFlatLandOfADatapack: plugins only hear that a world is flat when its owner or a plugin has made it so.
func TestFlatLandOfADatapack(t *testing.T) {
	r, _ := startWithAtlas(t)
	l := r.create(arena(stoneFloor))
	r.do(func() {
		if kind := (realm{r.Game}).About(l).Type; kind != "flat" {
			t.Errorf("the arena of a plugin is %s", kind)
		}
		r.land(l).kind = "kept:hall"
		if kind := (realm{r.Game}).About(l).Type; kind != "normal" {
			t.Errorf("the hall of a datapack is %s", kind)
		}
	})
}

func TestGeneratorsThatTheSettingsName(t *testing.T) {
	d, under := newDisk(testData()), ""
	stone := stateOf(d.data, "minecraft:stone")
	h := &host{under: &under}
	h.On(event.KindChunkGenerate, func(e event.Event) {
		e.(*event.ChunkGenerate).Sections = [][]byte{{byte(stone), byte(stone >> 8)}}
	})
	saved := hear[event.WorldSave](h, nil)
	r := startWithHost(t, d, h, func(o *Options) {
		world := o.World
		o.World = func(k key.Key, name string) World {
			w := world(k, name)
			if k == overworld {
				w.Generator = "Plots:big"
			}
			return w
		}
	})
	r.join("Alice")
	r.do(func() {
		if want := []string{"Plots:big for " + r.main().name}; !slices.Equal(h.lines, want) {
			t.Errorf("the plugins were asked for %q", h.lines)
		}
		if y := r.levels.info.Spawn.Y; y != 16 {
			t.Errorf("the spawn is at height %d", y)
		}
		if _, err := h.core.WorldCreate(plugapi.NewWorld{Key: "minecraft:a", Name: "a", Gen: "plugin"}); !errors.Is(err, errNoStore) {
			t.Errorf("a world without a place for it: %v", err)
		}
		for _, flush := range []bool{false, true} {
			if err := h.core.WorldSave(0, flush); err != nil {
				t.Error(err)
			}
		}
		if len(*saved) != 2 || d.saved(rulesData) == nil || d.chunks.Saves.Load() == 0 {
			t.Errorf("%d events, %d chunks saved", len(*saved), d.chunks.Saves.Load())
		}
		h.lines, h.under = nil, nil
		_, open, _ := r.Parts()
		if open.Announce(); len(h.lines) != 1 || r.log.count("no plugin has the generator Plots:big") != 1 {
			t.Errorf("new plugins were asked for %q", h.lines)
		}
	})
}

// TestBiomeProvidersThatTheSettingsName reach the plugins for every world that no plugin has made completely.
func TestBiomeProvidersThatTheSettingsName(t *testing.T) {
	named := func(o *Options) {
		world := o.World
		o.World = func(k key.Key, name string) World {
			w := world(k, name)
			w.BiomeProvider = "Plots:dry"
			return w
		}
	}
	d, under := newDisk(testData()), ""
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{under: &under}
	r := startWithHost(t, d, h, func(o *Options) {
		o.Levels = worlds
		named(o)
	})
	r.do(func() {
		for kind, want := range map[string][2]any{stoneFloor: {"Plots:dry", int8(1)}, "plugin": {"", int8(0)}} {
			order := arena(kind)
			made, err := h.core.WorldCreate(order)
			if err != nil {
				t.Fatal(err)
			}
			provider, err := h.core.WorldGet(made.W, "biomeProvider")
			natural, err2 := h.core.WorldGet(made.W, "natural")
			if got := [2]any{provider, natural}; got != want || errors.Join(err, err2) != nil {
				t.Errorf("a world of %s has %v, %v", kind, got, errors.Join(err, err2))
			}
			if _, err := h.core.WorldUnload(made.W, false); err != nil {
				t.Fatal(err)
			}
		}
	})
	r.stop(server.ExitOK)
	r = start(t, newDisk(d.data), named)
	if n := r.log.count("keeps its usual biomes, because its biome provider Plots:dry is a plugin"); n == 0 {
		t.Errorf("without plugins: %q", r.log.lines)
	}
}

// TestGeneratorsChooseTheSpawnOnce: a plugin that makes the chunks says where players begin, but only in a new world.
func TestGeneratorsChooseTheSpawnOnce(t *testing.T) {
	d, under, asked := newDisk(testData()), "", 0
	stone := stateOf(d.data, "minecraft:stone")
	h := &host{under: &under}
	h.On(event.KindChunkGenerate, func(e event.Event) {
		e.(*event.ChunkGenerate).Sections = [][]byte{{byte(stone), byte(stone >> 8)}}
	})
	h.added = func(name string) { // does what the plugin host does
		if strings.HasSuffix(name, "_nether") {
			return
		}
		begun, err := h.core.WorldGet(0, "begun")
		if err != nil {
			t.Error(err)
		}
		if begun == int8(0) {
			asked++
			if err := h.core.WorldSet(0, "spawn", nbt.NewCompound().Put("pos", []int32{20, 40, 20})); err != nil {
				t.Error(err)
			}
		}
	}
	begin := func() *rig {
		return startWithHost(t, d, h, func(o *Options) {
			world := o.World
			o.World = func(k key.Key, name string) World {
				w := world(k, name)
				if k == overworld {
					w.Generator = "Plots:big"
				}
				return w
			}
		})
	}
	spawn := func(r *rig, when string, want geom.BlockPos) {
		t.Helper()
		r.do(func() {
			if at := r.levels.info.Spawn; at != want {
				t.Errorf("%s the spawn is at %v, want %v", when, at, want)
			}
		})
	}
	r, chosen := begin(), geom.BlockPos{X: 5, Y: 30, Z: 6}
	spawn(r, "in the beginning", geom.BlockPos{X: 20, Y: 40, Z: 20})
	r.must("setworldspawn 5 30 6")
	r.do(func() {
		_, open, _ := r.Parts()
		open.Announce()
	})
	spawn(r, "with new plugins", chosen)
	r.stop(server.ExitOK)
	spawn(begin(), "after a restart", chosen)
	if asked != 1 {
		t.Errorf("the generator has chosen the spawn %d times", asked)
	}
}

// TestWorldsLeaveNothingBehind makes and unloads the same worlds again and again, with chunks, bodies and tickets in them.
func TestWorldsLeaveNothingBehind(t *testing.T) {
	r, _ := startWithAtlas(t)
	r.must("tick rate 1000")
	round := func() {
		t.Helper()
		l := r.create(arena(stoneFloor))
		r.do(func() {
			if _, err := r.chunks.Load(context.Background(), l, geom.ChunkPos{}, true); err != nil {
				t.Fatal(err)
			}
			r.chunks.Ticket(l, geom.ChunkPos{X: 2}, 2, 1)
			r.portals.known = map[int16][]geom.BlockPos{l.Index: {{}}}
			if err := (realm{r.Game}).Unload(l, true); err != nil {
				t.Fatal(err)
			}
		})
		r.until("the end of the world", func() (gone bool) {
			r.do(func() { gone = r.lands[l.Index] == nil })
			return gone
		})
	}
	heap := func() int64 {
		var from uint64
		r.do(func() { from = r.now })
		r.until("chunks would have been unloaded", func() (late bool) {
			r.do(func() { late = r.now > from+300 })
			return late
		})
		r.do(func() {
			if err := r.levels.write(r.levels.take()); err != nil {
				t.Error(err)
			}
		})
		var m runtime.MemStats
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	for range 30 {
		round()
	}
	const rounds = 100
	before := heap()
	for range rounds {
		round()
	}
	if grown := (heap() - before) / rounds; grown > 1000 {
		t.Errorf("every world leaves %d bytes behind", grown)
	}
	r.do(func() {
		if len(r.levels.dropped)+len(r.levels.states)+len(r.portals.known) > 0 {
			t.Errorf("%d dropped, %d states and %d portals are remembered", len(r.levels.dropped), len(r.levels.states), len(r.portals.known))
		}
	})
}

// TestBlocksOfAWorldThatIsGone asks for a world that somebody still remembers, as open windows do.
func TestBlocksOfAWorldThatIsGone(t *testing.T) {
	r, _ := startWithAtlas(t)
	l := r.create(arena(stoneFloor))
	r.do(func() {
		if err := (realm{r.Game}).Unload(l, true); err != nil {
			t.Fatal(err)
		}
	})
	r.until("the end of the world", func() (gone bool) {
		r.do(func() { gone = r.lands[l.Index] == nil })
		return gone
	})
	r.do(func() {
		at := geom.BlockPos{Y: 5}
		if n := r.blocks.EnchantingPower(l, at); n != 0 {
			t.Errorf("%d shelves", n)
		}
		r.blocks.AnvilUsed(l, at, nil)
		r.blocks.Closed(l, at)
		r.blocks.Occupy(blocks.Place{Level: l, Pos: at}, false)
		if r.blocks.Set(l, at, 1, true) || r.blocks.EntityData(l, at) != nil || len(r.blocks.Inventories(l, at, true)) > 0 {
			t.Error("there are still blocks")
		}
	})
}

// TestAWorldWithinAWorld has a plugin that answers a new world with another one.
func TestAWorldWithinAWorld(t *testing.T) {
	d := newDisk(testData())
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{"minecraft:the_nether": true}}
	h := &host{}
	r := startWithHost(t, d, h, func(o *Options) {
		o.Levels, o.Closed = a, map[key.Key]bool{"minecraft:the_nether": true}
	})
	if a.open["minecraft:the_nether"] {
		t.Error("a dimension that is switched off is still open")
	}
	h.added = func(name string) {
		if name == "Arena" {
			if _, err := h.core.WorldCreate(plugapi.NewWorld{Key: "minecraft:the_nether", Name: "world_nether", Env: 1, Gen: "normal"}); err != nil {
				t.Error(err)
			}
		}
	}
	r.do(func() {
		made, err := h.core.WorldCreate(plugapi.NewWorld{Key: "minecraft:arena", Name: "Arena", Gen: stoneFloor})
		if err != nil || made.Name != "Arena" || made.W != 1 {
			t.Fatalf("got %+v, %v", made, err)
		}
		if list, _ := h.core.ServerWorlds(); len(list) != 3 || list[2].Name != "world_nether" || list[2].Env != 1 {
			t.Errorf("worlds are %+v", list)
		}
	})
}

// TestAWorldWhileAnotherIsMade has a plugin that makes a world when it is asked for the generator of another one.
func TestAWorldWhileAnotherIsMade(t *testing.T) {
	d, under := newDisk(testData()), ""
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{under: &under}
	r := startWithHost(t, d, h, func(o *Options) {
		world := o.World
		o.Levels, o.World = worlds, func(k key.Key, name string) World {
			w := world(k, name)
			if name == "Arena" {
				w.Generator = "Plots"
			}
			return w
		}
	})
	lobby := plugapi.NewWorld{Key: "minecraft:lobby", Name: "Lobby", Seed: 9, Gen: stoneFloor}
	h.asked = func(about string) {
		if about == "the generator of Arena" {
			if _, err := h.core.WorldCreate(lobby); err != nil {
				t.Error(err)
			}
		}
	}
	r.do(func() {
		if _, err := h.core.WorldCreate(arena(stoneFloor)); err != nil {
			t.Fatal(err)
		}
		list, err := h.core.ServerWorlds()
		if err != nil || len(list) != 4 {
			t.Fatalf("worlds are %+v, %v", list, err)
		}
		for i, l := range r.lands {
			if l.level == nil || int(l.level.Index) != i || l.level.Dim != l.dim || list[i].Name != l.name || list[i].Seed != l.seed {
				t.Errorf("the world %d is %s, plugins see %+v", i, l.name, list[i])
			}
		}
		if l := r.lands[3]; l.name != "Arena" || !l.byPlugin || r.lands[2].byPlugin {
			t.Errorf("the plugin does not make the chunks of %s", l.name)
		}
	})
}

// TestTheStoreHearsWhoMakesTheLand, because no other server can go on with chunks that a plugin changes afterwards.
func TestTheStoreHearsWhoMakesTheLand(t *testing.T) {
	d := newDisk(testData())
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = a })
	r.do(func() {
		for i, gen := range []string{stoneFloor, "plugin", "plugin;" + stoneFloor} {
			name := fmt.Sprint("arena", i)
			if _, err := h.core.WorldCreate(plugapi.NewWorld{Key: "minecraft:" + name, Name: name, Gen: gen}); err != nil {
				t.Fatal(err)
			}
			if a.order.Name != name || a.order.ByPlugin != (i > 0) {
				t.Errorf("for %q the store hears %+v", gen, a.order)
			}
		}
	})
}

func TestABrokenSaveDoesNotBlockTheLastOne(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.SaveEvery = 0 })
	r.do(func() {
		broken := r.levels.take()
		what := nbt.NewList(nbt.String)
		what.Items = append(what.Items, struct{}{})
		broken.add(r.main().dim, rulesData, nbt.NewCompound().Put("what", what))
		func() {
			defer func() {
				if recover() == nil {
					t.Error("nothing is broken")
				}
			}()
			_ = r.levels.write(broken)
		}()
		done := make(chan error, 1)
		last := r.levels.take()
		go func() { done <- r.levels.write(last) }()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("the last save waits for ever")
		}
	})
}

// TestHomeInAWorldThatIsGone has somebody who dies and has a bed in a world that a plugin has closed.
func TestHomeInAWorldThatIsGone(t *testing.T) {
	r, _ := startWithAtlas(t)
	a := r.join("Alice")
	who := a.person()
	l := r.create(arena(stoneFloor))
	r.do(func() {
		r.entities.SetHome(who.body, &entities.Home{Spot: entities.Spot{Dim: l.Dim.Key, Pos: geom.BlockPos{X: 3, Y: 10, Z: 3}}, Forced: true}, entities.HomeByCommand)
		if err := (realm{r.Game}).Unload(l, true); err != nil {
			t.Fatal(err)
		}
	})
	r.until("the end of the world", func() (gone bool) { r.do(func() { gone = r.lands[l.Index] == nil }); return gone })
	r.do(func() { r.entities.Kill(who.body.Entity) })
	a.push(in.Respawn{})
	r.until("Alice to come back", func() (lives bool) {
		r.do(func() {
			lives = !who.body.Dead() && who.body.Removed == entity.Alive && r.entities.Level(who.body.Entity) == r.main().level
		})
		return lives
	})
}

// TestWorldsThatCloseWhileSomebodyArrives has a plugin that closes a world when it hears that somebody goes there.
func TestWorldsThatCloseWhileSomebodyArrives(t *testing.T) {
	d := newDisk(testData())
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	a := r.join("Alice")
	who := a.person()
	var there *tick.Level
	closes := func(event.Event) {
		if l := there; l != nil {
			there = nil
			if ok, err := h.core.WorldUnload(int32(l.Index), false); !ok || err != nil {
				t.Errorf("the world stays: %v, %v", ok, err)
			}
		}
	}
	for _, kind := range []event.Kind{event.KindPlayerTeleport, event.KindEntityPortal, event.KindEntityLeaves, event.KindPlayerRespawn} {
		h.On(kind, closes)
	}
	opens := func() {
		l := r.create(arena(stoneFloor))
		r.do(func() { there = l })
	}
	settles := func(what string) {
		t.Helper()
		a.wait(8)
		r.do(func() {
			if l := r.entities.Level(who.body.Entity); l != r.main().level || who.session.Level() != l || who.body.Removed != entity.Alive || who.body.Dead() {
				t.Errorf("%s: Alice is in %s", what, who.body.Dim)
			}
		})
	}

	opens()
	r.do(func() {
		if ok, err := h.core.EntityTeleport(int32(who.body.ID), plugapi.Loc{W: int32(there.Index), Y: 11}, "PLUGIN", 0); ok || err != nil {
			t.Errorf("Alice goes to a world that is closed: %v", err)
		}
	})
	settles("after a teleport")

	cow := r.put("minecraft:cow", geom.Vec3{X: 8, Y: 4, Z: 8})
	opens()
	r.do(func() {
		if ok, _ := h.core.EntityTeleport(int32(cow.ID), plugapi.Loc{W: int32(there.Index), Y: 11}, "PLUGIN", 0); ok || cow.Removed != entity.Alive {
			t.Error("a cow goes to a world that is closed")
		}
	})
	settles("after a cow")

	opens()
	r.do(func() { // the way of somebody who dies, whom the plugin hears of when the old body goes
		who.body.Home = &entities.Home{Spot: entities.Spot{Dim: there.Dim.Key, Pos: geom.BlockPos{X: 3, Y: 10, Z: 3}}, Forced: true}
		r.entities.Kill(who.body.Entity)
	})
	a.push(in.Respawn{})
	r.until("Alice to come back", func() (lives bool) { r.do(func() { lives = !who.body.Dead() }); return lives })
	settles("after its death")
}

// TestWorldsThatCloseOnTheWay has a plugin that closes a world when it hears that somebody has left for it.
func TestWorldsThatCloseOnTheWay(t *testing.T) {
	d := newDisk(testData())
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	a := r.join("Alice")
	who := a.person()
	cow := r.put("minecraft:cow", geom.Vec3{X: 8, Y: 4, Z: 8})
	var there *tick.Level
	heard, back := 0, 0
	h.On(event.KindEntityEnters, func(e event.Event) {
		if x := e.(*event.EntityEnters); x.Info.ID == int32(cow.ID) && x.W == int32(r.main().level.Index) {
			back++
		}
	})
	h.On(event.KindEntityLeaves, func(e event.Event) {
		if heard++; heard > 1 {
			return // the plugin sends Alice elsewhere itself
		}
		if e.(*event.EntityLeaves).ID == int32(who.body.ID) {
			if ok, err := h.core.EntityTeleport(int32(who.body.ID), plugapi.Loc{X: 3, Y: 5, Z: 3}, "PLUGIN", 0); !ok || err != nil {
				t.Errorf("Alice does not go home: %v, %v", ok, err)
			}
		}
		if ok, err := h.core.WorldUnload(int32(there.Index), false); !ok || err != nil {
			t.Errorf("the world stays: %v, %v", ok, err)
		}
	})
	h.On(event.KindPlayerChangedWorld, func(event.Event) {
		if l := r.entities.Level(who.body.Entity); l != r.main().level {
			t.Errorf("Alice comes to %s", l.Dim.Key)
		}
	})
	for _, e := range []*entity.Entity{cow, who.body.Entity} {
		l := r.create(arena(stoneFloor))
		r.do(func() {
			there, heard = l, 0
			ok, err := h.core.EntityTeleport(int32(e.ID), plugapi.Loc{W: int32(l.Index), Y: 11}, "PLUGIN", 0)
			if e == cow && (ok || back != 1) {
				t.Errorf("the cow goes: %v, and plugins hear %d times that it is back", ok, back)
			}
			if err != nil || heard == 0 || e.Removed != entity.Alive || r.entities.Level(e) != r.main().level || r.main().level.Ents.ByID(e.ID) != e {
				t.Errorf("entity %d is in %s after %d events: %v", e.ID, e.Dim, heard, err)
			}
			if n := l.Ents.(*entity.Index).Len(); n != 0 {
				t.Errorf("%d came into a world that is closed", n)
			}
		})
	}
	a.wait(8)
	r.do(func() {
		if who.session.Gone() || who.session.Level() != r.main().level {
			t.Error("Alice is not at home later")
		}
	})
}

// TestNobodyLivesInAClosedWorld has a plugin that puts somebody into a world while that closes.
func TestNobodyLivesInAClosedWorld(t *testing.T) {
	d := newDisk(testData())
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	l := r.create(arena(stoneFloor))
	cow, spawned := int32(r.disk.data.ID("minecraft:entity_type", "minecraft:cow")), 0
	at := plugapi.Loc{W: int32(l.Index), X: 8, Y: 11, Z: 8}
	h.On(event.KindEntityLeaves, func(event.Event) {
		if spawned++; spawned == 1 {
			if _, err := h.core.WorldSpawn(at, cow, nil, "CUSTOM"); err != nil {
				t.Error(err)
			}
		}
	})
	r.do(func() {
		if _, err := h.core.WorldSpawn(at, cow, nil, "CUSTOM"); err != nil {
			t.Fatal(err)
		}
		if ok, err := h.core.WorldUnload(int32(l.Index), false); !ok || err != nil {
			t.Fatalf("the world stays: %v, %v", ok, err)
		}
		if n := l.Ents.(*entity.Index).Len(); n != 0 || spawned < 2 {
			t.Errorf("%d beings live on, %d have left", n, spawned)
		}
	})
}

// TestNobodyLeavesAWorldThatIsSaved has a plugin that sends everybody home when it hears that somebody goes with a world. All are in the files
// of that world by then.
func TestNobodyLeavesAWorldThatIsSaved(t *testing.T) {
	d := newDisk(testData())
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	l := r.create(arena(stoneFloor))
	cow := r.disk.data.ID("minecraft:entity_type", "minecraft:cow")
	var cows []int32
	heard := 0
	h.On(event.KindEntityLeaves, func(event.Event) {
		heard++
		for _, id := range cows {
			if ok, _ := h.core.EntityTeleport(id, plugapi.Loc{X: 8, Y: 5, Z: 8}, "PLUGIN", 0); ok {
				t.Error("a cow is in the files and goes home")
			}
		}
	})
	r.do(func() {
		for x := range 3 {
			id, err := h.core.WorldSpawn(plugapi.Loc{W: int32(l.Index), X: float64(x)*20 + 8, Y: 11, Z: 8}, int32(cow), nil, "CUSTOM")
			if err != nil {
				t.Fatal(err)
			}
			cows = append(cows, id)
		}
		if ok, err := h.core.WorldUnload(int32(l.Index), true); !ok || err != nil {
			t.Fatalf("the world stays: %v, %v", ok, err)
		}
		if n := r.main().level.Ents.(*entity.Index).Count(cow); n != 0 || heard != 3 {
			t.Errorf("%d cows are at home, %d have left", n, heard)
		}
	})
}

// TestTheLandStaysUntilAllHaveLeft has a plugin that looks around in a world whenever it hears that somebody goes with it.
func TestTheLandStaysUntilAllHaveLeft(t *testing.T) {
	d := newDisk(testData())
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	var w int32
	heard := 0
	h.On(event.KindEntityLeaves, func(event.Event) {
		heard++
		for x := range int32(3) {
			if s, err := h.core.BlockGet(w, geom.BlockPos{X: x*48 + 8, Y: 5, Z: 8}); err != nil || s != stateOf(d.data, "minecraft:stone") {
				t.Errorf("when %d have left, the ground below number %d is %d, %v", heard, x, s, err)
			}
		}
		if _, err := h.core.BlockGet(w, geom.BlockPos{X: 4000, Y: 5, Z: 8}); !errors.Is(err, plugapi.ErrGone) {
			t.Errorf("when %d have left, land that was never there: %v", heard, err)
		}
	})
	for _, save := range []bool{false, true} {
		w, heard = int32(r.create(arena(stoneFloor)).Index), 0
		r.do(func() {
			for x := range 3 {
				if _, err := h.core.WorldSpawn(plugapi.Loc{W: w, X: float64(x)*48 + 8, Y: 11, Z: 8}, int32(d.data.ID("minecraft:entity_type", "minecraft:cow")), nil, "CUSTOM"); err != nil {
					t.Fatal(err)
				}
			}
			if ok, err := h.core.WorldUnload(w, save); !ok || err != nil || heard != 3 {
				t.Errorf("unloaded %v, %v after %d have left", ok, err, heard)
			}
		})
	}
}

// TestAWorldStaysWhileSomebodyComes has a plugin that closes a world when it hears that somebody comes into it with a chunk.
func TestAWorldStaysWhileSomebodyComes(t *testing.T) {
	d := newDisk(testData())
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	l := r.create(arena(stoneFloor))
	w, cow := int32(l.Index), int32(r.disk.data.ID("minecraft:entity_type", "minecraft:cow"))
	d.chunks.mu.Lock()
	d.chunks.home = l.Dim.Key
	d.chunks.mu.Unlock()
	loaded := func() (yes bool) { r.do(func() { yes, _ = h.core.WorldLoaded(w, 20, 20) }); return yes }
	r.do(func() {
		for range 2 {
			if _, err := h.core.WorldSpawn(plugapi.Loc{W: w, X: 20*16 + 8, Y: 11, Z: 20*16 + 8}, cow, nil, "CUSTOM"); err != nil {
				t.Fatal(err)
			}
		}
		_, _ = h.core.WorldChunk(w, 20, 20, false)
	})
	r.until("the chunk to go", func() bool { return !loaded() })
	came := 0
	h.On(event.KindEntityEnters, func(event.Event) {
		came++
		if ok, _ := h.core.WorldUnload(w, false); ok {
			t.Error("the world is closed while its beings come")
		}
	})
	r.do(func() {
		if ok, err := h.core.WorldChunk(w, 20, 20, true); !ok || err != nil || came != 2 {
			t.Errorf("the chunk: %v, %v, and %d came", ok, err, came)
		}
		if ok, err := h.core.WorldUnload(w, false); !ok || err != nil {
			t.Errorf("the world stays later: %v, %v", ok, err)
		}
	})
}

// TestWorldsThatAThreadClosesMeanwhile: whoever opens or closes a world waits for the disk, and the threads of plugins go on until then.
func TestWorldsThatAThreadClosesMeanwhile(t *testing.T) {
	d := newDisk(testData())
	worlds := &slowAtlas{atlas: &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	find := func() *land {
		for l := range r.all() {
			if l.name == "Arena" && l.level != nil {
				return l
			}
		}
		return nil
	}
	count := func(what string) (n int) {
		for _, line := range worlds.begin(0) {
			if line == what {
				n++
			}
		}
		return n
	}
	r.do(func() {
		if _, err := h.core.WorldCreate(arena(stoneFloor)); err != nil {
			t.Fatal(err)
		}
	})
	r.until("its files", func() bool { return count("finish arena") > 0 })
	r.do(func() {
		w := int32(find().level.Index)
		r.server.Engine().Reenter(func() { _, _ = h.core.WorldUnload(w, true) })
		if _, err := h.core.WorldUnload(w, true); err != nil || find() != nil {
			t.Errorf("the world stays: %v", err)
		}
	})
	r.do(func() {
		if n := count("drop arena"); n != 1 {
			t.Errorf("its files were given free %d times", n)
		}
		closes := false
		var thread func()
		thread = func() {
			if l := find(); l != nil {
				closes, _ = h.core.WorldUnload(int32(l.level.Index), true)
			} else {
				r.server.Engine().Reenter(thread)
			}
		}
		r.server.Engine().Reenter(thread)
		if info, err := h.core.WorldCreate(arena(stoneFloor)); !closes || err == nil || find() != nil {
			t.Errorf("closed %v, but the plugin gets %+v, %v", closes, info, err)
		}
	})
	r.stop(server.ExitOK)
	if n := count("finish arena"); n != 0 {
		t.Error("the files of a world are finished that is gone")
	}
}

// TestNobodyIsHeldByWhatIsFarAway has a plugin that lets a player ride and sends it elsewhere when the player is just about to go.
func TestNobodyIsHeldByWhatIsFarAway(t *testing.T) {
	d := newDisk(testData())
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	a := r.join("Alice")
	who := a.person()
	cow := r.put("minecraft:cow", geom.Vec3{X: 8, Y: 4, Z: 8})
	there := plugapi.Loc{W: int32(r.create(arena(stoneFloor)).Index), X: 8, Y: 11, Z: 8}
	first := true
	h.On(event.KindEntityLeaves, func(e event.Event) {
		if e.(*event.EntityLeaves).ID != int32(who.body.ID) || !first {
			return
		}
		first = false
		if ok, err := h.core.EntityRide(int32(cow.ID), int32(who.body.ID), true); !ok || err != nil {
			t.Errorf("Alice rides: %v, %v", ok, err)
		}
		if ok, err := h.core.EntityTeleport(int32(who.body.ID), there, "PLUGIN", 0); !ok || err != nil {
			t.Errorf("Alice goes: %v, %v", ok, err)
		}
	})
	r.do(func() {
		if _, err := h.core.EntityTeleport(int32(who.body.ID), there, "PLUGIN", 0); err != nil {
			t.Error(err)
		}
		if first || who.body.Vehicle != 0 || len(cow.Riders) != 0 {
			t.Errorf("the cow carries %v, Alice rides %d", cow.Riders, who.body.Vehicle)
		}
	})
}

// TestPluginsSendPlayersAwayAtAnyTime has a plugin that gets in the way of every event about a player who changes the world or comes back to life,
// first of one of them and then of any number.
func TestPluginsSendPlayersAwayAtAnyTime(t *testing.T) {
	d := newDisk(testData())
	d.haste = 20
	worlds := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	h := &host{own: "greet"}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = worlds })
	r.neverSleeps()
	a := r.join("Alice")
	who := a.person()
	one := plugapi.Loc{W: int32(r.create(arena(stoneFloor)).Index), X: 8, Y: 11, Z: 8}
	other := plugapi.Loc{W: int32(r.create(plugapi.NewWorld{Key: "minecraft:other", Name: "Other", Gen: stoneFloor}).Index), X: 8, Y: 11, Z: 8}
	home := plugapi.Loc{X: 8, Y: 5, Z: 8}
	goes := func(to plugapi.Loc) { _, _ = h.core.EntityTeleport(int32(who.body.ID), to, "PLUGIN", 0) }
	const anything = 1000
	at, fired, last, which, meddle, depth := -1, 0, "", "", func() {}, 0
	var dice *rand.Rand
	isAbout := func(e event.Event) bool {
		v := reflect.ValueOf(e).Elem()
		for _, name := range [...]string{"ID", "P"} {
			if f := v.FieldByName(name); f.IsValid() && f.Kind() == reflect.Int32 && f.Int() == int64(who.body.ID) {
				return true
			}
		}
		x, ok := e.(*event.EntityEnters)
		return ok && x.Info.ID == int32(who.body.ID)
	}
	for kind := event.Kind(1); kind < 512; kind++ {
		if slices.Contains([]event.Kind{event.KindClientTick, event.KindInsideBlock, event.KindPlayerMove, event.KindTracking, event.KindGameNoise}, kind) {
			continue // in every tick
		}
		h.On(kind, func(e event.Event) {
			if !r.server.Engine().OnTick() || at < 0 || !isAbout(e) { // new land is announced on other goroutines
				return
			}
			name := reflect.TypeOf(e).Elem().Name()
			if name == "PlayerChunk" && last == name {
				return // there are many
			}
			if last = name; at == anything {
				if depth < 4 && dice.IntN(3) == 0 {
					depth++
					which += fmt.Sprint(" ", strings.Repeat(">", depth), name)
					meddle()
					depth--
				}
				return
			}
			if fired == at {
				fired, which = fired+1, name
				meddle()
				return
			}
			fired++
		})
	}
	ways := map[string]func(){
		"kicks it": func() { _ = h.core.PlayerKick(int32(who.body.ID), text.Plain("away")) }, "kills it": func() { r.entities.Kill(who.body.Entity) }, "sends it home": func() { goes(home) },
		"sends it elsewhere": func() { goes(other) }, "sends it there": func() { goes(one) }, "brings it back to life": func() { _ = a.inbox.Push(in.Respawn{}) },
	}
	single := maps.Clone(ways)
	names := slices.Sorted(maps.Keys(single))
	ways["does anything"] = func() {
		way := names[dice.IntN(len(names))]
		which += " " + way
		single[way]()
	}
	for scene, does := range map[string]func(){
		"changes the world": func() { r.do(func() { goes(one) }) },
		"comes back to life": func() {
			r.do(func() { r.entities.Kill(who.body.Entity) })
			_ = a.inbox.Push(in.Respawn{})
		},
	} {
		for way, f := range ways {
			for i := 0; ; i++ {
				where := func() string { return fmt.Sprintf("Alice %s, a plugin %s in event %d %s", scene, way, i, which) }
				r.do(func() {
					goes(home)
					if at, fired, last, which, meddle = i, 0, "", "", f; way == "does anything" {
						at, dice = anything, rand.New(rand.NewPCG(1, uint64(i)))
					}
				})
				does()
				a.wait(4)
				var gone, enough bool
				r.do(func() {
					enough, at = fired <= i, -1
					if way == "does anything" {
						enough = i == 100
					}
					in := 0
					for l := range r.all() {
						if l.level.Ents.ByID(who.body.ID) != nil {
							in++
						}
					}
					if gone = who.session.Gone(); gone != (in == 0) || in > 1 || gone != (r.sessions.ByName("Alice") == nil) {
						t.Errorf("%s: it is in %d worlds, gone %v", where(), in, gone)
					}
					if l := r.entities.Level(who.body.Entity); !gone && l != who.session.Level() {
						t.Errorf("%s: it is in %s, but its client sees %s", where(), l.Dim.Key, who.session.Level().Dim.Key)
					}
				})
				if t.Failed() {
					return
				}
				for range 20 {
					if gone {
						a = r.join("Alice")
						who = a.person()
					}
					r.do(func() { r.respawn(who) })
					if a.wait(2); r.lives(who) {
						break
					}
					r.do(func() { gone = who.session.Gone() }) // a late kick
				}
				if !r.lives(who) {
					t.Fatalf("%s: it stays dead", where())
				}
				if enough {
					break
				}
			}
		}
	}
}

// neverSleeps lets one tick follow the other without a pause, with haste.
func (r *rig) neverSleeps() {
	go func() {
		for ; r.Context().Err() == nil; time.Sleep(time.Millisecond) {
			r.server.Engine().Post(func() {})
		}
	}()
}
