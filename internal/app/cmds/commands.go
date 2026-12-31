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
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Env is what the commands act on. The first block is always needed.
// A command is left out while a part it needs is nil.
type Env struct {
	// Changes is asked about what a source is about to change. It may be nil.
	Changes    Changes
	Data       *registry.Data
	Lang       *command.Lang
	Print      func(line string) // writes to the console and the log
	Players    Players
	Entities   Entities
	Components command.Components
	Levels     func() []*tick.Level // the overworld is the first

	Chat Chat
	// Decorated may change what a command such as /msg says, before anybody reads it. The player is nil when no player typed it. It may be nil.
	Decorated   func(Player, text.Text) text.Text
	Access      *Access
	Modes       Modes
	Mover       Mover
	Inventories Inventories
	Blocks      Blocks
	Spawner     Spawner
	Vitals      Vitals
	Beings      Beings
	Display     Display
	Rates       func() Rates
	DefaultMode func(uint8) // sets the mode of new players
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
	Settings    Settings
	Host        Host // nil without plugins
	Watch       Watch
	Profiler    Profiler
	Machine     func() Machine
	Lands       Lands
	Forced      Forced
	Pace        Pace
	Locator     Locator
	Templates   Templates
	Painter     Painter
	Cameras     Cameras
	Marks       Marks
	Interests   Interests
	Check       func(out.Message) error // whether a message can be sent; may be nil
	Packs       Packs                   // nil when the datapacks stay as they are
	// ForceMode gives the new default mode to all who are online, if the owner wants that, and returns how many have changed. It may be nil.
	ForceMode func(uint8) int
	// Reach waits until the chunk around a place is there.
	Reach func(*tick.Level, geom.Vec3) error
	// Fetch loads chunks that stay until release is called. done comes on the tick goroutine, maybe much later but never at once.
	Fetch    func(l *tick.Level, at []geom.ChunkPos, done func(error)) (release func())
	Version  string        // of Gopher
	Newer    func() string // tells about a newer release, empty when there is none; may be nil
	Discreet bool          // operators do not read what the console does
	Unknown  *text.Text    // replaces the answer to a command that nobody knows; an empty one is not sent
	Parts
	Ways

	Advancements Advancements
	Recipes      Recipes
}

// Ways are what the owner has decided about how commands work.
type Ways struct {
	RidePlayers   bool // /ride also puts somebody on a player
	AskDimensions bool // clients ask the server for the names of dimensions
	BookSelectors bool // written books may contain selectors
	QuietErrors   bool // players do not read what is wrong with a line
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
	types  *entity.Types
	whole  *out.Commands // nil until somebody asks for it

	bars barShelf

	stopwatches stopwatches
	aliasRuns   int // since the source typed the line
	budget
	trace    *trace // of the line that runs, nil for nearly all
	body     body   // of the command that has just begun
	leap     leap   // instead of body, when that only calls one function
	tripped  bool   // a result could not be written, which ends the line
	rewards  rewards
	storages storages
	diary    diary
	dice     dice
	library  library
	early    bool                 // while the game time has not moved on yet
	files    map[string][]key.Key // of the datapacks, by folder
}

// New registers every command whose parts are there.
func New(env Env) *Commands {
	c := &Commands{env: env, root: command.Root(), spaced: command.Root(), storages: storages{}, files: map[string][]key.Key{}, kinds: make([]string, len(env.Data.Entities))}
	c.root.Spaced = c.spaced
	if env.Bars == nil && env.Display != nil {
		c.env.Bars = barsOf{c}
	}
	if env.Stopwatch == nil {
		c.env.Stopwatch, c.env.Stopwatches = c.stopwatchTime, c.stopwatchNames
	}
	c.types, _ = entity.NewTypes(env.Data) // the entities of the game do not start with data that is wrong
	for i := range c.kinds {
		c.kinds[i] = env.Lang.Plain(c.kindName(registry.ID(i)))
	}
	if env.Loot != nil {
		env.Loot.Sequence = func(name key.Key) enchant.Rand { return c.sequence(name) }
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
	c.addAdvancements()
	c.addRecipes()
	c.addWorld()
	c.addTime()
	c.addBorder()
	c.addScoreboard()
	c.addTeams()
	c.addServer()
	c.addShows()
	c.addBeings()
	c.addClone()
	c.addReplace()
	c.addBars()
	c.addStopwatch()
	c.addBiomes()
	c.addCompute()
	c.addSwing()
	c.addExecute()
	c.addData()
	c.addLoot()
	c.addFunctions()
	c.addDebug()
	c.addSchedule()
	c.addRandom()
	c.addForced()
	c.addPace()
	c.addLocate()
	c.addSpread()
	c.addPlace()
	c.addDatapacks()
	c.addSpectate()
	c.addTransfer()
	c.addWaypoint()
	c.addPostEffect()
	c.addDialog()
	c.addFetchProfile()
	c.readFunctions()
	c.root.Foreign = command.Arg("command", command.Rest()).Do(c.do(c.outside)) // functions are read before there are plugins
	return c
}

// add registers vanilla commands, own registers commands of Gopher, which win over vanilla ones of the same name.
func (c *Commands) add(nodes ...*command.Node) { c.register(vanillaSpace, nodes) }
func (c *Commands) own(nodes ...*command.Node) { c.register(ownSpace, nodes) }

func (c *Commands) register(space string, nodes []*command.Node) {
	c.whole = nil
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

// refused is the answer of a line that did nothing. Before 26.3 the game told the source, but counted it as done.
func (c *Commands) refused(src *Source, result int, key string, args ...any) (int, error) {
	failure := command.Fail(key, args...)
	if c.env.Data.Version.Protocol >= changedRecipes {
		return 0, failure
	}
	c.complain(src, failure)
	return result, nil
}

// complain tells the source what looks like a failure, but is none. Unlike a failure it may be told by each of many sources, so it is work.
func (c *Commands) complain(src *Source, failure *command.Error) {
	c.fail(src, "", failure)
	if !src.mute {
		c.heard(failure.Text(), 1)
	}
}

// Has reports whether there is a command of this name, with or without a namespace.
func (c *Commands) Has(name string) bool {
	return slices.ContainsFunc(slices.Concat(c.root.Children, c.spaced.Children), func(n *command.Node) bool { return n.Name == name })
}

// Run executes one line, with or without its slash. ok is false when it failed; the source was told why.
func (c *Commands) Run(src *Source, line string) (result int, ok bool) {
	line = strings.TrimPrefix(line, "/")
	defer c.begin(src)()
	own := *src
	own.frame, own.wants, own.forked, own.gives = &frame{}, nil, false, false
	if n := src.Tally; n != nil {
		own.want(func(ok bool, _ int) {
			if ok {
				*n++
			}
		})
	}
	parsed, err := command.Parse(c.root, line, &own)
	if err == nil && src.Outside == nil && parsed.Leads(c.root.Foreign) { // a command of plugins, and there are none
		err = parsed.Blame("command.unknown.argument")
	}
	if err != nil && c.env.QuietErrors && src.Player != nil {
		var failure *command.Error
		if errors.As(err, &failure) && failure.Key != "command.unknown.command" {
			return 0, false
		}
	}
	if err == nil {
		result, err = c.perform(parsed.Stages(), &own, alone)
	}
	if err == nil || errors.Is(err, errVoid) || errors.Is(err, errFailed) {
		return result, true
	}
	if !errors.As(err, new(told)) {
		c.fail(src, line, err)
	}
	return 0, false
}

// fail tells the source why a line did not work. What is not the fault of the source goes to the log.
func (c *Commands) fail(src *Source, line string, err error) {
	if src.Sullen {
		aloud := *src
		aloud.Sullen, src = false, &aloud
	}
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
		src.Send(text.Text{Value: nbt.NewCompound().Put("text", "").Put("extra", nbt.NewList(nbt.CompoundKind, where.Value)).Put("color", "red")})
	}
}

const mostSuggestions = 1000 // in one answer to a client

// Suggest completes a line, with or without its slash. start counts characters the way the client does.
func (c *Commands) Suggest(src *Source, line string) (start int, list []out.Suggestion) {
	bare := strings.TrimPrefix(line, "/")
	at, found := command.Suggest(c.root, bare, src, c.logins(src))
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
	at, found := command.Suggest(c.root, bare, src, c.logins(src))
	lines := make([]string, len(found))
	for i, s := range found {
		lines[i] = line[:len(line)-len(bare)+at] + s.Text
	}
	return lines
}

// visible lists the players src may know about.
func (c *Commands) visible(src *Source) []Player {
	online := c.env.Players.Online()
	if src.typist == nil {
		return online
	}
	return slices.DeleteFunc(slices.Clone(online), func(p Player) bool { return p != src.typist && !c.env.Players.Sees(src.typist, p) })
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

// Reconfigure changes who reads what the console does, and the answer to a command that nobody knows.
func (c *Commands) Reconfigure(discreet bool, unknown *text.Text, ways Ways) {
	c.env.Discreet, c.env.Unknown, c.env.Ways, c.whole = discreet, unknown, ways, nil
}

// time is a number of ticks. Before 26.4 a time that is too long becomes the longest one.
func (c *Commands) time(least int32) command.Type {
	if c.env.Data.Version.Protocol < protocol26_4 {
		return command.CutTime(least)
	}
	return command.Time(least)
}
