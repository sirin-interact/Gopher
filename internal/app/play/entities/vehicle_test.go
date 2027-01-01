package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (b *lab) launch(name string, x, y, z float64) *entity.Entity {
	b.t.Helper()
	e := b.Launch(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: x, Y: y, Z: z}, 0)
	if e == nil {
		b.t.Fatalf("no room for a %s", name)
	}
	return e
}

func TestRiding(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	q, _ := b.join("Bela", 0.5, 64, -1.5)
	r, _ := b.join("Cora", -1.5, 64, 0.5)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	equal(t, "while sneaking", b.Interact(p, boat, Touch{Sneaks: true}), false)
	equal(t, "gets in", b.Interact(p, boat, Touch{}), true)
	equal(t, "gets in twice", b.Interact(p, boat, Touch{}), false)
	equal(t, "the second one", b.Interact(q, boat, Touch{}), true)
	equal(t, "the third one", b.Interact(r, boat, Touch{}), false)
	b.pass(3)
	near(t, "seat of the first one", p.Body.Pos.Z-boat.Body.Pos.Z, 0.2)
	near(t, "seat of the second one", q.Body.Pos.Z-boat.Body.Pos.Z, -0.6)
	near(t, "height", p.Body.Pos.Y-boat.Body.Pos.Y, float64(boat.Body.Size.Height)/3)
	equal(t, "drives", b.Drive(p, geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, geom.Rot{Yaw: 90}, false), true)
	equal(t, "the second one drives", b.Drive(q, geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, geom.Rot{}, false), false)
	near(t, "the first one comes along", p.Body.Pos.X, 3.5-0.2)
	equal(t, "drives too fast", b.Drive(p, geom.Vec3{X: 40, Y: 64, Z: 0.5}, geom.Rot{}, false), false)
	b.blocks.Fill(5, 64, -3, 7, 66, 3, "stone")
	equal(t, "drives into a wall", b.Drive(p, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, geom.Rot{}, false), false)
	before := boat.Body.Pos
	b.pass(5)
	equal(t, "stays where the client left it", boat.Body.Pos, before)
	b.Steer(p, WantsAhead|WantsLeft)
	equal(t, "paddles", [2]any{boat.Meta[b.known.paddleLeft], boat.Meta[b.known.paddleRight]}, [2]any{any(true), any(true)})
	b.Steer(p, WantsOff)
	if p.Vehicle != 0 || !p.Placed() || p.Placed() || !b.rooms[0].space.Free(entity.Grow(p.Body.Box(), -1e-6, -1e-6, -1e-6), entity.Stance{}) || math.Abs(p.Body.Pos.Y-64) > 0.01 {
		t.Errorf("got off at %v, vehicle %d", p.Body.Pos, p.Vehicle)
	}
	equal(t, "riders", len(boat.Riders), 1)
	b.Leave(q)
	b.pass(2)
	equal(t, "riders after one has left the game", len(boat.Riders), 0)
}

// A player takes the front seat from a mob, and nobody ends up in the ground when the boat breaks.
func TestPlayersSteerBoatsWithAnimals(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	boat, cow := b.launch("oak_boat", 0.5, 64, 0.5), b.cow(0.5, 64, 0.5)
	equal(t, "the cow gets in", b.Mount(cow, boat), true)
	equal(t, "the player gets in", b.Interact(p, boat, Touch{}), true)
	equal(t, "the player sits in front", slices.Equal(boat.Riders, []entity.ID{p.ID, cow.ID}), true)
	equal(t, "drives", b.Drive(p, geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, geom.Rot{Yaw: 90}, false), true)
	b.pass(2)
	b.Kill(boat)
	b.pass(1)
	for name, e := range map[string]*entity.Entity{"player": p.Entity, "cow": cow} {
		if e.Vehicle != 0 || e.Body.Pos.Y < 64 {
			t.Errorf("the %s is at %v, riding on %d", name, e.Body.Pos, e.Vehicle)
		}
	}
}

func TestCrowdsOfVehicles(t *testing.T) {
	push := func(n int) float64 {
		b := newMeadow(t, nil)
		one := b.launch("oak_boat", 0.5, 64, 0.5)
		for range n {
			b.launch("oak_boat", 1.2, 64, 0.5)
		}
		b.pass(1)
		return one.Body.Vel.X
	}
	single := push(1)
	near(t, "ten times", push(10)/single, 10)
	near(t, "a crowd", push(300)/single, mostShoving)
}

// pusher helps everybody off who is about to get off anyway.
type pusher struct {
	Quiet
	b     *lab
	asked int
}

func (p *pusher) Leaving(rider, vehicle *entity.Entity) bool {
	if p.asked++; p.asked < 10 {
		p.b.exit(vehicle, entity.Discarded)
		p.b.Dismount(rider)
	}
	return true
}

func TestGettingOffTwice(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	b.Interact(p, boat, Touch{})
	listener := &pusher{b: b}
	b.env.Listener = listener
	equal(t, "gets off", b.Dismount(p.Entity), true)
	equal(t, "vehicle", p.Vehicle, entity.ID(0))
	equal(t, "questions", listener.asked, 1)
}

// changer puts whoever gets off something onto another vehicle.
type changer struct {
	Quiet
	b  *lab
	to *entity.Entity
}

func (c *changer) Leaving(rider, _ *entity.Entity) bool {
	if to := c.to; to != nil {
		c.to = nil
		c.b.Ride(rider, to)
	}
	return true
}

func TestVehiclesChangeWhileGettingOff(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	boat, other := b.launch("oak_boat", 0.5, 64, 0.5), b.launch("oak_boat", 4.5, 64, 0.5)
	b.Interact(p, boat, Touch{})
	b.env.Listener = &changer{b: b, to: other}
	equal(t, "gets off", b.Dismount(p.Entity), false)
	equal(t, "vehicle", p.Vehicle, other.ID)
	equal(t, "riders of the first one", len(boat.Riders), 0)
	equal(t, "riders of the second one", len(other.Riders), 1)
}

func TestVehiclesBreak(t *testing.T) {
	b, _ := newCargoLab(t)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	b.Interact(p, boat, Touch{})
	q, _ := b.join("Bela", 0.5, 64, -1.5)
	for range 4 {
		q.swung = 100
		b.Attack(q, boat)
	}
	equal(t, "after four hits", alive(boat), true)
	near(t, "cracks", float64(boat.Meta[b.known.cracks].(float32)), 40)
	q.swung = 100
	b.Attack(q, boat)
	equal(t, "after five", alive(boat), false)
	b.pass(1)
	equal(t, "the rider is free", p.Vehicle, entity.ID(0))
	if items, _ := b.things(); items["minecraft:oak_boat"] != 1 {
		t.Errorf("a broken boat leaves %v", items)
	}
	cart := b.launch("chest_minecart", 0.5, 64, 0.5)
	b.Cargo(cart).Set(3, b.stack("stone", 7))
	b.SetMode(q, Creative)
	q.swung = 100
	b.Attack(q, cart)
	if items, _ := b.things(); alive(cart) || items["minecraft:stone"] != 7 || items["minecraft:chest_minecart"] != 0 {
		t.Errorf("a minecart broken in creative mode leaves %v", items)
	}
	cart = b.launch("minecart", 5.5, 64, 0.5)
	b.Hurt(cart, b.Damage("minecraft:cactus"), 2)
	b.pass(30)
	equal(t, "the cracks close", cart.Logic.(*Cart).Damage, float32(0))
}

func TestCartsTakeMobsAlong(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	pig, m := b.put("pig", 3.4, 64, 0.5)
	m.Still = true
	cart := b.launch("minecart", 0.5, 64.0625, 0.5)
	b.SetVelocity(cart, geom.Vec3{X: 0.4})
	b.until("the pig rides", 40, func() bool { return pig.Vehicle == cart.ID })
	from := cart.Body.Pos.X
	b.pass(20)
	if cart.Body.Pos.X < from+1 || flat(pig, cart) > 0.1 {
		t.Errorf("the cart is at %v, the pig at %v", cart.Body.Pos, pig.Body.Pos)
	}
	saved := b.SaveChunk(b.level, entity.ChunkAt(cart.Body.Pos))
	if len(saved) != 1 {
		t.Fatalf("%d entities are saved", len(saved))
	}
	again, err := b.Load(saved[0])
	if err != nil {
		t.Fatal(err)
	}
	b.exit(pig, entity.Unloaded)
	b.exit(cart, entity.Unloaded)
	if err := b.Enter(again, b.level); err != nil {
		t.Fatal(err)
	}
	equal(t, "riders after loading", len(again.Riders), 1)
	chest := b.launch("chest_minecart", -3.5, 64.0625, 0.5)
	other, n := b.put("pig", -1.5, 64, 0.5)
	n.Still = true
	b.SetVelocity(chest, geom.Vec3{X: 0.4})
	b.pass(20)
	equal(t, "rides in a chest", other.Vehicle, entity.ID(0))
}

func TestPlayersStartCarts(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-20, 64, 0, 20, 64, 0, "rail[shape=east_west]")
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	cart := b.launch("minecart", 0.5, 64.0625, 0.5)
	b.Interact(p, cart, Touch{})
	b.Look(p.Entity, geom.Rot{Yaw: -90})
	b.pass(20)
	near(t, "without a wish", cart.Body.Pos.X, 0.5)
	b.Steer(p, WantsAhead)
	b.pass(100)
	if cart.Body.Pos.X < 1 {
		t.Errorf("the cart got to %v", cart.Body.Pos)
	}
	b.Teleport(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 9.5}}, "PLUGIN")
	b.pass(2)
	equal(t, "rides after a teleport", [2]any{p.Vehicle, p.Body.Pos.Z}, [2]any{entity.ID(0), 9.5})
}

func TestChangeOfVehicles(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	one, two := b.launch("oak_boat", 0.5, 64, 0.5), b.launch("oak_boat", 3.5, 64, 0.5)
	b.Interact(p, one, Touch{})
	b.pass(1)
	equal(t, "gets into the other one", b.Interact(p, two, Touch{}), true)
	b.pass(1)
	equal(t, "rides", [2]entity.ID{p.Vehicle, two.Riders[0]}, [2]entity.ID{two.ID, p.ID})
	equal(t, "has to be put beside its boat", p.Placed(), false)
	b.SetMode(p, Spectator)
	equal(t, "a spectator rides", [2]int{int(p.Vehicle), len(two.Riders)}, [2]int{})
}

// TestLostVehicles removes vehicles the way blocks do when a falling one lands.
func TestLostVehicles(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	pig, m := b.put("pig", 0.5, 64, -2.5)
	m.Still = true
	boat, other := b.launch("oak_boat", 0.5, 64, 0.5), b.launch("oak_boat", 4.5, 64, 0.5)
	b.Interact(p, boat, Touch{})
	b.Mount(pig, boat)
	b.pass(1)
	b.level.Ents.Remove(boat.ID, entity.Discarded)
	b.pass(1)
	equal(t, "vehicles of the riders", [2]entity.ID{p.Vehicle, pig.Vehicle}, [2]entity.ID{})
	equal(t, "the client hears where its player is", p.Placed(), true)
	b.Mount(pig, other)
	b.level.Ents.Remove(pig.ID, entity.Discarded)
	b.pass(1)
	equal(t, "riders of the other one", len(other.Riders), 0)
}

func TestDrivesStayInTheWorld(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 125.5, 64, 2.5)
	boat := b.launch("oak_boat", 125.5, 64, 0.5)
	b.Interact(p, boat, Touch{})
	b.blocks.Fill(124, 64, -1, 126, 64, 1, "stone")
	equal(t, "out of a block", b.Drive(p, geom.Vec3{X: 122.5, Y: 64, Z: 0.5}, geom.Rot{}, false), true)
	b.pass(1)
	b.blocks.Fill(121, 64, -1, 124, 64, 1, "stone")
	equal(t, "out of a block and the world", b.Drive(p, geom.Vec3{X: 129.5, Y: 64, Z: 0.5}, geom.Rot{}, false), false)
}

func TestNothingRidesOnBobbers(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			b.UseItem(p, false)
			bobber, _ := b.bobber(p)
			cow := b.cow(0.5, 64, -4.5)
			equal(t, "a cow on a bobber", b.Ride(cow, bobber), false)
			equal(t, "a bobber on a cow", b.Ride(bobber, cow), true)
			for _, name := range []key.Key{"minecraft:marker", "minecraft:leash_knot", "minecraft:lightning_bolt"} {
				kind := b.Types.ID(name)
				if kind == registry.None {
					equal(t, string(name)+" is there", version, "")
					continue
				}
				o := b.Types.New(b.NewID(), b.newUUID(), kind)
				o.Body.Pos, o.Dim = cow.Body.Pos, cow.Dim
				if err := b.Enter(o, b.level); err != nil {
					t.Fatal(err)
				}
				equal(t, "a cow on "+string(name), b.Ride(cow, o), false)
				if name != "minecraft:marker" {
					continue
				}
				// A world may hold what rode on one before. It is still there, but rides on nothing.
				saved := b.Save(o).Put("UUID", []int32{1, 2, 3, 4})
				saved.Put("Passengers", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:cow").Put("UUID", []int32{5, 6, 7, 8})))
				cows := len(b.of("cow"))
				again, err := b.Load(saved)
				if err != nil {
					t.Fatal(err)
				}
				if err := b.Enter(again, b.level); err != nil {
					t.Fatal(err)
				}
				equal(t, "riders of a saved marker", len(again.Riders), 0)
				equal(t, "cows", len(b.of("cow")), cows+1)
				for _, cow := range b.of("cow") {
					equal(t, "a cow rides on", cow.Vehicle, entity.ID(0))
				}
				kept, _ := b.Save(again).List("Passengers")
				equal(t, "riders that are saved with it", kept.Len(), 0)
			}
		})
	}
}

// TestRidersAfterACrash: the vehicle is in the file of the player, who was riding, and maybe also in its chunk, which was saved before that.
func TestRidersAfterACrash(t *testing.T) {
	for _, saved := range []bool{true, false} { // the chunk
		b := newMeadow(t, nil)
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		boat := b.launch("oak_boat", 0.5, 64, 0.5)
		chunk := b.SaveChunk(b.level, geom.ChunkPos{})
		b.Interact(p, boat, Touch{})
		equal(t, "rides", p.Vehicle, boat.ID)
		file := b.SavePlayer(p)
		b.NoteVehicle(p, file)
		equal(t, "still rides", p.Vehicle, boat.ID)
		if now := b.SaveChunk(b.level, geom.ChunkPos{}); len(chunk) != 1 || len(now) != 0 {
			t.Fatalf("%d entities in the chunk, %d while Anna rides", len(chunk), len(now))
		}

		b = newMeadow(t, nil)
		if saved {
			e, err := b.Load(chunk[0])
			if err != nil || b.Enter(e, b.level) != nil {
				t.Fatal(err)
			}
		}
		p = b.NewPlayer(p.UUID, "Anna", &testInventory{s: b.Entities}, Survival)
		b.Join(p, b.LoadPlayer(p, file))
		b.pass(2)
		boats := b.of("oak_boat")
		if len(boats) != 1 || p.Vehicle != boats[0].ID {
			t.Errorf("chunk saved %t: Anna rides on %d, the boats are %v", saved, p.Vehicle, boats)
		}
	}
}

// TestVehiclesOfTheAbsent reads the file of somebody who has left another server on a pig.
func TestVehiclesOfTheAbsent(t *testing.T) {
	b := newMeadow(t, nil)
	pig := nbt.NewCompound().Put("id", "minecraft:pig").Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 64, Z: 0.5})).Put("UUID", []int32{1, 2, 3, 4}).
		Put("CustomName", "Oink")
	come := func(name string) *Player {
		p := b.NewPlayer(b.newUUID(), name, &testInventory{s: b.Entities}, Survival)
		b.Join(p, b.LoadPlayer(p, nbt.NewCompound().Put("Dimension", "minecraft:overworld").Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 65, Z: 0.5})).
			Put("RootVehicle", nbt.NewCompound().Put("Attach", []int32{1, 2, 3, 4}).Put("Entity", pig))))
		return p
	}
	b.blocks.Radius = 0
	p := come("Anna")
	b.pass(3)
	if _, ok := b.SavePlayer(p).Compound("RootVehicle"); !ok || len(b.of("pig")) != 0 {
		t.Error("the pig leaves the file before its chunk is there")
	}
	b.blocks.Radius = 8
	b.pass(1)
	pigs := b.of("pig")
	if len(pigs) != 1 || p.Vehicle != pigs[0].ID || pigs[0].Meta[b.known.customName] == nil {
		t.Fatalf("Anna rides on %d, the pigs are %v", p.Vehicle, pigs)
	}
	if _, ok := b.SavePlayer(p).Compound("RootVehicle"); ok {
		t.Error("the pig is in the world and in the file")
	}
	if list := b.SaveChunk(b.level, geom.ChunkPos{}); len(list) != 0 {
		t.Errorf("%d entities are saved with the chunk, although Anna rides", len(list))
	}
	b.Dismount(p.Entity)
	if list := b.SaveChunk(b.level, geom.ChunkPos{}); len(list) != 1 {
		t.Errorf("%d entities are saved with the chunk", len(list))
	}
	come("Bela")
	b.pass(1)
	equal(t, "pigs in two files", len(b.of("pig")), 1)
}

// tinker puts another stack of the same kind into the hand of whoever places something.
type tinker struct {
	Quiet
	b     *lab
	kills bool
}

func (x *tinker) Setting(p *Player, _ *entity.Entity, _ geom.BlockPos, _ geom.Face, _ bool) bool {
	if x.kills {
		x.b.Kill(p.Entity)
	}
	x.b.hold(p, "oak_boat", 3)
	return true
}

func TestBoatsAreUsedUp(t *testing.T) {
	x := &tinker{}
	x.b = newMeadow(t, func(e *Env) { e.Listener = x })
	b := x.b
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "oak_boat", 2)
	p.Body.Rot.Pitch = 60
	equal(t, "places it", b.UseItem(p, false), true)
	equal(t, "boats that are left", p.Inventory.Get(p.Held).Count, 2)
	b.only("Boat")
	x.kills = true
	equal(t, "somebody dead places one", b.UseItem(p, false), false)
	b.only("Boat")
}

// avenger kills whoever brings something into the world, as soon as it is there.
type avenger struct {
	Quiet
	b    *lab
	p    *Player
	left int32 // what the dead had in the hand
}

func (x *avenger) Entered(e *entity.Entity, _ *tick.Level) {
	if _, dropped := e.Logic.(*Item); !dropped && x.p != nil && !x.p.Dead() {
		x.left = x.p.Inventory.Get(x.p.Held).Count
		x.b.Kill(x.p.Entity)
	}
}

func TestUsedUpBeforeAnybodyHears(t *testing.T) {
	for _, name := range []string{"oak_boat", "snowball", "ender_pearl", "cow_spawn_egg", "minecart", "armor_stand", "item_frame", "firework_rocket"} {
		t.Run(name, func(t *testing.T) {
			x := &avenger{}
			x.b = newMeadow(t, func(e *Env) { e.Listener = x })
			b := x.b
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.hold(p, name, 3)
			p.Body.Rot.Pitch = 60
			side, on := geom.Up, geom.BlockPos{X: 2, Y: 63}
			switch name {
			case "minecart":
				on.Y++
				b.blocks.Fill(2, 64, 0, 2, 64, 0, "rail")
			case "item_frame":
				on.Y, side = 64, geom.West
				b.blocks.Fill(2, 64, 0, 2, 64, 0, "stone")
			}
			if x.p = p; !b.UseItem(p, false) {
				b.UseOn(p, false, on, side, [3]float32{0.5, 0.5, 0.5})
			}
			equal(t, "the player is dead", p.Dead(), true)
			equal(t, "left", x.left, 2)
			dropped := int32(0)
			for _, e := range b.of("item") {
				dropped += e.Logic.(*Item).Stack.Count
			}
			equal(t, "dropped", dropped, 2)
		})
	}
}

func TestWhereBoatsAre(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(8, 60, 8, 16, 63, 16, "water")
	field, lake, sky := b.launch("oak_boat", 0.5, 64, 0.5), b.launch("oak_boat", 12.5, 64, 12.5), b.launch("oak_boat", -8.5, 200, -8.5)
	equal(t, "at first", StatusOf(field), "NOT_IN_WORLD")
	b.pass(30)
	equal(t, "on the grass", StatusOf(field), "ON_LAND")
	equal(t, "on a lake", StatusOf(lake), "IN_WATER")
	equal(t, "high above", StatusOf(sky), "IN_AIR")
	cow, _ := b.put("cow", 0.5, 64, 8.5)
	equal(t, "a cow", StatusOf(cow), "")
	ahead, behind := CaravanOf(&entity.Entity{Logic: &Mob{Nature: &Llama{ahead: 3, behind: 5}}})
	equal(t, "a caravan", [2]entity.ID{ahead, behind}, [2]entity.ID{3, 5})
	ahead, behind = CaravanOf(cow)
	equal(t, "a cow in a caravan", [2]entity.ID{ahead, behind}, [2]entity.ID{})
}

// Measured with pigs: the edge of a vehicle comes first, but whoever sits in it is hit. Lower shots hit the vehicle.
func TestArrowsHitWhoSitsInVehicles(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			name string
			high float64
			pig  bool
		}{{"oak_boat", 0.35, true}, {"oak_boat", 0.15, false}, {"minecart", 0.35, true}, {"minecart", 0.1, false}} {
			z := float64(i*5-10) + 0.5
			ship, pig := b.lay(t, c.name, 2.5, 64, z), b.lay(t, "pig", 2.5, 64, z)
			if ship == nil || pig == nil {
				continue // not in this data
			}
			m := pig.Logic.(*Mob)
			m.Still = true
			equal(t, "the pig gets in", b.Mount(pig, ship), true)
			b.pass(2)
			had := m.Health
			b.load(t, "arrow", geom.Vec3{X: 0.5, Y: 64 + c.high, Z: z}, "Motion", doubles(geom.Vec3{X: 0.9}), "NoGravity", int8(1))
			b.pass(3)
			equal(t, fmt.Sprintf("a shot at %.2f hurts the pig in the %s", c.high, c.name), m.Health < had, c.pig)
			equal(t, fmt.Sprintf("a shot at %.2f hurts the %s", c.high, c.name), ship.Logic.(vessel).hull().Damage > 0, !c.pig)
		}
	})
}

// Measured with clicks in all kinds of saddles, and with the spin in 1.21.11, the only version where riders spin.
func TestRidersHurtTheirMounts(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			for _, name := range []string{"pig", "horse", "llama", "camel", "strider"} {
				b, _ := newSpellLab(t, version)
				p, _ := b.join("Anna", 0.5, 64, 0.5)
				e, m := b.put(name, 0.5, 64, 0.5)
				m.Still = true
				equal(t, "gets on", b.Mount(p.Entity, e), true)
				b.hold(p, "iron_sword", 1)
				b.pass(20)
				had := m.Health
				b.Attack(p, e)
				equal(t, name+" is hurt by a click", m.Health < had, true)
			}
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.blocks.Fill(-3, 64, -3, 3, 64, 3, "water")
			e, m := b.put("pig", 0.5, 64, 0.5)
			m.Still = true
			p.Inventory.Set(p.Held, b.spelled("trident", "riptide", 2))
			b.pass(2)
			b.Mount(p.Entity, e)
			b.pass(8)
			b.UseItem(p, false)
			b.pass(15)
			had := m.Health
			b.Release(p)
			b.pass(2)
			equal(t, "a spin hurts the pig below", m.Health < had, version == "1.21.11")
		})
	}
}
