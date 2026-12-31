package nbt

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func sample() *Compound {
	c := NewCompound().
		Put("byte", int8(-5)).
		Put("short", int16(-300)).
		Put("int", int32(1<<30)).
		Put("long", int64(-1<<60)).
		Put("float", float32(1.5)).
		Put("double", 2.25).
		Put("bytes", []byte{1, 2, 255}).
		Put("string", "héllo \x00 \U0001F600 \"q\"").
		Put("list", NewList(String, "a", "b")).
		Put("empty", NewList(End)).
		Put("ints", []int32{1, -2}).
		Put("longs", []int64{1, -2})
	return c.Put("nested", NewCompound().Put("list", NewList(CompoundKind, NewCompound().PutBool("x", true), NewCompound())))
}

func TestRoundTrip(t *testing.T) {
	c := sample()
	enc := Encode(nil, "root", c)
	name, got, err := Decode(enc)
	if err != nil || name != "root" || !Equal(c, got) {
		t.Fatalf("name=%q err=%v\n%s\n%s", name, err, Format(c), Format(got))
	}
	if !bytes.Equal(enc, Encode(nil, "root", got)) {
		t.Fatal("re-encoding changed bytes")
	}
	v, n, err := DecodeNetwork(EncodeNetwork(nil, c))
	if err != nil || !Equal(v, c) || n == 0 {
		t.Fatal("network form", err)
	}
	if v, n, err := DecodeNetwork(EncodeNetwork(nil, nil)); v != nil || n != 1 || err != nil {
		t.Fatal("nil network value")
	}
}

func TestRawIsLossless(t *testing.T) {
	enc := Encode(nil, "", sample())
	r := NewReader(enc)
	r.Next()
	out := NewCompound()
	for {
		k, name := r.Next()
		if k == End {
			break
		}
		out.Put(name, r.Raw(k))
	}
	if r.Err() != nil || !bytes.Equal(enc, Encode(nil, "", out)) {
		t.Fatal("raw copy differs", r.Err())
	}
}

func TestTruncatedInputFails(t *testing.T) {
	enc := Encode(nil, "root", sample())
	for i := range enc {
		if _, _, err := Decode(enc[:i]); err == nil {
			t.Fatalf("prefix of %d bytes accepted", i)
		}
	}
}

func TestDepthLimit(t *testing.T) {
	deep := append([]byte{byte(CompoundKind), 0, 0}, bytes.Repeat([]byte{byte(CompoundKind), 0, 0}, MaxDepth+10)...)
	deep = append(deep, make([]byte, MaxDepth+12)...)
	if _, _, err := Decode(deep); !errors.Is(err, ErrDepth) {
		t.Fatalf("decode: %v", err)
	}
	r := NewReader(deep)
	r.Next()
	if r.Skip(CompoundKind); !errors.Is(r.Err(), ErrDepth) {
		t.Fatalf("skip: %v", r.Err())
	}
	nested := func(lists int) []byte {
		b := bytes.Repeat([]byte{byte(ListKind), 0, 0, 0, 1}, lists)
		return append(append([]byte{byte(ListKind)}, b...), byte(Byte), 0, 0, 0, 1, 7)
	}
	if _, _, err := DecodeNetwork(nested(MaxDepth - 1)); err != nil {
		t.Errorf("%d lists: %v", MaxDepth, err)
	}
	if _, _, err := DecodeNetwork(nested(MaxDepth)); !errors.Is(err, ErrDepth) {
		t.Errorf("%d lists: %v", MaxDepth+1, err)
	}
}

func TestSizeLimit(t *testing.T) {
	number := func(v any) *Compound { return NewCompound().Put("a", v) }
	for _, c := range []struct {
		value any
		size  int
	}{
		{int8(5), 9}, {int16(5), 10}, {int32(5), 12}, {int64(5), 16}, {float32(5), 12}, {float64(5), 16},
		{[]byte{}, 24}, {[]byte("abc"), 27}, {[]int32{0}, 28}, {[]int64{0}, 32}, {"", 36}, {"abc", 42}, {"한", 38}, {"😀", 40},
		{&List{}, 36}, {NewList(Byte, int8(1)), 49}, {NewList(Byte, int8(1), int8(1), int8(1)), 75}, {NewList(CompoundKind, NewCompound()), 88},
		{NewCompound(), 48}, {number(int8(1)), 123}, {NewCompound().Put("한", int8(1)), 123}, {number(NewCompound()), 162},
	} {
		b := EncodeNetwork(nil, c.value)
		v, n, size, err := DecodeUntrusted(b, c.size)
		if err != nil || n != len(b) || size != c.size || !Equal(v, c.value) {
			t.Errorf("%s: got %v with size %d, %v, want size %d", Format(c.value), v, size, err, c.size)
		}
		if _, _, _, err := DecodeUntrusted(b, c.size-1); !errors.Is(err, ErrSize) {
			t.Errorf("%s: %v with a limit of %d", Format(c.value), err, c.size-1)
		}
	}
	bomb := append([]byte{byte(ListKind), byte(CompoundKind), 0, 0xF, 0, 0}, make([]byte, 0xF0000)...)
	if n := testing.AllocsPerRun(1, func() { DecodeUntrusted(bomb, MaxSize) }); n > 100_000 {
		t.Errorf("%v allocations for a list of empty compounds", n)
	}
}

func TestHugeLengthsAreRejectedWithoutAllocating(t *testing.T) {
	for _, k := range []Kind{ByteArray, IntArray, LongArray} {
		r := NewReader([]byte{0x7F, 0xFF, 0xFF, 0xFF, 1})
		if r.Value(k); r.Err() == nil {
			t.Errorf("%s accepted", k)
		}
	}
	r := NewReader([]byte{byte(Long), 0x7F, 0xFF, 0xFF, 0xFF, 1})
	if r.Value(ListKind); r.Err() == nil {
		t.Error("list accepted")
	}
}

func TestModifiedUTF8(t *testing.T) {
	cases := map[string][]byte{
		"\x00":         {0xC0, 0x80},
		"é":            {0xC3, 0xA9},
		"한":            {0xED, 0x95, 0x9C},
		"\U0001F600":   {0xED, 0xA0, 0xBD, 0xED, 0xB8, 0x80},
		"\xED\xA0\xBD": {0xED, 0xA0, 0xBD},
	}
	for s, want := range cases {
		if got := appendMUTF8(nil, s, 100); !bytes.Equal(got, want) {
			t.Errorf("%q encoded as % x", s, got)
		}
		if got, err := decodeMUTF8(want); err != nil || got != s {
			t.Errorf("% x decoded as %q, %v", want, got, err)
		}
	}
	long := AppendString(nil, strings.Repeat("한", 30000))
	if n := len(long) - 2; n > 65535 || n%3 != 0 {
		t.Errorf("cut inside a character: %d", n)
	}
}

// letterwise is a writer of modified UTF-8 that takes one character after the other.
func letterwise(b []byte, s string, limit int) []byte {
	start := len(b)
	for i := 0; i < len(s); {
		before, size := len(b), 1
		r, n := utf8.DecodeRuneInString(s[i:])
		switch c := s[i]; {
		case c == 0:
			b = append(b, 0xC0, 0x80)
		case c < 0x80:
			b = append(b, c)
		case r == utf8.RuneError && n == 1:
			if i+3 <= len(s) && s[i] == 0xED && s[i+1] >= 0xA0 && s[i+1] < 0xC0 && s[i+2] >= 0x80 && s[i+2] < 0xC0 {
				b, size = append(b, s[i:i+3]...), 3
			} else {
				b = append(b, "\uFFFD"...)
			}
		case r >= 0x10000:
			size = n
			for _, half := range utf16.Encode([]rune{r}) {
				b = append(b, 0xE0|byte(half>>12), 0x80|byte(half>>6)&0x3F, 0x80|byte(half)&0x3F)
			}
		default:
			b, size = append(b, s[i:i+n]...), n
		}
		if len(b)-start > limit {
			return b[:before]
		}
		i += size
	}
	return b
}

func TestTextsAreWrittenAsLetterByLetter(t *testing.T) {
	check := func(s string, limit int) {
		t.Helper()
		if got, want := appendMUTF8([]byte("x"), s, limit), letterwise([]byte("x"), s, limit); !bytes.Equal(got, want) {
			t.Fatalf("%.80q with room for %d gives %d bytes, want %d", s, limit, len(got), len(want))
		}
	}
	parts := []string{"a", "plain text", "\x7f", "\x00", "\x00\x00", "é", "한", "\U0001F600", "\xED\xA0\xBD", "\xED\xB8\x80", "\xED\xA0", "\xED", "\xFF", "\x80", "\uFFFD", "\u0800", "\u07FF", "\n"}
	r := rand.New(rand.NewPCG(9, 10))
	for range 50000 {
		var s strings.Builder
		for range r.IntN(12) {
			s.WriteString(parts[r.IntN(len(parts))])
		}
		check(s.String(), r.IntN(s.Len()*2+2))
		check(s.String(), math.MaxUint16)
	}
	for n := math.MaxUint16 - 4; n <= math.MaxUint16+4; n++ {
		for _, end := range append(parts, "") {
			s := strings.Repeat("a", n) + end
			check(s, math.MaxUint16)
			check(strings.Repeat("한", n/3)+strings.Repeat("a", n%3)+end, math.MaxUint16)
			if b := AppendString(nil, s); !bytes.Equal(b[2:], letterwise(nil, s, math.MaxUint16)) || int(b[0])<<8|int(b[1]) != len(b)-2 {
				t.Fatalf("a text of %d and %q is written wrong", n, end)
			}
		}
	}
}

func TestCloneIsApart(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	for range 500 {
		c := NewCompound()
		for range r.IntN(40) {
			k := "k" + strconv.Itoa(r.IntN(30))
			switch r.IntN(4) {
			case 0:
				c.Delete(k)
			case 1:
				c.Put(k, NewCompound().Put("x", []int32{1, 2}))
			default:
				c.Put(k, int32(r.IntN(100)))
			}
		}
		n, before := c.Clone(), Format(c)
		if got := Format(n); got != before {
			t.Fatalf("%s became %s", before, got)
		}
		for k, v := range n.All() {
			if m, ok := v.(*Compound); ok {
				inner, _ := m.Get("x")
				inner.([]int32)[0]++
			}
			if i := n.Index(k); i != c.Index(k) {
				t.Fatalf("%s is in place %d", k, i)
			}
		}
		for i := range 30 {
			n.Put("k"+strconv.Itoa(i), "new")
			n.Delete("k" + strconv.Itoa((i*7)%30))
		}
		if got := Format(c); got != before {
			t.Fatalf("%s became %s", before, got)
		}
	}
	if (*Compound)(nil).Clone() != nil {
		t.Error("nothing has a clone")
	}
}

// Two escaped halves are one character, as they are in a file, so that data stays the same after a restart.
func TestEscapedHalves(t *testing.T) {
	for in, want := range map[string]string{
		`\ud83d\ude00`: "\U0001F600", `x\ud83d\ude00`: "x\U0001F600", `\ud83d`: "\xED\xA0\xBD", `\ude00\ud83d`: "\xED\xB8\x80\xED\xA0\xBD", `\ud83dx\ude00`: "\xED\xA0\xBDx\xED\xB8\x80", `한\ude00`: "한\xED\xB8\x80",
	} {
		v, err := Parse(`"` + in + `"`)
		if err != nil || v != want {
			t.Errorf("%s is %q, %v", in, v, err)
			continue
		}
		_, back, err := Decode(Encode(nil, "", NewCompound().Put("s", v)))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := back.String("s"); got != want {
			t.Errorf("%s is %q in a file", in, got)
		}
	}
}

func TestCompoundIndex(t *testing.T) {
	c := NewCompound()
	key := func(i int) string { return "k" + string(rune('A'+i)) }
	for i := range 40 {
		c.Put(key(i), int32(i))
	}
	c.Delete(key(3))
	c.Put(key(10), int32(-1))
	for i := range 40 {
		v, ok := c.Int32(key(i))
		switch {
		case i == 3:
			if ok {
				t.Error("deleted key found")
			}
		case i == 10:
			if v != -1 {
				t.Error("overwrite lost")
			}
		case !ok || v != int32(i):
			t.Errorf("key %d = %d, %v", i, v, ok)
		}
	}
	for i := 39; c.Len() > 0; i = (i + 23) % 40 {
		c.Delete(key(i))
		for k := range c.All() {
			if name, _ := c.At(c.Index(k)); name != k {
				t.Fatalf("%s is in the place of %s", name, k)
			}
		}
	}
	if c.Index("x") != -1 {
		t.Error("found a key that is not there")
	}
}

func TestSNBT(t *testing.T) {
	c := sample()
	got, err := Parse(Format(c))
	if err != nil || !Equal(c, got) {
		t.Fatalf("%v\n%s\n%s", err, Format(c), Format(got))
	}
	for in, want := range map[string]string{
		`{a:1b,b:'x\'y',c:[1,2,],"d e":-3.5}`: `{a:1b,b:"x'y",c:[1,2],"d e":-3.5d}`,
		`[I;1,2,]`:                            `[I;1,2]`,
		`[B;true,-1b]`:                        `[B;1B,-1B]`,
		`{x:true,y:minecraft.a}`:              `{x:1b,y:"minecraft.a"}`,
		`0x1F`:                                `31`,
		`1_000L`:                              `1000L`,
		`1e3`:                                 `1000.0d`,
		`"\u0041\x42"`:                        `"AB"`,
		` [ ] `:                               `[]`,
	} {
		v, err := Parse(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
		} else if s := Format(v); s != want {
			t.Errorf("%s -> %s, want %s", in, s, want)
		}
	}
	for _, bad := range []string{``, `{`, `{a}`, `{a:}`, `[1 2]`, `"x`, `{a:1}x`, `[B;300]`, `"\q"`, strings.Repeat("[", 600)} {
		if v, err := Parse(bad); err == nil {
			t.Errorf("%q accepted as %s", bad, Format(v))
		}
	}
}

func TestFractionsAsWholeNumbers(t *testing.T) {
	c := NewCompound()
	for _, x := range []struct {
		v     any
		short int32
		long  int64
	}{
		{1.9, 1, 1}, {-1.5, -2, -2}, {float32(-1.5), -2, -2}, {-0.5, -1, -1}, {-3.0, -3, -3}, {math.NaN(), 0, 0},
		{3e9, math.MaxInt32, 3e9}, {-3e9, math.MinInt32, -3e9}, {float32(3e9), math.MaxInt32, 3e9}, {1e30, math.MaxInt32, math.MaxInt64}, {-1e30, math.MinInt32, math.MinInt64},
		{int64(3e9), -1294967296, 3e9}, // only fractions become the closest number
	} {
		c.Put("n", x.v)
		short, _ := c.Int32("n")
		if long, _ := c.Int64("n"); short != x.short || long != x.long {
			t.Errorf("%v is %d and %d, want %d and %d", x.v, short, long, x.short, x.long)
		}
	}
}

// The numbers and operations that the notation of commands has.
// TestCutFractions compares Cut with what several packages did on their own.
func TestCutFractions(t *testing.T) {
	saturated := func(v float64) int32 {
		if math.IsNaN(v) {
			return 0
		}
		return int32(min(max(math.Trunc(v), math.MinInt32), math.MaxInt32))
	}
	check := func(v any, want int32, number bool) {
		t.Helper()
		if got, ok := AsInt32(Cut(v)); got != want || ok != number {
			t.Errorf("%T %v is cut to %d, %v, want %d", v, v, got, ok, want)
		}
	}
	r := rand.New(rand.NewPCG(15, 16))
	odd := []float64{0, math.Copysign(0, -1), 0.5, -0.5, 1.999, -1.999, math.MaxInt32, math.MinInt32, math.MaxInt32 + 0.5, 3e9, -3e9, 1e300, -1e300, math.Inf(1), math.Inf(-1), math.NaN()}
	for range 20000 {
		odd = append(odd, math.Float64frombits(r.Uint64()), (r.Float64()-0.5)*1e10, (r.Float64()-0.5)*100)
	}
	for _, f := range odd {
		check(f, saturated(f), true)
		check(float32(f), saturated(float64(float32(f))), true)
		n := int64(r.Uint64())
		check(n, int32(n), true)
		check(int32(n), int32(n), true)
		check(int16(n), int32(int16(n)), true)
		check(int8(n), int32(int8(n)), true)
		if whole, _ := AsInt64(Cut(f)); math.Abs(f) < 1<<62 && whole != int64(f) {
			t.Errorf("%v is cut to %d", f, whole)
		}
	}
	for _, v := range []any{nil, "1", NewCompound(), NewList(End), []int32{1}} {
		check(v, 0, false)
	}
}

func TestNumbersInSNBT(t *testing.T) {
	for in, want := range map[string]string{
		`0`: `0`, `-0`: `0`, `+5`: `5`, `7i`: `7`, `-128b`: `-128b`, `240uB`: `-16b`, `200ub`: `-56b`, `5sb`: `5b`, `15s`: `15s`, `15sS`: `15s`, `65535us`: `-1s`, `4294967295ui`: `-1`, `18446744073709551615UL`: `-1L`, `-9223372036854775808l`: `-9223372036854775808L`,
		`0b`: `0b`, `0b101`: `5`, `0b1b`: `1b`, `0xbad`: `2989`, `0x11ub`: `17b`, `0x1b`: `27`, `0xFFFFs`: `-1s`, `-0x1ss`: `-1s`, `0xFFFFFFFF`: `-1`, `0xAB_CD`: `43981`, `0b10_01`: `9`, `1__0`: `10`,
		`.1`: `0.1d`, `1.`: `1.0d`, `0.5f`: `0.5f`, `7f`: `7.0f`, `-3d`: `-3.0d`, `1.2E+3`: `1200.0d`, `12000e-1`: `1200.0d`, `1_2.3_4__5f`: `12.345f`, `1_2e3_4`: `1.2E35d`,
		`bool(5)`: `1b`, `bool( 0.0 )`: `0b`, `bool(true)`: `1b`, `{x:bool(1),bool:bool}`: `{x:1b,bool:"bool"}`, `uuid("f81d4fae-7dec-11d0-a765-00a0c91e6bf6")`: `[I;-132296786,2112623056,-1486552928,-920753162]`,
		`[I;1b,2s,3i]`: `[I;1,2,3]`, `{1.x:1,0123:2}`: `{1.x:1,0123:2}`, `u5`: `"u5"`, `e5.`: `"e5."`,
	} {
		if v, err := Parse(in); err != nil {
			t.Errorf("%s: %v", in, err)
		} else if s := Format(v); s != want {
			t.Errorf("%s -> %s, want %s", in, s, want)
		}
	}
	for _, bad := range []string{
		`300b`, `128b`, `-129b`, `253sb`, `256ub`, `99999999999`, `2147483648`, `9223372036854775808L`, `18446744073709551616ul`, `82u`, `-87uI`, `0xFFFFss`, `-0x1s`, `0x`, `0b2`, `0123`, `00`, `1_`, `1_b`, `0x_1`,
		`1e400`, `-1e400`, `1e39f`, `1_.5`, `1._5`, `1e_5`, `1.5b`, `1.5uf`, `.`, `-`, `+x`, `5abc`, `1.2.3`, `-inf`, `+nan`, `0x1p2`, `2026-01-01`,
		`bool("foo")`, `bool()`, `bool(1`, `bool(1,2)`, `bool({})`, `uuid(5)`, `uuid("f81d4fae")`, `uuid("f81d4fae7dec-11d0-a765-00a0c91e6bf6-")`, `other(1)`, `bool(` + strings.Repeat("bool(", 600),
	} {
		if v, err := Parse(bad); err == nil {
			t.Errorf("%q accepted as %s", bad, Format(v))
		}
	}
}

func TestExternalFiles(t *testing.T) {
	dir := os.Getenv("GOPHER_NBT_DIR")
	if dir == "" {
		t.Skip("GOPHER_NBT_DIR not set")
	}
	n := 0
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".nbt" {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		z, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(z)
		if err != nil {
			return err
		}
		name, c, err := Decode(b)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		if !bytes.Equal(b, Encode(nil, name, c)) {
			t.Errorf("%s: bytes differ", p)
		}
		if v, err := Parse(Format(c)); err != nil || !Equal(v, c) {
			t.Errorf("%s: snbt round trip: %v", p, err)
		}
		n++
		return nil
	})
	if err != nil || n == 0 {
		t.Fatal(n, err)
	}
	t.Logf("%d files", n)
}

// TestDeepValuesDoNotSpoilFiles: a client can send almost as much nesting as a file may have, and then an item in a chest adds to it.
func TestDeepValuesDoNotSpoilFiles(t *testing.T) {
	for _, list := range []bool{false, true} {
		var deep any = NewCompound().Put("end", int32(1))
		for range 2 * MaxDepth {
			if list {
				deep = NewList(ListKind, deep)
			} else {
				deep = NewCompound().Put("a", deep)
			}
		}
		if list {
			deep = NewCompound().Put("list", deep)
		}
		file := NewCompound().Put("chest", NewList(CompoundKind, NewCompound().Put("tag", deep))).Put("kept", int32(7))
		_, read, err := Decode(Encode(nil, "", file))
		if err != nil {
			t.Fatalf("list %v: the file is lost: %v", list, err)
		}
		if n, _ := read.Int32("kept"); n != 7 {
			t.Errorf("list %v: the rest of the file is %d", list, n)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(Encode(nil, "root", sample()))
	f.Fuzz(func(t *testing.T, b []byte) {
		name, c, err := Decode(b)
		if err != nil {
			return
		}
		enc := Encode(nil, name, c)
		_, again, err := Decode(enc)
		if err != nil || !bytes.Equal(enc, Encode(nil, name, again)) {
			t.Fatalf("unstable: %v", err)
		}
	})
}

func FuzzParse(f *testing.F) {
	f.Add(Format(sample()))
	f.Fuzz(func(t *testing.T, s string) {
		v, err := Parse(s)
		if err != nil {
			return
		}
		out := Format(v)
		w, err := Parse(out)
		if err != nil || Format(w) != out {
			t.Fatalf("%q -> %q -> %v", s, out, err)
		}
	})
}

func BenchmarkDecode(b *testing.B) {
	enc := Encode(nil, "root", sample())
	b.SetBytes(int64(len(enc)))
	b.ReportAllocs()
	for b.Loop() {
		Decode(enc)
	}
}

func BenchmarkSkip(b *testing.B) {
	enc := Encode(nil, "root", sample())[7:]
	b.ReportAllocs()
	for b.Loop() {
		r := Reader{buf: enc}
		r.Skip(CompoundKind)
	}
}

func BenchmarkEncode(b *testing.B) {
	c := sample()
	buf := make([]byte, 0, 1024)
	b.ReportAllocs()
	for b.Loop() {
		buf = Encode(buf[:0], "root", c)
	}
}

func BenchmarkAppendString(b *testing.B) {
	for name, s := range map[string]string{"short": "id", "name": "minecraft:custom_name", "korean": "서버에 온 것을 환영합니다", "mixed": "Willkommen auf dem Server, größer als je zuvor", "long": strings.Repeat("a page of a book ", 60)} {
		b.Run(name, func(b *testing.B) {
			buf := make([]byte, 0, 4096)
			b.SetBytes(int64(len(s)))
			for b.Loop() {
				buf = AppendString(buf[:0], s)
			}
		})
	}
}

func BenchmarkClone(b *testing.B) {
	c := NewCompound()
	for i := range 30 {
		c.Put(strings.Repeat("k", 5+i%4)+strconv.Itoa(i), int32(i))
	}
	c.Put("nested", sample())
	b.ReportAllocs()
	for b.Loop() {
		c.Clone()
	}
}

func TestNamesWithoutCopies(t *testing.T) {
	const name = "naïve \x00 \U0001F600"
	b := EncodeNetwork(nil, NewCompound().Put("plain", "text").Put(name, int8(1)))
	r := NewReader(b[1:])
	if kind, key := r.NextKey(); kind != String || string(key) != "plain" {
		t.Errorf("got %v %q", kind, key)
	}
	if v := r.StringBytes(); string(v) != "text" {
		t.Errorf("got %q", v)
	}
	kind, key := r.NextKey()
	if got := r.Text(key); kind != Byte || got != name || string(key) == name {
		t.Errorf("got %v %q from %q", kind, got, key)
	}
	r.Skip(kind)
	if kind, key := r.NextKey(); kind != End || key != nil || r.Err() != nil {
		t.Errorf("got %v %q, %v", kind, key, r.Err())
	}
	if kind, _ := r.NextKey(); kind != End || r.Err() != ErrTruncated {
		t.Errorf("got %v, %v after the end", kind, r.Err())
	}
}
