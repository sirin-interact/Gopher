package main

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	nightRules = "difficulty=normal\n"
	nightLimit = 90 * time.Second
	hitPause   = 700 * time.Millisecond // between two strong hits with a sword
)

var monsters = []key.Key{"minecraft:zombie", "minecraft:skeleton", "minecraft:creeper", "minecraft:spider", "minecraft:enderman", "minecraft:slime"}

// near lists the entities of a type around a bot, the closest first.
func (b bot) near(types ...key.Key) []client.Entity {
	at := b.Position()
	list := slices.DeleteFunc(b.Entities(), func(e client.Entity) bool { return !slices.Contains(types, e.Type) })
	slices.SortFunc(list, func(x, y client.Entity) int {
		if distance(x.Pos, at) < distance(y.Pos, at) {
			return -1
		}
		return 1
	})
	return list
}

func (b bot) sees(name key.Key) client.Entity {
	b.t.Helper()
	b.until("a "+string(name), func() bool { return len(b.near(name)) > 0 })
	list := b.near(name)
	if len(list) == 0 {
		b.t.Fatalf("the %s has gone again", name)
	}
	return list[0]
}

// slays hits an entity until it is gone, and follows it when it is pushed away.
func (b bot) slays(e client.Entity) {
	b.t.Helper()
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(hitPause) {
		now, ok := b.Entity(e.ID)
		if !ok {
			return
		}
		at := b.Position()
		if far := math.Hypot(now.Pos.X-at.X, now.Pos.Z-at.Z); far > 2.5 {
			share := (far - 1.5) / far
			b.walk(at.X+(now.Pos.X-at.X)*share, at.Z+(now.Pos.Z-at.Z)*share)
		}
		// It may die or run away in this moment.
		_ = b.Attack(e.ID)
		if err := b.Err(); err != nil {
			b.t.Fatal(err)
		}
	}
	b.t.Fatalf("%s does not kill %+v", b.Name(), e)
}

// TestFights lets bots fight each other and mobs in the complete server.
func TestFights(t *testing.T) { eachVersion(t, testFights) }

func testFights(t *testing.T, k *kit) {
	dir := k.folder(t, nightRules)
	r := k.start(t, dir)
	recording := filepath.Join(t.TempDir(), "alice.capture")
	tape, err := capture.Create(recording, k.data.Version.Protocol)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tape.Close() })
	alice, bob := r.join(client.Options{Name: "Alice", Record: tape.Record}), r.join(client.Options{Name: "Bob"})
	r.command("gamerule minecraft:spawn_mobs false")
	r.command("time set noon")
	r.command("gamerule minecraft:mob_drops false")
	r.command("kill @e[type=!player]")
	time.Sleep(2 * time.Second)
	alice.until("an empty field", func() bool {
		if !slices.ContainsFunc(alice.Entities(), func(e client.Entity) bool { return e.Type != "minecraft:player" }) {
			return true
		}
		r.command("kill @e[type=!player]") // also what is left of slimes
		time.Sleep(time.Second)
		return false
	})
	r.command("gamerule minecraft:mob_drops true")
	fight(r, alice, bob)

	// Mobs with everything they have come back after a restart.
	r.command(`summon minecraft:cow ~ ~ ~ {CustomName:"Rosie",PersistenceRequired:1b,Health:7.0f,active_effects:[{id:"minecraft:speed",amplifier:1b,duration:-1}]}`)
	r.command("save-all flush")
	r.says("Saved the game")
	r.stop()
	if err := tape.Close(); err != nil {
		t.Fatal(err)
	}
	k.showToGame(t, recording)

	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	alice.sees("minecraft:cow")

	// At night monsters come by themselves, and vanish at noon in a peaceful world.
	r.command("gamerule minecraft:spawn_mobs true")
	r.command("time set midnight")
	r.command("gamemode creative Alice")
	for end := time.Now().Add(nightLimit); len(alice.near(monsters...)) == 0; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no monster appears at night")
		}
	}
	r.command("difficulty peaceful")
	alice.until("peace", func() bool { return len(alice.near(monsters...)) == 0 })
	r.stop()
}

// fight is what two players do with weapons, mobs and a boat.
func fight(r *running, alice, bob bot) {
	r.Helper()
	spot := alice.feet()
	middle := func(dx, dz float64) (x, z float64) { return float64(spot.X) + 0.5 + dx, float64(spot.Z) + 0.5 + dz }
	stand := func(b bot, dx, dz float64) {
		x, z := middle(dx, dz)
		r.command(fmt.Sprintf("tp %s %.1f %d %.1f", b.Name(), x, spot.Y, z))
		b.until("the new place", func() bool { at := b.Position(); return math.Abs(at.X-x) < 0.1 && math.Abs(at.Z-z) < 0.1 })
	}
	stand(alice, 0, 0)
	stand(bob, 2, 0)
	alice.seesPlayer(bob.Position())

	r.command("give Alice minecraft:diamond_sword")
	alice.collects("minecraft:diamond_sword", 1)
	foe := alice.sees("minecraft:player")
	alice.must("hit Bob", alice.Attack(foe.ID))
	bob.until("the pain", func() bool { return bob.Health() < 20 })
	r.command("effect give Bob minecraft:instant_health 1 10")
	bob.until("health", func() bool { return bob.Health() == 20 })

	stand(bob, 30, 0)
	x, z := middle(4, 0)
	r.command(fmt.Sprintf("summon minecraft:zombie %.1f %d %.1f {IsBaby:0b,equipment:{head:{id:\"minecraft:leather_helmet\",count:1}}}", x, spot.Y, z))
	zombie := alice.sees("minecraft:zombie")
	alice.until("a hit of the zombie", func() bool { return alice.Health() < 20 })
	alice.slays(zombie)
	alice.until("experience", func() bool { return len(alice.near("minecraft:experience_orb")) == 0 })

	r.command("clear Alice")
	r.command("give Alice minecraft:bow")
	r.command("give Alice minecraft:arrow 16")
	alice.collects("minecraft:arrow", 16)
	stand(alice, 0, 0)
	r.command(fmt.Sprintf("summon minecraft:pig %.1f %d %.1f {NoAI:1b}", x+4, spot.Y, z))
	pig := alice.sees("minecraft:pig")
	alice.until("the death of the pig", func() bool {
		now, alive := alice.Entity(pig.ID)
		if alive {
			alice.must("aim", alice.Aim(geom.Vec3{X: now.Pos.X, Y: now.Pos.Y + 0.5, Z: now.Pos.Z}, 1.5))
			alice.must("draw", alice.Use())
			time.Sleep(1200 * time.Millisecond)
			alice.must("shoot", alice.Release())
			time.Sleep(400 * time.Millisecond)
		}
		return !alive
	})

	r.command("kill @e[type=item]")
	r.command(fmt.Sprintf("summon minecraft:oak_boat %.1f %d %.1f", x-2, spot.Y, z))
	boat := alice.sees("minecraft:oak_boat")
	alice.must("get into the boat", alice.Meet(boat.ID))
	alice.until("a seat", func() bool { return alice.Riding() == boat.ID })
	to := geom.Vec3{X: boat.Pos.X, Y: boat.Pos.Y, Z: boat.Pos.Z + 0.4}
	alice.must("row", alice.Row(to))
	bob.until("the way of the boat", func() bool {
		b, ok := bob.Entity(boat.ID)
		return !ok || distance(b.Pos, to) < 0.05
	})
	alice.must("get off", alice.GetOff())
	alice.until("the shore", func() bool { return alice.Riding() == 0 })
	r.command("kill @e[type=!player]")
	alice.until("an empty field", func() bool { return len(alice.near("minecraft:oak_boat", "minecraft:zombie", "minecraft:pig")) == 0 })

	r.command("kill Alice")
	alice.until("death", func() bool { return alice.Health() == 0 })
	alice.until("a new life", func() bool { return alice.Health() == 20 })
}
