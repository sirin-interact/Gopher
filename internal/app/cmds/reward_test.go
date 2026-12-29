package cmds

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	cutReward  = "Function test:loop was stopped because it led to too much, see the game rules max_command_sequence_length and max_command_forks"
	lateReward = "Some functions of advancements have to wait because others did too much in one tick, see the game rule max_command_sequence_length"
)

// All functions of rewards share what a line may do. The one that ends it is cut, those it led to are dropped, and all others wait.
func TestRewards(t *testing.T) {
	s, said := withFunctions(map[string]string{
		"loop": "echo loop\nfunction test:loop", "most": strings.Repeat("seed\n", 90), "one": "echo one", "ten": strings.Repeat("echo ten\n", 10), "roll": "loot spawn ~ ~ ~ loot {}\nfunction test:roll",
	})
	s.rules[sequenceRule] = 100
	reward := func(tick uint64, name string, first bool) (ran, over bool) {
		return s.c.reward(tick, key.Key("test:"+name), first, func() { s.c.RunFunction(s.c.ConsoleSource(true), key.Key("test:"+name)) })
	}
	for i, x := range []struct {
		tick             uint64
		name             string
		first, ran, over bool
		echoes           int
	}{
		{1, "one", true, true, false, 1},
		{1, "loop", true, true, true, 33},
		{1, "one", false, true, true, 0}, // too late for what it belongs to
		{1, "one", true, false, false, 0},
		{2, "one", true, true, false, 1},
		{2, "none", true, true, false, 0},
		{2, "most", true, true, false, 0},
		{2, "ten", true, true, false, 10}, // nobody is cut because of others
		{2, "one", true, false, false, 0},
		{3, "most", true, true, false, 0},
		{3, "ten", false, true, true, 8},
		{4, "loop", true, true, true, 33},
		{4, "one", true, false, false, 0},
		{5, "roll", true, true, true, 0}, // few commands may be much work
		{5, "one", true, false, false, 0},
	} {
		*said = nil
		if ran, over := reward(x.tick, x.name, x.first); ran != x.ran || over != x.over || len(*said) != x.echoes || s.c.running {
			t.Errorf("step %d, %s: ran %v, over %v with %d echoes, want %+v", i, x.name, ran, over, len(*said), x)
		}
	}
	cut := func(name string) string { return strings.Replace(cutReward, "loop", name, 1) }
	same(t, "console", s.console, cutReward, lateReward, cut("ten"), cut("roll"))

	*said = nil
	s.c.RunFunction(s.c.ConsoleSource(true), "test:one")
	s.run("function test:one")
	same(t, "what is no reward runs", *said, "one", "one")
	*said = nil
	end := s.c.begin(s.c.ConsoleSource(true))
	ran, over := reward(5, "ten", true)
	equal(t, "a reward in a line", ran && !over, true)
	equal(t, "its work belongs to the line", s.c.left, 100-11)
	ran, over = reward(5, "loop", true)
	equal(t, "the last one", ran && over, true)
	end()
	equal(t, "echoes", len(*said), 10+30)
	ran, _ = reward(5, "one", true)
	equal(t, "still no room", ran, false)
}

// Work that is no command counts, too, also when it ends nothing.
func TestWorkOfRewards(t *testing.T) {
	s, _ := withFunctions(nil)
	for i, want := range []bool{true, true, false} {
		ran, over := s.c.reward(1, "test:heavy", true, func() { s.c.work(usualEffort * 6 / 10) })
		if ran != want || over {
			t.Errorf("reward %d: ran %v, over %v", i, ran, over)
		}
	}
}

// Functions that do next to nothing end, too, also when most of what they lead to has no function.
func TestMostRewards(t *testing.T) {
	for _, length := range []int32{usualLimit, usualLimit << 4} {
		s, said := withFunctions(map[string]string{"one": "echo one"})
		s.rules[sequenceRule] = length
		for i := range mostRewards + 10 {
			name := [...]key.Key{"test:one", "", ""}[i%3]
			s.c.reward(1, name, i == 0, func() { s.c.RunFunction(s.c.ConsoleSource(true), name) })
		}
		equal(t, "runs", len(*said), (mostRewards+2)/3)
		same(t, "console", s.console, strings.Replace(cutReward, "loop", "one", 1))
	}
}
