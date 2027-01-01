package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// inWindow counts an item among the first slots of the open window.
func (b bot) inWindow(name key.Key, slots int) (n int32) {
	list, id := b.Slots(), int32(b.k.data.ID("minecraft:item", name))
	for _, st := range list[:min(slots, len(list))] {
		if st.Item == id {
			n += st.Count
		}
	}
	return n
}

// TestCarts lets bots use vehicles that carry things, with a plugin that listens.
func TestCarts(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testCarts(t, version) })
	}
}

func testCarts(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	porter := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "porter.jar")
	if _, err := os.Stat(porter); err != nil {
		t.Skip("the plugin that loads vehicles is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "", porter)
	r := k.start(t, dir)
	alice, bob := r.join(client.Options{Name: "Alice"}), r.join(client.Options{Name: "Bob"})
	r.command("minecraft:gamerule minecraft:spawn_mobs false")
	r.command("minecraft:gamerule minecraft:fall_damage false") // /tp ends a flight, but no fall
	r.clears(alice)
	spot := alice.feet()
	at := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", spot.X+dx, spot.Y+dy, spot.Z+dz) }
	r.command("minecraft:tp Alice " + at(0, 0, 0))
	r.command("minecraft:tp Bob " + at(3, 0, 2))

	// A plugin fills a minecart and opens it. The clicks of Alice reach it.
	r.command("porter load Alice")
	r.says("Saw create CHEST_MINECART in world")
	r.says("Saw load CHEST 27 5 true true true")
	r.says("Saw still 5 5")
	r.says("Saw open CHEST_MINECART true")
	alice.until("the emeralds", func() bool { return alice.inWindow("minecraft:emerald", 27) == 7 })
	alice.must("take some", alice.Click(13, 0, client.QuickMove))
	alice.until("the rest", func() bool { return alice.inWindow("minecraft:emerald", 27) == 2 })

	// Bob looks into it, too, while it breaks. Nothing is doubled.
	cart := bob.sees("minecraft:chest_minecart")
	bob.must("open the minecart", bob.Meet(cart.ID))
	bob.until("the emeralds", func() bool { return bob.inWindow("minecraft:emerald", 27) == 2 })
	r.command("porter guard Alice")
	r.says("Saw guard true")
	hit := func(id int32) {
		time.Sleep(hitPause)
		alice.must("hit it", alice.Attack(id))
	}
	alice.must("close the window", alice.CloseWindow())
	r.command("minecraft:give Alice minecraft:diamond_sword")
	alice.until("the sword", func() bool { return alice.carries("minecraft:diamond_sword") == 1 })
	alice.holds("minecraft:diamond_sword")
	hit(cart.ID)
	r.says("Saw destroy CHEST_MINECART Alice")
	if _, ok := bob.Entity(cart.ID); !ok {
		t.Error("the minecart is gone although a plugin guards it")
	}
	r.command("porter guard Alice")
	r.says("Saw guard false")
	hit(cart.ID)
	bob.until("the end of the minecart", func() bool { _, ok := bob.Entity(cart.ID); return !ok })
	sum := func() int32 { return alice.carries("minecraft:emerald") + bob.carries("minecraft:emerald") }
	for end := time.Now().Add(patience); sum() != 7; time.Sleep(time.Second) {
		r.command("minecraft:tp @e[type=minecraft:item] Bob")
		if time.Now().After(end) {
			t.Fatalf("Alice has %d emeralds, Bob %d, around them is %+v, Bob is at %v", alice.carries("minecraft:emerald"), bob.carries("minecraft:emerald"), bob.near("minecraft:item"), bob.Position())
		}
	}

	// Hoppers of blocks and minecarts.
	r.command("porter hopper Alice")
	r.says("Saw hopper HOPPER 5 false")
	r.command("minecraft:setblock " + at(6, 1, 0) + " minecraft:hopper[facing=down]")
	r.command("minecraft:setblock " + at(6, 0, 0) + " minecraft:rail")
	r.command("minecraft:summon minecraft:chest_minecart " + at(6, 0, 0))
	r.says("Saw create CHEST_MINECART in world")
	r.command(`minecraft:setblock ` + at(6, 2, 0) + ` minecraft:chest{Items:[{Slot:0b,id:"minecraft:apple",count:3}]}`)
	r.says("Saw move APPLE BLOCK CHEST_MINECART BLOCK")

	// Rockets and what explodes.
	r.command("porter rocket Alice")
	r.says("Saw rocket 1 2 true")
	r.says("Saw burst FIREWORK_ROCKET")
	r.command("porter ball Alice")
	r.says("Saw ball 1.0 true")
	r.says("Saw ball 0.0 false true")
	r.says("Saw way true 10")
	r.says("Saw tnt 2.5 true")
	r.says("Saw prime TNT true true")
	r.command("porter bomb Alice")
	r.says("Saw bomb 2")
	r.says("Saw prime TNT_MINECART true false")

	// A rocket pulls Alice along who glides, and the plugin lets her keep it.
	r.command("minecraft:clear Alice")
	r.command("minecraft:give Alice minecraft:firework_rocket 3")
	alice.until("the rockets", func() bool { return alice.carries("minecraft:firework_rocket") == 3 })
	alice.holds("minecraft:firework_rocket")
	r.command("porter wings Alice")
	r.command("minecraft:tp Alice " + at(0, 90, 0))
	alice.until("the height", func() bool { return alice.Position().Y > float64(spot.Y)+30 })
	time.Sleep(200 * time.Millisecond)
	alice.must("spread the wings", alice.Glide())
	time.Sleep(200 * time.Millisecond)
	alice.must("use a rocket", alice.Use())
	r.says("Saw boost Alice FIREWORK_ROCKET HAND Alice")
	r.says("Saw launch FIREWORK_ROCKET Alice in world")
	bob.until("the rocket high above", func() bool { return len(bob.near("minecraft:firework_rocket")) == 1 })
	if n := alice.carries("minecraft:firework_rocket"); n != 3 {
		t.Errorf("Alice has %d rockets left", n)
	}
	r.command("minecraft:tp Alice " + at(0, 0, 0))
	alice.until("the ground", func() bool { return alice.Position().Y < float64(spot.Y)+1 })

	// Alice puts a boat with a chest down, rides it, and takes it along when she leaves.
	r.command("minecraft:kill @e[type=!player]")
	r.command("minecraft:clear Alice")
	r.command("minecraft:give Alice minecraft:oak_chest_boat")
	alice.until("the boat", func() bool { return alice.carries("minecraft:oak_chest_boat") == 1 })
	alice.holds("minecraft:oak_chest_boat")
	alice.must("look down", alice.Aim(geom.Vec3{X: float64(spot.X) + 0.5, Y: float64(spot.Y), Z: float64(spot.Z) - 1.5}, 0))
	alice.must("use the boat", alice.Use())
	r.says("Saw place OAK_CHEST_BOAT Alice GRASS_BLOCK UP HAND")
	alice.sees("minecraft:oak_chest_boat")
	r.command("minecraft:kill @e[type=!player]")
	alice.until("an empty field", func() bool { return len(alice.near("minecraft:oak_chest_boat")) == 0 })
	r.command("minecraft:summon minecraft:oak_chest_boat " + at(0, 0, 2) + ` {Items:[{Slot:3b,id:"minecraft:diamond",count:4}]}`)
	boat := alice.sees("minecraft:oak_chest_boat")
	alice.must("get in", alice.Meet(boat.ID))
	alice.until("the seat", func() bool { return alice.Riding() == boat.ID })
	alice.Close()
	bob.until("the empty place", func() bool { return len(bob.near("minecraft:oak_chest_boat")) == 0 })
	alice = r.join(client.Options{Name: "Alice"})
	alice.until("the seat again", func() bool { return alice.Riding() != 0 })
	bob.until("the boat", func() bool { return len(bob.near("minecraft:oak_chest_boat")) == 1 })
	r.stop()
	if regexp.MustCompile(`\[missing\]`).MatchString(r.output()) {
		t.Error("the plugin called something that is missing")
	}
	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	alice.until("the seat after a restart", func() bool { return alice.Riding() != 0 })
	alice.must("open the boat", alice.OpenVehicle())
	alice.until("the diamonds", func() bool { return alice.inWindow("minecraft:diamond", 27) == 4 })
	r.stop()
}
