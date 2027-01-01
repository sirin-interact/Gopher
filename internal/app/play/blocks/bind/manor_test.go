package bind

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"math"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/race"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	manorSize  = 3 // chunks around the one in the middle
	portalRest = 30
)

var porch = geom.Vec3{X: 0.5, Y: 1, Z: 0.5}

// manor is a server without network in which every thing has a number. Its script runs on the tick goroutine between two ticks.
type manor struct {
	t      *testing.T
	d      *registry.Data
	goods  *Goods
	rules  rules
	ents   *entities.Entities
	blocks *blocks.Blocks
	hands  *Hands
	store  *anvil.Store
	lands  []*tick.Level // the overworld, the Nether and the End
	people []*resident

	names  []string        // of the numbered things, whose numbers start at 1
	want   map[int32]int64 // how many there are of each
	lossy  bool            // some may be gone at the end
	away   map[manorSpot]map[int32]int64
	files  map[manorSpot]*manorFile
	absent map[string]map[int32]int64 // who is not here, with what its file has
	rests  map[entity.ID]uint64       // when somebody can go through a portal again
	leaves []func()                   // what happens at the end of the tick
	now    uint64
	yield  func(struct{}) bool
}

// manorFile is what the server knows about the last save of a chunk.
type manorFile struct {
	beings bool // it has some, and is written again whatever has changed
	blocks map[geom.BlockPos]string
}

type manorSpot struct {
	land int16
	at   geom.ChunkPos
}

// resident is a player with an inventory and windows.
type resident struct {
	*entities.Player
	m      *manor
	inv    *inventory.Inventory
	screen *container.Screen
	hand   blocks.Player
	opened *out.OpenScreen
}

func (r *resident) Send(m out.Message) {
	if x, ok := m.(*out.OpenScreen); ok {
		r.opened = x
	}
}
func (r *resident) Drop(x item.Stack)    { r.m.ents.Throw(r.Player, x) }
func (r *resident) Held() int            { return r.Player.Held }
func (r *resident) Creative() bool       { return r.Abilities.Instabuild }
func (r *resident) Spectator() bool      { return r.Mode == entities.Spectator }
func (r *resident) Levels() int32        { return r.XP.Level }
func (r *resident) AddLevels(n int32)    { r.m.ents.AddLevels(r.Player, n) }
func (*resident) Reward(int32)           {}
func (*resident) Rand() enchant.Rand     { return enchant.NewSeeded(1) }
func (*resident) EnchantSeed() int32     { return 1 }
func (*resident) SetEnchantSeed(_ int32) {}

// inManor runs every script in a manor of its own, and in one of the versions, or in all of them when there are only a few or GOPHER_ROUNDS is set.
func inManor(t *testing.T, scripts map[string]func(m *manor)) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		turn := slices.Index(realVersions, d.Version.Name)
		if turn < 0 {
			t.Skip("needs a real version")
		}
		every, few := len(realVersions), len(scripts) <= len(realVersions) || os.Getenv("GOPHER_ROUNDS") != ""
		if race.Enabled { // ten times slower
			every, few = 5*every, false
		}
		for i, name := range slices.Sorted(maps.Keys(scripts)) {
			if few || i%every == turn {
				t.Run(name, func(t *testing.T) { openManor(t, d).run(scripts[name]) })
			}
		}
	})
}

func openManor(t *testing.T, d *registry.Data) *manor {
	m := &manor{t: t, d: d, want: map[int32]int64{}, away: map[manorSpot]map[int32]int64{}, files: map[manorSpot]*manorFile{}, absent: map[string]map[int32]int64{}, rests: map[entity.ID]uint64{}, rules: rules{}}
	for i, r := range d.GameRules {
		m.rules[d.Reg["minecraft:game_rule"].Keys[i]] = r.Default
	}
	for _, off := range []string{"random_tick_speed", "spawn_mobs", "spawn_monsters", "spawn_patrols", "spawn_phantoms", "spawn_wandering_traders", "spawn_wardens", "raids"} {
		m.rules[key.MC(off)] = 0
	}
	ok := func(err error) {
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
	}
	table, err := block.New(d)
	ok(err)
	types, err := entity.NewTypes(d)
	ok(err)
	m.goods, err = NewGoods(table, types, quietLog{t}, 1)
	ok(err)
	m.store, err = anvil.New(anvil.Options{Data: d, Folder: func(name key.Key) string { return string(name) }})
	ok(err)
	spells, err := m.goods.Loot.Spells()
	ok(err)
	words, err := codec.New(codec.Config{Table: codec.NewTable(), Data: d, Packets: d.Packets})
	ok(err)
	settings := entities.Usual()
	settings.TridentLife = math.MaxInt32 // or one in the ground goes after a minute, as in the game
	m.ents, err = entities.New(entities.Env{
		Settings: func(*tick.Level) entities.Settings { return settings },
		Data:     d, Items: m.goods.Items, Rules: m.rules, Loot: m.goods.Loot, Spells: spells, Audience: &hall{}, Sky: sky{}, Stores: m, Shops: m, Blasts: m, Ground: m, Seed: 1,
		Warn: func(err error) { t.Error(err) }, Travel: m.travel, Parting: func(p *entities.Player) { m.of(p).screen.Close(container.Died) },
		Component: words.Component, Wild: entities.Wild{Saddle: m.showMount},
	})
	ok(err)
	beings := NewBeings(d, m.ents, m, 1)
	m.blocks, err = blocks.New(blocks.Env{
		Data: d, Items: m.goods, Goods: m.goods, Spoils: m.goods, Rules: m.rules, Sky: sky{}, Audience: &hall{}, Beings: beings, Listener: blocks.Quiet{}, Log: quietLog{t}, Chained: 10000, Seed: 1,
	})
	ok(err)
	m.ents.SetFeeling(m.blocks)
	m.hands = NewHands(table, beings, &Screens{
		Blocks: m.blocks, Ents: m.ents, Log: quietLog{t}, Unlocks: m.goods.Unlocks, Of: func(p *entities.Player) *container.Screen { return m.of(p).screen }, Rest: &windows{},
	})
	m.hands.Pace = m.ents.Pace
	return m
}

// run plays a script and looks at its end whether everything is there once.
func (m *manor) run(script func(m *manor)) {
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		m.t.Fatal(err)
	}
	defer arena.Close()
	states, err := world.NewStates(m.d)
	if err != nil {
		m.t.Fatal(err)
	}
	pool := work.NewPool(2)
	defer pool.Close()
	var now atomic.Int64
	engine := tick.New(tick.Options{
		Clock: tick.Clock{Now: func() time.Duration { return time.Duration(now.Add(int64(tick.Period))) }, Pause: func() {}}, // nobody ever has to wait
		Pool:  pool, Plugins: &fake.Plugins{}, Slots: arena, Online: func() int { return 0 }, Log: silence{m.t},
	})
	for i, name := range []key.Key{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"} {
		dim := &world.Dimension{Key: name, Sections: 4, SkyLight: i == 0, Type: m.d.ID("minecraft:dimension_type", name)}
		if err := dim.Bind(arena, states); err != nil {
			m.t.Fatal(err)
		}
		w := world.New(dim)
		l := &tick.Level{Index: int16(i), Dim: dim, Blocks: w}
		m.lands = append(m.lands, l)
		m.ents.AddLevel(l)
		m.blocks.AddLevel(l, w)
		for x := int32(-manorSize); x <= manorSize; x++ {
			for z := int32(-manorSize); z <= manorSize; z++ {
				c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
				c.Status, c.LightValid = world.Full, true
				for i := range int32(256) {
					c.Set(i&15, 0, i>>4, m.state("stone"))
				}
				c.BuildHeights()
				if err := w.Add(c); err != nil {
					m.t.Fatal(err)
				}
				m.blocks.Attach(l, c)
			}
		}
		engine.AddLevel(l)
	}
	resume, stop := iter.Pull(func(yield func(struct{}) bool) {
		m.yield = yield
		defer func() {
			if x := recover(); x != nil { // the stack would be lost
				m.t.Errorf("%v\n%s", x, debug.Stack())
			}
		}()
		script(m)
		m.settle()
		m.check()
	})
	defer stop()
	m.blocks.Install(engine, pool.Workers())
	m.ents.Install(engine, pool.Workers())
	engine.AddEnd(manorEnd(func() {
		m.now++
		later := m.leaves
		m.leaves = nil
		for _, f := range later {
			f()
		}
		for _, r := range m.people {
			r.screen.Sync()
		}
		for _, l := range m.lands {
			w := l.Blocks.(*world.World)
			w.Time++
			w.ClearChanges()
		}
		if _, more := resume(); !more {
			engine.Stop("the script is over")
		}
	}))
	if err := engine.Run(context.Background()); err != nil {
		m.t.Fatal(err)
	}
}

type manorEnd func()

func (manorEnd) Name() string       { return "script" }
func (f manorEnd) Run(_ *tick.Tick) { f() }

// silence is a log that fails the test when something goes wrong.
type silence struct{ t *testing.T }

func (silence) Infof(string, ...any)                {}
func (silence) Warnf(string, ...any)                {}
func (s silence) Errorf(format string, args ...any) { s.t.Errorf(format, args...) }

// pass lets the server go on for some ticks.
func (m *manor) pass(ticks int) {
	for range ticks {
		if !m.yield(struct{}{}) {
			runtime.Goexit()
		}
	}
}

func (m *manor) until(what string, most int, so func() bool) {
	m.t.Helper()
	for n := 0; !so(); n++ {
		if n == most {
			m.t.Fatalf("after %d ticks still not: %s", most, what)
		}
		m.pass(1)
	}
}

// --- what the server does for blocks and beings ---------------------------------------------------------------------------

func (m *manor) of(p *entities.Player) *resident {
	for _, r := range m.people {
		if r.Player == p {
			return r
		}
	}
	return nil
}

func (m *manor) Hold(slots int) entities.Hold { return inventory.New(m.goods.Items, slots) }

func (m *manor) Fill(l *tick.Level, v *entity.Entity, table key.Key, seed int64, by *entity.Entity, into entities.Hold) {
	m.goods.Fill(blocks.Place{Level: l, Pos: block.At(v.Body.Pos), Cart: v}, table, seed, by, into)
}

func (m *manor) Show(p *entities.Player, v *entity.Entity, hold entities.Hold) bool {
	r, st := m.of(p), container.Station{Valid: func() bool { return m.ents.Handles(p, v) }}
	if hold.Len() == 5 {
		return r.screen.Open(r.screen.Hopper(st, hold.(*inventory.Inventory)), m.ents.NameOf(v))
	}
	w, err := r.screen.Chest(st, hold.(*inventory.Inventory))
	return err == nil && r.screen.Open(w, m.ents.NameOf(v))
}

// showMount shows the things of an animal like the server: what it wears is a copy, which every click compares with the animal.
func (m *manor) showMount(p *entities.Player, e *entity.Entity, bag entities.Hold) bool {
	r, gear := m.of(p), [...]uint8{entities.Saddle, entities.BodyArmor}
	chest, _ := bag.(*inventory.Inventory)
	worn := inventory.New(m.goods.Items, len(gear))
	worn.Watch(func(i int) {
		if now := worn.Get(i); !item.Equal(now, entities.LivingOf(e).Gear[gear[i]]) {
			m.ents.Harness(e, gear[i], now)
		}
	})
	same := func() bool {
		if body := entities.LivingOf(e); body.Dead() || m.ents.Bag(e) != bag || !m.ents.Handles(p, e) {
			return false
		}
		for i, slot := range gear {
			if now := entities.LivingOf(e).Gear[slot]; !item.Equal(now, worn.Get(i)) {
				worn.Set(i, now)
			}
		}
		return true
	}
	named := func(part string) func(item.Stack) bool {
		return func(s item.Stack) bool { return strings.Contains(string(m.d.Items[s.Item].Key), part) }
	}
	return same() && r.screen.Open(r.screen.Mount(container.Station{Valid: same}, int32(e.ID), chest, worn, named("saddle"), named("_armor")), m.ents.NameOf(e))
}

func (m *manor) Open(p *entities.Player, trader *entity.Entity, t *container.Trader) bool {
	r := m.of(p)
	w := r.screen.Merchant(container.Station{
		Valid: func() bool { return m.ents.Serves(p, trader) }, Closed: func() { m.ents.EndTrade(p, trader) },
	}, t)
	return w != nil && r.screen.Open(w, m.ents.NameOf(trader))
}

func (m *manor) travel(p *entities.Player, to entities.Place, _ string) bool {
	m.ents.Move(p.Entity, to)
	m.of(p).screen.Close(container.Teleported)
	return true
}

func (m *manor) Explode(l *tick.Level, b entities.Blast) {
	m.blocks.Explode(l, blocks.Explosion{
		At: b.At, Power: b.Power, Fire: b.Fire, Spares: b.Spares, Source: b.Source, By: b.By, Gust: b.Push, Works: b.Works, Walls: b.Walls, Harm: b.Harm, Small: b.Small, Large: b.Large,
		Sound: b.Sound,
	})
}

func (m *manor) Change(l *tick.Level, at geom.BlockPos, to registry.State) bool {
	return m.blocks.Set(l, at, to, true)
}

func (m *manor) Form(l *tick.Level, at geom.BlockPos, to registry.State, by *entity.Entity, event key.Key) bool {
	return m.blocks.Form(l, at, to, by, event)
}

func (m *manor) Measured(l *tick.Level, at geom.BlockPos)         { m.blocks.Measured(l, at) }
func (*manor) Hatch(*tick.Level, key.Key, geom.Vec3, string) bool { return false }
func (*manor) Revive(*tick.Level, geom.Vec3, float32, any) bool   { return false }
func (*manor) Release(blocks.Place, *blocks.Brood) blocks.Birth   { return blocks.NoRoom }
func (m *manor) Dispense(at blocks.Place, way geom.Face, kind string, s item.Stack, how *registry.Dispense) (item.Stack, bool) {
	return m.ents.Dispense(kind, entities.Dispenser{Level: at.Level, At: at.Pos, Way: way, Item: s, How: how})
}

// InPortal sends somebody to the same place on the other side at the end of the tick. Riders stay with what they ride, as on the server.
func (m *manor) InPortal(e *entity.Entity, at blocks.Place) {
	if e.Vehicle != 0 || m.rests[e.ID] > m.now {
		return
	}
	m.rests[e.ID] = m.now + portalRest
	id, from, to := e.ID, at.Level, m.lands[1]
	if strings.HasSuffix(m.nameOf(at.State), "end_portal") {
		to = m.lands[2]
	}
	if from != m.lands[0] {
		to = m.lands[0]
	}
	m.leaves = append(m.leaves, func() {
		if e := from.Ents.ByID(id); e != nil && e.Vehicle == 0 {
			m.goes(e, to, e.Body.Pos)
		}
	})
}

func (m *manor) goes(e *entity.Entity, to *tick.Level, at geom.Vec3) *entity.Entity {
	there := m.ents.Teleport(e, entities.Place{Level: to, Pos: at, Rot: e.Body.Rot}, entities.ThroughNether)
	if there != nil {
		m.rests[there.ID] = m.now + portalRest
	}
	return there
}

// --- things with numbers --------------------------------------------------------------------------------------------------

// thing makes some of an item that nobody has made before. more are other components, such as `"minecraft:max_damage":5`.
func (m *manor) thing(name string, count int32, more ...string) item.Stack {
	m.t.Helper()
	m.names = append(m.names, name)
	n := int32(len(m.names))
	m.want[n] = int64(count)
	label := fmt.Sprintf(`"minecraft:custom_data":{n:%d}`, n)
	if strings.HasSuffix(name, "shulker_box") { // of which the block keeps only the name
		label = fmt.Sprintf(`"minecraft:custom_name":"No. %d"`, n)
	}
	return m.stack(fmt.Sprintf(`{id:"minecraft:%s",count:%d,components:{%s}}`, name, count, strings.Join(append(more, label), ",")))
}

func (m *manor) stack(text string) item.Stack {
	m.t.Helper()
	c, err := nbt.Parse(text)
	if err != nil {
		m.t.Fatal(err)
	}
	st, err := m.goods.Items.Decode(c.(*nbt.Compound))
	if err != nil {
		m.t.Fatal(err)
	}
	return st
}

// count adds up the numbered things in the saved form of anything.
func count(v any, times int64, got map[int32]int64) {
	switch v := v.(type) {
	case *nbt.Compound:
		if v == nil {
			return
		}
		if n, ok := v.Int32("count"); ok && v.Has("id") {
			times *= int64(n)
		}
		parts, _ := v.Compound("components")
		data, _ := parts.Compound("minecraft:custom_data")
		if n, ok := data.Int32("n"); ok {
			got[n] += times
		}
		for _, from := range []struct {
			in   *nbt.Compound
			name string
		}{{parts, "minecraft:custom_name"}, {v, "CustomName"}} {
			name, _ := from.in.String(from.name)
			if digits, ok := strings.CutPrefix(name, "No. "); ok {
				n, _ := strconv.Atoi(digits)
				got[int32(n)] += times
			}
		}
		for name, x := range v.All() {
			if name != "weapon" { // of something that flies, which is the same as its item
				count(x, times, got)
			}
		}
	case *nbt.List:
		if v != nil {
			for _, x := range v.Items {
				count(x, times, got)
			}
		}
	}
}

// census returns how many there are of every number, in all lands and files and with all players.
func (m *manor) census() map[int32]int64 { return m.survey(count) }

// kind returns how many there are of an item, with or without a number, but not of those in chunks and with players that are away.
func (m *manor) kind(name string) int64 {
	return m.survey(func(v any, times int64, got map[int32]int64) { countKind(v, times, "minecraft:"+name, got) })[0]
}

func countKind(v any, times int64, name string, got map[int32]int64) {
	switch v := v.(type) {
	case *nbt.Compound:
		if n, ok := v.Int32("count"); ok && v.Has("id") {
			times *= int64(n)
			if id, _ := v.String("id"); id == name {
				got[0] += times
			}
		}
		for _, x := range v.All() {
			countKind(x, times, name, got)
		}
	case *nbt.List:
		if v != nil {
			for _, x := range v.Items {
				countKind(x, times, name, got)
			}
		}
	}
}

func (m *manor) survey(count func(v any, times int64, got map[int32]int64)) map[int32]int64 {
	got := map[int32]int64{}
	for _, l := range m.lands {
		for c := range l.Blocks.(*world.World).All() {
			for _, e := range c.Entities {
				count(m.blocks.EntityData(l, e.Pos), 1, got)
			}
		}
		for e := range l.Ents.(*entity.Index).All() {
			if v := l.Ents.ByID(e.Vehicle); !isPlayer(e) && (v == nil || isPlayer(v)) {
				count(m.ents.Save(e), 1, got)
			}
		}
	}
	for _, r := range m.people {
		count(m.ents.SavePlayer(r.Player), 1, got)
		for _, st := range append(r.screen.Grid().All(), r.screen.Window().Carried) {
			if !st.Empty() {
				count(m.goods.Items.Encode(st), 1, got)
			}
		}
	}
	for _, files := range []iter.Seq[map[int32]int64]{maps.Values(m.away), maps.Values(m.absent)} {
		for file := range files {
			for n, x := range file {
				got[n] += x
			}
		}
	}
	return got
}

func isPlayer(e *entity.Entity) bool {
	_, ok := e.Logic.(*entities.Player)
	return ok
}

// content adds up what the blocks and beings of a chunk have.
func (m *manor) content(l *tick.Level, c *world.Column, beings []*nbt.Compound) map[int32]int64 {
	got := map[int32]int64{}
	for _, e := range c.Entities {
		count(m.blocks.EntityData(l, e.Pos), 1, got)
	}
	for _, x := range beings {
		count(x, 1, got)
	}
	return got
}

// settle closes all windows, so that nothing is left at a mouse pointer or in a slot that empties itself.
func (m *manor) settle() {
	for _, r := range m.people {
		r.screen.Close(container.ByPlayer)
	}
	m.pass(1)
}

// check fails for everything that there is more or less of than there should be.
func (m *manor) check() {
	m.t.Helper()
	got := m.census()
	for i, name := range m.names {
		if n := int32(i + 1); got[n] > m.want[n] || got[n] < m.want[n] && !m.lossy {
			m.t.Errorf("there are %d of %s number %d, not %d", got[n], name, n, m.want[n])
		}
	}
}

// is calls check in the middle of a script, and says after what.
func (m *manor) is(after string) {
	m.t.Helper()
	before := m.t.Failed()
	if m.check(); m.t.Failed() && !before {
		m.t.Logf("this was after: %s", after)
	}
}

// --- land -----------------------------------------------------------------------------------------------------------------

func (m *manor) state(text string) registry.State {
	m.t.Helper()
	s, err := m.d.ParseState(text)
	if err != nil {
		m.t.Fatal(err)
	}
	return s
}

func (m *manor) nameOf(s registry.State) string {
	return strings.TrimPrefix(string(m.d.BlockOf(s).Key), "minecraft:")
}

func (m *manor) name(l *tick.Level, at geom.BlockPos) string {
	s, _ := l.Blocks.Get(at)
	return m.nameOf(s)
}

func (m *manor) put(l *tick.Level, at geom.BlockPos, text string) {
	m.t.Helper()
	m.blocks.Set(l, at, m.state(text), true)
}

// inside returns what a block holds.
func (m *manor) inside(l *tick.Level, at geom.BlockPos) *inventory.Inventory {
	m.t.Helper()
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		if e := c.Entity(at); e != nil {
			if d, ok := e.Data.(*blocks.Storage); ok {
				return d.Inventory.(*inventory.Inventory)
			}
		}
	}
	m.t.Fatalf("%s at %v holds nothing", m.name(l, at), at)
	return nil
}

// unload writes a chunk and takes it out of the world, in the order of the server.
func (m *manor) unload(l *tick.Level, p geom.ChunkPos) {
	m.t.Helper()
	w := l.Blocks.(*world.World)
	c := w.Column(p)
	if c == nil {
		return
	}
	beings := m.ents.UnloadChunk(l, p)
	m.write(l, c, beings)
	m.away[manorSpot{l.Index, p}] = m.content(l, c, beings)
	w.Remove(p)
}

// write saves a chunk when the server would, which trusts that whatever changes one marks it.
func (m *manor) write(l *tick.Level, c *world.Column, beings []*nbt.Compound) {
	m.t.Helper()
	at, now := manorSpot{l.Index, c.Pos}, map[geom.BlockPos]string{}
	for _, e := range c.Entities {
		now[e.Pos] = passing.ReplaceAllString(nbt.Format(m.blocks.EntityData(l, e.Pos)), "")
	}
	f := m.files[at]
	if f == nil || c.Dirty || f.beings || len(beings) > 0 {
		m.store.Freeze(c, beings)
		c.Dirty = false
		m.files[at] = &manorFile{len(beings) > 0, now}
		return
	}
	for p := range f.blocks {
		if _, there := now[p]; !there {
			now[p] = ""
		}
	}
	for p, is := range now {
		if was := f.blocks[p]; is != was {
			m.t.Errorf("%s at %v of %s would not be saved: it has %s, and its file %s", m.name(l, p), p, l.Dim.Key, is, was)
		}
	}
}

// passing changes by itself, and nothing is lost when a file has it a little older.
var passing = regexp.MustCompile(`(TransferCooldown|triggered):\d+b?`)

// saves writes what has changed, as the server does from time to time.
func (m *manor) saves() {
	m.t.Helper()
	for _, l := range m.lands {
		for c := range l.Blocks.(*world.World).All() {
			beings := slices.ContainsFunc(l.Ents.(*entity.Index).InChunk(c.Pos), func(e *entity.Entity) bool { return !isPlayer(e) })
			if m.write(l, c, nil); beings {
				m.files[manorSpot{l.Index, c.Pos}].beings = true
			}
		}
	}
}

// load brings a chunk back from its file.
func (m *manor) load(l *tick.Level, p geom.ChunkPos) {
	m.t.Helper()
	at := manorSpot{l.Index, p}
	if m.away[at] == nil {
		return
	}
	c, saved, err := m.store.Load(context.Background(), l.Dim, p)
	if err != nil {
		m.t.Fatal(err)
	}
	delete(m.away, at)
	if err := l.Blocks.(*world.World).Add(c); err != nil {
		m.t.Fatal(err)
	}
	m.blocks.Attach(l, c)
	var list []*entity.Entity
	for _, x := range saved {
		e, err := m.ents.Load(x)
		if err != nil {
			m.t.Fatal(err)
		}
		if l.Ents.ByUUID(e.UUID) != nil {
			m.t.Errorf("%s comes back twice", m.d.Entities[e.Type].Key)
			continue
		}
		if err := m.ents.Enter(e, l); err != nil {
			m.t.Fatal(err)
		}
		m.blocks.Track(l, e)
		list = append(list, e)
	}
	m.ents.File(l, p, list)
}

// reload lets a chunk be away for a tick.
func (m *manor) reload(l *tick.Level, p geom.ChunkPos) {
	m.t.Helper()
	m.unload(l, p)
	m.pass(1)
	m.load(l, p)
}

// summon makes a being from its saved form, such as `{id:"minecraft:donkey",Tame:1b}`.
func (m *manor) summon(l *tick.Level, at geom.Vec3, text string) *entity.Entity {
	m.t.Helper()
	c, err := nbt.Parse(text)
	if err != nil {
		m.t.Fatal(err)
	}
	e, err := m.ents.Load(withPos(c.(*nbt.Compound), at))
	if err == nil {
		err = m.ents.Enter(e, l)
	}
	if err != nil {
		m.t.Fatal(err)
	}
	m.blocks.Track(l, e)
	return e
}

func withPos(c *nbt.Compound, at geom.Vec3) *nbt.Compound {
	list := nbt.NewList(nbt.Double)
	for _, x := range []float64{at.X, at.Y, at.Z} {
		list.Append(x)
	}
	return c.Put("Pos", list)
}

// saved returns a stack in the form of files, for the text of summon.
func (m *manor) saved(st item.Stack) string { return nbt.Format(m.goods.Items.Encode(st)) }

// all returns the beings of a type, by rising id.
func (m *manor) all(l *tick.Level, name string) (list []*entity.Entity) {
	kind := m.d.ID("minecraft:entity_type", key.MC(name))
	for e := range l.Ents.(*entity.Index).All() {
		if e.Type == kind {
			list = append(list, e)
		}
	}
	slices.SortFunc(list, func(x, y *entity.Entity) int { return int(x.ID - y.ID) })
	return list
}

// --- people ---------------------------------------------------------------------------------------------------------------

func (m *manor) player(name string) *resident {
	r := &resident{m: m, inv: inventory.New(m.goods.Items, inventory.PlayerSize)}
	var id entity.UUID
	copy(id[:], name)
	r.Player = m.ents.NewPlayer(id, name, r.inv, entities.Survival)
	r.Ender, r.Client, r.hand = inventory.New(m.goods.Items, 27), r, m.hands.Of(r.Player)
	r.screen = container.NewScreen(m.goods.Book, r, r.inv, nil)
	return r
}

func (m *manor) join(name string, l *tick.Level, at geom.Vec3) *resident {
	r := m.player(name)
	m.people = append(m.people, r)
	m.ents.Join(r.Player, entities.Place{Level: l, Pos: at})
	return r
}

// quit lets a player leave the way the server does, and returns its file.
func (r *resident) quit() *nbt.Compound {
	r.screen.Leave()
	rides := nbt.NewCompound()
	r.m.ents.TakeVehicle(r.Player, rides)
	c := r.m.ents.SavePlayer(r.Player)
	for name, x := range rides.All() {
		c.Put(name, x)
	}
	r.m.ents.Leave(r.Player)
	r.m.people = slices.DeleteFunc(r.m.people, func(o *resident) bool { return o == r })
	_, c, err := nbt.Decode(nbt.Encode(nil, "", c))
	if err != nil {
		r.m.t.Fatal(err)
	}
	r.m.absent[r.Name] = map[int32]int64{}
	count(c, 1, r.m.absent[r.Name])
	return c
}

// back lets somebody join again with its file.
func (m *manor) back(name string, file *nbt.Compound) *resident {
	r := m.player(name)
	at := m.ents.LoadPlayer(r.Player, file)
	delete(m.absent, name)
	m.people = append(m.people, r)
	m.ents.Join(r.Player, at)
	return r
}

func (r *resident) land() *tick.Level { return r.m.ents.Level(r.Entity) }

// gives puts a stack into a slot of the inventory: 0 to 8 are at hand.
func (r *resident) gives(slot int, st item.Stack) *resident {
	r.m.t.Helper()
	if !r.inv.Get(slot).Empty() {
		r.m.t.Fatalf("slot %d has something already", slot)
	}
	r.inv.Set(slot, st)
	return r
}

// uses clicks on the top of a block with the main hand, and then uses what is in it, as the server does.
func (r *resident) uses(at geom.BlockPos) { r.clicks(at, geom.Up) }

func (r *resident) clicks(at geom.BlockPos, side geom.Face) {
	r.clicksAt(at, side, [3]float32{0.5, 0.5, 0.5})
}

func (r *resident) clicksAt(at geom.BlockPos, side geom.Face, cursor [3]float32) {
	c := in.UseOn{Pos: at, Face: side, Cursor: cursor}
	if r.m.blocks.ClickOn(r.hand, &c) == blocks.Passed {
		r.m.ents.UseOn(r.Player, false, at, side, c.Cursor)
	}
}

func (r *resident) usesAir(off bool) {
	if !r.m.blocks.Use(r.hand, off) {
		r.m.ents.UseItem(r.Player, off)
	}
}

func (r *resident) touches(e *entity.Entity) bool {
	return r.m.ents.Interact(r.Player, e, entities.Touch{At: geom.Vec3{Y: 0.5}})
}

func (r *resident) clickSlot(slot int, button int8, mode in.ClickMode) {
	r.screen.Click(in.Click{Container: r.screen.Window().ID(), Slot: int16(slot), Button: button, Mode: mode})
}

func (r *resident) left(slot int)  { r.clickSlot(slot, 0, in.Pickup) }
func (r *resident) shift(slot int) { r.clickSlot(slot, 0, in.QuickMove) }

// slotOf finds a place of the inventory in the open window.
func (r *resident) slotOf(place int) int {
	return slices.IndexFunc(r.screen.Window().Slots, func(x inventory.Slot) bool { return x.Inv == r.inv && x.Index == place })
}

func (m *manor) nameOfItem(st item.Stack) string {
	return strings.TrimPrefix(string(m.d.Items[st.Item].Key), "minecraft:")
}

func p3(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: y, Z: z} }
