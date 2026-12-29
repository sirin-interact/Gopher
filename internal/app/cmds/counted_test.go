package cmds

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Whatever a line does with something large counts, as work or as bytes that are stored.
func TestCounted(t *testing.T) {
	const (
		size  = 1 << 16
		name  = 2 * size / copiedPerWork // a name is in its hover text, too
		data  = "{l:["                   // with 1000 numbers
		whole = 1000 * 32
	)
	numbers := strings.Repeat("1,", 1000) + "]}"
	stack := "stone[custom_data=" + data + numbers + "]"
	roll := `loot {pools:[{rolls:1,entries:[{type:"item",name:"stone",functions:[{function:"set_components",components:{custom_data:` + data + numbers + "}}]}]}]}"
	names := make([]string, size)
	for i := range names {
		names[i] = "t" + strconv.Itoa(i)
	}
	criteria := make([]string, 1600)
	for i := range criteria {
		criteria[i] = "c" + strconv.Itoa(i) + "=false"
	}
	for _, x := range []struct {
		line          string
		effort, bytes int // at least
	}{
		{"data remove storage test:s l[0]", size / 64 / movedPerWork, 0},
		{`data modify storage test:s l append value "x"`, size / movedPerWork, 0},
		{`data modify storage test:s l[0] set value "x"`, size / movedPerWork, 0},
		{`data modify storage test:s c set compute default integer {type:"sum",summands:[` + strings.Repeat("0,", 1000) + "]}", 1000 * 32 / 8, 0},
		{"data modify storage test:s c set compute default integer test:long", 100_000 * 2 / 8, 0},
		{"data modify storage test:s c set from storage test:deep " + strings.Repeat("a.", 199) + "a", 200 / reachedPerWork, 0},
		{"execute if data storage test:deep " + strings.Repeat("a.", 199) + "a", 200 / reachedPerWork, 0},
		{"execute if items entity Alice weapon *[enchantments~[" + strings.Repeat("{},", 1000) + "]]", 3 * 1000 / reachedPerWork, 0},
		{"clear Alice *[enchantments~[" + strings.Repeat("{enchantments:[sharpness,smite]},", 1000) + "]] 0", 3 * 3000 / reachedPerWork, 0},
		{"execute if entity @a[" + strings.Repeat("name=!x,", 1600) + "]", 2 * 1600 / asksPerWork, 0},
		{"execute if entity @a[" + strings.Repeat("nbt=!{a:1},", 1600) + "]", 2 * 1600 / asksPerWork, 0},
		{"execute if entity @a[advancements={a:b={" + strings.Join(criteria, ",") + "}}]", 2 * 1600 / asksPerWork, 0},
		{"execute if entity @e[type=pig," + strings.Repeat("tag=!x,", 100) + "]", 100 * size / tagsPerWork, 0},
		{"execute if entity @e[type=pig,name=!x]", size / copiedPerWork, 0},
		{"execute as @e[type=pig] run difficulty hard", 2 * name, 0}, // to Alice and the log
		{"execute as @e[type=pig] run say hi", 3 * name, 0},          // to Alice, Bob and the log
		{"execute as @e[type=pig] run me hi", 3 * name, 0},
		{"execute as @e[type=pig] run tell @a hi", 4 * name, 0},
		{"help", 50, 0},
		{"summon cow 1 2 3 " + data + numbers, whole / copiedPerWork, whole},
		{"summon cow 1 2 3 {Passengers:[" + strings.Repeat(`{id:"pig",Passengers:[{id:"pig"}]},`, 500) + "]}", 1000 * dropEffort, 0},
		{"setblock 1 2 3 chest" + data + numbers, whole / copiedPerWork, whole},
		{"fill 0 0 0 1 1 1 chest" + data + numbers, whole / copiedPerWork, 8 * whole},
		{"give @a " + stack + " 640", 20 * (giveEffort + whole/copiedPerWork), 0},
		{"loot give @a " + roll, rollEffort + 2*(dropEffort+whole/copiedPerWork), 0},
		{"loot spawn 1 2 3 " + roll, rollEffort + dropEffort + whole/copiedPerWork, 0},
		{"loot insert 4 5 6 " + roll, rollEffort + whole/copiedPerWork, 0},
		{"scoreboard players list", 1000, 0},
		{"scoreboard players set * kills 1", 1000, 0},
		{"scoreboard players operation * kills += * kills", 1000 * 1000, 0},
	} {
		s, _ := withFunctions(nil)
		s.install(map[string]string{"data/test/context_int_provider/long.json": `{"type":"sum","summands":[` + strings.Repeat("0,", 100_000-1) + "0]}"})
		clear(s.c.files)
		s.run("summon pig 9 9 9")
		all := s.levels[0].Ents.(*store).all
		pig := all[len(all)-1]
		pig.Tags, pig.Extra = names, nbt.NewCompound().Put("CustomName", strings.Repeat("x", size))
		s.run("setblock 4 5 6 chest")
		if err := s.c.storageHolder("test:s").edit(put("l", &nbt.List{Kind: nbt.Byte, Items: slices.Repeat([]any{int8(1)}, size)})); err != nil {
			t.Fatal(err)
		}
		s.run("data merge storage test:deep " + strings.Repeat("{a:", 200) + "1" + strings.Repeat("}", 200))
		for i := range 1000 {
			s.setScore(names[i], "kills", 0)
		}
		s.run("give Alice diamond_sword[enchantments={sharpness:1,smite:1,binding_curse:1}]")
		src := s.c.ConsoleSource(false)
		end := s.c.begin(src)
		_, ok := s.c.Run(src, x.line)
		effort, bytes := usualEffort-s.c.effort, s.c.copied
		end()
		if !ok || effort < x.effort || bytes < x.bytes {
			t.Errorf("%.60s is %d work and %d bytes, want %d and %d, says %.100q", x.line, effort, bytes, x.effort, x.bytes, s.console)
		}
	}
}

// A list is made also where nobody reads it, as in a function.
func TestCountedLists(t *testing.T) {
	const count = 100
	s, _ := withFunctions(nil)
	for i := range count {
		n := strconv.Itoa(i)
		for _, line := range []string{"scoreboard objectives add o" + n + " dummy", "scoreboard players set x o" + n + " 1", "team add t" + n, "team join t0 m" + n} {
			if _, ok := s.run(line); !ok {
				t.Fatal(line, s.console)
			}
		}
	}
	for _, line := range []string{"scoreboard objectives list", "scoreboard players list x", "team list", "team list t0"} {
		if n, err := repeated(t, s.c, 1, line); n != 1 || usualEffort-s.c.effort < listEffort*count {
			t.Errorf("%s is %d work, %v", line, usualEffort-s.c.effort, err)
		}
	}
}

// Every advancement and every recipe counts for every player, and the line is done before that ends it.
func TestCountedProgress(t *testing.T) {
	for line, changes := range map[string]int{
		"advancement grant @a everything": 2 * len(goals), "advancement grant Alice from story/stone": 3, "advancement grant @a only test:end": 2,
		"recipe give @a *": 2 * 3, "recipe give Alice stick": 1,
	} {
		for _, left := range []int{usualEffort, changes*changeEffort - 1} {
			g := newGame()
			g.join("Alice", 0, 0, 0, 0)
			g.join("Bob", 0, 0, 0, 0)
			c := New(g.withLedger())
			end := c.begin(c.ConsoleSource(true))
			c.effort = left
			n, ok := c.Run(c.ConsoleSource(true), line)
			if used := left - c.effort; !ok || n != changes || used < changes*changeEffort || (c.left < 0) != (left < usualEffort) {
				t.Errorf("%s with %d: result %d, %d work", line, left, n, used)
			}
			end()
		}
	}
}

// The log reads what is said when nobody is there.
func TestCountedAlone(t *testing.T) {
	for _, word := range []string{"say", "me"} {
		g := newGame()
		g.online = nil
		g.spawn(1, 0, 1, 2, 3).Extra = nbt.NewCompound().Put("CustomName", strings.Repeat("x", 1000*copiedPerWork))
		c := New(g.env())
		src := c.ConsoleSource(false)
		end := c.begin(src)
		_, ok := c.Run(src, "execute as @e[x=1,y=2,z=3,distance=..1] run "+word+" hi")
		if effort := usualEffort - c.effort; !ok || effort < 2000 {
			t.Errorf("%s is %d work, says %.100q", word, effort, g.console)
		}
		end()
	}
}

// The filter of a fill is asked once, whatever the blocks get. Without work for all of it no block changes.
func TestFillAsksOnce(t *testing.T) {
	const count = 64
	work := func(block string, left int) (used, n int) {
		s := newStepped()
		s.run("fill 0 0 0 3 3 3 chest{x:[" + strings.Repeat("1,", 1000) + "]}")
		src := s.c.ConsoleSource(true)
		defer s.c.begin(src)()
		s.c.effort = left
		n, _ = s.c.Run(src, "fill 0 0 0 3 3 3 "+block+" replace chest{x:[1]}")
		return left - s.c.effort, n
	}
	plain, n := work("stone", usualEffort)
	equal(t, "blocks", n, count)
	if used, n := work("dirt{a:1}", usualEffort); used > plain+1 || n != count {
		t.Errorf("%d blocks with data are %d work, without data it is %d", n, used, plain)
	}
	for _, block := range []string{"stone", "dirt{a:1}"} {
		if used, n := work(block, plain/2); used < plain/2 || n != 0 {
			t.Errorf("%d blocks became %s with half of the work", n, block)
		}
	}
}

// pairs breaks the block above, too.
type pairs struct{ editor }

func (p pairs) Break(l *tick.Level, at geom.BlockPos) bool {
	l.Blocks.Set(geom.BlockPos{X: at.X, Y: at.Y + 1, Z: at.Z}, 0)
	return p.editor.Break(l, at)
}

// A block that goes together with another one is not there any more for the filter.
func TestFillBreaksPairs(t *testing.T) {
	g := newGame()
	env := g.env()
	env.Blocks = pairs{editor{g}}
	c := New(env)
	c.Run(c.ConsoleSource(true), "fill 0 0 0 0 1 0 dirt")
	n, _ := c.Run(c.ConsoleSource(true), "fill 0 0 0 0 1 0 stone replace dirt destroy")
	equal(t, "blocks", n, 1)
}

// Only the blocks that get data count as such.
func TestFillCountsItsData(t *testing.T) {
	const data = "{x:[1,2,3]}"
	size := command.Size(compound(data))
	for line, blocks := range map[string]int{
		"fill 0 0 0 3 3 3 chest" + data: 64, "fill 0 0 0 3 3 3 chest" + data + " outline": 56, "fill 3 3 3 0 0 0 chest" + data + " hollow": 56, "fill 0 0 0 3 0 3 chest" + data + " outline": 16,
		"fill 0 0 0 3 3 1 chest" + data + " hollow": 32, "fill 0 0 0 3 3 3 chest" + data + " keep": 3, "fill 0 0 0 3 3 3 chest" + data + " replace dirt": 2, "fill 0 0 0 3 3 3 chest" + data + " replace dirt hollow": 1,
	} {
		g := newGame()
		c := New(g.env())
		src := c.ConsoleSource(true)
		for _, before := range []string{"fill 0 0 0 3 3 3 stone", "fill 1 1 1 1 1 3 dirt", "fill 0 0 0 2 0 0 air", "setblock 1 1 2 stone"} {
			c.Run(src, before)
		}
		end := c.begin(src)
		if n, ok := c.Run(src, line); !ok || n == 0 || c.copied != blocks*size {
			t.Errorf("%s fills %d and counts %d bytes, want %d", line, n, c.copied, blocks*size)
		}
		end()
	}
}
