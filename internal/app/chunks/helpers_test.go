package chunks

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

var _ server.Worlds = (*Service)(nil)

type diskKey struct {
	dim key.Key
	pos geom.ChunkPos
}

// disk is a chunk store that keeps images and checks how it is used.
type disk struct {
	t       testing.TB
	delay   func() time.Duration
	mu      sync.Mutex
	images  map[diskKey]*world.Image
	held    map[key.Key]bool         // dimensions whose images stay as they are
	aside   map[diskKey]*world.Image // what was saved meanwhile
	carried uint64                   // the last order of Return that was carried out
	mobs    map[*world.Image][]*nbt.Compound
	files   map[[3]int32]bool // region files that are being written
	reading map[diskKey]bool
	fail    error
	bad     map[[2]int32]bool // region files that cannot be written
	broken  map[geom.ChunkPos]error
	partial map[geom.ChunkPos]bool
	begun   map[geom.ChunkPos]bool // chunks that a generator has left unfinished
	reads   []geom.ChunkPos
	writes  int
	ranks   map[geom.ChunkPos]int // how many images were written before the last one of a chunk
	syncs   int
	left    []key.Key // dimensions whose images nobody will save
	closed  bool
	gate    chan struct{} // reads wait while it is open
}

func newDisk(t testing.TB) *disk {
	return &disk{
		t: t, images: map[diskKey]*world.Image{}, held: map[key.Key]bool{}, aside: map[diskKey]*world.Image{}, mobs: map[*world.Image][]*nbt.Compound{},
		files: map[[3]int32]bool{}, reading: map[diskKey]bool{}, ranks: map[geom.ChunkPos]int{},
		broken: map[geom.ChunkPos]error{}, partial: map[geom.ChunkPos]bool{}, begun: map[geom.ChunkPos]bool{},
	}
}

func (d *disk) sleep() {
	d.mu.Lock()
	delay := d.delay
	d.mu.Unlock()
	if delay != nil {
		time.Sleep(delay())
	}
}

func (d *disk) pace(delay func() time.Duration) { d.set(func() { d.delay = delay }) }

func (d *disk) Load(ctx context.Context, dim *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	k := diskKey{dim.Key, p}
	d.mu.Lock()
	if d.closed {
		d.t.Errorf("chunk %v is read after the store was closed", p)
	}
	d.reads = append(d.reads, p)
	gate := d.gate
	im, err, partial := d.images[k], d.broken[p], d.partial[p]
	if newer := d.aside[k]; newer != nil {
		im = newer
	}
	begun := im == nil && d.begun[p]
	mobs := d.mobs[im]
	d.mu.Unlock()
	if gate != nil {
		<-gate
	}
	d.sleep()
	if err != nil || im == nil && !partial && !begun {
		return nil, nil, err
	}
	c := dim.NewColumn(p)
	if partial || begun {
		c.Status = world.Partial
		if begun {
			c.Extra = nbt.NewCompound().Put("status", "minecraft:features")
		}
		return c, nil, nil
	}
	if err := restore(c, im); err != nil {
		c.Release()
		return nil, nil, err
	}
	return c, mobs, nil
}

func restore(c *world.Column, im *world.Image) error {
	var cells [world.Volume]uint16
	for i := range im.Sections() {
		if i > 0 && i < im.Sections()-1 {
			im.Blocks(i).Unpack(cells[:])
			if err := c.Fill(i, &cells); err != nil {
				return err
			}
			im.Biomes(i).Unpack(cells[:])
			if err := c.FillBiomes(i, cells[:]); err != nil {
				return err
			}
		}
		s := im.Section(i)
		for _, l := range [...]world.Light{world.Sky, world.Glow} {
			if s.LightKind(l) == world.LightNone {
				continue
			}
			if err := c.SetLevels(l, i, im.Levels(l, i)); err != nil {
				return err
			}
		}
	}
	c.LightValid = im.LightValid
	c.BuildHeights()
	return nil
}

func (d *disk) Freeze(c *world.Column, mobs []*nbt.Compound) *world.Image {
	if c.Status != world.Full {
		d.t.Errorf("chunk %v is not finished and must not be saved", c.Pos)
	}
	im := world.NewImage(c, nil)
	d.mu.Lock()
	d.mobs[im] = mobs
	d.mu.Unlock()
	return im
}

func (d *disk) Save(ctx context.Context, images []*world.Image) error {
	d.mu.Lock()
	file := [3]int32{int32(len(images[0].Dim.Key)), images[0].Pos.X >> 5, images[0].Pos.Z >> 5}
	if d.files[file] {
		d.t.Errorf("two jobs write to region file %v", file)
	}
	d.files[file] = true
	for _, im := range images {
		if im.Pos.X>>5 != file[1] || im.Pos.Z>>5 != file[2] {
			d.t.Errorf("chunk %v does not belong to region file %v", im.Pos, file)
		}
	}
	d.mu.Unlock()
	d.sleep()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.files[file] = false
	if d.fail != nil {
		return d.fail
	}
	if d.bad[[2]int32{file[1], file[2]}] {
		return fmt.Errorf("region file %v is locked", file)
	}
	for _, im := range images {
		k := diskKey{im.Dim.Key, im.Pos}
		if d.held[im.Dim.Key] {
			d.aside[k] = im
			continue
		}
		delete(d.aside, k)
		d.put(k, im)
	}
	return nil
}

func (d *disk) put(k diskKey, im *world.Image) {
	if old := d.images[k]; old != nil {
		delete(d.mobs, old)
	}
	d.images[k], d.ranks[im.Pos] = im, d.writes
	d.writes++
}

func (d *disk) Hold(dim *world.Dimension, on bool) { d.set(func() { d.held[dim.Key] = on }) }

func (d *disk) Return(_ context.Context, dim *world.Dimension, order uint64) (more bool, err error) {
	d.sleep()
	d.mu.Lock()
	defer d.mu.Unlock()
	if order == 0 && d.held[dim.Key] || order > 0 && order <= d.carried {
		return false, nil
	}
	for k, im := range d.aside {
		if k.dim != dim.Key {
			continue
		}
		if d.fail != nil {
			return false, d.fail
		}
		delete(d.aside, k)
		d.put(k, im)
		return true, nil
	}
	d.carried = max(d.carried, order)
	return false, nil
}

func (d *disk) Sync(context.Context, *world.Dimension) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.syncs++
	return d.fail
}

func (d *disk) Abandon(dim *world.Dimension) { d.set(func() { d.left = append(d.left, dim.Key) }) }

func (d *disk) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return nil
}

func (d *disk) set(f func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f()
}

func (d *disk) image(dim key.Key, p geom.ChunkPos) *world.Image {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.images[diskKey{dim, p}]
}

func (d *disk) saved(dim key.Key, p geom.ChunkPos) (*world.Image, []*nbt.Compound) {
	d.mu.Lock()
	defer d.mu.Unlock()
	im := d.images[diskKey{dim, p}]
	return im, d.mobs[im]
}

func (d *disk) written() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.writes
}

func (d *disk) rank(p geom.ChunkPos) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ranks[p]
}

func (d *disk) order() []geom.ChunkPos {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.reads)
}

// remote makes the chunks of another generator elsewhere.
type remote struct {
	port.Generator
	parallel int
	before   func() // runs in the place of the work

	mu     sync.Mutex
	order  []geom.ChunkPos
	at     int // once
	atMost int
}

func (r *remote) Parallel() int { return r.parallel }

func (r *remote) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	r.mu.Lock()
	r.order = append(r.order, p)
	r.at++
	r.atMost = max(r.atMost, r.at)
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.at--
	}()
	if r.before != nil {
		r.before()
	}
	return r.Generator.Generate(ctx, d, p)
}

func (r *remote) made() []geom.ChunkPos {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.order)
}

func stateIn(im *world.Image, x, y, z int32) registry.State {
	var cells [world.Volume]uint16
	rel := y - im.Dim.MinY
	im.Blocks(int(rel>>4) + 1).Unpack(cells[:])
	return registry.State(cells[rel&15<<8|z&15<<4|x&15])
}

// mobs keeps the saved entities of each chunk as they are.
type mobs struct {
	leaves func(geom.ChunkPos)
	stale  []geom.ChunkPos
}

type mobStore struct {
	entity.Store
	chunks map[geom.ChunkPos][]*nbt.Compound
}

func (s *mobStore) InChunk(p geom.ChunkPos) []*entity.Entity {
	return make([]*entity.Entity, len(s.chunks[p]))
}

func (m *mobs) AddLevel(l *tick.Level) {
	l.Ents = &mobStore{chunks: map[geom.ChunkPos][]*nbt.Compound{}}
}

func (m *mobs) Load(l *tick.Level, p geom.ChunkPos, saved []*nbt.Compound) {
	if len(saved) > 0 {
		l.Ents.(*mobStore).chunks[p] = saved
	}
}

func (m *mobs) Freeze(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	return slices.Clone(l.Ents.(*mobStore).chunks[p])
}

func (m *mobs) Unload(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	list := m.Freeze(l, p)
	if delete(l.Ents.(*mobStore).chunks, p); m.leaves != nil {
		m.leaves(p)
	}
	return list
}

func (m *mobs) Hold(*tick.Level, bool) {}

func (m *mobs) Stale(f func(int16, geom.ChunkPos)) {
	for _, p := range m.stale {
		f(0, p)
	}
	m.stale = nil
}

// recorder is a listener that writes down what it hears.
type recorder struct {
	lines    []string
	onLoad   func(l *tick.Level, p geom.ChunkPos)
	onUnload func(l *tick.Level, p geom.ChunkPos, save bool) bool
}

func (r *recorder) add(format string, args ...any) {
	r.lines = append(r.lines, fmt.Sprintf(format, args...))
}

func (r *recorder) WorldAdded(l *tick.Level)  { r.add("added %s", l.Dim.Key) }
func (r *recorder) WorldLoaded(l *tick.Level) { r.add("loaded %s", l.Dim.Key) }
func (r *recorder) ChunkLoaded(l *tick.Level, p geom.ChunkPos, fresh bool) {
	r.add("load %d %d %v", p.X, p.Z, fresh)
	if r.onLoad != nil {
		r.onLoad(l, p)
	}
}

func (r *recorder) ChunkUnloading(l *tick.Level, p geom.ChunkPos, save bool) bool {
	r.add("unload %d %d", p.X, p.Z)
	if r.onUnload != nil {
		return r.onUnload(l, p, save)
	}
	return save
}

func (r *recorder) count(prefix string) (n int) {
	for _, l := range r.lines {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

type testLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *testLog) add(format string, args []any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}
func (l *testLog) Infof(format string, args ...any)  { l.add(format, args) }
func (l *testLog) Warnf(format string, args ...any)  { l.add(format, args) }
func (l *testLog) Errorf(format string, args ...any) { l.add(format, args) }

func (l *testLog) count(part string) (n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.lines {
		if strings.Contains(line, part) {
			n++
		}
	}
	return n
}

// fixture runs the service without the loop of the engine, so that a test decides when a tick happens.
type fixture struct {
	*Service
	t          testing.TB
	data       *registry.Data
	disk       *disk
	store      port.ChunkStore // disk unless a test wants another
	mobs       *mobs
	heard      *recorder
	log        *testLog
	arena      *offheap.Arena[world.Class, world.Ref]
	memory     int64 // of the arena
	workers    int   // of the background
	pool       *work.PhasePool
	jobs       *work.JobPool
	posts      sync.Mutex
	posted     []func()
	live       bool // the engine runs what is posted
	generator  port.Generator
	refusal    error
	saved      fake.Levels
	levelStore port.LevelStore
	interval   int
	used       atomic.Int64 // of 100 bytes of memory
	narrow     func(int32)  // see Options
	info       port.LevelInfo
	panics     atomic.Int32
	mayPanic   atomic.Int32
}

func newFixture(t testing.TB, prepare ...func(*fixture)) *fixture {
	t.Helper()
	f := &fixture{t: t, disk: newDisk(t), mobs: &mobs{}, heard: &recorder{}, log: &testLog{}, memory: 512 << 20, workers: 3}
	var err error
	f.pool = work.NewPool(3)
	f.data = testData()
	f.store, f.levelStore = f.disk, &f.saved
	f.generator, err = ParseFlat(f.data, "")
	must(t, err)
	f.info = port.LevelInfo{
		Spawn: geom.BlockPos{Y: 64},
		Dimensions: []*world.Dimension{
			{Key: "minecraft:overworld", MinY: -64, Sections: 8, SkyLight: true},
			{Key: "minecraft:the_nether", MinY: 0, Sections: 4},
		},
	}
	for _, p := range prepare {
		p(f)
	}
	f.jobs = work.NewBackground(f.workers, func(p *work.Panic) {
		if f.panics.Add(1) > f.mayPanic.Load() {
			t.Errorf("a job panicked: %v\n%s", p.Value, p.Stack)
		}
	})
	f.arena, err = offheap.New[world.Class, world.Ref](f.memory, nil)
	must(t, err)
	_, err = f.saved.Open(t.Context())
	must(t, err)
	engine := tick.New(tick.Options{
		Clock: tick.Clock{Now: clock.Now, Pause: runtime.Gosched}, Pool: f.pool, Plugins: &fake.Plugins{}, Slots: f.arena,
		Online: func() int { return 1 }, Log: f.log,
	})
	engine.Bind()
	f.Service, err = New(Options{
		Engine: engine, Pool: f.pool, Background: f.jobs, Workers: f.workers, Clock: clock.Now, Log: f.log, Data: f.data, Slots: f.arena,
		Memory: func() (int64, int64) { return f.used.Load(), 100 },
		Store:  f.store, Levels: f.levelStore, Entities: f.mobs, Listener: f.heard,
		Generator: func(*world.Dimension) (port.Generator, error) { return f.generator, f.refusal },
		AutoSave:  func(*world.Dimension) int { return f.interval }, Narrow: f.narrow,
	})
	must(t, err)
	f.post = func(do func()) {
		f.posts.Lock()
		defer f.posts.Unlock()
		if f.live {
			f.engine.Post(do)
			return
		}
		f.posted = append(f.posted, do)
	}
	t.Cleanup(func() {
		f.cancelAll()
		<-f.loads.stop()
		f.jobs.Close()
		f.pool.Close()
		must(t, f.arena.Close())
	})
	return f
}

// open starts with the spawn far away, so that it does not mix with what a test does near the origin.
func open(t testing.TB, prepare ...func(*fixture)) *fixture {
	t.Helper()
	f := newFixture(t, prepare...)
	f.info.Spawn = geom.BlockPos{X: 16 * 1000, Y: 64, Z: 16 * 1000}
	must(t, f.Open(t.Context(), &f.info))
	f.heard.lines = nil
	f.disk.set(func() { f.disk.reads = nil })
	return f
}

func (f *fixture) level(i int) *tick.Level { return f.levels[i].Level }

// tick does what the engine does in one tick, with edits in the place of the game.
func (f *fixture) tick(edits ...func()) {
	f.posts.Lock()
	posted := f.posted
	f.posted = nil
	f.posts.Unlock()
	for _, do := range posted {
		do()
	}
	f.startTick(&tick.Tick{})
	for _, edit := range edits {
		edit()
	}
	f.light()
	f.publish()
	f.endTick(&tick.Tick{})
	f.arena.Reclaim()
}

func (f *fixture) light() {
	l := lighting{f.Service}
	if n := l.Items(nil); n > 0 {
		f.pool.Do(n, f.pool.Workers(), func(w, i int) { l.Run(nil, w, i) })
	}
}

// publish does what publishing does after it has sent everything.
func (f *fixture) publish() {
	for _, lv := range f.Service.open {
		lv.world.ClearChanges()
	}
}

// handOver leaves everything to the loop of the engine from now on.
func (f *fixture) handOver() {
	f.posts.Lock()
	defer f.posts.Unlock()
	f.live = true
	for _, do := range f.posted {
		f.engine.Post(do)
	}
	f.posted = nil
}

// ticks lets n ticks pass, and as many more as a slow machine needs to unload what has to go by then.
func (f *fixture) ticks(n int) {
	for range n {
		f.tick()
	}
	for d := f.main.leaving.peek(); d != nil && d.at <= f.now; d = f.main.leaving.peek() {
		f.tick()
	}
}

// until ticks until cond holds.
func (f *fixture) until(what string, cond func() bool) {
	f.t.Helper()
	for end := time.Now().Add(5 * time.Minute); !cond(); { // Java alone may need one to start
		if time.Now().After(end) {
			f.t.Fatalf("timeout: %s", what)
		}
		f.tick()
		time.Sleep(50 * time.Microsecond)
	}
}

func (f *fixture) in(p geom.ChunkPos) bool { return f.level(0).Blocks.Column(p) != nil }

func (f *fixture) allIn(at geom.ChunkPos, radius int32) bool {
	missing := false
	around(at, radius, func(p geom.ChunkPos, _ int) { missing = missing || !f.in(p) })
	return !missing
}

// delivered is the number of finished loads that wait for a tick.
func (f *fixture) delivered() int {
	f.inbox.mu.Lock()
	defer f.inbox.mu.Unlock()
	return f.inbox.loads.len()
}

// oneByOne lets the loader have only one job.
func (f *fixture) oneByOne() {
	for idle := false; !idle; time.Sleep(50 * time.Microsecond) {
		f.loads.mu.Lock()
		if idle = f.loads.running == 0; idle { // or a job of the start is a second one
			f.loads.limit = 1
		}
		f.loads.mu.Unlock()
	}
}

func (f *fixture) put(p geom.BlockPos, v registry.State) {
	f.t.Helper()
	if _, ok := f.level(0).Blocks.Set(p, v); !ok {
		f.t.Fatalf("could not set %v", p)
	}
}

// save runs Save and waits for the result.
func (f *fixture) save() error {
	f.t.Helper()
	result := make(chan error, 1)
	f.Save(func(err error) { result <- err })
	select {
	case err := <-result:
		return err
	case <-time.After(time.Minute):
		f.t.Fatal("saving does not end")
		return nil
	}
}
