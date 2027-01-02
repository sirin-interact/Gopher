package entities

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestBoxesSpill(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			stone, brick := b.env.Items.Encode(b.stack("stone", 5)), b.env.Items.Encode(b.stack("bricks", 7))
			box := b.env.Items.With(b.stack("shulker_box", 1), b.data.ID(components, "minecraft:container"), nbt.NewList(nbt.CompoundKind,
				nbt.NewCompound().Put("slot", int32(2)).Put("item", stone), nbt.NewCompound().Put("slot", int32(4)).Put("item", brick)))
			bundle := b.env.Items.With(b.stack("bundle", 1), b.data.ID(components, "minecraft:bundle_contents"), nbt.NewList(nbt.CompoundKind, stone.Clone()))
			for i, st := range []item.Stack{box, bundle} {
				e := b.DropItem(b.level, geom.Vec3{X: float64(i)*4 + 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, st, 0)
				b.Hurt(e, b.Damage(inFire), 100)
			}
			if got := b.dropped(); got["minecraft:stone"] != 10 || got["minecraft:bricks"] != 7 || got["minecraft:shulker_box"]+got["minecraft:bundle"] != 0 {
				t.Errorf("on the ground are %v", got)
			}
		})
	}
}

// decodes counts the stacks that are read from inside of others.
type decodes struct {
	Items
	n int
}

func (d *decodes) Decode(c *nbt.Compound) (item.Stack, error) {
	d.n++
	return d.Items.Decode(c)
}

func (d *decodes) Unpack(st item.Stack) (left, out item.Stack, ok bool) {
	d.n += mostSpilled
	return d.Items.Unpack(st)
}

// A client in creative mode can make up a bundle with thousands of stacks.
func TestHugeBundlesSpillAtOnce(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	list := nbt.NewList(nbt.CompoundKind)
	for range 4096 {
		list.Append(b.env.Items.Encode(b.stack("stone", 1)))
	}
	e := b.DropItem(b.level, geom.Vec3{Y: 64}, geom.Vec3{}, b.env.Items.With(b.stack("bundle", 1), b.data.ID(components, "minecraft:bundle_contents"), list), 0)
	counts := &decodes{Items: b.env.Items}
	b.env.Items = counts
	b.Hurt(e, b.Damage(inFire), 100)
	if got := b.dropped()["minecraft:stone"]; got != mostSpilled || counts.n > mostSpilled {
		t.Errorf("%d stones on the ground after %d stacks were read", got, counts.n)
	}
}

func (b *lab) drop(name string, n int32, x, y, z float64) *entity.Entity {
	b.t.Helper()
	e := b.DropItem(b.level, geom.Vec3{X: x, Y: y, Z: z}, geom.Vec3{}, b.stack(name, n), 0)
	if e == nil {
		b.t.Fatalf("no %s dropped", name)
	}
	return e
}

func floor(b *lab) { b.blocks.Fill(-20, 63, -20, 20, 63, 20, "stone") }

func TestPickup(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e := b.drop("stone", 5, 1, 64, 1)
	b.pass(1)
	equal(t, "stones", p.Inventory.Get(0).Count, 5)
	equal(t, "item", e.Removed, entity.Killed)
	if m, _ := last[*out.Pickup](b.audience.watchers); m == nil || *m != (out.Pickup{Item: int32(e.ID), By: int32(p.ID), Count: 5}) {
		t.Errorf("clients heard %+v", m)
	}
}

func TestWhatNoClientAttacks(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	flying := func(name key.Key) *entity.Entity {
		return b.Shoot(b.level, Shot{Kind: b.Types.ID(name), At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 0.1})
	}
	for what, x := range map[string]struct {
		e    *entity.Entity
		want bool
	}{
		"item": {b.drop("stone", 1, 1.5, 64, 0.5), true}, "far item": {b.drop("stone", 1, 12.5, 64, 0.5), false}, "self": {p.Entity, false},
		"arrow": {flying("minecraft:arrow"), true}, "trident": {flying("minecraft:trident"), true}, "snowball": {flying("minecraft:snowball"), false},
		"cow": {b.cow(1.5, 64, 1.5), false},
	} {
		if got := b.Unstrikable(p, x.e); got != x.want {
			t.Errorf("%s: %v, want %v", what, got, x.want)
		}
	}
}

func TestPickupRules(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(b *lab, p *Player, e *entity.Entity)
		after  int
		taken  int32
	}{
		{"delay", func(_ *lab, _ *Player, e *entity.Entity) { e.Logic.(*Item).Delay = 10 }, 9, 0},
		{"delay over", func(_ *lab, _ *Player, e *entity.Entity) { e.Logic.(*Item).Delay = 10 }, 10, 5},
		{"never", func(_ *lab, _ *Player, e *entity.Entity) { e.Logic.(*Item).Delay = NeverPicked }, 50, 0},
		{"for somebody else", func(_ *lab, _ *Player, e *entity.Entity) { e.Logic.(*Item).Owner = entity.UUID{1} }, 5, 0},
		{"for this player", func(_ *lab, p *Player, e *entity.Entity) { e.Logic.(*Item).Owner = p.UUID }, 1, 5},
		{"spectator", func(b *lab, p *Player, _ *entity.Entity) { b.SetMode(p, Spectator) }, 5, 0},
		{"too far", func(b *lab, p *Player, _ *entity.Entity) {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 5, Y: 64, Z: 5}})
		}, 5, 0},
	} {
		b := newLab(t, nil)
		floor(b)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e := b.drop("stone", 5, 1, 64, 1)
		c.change(b, p, e)
		b.pass(c.after)
		if got := p.Inventory.Get(0).Count; got != c.taken {
			t.Errorf("%s: took %d, want %d", c.name, got, c.taken)
		}
	}
}

// secretive lets one item vanish that somebody takes.
type secretive struct {
	Quiet
	b   *lab
	one *entity.Entity
}

func (x *secretive) Picking(_, it *entity.Entity, _ int32) bool {
	x.b.TakeUnseen(it, it == x.one)
	return true
}

func TestItemsVanishUnseen(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.env.Listener = &secretive{b: b, one: b.drop("stone", 5, 1, 64, 1)}
	b.pass(1)
	if m, _ := last[*out.Pickup](b.audience.watchers); m != nil || p.Inventory.Get(0).Count != 5 {
		t.Errorf("clients heard %+v, and the player has %d stones", m, p.Inventory.Get(0).Count)
	}
	seen := b.drop("stone", 2, 1, 64, 1)
	b.pass(1)
	if m, _ := last[*out.Pickup](b.audience.watchers); m == nil || m.Item != int32(seen.ID) {
		t.Errorf("clients heard %+v of the next item", m)
	}
}

func TestFullInventory(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for i := range mainSlots {
		p.Inventory.Set(i, b.stack("egg", 16))
	}
	p.Inventory.Set(7, b.stack("stone", 60))
	e := b.drop("stone", 10, 1, 64, 1)
	b.pass(1)
	equal(t, "stones", p.Inventory.Get(7).Count, 64)
	equal(t, "left", e.Logic.(*Item).Stack.Count, 6)
	if st, _ := e.Meta[b.known.stack].(item.Stack); st.Count != 6 {
		t.Errorf("clients see %v", st)
	}
	b.pass(5)
	equal(t, "still there", alive(e), true)
	b.SetMode(p, Creative)
	b.pass(1)
	equal(t, "creative players make it vanish", alive(e), false)
}

func TestItemsFlowTogether(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	a := b.drop("stone", 10, 5, 64, 5)
	c := b.drop("stone", 20, 5.6, 64, 5)
	egg := b.drop("egg", 3, 5.3, 64, 5)
	far := b.drop("stone", 1, 9, 64, 5)
	full := b.drop("stone", 64, 5.3, 64, 5.2)
	a.Logic.(*Item).age, c.Logic.(*Item).age = 100, 50
	b.pass(mergeResting)
	if alive(a) || !alive(c) || c.Logic.(*Item).Stack.Count != 30 {
		t.Errorf("small %v, large %+v", a.Removed, c.Logic.(*Item).Stack)
	}
	equal(t, "age", c.Logic.(*Item).age, 50+mergeResting)
	for name, e := range map[string]*entity.Entity{"egg": egg, "far": far, "full": full} {
		if !alive(e) {
			t.Errorf("the %s stack is gone", name)
		}
	}
	items, _ := b.things()
	equal(t, "stones", items["minecraft:stone"], 95)
}

// Each item looks for others in every 40th tick of its own life, and in every second one when it comes into another block then.
func TestWhenItemsFlowTogether(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	for _, later := range []int{0, 7, 10, 33} {
		one := b.drop("stone", 1, 5, 64, 5)
		b.pass(later)
		two := b.drop("stone", 1, 5, 64, 5)
		n := later + b.until("they flow together", 2*mergeResting, func() bool { return alive(one) != alive(two) })
		equal(t, fmt.Sprintf("age of the first, %d ticks older", later), n, mergeResting)
		b.Vanish(one)
		b.Vanish(two)
	}
	for y, want := range map[float64]int{76: 10, 76.1: 2, 76.3: 4, 76.45: 14, 76.6: 6, 76.95: 10} {
		one, two := b.drop("stone", 1, 5, y, 5), b.drop("stone", 1, 5, y, 5)
		equal(t, fmt.Sprintf("ticks of the fall from %v", y), b.until("they flow together", 2*mergeResting, func() bool { return alive(one) != alive(two) }), want)
		b.Vanish(one)
		b.Vanish(two)
	}
}

func TestDifferentItemsStayApart(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	patch := func(name string) *item.Patch {
		return &item.Patch{Set: []item.Value{{Type: b.data.ID(components, "minecraft:custom_name"), Data: name}}}
	}
	for _, name := range []string{"A", "A", "B"} {
		st := b.stack("stone", 1)
		st.Patch = patch(name)
		b.DropItem(b.level, geom.Vec3{X: 5, Y: 64, Z: 5}, geom.Vec3{}, st, 0)
	}
	b.drop("stone", 1, 5, 64, 5)
	b.pass(mergeResting)
	equal(t, "stacks", b.rooms[0].ents.Len(), 3)
}

// sizes counts how often somebody asks how many items fit into a stack.
type sizes struct {
	Items
	n atomic.Int64
}

func (s *sizes) StackSize(st item.Stack) int32 {
	s.n.Add(1)
	return s.Items.StackSize(st)
}

// TestHeapsOfDifferentItems: somebody can throw thousands of items of one kind on a heap that never flow together.
func TestHeapsOfDifferentItems(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	const all, looks, perPair = 1000, 2, 4
	name := b.data.ID(components, "minecraft:custom_name")
	for i := range all {
		st := b.stack("stone", 1)
		st.Patch = &item.Patch{Set: []item.Value{{Type: name, Data: fmt.Sprint(i)}}}
		b.DropItem(b.level, geom.Vec3{X: 5, Y: 64, Z: 5}, geom.Vec3{}, st, 0)
	}
	counts := &sizes{Items: b.env.Items}
	b.env.Items = counts
	b.pass(looks * mergeResting)
	if n := counts.n.Load(); n < all*looks || n > all*looks*(mostCompared+2)*perPair {
		t.Errorf("%d items look at the size of %d stacks to find out what flows together", all, n)
	}
	equal(t, "stacks", b.rooms[0].ents.Len(), all)
}

func TestItemsEnd(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	old := b.drop("stone", 1, 5, 64, 5)
	old.Logic.(*Item).age = thingLife - 3
	forever := b.drop("stone", 1, 9, 64, 5)
	forever.Logic.(*Item).age = ageless
	deep := b.drop("stone", 1, 25, -127, 5)
	b.pass(2)
	equal(t, "before its time", alive(old), true)
	b.pass(1)
	equal(t, "after its time", old.Removed, entity.Discarded)
	equal(t, "ageless", forever.Logic.(*Item).age, ageless)
	b.pass(12)
	equal(t, "in the void", deep.Removed, entity.Discarded)
}

func TestItemsBreak(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	b.blocks.Fill(4, 63, 4, 6, 64, 6, "lava")
	b.blocks.Put(10, 64, 10, "fire")
	b.blocks.Put(14, 64, 14, "cactus")
	stone, netherite := b.drop("stone", 1, 5.5, 64.2, 5.5), b.drop("netherite_ingot", 1, 4.5, 64.2, 4.5)
	burning, pricked := b.drop("stone", 1, 10.5, 64, 10.5), b.drop("stone", 1, 13.93, 64, 14.5)
	b.pass(1)
	equal(t, "flames on the item", burning.Flag(b.known.flags, flagBurning), true)
	b.pass(1)
	equal(t, "stone in lava", alive(stone), false)
	equal(t, "stone in fire for two ticks", alive(burning), true)
	b.pass(1)
	equal(t, "stone in fire", alive(burning), false)
	b.pass(1)
	equal(t, "stone at a cactus for four ticks", alive(pricked), true)
	b.pass(1)
	equal(t, "stone at a cactus", alive(pricked), false)
	b.pass(40)
	equal(t, "netherite in lava", alive(netherite), true)
	fresh := b.drop("stone", 1, 0, 64, 0)
	b.Hurt(fresh, b.Damage("minecraft:cactus"), 4)
	equal(t, "damaged", alive(fresh), true)
	b.Kill(fresh)
	equal(t, "killed", fresh.Removed, entity.Killed)
	lasting := b.drop("stone", 1, 0, 64, 0)
	lasting.Logic.(*Item).Health = math.MaxInt32
	b.Hurt(lasting, b.Damage("minecraft:cactus"), 4)
	equal(t, "one with the most health is still there", alive(lasting), true)
}

func TestItemLeavesABlock(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	e := b.drop("stone", 1, 5.2, 64, 5.5)
	b.pass(1)
	b.blocks.Put(5, 64, 5, "stone")
	b.pass(40)
	if box := entity.Grow(e.Body.Box(), -1e-6, -1e-6, -1e-6); !b.rooms[0].space.Free(box, entity.Stance{}) {
		t.Errorf("still inside of the block at %v", e.Body.Pos)
	}
}

func TestNothingHurtsWhatIsStuck(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	b.blocks.Put(5, 64, 5, "cactus")
	e := b.drop("stone", 1, 5.5, 64.4, 5.5)
	b.pass(1)
	equal(t, "health inside of a cactus", e.Logic.(*Item).Health, itemHealth)
	b.pass(40)
	if alive(e) && blockAt(e.Body.Pos) == (geom.BlockPos{X: 5, Y: 64, Z: 5}) {
		t.Errorf("still in the cactus at %v", e.Body.Pos)
	}
}

func TestThrow(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Look(p.Entity, geom.Rot{Yaw: 90})
	if !b.Throw(p, b.stack("stone", 3)) || b.Throw(p, item.Stack{}) {
		t.Fatal("wrong answer")
	}
	var e *entity.Entity
	for x := range b.rooms[0].ents.All() {
		if _, ok := x.Logic.(*Item); ok {
			e = x
		}
	}
	it := e.Logic.(*Item)
	near(t, "height", e.Body.Pos.Y, 64+1.62-0.3)
	if v := e.Body.Vel; math.Abs(v.X+0.3) > 0.03 || math.Abs(v.Z) > 0.03 || v.Y < 0 {
		t.Errorf("flies with %v", v)
	}
	equal(t, "thrower", it.Thrower, p.UUID)
	b.pass(throwDelay - 1)
	equal(t, "too early", p.Inventory.Get(0).Count, 0)
	b.Move(p.Entity, Place{Level: b.level, Pos: e.Body.Pos})
	b.pass(2)
	equal(t, "picked up again", p.Inventory.Get(0).Count, 3)
}

func TestBlockDrops(t *testing.T) {
	b := newLab(t, nil)
	e := b.Pop(b.level, geom.BlockPos{X: 3, Y: 64, Z: -3}, b.stack("stone", 1))
	if blockAt(e.Body.Pos) != (geom.BlockPos{X: 3, Y: 64, Z: -3}) || e.Logic.(*Item).Delay != 10 {
		t.Errorf("dropped at %v with delay %d", e.Body.Pos, e.Logic.(*Item).Delay)
	}
	b.rules.off["minecraft:block_drops"] = true
	if b.Pop(b.level, geom.BlockPos{}, b.stack("stone", 1)) != nil {
		t.Error("dropped against the rule")
	}
}

func TestOrbs(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	for _, points := range []int32{1, 2, 10, 99, 1234, 5000} {
		_, before := b.things()
		b.Award(b.level, geom.Vec3{X: 5, Y: 64, Z: 5}, points)
		_, after := b.things()
		equal(t, "points", after-before, points)
	}
	b.Award(b.level, geom.Vec3{X: 5, Y: 64, Z: 5}, -5)
	b.pass(60)
	_, points := b.things()
	equal(t, "points after a while", points, 1+2+10+99+1234+5000)
}

// Measured one tick after the other, in all versions alike.
func TestOrbsWithoutWeight(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		at := geom.Vec3{X: 0.5, Y: 67, Z: 0.5}
		hangs := b.load(t, "experience_orb", at, "NoGravity", int8(1))
		flies := b.load(t, "experience_orb", geom.Vec3{X: 0.5, Y: 67, Z: 6.5}, "NoGravity", int8(1), "Motion", doubles(geom.Vec3{X: 0.3, Y: 0.1}))
		b.pass(5)
		equal(t, "where it hangs", hangs.Body.Pos, at)
		near(t, "how high it flies", flies.Body.Pos.Y, 67+0.1*(1+0.98+0.98*0.98+math.Pow(0.98, 3)+math.Pow(0.98, 4)))
	})
}

func TestOrbCountLimits(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	r := b.rooms[b.level.Index]
	r.set.OrbGroups = 1
	at := geom.Vec3{X: 5, Y: 64, Z: 5}
	add := func(count int32) *entity.Entity {
		e := b.newOrb(at, 1)
		e.Logic.(*Orb).Count = count
		b.enter(e, b.level)
		return e
	}
	full := add(math.MaxInt32)
	if b.growOrb(b.level, at, 1) {
		t.Error("added to a full orb")
	}
	single := add(1)
	b.mergeOrbs(b.level, full.ID)
	equal(t, "full count", full.Logic.(*Orb).Count, math.MaxInt32)
	equal(t, "other orb", alive(single), true)

	empty := add(math.MinInt32)
	r.set.MergeOrbs = 1
	equal(t, "absorbed", b.absorb(r, at), 1)
	equal(t, "invalid count left alone", alive(empty), true)
	p, _ := b.join("Anna", 5, 64, 5)
	b.takeOrb(p, empty, empty.Logic.(*Orb))
	equal(t, "taken", alive(empty), false)
}

func TestLargeOrbsAreSaved(t *testing.T) {
	b := newLab(t, nil)
	again, err := b.Load(b.Save(b.newOrb(geom.Vec3{X: 5, Y: 64, Z: 5}, 100000)))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "value", again.Logic.(*Orb).Value, 100000)
}

func TestEqualOrbsFlowTogether(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	make := func(id entity.ID, value int32) *entity.Entity {
		b.last = id - 1
		e := b.newOrb(geom.Vec3{X: 5, Y: 64, Z: 5}, value)
		e.Body.Vel = geom.Vec3{}
		e.Next = e.Body
		b.enter(e, b.level)
		return e
	}
	a, c := make(1, 7), make(1+orbGroups, 7)
	group, size := make(2, 7), make(1+2*orbGroups, 3)
	c.Logic.(*Orb).Count = 4
	b.pass(1)
	equal(t, "first orb", a.Logic.(*Orb).Count, 5)
	equal(t, "second orb", c.Removed, entity.Discarded)
	equal(t, "another group", alive(group), true)
	equal(t, "another size", alive(size), true)
}

func TestBottleExperience(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			for _, thrown := range []bool{false, true} {
				b := newPackLab(t, version, &testSky{})
				x := Shot{Kind: b.Types.ID("minecraft:experience_bottle"),
					At: geom.Vec3{X: 5, Y: 68, Z: 5}, Way: geom.Vec3{Y: -1}, Force: 1}
				if thrown {
					p, _ := b.join("Anna", 15, 64, 5)
					x.By = p.Entity
				}
				bottle := b.Shoot(b.level, x)
				if bottle == nil {
					t.Fatal("no bottle")
				}
				b.pass(10)
				found := false
				for e := range b.rooms[0].ents.All() {
					if _, ok := e.Logic.(*Orb); !ok {
						continue
					}
					found = true
					again, err := b.Load(b.Save(e))
					if err != nil {
						t.Fatal(err)
					}
					for _, orb := range []*entity.Entity{e, again} {
						data, ok := orb.Extra.Compound("Paper.ExpData")
						if !ok {
							t.Fatal("orb without an origin")
						}
						reason, _ := data.String("reason")
						equal(t, "reason", reason, "EXP_BOTTLE")
						id, _ := data.Get("source")
						source, _ := entity.ReadUUID(id)
						equal(t, "bottle", source, bottle.UUID)
						id, ok = data.Get("trigger")
						equal(t, "has thrower", ok, thrown)
						if thrown {
							trigger, _ := entity.ReadUUID(id)
							equal(t, "thrower", trigger, x.By.UUID)
						}
					}
				}
				if !found {
					t.Error("no orbs after the bottle broke")
				}
			}
		})
	}
}

func TestOrbsFlyToPlayers(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.Award(b.level, geom.Vec3{X: 5, Y: 64, Z: 0.5}, 3+3)
	b.pass(100)
	_, points := b.things()
	equal(t, "points left", points, 0)
	equal(t, "points", p.XP.Total, 6)
	equal(t, "score", p.Score, 6)
	if xp, _ := last[*out.Experience](c.got); xp.Total != 6 {
		t.Errorf("the client knows %+v", xp)
	}
	b.SetMode(p, Spectator)
	b.Award(b.level, geom.Vec3{X: 3, Y: 64, Z: 0.5}, 3)
	b.pass(100)
	equal(t, "points of a spectator", p.XP.Total, 6)
}

// Among many players, of whom most are far away, an orb flies to the nearest one that is close enough and takes points.
func TestOrbsFlyToTheNearestOfMany(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	far, _ := b.join("Anna", 100.5, 64, 0.5)
	watcher, _ := b.join("Berta", 4.5, 64, 0.5)
	b.SetMode(watcher, Spectator)
	near, _ := b.join("Clara", 0.5, 64, 6.5)
	nearer, _ := b.join("Dora", 0.5, 64, -4.5)
	for i := range 20 {
		b.join(fmt.Sprint("Guest", i), 90.5+float64(i), 64, 80.5)
	}
	b.Award(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 3)
	b.pass(1)
	equal(t, "orbs", len(b.of("experience_orb")), 1)
	for _, e := range b.of("experience_orb") {
		equal(t, "the player an orb flies to", e.Logic.(*Orb).target, nearer.ID)
	}
	b.pass(100)
	equal(t, "points", [4]int32{far.XP.Total, watcher.XP.Total, near.XP.Total, nearer.XP.Total}, [4]int32{0, 0, 0, 3})
	// Far from everybody it flies to nobody.
	b.Award(b.level, geom.Vec3{X: 50.5, Y: 64, Z: 40.5}, 3)
	b.pass(20)
	equal(t, "orbs far away", len(b.of("experience_orb")), 1)
	for _, e := range b.of("experience_orb") {
		equal(t, "the player an orb far away flies to", e.Logic.(*Orb).target, entity.ID(0))
	}
}

func TestSavedThings(t *testing.T) {
	b := newLab(t, nil)
	dropped := b.drop("stone", 5, 5, 64, 5)
	it := dropped.Logic.(*Item)
	it.Owner, it.Thrower, it.Delay, it.age, it.Health = entity.UUID{1, 2}, entity.UUID{3}, 12, 345, 4
	dropped.Extra = nbt.NewCompound().Put("test:plugin", "kept")
	b.Award(b.level, geom.Vec3{X: 9, Y: 64, Z: 9}, 7)
	var list []*entity.Entity
	for e := range b.rooms[0].ents.All() {
		list = append(list, e)
	}
	equal(t, "things", len(list), 2)
	for _, e := range list {
		saved := b.Save(e)
		b.exit(e, entity.Unloaded)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(again, b.level); err != nil {
			t.Fatal(err)
		}
		if again.ID == e.ID || again.UUID != e.UUID {
			t.Errorf("id %d of %v again, uuid %v", e.ID, again.ID, again.UUID)
		}
		if s := b.Save(again); !nbt.Equal(s, saved) {
			t.Errorf("saved\n%s\nthen\n%s", nbt.Format(saved), nbt.Format(s))
		}
		if err := b.Enter(again, b.level); !errors.Is(err, ErrDuplicate) {
			t.Errorf("entered twice: %v", err)
		}
	}
	empty := b.drop("stone", 5, 1, 64, 1)
	b.SetStack(empty, item.Stack{})
	saved := b.Save(empty)
	nbt.EncodeNetwork(nil, saved) // must not panic
	if v, ok := saved.Get("Item"); ok {
		t.Errorf("an empty item is saved as %v", v)
	}
	b.pass(1)
	equal(t, "an empty item is there", alive(empty), false)
}

// TestMobWithoutLogic: what nobody models stands still and is saved with everything it had.
func TestMobWithoutLogic(t *testing.T) {
	b := newLab(t, nil)
	b.mindless("horse")
	at := doubles(geom.Vec3{X: 1.5, Y: 80, Z: 2.5})
	saved := nbt.NewCompound().Put("id", "minecraft:horse").Put("Pos", at).Put("Motion", doubles(geom.Vec3{Y: -0.5})).
		Put("Rotation", nbt.NewList(nbt.Float, float32(12), float32(3))).Put("UUID", []int32{1, 2, 3, 4}).PutBool("OnGround", false).
		Put("Health", float32(7)).Put("Variant", int32(3)).PutBool("Tame", true).Put("Tags", nbt.NewList(nbt.String, "a", "b")).PutBool("Silent", true).
		Put("CustomName", "Berta").Put("Brain", nbt.NewCompound().Put("memories", nbt.NewCompound())).
		Put("equipment", nbt.NewCompound().Put("body", nbt.NewCompound().Put("id", "minecraft:iron_chestplate").Put("count", int32(1))).
			Put("saddle", nbt.NewCompound().Put("id", "test:saddle").Put("count", int32(1)))).
		Put("Passengers", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "test:unknown").Put("Pos", at)))
	e, err := b.Load(saved.Clone())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	b.pass(50)
	equal(t, "position", e.Body.Pos, geom.Vec3{X: 1.5, Y: 80, Z: 2.5})
	equal(t, "size", e.Body.Size, entity.Size{Width: 1.4, Height: 1.6})
	equal(t, "silent", e.Meta[b.known.silent], any(true))
	equal(t, "color", e.Meta[b.Types.Of(e.Type, "Horse", "DATA_ID_TYPE_VARIANT")], any(int32(3)))
	equal(t, "tame", e.Meta[b.Types.Of(e.Type, "AbstractHorse", "DATA_ID_FLAGS")], any(int8(2)))
	equal(t, "health", e.Meta[b.known.health], any(float32(7)))
	equal(t, "armor", LivingOf(e).Gear[BodyArmor], b.stack("iron_chestplate", 1))
	equal(t, "name", *e.Meta[b.known.customName].(*text.Text), text.Plain("Berta"))
	saved.Put(savedAge, int32(50))
	if again := b.Save(e); !nbt.Equal(again, saved) {
		t.Errorf("saved\n%s\nwant\n%s", nbt.Format(again), nbt.Format(saved))
	}
	b.Kill(e)
	b.pass(deathLasts)
	equal(t, "killed", e.Removed, entity.Killed)
}

func TestLoadRefusesNonsense(t *testing.T) {
	b := newLab(t, nil)
	pos := nbt.NewList(nbt.Double, 1.0, 2.0, 3.0)
	for name, c := range map[string]*nbt.Compound{
		"nothing":        nil,
		"no id":          nbt.NewCompound().Put("Pos", pos),
		"unknown type":   nbt.NewCompound().Put("id", "test:dragon").Put("Pos", pos),
		"a player":       nbt.NewCompound().Put("id", "minecraft:player").Put("Pos", pos),
		"no position":    nbt.NewCompound().Put("id", "minecraft:cow"),
		"NaN":            nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", nbt.NewList(nbt.Double, math.NaN(), 1.0, 1.0)),
		"short position": nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", nbt.NewList(nbt.Double, 1.0)),
		"unknown item":   nbt.NewCompound().Put("id", "minecraft:item").Put("Pos", pos).Put("Item", nbt.NewCompound().Put("id", "test:x").Put("count", int32(1))),
	} {
		if e, err := b.Load(c); err == nil {
			t.Errorf("%s: loaded %+v", name, e)
		}
	}
}

// An item without anything in it can be summoned, but is never there, as on the official server.
func TestItemOfNothing(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	at := geom.Vec3{X: 5, Y: 64, Z: 5}
	pig := func() *nbt.List {
		return nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:pig"))
	}
	e := b.load(t, "item", at, passengers, pig())
	equal(t, "count", e.Logic.(*Item).Stack.Count, 0)
	equal(t, "it is there", alive(e), false)
	things := func() (names []string) {
		for e := range b.rooms[0].ents.All() {
			names = append(names, string(b.data.Entities[e.Type].Key))
			equal(t, "vehicle", e.Vehicle, 0)
		}
		return names
	}
	equal(t, "who was on it", fmt.Sprint(things()), "[minecraft:pig]")
	ridden := b.load(t, "cow", at, passengers, nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:item").Put(passengers, pig())))
	equal(t, "on the cow", len(ridden.Riders), 0)
	equal(t, "all", len(things()), 3)
	b.pass(1)
	full := b.drop("stone", 1, 5, 64, 5)
	saved := b.Save(full)
	saved.Delete("Item")
	if b.Rewrite(full, saved) == nil || full.Logic.(*Item).Stack != b.stack("stone", 1) {
		t.Error("an item that is there loses its stack")
	}
}

// orders lets commands work on what is in a lab. What they do not need is missing.
type orders struct {
	cmds.Players
	cmds.Entities
	cmds.Vitals
	b *lab
}

func (orders) Of(*entity.Entity) (p cmds.Player, ok bool)          { return p, false }
func (orders) Alive(e *entity.Entity) bool                         { return LivingOf(e) == nil }
func (orders) CustomName(*entity.Entity) (name text.Text, ok bool) { return name, false }
func (o orders) TypeName(e *entity.Entity) text.Text               { return o.b.TypeName(e) }
func (o orders) Save(e *entity.Entity) *nbt.Compound               { return o.b.Save(e) }
func (o orders) Kill(e *entity.Entity)                             { o.b.Entities.Kill(e) }

func (o orders) Summon(l *tick.Level, kind registry.ID, at geom.Vec3, _ geom.Rot, _ *nbt.Compound) (*entity.Entity, error) {
	e, err := o.b.Load(nbt.NewCompound().Put("id", string(o.b.data.Entities[kind].Key)).Put("Pos", doubles(at)))
	if err == nil {
		_, err = o.b.Introduce(e, l, Summoned)
	}
	return e, err
}

func (o orders) Teleport(e *entity.Entity, to cmds.Place) *entity.Entity {
	return o.b.Teleport(e, Place{Level: to.Level, Pos: to.Pos, Rot: to.Rot}, "COMMAND")
}

// A line that has summoned an item without anything in it goes on with it, as on the official server, but nothing brings it into the world.
func TestOrdersForNothing(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	nether := b.addLevel("minecraft:the_nether", 1)
	b.data.Entities[b.known.item].Summon = true
	o := orders{b: b}
	var said []string
	c := cmds.New(cmds.Env{
		Data: b.data, Lang: new(command.Lang), Print: func(line string) { said = append(said, line) }, Players: o, Entities: o, Vitals: o, Spawner: o, Mover: o, Parts: cmds.Parts{Rewriter: b.Entities},
		Levels: func() []*tick.Level { return []*tick.Level{b.level, nether} },
	})
	for _, line := range []string{
		"tp @s 8 65 8", "tp @s @s", "execute in the_nether run tp @s 8 65 8", "kill @s", "tag @s add a", "execute if entity @s", "data get entity @s Pos", "data merge entity @s {Age:5s}",
		`data modify entity @s Item set value {id:"minecraft:stone",count:3}`, "execute store result entity @s Age short 1 run tag @s add a",
	} {
		said = nil
		if n, ok := c.Run(c.ConsoleSource(true), "execute positioned 5 64 5 summon item run "+line); !ok || n != 1 && line != "data get entity @s Pos" {
			t.Errorf("%s: %d %q", line, n, said)
		}
	}
	if _, ok := c.Run(c.ConsoleSource(true), "summon item 5 64 5 {Tags:[a]}"); !ok {
		t.Error("not summoned")
	}
	b.pass(1)
	if n := b.rooms[0].ents.Len() + b.rooms[1].ents.Len(); n != 0 {
		t.Errorf("%d things are there", n)
	}
}

// TestSettersReachRunningMoves changes entities between the move and the moment it takes effect.
func TestSettersReachRunningMoves(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	tk := &tick.Tick{Levels: []*tick.Level{b.level}}
	move := func(e *entity.Entity, change func()) {
		chunk := entity.ChunkAt(e.Body.Pos)
		key := tick.RegionKey{X: chunk.X >> 2, Z: chunk.Z >> 2}
		intents := motion{b.Entities}.Compute(tk, 0, key, []geom.ChunkPos{chunk}, nil)
		change()
		for i := range intents {
			if intents[i].Kind == tick.MoveEntity && !b.applyMove(tk, b.level, &intents[i]) {
				b.commitMove(tk, b.level, &intents[i])
			}
		}
	}
	e := b.drop("stone", 1, 5, 80, 5)
	to := geom.Vec3{X: -30, Y: 70, Z: 9}
	move(e, func() { b.Teleport(e, Place{Level: b.level, Pos: to}, "PLUGIN") })
	equal(t, "position after a teleport", e.Body.Pos, to)
	if list := b.level.Ents.InChunk(geom.ChunkPos{X: -2, Z: 0}); len(list) != 1 || list[0] != e {
		t.Errorf("the new chunk has %v", list)
	}
	speed := geom.Vec3{X: 1, Y: 2, Z: 3}
	move(e, func() { b.SetVelocity(e, speed) })
	equal(t, "speed after a push", e.Body.Vel, speed)
	b.SetVelocity(e, geom.Vec3{X: math.NaN()})
	equal(t, "speed after nonsense", e.Body.Vel, speed)
}

func TestOtherLevel(t *testing.T) {
	b := newLab(t, nil)
	nether := b.addLevel("minecraft:the_nether", 1)
	equal(t, "fast lava", [2]bool{b.rooms[0].fastLava, b.rooms[1].fastLava}, [2]bool{false, true})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e := b.drop("stone", 5, 3, 64, 3)
	id := p.ID
	moved := b.Teleport(p.Entity, Place{Level: nether, Pos: geom.Vec3{X: 1, Y: 70, Z: 1}}, "NETHER_PORTAL")
	if moved != p.Entity || p.ID != id || b.level.Ents.ByID(id) != nil || nether.Ents.ByID(id) != p.Entity || b.Level(p.Entity) != nether {
		t.Errorf("the player is %+v", p.Entity)
	}
	equal(t, "players of the levels", [2]int{len(b.rooms[0].players), len(b.rooms[1].players)}, [2]int{0, 1})
	copied := b.Teleport(e, Place{Level: nether, Pos: geom.Vec3{X: 1, Y: 70, Z: 1}}, "NETHER_PORTAL")
	if copied == e || copied.ID == e.ID || copied.UUID != e.UUID || e.Removed != entity.ChangedWorld || !alive(copied) {
		t.Errorf("the item is %+v", copied)
	}
	b.Leave(p)
	equal(t, "players", len(b.rooms[1].players), 0)
}

func TestPlacesAreBounded(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 1e12, Y: math.Inf(-1), Z: math.NaN()}, Rot: geom.Rot{Yaw: 725, Pitch: -400}})
	equal(t, "position", p.Body.Pos, geom.Vec3{X: farthest, Y: -highest})
	equal(t, "rotation", p.Body.Rot, geom.Rot{Yaw: 5, Pitch: -90})
	b.pass(2)
}

type refusing struct {
	Quiet
	asked []string
}

func (r *refusing) no(what string) bool {
	r.asked = append(r.asked, what)
	return false
}
func (r *refusing) Hurting(*entity.Entity, *Hit) bool               { return r.no("hurt") }
func (r *refusing) Healing(*entity.Entity, *float32, Heal) bool     { return r.no("heal") }
func (r *refusing) Burning(*entity.Entity, *int32, Spark) bool      { return r.no("burn") }
func (r *refusing) FoodChanging(*Player, *int32) bool               { return r.no("food") }
func (r *refusing) ModeChanging(*Player, Mode) bool                 { return r.no("mode") }
func (r *refusing) Toggling(*Player, Stance, bool) bool             { return r.no("toggle") }
func (r *refusing) Dropping(*Player, *entity.Entity) bool           { return r.no("drop") }
func (r *refusing) Picking(_, _ *entity.Entity, _ int32) bool       { return r.no("pick") }
func (r *refusing) Teleporting(*entity.Entity, *Place, string) bool { return r.no("teleport") }

func TestListenersForbid(t *testing.T) {
	r := &refusing{}
	b := newLab(t, func(e *Env) { e.Listener = r })
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.SetHealth(p.Entity, 10)
	e := b.drop("stone", 1, 1, 64, 1)
	b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 5)
	b.Hurt(e, b.Damage("minecraft:cactus"), 50)
	b.Heal(p.Entity, 5, ByCommand)
	b.Ignite(p.Entity, 50)
	b.SetFood(p, 3)
	p.Food.Level, p.Food.Saturation = 19, 5
	b.Feed(p, 1, 9)
	equal(t, "saturation", p.Food.Saturation, 5)
	p.Food.Level = 20
	b.SetSneaking(p, true)
	equal(t, "mode", b.SetMode(p, Creative), false)
	equal(t, "throw", b.Throw(p, b.stack("stone", 1)), false)
	if b.Teleport(p.Entity, Place{Level: b.level}, "PLUGIN") != nil {
		t.Error("teleported")
	}
	b.gather(b.rooms[0], p)
	equal(t, "questions", len(r.asked), 11)
	equal(t, "health", p.Health, 10)
	equal(t, "pause", p.pause, 0)
	if !alive(e) || p.Fire > 0 || p.Food.Level != 20 || p.Flag(b.known.flags, flagSneaking) || p.Mode != Survival || b.level.Ents.(*entity.Index).Len() != 2 {
		t.Error("something happened all the same")
	}
}

type meddling struct {
	Quiet
	b *lab
}

// Dying of the meddling listener saves lives, and every other question makes the entity disappear.
func (m *meddling) Dying(*entity.Entity, *Death) bool { return false }
func (m *meddling) Hurting(e *entity.Entity, h *Hit) bool {
	if h.Amount == 1 {
		m.b.exit(e, entity.Discarded)
	}
	return true
}
func (m *meddling) Picking(_, it *entity.Entity, _ int32) bool {
	m.b.exit(it, entity.Discarded)
	return true
}

func TestListenersMeddle(t *testing.T) {
	m := &meddling{}
	b := newLab(t, func(e *Env) { e.Listener = m })
	m.b = b
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 100)
	equal(t, "health of the saved", p.Health, 20)
	b.drop("stone", 1, 1, 64, 1)
	b.pass(1)
	equal(t, "stones", p.Inventory.Get(0).Count, 0)
	b.pass(hurtPause)
	equal(t, "hit that ends elsewhere", b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 1), false)
	equal(t, "gone", p.Removed, entity.Discarded)
	equal(t, "hit after that", b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 1), false)
}

func TestThingsWithStrangeNumbers(t *testing.T) {
	inf := math.Inf(1)
	for _, v := range []geom.Vec3{{X: 1e4, Y: 1e4, Z: 1e4}, {X: inf}, {Y: -inf}, {X: 1e7}} {
		b := newLab(t, nil)
		floor(b)
		e := b.drop("stone", 1, 5, 80, 5)
		b.SetVelocity(e, v)
		b.pass(1)
		if alive(e) && e.Body.Pos.X == 5 && e.Body.Pos.Y == 80 {
			t.Errorf("does not move with %v", v)
		}
	}
	b := newLab(t, nil)
	for _, at := range []geom.Vec3{{X: math.NaN()}, {X: inf}, {X: 1e300}} {
		e := b.DropItem(b.level, at, at, b.stack("stone", 1), 0)
		if v := e.Body.Vel; !(math.Abs(e.Body.Pos.X) <= farthest) || !(math.Abs(v.X) <= quickest) {
			t.Errorf("item at %v with %v", e.Body.Pos, v)
		}
		b.Award(b.level, at, 1)
	}
	for e := range b.rooms[0].ents.All() {
		if !(math.Abs(e.Body.Pos.X) <= farthest) {
			t.Errorf("%s at %v", b.Types.Info(e.Type).Key, e.Body.Pos)
		}
	}
}

func TestThingsAgeAtTheEndOfTheWorld(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Radius = 1
	e := b.DropItem(b.level, geom.Vec3{X: 15.8, Y: 70, Z: 5}, geom.Vec3{X: 0.3}, b.stack("stone", 1), 0)
	b.pass(100)
	equal(t, "x", e.Body.Pos.X, 15.8)
	equal(t, "age", e.Logic.(*Item).age, 100)
	e.Logic.(*Item).age = thingLife - 1
	b.pass(1)
	equal(t, "after its time", alive(e), false)
}

func TestChangesAreSaved(t *testing.T) {
	b := newLab(t, nil)
	e := b.drop("stone", 1, 5, 64, 5)
	e.Set(b.known.customName, &text.Text{Value: "Rock"})
	e.Set(b.known.nameShown, true)
	e.Set(b.known.noGravity, true)
	e.SetFlag(b.known.flags, flagGlowing, true)
	again, err := b.Load(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	name, _ := again.Meta[b.known.customName].(*text.Text)
	if name == nil || name.Value != "Rock" || again.Meta[b.known.nameShown] != true || again.Meta[b.known.noGravity] != true || !again.Flag(b.known.flags, flagGlowing) {
		t.Errorf("metadata %v", again.Meta)
	}
	again.Set(b.known.customName, nil)
	again.Set(b.known.noGravity, false)
	saved := b.Save(again)
	if _, named := saved.Get("CustomName"); named {
		t.Error("the old name is still there")
	}
	if on, _ := saved.Bool("NoGravity"); on {
		t.Error("still weightless")
	}
}

func TestInvulnerableItems(t *testing.T) {
	b := newLab(t, nil)
	e := b.drop("stone", 1, 5, 64, 5)
	e.Extra = nbt.NewCompound().PutBool("Invulnerable", true)
	equal(t, "hit", b.Hurt(e, b.Damage(inLava), 50), false)
	b.Kill(e)
	equal(t, "killed", alive(e), false)
}

func TestDelayChangesDuringAMove(t *testing.T) {
	b := newLab(t, nil)
	e := b.DropItem(b.level, geom.Vec3{X: 5, Y: 80, Z: 5}, geom.Vec3{}, b.stack("stone", 1), 5)
	it := e.Logic.(*Item)
	it.act(&worker{s: b.Entities, room: b.rooms[0], space: b.rooms[0].space}, e, nil)
	it.SetDelay(40)
	b.settle(e)
	equal(t, "delay", it.Delay, 40)
}
