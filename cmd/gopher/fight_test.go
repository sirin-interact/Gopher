package main

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

const orbsReach = 16.0

// tookOrbs ignores the orbs that others have left far away.
func (b bot) tookOrbs() bool {
	orbs := b.near("minecraft:experience_orb")
	return len(orbs) == 0 || distance(orbs[0].Pos, b.Position()) > orbsReach
}

const sight = 48.0

// sees waits for something near, because animals that have come by themselves may stand far away.
func (b bot) sees(name key.Key) client.Entity {
	b.t.Helper()
	near := func() []client.Entity {
		at := b.Position()
		return slices.DeleteFunc(b.near(name), func(e client.Entity) bool { return distance(e.Pos, at) > sight })
	}
	b.until("a "+string(name), func() bool { return len(near()) > 0 })
	list := near()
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
	r.clears(alice)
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
		r.command(fmt.Sprintf("minecraft:tp %s %.1f %d %.1f", b.Name(), x, spot.Y, z))
		b.until("the new place", func() bool { at := b.Position(); return math.Abs(at.X-x) < 0.1 && math.Abs(at.Z-z) < 0.1 })
	}
	stand(alice, 0, 0)
	stand(bob, 2, 0)
	alice.seesPlayer(bob.Position())

	r.command("minecraft:give Alice minecraft:diamond_sword")
	alice.collects("minecraft:diamond_sword", 1)
	foe := alice.sees("minecraft:player")
	alice.must("hit Bob", alice.Attack(foe.ID))
	bob.until("the pain", func() bool { return bob.Health() < 20 })
	r.command("minecraft:effect give Bob minecraft:instant_health 1 10")
	bob.until("health", func() bool { return bob.Health() == 20 })

	stand(bob, 30, 0)
	x, z := middle(4, 0)
	r.command(fmt.Sprintf("minecraft:summon minecraft:zombie %.1f %d %.1f {IsBaby:0b,equipment:{head:{id:\"minecraft:leather_helmet\",count:1}}}", x, spot.Y, z))
	zombie := alice.sees("minecraft:zombie")
	alice.until("a hit of the zombie", func() bool { return alice.Health() < 20 })
	alice.slays(zombie)
	alice.until("experience", alice.tookOrbs)

	r.command("minecraft:clear Alice")
	r.command("minecraft:give Alice minecraft:bow")
	r.command("minecraft:give Alice minecraft:arrow 16")
	alice.collects("minecraft:arrow", 16)
	stand(alice, 0, 0)
	r.command(fmt.Sprintf("minecraft:summon minecraft:pig %.1f %d %.1f {NoAI:1b}", x+4, spot.Y, z))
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

	r.command("minecraft:kill @e[type=item]")
	r.command(fmt.Sprintf("minecraft:summon minecraft:oak_boat %.1f %d %.1f", x-2, spot.Y, z))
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
	r.command("minecraft:kill @e[type=!player]")
	alice.until("an empty field", func() bool { return len(alice.near("minecraft:oak_boat", "minecraft:zombie", "minecraft:pig")) == 0 })

	r.command("minecraft:kill Alice")
	alice.until("death", func() bool { return alice.Health() == 0 })
	alice.until("a new life", func() bool { return alice.Health() == 20 })
	alice.must("come back", alice.Ready(soon(r.T)))
}

// TestFightsWithPlugins repeats the fight in a server with the plugins of the gate and one that tells what it sees.
func TestFightsWithPlugins(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) {
			k, jars := gateFolder(t, version)
			witness := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "witness.jar")
			if _, err := os.Stat(witness); err != nil {
				t.Skip("the test plugins are not built")
			}
			testFightsWithPlugins(t, k, witness, jars)
		})
	}
}

func testFightsWithPlugins(t *testing.T, k *kit, witness, jars string) {
	plugins := []string{witness}
	for _, p := range gate {
		plugins = append(plugins, filepath.Join(jars, p.jar+".jar"))
	}
	r := k.start(t, k.pluginFolder(t, nightRules, plugins...))
	alice, bob := r.join(client.Options{Name: "Alice"}), r.join(client.Options{Name: "Bob"})
	r.command("minecraft:gamerule minecraft:spawn_mobs false")
	r.command("minecraft:time set noon")
	r.clears(alice)
	fight(r, alice, bob)
	for _, seen := range []string{
		"Alice hit Bob by ENTITY_ATTACK hard", "ZOMBIE appear by COMMAND", "ZOMBIE target Alice by CLOSEST_PLAYER", "ZOMBIE hit Alice by ENTITY_ATTACK hard",
		"ZOMBIE die of Alice", "Alice shoot BOW with 1.0", "ARROW leave Alice", "ARROW land in PIG", "ARROW hit PIG by PROJECTILE hard", "PIG die of Alice", "Alice use OAK_BOAT",
		"Alice enter OAK_BOAT", "OAK_BOAT move", "Alice leave OAK_BOAT", "the player Alice die",
	} {
		r.says("Saw " + seen)
	}
	if n := alice.carries("minecraft:emerald"); n != 0 {
		t.Errorf("Alice has kept %d emeralds after her death", n)
	}

	// A plugin forbids hits, and lets a player shoot and a zombie hunt.
	spot := alice.feet()
	r.command(fmt.Sprintf("minecraft:tp Bob %d %d %d", spot.X+2, spot.Y, spot.Z))
	alice.seesPlayer(geom.Vec3{X: float64(spot.X) + 2.5, Y: float64(spot.Y), Z: float64(spot.Z) + 0.5})
	r.command("witness peace Alice")
	r.says("Saw the end of peace")
	alice.must("hit Bob", alice.Attack(alice.sees("minecraft:player").ID))
	time.Sleep(time.Second)
	if h := bob.Health(); h != 20 {
		t.Errorf("Bob has %v health after a hit that a plugin forbids", h)
	}
	r.command(fmt.Sprintf("minecraft:summon minecraft:zombie %d %d %d {IsBaby:0b,equipment:{head:{id:\"minecraft:leather_helmet\",count:1}}}", spot.X-3, spot.Y, spot.Z))
	alice.sees("minecraft:zombie")
	r.command("witness war Alice")
	r.command("witness sic Bob")
	r.says("Saw ZOMBIE target Bob by CUSTOM")
	r.says("Saw ZOMBIE hunt Bob")
	r.command("witness shoot Alice")
	r.says("Saw ARROW belong to Alice")
	bob.until("the hunter", func() bool { return bob.Health() < 20 })

	// It also decides how much a hit costs.
	r.command("minecraft:kill @e[type=minecraft:zombie]")
	r.command("minecraft:effect give Bob minecraft:instant_health 1 3")
	bob.until("health", func() bool { return bob.Health() == 20 })
	spot = alice.feet()
	r.command(fmt.Sprintf("minecraft:tp Bob %d %d %d", spot.X+2, spot.Y, spot.Z))
	alice.seesPlayer(geom.Vec3{X: float64(spot.X) + 2.5, Y: float64(spot.Y), Z: float64(spot.Z) + 0.5})
	r.command("witness strength 7")
	time.Sleep(time.Second) // the last hit protects him for a moment
	alice.must("hit Bob harder", alice.Attack(alice.sees("minecraft:player").ID))
	bob.until("as much harm as a plugin wants", func() bool { return bob.Health() <= 14 && bob.Health() >= 12.9 }) // he heals quickly
	(&evening{running: r}).end()
}

// clears takes everything out of the world but the players. Beings that die where the world stands still stay there.
func (r *running) clears(b bot) {
	r.Helper()
	at := b.Position()
	const moves = 72 // blocks around a player in which chunks are simulated
	left := func(e client.Entity) bool {
		return e.Type != "minecraft:player" && math.Abs(e.Pos.X-at.X) < moves && math.Abs(e.Pos.Z-at.Z) < moves
	}
	r.command("minecraft:gamerule minecraft:mob_drops false")
	r.command("minecraft:kill @e[type=!player]")
	time.Sleep(2 * time.Second)
	b.until("an empty field", func() bool {
		if !slices.ContainsFunc(b.Entities(), left) {
			return true
		}
		r.command("minecraft:kill @e[type=!player]") // also what is left of slimes
		time.Sleep(time.Second)
		return false
	})
	r.command("minecraft:gamerule minecraft:mob_drops true")
}

const (
	siegePlayers = 100
	siegeRow     = 10
	siegeGap     = 96 // blocks between two players, so that everybody has monsters of its own
)

// TestSiege spreads a hundred bots over the land, lets the night fill it with as many mobs as may live there, and wants the ticks
// to stay short while everybody fights.
func TestSiege(t *testing.T) {
	seconds, err := strconv.Atoi(os.Getenv("GOPHER_PERF"))
	if err != nil {
		t.Skip("GOPHER_PERF is not set")
	}
	k := endToEnd(t, newest())
	length := max(time.Duration(seconds)*time.Second, time.Minute)
	r := k.start(t, k.folder(t, nightRules+"max-players=200\nview-distance=10\nsimulation-distance=10\n"))
	r.command("time set midnight")
	r.command("gamerule minecraft:advance_time false")
	ctx, cancel := context.WithTimeout(t.Context(), length+5*time.Minute)
	defer cancel()
	bots := exec.CommandContext(ctx, "go", "run", "../../tools/bots", "-pack", k.pack(), "-addr", r.addr, "-count", strconv.Itoa(siegePlayers), "-radius", "20",
		"-time", (length + time.Minute).String(), "-do", "walk,fight,watch,fight,dig,fight,place,fight,click,fight,chat")
	var page bytes.Buffer
	bots.Stdout, bots.Stderr = &page, &page
	if err := bots.Start(); err != nil {
		t.Fatal(err)
	}
	r.says(fmt.Sprintf("Bot%d joined the game", siegePlayers))
	time.Sleep(5 * time.Second)
	for i := range siegePlayers {
		x, z := (i%siegeRow-siegeRow/2)*siegeGap, (i/siegeRow-siegeRow/2)*siegeGap
		r.command(fmt.Sprintf("tp Bot%d %d -60 %d", i+1, x, z))
		r.command(fmt.Sprintf("spawnpoint Bot%d %d -60 %d", i+1, x, z))
	}
	census := regexp.MustCompile(`(?m)^.*effect.* to (\d+) targets.*$`)
	for end := time.Now().Add(length + 30*time.Second); time.Now().Before(end); time.Sleep(30 * time.Second) {
		r.command("effect give @e[type=!player,type=!item,type=!experience_orb,type=!arrow] minecraft:luck 1 0 true")
		t.Logf("beings: %s", census.FindStringSubmatch(r.expect(census, patience))[1])
	}
	err = bots.Wait()
	// Not everybody gets where it wants to go at night, but nobody may lose the connection.
	if t.Logf("%s", &page); err != nil && !strings.Contains(page.String(), "attempts to walk failed") || strings.Contains(page.String(), "bots: lost") {
		t.Error(err)
	}
	r.stop()
	r.checkTicks(25*time.Millisecond, 3)
}
