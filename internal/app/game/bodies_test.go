package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Lit TNT that a command or a plugin takes to another dimension goes off there.
func TestTntGoesOffInOtherWorlds(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, h *host) {
		const nether = "minecraft:the_nether"
		r.must("execute in minecraft:the_nether run forceload add 0 0")
		r.until("the Nether", func() bool {
			return strings.Contains(r.run("execute in minecraft:the_nether if loaded 8 100 8"), "passed")
		})
		for name, sends := range map[string]func(e *entity.Entity){
			"a command": func(*entity.Entity) { r.must("execute in minecraft:the_nether run tp @e[type=tnt] 8 100 8") },
			"a plugin": func(e *entity.Entity) {
				there := int32(r.landNamed(nether).level.Index)
				r.do(func() {
					if ok, err := h.core.EntityTeleport(int32(e.ID), plugapi.Loc{W: there, X: 8, Y: 100, Z: 8}, "PLUGIN", 0); !ok || err != nil {
						t.Errorf("no way to the Nether: %v", err)
					}
				})
			},
		} {
			r.must("summon minecraft:tnt 8 100 8 {fuse:40,NoGravity:1b}")
			sends(r.those("minecraft:overworld", "minecraft:tnt")[0])
			if n := len(r.those(nether, "minecraft:tnt")); n != 1 {
				t.Fatalf("%d pieces of TNT arrived through %s", n, name)
			}
			r.until("the explosion of what came through "+name, func() bool { return len(r.those(nether, "minecraft:tnt")) == 0 })
		}
	})
}

func TestThingsFeelBlocksInEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		is := func(p, name string) bool {
			t.Helper()
			return strings.Contains(r.run("execute if block "+p+" minecraft:"+name), "passed")
		}
		height := func(name string) (y float64) {
			e := r.being(key.Key(name))
			r.do(func() { y = e.Body.Pos.Y - float64(at.Y) })
			return y
		}
		r.must("gamerule minecraft:mob_griefing false")

		// A column of bubbles between walls of glass.
		r.must("fill " + place(4, -1, 3) + " " + place(6, 7, 5) + " minecraft:glass")
		r.must("setblock " + place(5, -1, 4) + " minecraft:soul_sand")
		r.must("fill " + place(5, 0, 4) + " " + place(5, 7, 4) + " minecraft:water")
		r.until("bubbles", func() bool { return is(place(5, 7, 4), "bubble_column") })
		r.must(fmt.Sprintf("summon minecraft:tnt %d %d %d {fuse:1000}", at.X+5, at.Y+1, at.Z+4))
		a.wait(40)
		if y := height("tnt"); y < 6 {
			t.Errorf("bubbles lift TNT only %v blocks", y)
		}
		r.must("kill @e[type=tnt]")

		// A cobweb holds sand, and sand presses a plate.
		r.must("setblock " + place(-3, 5, 2) + " minecraft:cobweb")
		r.must("summon minecraft:falling_block " + place(-3, 5, 2) + ` {BlockState:{Name:"minecraft:sand"},Time:1,NoGravity:0b}`)
		a.wait(20)
		if y := height("falling_block"); y < 4 {
			t.Errorf("sand falls through a cobweb down to %v", y)
		}
		r.must("kill @e[type=falling_block]")
		r.must("setblock " + place(-3, 0, 4) + " minecraft:oak_pressure_plate")
		r.must("summon minecraft:tnt " + place(-3, 1, 4) + " {fuse:1000}")
		a.wait(20)
		if !is(place(-3, 0, 4), "oak_pressure_plate[powered=true]") {
			t.Error("TNT does not press a plate")
		}
		r.must("kill @e[type=tnt]")

		// Whirlpools sink boats.
		r.must("fill " + place(-7, 0, -6) + " " + place(-1, 3, -1) + " minecraft:glass")
		r.must("fill " + place(-6, 0, -5) + " " + place(-2, 2, -2) + " minecraft:water")
		r.must("fill " + place(-6, -1, -5) + " " + place(-2, -1, -2) + " minecraft:magma_block")
		r.must("fill " + place(-6, 3, -5) + " " + place(-2, 3, -2) + " minecraft:air")
		r.until("a whirlpool", func() bool { return is(place(-4, 2, -3), "bubble_column[drag=true]") })
		r.must("summon minecraft:oak_boat " + place(-4, 3, -3))
		a.wait(30)
		if y := height("oak_boat"); y < 2 {
			t.Errorf("the boat is at %v at once", y)
		}
		r.must("summon minecraft:pig " + place(-4, 5, -3) + " {NoAI:1b,Tags:[rider]}")
		r.must("ride @e[tag=rider,limit=1] mount @e[type=oak_boat,limit=1]")
		pig := r.being("pig")
		r.until("the pig to swim", func() (alone bool) {
			r.do(func() { alone = pig.Vehicle == 0 })
			return alone
		})

		// The command lets more ride than have room.
		r.must("summon minecraft:minecart " + place(3, 0, 1) + " {Tags:[full]}")
		for _, name := range []string{"first", "second"} {
			r.must("summon minecraft:cow " + place(3, 0, 1) + " {NoAI:1b,Tags:[" + name + "]}")
			r.must("ride @e[tag=" + name + ",limit=1] mount @e[tag=full,limit=1]")
		}
		r.must("kill @e[tag=full]")
		r.must("kill @e[type=cow]")

		// Who sat low in a boat does not end up in the ground when it breaks.
		r.must("summon minecraft:oak_boat " + place(3, 0, 1) + " {Tags:[low]}")
		r.must("summon minecraft:husk " + place(3, 0, 1) + " {NoAI:1b,NoGravity:1b}")
		r.must("ride @e[type=husk,limit=1] mount @e[tag=low,limit=1]")
		a.wait(5)
		sat := height("husk")
		r.must("kill @e[tag=low]")
		a.wait(5)
		if stands := height("husk"); sat >= 0 || stands < 0 {
			t.Errorf("a husk sits at %v in a boat, and stands at %v without it", sat, stands)
		}
		r.must("kill @e[type=husk]")

		// Fields and nests.
		r.must("kill @e[type=pig]")
		r.must("setblock " + place(3, -1, -3) + " minecraft:farmland[moisture=7]") // a dry one may turn into dirt by itself
		for range 6 {
			r.must("summon minecraft:cow " + place(3, 6, -3))
		}
		a.wait(40)
		if !is(place(3, -1, -3), "farmland") {
			t.Error("cows trample a field although they may not")
		}
	})
}

// TestCommandsTakeNobodyOutOfAFall: whoever has fallen before /tp is hurt on the ground all the same, unless a plugin that hears of it forgives the
// fall.
func TestCommandsTakeNobodyOutOfAFall(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	hits, forgives := hear[event.EntityDamage](h, nil), false
	hear(h, func(e *event.PlayerTeleport) {
		if forgives {
			if err := h.core.EntitySetNumber(e.P, uint16(plugapi.NumFallen), 0); err != nil {
				t.Error(err)
			}
		}
	})
	a := r.join("Alice")
	alice, cow := a.person().body, r.put("minecraft:cow", geom.Vec3{X: 5, Y: 4, Z: 5})
	const deep = 10.8
	falls := func(line string, player, other float64) {
		alice.Fallen = deep
		entities.SetFallen(cow, deep)
		r.commands.Run(r.commands.ConsoleSource(false), line)
		if x, y := alice.Fallen, entities.Fallen(cow); x != player || y != other || alice.Body.Pos.X != 8.5 {
			t.Errorf("after %q Alice at %v has fallen %v blocks, not %v, and a cow %v, not %v", line, alice.Body.Pos, x, player, y, other)
		}
	}
	r.do(func() {
		forgives = true
		falls("tp @e 8 4 8", 0, deep)
		forgives = false
		falls("tp @e 8 4 8", deep, deep)
	})
	a.confirm()
	a.push(in.Move{Pos: a.at(), HasPos: true, OnGround: true}, in.TickEnd{})
	r.until("the end of the fall", func() (hurt bool) {
		r.do(func() {
			hurt = slices.ContainsFunc(*hits, func(e event.EntityDamage) bool { return e.ID == int32(alice.ID) && e.Damage == 7 })
		})
		return hurt
	})
}

// TestTheDeadStayWhereTheyAre sends somebody away who has been on the screen of the dead for a while. Its client would take a journey to another
// world for a new life.
func TestTheDeadStayWhereTheyAre(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	alice := a.person().body
	for _, world := range []key.Key{overworld, theNether} {
		at := a.at()
		r.run("kill Alice")
		r.until("the body to go", func() (gone bool) {
			r.do(func() { gone = alice.Removed != entity.Alive })
			return gone
		})
		a.settle()
		a.read()
		a.got = nil
		r.run(fmt.Sprintf("execute in %s run tp Alice 3 4 3", world))
		a.settle()
		hears := has(a, func(*out.Respawn) bool { return true }) || has(a, func(*out.Position) bool { return true })
		if got := a.at(); got != at || hears {
			t.Errorf("sent to %s: Alice died at %v and is at %v, her client hears of it: %v", world, at, got, hears)
		}
		a.push(in.Respawn{})
		r.until("a new life", func() (alive bool) {
			r.do(func() { alive = !alice.Dead() && alice.Removed == entity.Alive })
			return alive
		})
		a.settle()
		r.run(fmt.Sprintf("execute in %s run tp Alice 3 4 3", world))
		a.settle()
		r.do(func() {
			if got := r.entities.Level(alice.Entity).Dim.Key; got != world {
				t.Errorf("the living Alice goes to %s, not to %s", got, world)
			}
		})
		r.run("execute in minecraft:overworld run tp Alice 8 4 8")
		a.settle()
	}
}

// TestTeleportsOfAFlyingCow teleports a cow that flies up, by commands and by a plugin that says it were one. It only goes on along the axes that
// a command names as offsets.
func TestTeleportsOfAFlyingCow(t *testing.T) {
	r, h := startWithPlugins(t, newDisk(testData()))
	cow := r.put("minecraft:cow", geom.Vec3{X: 8, Y: 9, Z: 8})
	r.do(func() {
		for _, way := range []struct {
			name string
			goes func() error
			want geom.Vec3
		}{
			{"a plugin", func() error {
				_, err := h.core.EntityTeleport(int32(cow.ID), plugapi.Loc{X: 8, Y: 11, Z: 8}, "COMMAND", 0)
				return err
			}, geom.Vec3{}},
			{"a command", func() error {
				r.commands.Run(r.commands.ConsoleSource(false), "tp @e[type=minecraft:cow] 8 11 8")
				return nil
			}, geom.Vec3{}},
			{"a command with offsets", func() error {
				r.commands.Run(r.commands.ConsoleSource(false), "execute as @e[type=minecraft:cow] at @s run tp @s ~ ~2 8")
				return nil
			}, geom.Vec3{X: 0.1}},
		} {
			r.entities.Move(cow, entities.Place{Level: r.main().level, Pos: geom.Vec3{X: 8, Y: 9, Z: 8}})
			r.entities.SetVelocity(cow, geom.Vec3{X: 0.1, Y: 0.4, Z: 0.2})
			if err := way.goes(); err != nil || cow.Body.Pos.Y != 11 || cow.Body.Vel != way.want {
				t.Errorf("%s: %v, it is at height %v with the speed %+v, want %+v", way.name, err, cow.Body.Pos.Y, cow.Body.Vel, way.want)
			}
		}
	})
}
