package cmds

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// The numbers come from the game itself.
func TestRandomSequences(t *testing.T) {
	for seed, want := range map[int64][]uint32{0: {92, 4, 596198, 1298271765, 2}, 123456789: {23, 1, 690929, 1163456847, 0}, -42: {94, 3, 706442, 711388549, 0}} {
		s := newSequence("minecraft:test/one", seed, 0, true, true)
		for i, n := range []uint32{100, 6, 1000000, 2000000000, 3} {
			if got := s.below(n); got != want[i] {
				t.Errorf("seed %d: number %d below %d is %d, want %d", seed, i, n, got, want[i])
			}
		}
	}
	g := newGame()
	c := New(g.env())
	g.says(t, c, "random value 0..99 test/one", "commands.random.sample.success(94)")
	g.says(t, c, "random value 0..5 minecraft:test/one", "commands.random.sample.success(3)")
	saved := c.Files()[sequencesFile]
	if saved == nil {
		t.Fatal("the sequences are not saved")
	}

	env := g.env()
	env.Saved = func(name key.Key) (*nbt.Compound, error) {
		if name == sequencesFile {
			return saved, nil
		}
		return nil, nil
	}
	c = New(env)
	if len(c.Files()) != 0 {
		t.Error("files are written that nobody has changed")
	}
	g.says(t, c, "random value 0..999999 test/one", "commands.random.sample.success(706442)")
	g.says(t, c, "random reset test/one", "commands.random.reset.success(minecraft:test/one)")
	g.says(t, c, "random value 0..99 test/one", "commands.random.sample.success(94)")
	g.says(t, c, "random reset test/one 0 false", "commands.random.reset.success(minecraft:test/one)")
	g.says(t, c, "random value 0..99 test/one", "commands.random.sample.success(92)")
	g.says(t, c, "random reset * 5", "commands.random.reset.all.success(1)")
	if at, _ := c.Files()[sequencesFile].Int32("salt"); at != 5 {
		t.Errorf("new sequences have the salt %d", at)
	}
}

// The numbers of the tables come from official servers with the seed 1.
func TestLootSequences(t *testing.T) {
	const three = `"pools":[{"rolls":10,"entries":[{"type":"item","name":"stone"},{"type":"item","name":"dirt"},{"type":"item","name":"oak_log"}]}]}`
	g := gameWith(map[string]string{
		"data/lab/loot_table/seq.json":   `{"random_sequence":"lab:seq",` + three,
		"data/lab/loot_table/outer.json": `{"random_sequence":"lab:outer","pools":[{"rolls":1,"entries":[{"type":"loot_table","value":"lab:seq"}]}]}`,
	})
	env := g.env()
	env.Seed = func(*tick.Level) int64 { return 1 }
	c := New(env)
	c.Run(c.ConsoleSource(true), "setblock 4 4 4 chest")
	chest := g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})
	for _, x := range []struct{ reset, table, want string }{
		{"lab:seq 5", "lab:seq", "2333332321"}, {"lab:outer 7", "lab:outer", "3131131113"}, {"lab:seq 5", "{random_sequence:'lab:seq',pools:[{rolls:5,entries:[{type:item,name:stone},{type:item,name:dirt}]}]}", "22222"},
	} {
		c.Run(c.ConsoleSource(true), "random reset "+x.reset)
		clear(chest.All())
		c.Run(c.ConsoleSource(true), "loot replace block 4 4 4 container.0 loot "+x.table)
		got := ""
		for _, s := range chest.All()[:len(x.want)] {
			got += strconv.Itoa(int(s.Item))
		}
		equal(t, x.table, got, x.want)
	}
	c.Run(c.ConsoleSource(true), "random reset lab:seq 5")
	g.says(t, c, "random value 1..100000 lab:seq", "commands.random.sample.success(59490)")
	if _, saved := c.Files()[sequencesFile]; !saved {
		t.Error("the sequences are not saved")
	}
}

func TestSchedule(t *testing.T) {
	s, said := withFunctions(map[string]string{"a": "echo a", "b": "echo b", "again": "echo again\nschedule function test:again 1t", "macro": "$$(x)", "#all": "a b"})
	pass := func(ticks int64, want ...string) {
		t.Helper()
		*said = nil
		for range ticks {
			s.passed++
			s.c.Tick()
		}
		if !slices.Equal(*said, want) {
			t.Errorf("after %d ticks they said %q, want %q", ticks, *said, want)
		}
	}
	s.says(t, s.c, "schedule function test:a 0t", "commands.schedule.same_tick")
	s.says(t, s.c, "schedule function test:none 1t", "arguments.function.unknown(test:none)")
	s.says(t, s.c, "schedule function test:a 3t", "commands.schedule.created.function(test:a, 3, 5003)")
	s.says(t, s.c, "schedule function #test:all 2t", "commands.schedule.created.tag(test:all, 2, 5002)")
	pass(1)
	pass(1, "a", "b")
	pass(1, "a")
	s.says(t, s.c, "schedule function test:b 5t", "commands.schedule.created.function(test:b, 5, 5008)")
	s.says(t, s.c, "schedule function test:b 2t", "commands.schedule.created.function(test:b, 2, 5005)")
	s.says(t, s.c, "schedule function test:b 3t append", "commands.schedule.created.function(test:b, 3, 5006)")
	pass(9, "b", "b")
	s.says(t, s.c, "schedule function test:again 1t", "commands.schedule.created.function(test:again, 1, 5013)")
	pass(3, "again", "again", "again")
	s.says(t, s.c, "schedule clear test:again", "commands.schedule.cleared.success(1, test:again)")
	s.says(t, s.c, "schedule clear test:again", "commands.schedule.cleared.failure(test:again)")
	pass(2)

	s.says(t, s.c, "schedule function #test:all 10s", "commands.schedule.created.tag(test:all, 200, 5217)")
	file := s.c.Files()[scheduleFile]
	if got, want := nbt.Format(file), `{events:[{id:"#test:all",trigger_time:5217L,callback:{type:"minecraft:function_tag",id:"test:all"}}]}`; got != want {
		t.Errorf("the file is %s, want %s", got, want)
	}
	s.c.diary = diary{}
	s.c.env.Saved = func(key.Key) (*nbt.Compound, error) { return file, nil }
	s.passed = 300
	pass(1, "a", "b")

	for protocol, want := range map[int32][3]string{
		protocol26_4 - 1: {"commands.schedule.created.tag(minecraft:tick, 2147483647, 2147488948)", "commands.schedule.created.tag(test:no, 1, 5302)", "commands.function.scheduled.no_functions(test:no)"},
		protocol26_4:     {"argument.time.tick_count_too_high", "arguments.function.tag.unknown(test:no)", "arguments.function.tag.unknown(test:no)"},
	} {
		s.data.Version.Protocol = protocol
		c := New(s.env())
		for i, line := range []string{"schedule function #tick 200000d", "schedule function #test:no 1t", "function #test:no"} {
			s.console = nil
			c.Run(c.ConsoleSource(true), line)
			equal(t, line, s.console[0], want[i])
		}
	}
}

// Functions of every tick see the time before it goes on, and what they schedule for the next one runs behind them.
func TestTickBeforeSchedule(t *testing.T) {
	s, said := withFunctions(map[string]string{
		"tick": "echo tick\nexecute store result score tick kills run time query gametime\nschedule function test:due 1t",
		"due":  "echo due\nexecute store result score due kills run time query gametime",
	})
	s.install(map[string]string{"data/minecraft/tags/function/tick.json": `{"values":["test:tick"]}`})
	clear(s.c.files)
	s.c.readFunctions()
	s.passed = 7
	s.c.Tick()
	same(t, "said", *said, "tick", "due")
	equal(t, "the time in a tick function", s.kills("tick"), 5006)
	equal(t, "the time in a scheduled one", s.kills("due"), 5007)
	s.says(t, s.c, "time query gametime", "commands.time.query.gametime(5007)")
}

// fort remembers the chunks that commands keep loaded.
type fort map[geom.ChunkPos]bool

func (f fort) Forced(*tick.Level) (list []geom.ChunkPos) {
	for at, on := range f {
		if on {
			list = append(list, at)
		}
	}
	return list
}

func (f fort) Force(_ *tick.Level, at geom.ChunkPos, on bool) bool {
	if f[at] == on {
		return false
	}
	f[at] = on
	return true
}

func TestForceload(t *testing.T) {
	g := newGame()
	env := g.env()
	reached := []geom.ChunkPos{}
	env.Forced = fort{}
	env.Reach = func(_ *tick.Level, at geom.Vec3) error {
		reached = append(reached, command.BlockAt(at).Chunk())
		return nil
	}
	c := New(env)
	g.says(t, c, "forceload query", "commands.forceload.added.none(minecraft:overworld)")
	g.says(t, c, "forceload add -1 17", "commands.forceload.added.single([-1, 1], minecraft:overworld)")
	if !slices.Equal(reached, []geom.ChunkPos{{X: -1, Z: 1}}) {
		t.Errorf("the next command finds %v", reached)
	}
	g.says(t, c, "forceload add -1 17", "commands.forceload.added.failure")
	g.says(t, c, "forceload query -16 16", "commands.forceload.query.success([-1, 1], minecraft:overworld)")
	g.says(t, c, "forceload query 0 0", "commands.forceload.query.failure([0, 0], minecraft:overworld)")
	g.says(t, c, "forceload query", "commands.forceload.list.single(minecraft:overworld, [-1, 1])")
	g.says(t, c, "forceload add 32 0 0 16", "commands.forceload.added.multiple(6, minecraft:overworld, [0, 0], [2, 1])")
	g.says(t, c, "forceload add 0 0 1600 1600", "commands.forceload.toobig(256, 10201)")
	g.says(t, c, "forceload add 30000001 0", "argument.pos.outofworld")
	g.says(t, c, "forceload remove 0 0 16 0", "commands.forceload.removed.multiple(2, minecraft:overworld, [0, 0], [1, 0])")
	g.says(t, c, "forceload remove 0 0", "commands.forceload.removed.failure")
	g.says(t, c, "forceload remove all", "commands.forceload.removed.all(minecraft:overworld)")
	g.says(t, c, "forceload query", "commands.forceload.added.none(minecraft:overworld)")
}

// drum is how time passes in tests.
type drum struct{ now tick.Pace }

func (d *drum) Pace() tick.Pace   { return d.now }
func (d *drum) SetRate(r float64) { d.now.Rate = r }
func (d *drum) Freeze(on bool)    { d.now.Frozen = on }
func (d *drum) Sprint(n int) bool { was := d.now.Sprint > 0; d.now.Sprint = n; return was }
func (d *drum) StopSprint() bool  { was := d.now.Sprint > 0; d.now.Sprint = 0; return was }
func (d *drum) StopStep() bool    { was := d.now.Steps > 0; d.now.Steps = 0; return was }
func (d *drum) Step(n int) bool   { d.now.Steps = n; return d.now.Frozen }
func (d *drum) Percentiles() (half, most, nearly time.Duration, sample int) {
	return time.Millisecond, 2 * time.Millisecond, 3500 * time.Microsecond, 100
}

func TestTickCommand(t *testing.T) {
	g := newGame()
	env := g.env()
	env.Pace, env.Rates = &drum{tick.Pace{Rate: 20}}, func() Rates { return Rates{MSPT: [3]time.Duration{12 * time.Millisecond}} }
	c := New(env)
	query := func(first, second string) {
		t.Helper()
		g.says(t, c, "tick query", first, second, "commands.tick.query.percentiles(1.0, 2.0, 3.5, 100)")
	}
	query("commands.tick.status.running", "commands.tick.query.rate.running(20.0, 12.0, 50.0)")
	g.says(t, c, "tick rate 100", "commands.tick.rate.success(100.0)")
	query("commands.tick.status.lagging", "commands.tick.query.rate.running(100.0, 12.0, 10.0)")
	g.says(t, c, "tick rate 0.5", "argument.float.low", "tick rate 0.5command.context.here")
	g.says(t, c, "tick step", "commands.tick.step.fail")
	g.says(t, c, "tick freeze", "commands.tick.status.frozen")
	query("commands.tick.status.frozen", "commands.tick.query.rate.running(100.0, 12.0, 10.0)")
	g.says(t, c, "tick step 2s", "commands.tick.step.success(40)")
	g.says(t, c, "tick step stop", "commands.tick.step.stop.success")
	g.says(t, c, "tick step stop", "commands.tick.step.stop.fail")
	g.says(t, c, "tick unfreeze", "commands.tick.status.running")
	g.says(t, c, "tick sprint stop", "commands.tick.sprint.stop.fail")
	g.says(t, c, "tick sprint 1d", "commands.tick.status.sprinting")
	query("commands.tick.status.sprinting", "commands.tick.query.rate.sprinting(100.0, 12.0)")
	g.says(t, c, "tick sprint 1d", "commands.tick.sprint.stop.success", "commands.tick.status.sprinting")
	g.console = nil
	c.Sprinted(2000, time.Second)
	if want := []string{"commands.tick.sprint.report(2000, 0.50)"}; !slices.Equal(g.console, want) {
		t.Errorf("the report is %q", g.console)
	}
}

func TestSpreadOverNothing(t *testing.T) {
	g := newGame()
	g.join("Ann", 0, 0, 40, 0)
	g.says(t, New(g.env()), "spreadplayers 5 5 1 4 false Ann", "commands.spreadplayers.failed.entities(1, 5.5, 5.5, 0.00)")
	g.says(t, New(g.env()), "spreadplayers 5.0 0.0 1 4 false Ann", "commands.spreadplayers.failed.entities(1, 5.0, 0.0, 0.00)")
}

// TestSpreadIntoNewLand: only what counts on the result waits for land with everything else.
func TestSpreadIntoNewLand(t *testing.T) {
	g := newGame()
	ann, cow := g.join("Ann", 0, 0, 40, 0), g.spawn(g.data.ID("minecraft:entity_type", "minecraft:cow"), 0, 1, 40, 1)
	held, reached := 0, 0
	env := g.env()
	env.Reach = func(*tick.Level, geom.Vec3) error { reached++; return nil }
	env.Fetch = func(l *tick.Level, at []geom.ChunkPos, done func(error)) func() {
		held++
		g.lands = append(g.lands, func() {
			for _, p := range at {
				if l.Blocks.Column(p) != nil {
					continue
				}
				col := l.Dim.NewColumn(p)
				if err := l.Blocks.(*world.World).Add(col); err != nil {
					t.Fatal(err)
				}
				for x := range int32(16) {
					for z := range int32(16) {
						if p.X%2 != 0 { // or there is only the void
							col.Set(x, 4, z, g.data.Blocks[g.data.ID("minecraft:block", "minecraft:stone")].Default)
						}
					}
				}
			}
			done(nil)
		})
		return func() { held-- }
	}
	c := New(env)
	g.console = nil
	if n, ok := c.Run(c.ConsoleSource(false), "spreadplayers 800 800 1 100 false @e"); n != 1 || !ok || len(g.console) > 0 || ann.body.Body.Pos.X > 100 {
		t.Fatalf("before the land is there: %d, %v, %q", n, ok, g.console)
	}
	for rounds := 0; len(g.lands) > 0; rounds++ {
		if held != 1 || rounds > 100 || c.running {
			t.Fatalf("%d are held in round %d, running %v", held, rounds, c.running)
		}
		next := g.lands[0]
		g.lands = g.lands[1:]
		next()
	}
	if len(g.console) != 1 || !strings.HasPrefix(g.console[0], "commands.spreadplayers.success.entities(2, 800.5, 800.5, ") || held != 0 || reached != 0 {
		t.Errorf("it says %q, %d are held, %d times everybody waited", g.console, held, reached)
	}
	for _, e := range []*entity.Entity{ann.body, cow} {
		if at := e.Body.Pos; at.X < 700 || at.X > 901 || at.Z < 700 || at.Z > 901 || at.Y != 5 {
			t.Errorf("somebody is at %v", at)
		}
	}
	block := c.ConsoleSource(false)
	block.Machine = true
	c.Run(block, "spreadplayers 4000 4000 1 100 false Ann")
	if reached == 0 || held != 0 {
		t.Errorf("a command block waited for land %d times, %d are held", reached, held)
	}
	env.Fetch = func(_ *tick.Level, at []geom.ChunkPos, done func(error)) func() {
		held++
		g.lands = append(g.lands, func() { done(nil) })
		return func() { held-- }
	}
	c, g.console, g.lands = New(env), nil, nil
	c.Run(c.ConsoleSource(false), "spreadplayers 8000 8000 1 100 false Ann")
	rounds := 0
	for ; len(g.lands) > 0 && rounds < 10000; rounds++ {
		next := g.lands[0]
		g.lands = g.lands[1:]
		next()
	}
	if rounds < 200 || rounds > 300 || held != 0 || len(g.console) != 1 || !strings.HasPrefix(g.console[0], "commands.spreadplayers.failed.entities(1, ") {
		t.Errorf("where nothing is: %d rounds, %d are held, %q", rounds, held, g.console)
	}
}

func TestSpreadplayers(t *testing.T) {
	g := newGame()
	c := New(g.env())
	names := []string{"Ann", "Bob", "Cid", "Dan"}
	for i, name := range names {
		g.join(name, 0, float64(i), 40, 0)
	}
	g.says(t, c, "spreadplayers 0 0 1 5 under -100 false @a", "commands.spreadplayers.failed.invalid.height(-100, "+strconv.Itoa(int(g.levels[0].Dim.MinY))+")")
	c.Run(c.ConsoleSource(false), "fill 0 0 0 9 0 9 minecraft:stone")
	g.console = nil
	n, ok := c.Run(c.ConsoleSource(false), "spreadplayers 5 5 3 4 false @a")
	if !ok || n != len(names) {
		t.Fatalf("%d players are spread: %q", n, g.console)
	}
	for i, p := range g.online {
		at := p.Body().Body.Pos
		if math.Abs(at.X-5.5) > 4.5 || math.Abs(at.Z-5.5) > 4.5 || at.X != math.Floor(at.X)+0.5 {
			t.Errorf("%s is at %v", names[i], at)
		}
		for _, o := range g.online[:i] {
			if b := o.Body().Body.Pos; math.Hypot(at.X-b.X, at.Z-b.Z) < 1.5 {
				t.Errorf("%v and %v are too close", at, b)
			}
		}
	}
	g.console = nil
	if _, ok := c.Run(c.ConsoleSource(false), "spreadplayers 8 8 50 2 false @a"); ok || len(g.console) != 1 || !strings.HasPrefix(g.console[0], "commands.spreadplayers.failed.entities(4, 8.5, 8.5, ") {
		t.Errorf("four players find room: %q", g.console)
	}
}

// guide knows a village and a desert.
type guide struct{}

func (guide) Locate(_ *tick.Level, _ geom.BlockPos, biome bool, name string, done func(*geom.BlockPos, key.Key)) {
	switch {
	case strings.HasPrefix(name, "#"):
		done(&geom.BlockPos{X: 30, Y: 0, Z: -40}, "minecraft:village_plains")
	case biome:
		done(&geom.BlockPos{X: 0, Y: 64, Z: 0}, "minecraft:desert")
	default:
		done(nil, "")
	}
}

func TestLocate(t *testing.T) {
	g := gameWith(map[string]string{"data/minecraft/worldgen/structure/mansion.json": "{}", "data/test/worldgen/biome/desert.json": "{}", "data/minecraft/tags/worldgen/structure/village.json": "{}"})
	c := New(g.env())
	g.says(t, c, "locate structure mansion", "commands.locate.structure.not_found(minecraft:mansion)")
	g.says(t, c, "locate structure #village", "commands.locate.structure.success(#minecraft:village (minecraft:village_plains), chat.square_brackets(chat.coordinates(30, ~, -40)), 52)")
	g.says(t, c, "locate biome test:desert", "commands.locate.biome.success(test:desert, chat.square_brackets(chat.coordinates(0, 64, 0)), 11)")
	g.says(t, c, "locate structure none", "argument.resource.not_found(minecraft:none, minecraft:worldgen/structure)", "...cture nonecommand.context.here")
	g.says(t, c, "locate biome #none", "argument.resource_tag.not_found(minecraft:none, minecraft:worldgen/biome)", "...iome #nonecommand.context.here")
}
