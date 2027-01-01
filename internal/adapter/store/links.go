package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/platform/log"
)

// LinksFile lists where symbolic links inside of a world may lead, as for Minecraft. Other links are refused, because worlds also come from strangers.
const LinksFile = "allowed_symlinks.txt"

// Links are the allowed ones. The zero value allows none.
type Links struct {
	allowed []func(target string) bool
	all     bool // whatever they lead to
}

const namedLinks = 3 // in an error

// ReadLinks reads LinksFile in each of the folders.
func ReadLinks(l log.Logger, folders ...string) Links {
	var links Links
	var read []string
	for _, folder := range folders {
		name := filepath.Join(folder, LinksFile)
		if slices.Contains(read, name) {
			continue
		}
		read = append(read, name)
		content, err := os.ReadFile(name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			l.Warnf("No links inside of worlds are allowed: %v", err)
		}
		for line := range strings.Lines(string(content)) {
			if line = strings.TrimSpace(line); line == "" || line[0] == '#' {
				continue
			}
			if allows, err := parseLink(line); err != nil {
				l.Warnf("%s: the line %q allows nothing: %v", name, line, err)
			} else {
				links.allowed = append(links.allowed, allows)
				links.all = links.all || allowsAll[line]
			}
		}
	}
	return links
}

// allowsAll are the lines with which owners turn the check off.
var allowsAll = map[string]bool{"[regex].*": true, "[glob]**": true, "[prefix]": true}

func parseLink(line string) (func(target string) bool, error) {
	kind, pattern := "prefix", line
	if line[0] == '[' {
		var ok bool
		if kind, pattern, ok = strings.Cut(line[1:], "]"); !ok {
			return nil, errors.New("the ] is missing")
		}
	}
	switch kind {
	case "prefix":
		return func(target string) bool {
			return strings.HasPrefix(target, pattern) || target+string(filepath.Separator) == pattern
		}, nil
	case "glob":
		var err error
		if pattern, err = globPattern(pattern); err != nil {
			return nil, err
		}
	case "regex":
	default:
		return nil, errors.New("only [prefix], [glob] and [regex] are known")
	}
	r, err := regexp.Compile(`^(?:` + pattern + `)$`)
	if err != nil {
		return nil, err
	}
	return r.MatchString, nil
}

// globPattern turns a pattern of the kind that Java has for files into a regular expression.
func globPattern(glob string) (string, error) {
	separator, other := `/`, `[^/]`
	var out strings.Builder
	if filepath.Separator == '\\' {
		separator, other = `[/\\]`, `[^/\\]`
		out.WriteString(`(?i)`)
	}
	group := false
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; {
		case c == '*' && strings.HasPrefix(glob[i:], "**"):
			out.WriteString(`.*`)
			i++
		case c == '*':
			out.WriteString(other + `*`)
		case c == '?':
			out.WriteString(other)
		case c == '/':
			out.WriteString(separator)
		case c == '{' && !group:
			group = true
			out.WriteString(`(?:`)
		case c == '}' && group:
			group = false
			out.WriteString(`)`)
		case c == ',' && group:
			out.WriteString(`|`)
		case c == '[':
			set, _, ok := strings.Cut(glob[i+1:], "]")
			chars, not := strings.CutPrefix(set, "!")
			if !ok || chars == "" {
				return "", errors.New("a [ has no end")
			}
			i += len(set) + 1
			if out.WriteString(`[`); not {
				out.WriteString(`^`)
			}
			out.WriteString(regexp.QuoteMeta(chars) + `]`)
		case c == '\\':
			if i++; i == len(glob) {
				return "", errors.New(`nothing is behind the last \`)
			}
			out.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		default:
			out.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	if group {
		return "", errors.New("a { has no end")
	}
	return out.String(), nil
}

func (l Links) allow(target string) bool {
	target = filepath.Clean(target) // one that is allowed must not lead back out
	return slices.ContainsFunc(l.allowed, func(allows func(string) bool) bool { return allows(target) })
}

// check looks for links that are not allowed below a folder, which may be a link itself. What is behind those that are allowed is not looked at.
func (l Links) check(dir string) error {
	if l.all {
		return nil // or a large world would be searched for nothing
	}
	var refused []string
	err := l.find(dir, func(name, target string) { refused = append(refused, fmt.Sprintf("%q to %q", name, target)) })
	if err != nil || len(refused) == 0 {
		return err
	}
	if n := len(refused) - namedLinks; n > 0 {
		refused = append(refused[:namedLinks], fmt.Sprintf("%d more", n))
	}
	return fmt.Errorf("there are links to other places in the world: %s. As with Minecraft, each needs a line with its target in %s in the folder of the server. "+
		"Delete those that you have not made", strings.Join(refused, ", "), LinksFile)
}

func (l Links) find(dir string, refuse func(name, target string)) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrPermission) {
		if _, closed := os.Lstat(filepath.Join(dir, "session.lock")); errors.Is(closed, fs.ErrPermission) {
			return nil // like lost+found, where nothing can be opened either
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := filepath.Join(dir, e.Name())
		switch {
		case e.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(name)
			if err != nil {
				return err
			}
			if !l.allow(target) {
				refuse(name, target)
			}
		case e.Type() == fs.ModeDir: // junctions of Windows are something else
			if err := l.find(name, refuse); err != nil {
				return err
			}
		}
	}
	return nil
}
