package cmds

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	longestFuncLine = 2_000_000 // bytes
	mostDecimals    = 15
	mostInstances   = 8       // of one function that are kept
	largestInstance = 1 << 16 // bytes that were read for it, what is larger is not kept
	macroCost       = 16      // work to read one line again
	argsPerWork     = 16      // places for arguments in it
	readPerWork     = 16      // bytes of it, and of files it names, such as predicates
	linesPerWork    = 16      // of the whole function, which are copied
	macroMemory     = 64      // bytes a line takes besides its text
	bytesPerWork    = 64
)

// macro is a line with arguments in it.
type macro struct {
	texts []string // one in front of each argument, and one behind the last
	args  []int    // places in the names of the function
}

// instance is what a function became with certain arguments.
type instance struct {
	values []string
	lines  []funcLine
}

// readMacro takes a line apart. place returns where the function has the name of an argument.
func readMacro(line string, place func(name string) int) (*macro, error) {
	m := &macro{}
	for {
		before, rest, found := strings.Cut(line, "$(")
		if !found {
			break
		}
		name, after, closed := strings.Cut(rest, ")")
		if !closed || name == "" || strings.ContainsFunc(name, func(r rune) bool { return r != '_' && !isLetterOrDigit(r) }) {
			return nil, errors.New("a $( needs a name of letters, digits and _ behind it, and a )")
		}
		m.texts, m.args = append(m.texts, before), append(m.args, place(name))
		line = after
	}
	if len(m.args) == 0 {
		return nil, errors.New("a line that starts with $ needs an argument such as $(name)")
	}
	m.texts = append(m.texts, line)
	return m, nil
}

func isLetterOrDigit(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// size is how long the line is with values in it.
func (m *macro) size(values []string) int {
	n := 0
	for _, s := range m.texts {
		n += len(s)
	}
	for _, i := range m.args {
		n += len(values[i])
	}
	return n
}

func (m *macro) fill(values []string) string {
	var b strings.Builder
	b.Grow(m.size(values))
	for n, i := range m.args {
		b.WriteString(m.texts[n])
		b.WriteString(values[i])
	}
	b.WriteString(m.texts[len(m.args)])
	return b.String()
}

// prepare returns the lines of f with arguments in them, all of which have to be commands then.
func (c *Commands) prepare(f *function, args *nbt.Compound) ([]funcLine, error) {
	if len(f.names) == 0 {
		return f.lines, nil
	}
	refuse := func(why text.Text) ([]funcLine, error) {
		return nil, command.Fail("commands.function.instantiationFailure", f.name, why)
	}
	if args == nil {
		return refuse(command.Translate("commands.function.error.missing_arguments", f.name))
	}
	values := make([]string, len(f.names))
	for i, name := range f.names {
		v, ok := args.Get(name)
		if !ok {
			return refuse(command.Translate("commands.function.error.missing_argument", f.name, name))
		}
		values[i] = macroText(v)
		if !c.work(1 + len(values[i])/bytesPerWork) {
			return nil, errVoid
		}
	}
	if i := slices.IndexFunc(f.made, func(m instance) bool { return slices.Equal(m.values, values) }); i >= 0 {
		m := f.made[i]
		f.made = append(slices.Delete(f.made, i, i+1), m)
		return m.lines, nil
	}
	if !c.work(len(f.lines) / linesPerWork) {
		return nil, errVoid
	}
	lines, total := slices.Clone(f.lines), 0
	for i := range lines {
		l := &lines[i]
		if l.macro == nil {
			continue
		}
		if !c.work(macroCost + len(l.macro.args)/argsPerWork) {
			return nil, errVoid
		}
		size := l.macro.size(values)
		if size > longestFuncLine || c.room(size+macroMemory) != nil {
			return refuse(text.Plain("its lines are too long with these arguments"))
		}
		if !c.work(size / readPerWork) {
			return nil, errVoid
		}
		filled, before := l.macro.fill(values), c.bytesRead()
		stages, err := c.readStages(filled)
		read := c.bytesRead() - before
		if !c.work(read / readPerWork) {
			return nil, errVoid
		}
		if l.stages = stages; err != nil {
			return refuse(command.Translate("commands.function.error.parse", f.name, filled, c.spelled(err)))
		}
		total += size + read
	}
	if total <= largestInstance {
		if len(f.made) == mostInstances {
			f.made = slices.Delete(f.made, 0, 1)
		}
		f.made = append(f.made, instance{values, lines})
	}
	return lines, nil
}

// bytesRead counts the files that lines have named so far.
func (c *Commands) bytesRead() int {
	if c.env.Loot == nil {
		return 0
	}
	return c.env.Loot.BytesRead()
}

// macroText is how a value looks inside of a line.
func macroText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float32:
		return decimal(float64(v))
	case float64:
		return decimal(v)
	}
	if n, ok := nbt.AsInt64(v); ok {
		return strconv.FormatInt(n, 10)
	}
	return nbt.Sorted(withoutWrappers(v))
}

// decimal writes no 0 in front of the point, as the game does here.
func decimal(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if _, decimals, _ := strings.Cut(s, "."); len(decimals) > mostDecimals {
		s = strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', mostDecimals, 64), "0"), ".")
	}
	digits, minus := strings.CutPrefix(s, "-")
	if digits == "0" {
		return digits
	}
	if digits = strings.TrimPrefix(digits, "0"); minus {
		return "-" + digits
	}
	return digits
}

// withoutWrappers copies a value without the compounds that lists have around values of several kinds.
func withoutWrappers(v any) any {
	switch v := v.(type) {
	case *nbt.List:
		items, _ := command.Elements(v)
		for i, x := range items {
			items[i] = withoutWrappers(x)
		}
		return &nbt.List{Kind: v.Kind, Items: items}
	case *nbt.Compound:
		c := nbt.NewCompound()
		for k, x := range v.All() {
			c.Put(k, withoutWrappers(x))
		}
		return c
	}
	return v
}
