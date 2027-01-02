package entities

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Natures that exist only here, so that these tests do not depend on a mob.

type testDog struct{ Tame }

func (x *testDog) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) { x.Tame.load(c) }
func (x *testDog) save(_ *Entities, c *nbt.Compound)                   { x.Tame.save(c) }
func (x *testDog) show(s *Entities, e *entity.Entity)                  { x.Tame.show(s, e) }

type testPony struct {
	ridden
	held []item.Stack
}

func (*testPony) load(*Entities, *entity.Entity, *nbt.Compound)     {}
func (*testPony) save(*Entities, *nbt.Compound)                     {}
func (*testPony) show(*Entities, *entity.Entity)                    {}
func (*testPony) rereads(*Entities, nature)                         {}
func (x *testPony) contents(*Entities, *entity.Entity) []item.Stack { return x.held }
func (x *testPony) empty()                                          { x.held = nil }

type testTrader struct{ Villager }

func (*testTrader) show(*Entities, *entity.Entity) {}

func (b *lab) teach(name string, k *species) { b.kinds[b.Types.ID(key.MC(name))] = k }

// mindless makes a type one that nobody models.
func (b *lab) mindless(name string) { b.teach(name, nil) }

func testFish() *species {
	return &species{goals: []goal{panics(0, 1.25), stroll(4, 1)}, costs: path.Wet, voice: "cod", hooks: hooks{roams: swims, cruise: 0.1, airs: dries}}
}

func testBird() *species {
	k := animal("parrot", 1.25, 1.2, 1.1, "minecraft:parrot_food")
	k.roams, k.cruise, k.flutters, k.costs = flies, 1, true, path.Airy
	return k
}

func testHorse() *species {
	k := animal("horse", 1.2, 1.25, 1, "")
	k.nature = func() nature { return &testPony{} }
	k.rides = &riding{
		holds: func(_ *Entities, _ *Player, _ *entity.Entity, m *Mob) bool { return m.Gear[Saddle].Count > 0 },
		pace:  func(s *Entities, _ *entity.Entity, m *Mob) float64 { return m.Value(s.known.speed)*3.3 + 0.1 },
		leaps: func(s *Entities, _ *entity.Entity, m *Mob, x *ridden, share float64) {
			x.rise = leapHeight(m.Value(s.known.jumpStrength)*share, m.Value(s.known.gravity))
		},
	}
	return k
}

func TestSwimmersStayInTheWater(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.teach("cod", testFish())
		b.blocks.Fill(-20, 50, -20, 20, 63, 20, "water")
		b.blocks.Fill(-20, 49, -20, 20, 49, 20, "stone")
		b.join("Anna", 0.5, 70, 0.5)
		e, m := b.put("cod", 0.5, 58, 0.5)
		way := 0.0
		for range 1200 {
			was := e.Body.Pos
			b.pass(1)
			way += math.Sqrt(between(was, e.Body.Pos))
			if m.fluids.Water <= 0 {
				t.Fatalf("%s: out of the water at %v", v, e.Body.Pos)
			}
		}
		if way < 10 || m.Dead() {
			t.Errorf("%s: swam %.1f blocks, dead: %v", v, way, m.Dead())
		}
		e, m = b.put("cod", 30.5, 64, 0.5)
		b.until("it is dead on land", 600, m.Dead)
	}
}

func TestFliersGetOverWalls(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := testBird()
	b.teach("parrot", k)
	k.food = b.data.Tags[itemTypes][k.diet]
	b.blocks.Fill(4, 64, -4, 4, 70, 4, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "wheat_seeds", 1)
	e, _ := b.put("parrot", 8.5, 64, 3.5)
	b.until("it is with the player", 300, func() bool { return flat(e, p.Entity) < 3 })
}

func TestGhostsPassWalls(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := monster("vex", []goal{strikesBack(1, false)}, []goal{fights(3, 1, nil), stroll(7, 1)})
	k.roams, k.cruise = passes, 0.4
	b.teach("vex", k)
	b.blocks.Fill(4, 64, -20, 12, 80, 20, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("vex", 10.5, 66, 0.5)
	was := m.Health
	b.pass(60)
	equal(t, "health in a wall", m.Health, was)
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.until("the player is hurt", 300, func() bool { return p.Health < 20 })
}

func TestPets(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		k := animal("wolf", 1.5, 1, 1, "")
		k.goals = []goal{staysAfloat(0), sits(1), fights(3, 1, nil), follows(4, 1, 2, 10), stroll(6, 1)}
		k.hunts, k.spares = []goal{guards(1), assists(1), strikesBack(2, false)}, sparesOwn
		k.nature = func() nature { return &testDog{} }
		k.uses = func(s *Entities, c *click) (bool, bool) { return true, s.tame(c, 1) }
		b.teach("wolf", k)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("wolf", 2.5, 64, 0.5)
		b.hold(p, "bone", 3)
		var heard []*entity.Entity
		b.env.Feats = func(by *entity.Entity, f feat.Feat) {
			if by == p.Entity && f.Kind == "minecraft:tame_animal" {
				heard = append(heard, f.Entity)
			}
		}
		equal(t, "tamed", b.Interact(p, e, Touch{}), true)
		equal(t, "heard of it", slices.Equal(heard, []*entity.Entity{e}), true)
		equal(t, "bones", p.Inventory.Get(p.Held).Count, int32(2))
		owner, _ := b.Save(e).Get("Owner")
		id, _ := entity.ReadUUID(owner)
		equal(t, "saved owner", id, p.UUID)

		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 30.5, Y: 64, Z: 0.5}})
		p.Body.OnGround, p.Next.OnGround = true, true
		b.until("it is with its owner", 200, func() bool { return flat(e, p.Entity) < 6 })
		cow, c := b.put("cow", 32.5, 64, 0.5)
		b.Hurt(cow, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 1)
		c.byPlayer, c.slayer = false, entity.UUID{} // from here on only the dog hurts it
		b.until("the cow is dead", 400, c.Dead)
		equal(t, "a pet that is no wolf earns its owner something", c.slayer != entity.UUID{}, false)

		m.Nature.(*testDog).Sits = true
		b.pass(10)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		at := e.Body.Pos
		b.pass(100)
		near(t, "way while it sits", math.Sqrt(between(at, e.Body.Pos)), 0)
	}
}

func TestMounts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := testHorse()
	b.teach("horse", k)
	k.rides.seats = 2
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Ben", 0.5, 64, 0.5)
	e, m := b.put("horse", 0.5, 64, 0.5)
	for _, x := range []*Player{p, q} {
		equal(t, "mounts", b.Mount(x.Entity, e), true)
	}
	goes := func(p *Player, x, y, z float64) bool {
		return b.Drive(p, geom.Vec3{X: e.Body.Pos.X + x, Y: e.Body.Pos.Y + y, Z: e.Body.Pos.Z + z}, geom.Rot{}, true)
	}
	equal(t, "without a saddle", goes(p, 0.1, 0, 0), false)
	m.Gear[Saddle] = b.stack("saddle", 1)
	equal(t, "the second rider", goes(q, 0.1, 0, 0), false)
	for range 60 {
		b.pass(1)
		equal(t, "an honest move", goes(p, 0.3, 0, 0), true)
	}
	b.pass(1)
	burst := 0
	for range 100 {
		if goes(p, 1, 0, 0) {
			burst++
		}
	}
	if burst > 10 {
		t.Errorf("%d blocks in one tick", burst)
	}
	b.pass(10)
	for _, way := range [][3]float64{{0, 9, 0}, {0, -3, 0}, {50, 0, 0}, {math.NaN(), 0, 0}, {0, math.NaN(), 0}, {math.Inf(1), 0, 0}} {
		equal(t, "a wrong move", goes(p, way[0], way[1], way[2]), false)
	}
	floor := e.Body.Pos.Y
	for range 100 {
		b.pass(1)
		goes(p, 0, 0.09, 0) // it lies about the ground
	}
	if high := e.Body.Pos.Y - floor; high > 4 {
		t.Errorf("it flew %.1f blocks high", high)
	}
	b.until("it is back on the ground", 100, func() bool { return e.Body.OnGround })
	equal(t, "leaps", b.Leap(p, 1000), true)
	floor = e.Body.Pos.Y
	for v := m.Value(b.known.jumpStrength); v > 0; v = (v - 0.08) * 0.98 {
		b.pass(1)
		equal(t, "a move of the leap", goes(p, 0, v, 0), true)
	}
	near(t, "height of the leap", e.Body.Pos.Y-floor, leapHeight(m.Value(b.known.jumpStrength), 0.08))
}

func TestLavaHurtsWhatSomebodyRides(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := testHorse()
	acts := 0
	k.act = func(*thought) { acts++ }
	b.teach("horse", k)
	b.blocks.Fill(2, 64, -2, 20, 64, 2, "lava")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("horse", 0.5, 64, 0.5)
	m.Gear[Saddle] = b.stack("saddle", 1)
	b.Mount(p.Entity, e)
	for range 20 {
		b.pass(1)
		b.Drive(p, geom.Vec3{X: e.Body.Pos.X + 0.2, Y: 64, Z: 0.5}, geom.Rot{}, true)
	}
	equal(t, "burns", m.Fire > 0 && m.Health < float32(m.Value(b.known.maxHealth)), true)
	equal(t, "ticks in which it acted", acts, 20)
}

func TestWalkersOnLava(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		k := testHorse()
		k.voice, k.diet, k.skims, k.costs[path.Lava], k.moves = "strider", "minecraft:strider_food", true, 0, striderMoves
		b.teach("strider", k)
		k.food = b.data.Tags[itemTypes][k.diet]
		b.blocks.Fill(3, 61, -20, 16, 63, 20, "lava")
		b.blocks.Put(9, 63, 0, "stone")
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("strider", 18.5, 64, 0.5)
		m.Gear[Saddle] = b.stack("saddle", 1)
		b.hold(p, "warped_fungus", 1)
		k.goals = []goal{tempted(3, 1.4)}
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 9.5, Y: 64, Z: 0.5}})
		b.until("it is on the lava", 400, func() bool { return e.Body.Pos.X < 13 })
		if y := e.Body.Pos.Y; y < 63.4 || m.Dead() {
			t.Errorf("%s: at a height of %.2f, dead: %v", v, y, m.Dead())
		}
		equal(t, "mounted", b.Mount(p.Entity, e), true)
		for range 100 {
			b.pass(1)
			equal(t, "a move on lava", b.Drive(p, geom.Vec3{X: e.Body.Pos.X, Y: e.Body.Pos.Y, Z: e.Body.Pos.Z + 0.1}, geom.Rot{}, true), true)
		}
	}
}

func TestFlyingMounts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := testHorse()
	k.roams, k.cruise, k.rides.flies = flies, 1, true
	k.rides.pace = func(*Entities, *entity.Entity, *Mob) float64 { return 0.2 }
	b.teach("happy_ghast", k)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("happy_ghast", 0.5, 70, 0.5)
	m.Gear[Saddle] = b.stack("saddle", 1)
	b.Mount(p.Entity, e)
	for range 40 {
		b.pass(1)
		for range 10 {
			b.Drive(p, geom.Vec3{X: 0.5, Y: e.Body.Pos.Y + 0.19, Z: 0.5}, geom.Rot{}, false)
		}
	}
	if up := e.Body.Pos.Y - 70; up < 6 || up > 0.2*(40+spareTicks) {
		t.Errorf("%.1f blocks up in 40 ticks", up)
	}
}

func TestTurning(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("zombie", 5.5, 64, 0.5)
		b.SetGrowth(e, forever)
		m.Gear[MainHand] = b.stack("iron_sword", 1)
		e.Replace(b.known.customName, &text.Text{Value: "Bob"})
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 5)
		boat := b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, 0)
		rider, _ := b.put("chicken", 5.5, 64, 0.5)
		b.Seat(e, boat)
		b.Seat(rider, e)
		edit(e, func(x *entity.Body) { x.Rot.Yaw, x.HeadYaw = 77, 66 })
		to := b.turnInto(e, m, b.Types.ID("minecraft:drowned"), Drowned)
		x := to.Logic.(*Mob)
		name, _ := to.Meta[b.known.customName].(*text.Text)
		equal(t, "the old one lives", alive(e), false)
		equal(t, "baby", x.Baby(), true)
		equal(t, "sword", x.Gear[MainHand], b.stack("iron_sword", 1))
		equal(t, "health", x.Health, float32(20))
		equal(t, "name", name.Value, any("Bob"))
		equal(t, "vehicle", to.Vehicle, boat.ID)
		equal(t, "riders", slices.Equal(to.Riders, []entity.ID{rider.ID}) && rider.Vehicle == to.ID, true)
		equal(t, "turned to", [2]float32{to.Body.Rot.Yaw, to.Body.HeadYaw}, [2]float32{77, 66})
	}
}

// TestBucketsAreNoEggs clicks with buckets on a block and on somebody of the same type.
func TestBucketsAreNoEggs(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for i := range b.data.Items {
			x := &b.data.Items[i]
			if x.Entity == registry.None || !strings.HasSuffix(string(x.Key), "_bucket") {
				continue
			}
			full := item.Stack{Item: registry.ID(i), Count: 1}
			p.Inventory.Set(p.Held, full)
			equal(t, "hatches on a block", b.UseOn(p, false, geom.BlockPos{X: 2, Y: 63}, geom.Up, [3]float32{}), false)
			e := b.Spawn(b.level, x.Entity, geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, Summoned)
			b.Interact(p, e, Touch{})
			equal(t, string(x.Key)+": beings", len(b.of(strings.TrimPrefix(string(b.data.Entities[x.Entity].Key), "minecraft:"))), 1)
			equal(t, string(x.Key)+" stays", p.Inventory.Get(p.Held), full)
			b.exit(e, entity.Discarded)
		}
	}
}

func TestWhatBeingsCarryDropsOnce(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := testHorse()
	k.nature = func() nature {
		return &testPony{held: []item.Stack{b.stack("diamond", 7), b.stack("dirt", 64)}}
	}
	b.teach("donkey", k)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	for _, growth := range []int32{0, -100} {
		e, _ := b.put("donkey", 1.5, 64, 0.5)
		b.SetGrowth(e, growth)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
		b.pass(30)
	}
	e, m := b.put("donkey", 1.5, 64, 0.5)
	b.turnInto(e, m, b.Types.ID("minecraft:zombie"), Turned)
	items, _ := b.things()
	equal(t, "diamonds", items["minecraft:diamond"], int32(21))
	equal(t, "dirt", items["minecraft:dirt"], int32(192))
}

func TestBabiesDropWhatTheyFound(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.teach("fox", animal("fox", 1, 1, 1, ""))
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("fox", 1.5, 64, 0.5)
	b.SetGrowth(e, -childhood)
	b.equip(e, m, MainHand, b.stack("diamond", 1))
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
	items, points := b.things()
	equal(t, "things", len(items), 1)
	equal(t, "diamonds", items["minecraft:diamond"], int32(1))
	equal(t, "experience", points+p.XP.Total, int32(0))
}

// TestHeadsGoUpAndDown knows how far the usual heads go, and who looks straight up and down.
func TestHeadsGoUpAndDown(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for _, c := range []struct {
		name  string
		most  float32
		level []float32 // the ticks after it
	}{
		{"fox", 40, []float32{0}}, {"warden", 40, []float32{0}}, {"guardian", 90, []float32{0}},
		{"dolphin", 90, []float32{50, 10, 0}}, {"nautilus", 90, []float32{50, 10, 0}}, {"axolotl", 90, []float32{50, 10, 0}}, {"bee", 90, []float32{70, 50, 30, 10, 0}},
	} {
		e, m := b.put(c.name, 0.5, 64, 0.5)
		x := &thought{w: &b.workers[0], e: e, m: m, b: &e.Next}
		e.Next = e.Body
		for _, up := range []float64{100, -100, 100} {
			x.lookAt(geom.Vec3{X: 0.5, Y: 64 + up, Z: 0.5}, headTurn)
			x.turnHead()
			equal(t, "degrees down of a "+c.name, e.Next.Rot.Pitch, float32(math.Copysign(float64(c.most), -up)))
		}
		m.mind.looking = 0
		for _, want := range c.level {
			x.turnHead()
			equal(t, "degrees down of a "+c.name+" that looks at nothing", e.Next.Rot.Pitch, -want)
		}
	}
}

func TestLooksAfterLoading(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := testFish()
	k.scale, k.eludes = func(*Mob) float32 { return 0.5 }, true
	b.teach("pufferfish", k)
	e, m := b.put("pufferfish", 0.5, 64, 0.5)
	b.resize(e, m)
	again, err := b.Load(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "size", again.Body.Size, e.Body.Size)
	equal(t, "pushes", pushes(again), false)
}

func TestNewGearReplacesOld(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 30.5, 64, 0.5)
	falls := func(came bool) int32 {
		e, m := b.put("zombie", 0.5, 64, 0.5)
		if came {
			m.Gear[MainHand] = b.stack("golden_sword", 1)
			e.Extra.Put("drop_chances", nbt.NewCompound().Put(gearNames[MainHand], float32(0)))
		} else {
			b.equip(e, m, MainHand, b.stack("golden_sword", 1))
		}
		b.equip(e, m, MainHand, b.stack("diamond", 1))
		b.exit(e, entity.Discarded)
		items, _ := b.things()
		return items["minecraft:golden_sword"]
	}
	equal(t, "swords that came with it", falls(true), int32(0))
	equal(t, "swords that it found", falls(false), int32(1))
}

// TestUsedUpGear kills zombies in boots that bear only a few points. Since 26.4 those that are used up do not fall.
func TestUsedUpGear(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		boots, late := b.stack("iron_boots", 1), b.has("minecraft:frostbite")
		for _, most := range []int32{4, 5} {
			b.env.Items = testItems{data: b.data, used: new(int32), most: most}
			fell := map[int32]int{}
			for range 60 {
				e, m := b.put("zombie", 0.5, 64, 0.5)
				m.Gear[Feet] = boots
				e.Extra.Put("drop_chances", nbt.NewCompound().Put(gearNames[Feet], float32(1)))
				b.hits(p, e, 100)
				equal(t, "boots that it still wears", m.Gear[Feet].Count, int32(0))
			}
			for e := range b.rooms[0].ents.All() {
				if it, ok := e.Logic.(*Item); ok && it.Stack.Item == boots.Item {
					fell[b.env.Items.Damage(it.Stack)] += int(it.Stack.Count)
				}
			}
			for _, e := range b.of("item") {
				b.exit(e, entity.Discarded)
			}
			some := fell[most-1]
			if most == 4 && some > 0 || most == 5 && (some == 0 || some > 40) || late && fell[most] > 0 || !late && some+fell[most] != 60 {
				t.Errorf("of 60 boots that bear %d points fell, by their damage: %v", most, fell)
			}
		}
	})
}

func TestSpawnEggOnAMindlessAnimal(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.mindless("horse")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _ := b.put("horse", 1.5, 64, 0.5)
	b.hold(p, "horse_spawn_egg", 1)
	b.Interact(p, e, Touch{})
	equal(t, "horses", len(b.of("horse")), 2)
}

func TestPickingUp(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := animal("fox", 1, 1, 1, "")
	k.goals = nil
	k.act = func(t *thought) {
		t.gathers(func(t *thought, st item.Stack) bool { return t.m.Gear[MainHand].Count == 0 })
	}
	b.teach("fox", k)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	e, m := b.put("fox", 0.5, 64, 0.5)
	b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("diamond", 5), 0)
	b.until("it has something in its mouth", 40, func() bool { return m.Gear[MainHand] == b.stack("diamond", 1) })
	items, _ := b.things()
	equal(t, "the rest", items["minecraft:diamond"], int32(4))
	equal(t, "stays", m.Stays, true)
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
	items, _ = b.things()
	equal(t, "after its death", items["minecraft:diamond"], int32(5))
}

func TestGuidedShots(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		var victims []*entity.Entity
		kind := b.Types.ID("minecraft:shulker_bullet")
		b.flights[kind] = &flight{
			drag: 1, wetDrag: 1, harm: "minecraft:mob_projectile",
			lands: func(_ *Entities, _ *entity.Entity, _ *Projectile, victim *entity.Entity) {
				victims = append(victims, victim)
			},
			course: course{
				steers: func(w *worker, e *entity.Entity, x *Projectile) {
					o := w.room.ents.ByID(x.prey)
					e.Next.Vel = geom.Vec3{X: (o.Body.Pos.X - e.Next.Pos.X) * 0.1, Z: math.Copysign(0.3, o.Body.Pos.Z-e.Next.Pos.Z)}
				},
				struck: func(s *Entities, e *entity.Entity, x *Projectile, src Source) bool {
					if s.data.Tagged(damageTypes, "minecraft:is_explosion", src.Type) {
						return false
					}
					x.prey = x.shooter
					s.SetShooter(e, src.By)
					return true
				},
			},
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow, m := b.put("cow", 0.5, 64, 20.5)
		m.Still = true
		e := b.Shoot(b.level, Shot{Kind: kind, By: cow, At: geom.Vec3{X: 5.5, Y: 65, Z: 12.5}, Way: geom.Vec3{X: 1}, Force: 0.1})
		x := e.Logic.(*Projectile)
		x.prey = p.ID
		equal(t, "struck by an explosion", b.Hurt(e, Source{Type: b.Damage("minecraft:player_explosion").Type, By: p.Entity}, 5), false)
		b.until("it is close", 100, func() bool { return e.Body.Pos.Z < 3.5 })
		equal(t, "struck by a player", b.Attack(p, e), true)
		equal(t, "its shooter", b.shooterOf(e, x), p.Entity)
		b.until("it lands", 200, func() bool { return !alive(e) })
		equal(t, "victims", slices.Equal(victims, []*entity.Entity{cow}), true)
		equal(t, "health", [2]float32{p.Health, m.Health}, [2]float32{20, 10})
	}
}

func TestAngerIsKept(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	var x, y, z Fury
	x.load(b.Entities, nbt.NewCompound())
	equal(t, "calm", x.raging(0), false)
	x.rages(100, 400, &entity.Entity{UUID: entity.UUID{1, 2}})
	c := nbt.NewCompound()
	x.save(c)
	z.load(b.Entities, c)
	equal(t, "angry without a clock", z.raging(0), false)
	b.env.Clock = func(*tick.Level) int64 { return 0 }
	y.load(b.Entities, c)
	equal(t, "loaded", y, x)
	equal(t, "angry", [2]bool{y.raging(499), y.raging(500)}, [2]bool{true, false})
}

func TestWhereSwimmersAppear(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.blocks.Fill(0, 50, 0, 8, 62, 8, "water")
		cod, zombie := b.Types.ID("minecraft:cod"), b.Types.ID("minecraft:zombie")
		for _, c := range []struct {
			y    int32
			kind registry.ID
			want bool
		}{{55, cod, true}, {64, cod, false}, {55, zombie, false}, {64, zombie, true}} {
			equal(t, "room", b.roomy(b.rooms[0], c.kind, geom.BlockPos{X: 4, Y: c.y, Z: 4}), c.want)
		}
	}
}

func TestSeek(t *testing.T) {
	b, _ := newRealLab(t, 4)
	b.place(-64, 60, -64, 63, 63, 63, "stone")
	wants := b.statesOf(func(x *registry.Block, _ registry.ID) bool { return x.Key == "minecraft:oak_leaves" })
	k := animal("cow", 1, 1, 1, "")
	var at geom.BlockPos
	var found bool
	k.act = func(t *thought) { at, found = t.seek(24, 8, wants) }
	b.teach("cow", k)
	b.join("Anna", 0.5, 64, 0.5)
	b.put("cow", 0.5, 64, 0.5)
	b.pass(1)
	equal(t, "found in an empty world", found, false)
	b.place(20, 64, -7, 20, 64, -7, "oak_leaves")
	b.place(-22, 64, 13, -22, 64, 13, "oak_leaves")
	b.pass(1)
	equal(t, "the closest", at, geom.BlockPos{X: 20, Y: 64, Z: -7})
	k.act = func(t *thought) { at, found = t.seekBut(24, 8, wants, []geom.BlockPos{{X: 20, Y: 64, Z: -7}}) }
	b.pass(1)
	equal(t, "the closest but for one", at, geom.BlockPos{X: -22, Y: 64, Z: 13})
}

func TestClosestBlock(t *testing.T) {
	b, _ := newRealLab(t, 2)
	r := b.rooms[b.level.Index]
	fits := func(x *registry.Block, _ registry.ID) bool { return x.Key == "minecraft:chest" }
	set, states := world.NewBlockSet(b.data, fits), b.statesOf(fits)
	q := thought{w: &worker{room: r}, b: &entity.Body{Pos: geom.Vec3{Y: 64}}}
	var skip []geom.BlockPos
	for _, p := range []geom.BlockPos{
		{X: -16, Y: 64}, {X: 16, Y: 64}, {Z: -16, Y: 64}, {Z: 16, Y: 64},
		{X: 1, Y: 69}, {X: 17, Y: 64}, {X: -1, Y: 60}, {X: -1, Y: 68},
	} {
		b.place(p.X, p.Y, p.Z, p.X, p.Y, p.Z, "chest")
	}
	for i := 0; i <= 6; i++ {
		want, ok := q.seekBut(16, 4, states, skip)
		got, found := r.closestBlock(&q.w.blocks, blockAt(q.b.Pos), 16, 4, set, skip)
		if got != want || found != ok || found != (i < 6) {
			t.Fatalf("after %d chests got %v %t, want %v %t", i, got, found, want, ok)
		}
		if i%2 == 0 {
			skip = append(skip, got)
		} else {
			b.place(got.X, got.Y, got.Z, got.X, got.Y, got.Z, "air")
		}
	}
}

func BenchmarkClosestBlock(b *testing.B) {
	l, _ := newRealLab(b, 2)
	r := l.rooms[l.level.Index]
	fits := func(x *registry.Block, _ registry.ID) bool { return x.Key == "minecraft:chest" }
	set, states := world.NewBlockSet(l.data, fits), l.statesOf(fits)
	q := thought{w: &worker{room: r}, b: &entity.Body{Pos: geom.Vec3{Y: 64}}}
	for x := int32(-12); x <= 12; x += 8 {
		l.place(x, 64, x, x, 64, x, "chest")
	}
	b.Run("seek", func(b *testing.B) {
		for b.Loop() {
			q.seek(16, 8, states)
		}
	})
	b.Run("indexed", func(b *testing.B) {
		for b.Loop() {
			r.closestBlock(&q.w.blocks, blockAt(q.b.Pos), 16, 8, set, nil)
		}
	})
}

func TestGroundworkDoesNotAllocate(t *testing.T) {
	led := testHorse()
	led.rides.holds = func(*Entities, *Player, *entity.Entity, *Mob) bool { return true }
	wader := testFish()
	wader.costs, wader.roams = path.Plain, wades
	for name, k := range map[string]*species{"swimmers": wader, "fliers": testBird(), "led": led} {
		b, _ := newRealLab(t, 4)
		b.landscape(4)
		b.teach("cow", k)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.scatterBeings(200)
		if k == led {
			b.Seat(p.Entity, b.of("cow")[0])
		}
		b.habitats = nil
		m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
		b.pass(400)
		var chunks []geom.ChunkPos
		for i := range int32(64) {
			chunks = append(chunks, geom.ChunkPos{X: i&7 - 4, Z: i>>3 - 4})
		}
		var intents []tick.Intent
		round := func() {
			intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
			for i := range intents {
				if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
					b.commitMove(tk, b.level, in)
				}
			}
			for e := range b.level.Ents.(*entity.Index).All() {
				if m, ok := e.Logic.(*Mob); ok {
					m.deeds = m.deeds[:0]
				}
			}
		}
		for range 200 {
			round()
		}
		equal(t, "allocations of "+name, testing.AllocsPerRun(300, round), 0.0)
	}
}

func TestMobsLoadCrossbows(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.teach("pillager", monster("pillager", []goal{strikesBack(1, false)}, []goal{firesCrossbow(3, 1, 8, 1, false), stroll(8, 0.6)}))
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("pillager", 12.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("crossbow", 1))
		b.rearm(e, m, OffHand, b.stack("spectral_arrow", 2))
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it loads", 200, func() bool { return m.mind.strafe == loading })
		b.until("it has loaded", 27, func() bool { return b.loaded(m.Gear[MainHand]) })
		b.until("the player is hurt", 200, func() bool { return p.Health < 20 })
		equal(t, "loaded after the shot", b.loaded(m.Gear[MainHand]) && m.mind.strafe == unloaded, false)
		if n := m.Gear[OffHand].Count; n > 1 {
			t.Errorf("%s: %d arrows left in the other hand", v, n)
		}
	}
}

func TestBoltsAreNotLost(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.teach("pillager", monster("pillager", []goal{strikesBack(1, false)}, []goal{firesCrossbow(3, 1, 8, 1, false)}))
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("pillager", 5.5, 64, 0.5)
	b.rearm(e, m, MainHand, b.stack("crossbow", 1))
	b.rearm(e, m, OffHand, b.stack("spectral_arrow", 2))
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.until("it has loaded", 200, func() bool { return b.loaded(m.Gear[MainHand]) })
	b.SetTarget(e, nil, AimByPlugin)
	b.pass(6)
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.until("it has shot", 60, func() bool { return !b.loaded(m.Gear[MainHand]) })
	equal(t, "arrows left", m.Gear[OffHand].Count, int32(1))
}

func TestDoorsOpenAndClose(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := monster("vindicator", []goal{strikesBack(1, false)}, []goal{opensDoors(1), fights(3, 1, nil)})
	raids := false
	inside := k.costs
	inside[path.WoodenDoor] = 0
	k.tolls = func(*Mob) *path.Costs {
		if raids {
			return &inside
		}
		return &k.costs
	}
	b.teach("vindicator", k)
	b.blocks.Fill(4, 64, -30, 4, 68, 30, "stone")
	door := geom.BlockPos{X: 4, Y: 64}
	b.blocks.Put(4, 64, 0, "oak_door[facing=west,half=lower]")
	b.blocks.Put(4, 65, 0, "oak_door[facing=west,half=upper]")
	open := func() bool {
		at, _ := b.blocks.Get(door)
		is, _ := b.data.BlockOf(at).Value(at, "open")
		return is == "true"
	}
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _ := b.put("vindicator", 8.5, 64, 0.5)
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.pass(100)
	equal(t, "open without a raid", open(), false)
	raids = true
	b.SetTarget(e, p.Entity, AimByPlugin)
	b.until("the door is open", 200, open)
	b.until("it is through", 60, func() bool { return e.Body.Pos.X < 3.5 })
	b.until("the door is closed", 60, func() bool { return !open() })
}

func TestShyOfPlayers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := animal("ocelot", 1, 1, 1, "")
	k.goals = []goal{shunsPlayers(1, 8, 1, 1.4, nil)}
	b.teach("ocelot", k)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Mode = Creative
	e, _ := b.put("ocelot", 4.5, 64, 0.5)
	at := e.Body.Pos
	b.pass(100)
	equal(t, "stays with a player in creative mode", flat(e, p.Entity) < 5 && at == e.Body.Pos, true)
	p.Mode = Survival
	b.until("it is away", 200, func() bool { return flat(e, p.Entity) > 8 })
}

func TestHuntsAnyOfMany(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	var prey []registry.ID
	b.teach("iron_golem", monster("iron_golem", []goal{huntsAny(1, 1, &prey, func(_ *thought, _ *entity.Entity, m *Mob) bool { return !m.Baby() })}, nil))
	prey = b.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Is("Zombie") })
	b.join("Anna", 0.5, 64, 9.5)
	_, m := b.put("iron_golem", 0.5, 64, 0.5)
	b.put("cow", 2.5, 64, 0.5)
	child, _ := b.put("zombie", 3.5, 64, 0.5)
	b.SetGrowth(child, -childhood)
	b.pass(20)
	equal(t, "target", m.mind.target, entity.ID(0))
	husk, _ := b.put("husk", 6.5, 64, 0.5)
	b.until("it hunts the husk", 20, func() bool { return m.mind.target == husk.ID })
}

func TestSmallHooks(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	k := animal("rabbit", 2.2, 1, 1, "")
	k.pays = func(_ *Entities, m *Mob) int32 {
		if m.Baby() {
			return 5
		}
		return usually
	}
	k.light = true
	k.mild = func(m *Mob) bool { return m.Fire > 0 }
	b.teach("rabbit", k)
	e, m := b.put("rabbit", 2.5, 64, 0.5)
	b.SetGrowth(e, -childhood)
	snow, _ := walksOn(e)
	equal(t, "light", snow, true)
	equal(t, "harmless", m.harmless(), false)
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 100)
	b.pass(25)
	_, points := b.things()
	points += p.XP.Total
	equal(t, "experience of a baby", points, int32(5))
	e, _ = b.put("rabbit", 2.5, 64, 0.5)
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 100)
	_, more := b.things()
	if more += p.XP.Total - points; more < 1 || more > 3 {
		t.Errorf("experience of a grown one: %d", more)
	}
}

func TestCubes(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	k := *b.kinds[b.Types.ID("minecraft:slime")]
	k.cube = &cube{pause: 4, stings: true, grows: func(s *Entities, m *Mob, size int32) {
		m.SetBase(s.known.armor, float64(3*size))
		m.SetBase(s.known.attackDamage, float64(size+2))
	}}
	b.teach("magma_cube", &k)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("magma_cube", 0.5, 64, 0.5)
	m.Nature.(*Slime).become(b.Entities, e, smallSlime)
	equal(t, "armor", m.Value(b.known.armor), 3.0)
	b.until("a small one hurts", 200, func() bool { return p.Health < 20 })
	k.cube = &cube{}
	m.Nature.(*Slime).become(b.Entities, e, 4)
	b.pass(60)
	equal(t, "size", m.Nature.(*Slime).Size, int32(4))
}

func TestMobsShootDippedArrows(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		k := b.kinds[b.Types.ID("minecraft:skeleton")].like("stray")
		k.darts = func(s *Entities, _ *Mob, arrow item.Stack) (item.Stack, int32) {
			return s.dipped(arrow, "minecraft:slowness", 600), 0
		}
		k.reload = [2]int32{20, 20}
		b.teach("stray", k)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("stray", 8.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("bow", 1))
		slow := func() (left int32) {
			for _, x := range p.Effects() {
				if x.ID == b.effect("slowness") {
					left = x.Ticks
				}
			}
			return left
		}
		b.until("the player is slow", 600, func() bool { return slow() > 0 })
		if left := slow(); left < 590 || left > 600 {
			t.Errorf("%s: slow for %d ticks", v, left)
		}
	}
}

func TestShotsComeBack(t *testing.T) {
	for _, name := range []string{"arrow", "snowball", "small_fireball"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		k := monster("breeze", nil, nil)
		k.dodges = comesBack
		b.teach("breeze", k)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		_, m := b.put("breeze", 6.5, 64, 0.5)
		m.Still = true
		shot := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), By: p.Entity, At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
		x := shot.Logic.(*Projectile)
		b.until("it flies back", 20, func() bool { return shot.Body.Vel.X < -0.3 })
		equal(t, "whose shot it is", b.shooterOf(shot, x), p.Entity)
		equal(t, "health", m.Health, float32(30))
		b.until("it is over", 60, func() bool { return p.Health < 20 || !alive(shot) || x.stuck })
	}
}

func TestTamingCanBeRefused(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	asked := 0
	b.env.Taming = func(*entity.Entity, *Player) bool { asked++; return false }
	k := animal("wolf", 1.5, 1, 1, "")
	k.nature = func() nature { return &testDog{} }
	k.uses = func(s *Entities, c *click) (bool, bool) { return true, s.tame(c, 1) }
	b.teach("wolf", k)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("wolf", 2.5, 64, 0.5)
	b.hold(p, "bone", 3)
	equal(t, "tamed with a bone", b.Interact(p, e, Touch{}), false)
	equal(t, "tamed in another way", b.befriend(e, m, p), false)
	equal(t, "questions", asked, 2)
	equal(t, "has an owner", m.Nature.(*testDog).owned(), false)
}

func TestRaiders(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		for _, name := range []string{"witch", "pillager", "vindicator", "evoker", "illusioner", "ravager"} {
			c := nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).
				Put("RaidId", int32(3)).Put("Wave", int32(2)).PutBool("CanJoinRaid", true)
			e, err := b.Load(c)
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Enter(e, b.level); err != nil {
				t.Fatal(err)
			}
			x := RaiderOf(e)
			if x == nil {
				t.Fatalf("%s: %s is no raider", v, name)
			}
			equal(t, "what the file says", *x, Raider{Raid: 3, Wave: 2, Joins: true, held: true})
			cheers := func() bool { on, _ := e.Meta[b.Types.Of(e.Type, "Raider", "IS_CELEBRATING")].(bool); return on }
			b.Enlist(e, 4, 1)
			b.Cheer(e, true)
			equal(t, "cheers", cheers(), true)
			wave, _ := b.Save(e).Int32("Wave")
			equal(t, "saved wave", wave, int32(1))
			equal(t, "active", x.Active, true)
			b.Enlist(e, 0, 5)
			equal(t, "still cheers", cheers(), false)
			equal(t, "a raid is saved", b.Save(e).Has("RaidId"), false)
			equal(t, "after the raid", *x, Raider{Wave: 1, Joins: true, held: true})
			b.exit(e, entity.Discarded)
		}
		cow, _ := b.put("cow", 0.5, 64, 0.5)
		equal(t, "a cow in a raid", b.Enlist(cow, 1, 1), false)
		stays, _ := b.put("witch", 0.5, 64, 0.5)
		stays.Logic.(*Mob).Stays = true
		b.rules.difficulty = peaceful
		b.pass(watchEvery + 1)
		equal(t, "a raider in a peaceful world", alive(stays), false)
	}
}

func TestPatrolsAreKept(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("pillager", 0.5, 64, 0.5)
	b.patrols(e, true, &geom.BlockPos{X: 100, Y: 70, Z: -30})
	again, err := b.Load(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	was, is := m.Nature.(*Raider), RaiderOf(again)
	equal(t, "goal", *is.Goal, *was.Goal)
	is.Goal = was.Goal
	equal(t, "the rest", *is, *was)
}

func TestFliersFollowOnALead(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.teach("parrot", testBird())
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("parrot", 6, 66, 0.5)
	equal(t, "is on a lead", b.Lead(e, p.Entity), true)
	b.until("it is with the player", 200, func() bool { return flat(e, p.Entity) < 2.5 })
	pig := b.turnInto(e, m, b.Types.ID("minecraft:pig"), Turned)
	b.pass(2)
	equal(t, "holder afterwards", b.HolderOf(pig) == nil, true)
	equal(t, "leads on the ground", b.dropped()["minecraft:lead"], int32(1))
}

func TestTradersWithoutAJob(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		k := animal("wandering_trader", 1, 1, 1, "")
		k.nature = func() nature { return &testTrader{} }
		k.wares = []key.Key{"minecraft:wandering_trader/uncommon", "minecraft:wandering_trader/common"}
		b.teach("wandering_trader", k)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("wandering_trader", 2.5, 64, 0.5)
		equal(t, "has offers", len(b.Trader(e).Offers) > 1, true)
		equal(t, "trades", b.Trade(p, e), true)
		equal(t, "serves", b.Serves(p, e), true)
	}
}

func TestBreedingIsHeardOf(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	var heard []feat.Feat
	b.env.Feats = func(by *entity.Entity, f feat.Feat) {
		if by == p.Entity && f.Kind == "minecraft:bred_animals" {
			heard = append(heard, f)
		}
	}
	bred := int64(0)
	b.env.Count = func(by *entity.Entity, kind, name key.Key, n int64) {
		if by == p.Entity && kind == feat.Custom && name == "minecraft:animals_bred" {
			bred += n
		}
	}
	for _, c := range []struct {
		name, meal string
		told       int // without a child, for the listener knows of the others
	}{{"cow", "wheat", 0}, {"turtle", "seagrass", 1}, {"frog", "slime_ball", 1}, {"sniffer", "torchflower_seeds", 1}} {
		heard, bred = nil, 0
		x, m := b.put(c.name, 2.5, 64, 0.5)
		y, o := b.put(c.name, 4.5, 64, 0.5)
		b.hold(p, c.meal, 2)
		for _, e := range []*entity.Entity{x, y} {
			equal(t, "eats", b.Interact(p, e, Touch{}), true)
		}
		b.until("they are done", 400, func() bool { return m.Love <= 0 && o.Love <= 0 })
		equal(t, c.name+": counted", bred, int64(c.told))
		if equal(t, c.name+": told", len(heard), c.told); c.told > 0 {
			h := heard[0]
			equal(t, "both parents", h.Entity == x && h.Partner == y || h.Entity == y && h.Partner == x, true)
		}
	}
}
