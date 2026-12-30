package cmds

import (
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// easel remembers what it was asked to paint.
type easel struct {
	asked []port.Painting
	err   error
}

func (e *easel) Paint(_ *tick.Level, what port.Painting, done func(error)) {
	e.asked = append(e.asked, what)
	done(e.err)
}

// Features can be written out since 26.3. The messages are those of the official 26.4.1.
func TestPlaceFeature(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		env, e := c.env, &easel{}
		env.Painter = e
		const poppy = `{type:"minecraft:simple_block",to_place:{id:"minecraft:poppy"}}`
		run := func(line string) string {
			t.Helper()
			e.asked, g.console = nil, nil
			c.Run(c.ConsoleSource(true), "place feature "+line)
			if len(g.console) == 0 {
				return ""
			}
			return g.console[0]
		}
		c = New(env)
		equal(t, "a name", run("oak 1 2 3"), `Placed "minecraft:oak" at 1, 2, 3`)
		if len(e.asked) != 1 || e.asked[0].Name != "minecraft:oak" || e.asked[0].Written != nil {
			t.Errorf("painted %+v", e.asked)
		}
		written := g.data.Version.Name == "26.3" || g.data.Version.Name == "26.4.1"
		if !written {
			if says := run(poppy + " 1 2 3"); says == "" || strings.HasPrefix(says, "Placed") || len(e.asked) > 0 {
				t.Errorf("a version without written features says %q and paints %+v", says, e.asked)
			}
			return
		}
		const refused = "Failed to parse structure: "
		equal(t, "a painter for names only", run(poppy+" 1 2 3"), refused+"only the names of features can be used here")
		for line, want := range map[string]string{
			"nothing 1 2 3":         "Can't find element 'minecraft:nothing' in registry 'minecraft:worldgen/feature'",
			"5 1 2 3":               "Can't find element 'minecraft:5' in registry 'minecraft:worldgen/feature'",
			"foo:bar{} 1 2 3":       "Can't find element 'foo:bar' in registry 'minecraft:worldgen/feature'",
			`"minecraft:oak" 1 2 3`: refused + `Not a map: "minecraft:oak"`,
			"[] 1 2 3":              refused + "Not a map: []",
		} {
			equal(t, line, run(line), want)
			equal(t, line+" paints", len(e.asked), 0)
		}

		env.PaintsWritten = true
		c = New(env)
		equal(t, "a definition", run(poppy+" 1 2 3"), "Placed feature at 1, 2, 3")
		if len(e.asked) != 1 || e.asked[0].Name != "" || nbt.Format(e.asked[0].Written) != nbt.Format(compound(poppy)) {
			t.Errorf("painted %+v", e.asked)
		}
		equal(t, "a feature with a name", run("oak"), `Placed "minecraft:oak" at 8, 64, 8`)
		e.err = ErrNoRoom
		equal(t, "no room", run(poppy+" 1 2 3"), "Failed to place feature")
		e.err = errors.Join(port.ErrWritten("No key type in MapLike[{}]"))
		equal(t, "a wrong definition", run("{} 1 2 3"), refused+"No key type in MapLike[{}]")
	})
}
