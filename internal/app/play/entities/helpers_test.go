package entities

import (
	"cmp"
	"errors"
	"slices"
	"testing"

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
)

type testItems struct{ data *registry.Data }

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
	return item.Stack{Item: id, Count: count}, nil
}

type testRules struct {
	off        map[key.Key]bool
	difficulty uint8
	cramming   int32
}

func (r *testRules) Rule(_ *tick.Level, name key.Key) int32 {
	switch name {
	case "minecraft:respawn_radius":
		return 2
	case "minecraft:max_entity_cramming":
		return r.cramming
	}
	if r.off[name] || name == "minecraft:keep_inventory" && !r.off["keep"] {
		return 0
	}
	return 1
}

func (r *testRules) Difficulty(*tick.Level) uint8 { return r.difficulty }

type testAudience struct {
	watchers, everyone, near []out.Message
}

func (a *testAudience) Watchers(_ *entity.Entity, m out.Message) { a.watchers = append(a.watchers, m) }
func (a *testAudience) Near(_ *tick.Level, _ geom.Vec3, _ float64, _ *entity.Entity, m out.Message) {
	a.near = append(a.near, m)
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
}

func (v *testInventory) Get(i int) item.Stack     { return v.slots[i] }
func (v *testInventory) Set(i int, st item.Stack) { v.slots[i] = st }

func (v *testInventory) Give(st item.Stack, _ int) item.Stack {
	size := v.s.env.Items.StackSize(st)
	for _, empty := range [...]bool{false, true} {
		for i := range v.slots[:mainSlots] {
			have := &v.slots[i]
			if st.Count <= 0 || (have.Count <= 0) != empty || !empty && have.Item != st.Item {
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
	for c := range compounds(l) {
		slot, _ := c.Int32("Slot")
		if st, err := v.s.env.Items.Decode(c); err == nil {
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

// lab is a flat test world with everything in reach.
type lab struct {
	*Entities
	t        testing.TB
	data     *registry.Data
	blocks   *entitytest.Blocks
	level    *tick.Level
	rules    *testRules
	audience *testAudience
}

func newLab(t testing.TB, change func(*Env)) *lab { return newLabWith(t, entitytest.New(), change) }

func newLabWith(t testing.TB, d *registry.Data, change func(*Env)) *lab {
	t.Helper()
	b := &lab{t: t, data: d, blocks: entitytest.NewBlocks(d, 8), rules: &testRules{off: map[key.Key]bool{}, difficulty: normal}, audience: &testAudience{}}
	env := Env{Data: d, Items: testItems{d}, Rules: b.rules, Audience: b.audience, Merge: 0.5, Seed: 1}
	if change != nil {
		change(&env)
	}
	s, err := New(env)
	if err != nil {
		t.Fatal(err)
	}
	b.Entities = s
	b.level = b.addLevel("minecraft:overworld", 0)
	s.workers = make([]worker, 1)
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
	c := &testClient{}
	p.Client = c
	b.Join(p, Place{Level: b.level, Pos: geom.Vec3{X: x, Y: y, Z: z}})
	p.Body.OnGround, p.Next.OnGround = true, true
	return p, c
}

// pass runs what one tick does with entities, the way the engine orders it.
func (b *lab) pass(n int) {
	b.t.Helper()
	tk := &tick.Tick{}
	type job struct {
		level   *tick.Level
		intents []tick.Intent
	}
	for range n {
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
			jobs = append(jobs, job{b.rooms[k.Dim].Level, m.Compute(tk, 0, k, chunks, nil)})
		}
		for _, j := range jobs {
			for i := range j.intents {
				if in := &j.intents[i]; in.Kind == tick.MoveEntity && b.applyMove(tk, j.level, in) {
					in.Entity = 0
				}
			}
		}
		for _, j := range jobs {
			for i := range j.intents {
				b.commit(tk, j.level, &j.intents[i])
			}
		}
		b.tickPlayers(tk)
		b.tickRiders(tk)
		b.tickEffects(tk)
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
