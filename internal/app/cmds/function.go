package cmds

import (
	"errors"
	"fmt"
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
	name := c.functionArg().Do(run(func(*Source, *command.Context) (*nbt.Compound, error) { return nil, nil }))
	name.Then(
		command.Arg("arguments", command.Compound()).Do(run(func(_ *Source, line *command.Context) (*nbt.Compound, error) {
			return command.Value[*nbt.Compound](line, "arguments"), nil
		})),
		command.Word("with").Then(c.holders("source", "sourcePos", false, func(at *command.Node, find finder) {
			with := run(func(src *Source, line *command.Context) (*nbt.Compound, error) { return c.argumentsOf(src, line, find) })
			at.Do(with).Then(command.Arg("path", command.Paths()).Do(with))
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
	case !ok:
		return nil, command.Fail("arguments.function.tag.unknown", name.Key)
	case len(list) == 0:
		return nil, command.Fail("commands.function.scheduled.no_functions", name)
	}
	return list, nil
}

// runFunctions runs what the argument name stands for and adds up what is returned.
func (c *Commands) runFunctions(src *Source, line *command.Context, args *nbt.Compound) (int, error) {
	list, err := c.lookup(command.Value[command.FunctionName](line, "name"))
	if err != nil {
		return 0, err
	}
	if !c.work(len(list)) {
		return 0, errVoid
	}
	one := len(list) == 1 || src.frame.ended // return run takes the first answer
	// Macros get args as they are now. The first one that cannot use them is the end of the list.
	var macros [][]funcLine
	var refused error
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
		c.announce(src, list)
	}
	total, void := 0, true
	for _, f := range list {
		lines := f.lines
		if len(f.names) > 0 {
			lines, macros = macros[0], macros[1:]
		}
		n, err := c.call(f, lines, src)
		if errors.Is(err, errVoid) {
			continue
		}
		total, void = total+n, false
		c.answer(src, "commands.function.result", f.name, n)
		if one {
			return n, err
		}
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
}

func (c *Commands) announce(src *Source, list []*function) {
	switch len(list) {
	case 0:
	case 1:
		c.answer(src, "commands.function.scheduled.single", list[0].name)
	default:
		var names []text.Text
		for _, f := range list[:min(len(list), mostNames)] {
			names = append(names, text.Plain(string(f.name)))
		}
		c.answer(src, "commands.function.scheduled.multiple", joined(names))
	}
}

// ask runs functions until one of them returns something or fails, and reports whether that is anything but a failure or 0.
func (c *Commands) ask(src *Source, line *command.Context) (bool, error) {
	list, err := c.lookup(command.Value[command.FunctionName](line, "name"))
	if err != nil {
		return false, err
	}
	for _, f := range list {
		if len(f.names) > 0 {
			return false, nil
		}
		if n, err := c.call(f, f.lines, src); !errors.Is(err, errVoid) {
			return n != 0, nil // 0 for a failure
		}
	}
	return false, nil
}

// call runs lines, which prepare made from f, until one of them returns.
func (c *Commands) call(f *function, lines []funcLine, src *Source) (int, error) {
	if c.depth == deepest {
		c.left = min(c.left, 0)
	}
	if !c.spend() {
		return 0, errVoid
	}
	c.depth++
	defer func() { c.depth-- }()
	s := *src
	s.mute, s.Quiet, s.frame, s.wants, s.forked = true, true, &frame{}, nil, false
	for i := range lines {
		if _, err := c.perform(lines[i].stages, &s); err != nil && !errors.Is(err, errVoid) && !isFailure(err) {
			c.blame(f, fmt.Sprintf("Line %d of function %s failed: %v", lines[i].number, f.name, err))
		}
		if s.frame.ended || c.left < 0 {
			break
		}
	}
	switch {
	case !s.frame.ended || c.left < 0: // or the command behind return was cut
		return 0, errVoid
	case !s.frame.ok:
		return 0, errFailed
	}
	return s.frame.result, nil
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
		_, _ = c.call(f, lines, src)
	}
}

// Renew reads the functions of the datapacks again. Those of minecraft:load run before the next tick.
func (c *Commands) Renew() {
	c.files = map[string][]key.Key{}
	c.whole = nil
	c.readFunctions()
}
