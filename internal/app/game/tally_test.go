package game

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestForcedStatistics(t *testing.T) {
	c := loadTally(nil, 0)
	c.force(map[key.Key]int32{sinceRest: 5, mobKills: 7})
	c.slept(100)
	c.add(custom, mobKills, 3)
	c.add(killed, mobKills, 3)
	if rest, kills, others := c.get(custom, sinceRest, 200), c.get(custom, mobKills, 200), c.get(killed, mobKills, 200); rest != 5 || kills != 7 || others != 3 {
		t.Errorf("got %d, %d, %d", rest, kills, others)
	}
}

func TestTally(t *testing.T) {
	play, death := durations[0], sinceDeath
	saved := nbt.NewCompound().Put("minecraft:custom", nbt.NewCompound().Put(string(play), int32(100)).Put(string(deaths), int32(math.MaxInt32))).
		Put("minecraft:crafted", nbt.NewCompound().Put("minecraft:torch", int32(4)))
	c := loadTally(saved, 50)
	if n := c.get(custom, play, 70); n != 120 {
		t.Errorf("played %d ticks", n)
	}
	if n := c.get(custom, play, 60); n != 120 {
		t.Errorf("played %d ticks after a look back", n)
	}
	c.died(80)
	c.add(custom, deaths, 1)
	if alive, all := c.get(custom, death, 85), c.get(custom, deaths, 85); alive != 5 || all != math.MaxInt32 {
		t.Errorf("%d ticks after death number %d", alive, all)
	}
	again := loadTally(c.save(90), 0)
	if n := again.get("minecraft:crafted", "minecraft:torch", 0); n != 4 {
		t.Errorf("%d of what the game does not count", n)
	}
	if n := again.get(custom, play, 1<<40); n != math.MaxInt32 {
		t.Errorf("played %d ticks in all eternity", n)
	}
	if n := loadTally(nil, 0).get(mined, "a:b", 0); n != 0 {
		t.Errorf("%d for somebody new", n)
	}
}

func TestTallyOfWays(t *testing.T) {
	c := loadTally(nbt.NewCompound().Put("minecraft:custom", nbt.NewCompound().Put("minecraft:walk_one_cm", int32(math.MaxInt32-5)).Put("minecraft:jump", int32(2))), 7)
	for i := range ways {
		c.gone[i] += uint64(i) + 1
	}
	again := loadTally(c.save(7), 7) // in the tick in which the player came
	for i, name := range wayNames {
		want := int32(i) + 1
		switch way(i) {
		case walks:
			want = math.MaxInt32 - 4
		case jumps:
			want += 2
		}
		if n, saved := c.get(custom, name, 7), again.get(custom, name, 7); n != want || saved != want {
			t.Errorf("%s: %d and %d after a restart, want %d", name, n, saved, want)
		}
	}
	c.gone[walks] = math.MaxUint32
	if n := c.get(custom, wayNames[walks], 7); n != math.MaxInt32 {
		t.Errorf("%d for a long way", n)
	}
}

// TestStatisticsAreAskedForOften has a client ask far more often than a person can.
func TestStatisticsAreAskedForOften(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	a.settle()
	many := make([]in.Message, 500)
	for i := range many {
		many[i] = in.WantStats{}
	}
	a.push(many...)
	a.settle()
	n := 0
	for _, m := range a.read() {
		if _, ok := m.(*out.Statistics); ok {
			n++
		}
	}
	if n == 0 || n > 10 {
		t.Errorf("%d answers", n)
	}
}

func TestStatisticsOfPlayers(t *testing.T) {
	d := newDisk(testData())
	counting := func(o *Options) { o.Statistics = true }
	r := start(t, d, counting)
	a := r.join("Alice")
	who, p := a.person(), a.at()
	r.do(func() { who.screen.Inv.Set(0, item.Stack{Item: itemOf(d.data, "minecraft:iron_pickaxe"), Count: 1}) })
	dig := func(z int32) {
		at := geom.BlockPos{X: int32(p.X) + 1, Y: 3, Z: int32(p.Z) + z}
		a.push(in.Dig{Action: in.StartDig, Pos: at, Seq: 1})
		a.settle()
		a.push(in.Dig{Action: in.FinishDig, Pos: at, Seq: 2})
		r.until("the hole", func() bool { return r.block(at) == 0 })
	}
	dig(0)
	r.run("gamemode creative Alice")
	dig(1)
	r.run("kill Alice")
	r.do(func() {
		for name, want := range map[key.Key]int32{deaths: 1, leaves: 0, "minecraft:nonsense": 0} {
			if n := r.statistic(who.body, custom, name); n != want {
				t.Errorf("%s: %d", name, n)
			}
		}
		if n := r.statistic(who.body, mined, "minecraft:stone"); n != 1 {
			t.Errorf("%d blocks are mined", n)
		}
	})
	r.run("kick Alice")
	r.until("the goodbye", func() bool { return r.log.count("left the game") > 0 })
	r.stop(server.ExitOK)

	r = start(t, d, counting)
	b := r.join("Alice").person()
	r.do(func() {
		if left, dead, played := r.statistic(b.body, custom, leaves), r.statistic(b.body, custom, deaths), r.statistic(b.body, custom, durations[0]); left != 1 || dead != 1 || played == 0 {
			t.Errorf("Alice left %d times, died %d times and played %d ticks", left, dead, played)
		}
		if b.body.Kept().Has(savedTally) {
			t.Error("the statistics are saved twice")
		}
	})
}
