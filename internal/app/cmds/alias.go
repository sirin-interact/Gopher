package cmds

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Aliases maps a name to the lines it runs. In a line $1 is the first argument, $$1 one that must be there,
// $1- everything from the first argument on, $sender the account of the source and \$ a plain dollar sign.
type Aliases map[string][]string

// ParseAliases reads commands.yml, decoded into maps, lists and strings. Broken entries are reported and left out.
func ParseAliases(doc map[string]any) (Aliases, error) {
	section, ok := doc["aliases"].(map[string]any)
	if !ok {
		if doc["aliases"] == nil {
			return nil, nil
		}
		return nil, errors.New("commands.yml: aliases has to be a map")
	}
	aliases := Aliases{}
	var problems []error
	for _, name := range slices.Sorted(maps.Keys(section)) {
		var lines []string
		switch v := section[name].(type) {
		case string:
			lines = []string{v}
		case []any:
			for _, line := range v {
				lines = append(lines, fmt.Sprint(line))
			}
		}
		switch {
		case strings.ContainsAny(name, ": "):
			problems = append(problems, fmt.Errorf("commands.yml: alias %q contains illegal characters", name))
		case len(lines) == 0:
			problems = append(problems, fmt.Errorf("commands.yml: alias %q has no commands", name))
		default:
			aliases[strings.ToLower(name)] = lines
		}
	}
	return aliases, errors.Join(problems...)
}

// AddAliases registers aliases, which win over commands of the same name.
// An alias with a command that does not exist is reported and left out.
func (c *Commands) AddAliases(aliases Aliases) error {
	c.trees = treeCache{}
	var problems []error
	names := slices.Sorted(maps.Keys(aliases))
	for _, name := range names {
		var missing []string
		for _, line := range aliases[name] {
			first, _, _ := strings.Cut(strings.TrimPrefix(line, "/"), " ")
			if _, alias := aliases[first]; !alias && c.root.Child(first) == nil {
				missing = append(missing, first)
			}
		}
		if len(missing) > 0 {
			problems = append(problems, fmt.Errorf("commands.yml: alias %q uses commands that do not exist: %s", name, strings.Join(missing, ", ")))
			continue
		}
		run := c.do(func(src *Source, line *command.Context) (int, error) {
			args, _ := command.Optional[string](line, "args")
			return c.runAlias(src, name, aliases[name], strings.Fields(args))
		})
		c.root.Then(command.Word(name).Do(run).Then(command.Arg("args", command.Rest()).Do(run)))
	}
	return errors.Join(problems...)
}

// Aliases may use each other for ever and make the line longer each time.
const (
	mostAliasRuns = 256 // for one line
	longestLine   = 1<<15 - 1
)

func (c *Commands) runAlias(src *Source, name string, lines, args []string) (int, error) {
	switch c.aliasRuns {
	case 0:
		defer func() { c.aliasRuns = 0 }()
	case mostAliasRuns:
		return 0, fmt.Errorf("alias %s runs too many other aliases", name)
	}
	c.aliasRuns++
	sender := c.loginOf(src)
	expanded := make([]string, len(lines))
	for i, line := range lines {
		var err error
		if expanded[i], err = expandAlias(line, sender, args); err == nil && len(expanded[i]) > longestLine {
			err = errors.New("This alias makes too long a command.")
		}
		if err != nil {
			src.Send(styled(text.Plain(err.Error()), "red", false))
			return 0, nil
		}
	}
	done := 0
	for _, line := range expanded {
		if _, ok := c.Run(src, line); ok {
			done++
		}
	}
	return done, nil
}

// loginOf is the name plugins know src by. Unlike its display name nobody can choose it freely.
func (c *Commands) loginOf(src *Source) string {
	switch {
	case src.typist != nil:
		return src.typist.Login()
	case src.isConsole():
		return "CONSOLE"
	}
	return c.env.Lang.Plain(src.Name())
}

func expandAlias(line, sender string, args []string) (string, error) {
	var b strings.Builder
	for {
		plain, rest, found := strings.Cut(line, "$")
		if !found {
			b.WriteString(plain)
			return strings.TrimSpace(b.String()), nil
		}
		if escaped, ok := strings.CutSuffix(plain, `\`); ok {
			b.WriteString(escaped + "$")
			line = rest
			continue
		}
		b.WriteString(plain)
		if after, ok := strings.CutPrefix(rest, "sender"); ok {
			b.WriteString(sender)
			line = after
			continue
		}
		rest, required := strings.CutPrefix(rest, "$")
		digits := len(rest) - len(strings.TrimLeft(rest, "0123456789"))
		n, err := strconv.Atoi(rest[:digits])
		if err != nil || n < 1 {
			return "", errors.New("This alias is broken: a $ in commands.yml needs the number of an argument behind it.")
		}
		rest, all := strings.CutPrefix(rest[digits:], "-")
		switch {
		case n > len(args) && required:
			return "", fmt.Errorf("This command needs at least %d arguments.", n)
		case n > len(args):
		case all:
			b.WriteString(strings.Join(args[n-1:], " "))
		default:
			b.WriteString(args[n-1])
		}
		line = rest
	}
}
