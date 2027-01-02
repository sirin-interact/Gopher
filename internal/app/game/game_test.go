package game

import (
	"context"
	"errors"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestDayOnTheServer(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	stone, air := stateOf(d.data, "minecraft:stone"), registry.State(0)
	a, b := r.join("Alice"), r.join("Bob")
	if login := last[*out.Login](a); !login.Spawn.Flat || login.Spawn.World != overworld || !slices.Equal(login.Worlds, []key.Key{overworld, "minecraft:the_nether"}) || !login.DeathScreen {
		t.Errorf("got %+v", login)
	}
	if got := last[*out.SpawnPoint](a); got.Pos != (geom.BlockPos{X: 8, Y: 4, Z: 8}) {
		t.Errorf("the spawn is at %v", got.Pos)
	}
	if len(last[*out.Contents](a).Items) != 46 {
		t.Error("Alice does not know her inventory")
	}
	if !has(b, func(m *out.PlayerInfo) bool { return len(m.Entries) > 0 && m.Entries[0].Name == "Alice" }) || !has(a, func(m *out.Bundle) bool { return true }) {
		t.Error("they do not see each other")
	}

	at := a.at()
	below := geom.BlockPos{X: int32(at.X) + 1, Y: 3, Z: int32(at.Z)}
	a.push(in.Dig{Action: in.StartDig, Pos: below, Face: geom.Up, Seq: 1})
	a.settle()
	a.settle()
	a.settle()
	if r.block(below) != stone {
		t.Fatal("the block breaks at once")
	}
	a.push(in.Dig{Action: in.FinishDig, Pos: below, Face: geom.Up, Seq: 2})
	r.until("the hole", func() bool { return r.block(below) == air })
	r.until("the news", func() bool {
		return has(b, func(m *out.BlockChange) bool { return m.Pos == below && m.State == air }) && has(b, func(m *out.WorldEvent) bool { return m.Pos == below && m.Data == int32(stone) })
	})
	if has(a, func(*out.WorldEvent) bool { return true }) {
		t.Error("Alice hears twice how the block breaks")
	}
	if last[*out.BlockAck](a).Seq != 2 {
		t.Error("the digging is not confirmed")
	}
	who := a.person()
	carried := func(name key.Key) (n int32) {
		r.do(func() {
			for _, s := range who.screen.Inv.All() {
				if s.Item == itemOf(d.data, name) {
					n += s.Count
				}
			}
		})
		return n
	}
	a.walk(1, 0, 0)
	a.walk(0, -1, 0)
	r.until("the stone", func() bool { return carried("minecraft:stone") == 1 })
	a.walk(0, 1, 0)
	a.walk(-1, 0, 0)

	a.push(in.UseOn{Pos: geom.BlockPos{X: below.X, Y: 2, Z: below.Z}, Face: geom.Up, Seq: 3})
	a.settle()
	if r.block(below) != stone || carried("minecraft:stone") != 0 || !has(b, func(*out.Sound) bool { return true }) {
		t.Error("the stone was not placed")
	}
	a.push(in.Swing{}, in.Input{Flags: keyboardDown}, in.Command{Action: in.StartSprint}, in.HeldSlot{Slot: 3}, in.Abilities{Flying: true})
	a.settle()
	if !has(b, func(m *out.Animation) bool { return m.Code == out.SwingMain }) || who.body.Held != 3 || who.body.Abilities.Flying {
		t.Error("small things that Alice did have no effect")
	}

	r.do(func() { who.screen.Inv.Set(5, item.Stack{Item: itemOf(d.data, "minecraft:glass"), Count: 7}) })
	a.push(in.Click{Slot: 41, Mode: in.Pickup}) // slot 5 of the hotbar, now at the pointer
	a.settle()
	end := a.at()
	a.inbox.Closed(errors.New("gone"))
	r.until("the end of Alice", func() bool { return r.log.count("Alice left the game") > 0 })
	a = r.join("Alice")
	who = a.person()
	if a.at() != end || carried("minecraft:glass") != 7 || who.body.Held != 3 {
		t.Errorf("Alice comes back at %v with %d glass and slot %d", a.at(), carried("minecraft:glass"), who.body.Held)
	}
	r.stop(server.ExitOK)
	if d.saved(rulesData).Len() == 0 || d.saved(clocksData).Len() != 2 || d.saved(borderData).Len() == 0 || d.saved(weatherData).Len() == 0 {
		t.Error("the state of the world is not saved")
	}
	if begun, _ := d.levels.Info.Raw.Bool("initialized"); !begun || d.levels.Info.GameTime == 0 {
		t.Errorf("got the level %+v", d.levels.Info)
	}
}

func TestCommandsRefuseBrokenComponents(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, func(o *Options) {
		o.Refuse = func(_ registry.ID, saved any) error {
			if _, ok := saved.(*nbt.List); ok {
				return errors.New("a list is not enough")
			}
			return nil
		}
	})
	r.join("Alice")
	if said := r.run(`give Alice stone[custom_data=[]]`); !strings.Contains(said, "component.malformed") {
		t.Errorf("a broken component: %q", said)
	}
	if said := r.run(`give Alice stone[custom_data={}]`); strings.Contains(said, "malformed") {
		t.Errorf("a good component: %q", said)
	}
	r.stop(server.ExitOK)
}

func TestAWorldKeepsItsDifficulty(t *testing.T) {
	d := newDisk(testData())
	d.levels.Info.Difficulty = 3
	r := start(t, d, nil)
	r.do(func() {
		if got := (rules{r.Game}).Difficulty(r.main().level); got != 3 {
			t.Errorf("the difficulty is %d", got)
		}
	})
	r.stop(server.ExitOK)
	if d.levels.Info.Difficulty != 3 {
		t.Errorf("the difficulty is saved as %d", d.levels.Info.Difficulty)
	}
}

func TestDimensionsHaveTheirOwnDifficulty(t *testing.T) {
	d, spawn := newDisk(testData()), geom.BlockPos{X: 3, Y: 9, Z: 5}
	d.levels.Info.Difficulty, d.levels.Info.Apart = 1, map[key.Key]port.WorldState{theNether: {Difficulty: 3, Spawn: spawn}}
	r := start(t, d, nil)
	r.do(func() {
		all, main, nether := rules{r.Game}, r.main().level, r.lands[1].level
		want := func(what string, first, second uint8) {
			t.Helper()
			if a, b := all.Difficulty(main), all.Difficulty(nether); a != first || b != second {
				t.Errorf("%s the worlds have the difficulties %d and %d", what, a, b)
			}
		}
		want("at the start", 1, 3)
		all.SetDifficulty(main, 0)
		want("after a change of the first", 0, 3)
		all.SetDifficulty(nether, 2)
		want("after a change of the second", 0, 2)
		if at, _ := (realm{r.Game}).Spawn(nether); at != spawn {
			t.Errorf("the spawn of the second is %v", at)
		}
		r.lands[1].apart.Spawn = geom.BlockPos{}
		first, _ := (realm{r.Game}).Spawn(main)
		if second, _ := (realm{r.Game}).Spawn(nether); second != first {
			t.Errorf("without one the spawn of the second is %v and not %v", second, first)
		}
		(Office{r.Game}).SetDifficulty(1)
		want("after a change of all", 1, 1)
		before := (realm{r.Game}).About(nether).Begun
		(spawns{r.Game}).SetWorldSpawn(nether, geom.BlockPos{X: 1}, geom.Rot{})
		if before || !(realm{r.Game}).About(nether).Begun {
			t.Error("nobody can tell whether the spawn of the second has been chosen")
		}
		if at, _ := (realm{r.Game}).Spawn(main); at.X == 1 {
			t.Error("the spawn of the first has moved with that of the second")
		}
	})
	r.stop(server.ExitOK)
}

func TestRestart(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	r.run("gamerule respawn_radius 7")
	r.run("time of minecraft:overworld set 500")
	r.run("setworldspawn 20 4 20")
	r.run("setblock 9 4 9 minecraft:chest{Items:[{Slot:0b,id:\"minecraft:glass\",count:3}]}")
	r.run("summon minecraft:cow 12 4 12 {NoAI:1b}")
	who := a.person()
	r.do(func() { who.body.XP.Level = 12 })
	r.stop(server.ExitOK)

	r = start(t, d, nil)
	r.do(func() {
		l := r.main().level
		if (rules{r.Game}).Rule(l, "minecraft:respawn_radius") != 7 || r.levels.info.Spawn != (geom.BlockPos{X: 20, Y: 4, Z: 20}) || r.main().clocks[0].Ticks < 500 || r.main().clocks[1].Ticks > 500 {
			t.Errorf("rules, spawn %v and clocks %+v did not survive", r.levels.info.Spawn, r.main().clocks)
		}
	})
	a = r.join("Alice")
	if a.person().body.XP.Level != 12 {
		t.Error("Alice lost her experience")
	}
	r.until("the cow", func() bool {
		found := false
		r.do(func() {
			population{r.Game}.Each(r.main().level, func(e *entity.Entity) bool {
				noAI, _ := e.Extra.Bool("NoAI")
				found = found || noAI
				return true
			})
		})
		return found
	})
	chest := geom.BlockPos{X: 9, Y: 4, Z: 9}
	if r.block(chest) != stateOf(d.data, "minecraft:chest") {
		t.Error("the chest is gone")
	}
}

// TestTimeOfDay runs a version without clocks, whose clients need the time in every message.
func TestTimeOfDay(t *testing.T) {
	data := testData()
	delete(data.Reg, clockRegistry)
	d := newDisk(data)
	r := start(t, d, nil)
	r.run("time set 12000")
	r.stop(server.ExitOK)
	r = start(t, d, nil)
	a := r.join("Alice")
	at := func(least, below int64, runs bool) func(*out.Time) bool {
		return func(m *out.Time) bool {
			c := m.Clocks
			return len(c) == 1 && c[0].ID == registry.None && c[0].Ticks >= least && c[0].Ticks < below && (c[0].Rate != 0) == runs
		}
	}
	r.until("the saved time", func() bool { return has(a, at(12000, 13000, true)) })
	r.run("time set 500")
	r.until("the time of day again and again", func() bool { return has(a, at(500+heartbeat, 1500, true)) })
	r.run("gamerule advance_time false")
	r.until("a time that stands still", func() bool { return has(a, at(500, 1500, false)) })
	if has(a, func(m *out.Time) bool { return len(m.Clocks) != 1 }) {
		t.Error("a message has no time of day")
	}
}

func TestDamagedClock(t *testing.T) {
	d := newDisk(testData())
	bad := nbt.NewCompound().Put("total_ticks", int64(500)).Put("rate", math.Inf(1)).Put("partial_tick", math.NaN())
	if _, err := d.levels.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	d.put(clocksData, nbt.NewCompound().Put("minecraft:overworld", bad))
	if err := d.levels.Close(); err != nil {
		t.Fatal(err)
	}
	a := start(t, d, nil).join("Alice")
	a.settle()
	if c := last[*out.Time](a).Clocks; len(c) == 0 || c[0].Rate != 1 || !(c[0].Partial >= 0 && c[0].Partial < 1) {
		t.Errorf("the clocks are %+v", c)
	}
}

func TestBlocksWithContent(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.join("Alice")
	at := geom.BlockPos{X: 9, Y: 4, Z: 9}
	r.run("setblock 9 4 9 minecraft:chest{Items:[{Slot:0b,id:\"minecraft:glass\",count:3}]}")
	r.do(func() {
		if r.blocks.Saved(r.main().level, at) == nil {
			t.Error("the chest is empty")
		}
	})
	r.run("setblock 9 4 9 minecraft:air destroy")
	r.do(func() {
		if r.blocks.Saved(r.main().level, at) != nil {
			t.Error("the data stays after the chest")
		}
		glass := int32(0)
		for _, e := range r.main().level.Ents.InChunk(at.Chunk()) {
			if it, ok := e.Logic.(*entities.Item); ok && it.Stack.Item == itemOf(d.data, "minecraft:glass") {
				glass += it.Stack.Count
			}
		}
		if glass != 3 {
			t.Errorf("%d of 3 items are left of the chest", glass)
		}
	})
}

func TestWhatMayBePlaced(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	who, p := a.person(), a.at()
	feet := geom.BlockPos{X: int32(p.X), Y: 4, Z: int32(p.Z)}
	for _, c := range []struct {
		name string
		hold key.Key
		on   geom.BlockPos
		face geom.Face
		want bool
	}{
		{"beside", "minecraft:stone", geom.BlockPos{X: feet.X + 2, Y: 3, Z: feet.Z}, geom.Up, true},
		{"against a side", "minecraft:stone", geom.BlockPos{X: feet.X + 2, Y: 4, Z: feet.Z}, geom.South, true},
		{"where Alice stands", "minecraft:stone", geom.BlockPos{X: feet.X, Y: 3, Z: feet.Z}, geom.Up, false},
		{"too far away", "minecraft:stone", geom.BlockPos{X: feet.X + 9, Y: 3, Z: feet.Z}, geom.Up, false},
		{"inside of another block", "minecraft:stone", geom.BlockPos{X: feet.X + 2, Y: 2, Z: feet.Z}, geom.Up, false},
		{"a face that does not exist", "minecraft:stone", geom.BlockPos{X: feet.X - 2, Y: 3, Z: feet.Z}, 9, false},
		{"that turns", "minecraft:oak_stairs", geom.BlockPos{X: feet.X - 2, Y: 3, Z: feet.Z}, geom.Up, true},
		{"that is no block", "minecraft:leather_boots", geom.BlockPos{X: feet.X - 2, Y: 3, Z: feet.Z}, geom.Up, false},
	} {
		r.do(func() { who.screen.Inv.Set(0, item.Stack{Item: itemOf(d.data, c.hold), Count: 5}) })
		a.settle()
		a.read()
		a.got = nil
		a.push(in.UseOn{Pos: c.on, Face: c.face, Seq: 1})
		a.settle()
		left := int32(0)
		r.do(func() { left = who.screen.Inv.Get(0).Count })
		if placed := left == 4; placed != c.want || !has(a, func(*out.BlockAck) bool { return true }) {
			t.Errorf("a block %s: placed %v", c.name, placed)
		}
		if resent := has(a, func(*out.Contents) bool { return true }); resent == c.want && c.hold != "minecraft:leather_boots" {
			t.Errorf("a block %s: the inventory was sent again: %v", c.name, resent)
		}
	}
}

// TestSwingOfUsedItems: clients up to 26.2 tell every swing, later ones leave those of used items to the server.
func TestSwingOfUsedItems(t *testing.T) {
	for packet, want := range map[string]int{"punch": 1, "swing": 0} {
		data := testData()
		data.Packets = map[string][]string{"play.serverbound": {packet}}
		r := start(t, newDisk(data), nil)
		a, b := r.join("Alice"), r.join("Bob")
		who, p := a.person(), a.at()
		r.do(func() { who.screen.Inv.Set(0, item.Stack{Item: itemOf(data, "minecraft:stone"), Count: 5}) })
		on := geom.BlockPos{X: int32(math.Floor(p.X)) + 2, Y: 3, Z: int32(math.Floor(p.Z))}
		a.push(in.UseOn{Pos: on, Face: geom.Up, Seq: 1})
		a.settle()
		b.settle()
		b.read()
		swings := 0
		for _, m := range b.got {
			if s, ok := m.(*out.Animation); ok && s.ID == int32(who.body.ID) && s.Code == out.SwingMain {
				swings++
			}
		}
		if placed := r.block(geom.BlockPos{X: on.X, Y: 4, Z: on.Z}) == stateOf(data, "minecraft:stone"); !placed || swings != want {
			t.Errorf("clients with the packet %s: placed %v, Bob sees %d swings, want %d", packet, placed, swings, want)
		}
	}
}

// TestSwingsReachTheOthersOnlyAsFastAsArmsMove: otherwise one client could make the server send any number of packets to everybody.
func TestSwingsReachTheOthersOnlyAsFastAsArmsMove(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a, b := r.join("Alice"), r.join("Bob")
	b.settle()
	b.read()
	seen := func() (main, other int) {
		b.settle()
		b.read()
		for _, m := range b.got {
			if s, ok := m.(*out.Animation); ok && s.Code == out.SwingMain {
				main++
			} else if ok && s.Code == out.SwingOff {
				other++
			}
		}
		return main, other
	}
	many := make([]in.Message, 0, 1000)
	for i := range cap(many) {
		many = append(many, in.Swing{Off: i%2 == 1})
	}
	a.push(many...)
	a.settle()
	if main, other := seen(); main < 1 || main > 2 || other < 1 || other > 2 {
		t.Errorf("Bob sees %d and %d swings of a thousand in one tick", main, other)
	}
}

func TestWhatMayBeBroken(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	who, p := a.person(), a.at()
	near := geom.BlockPos{X: int32(p.X) + 1, Y: 3, Z: int32(p.Z)}
	air := registry.State(0)
	dig := func(at geom.BlockPos) bool {
		t.Helper()
		a.push(in.Dig{Action: in.StartDig, Pos: at, Seq: 1})
		a.settle()
		a.push(in.Dig{Action: in.FinishDig, Pos: at, Seq: 2})
		a.settle()
		a.settle()
		a.settle()
		return r.block(at) == air
	}
	if dig(geom.BlockPos{X: near.X + 8, Y: 3, Z: near.Z}) {
		t.Error("Alice digs far away")
	}
	a.push(in.Dig{Action: in.FinishDig, Pos: near, Seq: 3})
	a.settle()
	if r.block(near) == air {
		t.Error("a block breaks without work")
	}
	r.run("setblock 10 4 10 minecraft:glass") // cannot be broken in this version
	if dig(geom.BlockPos{X: 10, Y: 4, Z: 10}) {
		t.Error("Alice breaks what cannot be broken")
	}
	r.do(func() { who.screen.Inv.Set(0, item.Stack{Item: itemOf(d.data, "minecraft:iron_pickaxe"), Count: 1}) })
	if !dig(near) {
		t.Error("a tool does not break the block")
	}
	r.run("gamemode creative Alice")
	next := geom.BlockPos{X: near.X, Y: 3, Z: near.Z + 1}
	a.push(in.Dig{Action: in.StartDig, Pos: next, Seq: 4})
	a.settle()
	if r.block(next) != air {
		t.Error("a creative player has to work")
	}
	r.do(func() { who.screen.Inv.Clear() })
	r.run("gamemode adventure Alice")
	if dig(geom.BlockPos{X: near.X - 1, Y: 3, Z: near.Z + 1}) {
		t.Error("an adventurer breaks a block")
	}
}

// In the official 1.21.11 and 26.4.1 each client hears once of a new game mode.
func TestNewModesAreToldOnce(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a, b := r.join("Alice"), r.join("Bob")
	a.settle()
	id := a.person().body.UUID
	told := func(c *client, from int) (modes, lines int) {
		for _, m := range c.read()[from:] {
			if x, ok := m.(*out.Event); ok && x.Code == 3 {
				modes++
			}
			if x, ok := m.(*out.PlayerInfo); ok && len(x.Entries) == 1 && x.Entries[0].ID == id && x.Entries[0].Mode == 1 {
				lines++
			}
		}
		return modes, lines
	}
	ofA, ofB := len(a.read()), len(b.read())
	r.run("gamemode creative Alice")
	a.settle()
	b.settle()
	if modes, lines := told(a, ofA); modes != 1 || lines != 1 {
		t.Errorf("Alice hears of her mode %d times and of her line in the list %d times", modes, lines)
	}
	if modes, lines := told(b, ofB); modes != 0 || lines != 1 {
		t.Errorf("Bob hears of a mode of his own %d times and of hers %d times", modes, lines)
	}
}

func TestDeathAndRespawn(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	who := a.person()
	r.do(func() { who.screen.Inv.Set(2, item.Stack{Item: itemOf(d.data, "minecraft:stone"), Count: 5}) })
	a.push(in.Respawn{})
	a.settle()
	if has(a, func(*out.Respawn) bool { return true }) {
		t.Error("somebody alive comes back to life")
	}
	r.run("spawnpoint Alice 3 4 3")
	r.run("kill Alice")
	a.push(in.Swing{}, in.Dig{Action: in.DropStack})
	a.settle()
	a.push(in.Respawn{})
	a.settle()
	if got := last[*out.Respawn](a); got.Keep != 0 || got.Spawn.World != overworld {
		t.Errorf("got %+v", got)
	}
	if at := a.at(); at != (geom.Vec3{X: 3.5, Y: 4.1, Z: 3.5}) {
		t.Errorf("Alice comes back at %v", at)
	}
	r.do(func() {
		if who.body.Dead() || !who.screen.Inv.Get(2).Empty() {
			t.Error("the new life begins with the old one")
		}
	})
}

func TestStepsAndFloating(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	who := r.join("Alice").person()
	e := who.body.Entity
	r.run("setblock 12 4 8 minecraft:stone")
	r.run("setblock 12 5 8 minecraft:stone")
	r.run("setblock 13 4 8 minecraft:stone")
	r.do(func() {
		b, l := bodies{r.Game}, r.main().level
		place := func(x, y, z float64) {
			r.entities.Move(e, entities.Place{Level: l, Pos: geom.Vec3{X: x, Y: y, Z: z}})
			e.Body.OnGround = true
		}
		place(11.5, 4, 8.5)
		if s := b.Step(l, e, geom.Vec3{Z: 0.3}); !s.Loaded || s.Stuck || s.Blocked || s.Got != (geom.Vec3{Z: 0.3}) {
			t.Errorf("an open way: %+v", s)
		}
		if s := b.Step(l, e, geom.Vec3{X: 0.5}); !s.Blocked || s.Got.X > 0.3 {
			t.Errorf("into a wall: %+v", s)
		}
		place(12.5, 4, 8.5)
		if s := b.Step(l, e, geom.Vec3{X: 0.1}); !s.Loaded || s.Blocked || s.Got.X != 0.1 {
			t.Errorf("inside of a block: %+v", s)
		}
		if s := b.Step(l, e, geom.Vec3{X: 0.5}); !s.Stuck || !s.Blocked || s.Got.X > 0.3 {
			t.Errorf("from one block into another: %+v", s)
		}
		place(1000, 4, 1000)
		if s := b.Step(l, e, geom.Vec3{X: 0.1}); s.Loaded {
			t.Errorf("beyond the chunks: %+v", s)
		}
		for _, at := range []struct {
			y      float64
			stands bool
		}{{4, true}, {4.5, true}, {4.6, false}, {8, false}} {
			if place(8.5, at.y, 8.5); b.Stands(l, e, 0.55) != at.stands {
				t.Errorf("%v above the ground: %v", at.y-4, !at.stands)
			}
		}
		if place(12.5, 4.9, 8.5); !b.Stands(l, e, 0.55) {
			t.Error("inside of a block nobody floats")
		}
		if place(1000, 90, 1000); !b.Stands(l, e, 0.55) {
			t.Error("where nothing is known nobody floats")
		}
		solid := &l.Ents.(*entity.Index).Solid
		*solid = append(*solid, geom.AABB{Min: geom.Vec3{X: 6, Y: 10, Z: 6}, Max: geom.Vec3{X: 10, Y: 14, Z: 10}})
		if place(8.5, 14, 8.5); !b.Stands(l, e, 0.55) {
			t.Error("a solid being does not hold")
		}
		if s := b.Step(l, e, geom.Vec3{Y: -1}); !s.Loaded || s.Got.Y != 0 {
			t.Errorf("into a solid being: %+v", s)
		}
		*solid = nil
		place(8.5, 4, 8.5)
		if !b.Floats(l, e) {
			t.Error("the ground does not hold")
		}
		place(8.5, 8, 8.5)
		if b.Floats(l, e) {
			t.Error("the air holds")
		}
		who.body.Abilities.MayFly = true
		if !b.Floats(l, e) {
			t.Error("somebody who can fly falls")
		}
	})
}

func TestPacksLetPlayersWalkOnSnow(t *testing.T) {
	for _, treads := range []bool{false, true} {
		data := testData()
		if treads {
			const kinds = "minecraft:entity_type"
			tags := map[key.Key][]registry.ID{"minecraft:powder_snow_walkable_mobs": {data.ID(kinds, "minecraft:player")}}
			maps.Copy(tags, data.Tags[kinds])
			data.Tags[kinds] = tags
		}
		r := start(t, newDisk(data), nil)
		e := r.join("Alice").person().body.Entity
		r.run("fill 7 4 7 9 6 9 minecraft:powder_snow")
		r.do(func() {
			r.entities.Move(e, entities.Place{Level: r.main().level, Pos: geom.Vec3{X: 8.5, Y: 7, Z: 8.5}})
			e.Body.OnGround = true
			if got := (bodies{r.Game}).Stands(r.main().level, e, 0.55); got != treads {
				t.Errorf("a player in the tag: %v, stands on snow: %v", treads, got)
			}
		})
	}
}

func TestCommandsReachTheGame(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a, b := r.join("Alice"), r.join("Bob")
	alice, bob := a.person(), b.person()
	expect := func(line, want string) {
		t.Helper()
		if got := r.run(line); !strings.Contains(got, want) {
			t.Errorf("%s: got %q", line, got)
		}
	}
	expect("list", "There are 2 of a max of 20 players online: Alice, Bob")
	expect("experience set Alice 7 levels", "")
	expect("experience add Alice 5 points", "")
	expect("experience query Alice levels", "Alice has 7 levels")
	expect("give Bob minecraft:glass 65", "")
	expect("clear Bob minecraft:glass 5", "")
	expect("tp Bob 20.5 4 20.5", "")
	expect("time of minecraft:overworld pause", "")
	expect("worldborder set 500 200t", "")
	expect("weather thunder", "")
	expect("difficulty hard", "")
	expect("save-off", "")
	expect("nonsense", "")
	expect("seed", "")
	r.do(func() {
		glass := int32(0)
		for _, s := range bob.screen.Inv.All() {
			glass += s.Count
		}
		if alice.body.XP.Level != 7 || alice.body.XP.Points() != 5 || glass != 60 {
			t.Errorf("Alice has %+v, Bob %d glass", alice.body.XP, glass)
		}
		if at := bob.body.Body.Pos; at != (geom.Vec3{X: 20.5, Y: 4, Z: 20.5}) {
			t.Errorf("Bob is at %v", at)
		}
		if !r.main().clocks[0].Paused || r.main().border.Target != 500 || !r.main().sky.thundering || r.levels.info.Difficulty != 3 || !r.levels.off {
			t.Error("a command has no effect")
		}
		if got, ok := (pockets{r.Game}).Held(bob.body.Entity); !ok || got.Count == 0 {
			t.Errorf("Bob holds %+v", got)
		}
		if n := (pockets{r.Game}).Clear(player{bob}, func(item.Stack) bool { return true }, 0); n != 60 {
			t.Errorf("counted %d items", n)
		}
	})
	r.until("the clients hear of the commands", func() bool {
		return has(a, func(m *out.Time) bool { return len(m.Clocks) == 1 && m.Clocks[0].Rate == 0 }) && has(a, func(m *out.Border) bool { return m.To == 500 && m.Millis == 200 })
	})
	r.until("rain", func() bool { return has(a, func(m *out.Event) bool { return m.Code == eventRain }) })
	a.push(in.RunCommand{Line: "tell Bob hi"})
	a.settle()
	if m := last[*out.DisguisedChat](b); m.Text.Value != "hi" || m.Type != d.data.ID("minecraft:chat_type", "minecraft:msg_command_incoming") || !strings.Contains(plain(m.Name), "Alice") {
		t.Errorf("Bob hears %+v", m)
	}
	r.Execute("say hello")
	r.until("the console", func() bool { return r.log.count("[Not Secure] [Server] hello") == 1 })
	if got := r.Complete(t.Context(), "gamer"); !slices.Contains(got, "gamerule") {
		t.Errorf("completed %q", got)
	}
	expect("gamerule reduced_debug_info true", "")
	a.settle()
	if last[*out.EntityStatus](a).Code.Number != 22 {
		t.Error("the debug screen stays as it is")
	}
	done := r.log.count("Saved the game")
	r.Execute("save-all flush")
	r.until("the save", func() bool { return r.log.count("Saved the game") == done+1 })
	r.run("gamemode spectator Bob")
	if last[*out.Event](b).Code == 0 || bob.body.Mode != entities.Spectator {
		t.Error("Bob is no spectator")
	}
	r.run("kick Bob")
	r.until("the end of Bob", func() bool { return r.log.count("Bob left the game") == 1 })
}

func TestMissingGenerators(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	if n := r.log.count(`WARN minecraft:the_nether gets no new chunks: terrain of the type "noise" needs`); n != 1 {
		t.Errorf("%d warnings: %q", n, r.log.lines)
	}
	r.do(func() {
		if got := r.seaLevel(r.lands[1]); got != 32 {
			t.Errorf("the sea of the nether is at %d", got)
		}
		if got := r.seaLevel(r.lands[0]); got != flatSeaLevel {
			t.Errorf("the sea of the overworld is at %d", got)
		}
	})
	r.stop(server.ExitOK)
	r = start(t, d, func(o *Options) { o.Closed = map[key.Key]bool{"minecraft:the_nether": true} })
	if len(r.lands) != 1 || len(r.openLevels()) != 1 {
		t.Error("the nether is open")
	}
	r.stop(server.ExitOK)
	r = &rig{}
	d = newDisk(d.data)
	r = start(t, d, func(o *Options) {
		world := o.World
		o.World = func(k key.Key, name string) World {
			w := world(k, name)
			w.Generator = "Plots:big"
			return w
		}
	})
	if code := <-r.ended; code != server.ExitFailed || r.log.count("its generator Plots:big is a plugin") == 0 {
		t.Errorf("code %d, log %q", code, r.log.lines)
	}
	close(r.ended)
}

func TestTerrain(t *testing.T) {
	d := newDisk(testData())
	made := 0
	other := fake.GeneratorFunc(func(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
		made++
		return d.NewColumn(p), nil, nil
	})
	r := start(t, d, func(o *Options) { o.Terrain = other })
	r.do(func() {
		for i, want := range []int{0, 1} { // the overworld is flat
			g, err := r.levels.generator(r.lands[i].dim)
			if err == nil {
				_, _, err = g.Generate(t.Context(), r.lands[i].dim, geom.ChunkPos{X: 99})
			}
			if err != nil || made != want {
				t.Errorf("%s: %d chunks came from the other generator, %v", r.lands[i].dim.Key, made, err)
			}
		}
	})
	if n := r.log.count("gets no new chunks"); n != 0 {
		t.Errorf("%d warnings: %q", n, r.log.lines)
	}
	r.stop(server.ExitOK)
}

// TestWhoMakesFlatWorlds: layers alone are quick, but nobody may leave out what the settings ask for.
func TestWhoMakesFlatWorlds(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, func(o *Options) { o.Terrain = fake.GeneratorFunc(nil) })
	layers := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("block", "minecraft:stone").Put("height", int32(4)))
	flat := func(extra string, v any) *nbt.Compound {
		return nbt.NewCompound().Put("type", "minecraft:flat").Put("settings", nbt.NewCompound().
			Put("biome", "minecraft:plains").Put("layers", layers).Put("structure_overrides", nbt.NewList(nbt.String)).Put(extra, v))
	}
	for name, c := range map[string]struct {
		generator  *nbt.Compound
		structures bool
		own        bool
	}{
		"layers":                    {flat("lakes", int8(0)), true, true},
		"villages":                  {flat("structure_overrides", nbt.NewList(nbt.String, "minecraft:villages")), true, false},
		"villages that nobody gets": {flat("structure_overrides", nbt.NewList(nbt.String, "minecraft:villages")), false, true},
		"trees":                     {flat("features", int8(1)), true, false},
		"lakes":                     {flat("lakes", int8(1)), true, false},
		"unknown biome":             {flat("biome", "pack:strange"), true, false},
		"debug":                     {nbt.NewCompound().Put("type", "minecraft:debug"), true, false},
	} {
		r.do(func() {
			r.lands[0].generator, r.lands[0].structures = c.generator, c.structures
			g, err := r.levels.generator(r.lands[0].dim)
			if _, own := g.(*chunks.Flat); err != nil || own != c.own {
				t.Errorf("%s: %T, %v", name, g, err)
			}
		})
	}
	r.stop(server.ExitOK)
}

func TestOlderStateNeverWins(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.do(func() {
		old := r.levels.take()
		r.main().rules[d.data.ID(ruleRegistry, "minecraft:respawn_radius")] = 9
		if err := errors.Join(r.levels.Save(nil), r.levels.write(old)); err != nil {
			t.Error(err)
		}
	})
	if v, _ := d.saved(rulesData).Int32("minecraft:respawn_radius"); v != 9 {
		t.Errorf("the radius is %d", v)
	}
	if d.saved(rulesData).Has("minecraft:max_minecart_speed") {
		t.Error("a rule that is not in the game was saved")
	}
}

// counted notes what is written to the level store.
type counted struct {
	port.LevelStore
	mu    sync.Mutex
	names []string
	fail  error
}

func (c *counted) PutSaved(d *world.Dimension, name key.Key, data *nbt.Compound) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail != nil {
		return c.fail
	}
	c.names = append(c.names, strings.ReplaceAll(string(d.Key+" "+name), "minecraft:", ""))
	return c.LevelStore.PutSaved(d, name, data)
}

// begin forgets what was written and lets everything fail from now on, unless fail is nil.
func (c *counted) begin(fail error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.names, c.fail = nil, fail
}

func (c *counted) written() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.names
}

func TestOnlyChangesOfTheLevelAreWritten(t *testing.T) {
	d := newDisk(testData())
	c := &counted{LevelStore: &d.levels}
	r := start(t, d, func(o *Options) { o.Levels = c })
	radius := d.data.ID(ruleRegistry, "minecraft:respawn_radius")
	r.do(func() {
		save := func(fail error) []string {
			c.begin(fail)
			if err := r.levels.Save(nil); !errors.Is(err, fail) {
				t.Error(err)
			}
			return c.written()
		}
		save(nil)
		if got := save(nil); len(got) != 0 {
			t.Errorf("nothing changed, but %q was written", got)
		}
		r.lands[1].rules[radius]++
		if got := save(nil); !slices.Equal(got, []string{"the_nether game_rules", "overworld game_rules"}) {
			t.Errorf("a rule of the nether changed, and %q was written", got)
		}
		r.lands[0].rules[radius]++
		save(errors.New("no space"))
		if got := save(nil); len(got) != 2 {
			t.Errorf("after a failure %q was written", got)
		}
	})
}

func TestUnknownEntitiesStayInTheirFile(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	p := geom.ChunkPos{}
	r.do(func() {
		h, l := &herds{game: r.Game}, r.main().level
		strange := nbt.NewCompound().Put("id", "mod:dragon").Put("heads", int32(3))
		cow := nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", nbt.NewList(nbt.Double, 1.5, 4.0, 1.5)).Put("UUID", []int32{1, 2, 3, 4})
		h.Load(l, p, []*nbt.Compound{strange, cow, cow.Clone()})
		if saved := h.Freeze(l, p); len(saved) != 2 || saved[0] != strange {
			t.Errorf("saved %v", saved)
		}
		entities.SetFleeting(l.Ents.InChunk(p)[0], true)
		if saved := h.Freeze(l, p); len(saved) != 1 || saved[0] != strange {
			t.Errorf("saved %v, although a plugin does not want the cow to last", saved)
		}
		h.Unload(l, p)
		if saved := h.Freeze(l, p); len(saved) != 0 || len(l.Ents.InChunk(p)) != 0 {
			t.Errorf("%v stays after the chunk", saved)
		}
	})
	if r.log.count("so it is dropped") != 1 || r.log.count("stays in the file") != 1 {
		t.Errorf("log %q", r.log.lines)
	}
}

func TestCopiedEntitiesGetTheirOwnUUID(t *testing.T) {
	for _, x := range []struct {
		set        Twins
		left, says int
	}{{Twins{Within: 5}, 2, 2}, {Twins{Within: 5, Quiet: true}, 2, 0}, {Twins{Drop: true}, 1, 2}, {Twins{Within: 50}, 1, 2}} {
		r := start(t, newDisk(testData()), nil)
		r.do(func() {
			h, l := &herds{game: r.Game}, r.main().level
			r.main().settings.Twins = x.set
			cow := func(x float64) *nbt.Compound {
				return nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", nbt.NewList(nbt.Double, x, 4.0, 1.5)).Put("UUID", []int32{1, 2, 3, 4})
			}
			h.Load(l, geom.ChunkPos{}, []*nbt.Compound{cow(1.5), cow(3.5), cow(14.5)})
			if left := l.Ents.InChunk(geom.ChunkPos{}); len(left) != x.left || len(left) == 2 && left[0].UUID == left[1].UUID {
				t.Errorf("%+v: %d cows are left", x.set, len(left))
			}
		})
		if n := r.log.count("has the UUID of another entity"); n != x.says {
			t.Errorf("%+v: the log says so %d times", x.set, n)
		}
	}
}

// TestLandSaysWhereItsBeingsComeFrom: on Paper all have an origin, and animals that nobody keeps have appeared by themselves.
func TestLandSaysWhereItsBeingsComeFrom(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	r.do(func() {
		h, l, p := &herds{game: r.Game}, r.main().level, geom.ChunkPos{}
		for _, x := range []struct {
			being *nbt.Compound
			why   string
		}{
			{nbt.NewCompound().Put("id", "minecraft:cow"), "NATURAL"},
			{nbt.NewCompound().Put("id", "minecraft:cow").PutBool("PersistenceRequired", true), ""},
			{nbt.NewCompound().Put("id", "minecraft:cow").Put("Paper.SpawnReason", "BREEDING"), "BREEDING"},
			{nbt.NewCompound().Put("id", "minecraft:zombie"), ""},
			{nbt.NewCompound().Put("id", "minecraft:chest_minecart"), ""},
		} {
			h.Load(l, p, []*nbt.Compound{x.being.Put("Pos", nbt.NewList(nbt.Double, 1.5, 4.0, 1.5))})
			saved := h.Freeze(l, p)
			h.Unload(l, p)
			if len(saved) != 1 || !saved[0].Has("Paper.Origin") {
				t.Errorf("saved %v", saved)
				continue
			}
			if why, _ := saved[0].String("Paper.SpawnReason"); why != x.why {
				t.Errorf("%v is there because of %q", x.being, why)
			}
		}
	})
}

func TestRidersStayWithTheirMount(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.do(func() {
		h, l := &herds{game: r.Game}, r.main().level
		cow := func(id int32, x float64) *nbt.Compound {
			return nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", nbt.NewList(nbt.Double, x, 4.0, 1.5)).Put("UUID", []int32{1, 2, 3, id})
		}
		below := cow(1, 1.5).Put("Passengers", nbt.NewList(nbt.CompoundKind, cow(2, 17.5)))
		h.Load(l, geom.ChunkPos{}, []*nbt.Compound{below})
		if saved := h.Freeze(l, geom.ChunkPos{X: 1}); len(saved) != 0 {
			t.Errorf("the rider is saved a second time: %v", saved)
		}
		saved := h.Freeze(l, geom.ChunkPos{})
		if riders, _ := saved[0].List("Passengers"); len(saved) != 1 || riders.Len() != 1 {
			t.Errorf("saved %v", saved)
		}
		h.Unload(l, geom.ChunkPos{})
		if left := l.Ents.InChunk(geom.ChunkPos{X: 1}); len(left) != 0 {
			t.Errorf("%d riders are left behind", len(left))
		}
	})
}

func TestSky(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	s := sky{open: true, rain: 2, clear: 3}
	for range 3 {
		s.turn(random)
	}
	if s.raining || s.thundering || s.clear != 0 {
		t.Errorf("a clear sky ends with %+v", s)
	}
	s.turn(random)
	if !s.raining || !s.thundering {
		t.Errorf("no thunderstorm after a clear sky: %+v", s)
	}
	s.turn(random)
	if s.rain < rainy[0] || s.rain >= rainy[0]+rainy[1] || s.thunder < stormy[0] || s.thunder >= stormy[0]+stormy[1] {
		t.Errorf("a thunderstorm: %+v", s)
	}
	s.rain, s.thunder = 1, 1
	s.turn(random)
	s.turn(random)
	if s.raining || s.rain < dry[0] || s.rain >= dry[0]+dry[1] || s.thunder < calm[0] {
		t.Errorf("after the thunderstorm: %+v", s)
	}
	s.rain = 1
	s.turn(random)
	s.turn(random)
	if !s.raining || s.rain < rainy[0] || s.rain >= rainy[0]+rainy[1] {
		t.Errorf("rain: %+v", s)
	}
	var again sky
	again.load(s.save())
	if again.rain != s.rain || !again.raining || again.wet != 1 || again.dark != 0 {
		t.Errorf("%+v was read as %+v", s, again)
	}
	if got := len(again.messages(nil)); got != 3 {
		t.Errorf("%d messages about the rain", got)
	}
	if got := (&sky{}).messages(nil); got != nil {
		t.Errorf("messages about a clear sky: %v", got)
	}
}

func TestBorderMoves(t *testing.T) {
	l := land{border: cmds.Border{Size: 100, Target: 50, Ticks: 5}}
	for i := range 5 {
		l.turnBorder()
		if want := 100 - 10*float64(i+1); l.border.Size-want > 1e-9 || want-l.border.Size > 1e-9 {
			t.Errorf("tick %d: size %v, want %v", i, l.border.Size, want)
		}
	}
	l.turnBorder()
	if l.border.Size != 50 || l.border.Ticks != 0 {
		t.Errorf("got %+v", l.border)
	}
	l.wallData = l.saveBorder().Put("other", int32(1))
	var again land
	again.wallData = l.wallData
	if again.loadBorder(); again.border != l.border || !again.saveBorder().Has("other") {
		t.Errorf("%+v was read as %+v", l.border, again.border)
	}
}

func TestIdleGameDoesNotAllocate(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.join("Alice")
	r.do(func() {
		who := r.people[0]
		if n := testing.AllocsPerRun(100, func() {
			who.screen.Sync()
			r.main().turnBorder()
			bodies{r.Game}.Floats(r.main().level, who.body.Entity)
			bodies{r.Game}.Step(r.main().level, who.body.Entity, geom.Vec3{X: 0.1})
		}); n != 0 {
			t.Errorf("%v allocations", n)
		}
	})
}
