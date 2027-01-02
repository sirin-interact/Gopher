package encounters

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/blocks/bind"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	overworld key.Key = "minecraft:overworld"
	nether    key.Key = "minecraft:the_nether"
	theEnd    key.Key = "minecraft:the_end"

	ground0 = 64 // y of the first free block of all three dimensions
	labSize = 8  // chunks around the one in the middle
)

// lab is a server without network and files, with the real engine, blocks and entities. Its script runs on the tick goroutine
// between two ticks.
type lab struct {
	t     *testing.T
	data  *registry.Data
	table *block.Table
	types *entity.Types
	goods *bind.Goods
	codec *codec.Codec
	slots world.Slots
	dims  []*world.Dimension
	world map[key.Key]*world.World

	s      *Service
	ents   *entities.Entities
	blocks *blocks.Blocks
	hands  *bind.Hands
	engine *tick.Engine
	home   key.Key
	land   *land // the one that the test is about

	rules      rules
	difficulty uint8
	inactive   map[geom.ChunkPos]bool
	asleep     bool // nothing runs at all
	holds      int  // tickets that nobody has given back
	ears       *recorder
	news       []news
	stats      map[string]int    // "Anna minecraft:raid_win"
	deeds      []string          // "Anna minecraft:hero_of_the_village"
	happened   func(f feat.Feat) // hears of every deed, too
	warnings   []string
	people     map[string]*entities.Player
	teams      map[entity.ID]string

	yield  func(struct{}) bool
	from   *disk // what the server has started with
	next   *disk // what the server starts with after the present one
	starts uint64
	ends   entity.Border
}

var versions = [...]string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}

var packs = func() map[string]func() (*registry.Data, error) {
	m := map[string]func() (*registry.Data, error){}
	for _, v := range versions {
		m[v] = sync.OnceValues(func() (*registry.Data, error) {
			path := filepath.Join(os.Getenv("GOPHER_PACK_DIR"), v)
			return versionpack.Load(versionpack.Options{Pack: path + ".gvp", Bundle: path + ".gvpd"})
		})
	}
	return m
}()

func loadPack(t testing.TB, version string) *registry.Data {
	t.Helper()
	if os.Getenv("GOPHER_PACK_DIR") == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	d, err := packs[version]()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// eachVersion runs a script in the overworld of every version.
func eachVersion(t *testing.T, script func(b *lab)) { eachVersionIn(t, overworld, script) }

func eachVersionIn(t *testing.T, dimension key.Key, script func(b *lab)) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			newLab(t, loadPack(t, version), dimension).run(script)
		})
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func newLab(t *testing.T, d *registry.Data, home key.Key) *lab {
	b := &lab{
		t: t, data: d, table: must(block.New(d)), types: must(entity.NewTypes(d)), home: home, world: map[key.Key]*world.World{}, rules: rules{}, difficulty: normal,
		inactive: map[geom.ChunkPos]bool{}, stats: map[string]int{}, people: map[string]*entities.Player{}, ends: entity.NoBorder,
	}
	b.ears = &recorder{b: b}
	for i, r := range d.GameRules {
		b.rules[d.Reg["minecraft:game_rule"].Keys[i]] = r.Default
	}
	for _, off := range []key.Key{"random_tick_speed", "spawn_mobs", "spawn_monsters", "spawn_patrols", "spawn_phantoms", "spawn_wandering_traders", "spawn_wardens"} {
		b.rules["minecraft:"+off] = 0
	}
	b.goods = must(bind.NewGoods(b.table, b.types, labLog{b}, 1))
	b.codec = must(codec.New(codec.Config{Table: codec.NewTable(), Data: d, Packets: d.Packets}))
	arena := must(offheap.New[world.Class, world.Ref](64<<20, nil))
	t.Cleanup(func() { arena.Close() })
	b.slots = arena
	states := must(world.NewStates(d))
	b.dims = []*world.Dimension{
		{Key: overworld, MinY: -64, Sections: 24, SkyLight: true}, {Key: nether, Sections: 16}, {Key: theEnd, Sections: 16},
	}
	for i, floor := range []string{"stone", "netherrack", "end_stone"} {
		dim := b.dims[i]
		dim.Type = d.ID(dimensionTypes, dim.Key)
		if err := dim.Bind(arena, states); err != nil {
			t.Fatal(err)
		}
		b.world[dim.Key] = b.flat(dim, floor)
	}
	return b
}

// flat is a level with one layer of sections of the same block.
func (b *lab) flat(dim *world.Dimension, floor string) *world.World {
	var cells [world.Volume]uint16
	for i := range cells {
		cells[i] = uint16(b.state(floor))
	}
	w := world.New(dim)
	for x := int32(-labSize); x <= labSize; x++ {
		for z := int32(-labSize); z <= labSize; z++ {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			c.LightValid = true
			if err := c.Fill(int(ground0-dim.MinY)>>4, &cells); err != nil {
				b.t.Fatal(err)
			}
			c.BuildHeights()
			if err := w.Add(c); err != nil {
				b.t.Fatal(err)
			}
		}
	}
	return w
}

// --- the server ---------------------------------------------------------------------------------------------------------

// disk is what a server leaves behind besides its blocks, by dimension.
type disk struct {
	files  map[key.Key]map[key.Key]*nbt.Compound
	beings map[key.Key][]*nbt.Compound
	people []*nbt.Compound
	broken map[key.Key]error // files that cannot be read
}

func (b *lab) run(script func(b *lab)) {
	resume, stop := iter.Pull(func(yield func(struct{}) bool) {
		b.yield = yield
		script(b)
	})
	defer stop()
	b.start(&disk{})
	for {
		if _, more := resume(); !more {
			break
		}
		if b.next == nil {
			b.serve(resume)
		}
		if b.next == nil {
			break
		}
		from := b.next
		b.next = nil
		b.start(from)
	}
	b.close()
}

// serve runs the engine until the script is over or wants another server.
func (b *lab) serve(resume func() (struct{}, bool)) {
	pool := work.NewPool(2)
	defer pool.Close()
	var now atomic.Int64
	b.engine = tick.New(tick.Options{
		Clock: tick.Clock{Now: func() time.Duration { return time.Duration(now.Add(int64(tick.Period))) }, Pause: func() {}}, // nobody ever has to wait
		Pool:  pool, Plugins: &fake.Plugins{}, Slots: b.slots, Online: func() int { return 0 }, Log: labLog{b},
	})
	for l := range b.lands() {
		b.engine.AddLevel(l.Level)
	}
	b.blocks.Install(b.engine, pool.Workers())
	b.ents.Install(b.engine, pool.Workers())
	b.s.Install(b.engine)
	b.engine.AddEnd(system(func() {
		for _, w := range b.world {
			w.Time++
			w.ClearChanges()
		}
		b.check()
		if _, more := resume(); !more || b.next != nil {
			b.engine.Stop("the script wants it")
		}
	}))
	if err := b.engine.Run(context.Background()); err != nil {
		b.t.Fatal(err)
	}
}

// start puts everything together in the order of the real server.
func (b *lab) start(from *disk) {
	b.from, b.holds, b.people = from, 0, map[string]*entities.Player{}
	b.starts++ // no two servers have the same luck, or new beings would get the UUIDs of those from before
	b.s = must(New(Env{
		Data: b.data, Items: b.goods.Items, Rules: b, Audience: crowd{b}, Active: b.active, Hold: b.hold, Seed: 7 + b.starts, Warn: b.warn,
		Entities: func() *entities.Entities { return b.ents }, Blocks: func() *blocks.Blocks { return b.blocks },
		Count: func(p *entities.Player, name key.Key) { b.stats[p.Name+" "+string(name)]++ },
		Feats: func(by *entity.Entity, f feat.Feat) {
			b.deeds = append(b.deeds, by.Logic.(*entities.Player).Name+" "+string(f.Kind))
			if b.happened != nil {
				b.happened(f)
			}
		},
	}))
	spells, _ := b.goods.Loot.Spells()
	b.ents = must(entities.New(entities.Env{
		Data: b.data, Items: b.goods.Items, Rules: b, Audience: crowd{b}, Listener: b.s.Beings(b.ears), Spells: spells, Loot: b.goods.Loot, Sky: sky{}, Blasts: blasts{b}, Ground: blasts{b},
		Component: b.codec.Component, Active: b.active, Warn: func(err error) { b.t.Error(err) }, Seed: 5 + b.starts, Wild: entities.Wild{Village: b.s.Village, Team: func(e *entity.Entity) string { return b.teams[e.ID] }, Peace: b.peace},
		Edges: func(*tick.Level) (west, north, east, south float64) {
			return b.ends.West, b.ends.North, b.ends.East, b.ends.South
		},
	}))
	beings := bind.NewBeings(b.data, b.ents, others{}, 3+b.starts)
	b.blocks = must(blocks.New(blocks.Env{
		Data: b.data, Items: b.goods, Goods: b.goods, Spoils: b.goods, Rules: b, Sky: sky{}, Audience: crowd{b}, Beings: beings, Listener: b.s.Ground(floor{b: b}), Log: labLog{b},
		Active: b.active, Chained: 10000, Seed: 4 + b.starts,
	}))
	b.ents.SetFeeling(b.blocks)
	b.hands = bind.NewHands(b.blocks.Table(), beings, windows{})
	b.hands.Pace = b.ents.Pace
	for i, dim := range b.dims {
		w := b.world[dim.Key]
		l := &tick.Level{Index: int16(i), Dim: dim, Blocks: w}
		b.ents.AddLevel(l)
		b.blocks.AddLevel(l, w)
		b.s.AddLevel(l, b.s.Read(dim, func(name key.Key) (*nbt.Compound, error) { return from.files[dim.Key][name].Clone(), from.broken[name] }))
		for c := range w.All() {
			b.blocks.Attach(l, c)
		}
		for _, saved := range from.beings[dim.Key] {
			e := must(b.ents.Load(saved.Clone()))
			if err := b.ents.Enter(e, l); err != nil {
				b.t.Fatal(err)
			}
			b.blocks.Track(l, e)
		}
	}
	b.land = b.in(b.home)
	for _, saved := range from.people {
		name, _ := saved.String("Name")
		p := b.newPlayer(name)
		b.ents.Join(p, b.ents.LoadPlayer(p, saved.Clone()))
	}
}

// close stops the service and looks for what it has left.
func (b *lab) close() {
	for l := range b.lands() {
		b.s.RemoveLevel(l.Level)
	}
	for name, p := range b.people {
		if c, ok := p.Client.(*client); ok && len(c.bars) > 0 {
			b.t.Errorf("%s has %d bars left", name, len(c.bars))
		}
	}
	if b.holds != 0 {
		b.t.Errorf("%d arenas are still held", b.holds)
	}
}

// check looks after every tick whether the things that this package moves are where everybody finds them.
func (b *lab) check() {
	for l := range b.lands() {
		for _, list := range [][]*entity.Entity{l.withers.list, l.dragons.list, l.crystals.list, l.skulls.list, l.balls.list} {
			for _, e := range list {
				if !b.s.here(l, e) {
					continue
				}
				if at := e.Body.Pos; math.IsNaN(at.X+at.Y+at.Z) || !slices.Contains(l.ents.InChunk(entity.ChunkAt(at)), e) {
					b.t.Fatalf("%s is at %v without a word to the others", b.types.Info(e.Type).Key, at)
				}
			}
		}
	}
}

// pass lets the server go on for some ticks.
func (b *lab) pass(ticks int) {
	for range ticks {
		if !b.yield(struct{}{}) {
			runtime.Goexit()
		}
	}
}

// until lets the server go on until something is so, and fails after too many ticks.
func (b *lab) until(what string, most int, so func() bool) (ticks int) {
	b.t.Helper()
	for ; !so(); ticks++ {
		if ticks == most {
			b.t.Fatalf("after %d ticks still not: %s", most, what)
		}
		b.pass(1)
	}
	return ticks
}

// save returns what would be on the disk if the server stopped now.
func (b *lab) save() *disk {
	d := &disk{files: map[key.Key]map[key.Key]*nbt.Compound{}, beings: map[key.Key][]*nbt.Compound{}, broken: maps.Clone(b.from.broken)}
	for l := range b.lands() {
		at := l.Dim.Key
		d.files[at] = map[key.Key]*nbt.Compound{}
		for _, f := range b.s.Files(l.Level) {
			d.files[at][f.Name] = b.written(f.Body)
		}
		for c := range b.world[at].All() {
			for _, saved := range b.ents.SaveChunk(l.Level, c.Pos) {
				d.beings[at] = append(d.beings[at], b.written(saved))
			}
		}
	}
	for _, p := range b.ents.Players() {
		d.people = append(d.people, b.written(b.ents.SavePlayer(p).Put("Name", p.Name)))
	}
	return d
}

// written sends something through the form of the files, which refuses what NBT does not have.
func (b *lab) written(c *nbt.Compound) *nbt.Compound {
	_, again, err := nbt.Decode(nbt.Encode(nil, "", c))
	if err != nil {
		b.t.Fatal(err)
	}
	return again
}

// restart stops the server as it should be. Nothing that the script has got from the lab before is valid any more.
func (b *lab) restart() { b.boot(b.save()) }

// boot starts another server with what is on a disk, as after a crash. No tick has passed there when it returns.
func (b *lab) boot(from *disk) {
	for l := range b.lands() { // blocks give up what they know of their entities
		for c := range b.world[l.Dim.Key].All() {
			for _, e := range c.Entities {
				e.Extra, e.Data = b.blocks.EntityData(l.Level, e.Pos), nil
			}
		}
	}
	b.next = from
	b.pass(1)
}

func (b *lab) lands() iter.Seq[*land] {
	return func(yield func(*land) bool) {
		for _, l := range slices.Clone(b.s.lands) {
			if l != nil && !yield(l) {
				return
			}
		}
	}
}

func (b *lab) in(dimension key.Key) *land {
	for l := range b.lands() {
		if l.Dim.Key == dimension {
			return l
		}
	}
	return nil
}

type system func()

func (system) Name() string       { return "script" }
func (s system) Run(_ *tick.Tick) { s() }

// --- what a script does ------------------------------------------------------------------------------------------------

func (b *lab) state(text string) registry.State {
	b.t.Helper()
	s, err := b.data.ParseState(text)
	if err != nil {
		b.t.Fatal(err)
	}
	return s
}

// set changes a block without any effect on its neighbours.
func (b *lab) set(x, y, z int32, text string) {
	b.t.Helper()
	b.blocks.Set(b.land.Level, geom.BlockPos{X: x, Y: y, Z: z}, b.state(text), false)
}

func (b *lab) fill(x0, y0, z0, x1, y1, z1 int32, text string) {
	b.t.Helper()
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for z := z0; z <= z1; z++ {
				b.set(x, y, z, text)
			}
		}
	}
}

// name returns the name of a block without its namespace.
func (b *lab) name(x, y, z int32) string {
	return string(b.data.BlockOf(b.land.stateAt(geom.BlockPos{X: x, Y: y, Z: z})).Key)[len("minecraft:"):]
}

// summon makes an entity as the command does. more is what is said about it, such as "{NoAI:1b}", or "".
func (b *lab) summon(name string, at geom.Vec3, more string) *entity.Entity {
	b.t.Helper()
	c := nbt.NewCompound()
	if more != "" {
		c = must(nbt.Parse(more)).(*nbt.Compound)
	}
	for k, v := range being(key.MC(name), at, 0).All() {
		if !c.Has(k) {
			c.Put(k, v)
		}
	}
	e := b.s.create(b.land, c, entities.Summoned)
	if e != nil {
		b.blocks.Track(b.land.Level, e)
	}
	return e
}

// unload takes an entity away as if its chunk were gone.
func (b *lab) unload(e *entity.Entity) {
	for _, id := range slices.Clone(e.Riders) {
		b.ents.Unseat(b.land.ents.ByID(id))
	}
	b.ents.Unseat(e)
	b.land.ents.Remove(e.ID, entity.Unloaded)
}

// villager puts one who stays where it is and has claimed a bed, a bell and a place to work, or some of them, which have to be there already.
func (b *lab) villager(at geom.Vec3, claims ...geom.BlockPos) *entity.Entity {
	b.t.Helper()
	memories := ""
	for _, p := range claims {
		name := "job_site"
		if block := b.name(p.X, p.Y, p.Z); strings.HasSuffix(block, "_bed") {
			name = "home"
		} else if strings.HasSuffix(block, "bell") {
			name = "meeting_point"
		}
		memories += fmt.Sprintf(`"minecraft:%s":{value:{dimension:"%s",pos:[I;%d,%d,%d]}},`, name, b.land.Dim.Key, p.X, p.Y, p.Z)
	}
	return b.summon("villager", at, "{NoAI:1b,NoGravity:1b,PersistenceRequired:1b,Brain:{memories:{"+strings.TrimSuffix(memories, ",")+"}}}")
}

// village puts three villagers who stay where they are around a bed and a bell, which they have claimed.
func (b *lab) village(x, y, z int32) (villagers []*entity.Entity) {
	b.t.Helper()
	b.set(x, y, z, "bell")
	b.set(x+1, y, z, "red_bed[facing=north,part=head]")
	b.set(x+1, y, z+1, "red_bed[facing=north,part=foot]")
	for _, d := range [][2]float64{{-1.5, -1.5}, {2.5, -1.5}, {0.5, 3.5}} {
		at := geom.Vec3{X: float64(x) + d[0], Y: float64(y), Z: float64(z) + d[1]}
		villagers = append(villagers, b.villager(at, pos(x+1, y, z), pos(x, y, z)))
	}
	return villagers
}

// all returns the entities of a type in the land of the test by rising id.
func (b *lab) all(name string) (list []*entity.Entity) {
	b.t.Helper()
	kind := b.types.ID(key.MC(name))
	if kind == registry.None {
		b.t.Fatalf("no entity type %s", name)
	}
	for e := range b.land.ents.All() {
		if e.Type == kind {
			list = append(list, e)
		}
	}
	slices.SortFunc(list, func(x, y *entity.Entity) int { return int(x.ID - y.ID) })
	return list
}

// lying counts an item on the ground.
func (b *lab) lying(name string) (n int32) {
	for _, e := range b.all("item") {
		if st := e.Logic.(*entities.Item).Stack; b.data.Items[st.Item].Key == key.MC(name) {
			n += st.Count
		}
	}
	return n
}

// points counts the experience on the ground.
func (b *lab) points() (n int32) {
	for _, e := range b.all("experience_orb") {
		x := e.Logic.(*entities.Orb)
		n += x.Value * x.Count
	}
	return n
}

// hit lets a player hit somebody, who may be anywhere. by may be nil.
func (b *lab) hit(by *entities.Player, e *entity.Entity, points float32) bool {
	src := b.ents.Damage("minecraft:generic")
	if by != nil {
		src = entities.Source{Type: b.ents.Damage("minecraft:player_attack").Type, By: by.Entity}
	}
	return b.ents.Hurt(e, src, points)
}

// shoot lets an arrow fly. by may be nil.
func (b *lab) shoot(by *entity.Entity, at, way geom.Vec3, force float32) *entity.Entity {
	return b.ents.Shoot(b.land.Level, entities.Shot{Kind: b.types.ID("minecraft:arrow"), By: by, At: at, Way: way, Force: force, Pickup: entities.Nobody})
}

func at(x, y, z float64) geom.Vec3 { return geom.Vec3{X: x, Y: y, Z: z} }

func pos(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: y, Z: z} }

// peace says that no team hurts its own.
func (b *lab) peace(e, by *entity.Entity) bool {
	return b.teams[e.ID] != "" && b.teams[e.ID] == b.teams[by.ID]
}
