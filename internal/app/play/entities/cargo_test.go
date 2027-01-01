package entities

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// testHold is a row of slots.
type testHold struct {
	items   Items
	slots   []item.Stack
	rev     uint64
	retired bool
}

func (v *testHold) Len() int             { return len(v.slots) }
func (v *testHold) Rev() uint64          { return v.rev }
func (v *testHold) Get(i int) item.Stack { return v.slots[i] }
func (*testHold) Watch(func(int))        {}

func (v *testHold) Set(i int, st item.Stack) {
	if v.retired {
		return
	}
	v.slots[i] = st
	v.rev++
}

func (v *testHold) Put(i int, st item.Stack) item.Stack {
	have := v.slots[i]
	if v.retired || have.Count > 0 && have.Item != st.Item {
		return st
	}
	n := min(st.Count, v.items.StackSize(st)-have.Count)
	v.Set(i, st.WithCount(have.Count+n))
	return st.WithCount(st.Count - n)
}

func (v *testHold) Take(i int, n int32) item.Stack {
	have := v.slots[i]
	n = min(n, have.Count)
	v.Set(i, have.WithCount(have.Count-n))
	return have.WithCount(n)
}

func (v *testHold) Retire() (list []item.Stack) {
	for i, st := range v.slots {
		if v.Set(i, item.Stack{}); st.Count > 0 {
			list = append(list, st)
		}
	}
	v.retired = true
	return list
}

func (v *testHold) Abandon() { v.Retire() }

func (v *testHold) Read(l *nbt.List) {
	clear(v.slots)
	for c := range compounds(l) {
		if st, err := v.items.Decode(c); err == nil {
			v.Set(int(number(c, "Slot", 0)), st)
		}
	}
}

func (v *testHold) Write() *nbt.List {
	l := nbt.NewList(nbt.CompoundKind)
	for i, st := range v.slots {
		if st.Count > 0 {
			l.Append(v.items.Encode(st).Put("Slot", int8(i)))
		}
	}
	return l
}

type testStores struct {
	b     *lab
	shown []*entity.Entity
	loot  int
}

func (s *testStores) Hold(slots int) Hold {
	return &testHold{items: s.b.env.Items, slots: make([]item.Stack, slots)}
}

func (s *testStores) Fill(_ *tick.Level, _ *entity.Entity, _ key.Key, seed int64, _ *entity.Entity, into Hold) {
	s.loot++
	into.Set(int(seed), s.b.stack("emerald", 3))
}

func (s *testStores) Show(_ *Player, e *entity.Entity, _ Hold) bool {
	s.shown = append(s.shown, e)
	return true
}

func newCargoLab(t *testing.T) (*lab, *testStores) {
	s := &testStores{}
	s.b = newMeadow(t, func(e *Env) { e.Stores = s })
	return s.b, s
}

func TestVehiclesCarryThings(t *testing.T) {
	b, stores := newCargoLab(t)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	cart, boat := b.launch("chest_minecart", 0.5, 64.0625, 0.5), b.launch("oak_chest_boat", 3.5, 64, 3.5)
	equal(t, "opens the minecart", b.Interact(p, cart, Touch{}), true)
	equal(t, "gets into the boat", b.Interact(p, boat, Touch{}), true)
	equal(t, "rides", p.Vehicle, boat.ID)
	equal(t, "opens the boat with a key", b.OpenOwn(p), true)
	b.Dismount(p.Entity)
	equal(t, "opens it while sneaking", b.Interact(p, boat, Touch{Sneaks: true}), true)
	if !slices.Equal(stores.shown, []*entity.Entity{cart, boat, boat}) {
		t.Errorf("%d windows opened", len(stores.shown))
	}
	pig, _ := b.put("pig", 3.5, 64, 5.5)
	b.Mount(pig, boat)
	equal(t, "opens a full boat", b.Interact(p, boat, Touch{}), true)

	b.SetMode(p, Spectator)
	stores.shown = nil
	for _, e := range []*entity.Entity{cart, boat, pig} {
		equal(t, "the hand of a spectator moves", b.Interact(p, e, Touch{}), false)
	}
	if !slices.Equal(stores.shown, []*entity.Entity{cart, boat}) || p.Vehicle != 0 {
		t.Errorf("a spectator opens %d windows and rides %d", len(stores.shown), p.Vehicle)
	}

	v := b.Cargo(cart)
	v.Set(5, b.stack("stone", 64))
	b.pass(1)
	saved := b.Save(cart)
	b.exit(cart, entity.Unloaded)
	equal(t, "somebody still holds the slots", v.Put(5, b.stack("stone", 1)).Count, 1)
	again, err := b.Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(again, b.level); err != nil {
		t.Fatal(err)
	}
	equal(t, "stones after loading", b.Cargo(again).Get(5).Count, 64)
	if _, twice := again.Extra.List("Items"); twice {
		t.Error("the items are in memory twice")
	}
	b.exit(again, entity.Killed)
	items, _ := b.things()
	equal(t, "stones on the ground", items["minecraft:stone"], 64)
	equal(t, "fullness of a boat", func() int { n, _ := b.Fullness(boat); return n }(), 0)
}

func TestLootOfVehicles(t *testing.T) {
	b, stores := newCargoLab(t)
	load := func(uuid int32) *entity.Entity {
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:chest_minecart").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("UUID", []int32{1, 2, 3, uuid}).
			Put("LootTable", "minecraft:chests/abandoned_mineshaft").Put("LootTableSeed", int64(4)))
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := load(1)
	b.pass(3)
	c := b.Save(e)
	table, _ := c.String("LootTable")
	seed, _ := c.Int64("LootTableSeed")
	equal(t, "nobody has looked", [3]any{table, seed, stores.loot}, [3]any{"minecraft:chests/abandoned_mineshaft", int64(4), 0})
	p, client := b.join("Anna", 0.5, 64, 2.5)
	b.SetMode(p, Spectator)
	b.Interact(p, e, Touch{})
	refusal, _ := last[*out.SystemChat](client.got)
	if refusal == nil || !refusal.ActionBar || len(stores.shown) != 0 || stores.loot != 0 {
		t.Fatalf("a spectator reads %+v, sees %d windows and rolls the loot %d times", refusal, len(stores.shown), stores.loot)
	}
	why, _ := refusal.Text.Value.(*nbt.Compound).String("translate")
	equal(t, "a spectator reads", why, "container.spectatorCantOpen")
	var found []string
	b.env.Feats = func(by *entity.Entity, f feat.Feat) {
		found = append(found, fmt.Sprint(by == p.Entity, " ", f.Kind, " ", f.Name))
	}
	equal(t, "loot", b.Cargo(e).Get(4).Count, 3)
	b.Cargo(e)
	equal(t, "rolls", stores.loot, 1)
	if _, ok := b.Save(e).Get("LootTable"); ok {
		t.Error("the loot can be had again")
	}
	other := load(2)
	b.exit(other, entity.Killed)
	if items, _ := b.things(); items["minecraft:emerald"] != 3 {
		t.Errorf("a minecart that nobody has opened leaves %v", items)
	}
	equal(t, "found by nobody", len(found), 0)
	b.SetMode(p, Survival)
	b.Interact(p, load(3), Touch{})
	equal(t, "found", fmt.Sprint(found), "[true minecraft:player_generates_container_loot minecraft:chests/abandoned_mineshaft]")
}

// TestRewrittenCargo changes a minecart like a plugin does while somebody looks into it.
func TestRewrittenCargo(t *testing.T) {
	b, _ := newCargoLab(t)
	cart := b.launch("chest_minecart", 0.5, 64, 0.5)
	v := b.Cargo(cart)
	v.Set(1, b.stack("stone", 5))
	if err := b.Rewrite(cart, b.Save(cart).Put("FlippedRotation", int8(1))); err != nil {
		t.Fatal(err)
	}
	if b.Cargo(cart) != v || v.Get(1).Count != 5 {
		t.Errorf("another hold has %+v", b.Cargo(cart).Get(1))
	}
	c := b.Save(cart)
	c.Put("Items", nbt.NewList(nbt.CompoundKind, b.env.Items.Encode(b.stack("emerald", 2)).Put("Slot", int8(3))))
	if err := b.Rewrite(cart, c); err != nil {
		t.Fatal(err)
	}
	equal(t, "new content", [2]int32{v.Get(1).Count, v.Get(3).Count}, [2]int32{0, 2})
}

func TestPlayersStokeCarts(t *testing.T) {
	b, _ := newCargoLab(t)
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	p, _ := b.join("Anna", -0.5, 64, 0.5)
	cart := b.launch("furnace_minecart", 1.5, 64.0625, 0.5)
	b.hold(p, "coal", 3)
	equal(t, "uses the coal", b.Interact(p, cart, Touch{}), true)
	b.pass(20)
	equal(t, "coal", p.Inventory.Get(p.Held).Count, 2)
	if cart.Body.Pos.X < 3 || cart.Meta[b.Types.Slot("MinecartFurnace", "DATA_ID_FUEL")] != true {
		t.Errorf("the cart is at %v, it burns: %v", cart.Body.Pos, cart.Meta)
	}
}

// sparingBlasts remembers which carts spared the rails when they exploded.
type sparingBlasts struct{ list []bool }

func (x *sparingBlasts) Explode(_ *tick.Level, b Blast) {
	x.list = append(x.list, b.Source.Logic.(*Cart).SparesRails())
}

func TestOnlyLitCartsSpareRails(t *testing.T) {
	blasts := &sparingBlasts{}
	b := newMeadow(t, func(e *Env) { e.Blasts = blasts })
	lit := b.launch("tnt_minecart", 0.5, 64, 0.5)
	b.Entities.light(lit, lit.Logic.(*Cart), 3)
	b.pass(10)
	b.launch("tnt_minecart", 5.5, 72, 5.5)
	b.pass(60)
	equal(t, "a lit one and one that falls spare rails", fmt.Sprint(blasts.list), "[true false]")
}

func TestExplosiveCarts(t *testing.T) {
	blasts := &testBlasts{}
	b := newMeadow(t, func(e *Env) { e.Blasts = blasts })
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	b.blocks.Fill(0, 64, 0, 0, 64, 0, "activator_rail[shape=east_west,powered=true]")
	cart := b.launch("tnt_minecart", 0.5, 64.0625, 0.5)
	b.pass(2)
	if fuse := cart.Logic.(*Cart).bomb.fuse; fuse < 78 {
		t.Fatalf("the fuse is %d", fuse)
	}
	again, err := b.Load(b.Save(cart))
	if err != nil || again.Logic.(*Cart).bomb.fuse != cart.Logic.(*Cart).bomb.fuse {
		t.Errorf("the saved fuse is %+v, %v", again, err)
	}
	b.pass(85)
	equal(t, "explosions", len(blasts.list), 1)
	equal(t, "is gone", alive(cart), false)
	fast := b.launch("tnt_minecart", 10.5, 64.0625, 0.5)
	b.blocks.Fill(12, 64, 0, 12, 65, 0, "stone")
	b.SetVelocity(fast, geom.Vec3{X: 0.4})
	b.pass(10)
	equal(t, "explosions after a crash that stops it", len(blasts.list), 1)
	b.SetVelocity(fast, geom.Vec3{X: -0.4})
	b.blocks.Put(8, 64, 0, "rail[shape=south_east]")
	b.blocks.Fill(8, 64, 1, 8, 64, 5, "rail[shape=north_south]")
	b.blocks.Fill(7, 64, 0, 7, 65, 2, "stone")
	b.pass(20)
	equal(t, "explosions after it scrapes along a wall", len(blasts.list), 2)
	falls := b.launch("tnt_minecart", 5.5, 72, 5.5)
	b.pass(60)
	equal(t, "explosions after a fall", [2]any{len(blasts.list), alive(falls)}, [2]any{3, false})
	slow := b.launch("tnt_minecart", -5.5, 64, 5.5)
	p, _ := b.join("Anna", -5.5, 64, 3.5)
	for range 5 {
		p.swung = 100
		b.Attack(p, slow)
	}
	items, _ := b.things()
	equal(t, "breaks without a bang", [2]any{items["minecraft:tnt_minecart"], len(blasts.list)}, [2]any{int32(1), 3})
}

func TestBlastsOfCreativePlayersLightCarts(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Blasts = &testBlasts{} })
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	b.SetMode(p, Creative)
	for _, c := range []struct {
		how string
		lit bool
	}{{"minecraft:player_explosion", true}, {"minecraft:player_attack", false}} {
		cart := b.launch("tnt_minecart", 0.5, 64, 0.5)
		b.Hurt(cart, Source{Type: b.Damage(key.Key(c.how)).Type, By: p.Entity, Direct: p.Entity}, 5)
		equal(t, c.how+": it is there and burns", [2]bool{alive(cart), cart.Logic.(*Cart).bomb.fuse >= 0}, [2]bool{c.lit, c.lit})
		if alive(cart) {
			b.exit(cart, entity.Killed)
		}
	}
}

// TestNothingIsDoubled hands one vehicle around at random. Whatever happens, its items are in one place.
func TestNothingIsDoubled(t *testing.T) {
	b, _ := newCargoLab(t)
	b.addLevel("minecraft:the_nether", 1)
	r := rand.New(rand.NewPCG(1, 2))
	const all = 40
	cart := b.launch("chest_minecart", 0.5, 64, 0.5)
	b.Cargo(cart).Set(0, b.stack("emerald", all))
	holds := []Hold{b.Cargo(cart)}
	var taken int32
	for step := range 3000 {
		switch v := holds[r.IntN(len(holds))]; r.IntN(9) {
		case 0, 1:
			taken += v.Take(r.IntN(v.Len()), 1+r.Int32N(5)).Count
		case 2, 3:
			if taken > 0 {
				taken = taken - 1 + v.Put(r.IntN(v.Len()), b.stack("emerald", 1)).Count
			}
		case 4:
			c := b.Save(cart)
			l := b.Level(cart)
			b.exit(cart, entity.Unloaded)
			var err error
			if cart, err = b.Load(c); err != nil {
				t.Fatal(err)
			}
			if err = b.Enter(cart, l); err != nil {
				t.Fatal(err)
			}
		case 5:
			cart = b.Move(cart, Place{Level: b.rooms[r.IntN(2)].Level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		case 6:
			if err := b.Rewrite(cart, b.Save(cart).Put("Air", int16(step))); err != nil {
				t.Fatal(err)
			}
		case 7:
			if r.IntN(20) == 0 {
				l := b.Level(cart)
				b.exit(cart, entity.Killed)
				for _, e := range slices.Collect(l.Ents.(*entity.Index).All()) {
					if it, ok := e.Logic.(*Item); ok {
						taken += it.Stack.Count
						b.exit(e, entity.Discarded)
					}
				}
				cart = b.Launch(l, b.Types.ID("minecraft:chest_minecart"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 0)
			}
		}
		if v := b.Cargo(cart); !slices.Contains(holds, v) {
			holds = append(holds[max(0, len(holds)-3):], v)
		}
		sum := taken
		for _, st := range b.Cargo(cart).(*testHold).slots {
			sum += st.Count
		}
		if sum != all {
			t.Fatalf("after %d steps there are %d emeralds", step, sum)
		}
	}
}

func TestVehiclesGetNewLoot(t *testing.T) {
	stores := &testStores{}
	b := newMeadow(t, func(e *Env) {
		e.Stores = stores
		decided(func(set *Settings) { set.Refills = loot.Refills{On: true, Most: 1, Again: true} })(e)
	})
	stores.b = b
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:chest_minecart").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("LootTable", "minecraft:chests/abandoned_mineshaft"))
	if err != nil || b.Enter(e, b.level) != nil {
		t.Fatal(err)
	}
	for want := range 2 {
		b.Interact(p, e, Touch{})
		equal(t, "rolls", stores.loot, want+1)
		b.Cargo(e)
		time.Sleep(2 * time.Millisecond)
		if e, err = b.Load(b.Save(e)); err != nil { // what a restart does to it
			t.Fatal(err)
		}
		for _, old := range b.of("chest_minecart") {
			b.exit(old, entity.Unloaded)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
	}
	b.Interact(p, e, Touch{})
	equal(t, "rolls after the last refill", stores.loot, 2)
}

// Measured: another command starts with a count of 0, whatever is written with it, and the first of two minecarts is asked.
func TestMinecartsForgetTheCountOfOldCommands(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
			box := geom.AABB{Min: geom.Vec3{Y: 64}, Max: geom.Vec3{X: 1, Y: 65, Z: 1}}
			if _, ok := b.OrderIn(b.level, box); ok {
				t.Error("there is a command without a minecart")
			}
			counts := func(what string, want int32) {
				t.Helper()
				if n, ok := b.OrderIn(b.level, box); !ok || n != want {
					t.Errorf("%s: %d, %v, want %d", what, n, ok, want)
				}
			}
			b.load(t, "minecart", at)
			cart := b.load(t, "command_block_minecart", at, "Command", "seed", "SuccessCount", int32(7))
			counts("just loaded", 0)
			write := func(command string, n int32) {
				t.Helper()
				if err := b.Rewrite(cart, b.Save(cart).Put("Command", command).Put("SuccessCount", n)); err != nil {
					t.Fatal(err)
				}
			}
			write("seed", 5)
			counts("the same command", 5)
			write("list", 6)
			counts("another command", 0)
			write("list", 40)
			counts("the same again", 40)
			b.load(t, "command_block_minecart", at, "SuccessCount", int32(3))
			counts("with a second minecart", 40)
			b.remove(cart, entity.Discarded)
			counts("the second alone", 3)
		})
	}
}
