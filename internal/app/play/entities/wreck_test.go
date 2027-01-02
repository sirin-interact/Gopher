package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/cage"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// everywhere runs a test on a floor of stone, with the small data and with that of every version.
func everywhere(t *testing.T, test func(t *testing.T, b *lab)) {
	run := func(name string, load func(t *testing.T) *registry.Data) {
		t.Run(name, func(t *testing.T) {
			b := newLabWith(t, load(t), nil)
			b.blocks.Fill(-20, 63, -20, 20, 63, 20, "stone")
			test(t, b)
		})
	}
	run("small version", func(*testing.T) *registry.Data { return entitytest.New() })
	for _, version := range versions {
		run(version, func(t *testing.T) *registry.Data { return loadPack(t, version) })
	}
}

// clear takes everything out of the world.
func (b *lab) clear() {
	for _, e := range slices.Collect(b.rooms[0].ents.All()) {
		b.exit(e, entity.Discarded)
	}
}

// cracked are the cracks of a vessel after each tick, -1 for when it is gone.
func (b *lab) cracked(e *entity.Entity, ticks int) (list []float32) {
	for range ticks {
		b.pass(1)
		if !alive(e) {
			return append(list, -1)
		}
		list = append(list, e.Logic.(vessel).hull().Damage)
	}
	return list
}

// All numbers of these tests were watched on the official server.
func TestBlocksBreakVessels(t *testing.T) {
	everywhere(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			kind, block string
			x, z        float64
			want        []float32
		}{
			{"minecart", "fire", 0.5, 0.5, []float32{20, 39, -1}},
			{"chest_minecart", "fire", 0.5, 0.5, []float32{20, 39, -1}},
			{"oak_boat", "fire", 0.5, 0.5, []float32{20, -1}}, // it also burns
			{"bamboo_raft", "fire", 0.5, 0.5, []float32{20, -1}},
			{"minecart", "fire", 1, 0.5, []float32{40, -1}}, // in two fires
			{"minecart", "cactus", 0.5, 1.5, []float32{0, 0, 0}},
			{"minecart", "lava", 0.5, 0.5, []float32{-1}},
			{"oak_boat", "lava", 0.5, 0.5, []float32{-1}},
			{"minecart", "sweet_berry_bush[age=3]", 0.5, 0.5, []float32{0, 0, 0}},
			{"oak_boat", "magma_block", 0.5, 1.6, []float32{0, 0, 0}},
		} {
			b.blocks.Fill(-1, 64, -1, 2, 64, 2, "air")
			b.blocks.Put(0, 64, 0, c.block)
			if c.x == 1 {
				b.blocks.Put(1, 64, 0, c.block)
			}
			y := 64.0
			if c.block == "magma_block" {
				b.blocks.Put(0, 64, 0, "air")
				b.blocks.Put(0, 63, 0, c.block)
			}
			e := b.launch(c.kind, 5.5, 64, 5.5)
			b.Move(e, at(b, c.x, y, c.z))
			b.quiet()
			got := b.cracked(e, len(c.want))
			if !slices.Equal(got, c.want) {
				t.Errorf("%s in %s: %v, want %v", c.kind, c.block, got, c.want)
			}
			if n := len(b.soundsOf("entity.generic.burn")); c.block == "lava" && n != 2 {
				t.Errorf("a %s in lava hisses %d times, want 2", c.kind, n)
			}
			b.clear()
			b.blocks.Put(0, 63, 0, "stone")
		}
		b.blocks.Fill(-1, 64, -1, 2, 64, 2, "air")

		// On top of a cactus, and along the side of one.
		b.blocks.Put(0, 64, 0, "cactus")
		for _, kind := range []string{"minecart", "oak_boat"} {
			e := b.launch(kind, 5.5, 64, 5.5)
			b.Move(e, at(b, 0.5, 64.9, 0.5))
			if got := b.cracked(e, 3); !slices.Equal(got, []float32{20, 39, -1}) {
				t.Errorf("%s on a cactus: %v", kind, got)
			}
		}
		b.blocks.Put(0, 64, 0, "air")

		// Some do not mind.
		b.blocks.Put(0, 64, 0, "fire")
		e := b.launch("minecart", 5.5, 64, 5.5)
		e.Extra = nbt.NewCompound().PutBool("Invulnerable", true)
		b.Move(e, at(b, 0.5, 64, 0.5))
		b.pass(20)
		equal(t, "an invulnerable cart: cracks, fire", [2]any{e.Logic.(*Cart).Damage, Fire(e)}, [2]any{float32(0), int32(flameFire)})
	})
}

// A boat meets the blocks on its way, a minecart only those where it gets to.
func TestVesselsPassFire(t *testing.T) {
	everywhere(t, func(t *testing.T, b *lab) {
		b.blocks.Put(0, 64, 0, "fire")
		boat := b.launch("oak_boat", -2.5, 64.3, 0.5)
		b.SetVelocity(boat, geom.Vec3{X: 4.5 / float64(boatDrag)})
		b.pass(1)
		if boat.Body.Pos.X < 1.7 || boat.Logic.(*Boat).Damage != 20 {
			t.Errorf("a boat at %v has %v cracks", boat.Body.Pos, boat.Logic.(*Boat).Damage)
		}
		cart := b.launch("minecart", 0.95, 64, 0.5)
		b.SetVelocity(cart, geom.Vec3{X: 0.4})
		b.pass(1)
		equal(t, "cracks and fire of a cart that leaves", [2]any{cart.Logic.(*Cart).Damage, Fire(cart)}, [2]any{float32(20), int32(flameFire)})
		cart = b.launch("minecart", 1.2, 64, 0.5)
		b.SetVelocity(cart, geom.Vec3{X: 0.4})
		b.pass(1)
		equal(t, "cracks of a cart that has left", cart.Logic.(*Cart).Damage, float32(0))
	})
}

func TestVesselsBurn(t *testing.T) {
	everywhere(t, func(t *testing.T, b *lab) {
		burning := func(kind string, x float64) *entity.Entity {
			e := b.launch(kind, x, 64, 0.5)
			SetFire(e, 45)
			return e
		}
		cart, boat := burning("minecart", -6.5), burning("oak_boat", 6.5)
		b.pass(1)
		equal(t, "the client sees fire", [2]bool{cart.Flag(b.known.flags, flagBurning), boat.Flag(b.known.flags, flagBurning)}, [2]bool{false, true})
		equal(t, "burn", [2]bool{b.About(cart).Flag("is_on_fire"), b.About(boat).Flag("is_on_fire")}, [2]bool{true, true})
		b.pass(5)
		equal(t, "cracks after the first damage", boat.Logic.(*Boat).Damage, float32(10))
		saved, _ := b.Save(cart).Int32("Fire")
		again, err := b.Load(b.Save(boat))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "saved", [2]int32{saved, Fire(again)}, [2]int32{45, 39})
		b.pass(40)
		equal(t, "fire later", [2]int32{Fire(cart), Fire(boat)}, [2]int32{45, 0})
		equal(t, "the client sees fire later", boat.Flag(b.known.flags, flagBurning), false)

		// Water and snow put it out, and burning vessels melt all snow that they touch.
		for _, kind := range []string{"minecart", "oak_boat"} {
			for _, block := range []string{"water", "powder_snow"} {
				b.blocks.Fill(-1, 64, 5, 1, 65, 7, block)
				e := burning(kind, 0.5)
				b.Move(e, at(b, 0.5, 64.4, 6.5))
				b.quiet()
				b.pass(1)
				equal(t, kind+" burns in "+block, Fire(e), 0)
				equal(t, kind+" is heard in "+block, b.heard("minecraft:entity.generic.extinguish_fire"), 1)
				equal(t, kind+" in "+block+" is on fire", b.About(e).Flag("is_on_fire"), false)
				b.exit(e, entity.Discarded)
			}
			left := 0
			for i := range int32(18) {
				if string(b.blockAt(i%3-1, 64+i/9, 5+i/3%3)) == "minecraft:powder_snow" {
					left++
				}
			}
			equal(t, "snow that is left by a "+kind, left, map[string]int{"minecart": 16, "oak_boat": 9}[kind])
		}
	})
}

func TestRainPutsOutVessels(t *testing.T) {
	b, _ := newRealLab(t, 2)
	b.env.Sky = &testSky{raining: true}
	b.data.Reg[biomes].Values = []*nbt.Compound{nbt.NewCompound().PutBool("has_precipitation", true).Put("temperature", float32(0.8))}
	b.place(-16, 60, -16, 15, 63, 15, "stone")
	b.place(6, 68, -2, 10, 68, 2, "stone")
	for _, kind := range []string{"minecart", "oak_boat"} {
		wet, dry := b.launch(kind, 0.5, 64, 0.5), b.launch(kind, 8.5, 64, 0.5)
		SetFire(wet, 90)
		SetFire(dry, 90)
		b.pass(2)
		equal(t, kind+" burns in the rain, under a roof", [2]bool{Fire(wet) > 0, Fire(dry) > 0}, [2]bool{false, true})
	}
}

// pool puts water over the floor, so many blocks deep.
func (b *lab) pool(depth int32) {
	b.blocks.Fill(-4, 64, -4, 4, 63+depth, 4, "glass")
	b.blocks.Fill(-3, 64, -3, 3, 63+depth, 3, "water")
}

func TestSunkenBoatsThrowOut(t *testing.T) {
	everywhere(t, func(t *testing.T, b *lab) {
		b.pool(10)
		for _, kind := range []string{"oak_boat", "bamboo_raft", "oak_chest_boat"} {
			boat := b.launch(kind, 0.5, 70, 0.5)
			pig, m := b.put("pig", 0.5, 70, 0.5)
			m.Still = true
			equal(t, "gets in by command", b.Ride(pig, boat), true)
			b.pass(59)
			equal(t, kind+": rides for 59 ticks", pig.Vehicle, boat.ID)
			b.pass(1)
			equal(t, kind+": rides for 60 ticks", pig.Vehicle, 0)
			equal(t, "back in by command", b.Ride(pig, boat), true)
			b.pass(1)
			equal(t, kind+": does not wait again", pig.Vehicle, 0)
			b.exit(pig, entity.Discarded)
			b.exit(boat, entity.Discarded)
		}

		// The time begins again at the surface, and minecarts do not mind.
		boat, cart := b.launch("oak_boat", 0.5, 70, 0.5), b.launch("minecart", 2.5, 64, 2.5)
		pig, m := b.put("pig", 0.5, 70, 0.5)
		cow, n := b.put("cow", 2.5, 64, 2.5)
		m.Still, n.Still = true, true
		b.Ride(pig, boat)
		b.Ride(cow, cart)
		b.pass(50)
		b.Move(boat, at(b, 0.5, 80, 0.5))
		b.pass(1)
		b.Move(boat, at(b, 0.5, 70, 0.5))
		b.pass(60) // in the first tick it dips into the water
		equal(t, "has come up in between", pig.Vehicle, boat.ID)
		b.pass(1)
		equal(t, "and is thrown out", pig.Vehicle, 0)
		b.pass(60)
		equal(t, "rides under water in a minecart", cow.Vehicle, cart.ID)
	})
}

// A plugin may keep the riders of a sunken boat in it.
type holder struct {
	Quiet
	asked int
}

func (h *holder) Leaving(*entity.Entity, *entity.Entity) bool {
	h.asked++
	return false
}

func TestSunkenBoatsOfPlayers(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-20, 63, -20, 20, 63, 20, "stone")
	b.pool(10)
	boat := b.launch("oak_boat", 0.5, 73.6, 0.5)
	p, _ := b.join("Anna", 0.5, 74, 0.5)
	equal(t, "gets in", b.Interact(p, boat, Touch{}), true)
	for i := range 59 {
		if !b.Drive(p, geom.Vec3{X: 0.5, Y: 70 + 0.001*float64(i%2), Z: 0.5}, geom.Rot{}, false) && i > 0 {
			t.Fatal("the client does not move the boat")
		}
		b.pass(1)
	}
	equal(t, "steers under water", p.Vehicle, boat.ID)
	listener := &holder{}
	b.env.Listener = listener
	b.pass(3)
	equal(t, "a plugin keeps the player in", [2]any{p.Vehicle, listener.asked > 1}, [2]any{boat.ID, true})
	b.env.Listener = Quiet{}
	b.pass(1)
	equal(t, "is thrown out", p.Vehicle, 0)
	equal(t, "its client is told", p.Placed(), true)
	equal(t, "gets into a sunken boat", b.Interact(p, boat, Touch{}), false)
	pig, m := b.put("pig", boat.Body.Pos.X+0.6, boat.Body.Pos.Y, 0.5)
	m.Still = true
	b.pass(3)
	equal(t, "takes a pig along under water", pig.Vehicle, 0)
}

// The client of a player says where a boat is, but what that does to it is up to the server.
func TestRowingThroughFire(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Put(3, 64, 0, "fire")
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.Interact(p, boat, Touch{})
	b.pass(1)
	equal(t, "drives", b.Drive(p, geom.Vec3{X: 7.5, Y: 64, Z: 0.5}, geom.Rot{}, true), true)
	b.pass(1)
	equal(t, "cracks behind a fire", boat.Logic.(*Boat).Damage, float32(10))
	b.pass(1)
	equal(t, "cracks because it burns", boat.Logic.(*Boat).Damage, float32(19))
	b.pass(12)
	b.Drive(p, geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, geom.Rot{}, true)
	b.pass(1)
	equal(t, "cracks in a fire", boat.Logic.(*Boat).Damage, float32(26))
	b.pass(1)
	equal(t, "lasts", alive(boat), false)
	equal(t, "rides", p.Vehicle, 0)
}

// traveller counts the times that it came to a new place.
type traveller struct{ times int }

func (x *traveller) Travels() { x.times++ }

func TestTeleportedThingsHearOfIt(t *testing.T) {
	b := newMeadow(t, func(*Env) {})
	there := b.addLevel("minecraft:the_nether", 1)
	x := &traveller{}
	e := b.launch("tnt_minecart", 0.5, 64, 0.5)
	e.Logic = x
	b.Teleport(e, Place{Level: b.Level(e), Pos: geom.Vec3{X: 1, Y: 65, Z: 1}, Nudge: true}, "UNKNOWN")
	equal(t, "after a nudge", x.times, 0)
	b.Teleport(e, Place{Level: b.Level(e), Pos: geom.Vec3{X: 3, Y: 64, Z: 1}}, "COMMAND")
	equal(t, "after a command", x.times, 1)
	b.Teleport(e, Place{Level: there, Pos: geom.Vec3{X: 3, Y: 64, Z: 1}}, "NETHER_PORTAL")
	equal(t, "after a portal", x.times, 2)
}

// Who teleports a boat right after its client has moved it does not drag it through the blocks in between.
func TestTeleportOfARowedBoat(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Put(10, 64, 0, "lava")
	boat := b.launch("oak_boat", 0.5, 64, 0.5)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.Interact(p, boat, Touch{})
	b.pass(1)
	equal(t, "drives", b.Drive(p, geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, geom.Rot{}, true), true)
	b.Move(boat, at(b, 25.5, 64, 0.5))
	b.pass(1)
	equal(t, "cracks and fire behind lava", [2]any{boat.Logic.(*Boat).Damage, Fire(boat)}, [2]any{float32(0), int32(0)})
}

func TestGettingOffABoat(t *testing.T) {
	everywhere(t, func(t *testing.T, b *lab) {
		boat := b.launch("oak_boat", 0.5, 64, 0.5)
		reach := (float64(boat.Body.Size.Width)*math.Sqrt2 + 0.9) / 2 // of a pig
		for _, c := range []struct {
			yaw     float32
			y       float64
			block   string // in front of it
			x, h, z float64
		}{
			{0, 64, "air", 0, 64, 1}, {90, 64, "air", -1, 64, 0}, {180, 64, "air", 0, 64, -1}, {45, 64, "air", -1, 64, 1}, {-60, 64, "air", 1, 64, 1 / math.Sqrt(3)},
			{0, 65.3, "air", 0, 64, 1}, {0, 67, "air", 0, 67.5625, 0}, // too high
			{0, 64, "stone", 0, 64.5625, 0}, {0, 64.5, "stone", 0, 65, 1}, {0, 64, "water", 0, 64, 1}, {0, 64.6, "water", 0, 65.1625, 0}, // nobody jumps into water
		} {
			b.blocks.Fill(-3, 64, 1, 3, 64, 3, c.block)
			b.Move(boat, at(b, 0.5, c.y, 0.5))
			pig, m := b.put("pig", 0.5, c.y, 0.5)
			m.Still = true
			b.Ride(pig, boat)
			pig.Body.Rot.Yaw = c.yaw
			b.Dismount(pig)
			want := geom.Vec3{X: 0.5 + c.x*reach, Y: c.h, Z: 0.5 + c.z*reach}
			if distance(pig.Body.Pos, want) > 1e-5 {
				t.Errorf("%+v: gets off at %v, want %v", c, pig.Body.Pos, want)
			}
			b.exit(pig, entity.Discarded)
		}
	})
}

func TestFallsInMinecarts(t *testing.T) {
	everywhere(t, func(t *testing.T, b *lab) {
		late := b.data.Version.Protocol >= protocol26_4
		for _, c := range []struct {
			kind        string
			height      float64
			block       string
			want, newer float32 // the second one from 26.4 on
		}{
			{"minecart", 3.5, "stone", 0, 0}, {"minecart", 4, "stone", 1, 0}, {"minecart", 5, "stone", 2, 1}, {"minecart", 8, "stone", 5, 4},
			{"minecart", 10.5, "stone", 7, 7}, {"minecart", 10, "honey_block", 1, 1}, {"oak_boat", 10.5, "stone", 0, 0},
		} {
			b.blocks.Put(0, 63, 0, c.block)
			e := b.launch(c.kind, 0.5, 64+c.height, 0.5)
			cow, m := b.put("cow", 0.5, 64, 0.5)
			m.Still = true
			b.Ride(cow, e)
			b.pass(40)
			want := c.want
			if late {
				want = c.newer
			}
			equal(t, fmt.Sprintf("damage in a %s after %v blocks onto %s", c.kind, c.height, c.block), 10-m.Health, want)
			b.exit(cow, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestReferenceVessels(t *testing.T) {
	t.Run("small version", func(t *testing.T) { compareVessels(t, entitytest.New()) })
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { compareVessels(t, loadPack(t, version)) })
	}
}

func compareVessels(t *testing.T, d *registry.Data) {
	b := newLabWith(t, d, nil)
	compared := b.replay("testdata/vessels.txt", 1e-5, func(w []string, at, speed geom.Vec3) *entity.Entity {
		e := b.launch(w[1], at.X, at.Y, at.Z)
		b.SetVelocity(e, speed)
		return e
	}, func(*entity.Entity) {})
	if compared < 80 {
		t.Errorf("only %d positions compared", compared)
	}
}

func TestBoatsWithoutGravity(t *testing.T) {
	b := newMeadow(t, nil)
	boat := b.launch("oak_boat", 0.5, 70, 0.5)
	boat.Set(b.known.noGravity, true)
	b.pass(20)
	near(t, "height", boat.Body.Pos.Y, 70)
}

// cartCageWatch is asked before something comes out of a spawner.
type cartCageWatch struct {
	Quiet
	at      []geom.BlockPos
	refuses bool
}

func (w *cartCageWatch) Planning(_ *tick.Level, _ geom.Vec3, _ registry.ID, why Reason, by *geom.BlockPos) (bool, bool) {
	w.at = append(w.at, *by)
	return !w.refuses, false
}

func TestSpawnerCarts(t *testing.T) {
	b, _ := newRealLab(t, 4)
	b.env.Sky = &testSky{}
	b.place(-32, 60, -32, 31, 63, 31, "grass_block")
	b.light(60)
	listener := &cartCageWatch{}
	b.env.Listener = listener
	data := nbt.NewCompound().Put("SpawnData", nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", "minecraft:cow").PutBool("NoAI", true))).
		Put("Delay", int16(5)).Put("SpawnCount", int16(3)).Put("MinSpawnDelay", int16(10)).Put("MaxSpawnDelay", int16(10))
	cart := b.launch("minecart", 0.5, 64, 0.5)
	x := cart.Logic.(*Cart)
	x.cage = cage.Read(data)
	cows := func() (n int) {
		for e := range b.rooms[0].ents.All() {
			if b.Types.Info(e.Type).Key == "minecraft:cow" {
				n++
			}
		}
		return n
	}
	delay := func() int32 { n, _ := b.Save(cart).Int32("Delay"); return n }
	p, _ := b.join("Anna", 20.5, 64, 0.5)
	b.pass(20)
	equal(t, "waits while nobody is near", [2]any{delay(), cows()}, [2]any{int32(5), 0})
	x.cage.Players = 0
	b.pass(2)
	equal(t, "waits for nobody", delay(), 5)
	x.cage.Players = -1 // measured: everybody counts then
	b.pass(2)
	equal(t, "waits no longer", delay(), 3)
	x.cage.Players = 5 // measured on Paper: blocks count from the middle of the one it is in
	b.Move(p.Entity, at(b, 0.5, 69.4, 0.5))
	b.pass(1)
	equal(t, "somebody is above", delay(), 2)
	p.Unnoticed = true
	b.pass(2)
	equal(t, "somebody does not count", delay(), 2)
	p.Unnoticed = false
	b.Move(p.Entity, at(b, 0.5, 69.6, 0.5))
	b.pass(2)
	equal(t, "somebody is too far above", delay(), 2)
	x.cage = cage.Read(data)
	b.Move(p.Entity, at(b, 10.5, 64, 0.5))
	b.SetMode(p, Spectator)
	b.pass(20)
	equal(t, "waits for more than a spectator", delay(), 5)
	b.SetMode(p, Survival)
	b.rules.off["minecraft:spawner_blocks_work"] = true
	b.pass(20)
	equal(t, "waits because of the rule", delay(), 5)
	delete(b.rules.off, "minecraft:spawner_blocks_work")
	listener.refuses = true
	b.pass(6)
	equal(t, "asks for each one", len(listener.at), 3)
	equal(t, "where it is", listener.at[0], geom.BlockPos{Y: 64})
	equal(t, "a plugin wants no cows", [2]any{delay(), cows()}, [2]any{int32(10), 0})
	listener.refuses = false
	b.until("cows", 400, func() bool { return cows() >= 6 })
	b.quiet()
	b.pass(100)
	equal(t, "cows are enough", cows(), 6)
	flames := count[*out.WorldEvent](b.audience.near)
	equal(t, "flames without a birth", flames, 0)
}

func TestSpawnerCartsOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			saved := nbt.NewCompound().Put("id", "minecraft:spawner_minecart").Put("Pos", nbt.NewList(nbt.Double, 0.5, 64.0, 0.5)).Put("Delay", int16(3)).Put("MinSpawnDelay", int16(30)).
				Put("SpawnData", nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", "minecraft:armor_stand")))
			cart, err := b.Load(saved)
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Enter(cart, b.level); err != nil {
				t.Fatal(err)
			}
			b.join("Anna", 3.5, 64, 3.5)
			b.quiet()
			b.pass(200)
			if b.shown("JUMP") == 0 || b.shown("SILVERFISH_MERGE_ANIM") != 0 {
				t.Errorf("clients hear of %d rests and %d mobs", b.shown("JUMP"), b.shown("SILVERFISH_MERGE_ANIM"))
			}
			stands := 0
			for e := range b.rooms[0].ents.All() {
				if _, ok := e.Logic.(*Stand); ok {
					stands++
				}
			}
			if stands == 0 {
				t.Error("no armor stands")
			}
			now := b.Save(cart)
			for name, want := range map[string]int32{"MinSpawnDelay": 30, "MaxSpawnDelay": 800, "SpawnCount": 4, "MaxNearbyEntities": 6, "RequiredPlayerRange": 16, "SpawnRange": 4} {
				if n, ok := now.Int32(name); !ok || n != want {
					t.Errorf("%s is %d, want %d", name, n, want)
				}
			}
			if list, _ := now.List("SpawnPotentials"); list == nil || len(list.Items) != 1 {
				t.Errorf("the list of beings is %v", list)
			}
			b.quiet()
			for range 200 {
				if e, _ := b.Uncage(b.level, geom.BlockPos{Y: 64}, &Caged{Being: nbt.NewCompound().Put("id", "minecraft:pig"), Reach: 4, Crowd: 9, Why: FromCage}); e != nil {
					break
				}
			}
			equal(t, "clients see a pig come out", b.shown("SILVERFISH_MERGE_ANIM"), 1)
			equal(t, "eyes of a boat", b.Types.Info(b.Types.ID("minecraft:oak_boat")).Eye, 0.5625)
			b.Hurt(cart, b.Damage("minecraft:cactus"), 100)
			items, _ := b.things()
			equal(t, "leaves", items["minecraft:minecart"], 1)
		})
	}
}
