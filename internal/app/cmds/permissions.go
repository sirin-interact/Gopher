package cmds

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
)

// Permissions are the entries of permissions.yml. They decide while no permission plugin does.
type Permissions struct {
	Flat bool // operators of all levels have the same rights

	// what everybody has, and what operators have, with everything the entries include
	players, operators map[string]bool
}

type permission struct {
	players, operators bool // whether they have it without being given it
	children           map[string]bool
}

// ParsePermissions reads permissions.yml, decoded into maps, lists, strings and booleans.
// Broken entries are reported and left out.
func ParsePermissions(doc map[string]any) (*Permissions, error) {
	defined := map[string]permission{}
	var problems []error
	for _, name := range slices.Sorted(maps.Keys(doc)) {
		if err := definePermission(defined, name, doc[name]); err != nil {
			problems = append(problems, fmt.Errorf("permissions.yml: %s: %w", name, err))
		}
	}
	return &Permissions{
		players:   resolvePermissions(defined, func(p permission) bool { return p.players }),
		operators: resolvePermissions(defined, func(p permission) bool { return p.operators }),
	}, errors.Join(problems...)
}

func definePermission(defined map[string]permission, name string, v any) error {
	body, ok := v.(map[string]any)
	if !ok && v != nil {
		return errors.New("has to be a map")
	}
	p := permission{operators: true, children: map[string]bool{}}
	if d, ok := body["default"]; ok {
		if p.players, p.operators, ok = parseDefault(fmt.Sprint(d)); !ok {
			return fmt.Errorf("unknown default %q", fmt.Sprint(d))
		}
	}
	switch children := body["children"].(type) {
	case nil:
	case []any:
		for _, child := range children {
			p.children[strings.ToLower(fmt.Sprint(child))] = true
		}
	case map[string]any:
		for child, value := range children {
			given, isBool := value.(bool)
			if !isBool {
				given = true
				if err := definePermission(defined, child, value); err != nil {
					return fmt.Errorf("child %s: %w", child, err)
				}
			}
			p.children[strings.ToLower(child)] = given
		}
	default:
		return errors.New("children has to be a map or a list")
	}
	defined[strings.ToLower(name)] = p
	return nil
}

func parseDefault(s string) (players, operators, ok bool) {
	s = strings.ReplaceAll(strings.ToLower(s), " ", "")
	switch s {
	case "true":
		return true, true, true
	case "false":
		return false, false, true
	case "op", "isop", "operator", "isoperator", "admin", "isadmin":
		return false, true, true
	case "!op", "notop", "!operator", "notoperator", "!admin", "notadmin":
		return true, false, true
	}
	return false, false, false
}

func resolvePermissions(defined map[string]permission, given func(permission) bool) map[string]bool {
	has := map[string]bool{}
	names := slices.Sorted(maps.Keys(defined))
	for _, name := range names {
		if given(defined[name]) {
			include(defined, has, name, true, nil)
		}
	}
	for _, name := range names {
		if _, set := has[name]; !set {
			has[name] = false
		}
	}
	return has
}

// include sets a permission and everything in it. Taking a permission away gives what it denies.
func include(defined map[string]permission, has map[string]bool, name string, value bool, above []string) {
	if slices.Contains(above, name) {
		return
	}
	has[name] = value
	children := defined[name].children
	for _, child := range slices.Sorted(maps.Keys(children)) {
		include(defined, has, child, children[child] == value, append(above, name))
	}
}

// Lookup returns what the file says about a permission, if anything.
func (p *Permissions) Lookup(operator bool, name string) (value, set bool) {
	if p == nil {
		return false, false
	}
	has := p.players
	if operator {
		has = p.operators
	}
	value, set = has[strings.ToLower(name)]
	return value, set
}

// May decides about somebody with an operator level, 0 for none: the file first, then the level a command needs.
func (p *Permissions) May(have, need int, name string) bool {
	if value, set := p.Lookup(have > 0, name); set {
		return value
	}
	if p != nil && forOperators[name] {
		need = max(need, command.Moderator)
	}
	if p != nil && p.Flat {
		return need <= 0 || have > 0
	}
	return have >= need
}

// forOperators are commands that everybody may use in the game, but only operators on Paper.
var forOperators = map[string]bool{"minecraft.command.list": true, "minecraft.command.random": true}
