package cmds

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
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

// FuzzSavedFiles starts with files that somebody has edited, runs a few commands that need them and starts again with what was saved.
func FuzzSavedFiles(f *testing.F) {
	names := []key.Key{barsFile, scheduleFile, stopwatchFile, sequencesFile, "a:command_storage"}
	for i, text := range []string{
		`{"a:b":{Name:{text:"boss"},Max:0,Value:-5,Color:"red",Overlay:"notched_6",Players:[[I;1,2,3,4],[I;5]],Visible:0b},c:{},d:5}`,
		`{events:[{id:"a:b",trigger_time:-5L,callback:{type:"function",id:"a:b"}},{callback:{type:"minecraft:function_tag",id:"c:d"}},{callback:{type:"e:f"},more:1}]}`,
		`{stopwatches:{"a:b":-9223372036854775808L,"c:d":9223372036854775807L,"e:f":"g"}}`,
		`{salt:5,include_world_seed:0b,sequences:{"a:b":{source:[L;0,0]},"c:d":{source:[L;1]},"e:f":3}}`,
		`{contents:{b:{m:[[1,2],[3]]},"c/d":5}}`,
	} {
		f.Add(uint8(i), text)
	}
	lines := []string{
		"bossbar list", "bossbar get a:b value", "bossbar set a:b value 5", "bossbar add n:e \"x\"", "schedule clear a:b", "stopwatch query a:b", "stopwatch create n:e", "random value 1..5 a:b", "random reset a:b",
		"data get storage a:b m[0]", "data modify storage a:b n set value 1", "time add 5",
	}
	f.Fuzz(func(t *testing.T, which uint8, text string) {
		v, _ := nbt.Parse(text)
		file, ok := v.(*nbt.Compound)
		if !ok {
			return
		}
		g := newGame()
		g.disk = map[key.Key]any{names[int(which)%len(names)]: file}
		c := New(g.env())
		for range 2 {
			for _, line := range lines {
				c.Run(c.ConsoleSource(true), line)
			}
			for name, file := range c.Files() {
				_, back, err := nbt.Decode(nbt.Encode(nil, "", file))
				if err != nil {
					t.Fatalf("%s is no file: %v", name, err)
				}
				g.disk[name] = back
			}
			c = g.restart(t, c)
		}
	})
}
