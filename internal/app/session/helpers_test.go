package session

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

var _ server.Players = (*Service)(nil)

const patience10s = 10 * time.Second

// loop runs what was posted when the test says so.
type loop struct {
	tick.Loop
	mu    sync.Mutex
	queue []func()
	wait  func(done <-chan struct{})
}

func (l *loop) Wait(_ context.Context, done <-chan struct{}) error {
	l.wait(done)
	return nil
}

func (l *loop) Post(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queue = append(l.queue, f)
}

// Ask gives f up when ctx ends before its turn, like the engine does.
func (l *loop) Ask(ctx context.Context, f func()) error {
	var begun atomic.Bool
	done := make(chan struct{})
	l.Post(func() {
		if begun.CompareAndSwap(false, true) {
			f()
			close(done)
		}
	})
	select {
	case <-done:
	case <-ctx.Done():
		if begun.CompareAndSwap(false, true) {
			return ctx.Err()
		}
		<-done
	}
	return nil
}

func (l *loop) pump() {
	l.mu.Lock()
	list := l.queue
	l.queue = nil
	l.mu.Unlock()
	for _, f := range list {
		f()
	}
}

const (
	playerType registry.ID = iota
	cowType
)

func testData() *registry.Data {
	d := &registry.Data{
		Version:   registry.Version{Name: "26.4.1", Protocol: 779},
		BiomeSize: 4096,
		States:    make([]registry.StateInfo, 4),
		Entities: []registry.EntityType{
			playerType: {Key: "minecraft:player", TrackRange: 32, Interval: 2},
			cowType:    {Key: "minecraft:cow", TrackRange: 10, Interval: 3},
		},
		EntityEvents: map[string]registry.EntityEvent{},
		Reg:          map[key.Key]*registry.Registry{"minecraft:chat_type": {ByKey: map[key.Key]registry.ID{"minecraft:chat": 3}}},
	}
	d.States[0].Flags = registry.Air
	for level, name := range rankEvents {
		d.EntityEvents[name] = registry.EntityEvent{Number: int8(24 + level)}
	}
	return d
}

// game makes simple players. Saved data is the position and a counter.
type game struct {
	level  *tick.Level
	nether *tick.Level // for tests with two levels
	lastID entity.ID
	deadly bool // every step kills
	spot   func(port.Profile) geom.Vec3
	step   func(e *entity.Entity, by geom.Vec3) Step
	floats bool
	mode   int8
	force  func(*Player) int8
	enters func(*entity.Entity) // while a player comes into the world
	moved  atomic.Int32
	broken bool
	cursed entity.ID // whose data cannot be collected
	land   []func()  // that is on its way, unless it is nil
}

func (g *game) Create(p port.Profile, saved *nbt.Compound) (Avatar, error) {
	if g.broken {
		return Avatar{}, errors.New("broken data")
	}
	g.lastID++
	e := &entity.Entity{ID: g.lastID, UUID: p.ID, Type: playerType, Meta: []any{nil, int32(300)}, Extra: nbt.NewCompound()}
	at := Place{Level: g.level, Pos: geom.Vec3{X: 8, Y: 64, Z: 8}}
	if g.spot != nil {
		at.Pos = g.spot(p)
	}
	if x, ok := saved.Float64("x"); ok {
		at.Pos.X = x
	}
	if visits, ok := saved.Int32("visits"); ok {
		e.Extra.Put("visits", visits+1)
	} else {
		e.Extra.Put("visits", int32(1))
	}
	return Avatar{Body: e, At: at, Mode: g.mode, Previous: -1, Force: g.force}, nil
}

func (g *game) Place(*nbt.Compound) Place {
	return Place{Level: g.level, Pos: geom.Vec3{X: 8, Y: 64, Z: 8}}
}

func (g *game) Approach(_ Place, done func()) {
	if g.land != nil {
		g.land = append(g.land, done)
		return
	}
	done()
}

func (g *game) Save(e *entity.Entity) *nbt.Compound {
	if g.cursed != 0 && e.ID == g.cursed {
		panic("the entity is broken")
	}
	visits, _ := e.Extra.Int32("visits")
	return nbt.NewCompound().Put("x", e.Body.Pos.X).Put("visits", visits)
}

func (g *game) Own(e *entity.Entity, dst []out.Message) []out.Message {
	return append(dst, &out.Abilities{}, &out.Health{Health: 20})
}
func (g *game) Configure(*entity.Entity, in.Settings) {}

// Step knows no blocks but a floor at the height where everybody starts.
func (g *game) Step(_ *tick.Level, e *entity.Entity, by geom.Vec3) Step {
	if g.step != nil {
		return g.step(e, by)
	}
	if y := e.Body.Pos.Y; y >= floor {
		by.Y = max(by.Y, floor-y)
	}
	return Step{Got: by, Loaded: true}
}

func (g *game) Strolls() bool { return g.step == nil && !g.deadly }

func (g *game) Stroll(_ int, l *tick.Level, e *entity.Entity, to geom.Vec3, r geom.Rot) (ok, crosses bool) {
	if !g.Rests(0, l, e) || !e.Body.OnGround || to.Y != e.Body.Pos.Y || l.Blocks.Column(to.Chunk()) == nil {
		return false, false
	}
	g.moved.Add(1)
	g.edit(e, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw = to, r, r.Yaw })
	return true, true
}
func (g *game) Strolled(e *entity.Entity) { g.levelOf(e).Ents.Moved(e) }
func (g *game) Rests(_ int, _ *tick.Level, e *entity.Entity) bool {
	return g.step == nil && e.Body.Pos.Y == floor
}

func (g *game) Stands(l *tick.Level, e *entity.Entity, depth float64) bool {
	s := g.Step(l, e, geom.Vec3{Y: -depth})
	return !s.Loaded || s.Stuck || s.Got.Y > -depth
}
func (g *game) Floats(*tick.Level, *entity.Entity) bool { return g.floats }
func (*game) Hurries(*tick.Level, *entity.Entity) bool  { return true }

func (g *game) Join(e *entity.Entity, at Place) {
	g.edit(e, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw = at.Pos, at.Rot, at.Rot.Yaw })
	e.Dim = at.Level.Dim.Key
	at.Level.Ents.Add(e)
	if g.enters != nil {
		g.enters(e)
	}
}

func (g *game) Move(e *entity.Entity, to Place) *tick.Level {
	if e.Dim != to.Level.Dim.Key {
		g.levelOf(e).Ents.Remove(e.ID, entity.ChangedWorld)
		g.Join(e, to)
		return to.Level
	}
	g.edit(e, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw = to.Pos, to.Rot, to.Rot.Yaw })
	to.Level.Ents.Moved(e)
	return to.Level
}

func (g *game) Leave(e *entity.Entity) { g.levelOf(e).Ents.Remove(e.ID, entity.Quit) }

func (g *game) Rouse(*entity.Entity) {}

func (g *game) Departs(e *entity.Entity) bool { g.Free(e); return true }

func (g *game) Free(e *entity.Entity) {
	ents := g.levelOf(e).Ents
	if v := ents.ByID(e.Vehicle); v != nil {
		v.Riders = slices.DeleteFunc(slices.Clone(v.Riders), func(id entity.ID) bool { return id == e.ID })
	}
	e.Vehicle = 0
}

func (g *game) Look(e *entity.Entity, r geom.Rot) {
	g.edit(e, func(b *entity.Body) { b.Rot, b.HeadYaw = r, r.Yaw })
}

func (g *game) Walk(e *entity.Entity, to geom.Vec3, ground bool) bool {
	g.moved.Add(1)
	g.edit(e, func(b *entity.Body) { b.Pos, b.OnGround = to, ground })
	g.levelOf(e).Ents.Moved(e)
	return !g.deadly
}

func (g *game) edit(e *entity.Entity, change func(*entity.Body)) {
	change(&e.Body)
	change(&e.Next)
}

func (g *game) levelOf(e *entity.Entity) *tick.Level {
	if g.nether != nil && e.Dim == g.nether.Dim.Key {
		return g.nether
	}
	return g.level
}

const floor = 64

type worlds struct{}

func (worlds) Login(l *tick.Level) out.Login {
	return out.Login{Worlds: []key.Key{l.Dim.Key}, Spawn: out.Spawn{World: l.Dim.Key, SeaLevel: 63}}
}
func (worlds) Scene(l *tick.Level, dst []out.Message) []out.Message {
	return append(dst, &out.Border{}, &out.Time{}, &out.SpawnPoint{World: l.Dim.Key})
}

type commands struct {
	lines    []string
	suggests []string
	run      func(p *Player, line string)
}

func (c *commands) Run(p *Player, line string) {
	c.lines = append(c.lines, p.Login()+": "+line)
	if c.run != nil {
		c.run(p, line)
	}
}
func (c *commands) Suggest(_ *Player, line string) (int, []out.Suggestion) {
	c.suggests = append(c.suggests, line)
	return text.Units(line[:strings.LastIndexByte(line, ' ')+1]), []out.Suggestion{{Text: "built-in"}}
}
func (c *commands) Tree(*Player) *out.Commands { return &out.Commands{} }

// events is a plugin that a test can program.
type events struct {
	NoEvents
	ping        func(context.Context)
	preLogin    func(port.LoginAttempt, *port.Admission) error
	login       func(port.LoginAttempt, *port.Admission)
	settling    func(*Player, *Place)
	joined      func(*Player, *text.Text)
	left        func(*Player, *text.Text)
	kicking     func(*Player, *text.Text) bool
	moving      func(*Player, *Place) bool
	teleporting func(*Player, *Place, string) bool
	changed     func(*Player, *tick.Level)
	command     func(*Player, *string) bool
	chatting    func(context.Context, *Player, *Said) error
	completing  func(context.Context, string, *Completion) error
	configuring func(context.Context, *Visitor) error
	arriving    func(*Visitor, Place) (func(*Place), text.Text, error)
	heard       func(*Visitor, in.Message)
	departed    func(*Visitor, bool)
}

func (e *events) Configuring(ctx context.Context, v *Visitor) error {
	if e.configuring == nil {
		return nil
	}
	return e.configuring(ctx, v)
}
func (e *events) Arriving(_ context.Context, v *Visitor, _ bool, find func() (Place, error)) (func(*Place), text.Text, error) {
	if e.arriving == nil {
		return nil, text.Text{}, nil
	}
	at, err := find()
	if err != nil {
		return nil, text.Text{}, err
	}
	return e.arriving(v, at)
}
func (e *events) Heard(v *Visitor, m in.Message) {
	if e.heard != nil {
		e.heard(v, m)
	}
}
func (e *events) Departed(v *Visitor, joined bool) {
	if e.departed != nil {
		e.departed(v, joined)
	}
}

func (e *events) Ping(ctx context.Context, _ port.StatusQuery, _ *port.StatusReply) {
	if e.ping != nil {
		e.ping(ctx)
	}
}
func (e *events) Greeter() func(context.Context, *port.Greeting) (bool, error) { return nil }
func (e *events) PreLogin(_ context.Context, a port.LoginAttempt, v *port.Admission) error {
	if e.preLogin == nil {
		return nil
	}
	return e.preLogin(a, v)
}
func (e *events) Login(_ context.Context, a port.LoginAttempt, v *port.Admission) {
	if e.login != nil {
		e.login(a, v)
	}
}
func (e *events) Settling(p *Player, to *Place) {
	if e.settling != nil {
		e.settling(p, to)
	}
}
func (e *events) Joined(p *Player, m *text.Text) {
	if e.joined != nil {
		e.joined(p, m)
	}
}
func (e *events) Left(p *Player, m *text.Text) {
	if e.left != nil {
		e.left(p, m)
	}
}
func (e *events) Changed(p *Player, from *tick.Level) {
	if e.changed != nil {
		e.changed(p, from)
	}
}
func (e *events) Kicking(p *Player, why *text.Text) bool {
	return e.kicking == nil || e.kicking(p, why)
}
func (e *events) Moving(p *Player, to *Place) bool     { return e.moving == nil || e.moving(p, to) }
func (e *events) Follows() bool                        { return e.moving != nil }
func (e *events) Command(p *Player, line *string) bool { return e.command == nil || e.command(p, line) }
func (e *events) Teleporting(p *Player, to *Place, why string) bool {
	return e.teleporting == nil || e.teleporting(p, to, why)
}
func (e *events) Chatting(ctx context.Context, p *Player, s *Said) error {
	if e.chatting == nil {
		return nil
	}
	return e.chatting(ctx, p, s)
}
func (e *events) Completing(ctx context.Context, _ *Player, line string, c *Completion) error {
	if e.completing == nil {
		return nil
	}
	return e.completing(ctx, line, c)
}

type tickets struct {
	open          map[uint32]bool
	loaded, alive int32 // what was asked for last
}

func (t *tickets) View(id uint32, _ *tick.Level, _ geom.ChunkPos, loaded, alive int32, _ bool) {
	t.open[id], t.loaded, t.alive = true, loaded, alive
}
func (t *tickets) Forget(id uint32) { delete(t.open, id) }

type network struct{}

func (network) Flush(int, []port.Link)                 {}
func (network) Dispatch()                              {}
func (network) Serve(context.Context, port.Door) error { return nil }

type looks struct{}

func (looks) Data(*entity.Entity) int32                                 { return 0 }
func (looks) Details(_ *entity.Entity, dst []out.Message) []out.Message { return dst }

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

// find returns the first line that contains part.
func (l *testLog) find(part string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.lines {
		if strings.Contains(line, part) {
			return line
		}
	}
	return ""
}

func (l *testLog) has(part string) bool { return l.find(part) != "" }

func (l *testLog) count(part string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Count(strings.Join(l.lines, "\n"), part)
}

// players is a store that a test can break or block.
type players struct {
	fake.Players
	fail  atomic.Bool
	loads atomic.Int32
	panic func(id [16]byte) bool
	block chan struct{}
	saves atomic.Int32
	last  map[string]string // by the present name
}

func (p *players) LastName(id [16]byte) string {
	for now, last := range p.last {
		if profile(now).ID == id {
			return last
		}
	}
	return ""
}

func (p *players) Load(ctx context.Context, id [16]byte) (*nbt.Compound, error) {
	if p.fail.Load() {
		return nil, errors.New("disk is broken")
	}
	p.loads.Add(1)
	return p.Players.Load(ctx, id)
}

func (p *players) Save(ctx context.Context, id [16]byte, data *nbt.Compound) error {
	if p.block != nil {
		<-p.block
	}
	if p.fail.Load() {
		return errors.New("disk is full")
	}
	if p.panic != nil && p.panic(id) {
		panic("the data cannot be written")
	}
	p.saves.Add(1)
	return p.Players.Save(ctx, id, data)
}

// rig is a small server whose ticks the test runs.
type rig struct {
	testing.TB
	*Service
	loop        *loop
	game        *game
	commands    *commands
	plugin      *events
	tape        *publishtest.Tape
	tickets     *tickets
	store       *players
	log         *testLog
	access      Access
	slots       world.Slots
	tick        tick.Tick
	input, ends []tick.Serial
	batches     []tick.Batch
	time        atomic.Int64
	links       uint32
}

func (r *rig) AddInput(s tick.Serial)  { r.input = append(r.input, s) }
func (r *rig) AddEnd(s tick.Serial)    { r.ends = append(r.ends, s) }
func (r *rig) AddPublish(b tick.Batch) { r.batches = append(r.batches, b) }

func plainText(t text.Text) string {
	switch v := t.Value.(type) {
	case string:
		return v
	case *nbt.Compound:
		s, _ := v.String("text")
		if k, ok := v.String("translate"); ok {
			s += k
		}
		if with, ok := v.List("with"); ok {
			for _, a := range with.Items {
				s += " " + plainText(text.Text{Value: a})
			}
		}
		return s
	}
	return ""
}

func newRig(tb testing.TB, change func(*Options)) *rig {
	tb.Helper()
	r := &rig{TB: tb, loop: &loop{}, game: &game{}, commands: &commands{}, plugin: &events{}, tape: &publishtest.Tape{Protocol: 779},
		tickets: &tickets{open: map[uint32]bool{}}, store: &players{}, log: &testLog{}}
	r.access = Access{Ops: &fake.Access{}, Whitelist: &fake.Access{}, Bans: &fake.Access{}, AddressBans: &fake.Access{}}
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { arena.Close() })
	r.slots = arena
	data := testData()
	pub := publish.New(publish.Options{Data: data, Codec: r.tape, Framer: publishtest.Plain{}, Network: network{}, Looks: looks{}, Chunks: r.tickets, Workers: 4, Log: r.log})
	pub.Attach(r)
	o := Options{Loop: r.loop, Now: func() time.Duration { return time.Duration(r.time.Load()) }, Data: data, Publisher: pub,
		Encode: func(m out.Message) ([]byte, error) { return r.tape.Append(nil, m) }, Store: r.store, Access: r.access,
		Game: r.game, Worlds: worlds{}, Commands: r.commands, Events: r.plugin, Plain: plainText, Log: r.log,
		Settings: Settings{MOTD: text.Plain("hello"), Max: 20, View: 4, Simulation: 4}}
	if change != nil {
		change(&o)
	}
	r.Service = New(o)
	r.Service.Attach(r)
	r.game.level = r.addLevel("minecraft:overworld")
	r.Accept(true)
	return r
}

func (r *rig) addLevel(name key.Key) *tick.Level {
	r.Helper()
	states, err := world.NewStates(testData())
	if err != nil {
		r.Fatal(err)
	}
	d := &world.Dimension{Key: name, Sections: 1}
	if err := d.Bind(r.slots, states); err != nil {
		r.Fatal(err)
	}
	w := world.New(d)
	for x := int32(-7); x <= 7; x++ {
		for z := int32(-7); z <= 7; z++ {
			c := d.NewColumn(geom.ChunkPos{X: x, Z: z})
			if err := w.Add(c); err != nil {
				r.Fatal(err)
			}
			c.Relit()
		}
	}
	l := &tick.Level{Index: int16(len(r.tick.Levels)), Dim: d, Blocks: w, Ents: publishtest.NewStore()}
	r.tick.Levels = append(r.tick.Levels, l)
	return l
}

func (r *rig) run(s tick.Serial) {
	if a, ok := s.(tick.Ahead); ok {
		for i := range a.Items(&r.tick) {
			a.Ahead(&r.tick, 0, i)
		}
	}
	s.Run(&r.tick)
}

// step runs one tick.
func (r *rig) step() {
	r.tick.Number++
	r.loop.pump()
	for _, s := range r.input {
		r.run(s)
	}
	for _, b := range r.batches {
		for i := range b.Items(&r.tick) {
			b.Run(&r.tick, 0, i)
		}
		if s, ok := b.(tick.Settled); ok {
			s.Settle(&r.tick)
		}
	}
	for _, s := range r.ends {
		r.run(s)
	}
}

func (r *rig) steps(n int) {
	for range n {
		r.step()
	}
}

// until runs ticks, a little apart, until something has happened.
func (r *rig) until(what string, done func() bool) {
	r.Helper()
	for end := time.Now().Add(patience10s); !done(); time.Sleep(100 * time.Microsecond) {
		if time.Now().After(end) {
			r.Fatalf("timeout: %s", what)
		}
		r.step()
	}
}

// during runs ticks until f, which waits for the tick goroutine, has returned.
func (r *rig) during(f func()) {
	r.Helper()
	var done atomic.Bool
	go func() { defer done.Store(true); f() }()
	r.until("a call", done.Load)
}

func profile(name string) port.Profile {
	var id [16]byte
	copy(id[:], name)
	return port.Profile{ID: id, Name: name}
}

func (r *rig) attempt(name string) port.LoginAttempt {
	r.links++
	return port.LoginAttempt{Profile: profile(name), Remote: netip.AddrPortFrom(netip.AddrFrom4([4]byte{10, 0, 0, 1}), uint16(r.links))}
}

func (r *rig) admit(a port.LoginAttempt) (v port.Admission) {
	r.Helper()
	r.during(func() {
		var err error
		if v, err = r.Admit(context.Background(), a); err != nil {
			r.Error(err)
		}
	})
	return v
}

// client is a player with its connection.
type client struct {
	*rig
	*Player
	link *fake.Link
	ctx  context.Context
	got  []out.Message
	seen int // messages of got that a test has looked at
}

func (r *rig) connect(ctx context.Context, a port.LoginAttempt, settings in.Settings) (*client, error) {
	r.Helper()
	c := &client{rig: r, link: &fake.Link{Num: r.links, Addr: a.Remote}, ctx: ctx}
	var err error
	r.during(func() {
		var inbox port.Inbox
		inbox, err = r.Join(ctx, c.link, port.Player{Profile: a.Profile, Settings: settings, Brand: "vanilla"})
		if err == nil {
			c.Player = inbox.(*Player)
		}
	})
	return c, err
}

func (r *rig) join(name string) *client {
	r.Helper()
	a := r.attempt(name)
	if v := r.admit(a); !v.OK {
		r.Fatalf("%s was refused: %s", name, plainText(v.Reason))
	}
	c, err := r.connect(context.Background(), a, in.Settings{ViewDistance: 10, Listed: true})
	if err != nil {
		r.Fatal(err)
	}
	return c
}

// ready joins and does what a client does until it shows the world.
func (r *rig) ready(name string) *client {
	r.Helper()
	c := r.join(name)
	r.step()
	c.confirm()
	c.push(in.Loaded{})
	r.step()
	c.read()
	return c
}

func (c *client) push(list ...in.Message) {
	c.Helper()
	for _, m := range list {
		if err := c.Push(m); err != nil {
			c.Fatal(err)
		}
	}
}

// read returns what came since the last call.
func (c *client) read() []out.Message {
	c.got = append(c.got, c.tape.Read(c.link.Take()...)...)
	list := c.got[c.seen:]
	c.seen = len(c.got)
	return list
}

func pick[M out.Message](list []out.Message) (found []M) {
	for _, m := range list {
		if x, ok := m.(M); ok {
			found = append(found, x)
		}
	}
	return found
}

// confirm answers all teleports that came.
func (c *client) confirm() {
	c.Helper()
	c.got = append(c.got, c.tape.Read(c.link.Take()...)...)
	if list := pick[*out.Position](c.got); len(list) > 0 {
		last := list[len(list)-1]
		at := c.Body().Body
		c.push(in.TeleportDone{ID: last.ID, Pos: at.Pos, Rot: at.Rot})
	}
}

func (c *client) moveTo(x, y, z float64) {
	c.Helper()
	c.push(in.Move{Pos: geom.Vec3{X: x, Y: y, Z: z}, HasPos: true, OnGround: true}, in.TickEnd{})
}

func (c *client) pos() geom.Vec3 { return c.Body().Body.Pos }

func (c *client) ended() string {
	reason, closed := c.link.Closed()
	if !closed {
		return ""
	}
	return plainText(reason)
}

func (r *rig) checkEmpty() {
	r.Helper()
	r.until("the last goodbye", func() bool { return len(r.passage.out) == 0 && !r.passage.posted })
	r.until("saving", func() bool {
		r.saves.mu.Lock()
		defer r.saves.mu.Unlock()
		return len(r.saves.pending)+len(r.saves.writing) == 0
	})
	r.passes.mu.Lock()
	defer r.passes.mu.Unlock()
	if n := len(r.Service.players) + len(r.byBody) + len(r.byID) + len(r.Players()) + len(r.tickets.open) + len(r.passes.list) + len(r.passes.joining); n != 0 {
		r.Errorf("left behind: %d players, %d bodies, %d tickets, %d passes, %d joining", len(r.Service.players), len(r.byBody), len(r.tickets.open), len(r.passes.list), len(r.passes.joining))
	}
	for _, l := range r.tick.Levels {
		if n := len(l.Ents.(*publishtest.Store).Entities); n != 0 {
			r.Errorf("%d entities are left in %s", n, l.Dim.Key)
		}
	}
}

// nobody is a connection that only has an address.
type nobody struct {
	fake.Link
	remote netip.AddrPort
}

func (n *nobody) Remote() netip.AddrPort { return n.remote }

func waitFor(t testing.TB, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(patience10s); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timeout: %s", what)
		}
	}
}
