package cmds

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// limbs are the attributes of beings of every type.
type limbs struct{ *fitness }

func (l limbs) Attributes(*entity.Entity) Attributes { return l.fitness }

// The command came with 26.1, and what its arms do with 26.3.
func TestSwing(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		equal(t, "a command without arms", c.root.Child("swing") == nil, true)
		var arms []string
		env := c.env
		env.Beings = limbs{&fitness{game: g}}
		env.Swing = func(e *entity.Entity, off bool) { arms = append(arms, fmt.Sprint("usual ", off)) }
		c = New(env)
		if g.data.Version.Name == "1.21.11" {
			equal(t, "the command is there", c.root.Child("swing") != nil, false)
			return
		}
		g.spawn(registry.ID(g.data.ID("minecraft:entity_type", "minecraft:cow")), 0, 0, 0, 0)
		run := func(line string) string {
			t.Helper()
			arms, g.console = nil, nil
			c.Run(c.ConsoleSource(true), "swing @e[type=cow]"+line)
			if len(g.console) == 0 {
				return ""
			}
			return g.console[0]
		}
		const done = "Made Cow swing an arm"
		equal(t, "answer", run(" offhand"), done)
		same(t, "arms", arms, "usual true")
		if says := run(" mainhand stab"); !strings.HasPrefix(says, "Incorrect argument for command") {
			t.Errorf("without a way to show it: %q", says)
		}

		env.SwingAs = func(e *entity.Entity, off bool, kind uint8, ticks int32) {
			arms = append(arms, fmt.Sprint(off, kind, ticks))
		}
		c = New(env)
		if !slices.Contains([]string{"26.3", "26.4.1"}, g.data.Version.Name) {
			if says := run(" mainhand stab"); !strings.HasPrefix(says, "Incorrect argument for command") || len(arms) > 0 {
				t.Errorf("a version without arguments: %q", says)
			}
			return
		}
		for line, want := range map[string]string{
			"": "usual false", " mainhand": "usual false", " mainhand none": "false 0 6", " offhand whack": "true 1 6", " mainhand stab": "false 2 6",
			" offhand stab 10": "true 2 10", " mainhand whack 1.4s": "false 1 28", " mainhand none 100d": "false 0 2400000", " offhand whack 1t": "true 1 1",
		} {
			equal(t, line, run(line), done)
			same(t, line, arms, want)
		}
		for line, want := range map[string]string{
			" stab": "Incorrect argument for command", " mainhand Stab": "Unknown swing animation type", " mainhand minecraft:stab": "Unknown swing animation type", " mainhand stab 0": "The tick count must not be less than 1: found 0",
			" mainhand stab 0.4t": "The tick count must not be less than 1: found 0", " mainhand stab 5x": "Invalid unit",
		} {
			if says := run(line); !strings.Contains(says, want) || len(arms) > 0 {
				t.Errorf("%s says %q, want %q", line, says, want)
			}
		}
	})
}
