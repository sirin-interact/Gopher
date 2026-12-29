package cmds

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// game is a world small enough to look into. It implements every part the commands act on.
type game struct {
	data   *registry.Data
	levels []*tick.Level
	online []Player

	console []string
	done    []string // what the commands asked for
	rules   map[key.Key]int32
	clocks  map[registry.ID]Clock
	border  Border
	level   uint8
	save    func(error)
	auto    bool
	refuse  bool // every change is turned down
	failure error
	plugins []Plugin
	known   map[string][16]byte
	later   []func()
	boards  *boards.Boards

	whitelist, enforced bool
}

func (g *game) note(format string, args ...any) {
	g.done = append(g.done, fmt.Sprintf(format, args...))
}

type player struct {
	g      *game
	login  string
	body   *entity.Entity
	mode   uint8
	xp     [2]int32
	level  int
	perms  *Permissions
	addr   string
	hidden bool
	hand   item.Stack
	bag    []item.Stack
	heard  []string
}

func (p *player) May(level int, name string) bool { return p.perms.May(p.level, level, name) }
func (p *player) Name() text.Text                 { return text.Plain(p.login) }
func (p *player) Send(t text.Text)                { p.heard = append(p.heard, lang.Plain(t)) }
func (p *player) Login() string                   { return p.login }
func (p *player) Body() *entity.Entity            { return p.body }
func (p *player) Mode() uint8                     { return p.mode }
func (p *player) Level() int32                    { return p.xp[0] }
func (p *player) Addr() netip.Addr                { return netip.MustParseAddr(p.addr) }

// said returns what p read since the last call.
func (p *player) said() []string {
	heard := p.heard
	p.heard = nil
	return heard
}

type store struct {
	all      []*entity.Entity
	searched func(geom.AABB)
}

func (s *store) ByID(id entity.ID) *entity.Entity {
	return s.find(func(e *entity.Entity) bool { return e.ID == id })
}

func (s *store) ByUUID(id entity.UUID) *entity.Entity {
	return s.find(func(e *entity.Entity) bool { return e.UUID == id })
}

func (s *store) find(f func(*entity.Entity) bool) *entity.Entity {
	if i := slices.IndexFunc(s.all, f); i >= 0 {
		return s.all[i]
	}
	return nil
}

func (s *store) InChunk(geom.ChunkPos) []*entity.Entity { return nil }

func (s *store) InBox(b geom.AABB, f func(*entity.Entity) bool) {
	if s.searched != nil {
		s.searched(b)
	}
	for _, e := range s.all {
		p := e.Body.Pos
		if p.X >= b.Min.X && p.X <= b.Max.X && p.Y >= b.Min.Y && p.Y <= b.Max.Y && p.Z >= b.Min.Z && p.Z <= b.Max.Z && !f(e) {
			return
		}
	}
}

func (s *store) Add(e *entity.Entity)             { s.all = append(s.all, e) }
func (s *store) Remove(entity.ID, entity.Removal) {}
func (s *store) Moved(*entity.Entity)             {}

// blocks is a level of 32x32 blocks from 0 on, with everything outside unloaded.
type blocks map[geom.BlockPos]registry.State

func (b blocks) Column(c geom.ChunkPos) *world.Column {
	if c.X < 0 || c.X > 1 || c.Z < 0 || c.Z > 1 {
		return nil
	}
	return &world.Column{Pos: c}
}

func (b blocks) Get(p geom.BlockPos) (registry.State, bool) { return b[p], b.Column(p.Chunk()) != nil }

func (b blocks) Set(p geom.BlockPos, s registry.State) (registry.State, bool) {
	old, ok := b.Get(p)
	if ok {
		b[p] = s
	}
	return old, ok
}

func newGame() *game {
	g := &game{data: testData(), rules: map[key.Key]int32{feedbackRule: 1, logRule: 1, "minecraft:max_block_modifications": 100, "minecraft:random_tick_speed": 3},
		clocks: map[registry.ID]Clock{0: {Ticks: 30000, Rate: 1}, 1: {Rate: 1}}, border: Border{Size: 100, Target: 100}, level: 1, auto: true, known: map[string][16]byte{}}
	for i, name := range []key.Key{"minecraft:overworld", "minecraft:the_nether"} {
		g.levels = append(g.levels, &tick.Level{Index: int16(i), Blocks: blocks{}, Ents: &store{},
			Dim: &world.Dimension{Key: name, Type: registry.ID(i), MinY: 0, Sections: 16}})
	}
	return g
}

func (g *game) spawn(kind registry.ID, l int, x, y, z float64) *entity.Entity {
	n := 0
	for _, l := range g.levels {
		n += len(l.Ents.(*store).all)
	}
	e := &entity.Entity{ID: entity.ID(n + 1), UUID: entity.UUID{15: byte(n + 1)}, Type: kind, Dim: g.levels[l].Dim.Key}
	e.Body.Pos = geom.Vec3{X: x, Y: y, Z: z}
	g.levels[l].Ents.Add(e)
	return e
}

func (g *game) join(name string, x, y, z float64, op int) *player {
	kind := g.data.Reg["minecraft:entity_type"].ByKey["minecraft:player"]
	p := &player{g: g, login: name, body: g.spawn(kind, 0, x, y, z), level: op, addr: fmt.Sprintf("10.0.0.%d", len(g.online)+1)}
	p.body.Logic = p
	g.online = append(g.online, p)
	return p
}

func (g *game) Online() []Player { return g.online }
func (g *game) Max() int         { return 20 }

func (g *game) Sees(_, other Player) bool { return !other.(*player).hidden }

func (g *game) Of(e *entity.Entity) (Player, bool) {
	p, ok := e.Logic.(*player)
	return p, ok
}

func (g *game) Each(l *tick.Level, visit func(*entity.Entity) bool) {
	for _, e := range l.Ents.(*store).all {
		if !visit(e) {
			return
		}
	}
}

func (g *game) Alive(e *entity.Entity) bool { return !e.Extra.Has("Dead") }

func (g *game) CustomName(e *entity.Entity) (text.Text, bool) {
	name, ok := e.Extra.String("CustomName")
	return text.Plain(name), ok
}

func (g *game) Team(e *entity.Entity) string {
	team, _ := e.Extra.String("Team")
	return team
}

func (g *game) Score(e *entity.Entity, objective string) (int32, bool) {
	return e.Extra.Int32(objective)
}

func (g *game) Advanced(p Player, advancement key.Key, criterion string) bool {
	return p.Body().Extra.Has(string(advancement) + criterion)
}

func (g *game) Passes(e *entity.Entity, predicate key.Key) (bool, bool) {
	return e.Body.OnGround, predicate == "test:grounded"
}

func (g *game) Save(e *entity.Entity) *nbt.Compound {
	if e.Extra == nil {
		return nbt.NewCompound()
	}
	return e.Extra
}

func (g *game) Everyone(l Line) {
	g.console = append(g.console, string(l.Type)+" "+lang.Plain(l.From.Name())+": "+lang.Plain(l.shown()))
}
func (g *game) Only(p Player, l Line) {
	p.(*player).heard = append(p.(*player).heard, strings.TrimPrefix(string(l.Type), vanillaSpace)+" "+lang.Plain(l.From.Name())+": "+lang.Plain(l.shown()))
}

func (g *game) SetMode(p Player, mode uint8) bool {
	q := p.(*player)
	if g.refuse || q.mode == mode {
		return false
	}
	q.mode = mode
	return true
}

func (g *game) Teleport(e *entity.Entity, to Place) *entity.Entity {
	if g.refuse {
		return nil
	}
	e.Dim, e.Body.Pos, e.Body.Rot = to.Level.Dim.Key, to.Pos, to.Rot
	g.note("teleport %d relative %d", e.ID, to.Relative)
	return e
}

func (g *game) Give(p Player, s item.Stack) { p.(*player).bag = append(p.(*player).bag, s) }

func (g *game) Clear(p Player, match func(item.Stack) bool, most int) int {
	n := 0
	for i := range p.(*player).bag {
		s := &p.(*player).bag[i]
		if !match(*s) {
			continue
		}
		take := int(s.Count)
		if most > 0 {
			take = min(take, most-n)
		}
		n += take
		if most != 0 {
			s.Count -= int32(take)
		}
	}
	return n
}

func (g *game) Held(e *entity.Entity) (item.Stack, bool) {
	if p, ok := e.Logic.(*player); ok {
		return p.hand, true
	}
	return item.Stack{}, e.Type < 3
}

func (g *game) SetHeld(e *entity.Entity, s item.Stack) { e.Logic.(*player).hand = s }

type editor struct{ *game }

func (g editor) Place(l *tick.Level, at geom.BlockPos, b command.Block, strict bool) bool {
	old, ok := l.Blocks.Set(at, b.State)
	if strict {
		g.note("strict")
	}
	return ok && old != b.State
}

func (g editor) Break(l *tick.Level, at geom.BlockPos) bool {
	old, _ := l.Blocks.Set(at, 0)
	g.note("break %d", old)
	return old != 0
}

func (g editor) Notify(_ *tick.Level, at geom.BlockPos, old registry.State) {
	g.note("notify %d %d %d", at.X, at.Y, at.Z)
}
func (g editor) Saved(*tick.Level, geom.BlockPos) *nbt.Compound { return compound(`{Lock:"x"}`) }

func (g *game) Summon(l *tick.Level, kind registry.ID, at geom.Vec3, _ geom.Rot, data *nbt.Compound) (*entity.Entity, error) {
	if g.failure != nil {
		return nil, g.failure
	}
	e := g.spawn(kind, int(l.Index), at.X, at.Y, at.Z)
	e.Extra = data
	return e, nil
}

func (g *game) Kill(e *entity.Entity) { e.Removed = entity.Killed }
func (g *game) AddEffect(e *entity.Entity, f Effect) bool {
	g.note("effect %d on %d: %d ticks, amplifier %d, particles %v", f.ID, e.ID, f.Ticks, f.Amplifier, f.Particles)
	return !g.refuse
}
func (g *game) RemoveEffect(*entity.Entity, registry.ID) bool { return !g.refuse }
func (g *game) ClearEffects(*entity.Entity) bool              { return !g.refuse }
func (g *game) Instant(id registry.ID) bool                   { return id == 2 }

type experience struct{}

func (experience) Get(p Player) (level, points, needed int32) {
	q := p.(*player)
	return q.xp[0], q.xp[1], 7
}
func (experience) Add(p Player, levels, points int32) {
	p.(*player).xp[0] += levels
	p.(*player).xp[1] += points
}
func (experience) Set(p Player, level, points int32) { p.(*player).xp = [2]int32{level, points} }

const most = 1<<31 - 1

func (g *game) Rules() []Rule {
	return []Rule{
		{Name: "minecraft:fire_spread_radius_around_player", Min: -1, Max: most}, {Name: "minecraft:keep_inventory", Switch: true, Max: 1},
		{Name: logRule, Switch: true, Max: 1}, {Name: "minecraft:max_block_modifications", Min: 1, Max: most},
		{Name: "minecraft:max_command_forks", Max: most}, {Name: "minecraft:max_entity_cramming", Max: most},
		{Name: "minecraft:max_snow_accumulation_height", Max: 8}, {Name: "minecraft:players_sleeping_percentage", Max: most},
		{Name: "minecraft:random_tick_speed", Max: most}, {Name: "minecraft:respawn_radius", Max: most}, {Name: feedbackRule, Switch: true, Max: 1},
	}
}
func (g *game) Rule(_ *tick.Level, name key.Key) int32           { return g.rules[name] }
func (g *game) SetRule(_ *tick.Level, name key.Key, value int32) { g.rules[name] = value }

func (g *game) GameTime(*tick.Level) int64                      { return 5000 }
func (g *game) Clock(_ *tick.Level, id registry.ID) Clock       { return g.clocks[id] }
func (g *game) SetClock(_ *tick.Level, id registry.ID, c Clock) { g.clocks[id] = c }
func (g *game) SetWeather(_ *tick.Level, s Sky, t int32)        { g.note("weather %d for %d", s, t) }
func (g *game) Difficulty(*tick.Level) uint8                    { return g.level }
func (g *game) SetDifficulty(_ *tick.Level, d uint8)            { g.level = d }
func (g *game) WorldSpawn(*tick.Level) geom.BlockPos            { return geom.BlockPos{X: 8, Y: 64, Z: 8} }
func (g *game) SetWorldSpawn(_ *tick.Level, at geom.BlockPos, look geom.Rot) {
	g.note("world spawn %v %v", at, look)
}
func (g *game) SetSpawn(p Player, _ *tick.Level, at geom.BlockPos, look geom.Rot) {
	g.note("spawn of %s %v %v", p.Login(), at, look)
}
func (g *game) Border(*tick.Level) Border         { return g.border }
func (g *game) SetBorder(_ *tick.Level, b Border) { g.border = b }

type saver struct{ *game }

func (s saver) Save(_ bool, done func(error)) { s.save = done }
func (s saver) AutoSave() bool                { return s.auto }
func (s saver) SetAutoSave(on bool)           { s.auto = on }

func (g *game) Plugins() []Plugin { return g.plugins }

// list is an access list in memory.
type list struct{ entries []port.Access }

func (l *list) Get(id string) (port.Access, bool) {
	if i := l.index(id); i >= 0 {
		return l.entries[i], true
	}
	return port.Access{}, false
}
func (l *list) index(id string) int {
	return slices.IndexFunc(l.entries, func(a port.Access) bool { return a.ID == id })
}
func (l *list) Put(a port.Access) error {
	if i := l.index(a.ID); i >= 0 {
		l.entries[i] = a
	} else {
		l.entries = append(l.entries, a)
	}
	return nil
}
func (l *list) Remove(id string) error {
	l.entries = slices.Delete(l.entries, l.index(id), l.index(id)+1)
	return nil
}
func (l *list) All() []port.Access { return l.entries }

func (g *game) Kick(p Player, reason text.Text) {
	g.note("kick %s: %s", p.Login(), lang.Plain(reason))
	g.online = slices.DeleteFunc(g.online, func(q Player) bool { return q == p })
}
func (g *game) Whitelisted() (on, enforced bool) { return g.whitelist, g.enforced }
func (g *game) SetWhitelist(on bool)             { g.whitelist = on }
func (g *game) ReloadWhitelist() error           { return nil }
func (g *game) Changed(p Player)                 { g.note("new level for %s", p.Login()) }

func (g *game) Find(name string, done func(port.Profile, bool)) {
	id, ok := g.known[name]
	answer := func() { done(port.Profile{ID: id, Name: name}, ok) }
	if strings.HasPrefix(name, "slow") {
		g.later = append(g.later, answer)
		return
	}
	answer()
}

func (g *game) env() Env {
	g.boards = boards.New(boards.Options{Frame: func(out.Message) *buf.Frame { return nil }, NameOf: func(string) (text.Text, bool) { return text.Text{}, false }})
	return Env{
		Data: g.data, Lang: lang, Print: func(s string) { g.console = append(g.console, s) }, Players: g, Entities: g, Components: testComponents{g.data},
		Levels: func() []*tick.Level { return g.levels }, Chat: g, Modes: g, Mover: g, Inventories: g, Blocks: editor{g}, Spawner: g, Vitals: g,
		Experience: experience{}, Rules: g, Clocks: g, Weather: g, Difficulty: g, Spawns: g, Borders: g, Saver: saver{g}, Scoreboard: g.boards, Plugins: g, Version: "1.2.3",
		Access: &Access{Ops: &list{}, Whitelist: &list{}, Bans: &list{}, AddressBans: &list{}, Door: g, Profiles: g, OpLevel: 4},
		Seed:   func(*tick.Level) int64 { return -42 }, Stop: func() { g.note("stop") },
	}
}

// says runs a line from the console and compares what it prints.
func (g *game) says(t *testing.T, c *Commands, line string, want ...string) {
	t.Helper()
	g.console = nil
	c.Run(c.ConsoleSource(false), line)
	if !slices.Equal(g.console, want) {
		t.Errorf("%s\n got %q\nwant %q", line, g.console, want)
	}
}

func (g *game) did(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(g.done, want) {
		t.Errorf("got %q\nwant %q", g.done, want)
	}
	g.done = nil
}
