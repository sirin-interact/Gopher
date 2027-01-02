package chunks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// darkRoom is a block of stone with a torch in the middle, in the chunks around 0,0.
func (f *fixture) darkRoom(torchAt geom.BlockPos) {
	for x := torchAt.X - 9; x <= torchAt.X+9; x++ {
		for z := torchAt.Z - 9; z <= torchAt.Z+9; z++ {
			f.put(geom.BlockPos{X: x, Y: torchAt.Y + 2, Z: z}, stone)
		}
	}
	f.put(torchAt, torch)
}

// checkLight compares the light of the saved chunks around the origin with that of a world that is lit from nothing.
func (f *fixture) checkLight(radius int32) {
	f.t.Helper()
	d := &world.Dimension{Key: "minecraft:check", MinY: f.info.Dimensions[0].MinY, Sections: f.info.Dimensions[0].Sections, SkyLight: true}
	must(f.t, d.Bind(f.arena, f.states))
	fresh := world.New(d)
	k := light.NewWorker(f.rules)
	around(at(0, 0), radius, func(p geom.ChunkPos, _ int) {
		im := f.disk.image(f.info.Dimensions[0].Key, p)
		if im == nil || !im.LightValid {
			f.t.Fatalf("chunk %v is saved without light", p)
		}
		c := d.NewColumn(p)
		must(f.t, restore(c, im))
		c.LightValid = false
		k.Fill(c)
		must(f.t, fresh.Add(c))
	})
	var islands light.Islands
	for _, island := range islands.Group(fresh.Changed()) {
		k.Update(fresh, island)
	}
	around(at(0, 0), radius-1, func(p geom.ChunkPos, _ int) {
		im, c := f.disk.image(f.info.Dimensions[0].Key, p), fresh.Column(p)
		for i := range im.Sections() {
			for _, l := range [...]world.Light{world.Sky, world.Glow} {
				if *im.Levels(l, i) != *c.Levels(l, i) {
					f.t.Fatalf("chunk %v section %d: light %d is saved wrong", p, i, l)
				}
			}
		}
	})
	around(at(0, 0), radius, func(p geom.ChunkPos, _ int) { fresh.Remove(p) })
}

func TestShutdownSavesEverythingWithItsLight(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 3, 1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) })
	must(t, f.save())
	n := f.disk.written()
	f.tick()
	must(t, f.save())
	if f.disk.written() != n {
		t.Fatalf("%d unchanged chunks were written", f.disk.written()-n)
	}

	f.darkRoom(geom.BlockPos{X: 0, Y: -58, Z: 0})
	first := make(chan error, 1)
	f.Save(func(err error) { first <- err })
	f.put(geom.BlockPos{X: 1, Y: -58, Z: 0}, stone) // by a plugin that is being disabled
	must(t, <-first)
	must(t, f.save())
	if s := stateIn(f.disk.image("minecraft:overworld", at(0, 0)), 1, -58, 0); s != stone {
		t.Fatalf("the change after the first save is lost, block %d", s)
	}
	f.checkLight(3)
	must(t, f.Close())
}

func TestLightThatCannotBeComputedIsMarked(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 2, 1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 2) })
	must(t, f.save())
	f.tick()
	f.put(geom.BlockPos{X: 20, Y: -50, Z: 0}, torch)
	for i := range f.lights {
		f.lights[i] = new(light.Worker) // panics when it is used
	}
	must(t, f.save())
	if im := f.disk.image("minecraft:overworld", at(1, 0)); im.LightValid || stateIn(im, 20, -50, 0) != torch {
		t.Fatalf("light valid %v", im.LightValid)
	}
	if f.log.count("Some light could not be computed") != 1 {
		t.Fatalf("log %v", f.log.lines)
	}
	if !slices.Contains(f.lights, (*light.Worker)(nil)) {
		t.Error("one that has panicked would go on with other light")
	}
}

func TestBrokenChunkDoesNotStopTheOthers(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 1, -1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 1) })
	f.levels[0].chunks[at(0, 0)].column.Dim = nil
	err := f.save()
	if err == nil || f.disk.written() != 49+8 {
		t.Fatalf("%d chunks written, error %v", f.disk.written(), err)
	}
}

func TestSavingWaitsForTheDiskInsteadOfFillingTheMemory(t *testing.T) {
	f := open(t)
	f.writes.most = 40 * imageExtra
	f.Ticket(f.level(0), at(0, 0), 8, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 8) })
	f.until("unlisted", func() bool { return f.writes.bytes.Load() == 0 })
	n := f.disk.written()
	most := int64(0)
	var mu sync.Mutex
	f.disk.pace(func() time.Duration {
		mu.Lock()
		defer mu.Unlock()
		most = max(most, f.writes.bytes.Load())
		return 100 * time.Microsecond
	})
	must(t, f.save())
	if f.disk.written()-n < 17*17 {
		t.Fatalf("%d chunks written", f.disk.written()-n)
	}
	if most > f.writes.most+16<<10 {
		t.Fatalf("%d bytes waited for the disk", most)
	}
}

func TestEntitiesThatStayAsTheyWereAreNotWrittenAgain(t *testing.T) {
	f := open(t, func(f *fixture) { f.interval = 20 })
	l, here := f.level(0), at(0, 0)
	f.Ticket(l, here, 1, -1)
	f.until("loaded", func() bool { return f.allIn(here, 1) })
	cow := nbt.NewCompound().Put("id", "minecraft:cow")
	f.mobs.Load(l, here, []*nbt.Compound{cow})
	must(t, f.save())
	written := func(what string, want int, mobs int) {
		t.Helper()
		n := f.disk.written()
		must(t, f.save())
		if n = f.disk.written() - n; n != want {
			t.Errorf("%s: %d chunks written, want %d", what, n, want)
		}
		if _, list := f.disk.saved(l.Dim.Key, here); len(list) != mobs {
			t.Errorf("%s: %d entities saved, want %d", what, len(list), mobs)
		}
		f.tick()
	}
	written("nothing has changed", 0, 1)
	f.mobs.Load(l, here, []*nbt.Compound{cow.Copy().Put("Age", int32(1))})
	written("the cow is older", 1, 1)
	f.put(geom.BlockPos{X: 1}, stone)
	written("a block beside the same cow", 1, 1)
	f.levels[0].chunks[here].column.Inhabited++
	written("players were near", 1, 1)
	f.mobs.Unload(l, here)
	written("the cow has gone", 1, 0)
	written("nobody is there", 0, 0)

	f.mobs.Load(l, here, []*nbt.Compound{cow})
	f.disk.set(func() { f.disk.fail = errors.New("disk full") })
	if f.save() == nil {
		t.Fatal("no error")
	}
	f.disk.set(func() { f.disk.fail = nil })
	written("the last attempt has failed", 1, 1)

	f.disk.set(func() { f.disk.bad = map[[2]int32]bool{{0, 0}: true} })
	f.put(geom.BlockPos{X: 17}, stone)
	f.until("the failure", func() bool { return len(f.failing) > 0 })
	f.disk.set(func() { f.disk.bad = nil })
	f.until("the file heals although the cow is the same", func() bool { return len(f.failing) == 0 })
}

// lots counts the images that come together.
type lots struct {
	*disk
	mu   sync.Mutex
	most int
	n    int
}

func (l *lots) Save(ctx context.Context, images []*world.Image) error {
	l.mu.Lock()
	l.n++
	l.most = max(l.most, len(images))
	l.mu.Unlock()
	return l.disk.Save(ctx, images)
}

func TestTheEndNeedsNoWorkersAndFewWrites(t *testing.T) {
	store := &lots{}
	f := open(t, func(f *fixture) { f.workers, store.disk, f.store = 1, f.disk, store })
	f.Ticket(f.level(0), at(16, 16), 14, 0)
	f.until("loaded", func() bool { return f.allIn(at(16, 16), 14) })
	busy, free := make(chan struct{}), make(chan struct{})
	f.jobs.Go(context.Background(), urgent, func(context.Context, func()) { close(busy); <-free })
	<-busy
	result := make(chan error, 1)
	store.n = 0
	f.Save(func(err error) { result <- err })
	select {
	case <-f.writes.below(0):
	case <-time.After(time.Minute):
		t.Fatal("the chunks wait for a worker")
	}
	close(free)
	must(t, <-result)
	if store.most != imagesInRush || store.n > 29*29/imagesInRush+6 {
		t.Errorf("%d writes of at most %d chunks", store.n, store.most)
	}
	if n := f.dirty(); n > 0 {
		t.Errorf("%d chunks are not saved", n)
	}
}

// narrow has room for few images at once, and cannot do anything with one of them.
type narrow struct {
	*disk
	broken *geom.ChunkPos
}

func (n *narrow) Save(ctx context.Context, images []*world.Image) error {
	if n.broken != nil && slices.ContainsFunc(images, func(im *world.Image) bool { return im.Pos == *n.broken }) {
		panic("broken image")
	}
	if len(images) > imagesPerJob {
		return errors.New("disk full")
	}
	return n.disk.Save(ctx, images)
}

func TestTheEndTriesFewAtATimeWhenManyDoNotFit(t *testing.T) {
	store := &narrow{}
	f := open(t, func(f *fixture) { store.disk, f.store = f.disk, store })
	f.Ticket(f.level(0), at(16, 16), 10, 0)
	f.until("loaded", func() bool { return f.allIn(at(16, 16), 10) })
	f.until("unlisted", func() bool { return f.writes.bytes.Load() == 0 })
	must(t, f.save())
	if n := f.dirty(); n > 0 {
		t.Errorf("%d chunks are not saved", n)
	}
	for _, c := range f.levels[0].loaded {
		c.column.Dirty = true
	}
	store.broken = &geom.ChunkPos{X: 16, Z: 16}
	if err := f.save(); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%d chunks are not saved", imagesPerJob)) || !strings.Contains(err.Error(), "broken image") {
		t.Errorf("error %v", err)
	}
	f.collect()
	if n := f.dirty(); n != imagesPerJob {
		t.Errorf("%d chunks are not saved, want %d", n, imagesPerJob)
	}
	store.broken = nil
	must(t, f.save())
}

func TestDiskFailure(t *testing.T) {
	f := open(t)
	l := f.level(0)
	full := errors.New("disk full")
	home := f.Ticket(l, at(0, 0), 2, 1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 2) })
	must(t, f.save())
	f.tick()
	home.Release()
	block := func(i int32) geom.BlockPos { return geom.BlockPos{X: i * 16, Y: 0, Z: 0} }
	f.put(block(0), stone)
	f.put(block(1), dirt)
	f.disk.set(func() { f.disk.fail = full })

	// The last image of chunk 0,0 fails after the chunk has gone.
	f.Unload(l, at(0, 0))
	f.tick()
	f.until("the failure", func() bool { return len(f.failing) > 0 })
	if f.in(at(0, 0)) || len(f.stuck) != 1 {
		t.Fatal("the image is lost")
	}
	if _, err := f.Load(t.Context(), l, at(0, 0), true); !errors.Is(err, ErrStorage) {
		t.Fatalf("got %v for a chunk whose last state is not on disk", err)
	}
	var asked error
	f.SaveAll(false, func(err error) { asked = err })
	f.until("the command", func() bool { return asked != nil })

	// Changed chunks stay, unchanged ones go, and there is no new terrain.
	f.Ticket(l, at(40, 0), 0, -1)
	f.ticks(retryAfter - 20)
	if f.in(at(40, 0)) {
		t.Fatal("new terrain was made")
	}
	f.ticks(5 * retryAfter)
	if !f.in(at(1, 0)) || f.in(at(-1, 0)) {
		t.Fatalf("changed chunk there: %v, unchanged chunk there: %v", f.in(at(1, 0)), f.in(at(-1, 0)))
	}
	if err := f.save(); !errors.Is(err, full) {
		t.Fatalf("got %v", err)
	}
	if n := f.log.count("cannot be saved"); n < 1 || n > 2 {
		t.Fatalf("log %v", f.log.lines)
	}

	f.disk.set(func() { f.disk.fail = nil })
	f.until("it works again", func() bool { return f.log.count("can be saved again") == 1 })
	f.until("everything goes on", func() bool { return f.in(at(40, 0)) && !f.in(at(1, 0)) && f.writes.bytes.Load() == 0 })
	for i, want := range []registry.State{stone, dirt} {
		p := at(int32(i), 0)
		if s := stateIn(f.disk.image(l.Dim.Key, p), int32(i)*16, 0, 0); s != want {
			t.Errorf("chunk %v has block %d", p, s)
		}
	}
	_, err := f.Load(t.Context(), l, at(0, 0), false)
	must(t, err)
	must(t, f.save())
}

func TestAutoSaveIsSpreadOverItsInterval(t *testing.T) {
	const interval = 60
	f := open(t, func(f *fixture) { f.interval = interval })
	f.Ticket(f.level(0), at(0, 0), 5, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 5) })
	f.ticks(2 * interval)
	must(t, f.save())
	f.tick()
	touch := func() {
		around(at(0, 0), 5, func(p geom.ChunkPos, _ int) {
			b := geom.BlockPos{X: p.X * 16, Y: 9, Z: p.Z * 16}
			old, _ := f.level(0).Blocks.Get(b)
			f.put(b, stone+dirt-max(old, stone))
		})
	}
	n := f.disk.written()
	most := 0
	for range 2 * interval {
		before := f.dirty()
		f.tick()
		most = max(most, before-f.dirty())
	}
	if f.disk.written() != n {
		t.Fatal("unchanged chunks were written")
	}
	touch()
	for range 2 * interval {
		before := f.dirty()
		f.tick()
		most = max(most, before-f.dirty())
	}
	if f.dirty() != 0 {
		t.Fatalf("%d chunks are still not saved", f.dirty())
	}
	if most > (121+49+interval-1)/interval {
		t.Fatalf("%d chunks were copied in one tick", most)
	}
	f.SetAutoSave(false)
	touch()
	f.ticks(3 * interval)
	if f.dirty() != 121 || f.AutoSave() {
		t.Fatalf("%d changed chunks after save-off", f.dirty())
	}
}

// TestSavedFilesStayAfterSaveOff lets an owner copy the files while a player builds and walks on.
func TestSavedFilesStayAfterSaveOff(t *testing.T) {
	f := open(t)
	l, here := f.level(0), at(0, 0)
	block := geom.BlockPos{X: 1, Y: 1, Z: 1}
	saved := func() registry.State { return stateIn(f.disk.image(l.Dim.Key, here), 1, 1, 1) }
	visit := func(build registry.State) { // and say what was there
		t.Helper()
		_, err := f.Load(t.Context(), l, here, true)
		must(t, err)
		f.put(block, build)
		f.Unload(l, here)
		f.until("the chunk goes", func() bool { return !f.in(here) && f.writes.bytes.Load() == 0 })
	}
	there := func() registry.State {
		t.Helper()
		_, err := f.Load(t.Context(), l, here, true)
		must(t, err)
		state, _ := l.Blocks.Get(block)
		return state
	}
	visit(stone)
	f.SetAutoSave(false)
	visit(dirt)
	if was, now := saved(), there(); was != stone || now != dirt {
		t.Fatalf("the files have %d and the world has %d", was, now)
	}

	finished := false
	f.SaveAll(true, func(err error) { must(t, err); finished = true })
	f.until("save-all", func() bool { return finished })
	if saved() != dirt {
		t.Error("save-all has left something out")
	}
	visit(torch)
	finished = false
	f.SaveOwn(func(err error) { must(t, err); finished = true }) // when the server pauses
	f.until("the save before a pause", func() bool { return finished })
	if f.ticks(20); saved() != dirt {
		t.Error("the files have changed after save-all")
	}
	must(t, f.WriteLevel(t.Context(), l)) // a plugin asks for it
	if saved() != torch {
		t.Error("a plugin does not find the last state in the files")
	}

	visit(stone)
	full := errors.New("disk full")
	f.disk.set(func() { f.disk.fail = full })
	f.SetAutoSave(true)
	f.until("the failure", func() bool { return f.log.count("do not have everything yet since save-off") == 1 })
	f.disk.set(func() { f.disk.fail = nil })
	if was, now := saved(), there(); was != torch || now != stone {
		t.Errorf("after a failure the files have %d and the world has %d", was, now)
	}
	f.until("the files have everything again", func() bool { return saved() == stone })

	f.SetAutoSave(false)
	visit(dirt)
	must(t, f.save()) // the server stops
	if saved() != dirt {
		t.Error("something is lost at the stop")
	}
}

func TestClosedWorldsKeepWhatWasKeptAside(t *testing.T) {
	for _, save := range []bool{false, true} {
		f := open(t)
		l, here := f.add(t), at(0, 0)
		f.SetSaves(l, false)
		_, err := f.Load(t.Context(), l, here, true)
		must(t, err)
		l.Blocks.Set(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
		f.Unload(l, here)
		f.until("the chunk goes", func() bool { return l.Blocks.Column(here) == nil && f.writes.bytes.Load() == 0 })
		if f.disk.image(lobby, here) != nil {
			t.Error("the files have changed")
		}
		must(t, f.CloseLevel(t.Context(), l, save))
		if im := f.disk.image(lobby, here); im == nil || stateIn(im, 1, 1, 1) != stone {
			t.Errorf("saving %v: a chunk that had left the world before is lost", save)
		}
		if f.Forget(l); f.disk.held[lobby] {
			t.Error("another world of that name cannot save")
		}
	}

	f := open(t)
	l, here := f.add(t), at(0, 0)
	f.SetSaves(l, false)
	_, err := f.Load(t.Context(), l, here, true)
	must(t, err)
	l.Blocks.Set(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
	f.Unload(l, here)
	f.until("the chunk goes", func() bool { return l.Blocks.Column(here) == nil && f.writes.bytes.Load() == 0 })
	f.disk.set(func() { f.disk.fail = errors.New("disk full") })
	must(t, f.CloseLevel(t.Context(), l, false))
	if f.disk.aside[diskKey{lobby, here}] == nil || f.log.count("when somebody opens it again") != 1 {
		t.Error("nobody will find the chunk that did not fit into the files")
	}
}

// TestOthersComeInBetween: on a small machine one worker does everything in the background, and somebody waits for a chunk while hours of
// building go into the files.
func TestOthersComeInBetween(t *testing.T) {
	const much = 400
	f := open(t, func(f *fixture) { f.workers = 1 })
	l := f.level(0)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	im := f.disk.Freeze(l.Blocks.Column(at(0, 0)), nil)
	f.SetAutoSave(false)
	f.disk.set(func() {
		for i := range int32(much) {
			f.disk.aside[diskKey{l.Dim.Key, at(0, 100+i)}] = im
		}
	})
	left := func() (n int) {
		f.disk.set(func() { n = len(f.disk.aside) })
		return n
	}
	f.disk.pace(func() time.Duration { return 2 * time.Millisecond })
	f.SetAutoSave(true)
	f.until("the first one", func() bool { return left() < much })
	_, err = f.Load(t.Context(), l, at(50, 50), true)
	must(t, err)
	if left() == 0 {
		t.Error("the chunk came only after everything else")
	}
	f.disk.pace(nil)
	f.until("the files have everything", func() bool { return left() == 0 })
}

// TestSectionsShrinkAgain builds something in every chunk and removes it while nothing is saved.
func TestSectionsShrinkAgain(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 5, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 5) })
	f.SetAutoSave(false)
	edited := func(state registry.State) func() {
		return func() {
			around(at(0, 0), 5, func(p geom.ChunkPos, _ int) { f.put(geom.BlockPos{X: p.X*16 + 1, Y: 56, Z: p.Z*16 + 1}, state) })
		}
	}
	large := func() (n int) {
		for _, c := range f.levels[0].loaded {
			if c.column.Blocks(int(56-c.column.Dim.MinY)>>4+1).Bits != 0 {
				n++
			}
		}
		return n
	}
	if n := large(); n != 0 {
		t.Fatalf("something is in %d chunks already", n)
	}
	f.tick(edited(stone))
	f.tick(edited(air))
	if n := large(); n < 100 {
		t.Fatalf("only %d chunks need more memory now", n)
	}
	most := 0
	for range 2 * tidyEvery { // whoever takes the place of a chunk that has left may miss a turn
		before := large()
		f.tick()
		most = max(most, before-large())
	}
	if n := large(); n != 0 || most > 1 {
		t.Fatalf("%d chunks still need more memory, and %d had their turn in one tick", n, most)
	}
}

func (f *fixture) dirty() (n int) {
	for _, c := range f.levels[0].loaded {
		if c.column.Dirty {
			n++
		}
	}
	return n
}

func TestSaveAll(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 6, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 6) })
	finished := make(chan error, 2)
	for _, sync := range []bool{false, true} {
		f.SaveAll(sync, func(err error) { finished <- err })
	}
	f.until("both are done", func() bool { return len(finished) == 2 })
	must(t, <-finished)
	must(t, <-finished)
	if f.dirty() != 0 || f.disk.written() < 169+49 || f.disk.syncs != 2 {
		t.Fatalf("%d not saved, %d written, %d syncs", f.dirty(), f.disk.written(), f.disk.syncs)
	}
}

func TestSaveAllWaitsForUnloadedChunks(t *testing.T) {
	f := open(t)
	l := f.level(0)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	must(t, f.save())
	f.tick()
	f.put(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
	f.disk.pace(func() time.Duration { return 30 * time.Millisecond })
	f.Unload(l, at(0, 0))
	finished := false
	f.SaveAll(false, func(err error) {
		must(t, err)
		finished = true
		if stateIn(f.disk.image(l.Dim.Key, at(0, 0)), 1, 1, 1) != stone {
			t.Error("a chunk is not saved")
		}
	})
	f.until("saved", func() bool { return finished })
}

// A failure that waits for the next tick belongs to nobody yet.
func TestSaveAllKnowsFreshFailures(t *testing.T) {
	for name, gone := range map[string]bool{"loaded": false, "unloaded": true} {
		t.Run(name, func(t *testing.T) {
			f := open(t)
			l := f.level(0)
			_, err := f.Load(t.Context(), l, at(0, 0), true)
			must(t, err)
			must(t, f.save())
			f.tick()
			f.put(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
			f.disk.set(func() { f.disk.fail = errors.New("disk full") })
			if gone {
				f.Unload(l, at(0, 0))
				f.tick()
			} else {
				f.Service.save(f.levels[0], f.levels[0].chunks[at(0, 0)])
			}
			for f.writes.bytes.Load() > 0 {
				time.Sleep(50 * time.Microsecond)
			}
			f.disk.set(func() { f.disk.fail = nil })
			finished := false
			f.SaveAll(false, func(err error) {
				finished = true
				if stateIn(f.disk.image(l.Dim.Key, at(0, 0)), 1, 1, 1) != stone && err == nil {
					t.Error("the change is not saved, and nobody says so")
				}
			})
			f.until("an answer", func() bool { return finished })
		})
	}
}

// The regular attempt to write to a file that has failed can come first.
func TestSaveAllWaitsForAttempts(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.Ticket(l, at(0, 0), 1, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 1) })
	must(t, f.save())
	f.tick()
	f.disk.set(func() { f.disk.fail = errors.New("disk full") })
	f.put(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
	f.Service.save(f.levels[0], f.levels[0].chunks[at(0, 0)])
	f.until("the failure", func() bool { return len(f.failing) > 0 && f.writes.bytes.Load() == 0 })
	f.disk.set(func() { f.disk.fail = nil })
	f.disk.pace(func() time.Duration { return 20 * time.Millisecond })
	f.probeAt = f.now
	finished := false
	f.SaveAll(false, func(err error) {
		finished = true
		if stateIn(f.disk.image(l.Dim.Key, at(0, 0)), 1, 1, 1) != stone && err == nil {
			t.Error("the change is not saved, and nobody says so")
		}
	})
	f.until("an answer", func() bool { return finished })
}

// TestSaveAllTriesFilesThatHaveFailed: whoever has made room on the disk does not want to wait for the next attempt.
func TestSaveAllTriesFilesThatHaveFailed(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.Ticket(l, at(0, 0), 1, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 1) })
	must(t, f.save())
	f.tick()
	f.disk.set(func() { f.disk.fail = errors.New("disk full") })
	f.put(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
	f.Service.save(f.levels[0], f.levels[0].chunks[at(0, 0)])
	f.until("the failure", func() bool { return len(f.failing) > 0 && f.writes.bytes.Load() == 0 })
	ask := func() (said error) {
		f.probeAt = f.now + 100*retryAfter
		said = errors.New("no answer")
		finished := false
		f.SaveAll(false, func(err error) { said, finished = err, true })
		f.until("an answer", func() bool { return finished })
		return said
	}
	if err := ask(); err == nil {
		t.Error("a full disk takes everything")
	}
	f.disk.set(func() { f.disk.fail = nil })
	if err := ask(); err != nil || stateIn(f.disk.image(l.Dim.Key, at(0, 0)), 1, 1, 1) != stone {
		t.Errorf("not saved although there is room: %v", err)
	}
}

// TestOneSuccessIsNoCure: on a full disk some writes still find room inside of their file.
func TestOneSuccessIsNoCure(t *testing.T) {
	f := open(t)
	l := f.level(0)
	f.Ticket(l, at(0, 0), 1, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 1) })
	must(t, f.save())
	f.tick()
	write := func(fails error, i int) {
		f.disk.set(func() { f.disk.fail = fails })
		f.put(geom.BlockPos{X: 1, Y: 1, Z: 1}, []registry.State{stone, dirt}[i&1])
		f.Service.save(f.levels[0], f.levels[0].chunks[at(0, 0)])
		f.until("the write", func() bool { return f.writes.bytes.Load() == 0 && len(f.failing) > 0 == (fails != nil) })
	}
	for i := range 5 {
		write(errors.New("disk full"), 2*i)
		write(nil, 2*i+1)
		f.ticks(retryAfter / 2)
	}
	if bad, good := f.log.count("cannot be saved"), f.log.count("can be saved again"); bad != 1 || good != 0 {
		t.Errorf("%d warnings and %d all-clears: %v", bad, good, f.log.lines)
	}
	f.ticks(retryAfter)
	if n := f.log.count("can be saved again"); n != 1 {
		t.Errorf("%d all-clears after the end: %v", n, f.log.lines)
	}
}

func TestOneBadFileDoesNotStopSaving(t *testing.T) {
	f := open(t, func(f *fixture) { f.interval = 20 })
	l := f.level(0)
	f.Ticket(l, at(0, 0), 1, -1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 1) })
	_, err := f.Load(t.Context(), l, at(9, 9), true)
	must(t, err)
	must(t, f.save())
	f.tick()
	f.disk.set(func() { f.disk.bad = map[[2]int32]bool{{0, 0}: true} })
	f.put(geom.BlockPos{X: 9 * 16, Y: 1, Z: 9 * 16}, stone)
	f.Unload(l, at(9, 9)) // its last image cannot be written
	f.until("the failure", func() bool { return f.log.count("cannot be saved") > 0 })
	f.put(geom.BlockPos{X: -1, Y: 1, Z: -1}, stone)
	f.put(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
	saved := func() bool {
		return f.writes.bytes.Load() == 0 && stateIn(f.disk.image(l.Dim.Key, at(-1, -1)), -1, 1, -1) == stone
	}
	for n := 0; !saved(); n++ {
		if n > 1000 {
			t.Fatalf("a chunk of another file is not saved, log %v", f.log.lines)
		}
		f.tick()
		time.Sleep(50 * time.Microsecond)
	}
	f.ticks(2500)
	if n := len(f.log.lines); n > 4 {
		t.Errorf("%d lines in the log: %v", n, f.log.lines)
	}
	f.disk.set(func() { f.disk.bad = nil })
	f.until("it works again", func() bool { return f.log.count("can be saved again") == 1 })
	f.until("everything is written", func() bool { return f.dirty() == 0 && f.writes.bytes.Load() == 0 })
	if stateIn(f.disk.image(l.Dim.Key, at(9, 9)), 9*16, 1, 9*16) != stone || stateIn(f.disk.image(l.Dim.Key, at(0, 0)), 1, 1, 1) != stone {
		t.Error("something is lost")
	}
}

// TestBusyDiskHealsToo has always something to write, as on a slow disk with many players.
func TestBusyDiskHealsToo(t *testing.T) {
	f := open(t, func(f *fixture) { f.interval = 20 })
	l := f.level(0)
	f.Ticket(l, at(0, 0), 1, 0)
	f.Ticket(l, at(40, 0), 1, 0)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 1) && f.allIn(at(40, 0), 1) })
	must(t, f.save())
	f.disk.set(func() { f.disk.bad = map[[2]int32]bool{{0, 0}: true} })
	f.put(geom.BlockPos{X: 1, Z: 1}, stone)
	f.until("the failure", func() bool { return len(f.failing) > 0 })
	f.disk.set(func() { f.disk.bad = nil })
	f.disk.pace(func() time.Duration { return 5 * time.Millisecond })
	f.until("another attempt", func() bool {
		f.put(geom.BlockPos{X: 40 << 4, Z: int32(f.now & 15)}, []registry.State{stone, dirt}[f.now>>4&1])
		f.Service.save(f.levels[0], f.levels[0].chunks[at(40, 0)])
		return len(f.failing) == 0
	})
}

func TestSavingGoesBeforeLoading(t *testing.T) {
	f := open(t, func(f *fixture) { f.workers = 1 })
	l := f.level(0)
	f.Ticket(l, at(0, 0), 8, -1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 8) })
	slow := &slowGenerator{Generator: f.levels[0].generator}
	f.levels[0].generator = slow
	f.Ticket(l, at(100, 0), 10, -1)
	f.until("the generator works", func() bool { return slow.calls.Load() > 5 })
	f.disk.pace(func() time.Duration { return time.Millisecond })
	result := make(chan error, 1)
	f.Save(func(err error) { result <- err })
	n := slow.calls.Load()
	must(t, <-result)
	if n = slow.calls.Load() - n; n > 3 {
		t.Fatalf("%d chunks were made while the world is saved", n)
	}
}

type slowGenerator struct {
	port.Generator
	calls atomic.Int32
}

func (g *slowGenerator) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	g.calls.Add(1)
	time.Sleep(3 * time.Millisecond)
	return g.Generator.Generate(ctx, d, p)
}

func TestCrashInTheMiddleOfTheLight(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 3, 2)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) })
	lamp := geom.BlockPos{X: 8, Y: -58, Z: 8}
	f.darkRoom(lamp)
	f.tick()
	must(t, f.save())
	f.put(lamp, air)
	work.Roomy(func() {
		neighbour := f.levels[0].chunks[at(1, 0)].column
		d := neighbour.Dim
		neighbour.Dim = nil
		defer func() {
			neighbour.Dim = d
			if recover() == nil {
				t.Error("the light did not get to the broken chunk")
			}
		}()
		f.light()
	})
	must(t, f.save())
	for _, p := range []geom.ChunkPos{at(0, 0), at(1, 0), at(-1, -1)} {
		if f.disk.image("minecraft:overworld", p).LightValid {
			t.Errorf("the half finished light of chunk %v counts as good", p)
		}
	}
	if !f.disk.image("minecraft:overworld", at(3, 0)).LightValid {
		t.Error("a chunk far away has lost its light")
	}
}
