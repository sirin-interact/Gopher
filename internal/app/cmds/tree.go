package cmds

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
)

// Keep a few common views, never a source or one tree per player.
type treeCache struct {
	whole  *out.Commands
	recent [8]treeView
}

type treeView struct {
	tree   *out.Commands
	spaced bool
	checks []treeCheck
}

type treeCheck struct {
	level   int
	name    string
	allowed bool
}

// The same answers take the exporter through the same nodes, including
// restrictions below the root. A player's operator level alone is not enough.
func (v *treeView) matches(src command.Source) bool {
	for _, check := range v.checks {
		if src.May(check.level, check.name) != check.allowed {
			return false
		}
	}
	return true
}

// Tree returns the commands src may use, in the form clients get them.
// The result is shared and must not be changed. spaced includes namespaces.
func (c *Commands) Tree(src command.Source, spaced bool) *out.Commands {
	views := c.trees.recent[:]
	for i := range views {
		v := &views[i]
		if v.tree != nil && v.spaced == spaced && v.matches(src) {
			return v.tree
		}
	}
	x := exporter{src: src, ask: c.env.AskDimensions, index: map[*command.Node]int32{c.root: 0}}
	x.nodes = append(x.nodes, out.CommandNode{Redirect: -1})
	x.addChildren(0, c.root)
	if spaced {
		x.addChildren(0, c.spaced)
	}
	for i := 1; i < len(x.nodes); i++ {
		n := x.queue[i-1]
		x.addChildren(int32(i), n)
		if n.Redirect == nil {
			continue
		}
		// An alias may have taken the place of the target, then its children are copied.
		if target, ok := x.index[n.Redirect]; ok {
			x.nodes[i].Redirect = target
		} else {
			x.index[n.Redirect] = int32(i)
			x.addChildren(int32(i), n.Redirect)
		}
	}
	tree := &out.Commands{Nodes: x.nodes}
	copy(views[1:], views)
	views[0] = treeView{tree: tree, spaced: spaced, checks: x.checks}
	return tree
}

// Whole returns the tree with every command, also with its namespace. It is the same one every time, so nobody may change it.
func (c *Commands) Whole() *out.Commands {
	if c.trees.whole == nil {
		c.trees.whole = c.Tree(everything{}, true)
	}
	return c.trees.whole
}

// everything is a source that may use all commands.
type everything struct{ command.Source }

func (everything) May(int, string) bool { return true }

// Names lists the commands src may use, with their namespace.
func (c *Commands) Names(src command.Source) []string {
	var names []string
	for _, n := range c.spaced.Children {
		if n.Visible(src) {
			names = append(names, n.Name)
		}
	}
	return names
}

type exporter struct {
	src    command.Source
	checks []treeCheck
	ask    bool              // about dimensions
	nodes  []out.CommandNode // breadth first
	queue  []*command.Node   // the node behind nodes[i+1]
	index  map[*command.Node]int32
}

// May records only the questions Visible actually asks, in traversal order.
func (x *exporter) May(level int, name string) bool {
	allowed := x.src.May(level, name)
	x.checks = append(x.checks, treeCheck{level, name, allowed})
	return allowed
}

func (x *exporter) addChildren(parent int32, n *command.Node) {
	for _, child := range n.Children {
		if !child.Visible(x) {
			continue
		}
		if i, ok := x.index[child]; ok { // a command and its name with a namespace have the same children
			x.nodes[parent].Children = append(x.nodes[parent].Children, i)
			continue
		}
		i := int32(len(x.nodes))
		x.nodes[parent].Children = append(x.nodes[parent].Children, i)
		node := export(child)
		node.AskServer = node.AskServer || x.ask && node.Parser.Type == "minecraft:dimension"
		x.nodes = append(x.nodes, node)
		x.queue = append(x.queue, child)
		x.index[child] = i
	}
}

func export(n *command.Node) out.CommandNode {
	node := out.CommandNode{
		Kind: 1, Name: n.Name, Executable: n.Exec != nil, Redirect: -1,
		Restricted: n.Level > command.Everyone, AskServer: n.Hinted(),
	}
	if n.Arg != nil {
		s := n.Arg.Spec()
		node.Kind = 2
		node.Parser = out.Parser{Type: s.Type, Min: s.Min, Max: s.Max, Flags: s.Flags, Registry: s.Registry}
	}
	return node
}
