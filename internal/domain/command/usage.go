package command

import (
	"strings"
)

// Usage describes what can follow n, one line per child the source may use.
func Usage(n *Node, src Source) []string {
	var lines []string
	n = n.target()
	for _, child := range n.Children {
		if u := child.describe(src, n.Exec != nil, false); u != "" {
			lines = append(lines, u)
		}
	}
	return lines
}

// UsageOf explains the last part of a line that could be read, repeating what was typed.
func UsageOf(root *Node, line string, src Source) ([]string, error) {
	got := walk(root, Reader{line: line}, src, nil, nil)
	if len(got.path) == 0 {
		return nil, Fail("commands.help.failed")
	}
	lines := Usage(got.path[len(got.path)-1].node, src)
	for i := range lines {
		lines[i] = line + " " + lines[i]
	}
	return lines, nil
}

func (n *Node) describe(src Source, optional, short bool) string {
	if !n.Visible(src) {
		return ""
	}
	self := n.usage()
	if optional {
		self = "[" + self + "]"
	}
	if short {
		return self
	}
	if n.Redirect != nil && n.Redirect.usage() == "" {
		return self + " ..."
	}
	if n.Redirect != nil {
		return self + " -> " + n.Redirect.usage()
	}
	var visible []*Node
	for _, child := range n.Children {
		if child.Visible(src) {
			visible = append(visible, child)
		}
	}
	more := n.Exec != nil
	switch len(visible) {
	case 0:
		return self
	case 1:
		return self + " " + visible[0].describe(src, more, more)
	}
	names := make([]string, len(visible))
	for i, child := range visible {
		names[i] = child.usage()
	}
	if more {
		return self + " [" + strings.Join(names, "|") + "]"
	}
	return self + " (" + strings.Join(names, "|") + ")"
}
