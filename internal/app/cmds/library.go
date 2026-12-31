package cmds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// library is every function and tag of the datapacks.
type library struct {
	functions       map[key.Key]*function
	tags            map[key.Key][]*function
	names, tagNames []key.Key    // sorted
	root            command.Node // the commands functions know
	loaded          bool         // the functions of minecraft:load ran
}

// upTo is who functions are read for. It may do everything up to an operator level.
type upTo int

func (l upTo) May(level int, _ string) bool { return level <= int(l) }

func (c *Commands) functionRights() upTo {
	if c.env.FunctionLevel != nil {
		return upTo(*c.env.FunctionLevel)
	}
	return command.Gamemaster
}

// readFunctions reads the functions of the datapacks. Every command has to be there already.
func (c *Commands) readFunctions() {
	c.library = library{functions: map[key.Key]*function{}, tags: map[key.Key][]*function{}, root: *command.Root().Then(c.root.Children...)}
	c.library.root.Spaced = c.spaced
	names := c.fileNames("function", ".mcfunction")
	read, errs := make([]*function, len(names)), make([]error, len(names))
	if c.env.Recipes != nil {
		c.env.Recipes.HasRecipe("") // before many goroutines ask for those in the lines
	}
	c.asFunctions(func() {
		// Everybody waits for them, and datapacks may have thousands.
		_ = work.Each(context.Background(), min(runtime.GOMAXPROCS(0), mostReaders), len(names), func(i int) error {
			read[i], errs[i] = c.openFunction(names[i])
			return nil
		})
	})
	for i, name := range names {
		if errs[i] != nil {
			c.env.Print("Function " + string(name) + " is left out: " + errs[i].Error())
			continue
		}
		c.library.functions[name] = read[i]
	}
	c.library.names = slices.Sorted(maps.Keys(c.library.functions))
	c.readTags()
	c.library.tagNames = slices.Sorted(maps.Keys(c.library.tags))
}

const mostReaders = 16

func (c *Commands) openFunction(name key.Key) (f *function, err error) {
	defer func() {
		if r := recover(); r != nil { // the files are of others
			err = fmt.Errorf("reading it has failed: %v", r)
		}
	}()
	doc, _ := c.env.Data.File(registry.PathOf("function", name, ".mcfunction"))
	return c.readFunction(name, string(doc))
}

// readFunction reads one function, all of whose lines have to be right. It runs within asFunctions, on several goroutines.
func (c *Commands) readFunction(name key.Key, doc string) (*function, error) {
	f := &function{name: name}
	places := map[string]int{}
	place := func(arg string) int {
		i, ok := places[arg]
		if !ok {
			i = len(f.names)
			places[arg], f.names = i, append(f.names, arg)
		}
		return i
	}
	rows := strings.Split(strings.ToValidUTF8(doc, "\uFFFD"), "\n")
	for i := 0; i < len(rows); i++ {
		l := funcLine{number: i + 1}
		wrong := func(err error) (*function, error) { return nil, fmt.Errorf("line %d: %w", l.number, err) }
		row := trimLine(rows[i])
		var parts []string
		for strings.HasSuffix(row, `\`) {
			if i++; i == len(rows) {
				return wrong(errors.New(`nothing comes after the \ at its end`))
			}
			parts = append(parts, strings.TrimSuffix(row, `\`))
			row = trimLine(rows[i])
		}
		line := strings.Join(append(parts, row), "")
		switch {
		case line == "" || line[0] == '#':
			continue
		case len(line) > longestFuncLine:
			return wrong(errors.New("it is too long"))
		case line[0] == '/':
			return wrong(errors.New("commands in functions have no / in front, and comments start with #"))
		case line[0] == '$':
			m, err := readMacro(line[1:], place)
			if err != nil {
				return wrong(err)
			}
			l.macro = m
		default:
			stages, err := c.stages(line)
			if err != nil {
				return wrong(errors.New(c.explain(err)))
			}
			l.stages = stages
		}
		f.lines = append(f.lines, l)
	}
	return f, nil
}

// asFunctions runs f while there are no aliases, which may hide a command and lend other rights.
func (c *Commands) asFunctions(f func()) {
	now := *c.root
	*c.root = c.library.root
	defer func() { *c.root = now }()
	f()
}

// readStages reads a line of a function.
func (c *Commands) readStages(line string) (stages []command.Context, err error) {
	c.asFunctions(func() { stages, err = c.stages(line) })
	return stages, err
}

// stages is readStages within asFunctions.
func (c *Commands) stages(line string) ([]command.Context, error) {
	parsed, err := command.Parse(c.root, line, c.functionRights())
	if err != nil {
		return nil, err
	}
	return parsed.Stages(), nil
}

func trimLine(s string) string { return strings.Trim(s, " \t\r") }

// faultText is why something did not work, for whoever reads the answer.
func faultText(err error) text.Text {
	var failure *command.Error
	if errors.As(err, &failure) {
		return failure.Text()
	}
	return text.Plain(err.Error())
}

// spelled is faultText for the middle of another text.
func (c *Commands) spelled(err error) text.Text {
	var failure *command.Error
	if errors.As(err, &failure) {
		return text.Plain(failure.Spelled(c.env.Lang))
	}
	return text.Plain(err.Error())
}

// explain is faultText for the console, with the place in the line.
func (c *Commands) explain(err error) string {
	why := c.env.Lang.Plain(faultText(err))
	var failure *command.Error
	if errors.As(err, &failure) {
		if where, ok := failure.Context(); ok {
			why += ": " + c.env.Lang.Plain(where)
		}
	}
	return why
}

// tagEntry is a function in a tag, or everything in another tag.
type tagEntry struct {
	name     command.FunctionName
	optional bool
}

func (e *tagEntry) UnmarshalJSON(b []byte) error {
	var long struct {
		ID       string `json:"id"`
		Required *bool  `json:"required"`
	}
	into := any(&long.ID)
	if b[0] == '{' {
		into = &long
	}
	if err := json.Unmarshal(b, into); err != nil {
		return err
	}
	name, tag := strings.CutPrefix(long.ID, "#")
	if name == "" {
		return errors.New("an entry has no name")
	}
	e.name = command.FunctionName{Key: key.Key(item.Canonical(name)), Tag: tag}
	e.optional = long.Required != nil && !*long.Required
	return nil
}

// readTags reads the tags. A tag is left out when something is missing that it needs.
func (c *Commands) readTags() {
	tags := map[key.Key][]tagEntry{}
	leaveOut := func(name key.Key, why string) {
		delete(tags, name)
		c.env.Print("Function tag " + string(name) + " is left out: " + why)
	}
	for _, name := range c.fileNames("tags/function", ".json") {
		var file struct {
			Values []tagEntry `json:"values"`
		}
		doc, _ := c.env.Data.File(registry.PathOf("tags/function", name, ".json"))
		if err := json.Unmarshal(doc, &file); err != nil {
			leaveOut(name, err.Error())
			continue
		}
		tags[name] = file.Values
	}
	missing := func(e tagEntry) bool {
		if e.name.Tag {
			_, ok := tags[e.name.Key]
			return !ok
		}
		return c.library.functions[e.name.Key] == nil
	}
	for left := -1; left != len(tags); { // what is left out may be missing in others
		left = len(tags)
		for _, name := range slices.Sorted(maps.Keys(tags)) {
			if i := slices.IndexFunc(tags[name], func(e tagEntry) bool { return !e.optional && missing(e) }); i >= 0 {
				leaveOut(name, tags[name][i].name.String()+" is missing")
			}
		}
	}
	for name := range tags {
		list, seen := []*function{}, map[command.FunctionName]bool{}
		var add func(command.FunctionName)
		add = func(from command.FunctionName) {
			seen[from] = true
			if !from.Tag {
				list = append(list, c.library.functions[from.Key])
				return
			}
			for _, e := range tags[from.Key] {
				if !seen[e.name] && !missing(e) {
					add(e.name)
				}
			}
		}
		add(command.FunctionName{Key: name, Tag: true})
		c.library.tags[name] = list
	}
}
