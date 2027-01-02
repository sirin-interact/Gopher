package game

import (
	"cmp"
	"context"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const patience = 20 * time.Second

type testLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *testLog) add(level, format string, args []any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, level+fmt.Sprintf(format, args...))
}
func (l *testLog) Infof(format string, args ...any)  { l.add("", format, args) }
func (l *testLog) Warnf(format string, args ...any)  { l.add("WARN ", format, args) }
func (l *testLog) Errorf(format string, args ...any) { l.add("ERROR ", format, args) }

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

type network struct{}

func (network) Flush(int, []port.Link)                       {}
func (network) Dispatch()                                    {}
func (network) Serve(ctx context.Context, _ port.Door) error { <-ctx.Done(); return nil }

func usualWorld() World {
	return World{Simulation: 2, Linger: 200, Reach: func(registry.ID) int32 { return 5 }, Beings: entities.Usual(), Blocks: blocks.Usual()}
}

// disk is what survives a restart.
type disk struct {
	home    *world.Dimension // stays here, while the server changes levels.Info
	data    *registry.Data
	end     bool // it has the End
	haste   int  // how many times as fast as usual ticks follow each other, 0 for 1
	workers int  // 0 for 2
	arena   int  // MiB for chunks, 0 for 64
	levels  fake.Levels
	chunks  chunkStore
	players fake.Players
	lists   session.Access
}

// chunkStore keeps the images that were saved last.
type chunkStore struct {
	fake.Chunks
	mu     sync.Mutex
	home   key.Key // the only dimension that is kept
	images map[geom.ChunkPos]*world.Image
	mobs   map[geom.ChunkPos][]*nbt.Compound
	extra  map[geom.ChunkPos]*nbt.Compound
	tiles  map[geom.ChunkPos][]world.BlockEntity
	delay  func(key.Key, geom.ChunkPos)
	saves  func() // before chunks are written
}

func (c *chunkStore) Freeze(col *world.Column, mobs []*nbt.Compound) *world.Image {
	c.mu.Lock()
	defer c.mu.Unlock()
	if col.Dim.Key == c.home {
		c.mobs[col.Pos], c.extra[col.Pos], c.tiles[col.Pos] = mobs, col.Extra.Clone(), nil
		for _, e := range col.Entities {
			c.tiles[col.Pos] = append(c.tiles[col.Pos], world.BlockEntity{Type: e.Type, Pos: e.Pos, Extra: blocks.SavedEntity(e)})
		}
	}
	return world.NewImage(col, nil)
}

func (c *chunkStore) Save(ctx context.Context, images []*world.Image) error {
	c.mu.Lock()
	saves := c.saves
	c.mu.Unlock()
	if saves != nil {
		saves()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, im := range images {
		if im.Dim.Key == c.home {
			c.images[im.Pos] = im
		}
	}
	return c.Chunks.Save(ctx, images)
}

// Load builds saved chunks anew from their images.
func (c *chunkStore) Load(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c.mu.Lock()
	delay := c.delay
	c.mu.Unlock()
	if delay != nil {
		delay(d.Key, p)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	im := c.images[p]
	if im == nil || d.Key != c.home {
		return nil, nil, nil
	}
	col := d.NewColumn(p)
	for i := 1; i <= int(d.Sections); i++ {
		var cells [world.Volume]uint16
		im.Blocks(i).Unpack(cells[:])
		if err := col.Fill(i, &cells); err != nil {
			return nil, nil, err
		}
	}
	col.BuildHeights()
	col.Extra = c.extra[p].Clone()
	for _, e := range c.tiles[p] {
		col.PutEntity(&world.BlockEntity{Type: e.Type, Pos: e.Pos, Extra: e.Extra.Clone()})
	}
	return col, c.mobs[p], nil
}

func newDisk(data *registry.Data) *disk {
	d := &disk{data: data, lists: session.Access{Ops: &fake.Access{}, Whitelist: &fake.Access{}, Bans: &fake.Access{}, AddressBans: &fake.Access{}}}
	d.chunks.home, d.chunks.images, d.chunks.mobs, d.chunks.extra = overworld, map[geom.ChunkPos]*world.Image{}, map[geom.ChunkPos][]*nbt.Compound{}, map[geom.ChunkPos]*nbt.Compound{}
	d.chunks.tiles = map[geom.ChunkPos][]world.BlockEntity{}
	d.levels.Info = port.LevelInfo{Raw: nbt.NewCompound().PutBool("initialized", false), Spawn: geom.BlockPos{X: 8, Y: 0, Z: 8}, Dimensions: []*world.Dimension{d.dimension(overworld), d.dimension("minecraft:the_nether")}}
	d.home = d.levels.Info.Dimensions[0]
	if _, err := d.levels.Open(context.Background()); err != nil {
		panic(err)
	}
	layers := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("block", "minecraft:stone").Put("height", int32(4)))
	flat := nbt.NewCompound().Put("type", "minecraft:flat").Put("settings", nbt.NewCompound().Put("biome", "minecraft:plains").Put("layers", layers).Put("structure_overrides", nbt.NewList(nbt.String)))
	noise := nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", "minecraft:nether")
	d.put(genSettings, nbt.NewCompound().Put("dimensions", nbt.NewCompound().
		Put(string(overworld), nbt.NewCompound().Put("generator", flat)).Put("minecraft:the_nether", nbt.NewCompound().Put("generator", noise))))
	if err := d.levels.Close(); err != nil {
		panic(err)
	}
	return d
}

func (d *disk) dimension(name key.Key) *world.Dimension {
	made := &world.Dimension{Key: name, Type: d.data.ID("minecraft:dimension_type", name), Sections: 4, SkyLight: name == overworld, Coord: 1}
	if name == theEnd { // dragons fly high
		made.Sections = 16
	}
	return made
}

func (d *disk) put(name key.Key, c *nbt.Compound) {
	if err := d.levels.PutSaved(d.home, name, c); err != nil {
		panic(err)
	}
}

func (d *disk) saved(name key.Key) *nbt.Compound {
	c, err := d.levels.Saved(d.home, name)
	if err != nil {
		panic(err)
	}
	return c
}

// rig is a running server without sockets.
type rig struct {
	*testing.T
	*Game
	disk   *disk
	tape   *publishtest.Tape
	log    *testLog
	server *server.Server
	ended  chan int
	links  uint32
}

func start(t *testing.T, d *disk, change func(*Options)) *rig {
	t.Helper()
	return startWith(t, d, change, func(*Game) {})
}

// startWith calls made before the worlds are opened.
func startWith(t *testing.T, d *disk, change func(*Options), made func(*Game)) *rig {
	t.Helper()
	r := &rig{T: t, disk: d, tape: &publishtest.Tape{Protocol: 779}, log: &testLog{}, ended: make(chan int, 1)}
	workers := cmp.Or(d.workers, 2)
	arena, err := offheap.New[world.Class, world.Ref](int64(cmp.Or(d.arena, 64))<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.levels.Info.Dimensions = []*world.Dimension{d.dimension(overworld), d.dimension("minecraft:the_nether")}
	if d.end {
		d.levels.Info.Dimensions = append(d.levels.Info.Dimensions, d.dimension(theEnd))
	}
	crashes := filepath.Join(t.TempDir(), "crash")
	pool, background := work.NewPool(workers), work.NewBackground(workers, func(p *work.Panic) { t.Errorf("a job failed: %v", p) })
	r.server = server.New(server.Options{
		Clock: tick.Clock{Now: func() time.Duration { return clock.Now() * time.Duration(max(d.haste, 1)) }, Pause: runtime.Gosched}, Pool: pool, Slots: arena, Log: r.log,
		CrashDir: crashes, Exit: func(int) { t.Error("the server gave up") },
		Assemble: func(_ context.Context, srv *server.Server) (*server.Game, error) {
			o := Options{
				Engine: srv.Engine(), Stop: func() { srv.Stop(server.Command) }, Clock: clock.Now, Pool: pool, Background: background, Workers: workers,
				Slots: arena, Memory: func() (int64, int64) { return 0, 1 }, Log: r.log, Version: "test", Data: d.data,
				Codec: r.tape, Framer: publishtest.Plain{}, Network: network{}, Encode: func(m out.Message) ([]byte, error) { return r.tape.Append(nil, m) },
				Levels: &d.levels, Chunks: &d.chunks, Players: &d.players, Lists: d.lists,
				Sessions: session.Settings{Max: 20, View: 3, Simulation: 2, Autosave: 20}, SaveEvery: 1000,
				World:   func(key.Key, string) World { return usualWorld() },
				OpLevel: 4, Chained: -1, Known: func(string) (port.Profile, bool) { return port.Profile{}, false },
				Relist: func() error { return nil }, Permissions: &cmds.Permissions{},
			}
			if change != nil {
				change(&o)
			}
			g, err := New(o)
			if err != nil {
				return nil, err
			}
			r.Game = g
			made(g)
			levels, worlds, players := g.Parts()
			return &server.Game{Levels: levels, Worlds: worlds, Players: players, Listen: func(context.Context) error { return nil },
				Serve: func(ctx context.Context) error { return network{}.Serve(ctx, nil) }}, nil
		},
	})
	go func() { r.ended <- r.server.Run(context.Background()) }()
	t.Cleanup(func() {
		r.server.Stop(server.Command)
		select {
		case code, open := <-r.ended:
			if open && code != server.ExitOK && !t.Failed() {
				t.Errorf("the server ended with code %d: %q", code, r.log.lines)
			}
		case <-time.After(patience):
			t.Fatalf("the server does not end: %q", r.log.lines)
		}
		pool.Close()
		background.Close()
		if err := arena.Close(); err != nil {
			t.Error(err)
		}
		if t.Failed() {
			t.Logf("log: %q", r.log.lines)
			reports, _ := filepath.Glob(filepath.Join(crashes, "*"))
			for _, name := range reports {
				report, _ := os.ReadFile(name)
				t.Logf("%s", report)
			}
		}
	})
	r.until("the start", func() bool { return r.log.count("Done (") > 0 || len(r.ended) > 0 })
	return r
}

// stop ends the server before the end of the test.
func (r *rig) stop(code int) {
	r.Helper()
	r.server.Stop(server.Command)
	if got := <-r.ended; got != code {
		r.Errorf("the server ended with code %d", got)
	}
	close(r.ended)
}

func (r *rig) until(what string, ok func() bool) {
	r.Helper()
	for end := time.Now().Add(patience); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			r.Fatalf("still waiting for %s", what)
		}
	}
}

// do runs f on the tick goroutine.
func (r *rig) do(f func()) {
	r.Helper()
	if r.server.Engine().OnTick() {
		panic("a test waits for the tick goroutine on the tick goroutine")
	}
	if err := r.server.Engine().Ask(r.Context(), f); err != nil {
		r.Fatal(err)
	}
}

func (r *rig) run(line string) string {
	r.Helper()
	return r.Remote(r.Context(), line)
}

func (r *rig) block(p geom.BlockPos) (s registry.State) {
	r.Helper()
	r.do(func() { s, _ = r.main().level.Blocks.Get(p) })
	return s
}

// client is a player whose messages the test writes.
type client struct {
	r     *rig
	name  string
	link  *fake.Link
	inbox port.Inbox
	got   []out.Message
}

func idOf(name string) (id [16]byte) {
	copy(id[:], name)
	return id
}

func (r *rig) join(name string) *client {
	r.Helper()
	if len(r.ended) > 0 {
		r.Fatal("the server did not start")
	}
	r.links++
	c := &client{r: r, name: name, link: &fake.Link{Num: r.links, Addr: netip.AddrPortFrom(netip.MustParseAddr("192.0.2.1"), uint16(r.links))}}
	who := port.Profile{ID: idOf(name), Name: name}
	if a, err := r.Door().Admit(r.Context(), port.LoginAttempt{Profile: who, Remote: c.link.Addr}); err != nil || !a.OK {
		r.Fatalf("%s is not let in: %+v, %v", name, a, err)
	}
	var err error
	if c.inbox, err = r.Door().Join(r.Context(), c.link, port.Player{Profile: who, Settings: in.Settings{ViewDistance: 3, SkinParts: 127}}); err != nil {
		r.Fatal(err)
	}
	teleport := last[*out.Position](c)
	// Without the last one no chunks come after the first nine, and the client only sees who is near.
	c.push(in.TeleportDone{ID: teleport.ID, Pos: teleport.Pos, Rot: teleport.Rot}, in.Loaded{}, in.BatchDone{ChunksPerTick: 64})
	c.settle()
	return c
}

func (c *client) push(list ...in.Message) {
	c.r.Helper()
	for _, m := range list {
		if err := c.inbox.Push(m); err != nil {
			c.r.Fatal(err)
		}
	}
}

// settle waits until the messages were handled and the answers sent.
func (c *client) settle() {
	c.r.Helper()
	from := c.r.server.Engine().Stats().Ticks
	c.r.until("two ticks", func() bool { return c.r.server.Engine().Stats().Ticks >= from+2 })
}

func (c *client) read() []out.Message {
	c.got = append(c.got, c.r.tape.Read(c.link.Take()...)...)
	return c.got
}

func (c *client) person() (p *person) {
	c.r.Helper()
	c.r.do(func() { p = c.r.personOf(c.r.sessions.ByName(c.name).Body()) })
	return p
}

func (c *client) at() (p geom.Vec3) {
	c.r.Helper()
	who := c.person()
	c.r.do(func() { p = who.body.Body.Pos })
	return p
}

// walk takes one step to a place where the client stands.
func (c *client) walk(dx, dy, dz float64) {
	c.r.Helper()
	p := c.at()
	c.push(in.Move{Pos: geom.Vec3{X: p.X + dx, Y: p.Y + dy, Z: p.Z + dz}, HasPos: true, OnGround: true}, in.TickEnd{})
	c.settle()
}

func last[M out.Message](c *client) (found M) {
	c.r.Helper()
	list := c.read()
	for i := len(list) - 1; i >= 0; i-- {
		if m, ok := list[i].(M); ok {
			return m
		}
	}
	c.r.Fatalf("%s got no %T", c.name, found)
	return found
}

func has[M out.Message](c *client, ok func(M) bool) bool {
	return slices.ContainsFunc(c.read(), func(m out.Message) bool {
		x, is := m.(M)
		return is && ok(x)
	})
}

func plain(t text.Text) string { return fmt.Sprint(nbt.Format(t.Value)) }

func wayTo(l *tick.Level, at geom.Vec3, search int32) plugapi.Passage {
	return plugapi.Passage{To: entities.Place{Level: l, Pos: at}, Create: true, Search: search}
}
