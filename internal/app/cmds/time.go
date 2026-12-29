package cmds

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Clock is the state of a world clock, which day and night follow.
type Clock struct {
	Ticks  int64
	Rate   float32
	Paused bool
}

// Clocks belong to a level, nil for the first one. A clock is an entry of minecraft:world_clock.
// Versions without that registry have a single one, registry.None, which counts the time of day.
type Clocks interface {
	GameTime(*tick.Level) int64
	Clock(*tick.Level, registry.ID) Clock
	SetClock(*tick.Level, registry.ID, Clock)
}

const (
	clocks    = "minecraft:world_clock"
	timelines = "minecraft:timeline"
	// timeLimit keeps results of time queries in the range of a command result.
	timeLimit = 1<<31 - 1
)

// timeline is the part of a timeline the time command needs.
type timeline struct {
	Clock   key.Key           `json:"clock"`
	Period  int64             `json:"period_ticks"` // 0: it never repeats
	Markers map[string]marker `json:"time_markers"`
}

// marker is a named moment. Only shown ones are suggested.
type marker struct {
	Ticks int64
	Shown bool
}

func (m *marker) UnmarshalJSON(b []byte) error {
	if json.Unmarshal(b, &m.Ticks) == nil {
		return nil
	}
	var long struct {
		Ticks int64 `json:"ticks"`
		Shown bool  `json:"show_in_commands"`
	}
	err := json.Unmarshal(b, &long)
	m.Ticks, m.Shown = long.Ticks, long.Shown
	return err
}

type clockwork struct {
	*Commands
	lines map[registry.ID]timeline
}

func (c *Commands) addTime() {
	if c.env.Clocks == nil {
		return
	}
	if c.env.Data.Reg[clocks] == nil {
		c.addDayTime()
		return
	}
	t := clockwork{c, map[registry.ID]timeline{}}
	if r := c.env.Data.Reg[timelines]; r != nil {
		for id, name := range r.Keys {
			line, err := t.read(name)
			if err != nil {
				c.env.Print("Timeline " + string(name) + " cannot be used by the time command: " + err.Error())
				continue
			}
			t.lines[registry.ID(id)] = line
		}
	}
	query := command.Word("query")
	node := builtin("time", command.Gamemaster).Then(t.nodes(query)...)
	query.Then(command.Word("gametime").Do(c.inLevel(t.gameTime)))
	node.Then(command.Word("of").Then(
		command.Arg("clock", command.Entry(c.env.Data, clocks)).Then(t.nodes(command.Word("query"))...)))
	c.add(node)
}

func (t clockwork) read(name key.Key) (line timeline, err error) {
	space, path, _ := strings.Cut(string(name), ":")
	doc, ok := t.env.Data.Files("data/" + space + "/timeline/" + path + ".json")
	if !ok {
		return line, nil
	}
	err = json.Unmarshal(doc, &line)
	return line, err
}

// nodes are the subcommands for one clock: the one named before, or the one of the level.
func (t clockwork) nodes(query *command.Node) []*command.Node {
	set := t.onClock(t.set)
	repetitions := t.onClock(t.queryTimeline)
	return []*command.Node{
		command.Word("set").Then(
			command.Arg("time", command.Time(0)).Do(set),
			command.Arg("timemarker", command.Key()).Hint(t.suggestMarkers).Do(set)),
		command.Word("add").Then(command.Arg("time", command.Time(command.AnyTime)).Do(t.onClock(t.add))),
		command.Word("pause").Do(t.onClock(t.pause)),
		command.Word("resume").Do(t.onClock(t.pause)),
		command.Word("rate").Then(command.Arg("rate", command.Float(1e-5, 1000)).Do(t.onClock(t.rate))),
		query.Then(
			command.Word("time").Do(t.onClock(t.query)),
			command.Arg("timeline", command.Entry(t.env.Data, timelines)).Hint(t.suggestTimelines).Do(repetitions).Then(
				command.Word("repetition").Do(repetitions))),
	}
}

// moment is a clock a command works on.
type moment struct {
	Clock
	level *tick.Level
	id    registry.ID
	name  key.Key
}

func (t clockwork) onClock(run func(*Source, *command.Context, moment) (int, error)) command.Run {
	return t.do(func(src *Source, line *command.Context) (int, error) {
		id, named := command.Optional[registry.ID](line, "clock")
		if !named {
			if src.Level == nil {
				return 0, command.Fail("argument.pos.unloaded")
			}
			if id = t.defaultClock(src.Level); id == registry.None {
				return 0, command.Fail("commands.time.no_default_clock", src.Level.Dim.Key)
			}
		}
		return run(src, line, moment{t.env.Clocks.Clock(src.Level, id), src.Level, id, t.env.Data.Reg[clocks].Keys[id]})
	})
}

func (t clockwork) defaultClock(l *tick.Level) registry.ID {
	types := t.env.Data.Reg["minecraft:dimension_type"]
	if types == nil || int(l.Dim.Type) >= len(types.Values) {
		return registry.None
	}
	name, _ := types.Values[l.Dim.Type].String("default_clock")
	return t.id(clocks, key.Key(name))
}

func (t clockwork) gameTime(src *Source, _ *command.Context) (int, error) {
	now := t.env.Clocks.GameTime(src.Level)
	t.answer(src, "commands.time.query.gametime", now)
	return int(now % timeLimit), nil
}

func (t clockwork) query(src *Source, _ *command.Context, m moment) (int, error) {
	t.answer(src, "commands.time.query.absolute", m.name, m.Ticks)
	return int(m.Ticks % timeLimit), nil
}

func (t clockwork) queryTimeline(src *Source, line *command.Context, m moment) (int, error) {
	id := command.Value[registry.ID](line, "timeline")
	name, about := t.env.Data.Reg[timelines].Keys[id], t.lines[id]
	if about.Clock != m.name {
		return 0, command.Fail("commands.time.wrong_timeline_for_clock", name, m.name)
	}
	now, times := m.Ticks, int64(0)
	if about.Period > 0 {
		now, times = m.Ticks%about.Period, m.Ticks/about.Period
	}
	if line.Has("repetition") {
		t.answer(src, "commands.time.query.timeline.repetitions", name, times)
		return int(times % timeLimit), nil
	}
	t.answer(src, "commands.time.query.timeline", name, now)
	return int(now % timeLimit), nil
}

func (t clockwork) set(src *Source, line *command.Context, m moment) (int, error) {
	if name, ok := command.Optional[key.Key](line, "timemarker"); ok {
		return t.setMarker(src, m, name)
	}
	ticks := command.Value[int32](line, "time")
	if m.Ticks == int64(ticks) {
		if err := t.unchanged("commands.time.set.already_at_time", m.name, ticks); err != nil {
			return 0, err
		}
	}
	m.Ticks = int64(ticks)
	t.env.Clocks.SetClock(m.level, m.id, m.Clock)
	t.report(src, "commands.time.set.absolute", m.name, ticks)
	return int(ticks), nil
}

// setMarker moves a clock on to the next time a moment comes.
func (t clockwork) setMarker(src *Source, m moment, name key.Key) (int, error) {
	about, mark, ok := t.find(m.name, name)
	if !ok {
		return 0, command.Fail("commands.time.no_time_marker_found", name, m.name)
	}
	next := mark.Ticks
	if about.Period > 0 {
		next = m.Ticks + (mark.Ticks-m.Ticks%about.Period+about.Period)%about.Period
	}
	if next == m.Ticks {
		if err := t.unchanged("commands.time.set.already_at_time_marker", m.name, name); err != nil {
			return 0, err
		}
	}
	m.Ticks = next
	t.env.Clocks.SetClock(m.level, m.id, m.Clock)
	t.report(src, "commands.time.set.time_marker", m.name, name)
	return int(next % timeLimit), nil
}

func (t clockwork) find(clock, name key.Key) (timeline, marker, bool) {
	for _, line := range t.lines {
		if line.Clock == clock {
			if m, ok := line.Markers[string(name)]; ok {
				return line, m, true
			}
		}
	}
	return timeline{}, marker{}, false
}

func (t clockwork) add(src *Source, line *command.Context, m moment) (int, error) {
	m.Ticks = max(m.Ticks+int64(command.Value[int32](line, "time")), 0)
	t.env.Clocks.SetClock(m.level, m.id, m.Clock)
	t.report(src, "commands.time.set.absolute", m.name, m.Ticks)
	return int(m.Ticks % timeLimit), nil
}

func (t clockwork) pause(src *Source, line *command.Context, m moment) (int, error) {
	pause := line.Has("pause")
	if pause == m.Paused {
		key := "commands.time.pause.already_running"
		if pause {
			key = "commands.time.pause.already_paused"
		}
		if err := t.unchanged(key, m.name); err != nil {
			return 0, err
		}
	}
	m.Paused = pause
	t.env.Clocks.SetClock(m.level, m.id, m.Clock)
	if pause {
		t.report(src, "commands.time.pause", m.name)
	} else {
		t.report(src, "commands.time.resume", m.name)
	}
	return 1, nil
}

func (t clockwork) rate(src *Source, line *command.Context, m moment) (int, error) {
	rate := command.Value[float32](line, "rate")
	if m.Rate == rate {
		if err := t.unchanged("commands.time.rate.already_same", m.name, rate); err != nil {
			return 0, err
		}
	}
	m.Rate = rate
	t.env.Clocks.SetClock(m.level, m.id, m.Clock)
	t.report(src, "commands.time.rate", m.name, rate)
	return 1, nil
}

// clockOf is the clock a suggestion is for.
func (t clockwork) clockOf(q *command.Completion) key.Key {
	id, named := command.Parsed[registry.ID](q, "clock")
	if !named {
		src, ok := q.Source.(*Source)
		if !ok || src.Level == nil {
			return ""
		}
		id = t.defaultClock(src.Level)
	}
	if id == registry.None {
		return ""
	}
	return t.env.Data.Reg[clocks].Keys[id]
}

func (t clockwork) suggestMarkers(q *command.Completion) {
	clock := t.clockOf(q)
	for _, line := range t.lines {
		if line.Clock != clock {
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(line.Markers)) {
			if line.Markers[name].Shown {
				q.Keys([]key.Key{key.Key(name)})
			}
		}
	}
}

func (t clockwork) suggestTimelines(q *command.Completion) {
	clock := t.clockOf(q)
	for id, line := range t.lines {
		if line.Clock == clock {
			q.Keys([]key.Key{t.env.Data.Reg[timelines].Keys[id]})
		}
	}
}
