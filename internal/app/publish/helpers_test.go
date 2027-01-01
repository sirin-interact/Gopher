package publish

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

type network struct {
	flushed [64]int
	left    atomic.Bool // something waits for Dispatch
}

func (n *network) Flush(worker int, links []port.Link) {
	n.flushed[worker] += len(links)
	n.left.Store(true)
}
func (n *network) Dispatch()                            { n.left.Store(false) }
func (*network) Serve(context.Context, port.Door) error { return nil }

const (
	playerType registry.ID = iota
	cowType
	arrowType
	markerType
)

func testData() *registry.Data {
	d := &registry.Data{
		BiomeSize: 4096,
		States:    make([]registry.StateInfo, 64),
		Entities: []registry.EntityType{
			playerType: {Key: "minecraft:player", TrackRange: 32, Interval: 1},
			cowType:    {Key: "minecraft:cow", TrackRange: 5, Interval: 1},
			arrowType:  {Key: "minecraft:arrow", TrackRange: 3, Interval: 1},
			markerType: {Key: "minecraft:marker"},
		},
	}
	d.States[0].Flags = registry.Air
	return d
}

type looks struct {
	details func(*entity.Entity) []out.Message
}

func (l *looks) Data(e *entity.Entity) int32 { return int32(e.Type) }
func (l *looks) Details(e *entity.Entity, dst []out.Message) []out.Message {
	if l.details == nil {
		return dst
	}
	return append(dst, l.details(e)...)
}

type tickets map[uint32]area

func (c tickets) View(id uint32, _ *tick.Level, center geom.ChunkPos, radius, _ int32, _ bool) {
	c[id] = area{center, radius}
}
func (c tickets) Forget(id uint32) { delete(c, id) }

type testLog struct {
	testing.TB
	mu     sync.Mutex
	errors int
}

func (l *testLog) Infof(string, ...any) {}
func (l *testLog) Warnf(string, ...any) {}
func (l *testLog) Errorf(string, ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errors++
}

// rig runs the publish phase of a small server.
type rig struct {
	testing.TB
	*Publisher
	tape    *publishtest.Tape
	looks   *looks
	net     *network
	tickets tickets
	log     *testLog
	pool    *work.PhasePool
	tick    tick.Tick
	steps   []step
	clients []*client
	slots   world.Slots
	lastID  entity.ID
	rand    *rand.Rand
	mute    bool           // clients that join say nothing yet
	between func(step int) // runs after each step but the last
}

func newRig(tb testing.TB, workers int, change func(*Options)) *rig {
	r := &rig{TB: tb, tape: &publishtest.Tape{Protocol: 779}, looks: &looks{}, net: &network{}, tickets: tickets{}, log: &testLog{TB: tb}, rand: rand.New(rand.NewPCG(1, 2))}
	r.pool = work.NewPool(workers)
	tb.Cleanup(r.pool.Close)
	arena, err := offheap.New[world.Class, world.Ref](256<<20, nil)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { arena.Close() })
	r.slots = arena
	o := Options{Data: testData(), Codec: r.tape, Framer: publishtest.Plain{}, Network: r.net, Looks: r.looks, Chunks: r.tickets, Workers: r.pool.Workers(), Log: r.log}
	if change != nil {
		change(&o)
	}
	r.Publisher = New(o)
	r.steps = r.Publisher.steps()
	return r
}

func (r *rig) addLevel(sections int32) *tick.Level {
	r.Helper()
	states, err := world.NewStates(testData())
	if err != nil {
		r.Fatal(err)
	}
	d := &world.Dimension{Key: key.MC(fmt.Sprint("level", len(r.tick.Levels))), Sections: sections, SkyLight: true}
	if err := d.Bind(r.slots, states); err != nil {
		r.Fatal(err)
	}
	l := &tick.Level{Index: int16(len(r.tick.Levels)), Dim: d, Blocks: world.New(d), Ents: publishtest.NewStore()}
	r.tick.Levels = append(r.tick.Levels, l)
	return l
}

func (r *rig) load(l *tick.Level, p geom.ChunkPos) *world.Column {
	r.Helper()
	c := l.Dim.NewColumn(p)
	if err := l.Blocks.(*world.World).Add(c); err != nil {
		r.Fatal(err)
	}
	c.Relit()
	return c
}

func (r *rig) loadAround(l *tick.Level, radius int32) {
	for z := -radius; z <= radius; z++ {
		for x := -radius; x <= radius; x++ {
			r.load(l, geom.ChunkPos{X: x, Z: z})
		}
	}
}

func (r *rig) publish() {
	r.tick.Number++
	for i, s := range r.steps {
		if n := s.items(&r.tick); n > 0 {
			r.pool.Do(n, r.pool.Workers(), s.run)
		}
		s.Settle(&r.tick)
		if r.between != nil && i < len(r.steps)-1 {
			r.between(i)
		}
	}
	if r.net.left.Load() {
		r.Error("nobody has told the network to send")
	}
}

// step publishes once and lets every client read what it got.
func (r *rig) step() {
	r.Helper()
	r.publish()
	for _, c := range r.clients {
		c.read()
	}
}

// index gives a level the store of the game, which tells in which chunks somebody has come or left.
func (r *rig) index(l *tick.Level) *tick.Level {
	l.Ents = entity.NewIndex(l.Dim.Key)
	return l
}

func (r *rig) spawn(l *tick.Level, kind registry.ID, x, z float64) *entity.Entity {
	r.lastID++
	id := r.lastID
	e := &entity.Entity{ID: id, UUID: entity.UUID{byte(id), byte(id >> 8), byte(id >> 16)}, Type: kind, Dim: l.Dim.Key, Body: entity.Body{Pos: geom.Vec3{X: x, Y: 64, Z: z}}}
	e.Next = e.Body
	l.Ents.Add(e)
	return e
}

func (r *rig) moveTo(l *tick.Level, e *entity.Entity, x, z float64) {
	e.Body.Pos.X, e.Body.Pos.Z = x, z
	l.Ents.Moved(e)
}

func (r *rig) join(l *tick.Level, x, z float64, view int32) *client {
	e := r.spawn(l, playerType, x, z)
	c := &client{rig: r, link: &fake.Link{Num: uint32(e.ID)}, body: e, level: l}
	c.Viewer = r.Publisher.Add(c.link, e, view)
	if !r.mute {
		c.Awake()
	}
	c.reset()
	c.Enter(l)
	r.clients = append(r.clients, c)
	return c
}

func (r *rig) leave(c *client) {
	r.Publisher.Remove(c.Viewer)
	c.level.Ents.Remove(c.body.ID, entity.Quit)
	r.clients = slices.DeleteFunc(r.clients, func(o *client) bool { return o == c })
}

// travel takes a client to another level, or into the same again.
func (c *client) travel(to *tick.Level) {
	c.Helper()
	c.Leave()
	c.read()
	if len(c.entities) != 0 {
		c.Fatalf("%d entities are left after leaving", len(c.entities))
	}
	c.reset()
	c.level.Ents.Remove(c.body.ID, entity.ChangedWorld)
	c.level, c.body.Dim = to, to.Dim.Key
	to.Ents.Add(c.body)
	c.Enter(to)
}

// settled publishes until nobody waits for chunks.
func (r *rig) settled() {
	r.Helper()
	for range 500 {
		r.step()
		if !slices.ContainsFunc(r.clients, func(c *client) bool { return c.missing > 0 }) {
			return
		}
	}
	r.Fatal("clients still wait for chunks")
}

// shown is an entity as the client knows it.
type shown struct {
	kind   registry.ID
	uuid   entity.UUID
	pose   pose
	vel    geom.Vec3
	meta   map[uint8]any
	riders []int32
	data   int32
}

// client applies what it gets like the game does and complains about everything the game would stumble over.
type client struct {
	*rig
	*Viewer
	link  *fake.Link
	body  *entity.Entity
	level *tick.Level

	center   *geom.ChunkPos
	chunks   map[geom.ChunkPos]map[geom.BlockPos]registry.State
	fresh    map[geom.ChunkPos]uint64 // the tick a chunk came in
	entities map[int32]*shown
	own      []out.Message // about its own entity
	other    []out.Message
	batch    int // chunks since the start of the batch, -1 outside of one
	batches  int
	silent   bool // does not answer batches
	bytes    int
}

func (c *client) reset() {
	c.center, c.batch = nil, -1
	c.chunks = map[geom.ChunkPos]map[geom.BlockPos]registry.State{}
	c.entities = map[int32]*shown{}
	c.fresh = map[geom.ChunkPos]uint64{}
}

func (c *client) read() {
	c.Helper()
	for _, b := range c.link.Take() {
		c.bytes += len(b)
		for _, m := range c.tape.Read(b) {
			c.take(m)
		}
	}
	if c.batch >= 0 {
		c.Errorf("the batch of client %d has no end", c.link.Num)
	}
}

func (c *client) known(id int32, m out.Message) *shown {
	c.Helper()
	e := c.entities[id]
	if e == nil {
		if id == int32(c.body.ID) {
			c.own = append(c.own, m)
			return &shown{meta: map[uint8]any{}}
		}
		if c.between != nil { // who was hidden after the frame was made may still be in it, which the game does not mind
			return &shown{meta: map[uint8]any{}}
		}
		c.Fatalf("client %d got %T for the unknown entity %d", c.link.Num, m, id)
	}
	return e
}

func (c *client) take(m out.Message) {
	c.Helper()
	switch m := m.(type) {
	case *out.Bundle:
		for _, item := range m.Items {
			c.take(item)
		}
	case *out.Center:
		c.center = &geom.ChunkPos{X: m.X, Z: m.Z}
	case *out.BatchStart:
		if c.batch >= 0 || !c.awake {
			c.Error("a batch inside a batch, or for a client that cannot answer it yet")
		}
		c.batch = 0
	case *publishtest.Chunk:
		if c.batch < 0 && c.awake || c.center == nil || c.between == nil && distance(*c.center, m.Pos) > c.view+3 {
			c.Errorf("chunk %v outside of a batch or too far from %v", m.Pos, c.center)
		}
		if c.batch >= 0 {
			c.batch++
		}
		c.chunks[m.Pos] = map[geom.BlockPos]registry.State{}
		c.fresh[m.Pos] = c.tick.Number
		for p, s := range m.Blocks {
			c.chunks[m.Pos][p] = s
		}
	case *out.BatchEnd:
		if int(m.Chunks) != c.batch || c.batch == 0 {
			c.Errorf("a batch of %d chunks says %d", c.batch, m.Chunks)
		}
		c.batch = -1
		c.batches++
		if !c.silent {
			c.Answered(64)
		}
	case *out.ForgetChunk:
		if c.chunks[m.Pos] == nil {
			c.Errorf("forget the unknown chunk %v", m.Pos)
		}
		delete(c.chunks, m.Pos)
	case *out.BlockChange:
		c.set(m.Pos, m.State)
	case *out.SectionChange:
		for _, x := range m.Cells {
			c.set(blockAt(geom.ChunkPos{X: m.X, Z: m.Z}, m.Y, x.Index), x.State)
		}
	case *out.AddEntity:
		if c.entities[m.ID] != nil || m.ID == int32(c.body.ID) {
			c.Fatalf("client %d got entity %d again", c.link.Num, m.ID)
		}
		c.entities[m.ID] = &shown{kind: m.Type, uuid: m.UUID, vel: m.Vel, data: m.Data, meta: map[uint8]any{},
			pose: poseOf(&entity.Body{Pos: m.Pos, Rot: m.Rot, HeadYaw: m.HeadYaw})}
	case *out.RemoveEntities:
		for _, id := range m.IDs {
			if c.entities[id] == nil {
				c.Errorf("client %d has to remove the unknown entity %d", c.link.Num, id)
			}
			delete(c.entities, id)
		}
	case *out.EntityMove:
		e := c.known(m.ID, m)
		e.pose.ground = m.OnGround
		if m.HasPos {
			e.pose.x, e.pose.y, e.pose.z = e.pose.x+int64(m.DX), e.pose.y+int64(m.DY), e.pose.z+int64(m.DZ)
		}
		if m.HasRot {
			e.pose.yaw, e.pose.pitch = angle(m.Rot.Yaw), angle(m.Rot.Pitch)
		}
	case *out.EntitySync:
		e := c.known(m.ID, m)
		head := e.pose.head
		e.pose = poseOf(&entity.Body{Pos: m.Pos, Rot: m.Rot, OnGround: m.OnGround})
		e.pose.head = head
	case *out.EntityHead:
		c.known(m.ID, m).pose.head = angle(m.Yaw)
	case *out.EntityVelocity:
		c.known(m.ID, m).vel = m.Vel
	case *out.EntityData:
		e := c.known(m.ID, m)
		for _, f := range m.Fields {
			if f.Value == nil {
				delete(e.meta, f.Index)
			} else {
				e.meta[f.Index] = f.Value
			}
		}
	case *out.Passengers:
		c.known(m.ID, m).riders = m.Riders
	case *out.EntityStatus:
		if c.known(m.ID, m); m.ID != int32(c.body.ID) {
			c.other = append(c.other, m)
		}
	default:
		c.other = append(c.other, m)
	}
}

func (c *client) set(p geom.BlockPos, s registry.State) {
	c.Helper()
	blocks := c.chunks[p.Chunk()]
	switch {
	case blocks == nil:
		c.Errorf("block change in the unknown chunk %v", p.Chunk())
	case s == 0:
		delete(blocks, p)
	default:
		blocks[p] = s
	}
}

func beingsOf(l *tick.Level) iter.Seq[*entity.Entity] {
	if x, ok := l.Ents.(*entity.Index); ok {
		return x.All()
	}
	return maps.Values(l.Ents.(*publishtest.Store).Entities)
}

// check compares the client with the server.
func (c *client) check() {
	c.Helper()
	center := c.body.Body.Pos.Chunk()
	if c.center == nil || *c.center != center {
		c.Fatalf("client %d is centered on %v, not %v", c.link.Num, c.center, center)
	}
	view := area{center, c.view}
	for p := range c.chunks {
		if !view.has(p) {
			c.Errorf("client %d still has chunk %v", c.link.Num, p)
		}
	}
	want := map[int32]bool{}
	for e := range beingsOf(c.level) {
		p := e.Body.Pos.Chunk()
		if e == c.body || e.Type == markerType || c.chunks[p] == nil || distance(p, center) > testData().Entities[e.Type].TrackRange || c.Hides(e.UUID) || c.isHiddenSpectator(e) || c.isTooHigh(e) {
			continue
		}
		id := int32(e.ID)
		want[id] = true
		s := c.entities[id]
		if s == nil {
			c.Fatalf("client %d does not know entity %d", c.link.Num, id)
		}
		if real := poseOf(&e.Body); !near(real, s.pose) {
			c.Fatalf("client %d has entity %d at %+v, not %+v", c.link.Num, id, s.pose, real)
		}
		for i, v := range e.Meta {
			if s.meta[uint8(i)] != v {
				c.Fatalf("client %d has %v in field %d of entity %d, not %v", c.link.Num, s.meta[uint8(i)], i, id, v)
			}
		}
	}
	for id := range c.entities {
		if !want[id] {
			c.Fatalf("client %d still knows entity %d", c.link.Num, id)
		}
	}
}

func (c *client) isTooHigh(e *entity.Entity) bool {
	if c.height == nil {
		return false
	}
	most := c.height(c.level, e.Type)
	return most > 0 && math.Abs(e.Body.Pos.Y-c.body.Body.Pos.Y) > float64(most)
}

func (c *client) isHiddenSpectator(e *entity.Entity) bool {
	v := c.bodies[e.ID]
	return v != nil && v.spectator && !c.spectator
}

// near allows for moves that are too small to be sent.
func near(a, b pose) bool {
	x, y, z := a.x-b.x, a.y-b.y, a.z-b.z
	return x*x+y*y+z*z < leastMove && a.yaw == b.yaw && a.pitch == b.pitch && a.head == b.head
}

func count[M out.Message](list []out.Message) (n int) {
	for _, m := range list {
		if _, ok := m.(M); ok {
			n++
		}
	}
	return n
}
