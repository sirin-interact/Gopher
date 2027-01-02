package plugapi

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const waitLimit = 20 * time.Second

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

// gone is what the plugins heard about an entity in the end.
type gone struct {
	id   int32
	why  Why
	last EntityInfo

	health, maxHealth float64
}

// host is a plugin host whose plugins are functions of the test. What the core tells it is kept in order.
type host struct {
	generators map[string]string
	fake.Plugins
	lost     error
	log      []string // everything it was told, and the names of events
	worlds   []WorldInfo
	players  []PlayerInfo
	gone     []gone
	done     map[int64]bool
	ops      map[[16]byte]bool
	command  func(sender int32, line string) bool
	complete func(sender int32, line string) []string
	tree     func(p int32) []Node
}

var _ Host = (*host)(nil)

// A lost host refuses every event, as the server package and the bridge do together.
func (h *host) Wants(k event.Kind) bool { return h.lost != nil || h.Plugins.Wants(k) }

func (h *host) Fire(e event.Event) {
	if h.lost != nil {
		event.Refuse(e)
		return
	}
	h.Plugins.Fire(e)
}

func (h *host) FireAsync(ctx context.Context, e event.Event) error {
	if h.lost != nil {
		event.Refuse(e)
		return h.lost
	}
	return h.Plugins.FireAsync(ctx, e)
}

func (h *host) note(format string, args ...any) { h.log = append(h.log, fmt.Sprintf(format, args...)) }

func (h *host) Boot([]byte, string, string) error            { return h.lost }
func (h *host) Heartbeat(int64) error                        { return h.lost }
func (h *host) Discover([]PackInfo) (d Discovery, err error) { return d, h.lost }
func (h *host) Fits(int32, item.Stack) (bool, error)         { return false, h.lost }
func (h *host) Compose([]byte, bool) ([]byte, error)         { return nil, h.lost }
func (h *host) Disable() error                               { return h.lost }
func (h *host) Enable(bool) error                            { return h.lost }
func (h *host) Load() ([]string, error)                      { return nil, h.lost }
func (h *host) Turn() error                                  { return h.lost }
func (h *host) Dump() error                                  { return h.lost }

func (h *host) Command(sender int32, line string) (bool, error) {
	if h.lost != nil || h.command == nil {
		return false, h.lost
	}
	return h.command(sender, line), nil
}

func (h *host) Complete(sender int32, line string) ([]string, error) {
	if h.lost != nil || h.complete == nil {
		return nil, h.lost
	}
	return h.complete(sender, line), nil
}

func (h *host) Tree(p int32) ([]Node, error) {
	if h.lost != nil || h.tree == nil {
		return nil, h.lost
	}
	return h.tree(p), nil
}

func (h *host) WorldAdded(w WorldInfo) error {
	h.worlds = append(h.worlds, w)
	h.note("world %s", w.Name)
	return h.lost
}
func (h *host) WorldRemoved(w int32) error {
	h.note("no world %d", w)
	return h.lost
}

func (h *host) Generator(key, name, wanted string) (*string, error) {
	under, ok := h.generators[wanted]
	if h.lost != nil || !ok {
		return nil, h.lost
	}
	h.note("generator %s for %s %s", wanted, key, name)
	return &under, nil
}

func (h *host) SignCommand(int32, geom.BlockPos, bool, string) (*string, error) { return nil, h.lost }

func (h *host) PlayerAdded(p PlayerInfo) error {
	h.players = append(h.players, p)
	h.note("player %s", p.Name)
	return h.lost
}

func (h *host) EntityGone(id int32, why Why, last EntityInfo, health, maxHealth float64) error {
	if h.lost == nil {
		h.gone = append(h.gone, gone{id, why, last, health, maxHealth})
		h.note("gone %v", why)
	}
	return h.lost
}

func (h *host) Done(token int64, ok bool) error {
	h.done[token] = ok
	h.note("done %d", token)
	return h.lost
}

func (h *host) OpChanged(id [16]byte, on bool) error {
	h.ops[id] = on
	return h.lost
}

// track writes down when an event comes.
func (h *host) track(name string, kinds ...event.Kind) {
	for _, k := range kinds {
		h.On(k, func(event.Event) { h.note("%s", name) })
	}
}

// archive is a disk with stone below y 0 and nothing above it. Chunks from x 50 on were never made.
type archive struct {
	r    *rig
	mu   sync.Mutex
	mobs map[geom.ChunkPos][]*nbt.Compound
	slow chan struct{} // new chunks wait until it is closed, nil when they do not
}

const unmade = 50

func (c *archive) Generate(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if c.slow != nil && p.X >= unmade {
		<-c.slow
	}
	col := d.NewColumn(p)
	var stone [world.Volume]uint16
	for i := range stone {
		stone[i] = uint16(c.r.state("minecraft:stone"))
	}
	if err := col.Fill(1, &stone); err != nil {
		return nil, nil, err
	}
	col.Status = world.Full
	col.BuildHeights()
	return col, nil, nil
}

func (c *archive) Load(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if p.X >= unmade {
		return nil, nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	col, _, err := c.Generate(ctx, d, p)
	return col, c.mobs[p], err
}

func (c *archive) Freeze(col *world.Column, mobs []*nbt.Compound) *world.Image {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mobs[col.Pos] = mobs
	return &world.Image{Pos: col.Pos, Dim: col.Dim, Rev: col.Rev}
}
func (*archive) Save(context.Context, []*world.Image) error   { return nil }
func (*archive) Sync(context.Context, *world.Dimension) error { return nil }
func (*archive) Hold(*world.Dimension, bool)                  {}
func (*archive) Return(context.Context, *world.Dimension, uint64) (more bool, err error) {
	return false, nil
}
func (*archive) Abandon(*world.Dimension) {}
func (*archive) Close() error             { return nil }

// herds moves the entities of chunks between the levels and their saved form.
type herds struct{ *rig }

func (h herds) AddLevel(l *tick.Level) {
	h.levels = append(h.levels, l)
	h.entities.AddLevel(l)
}

func (h herds) Load(l *tick.Level, p geom.ChunkPos, saved []*nbt.Compound) {
	h.api.ContainersBack(l, p)
	for _, c := range saved {
		if err := h.entities.Enter(ok(h.entities.Load(c)), l); err != nil {
			panic(err)
		}
	}
}

func (h herds) each(l *tick.Level, p geom.ChunkPos, f func(*entity.Entity)) {
	for _, e := range slices.Clone(l.Ents.InChunk(p)) {
		if _, player := e.Logic.(*entities.Player); !player {
			f(e)
		}
	}
}

func (h herds) Freeze(l *tick.Level, p geom.ChunkPos) (list []*nbt.Compound) {
	h.each(l, p, func(e *entity.Entity) { list = append(list, h.entities.Save(e)) })
	return list
}

func (h herds) Unload(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	list := h.Freeze(l, p)
	h.each(l, p, func(e *entity.Entity) { l.Ents.Remove(e.ID, entity.Unloaded) })
	return list
}

func (h herds) Hold(*tick.Level, bool) {}

func (h herds) Stale(func(int16, geom.ChunkPos)) {}

// masonry changes blocks and asks the plugins about the neighbours, as far as the tests need it.
type masonry struct {
	r      *rig
	saved  map[geom.BlockPos]*nbt.Compound
	chests map[geom.BlockPos][]*inventory.Inventory
	blasts int
	blown  func() // hears of explosions

	writers   map[geom.BlockPos]entity.UUID // of signs
	reactions []registry.State
}

func (m *masonry) Set(l *tick.Level, at geom.BlockPos, s registry.State, physics bool) bool {
	old, _ := l.Blocks.Set(at, s)
	if physics && m.r.host.Wants(event.KindBlockPhysics) {
		m.r.host.Fire(&event.BlockPhysics{W: int32(l.Index), Block: at, Changed: s, From: at})
	}
	return old != s
}

func (m *masonry) SetAll(l *tick.Level, changes []BlockSet, physics bool) (n int) {
	for _, c := range changes {
		if m.Set(l, geom.BlockPos{X: c.X, Y: c.Y, Z: c.Z}, c.S, physics) {
			n++
		}
	}
	return n
}

func (m *masonry) Edit(_ *tick.Level, c *world.Column, section int, cells *[world.Volume]uint16) bool {
	n, ok := c.Replace(section, cells)
	return n > 0 && ok
}

func (m *masonry) React(_ *tick.Level, _ *world.Column, _ int, cells *world.Cells, olds *[world.Volume]uint16, _, _ bool) {
	cells.Each(func(i int) { m.reactions = append(m.reactions, registry.State(olds[i])) })
}

func (m *masonry) Notices() []byte { return make([]byte, len(m.r.data.States)) }

func (m *masonry) Unsettled() bool { return false }

func (m *masonry) Fit(_ *tick.Level, _ geom.BlockPos, s registry.State) registry.State { return s }

func (m *masonry) Saved(_ *tick.Level, at geom.BlockPos) *nbt.Compound { return m.saved[at] }

func (m *masonry) Writer(_ *tick.Level, at geom.BlockPos) entity.UUID { return m.writers[at] }

func (m *masonry) Lend(_ *tick.Level, at geom.BlockPos, who entity.UUID) bool {
	m.writers = map[geom.BlockPos]entity.UUID{at: who}
	return true
}

func (m *masonry) SetSaved(_ *tick.Level, at geom.BlockPos, data *nbt.Compound) bool {
	if m.saved[at] == nil {
		return false
	}
	m.saved[at] = data
	return true
}

func (m *masonry) Break(l *tick.Level, at geom.BlockPos, _ item.Stack, _ bool) bool {
	return m.Set(l, at, 0, true)
}

func (m *masonry) Drops(l *tick.Level, at geom.BlockPos, _ item.Stack, _ bool, _ *entity.Entity) []item.Stack {
	if s, _ := l.Blocks.Get(at); s == 0 {
		return nil
	}
	return []item.Stack{{Item: m.r.item("minecraft:stone"), Count: 1}}
}

func (m *masonry) Explode(_ *tick.Level, _ geom.Vec3, power float32, _, _ bool, _ *entity.Entity, _ bool) bool {
	if m.blasts++; m.blown != nil {
		m.blown()
	}
	return power > 0
}

func (m *masonry) EnchantingPower(*tick.Level, geom.BlockPos) int32 { return 15 }

func (m *masonry) Held(l *tick.Level, at geom.BlockPos) *inventory.Inventory {
	if half := m.Inventory(l, at, false); len(half) > 0 {
		return half[0]
	}
	return nil
}

func (m *masonry) Inventory(_ *tick.Level, at geom.BlockPos, whole bool) []*inventory.Inventory {
	parts := m.chests[at]
	if len(parts) > 1 && !whole {
		return parts[:1]
	}
	return parts
}

// person is a player with a screen, the way the game keeps them.
type person struct {
	r       *rig
	body    *entities.Player
	session *session.Player
	screen  *container.Screen
}

func (p *person) Send(m out.Message) {
	if p.session != nil {
		p.session.Viewer().Send(m)
	}
}
func (p *person) Drop(x item.Stack)    { p.r.entities.Throw(p.body, x) }
func (p *person) Held() int            { return p.body.Held }
func (p *person) Creative() bool       { return p.body.Abilities.Instabuild }
func (p *person) Spectator() bool      { return p.body.Mode == entities.Spectator || p.body.Dead() }
func (p *person) Levels() int32        { return p.body.XP.Level }
func (p *person) AddLevels(n int32)    { p.r.entities.AddLevels(p.body, n) }
func (p *person) Reward(int32)         {}
func (p *person) Rand() enchant.Rand   { return enchant.NewSeeded(1) }
func (p *person) EnchantSeed() int32   { return 0 }
func (p *person) SetEnchantSeed(int32) {}

// player is a person as commands see it.
type player struct{ *person }

func (p player) May(level int, permission string) bool { return p.session.May(level, permission) }
func (p player) Name() text.Text                       { return p.session.Name() }
func (p player) Send(t text.Text)                      { p.session.Send(t) }
func (p player) Login() string                         { return p.session.Login() }
func (p player) Body() *entity.Entity                  { return p.body.Entity }
func (p player) Mode() uint8                           { return p.session.Mode() }
func (p player) Level() int32                          { return p.body.XP.Level }
func (p player) Addr() netip.Addr                      { return p.session.Addr() }

// bodies owns the entities of players for the sessions.
type bodies struct{ *rig }

func (b bodies) Create(who port.Profile, saved *nbt.Compound) (session.Avatar, error) {
	carried := inventory.New(b.items, inventory.PlayerSize)
	p := &person{r: b.rig, body: b.entities.NewPlayer(who.ID, who.Name, carried, entities.Survival)}
	p.body.Ender = inventory.New(b.items, 27)
	p.body.Client, p.screen = p, container.NewScreen(b.book, p, carried, b.api.Windows(p.body))
	at := entities.Place{Level: b.levels[0], Pos: geom.Vec3{X: 8.5, Y: 0, Z: 8.5}}
	if saved != nil {
		if was := b.entities.LoadPlayer(p.body, saved); was.Level != nil {
			at = was
		}
	}
	b.people[p.body.ID] = p
	return session.Avatar{Body: p.body.Entity, At: session.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot}, Mode: int8(p.body.Mode), Previous: -1}, nil
}

func (b bodies) Place(*nbt.Compound) session.Place {
	return session.Place{Level: b.levels[0], Pos: geom.Vec3{X: 8.5, Y: 0, Z: 8.5}}
}

func (b bodies) of(e *entity.Entity) *person         { return b.people[e.ID] }
func (b bodies) Save(e *entity.Entity) *nbt.Compound { return b.entities.SavePlayer(b.of(e).body) }

func (b bodies) Join(e *entity.Entity, at session.Place) {
	b.of(e).session = b.sessions.Of(e.ID)
	b.entities.Join(b.of(e).body, entities.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot})
}

func (b bodies) Move(e *entity.Entity, to session.Place) *tick.Level {
	return b.entities.Level(b.entities.Move(e, entities.Place{Level: to.Level, Pos: to.Pos, Rot: to.Rot}))
}
func (b bodies) Leave(e *entity.Entity)            { b.entities.Leave(b.of(e).body) }
func (b bodies) Free(e *entity.Entity)             { b.entities.Free(e) }
func (b bodies) Departs(e *entity.Entity) bool     { return b.entities.Departs(e) }
func (b bodies) Rouse(*entity.Entity)              {}
func (b bodies) Look(e *entity.Entity, r geom.Rot) { b.entities.Look(e, r) }
func (b bodies) Walk(e *entity.Entity, to geom.Vec3, ground bool) bool {
	return b.entities.Walk(b.of(e).body, to, ground)
}
func (bodies) Step(_ *tick.Level, _ *entity.Entity, by geom.Vec3) session.Step {
	return session.Step{Got: by, Loaded: true}
}
func (bodies) Approach(_ session.Place, done func())            { done() }
func (bodies) Stands(*tick.Level, *entity.Entity, float64) bool { return false }
func (bodies) Strolls() bool                                    { return false }
func (bodies) Stroll(int, *tick.Level, *entity.Entity, geom.Vec3, geom.Rot) (ok, crosses bool) {
	return false, false
}
func (bodies) Strolled(*entity.Entity)                                   {}
func (bodies) Rests(int, *tick.Level, *entity.Entity) bool               { return false }
func (bodies) Floats(*tick.Level, *entity.Entity) bool                   { return true }
func (bodies) Hurries(*tick.Level, *entity.Entity) bool                  { return true }
func (bodies) Own(_ *entity.Entity, dst []out.Message) []out.Message     { return dst }
func (b bodies) Configure(*entity.Entity, in.Settings)                   {}
func (bodies) Login(*tick.Level) out.Login                               { return out.Login{} }
func (bodies) Scene(_ *tick.Level, dst []out.Message) []out.Message      { return dst }
func (bodies) Data(*entity.Entity) int32                                 { return 0 }
func (bodies) Details(_ *entity.Entity, dst []out.Message) []out.Message { return dst }

type mouth struct{ *rig }

func (m mouth) source(p *session.Player) *cmds.Source {
	return cmds.PlayerSource(player{m.people[p.Body().ID]}, p.Level())
}
func (m mouth) Run(p *session.Player, line string) { m.commands.Run(m.source(p), line) }
func (m mouth) Suggest(p *session.Player, line string) (int, []out.Suggestion) {
	return m.commands.Suggest(m.source(p), line)
}
func (m mouth) Tree(p *session.Player) *out.Commands { return m.commands.Tree(p, false) }

// ether is everything that is only a number or a switch.
type ether struct {
	*rig
	difficulty uint8
	rules      map[key.Key]int32
	clocks     map[registry.ID]cmds.Clock
	weather    Weather
	dark       uint8
	border     cmds.Border
	auto       bool
	spawn      geom.BlockPos
	saves      int
	effects    []Effect
	private    []string
}

func (x *ether) Online() (list []cmds.Player) {
	for _, s := range x.sessions.Players() {
		list = append(list, player{x.people[s.Body().ID]})
	}
	return list
}
func (x *ether) Max() int                   { return 20 }
func (x *ether) Sees(_, _ cmds.Player) bool { return true }
func (x *ether) Of(e *entity.Entity) (cmds.Player, bool) {
	p := x.people[e.ID]
	return player{p}, p != nil
}
func (x *ether) SetMode(p cmds.Player, mode uint8) (bool, text.Text) {
	who := p.(player).person
	ok := x.entities.SetMode(who.body, entities.Mode(mode))
	who.session.SetMode(uint8(who.body.Mode))
	return ok, who.body.ModeNote
}
func (x *ether) Rules() []cmds.Rule {
	return []cmds.Rule{{Name: "minecraft:pvp", Switch: true, Max: 1}, {Name: "minecraft:respawn_radius", Max: 100}}
}
func (x *ether) Find(name key.Key) (cmds.Rule, bool) {
	for _, r := range x.Rules() {
		if r.Name == name {
			return r, true
		}
	}
	return cmds.Rule{}, false
}
func (x *ether) Rule(_ *tick.Level, name key.Key) int32               { return x.rules[name] }
func (x *ether) SetRule(_ *tick.Level, name key.Key, v int32)         { x.rules[name] = v }
func (x *ether) Difficulty(*tick.Level) uint8                         { return x.difficulty }
func (x *ether) SetDifficulty(_ *tick.Level, v uint8)                 { x.difficulty = v }
func (x *ether) GameTime(*tick.Level) int64                           { return 77 }
func (x *ether) Clock(_ *tick.Level, id registry.ID) cmds.Clock       { return x.clocks[id] }
func (x *ether) SetClock(_ *tick.Level, id registry.ID, c cmds.Clock) { x.clocks[id] = c }
func (x *ether) Weather(*tick.Level) Weather                          { return x.weather }
func (x *ether) SetWeather(_ *tick.Level, w Weather)                  { x.weather = w }
func (x *ether) Darkness(*tick.Level) uint8                           { return x.dark }
func (x *ether) Border(*tick.Level) cmds.Border                       { return x.border }
func (x *ether) SetBorder(_ *tick.Level, b cmds.Border)               { x.border = b }
func (x *ether) AutoSave() bool                                       { return x.auto }
func (x *ether) SetAutoSave(on bool)                                  { x.auto = on }
func (x *ether) Save(_ bool, done func(error))                        { x.saves++; done(nil) }
func (x *ether) WorldSpawn(*tick.Level) geom.BlockPos                 { return x.spawn }
func (x *ether) SetWorldSpawn(_ *tick.Level, at geom.BlockPos, look geom.Rot) {
	x.spawn, x.info.SpawnRot = at, look
}
func (x *ether) SetSpawn(cmds.Player, *tick.Level, geom.BlockPos, geom.Rot) {}

// potions and curtains are the parts of the game whose methods would clash with others.
type potions struct{ *ether }

func (x potions) Add(_ *entity.Entity, e Effect) bool { x.effects = append(x.effects, e); return true }
func (x potions) Remove(_ *entity.Entity, id registry.ID) {
	x.effects = slices.DeleteFunc(x.effects, func(e Effect) bool { return e.Type == id })
}
func (x potions) All(*entity.Entity) []Effect { return x.effects }

type curtains struct{ *ether }

func (x curtains) say(what string)                            { x.private = append(x.private, what) }
func (x curtains) SetTime(_ *session.Player, t int64, f bool) { x.say(fmt.Sprint("time ", t, f)) }
func (x curtains) SetWeather(_ *session.Player, rain bool)    { x.say(fmt.Sprint("rain ", rain)) }
func (x curtains) ResetTime(*session.Player)                  { x.say("own time") }
func (x curtains) ResetWeather(*session.Player)               { x.say("own weather") }

// herd is what commands ask about entities.
type herd struct{ *rig }

func (h herd) Each(l *tick.Level, visit func(*entity.Entity) bool) {
	l.Ents.InBox(geom.AABB(everywhere), visit)
}
func (herd) Alive(*entity.Entity) bool                   { return true }
func (herd) CustomName(*entity.Entity) (text.Text, bool) { return text.Text{}, false }
func (h herd) TypeName(e *entity.Entity) text.Text       { return h.entities.TypeName(e) }
func (herd) Team(*entity.Entity) string                  { return "" }
func (herd) Score(*entity.Entity, string) (int32, bool)  { return 0, false }
func (herd) Advanced(cmds.Player, key.Key, string) bool  { return false }
func (herd) Passes(*entity.Entity, key.Key) (bool, bool) { return false, false }
func (h herd) Save(e *entity.Entity) *nbt.Compound       { return h.entities.Save(e) }
func (herd) Check(_ registry.ID, v any) (any, error)     { return v, nil }
func (herd) Get(item.Stack, registry.ID) (any, bool)     { return nil, false }

// audience carries messages of the entities to players.
type audience struct{ *rig }

func (a audience) Watchers(e *entity.Entity, m out.Message) { a.publisher.Entity(e, m, false) }
func (a audience) Near(l *tick.Level, at geom.Vec3, distance float64, except *entity.Entity, m out.Message) {
	var id entity.ID
	if except != nil {
		id = except.ID
	}
	a.publisher.Nearby(l, at, distance, id, m)
}
func (a audience) Everyone(m out.Message) { a.publisher.Everyone(m) }

type silence struct{}

func (silence) Flush(int, []port.Link)                       {}
func (silence) Dispatch()                                    {}
func (silence) Serve(ctx context.Context, _ port.Door) error { <-ctx.Done(); return nil }

type system func(*tick.Tick)

func (system) Name() string       { return "test" }
func (s system) Run(t *tick.Tick) { s(t) }

// rig is the real game around the API, with a chunk service, blocks and plugins made for tests.
type rig struct {
	testing.TB
	data      *registry.Data
	host      *host
	api       *API
	engine    *tick.Engine
	levels    []*tick.Level
	info      *port.LevelInfo
	items     *item.Catalog
	book      *recipe.Book
	entities  *entities.Entities
	publisher *publish.Publisher
	sessions  *session.Service
	commands  *cmds.Commands
	chunks    *chunks.Service
	blocks    *masonry
	ether     *ether
	boards    *boards.Boards
	stats     []string

	properties Properties
	people     map[entity.ID]*person
	disk       *fake.Players
	archive    *archive
	lists      session.Access
	tape       *publishtest.Tape
	log        *testLog
	touched    map[sectionKey]uint32
	stopped    atomic.Int32
	links      uint32
}

// seat is a player who looks at a board.
type seat struct{ *session.Player }

func (s seat) Send(m out.Message) { s.Viewer().Send(m) }
func (s seat) Queue(f *buf.Frame) { s.Link().Queue(f) }

// held reports whether something keeps a chunk of the first world loaded.
func (r *rig) held(p geom.ChunkPos) bool {
	_, err := r.chunks.Load(context.Background(), r.levels[0], p, true)
	return err != nil || !r.chunks.Unload(r.levels[0], p)
}

// atlas makes worlds of nothing but their name.
type atlas struct {
	*rig
	values map[*tick.Level]*nbt.Compound
	parts  port.Parts // that somebody has asked for last
	fail   error
	haven  *tick.Level
}

func (x *atlas) Create(w NewWorld) (*tick.Level, error) {
	if x.fail != nil {
		return nil, x.fail
	}
	d := dimension(x.data, "minecraft:overworld")
	d.Key = key.Key(w.Key)
	l, err := x.chunks.Add(context.Background(), d)
	if err == nil {
		x.values[l] = nil
	}
	return l, err
}

func (x *atlas) Unload(l *tick.Level, save bool) error {
	if x.fail != nil {
		return x.fail
	}
	err := x.chunks.CloseLevel(context.Background(), l, save)
	if err == nil {
		x.entities.Empty(l)
	}
	return err
}

func (x *atlas) Save(*tick.Level, bool) error {
	x.ether.saves++
	return x.fail
}

func (x *atlas) Parts(*tick.Level) port.Parts             { return x.parts }
func (x *atlas) SetParts(_ *tick.Level, parts port.Parts) { x.parts = parts }

func (x *atlas) Haven() *tick.Level     { return x.haven }
func (x *atlas) SetHaven(l *tick.Level) { x.haven = l }

func (x *atlas) About(l *tick.Level) About {
	name := string(l.Dim.Key)
	if l.Index < 2 {
		name = [...]string{"world", "world_nether"}[l.Index]
	}
	return About{Name: name, Kind: l.Dim.Key, ID: x.info.WorldIDs[l.Dim.Key], Seed: 42, Folder: "world", Type: "flat", Structures: l.Index == 0, BonusChest: l.Index == 1}
}

func (x *atlas) Spawn(*tick.Level) (geom.BlockPos, geom.Rot) { return x.ether.spawn, x.info.SpawnRot }
func (x *atlas) Seeking(*tick.Level) <-chan struct{}         { return nil }

func (x *atlas) Reach(l *tick.Level) (view, simulation int32) { return x.sessions.Reach(l) }
func (x *atlas) SetReach(l *tick.Level, view, simulation int32) {
	x.sessions.SetReach(l, view, simulation)
}
func (x *atlas) AutoSave(l *tick.Level) bool        { return x.chunks.Saves(l) }
func (x *atlas) SetAutoSave(l *tick.Level, on bool) { x.chunks.SetSaves(l, on) }
func (x *atlas) Hardcore(l *tick.Level) bool        { return x.info.Hardcore && l.Index < 2 }
func (x *atlas) SetHardcore(_ *tick.Level, on bool) { x.info.Hardcore = on }

func (x *atlas) Values(l *tick.Level) *nbt.Compound        { return x.values[l] }
func (x *atlas) SetValues(l *tick.Level, to *nbt.Compound) { x.values[l] = to }

func ok[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func newRig(t testing.TB) *rig {
	t.Helper()
	return newRigOn(t, ok(offheap.New[world.Class, world.Ref](64<<20, nil)), nil)
}

// newRigOn lists the chunks for another process unless listed is nil.
func newRigOn(t testing.TB, arena *offheap.Arena[world.Class, world.Ref], listed *world.Directory) *rig {
	t.Helper()
	r := &rig{TB: t, properties: Properties{AllowNether: true, Port: 25565, MOTD: "Hello", SpawnProtection: 16}, data: testData(), host: &host{done: map[int64]bool{}, ops: map[[16]byte]bool{}}, people: map[entity.ID]*person{}, disk: &fake.Players{},
		tape: &publishtest.Tape{Protocol: 779}, log: &testLog{}, touched: map[sectionKey]uint32{},
		lists: session.Access{Ops: &fake.Access{}, Whitelist: &fake.Access{}, Bans: &fake.Access{}, AddressBans: &fake.Access{}}}
	pool, background := work.NewPool(2), work.NewBackground(2, func(p *work.Panic) { t.Errorf("a job failed: %v", p) })
	r.engine = tick.New(tick.Options{Clock: tick.Clock{Now: clock.Now, Pause: runtime.Gosched}, Pool: pool, Plugins: &r.host.Plugins, Slots: arena,
		Online: func() int { return 1 }, Log: r.log})
	r.api = New(Options{Data: r.data, Loop: r.engine, Now: clock.Now, Bus: r.host, Host: func() Host { return r.host }, Log: r.log, Worlds: listed,
		Touch: func(w, x, y, z int32) uint32 { k := sectionKey{w, x, y, z}; r.touched[k]++; return r.touched[k] }})
	r.blocks = &masonry{r: r, saved: map[geom.BlockPos]*nbt.Compound{}, chests: map[geom.BlockPos][]*inventory.Inventory{}}
	r.ether = &ether{rig: r, rules: map[key.Key]int32{"minecraft:show_death_messages": 1}, clocks: map[registry.ID]cmds.Clock{0: {Ticks: 500}},
		border: cmds.Border{Size: 100, Target: 100}, spawn: geom.BlockPos{X: 8, Y: 0, Z: 8}}
	disk := &archive{r: r, mobs: map[geom.ChunkPos][]*nbt.Compound{}}
	r.archive = disk
	r.chunks = ok(chunks.New(chunks.Options{Engine: r.engine, Pool: pool, Background: background, Workers: 2, Clock: clock.Now, Log: r.log, Data: r.data,
		Slots: arena, Store: disk, Levels: &fake.Levels{}, Generator: func(*world.Dimension) (port.Generator, error) { return disk, nil },
		Entities: herds{r}, Listener: r.api.Lands(), AutoSave: func(*world.Dimension) int { return 0 }}))
	r.items = ok(item.NewCatalog(r.data))
	r.book, _ = recipe.Load(r.items, ok(enchant.Load(r.items)))
	r.entities = ok(entities.New(entities.Env{Data: r.data, Items: r.items, Rules: r.ether, Audience: audience{r}, Listener: r.api.Beings(), Seed: 1}))
	r.publisher = publish.New(publish.Options{Data: r.data, Codec: r.tape, Framer: publishtest.Plain{}, Network: silence{}, Looks: bodies{r},
		Chunks:  r.chunks.Viewers(func(*tick.Level) int { return 3 }),
		Workers: pool.Workers(), Log: r.log})
	encode := func(m out.Message) ([]byte, error) { return r.tape.Append(nil, m) }
	lists := r.lists
	lists.Ops = r.api.Operators(r.lists.Ops)
	r.sessions = session.New(session.Options{Loop: r.engine, Now: clock.Now, Data: r.data, Publisher: r.publisher, Encode: encode,
		Store: r.disk, Access: lists, Game: bodies{r}, Worlds: bodies{r}, Commands: r.api.Commands(mouth{r}), Events: r.api.Sessions(),
		Plain: func(t text.Text) string { return fmt.Sprint(t.Value) }, Settings: session.Settings{Max: 20, View: 3, Simulation: 3}, Log: r.log})
	lang := ok(command.ParseLang([]byte(testRules), nil))
	r.commands = cmds.New(cmds.Env{Data: r.data, Lang: lang, Print: func(line string) { r.log.Infof("%s", line) }, Players: r.ether, Entities: herd{r},
		Components: herd{r}, Levels: func() []*tick.Level { return r.levels }, Modes: r.ether, Rules: r.ether, Clocks: r.ether, Version: "test"})
	r.info = &port.LevelInfo{Name: "world", Root: "world", Seed: 42, Raw: nbt.NewCompound(), Spawn: geom.BlockPos{X: 8, Z: 8},
		Dimensions: []*world.Dimension{dimension(r.data, "minecraft:overworld"), dimension(r.data, "minecraft:the_nether")},
		WorldIDs:   map[key.Key][16]byte{"minecraft:overworld": {1}}}
	r.boards = boards.New(boards.Options{Frame: r.publisher.Frame, NameOf: func(owner string) (text.Text, bool) { return text.Plain("~" + owner), true }})
	r.api.Attach(Game{
		Entities: r.entities, Sessions: r.sessions, Publisher: r.publisher, Encode: encode, Items: r.items, Recipes: r.book,
		Screen: func(p *entities.Player) *container.Screen { return r.people[p.ID].screen },
		Level:  func() *port.LevelInfo { return r.info }, Worlds: &atlas{rig: r, values: map[*tick.Level]*nbt.Compound{}}, Sea: func(*tick.Level) int32 { return 63 }, Players: r.disk, Access: lists, OpLevel: 4,
		Known: func(who string) (port.Profile, bool) {
			if who == "Stranger" {
				return port.Profile{ID: idFor(who), Name: who}, true
			}
			known := port.Profile{ID: idFor("Alex"), Name: "Alex"}
			return known, strings.EqualFold(who, known.Name) || who == entity.UUID(known.ID).String()
		},
		Properties: func() Properties { return r.properties },
		Enforce:    func(on bool) { r.properties.EnforceWhitelist = on },
		WelcomeAs:  func(m entities.Mode) { r.properties.Mode = uint8(m) },
		PauseAfter: func(seconds int) { r.properties.PauseAfter = int32(seconds) },
		Awake:      func(on bool) { r.properties.Paused = !on },
		Chunks:     ChunksOf(r.chunks), Blocks: r.blocks, Effects: potions{r.ether}, Commands: r.commands, Crowd: r.ether, Rules: r.ether, Difficulty: r.ether,
		Clocks: r.ether, Sky: r.ether, Private: curtains{r.ether}, Spawns: r.ether, Borders: r.ether, Saver: r.ether, Stop: func() { r.stopped.Add(1) }, Restart: func() { r.stopped.Add(100) },
		Boards: r.boards, Seat: func(p *entities.Player) boards.Seat { return seat{r.sessions.Of(p.ID)} },
		SetStatistic: func(_ *entities.Player, kind, name key.Key, value int32) bool {
			r.stats = append(r.stats, fmt.Sprint(kind, name, value))
			return kind != "a:b"
		},
		Statistic: func(_ *entities.Player, kind, name key.Key) int32 {
			if kind == "minecraft:mined" && name == "minecraft:stone" {
				return 7
			}
			return 0
		},
	})
	r.sessions.Attach(r.engine)
	r.api.Install(r.engine)
	r.entities.Install(r.engine, pool.Workers())
	r.engine.AddCommit(tick.BlockEntities, system(func(*tick.Tick) {
		for _, s := range r.sessions.Players() {
			r.people[s.Body().ID].screen.Sync()
		}
	}))
	r.publisher.Attach(r.engine)
	ended := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer close(ended)
		r.engine.Bind()
		if err := r.chunks.Open(ctx, r.info); err != nil {
			panic(err)
		}
		r.sessions.Accept(true)
		_ = r.engine.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-ended:
		case <-time.After(waitLimit):
			t.Fatal("the loop does not end")
		}
		pool.Close()
		background.Close()
		if t.Failed() {
			t.Logf("log: %q\nplugins: %q", r.log.lines, r.host.log)
		}
	})
	r.do(func() {}) // the worlds are open then
	return r
}

// do runs f on the tick goroutine.
func (r *rig) do(f func()) {
	r.Helper()
	ctx, cancel := context.WithTimeout(r.Context(), waitLimit)
	defer cancel()
	if err := r.engine.Ask(ctx, f); err != nil {
		r.Fatal(err)
	}
}

// ticks waits until that many ticks have passed from beginning to end.
func (r *rig) ticks(n uint64) {
	r.Helper()
	from := r.engine.Stats().Ticks
	r.until("some ticks", func() bool { return r.engine.Stats().Ticks > from+n })
}

func (r *rig) until(what string, ok func() bool) {
	r.Helper()
	for end := time.Now().Add(waitLimit); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			r.Fatalf("still waiting for %s", what)
		}
	}
}

// leaves waits until a player has gone whom a plugin has sent away.
func (r *rig) leaves(c *client) {
	r.Helper()
	r.heard("a player to leave", func() bool { return r.sessions.Of(entity.ID(c.id)) == nil })
}

// heard waits until the plugins were told something. The test may look at the host afterwards on the tick goroutine only.
func (r *rig) heard(what string, ok func() bool) {
	r.Helper()
	r.until(what, func() (yes bool) { r.do(func() { yes = ok() }); return yes })
}

type client struct {
	r     *rig
	link  *fake.Link
	inbox port.Inbox
	id    int32
	got   []out.Message
}

func idFor(name string) (id [16]byte) {
	copy(id[:], name)
	return id
}

func (r *rig) admit(name string) (port.Player, *fake.Link, port.Admission) {
	r.Helper()
	r.links++
	link := &fake.Link{Num: r.links, Addr: netip.AddrPortFrom(netip.MustParseAddr("192.0.2.1"), uint16(r.links))}
	who := port.Profile{ID: idFor(name), Name: name}
	a, err := r.sessions.Admit(r.Context(), port.LoginAttempt{Profile: who, Remote: link.Addr, Host: "play.example"})
	if err != nil {
		r.Fatal(err)
	}
	return port.Player{Profile: a.Profile, Settings: in.Settings{Locale: "de_de", ViewDistance: 3, SkinParts: 127}}, link, a
}

func (r *rig) join(name string) *client {
	r.Helper()
	who, link, a := r.admit(name)
	if !a.OK {
		r.Fatalf("%s is not let in: %v", name, a.Reason)
	}
	c := &client{r: r, link: link}
	var err error
	if c.inbox, err = r.sessions.Join(r.Context(), link, who); err != nil {
		r.Fatal(err)
	}
	r.do(func() { c.id = int32(r.sessions.ByName(who.Profile.Name).Body().ID) })
	teleport := last[*out.Position](c)
	c.push(in.TeleportDone{ID: teleport.ID, Pos: teleport.Pos, Rot: teleport.Rot}, in.Loaded{})
	r.ticks(1)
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

func (c *client) read() []out.Message {
	for _, m := range c.r.tape.Read(c.link.Take()...) {
		if all, ok := m.(*out.Bundle); ok {
			c.got = append(c.got, all.Items...)
		} else {
			c.got = append(c.got, m)
		}
	}
	return c.got
}

func last[M out.Message](c *client) (m M) {
	c.r.Helper()
	list := c.read()
	for i := len(list) - 1; i >= 0; i-- {
		if m, ok := list[i].(M); ok {
			return m
		}
	}
	c.r.Fatalf("the client got no %T", m)
	return m
}

func count[M out.Message](c *client) (n int) {
	for _, m := range c.read() {
		if _, ok := m.(M); ok {
			n++
		}
	}
	return n
}

func (c *client) forget() {
	c.read()
	c.got = nil
}

func (r *rig) wantErr(what string, err, want error) {
	r.Helper()
	if !errors.Is(err, want) {
		r.Errorf("%s: got the error %v, want %v", what, err, want)
	}
}

func (r *rig) homeOf() entities.Place {
	return entities.Place{Level: r.levels[0], Pos: geom.Vec3{X: 8.5, Z: 8.5}}
}
