package bind

import (
	"iter"
	"maps"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// version joins the blocks and the beings of the versions other tests use.
func version() *registry.Data {
	d, e := blocktest.New(), entitytest.New()
	falling, primed := d.Entities[d.ID("minecraft:entity_type", "minecraft:falling_block")], d.Entities[d.ID("minecraft:entity_type", "minecraft:tnt")]
	for name, r := range e.Reg {
		if d.Reg[name] == nil || name == "minecraft:entity_type" {
			d.Reg[name] = r
		}
	}
	for name, tags := range e.Tags {
		if name != "minecraft:block" && name != "minecraft:fluid" {
			d.Tags[name] = tags
		}
	}
	d.Entities, d.Attributes, d.EntityEvents = e.Entities, e.Attributes, e.EntityEvents
	maps.Copy(d.Enums, e.Enums)
	kinds := d.Reg["minecraft:entity_type"]
	for _, more := range []registry.EntityType{falling, primed} {
		if kinds.ID(more.Key) == registry.None {
			kinds.ByKey[more.Key] = registry.ID(len(kinds.Keys))
			kinds.Keys = append(kinds.Keys, more.Key)
			more.Fields = d.Entities[kinds.ID("minecraft:item")].Fields
			d.Entities = append(d.Entities, more)
		}
	}
	return d
}

type rules map[key.Key]int32

func (r rules) Rule(_ *tick.Level, name key.Key) int32 { return r[name] }
func (rules) Difficulty(*tick.Level) uint8             { return 2 }

type sky struct{}

func (sky) Raining(*tick.Level) bool         { return false }
func (sky) Thundering(*tick.Level) bool      { return false }
func (sky) DayTime(*tick.Level) int64        { return 6000 }
func (sky) Clock(*tick.Level, key.Key) int64 { return 6000 }
func (sky) Darkness(*tick.Level) uint8       { return 0 }

type stacks struct{}

func (stacks) Damageable(item.Stack) bool                         { return false }
func (stacks) Damage(item.Stack) int32                            { return 0 }
func (stacks) MaxDamage(item.Stack) int32                         { return 0 }
func (stacks) WithDamage(s item.Stack, _ int32) item.Stack        { return s }
func (stacks) With(s item.Stack, _ registry.ID, _ any) item.Stack { return s }

func (stacks) StackSize(item.Stack) int32                  { return 64 }
func (stacks) Encode(s item.Stack) *nbt.Compound           { return nbt.NewCompound().Put("count", s.Count) }
func (stacks) Decode(*nbt.Compound) (item.Stack, error)    { return item.Stack{Item: 1, Count: 1}, nil }
func (stacks) Tool(item.Stack) blocks.Tool                 { return blocks.Tool{} }
func (stacks) Wear(item.Stack, int32) int32                { return 0 }
func (stacks) Worn(s item.Stack, _ int32) item.Stack       { return s }
func (stacks) Bottled() item.Stack                         { return item.Stack{} }
func (stacks) IsWater(item.Stack) bool                     { return false }
func (stacks) Parries(item.Stack) bool                     { return false }
func (stacks) Compost(item.Stack) (registry.Compost, bool) { return registry.Compost{}, false }
func (stacks) Dispense(item.Stack) *registry.Dispense      { return nil }
func (stacks) Transformer(item.Stack) string               { return "" }
func (stacks) Layers(blocks.Place, blocks.Sky, *entity.Entity, item.Stack) (int32, bool) {
	return 0, false
}
func (stacks) Behaviour(key.Key) *registry.Dispense                { return nil }
func (stacks) Transforms(key.Key) ([]blocks.Transform, bool)       { return nil, false }
func (stacks) FitsInBox(item.Stack) bool                           { return true }
func (stacks) Imprint(item.Stack, registry.ID, bool) *nbt.Compound { return nil }
func (stacks) Properties(item.Stack) *nbt.Compound                 { return nil }
func (stacks) Washed(s item.Stack) (item.Stack, bool)              { return s, false }

type hall struct {
	heard []out.Message
	near  []any // copies, because a message is only valid while it is sent
}

func (h *hall) Watchers(*entity.Entity, out.Message)                              {}
func (h *hall) Near(*tick.Level, geom.Vec3, float64, *entity.Entity, out.Message) {}
func (h *hall) Everyone(out.Message)                                              {}
func (h *hall) Nearby(_ *tick.Level, _ geom.Vec3, _ float64, _ entity.ID, m out.Message) {
	switch m := m.(type) {
	case *out.WorldEvent:
		h.near = append(h.near, *m)
	case *out.Sound:
		h.near = append(h.near, *m)
	case *out.Particles:
		h.near = append(h.near, *m)
	}
}
func (h *hall) Chunk(*tick.Level, geom.ChunkPos, out.Message) {}
func (h *hall) Hush(*tick.Level, geom.BlockPos)               {}
func (h *hall) Send(m out.Message)                            { h.heard = append(h.heard, m) }

type pockets struct {
	slots [inventory.PlayerSize]item.Stack
	rev   uint64
}

func (p *pockets) Get(i int) item.Stack    { return p.slots[i] }
func (p *pockets) Set(i int, s item.Stack) { p.slots[i], p.rev = s, p.rev+1 }
func (p *pockets) Rev() uint64             { return p.rev }
func (p *pockets) Give(s item.Stack, _ int) item.Stack {
	p.rev++
	for i := range p.slots {
		if p.slots[i].Count == 0 {
			p.slots[i] = s
			return item.Stack{}
		}
	}
	return s
}
func (*pockets) Read(*nbt.List)   {}
func (*pockets) Write() *nbt.List { return &nbt.List{} }

type windows struct{ opened []blocks.Window }

func (w *windows) Open(_ *entities.Player, _ blocks.Place, x blocks.Window) {
	if x.Fill != nil {
		x.Entities = x.Fill()
	}
	w.opened = append(w.opened, x)
}
func (*windows) Sleep(*entities.Player, geom.BlockPos) {}

type nothing struct{ portals int }

func (*nothing) Release(blocks.Place, *blocks.Brood) blocks.Birth { return blocks.NoRoom }

func (*nothing) Revive(*tick.Level, geom.Vec3, float32, any) bool   { return true }
func (*nothing) Hatch(*tick.Level, key.Key, geom.Vec3, string) bool { return true }
func (n *nothing) InPortal(*entity.Entity, blocks.Place)            { n.portals++ }
func (*nothing) Dispense(_ blocks.Place, _ geom.Face, _ string, s item.Stack, _ *registry.Dispense) (item.Stack, bool) {
	return s, false
}

// kits has a stone in the table "minecraft:kit".
type kits struct{}

func (kits) Offers(key.Key, *loot.Context) ([]item.Offer, error) { return nil, nil }
func (kits) Roll(dst []item.Stack, table key.Key, _ *loot.Context) ([]item.Stack, error) {
	if table == "minecraft:kit" {
		dst = append(dst, item.Stack{Item: 1, Count: 1})
	}
	return dst, nil
}

// cages lets out what spawners want.
type cages struct {
	nothing
	ents *entities.Entities
}

func (c *cages) Release(at blocks.Place, b *blocks.Brood) blocks.Birth {
	b.Born, _ = c.ents.Uncage(at.Level, at.Pos, &entities.Caged{Being: b.Being, Reach: b.Reach, Crowd: b.Crowd, Why: entities.FromCage})
	return blocks.Born
}

func TestSpawnersDressWhatTheyLetOut(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		g.hands.Beings.Others = &cages{ents: g.ents}
		brood := blocks.Brood{Being: nbt.NewCompound().Put("id", "minecraft:villager"), Gear: nbt.NewCompound().Put("loot_table", "minecraft:kit"), Reach: 1, Crowd: 1000}
		for range 100 {
			g.hands.Beings.Release(blocks.Place{Level: g.level, Pos: geom.BlockPos{X: 4, Y: 3, Z: 4}}, &brood)
			if brood.Born != nil {
				if st := entities.LivingOf(brood.Born).Gear[entities.MainHand]; st.Item != 1 {
					t.Errorf("a villager of a spawner holds %v", st)
				}
				return
			}
		}
		t.Error("nobody comes out")
	})
}

// trunks are the chests and hoppers on vehicles.
type trunks struct{ blocks.Goods }

func (x *trunks) Hold(slots int) entities.Hold                                                  { return x.Inventory(slots).(entities.Hold) }
func (*trunks) Fill(*tick.Level, *entity.Entity, key.Key, int64, *entity.Entity, entities.Hold) {}
func (*trunks) Show(*entities.Player, *entity.Entity, entities.Hold) bool                       { return false }

type quietLog struct{ t testing.TB }

func (quietLog) Warnf(string, ...any)                {}
func (l quietLog) Errorf(format string, args ...any) { l.t.Errorf(format, args...) }

// holder is how plugins in tests know an inventory: by the state of its block, or by the vehicle below zero.
func holder(at blocks.Place) int32 {
	if at.Cart != nil {
		return -int32(at.Cart.ID)
	}
	return int32(at.State)
}

type game struct {
	t       *testing.T
	rules   rules
	d       *registry.Data
	blocks  *blocks.Blocks
	ents    *entities.Entities
	hands   *Hands
	level   *tick.Level
	world   *world.World
	systems systems
	bus     *fake.Plugins
	hall    *hall
	windows *windows
	born    func(item.Stack)          // hears of every item that is about to lie in the world, nil for nobody
	barred  func(*entity.Entity) bool // is asked about new beings, nil for nobody
	raise   func(name key.Key, index int16) (*tick.Level, *world.World)
}

// births tells of new items.
type births struct {
	entities.Quiet
	g *game
}

func (x births) Appearing(_ *entity.Entity, s item.Stack) bool {
	if x.g.born != nil {
		x.g.born(s)
	}
	return true
}

func (x births) Spawning(e *entity.Entity, _ *tick.Level, _ entities.Reason) bool {
	return x.g.barred == nil || !x.g.barred(e)
}

func newGame(t *testing.T, d *registry.Data, change ...func(*blocks.Env)) *game {
	g := &game{t: t, d: d, bus: &fake.Plugins{}, hall: &hall{}, windows: &windows{}}
	r := rules{"minecraft:block_drops": 1, "minecraft:entity_drops": 1, "minecraft:tnt_explodes": 1, "minecraft:fall_damage": 1}
	g.rules = r
	var err error
	cargo := &trunks{}
	if g.ents, err = entities.New(entities.Env{Data: d, Items: stacks{}, Rules: r, Loot: kits{}, Audience: g.hall, Stores: cargo, Listener: births{g: g}}); err != nil {
		t.Fatal(err)
	}
	beings := NewBeings(d, g.ents, &nothing{}, 1)
	table, err := block.New(d)
	if err != nil {
		t.Fatal(err)
	}
	g.hands = NewHands(table, beings, g.windows)
	env := blocks.Env{
		Data: d, Items: stacks{}, Rules: r, Sky: sky{}, Audience: g.hall, Beings: beings, Log: quietLog{t}, Chained: 10000,
		Listener: Events{Bus: Aside{g.bus, func() *blocks.Blocks { return g.blocks }}, Holder: holder},
	}
	for _, f := range change {
		f(&env)
	}
	cargo.Goods = env.Goods
	if g.blocks, err = blocks.New(env); err != nil {
		t.Fatal(err)
	}
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	arena, err := offheap.New[world.Class, world.Ref](16<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	stone, _ := d.ParseState("stone")
	g.raise = func(name key.Key, index int16) (*tick.Level, *world.World) {
		dim := &world.Dimension{Key: name, MinY: 0, Sections: 4, SkyLight: true}
		if err := dim.Bind(arena, states); err != nil {
			t.Fatal(err)
		}
		w := world.New(dim)
		for x := int32(-2); x < 2; x++ {
			for z := int32(-2); z < 2; z++ {
				c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
				c.Status = world.Full
				for i := range int32(256) {
					c.Set(i&15, 0, i>>4, stone)
				}
				if err := w.Add(c); err != nil {
					t.Fatal(err)
				}
			}
		}
		l := &tick.Level{Index: index, Dim: dim, Blocks: w}
		g.ents.AddLevel(l)
		g.blocks.AddLevel(l, w)
		return l, w
	}
	g.level, g.world = g.raise("minecraft:overworld", 0)
	g.blocks.Install(&g.systems, 1)
	return g
}

// systems runs what belongs to the tick goroutine in the order of the phases.
type systems struct {
	serial []tick.Serial
	commit [tick.Stages][]tick.Serial
}

func (s *systems) AddSerial(x tick.Serial)                { s.serial = append(s.serial, x) }
func (*systems) AddParallel(tick.Stage, tick.Parallel)    {}
func (s *systems) AddCommit(at tick.Stage, x tick.Serial) { s.commit[at] = append(s.commit[at], x) }

// tick lets the blocks live for one tick.
func (g *game) tick() {
	g.world.Time++
	t := &tick.Tick{Number: uint64(g.world.Time), Levels: []*tick.Level{g.level}}
	for _, list := range append([][]tick.Serial{g.systems.serial}, g.systems.commit[:]...) {
		for _, x := range list {
			x.Run(t)
		}
	}
	g.blocks.EndTick()
}

func (g *game) items() iter.Seq[*entity.Entity] {
	return func(yield func(*entity.Entity) bool) {
		var list []*entity.Entity
		for e := range g.level.Ents.(*entity.Index).All() {
			if g.hands.Beings.Stack(e).Count > 0 {
				list = append(list, e)
			}
		}
		for _, e := range list {
			if !yield(e) {
				return
			}
		}
	}
}

func (g *game) put(p geom.BlockPos, text string) { g.blocks.Set(g.level, p, g.state(text), true) }

func (g *game) fill(p geom.BlockPos, slot int, name string, n int32) {
	g.t.Helper()
	s, ok := g.world.Column(p.Chunk()).Entity(p).Data.(*blocks.Storage)
	if !ok {
		g.t.Fatalf("%s holds nothing", g.name(p))
	}
	s.Inventory.Set(slot, item.Stack{Item: g.d.ID("minecraft:item", key.MC(name)), Count: n})
}

func (g *game) held(p geom.BlockPos, slot int) int32 {
	if e := g.world.Column(p.Chunk()).Entity(p); e != nil {
		if s, ok := e.Data.(*blocks.Storage); ok {
			return s.Inventory.Get(slot).Count
		}
	}
	return 0
}

func (g *game) state(text string) registry.State {
	s, err := g.d.ParseState(text)
	if err != nil {
		g.t.Fatal(err)
	}
	return s
}

func (g *game) name(p geom.BlockPos) string {
	s, _ := g.world.Get(p)
	return string(g.d.BlockOf(s).Key)
}

func (g *game) join(at geom.Vec3) *entities.Player {
	p := g.ents.NewPlayer(entity.UUID{1}, "Digger", &pockets{}, entities.Survival)
	p.Client = g.hall
	g.ents.Join(p, entities.Place{Level: g.level, Pos: at})
	return p
}

var realVersions = []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}

func eachVersion(t *testing.T, f func(*testing.T, *registry.Data)) {
	t.Run("test", func(t *testing.T) { f(t, version()) })
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		return
	}
	for _, v := range realVersions {
		t.Run(v, func(t *testing.T) {
			path := filepath.Join(dir, v)
			d, err := versionpack.Load(versionpack.Options{Pack: path + ".gvp", Bundle: path + ".gvpd"})
			if err != nil {
				t.Fatal(err)
			}
			f(t, d)
		})
	}
}

func TestWardensAreQuiet(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		cow, warden := d.ID("minecraft:entity_type", "minecraft:cow"), d.ID("minecraft:entity_type", "minecraft:warden")
		if warden == registry.None {
			warden = d.ID("minecraft:entity_type", "minecraft:zombie")
			d.Entities[warden].Class = "Warden"
		}
		g := newGame(t, d)
		for kind, noisy := range map[registry.ID]bool{cow: true, warden: false} {
			e := g.ents.Types.New(g.ents.NewID(), entity.UUID{2}, kind)
			if g.hands.Beings.Describe(e).Noisy != noisy {
				t.Errorf("sculk hears a %s: %v", d.Entities[kind].Key, !noisy)
			}
		}
	})
}

// hitsAsked counts the hits that somebody could object to.
type hitsAsked struct {
	entities.Listener
	hits int
}

func (x *hitsAsked) Hurting(*entity.Entity, *entities.Hit) bool { x.hits++; return true }

// Explosions look only once at TNT and falling blocks in one place, because nothing can happen between two of them.
func TestNobodyHearsOfHitsOnBodies(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		x := &hitsAsked{Listener: entities.Quiet{}}
		ents, err := entities.New(entities.Env{Data: d, Items: stacks{}, Rules: rules{}, Audience: &hall{}, Stores: &trunks{}, Listener: x})
		if err != nil {
			t.Fatal(err)
		}
		b := NewBeings(d, ents, &nothing{}, 1)
		for name, logic := range map[string]any{"tnt": &blocks.Primed{Fuse: 80}, "falling_block": &blocks.Falling{}} {
			e := ents.Types.New(ents.NewID(), entity.UUID{1}, d.ID("minecraft:entity_type", key.MC(name)))
			e.Logic = logic
			was := *e
			if !b.Blow(e, "minecraft:explosion", 20, nil, nil, nil) || x.hits != 0 || e.Removed != was.Removed || e.Body != was.Body {
				t.Errorf("%s feels a hit, and %d are asked", name, x.hits)
			}
		}
	})
}

func TestExplosionsInWaterSpareWhatHangs(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			source, fluid string
			left          bool
		}{{"tnt", "water", true}, {"tnt", "air", false}, {"tnt", "lava", false}, {"end_crystal", "water", false}} {
			g := newGame(t, d)
			kind := d.ID("minecraft:entity_type", key.MC(c.source))
			if kind == registry.None || d.ID("minecraft:entity_type", "minecraft:painting") == registry.None {
				t.Skip("no paintings or crystals")
			}
			g.put(geom.BlockPos{X: 4, Y: 2, Z: 0}, "stone")
			e, err := g.ents.Load(nbt.NewCompound().Put("id", "minecraft:item_frame").Put("block_pos", []int32{3, 2, 0}).Put("Facing", int8(4)).Put("Pos", nbt.NewList(nbt.Double, 3.97, 2.5, 0.5)))
			if err == nil {
				err = g.ents.Enter(e, g.level)
			}
			if err != nil {
				t.Fatal(err)
			}
			g.put(geom.BlockPos{X: 0, Y: 1, Z: 0}, c.fluid)
			bomb := g.ents.Types.New(1<<20, entity.UUID{1}, kind)
			bomb.Body.Pos = geom.Vec3{X: 0.5, Y: 1, Z: 0.5}
			g.blocks.Explode(g.level, blocks.Explosion{At: geom.Vec3{X: 0.5, Y: 2.1, Z: 0.5}, Power: 4, Spares: true, Source: bomb})
			if left := e.Removed == entity.Alive; left != c.left {
				t.Errorf("%s in %s: the frame is left: %t", c.source, c.fluid, left)
			}
		}
	})
}

// Explosions push from the eyes, which are higher in big slimes than in small ones.
func TestEyesGrowWithTheBeing(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		eyes := map[int32]float32{}
		for _, size := range []int32{0, 3} {
			e, err := g.ents.Load(nbt.NewCompound().Put("id", "minecraft:slime").Put("Size", size).Put("Pos", nbt.NewList(nbt.Double, 1.5, 1.0, 2.5)))
			if err != nil {
				t.Fatal(err)
			}
			eyes[size] = g.hands.Beings.Describe(e).Eyes
		}
		if eyes[0] <= 0 || math.Abs(float64(eyes[3]/eyes[0]-4)) > 1e-3 {
			t.Errorf("the eyes of slimes of size 0 and 3 are at %v", eyes)
		}
	})
}

// Otherwise a heart beside a portal fills the other side with creakings that nothing can hurt.
func TestCreakingsWithAHeartPassNoPortal(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:entity_type", "minecraft:creaking") == registry.None {
			t.Skip("no creakings")
		}
		g, others := newGame(t, d), &nothing{}
		g.hands.Beings.Others = others
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		g.put(at, "nether_portal")
		for heart, want := range map[bool]int{true: 0, false: 1} {
			saved := nbt.NewCompound().Put("id", "minecraft:creaking").Put("Pos", nbt.NewList(nbt.Double, 1.5, 1.0, 2.5))
			if heart {
				saved.Put("home_pos", []int32{5, 1, 5})
			}
			e, err := g.ents.Load(saved)
			if err == nil {
				err = g.ents.Enter(e, g.level)
			}
			if err != nil {
				t.Fatal(err)
			}
			others.portals = 0
			if g.blocks.Inside(g.level, e); others.portals != want {
				t.Errorf("with a heart %t: a portal takes it along %d times", heart, others.portals)
			}
		}
	})
}

func TestPlayersAroundAtAnyHeight(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		beings := g.hands.Beings
		p := g.join(geom.Vec3{X: 0.5, Y: 250, Z: 0.5})
		for x, near := range map[float64]bool{100: true, 128.4: true, 128.6: false} {
			if got := beings.PlayerAround(g.level, x, 0.5, 128); got != near {
				t.Errorf("a player high above is around %v: %v", x, got)
			}
		}
		p.Mode = entities.Spectator
		if beings.PlayerAround(g.level, 0, 0, 128) {
			t.Error("a spectator counts")
		}
	})
}

func TestShotsOfMobsSpareBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		trident := d.ID("minecraft:entity_type", "minecraft:trident")
		if !d.Tagged("minecraft:entity_type", "minecraft:impact_projectiles", trident) {
			t.Skip("needs the tags of the game")
		}
		g := newGame(t, d)
		g.rules["minecraft:projectiles_can_break_blocks"] = 1
		at := geom.BlockPos{X: 0, Y: 1, Z: 2}
		p := g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 4.5, Y: 1, Z: 0.5}, "COMMAND")
		if cow == nil {
			t.Fatal("no cow")
		}
		for _, name := range []string{"decorated_pot", "chorus_flower", "pointed_dripstone"} {
			for _, c := range []struct {
				by     *entity.Entity
				griefs int32
				breaks bool
			}{{cow, 0, false}, {cow, 1, d.Version.Name != "26.3"}, {p.Entity, 0, true}, {nil, 0, true}} {
				g.rules["minecraft:mob_griefing"] = c.griefs
				g.put(geom.BlockPos{Y: 0, Z: 2}, "end_stone")
				g.put(at, name)
				shot := g.ents.Shoot(g.level, entities.Shot{Kind: trident, By: c.by, At: geom.Vec3{X: 0.5, Y: 3, Z: 2.5}, Way: geom.Vec3{Y: -1}, Force: 2})
				g.blocks.Strike(g.level, at, geom.Up, block.Middle(at), shot)
				if gone := g.name(at) == "minecraft:air"; gone != c.breaks {
					t.Errorf("%s breaks: %t, want %+v", name, gone, c)
				}
			}
		}
	})
}

func TestFeetMayTouchWhatHandsMay(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		beings, p, at := g.hands.Beings, g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5}), geom.BlockPos{X: 3}
		if !beings.MayTouch(p.Entity, at) {
			t.Error("without a rule a player may not touch a block")
		}
		g.hands.Allows = func(_ *entities.Player, at geom.BlockPos) bool { return at.X != 3 }
		if beings.MayTouch(p.Entity, at) || !beings.MayTouch(p.Entity, geom.BlockPos{}) {
			t.Error("the rule for hands is not the one for feet")
		}
		if cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{Y: 1}, "COMMAND"); cow == nil || !beings.MayTouch(cow, at) {
			t.Error("the rule holds a cow back")
		}
	})
}

// carvings has the same for every table.
type carvings struct {
	blocks.Spoils
	seeds item.Stack
}

func (x carvings) Roll(_ *tick.Level, dst []item.Stack, _ key.Key, _ *blocks.Broken) []item.Stack {
	return append(dst, x.seeds)
}

// Somebody who stands before a pumpkin has its seeds within 4 ticks on the official server. Inside of the block they would be out of reach.
func TestSeedsComeOutOfTheCarvedSide(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		pumpkin := "pumpkin"
		if d.ID("minecraft:block", "minecraft:pumpkin") == registry.None {
			pumpkin = "glass"
			d.Blocks[d.ID("minecraft:block", "minecraft:glass")].Class = "PumpkinBlock"
		}
		seeds := item.Stack{Item: d.ID("minecraft:item", "minecraft:apple"), Count: 4}
		g := newGame(t, d, func(e *blocks.Env) { e.Spoils = carvings{seeds: seeds} })
		p := g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		me, at := g.hands.Of(p), geom.BlockPos{Y: 1, Z: 2}
		for _, c := range []struct{ click, carved geom.Face }{{geom.Up, geom.North}, {geom.North, geom.North}, {geom.East, geom.East}} {
			g.put(at, "air")
			g.put(at, pumpkin)
			me.SetHeld(false, item.Stack{Item: d.ID("minecraft:item", "minecraft:shears"), Count: 1})
			g.blocks.UseOn(me, &in.UseOn{Pos: at, Face: c.click, Cursor: [3]float32{0.5, 0.5, 0.5}})
			if g.name(at) != "minecraft:carved_pumpkin" {
				t.Fatalf("shears make %s", g.name(at))
			}
			n, way := 0, block.Toward(c.carved)
			for e := range g.items() {
				n++
				off := geom.Vec3{X: e.Body.Pos.X - 0.5, Z: e.Body.Pos.Z - 2.5}
				if pause := e.Logic.(*entities.Item).Delay; pause != 0 || off.X*way.X+off.Z*way.Z < 0.6 || e.Body.Vel.X*way.X+e.Body.Vel.Z*way.Z <= 0 {
					t.Errorf("click on side %d: seeds are %v away from the middle, fly with %v and wait %d ticks", c.click, off, e.Body.Vel, pause)
				}
				if near := entity.Grow(p.Body.Box(), 1, 0.5, 1); c.carved == geom.North && e.Body.Box().Min.Z >= near.Max.Z {
					t.Errorf("click on side %d: seeds begin at %v, and the player reaches to %v", c.click, e.Body.Box().Min.Z, near.Max.Z)
				}
				g.ents.Erase(e, entities.Taken)
			}
			if n != 1 {
				t.Errorf("click on side %d: %d stacks of seeds", c.click, n)
			}
		}
	})
}

func TestPlayerPlacesDigsAndIsBlownAway(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		p := g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		me := g.hands.Of(p)
		me.SetHeld(false, item.Stack{Item: d.ID("minecraft:item", "minecraft:dirt"), Count: 2})
		at := geom.BlockPos{X: 0, Y: 1, Z: 2}
		var placed, broken int
		g.bus.On(event.KindBlockPlace, func(e event.Event) { placed++ })
		g.bus.On(event.KindBlockBreak, func(e event.Event) {
			broken++
			e.(*event.BlockBreak).Cancelled = broken == 1
		})
		g.blocks.UseOn(me, &in.UseOn{Pos: geom.BlockPos{Z: 2}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		if g.name(at) != "minecraft:dirt" || me.Held(false).Count != 1 || placed != 1 {
			t.Fatalf("%s was placed, %d left, %d events", g.name(at), me.Held(false).Count, placed)
		}
		if v := g.blocks.Speed(me, g.state("dirt")); v <= 0 || v >= 1 {
			t.Errorf("the speed on dirt is %v", v)
		}
		p.Mode = entities.Creative
		g.blocks.Dig(me, &in.Dig{Pos: at, Face: geom.Up})
		if g.name(at) != "minecraft:dirt" {
			t.Error("a forbidden break happens")
		}
		g.blocks.Dig(me, &in.Dig{Pos: at, Face: geom.Up})
		if g.name(at) != "minecraft:air" || broken != 2 {
			t.Errorf("%s is left after %d events", g.name(at), broken)
		}
		p.Mode = entities.Survival
		g.hall.heard = nil
		far, wind := g.join(geom.Vec3{X: 0.5, Y: 1, Z: 9.5}), g.ents.Types.New(1<<20, entity.UUID{1}, d.ID("minecraft:entity_type", "minecraft:wind_charge"))
		g.blocks.Explode(g.level, blocks.Explosion{At: geom.Vec3{X: 2, Y: 1.5, Z: 0.5}, Power: 2, Spares: true, Source: wind})
		if p.Blown == nil || p.Blown.At != p.Body.Pos || p.Blown.By != wind || far.Blown != nil {
			t.Errorf("the explosion is remembered as %+v, and as %+v by somebody far away", p.Blown, far.Blown)
		}
		pushed := false
		for _, m := range g.hall.heard {
			if x, ok := m.(*out.Explosion); ok {
				pushed = x.Radius == 2
			}
		}
		hurts := d.ID("minecraft:damage_type", "minecraft:explosion") != registry.None
		if !pushed || hurts && p.Health >= 20 {
			t.Errorf("explosion seen: %t, health %v", pushed, p.Health)
		}
	})
}

// Measured by hand with somebody in the place of the block.
func TestWhoIsInTheWayOfBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		me := g.hands.Of(g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5}))
		at := geom.BlockPos{X: 0, Y: 1, Z: 3}
		for _, c := range []struct {
			kind string
			firm bool
		}{{"cow", true}, {"armor_stand", true}, {"tnt", true}, {"minecart", true}, {"end_crystal", true}, {"falling_block", false}, {"arrow", false}} {
			if d.ID("minecraft:entity_type", key.MC(c.kind)) == registry.None {
				continue
			}
			e := g.load(nbt.NewCompound().Put("id", "minecraft:"+c.kind).Put("NoGravity", int8(1)).Put("Pos", nbt.NewList(nbt.Double, 0.5, 1.0, 3.5)))
			for _, block := range []string{"stone", "scaffolding"} {
				me.SetHeld(false, item.Stack{Item: d.ID("minecraft:item", key.MC(block)), Count: 2})
				g.blocks.UseOn(me, &in.UseOn{Pos: geom.BlockPos{Z: 3}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
				if placed := g.name(at) == "minecraft:"+block; placed != (block == "scaffolding" || !c.firm) {
					t.Errorf("%s where a %s is: placed %t", block, c.kind, placed)
				}
				g.put(at, "air")
			}
			g.ents.Erase(e, entities.Taken)
		}
	})
}

func TestExplosionsPushNobodyWhoFlies(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		for _, flies := range []bool{true, false} {
			p := g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
			p.Mode, p.Abilities.Flying = entities.Creative, flies
			g.blocks.Explode(g.level, blocks.Explosion{At: geom.Vec3{X: 2, Y: 1.5, Z: 0.5}, Power: 4, Spares: true})
			if pushed := p.Body.Vel != (geom.Vec3{}); pushed == flies {
				t.Errorf("flies: %t, pushed: %t", flies, pushed)
			}
		}
	})
}

func TestExplosionsWithLooksOfTheirOwn(t *testing.T) {
	g := newGame(t, version())
	g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
	small, large := &out.Look{Type: 5, Options: 1, Pieces: []out.Piece{{Type: 7}}}, &out.Look{Type: 6}
	seen := func(x blocks.Explosion) *out.Burst {
		g.hall.heard, x.At, x.Gust = nil, geom.Vec3{X: 9, Y: 1.5, Z: 0.5}, 1
		g.blocks.Explode(g.level, x)
		for _, m := range g.hall.heard {
			switch m := m.(type) {
			case *out.Burst:
				return m
			case *out.Explosion:
				return nil
			}
		}
		t.Fatal("no explosion")
		return nil
	}
	if m := seen(blocks.Explosion{Power: 1.9, Small: small, Large: large, Sound: &out.Tone{Name: "my:bang"}}); m == nil || m.Particle != 5 || m.Options != 1 || len(m.Pieces) != 1 || m.Tone.Name != "my:bang" {
		t.Errorf("a small one is seen as %+v", m)
	}
	if m := seen(blocks.Explosion{Power: 2, Works: true, Spares: true, Small: small, Large: large, Sound: &out.Tone{}}); m == nil || m.Particle != 6 || m.Options != nil || m.Pieces != nil || m.Tone.Name != "" {
		t.Errorf("a large one is seen as %+v", m)
	}
	for _, alone := range []bool{false, true} {
		small.Alone = alone
		if m := seen(blocks.Explosion{Power: 2, Spares: true, Small: small, Large: large, Sound: &out.Tone{}}); m == nil || m.Particle != 5 || (m.Blocks == 0) != alone {
			t.Errorf("one that breaks nothing, alone %t, is seen as %+v", alone, m)
		}
	}
	if m := seen(blocks.Explosion{Power: 1}); m != nil {
		t.Errorf("a usual one is seen as %+v", m)
	}
}

// Clients before 26.4 read the push in the message about the explosion, later ones in one of its own that comes first.
func TestPlayersHearOfTheirPush(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		p := g.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		g.hall.heard = nil
		g.blocks.Explode(g.level, blocks.Explosion{At: geom.Vec3{X: 2, Y: 1.5, Z: 0.5}, Power: 4, Spares: true})
		var push *out.EntityImpulse
		for _, m := range g.hall.heard {
			switch m := m.(type) {
			case *out.EntityImpulse:
				push = m
			case *out.Explosion:
				if push == nil || push.ID != int32(p.ID) || push.Vel.X >= 0 || push.Vel != p.Body.Vel {
					t.Errorf("the player flies with %v and hears of %+v", p.Body.Vel, push)
				}
				return
			}
		}
		t.Error("no explosion")
	})
}

func TestFallingBlockIsSavedAndLoaded(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := newGame(t, d)
		at := geom.BlockPos{X: 1, Y: 20, Z: 2}
		g.put(at, "sand")
		g.put(geom.BlockPos{X: 5, Y: 20, Z: 2}, "tnt")
		g.put(geom.BlockPos{X: 6, Y: 20, Z: 2}, "redstone_block")
		for range 7 {
			g.tick()
		}
		var saved []*nbt.Compound
		index := g.level.Ents.(*entity.Index)
		for e := range index.All() {
			saved = append(saved, g.ents.Save(e))
			defer index.Remove(e.ID, entity.Discarded)
		}
		if len(saved) != 2 {
			t.Fatalf("%d entities", len(saved))
		}
		for _, c := range saved {
			c.Delete("UUID")
			e, err := g.ents.Load(c)
			if err != nil {
				t.Fatal(err)
			}
			g.blocks.Track(g.level, e)
			switch got := e.Logic.(type) {
			case *blocks.Falling:
				if got.State != g.state("sand") || got.Ticks != 6 || got.NoItem {
					t.Errorf("loaded %+v", got)
				}
			case *blocks.Primed:
				if got.Fuse != 73 || got.State != g.state("tnt") {
					t.Errorf("loaded %+v", got)
				}
			default:
				t.Errorf("loaded %T", got)
			}
		}
	})
}

func (stacks) Unpack(s item.Stack) (left, out item.Stack, ok bool) { return s, item.Stack{}, false }

func (stacks) Breaks(*tick.Level, item.Stack, geom.BlockPos) bool { return false }

// A dispenser with bone meal has no player, and still plugins hear that it was bone meal.
func TestBoneMealOfNobody(t *testing.T) {
	bus := &fake.Plugins{}
	var tree event.StructureGrow
	var fed event.BlockFertilize
	bus.On(event.KindStructureGrow, func(e event.Event) { tree = *e.(*event.StructureGrow) })
	bus.On(event.KindBlockFertilize, func(e event.Event) {
		fed = *e.(*event.BlockFertilize)
		e.(*event.BlockFertilize).Cancelled = true
	})
	l := Events{Bus: bus}
	where := blocks.Place{Level: &tick.Level{Index: 1}, Pos: at}
	changes := []blocks.Change{{Pos: at, State: 3}}
	if !l.Growing(&blocks.Growth{Place: where, Species: 14, Fed: true, Changes: changes}) || l.Fertilizing(nil, where, &changes) {
		t.Error("the answers of plugins get lost")
	}
	if tree.Species != 14 || !tree.Bonemeal || tree.P != nobody || len(tree.Blocks) != 1 {
		t.Errorf("a tree is %+v", tree)
	}
	if fed.P != nobody || fed.W != 1 || fed.Block != at || len(fed.Blocks) != 1 {
		t.Errorf("bone meal is %+v", fed)
	}
}

func TestPlayersAreNearOnlyInTheirOwnLevel(t *testing.T) {
	g := newGame(t, version())
	nether, _ := g.raise("minecraft:the_nether", 1)
	b := NewBeings(g.d, g.ents, &nothing{}, 1)
	p := g.join(geom.Vec3{X: 10, Y: 1, Z: 10})
	near := func(l *tick.Level, x float64) bool { return b.PlayerNear(l, geom.Vec3{X: x, Y: 1, Z: 10}, 16, true) }
	if !near(g.level, 0) || near(g.level, -6) || near(nether, 10) {
		t.Errorf("close by %t, 16 blocks away %t, in another level %t", near(g.level, 0), near(g.level, -6), near(nether, 10))
	}
	anywhere := func(l *tick.Level, distance float64) bool { return b.PlayerNear(l, geom.Vec3{X: 500}, distance, true) }
	if !anywhere(g.level, -1) || anywhere(g.level, 0) || anywhere(nether, -1) {
		t.Errorf("below 0 %t, at 0 %t, in another level %t", anywhere(g.level, -1), anywhere(g.level, 0), anywhere(nether, -1))
	}
	blast := func(l *tick.Level) bool {
		g.hall.heard = nil
		b.Blasted(l, &out.Burst{Explosion: out.Explosion{At: geom.Vec3{X: 0, Y: 1, Z: 10}}}, nil, nil)
		return len(g.hall.heard) > 0
	}
	if !blast(g.level) || blast(nether) {
		t.Errorf("who is close hears a blast: %t, who is in another level: %t", blast(g.level), blast(nether))
	}
	p.Unnoticed = true // measured on Paper: spawners and hearts wait, and fire spreads
	if near(g.level, 10) || anywhere(g.level, -1) || !b.PlayerNear(g.level, geom.Vec3{X: 10, Y: 1, Z: 10}, 16, false) {
		t.Error("whom a plugin takes out counts for spawners, or does not for fire")
	}
	p.Unnoticed = false
	p.Mode = entities.Spectator
	if near(g.level, 10) || anywhere(g.level, -1) {
		t.Error("a spectator counts")
	}
}
