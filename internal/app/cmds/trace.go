package cmds

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	traceDir   = "debug"
	traceName  = "debug-trace-%s.txt"
	mostTraced = 1 << 24 // bytes
	traceGap   = "    "
)

// trace is what functions do, written down with the gaps and line breaks of the game. A nil trace writes nothing.
type trace struct {
	lang    *command.Lang
	content bytes.Buffer
	deep    int  // how far in the last command is, and one more for each failure since then
	open    bool // the line of the last command has no end yet
	full    bool
	closed  bool // what is answered now comes too late

	asker    *Source
	named    []*function // in the answer
	commands int
}

func (t *trace) write(level int, parts ...string) {
	if t.full {
		return
	}
	if t.content.Len() > mostTraced {
		t.full = true
		t.content.WriteString("\nThe rest is left out, because it is too much for a file\n")
		return
	}
	for range level {
		t.content.WriteString(traceGap)
	}
	for _, p := range parts {
		t.content.WriteString(p)
	}
}

func (t *trace) end() {
	if t.open {
		t.open = false
		t.write(0, "\n")
	}
}

func (t *trace) heading(f *function) { t.write(0, string(f.name), "\n") }

func (t *trace) call(level int, f *function, size int) {
	if t != nil {
		t.end()
		t.write(level, "[F] ", f.shown(), " size=", strconv.Itoa(size), "\n")
	}
}

func (t *trace) command(level int, line string) {
	if t != nil {
		t.end()
		t.write(level, "[C] ", line)
		t.open, t.deep = true, level
	}
}

func (t *trace) result(level int, line string, result int) {
	n := strconv.Itoa(int(int32(result))) // a seed is longer
	switch {
	case t == nil:
	case t.open:
		t.open = false
		t.write(0, " -> ", n, "\n")
	default:
		t.write(level, "[R = ", n, "] ", line, "\n")
	}
}

func (t *trace) message(said text.Text) {
	if !t.closed && !t.full {
		t.end()
		t.write(t.deep+1, "[M] ", t.lang.Plain(said), "\n")
	}
}

// failure leaves its line open, as the game does.
func (t *trace) failure(err error) {
	if t != nil && !t.full {
		t.end()
		t.deep++
		t.write(t.deep, "[E] ", t.lang.Plain(faultText(err)))
	}
}

// shown is the name in a trace. With arguments it has the hash that Java has for the list of their names.
func (f *function) shown() string {
	if len(f.names) == 0 {
		return string(f.name)
	}
	list := int32(1)
	for _, name := range f.names {
		one := int32(0)
		for _, r := range name {
			one = 31*one + r
		}
		list = 31*list + one
	}
	return string(f.name) + "/" + strconv.Itoa(int(list))
}

func (c *Commands) addDebug() {
	if c.env.Profiler == nil {
		return
	}
	hint := c.do(func(src *Source, _ *command.Context) (int, error) {
		src.Send(text.Plain("Gopher does not have the profilers of Minecraft. Try /gopher report for what takes time in a tick, or /gopher profile for a file about the server itself."))
		return 0, nil
	})
	session := func(n *command.Node) *command.Node {
		return n.Then(command.Word("start").Do(hint), command.Word("stop").Do(hint))
	}
	c.add(session(builtin("debug", command.Admin)).Then(command.Word("function").Then(c.functionArg().DoBare(c.do(c.traceFunctions)))),
		session(builtin("perf", command.Owner)), session(builtin("jfr", command.Owner)))
}

// traceFunctions runs functions and has everything written into a file that happens until the end of the line.
func (c *Commands) traceFunctions(src *Source, line *command.Context) (int, error) {
	switch {
	case src.frame.ended:
		return 0, command.Fail("commands.debug.function.noReturnRun")
	case c.trace != nil:
		return 0, command.Fail("commands.debug.function.noRecursion")
	}
	name := command.Value[command.FunctionName](line, "name")
	list, err := c.lookup(name)
	if _, empty := c.library.tags[name.Key]; err != nil && !(name.Tag && empty) {
		return 0, err
	}
	if !c.work(len(list)) {
		return 0, errVoid
	}
	t := &trace{lang: c.env.Lang, deep: 1, asker: src}
	var ready []*function
	for _, f := range list {
		if len(f.names) > 0 {
			c.fail(src, line.Line, command.Fail("commands.function.error.missing_arguments", f.name))
			continue
		}
		ready = append(ready, f)
		t.commands += len(f.lines)
	}
	if t.named = ready; c.env.Data.Version.Protocol < protocol26_1 { // which also names those that did not run
		t.named = list
	}
	c.trace = t
	return c.put(func() (int, error) {
		traced := *src
		traced.trace = t
		for _, f := range ready {
			t.heading(f)
			_, _ = c.call(f, f.lines, &traced, &frame{level: src.frame.inside(), wants: src.wants})
		}
		return 0, errVoid
	})
}

// closeTrace writes the file. As in the game nobody hears of it when the line was cut.
func (c *Commands) closeTrace() {
	t := c.trace
	if c.trace = nil; t == nil {
		return
	}
	t.closed = true
	file, err := c.env.Profiler.Keep(traceDir, traceName, t.content.Bytes())
	file = file[strings.LastIndexByte(file, '/')+1:]
	switch {
	case err != nil:
		c.env.Print("The trace of a function could not be written: " + err.Error())
		c.fail(t.asker, "debug", command.Fail("commands.debug.function.traceFailed"))
	case c.left < 0:
	case len(t.named) == 1:
		c.report(t.asker, "commands.debug.function.success.single", t.commands, t.named[0].name, file)
	default:
		c.report(t.asker, "commands.debug.function.success.multiple", t.commands, len(t.named), file)
	}
}

// traceEnd writes down what a command has come to for one source.
func (c *Commands) traceEnd(s *Source, stage *command.Context, result int, err error) {
	switch {
	case c.trace == nil || errors.Is(err, errFailed) || errors.As(err, new(told)):
	case s.forked && !stage.Bare(): // each of any number only works or fails
		result = 0
		if err == nil {
			result = 1
		}
		c.trace.result(s.frame.level+1, stage.Line, result)
	case err != nil:
		c.trace.failure(err)
		if !s.forked {
			c.traceAnswer(s, stage.Line, err)
		}
	case !stage.Bare():
		c.trace.result(s.frame.level+1, stage.Line, result)
	}
}

// traceAnswer tells a source in a trace what went wrong. Others hear it at the end of the line, or never.
func (c *Commands) traceAnswer(s *Source, line string, err error) {
	if s.trace != nil && !s.mute {
		c.fail(s, line, err)
	}
}
