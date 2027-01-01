package command

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func path(t testing.TB, s string) *Path {
	t.Helper()
	r := &Reader{line: s}
	v, failure := readPath(r)
	if failure != nil || r.more() {
		t.Fatalf("%s is no path", s)
	}
	return v.(*Path)
}

func free(int) error { return nil }

func TestPath(t *testing.T) {
	for _, x := range []struct {
		data, path, value string
		found, changed    int
		after, removed    string
	}{
		{`{}`, `a.b[0]`, `1`, 0, 0, `{a:{b:[]}}`, `{a:{b:[]}}`},
		{`{c:1}`, `a[{x:1}].y[0].z`, `1`, 0, 0, `{c:1,a:[{x:1,y:[]}]}`, `{c:1,a:[{x:1,y:[]}]}`},
		{`{c:1}`, `c.b[0]`, `1`, 0, 0, `{c:1}`, `{c:1}`},
		{`{}`, `a.b[]`, `1`, 0, 1, `{a:{b:[1]}}`, `{a:{b:[]}}`},
		{`{}`, `a[{x:1}].y`, `2`, 0, 1, `{a:[{x:1,y:2}]}`, `{a:[{x:1}]}`},
		{`{a:[{x:1},{x:2}]}`, `a[{x:1}].y`, `2`, 0, 1, `{a:[{x:1,y:2},{x:2}]}`, `{a:[{x:1},{x:2}]}`},
		{`{a:[1,"b",{c:1}]}`, `a[0]`, `"z"`, 1, 1, `{a:[{"":"z"},{"":"b"},{c:1}]}`, `{a:[{"":"b"},{c:1}]}`},
		{`{a:[1,"b",{c:1}]}`, `a[-1].c`, `5`, 1, 1, `{a:[{"":1},{"":"b"},{c:5}]}`, `{a:[{"":1},{"":"b"},{}]}`},
		{`{a:[1,2]}`, `a[1]`, `"z"`, 1, 1, `{a:[{"":1},{"":"z"}]}`, `{a:[1]}`},
		{`{a:[1,2]}`, `a[-3]`, `3`, 0, 0, `{a:[1,2]}`, `{a:[1,2]}`},
		{`{a:[I;1,2]}`, `a[1]`, `"z"`, 1, 0, `{a:[I;1,2]}`, `{a:[I;1]}`},
		{`{a:[I;1,2]}`, `a[]`, `"z"`, 2, 0, `{a:[I;]}`, `{a:[I;]}`},
		{`{a:[I;1]}`, `a[{x:1}]`, `3`, 0, 0, `{a:[I;1]}`, `{a:[I;1]}`},
		{`{a:[I;1,2]}`, `a[-1]`, `7`, 1, 1, `{a:[I;1,7]}`, `{a:[I;1]}`},
		{`{a:{b:1}}`, `a{b:1}.c`, `7`, 0, 1, `{a:{b:1,c:7}}`, `{a:{b:1}}`},
		{`{a:{b:1}}`, `a{b:2}.c`, `7`, 0, 0, `{a:{b:1}}`, `{a:{b:1}}`},
		{`{b:1}`, `{b:2}.c`, `7`, 0, 0, `{b:1}`, `{b:1}`},
		{`{b:1}`, `"q r"."x.y"`, `1`, 0, 1, `{b:1,"q r":{x.y:1}}`, `{b:1,"q r":{}}`},
		{`{a:[{b:1},{b:2}]}`, `a[1]`, `{}`, 1, 1, `{a:[{b:1},{}]}`, `{a:[{b:1}]}`},
		{`{a:[{b:1},2]}`, `a[1]`, `3`, 1, 1, `{a:[{b:1},{"":3}]}`, `{a:[{b:1}]}`},
		{`{a:[1]}`, `a[0]`, `2`, 1, 1, `{a:[2]}`, `{a:[]}`},
		{`{a:[B;1b,2b]}`, `a[0]`, `3b`, 1, 1, `{a:[B;3b,2b]}`, `{a:[B;2b]}`},
		{`{a:[L;1L]}`, `a[0]`, `2L`, 1, 1, `{a:[L;2L]}`, `{a:[L;]}`},
		{`{a:5}`, `a`, `5`, 1, 0, `{a:5}`, `{}`},
		{`{a:[I;1,2]}`, `a[1]`, `2b`, 1, 1, `{a:[I;1,2]}`, `{a:[I;1]}`},
		{`{a:[B;1b,2b]}`, `a[]`, `257`, 2, 2, `{a:[B;1b,1b]}`, `{a:[B;]}`},
		{`{a:[L;1L,2L]}`, `a[0]`, `-1.5f`, 1, 1, `{a:[L;-2L,2L]}`, `{a:[L;2L]}`},
		{`{a:[L;]}`, `a[]`, `3s`, 0, 1, `{a:[L;3L]}`, `{a:[L;]}`},
	} {
		d, p := tag(t, x.data).(*nbt.Compound), path(t, x.path)
		equal(t, x.data+" finds "+x.path, len(p.Find(d)), x.found)
		n, _, err := p.Change(d, free, func(any) (any, error) { return tag(t, x.value), nil })
		if err != nil && x.changed > 0 {
			t.Error(err)
		}
		equal(t, x.data+" changes "+x.path, n, x.changed)
		equal(t, x.data+" with "+x.path, nbt.Format(d), nbt.Format(tag(t, x.after)))
		p.Remove(d)
		equal(t, x.data+" without "+x.path, nbt.Format(d), nbt.Format(tag(t, x.removed)))
	}
}

func randomTag(r *rand.Rand, deep int) any {
	switch n := r.IntN(8); {
	case deep == 0 || n < 3:
		return []any{int32(r.IntN(3)), "s", int8(1)}[r.IntN(3)]
	case n == 3:
		return []int32{1, 2}
	case n == 4:
		return []byte{1}
	case n < 7:
		c := nbt.NewCompound()
		for range r.IntN(3) {
			c.Put(string(rune('a'+r.IntN(3))), randomTag(r, deep-1))
		}
		return c
	}
	items := make([]any, r.IntN(4))
	for i := range items {
		items[i] = randomTag(r, deep-1)
	}
	l, _ := WithElements(&nbt.List{}, items)
	return l
}

func randomPath(r *rand.Rand) string {
	var b strings.Builder
	b.WriteString(string(rune('a' + r.IntN(2))))
	for range r.IntN(4) {
		b.WriteString([]string{"[]", "[0]", "[-1]", "[1]", "[{a:1}]", ".a", ".b", ".c", ".a{b:1}"}[r.IntN(9)])
	}
	return b.String()
}

// within reports whether a condition asks for a value somewhere.
func within(condition, v any) bool {
	switch c := nbt.Unwrap(condition).(type) {
	case *nbt.Compound:
		for _, x := range c.All() {
			if within(x, v) {
				return true
			}
		}
	case *nbt.List:
		if slices.ContainsFunc(c.Items, func(x any) bool { return within(x, v) }) {
			return true
		}
	}
	return nbt.Equal(condition, v)
}

// grown reports whether now is what was there, and what a path makes on its way. Without a path nothing may be new. An array may have
// lost elements, in whose place it could not hold the value.
func grown(p *Path, was, now any) bool {
	was, now = nbt.Unwrap(was), nbt.Unwrap(now)
	if p == nil && was == nil {
		return false
	}
	switch now := now.(type) {
	case *nbt.Compound:
		before, _ := was.(*nbt.Compound)
		if was == nil {
			before = nbt.NewCompound()
		}
		for name, v := range now.All() {
			if old, _ := before.Get(name); !grown(p, old, v) {
				return false
			}
		}
		for name := range before.All() {
			if !now.Has(name) {
				return false
			}
		}
		return before != nil
	case *nbt.List:
		before, _ := was.(*nbt.List)
		if was == nil {
			before = &nbt.List{}
		}
		for i, v := range now.Items {
			var old any
			if i < len(before.Items) {
				old = before.Items[i]
			}
			if !grown(p, old, v) {
				return false
			}
		}
		return len(now.Items) >= len(before.Items)
	case []byte, []int32, []int64:
		if kept, _ := Elements(now); reflect.TypeOf(now) == reflect.TypeOf(was) {
			all, _ := Elements(was)
			for _, x := range all {
				if len(kept) > 0 && x == kept[0] {
					kept = kept[1:]
				}
			}
			return len(kept) == 0
		}
	}
	return nbt.Equal(was, now) || was == nil && slices.ContainsFunc(p.parts, func(q part) bool { return q.match != nil && within(q.match, now) })
}

// changeAndRemove checks that a change that fails, at the call stop, leaves no trace, and that a path removes what it finds. A change
// that finds no place for its value only leaves its way. With sets it is Path.Set.
func changeAndRemove(t *testing.T, d *nbt.Compound, p *Path, sets bool, room func(int) error, stop int, value func() any) (n int, err error) {
	t.Helper()
	was, before, calls, way := nbt.Format(d), d.Clone(), 0, p
	if room == nil {
		way = nil
	}
	n, _, err = p.change(d, sets, room, func(any) (any, error) {
		if calls++; calls == stop {
			return nil, errors.New("no")
		}
		return value(), nil
	})
	if (err != nil || n == 0) && nbt.Format(d) != was && (calls > 0 && calls == stop || !grown(way, before, d)) {
		t.Fatalf("%s %s: %d %v changed to %s", was, p, n, err, nbt.Format(d))
	}
	if found := len(p.Find(d)); !p.Root() {
		if removed, _ := p.Remove(d); removed != found {
			t.Fatalf("%s %s: did not remove what it found", was, p)
		}
	}
	if back, err := nbt.Parse(nbt.Format(d)); err != nil || !nbt.Equal(back, d) {
		t.Fatalf("%s: %v", nbt.Format(d), err)
	}
	return n, err
}

func TestRandomPaths(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	changed, failed := 0, 0
	for range 50_000 {
		d := nbt.NewCompound().Put("a", randomTag(r, 3)).Put("b", randomTag(r, 3))
		n, err := changeAndRemove(t, d, path(t, randomPath(r)), r.IntN(2) == 0, []func(int) error{nil, free}[r.IntN(2)], r.IntN(6), func() any { return randomTag(r, 2) })
		if changed += n; err != nil {
			failed++
		}
	}
	if changed < 5000 || failed < 1000 {
		t.Errorf("%d changes and %d failures say little", changed, failed)
	}
}

func FuzzPath(f *testing.F) {
	for _, text := range []string{"a", "a.b[0]", "a[]", "a[{x:1}].y", `"q r".'x'`, "{b:1}.c", "a{b:1}[-1]", "a[{}][]"} {
		f.Add(text, `{a:[{x:1},"b",[I;1,2]],b:1}`, "{c:1}", 0)
	}
	f.Add("0{0:0}[]", "{}", "{}", 0)
	f.Fuzz(func(t *testing.T, text, data, value string, stop int) {
		r := &Reader{line: text}
		p, failure := readPath(r)
		d, err := nbt.Parse(data)
		root, ok := d.(*nbt.Compound)
		if failure != nil || r.more() || err != nil || !ok || !utf8.ValidString(text+data+value) {
			return
		}
		v, err := nbt.Parse(value)
		if err != nil {
			return
		}
		again := &Reader{line: p.(*Path).String()}
		if _, failure := readPath(again); failure != nil {
			t.Errorf("%q is no path any more: %v", again.line, failure)
		}
		for _, sets := range []bool{false, true} {
			_, _ = changeAndRemove(t, root.Clone(), p.(*Path), sets, free, stop, func() any { return nbt.Clone(v) })
		}
	})
}

func TestPathRoom(t *testing.T) {
	d := tag(t, `{a:[{},{},{}]}`).(*nbt.Compound)
	asked := 0
	n, _, err := path(t, `a[].b{x:"0123456789"}.c`).Change(d, func(size int) error {
		if asked += size; asked > 2*Size(tag(t, `{x:"0123456789"}`)) {
			return errors.New("full")
		}
		return nil
	}, func(any) (any, error) { return int32(1), nil })
	if err == nil || n != 0 || nbt.Format(d) != `{a:[{},{},{}]}` {
		t.Error(n, err, nbt.Format(d))
	}
}

// Everything a path makes on its way is told, keys and plain compounds, too.
func TestPathRoomIsEnough(t *testing.T) {
	const targets = 3
	for _, text := range []string{"a[].b", "a[].b.c.d.e.f", "a[]." + strings.Repeat("k", 1000), "a[]." + strings.Repeat("k", 1000) + ".b", `a[].b{x:"0123456789"}.c`, "a[].b[].c[]", "a[].b[{x:1}].c"} {
		d, asked := tag(t, "{a:[{},{},{}]}").(*nbt.Compound), 0
		p, before := path(t, text), Size(d)
		n, _, err := p.Change(d, func(size int) error { asked += size; return nil }, func(any) (any, error) { return int32(1), nil })
		grown := Size(d) - before - n*perValue
		if err != nil || n != targets || asked < grown || asked > grown+targets*perValue {
			t.Errorf("%.40s: %d changes, %v, told %d bytes of %d", text, n, err, asked, grown)
		}
	}
}

// Reading, writing or removing one element does not depend on how long the list is.
func TestLongList(t *testing.T) {
	l := &nbt.List{Kind: nbt.Int, Items: make([]any, 100_000)}
	for i := range l.Items {
		l.Items[i] = int32(1)
	}
	d, p := nbt.NewCompound().Put("l", l), path(t, "l[5]")
	if size := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			p.Find(d)
			p.Change(d, free, func(any) (any, error) { return int32(b.N), nil })
			p.Remove(d)
			l.Append(int32(1))
		}
	}).AllocedBytesPerOp(); size > 10_000 {
		t.Errorf("%d bytes for one element", size)
	}
}

// What a change copies or moves is told, and it is little as long as the kind of the list stays.
func TestMoved(t *testing.T) {
	const n = 10_000
	numbers, keys := strings.Repeat("1,", n), nbt.NewCompound()
	for i := range n {
		keys.Put(strconv.Itoa(i), int8(1))
	}
	for _, x := range []struct {
		data, path, value  string
		changing, removing int // values
	}{
		{"{a:[" + numbers + "]}", "a[0]", "2", 0, n / shiftedPerMoved}, {"{a:[" + numbers + "]}", "a[0]", `"x"`, n, n - 1 + n/shiftedPerMoved}, {"{a:[" + numbers + "]}", "a[-1]", "2", 0, 0},
		{"{a:[" + numbers + `"x",1]}`, "a[-2]", `{}`, n + 2, n + 1}, {"{a:[B;" + numbers + "]}", "a[0]", "5L", 0, n / shiftedPerMoved}, {"{a:1}", "a", "5L", 0, 1},
	} {
		d := tag(t, x.data).(*nbt.Compound)
		_, moved, err := path(t, x.path).Change(d, free, func(any) (any, error) { return tag(t, x.value), nil })
		if err != nil {
			t.Error(err)
		}
		equal(t, x.path+" becomes "+x.value, moved, x.changing)
		_, moved = path(t, x.path).Remove(d)
		equal(t, x.path+" goes after "+x.value, moved, x.removing)
	}
	for key, want := range map[string]int{"0": n, "9999": 1, "x": 0} {
		_, moved := path(t, `"`+key+`"`).Remove(keys.Clone())
		equal(t, "without the key "+key, moved, want)
	}
}

func TestHeld(t *testing.T) {
	for _, x := range []struct{ list, value, want string }{
		{"[]", "1.5", "1.5"}, {"[1]", `"x"`, `"x"`}, {"[B;]", "200", "-56b"}, {"[B;]", "-1.5", "-2b"}, {"[B;]", "1e9", "127b"}, {"[B;]", "-1e9f", "-128b"}, {"[B;]", "0.9f", "0b"},
		{"[I;]", "4294967297L", "1"}, {"[I;]", "7b", "7"}, {"[I;]", "-1.5", "-2"}, {"[I;]", "1e300", "2147483647"}, {"[L;]", "-3s", "-3L"}, {"[L;]", "-1e300", "-9223372036854775808L"}, {"[L;]", "2.5f", "2L"},
		{"[B;]", `"1"`, ""}, {"[I;]", "[1]", ""}, {"[L;]", "{}", ""}, {"[I;]", "[I;1]", ""},
	} {
		held, ok := Held(tag(t, x.list), tag(t, x.value))
		if ok != (x.want != "") || ok && !nbt.Equal(held, tag(t, x.want)) {
			t.Errorf("%s holds %s as %v %v, want %s", x.list, x.value, held, ok, x.want)
		}
	}
	if v, ok := Held([]byte{}, math.NaN()); v != int8(0) || !ok {
		t.Error("no number becomes", v)
	}
}

func TestReach(t *testing.T) {
	d := tag(t, `{a:[{b:[1,2,3]},{b:[I;1,2]},{c:[1]},[4]],d:5}`).(*nbt.Compound)
	for text, want := range map[string]int{"a": 1, "a[0].b[1]": 4, "z.a[].b": 1, "d.a.b": 2, "a[]": 6, "a[].b": 10, "a[].b[]": 17, "a[0].b[]": 7, "a[{c:[]}]": 13, "a[{c:1}]": 11, "a{x:1}": 2, "{d:5}.a": 4, "d[]": 2, "x[]": 1} {
		equal(t, text, path(t, text).Reach(d, 1000), want)
	}
	name := strings.Repeat("x", 100*keyPerLooked)
	equal(t, "a long key", path(t, "a[0]."+name+".b").Reach(d, 1000), 103)
	long := tag(t, "{a:["+strings.Repeat("{b:[1,2,3]},", 1000)+"]}").(*nbt.Compound)
	for _, text := range []string{"a[{b:[1,2,3]}]", "a[].b[]", "a[].b[0]"} {
		if n := path(t, text).Reach(long, 1200); n < 1200 || n > 1300 {
			t.Errorf("%s looks at %d values, which should be few more than 1200", text, n)
		}
	}
	const elements, levels = 100, 200
	deep := tag(t, "{a:["+strings.Repeat(strings.Repeat("{b:", levels)+"1"+strings.Repeat("}", levels)+",", elements)+"]}").(*nbt.Compound)
	if n := path(t, "a[]"+strings.Repeat(".b", levels)).Reach(deep, 1<<20); n < elements*levels {
		t.Errorf("looks at %d values, but goes through %d levels", n, elements*levels)
	}
}

// Each value of a list may have to be compared with each of the other.
func TestEffort(t *testing.T) {
	numbers := func(n int) string { return "[" + strings.Repeat("1,", n) + "]" }
	for _, x := range []struct {
		value, pattern string
		least, most    int
	}{
		{"5", "5", 1, 1}, {"{a:1,b:2}", "{a:1,c:1}", 2, 2}, {"{a:{b:1}}", "{a:{b:2}}", 3, 3}, {"[1]", "{}", 1, 1}, {"{l:" + numbers(100) + "}", "{l:" + numbers(50) + "}", 5000, 5200},
		{"[{l:" + numbers(30) + "},{l:" + numbers(30) + "}]", "[{l:" + numbers(20) + "}]", 1200, 1600}, {"{l:" + numbers(100) + "}", "{m:" + numbers(50) + "}", 1, 1},
		{"{b:1,c:2}", "{a:1,b:1,c:1}", 1, 1}, {"{b:1,c:2}", "{b:1,a:1,c:1}", 2, 2}, {"[L;" + numbers(1000)[1:], "[L;" + numbers(1000)[1:], 250, 260}, {"{t:'" + strings.Repeat("x", 3200) + "'}", "{t:'" + strings.Repeat("x", 3200) + "'}", 100, 110},
	} {
		if n := Effort(tag(t, x.value), tag(t, x.pattern)); n < x.least || n > x.most {
			t.Errorf("%.30s and %.30s: %d", x.value, x.pattern, n)
		}
	}
}

func TestStorable(t *testing.T) {
	long := strings.Repeat("x", 1<<16-1)
	for _, x := range []struct {
		value any
		ok    bool
	}{
		{long, true}, {long + "x", false}, {strings.Repeat("\x00", 1<<15), false}, {strings.Repeat("\U0001F600", 10_922), true}, {strings.Repeat("\U0001F600", 10_923), false},
		{nbt.NewCompound().Put(long+"x", int8(1)), false}, {&nbt.List{Kind: nbt.String, Items: []any{"a", long + "x"}}, false}, {tag(t, `{a:[{b:"c"}]}`), true},
	} {
		equal(t, "storable", Storable(x.value), x.ok)
		in := nbt.NewCompound().Put("v", x.value)
		_, out, err := nbt.Decode(nbt.Encode(nil, "", in))
		equal(t, "a file keeps it", err == nil && nbt.Equal(in, out), x.ok)
	}
}

// A path has no key that is too long for a file.
func TestLongKey(t *testing.T) {
	for n, ok := range map[int]bool{1<<16 - 1: true, 1 << 16: false} {
		_, failure := readPath(&Reader{line: strings.Repeat("x", n)})
		equal(t, strconv.Itoa(n)+" characters are a key", failure == nil, ok)
	}
}

func TestAskedTypes(t *testing.T) {
	d := testData()
	for _, x := range []struct {
		kind Type
		asks bool
	}{
		{Functions(nil, nil), true}, {Documents(Document{Type: "loot_table"}), true}, {Documents(Document{Type: "feature"}), false},
		{ScoreHolder(d), true}, {ScoreHolders(d), true}, {Objective(nil), false}, {Int(), false}, {Paths(), false}, {Entities(d), false},
	} {
		equal(t, string(x.kind.Spec().Type), Arg("x", x.kind).Hinted(), x.asks)
	}
}

// What only its last part cannot find changes nothing. Before that it is a failure, too.
func TestMissingParents(t *testing.T) {
	data := tag(t, `{a:{b:[{c:1}],d:5,l:[1]}}`).(*nbt.Compound)
	for full, want := range map[string]string{
		`a.d.e`: "", `a.l[5]`: "", `a.d{x:5}`: "", `{q:1}`: "", `a.d.e.f`: `a.d.e`, `a.b[4].c`: `a.b[4]`, `a.d[].c`: `a.d[]`, `a{q:1}.b`: `a{q:1}`, `{q:1}.a.b`: `{q:1}`, `a.d[][]`: `a.d[][]`, `a.d[].x[].y`: `a.d[].x[]`, `a.d[0].x[0]`: `a.d[0]`,
	} {
		_, _, err := path(t, full).Change(data, free, func(any) (any, error) { return int32(7), nil })
		if err == nil && want != "" || err != nil && fmt.Sprint(err.(*Error).Args...) != want {
			t.Errorf("%s: got %v, want %q", full, err, want)
		}
	}
}

// A failure names the path only up to what is missing.
func TestUntil(t *testing.T) {
	data := tag(t, `{a:{b:[{c:1},{x:{}}],d:5},"y z":{}}`).(*nbt.Compound)
	for full, want := range map[string]string{
		`a.b.c.d`: `a.b.c`, `a.x.y`: `a.x`, `a.b[0].c.e.f`: `a.b[0].c.e`, `a.b[3].c`: `a.b[3]`, `a.b[].x.y`: `a.b[].x.y`, `a.b[{c:2}].c`: `a.b[{c:2}]`, `a{d:4}.b`: `a{d:4}`,
		`"y z".q.r`: `"y z".q`, `{n:1}.a`: `{n:1}`, `a.none`: `a.none`,
		`a[].b[]`: `a[].b[]`, `a[].b.c[].d`: `a[].b.c[]`, `a[][][0]`: `a[][]`, `a[].b.c`: `a[]`, `a.b[].c[].d[]`: `a.b[].c[].d[]`, `a.x[][]`: `a.x`, `a.b[9][][]`: `a.b[9]`, `a.b[0][0]`: `a.b[0][0]`, `a[{}][{}]`: `a[{}]`,
	} {
		equal(t, full, path(t, full).Until(data), want)
	}
}
