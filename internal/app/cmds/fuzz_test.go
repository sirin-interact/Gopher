package cmds

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Every argument is replaced where a much simpler reader finds it, and a line with other names in it is no macro.
func FuzzMacro(f *testing.F) {
	for _, line := range []string{"say $(a)", "$(a)$(b)$(a)", "say $ $$(a_B9) $) (", "data get storage $(a) $(b)[0]", "say $()", "say $(a", "$(a b)", "say $(한)", "$($(a))"} {
		f.Add(line, `"x y"`)
		f.Add(line, "[1,{b:2.5f}]")
	}
	f.Fuzz(func(t *testing.T, line, value string) {
		var names []string
		m, err := readMacro(line, func(name string) int {
			if i := slices.Index(names, name); i >= 0 {
				return i
			}
			names = append(names, name)
			return len(names) - 1
		})
		v, failure := nbt.Parse(value)
		if err != nil || failure != nil {
			return
		}
		text := macroText(v)
		values, want := make([]string, len(names)), ""
		for i := range values {
			values[i] = text + names[i]
		}
		for i, part := range strings.Split(line, "$(") {
			if name, rest, _ := strings.Cut(part, ")"); i == 0 {
				want = part
			} else if want += text + name + rest; !slices.Contains(names, name) {
				t.Fatalf("%q: %q is not among the names %q", line, name, names)
			}
		}
		equal(t, line, m.fill(values), want)
		equal(t, "size of "+line, m.size(values), len(want))
	})
}
