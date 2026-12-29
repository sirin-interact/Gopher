package nbt

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		`1e3`:                                 `1000d`,
		`300b`:                                `"300b"`,
		`99999999999`:                         `"99999999999"`,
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
