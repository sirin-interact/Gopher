package cmds

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
)

// Tree returns the commands src may use, in the form clients get them.
// spaced adds every command a second time with its namespace.
func (c *Commands) Tree(src command.Source, spaced bool) *out.Commands {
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
	return &out.Commands{Nodes: x.nodes}
}

// Whole returns the tree with every command, also with its namespace. It is the same one every time, so nobody may change it.
func (c *Commands) Whole() *out.Commands {
	if c.whole == nil {
		c.whole = c.Tree(everything{}, true)
	}
	return c.whole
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
	src   command.Source
	ask   bool              // about dimensions
	nodes []out.CommandNode // breadth first
	queue []*command.Node   // the node behind nodes[i+1]
	index map[*command.Node]int32
}

func (x *exporter) addChildren(parent int32, n *command.Node) {
	for _, child := range n.Children {
		if !child.Visible(x.src) {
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
