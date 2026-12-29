package cmds

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// clinic is a server with plugins that can be looked into.
type clinic struct {
	*game
	survey  func(tick.Survey)
	profile func(string, error)
	machine Machine
	waits   []chunks.Wait
}

func say(lines ...string) (list []text.Text) {
	for _, l := range lines {
		list = append(list, text.Plain(l))
	}
	return list
}

func (h *clinic) Times() []text.Text { return say("times") }
func (h *clinic) Open()              { h.note("open") }
func (h *clinic) Close() ([]PluginLoad, []text.Text) {
	return []PluginLoad{{"Shop", 80 * time.Millisecond, text.Plain("/shop 100%")}}, say("  more")
}
func (h *clinic) Describe() []text.Text              { return say("plugins") }
func (h *clinic) Listeners(event string) []text.Text { return say("listeners of [" + event + "]") }
func (h *clinic) DumpHeap() []text.Text              { return say("heap of the plugins") }

func (h *clinic) Survey(while time.Duration, done func(tick.Survey)) bool {
	if h.survey != nil {
		return false
	}
	h.note("%v", while)
	h.survey = done
	return true
}

func (h *clinic) Waits() []chunks.Wait { return h.waits }
func (h *clinic) Relight(_ *tick.Level, at geom.ChunkPos, radius int32) int {
	h.note("%v %d", at, radius)
	return 9
}

type clinicLands struct{ *clinic }

func (clinicLands) Describe(w io.Writer) error {
	_, err := io.WriteString(w, "chunks")
	return err
}

type clinicFiles struct{ *clinic }

func (h clinicFiles) Profile(while time.Duration, done func(string, error)) error {
	if h.profile != nil {
		return errors.New("busy")
	}
	h.note("%v", while)
	h.clinic.profile = done
	return nil
}
func (clinicFiles) DumpHeap() (string, error) { return "core.pprof", nil }
func (clinicFiles) Keep(dir, name string, content []byte) (string, error) {
	return dir + "/" + fmt.Sprintf(name, "now") + "=" + string(content), nil
}

func (h *clinic) commands() *Commands {
	env := h.env()
	env.Host, env.Watch, env.Lands, env.Profiler, env.Settings = h, h, clinicLands{h}, clinicFiles{h}, nameplates{}
	env.Machine = func() Machine { return h.machine }
	return New(env)
}

type nameplates struct{ Settings }

func (nameplates) WorldName(l *tick.Level) string { return fmt.Sprint("world", l.Index) }

func TestReport(t *testing.T) {
	const ms = time.Millisecond
	h := &clinic{game: newGame(), machine: Machine{Core: time.Second, Plugins: time.Second, Threads: 8}}
	h.spawn(0, 0, 100, 5, -3)
	h.spawn(0, 0, 90, 5, -3)
	h.spawn(1, 0, 127, 5, -64)
	c := h.commands()
	h.says(t, c, "gopher report 20", "Measuring for 20 seconds")
	h.did(t, "20s", "open")
	h.says(t, c, "gopher report", "Somebody is measuring already. Try again in a moment.")
	h.console = nil
	h.machine = Machine{Core: 11 * time.Second, Plugins: 3 * time.Second, Memory: 300 << 20, Most: 2 << 30, Threads: 8}
	h.survey(tick.Survey{
		Ticks: 40, Took: 4 * time.Second, Work: 2400 * ms, Longest: 200 * ms, Between: 20 * ms,
		Parts:   []tick.Part{{Name: "plugins", Spent: 2000 * ms, Longest: 50 * ms}, {Name: "light", Spent: 380 * ms, Longest: 10 * ms}, {Name: "saving", Spent: 12 * ms, Longest: 130 * ms}, {Name: "input", Spent: 8 * ms, Longest: 10 * ms}},
		Regions: []tick.RegionCost{{RegionKey: tick.RegionKey{X: 1, Z: -1}, Spent: 40 * ms}, {RegionKey: tick.RegionKey{Dim: 7}, Spent: 40 * ms}, {RegionKey: tick.RegionKey{X: 9}, Spent: ms / 10}},
	})
	kinds := c.env.Data.Entities
	same(t, "report", h.console,
		"Ticks in 4 seconds: 10.0 per second, on average 60.00 ms, the longest 200.00 ms",
		"Time of a tick, and of the longest one:",
		"  50.00 ms, 50.00 ms: plugins",
		"  9.50 ms, 10.00 ms: light",
		"  0.30 ms, 130.00 ms: saving",
		"  0.20 ms, 10.00 ms: everything else",
		"  0.50 ms of work between two ticks, which holds up nobody",
		"Plugins, each tick:",
		"  2.00 ms: Shop, /shop 100%",
		"Places where entities and random ticks take the most time, on all processors together:",
		fmt.Sprintf("  1.00 ms: world0, blocks 64 -64 to 127 -1, entities: 3 (2 %s, 1 %s)", bare(string(kinds[0].Key)), bare(string(kinds[1].Key))),
		"Loaded now:",
		h.console[len(h.console)-6], h.console[len(h.console)-5],
		"Machine:",
		"  3.0 of 8 threads busy with the server, 0.5 of them with plugins",
		"  300 of 2048 MiB of memory for worlds and players",
		"  more")
	if world := h.console[len(h.console)-6]; !strings.Contains(world, "world0: ") || !strings.Contains(world, "entities: 3 (2 ") {
		t.Errorf("%q", world)
	}
}

func bare(kind string) string { return strings.TrimPrefix(kind, vanillaSpace) }

func TestLookingInside(t *testing.T) {
	h := &clinic{game: newGame()}
	c := h.commands()
	h.says(t, c, "gopher plugins", "times")
	h.says(t, c, "gopher profile", "Looking for 30 seconds at what the server does besides plugins")
	h.did(t, "30s")
	h.says(t, c, "gopher profile 5", "There is no profile: busy")
	h.console = nil
	h.profile("a.pprof", nil)
	h.profile("", errors.New("disk full"))
	same(t, "profile", h.console, "Wrote the profile to a.pprof", "The profile could not be written: disk full")
	h.says(t, c, "spark", "spark is not built in. Try /gopher report, or put the plugin from https://spark.lucko.me/download into the folder plugins.")
	h.says(t, c, "paper dumpplugins", "plugins")
	h.says(t, c, "paper dumplisteners", "listeners of []")
	h.says(t, c, "paper dumplisteners tofile", "listeners of []")
	h.says(t, c, "paper dumplisteners PlayerMoveEvent", "listeners of [PlayerMoveEvent]")
	h.says(t, c, "paper heap", "heap of the plugins", "Wrote the memory of the server to core.pprof")
	h.says(t, c, "paper debug chunks", "Wrote the chunks to debug/chunks-now.txt=chunks")
	h.says(t, c, "paper syncloadinfo", "The server has not waited for a chunk since it is ready")
	h.waits = []chunks.Wait{{For: "Shop in PlayerMove", Count: 3, Total: 90 * time.Millisecond, Longest: 60 * time.Millisecond, World: h.levels[1].Dim.Key, At: geom.ChunkPos{X: 4, Z: -5}}}
	h.says(t, c, "paper syncloadinfo", "The server stood still until a chunk was there, longest first:",
		"  90 ms in 3 times, at most 60 ms: Shop in PlayerMove, last for chunk 4, -5 (world1)")
	alice := h.join("Alice", 40, 5, -3, 4)
	h.did(t)
	c.Run(PlayerSource(alice, h.levels[0]), "paper fixlight")
	c.Run(PlayerSource(alice, h.levels[0]), "paper fixlight 2")
	h.did(t, "{2 -1} 5", "{2 -1} 2")
}

// A server without plugins has the commands that need none.
func TestReportWithoutPlugins(t *testing.T) {
	h := &clinic{game: newGame()}
	env := h.env()
	env.Watch = h
	c := New(env)
	h.says(t, c, "gopher report", "Measuring for 10 seconds")
	h.console = nil
	h.survey(tick.Survey{Ticks: 1, Took: time.Second, Work: time.Millisecond, Longest: time.Millisecond})
	if len(h.console) == 0 || strings.Contains(strings.Join(h.console, ""), "Plugins") {
		t.Errorf("%q", h.console)
	}
}
