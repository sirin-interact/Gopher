package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestBabiesAreTempted(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	b.hold(p, "wheat", 9)
	_, m := b.put("cow", -4.5, 64, 0.5)
	m.Still = true // or it leads the calf away
	e, _ := b.put("cow", 0.5, 64, 0.5)
	b.SetGrowth(e, -9000)
	b.until("a calf comes to the food", 2000, func() bool { return flat(e, p.Entity) < 2.6 })
}

func TestPearlsStayOnThisSide(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-6, 64, 1, 6, 67, 1, "stone")
	b.blocks.Fill(-6, 64, -1, 6, 67, -1, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, yaw := range []float32{0, 180} {
		b.Look(p.Entity, geom.Rot{Yaw: yaw})
		b.hold(p, "ender_pearl", 1)
		equal(t, "throws", b.ThrowItem(p, false), true)
		b.until("the pearl lands", 40, func() bool { return len(b.of("ender_pearl")) == 0 })
		if z := p.Body.Pos.Z; z < 0 || z > 1 {
			t.Fatalf("a pearl took its thrower through the wall to %v", p.Body.Pos)
		}
		b.SetHealth(p.Entity, 20)
	}
}

// closing is a shop whose window is closed again before Open returns, or stays open.
type closing struct {
	s     *Entities
	stays bool
}

func (c *closing) Open(p *Player, e *entity.Entity, _ *container.Trader) bool {
	if !c.stays {
		c.s.EndTrade(p, e)
	}
	return true
}

func TestVillagersGetFree(t *testing.T) {
	shop, tables := &closing{}, &testLoot{}
	b := newMeadow(t, func(e *Env) { e.Shops, e.Loot = shop, tables })
	tables.b, shop.s = b, b.Entities
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	q, _ := b.join("Bela", 1.5, 64, 1.5)
	e, _ := b.put("villager", 0.5, 64, 0.5)
	b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
	b.Interact(p, e, Touch{})
	shop.stays = true
	equal(t, "trades after a window that closed at once", b.Interact(p, e, Touch{}), true)
	equal(t, "trades with two", b.Interact(q, e, Touch{}), false)
	b.Leave(p)
	equal(t, "trades after its customer has left", b.Interact(q, e, Touch{}), true)
}

func TestSavedVillagers(t *testing.T) {
	shop, tables, sky := &testShop{}, &testLoot{}, &testSky{day: 50000}
	b := newMeadow(t, func(e *Env) {
		e.Shops, e.Loot, e.Sky = shop, tables, sky
		e.Clock = func(*tick.Level) int64 { return sky.day }
	})
	tables.b = b
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	e, m := b.put("villager", 0.5, 64, 0.5)
	b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
	b.employ(e, "composter", geom.BlockPos{X: 1, Y: 64, Z: 0})
	b.stock(e, m.Nature.(*Villager), 1)
	m.Nature.(*Villager).stock.last = sky.day
	use := func(m *Mob) { o := m.Nature.(*Villager).Trader.Offers; o[0].Uses = o[0].MaxUses }
	for range restocksDaily {
		use(m)
		sky.day += restockPause
		b.works(e)
		equal(t, "uses after a refill", m.Nature.(*Villager).Trader.Offers[0].Uses, 0)
	}
	use(m)
	saved := b.Save(e)
	b.exit(e, entity.Unloaded)
	again, err := b.Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(again, b.level); err != nil {
		t.Fatal(err)
	}
	sky.day += restockPause
	b.works(again)
	x := again.Logic.(*Mob).Nature.(*Villager)
	equal(t, "sold out for the rest of the day", x.Trader.Offers[0].SoldOut(), true)
	b.setPlace(again, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, again.Body.Rot)
	equal(t, "opens", b.Interact(p, again, Touch{}), true)
	equal(t, "shows its levels", shop.trader.Villager, true)
}

// thief empties the inventory of a player whenever it is asked something.
type thief struct {
	Quiet
	p *Player
}

func (x *thief) steal() bool {
	for i := range allSlots {
		x.p.Inventory.Set(i, item.Stack{})
	}
	return true
}

func (x *thief) Launching(_, _ *entity.Entity) bool                { return x.steal() }
func (x *thief) Appearing(*entity.Entity, item.Stack) bool         { return x.steal() }
func (x *thief) Spawning(*entity.Entity, *tick.Level, Reason) bool { return x.steal() }
func (x *thief) Hurting(*entity.Entity, *Hit) bool                 { return x.steal() }

func TestNothingComesBackAfterAnEvent(t *testing.T) {
	x := &thief{}
	b := newMeadow(t, func(e *Env) { e.Listener, e.Spells = x, testSpells{} })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	x.p = p
	b.env.Loot = &testLoot{b: b}
	sheep, _ := b.put("sheep", 1.5, 64, 0.5)
	cow, _ := b.put("cow", 0.5, 64, 1.5)
	for _, c := range []struct {
		name string
		do   func()
	}{
		{"snowball", func() { b.ThrowItem(p, false) }},
		{"bow", func() {
			p.Inventory.Set(9, b.stack("arrow", 1))
			b.ShootBow(p, false, 30)
		}},
		{"shears", func() { b.Interact(p, sheep, Touch{}) }},
		{"cow_spawn_egg", func() { b.Interact(p, cow, Touch{}) }},
		{"iron_sword", func() { b.Attack(p, cow) }},
		{"stone", func() {
			p.Inventory.Set(inventorySlots[Chest], b.stack("iron_chestplate", 1))
			p.wear(b.Entities)
			b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 4)
		}},
	} {
		b.hold(p, c.name, 5)
		c.do()
		for i := range allSlots {
			if st := p.Inventory.Get(i); st != (item.Stack{}) {
				t.Errorf("%s: slot %d has %+v after somebody took everything", c.name, i, st)
			}
		}
	}
}

// host notes where the beings are going to be that want to appear.
type host struct {
	Quiet
	b    *lab
	seen []*tick.Level
}

func (x *host) Spawning(e *entity.Entity, _ *tick.Level, _ Reason) bool {
	x.seen = append(x.seen, x.b.Level(e))
	return true
}

func TestNewBeingsAreInAWorldWhenPluginsAreAsked(t *testing.T) {
	x := &host{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	x.b = b
	at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), at, Naturally)
	fresh := b.newMob(cow.Type, at)
	if ok, err := b.Introduce(fresh, b.level, Naturally); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if !slices.Equal(x.seen, []*tick.Level{b.level, b.level}) {
		t.Errorf("they are in %v", x.seen)
	}
}

func TestRewriteMobs(t *testing.T) {
	b := newMeadow(t, nil)
	e, _ := b.put("cow", 0.5, 64, 0.5)
	rider, _ := b.put("chicken", 0.5, 65, 0.5)
	equal(t, "mounts", b.Mount(rider, e), true)
	if err := b.Rewrite(e, b.Save(e).Put("Age", int32(-9000))); err != nil {
		t.Fatal(err)
	}
	m := e.Logic.(*Mob)
	equal(t, "baby", m.Baby(), true)
	equal(t, "size", e.Body.Size.Height, float32(0.7))
	b.pass(2)
	equal(t, "size later", e.Body.Size.Height, float32(0.7))
	riders := func() int { list, _ := b.Save(e).List("Passengers"); return list.Len() }
	equal(t, "saved riders", riders(), 1)
	b.exit(rider, entity.Killed)
	equal(t, "saved riders after its death", riders(), 0)
}

func TestBoatsDoNotGoThroughWalls(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-6, 64, 4, 6, 70, 5, "stone")
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	equal(t, "boards", b.Mount(p.Entity, boat), true)
	equal(t, "moves", b.Drive(p, geom.Vec3{X: 0.5, Y: 64, Z: 2.5}, geom.Rot{}, true), true)
	equal(t, "gets through a wall", b.Drive(p, geom.Vec3{X: 0.5, Y: 64, Z: 7.5}, geom.Rot{}, true), false)
	equal(t, "moves on", b.Drive(p, geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, geom.Rot{}, true), true)
	equal(t, "goes nowhere", b.Drive(p, geom.Vec3{X: math.NaN(), Y: 64, Z: 1.5}, geom.Rot{}, true), false)
}

func TestActivatorRailsThrowOff(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Put(0, 64, 0, "activator_rail[powered=true,shape=east_west]")
	e := b.launch("minecart", 0.5, 64.0625, 0.5)
	rider, _ := b.put("pig", 0.5, 64, 0.5)
	equal(t, "mounts", b.Mount(rider, e), true)
	b.pass(2)
	equal(t, "vehicle", rider.Vehicle, 0)
}

func TestRidesDoNotPileUp(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	for range 50 {
		b.Mount(p.Entity, boat)
		b.Dismount(p.Entity)
	}
	b.Mount(p.Entity, boat)
	b.pass(1)
	equal(t, "vehicles to look after", len(b.rooms[0].ridden), 1)
}

func TestCarriersStay(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", -100.5, 64, 0.5)
	for _, name := range []string{"dirt", "air"} {
		e, m := b.put("enderman", 100.5, 64, 0.5)
		m.Nature.(*Enderman).Carries = b.state(name)
		b.pass(watchEvery)
		equal(t, "stays with "+name, alive(e), name == "dirt")
	}
}

func TestBrokenArrows(t *testing.T) {
	b := newMeadow(t, nil)
	for _, damage := range []float64{math.Inf(1), math.Inf(-1), math.NaN(), 1e300} {
		e, _ := b.put("cow", 0.5, 64, 0.5)
		c := nbt.NewCompound().Put("id", "minecraft:arrow").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5})).Put("damage", damage).PutBool("crit", true)
		arrow, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(arrow, b.level); err != nil {
			t.Fatal(err)
		}
		b.pierce(b.rooms[0], arrow, arrow.Logic.(*Projectile), e, impact{ends: true})
		b.pass(3)
	}
}

// TestSearchesTakeTurns has a horde look for ways to somebody they cannot reach.
func TestSearchesTakeTurns(t *testing.T) {
	b := newMeadow(t, nil)
	b.rules.off["minecraft:spawn_mobs"] = true // or they call more and more others
	b.blocks.Fill(8, 64, 8, 8, 73, 8, "stone")
	p, _ := b.join("Anna", 8.5, 74, 8.5)
	b.horde(320, geom.Vec3{X: 8, Y: 64, Z: 8})
	for _, e := range b.of("zombie") {
		b.aimAt(e.Logic.(*Mob), p.Entity)
	}
	nowhere, looked := geom.Vec3{Y: -1}, map[entity.ID]bool{}
	b.until("everybody had a turn", 1000, func() bool {
		for _, e := range b.of("zombie") {
			m := &e.Logic.(*Mob).mind
			looked[e.ID], m.goal = looked[e.ID] || m.goal != nowhere && m.goal != (geom.Vec3{}), nowhere
		}
		parts := 0 // a full chunk counts once for each 32 beings
		for p := range b.rooms[0].ents.Chunks() {
			parts += partsOf(len(b.rooms[0].ents.InChunk(p)))
		}
		if f := b.workers[0].paths; f != nil && f.Looked > parts*chunkPlaces*3/2 {
			t.Fatalf("%d places in one tick for %d parts of chunks", f.Looked, parts)
		}
		for id, had := range looked {
			if !had && b.level.Ents.ByID(id) != nil { // the crowd kills some
				return false
			}
		}
		return true
	})
}

func TestFrightInterruptsAStroll(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 2.5, 64, 0.5)
	const panicking, strolling = 1 << 1, 1 << 6
	for range 10 {
		e, m := b.put("cow", 0.5, 64, 4.5)
		b.until("the cow strolls", 4000, func() bool { return m.mind.goals&strolling != 0 })
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.until("the cow panics", fright, func() bool { return m.mind.goals&panicking != 0 })
		equal(t, "knows where to run", m.mind.at < len(m.mind.way), true)
		b.exit(e, entity.Discarded)
	}
}

func TestTheDeadDoNothing(t *testing.T) {
	blasts := &testBlasts{}
	b := newMeadow(t, func(e *Env) { e.Blasts = blasts })
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	e, m := b.put("creeper", 0.5, 64, 0.5)
	b.pass(1)
	m.deeds = append(m.deeds, deed{do: strikes, other: p.ID}, deed{do: explodes})
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
	b.carryOut(b.level, e.ID)
	equal(t, "explosions", len(blasts.list), 0)
	equal(t, "health", p.Health, float32(20))
	b.pass(deathLasts)
	equal(t, "gone", alive(e), false)
	one, _ := b.put("cow", 0.5, 64, 0.5)
	two, _ := b.put("cow", 1.5, 64, 0.5)
	b.Breed(one)
	b.Breed(two)
	b.Kill(two)
	givesBirth(b.Entities, one, one.Logic.(*Mob), &deed{other: two.ID})
	equal(t, "cows after one parent has died", len(b.of("cow")), 2)
}

func TestPlayersOnlyHitWhatCanBeHit(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	dropped := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("stone", 1), 100)
	orb := b.newOrb(geom.Vec3{X: 0.5, Y: 64, Z: 4}, 5)
	b.enter(orb, b.level)
	arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 1.5, Y: 65, Z: 1.5}, Way: geom.Vec3{Y: 1}, Force: 1})
	for _, e := range []*entity.Entity{dropped, orb, arrow} {
		for range 30 {
			equal(t, "hits", b.Attack(p, e), false)
		}
		equal(t, "is still there", alive(e), true)
	}
}

func TestIgnitersAreUsedUp(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	e, m := b.put("creeper", 0.5, 64, 0.5)
	b.hold(p, "flint_and_steel", 3)
	equal(t, "lights", b.Interact(p, e, Touch{}), true)
	equal(t, "lit", m.Nature.(*Creeper).Lit, true)
	equal(t, "left", p.Inventory.Get(p.Held).Count+b.used(), 2)
}

func TestEndermenHurryWhateverElseSlowsThem(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	_, m := b.put("enderman", 0.5, 64, 0.5)
	m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -0.01}, false)
	slow := m.Value(b.known.speed)
	b.aimAt(m, p.Entity)
	b.pass(2)
	near(t, "speed", m.Value(b.known.speed), slow+hurried.Amount)
	m.mind.target, m.mind.hunts = 0, 0
	b.pass(2)
	near(t, "speed later", m.Value(b.known.speed), slow)
}

func TestOffersKeepWhatNobodyKnows(t *testing.T) {
	shop := &testShop{}
	b := newMeadow(t, func(e *Env) { e.Shops = shop })
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	offer := func(sells string) *nbt.Compound {
		return nbt.NewCompound().Put("buy", nbt.NewCompound().Put("id", "minecraft:wheat").Put("count", int32(20))).
			Put("sell", nbt.NewCompound().Put("id", sells).Put("count", int32(1))).Put("uses", int32(3)).Put("maxUses", int32(16)).PutBool("rewardExp", false).
			Put("xp", int32(2)).Put("priceMultiplier", float32(0.05)).Put("specialPrice", int32(0)).Put("demand", int32(1)).PutBool("Paper.IgnoreDiscounts", true)
	}
	offers := nbt.NewCompound().Put("Recipes", nbt.NewList(nbt.CompoundKind, offer("minecraft:emerald"), offer("other:thing"),
		offer("minecraft:emerald").Put("buyB", nbt.NewCompound().Put("id", "other:price").Put("count", int32(1)))))
	saved := nbt.NewCompound().Put("id", "minecraft:villager").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("Offers", offers)
	e, err := b.Load(saved.Clone())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	if again := first(b.Save(e).Compound("Offers")); !nbt.Equal(again, offers) {
		t.Errorf("saved %s, want %s", nbt.Format(again), nbt.Format(offers))
	}
	equal(t, "opens", b.Interact(p, e, Touch{}), true)
	equal(t, "offers without an unknown item", len(shop.trader.Offers), 1)
	shop.trader.Traded(&shop.trader.Offers[0], shop.trader.Offers[0].Rewards())
	if _, points := b.things(); points != 0 {
		t.Errorf("%d points for a trade without a reward", points)
	}
	b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
	if _, ok := b.Save(e).Get("Offers"); ok {
		t.Error("a villager with a new job is saved with the offers of the old one")
	}
}

func TestTridentsBelongToSomebody(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	flights := newFlights()
	for _, c := range []struct {
		flight string
		owner  entity.UUID
		takes  bool
	}{{"ThrownTrident", entity.UUID{1}, false}, {"ThrownTrident", p.UUID, true}, {"ThrownTrident", entity.UUID{}, true}, {"Arrow", entity.UUID{1}, true}} {
		e := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1, Pickup: Anybody})
		x := e.Logic.(*Projectile)
		x.flight, x.Owner = flights[c.flight], c.owner
		b.pass(arrowShake + 5)
		equal(t, c.flight+" is taken", !alive(e), c.takes)
	}
}

func TestRidersOfPlayersAreSaved(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	bird, _ := b.put("chicken", 0.5, 64, 0.5)
	equal(t, "mounts", b.Mount(bird, p.Entity), true)
	at := entity.ChunkAt(p.Body.Pos)
	equal(t, "saved", len(b.SaveChunk(b.level, at)), 1)
	b.UnloadChunk(b.level, at)
	equal(t, "gone", alive(bird), false)
	equal(t, "riders", len(p.Riders), 0)
	equal(t, "the player stays", alive(p.Entity), true)
}

func TestJumpsFromFarAbove(t *testing.T) {
	r, _ := newRealLab(t, 4)
	r.place(-64, 60, -64, 63, 63, 63, "stone")
	e, m := r.put("enderman", 0.5, highest, 0.5)
	equal(t, "finds the ground", r.evades(e, m), true)
	equal(t, "height", e.Body.Pos.Y, 64)
}

func TestLockedBabies(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	for _, locked := range []bool{true, false} {
		c := nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("Age", int32(-2)).PutBool("AgeLocked", locked)
		e, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		b.hold(p, "wheat", 1)
		equal(t, "eats", b.Interact(p, e, Touch{}), !locked)
		b.pass(5)
		equal(t, "is still a baby", e.Logic.(*Mob).Baby(), locked)
	}
}

// TestNothingIsLost saves a loaded entity of every type again.
func TestNothingIsLost(t *testing.T) { newMeadow(t, nil).loseNothing() }

func (b *lab) loseNothing() {
	stack := func(id string) *nbt.Compound { return nbt.NewCompound().Put("id", id).Put("count", int32(1)) }
	for i := range b.data.Entities {
		info, kind := &b.data.Entities[i], registry.ID(i)
		if kind == b.known.player {
			continue
		}
		c := nbt.NewCompound().Put("id", string(info.Key)).Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 74, Z: 2.5})).Put("Motion", doubles(geom.Vec3{X: 0.5, Y: 0.1})).
			Put("Rotation", nbt.NewList(nbt.Float, float32(33), float32(-12))).Put("UUID", []int32{1, 2, 3, int32(i)}).PutBool("OnGround", false).
			Put("Air", int16(300)).Put("Fire", int16(-1)).Put("fall_distance", 0.0).PutBool("Invulnerable", false).Put("Tags", nbt.NewList(nbt.String, "one", "two")).
			Put("CustomName", "Bob").PutBool("CustomNameVisible", true).PutBool("Silent", true).PutBool("NoGravity", true).PutBool("Glowing", true).
			Put("Item", stack("minecraft:stone")).Put("item", stack("minecraft:arrow")).Put("weapon", stack("minecraft:bow")).
			Put("Items", nbt.NewList(nbt.CompoundKind, stack("minecraft:stone").Put("Slot", int8(3)), stack("other:thing").Put("Slot", int8(4)))).
			Put("Owner", []int32{9, 8, 7, 6}).Put("Color", int8(3)).Put("Variant", int32(2)).Put("variant", "minecraft:cold").PutBool("Tame", true).
			Put("Paper.Origin", doubles(geom.Vec3{X: 1})).Put("BukkitValues", nbt.NewCompound().Put("some:plugin", "x")).
			Put("NextThing", nbt.NewCompound().Put("deep", nbt.NewList(nbt.Int, int32(1))))
		if info.Is("LivingEntity") {
			c.Put("Health", float32(1)).Put("HurtTime", int16(0)).Put("DeathTime", int16(0)).Put("AbsorptionAmount", float32(0)).Put("Brain", nbt.NewCompound().Put("memories", nbt.NewCompound())).
				Put("active_effects", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "other:effect").Put("duration", int32(4)))).
				Put("equipment", nbt.NewCompound().Put("saddle", stack("minecraft:stone")).Put("head", stack("other:hat"))).
				Put("attributes", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:follow_range").Put("base", 12.5).Put("modifiers", nbt.NewList(nbt.CompoundKind,
					nbt.NewCompound().Put("id", "some:mod").Put("amount", 0.5).Put("operation", "add_value"))), nbt.NewCompound().Put("id", "other:attribute").Put("base", 4.0)))
		}
		if info.Is("Mob") {
			c.PutBool("PersistenceRequired", true).PutBool("LeftHanded", true).PutBool("NoAI", true)
		}
		if info.Is("AgeableMob") {
			c.Put("Age", int32(-300)).Put("ForcedAge", int32(4)).Put("InLove", int32(0)).PutBool("AgeLocked", true)
		}
		e, err := b.Load(c.Clone())
		if err != nil {
			b.t.Errorf("%s: %v", info.Key, err)
			continue
		}
		if err := b.Enter(e, b.level); err != nil {
			b.t.Fatal(err)
		}
		if h, ok := e.Logic.(*Hanging); ok {
			h.wait = looksEvery // there is no wall
		}
		still := e.Body
		b.pass(3)
		if !alive(e) {
			b.t.Errorf("%s is gone: %v", info.Key, e.Removed)
			continue
		}
		moves := b.kinds[i] != nil || b.flights[i] != nil || info.Is("VehicleEntity") || kind == b.known.item || kind == b.known.orb || info.Class == eyeClass || info.Class == "Mannequin"
		if !moves && e.Body != still {
			b.t.Errorf("%s has moved to %+v", info.Key, e.Body)
		}
		own := b.kinds[i]
		cube, airs := info.Class == "Slime" || own != nil && own.cube != nil, own != nil && own.airs != nil
		again := b.Save(e)
		for k, want := range c.All() {
			if (moves || info.Is("BlockAttachedEntity")) && slices.Contains([]string{"Pos", "Motion", "Rotation", "fall_distance"}, k) || k == "attributes" && cube || k == "Air" && airs || k == "Fire" && b.flights[i] != nil && b.flights[i].burns || k == "Age" && (b.locks[i] == entity.NoSlot || info.Class == "CamelHusk") ||
				info.Class == "SnowGolem" && (k == "Health" || k == "DeathTime") { // it melts here
				continue
			}
			if got, ok := again.Get(k); !ok || !nbt.Equal(got, want) {
				b.t.Errorf("%s: %s is %s, want %s", info.Key, k, nbt.Format(got), nbt.Format(want))
			}
		}
		b.exit(e, entity.Discarded)
	}
}
