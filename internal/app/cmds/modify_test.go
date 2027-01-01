package cmds

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestModify(t *testing.T) {
	const missing = "commands.data.merge.failed"
	g := gameWith(map[string]string{"data/a/context_int_provider/five.json": "5", "data/a/context_float_provider/half.json": "0.5"})
	c := New(g.env())
	g.join("Alice", 0, 0, 0, 4)
	c.Run(c.ConsoleSource(true), `data merge storage s:s {n:1,l:[1,2],m:[{a:1},{b:2}],s:"héllo😀!",d:1.5f,deep:[["a"],["b"]]}`)
	for _, x := range []struct {
		data, line string
		result     int
		want       string // the data, or the message of a failure
	}{
		{`{}`, `a.b.c set value [I;1,2]`, 1, `{a:{b:{c:[I;1,2]}}}`},
		{`{}`, `a set value 200ub`, 1, `{a:-56b}`},
		{`{}`, `a set value [bool(5),7i]`, 1, `{a:[1b,7]}`},
		{`{a:1}`, `a set value 1`, 0, missing},
		{`{a:1}`, `a.b set value 1`, 0, missing},
		{`{a:[1,2]}`, `a[] set value 5`, 2, `{a:[5,5]}`},
		{`{a:[1,2]}`, `a[] set value 2`, 1, `{a:[2,2]}`},
		{`{a:[1,2]}`, `a[2] set value 5`, 0, missing},
		{`{a:[{x:1},{x:2}]}`, `a[{x:2}].y set value 5`, 1, `{a:[{x:1},{x:2,y:5}]}`},
		{`{}`, `a set from storage s:s l[]`, 1, `{a:2}`},
		{`{}`, `a set from storage s:s x`, 0, `arguments.nbtpath.nothing_found(x)`},
		{`{}`, `a set from block 1 2 3 x`, 0, `commands.data.block.invalid`},
		{`{}`, `a set from entity @s`, 0, `argument.entity.notfound.entity`},
		{`{a:1}`, `{} set value {}`, 0, missing},

		{`{a:{x:1,y:{z:1}}}`, `a merge value {y:{w:2}}`, 1, `{a:{x:1,y:{z:1,w:2}}}`},
		{`{a:{x:1}}`, `a merge value {x:1}`, 0, missing},
		{`{a:{x:1}}`, `{} merge value {b:2}`, 1, `{a:{x:1},b:2}`},
		{`{a:{x:1}}`, `{a:{x:2}} merge value {b:2}`, 0, missing},
		{`{}`, `a.b merge from storage s:s m[]`, 1, `{a:{b:{a:1,b:2}}}`},
		{`{}`, `a merge value {}`, 0, missing},
		{`{a:[{},{x:1}]}`, `a[] merge value {x:1}`, 1, `{a:[{x:1},{x:1}]}`},
		{`{a:{}}`, `a merge from storage s:s l[]`, 0, `commands.data.modify.expected_object(1)`},

		{`{}`, `a append value 1`, 1, `{a:[1]}`},
		{`{}`, `a.b[] append value 1`, 1, `{a:{b:[[1]]}}`},
		{`{a:[1]}`, `a append value "b"`, 1, `{a:[1,"b"]}`},
		{`{a:[1]}`, `a append from storage s:s l[]`, 1, `{a:[1,1,2]}`},
		{`{a:[3]}`, `a prepend from storage s:s l[]`, 1, `{a:[1,2,3]}`},
		{`{a:[3]}`, `a prepend from storage s:s l`, 1, `{a:[[1,2],3]}`},
		{`{a:[3,4]}`, `a insert 1 from storage s:s l[]`, 1, `{a:[3,1,2,4]}`},
		{`{a:[3,4]}`, `a insert 2 value 5`, 1, `{a:[3,4,5]}`},
		{`{a:[3,4]}`, `a insert -1 value 5`, 1, `{a:[3,4,5]}`},
		{`{a:[3,4]}`, `a insert -2 value 5`, 1, `{a:[3,5,4]}`},
		{`{a:[3,4]}`, `a insert -3 value 5`, 1, `{a:[5,3,4]}`},
		{`{a:[3,4]}`, `a insert -4 value 5`, 0, `commands.data.modify.invalid_index(-1)`},
		{`{a:[3,4]}`, `a insert 3 value 5`, 0, `commands.data.modify.invalid_index(3)`},
		{`{a:[[1]]}`, `a[5] append value 1`, 0, missing},
		{`{a:[[I;1,2],[I;]]}`, `a[] insert 1 value "b"`, 0, missing},
		{`{}`, `a insert -1 value 5`, 1, `{a:[5]}`},
		{`{a:[{l:[1,2]},{}]}`, `a[].l append value 0`, 2, `{a:[{l:[1,2,0]},{l:[0]}]}`},
		{`{a:{}}`, `a append value 0`, 0, `commands.data.modify.expected_list({})`},
		{`{a:1}`, `{} append value 0`, 0, `commands.data.modify.expected_list({a:1})`},
		{`{a:[I;1]}`, `a append value 2`, 1, `{a:[I;1,2]}`},
		{`{a:[I;1]}`, `a prepend value 2b`, 1, `{a:[I;2,1]}`},
		{`{a:[I;1]}`, `a append value "2"`, 0, missing},
		{`{a:[B;1b]}`, `a append value -1.5`, 1, `{a:[B;1b,-2b]}`},
		{`{a:[L;1L,2L]}`, `a[0] set value 9`, 1, `{a:[L;9L,2L]}`},
		{`{a:[L;1L,2L]}`, `a[] set value 1`, 2, `{a:[L;1L,1L]}`},
		{`{a:[B;1b,2b]}`, `a[1] set value 2`, 1, `{a:[B;1b,2b]}`},
		{`{a:[I;1,2,3]}`, `a[] set value 2.7d`, 3, `{a:[I;2,2,2]}`},
		{`{a:[[I;1,2],[3,4]]}`, `a[][] set value "x"`, 2, `{a:[[I;],["x","x"]]}`},
		{`{a:[[L;],[B;]]}`, `a[][] set value {}`, 2, `{a:[[L;],[B;]]}`},
		{`{a:[L;1L]}`, `a[0] set value {}`, 0, missing},
		{`{a:[I;]}`, `a[] append value 5`, 0, missing},
		{`{a:[I;]}`, `a[].b set value 5`, 0, `arguments.nbtpath.nothing_found(a[])`},
		{`{a:[I;]}`, `a[{x:5}] set value 5`, 0, missing},
		{`{a:[I;1]}`, `a[{x:5}] append value 5`, 0, missing},
		{`{a:[I;1]}`, `a[{}].b set value 5`, 0, `arguments.nbtpath.nothing_found(a[{}])`},
		{`{a:[I;]}`, `a[] merge value {}`, 0, missing},
		{`{a:[{x:1}]}`, `a[{x:5}] set value 7`, 0, missing},
		{`{a:[{x:1}]}`, `a[{x:5}] merge value {y:7}`, 1, `{a:[{x:1},{x:5,y:7}]}`},
		{`{a:[{x:1}]}`, `a[{x:5}].y set value 7`, 1, `{a:[{x:1},{x:5,y:7}]}`},
		{`{a:[]}`, `a[{x:5}] set value 7`, 1, `{a:[7]}`},
		{`{}`, `a[{x:5}] set value 7`, 1, `{a:[7]}`},
		{`{}`, `a[{x:5}] set value {x:5}`, 1, `{a:[{x:5}]}`},
		{`{a:[{x:1}]}`, `a[{x:5}].x set value 5`, 1, `{a:[{x:1},{x:5}]}`},
		{`{}`, `a{x:5} set value 7`, 0, missing},
		{`{}`, `a{x:5} merge value {y:7}`, 1, `{a:{x:5,y:7}}`},
		{`{a:[B;1b,2b]}`, `a insert 1 value -3b`, 1, `{a:[B;1b,-3b,2b]}`},
		{`{a:[L;1L]}`, `a prepend from storage t:t v[]`, 1, `{a:[L;7L,1L,2L,1L]}`},

		{`{}`, `a set string storage s:s s`, 1, `{a:"héllo😀!"}`},
		{`{}`, `a set string storage s:s s 1 4`, 1, `{a:"éll"}`},
		{`{}`, `a set string storage s:s s 5`, 1, `{a:"😀!"}`},
		{`{}`, `a set string storage s:s s -3 -1`, 1, `{a:"😀"}`},
		{`{}`, `a set string storage s:s s 5 6`, 1, "{a:\"\uFFFD\"}"},
		{`{}`, `a set string storage s:s s 8`, 1, `{a:""}`},
		{`{}`, `a set string storage s:s s 9`, 0, `commands.data.modify.invalid_substring(9, 8)`},
		{`{}`, `a set string storage s:s s -9 2`, 0, `commands.data.modify.invalid_substring(-9, 2)`},
		{`{}`, `a set string storage s:s s 3 2`, 0, `commands.data.modify.invalid_substring(3, 2)`},
		{`{}`, `a set string storage s:s s 0 9`, 0, `commands.data.modify.invalid_substring(0, 9)`},
		{`{}`, `a set string storage s:s s -2147483648 2147483647`, 0, `commands.data.modify.invalid_substring(-2147483648, 2147483647)`},
		{`{}`, `a append string storage s:s deep[][]`, 1, `{a:["a","b"]}`},
		{`{}`, `a append string storage t:t v[]`, 1, `{a:["7L","1","2.0d"]}`},
		{`{}`, `a set string storage s:s d 0 3`, 1, `{a:"1.5"}`},
		{`{}`, `a set string storage s:s l`, 0, `commands.data.modify.expected_value([1,2])`},
		{`{}`, `a set string storage s:none`, 0, `commands.data.modify.expected_value({})`},

		{`{}`, `a set compute default integer {type:"constant",value:5}`, 1, `{a:5}`},
		{`{}`, `a set compute default float {type:"constant",value:5}`, 1, `{a:5f}`},
		{`{}`, `a set compute default integer a:five`, 1, `{a:5}`},
		{`{}`, `a set compute entity Alice float a:half`, 1, `{a:0.5f}`},
		{`{}`, `a append compute block 1 2 3 integer {type:"sum",summands:[1,2,{type:"constant",value:3}]}`, 1, `{a:[6]}`},
		{`{a:1}`, `a set compute default integer {type:"add",inputs:[2147483647,1]}`, 1, `{a:0}`},
		{`{}`, `a set compute default float {type:"div",left:1,right:0}`, 1, `{a:0f}`},
		{`{}`, `a set compute default float {type:"add",inputs:[2147483647,1]}`, 1, `{a:2147483647f}`},
		{`{}`, `a set compute block 100 2 3 integer {type:"constant",value:5}`, 0, `argument.pos.unloaded`},
		{`{}`, `a set compute entity @n[type=cow] integer {type:"constant",value:5}`, 0, `argument.entity.notfound.entity`},
	} {
		delete(c.storages, "a")
		c.Run(c.ConsoleSource(true), "data merge storage t:t {v:[7L,1,2d]}")
		c.Run(c.ConsoleSource(true), "data merge storage a:b "+x.data)
		line := "data modify storage a:b " + x.line
		equal(t, x.data+" result of "+line, g.result(c, line), x.result)
		if x.result == 0 {
			same(t, x.data+" "+line, g.console, x.want)
			x.want = x.data
		}
		equal(t, x.data+" "+line, stored(t, c, "a:b"), nbt.Format(compound(x.want)))
	}
}

// What a line has done before it fails stays in a storage, and so does the way that it has made. Nothing else keeps it.
func TestModifyStopsHalfway(t *testing.T) {
	const missing = "commands.data.merge.failed"
	g := newGame()
	c := New(g.env())
	for _, x := range [][4]string{ // the data, the line, the message and what is left
		{`{a:[[1],5,[2]]}`, `a[] append value 3`, `commands.data.modify.expected_list(5)`, `{a:[[1,3],5,[2]]}`},
		{`{a:[[1,2],[3],[4,5]]}`, `a[] insert 2 value 0`, `commands.data.modify.invalid_index(2)`, `{a:[[1,2,0],[3],[4,5]]}`},
		{`{a:[{l:[1,2]},{},{}]}`, `a[].l insert 2 value 0`, `commands.data.modify.invalid_index(2)`, `{a:[{l:[1,2,0]},{l:[]},{l:[]}]}`},
		{`{a:[{l:[1]},{},{l:5},{}]}`, `a[].l append value 3`, `commands.data.modify.expected_list(5)`, `{a:[{l:[1,3]},{l:[3]},{l:5},{l:[]}]}`},
		{`{a:[{a:1},5,{b:1}]}`, `a[] merge value {x:1}`, `commands.data.modify.expected_object(5)`, `{a:[{a:1,x:1},5,{b:1}]}`},
		{`{a:[[I;1,2],[I;]]}`, `a[] insert 1 value "b"`, missing, `{a:[[I;1,2],[I;]]}`},
		{`{a:[[I;1,2],[I;]]}`, `a[] insert 1 value 3`, `commands.data.modify.invalid_index(1)`, `{a:[[I;1,3,2],[I;]]}`},
		{`{a:[I;1,2]}`, `a[] set value "x"`, missing, `{a:[I;]}`},
		{`{b:1}`, `a merge value {}`, missing, `{b:1,a:{}}`},
		{`{b:1}`, `a.c[] merge value {}`, missing, `{b:1,a:{c:[{}]}}`},
		{`{b:1}`, `a insert 1 value 5`, `commands.data.modify.invalid_index(1)`, `{b:1,a:[]}`},
		{`{b:1}`, `a.b insert -3 value 1`, `commands.data.modify.invalid_index(-2)`, `{b:1,a:{b:[]}}`},
		{`{b:1}`, `a[0] set value 1`, missing, `{b:1,a:[]}`},
		{`{b:1}`, `a[0].x set value 1`, `arguments.nbtpath.nothing_found(a[0])`, `{b:1,a:[]}`},
		{`{b:1}`, `a.b[0] append value 1`, missing, `{b:1,a:{b:[]}}`},
		{`{b:1}`, `a.b[0].c merge value {x:1}`, `arguments.nbtpath.nothing_found(a.b[0])`, `{b:1,a:{b:[]}}`},
		{`{b:1}`, `a merge value 5`, `commands.data.modify.expected_object(5)`, `{b:1}`},
		{`{b:1}`, `b.c set value 1`, missing, `{b:1}`},
		{`{b:1}`, `a{x:9}[] set value 1`, missing, `{b:1,a:{x:9}}`},
		{`{b:1}`, `a{x:9}[][] set value 1`, `arguments.nbtpath.nothing_found(a{x:9}[][])`, `{b:1,a:{x:9}}`},
		{`{a:[{x:1}]}`, `a[{x:9}] insert 0 value 1`, `commands.data.modify.expected_list({x:9})`, `{a:[{x:1},{x:9}]}`},
		{`{b:1}`, `a{x:9} append value 1`, `commands.data.modify.expected_list({x:9})`, `{b:1,a:{x:9}}`},
		{`{}`, `a insert 1 value 5`, `commands.data.modify.invalid_index(1)`, `{}`},
	} {
		delete(c.storages, "a")
		if x[0] != "{}" {
			c.Run(c.ConsoleSource(true), "data merge storage a:b "+x[0])
		}
		line := "data modify storage a:b " + x[1]
		equal(t, x[0]+" result of "+line, g.result(c, line), 0)
		same(t, x[0]+" "+line, g.console, x[2])
		equal(t, x[0]+" "+line, stored(t, c, "a:b"), nbt.Format(compound(x[3])))
	}
}

// Whatever is put into a list or an array is where a much simpler one has it.
func TestInsertLikeModel(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for _, start := range []string{"[]", "[B;]", "[I;]", "[L;]"} {
		c := New(newGame().env())
		c.Run(c.ConsoleSource(true), "data merge storage a:b {l:"+start+"}")
		empty, _ := compound("{l:" + start + "}").Get("l")
		var model []any
		for range 2000 {
			word := []string{"1", "2b", "3L", `"x"`, "{a:1}", "[1,{b:2}]", "[]"}[r.IntN(7)]
			v, _ := compound("{v:" + word + "}").Get("v")
			values, n := []any{v}, len(model)
			if held, ok := command.Held(empty, v); ok {
				values[0] = held
			} else {
				values = nil
			}
			at, line := r.IntN(n+1), ""
			switch how := r.IntN(6); {
			case how == 0:
				at, line = n, "modify storage a:b l append value "+word
			case how == 1:
				at, line = 0, "modify storage a:b l prepend value "+word
			case how == 2:
				line = "modify storage a:b l insert " + strconv.Itoa(at) + " value " + word
			case how == 3:
				line = "modify storage a:b l insert " + strconv.Itoa(at-n-1) + " value " + word
			case how == 4 && n < 20:
				at, values, line = n, slices.Clone(model), "modify storage a:b l append from storage a:b l[]"
			case at < n:
				values, line = nil, "remove storage a:b l["+strconv.Itoa(at)+"]"
				model = slices.Delete(model, at, at+1)
			default:
				continue
			}
			c.Run(c.ConsoleSource(true), "data "+line)
			model = slices.Insert(model, at, values...)
			want, _ := command.WithElements(empty, slices.Clone(model))
			if got := stored(t, c, "a:b"); got != "{l:"+nbt.Format(want)+"}" {
				t.Fatalf("%s: got %s, want %s", line, got, nbt.Format(want))
			}
		}
	}
}

func TestLongTexts(t *testing.T) {
	g := newGame()
	c := New(g.env())
	long := strings.Repeat("x", 1<<16-1)
	g.says(t, c, `data modify storage a:b s set value "`+long+`x"`, tooLarge)
	g.says(t, c, `data merge storage a:b {s:"`+long+`x"}`, tooLarge)
	g.says(t, c, `data modify storage a:b s set value "`+long+`"`, "commands.data.storage.modified(a:b)")
	name := "a:" + long[2:]
	g.says(t, c, "data merge storage "+name+"x {n:1}", tooLarge)
	g.says(t, c, "data merge storage "+name+" {n:1}", "commands.data.storage.modified("+name+")")
	c = g.restart(t, c)
	equal(t, "length after a restart", g.result(c, "data get storage a:b s"), 1<<16-1)
	equal(t, "what has a long name after a restart", g.result(c, "data get storage "+name+" n"), 1)
}

func TestDataAfterRestart(t *testing.T) {
	g := newGame()
	c := New(g.env())
	c.Run(c.ConsoleSource(true), `data merge storage a:b {l:[1,"two",{x:3},[4]],i:[I;1,2],"a key":1.5f}`)
	c.Run(c.ConsoleSource(true), "data modify storage a:b l append value 2b")
	c.Run(c.ConsoleSource(true), "data modify storage a:c/d x set from storage a:b l[]")
	read := func() []string {
		g.console = nil
		c.Run(c.ConsoleSource(false), "data get storage a:b")
		c.Run(c.ConsoleSource(false), "data get storage a:c/d x")
		return g.console
	}
	before := read()
	same(t, "before", before, `commands.data.storage.query(a:b, {"a key": 1.5f, i: [I; 1, 2], l: [1, "two", {x: 3}, [4], 2b]})`, "commands.data.storage.query(a:c/d, 2b)")
	c = g.restart(t, c)
	same(t, "after", read(), before...)
}

// Data that is put into itself again and again ends at a limit, and the file can still be read.
func TestDataThatGrows(t *testing.T) {
	for line, want := range map[string]string{
		"data modify storage a:b x set from storage a:b":        "arguments.nbtpath.too_deep",
		"data modify storage a:b l append from storage a:b l[]": tooLarge,
		"data modify storage a:b l insert 0 from storage a:b":   tooLarge,
	} {
		g := newGame()
		c := New(g.env())
		c.Run(c.ConsoleSource(true), `data merge storage a:b {l:[[1,2],["a"]]}`)
		_, err := repeated(t, c, usualLimit, line)
		fails(t, line, err, want)
		was := stored(t, c, "a:b")
		if c = g.restart(t, c); stored(t, c, "a:b") != was {
			t.Errorf("%s: the file has something else", line)
		}
	}
}

// Data gets as deep as it may be, and no deeper.
func TestDeepData(t *testing.T) {
	c := New(newGame().env())
	for line, levels := range map[string]int{
		"modify storage a:b l set value #": command.Deepest - 1, "modify storage a:b l append value #": command.Deepest - 2, "modify storage a:b l insert 0 value #": command.Deepest - 2,
		"modify storage a:b a.b.c merge value {x:#}": command.Deepest - 4, "merge storage a:b {x:#}": command.Deepest - 1,
	} {
		for more, want := range []bool{true, false} {
			c.storages = storages{}
			value := strings.Repeat("[", levels+more) + strings.Repeat("]", levels+more)
			_, ok := c.Run(c.ConsoleSource(true), "data "+strings.Replace(line, "#", value, 1))
			equal(t, line+" with "+strconv.Itoa(levels+more)+" lists", ok, want)
			if d, err := c.storageHolder("a:b").read(); err != nil || ok && command.Depth(d) != command.Deepest {
				t.Errorf("%s: %d levels, %v", line, command.Depth(d), err)
			}
		}
	}
}

// Adding to a long list and taking from it takes no copy of it.
func TestLongLists(t *testing.T) {
	c := New(newGame().env())
	for _, x := range []struct {
		times int
		line  string
	}{
		{usualLimit, "modify storage a:b l append value 1"}, {usualLimit / 4, "modify storage a:b l append value {a:1}"}, {usualLimit / 4, "modify storage a:b l append value 1"},
		{usualLimit / 4, "remove storage a:b l[0]"}, {usualLimit / 4, "remove storage a:b l[-1]"},
	} {
		if size := allocated(func() {
			if n, err := repeated(t, c, x.times, "data "+x.line); n != x.times {
				t.Errorf("%s worked %d times: %v", x.line, n, err)
			}
		}); size > 1<<27 {
			t.Errorf("%s takes %d bytes", x.line, size)
		}
	}
}

// What takes time and stores nothing ends, too.
func TestWorkOfData(t *testing.T) {
	c := New(newGame().env())
	c.Run(c.ConsoleSource(true), `data merge storage a:b {s:"`+strings.Repeat("x", 1<<16-1)+`",i:[I;1],c:{l:[]}}`)
	repeated(t, c, usualLimit, "data modify storage a:b c.l append value {x:1}")
	repeated(t, c, usualLimit, "data modify storage a:b i append value 1")
	for _, line := range []string{
		"get storage a:b c.l[{x:2}]", "get storage a:b c.l[].x", "remove storage a:b c.l[{x:2}]", "modify storage a:b c.l[{x:2}].x set value 1", "modify storage a:b x append from storage a:b c.l[{x:2}]",
		"modify storage a:b c.l prepend value 1", "modify storage a:b i insert 5 value 1", "modify storage a:b c merge value {x:1}", "modify storage a:b x set string storage a:b s 0 1",
		`modify storage a:b x set compute default integer {type:"sum",summands:[` + strings.Repeat(`{type:"binomial",n:4096,p:0.5},`, 1000) + "]}",
	} {
		n := 0
		var err error
		func() {
			src := c.ConsoleSource(true)
			src.mute, src.frame = true, &frame{}
			defer c.begin(src)()
			c.effort = 1 << 13
			parsed, failure := command.Parse(c.root, "data "+line, src)
			if failure != nil {
				t.Fatal(failure)
			}
			for ; n < 1000 && err != errVoid; n++ {
				_, err = c.perform(parsed.Stages(), src, alone)
			}
		}()
		if err != errVoid {
			t.Errorf("%.50s ran %d times: %v", line, n, err)
		}
	}
}

// Whoever saves the storages reads them while commands go on.
func TestSaveWhileCommandsRun(t *testing.T) {
	c := New(newGame().env())
	c.Run(c.ConsoleSource(true), "data merge storage a:b {l:[1,2],c:{n:-1},i:[I;1]}")
	for i := range 20 {
		files, done := c.Storages(), make(chan []byte)
		before := nbt.Encode(nil, "", files["a:command_storage"])
		go func() { done <- nbt.Encode(nil, "", files["a:command_storage"]) }()
		for _, line := range []string{"modify storage a:b l append value 3", "remove storage a:b l[0]", "modify storage a:b c.n set value " + strconv.Itoa(i), "modify storage a:b i[0] set value " + strconv.Itoa(i+2), "modify storage a:b l[0] set value 9"} {
			if _, ok := c.Run(c.ConsoleSource(true), "data "+line); !ok {
				t.Error("failed:", line)
			}
		}
		if !slices.Equal(<-done, before) {
			t.Fatal("the file changed while it was written")
		}
	}
}
