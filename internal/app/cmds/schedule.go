package cmds

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	scheduleFile key.Key = "minecraft:scheduled_events"
	callsOne             = "minecraft:function"
	callsTag             = "minecraft:function_tag"
	strictNames          = 5023 // data version from which on clear takes no tags
)

// appointment is a function, or a tag with some, that runs at a game time.
type appointment struct {
	name command.FunctionName
	at   int64
}

// diary holds what is going to run, in the order in which it does. other keeps what this server does not know.
type diary struct {
	list    []appointment
	other   []any
	read    bool
	changed bool // since the start
}

func (c *Commands) addSchedule() {
	if c.env.Clocks == nil || c.env.Saved == nil {
		return
	}
	id := command.Rest()
	if c.env.Data.Version.Data >= strictNames {
		id = command.Key()
	}
	put := func(again bool) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) { return c.schedule(src, line, again) })
	}
	c.add(builtin("schedule", command.Gamemaster).Then(
		command.Word("function").Then(command.Arg("function", c.functionNames()).Then(command.Arg("time", c.time(0)).Do(put(false)).Then(
			command.Word("append").Do(put(true)), command.Word("replace").Do(put(false))))),
		command.Word("clear").Then(command.Arg("function", id).Hint(func(q *command.Completion) {
			for _, a := range c.appointments().list {
				q.Words(a.name.String())
			}
		}).Do(c.do(c.unschedule)))))
}

// appointments reads the file when somebody needs it for the first time.
func (c *Commands) appointments() *diary {
	d := &c.diary
	if d.read || c.env.Saved == nil {
		return d
	}
	d.read = true
	file, err := c.env.Saved(scheduleFile)
	if err != nil {
		c.env.Print("Scheduled functions are lost: " + err.Error())
		return d
	}
	list, _ := file.List("events")
	for i := range list.Len() {
		event, _ := list.Items[i].(*nbt.Compound)
		call, _ := event.Compound("callback")
		kind, _ := call.String("type")
		name, _ := call.String("id")
		at, _ := event.Int64("trigger_time")
		switch strings.TrimPrefix(kind, "minecraft:") {
		case "function", "function_tag":
			d.list = append(d.list, appointment{command.FunctionName{Key: key.Key(name), Tag: strings.HasSuffix(kind, "_tag")}, at})
		default:
			d.other = append(d.other, list.Items[i])
		}
	}
	slices.SortStableFunc(d.list, func(a, b appointment) int { return cmp.Compare(a.at, b.at) })
	return d
}

func (d *diary) save() *nbt.Compound {
	list := nbt.NewList(nbt.CompoundKind, d.other...)
	for _, a := range d.list {
		kind := callsOne
		if a.name.Tag {
			kind = callsTag
		}
		list.Append(nbt.NewCompound().Put("id", a.name.String()).Put("trigger_time", a.at).
			Put("callback", nbt.NewCompound().Put("type", kind).Put("id", string(a.name.Key))))
	}
	return nbt.NewCompound().Put("events", list)
}

func (d *diary) put(a appointment) {
	if slices.Contains(d.list, a) {
		return
	}
	i, _ := slices.BinarySearchFunc(d.list, a.at+1, func(x appointment, at int64) int { return cmp.Compare(x.at, at) })
	d.list, d.changed = slices.Insert(d.list, i, a), true
}

func (d *diary) strike(name string) int {
	before := len(d.list)
	d.list = slices.DeleteFunc(d.list, func(a appointment) bool { return a.name.String() == name })
	d.changed = d.changed || len(d.list) != before
	return before - len(d.list)
}

func (c *Commands) schedule(src *Source, line *command.Context, again bool) (int, error) {
	name, ticks := command.Value[command.FunctionName](line, "function"), command.Value[int32](line, "time")
	if ticks == 0 {
		return 0, command.Fail("commands.schedule.same_tick")
	}
	list, err := c.lookup(name)
	if err != nil && !(name.Tag && c.env.Data.Version.Protocol < protocol26_4) { // which takes a tag that is not there
		return 0, err
	}
	if !name.Tag && len(list[0].names) > 0 && c.env.Lang.Has("commands.schedule.macro") {
		return 0, command.Fail("commands.schedule.macro")
	}
	d := c.appointments()
	at := c.now(nil) + int64(ticks)
	if !again {
		d.strike(name.String())
	}
	d.put(appointment{name, at})
	what := "commands.schedule.created.function"
	if name.Tag {
		what = "commands.schedule.created.tag"
	}
	c.report(src, what, name.Key, ticks, at)
	return int(at % math.MaxInt32), nil
}

func (c *Commands) unschedule(src *Source, line *command.Context) (int, error) {
	id, _ := command.Optional[string](line, "function")
	if name, ok := command.Optional[key.Key](line, "function"); ok {
		id = string(name)
	} else if name, tag := strings.CutPrefix(id, "#"); !strings.Contains(name, ":") {
		if id = vanillaSpace + name; tag {
			id = "#" + id
		}
	}
	n := c.appointments().strike(id)
	if n == 0 {
		return 0, command.Fail("commands.schedule.cleared.failure", id)
	}
	c.report(src, "commands.schedule.cleared.success", n, id)
	return n, nil
}

// keepAppointments runs what is due. What they schedule for the same time comes later.
func (c *Commands) keepAppointments() {
	d := c.appointments()
	if len(d.list) == 0 {
		return
	}
	now := c.now(nil)
	n := 0
	for n < len(d.list) && d.list[n].at <= now {
		n++
	}
	due := slices.Clone(d.list[:n])
	if n > 0 {
		d.list, d.changed = slices.Delete(d.list, 0, n), true
	}
	for _, a := range due {
		if list, err := c.lookup(a.name); err == nil {
			c.runQuietly(c.ConsoleSource(true), list...)
		}
	}
}

// Files returns the files that commands changed since the start. They stay as they are while commands go on.
func (c *Commands) Files() map[key.Key]*nbt.Compound {
	files := c.Storages()
	if c.diary.changed {
		files[scheduleFile] = c.diary.save()
	}
	if d := &c.stopwatches; d.changed || len(d.began) > 0 {
		files[stopwatchFile] = d.save()
	}
	if c.bars.changed {
		files[barsFile] = c.bars.save()
	}
	if c.dice.changed {
		files[sequencesFile] = c.dice.save()
	}
	return files
}
