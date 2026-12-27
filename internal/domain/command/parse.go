package command

import (
	"fmt"
	"slices"
)

type step struct {
	node       *Node
	start, end int
}

type argument struct {
	name  string
	value any
}

// Context is what a line was understood to mean.
type Context struct {
	Source Source
	Line   string
	path   []step
	args   []argument
}

// Value returns the argument name. It is only called for arguments on the way to the node that runs.
func Value[T any](c *Context, name string) T {
	if v, ok := Optional[T](c, name); ok {
		return v
	}
	panic(fmt.Sprintf("command %q has no argument %s", c.Line, name))
}

// Optional returns the argument name if the line has it.
func Optional[T any](c *Context, name string) (T, bool) {
	for i := range c.args {
		if c.args[i].name == name {
			v, ok := c.args[i].value.(T)
			return v, ok
		}
	}
	var zero T
	return zero, false
}

// Has reports whether the line contains a fixed word of the command.
func (c *Context) Has(word string) bool {
	return slices.ContainsFunc(c.path, func(s step) bool { return s.node.Arg == nil && s.node.Name == word })
}

func (c *Context) last() *Node {
	if len(c.path) == 0 {
		return nil
	}
	return c.path[len(c.path)-1].node
}

// result is one way to read a line. end is where reading stopped; failures say why, if there was a reason.
type result struct {
	path     []step
	args     []argument
	end      int
	failures []*Error
}

// better prefers a reading that used the whole line, then one without failures.
func (a *result) better(b *result, size int) bool {
	if (a.end == size) != (b.end == size) {
		return a.end == size
	}
	return len(a.failures) == 0 && len(b.failures) > 0
}

// walk reads the line from r.pos on, below n. path and args are shared by all branches and copied when they grow.
func walk(n *Node, r Reader, src Source, path []step, args []argument) result {
	var (
		best     result
		found    bool
		failures []*Error
	)
	for _, child := range n.target().candidates(&r) {
		if !child.Visible(src) {
			continue
		}
		at := r
		value, failure := child.read(&at, src)
		if failure != nil {
			failures = append(failures, failure)
			continue
		}
		p, a := append(path[:len(path):len(path)], step{child, r.pos, at.pos}), args
		if child.Arg != nil {
			a = append(args[:len(args):len(args)], argument{child.Name, value})
		}
		got := result{path: p, args: a, end: at.pos}
		if ahead := len(at.rest()); ahead > 1 || ahead > 0 && child.Redirect != nil {
			at.pos++
			got = walk(child, at, src, p, a)
		}
		if !found || got.better(&best, len(r.line)) {
			best, found = got, true
		}
	}
	if found {
		return best
	}
	return result{path: path, args: args, end: r.pos, failures: failures}
}

// read matches one node, which must be followed by a space or the end of the line.
func (n *Node) read(r *Reader, src Source) (any, *Error) {
	var value any
	if n.Arg == nil {
		r.pos += len(n.Name) // candidates compared it already
	} else {
		v, failure := n.Arg.parse(r, src)
		if failure != nil {
			return nil, failure
		}
		value = v
	}
	if r.more() && r.peek() != ' ' {
		return nil, r.fail("command.expected.separator")
	}
	return value, nil
}

// Parse reads a line without its leading slash.
func Parse(root *Node, line string, src Source) (*Context, error) {
	got := walk(root, Reader{line: line}, src, nil, nil)
	if got.end < len(line) {
		at := Reader{line: line, pos: got.end}
		switch {
		case len(got.failures) == 1:
			return nil, got.failures[0]
		case len(got.path) == 0:
			return nil, at.fail("command.unknown.command")
		}
		return nil, at.fail("command.unknown.argument")
	}
	c := &Context{Source: src, Line: line, path: got.path, args: got.args}
	if n := c.last(); n == nil || n.Exec == nil {
		return nil, (&Reader{line: line, pos: got.end}).fail("command.unknown.command")
	}
	return c, nil
}

// Execute runs the command the line stands for.
func (c *Context) Execute() (int, error) { return c.last().Exec(c) }
