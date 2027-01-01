package cmds

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// function is a file with commands from a datapack.
type function struct {
	name   key.Key
	lines  []funcLine
	names  []string   // of the arguments its macros need, empty for most functions
	made   []instance // for the arguments of the last calls
	blamed bool       // the console heard what is wrong with it
}

// funcLine is one command of a function.
type funcLine struct {
	number int               // in the file
	stages []command.Context // nil for a macro
	macro  *macro
}

func (c *Commands) addFunctions() {
	run := func(args func(*Source, *command.Context) (*nbt.Compound, error)) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) {
			with, err := args(src, line)
			if err != nil {
				return 0, err
			}
			return c.runFunctions(src, line, with)
		})
	}
	name := c.functionArg().DoBare(run(func(*Source, *command.Context) (*nbt.Compound, error) { return nil, nil }))
	name.Then(
		command.Arg("arguments", command.Compound()).DoBare(run(func(_ *Source, line *command.Context) (*nbt.Compound, error) {
			return command.Value[*nbt.Compound](line, "arguments"), nil
		})),
		command.Word("with").Then(c.holders("source", "sourcePos", false, func(at *command.Node, find finder) {
			with := run(func(src *Source, line *command.Context) (*nbt.Compound, error) { return c.argumentsOf(src, line, find) })
			at.DoBare(with).Then(command.Arg("path", command.Paths()).DoBare(with))
		})...))
	c.add(builtin("function", command.Gamemaster).Then(name), c.returning())
}

// functionArg is the argument name for a function or a tag.
func (c *Commands) functionArg() *command.Node {
	return command.Arg("name", c.functionNames())
}

func (c *Commands) functionNames() command.Type {
	return command.Functions(func() []key.Key { return c.library.names }, func() []key.Key { return c.library.tagNames })
}

// argumentsOf reads the arguments of a function from a block, an entity or a storage.
func (c *Commands) argumentsOf(src *Source, line *command.Context, find finder) (*nbt.Compound, error) {
	h, err := find(src, line)
	if err != nil {
		return nil, err
	}
	data, err := h.read()
	path, ok := command.Optional[*command.Path](line, "path")
	if err != nil || !ok {
		return data, err
	}
	v, err := c.findOne(data, path)
	if err != nil {
		return nil, err
	}
	args, ok := v.(*nbt.Compound)
	if !ok {
		kind, _ := nbt.KindOf(v)
		return nil, command.Fail("commands.function.error.argument_not_compound", strings.ToUpper(strings.Replace(kind.String(), " array", "[]", 1)))
	}
	return args, nil
}

// lookup returns the functions a name stands for, at least one.
func (c *Commands) lookup(name command.FunctionName) ([]*function, error) {
	if !name.Tag {
		if f := c.library.functions[name.Key]; f != nil {
			return []*function{f}, nil
		}
		return nil, command.Fail("arguments.function.unknown", name.Key)
	}
	list, ok := c.library.tags[name.Key]
	switch {
	case !ok && c.env.Data.Version.Protocol >= protocol26_4:
		return nil, command.Fail("arguments.function.tag.unknown", name.Key)
	case len(list) == 0:
		return nil, command.Fail("commands.function.scheduled.no_functions", name.Key)
	}
	return list, nil
}

// runFunctions runs what the argument name stands for and adds up what is returned. Its body begins with the first function.
func (c *Commands) runFunctions(src *Source, line *command.Context, args *nbt.Compound) (int, error) {
	list, err := c.lookup(command.Value[command.FunctionName](line, "name"))
	if err != nil {
		return 0, err
	}
	if !c.work(len(list)) {
		return 0, errVoid
	}
	one := len(list) == 1 || src.gives // return run takes the first answer
	// Macros get args as they are now. The first one that cannot use them is the end of the list.
	var macros [][]funcLine
	var refused error
	all := list
	for i, f := range list {
		if len(f.names) == 0 {
			continue
		}
		lines, err := c.prepare(f, args)
		if err != nil {
			list, refused = list[:i], err
			break
		}
		macros = append(macros, lines)
	}
	if !src.mute {
		c.announce(src, all)
	}
	if refused != nil {
		if errors.Is(refused, errVoid) {
			return 0, errVoid
		}
		if c.trace.failure(refused); !src.forked && !src.mute {
			c.fail(src, line.Line, refused)
		}
		refused = told{refused}
	}
	_, err = c.put(func() (int, error) {
		total, void := 0, true
		for _, f := range list {
			lines := f.lines
			if len(f.names) > 0 {
				lines, macros = macros[0], macros[1:]
			}
			in := &frame{level: src.frame.inside(), name: f.name}
			if !src.mute {
				in.asker = src
			}
			n, err := c.call(f, lines, src, in)
			if errors.Is(err, errVoid) {
				continue
			}
			if one {
				return n, err
			}
			total, void = total+n*max(in.times, 1), false
		}
		switch {
		case c.left < 0: // what is cut has no result
			return 0, errVoid
		case refused != nil:
			return 0, refused
		case void:
			return 0, errVoid
		}
		return total, nil
	})
	if len(list) == 1 && refused == nil {
		c.leap = leap{f: list[0], lines: list[0].lines, src: src, in: &frame{}}
		if len(macros) > 0 {
			c.leap.lines = macros[0]
		}
	}
	return 0, err
}

func (c *Commands) announce(src *Source, list []*function) {
	switch len(list) {
	case 0:
	case 1:
		c.report(src, "commands.function.scheduled.single", list[0].name)
	default:
		var names []text.Text
		for _, f := range list[:min(len(list), mostNames)] {
			names = append(names, text.Plain(string(f.name)))
		}
		c.report(src, "commands.function.scheduled.multiple", joined(names))
	}
}

// ask runs functions until one of them returns something or fails, and reports how often it did so, and whether that is anything but a
// failure or 0.
func (c *Commands) ask(src *Source, line *command.Context) (times int, holds bool, err error) {
	list, err := c.lookup(command.Value[command.FunctionName](line, "name"))
	if err != nil {
		return 0, false, err
	}
	if i := slices.IndexFunc(list, func(f *function) bool { return len(f.names) > 0 }); i >= 0 {
		if c.trace != nil {
			_, err := c.prepare(list[i], nil)
			c.trace.failure(err)
		}
		list = list[:i]
	}
	for _, f := range list {
		in := &frame{level: src.frame.inside() + 1}
		if n, err := c.call(f, f.lines, src, in); !errors.Is(err, errVoid) {
			return max(in.times, 1), n != 0, nil // 0 for a failure
		}
	}
	return 1, false, nil
}

// answer is what a function returns that ends with the call of another one.
type answer uint8

const (
	itsOwn  answer = iota
	theirs         // what the other one returns, or nothing for a failure
	nothing        // whatever the other one returns
	failure
)

// call runs lines, which prepare made from f, until one of them returns.
func (c *Commands) call(f *function, lines []funcLine, src *Source, in *frame) (int, error) {
	if c.depth == deepest {
		c.left = min(c.left, 0)
	}
	if !c.spend() {
		return 0, errVoid
	}
	c.depth++
	defer func() { c.depth-- }()
	s, now, gives := *src, in, itsOwn // now belongs to the function that took the place of f
	s.mute, s.Quiet, s.frame, s.wants, s.forked, s.gives = src.trace == nil || src.mute, true, in, in.wants, false, false
	c.trace.call(in.level, f, len(lines))
	for i := 0; i < len(lines); i++ {
		c.trace.command(in.level+1, lines[i].stages[0].Line)
		at := among
		if i == len(lines)-1 {
			at = final
		}
		_, err := c.perform(lines[i].stages, &s, at)
		if err == errLeap {
			if !c.spend() {
				break
			}
			to := c.leap
			switch {
			case gives <= theirs && to.returns:
				gives = theirs
			case gives == itsOwn:
				gives = nothing
			case gives == theirs:
				gives = failure
			}
			f, lines, s, now, i = to.f, to.lines, *to.src, to.in, -1
			s.mute, s.Quiet, s.frame, s.wants, s.forked, s.gives = true, true, now, nil, false, false
			continue
		}
		if err != nil && !errors.Is(err, errVoid) && !isFailure(err) {
			c.blame(f, fmt.Sprintf("Line %d of function %s failed: %v", lines[i].number, f.name, err))
		}
		if s.frame.ended || c.left < 0 {
			break
		}
	}
	switch gives {
	case nothing:
		in.ended = false
	case theirs:
		in.end(now.ok, now.result) // which is a failure when it did not return
	case failure:
		in.end(false, 0)
	}
	if !in.ended || c.left < 0 { // or the command behind return was cut
		return 0, errVoid
	}
	if !in.told {
		c.tellReturn(in)
	}
	if !in.ok {
		return 0, errFailed
	}
	return in.result, nil
}

// blame tells the console what is wrong with a function. It does so once, because functions may run in every tick.
func (c *Commands) blame(f *function, what string) {
	if !f.blamed {
		f.blamed = true
		c.env.Print(what)
	}
}

const (
	loadTag key.Key = "minecraft:load"
	tickTag key.Key = "minecraft:tick"
)

// Tick runs the functions of minecraft:tick, the first time after those of minecraft:load, and then what is scheduled.
func (c *Commands) Tick() {
	if !c.library.loaded {
		c.library.loaded = true
		c.runTag(loadTag)
	}
	c.runTag(tickTag)
	c.keepAppointments()
}

func (c *Commands) runTag(name key.Key) {
	if list := c.library.tags[name]; len(list) > 0 {
		c.early = true
		defer func() { c.early = false }()
		c.runQuietly(c.ConsoleSource(true), list...)
	}
}

// now is the game time, which only moves on after the functions of minecraft:tick.
func (c *Commands) now(l *tick.Level) int64 {
	if c.early {
		return c.env.Clocks.GameTime(l) - 1
	}
	return c.env.Clocks.GameTime(l)
}

// RunFunction runs a function for src, who hears nothing about it. It reports false when there is none.
func (c *Commands) RunFunction(src *Source, name key.Key) bool {
	f := c.library.functions[name]
	if f != nil {
		c.runQuietly(src, f)
	}
	return f != nil
}

func (c *Commands) runQuietly(src *Source, list ...*function) {
	nested := c.running
	defer c.begin(src)()
	for _, f := range list {
		if !nested {
			c.blames = f
		}
		lines, err := c.prepare(f, nil)
		if err != nil {
			c.blame(f, c.explain(err))
			continue
		}
		_, _ = c.call(f, lines, src, &frame{level: src.frame.inside()})
	}
}

// Renew reads the functions of the datapacks again. Those of minecraft:load run before the next tick.
func (c *Commands) Renew() {
	c.files = map[string][]key.Key{}
	c.trees = treeCache{}
	c.readFunctions()
}
