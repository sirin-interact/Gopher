package command

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Suggestion replaces the end of the line from the common start on.
type Suggestion struct {
	Text string
	Tip  *text.Text
	at   int
}

// Completion collects suggestions for the end of a line.
type Completion struct {
	Source  Source
	Line    string
	Players []string // names of the players the source can see
	parsed  Context
	start   int
	found   []Suggestion
}

// Parsed returns an argument in front of the cursor, of the same part of the line.
func Parsed[T any](c *Completion, name string) (T, bool) { return Optional[T](&c.parsed, name) }

// Input is the part of the argument that was typed already.
func (c *Completion) Input() string { return c.Line[c.start:] }

func (c *Completion) add(at int, s string, tip *text.Text) {
	if s != c.Line[at:] {
		c.found = append(c.found, Suggestion{s, tip, at})
	}
}

// Words suggests every word that fits the input.
func (c *Completion) Words(words ...string) { c.words(c.start, words...) }

func (c *Completion) words(at int, words ...string) {
	input := strings.ToLower(c.Line[at:])
	for _, w := range words {
		if fits(input, strings.ToLower(w)) {
			c.add(at, w, nil)
		}
	}
}

// Keys suggests the entries whose namespace or path fits the input.
func (c *Completion) Keys(keys []key.Key) { c.keys(c.start, "", keys, nil) }

// keys puts prefix in front of every key. The input has to start with it, as far as it goes.
func (c *Completion) keys(at int, prefix string, keys []key.Key, tip func(key.Key) *text.Text) {
	input, ok := strings.CutPrefix(strings.ToLower(c.Line[at:]), prefix)
	if !ok {
		if !strings.HasPrefix(prefix, input) {
			return
		}
		input = ""
	}
	for _, k := range keys {
		if fitsKey(input, k) {
			var t *text.Text
			if tip != nil {
				t = tip(k)
			}
			c.add(at, prefix+string(k), t)
		}
	}
}

func fitsKey(input string, k key.Key) bool {
	if strings.Contains(input, ":") {
		return fits(input, string(k))
	}
	space, path, _ := strings.Cut(string(k), ":")
	return fits(input, space) || fits(input, path)
}

// fits reports whether s, or a part of it after one of the separators, starts with input.
func fits(input, s string) bool {
	for {
		if strings.HasPrefix(s, input) {
			return true
		}
		i := strings.IndexAny(s, "._/")
		if i < 0 {
			return false
		}
		s = s[i+1:]
	}
}

// Suggest completes the end of line. The suggestions replace line[start:].
func Suggest(root *Node, line string, src Source, players []string) (start int, list []Suggestion) {
	got := walk(root, Reader{line: line}, src, nil, nil)
	parts := (&Context{path: got.path, args: got.args}).Stages()
	c := Completion{Source: src, Line: line, Players: players, parsed: parts[len(parts)-1]}
	parent := root
	for _, s := range got.path {
		if s.end >= len(line) {
			break
		}
		parent, c.start = s.node.target(), s.end+1
	}
	for _, child := range parent.under(c.Input()).Children {
		switch {
		case !child.Visible(src):
		case child.Arg == nil:
			if strings.HasPrefix(strings.ToLower(child.Name), strings.ToLower(c.Input())) {
				c.add(c.start, child.Name, nil)
			}
		case child.hint != nil:
			child.hint(&c)
		default:
			child.Arg.suggest(&c)
		}
	}
	return c.merge()
}

// merge gives all suggestions the same start, sorts them and drops doubles.
func (c *Completion) merge() (int, []Suggestion) {
	if len(c.found) == 0 {
		return len(c.Line), nil
	}
	start := len(c.Line)
	for _, s := range c.found {
		start = min(start, s.at)
	}
	for i := range c.found {
		s := &c.found[i]
		s.Text, s.at = c.Line[start:s.at]+s.Text, start
	}
	slices.SortStableFunc(c.found, func(a, b Suggestion) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Text), strings.ToLower(b.Text)), strings.Compare(a.Text, b.Text))
	})
	return start, slices.CompactFunc(c.found, func(a, b Suggestion) bool { return a.Text == b.Text })
}
