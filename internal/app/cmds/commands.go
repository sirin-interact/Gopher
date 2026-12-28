// Package cmds holds the built-in commands. Everything here belongs to the tick goroutine.
package cmds

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Env is what the commands act on. The first block is always needed.
// A command is left out while a part it needs is nil.
type Env struct {
	Data       *registry.Data
	Lang       *command.Lang
	Print      func(line string) // writes to the console and the log
	Players    Players
	Entities   Entities
	Components command.Components
	Levels     func() []*tick.Level // the overworld is the first

	Chat        Chat
	Access      *Access
	Modes       Modes
	Mover       Mover
	Inventories Inventories
	Blocks      Blocks
	Spawner     Spawner
	Vitals      Vitals
	Experience  Experience
	Rules       Rules
	Clocks      Clocks
	Weather     Weather
	Difficulty  Difficulty
	Spawns      Spawns
	Borders     Borders
	Scoreboard  *boards.Boards
	Seed        func(*tick.Level) int64
	Saver       Saver
	Stop        func()
	Restart     func()
	Plugins     Plugins
	Version     string     // of Gopher
	Discreet    bool       // operators do not read what the console does
	Unknown     *text.Text // replaces the answer to a command that nobody knows; an empty one is not sent
}

const (
	vanillaSpace = "minecraft:"
	ownSpace     = "gopher:"
)

type Commands struct {
	env    Env
	root   *command.Node // what is typed without a namespace
	spaced *command.Node // the same commands with their namespace
	kinds  []string      // English names of the entity types

	aliasRuns int // since the source typed the line
}

// New registers every command whose parts are there.
func New(env Env) *Commands {
	c := &Commands{env: env, root: command.Root(), spaced: command.Root(), kinds: make([]string, len(env.Data.Entities))}
	for i := range c.kinds {
		c.kinds[i] = env.Lang.Plain(c.kindName(registry.ID(i)))
	}
	c.addHelp()
	c.addList()
	c.addChat()
	c.addAccess()
	c.addModes()
	c.addTeleport()
	c.addItems()
	c.addBlocks()
	c.addEntities()
	c.addExperience()
	c.addWorld()
	c.addTime()
	c.addBorder()
	c.addScoreboard()
	c.addTeams()
	c.addServer()
	return c
}

// add registers vanilla commands, own registers commands of Gopher, which win over vanilla ones of the same name.
func (c *Commands) add(nodes ...*command.Node) { c.register(vanillaSpace, nodes) }
func (c *Commands) own(nodes ...*command.Node) { c.register(ownSpace, nodes) }

func (c *Commands) register(space string, nodes []*command.Node) {
	for _, n := range nodes {
		spaced := *n
		spaced.Name = space + n.Name
		c.spaced.Then(&spaced)
		c.root.Then(n)
	}
}

// builtin starts a command that needs an operator level, or the permission Paper has for it.
func builtin(name string, level int) *command.Node {
	return command.Word(name).Need(level, "minecraft.command."+name)
}

// shortcut is a second name for a command, which needs the same permission.
func shortcut(name string, target *command.Node) *command.Node {
	return command.Word(name).Need(target.Level, target.Permit).To(target)
}

func (c *Commands) id(name, entry key.Key) registry.ID {
	if r := c.env.Data.Reg[name]; r != nil {
		if id, ok := r.ByKey[entry]; ok {
			return id
		}
	}
	return registry.None
}

// do adapts a command to the tree.
func (c *Commands) do(run func(src *Source, line *command.Context) (int, error)) command.Run {
	return func(line *command.Context) (int, error) { return run(line.Source.(*Source), line) }
}

// unchanged is the failure of a line that would change nothing. Versions that have no message for it carry on.
func (c *Commands) unchanged(key string, args ...any) error {
	if !c.env.Lang.Has(key) {
		return nil
	}
	return command.Fail(key, args...)
}

func (c *Commands) rootOf(line string) *command.Node {
	name, _, _ := strings.Cut(line, " ")
	if strings.Contains(name, ":") {
		return c.spaced
	}
	return c.root
}

// Has reports whether there is a command of this name, with or without a namespace.
func (c *Commands) Has(name string) bool {
	return slices.ContainsFunc(c.rootOf(name).Children, func(n *command.Node) bool { return n.Name == name })
}

// Run executes one line, with or without its slash. ok is false when it failed; the source was told why.
func (c *Commands) Run(src *Source, line string) (result int, ok bool) {
	line = strings.TrimPrefix(line, "/")
	parsed, err := command.Parse(c.rootOf(line), line, src)
	if err == nil {
		result, err = parsed.Execute()
	}
	if err == nil {
		return result, true
	}
	c.fail(src, line, err)
	return 0, false
}

// fail tells the source why a line did not work. What is not the fault of the source goes to the log.
func (c *Commands) fail(src *Source, line string, err error) {
	var failure *command.Error
	if !errors.As(err, &failure) {
		c.env.Print("Command /" + line + " failed: " + err.Error())
		failure = command.Fail("command.failed")
	}
	if own := c.env.Unknown; own != nil && failure.Key == "command.unknown.command" {
		if own.Value != "" {
			src.Send(*own)
		}
		return
	}
	src.Send(styled(failure.Text(), "red", false))
	if where, ok := failure.Context(); ok {
		src.Send(styled(where, "red", false))
	}
}

const mostSuggestions = 1000 // in one answer to a client

// Suggest completes a line, with or without its slash. start counts characters the way the client does.
func (c *Commands) Suggest(src *Source, line string) (start int, list []out.Suggestion) {
	bare := strings.TrimPrefix(line, "/")
	at, found := command.Suggest(c.rootOf(bare), bare, src, c.logins(src))
	found = found[:min(len(found), mostSuggestions)]
	list = make([]out.Suggestion, len(found))
	for i, s := range found {
		list[i] = out.Suggestion{Text: s.Text, Tip: s.Tip}
	}
	return units(line[:len(line)-len(bare)+at]), list
}

// Complete completes a line of the console. It returns whole lines.
func (c *Commands) Complete(line string) []string {
	bare := strings.TrimPrefix(line, "/")
	src := c.ConsoleSource(true)
	at, found := command.Suggest(c.rootOf(bare), bare, src, c.logins(src))
	lines := make([]string, len(found))
	for i, s := range found {
		lines[i] = line[:len(line)-len(bare)+at] + s.Text
	}
	return lines
}

// visible lists the players src may know about.
func (c *Commands) visible(src *Source) []Player {
	online := c.env.Players.Online()
	if src.Player == nil {
		return online
	}
	return slices.DeleteFunc(slices.Clone(online), func(p Player) bool { return p != src.Player && !c.env.Players.Sees(src.Player, p) })
}

func (c *Commands) logins(src *Source) []string {
	seen := c.visible(src)
	names := make([]string, len(seen))
	for i, p := range seen {
		names[i] = p.Login()
	}
	return names
}

func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
