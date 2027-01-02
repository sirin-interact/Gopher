package entities

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/race"
)

// testItems wear off when they are tools, weapons or armor. used counts the points.
type testItems struct {
	data *registry.Data
	used *int32
	most int32 // points until something breaks, 0 for never
}

var lasting = map[key.Key]bool{
	"minecraft:iron_sword": true, "minecraft:iron_shovel": true, "minecraft:iron_axe": true, "minecraft:bow": true, "minecraft:crossbow": true, "minecraft:trident": true,
	"minecraft:shield": true, "minecraft:leather_boots": true, "minecraft:iron_boots": true, "minecraft:iron_chestplate": true, "minecraft:flint_and_steel": true, "minecraft:shears": true,
	"minecraft:fishing_rod": true,
}

func (t testItems) Damageable(s item.Stack) bool { return lasting[t.data.Items[s.Item].Key] }

func (t testItems) damage() registry.ID { return t.data.ID(components, "minecraft:damage") }

func (t testItems) Damage(s item.Stack) int32 {
	if s.Patch != nil {
		for _, v := range s.Patch.Set {
			if v.Type == t.damage() {
				return v.Data.(int32)
			}
		}
	}
	return 0
}

func (t testItems) MaxDamage(item.Stack) int32 {
	if t.most > 0 {
		return t.most
	}
	return math.MaxInt32
}

func (t testItems) WithDamage(s item.Stack, points int32) item.Stack {
	*t.used += points - t.Damage(s)
	return t.With(s, t.damage(), points)
}

func (t testItems) With(s item.Stack, component registry.ID, saved any) item.Stack {
	p := &item.Patch{}
	if s.Patch != nil {
		p.Set = slices.DeleteFunc(slices.Clone(s.Patch.Set), func(v item.Value) bool { return v.Type == component })
	}
	p.Set = append(p.Set, item.Value{Type: component, Data: saved})
	s.Patch = p
	return s
}

func (t testItems) StackSize(s item.Stack) int32 {
	switch t.data.Items[s.Item].Key {
	case "minecraft:egg":
		return 16
	case "minecraft:iron_chestplate", "minecraft:leather_boots":
		return 1
	}
	return 64
}

func (t testItems) Encode(s item.Stack) *nbt.Compound {
	c := nbt.NewCompound().Put("id", string(t.data.Items[s.Item].Key)).Put("count", s.Count)
	if s.Patch != nil {
		parts := nbt.NewCompound()
		for _, v := range s.Patch.Set {
			parts.Put(string(t.data.Reg[components].Key(v.Type)), v.Data)
		}
		c.Put("components", parts)
	}
	return c
}

func (t testItems) Decode(c *nbt.Compound) (item.Stack, error) {
	name, _ := c.String("id")
	id := t.data.ID("minecraft:item", key.Key(name))
	if id == registry.None {
		return item.Stack{}, errors.New("unknown item")
	}
	count, _ := c.Int32("count")
	st := item.Stack{Item: id, Count: count}
	if parts, ok := c.Compound("components"); ok {
		for name, v := range parts.All() {
			st = t.With(st, t.data.ID(components, key.Key(name)), v)
		}
	}
	return st, nil
}

type testRules struct {
	off        map[key.Key]bool
	difficulty uint8
	cramming   int32
	carts      int32 // most blocks per second
}

func (r *testRules) Rule(_ *tick.Level, name key.Key) int32 {
	switch name {
	case "minecraft:respawn_radius":
		return 2
	case "minecraft:max_entity_cramming":
		return r.cramming
	case paceOfTheGame:
		return r.carts
	}
	if r.off[name] || name == "minecraft:keep_inventory" && !r.off["keep"] {
		return 0
	}
	return 1
}

func (r *testRules) Difficulty(*tick.Level) uint8 { return r.difficulty }

type testAudience struct {
	watchers, everyone, near []out.Message
	except                   *entity.Entity // of the last near
}

func (a *testAudience) Watchers(_ *entity.Entity, m out.Message) { a.watchers = append(a.watchers, m) }
func (a *testAudience) Near(l *tick.Level, _ geom.Vec3, _ float64, but *entity.Entity, m out.Message) {
	if l == nil {
		panic("somebody in no level is heard")
	}
	a.near, a.except = append(a.near, m), but
}

// hits returns the hits on somebody that others have seen.
func (a *testAudience) hits(e *entity.Entity) (list []*out.Hurt) {
	for _, m := range a.watchers {
		if x, ok := m.(*out.Hurt); ok && x.ID == int32(e.ID) {
			list = append(list, x)
		}
	}
	return list
}
func (a *testAudience) Everyone(m out.Message) { a.everyone = append(a.everyone, m) }

type testClient struct{ got []out.Message }

func (c *testClient) Send(m out.Message) { c.got = append(c.got, m) }

func last[T out.Message](list []out.Message) (m T, ok bool) {
	for i := len(list) - 1; i >= 0; i-- {
		if m, ok = list[i].(T); ok {
			return m, true
		}
	}
	return m, false
}

func count[T out.Message](list []out.Message) (n int) {
	for _, m := range list {
		if _, ok := m.(T); ok {
			n++
		}
	}
	return n
}

// testInventory puts everything into the first slot that fits.
type testInventory struct {
	s     *Entities
	slots [allSlots]item.Stack
	rev   uint64
}

func (v *testInventory) Get(i int) item.Stack     { return v.slots[i] }
func (v *testInventory) Set(i int, st item.Stack) { v.slots[i], v.rev = st, v.rev+1 }
func (v *testInventory) Rev() uint64              { return v.rev }

func (v *testInventory) Give(st item.Stack, _ int) item.Stack {
	v.rev++
	size := v.s.env.Items.StackSize(st)
	for _, empty := range [...]bool{false, true} {
		for i := range v.slots[:mainSlots] {
			have := &v.slots[i]
			if st.Count <= 0 || (have.Count <= 0) != empty || !empty && !item.Same(*have, st) {
				continue
			}
			n := min(size-have.Count, st.Count)
			if n > 0 {
				have.Item, have.Patch = st.Item, st.Patch
				have.Count += n
				st.Count -= n
			}
		}
	}
	return st
}

func (v *testInventory) Read(l *nbt.List) {
	v.rev++
	for c := range compounds(l) {
		slot, _ := c.Int32("Slot")
		if st, err := v.s.env.Items.Decode(c); err == nil && slot >= 0 && int(slot) < len(v.slots) {
			v.slots[slot] = st
		}
	}
}

func (v *testInventory) Write() *nbt.List {
	l := nbt.NewList(nbt.CompoundKind)
	for i, st := range v.slots {
		if st.Count > 0 {
			l.Append(v.s.env.Items.Encode(st).Put("Slot", int8(i)))
		}
	}
	return l
}

// noWait is a clock that runs ahead, so that an engine starts each tick at once.
func noWait() tick.Clock {
	var now atomic.Int64
	return tick.Clock{Now: func() time.Duration { return time.Duration(now.Add(int64(20 * time.Millisecond))) }, Pause: func() {}}
}

// lab is a flat test world with everything in reach.
type lab struct {
	*Entities
	turning    func(*tick.Tick) // the turns of players, tickPlayers for nil
	frozenTime bool             // entities rest, players do not
	t          testing.TB
	data       *registry.Data
	blocks     *entitytest.Blocks
	level      *tick.Level
	rules      *testRules
	audience   *testAudience
}

// lawnArena is the memory of all flat worlds, which need next to none.
var lawnArena = sync.OnceValues(func() (*offheap.Arena[world.Class, world.Ref], error) {
	return offheap.New[world.Class, world.Ref](1<<21, nil)
})

func newLab(t testing.TB, change func(*Env)) *lab { return newLabWith(t, entitytest.New(), change) }

func newLabWith(t testing.TB, d *registry.Data, change func(*Env)) *lab {
	t.Helper()
	arena, err := lawnArena()
	if err != nil {
		t.Fatal(err)
	}
	b := &lab{t: t, data: d, blocks: entitytest.NewBlocks(d, 8), rules: &testRules{off: map[key.Key]bool{"minecraft:universal_anger": true}, difficulty: normal}, audience: &testAudience{}}
	env := Env{Data: d, Items: testItems{data: d, used: new(int32)}, Rules: b.rules, Audience: b.audience, Seed: 1}
	if change != nil {
		change(&env)
	}
	if err := b.blocks.Column(geom.ChunkPos{}).Dim.Bind(arena, nil); err != nil {
		t.Fatal(err)
	}
	s, err := New(env)
	if err != nil {
		t.Fatal(err)
	}
	b.Entities = s
	b.level = b.addLevel("minecraft:overworld", 0)
	s.workers = make([]worker, 4)
	return b
}

func (b *lab) addLevel(name key.Key, index int16) *tick.Level {
	l := &tick.Level{Index: index, Dim: &world.Dimension{Key: name, Type: b.data.ID("minecraft:dimension_type", name), MinY: -64, Sections: 24, SkyLight: name == "minecraft:overworld"}, Blocks: b.blocks}
	b.AddLevel(l)
	return l
}

func (b *lab) stack(name string, n int32) item.Stack {
	id := b.data.ID("minecraft:item", key.MC(name))
	if id == registry.None {
		b.t.Fatalf("no item %s", name)
	}
	return item.Stack{Item: id, Count: n}
}

// join adds a player with a client of its own.
func (b *lab) join(name string, x, y, z float64) (*Player, *testClient) {
	p := b.NewPlayer(b.newUUID(), name, &testInventory{s: b.Entities}, Survival)
	b.rand.Int32() // the limits of many tests fit the chances that follow this draw
	c := &testClient{}
	p.Client = c
	b.Join(p, Place{Level: b.level, Pos: geom.Vec3{X: x, Y: y, Z: z}})
	p.Body.OnGround, p.Next.OnGround = true, true
	return p, c
}

// computeApart lets every being of a region live on another goroutine than the one before, because workers share crowded chunks
// and each of them may look at the beings of another one.
func (b *lab) computeApart(k tick.RegionKey, chunks []geom.ChunkPos) []tick.Intent {
	r := b.rooms[k.Dim]
	var beings []*entity.Entity
	for _, p := range chunks {
		if b.active(r, p) {
			beings = append(beings, r.ents.InChunk(p)...)
		}
	}
	parts := make([][]tick.Intent, len(beings))
	race.Apart(len(beings), len(b.workers), func(n, i int) {
		w := &b.workers[n]
		w.enter(b.Entities, r)
		w.gather(k)
		parts[i] = motion{b.Entities}.part(w, r, beings[i:i+1], 0, nil)
	})
	return slices.Concat(parts...)
}

// pass runs what one tick does with entities, the way the engine orders it.
func (b *lab) pass(n int) {
	b.t.Helper()
	tk := &tick.Tick{Still: b.frozenTime}
	type job struct {
		level   *tick.Level
		intents []tick.Intent
	}
	for range n {
		b.amid = true
		b.findEnds(tk)
		b.tickLeads(tk)
		m := motion{b.Entities}
		regions := m.Regions(tk, nil)
		slices.SortFunc(regions, func(a, b tick.RegionKey) int {
			return cmp.Or(cmp.Compare(a.Dim, b.Dim), cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X))
		})
		var jobs []job
		for _, k := range slices.Compact(regions) {
			var chunks []geom.ChunkPos
			for j := range int32(16) {
				chunks = append(chunks, geom.ChunkPos{X: k.X<<2 + j&3, Z: k.Z<<2 + j>>2})
			}
			if race.Enabled {
				jobs = append(jobs, job{b.rooms[k.Dim].Level, b.computeApart(k, chunks)})
				continue
			}
			jobs = append(jobs, job{b.rooms[k.Dim].Level, m.Compute(tk, 0, k, chunks, nil)})
		}
		race.Apart(len(jobs), len(b.workers), func(_, n int) {
			j := jobs[n]
			for i := range j.intents {
				if in := &j.intents[i]; in.Kind == tick.MoveEntity && b.applyMove(tk, j.level, in) {
					in.Entity = 0
				}
			}
		})
		for _, j := range jobs {
			for i := range j.intents {
				b.commit(tk, j.level, &j.intents[i])
			}
		}
		if b.turning != nil {
			b.turning(tk)
		} else {
			b.tickPlayers(tk)
		}
		b.tickRiders(tk)
		b.tickEffects(tk)
		b.tickHandling(tk)
		b.tickNoises(tk)
		b.tickTraps(tk)
		b.sweep(tk)
	}
}

func (b *lab) commit(tk *tick.Tick, l *tick.Level, in *tick.Intent) {
	if in.Kind != tick.Custom && !alive(l.Ents.ByID(in.Entity)) {
		return
	}
	switch in.Kind {
	case tick.MoveEntity:
		b.commitMove(tk, l, in)
	case tick.Damage:
		b.commitDamage(tk, l, in)
	case tick.RemoveEntity:
		b.commitRemoval(tk, l, in)
	case tick.Custom:
		in.Do(tk)
	}
}

func (testItems) Unpack(s item.Stack) (left, out item.Stack, ok bool) { return s, item.Stack{}, false }
