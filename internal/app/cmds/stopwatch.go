package cmds

import (
	"maps"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const stopwatchFile key.Key = "minecraft:stopwatches"

// stopwatches run in real time, but not while the server is down.
type stopwatches struct {
	began         map[key.Key]time.Time
	read, changed bool
}

// watches reads the file when somebody needs it for the first time.
func (c *Commands) watches() *stopwatches {
	d := &c.stopwatches
	if d.began == nil {
		d.began = map[key.Key]time.Time{}
	}
	if d.read || c.env.Saved == nil {
		return d
	}
	d.read = true
	file, err := c.env.Saved(stopwatchFile)
	if err != nil {
		c.env.Print("Stopwatches are lost: " + err.Error())
		return d
	}
	saved, _ := file.Compound("stopwatches")
	for name := range saved.All() {
		ran, _ := saved.Int64(name)
		d.began[key.Key(name)] = time.Now().Add(-time.Duration(max(ran, 0)) * time.Millisecond)
	}
	return d
}

// save writes how long each of them has run. As they run on, there is something new to write each time.
func (d *stopwatches) save() *nbt.Compound {
	saved := nbt.NewCompound()
	for _, name := range slices.Sorted(maps.Keys(d.began)) {
		saved.Put(string(name), time.Since(d.began[name]).Milliseconds())
	}
	return nbt.NewCompound().Put("stopwatches", saved)
}

func (c *Commands) stopwatchTime(name key.Key) (seconds float64, ok bool) {
	began, ok := c.watches().began[name]
	return float64(time.Since(began).Milliseconds()) / 1000, ok
}

func (c *Commands) stopwatchNames() []key.Key { return slices.Sorted(maps.Keys(c.watches().began)) }

func (c *Commands) addStopwatch() {
	if !c.env.Lang.Has("commands.stopwatch.query") {
		return
	}
	id := func() *command.Node {
		return command.Arg("id", command.Key()).Hint(func(q *command.Completion) { q.Keys(c.stopwatchNames()) })
	}
	// known runs what needs a stopwatch that is there.
	known := func(run func(*Source, *command.Context, key.Key) int) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) {
			name := command.Value[key.Key](line, "id")
			if _, ok := c.watches().began[name]; !ok {
				return 0, command.Fail("commands.stopwatch.does_not_exist", name)
			}
			return run(src, line, name), nil
		})
	}
	query := known(func(src *Source, line *command.Context, name key.Key) int {
		seconds, _ := c.stopwatchTime(name)
		c.report(src, "commands.stopwatch.query", name, seconds)
		if scale, ok := command.Optional[float64](line, "scale"); ok {
			seconds *= scale
		}
		return int(int32(seconds))
	})
	c.add(builtin("stopwatch", command.Gamemaster).Then(
		command.Word("create").Then(command.Arg("id", command.Key()).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			name, d := command.Value[key.Key](line, "id"), c.watches()
			if _, taken := d.began[name]; taken {
				return 0, command.Fail("commands.stopwatch.already_exists", name)
			}
			d.began[name], d.changed = time.Now(), true
			c.report(src, "commands.stopwatch.create.success", name)
			return 1, nil
		}))),
		command.Word("query").Then(id().Do(query).Then(command.Arg("scale", command.Double()).Do(query))),
		command.Word("restart").Then(id().Do(known(func(src *Source, _ *command.Context, name key.Key) int {
			c.watches().began[name], c.watches().changed = time.Now(), true
			c.report(src, "commands.stopwatch.restart.success", name)
			return 1
		}))),
		command.Word("remove").Then(id().Do(known(func(src *Source, _ *command.Context, name key.Key) int {
			delete(c.watches().began, name)
			c.watches().changed = true
			c.report(src, "commands.stopwatch.remove.success", name)
			return 1
		})))))
}
