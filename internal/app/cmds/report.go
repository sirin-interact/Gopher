package cmds

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Host answers what owners ask about their plugins.
type Host interface {
	Times() []text.Text // since the start
	Open()              // begins to add up what plugins do on the server thread
	Close() (loads []PluginLoad, more []text.Text)
	Describe() []text.Text
	Listeners(event string) []text.Text // of all events, into a file, when the name is empty
	DumpHeap() []text.Text
}

// PluginLoad is how long a plugin was busy since Open.
type PluginLoad struct {
	Name string
	Busy time.Duration
	With text.Text
}

// Machine is what the processes of the server have used so far.
type Machine struct {
	Core, Plugins time.Duration // of all processors
	Memory, Most  int64         // of the core
	Threads       int
}

// Profiler looks into this program. Files are named from the folder of the server.
type Profiler interface {
	// Profile calls done on the tick goroutine.
	Profile(while time.Duration, done func(file string, err error)) error
	DumpHeap() (file string, err error)
	// Keep writes a file whose name has the time in the place of %s.
	Keep(dir, name string, content []byte) (file string, err error)
}

// Watch measures ticks.
type Watch interface {
	Survey(while time.Duration, done func(tick.Survey)) bool
}

const (
	reportSeconds  = 10
	profileSeconds = 30
	mostSeconds    = 600

	listedParts   = 8
	listedPlugins = 8
	listedPlaces  = 3
	listedKinds   = 4
)

func (c *Commands) addOwn() {
	if c.env.Host == nil && c.env.Watch == nil && c.env.Profiler == nil {
		return
	}
	node := command.Word("gopher").Need(command.Admin, ownPermission)
	seconds := func(run command.Run) *command.Node {
		return command.Arg("seconds", command.Int(1, mostSeconds)).Do(run)
	}
	if c.env.Host != nil {
		node.Then(command.Word("plugins").Do(c.toHost(Host.Times)))
	}
	if c.env.Watch != nil {
		run := c.do(c.reportTicks)
		node.Then(command.Word("report").Do(run).Then(seconds(run)))
	}
	if c.env.Profiler != nil {
		run := c.do(c.profile)
		node.Then(command.Word("profile").Do(run).Then(seconds(run)))
	}
	c.own(node)
	// Guides for Paper begin with this one, and there it is always there.
	c.own(command.Word("spark").Need(command.Admin, ownPermission).Do(c.do(func(src *Source, _ *command.Context) (int, error) {
		src.Send(text.Plain("spark is not built in. Try /gopher report, or put the plugin from https://spark.lucko.me/download into the folder plugins."))
		return 0, nil
	})))
}

func (c *Commands) toHost(question func(Host) []text.Text) command.Run {
	return c.do(func(src *Source, _ *command.Context) (int, error) {
		lines := question(c.env.Host)
		for _, line := range lines {
			src.Send(line)
		}
		return len(lines), nil
	})
}

func secondsOf(line *command.Context, usual int32) time.Duration {
	n, ok := command.Optional[int32](line, "seconds")
	if !ok {
		n = usual
	}
	return time.Duration(n) * time.Second
}

// late sends what comes after the end of a command. Somebody outside may not listen any more, so the log has it too.
func (c *Commands) late(src *Source, lines []text.Text) {
	_, isConsole := src.Sender.(console)
	for _, line := range lines {
		src.Send(line)
		if src.typist == nil && !isConsole {
			c.Console().Send(line)
		}
	}
}

func (c *Commands) reportTicks(src *Source, line *command.Context) (int, error) {
	while := secondsOf(line, reportSeconds)
	before := c.machine()
	if !c.env.Watch.Survey(while, func(s tick.Survey) {
		var loads []PluginLoad
		var more []text.Text
		if c.env.Host != nil {
			loads, more = c.env.Host.Close()
		}
		c.late(src, slices.Concat(c.surveyed(s), pluginLines(loads, s.Ticks), c.placeLines(s), c.worldLines(), c.machineLines(before, s.Took), more))
	}) {
		src.Send(styled(text.Plain("Somebody is measuring already. Try again in a moment."), "red", false))
		return 0, nil
	}
	if c.env.Host != nil {
		c.env.Host.Open()
	}
	src.Send(text.Plain(fmt.Sprintf("Measuring for %.0f seconds", while.Seconds())))
	return 1, nil
}

func each(d time.Duration, ticks int) string {
	return fmt.Sprintf("%.2f ms", float64(d)/float64(time.Millisecond)/float64(max(ticks, 1)))
}

func heading(s string) text.Text { return styled(text.Plain(s), "gold", false) }

func (c *Commands) surveyed(s tick.Survey) []text.Text {
	usual, rate := s.Work/time.Duration(max(s.Ticks, 1)), float64(s.Ticks)/max(s.Took.Seconds(), 1e-3)
	lines := []text.Text{command.Join(
		heading(fmt.Sprintf("Ticks in %.0f seconds: ", s.Took.Seconds())), graded(fmt.Sprintf("%.1f per second", rate), rate > 19, rate > 16),
		text.Plain(", on average "), graded(each(usual, 1), usual < 40*time.Millisecond, usual < tick.Period),
		text.Plain(", the longest "), graded(each(s.Longest, 1), s.Longest < 40*time.Millisecond, s.Longest < tick.Period),
	), heading("Time of a tick, and of the longest one:")}
	rest := tick.Part{Name: "everything else"}
	for i, p := range s.Parts {
		if i >= listedParts && p.Longest < s.Longest/4 || p.Spent < s.Work/100 && p.Longest < s.Longest/10 {
			rest.Spent, rest.Longest = rest.Spent+p.Spent, rest.Longest+p.Longest
			continue
		}
		lines = append(lines, partLine(p, s.Ticks))
	}
	lines = append(lines, partLine(rest, s.Ticks))
	if between := s.Between / time.Duration(max(s.Ticks, 1)); between > time.Millisecond/10 {
		lines = append(lines, text.Plain("  "+each(between, 1)+" of work between two ticks, which holds up nobody"))
	}
	return lines
}

func partLine(p tick.Part, ticks int) text.Text {
	return text.Plain(fmt.Sprintf("  %s, %s: %s", each(p.Spent, ticks), each(p.Longest, 1), p.Name))
}

func pluginLines(loads []PluginLoad, ticks int) []text.Text {
	if len(loads) == 0 {
		return nil
	}
	lines := []text.Text{heading("Plugins, each tick:")}
	for _, l := range loads[:min(len(loads), listedPlugins)] {
		lines = append(lines, command.Join(text.Plain("  "+each(l.Busy, ticks)+": "+l.Name+", "), l.With))
	}
	return lines
}

// headcount counts things of several kinds.
type headcount map[key.Key]int

func (t headcount) String() string {
	all, names := 0, []string(nil)
	kinds := slices.SortedFunc(maps.Keys(t), func(a, b key.Key) int {
		return cmp.Or(cmp.Compare(t[b], t[a]), strings.Compare(string(a), string(b)))
	})
	for i, kind := range kinds {
		if all += t[kind]; i < listedKinds {
			names = append(names, fmt.Sprintf("%d %s", t[kind], strings.TrimPrefix(string(kind), vanillaSpace)))
		}
	}
	if all == 0 {
		return "0"
	}
	return fmt.Sprintf("%d (%s)", all, strings.Join(names, ", "))
}

func (t headcount) add(k key.Key) headcount {
	if t == nil {
		t = headcount{}
	}
	t[k]++
	return t
}

func (c *Commands) worldName(l *tick.Level) string {
	if c.env.Settings != nil {
		return c.env.Settings.WorldName(l)
	}
	return string(l.Dim.Key)
}

// placeLines tells where beings and random ticks take the most time.
func (c *Commands) placeLines(s tick.Survey) []text.Text {
	crowds, levels := map[tick.RegionKey]headcount{}, map[int16]*tick.Level{}
	for _, l := range c.env.Levels() {
		levels[l.Index] = l
		c.env.Entities.Each(l, func(e *entity.Entity) bool {
			at := chunkOf(e)
			k := tick.RegionKey{Dim: l.Index, X: at.X >> tick.RegionShift, Z: at.Z >> tick.RegionShift}
			crowds[k] = crowds[k].add(c.env.Data.Entities[e.Type].Key)
			return true
		})
	}
	var lines []text.Text
	for _, r := range s.Regions[:min(len(s.Regions), listedPlaces)] {
		l := levels[r.Dim]
		if l == nil || r.Spent/time.Duration(max(s.Ticks, 1)) < 10*time.Microsecond {
			continue
		}
		x, z := r.X<<(4+tick.RegionShift), r.Z<<(4+tick.RegionShift)
		const last = 16<<tick.RegionShift - 1
		lines = append(lines, text.Plain(fmt.Sprintf("  %s: %s, blocks %d %d to %d %d, entities: %v", each(r.Spent, s.Ticks), c.worldName(l), x, z, x+last, z+last, crowds[r.RegionKey])))
	}
	if len(lines) == 0 {
		return nil
	}
	return append([]text.Text{heading("Places where entities and random ticks take the most time, on all processors together:")}, lines...)
}

func (c *Commands) worldLines() []text.Text {
	lines := []text.Text{heading("Loaded now:")}
	types := c.env.Data.Reg["minecraft:block_entity_type"]
	for _, l := range c.env.Levels() {
		var beings, blocks headcount
		c.env.Entities.Each(l, func(e *entity.Entity) bool {
			beings = beings.add(c.env.Data.Entities[e.Type].Key)
			return true
		})
		chunks := 0
		if w, ok := l.Blocks.(*world.World); ok {
			chunks = w.Len()
			for column := range w.All() {
				for _, b := range column.Entities {
					blocks = blocks.add(types.Key(b.Type))
				}
			}
		}
		if chunks == 0 && beings == nil {
			continue
		}
		lines = append(lines, text.Plain(fmt.Sprintf("  %s: %d chunks, entities: %v, block entities: %v", c.worldName(l), chunks, beings, blocks)))
	}
	return lines
}

func (c *Commands) machine() Machine {
	if c.env.Machine == nil {
		return Machine{}
	}
	return c.env.Machine()
}

func (c *Commands) machineLines(before Machine, took time.Duration) []text.Text {
	if c.env.Machine == nil {
		return nil
	}
	now := c.env.Machine()
	threads := func(a, b time.Duration) float64 { return max(float64(b-a), 0) / float64(max(took, 1)) }
	own, plugins := threads(before.Core, now.Core), threads(before.Plugins, now.Plugins)
	return []text.Text{
		heading("Machine:"),
		text.Plain(fmt.Sprintf("  %.1f of %d threads busy with the server, %.1f of them with plugins", own+plugins, now.Threads, plugins)),
		text.Plain(fmt.Sprintf("  %d of %d MiB of memory for worlds and players", now.Memory>>20, now.Most>>20)),
	}
}

func (c *Commands) profile(src *Source, line *command.Context) (int, error) {
	while := secondsOf(line, profileSeconds)
	err := c.env.Profiler.Profile(while, func(file string, err error) {
		if err != nil {
			c.late(src, []text.Text{styled(text.Plain("The profile could not be written: "+err.Error()), "red", false)})
			return
		}
		c.late(src, []text.Text{styled(text.Plain("Wrote the profile to "+file), "green", false)})
	})
	if err != nil {
		src.Send(styled(text.Plain("There is no profile: "+err.Error()), "red", false))
		return 0, nil
	}
	src.Send(text.Plain(fmt.Sprintf("Looking for %.0f seconds at what the server does besides plugins", while.Seconds())))
	return 1, nil
}

func (c *Commands) dumpHeap(src *Source, _ *command.Context) (int, error) {
	n := 0
	if c.env.Host != nil {
		for _, line := range c.env.Host.DumpHeap() {
			src.Send(line)
			n++
		}
	}
	if c.env.Profiler != nil {
		file, err := c.env.Profiler.DumpHeap()
		if err != nil {
			src.Send(styled(text.Plain("The memory of the server could not be written: "+err.Error()), "red", false))
			return n, nil
		}
		src.Send(text.Plain("Wrote the memory of the server to " + file))
		n++
	}
	return n, nil
}

// toFile is what Paper calls all events.
const toFile = "tofile"

func (c *Commands) listeners(src *Source, line *command.Context) (int, error) {
	event, _ := command.Optional[string](line, "event")
	if event == toFile {
		event = ""
	}
	lines := c.env.Host.Listeners(event)
	for _, l := range lines {
		src.Send(l)
	}
	return len(lines), nil
}
