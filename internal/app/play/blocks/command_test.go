package blocks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// tape takes down the commands that blocks run. Those that begin with "no" fail.
type tape struct {
	lines []string
	ticks []int64
	s     *scene
}

func (r *tape) Run(m *machine.Machine, at machine.Place) int32 {
	r.lines, r.ticks = append(r.lines, m.Command), append(r.ticks, r.s.l.world.Time)
	m.Say(text.Plain("ran "+m.Command), "now")
	if strings.HasPrefix(m.Command, "no") {
		return 0
	}
	return 1
}

func (r *tape) take() string {
	list := strings.Join(r.lines, ",")
	r.lines, r.ticks = nil, nil
	return list
}

func commandScene(t *testing.T, d *registry.Data) (*scene, *tape) {
	r := &tape{}
	s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Machines = r }).floor()
	r.s = s
	if _, err := d.ParseState("command_block"); err != nil {
		t.Skip("no command blocks")
	}
	return s, r
}

// order puts a command block down as /setblock does.
func (s *scene) order(p pos, kind, data string) {
	s.t.Helper()
	b := s.written(kind)
	v, err := nbt.Parse(data)
	if err != nil {
		s.t.Fatal(err)
	}
	b.Data = v.(*nbt.Compound)
	was := s.l.get(p)
	s.b.Place(s.l.Level, p, b, false)
	s.b.Notify(s.l.Level, p, was)
}

func TestCommandBlocksRun(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, r := commandScene(t, d)
		at := p3(0, 1, 0)
		s.order(at, "command_block[facing=east]", `{Command:"one"}`)
		s.order(p3(1, 1, 0), "chain_command_block[facing=up]", `{Command:"two",auto:1b}`)
		s.order(p3(1, 2, 0), "chain_command_block[facing=up]", `{Command:"idle"}`)
		s.order(p3(1, 3, 0), "chain_command_block[facing=up]", `{Command:"no",auto:1b}`)
		s.order(p3(1, 4, 0), "chain_command_block[facing=up,conditional=true]", `{Command:"never",auto:1b}`)
		s.order(p3(1, 5, 0), "chain_command_block[facing=up]", `{Command:"last",auto:1b}`)
		if s.run(5); len(r.lines) != 0 {
			t.Fatalf("it runs %q without power", r.lines)
		}
		s.put(p3(0, 1, 1), "redstone_block")
		if s.run(5); r.take() != "one,two,no,last" {
			t.Fatal("the chain does not run")
		}
		if commandMeasure(s.l, at, s.l.get(at)) != 1 || commandMeasure(s.l, p3(1, 3, 0), s.l.get(p3(1, 3, 0))) != 0 {
			t.Error("comparators read the wrong number")
		}
		if s.run(20); len(r.lines) != 0 {
			t.Fatal("one impulse runs it twice")
		}
		s.put(p3(0, 1, 1), "air")
		s.put(p3(0, 1, 1), "redstone_block")
		if s.run(5); r.take() != "one,two,no,last" {
			t.Fatal("the next impulse does nothing")
		}
		saved := s.b.Saved(s.l.Level, at)
		if on, _ := saved.Bool("powered"); !on {
			t.Error("it does not know that it has power")
		}
		if said, _ := saved.Compound("LastOutput"); !strings.Contains(nbt.Format(said), "ran one") {
			t.Errorf("it said %s", nbt.Format(saved))
		}
		s.rules["minecraft:command_blocks_work"] = 0
		s.put(p3(0, 1, 1), "air")
		s.put(p3(0, 1, 1), "redstone_block")
		if s.run(5); len(r.lines) != 0 {
			t.Error("the game rule does not switch it off")
		}
	})
}

func TestRepeatingCommandBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, r := commandScene(t, d)
		at := p3(0, 1, 0)
		s.order(at, "repeating_command_block[facing=east]", `{Command:"again",auto:1b}`)
		if s.run(10); len(r.lines) < 9 || len(r.lines) > 10 {
			t.Fatalf("it ran %d times in 10 ticks", len(r.lines))
		}
		for i := range r.ticks[1:] {
			if r.ticks[i+1] != r.ticks[i]+1 {
				t.Fatalf("it ran at %v", r.ticks)
			}
		}
		// An operator makes it wait for power.
		if !s.b.Command(s.l.Level, &Order{Pos: at, Command: "again", Mode: uint8(repeating), Tracks: true}) {
			t.Fatal("it cannot be changed")
		}
		s.run(2)
		r.take()
		if s.run(5); len(r.lines) != 0 {
			t.Fatalf("it still runs: %v", r.lines)
		}
		s.put(p3(0, 1, 1), "redstone_block")
		if s.run(5); len(r.lines) < 4 {
			t.Fatalf("it runs %d times with power", len(r.lines))
		}
		s.b.Command(s.l.Level, &Order{Pos: at, Command: "once", Mode: uint8(impulse), Tracks: false, Always: true})
		s.run(3)
		r.take()
		s.expect(at, "command_block[facing=east]")
		if s.run(5); len(r.lines) != 0 {
			t.Errorf("an impulse block runs %v", r.lines)
		}
		if saved := s.b.Saved(s.l.Level, at); saved.Has("LastOutput") {
			t.Error("it keeps what it does not track")
		}
	})
}

// The same block keeps running or waiting. Only auto that comes on lets it begin.
func TestCommandBlocksAreSetAgain(t *testing.T) {
	s, r := commandScene(t, readyVersion(t))
	at := p3(0, 1, 0)
	for i, x := range []struct{ kind, data, runs string }{
		{"command_block", `{Command:"one",auto:1b}`, "one"},
		{"command_block", `{Command:"two",auto:1b}`, ""},
		{"command_block[facing=up]", `{Command:"two",auto:1b}`, ""},
		{"command_block[facing=up]", `{Command:"two"}`, ""},
		{"command_block[facing=up]", `{Command:"two",auto:1b}`, "two"},
		{"chain_command_block", `{Command:"three",auto:1b}`, ""},
		{"command_block", `{Command:"four",auto:1b}`, "four"},
		{"stone", `{}`, ""},
		{"command_block", `{Command:"four",auto:1b}`, "four"},
	} {
		s.order(at, x.kind, x.data)
		if s.run(5); strings.Join(r.lines, ",") != x.runs {
			t.Errorf("%d: %s%s runs %v, not %q", i, x.kind, x.data, r.lines, x.runs)
		}
		r.take()
	}
	b := s.written("command_block")
	b.Data = nbt.NewCompound().Put("Command", "five")
	for i, want := range []bool{true, false} {
		if s.b.Place(s.l.Level, at, b, false) != want {
			t.Errorf("%d: the same data again changes a block: %t", i, !want)
		}
	}
}

// A block that commands turn keeps all that it holds and knows. Another block begins with nothing, and nothing is dropped.
func TestCommandsTurnBlocks(t *testing.T) {
	s := sceneOf(t, readyVersion(t), "minecraft:overworld").floor()
	at := p3(0, 1, 0)
	for _, x := range [][4]string{
		{"chest[facing=north]", `{CustomName:"Box",Items:[{Slot:0b,id:"minecraft:stone",count:5}]}`, "chest[facing=east]", "trapped_chest[facing=east]"},
		{"furnace[facing=north]", `{CustomName:"F",lit_time_remaining:100s,lit_total_time:200s,Items:[{Slot:0b,id:"minecraft:stone",count:5}]}`, "furnace[facing=east]", "smoker"},
		{"oak_sign[rotation=0]", `{front_text:{messages:["a","b","c","d"]}}`, "oak_sign[rotation=4]", "spruce_sign[rotation=4]"},
		{"command_block[facing=north]", `{Command:"seed",CustomName:"C"}`, "command_block[facing=up]", "chain_command_block[facing=up]"},
	} {
		data := x[1]
		s.order(at, x[0], data)
		was := nbt.Format(s.b.EntityData(s.l.Level, at))
		s.put(at, x[2])
		if now := nbt.Format(s.b.EntityData(s.l.Level, at)); now != was {
			t.Errorf("%s was %s, and is %s", x[2], was, now)
		}
		s.put(at, x[3])
		for _, held := range []string{"Box", "stone", "seed", `"a"`} {
			if now := nbt.Format(s.b.EntityData(s.l.Level, at)); strings.Contains(now, held) {
				t.Errorf("%s has %s", x[3], now)
			}
		}
		s.put(at, "air")
	}
}

func TestEmptyShulkerBoxes(t *testing.T) {
	s := sceneOf(t, readyVersion(t), "minecraft:overworld").floor()
	at := p3(0, 1, 0)
	for _, x := range []struct {
		block, data string
		told        bool
	}{
		{"shulker_box", `{Items:[{Slot:0b,id:"minecraft:stone",count:5}]}`, true}, {"shulker_box", `{Items:[]}`, false}, {"chest", `{Items:[]}`, true}, {"hopper", `{}`, true},
	} {
		if s.order(at, x.block, x.data); s.b.EntityData(s.l.Level, at).Has("Items") != x.told {
			t.Errorf("%s%s is saved as %s", x.block, x.data, nbt.Format(s.b.EntityData(s.l.Level, at)))
		}
	}
}

func TestConditionalCommandBlocks(t *testing.T) {
	s, r := commandScene(t, readyVersion(t))
	for i, first := range []string{"yes", "no"} {
		x := int32(i * 8)
		s.order(p3(x, 1, 0), "command_block[facing=east]", fmt.Sprintf(`{Command:%q}`, first))
		s.order(p3(x+1, 1, 0), "command_block[facing=east,conditional=true]", `{Command:"then"}`)
		s.put(p3(x, 1, 1), "redstone_block")
		s.run(3)
		s.put(p3(x+1, 1, 1), "redstone_block")
		s.run(3)
		if got, want := r.take(), []string{"yes,then", "no"}[i]; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// A loop of chain blocks ends at the limit, and a block runs once in a tick.
func TestLoopsOfCommandBlocksEnd(t *testing.T) {
	s, r := commandScene(t, readyVersion(t))
	s.rules["minecraft:max_command_sequence_length"] = 10
	s.order(p3(0, 1, 0), "command_block[facing=east]", `{Command:"go"}`)
	s.order(p3(1, 1, 0), "chain_command_block[facing=south]", `{Command:"a",auto:1b,UpdateLastExecution:0b}`)
	s.order(p3(1, 1, 1), "chain_command_block[facing=west]", `{Command:"b",auto:1b,UpdateLastExecution:0b}`)
	s.order(p3(0, 1, 1), "chain_command_block[facing=up]", `{Command:"c",auto:1b,UpdateLastExecution:0b}`)
	s.order(p3(0, 2, 1), "chain_command_block[facing=east]", `{Command:"d",auto:1b,UpdateLastExecution:0b}`)
	s.order(p3(1, 2, 1), "chain_command_block[facing=down]", `{Command:"e",auto:1b,UpdateLastExecution:0b}`)
	s.put(p3(-1, 1, 0), "redstone_block")
	if s.run(3); r.take() != "go,a,b,c,d,e,b,c,d,e,b" {
		t.Error("the limit does not hold")
	}
}

func TestLightBlocksGetBrighter(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if _, err := d.ParseState("light"); err != nil {
			t.Skip("no light blocks")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p := s.player()
		s.put(p3(1, 1, 0), "light[level=14]")
		if s.l.click(p3(1, 1, 0), &Click{By: p}); s.b.table.Get(s.l.get(p3(1, 1, 0)), block.Level) != 14 {
			t.Error("everybody can change it")
		}
		p.creative, p.master = true, true
		for _, want := range []int{15, 0, 1} {
			s.l.click(p3(1, 1, 0), &Click{By: p})
			if got := s.b.table.Get(s.l.get(p3(1, 1, 0)), block.Level); got != want {
				t.Errorf("the level is %d, want %d", got, want)
			}
		}
	})
}
