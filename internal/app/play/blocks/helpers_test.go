package blocks

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/race"
)

// scene is a small world whose ticks a test runs by hand.
type scene struct {
	t      testing.TB
	data   *registry.Data
	b      *Blocks
	l      *level
	crowd  *crowd
	news   *news
	rules  rules
	sky    *sky
	random bool             // random ticks run too
	spread func(*tick.Tick) // replaces the search for them
	ticks  uint64
	worn   int32
}

const size = 3 // chunks to each side of the origin

func newScene(t testing.TB, change ...func(*Env)) *scene {
	return sceneOf(t, usualVersion(t), "minecraft:overworld", change...)
}

func sceneOf(t testing.TB, d *registry.Data, dimension key.Key, change ...func(*Env)) *scene {
	t.Helper()
	s := &scene{t: t, data: d, news: &news{}, sky: &sky{}, rules: rules{
		"minecraft:random_tick_speed": 3, "minecraft:block_drops": 1, "minecraft:entity_drops": 1, "minecraft:water_source_conversion": 1,
		"minecraft:tnt_explodes": 1, "minecraft:projectiles_can_break_blocks": 1, "minecraft:fire_spread_radius_around_player": -1, "minecraft:spread_vines": 1, "minecraft:max_snow_accumulation_height": 1,
		"minecraft:block_explosion_drop_decay": 1, "minecraft:mob_griefing": 1, "minecraft:command_blocks_work": 1, "minecraft:send_command_feedback": 1,
		"minecraft:max_command_sequence_length": 65536,
	}}
	types, err := entity.NewTypes(d)
	if err != nil {
		t.Fatal(err)
	}
	s.crowd = &crowd{scene: s, store: entity.NewIndex(dimension), types: types, hangs: map[being]item.Stack{}}
	env := Env{Data: d, Items: tools{d, &s.worn}, Rules: s.rules, Sky: s.sky, Audience: s.news, Beings: s.crowd, Spoils: spoils{d}, Goods: goods{}, Log: logs{t, new([]string)}, Chained: 100000, Seed: 7}
	for _, f := range change {
		f(&env)
	}
	if s.b, err = New(env); err != nil {
		t.Fatal(err)
	}
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	arena, err := offheap.New[world.Class, world.Ref](512<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	dim := &world.Dimension{Key: dimension, Type: d.ID("minecraft:dimension_type", dimension), MinY: -16, Sections: 6, SkyLight: dimension != "minecraft:the_nether"}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	for x := int32(-size); x < size; x++ {
		for z := int32(-size); z < size; z++ {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			c.Status, c.LightValid = world.Full, true
			for i := range c.Sec {
				if err := c.SetLevels(world.Sky, i, world.Uniform(dim.SkyLight)); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Add(c); err != nil {
				t.Fatal(err)
			}
		}
	}
	l := &tick.Level{Dim: dim, Blocks: w, Ents: s.crowd.store}
	s.b.AddLevel(l, w)
	s.b.picks = make([]picks, 4)
	s.l = s.b.of(l)
	return s
}

func p3(x, y, z int32) pos { return pos{X: x, Y: y, Z: z} }

func (s *scene) state(text string) state {
	s.t.Helper()
	st, err := s.data.ParseState(text)
	if err != nil {
		s.t.Fatal(err)
	}
	return st
}

// put sets a block like a command does, with all updates.
func (s *scene) put(p pos, text string) {
	s.t.Helper()
	was := s.l.get(p)
	s.b.Place(s.l.Level, p, s.written(text), false)
	s.b.Notify(s.l.Level, p, was)
}

// written parses a block like a command does: properties in the text stay as they are.
func (s *scene) written(text string) command.Block {
	s.t.Helper()
	b := command.Block{State: s.state(text)}
	_, props, _ := strings.Cut(strings.TrimSuffix(text, "]"), "[")
	for _, p := range strings.Split(props, ",") {
		name, _, _ := strings.Cut(p, "=")
		b.Fixed = append(b.Fixed, name)
	}
	return b
}

// raw sets a block without anybody noticing.
func (s *scene) raw(p pos, text string) { s.l.world.Set(p, s.state(text)) }

func (s *scene) fill(a, b pos, text string) {
	st := s.state(text)
	for x := min(a.X, b.X); x <= max(a.X, b.X); x++ {
		for y := min(a.Y, b.Y); y <= max(a.Y, b.Y); y++ {
			for z := min(a.Z, b.Z); z <= max(a.Z, b.Z); z++ {
				s.l.world.Set(p3(x, y, z), st)
			}
		}
	}
}

// floor puts a layer of stone at height 0.
func (s *scene) floor() *scene {
	s.fill(p3(-40, 0, -40), p3(40, 0, 40), "stone")
	return s
}

func (s *scene) text(p pos) string {
	return strings.TrimPrefix(string(s.data.AppendState(nil, s.l.get(p))), "minecraft:")
}

func (s *scene) name(p pos) string {
	name, _, _ := strings.Cut(s.text(p), "[")
	return name
}

// expect checks a block. Only the given properties count.
func (s *scene) expect(p pos, text string) {
	s.t.Helper()
	name, props, _ := strings.Cut(text, "[")
	got := s.l.get(p)
	ok := s.name(p) == name
	if ok && props != "" {
		for _, prop := range strings.Split(strings.TrimSuffix(props, "]"), ",") {
			k, v, _ := strings.Cut(prop, "=")
			now, _ := s.data.BlockOf(got).Value(got, k)
			ok = ok && now == v
		}
	}
	if !ok {
		s.t.Errorf("at %v is %s, want %s", p, s.text(p), text)
	}
}

func (s *scene) is(p pos, property block.Property) bool { return s.b.table.Is(s.l.get(p), property) }

// run lets the time go on.
func (s *scene) run(ticks int) {
	for range ticks {
		s.ticks++
		t := &tick.Tick{Number: s.ticks, Levels: []*tick.Level{s.l.Level}}
		s.l.world.Time++
		s.b.hot = s.b.env.Listener.Wants()
		s.b.each((*level).findEnds)
		s.b.runBlockTicks(t)
		s.b.runFluidTicks(t)
		s.b.advanceDigging(t)
		if s.random {
			if s.spread != nil {
				s.spread(t)
			} else {
				s.search(t)
			}
			s.b.runRandomTicks(t)
		}
		s.b.runBlockEvents(t)
		s.b.runBodies(t)
		s.b.runBlockEntities(t)
		s.b.runVibrations(t)
		s.b.EndTick()
	}
}

// regions lists every region once, like the engine does.
func (s *scene) regions(t *tick.Tick) (keys []tick.RegionKey) {
	for _, k := range (randomTicks{s.b}).Regions(t, nil) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

func (s *scene) search(t *tick.Tick) {
	r := randomTicks{s.b}
	for _, key := range s.regions(t) {
		var chunks []geom.ChunkPos
		for c := range s.l.world.All() {
			if c.Pos.X>>tick.RegionShift == key.X && c.Pos.Z>>tick.RegionShift == key.Z {
				chunks = append(chunks, c.Pos)
			}
		}
		race.Apart(len(chunks), len(s.b.picks), func(w, i int) { r.Compute(t, w, key, chunks[i:i+1], nil) })
	}
}

// until runs until something is true, and fails when that takes too long.
func (s *scene) until(most int, what string, f func() bool) int {
	s.t.Helper()
	for i := range most {
		if f() {
			return i
		}
		s.run(1)
	}
	if !f() {
		s.t.Fatalf("not after %d ticks: %s", most, what)
	}
	return most
}

// --- the rest of the server, as small as possible -------------------------------------------------------------------

type rules map[key.Key]int32

func (r rules) Rule(_ *tick.Level, name key.Key) int32 { return r[name] }
func (r rules) Difficulty(*tick.Level) uint8           { return 2 * uint8(1-r["peaceful"]) }

type sky struct {
	rain, thunder bool
	time, over    int64
	dark          uint8
}

func (s *sky) Raining(*tick.Level) bool    { return s.rain }
func (s *sky) Thundering(*tick.Level) bool { return s.thunder }
func (s *sky) DayTime(*tick.Level) int64   { return s.time }
func (s *sky) Darkness(*tick.Level) uint8  { return s.dark }

// Clock is the time everywhere, but for an overworld beside the level of the test.
func (s *sky) Clock(l *tick.Level, _ key.Key) int64 {
	if l.Index > 0 {
		return s.over
	}
	return s.time
}

type logs struct {
	t     testing.TB
	warns *[]string
}

func (l logs) Warnf(format string, args ...any) {
	*l.warns = append(*l.warns, fmt.Sprintf(format, args...))
}
func (l logs) Errorf(format string, args ...any) { l.t.Errorf(format, args...) }

// news counts what players would hear.
type news struct {
	events  []out.BlockEvent
	sounds  []registry.ID
	happens []out.WorldEvent
	cracks  []int8
	shown   []out.BlockChange
	except  []entity.ID // of every message
	sources []uint8     // of each of the sounds
	deaf    []entity.ID // who does not get each of them
	hushed  []geom.BlockPos
	specks  []out.Particles
}

func (n *news) Nearby(_ *tick.Level, _ geom.Vec3, _ float64, except entity.ID, m out.Message) {
	n.except = append(n.except, except)
	switch m := m.(type) {
	case *out.BlockEvent:
		n.events = append(n.events, *m)
	case *out.BlockChange:
		n.shown = append(n.shown, *m)
	case *out.Sound:
		n.sounds, n.sources, n.deaf = append(n.sounds, m.ID), append(n.sources, m.Source), append(n.deaf, except)
	case *out.WorldEvent:
		n.happens = append(n.happens, *m)
	case *out.BreakProgress:
		n.cracks = append(n.cracks, m.Stage)
	case *out.Particles:
		n.specks = append(n.specks, *m)
	}
}

func (*news) Chunk(*tick.Level, geom.ChunkPos, out.Message) {}
func (n *news) Hush(_ *tick.Level, at geom.BlockPos)        { n.hushed = append(n.hushed, at) }

// crowd holds the entities.
type crowd struct {
	players  []*builder
	arrived  int // chunks
	creaks   creaks
	far      *geom.Vec3 // where the only player is, nil for everywhere
	omen     bool
	broods   []Brood
	frames   map[pos]int                  // that look east
	cargo    map[*entity.Entity]Inventory // of vehicles
	orders   map[*entity.Entity]int32     // how often the command of a minecart has worked
	scene    *scene
	store    *entity.Index
	types    *entity.Types
	last     entity.ID
	seed     int64 // of the world
	dropped  map[string]int32
	poured   int
	guests   []*entity.Entity // who may not touch any block
	hung     int
	loose    []*entity.Entity // who falls off before a piston
	fallen   []*entity.Entity
	hangs    map[being]item.Stack
	popped   int // stacks
	burning  bool
	shot     item.Stack // what an adventurer shoots, nothing for all others
	hurt     map[key.Key]float32
	served   [][2]geom.Vec3 // places and speeds of what Serve has made
	points   int32
	blast    out.Burst
	blasts   int
	burst    *geom.Vec3 // where the last hit of a blast came from, nil without a place
	hatched  []key.Key
	built    []geom.BlockPos // what the last one is made of
	cradle   geom.Vec3       // of the last one
	skids    []*entity.Entity
	shots    int
	portals  int
	ailing   []key.Key
	dead     *entity.Entity
	refuses  bool // everything that spawners let out
	refused  int
	pushed   geom.Vec3
	hear     func() // is called for every stack
	flashes  []flash
	warned   int32
	darkened []int32
	hushed   bool
	sneaks   bool

	shattered int
	keen      []*entity.Entity
	heard     []registry.ID
	notes     int
	music     int
	songs     int
	angered   int
	cats      map[pos]bool // that sit on chests
	walled    bool         // no bee gets out
	doors     []pos        // through which bees tried to
	flown     []*nbt.Compound
	chased    []being // by the bees that flew out
}

type flash struct {
	at  geom.BlockPos
	rod bool
}

func (c *crowd) Omen(*entity.Entity) bool { return c.omen }
func (c *crowd) Dismiss(e *entity.Entity) { c.Remove(nil, e) }
func (c *crowd) Catch(*entity.Entity)     {}
func (c *crowd) Skid(e *entity.Entity)    { c.skids = append(c.skids, e) }

func (c *crowd) LandArrives(*tick.Level, *world.Column)     { c.arrived++ }
func (c *crowd) HearNote(*tick.Level, geom.BlockPos)        { c.notes++ }
func (c *crowd) WorldSeed(*tick.Level) int64                { return c.seed }
func (c *crowd) HearMusic(*tick.Level, geom.BlockPos)       { c.music++ }
func (c *crowd) HearSong(*tick.Level, geom.BlockPos)        { c.songs++ }
func (c *crowd) AngerBees(*tick.Level, geom.BlockPos)       { c.angered++ }
func (c *crowd) CatOn(_ *tick.Level, at geom.BlockPos) bool { return c.cats[at] }

func (c *crowd) PlayerOf(e *entity.Entity) Player {
	for _, p := range c.players {
		if p.body == e {
			return p
		}
	}
	return nil
}

func (c *crowd) LeaveHive(_ *tick.Level, door geom.BlockPos, bee *nbt.Compound, angryAt *entity.Entity) bool {
	c.doors = append(c.doors, door)
	if !c.walled {
		c.flown, c.chased = append(c.flown, bee), append(c.chased, angryAt)
	}
	return !c.walled
}

func (c *crowd) Afflict(_ *entity.Entity, effect key.Key, _, _ int32, _ bool, _ string) {
	c.ailing = append(c.ailing, effect)
}

func (c *crowd) Lift(e *entity.Entity, up float64)  { e.Body.Pos.Y += up }
func (c *crowd) Push(e *entity.Entity, v geom.Vec3) { c.pushed, e.Body.Vel = v, v }

func (c *crowd) Describe(e *entity.Entity) Being {
	name := c.scene.data.Entities[e.Type].Key
	living := name == "minecraft:cow" || name == "minecraft:stray" || name == "minecraft:player"
	return Being{Eyes: 0.5, Living: living, Dead: e == c.dead, InTheWay: living, Weighs: true, Burning: c.burning, Noisy: !c.hushed, Sneaking: c.sneaks}
}

func (*crowd) ShotMayGrief(*entity.Entity) bool { return true }
func (c *crowd) Smashes(_ *entity.Entity, may func(item.Stack) bool) bool {
	return c.shot.Count == 0 || may(c.shot)
}

func (c *crowd) Spawn(_ *tick.Level, kind registry.ID, at, speed geom.Vec3, logic any) *entity.Entity {
	c.last++
	e := c.types.New(c.last, entity.UUID{byte(c.last), byte(c.last >> 8), byte(c.last >> 16)}, kind)
	e.Logic, e.Body.Pos, e.Body.Vel = logic, at, speed
	e.Next = e.Body
	c.store.Add(e)
	return e
}

func (c *crowd) Fall(at Place, kind registry.ID, _ registry.State, logic any, leave func()) *entity.Entity {
	leave()
	return c.Spawn(at.Level, kind, at.Pos.Foot(), geom.Vec3{}, logic)
}

func (c *crowd) Hang(_ *tick.Level, at geom.Vec3, s item.Stack, after int64) *entity.Entity {
	c.hung++
	e := c.add("ominous_item_spawner", at)
	if e != nil {
		e.Extra = nbt.NewCompound().Put(savedOmen, after)
		c.hangs[e] = s
	}
	return e
}

func (c *crowd) LetGo(e *entity.Entity, _ func(item.Stack) *registry.Dispense) bool {
	s := c.hangs[e]
	c.Throw(nil, e.Body.Pos, geom.Vec3{}, s)
	return s.Count > 0
}

func (c *crowd) add(kind string, at geom.Vec3) *entity.Entity {
	return c.Spawn(nil, c.scene.data.ID("minecraft:entity_type", key.MC(kind)), at, geom.Vec3{}, nil)
}

func (c *crowd) Revive(*tick.Level, geom.Vec3, float32, any) bool {
	c.hatched = append(c.hatched, "minecraft:copper_golem")
	return !c.refuses
}

func (c *crowd) Hatch(_ *tick.Level, kind key.Key, at geom.Vec3, _ string) bool {
	c.hatched, c.cradle = append(c.hatched, kind), at
	return !c.refuses
}

func (c *crowd) Build(l *tick.Level, kind key.Key, at geom.Vec3, why string, of []geom.BlockPos) bool {
	c.built = of
	return c.Hatch(l, kind, at, why)
}

func (c *crowd) Release(_ Place, b *Brood) Birth {
	if c.refuses {
		c.refused++
		return Refused
	}
	kind, _ := b.Being.String("id")
	if int32(len(c.hatched)) >= b.Crowd {
		return Crowded
	}
	c.hatched, c.broods = append(c.hatched, key.Key(kind)), append(c.broods, *b)
	if b.Trial {
		b.Born = c.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 3.5})
	}
	return Born
}

func (c *crowd) Remove(_ *tick.Level, e *entity.Entity) { c.store.Remove(e.ID, entity.Discarded) }

func (c *crowd) Pop(_ *tick.Level, _ geom.BlockPos, s item.Stack) {
	if c.dropped == nil {
		c.dropped = map[string]int32{}
	}
	c.popped++
	c.dropped[strings.TrimPrefix(string(c.scene.data.Items[s.Item].Key), "minecraft:")] += s.Count
	if c.hear != nil {
		c.hear()
	}
}

func (c *crowd) Withhold(_ *tick.Level, do func()) []*entity.Entity { do(); return nil }
func (c *crowd) Let(*tick.Level, []*entity.Entity)                  {}

func (c *crowd) Erase(e *entity.Entity, _ string) { c.store.Remove(e.ID, entity.Discarded) }

func (c *crowd) Wearer(Place, geom.Face, item.Stack) *entity.Entity { return nil }

func (c *crowd) Throw(l *tick.Level, _, _ geom.Vec3, s item.Stack) { c.Pop(l, pos{}, s) }
func (c *crowd) Serve(l *tick.Level, at, speed geom.Vec3, s item.Stack) {
	c.served = append(c.served, [2]geom.Vec3{at, speed})
	c.Pop(l, pos{}, s)
}
func (c *crowd) Award(_ *tick.Level, _ geom.Vec3, points int32) { c.points += points }

func (c *crowd) Blow(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity, from *geom.Vec3) bool {
	c.Hurt(e, damage, amount, by, direct)
	c.burst = from
	return true
}

func (c *crowd) Hurt(_ *entity.Entity, damage key.Key, amount float32, _, _ *entity.Entity) {
	if c.hurt == nil {
		c.hurt = map[key.Key]float32{}
	}
	c.hurt[damage] += amount
}
func (c *crowd) Shatter(*entity.Entity, bool) { c.shattered++ }
func (c *crowd) Scald(e *entity.Entity, _ geom.BlockPos) {
	c.Hurt(e, "minecraft:lava", 4, nil, nil)
}
func (c *crowd) InPortal(*entity.Entity, Place) { c.portals++ }
func (c *crowd) Douse(*entity.Entity) bool {
	was := c.burning
	c.burning = false
	return was
}

func (c *crowd) Dislodge(e *entity.Entity) bool {
	if slices.Contains(c.loose, e) {
		c.fallen = append(c.fallen, e)
		return true
	}
	return false
}
func (c *crowd) Pour(*tick.Level, geom.BlockPos, item.Stack) { c.poured++ }
func (*crowd) Tie(*entity.Entity, geom.BlockPos, bool) bool  { return false }
func (c *crowd) Signal(_ *tick.Level, at geom.BlockPos, side geom.Face) int {
	if n, ok := c.frames[at]; ok && side == geom.East {
		return n
	}
	return -1
}
func (c *crowd) Thunder(_ *tick.Level, at geom.BlockPos, rod bool) {
	c.flashes = append(c.flashes, flash{at, rod})
}
func (c *crowd) PlayerBehind(e *entity.Entity) entity.ID {
	if c.scene.data.Entities[e.Type].Key == "minecraft:player" {
		return e.ID
	}
	return 0
}
func (c *crowd) Warn(*tick.Level, geom.BlockPos, *entity.Entity) (int32, bool) {
	c.warned++
	return c.warned, c.warned <= 4
}
func (c *crowd) Darken(_ *tick.Level, _ geom.BlockPos, level int32) {
	c.darkened = append(c.darkened, level)
}
func (c *crowd) Keen(*tick.Level) []*entity.Entity { return c.keen }
func (c *crowd) Hear(e *entity.Entity, what registry.ID, _ geom.Vec3, _ *entity.Entity) {
	c.heard = append(c.heard, what)
}

func (c *crowd) MayTouch(e *entity.Entity, _ geom.BlockPos) bool {
	return !slices.Contains(c.guests, e)
}
func (c *crowd) PlayerNear(_ *tick.Level, _ geom.Vec3, _ float64, draws bool) bool {
	return !c.creaks.alone && !(draws && c.creaks.ignored)
}
func (c *crowd) PlayerAround(_ *tick.Level, x, z, distance float64) bool {
	return c.far == nil || math.Hypot(c.far.X-x, c.far.Z-z) < distance
}
func (c *crowd) Blasted(_ *tick.Level, m *out.Burst, _ *entity.Entity, _ map[entity.ID]geom.Vec3) {
	c.blasts++
	c.blast = *m
}

// lying is a dropped item.
type lying struct{ stack item.Stack }

func (c *crowd) Stack(e *entity.Entity) item.Stack {
	if l, ok := e.Logic.(*lying); ok {
		return l.stack
	}
	return item.Stack{}
}

func (c *crowd) SetStack(l *tick.Level, e *entity.Entity, s item.Stack) {
	if s.Count == 0 {
		c.Remove(l, e)
		return
	}
	e.Logic.(*lying).stack = s
}

func (c *crowd) Dispense(_ Place, _ geom.Face, kind string, s item.Stack, _ *registry.Dispense) (item.Stack, bool) {
	if kind != "shoot_projectile" {
		return s, false
	}
	c.shots++
	s.Count--
	return s, true
}

// goods are inventories that fit any test.
type goods struct{}

type shelf struct {
	slots   []item.Stack
	watcher func(int)
	retired bool
}

func (g goods) Inventory(n int) Inventory { return &shelf{slots: make([]item.Stack, n)} }

// Roast makes the item with the next number in ten ticks of everything but bone meal.
func (goods) Roast(s item.Stack) (item.Stack, int32, key.Key, bool) {
	return item.Stack{Item: s.Item + 1, Count: 1}, 10, "test:meal", s.Item > 0
}

func (goods) Fill(_ Place, _ key.Key, _ int64, _ *entity.Entity, into Inventory) {
	into.Set(0, item.Stack{Item: 1, Count: 1})
}
func (s *shelf) Len() int { return len(s.slots) }
func (s *shelf) Put(i int, st item.Stack) item.Stack {
	there := s.slots[i]
	n := min(64-there.Count, st.Count)
	if s.retired || n <= 0 || there.Count > 0 && there.Item != st.Item {
		return st
	}
	s.Set(i, item.Stack{Item: st.Item, Count: there.Count + n})
	return st.WithCount(st.Count - n)
}

func (s *shelf) Take(i int, n int32) item.Stack {
	st := s.slots[i]
	n = min(n, st.Count)
	s.Set(i, st.WithCount(st.Count-n))
	return st.WithCount(n)
}

func (s *shelf) Retire() (list []item.Stack) {
	for i := range s.slots {
		if st := s.Take(i, 64); st.Count > 0 {
			list = append(list, st)
		}
	}
	s.retired = true
	return list
}

func (s *shelf) Abandon() { s.Retire() }

func (s *shelf) Get(i int) item.Stack { return s.slots[i] }
func (s *shelf) Watch(f func(int))    { s.watcher = f }

func (s *shelf) Set(i int, st item.Stack) {
	if s.retired {
		return
	}
	s.slots[i] = st
	if s.watcher != nil {
		s.watcher(i)
	}
}

func (s *shelf) Read(l *nbt.List) {
	clear(s.slots)
	if l == nil {
		return
	}
	for _, c := range nbt.Compounds(l) {
		slot, _ := c.Int64("Slot")
		id, _ := c.Int32("id")
		count, _ := c.Int32("count")
		if slot >= 0 && slot < int64(len(s.slots)) {
			s.slots[slot] = item.Stack{Item: registry.ID(id), Count: count}
		}
	}
}

func (s *shelf) Write() *nbt.List {
	l := &nbt.List{}
	for i, st := range s.slots {
		if st.Count > 0 {
			l.Append(nbt.NewCompound().Put("Slot", int8(i)).Put("id", int32(st.Item)).Put("count", st.Count))
		}
	}
	return l
}

// kiln turns everything in its first slot into the item with the next number, one in ten ticks.
type kiln struct {
	shelf
	ticks int
}

func (goods) Recipes() uint64 { return 0 }

func (goods) Machine(class string) Machine {
	if class != "FurnaceBlock" {
		return nil
	}
	return &kiln{shelf: shelf{slots: make([]item.Stack, 3)}}
}

func (k *kiln) Inventory() Inventory { return &k.shelf }
func (k *kiln) Working() int         { return min(int(k.slots[0].Count), 1) }
func (k *kiln) Experience() int32    { return int32(k.ticks / 10) }
func (k *kiln) Read(*nbt.Compound)   {}
func (k *kiln) Write(*nbt.Compound)  {}

func (k *kiln) Listen(Worker) {}
func (k *kiln) Tick() Work {
	if k.slots[0].Count == 0 {
		return Work{Idle: true}
	}
	if k.ticks++; k.ticks%10 != 0 {
		return Work{}
	}
	k.slots[2] = item.Stack{Item: k.slots[0].Item + 1, Count: k.slots[2].Count + 1}
	k.slots[0].Count--
	return Work{Changed: true}
}

func (k *kiln) Reach(side geom.Face) []Port {
	switch side {
	case geom.Up:
		return []Port{{Inventory: &k.shelf}}
	case geom.Down:
		return []Port{{Inventory: &k.shelf, Index: 2, Takes: func(item.Stack) bool { return false }}}
	}
	return []Port{{Inventory: &k.shelf, Index: 1}}
}

// spoils drops the item of every block. Only one half of a door, a tall plant or a bed counts.
type spoils struct{ d *registry.Data }

func (s spoils) Drops(_ *tick.Level, dst []item.Stack, b *Broken) []item.Stack {
	half, _ := s.d.BlockOf(b.State).Value(b.State, "half")
	part, _ := s.d.BlockOf(b.State).Value(b.State, "part")
	if id := s.d.BlockOf(b.State).Item; id > 0 && half != "upper" && part != "foot" {
		dst = append(dst, item.Stack{Item: id, Count: 1})
	}
	return dst
}
func (s spoils) Roll(_ *tick.Level, dst []item.Stack, _ key.Key, _ *Broken) []item.Stack { return dst }
func (s spoils) Entire(b *Broken) item.Stack {
	return item.Stack{Item: s.d.BlockOf(b.State).Item, Count: int32(len(beesIn(b.Entity)))}
}
func (spoils) Experience(_ item.Stack, points int32) int32 { return points }
func (spoils) Enchanted(item.Stack, key.Key) bool          { return false }

type tools struct {
	d    *registry.Data
	worn *int32 // counts the points that anything wore off
}

func (t tools) StackSize(s item.Stack) int32 {
	if strings.HasSuffix(string(t.d.Items[s.Item].Key), "axe") {
		return 1
	}
	return 64
}

func (t tools) Tool(s item.Stack) Tool {
	switch t.d.Items[s.Item].Key {
	case "minecraft:shears":
		return Tool{Speed: 1, Wear: 1}
	case "minecraft:diamond_pickaxe":
	default:
		return Tool{}
	}
	table, _ := block.New(t.d)
	stone := table.NewSet()
	for i := range t.d.Blocks {
		if t.d.States[t.d.Blocks[i].Default].Flags&registry.NeedsTool != 0 {
			stone.Add(registry.ID(i))
		}
	}
	return Tool{Rules: []ToolRule{{Blocks: stone, Speed: 8, Drops: 1}}, Speed: 1, Wear: 1}
}
func (t tools) Wear(_ item.Stack, points int32) int32 {
	*t.worn += points
	return 0
}
func (tools) Worn(s item.Stack, _ int32) item.Stack { return s }
func (t tools) Bottled() item.Stack {
	return item.Stack{Item: t.d.ID("minecraft:item", "minecraft:potion"), Count: 1}
}
func (t tools) IsWater(s item.Stack) bool {
	return strings.HasSuffix(string(t.d.Items[s.Item].Key), "potion")
}
func (t tools) Parries(s item.Stack) bool {
	return s.Count > 0 && s.Item == t.d.ID("minecraft:item", "minecraft:shield")
}
func (t tools) Compost(s item.Stack) (registry.Compost, bool)             { return t.d.Compost(s.Item) }
func (t tools) Transformer(s item.Stack) string                           { return t.d.Items[s.Item].Transformer }
func (tools) Layers(Place, Sky, *entity.Entity, item.Stack) (int32, bool) { return 0, false }
func (tools) Behaviour(key.Key) *registry.Dispense                        { return nil }
func (tools) Transforms(key.Key) ([]Transform, bool)                      { return nil, false }
func (t tools) Dispense(s item.Stack) *registry.Dispense {
	if int(s.Item) < len(t.d.Dispense) {
		return &t.d.Dispense[s.Item]
	}
	return nil
}
func (tools) FitsInBox(item.Stack) bool           { return true }
func (tools) Properties(item.Stack) *nbt.Compound { return nil }
func (tools) Imprint(s item.Stack, _ registry.ID, bare bool) *nbt.Compound {
	if s.Patch == nil || bare {
		return nil
	}
	return nbt.NewCompound().Put("CustomName", "x").Put("Delay", int16(7))
}

func (tools) Washed(s item.Stack) (item.Stack, bool) { return s, false }

// builder is a player who stands where the test puts it.
type builder struct {
	barred    bool // from changing any block
	faced     float32
	level     *tick.Level
	scene     *scene
	body      *entity.Entity
	hands     [2]item.Stack
	bar       [9]item.Stack
	creative  bool
	master    bool
	spectator bool
	sneaking  bool
	fits      func(pos) bool // of an adventurer
	digging   Digging
	given     []item.Stack
	windows   []Window
	slept     []pos
	home      pos
	full      bool
	seen      []out.Message
}

func (s *scene) player() *builder {
	b := &builder{scene: s, level: s.l.Level, body: s.crowd.add("player", geom.Vec3{X: 0.5, Y: 1, Z: 0.5}), digging: Digging{Speed: 1, Submerged: 0.2, OnGround: true}}
	s.crowd.players = append(s.crowd.players, b)
	return b
}

func (t tools) Breaks(_ *tick.Level, s item.Stack, at geom.BlockPos) bool {
	return s.Item == t.d.ID("minecraft:item", "minecraft:apple") && at == p3(0, 1, 0)
}

func (b *builder) Level() *tick.Level       { return b.level }
func (b *builder) Body() *entity.Entity     { return b.body }
func (b *builder) Eyes() geom.Vec3          { p := b.body.Body.Pos; p.Y += 1.62; return p }
func (b *builder) Sneaking() bool           { return b.sneaking }
func (*builder) Reach() float64             { return 4.5 }
func (b *builder) Faced() float32           { return b.faced }
func (b *builder) Builds(pos, state) bool   { return b.fits == nil }
func (b *builder) Allowed(pos, state) bool  { return !b.barred }
func (b *builder) Puts(pos, state) bool     { return !b.barred }
func (b *builder) Touches(pos) bool         { return !b.barred }
func (b *builder) Fits(_ bool, p pos) bool  { return b.fits == nil || b.fits(p) }
func (b *builder) Digs(p pos) bool          { return b.fits == nil || b.fits(p) }
func (b *builder) Creative() bool           { return b.creative }
func (b *builder) Master() bool             { return b.master }
func (b *builder) Spectator() bool          { return b.spectator }
func (b *builder) Gone() bool               { return b.body.Removed != entity.Alive }
func (b *builder) Digging() Digging         { return b.digging }
func (*builder) Tire(float32)               {}
func (b *builder) Feed(int32, float32) bool { return !b.full }
func (b *builder) Send(m out.Message)       { b.seen = append(b.seen, m) }
func (b *builder) Open(_ Place, w Window) {
	if w.Fill != nil {
		w.Entities = w.Fill()
	}
	b.windows = append(b.windows, w)
}
func (b *builder) Sleep(p geom.BlockPos) { b.slept = append(b.slept, p) }
func (b *builder) Give(s item.Stack)     { b.given = append(b.given, s) }
func (b *builder) Has(s item.Stack) bool {
	return slices.ContainsFunc(append(b.given, b.hands[:]...), func(x item.Stack) bool { return item.Same(x, s) })
}
func (b *builder) SetHome(_ *tick.Level, p geom.BlockPos) bool {
	was := b.home
	b.home = p
	return was != p
}

func (b *builder) Hand() int { return 0 }

func (b *builder) Held(off bool) item.Stack {
	if off {
		return b.hands[1]
	}
	return b.hands[0]
}

func (b *builder) SetHeld(off bool, s item.Stack) {
	if off {
		b.hands[1] = s
	} else {
		b.hands[0] = s
	}
}

func (b *builder) Slot(i int) item.Stack {
	if i == 0 {
		return b.hands[0]
	}
	return b.bar[i]
}

func (b *builder) SetSlot(i int, s item.Stack) {
	if i == 0 {
		b.hands[0] = s
	}
	b.bar[i] = s
}

func (b *builder) hold(name string, count int32) {
	id := b.scene.data.ID("minecraft:item", key.MC(name))
	if id == registry.None {
		b.scene.t.Fatalf("no item %s", name)
	}
	b.hands[0] = item.Stack{Item: id, Count: count}
}

func (b *builder) holds() string {
	if b.hands[0].Count == 0 {
		return ""
	}
	return fmt.Sprintf("%d %s", b.hands[0].Count, strings.TrimPrefix(string(b.scene.data.Items[b.hands[0].Item].Key), "minecraft:"))
}

// stand moves the player to a place and lets it look somewhere.
func (b *builder) stand(x, y, z float64, yaw, pitch float32) {
	b.body.Body.Pos = geom.Vec3{X: x, Y: y, Z: z}
	b.body.Body.Rot = geom.Rot{Yaw: yaw, Pitch: pitch}
	b.faced = yaw
}

// click uses the item in the main hand on the middle of a face.
func (b *builder) click(p pos, side geom.Face) bool { return b.clickAt(p, side, 0.5, 0.5, 0.5) }

func (b *builder) clickAt(p pos, side geom.Face, x, y, z float32) bool {
	return b.scene.b.UseOn(b, &in.UseOn{Pos: p, Face: side, Cursor: [3]float32{x, y, z}})
}

var _ Player = (*builder)(nil)

func keyName(s string) key.Key { return key.Key(s) }

func dice(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 1)) }

func entityOf(s *scene, p pos, saved *nbt.Compound) *world.BlockEntity {
	return &world.BlockEntity{Type: s.data.BlockOf(s.l.get(p)).Entity, Pos: p, Extra: saved}
}

var _ cmds.Blocks = (*Blocks)(nil)

func (c *crowd) CargoIn(_ *tick.Level, in geom.AABB) (first *entity.Entity, _ Inventory) {
	for e := range c.cargo {
		if p := e.Body.Pos; (first == nil || e.ID < first.ID) && e.Removed == entity.Alive && p.X >= in.Min.X && p.X < in.Max.X && p.Y >= in.Min.Y && p.Y < in.Max.Y && p.Z >= in.Min.Z && p.Z < in.Max.Z {
			first = e
		}
	}
	return first, c.cargo[first]
}

func (c *crowd) OrderIn(_ *tick.Level, in geom.AABB) (n int32, ok bool) {
	for e := range c.orders {
		if entity.Overlap(e.Body.Box(), in) && e.Removed == entity.Alive {
			return c.orders[e], true
		}
	}
	return 0, false
}

func (c *crowd) Cargo(e *entity.Entity) Inventory { return c.cargo[e] }
