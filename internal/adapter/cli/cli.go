// Package cli reads the command line. Start lines written for Paper work unchanged, with or without their java part.
package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

type Action uint8

const (
	Start Action = iota
	Help
	Version
	Provision
	Update
)

// Line is a parsed command line. Zero values mean that the operator said nothing.
type Line struct {
	Action    Action
	Minecraft string   // version to run; empty means that of the folder
	Versions  []string // to provision; none means the one to run
	Release   string   // of Gopher to install, empty for the newest
	Offline   bool     // never download anything

	Java       string   // executable or home
	Roma       bool     // the virtual machine inside of Gopher instead
	JVM        []string // options for the JVM that runs the plugins
	Accounts   Accounts // from options for the JVM
	KeepHeap   bool
	NoPlugins  bool
	NoBackup   bool // of a world that Gopher has not had before
	SafeMode   bool // without datapacks
	BonusChest bool // in a new world

	ConvertAll bool // chunks, before the server starts
	EraseCache bool // while it does so, compute light and heights anew
	Rewrite    bool // while it does so, also those that need no conversion

	NoConsole bool
	NoEditor  bool
	Colour    *bool

	Properties     map[string]string // replace entries of server.properties
	WorldContainer string

	PropertiesFile string
	BukkitFile     string
	SpigotFile     string
	CommandsFile   string
	PaperFile      string
	PaperDir       string

	Plugins         string
	ExtraPlugins    []string
	ExtraPluginDirs []string

	PIDFile      string
	InitSettings bool
	EULA         bool // accepted by a property of the operator

	Notes []string // what has no effect and why, for the log
}

// Accounts says who knows the players instead of Mojang, as the libraries of the game and the agent authlib-injector are told.
type Accounts struct{ Session, Services, Profiles, Discovery, Agent string }

// Parse reads the arguments that follow the program name.
func Parse(args []string) (Line, error) {
	p := parser{args: args}
	p.line.Properties = map[string]string{}
	switch p.peek() {
	case "help":
		p.args, p.line.Action = p.args[1:], Help
	case "version":
		p.args, p.line.Action = p.args[1:], Version
	case "provision":
		p.args, p.line.Action = p.args[1:], Provision
	case "update":
		p.args, p.line.Action = p.args[1:], Update
	}
	if program := p.peek(); isJava(program) {
		p.dropped = append(p.dropped, program)
		p.args = p.args[1:]
	}
	for len(p.args) > 0 {
		if err := p.next(); err != nil {
			return Line{}, err
		}
	}
	if len(p.dropped) > 0 {
		p.notef("Ignoring %q in the start line: Gopher is a program of its own and needs no jar", strings.Join(p.dropped, " "))
	}
	return p.line, nil
}

type parser struct {
	args    []string
	line    Line
	dropped []string
	inFile  bool // what is read now comes from an argument file
}

// insert reads arguments before the rest of the line. An option in them may have its value there.
func (p *parser) insert(more []string) error {
	rest := p.args
	p.args, p.inFile = append(slices.Clone(more), rest...), true
	for len(p.args) > len(rest) {
		if err := p.next(); err != nil {
			return err
		}
	}
	p.inFile = false
	return nil
}

func (p *parser) peek() string {
	if len(p.args) == 0 {
		return ""
	}
	return p.args[0]
}

func (p *parser) notef(format string, args ...any) {
	p.line.Notes = append(p.line.Notes, fmt.Sprintf(format, args...))
}

func (p *parser) next() error {
	arg := p.args[0]
	p.args = p.args[1:]
	switch {
	case arg == "", arg == "nogui":
		return nil
	case takesClassPath(arg):
		value, err := p.value(arg)
		p.dropped = append(p.dropped, arg, value)
		return err
	case strings.HasPrefix(arg, "--class-path="):
		p.dropped = append(p.dropped, arg)
		return nil
	case isJVM(arg):
		return p.jvm(arg)
	case strings.HasPrefix(arg, "@"):
		if p.inFile {
			return fmt.Errorf("%s is in an argument file, which cannot name another one", arg)
		}
		more, err := argumentFile(arg[1:])
		if err != nil {
			return err
		}
		return p.insert(more)
	case p.line.Action == Provision && !strings.HasPrefix(arg, "-"):
		p.line.Versions = append(p.line.Versions, arg)
		return nil
	case p.line.Action == Update && p.line.Release == "" && !strings.HasPrefix(arg, "-"):
		p.line.Release = arg
		return nil
	case !strings.HasPrefix(arg, "-"):
		return fmt.Errorf("unknown argument %q", arg)
	}
	return p.option(arg)
}

func (p *parser) value(option string) (string, error) {
	if len(p.args) == 0 {
		return "", fmt.Errorf("%s needs a value", option)
	}
	value := p.args[0]
	p.args = p.args[1:]
	return value, nil
}

func (p *parser) jvm(arg string) error {
	switch property, value, _ := strings.Cut(arg, "="); property {
	case "-Dterminal.jline":
		p.line.NoEditor = p.line.NoEditor || value == "false"
		return nil
	case "-Dterminal.ansi":
		if value == "true" || value == "false" {
			colour := value == "true"
			p.line.Colour = &colour
		}
		return nil
	case "-Dcom.mojang.eula.agree":
		p.line.EULA = strings.EqualFold(value, "true")
	case "-Dminecraft.api.session.host":
		p.line.Accounts.Session = value
	case "-Dminecraft.api.services.host":
		p.line.Accounts.Services = value
	case "-Dminecraft.api.profiles.host":
		p.line.Accounts.Profiles = value
	case "-Dminecraft.api.discovery.host":
		p.line.Accounts.Discovery = value
	default:
		if agent, ok := strings.CutPrefix(property, "-javaagent:"); ok && strings.Contains(strings.ToLower(agent), "authlib-injector") {
			p.line.Accounts.Agent = value
		}
	}
	p.line.JVM = append(p.line.JVM, arg)
	if slices.Contains(jvmPairs, arg) {
		value, err := p.value(arg)
		if err != nil {
			return err
		}
		p.line.JVM = append(p.line.JVM, value)
	}
	return nil
}

// option accepts --name value, --name=value, -name value, -n value, -n=value and -nvalue.
func (p *parser) option(arg string) error {
	name, value, given := strings.Cut(arg, "=")
	o := find(name)
	if o == nil && len(arg) > 2 && arg[1] != '-' {
		name, value, given = arg[:2], arg[2:], true
		if o = find(name); o != nil && o.value == "" {
			o = nil
		}
	}
	switch {
	case o == nil:
		return fmt.Errorf("unknown option %s", arg)
	case o.value == "" && given:
		return fmt.Errorf("%s takes no value", name)
	case o.value != "" && !given:
		var err error
		if value, err = p.value(name); err != nil {
			return err
		}
	}
	if o.unused != "" {
		p.notef("%s %s and is ignored", name, o.unused)
		return nil
	}
	if err := o.apply(&p.line, value); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func isJava(program string) bool {
	name := strings.ToLower(filepath.Base(strings.ReplaceAll(program, `\`, "/")))
	name = strings.TrimSuffix(name, ".exe")
	return name == "java" || name == "javaw"
}

func takesClassPath(arg string) bool {
	return slices.Contains([]string{"-jar", "-cp", "-classpath", "--class-path"}, arg)
}

var (
	jvmFlags    = []string{"-server", "-client", "-ea", "-da", "-esa", "-dsa", "-showversion", "--enable-preview"}
	jvmPairs    = []string{"--add-opens", "--add-exports", "--add-modules", "--add-reads", "--enable-native-access"}
	jvmPrefixes = []string{
		"-X", "-D", "-javaagent:", "-agentlib:", "-agentpath:", "-ea:", "-da:", "-verbose",
		"--sun-misc-unsafe-memory-access=", "--illegal-", "--finalization=",
	}
)

func isJVM(arg string) bool {
	name, _, _ := strings.Cut(arg, "=")
	return slices.Contains(jvmFlags, arg) || slices.Contains(jvmPairs, name) ||
		slices.ContainsFunc(jvmPrefixes, func(prefix string) bool { return strings.HasPrefix(arg, prefix) })
}
