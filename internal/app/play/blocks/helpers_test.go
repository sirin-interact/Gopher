package blocks

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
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
}

const size = 3 // chunks to each side of the origin

func newScene(t testing.TB, change ...func(*Env)) *scene {
	return sceneOf(t, blocktest.New(), "minecraft:overworld", change...)
}

func sceneOf(t testing.TB, d *registry.Data, dimension key.Key, change ...func(*Env)) *scene {
	t.Helper()
	s := &scene{t: t, data: d, news: &news{}, sky: &sky{}, rules: rules{
		"minecraft:random_tick_speed": 3, "minecraft:block_drops": 1, "minecraft:entity_drops": 1, "minecraft:water_source_conversion": 1,
		"minecraft:tnt_explodes": 1, "minecraft:fire_spread_radius_around_player": -1, "minecraft:spread_vines": 1, "minecraft:max_snow_accumulation_height": 1,
		"minecraft:block_explosion_drop_decay": 1, "minecraft:mob_griefing": 1,
	}}
	s.crowd = &crowd{scene: s, store: &store{}}
	env := Env{Data: d, Items: tools{d}, Rules: s.rules, Sky: s.sky, Audience: s.news, Beings: s.crowd, Spoils: spoils{d}, Goods: goods{}, Log: logs{t}, Chained: 100000, Seed: 7}
	for _, f := range change {
		f(&env)
	}
	var err error
	if s.b, err = New(env); err != nil {
		t.Fatal(err)
	}
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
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
	s.b.picks = make([][]pick, 1)
	s.l = s.b.of(l)
	return s
}

// at makes a position. Tests write positions in short form.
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
	}
}

func (s *scene) search(t *tick.Tick) {
	r := randomTicks{s.b}
	for _, key := range r.Regions(t, nil) {
		var chunks []geom.ChunkPos
		for c := range s.l.world.All() {
			if c.Pos.X>>tick.RegionShift == key.X && c.Pos.Z>>tick.RegionShift == key.Z {
				chunks = append(chunks, c.Pos)
			}
		}
		r.Compute(t, 0, key, chunks, nil)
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
func (rules) Difficulty(*tick.Level) uint8             { return 2 }

type sky struct {
	rain bool
	time int64
	dark uint8
}

func (s *sky) Raining(*tick.Level) bool   { return s.rain }
func (*sky) Thundering(*tick.Level) bool  { return false }
func (s *sky) DayTime(*tick.Level) int64  { return s.time }
func (s *sky) Darkness(*tick.Level) uint8 { return s.dark }

type logs struct{ t testing.TB }

func (logs) Warnf(string, ...any)                {}
func (l logs) Errorf(format string, args ...any) { l.t.Errorf(format, args...) }

// news counts what players would hear.
type news struct {
	events  []out.BlockEvent
	sounds  []registry.ID
	happens []out.WorldEvent
	cracks  []int8
}

func (n *news) Nearby(_ *tick.Level, _ geom.Vec3, _ float64, _ entity.ID, m out.Message) {
	switch m := m.(type) {
	case *out.BlockEvent:
		n.events = append(n.events, *m)
	case *out.Sound:
		n.sounds = append(n.sounds, m.ID)
	case *out.WorldEvent:
		n.happens = append(n.happens, *m)
	case *out.BreakProgress:
		n.cracks = append(n.cracks, m.Stage)
	}
}

func (*news) Chunk(*tick.Level, geom.ChunkPos, out.Message) {}

// store keeps entities in a list.
type store struct{ list []*entity.Entity }

func (s *store) ByID(id entity.ID) *entity.Entity {
	for _, e := range s.list {
		if e.ID == id {
			return e
		}
	}
	return nil
}
func (s *store) ByUUID(entity.UUID) *entity.Entity      { return nil }
func (s *store) InChunk(geom.ChunkPos) []*entity.Entity { return nil }
func (s *store) Add(e *entity.Entity)                   { s.list = append(s.list, e) }
func (s *store) Moved(*entity.Entity)                   {}
func (s *store) Remove(id entity.ID, why entity.Removal) {
	for i, e := range s.list {
		if e.ID == id {
			e.Removed = why
			s.list = append(s.list[:i:i], s.list[i+1:]...)
			return
		}
	}
}

func (s *store) InBox(box geom.AABB, visit func(*entity.Entity) bool) {
	for _, e := range s.list {
		if overlap(box, bodyBox(e)) && !visit(e) {
			return
		}
	}
}

func overlap(a, b geom.AABB) bool {
	return a.Min.X < b.Max.X && b.Min.X < a.Max.X && a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y && a.Min.Z < b.Max.Z && b.Min.Z < a.Max.Z
}

func bodyBox(e *entity.Entity) geom.AABB {
	const half = 0.49
	at := e.Body.Pos
	return geom.AABB{Min: geom.Vec3{X: at.X - half, Y: at.Y, Z: at.Z - half}, Max: geom.Vec3{X: at.X + half, Y: at.Y + 2*half, Z: at.Z + half}}
}

// crowd moves entities up and down only.
type crowd struct {
	scene   *scene
	store   *store
	last    entity.ID
	dropped map[string]int32
	hurt    map[key.Key]float32
	points  int32
	blasts  int
	hatched []key.Key
	shots   int
	portals int
}

func (c *crowd) Describe(e *entity.Entity) Being {
	name := c.scene.data.Entities[e.Type].Key
	living := name == "minecraft:cow" || name == "minecraft:player"
	return Being{Box: bodyBox(e), Eyes: 0.5, Living: living, InTheWay: living, Weighs: true, Fallen: 5}
}

func (c *crowd) Spawn(_ *tick.Level, kind registry.ID, at, speed geom.Vec3, logic any) *entity.Entity {
	c.last++
	e := &entity.Entity{ID: c.last, Type: kind, Logic: logic}
	e.Body.Pos, e.Body.Vel = at, speed
	c.store.Add(e)
	return e
}

func (c *crowd) add(kind string, at geom.Vec3) *entity.Entity {
	return c.Spawn(nil, c.scene.data.ID("minecraft:entity_type", key.MC(kind)), at, geom.Vec3{}, nil)
}

func (c *crowd) Hatch(_ *tick.Level, kind key.Key, _ geom.Vec3) { c.hatched = append(c.hatched, kind) }
func (c *crowd) Remove(_ *tick.Level, e *entity.Entity)         { c.store.Remove(e.ID, entity.Discarded) }

func (c *crowd) Pop(_ *tick.Level, _ geom.BlockPos, s item.Stack) {
	if c.dropped == nil {
		c.dropped = map[string]int32{}
	}
	c.dropped[strings.TrimPrefix(string(c.scene.data.Items[s.Item].Key), "minecraft:")] += s.Count
}

func (c *crowd) Throw(l *tick.Level, _, _ geom.Vec3, s item.Stack) { c.Pop(l, pos{}, s) }
func (c *crowd) Award(_ *tick.Level, _ geom.Vec3, points int32)    { c.points += points }

func (c *crowd) Hurt(_ *entity.Entity, damage key.Key, amount float32, _ *entity.Entity) {
	if c.hurt == nil {
		c.hurt = map[key.Key]float32{}
	}
	c.hurt[damage] += amount
}
func (*crowd) Ignite(*entity.Entity, int32)     {}
func (c *crowd) InPortal(*entity.Entity, Place) { c.portals++ }
func (*crowd) Douse(*entity.Entity) bool        { return false }
func (*crowd) Wither(*entity.Entity, int32)     {}
func (*crowd) Fling(*entity.Entity, geom.Face)  {}

func (c *crowd) Push(e *entity.Entity, v geom.Vec3) {
	e.Body.Vel = geom.Vec3{X: e.Body.Vel.X + v.X, Y: e.Body.Vel.Y + v.Y, Z: e.Body.Vel.Z + v.Z}
}

func (c *crowd) Shove(e *entity.Entity, way geom.Vec3) {
	e.Body.Pos = geom.Vec3{X: e.Body.Pos.X + way.X, Y: e.Body.Pos.Y + way.Y, Z: e.Body.Pos.Z + way.Z}
}

func (c *crowd) Move(_ *tick.Level, e *entity.Entity) bool {
	to := e.Body.Pos.Y + e.Body.Vel.Y
	for y := int32(e.Body.Pos.Y+63.999) - 64; float64(y) >= to-1; y-- {
		at := block.At(geom.Vec3{X: e.Body.Pos.X, Y: float64(y), Z: e.Body.Pos.Z})
		for _, w := range c.scene.b.table.Walls(c.scene.l.get(at)) {
			if top := float64(at.Y) + w.Max.Y; top <= e.Body.Pos.Y+1e-9 && top >= to {
				e.Body.Pos.Y = top
				return true
			}
		}
	}
	e.Body.Pos.Y = to
	return false
}

func (*crowd) PlayerNear(*tick.Level, geom.Vec3, float64) bool                { return true }
func (c *crowd) Blasted(*tick.Level, *out.Explosion, map[entity.ID]geom.Vec3) { c.blasts++ }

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

type shelf struct{ slots []item.Stack }

func (g goods) Inventory(n int) Inventory { return &shelf{make([]item.Stack, n)} }
func (goods) Same(a, b item.Stack) bool   { return a.Item == b.Item }
func (goods) Fill(_ Place, _ key.Key, _ int64, into Inventory) {
	into.Set(0, item.Stack{Item: 1, Count: 1})
}
func (s *shelf) Len() int                 { return len(s.slots) }
func (s *shelf) Get(i int) item.Stack     { return s.slots[i] }
func (s *shelf) Set(i int, st item.Stack) { s.slots[i] = st }

func (s *shelf) Read(l *nbt.List) {
	if l == nil {
		return
	}
	for _, x := range l.Items {
		c := x.(*nbt.Compound)
		slot, _ := c.Int64("Slot")
		id, _ := c.Int32("id")
		count, _ := c.Int32("count")
		s.slots[slot] = item.Stack{Item: registry.ID(id), Count: count}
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

func (goods) Machine(class string) Machine {
	if class != "FurnaceBlock" {
		return nil
	}
	return &kiln{shelf: shelf{make([]item.Stack, 3)}}
}

func (k *kiln) Inventory() Inventory { return &k.shelf }
func (k *kiln) Working() int         { return min(int(k.slots[0].Count), 1) }
func (k *kiln) Read(*nbt.Compound)   {}
func (k *kiln) Write(*nbt.Compound)  {}

func (k *kiln) Tick() bool {
	if k.slots[0].Count == 0 {
		return false
	}
	if k.ticks++; k.ticks%10 != 0 {
		return false
	}
	k.slots[2] = item.Stack{Item: k.slots[0].Item + 1, Count: k.slots[2].Count + 1}
	k.slots[0].Count--
	return true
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
func (spoils) Experience(_ item.Stack, points int32) int32                               { return points }

type tools struct{ d *registry.Data }

func (tools) StackSize(item.Stack) int32 { return 64 }

func (t tools) Tool(s item.Stack) Tool {
	if s.Item != t.d.ID("minecraft:item", "minecraft:diamond_pickaxe") {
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
func (tools) Wear(s item.Stack, _ int32) item.Stack { return s }
func (t tools) Bottled() item.Stack {
	return item.Stack{Item: t.d.ID("minecraft:item", "minecraft:potion"), Count: 1}
}
func (t tools) IsWater(s item.Stack) bool {
	return s.Item == t.d.ID("minecraft:item", "minecraft:potion")
}
func (tools) Imprint(item.Stack, *world.BlockEntity) {}
func (tools) Washed(s item.Stack) (item.Stack, bool) { return s, false }

// builder is a player who stands where the test puts it.
type builder struct {
	scene    *scene
	body     *entity.Entity
	hands    [2]item.Stack
	creative bool
	sneaking bool
	digging  Digging
	given    []item.Stack
	windows  []Window
	slept    []pos
	home     pos
	full     bool
	seen     []out.Message
}

func (s *scene) player() *builder {
	b := &builder{scene: s, body: s.crowd.add("player", geom.Vec3{X: 0.5, Y: 1, Z: 0.5}), digging: Digging{Speed: 1, Submerged: 0.2, OnGround: true}}
	return b
}

func (b *builder) Body() *entity.Entity                   { return b.body }
func (b *builder) Level() *tick.Level                     { return b.scene.l.Level }
func (b *builder) Eyes() geom.Vec3                        { p := b.body.Body.Pos; p.Y += 1.62; return p }
func (b *builder) Sneaking() bool                         { return b.sneaking }
func (*builder) Reach() float64                           { return 4.5 }
func (*builder) Builds(pos, state) bool                   { return true }
func (b *builder) Creative() bool                         { return b.creative }
func (*builder) Spectator() bool                          { return false }
func (b *builder) Digging() Digging                       { return b.digging }
func (*builder) Tire(float32)                             {}
func (b *builder) Feed(int32, float32) bool               { return !b.full }
func (b *builder) Send(m out.Message)                     { b.seen = append(b.seen, m) }
func (b *builder) Open(_ Place, w Window)                 { b.windows = append(b.windows, w) }
func (b *builder) Sleep(p geom.BlockPos)                  { b.slept = append(b.slept, p) }
func (b *builder) Give(s item.Stack)                      { b.given = append(b.given, s) }
func (b *builder) SetHome(_ *tick.Level, p geom.BlockPos) { b.home = p }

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
