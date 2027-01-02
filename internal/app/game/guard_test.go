package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (c *client) digs(at geom.BlockPos) bool {
	c.r.Helper()
	before := c.r.block(at)
	c.push(in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up, Seq: 1})
	c.settle()
	return c.r.block(at) != before
}

func (c *client) builds(on geom.BlockPos) bool {
	c.r.Helper()
	who, above := c.person(), geom.BlockPos{X: on.X, Y: on.Y + 1, Z: on.Z}
	c.r.do(func() {
		who.screen.Inv.Set(who.body.Held, item.Stack{Item: itemOf(c.r.disk.data, "minecraft:stone"), Count: 5})
	})
	before := c.r.block(above)
	c.push(in.UseOn{Pos: on, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}, Seq: 1})
	c.settle()
	return c.r.block(above) != before
}

func TestSpawnProtection(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.SpawnProtection = 3 })
	alice, bob := r.join("Alice"), r.join("Bob")
	r.run("setworldspawn 8 4 8")
	for _, name := range []string{"Alice", "Bob"} {
		r.run("gamemode creative " + name)
		r.run("tp " + name + " 10.5 4 8.5")
	}
	alice.confirm()
	bob.confirm()
	near, edge, far := geom.BlockPos{X: 9, Y: 3, Z: 7}, geom.BlockPos{X: 11, Y: 3, Z: 9}, geom.BlockPos{X: 12, Y: 3, Z: 8}
	if !alice.digs(geom.BlockPos{X: 9, Y: 3, Z: 9}) {
		t.Error("the spawn is closed although there is no operator who could open it")
	}
	r.run("op Bob")
	alice.read()
	alice.got = nil
	for _, p := range []geom.BlockPos{near, edge} {
		if alice.digs(p) || alice.builds(p) {
			t.Errorf("a player changes %v near the spawn", p)
		}
		if !has(alice, func(m *out.BlockChange) bool { return m.Pos == p }) {
			t.Errorf("the client is not told what is at %v", p)
		}
	}
	if !alice.digs(far) || !alice.builds(geom.BlockPos{X: 12, Y: 3, Z: 9}) {
		t.Error("the protection is larger than its radius")
	}
	r.run("setblock 9 4 8 minecraft:chest")
	alice.push(in.UseOn{Pos: geom.BlockPos{X: 9, Y: 4, Z: 8}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}, Seq: 5})
	alice.settle()
	if has(alice, func(*out.OpenScreen) bool { return true }) {
		t.Error("a player opens a chest near the spawn")
	}
	if !bob.builds(near) || !bob.digs(edge) {
		t.Error("an operator cannot change the spawn")
	}
	r.run("deop Bob")
	if !alice.builds(edge) && !alice.builds(geom.BlockPos{X: 9, Y: 3, Z: 9}) && !alice.digs(geom.BlockPos{X: 10, Y: 3, Z: 9}) {
		t.Error("the spawn stays closed without operators")
	}
}

// TestWhyNobodyBuildsThere has a player click and hit blocks that it may not touch, before and since the game says why.
func TestWhyNobodyBuildsThere(t *testing.T) {
	for _, protocol := range []int32{protocol26_1 - 1, protocol26_1} {
		data := testData()
		data.Version.Protocol = protocol
		r := start(t, newDisk(data), func(o *Options) { o.SpawnProtection = 1 })
		alice, bob := r.join("Alice"), r.join("Bob")
		for _, line := range []string{"op Bob", "setworldspawn 8 4 8", "worldborder center 8 8", "worldborder set 8", "gamemode creative Alice", "gamemode creative Bob", "tp Alice 10.5 4 8.5", "tp Bob 10.5 4 8.5"} {
			r.run(line)
		}
		alice.confirm()
		bob.confirm()
		protected, beyond, free := geom.BlockPos{X: 9, Y: 3, Z: 8}, geom.BlockPos{X: 13, Y: 3, Z: 8}, geom.BlockPos{X: 10, Y: 3, Z: 10}
		near, far := `{translate:"build.spawn_protection",color:"red",with:["9, 3, 8"]}`, `{translate:"build.tooHigh",color:"red",with:[63]}`
		for _, c := range []struct {
			who  *client
			at   geom.BlockPos
			digs bool
			says string
		}{
			{alice, protected, false, near}, {alice, protected, true, near},
			{alice, beyond, false, far}, {alice, beyond, true, ""}, {alice, free, false, ""},
			{bob, beyond, false, far}, {bob, protected, false, ""},
		} {
			if protocol < protocol26_1 {
				c.says = ""
			}
			c.who.read()
			c.who.got = nil
			if c.digs {
				c.who.digs(c.at)
			} else {
				c.who.builds(c.at)
			}
			var said []string
			for _, m := range c.who.read() {
				if m, ok := m.(*out.SystemChat); ok && m.ActionBar {
					said = append(said, plain(m.Text))
				}
			}
			if got := strings.Join(said, " "); got != c.says {
				t.Errorf("%d, %v, digs: %v: reads %s instead of %s", protocol, c.at, c.digs, got, c.says)
			}
			if shown := has(c.who, func(m *out.BlockChange) bool { return m.Pos == c.at }); c.digs && shown != (c.says == "") {
				t.Errorf("%d, %v: the block that stays is shown again: %v", protocol, c.at, shown)
			}
		}
	}
}

func TestSignsNearTheSpawn(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		alice := r.join("Alice")
		r.join("Bob")
		r.must("setworldspawn 8 4 8")
		r.must("op Bob")
		r.must("tp Alice 10.5 4 8.5")
		alice.confirm()
		sign, chest := geom.BlockPos{X: 9, Y: 4, Z: 8}, geom.BlockPos{X: 9, Y: 4, Z: 9}
		r.must("setblock 9 4 8 minecraft:oak_sign")
		r.must("setblock 9 4 9 minecraft:chest")
		who := alice.person()
		r.do(func() {
			r.opt.SpawnProtection = 3
			for _, open := range []bool{false, true} {
				r.main().settings.OpenSigns = open
				if closed := r.untouchable(who, &in.UseOn{Pos: sign, Face: geom.Up}); closed == open {
					t.Errorf("the owner opens signs: %v, and Alice may not touch one: %v", open, closed)
				}
				if !r.untouchable(who, &in.UseOn{Pos: chest, Face: geom.Up}) {
					t.Error("Alice may touch a chest near the spawn")
				}
			}
		})
	})
}

func TestSpawnProtectionOfOtherWorlds(t *testing.T) {
	r, _ := startWithAtlas(t)
	r.do(func() { r.opt.SpawnProtection = 16 })
	a := r.join("Alice")
	r.join("Bob")
	r.run("op Bob")
	who := a.person()
	r.do(func() {
		if r.mayTouch(who.body, r.levels.info.Spawn) {
			t.Error("the first world is open")
		}
		if l := r.landNamed("minecraft:the_nether"); r.protects(l.level, who.body, r.levels.info.Spawn) {
			t.Error("the nether is closed")
		}
	})
}

// TestTheWorldEnds is about the border of the world and the size that the settings allow.
func TestTheWorldEnds(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) {
		o.World = func(key.Key, string) World {
			w := usualWorld()
			w.Radius = 20
			return w
		}
	})
	a := r.join("Alice")
	if wall := last[*out.Border](a); wall.MaxSize != 20 {
		t.Errorf("clients believe that the world is %d blocks large", wall.MaxSize)
	}
	r.run("gamemode creative Alice")
	r.run("tp Alice 18.5 4 8.5")
	a.confirm()
	if !a.digs(geom.BlockPos{X: 19, Y: 3, Z: 8}) || a.digs(geom.BlockPos{X: 20, Y: 3, Z: 8}) || a.builds(geom.BlockPos{X: 20, Y: 3, Z: 9}) {
		t.Error("the world does not end where the settings say")
	}
	r.run("worldborder center 8 8")
	r.run("worldborder set 10")
	if a.digs(geom.BlockPos{X: 14, Y: 3, Z: 8}) {
		t.Error("a player digs beyond the border")
	}
	r.run("gamemode survival Alice")
	r.run("worldborder damage buffer 2")
	who := a.person()
	health := func() (h float32) { r.do(func() { h = who.body.Health }); return h }
	a.settle()
	if h := health(); h >= 20 {
		t.Errorf("nothing hurts beyond the border: %v", h)
	}
	r.run("tp Alice 14 4 8.5")
	a.confirm()
	r.do(func() { who.body.Health = 20 })
	a.wait(20)
	if h := health(); h < 20 {
		t.Errorf("the border does not forgive the first blocks: %v", h)
	}
}

func TestPlayersWithoutCollisions(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, func(o *Options) { o.NoCollisions = true })
	r.run("team add red")
	r.run("team join red Bob")
	a := r.join("Alice")
	r.join("Bob")
	r.do(func() {
		if t := r.boards.Main().TeamOf("Alice"); t == nil || t.Collision != scoreboard.Never {
			r.Errorf("Alice is in the team %+v", t)
		}
		if t := r.boards.Main().TeamOf("Bob"); t == nil || t.Name != "red" {
			r.Errorf("Bob is in the team %+v", t)
		}
	})
	if !has(a, func(m *out.Team) bool { return m.Name == looseTeam }) {
		t.Error("the client hears nothing of the team")
	}
	r.stop(0)
	r = start(t, d, nil)
	r.join("Alice")
	r.do(func() {
		if t := r.boards.Main().TeamOf("Alice"); t != nil {
			r.Errorf("the team %s stays although players collide again", t.Name)
		}
	})
}

func TestWhatOperatorsRead(t *testing.T) {
	for _, quiet := range []bool{false, true} {
		r := start(t, newDisk(testData()), func(o *Options) { o.QuietConsole, o.QuietRemote = quiet, quiet })
		a := r.join("Alice")
		r.run("op Alice")
		a.settle()
		a.read()
		a.got = nil
		r.Execute("setworldspawn 8 4 8")
		a.settle()
		fromConsole := has(a, func(*out.SystemChat) bool { return true })
		a.got = nil
		r.run("setworldspawn 9 4 8")
		a.settle()
		if fromRemote := has(a, func(*out.SystemChat) bool { return true }); fromConsole == quiet || fromRemote == quiet {
			t.Errorf("quiet %v: an operator reads the console %v and RCON %v", quiet, fromConsole, fromRemote)
		}
	}
}

func TestAnswersToUnknownCommands(t *testing.T) {
	for own, want := range map[string]int{"What?": 1, "": 0} {
		reply := text.Plain(own)
		r := startWithHost(t, newDisk(testData()), &host{own: "greet"}, func(o *Options) { o.Unknown = &reply })
		a := r.join("Alice")
		a.read()
		a.got = nil
		a.push(in.RunCommand{Line: "nonsense"})
		a.settle()
		said := 0
		for _, m := range a.read() {
			if m, ok := m.(*out.SystemChat); ok {
				if said++; plain(m.Text) != plain(reply) {
					t.Errorf("got %s", plain(m.Text))
				}
			}
		}
		if said != want {
			t.Errorf("%q: %d messages, want %d", own, said, want)
		}
	}
}

// TestNobodyWalksThroughTheBorder: a changed client does not stop there by itself.
func TestNobodyWalksThroughTheBorder(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	r.run("gamemode creative Alice")
	r.run("worldborder center 8 8")
	r.run("worldborder set 10")
	who := a.person()
	steps := func(x ...float64) (at float64) {
		for _, x := range x {
			a.push(in.Move{Pos: geom.Vec3{X: x, Y: 4, Z: 8.5}, HasPos: true, OnGround: true}, in.TickEnd{})
			a.settle()
			a.confirm()
		}
		r.do(func() { at = who.body.Body.Pos.X })
		return at
	}
	r.run("tp Alice 11.5 4 8.5")
	a.confirm()
	if at := steps(12.5, 12.9, 13.5, 14.5); at != 12.9 {
		t.Errorf("Alice is at %v, the border at 13.5", at)
	}
	r.run("tp Alice 15.5 4 8.5")
	a.confirm()
	if at := steps(15, 14.5); at != 14.5 {
		t.Errorf("Alice cannot walk back to the border, she is at %v", at)
	}
	r.run("gamemode spectator Alice")
	r.run("tp Alice 12.5 4 8.5")
	a.confirm()
	if at := steps(13.5); at != 13.5 {
		t.Errorf("a spectator is stopped at %v", at)
	}

	r.run("gamemode creative Alice")
	r.run("tp Alice 11.5 4 8.5")
	a.confirm()
	r.run("summon oak_boat 11.5 4 8.5")
	r.run("ride Alice mount @e[type=oak_boat,limit=1]")
	var boat *entity.Entity
	r.do(func() { boat = who.session.Level().Ents.ByID(who.body.Vehicle) })
	if boat == nil {
		t.Fatal("Alice does not ride")
	}
	for _, x := range []float64{12.4, 13.7} {
		a.push(in.VehicleMove{Pos: geom.Vec3{X: x, Y: r.where(boat).Y, Z: 8.5}, OnGround: true}, in.TickEnd{})
		a.settle()
	}
	r.do(func() {
		if at := boat.Body.Pos.X; at > 12.6 {
			t.Errorf("a boat crosses the border: %v", at)
		}
	})
}

// TestLootBehindALock: the loot of a chest is laid out for the first who may look inside, not for those who only try.
func TestLootBehindALock(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.Next(block.At(a.at()), geom.East)
		where := fmt.Sprintf("%d %d %d", at.X, at.Y, at.Z)
		sealed := func() bool { return strings.Contains(r.run("data get block "+where), "LootTable") }
		tries := func(word string) {
			t.Helper()
			a.read()
			a.push(in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.8, 0.5}})
			a.wait(2)
			if word != "" && !a.hears(word) {
				t.Errorf("Alice does not hear %q", word)
			}
			if sealed() == (word == "") {
				t.Errorf("sealed: %t", word == "")
			}
		}
		r.must("setblock " + where + ` minecraft:chest{LootTable:"minecraft:chests/spawn_bonus_chest",lock:{items:"minecraft:diamond"}}`)
		tries("container.isLocked")
		r.must("data remove block " + where + " lock")
		tries("")
	})
}

// TestComponentsOfBeings asks for what clouds and named beings have besides their looks.
func TestComponentsOfBeings(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.must(`summon area_effect_cloud 0 80 0 {potion_contents:{potion:"minecraft:poison"},Duration:100000}`)
		r.must(`summon pig 0 80 0 {NoAI:1b,CustomName:"Babe"}`)
		for _, c := range []struct {
			kind, wants string
			fits        bool
		}{
			{"area_effect_cloud", `{predicates:{potion_contents:"minecraft:poison"}}`, true},
			{"area_effect_cloud", `{predicates:{potion_contents:"minecraft:water"}}`, false},
			{"area_effect_cloud", `{components:{potion_contents:{potion:"minecraft:poison"}}}`, true},
			{"pig", `{predicates:{potion_contents:"minecraft:poison"}}`, false},
			{"pig", `{components:{custom_name:"Babe"}}`, true},
			{"pig", `{components:{custom_name:"Rex"}}`, false},
		} {
			got := r.run("execute as @e[type=" + c.kind + `] if predicate {condition:"entity_properties",entity:"this",predicate:` + c.wants + "}")
			if strings.Contains(got, "Test passed") != c.fits {
				t.Errorf("%s, %s: %q", c.kind, c.wants, got)
			}
		}
	})
}

// TestNamesInAnswers has commands call what they work on as players do.
func TestNamesInAnswers(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		for _, c := range []struct{ line, says string }{
			{`summon falling_block 0 80 0 {BlockState:{Name:"minecraft:red_sand"},NoGravity:1b}`, "Summoned new Falling Red Sand"},
			{"kill @e[type=falling_block]", "Killed Falling Red Sand"},
			{"summon rabbit 0 80 0 {RabbitType:99,NoAI:1b}", "Summoned new The Killer Bunny"},
			{"kill @e[type=rabbit]", "Killed The Killer Bunny"},
			{"summon rabbit 0 80 0 {RabbitType:1,NoAI:1b}", "Summoned new Rabbit"},
			{"data merge entity @e[type=rabbit,limit=1] {RabbitType:99}", "Modified entity data of The Killer Bunny"},
			{"summon pig 0 80 0 {NoAI:1b}", "Summoned new Pig"},
			{`data merge entity @e[type=pig,limit=1] {CustomName:"Babe"}`, "Modified entity data of Babe"},
			{"data remove entity @e[type=pig,limit=1] CustomName", "Modified entity data of Pig"},
		} {
			if got := strings.TrimSpace(r.run(c.line)); got != c.says {
				t.Errorf("/%s: %q instead of %q", c.line, got, c.says)
			}
		}
	})
}

// TestSummonedBlocks: nobody would see TNT and falling blocks of air, which is what they were without a word about their block.
func TestSummonedBlocks(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		for _, x := range [][3]string{{"tnt", "block_state", "minecraft:tnt"}, {"falling_block", "BlockState", "minecraft:sand"}} {
			r.must("summon " + x[0] + " 3 90 3")
			if said := r.run("data get entity @e[type=" + x[0] + ",limit=1] " + x[1]); !strings.Contains(said, x[2]) {
				t.Errorf("%s: %s", x[0], said)
			}
		}
	})
}

// TestOnlyTheClickedBlockIsGuarded builds from open blocks to where a player may not touch anything, and the other way round.
func TestOnlyTheClickedBlockIsGuarded(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		alice := r.join("Alice")
		who := alice.person()
		r.join("Bob")
		r.do(func() { r.opt.SpawnProtection = 1 })
		for _, line := range []string{"op Bob", "setworldspawn 8 4 8", "worldborder center 8 8", "worldborder set 7", "fill 4 3 4 14 3 12 stone", "fill 4 4 4 14 8 12 air", "gamemode creative Alice"} {
			r.must(line)
		}
		// The protection reaches from 7 to 9, the land from 5 to 11.
		for _, c := range []struct {
			what, block, item, stands, looks string
			on                               geom.BlockPos // clicked instead of looked at
			side                             geom.Face
			then                             string
			done                             bool
		}{
			{"a stone", "10 5 8 glass", "stone", "8.5 4 8.5", "-90 5", geom.BlockPos{X: 10, Y: 5, Z: 8}, geom.West, "if block 9 5 8 stone", true},
			{"fire", "10 5 8 oak_planks", "flint_and_steel", "8.5 4 8.5", "-90 5", geom.BlockPos{X: 10, Y: 5, Z: 8}, geom.West, "if block 9 5 8 fire", true},
			{"water", "10 5 8 glass", "water_bucket", "8.5 4 8.5", "-90 5", geom.BlockPos{}, 0, "if block 9 5 8 water", true},
			{"water from a guarded block", "9 5 8 glass", "water_bucket", "11.5 4 8.5", "90 5", geom.BlockPos{}, 0, "if block 10 5 8 water", false},
			{"a lily pad", "8 3 8 water", "lily_pad", "10.5 4 8.5", "90 41", geom.BlockPos{}, 0, "if block 8 4 8 lily_pad", true},
			{"an egg", "8 3 8 water", "cow_spawn_egg", "10.5 4 8.5", "90 41", geom.BlockPos{}, 0, "if entity @e[type=cow]", false},
			{"a bottle", "8 3 8 water", "glass_bottle", "10.5 4 8.5", "90 41", geom.BlockPos{}, 0, "if items entity Alice container.* potion", false},
			{"a stone beyond the border", "11 5 8 glass", "stone", "9.5 4 8.5", "-90 5", geom.BlockPos{X: 11, Y: 5, Z: 8}, geom.East, "if block 12 5 8 stone", true},
			{"a stand beyond the border", "11 5 8 glass", "armor_stand", "9.5 4 8.5", "-90 5", geom.BlockPos{X: 11, Y: 5, Z: 8}, geom.East, "if entity @e[type=armor_stand]", true},
			{"a painting beyond the border", "11 5 8 glass", "painting", "9.5 4 8.5", "-90 5", geom.BlockPos{X: 11, Y: 5, Z: 8}, geom.East, "if entity @e[type=painting]", false},
			{"a painting inside", "11 5 8 glass", "painting", "9.5 4 8.5", "-90 5", geom.BlockPos{X: 11, Y: 5, Z: 8}, geom.West, "if entity @e[type=painting]", true},
			{"a bed with its head beyond the border", "11 3 8 stone", "red_bed", "9.5 4 8.5", "-90 40", geom.BlockPos{X: 11, Y: 3, Z: 8}, geom.Up, "if block 11 4 8 red_bed", false},
			{"a boat", "10 3 8 stone", "oak_boat", "8.5 4 8.5", "-90 45", geom.BlockPos{}, 0, "if entity @e[type=oak_boat]", true},
			{"a boat that reaches beyond the border", "11 3 8 stone", "oak_boat", "9.5 4 8.5", "-90 40", geom.BlockPos{}, 0, "if entity @e[type=oak_boat]", false},
			{"a lily pad beyond the border", "12 3 8 water", "lily_pad", "10.5 4 8.5", "-90 41", geom.BlockPos{}, 0, "if block 12 4 8 lily_pad", false},
		} {
			r.must("setblock " + c.block)
			r.must("item replace entity Alice weapon.mainhand with " + c.item)
			r.must("tp Alice " + c.stands + " " + c.looks)
			alice.confirm()
			if c.on != (geom.BlockPos{}) {
				alice.push(in.UseOn{Pos: c.on, Face: c.side, Cursor: [3]float32{0.5, 0.5, 0.5}})
			} else {
				var look geom.Rot
				r.do(func() { look = who.body.Body.Rot })
				alice.push(in.Use{Rot: look})
			}
			alice.settle()
			if got := strings.Contains(r.run("execute "+c.then), "Test passed"); got != c.done {
				t.Errorf("%s: %v", c.what, got)
			}
			r.run("kill @e[type=!player]")
			r.run("clear Alice")
			r.must("fill 4 3 4 14 3 12 stone")
			r.must("fill 4 4 4 14 8 12 air")
		}
	})
}

func TestASpawnBeyondTheBorder(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.SpawnProtection = 1 })
	alice := r.join("Alice")
	r.join("Bob")
	for _, line := range []string{"op Bob", "gamemode creative Alice", "setworldspawn 200 9 200", "worldborder center -7.5 3.2", "worldborder set 20", "tp Alice -6.5 4 3.5", "setblock -8 6 3 stone"} {
		r.run(line)
	}
	alice.confirm()
	who := alice.person()
	r.do(func() {
		for x, protected := range map[int32]bool{-10: false, -9: true, -7: true, -6: false} {
			if may := r.mayTouch(who.body, geom.BlockPos{X: x, Y: 3, Z: 3}); may == protected {
				t.Errorf("x %d: Alice may touch it: %v", x, may)
			}
		}
		if at := r.start().Pos; at.X < 180 {
			t.Errorf("new players appear at %v", at)
		}
	})
	if at := last[*out.SpawnPoint](r.join("Carol")).Pos; at != (geom.BlockPos{X: -8, Y: 7, Z: 3}) {
		t.Errorf("compasses point to %v", at)
	}
	r.run("worldborder center 5000 5000")
	if at := last[*out.SpawnPoint](r.join("Erin")).Pos; at != (geom.BlockPos{X: 5000, Y: r.main().dim.MinY, Z: 5000}) {
		t.Errorf("compasses point to %v where no land is loaded", at)
	}
	r.run("worldborder center 0 0")
	r.run("worldborder set 1000")
	if at := last[*out.SpawnPoint](r.join("Dave")).Pos; at != (geom.BlockPos{X: 200, Y: 9, Z: 200}) {
		t.Errorf("compasses point to %v in a large world", at)
	}
}
