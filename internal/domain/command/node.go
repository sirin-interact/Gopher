// Package command holds the command tree: how lines are parsed, completed and explained.
// It knows neither worlds nor players; the values it returns are resolved by the code that runs a command.
package command

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Source is whoever typed the line, as far as the tree has to know.
type Source interface {
	// May reports whether the source has the operator level or was given the permission.
	May(level int, permission string) bool
}

// Operator levels.
const (
	Everyone = iota
	Moderator
	Gamemaster
	Admin
	Owner
)

// SelectorPermission allows @a and its relatives below the level of a gamemaster.
const SelectorPermission = "minecraft.command.selector"

// Run executes a command. The result is a number other commands can use, such as how many players were affected.
type Run func(*Context) (int, error)

// Step stands between the parts of a line. It calls next once for every source that runs the rest.
type Step func(line *Context, next func(Source)) error

// Type is the type of an argument.
type Type interface {
	Spec() Spec
	parse(*Reader, Source) (any, *Error)
	suggest(*Completion)
}

// Spec tells a client which parser to use for an argument.
type Spec struct {
	Type     key.Key
	Min, Max *float64
	Flags    uint8
	Registry key.Key
}

// Node is one step of a command. A tree is built once and then only read.
type Node struct {
	Name     string
	Arg      Type // nil for a fixed word
	Level    int
	Permit   string
	Exec     Run
	Step     Step
	Redirect *Node
	Children []*Node // in the order they are tried
	Spaced   *Node   // has the children with a namespace in their name, nil for all but the root
	Foreign  *Node   // takes what no child does where another node leads here, may be nil
	Bare     bool    // a trace shows no result of Exec, as for function and return, and it counts as no command

	hint      func(*Completion)
	words     map[string]*Node
	arguments []*Node
}

func Root() *Node { return &Node{} }

// Word starts a node that matches exactly name.
func Word(name string) *Node { return &Node{Name: name} }

func Arg(name string, t Type) *Node { return &Node{Name: name, Arg: t} }

// Then appends children. A word that exists already is replaced.
func (n *Node) Then(children ...*Node) *Node {
	for _, c := range children {
		if old, ok := n.words[c.Name]; ok && c.Arg == nil {
			n.Children[slices.Index(n.Children, old)] = c
		} else {
			n.Children = append(n.Children, c)
		}
		if c.Arg != nil {
			n.arguments = append(n.arguments, c)
			continue
		}
		if n.words == nil {
			n.words = map[string]*Node{}
		}
		n.words[c.Name] = c
	}
	return n
}

func (n *Node) Do(run Run) *Node { n.Exec = run; return n }

// Free makes a step that does not count as a command.
func (n *Node) Free() *Node { n.Bare = true; return n }

// DoBare is Do for what does not count as a command, and whose result no trace shows.
func (n *Node) DoBare(run Run) *Node { n.Exec, n.Bare = run, true; return n }

// Need hides the node from sources below the level that were not given the permission either.
func (n *Node) Need(level int, permission string) *Node {
	n.Level, n.Permit = level, permission
	return n
}

// To makes n continue with the children of target.
func (n *Node) To(target *Node) *Node { n.Redirect = target; return n }

// Via is To for the sources that step chooses.
func (n *Node) Via(target *Node, step Step) *Node { n.Redirect, n.Step = target, step; return n }

// Hint replaces the suggestions of the argument type. Clients then ask the server.
func (n *Node) Hint(f func(*Completion)) *Node { n.hint = f; return n }

// Hinted reports whether clients have to be told that the server completes the argument.
func (n *Node) Hinted() bool {
	switch n.Arg.(type) {
	case asking, owners:
		return true
	}
	return n.hint != nil
}

// asking is a type that clients know no suggestions for.
type asking struct{ Type }

// Child returns the word name below n, or nil.
func (n *Node) Child(name string) *Node { return n.under(name).words[name] }

// under returns the node that has the children for a word.
func (n *Node) under(word string) *Node {
	if n.Spaced != nil && strings.Contains(word, ":") {
		return n.Spaced
	}
	return n
}

// Visible reports whether s may use the node.
func (n *Node) Visible(s Source) bool {
	return n.Level == Everyone && n.Permit == "" || s.May(n.Level, n.Permit)
}

// target is the node whose children follow n.
func (n *Node) target() *Node {
	if n.Redirect != nil {
		return n.Redirect
	}
	return n
}

// following returns what may come behind n.
func (n *Node) following(r *Reader) []*Node {
	if list := n.target().candidates(r); len(list) > 0 || n.Redirect == nil || n.Redirect.Foreign == nil {
		return list
	}
	return []*Node{n.Redirect.Foreign}
}

// candidates returns the children that may match what comes next: one word, or all arguments.
func (n *Node) candidates(r *Reader) []*Node {
	if len(n.words) > 0 {
		word, _, _ := strings.Cut(r.rest(), " ")
		if c := n.Child(word); c != nil {
			return []*Node{c}
		}
	}
	return n.arguments
}

func (n *Node) usage() string {
	if n.Arg != nil {
		return "<" + n.Name + ">"
	}
	return n.Name
}
