package wire

import (
	"encoding/hex"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func encode(f func(*Writer)) string {
	var w Writer
	f(&w)
	return hex.EncodeToString(w.B)
}

func TestVectors(t *testing.T) {
	for _, c := range []struct {
		want string
		f    func(*Writer)
	}{
		{"00", func(w *Writer) { w.VarInt(0) }},
		{"8001", func(w *Writer) { w.VarInt(128) }},
		{"ffff7f", func(w *Writer) { w.VarInt(2097151) }},
		{"ffffffff07", func(w *Writer) { w.VarInt(math.MaxInt32) }},
		{"ffffffff0f", func(w *Writer) { w.VarInt(-1) }},
		{"8080808008", func(w *Writer) { w.VarInt(math.MinInt32) }},
		{"ffffffffffffffff7f", func(w *Writer) { w.VarLong(math.MaxInt64) }},
		{"ffffffffffffffffff01", func(w *Writer) { w.VarLong(-1) }},
		{"0000004000003002", func(w *Writer) { w.BlockPos(1, 2, 3) }},
		{"ffffffffffffffc0", func(w *Writer) { w.BlockPos(-1, -64, -1) }},
		{"0000040000300002", func(w *Writer) { w.I64(PackSectionPos(1, 2, 3)) }},
		{"0000000200000001", func(w *Writer) { w.I64(PackChunkPos(1, 2)) }},
		{"0800026869", func(w *Writer) { w.NBT("hi") }},
		{"00", func(w *Writer) { w.Velocity(0, 0, 0) }},
		{"9219dffcdffe", func(w *Writer) { w.Velocity(0.1, -0.25, 1.5) }},
		{"f9ff7fff6b81", func(w *Writer) { w.Velocity(0, 0.42, 0) }},
		{"f3ff7ffeffff", func(w *Writer) { w.Velocity(3, 0, 0) }},
		{"f4ffbffe000301", func(w *Writer) { w.Velocity(4, -4, 2) }},
		{"25fc84f6394b19", func(w *Writer) { w.Velocity(100.25, -78.4, 3.92) }},
		{"00", func(w *Writer) { w.BitSet([]uint64{0, 0}) }},
		{"0901000000000000000" + "2", func(w *Writer) { w.BitSet([]uint64{1, 2, 0}) }},
	} {
		if got := encode(c.f); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	var w Writer
	w.Bool(true)
	w.I8(-2)
	w.I16(-300)
	w.I32(-70000)
	w.I64(-1 << 40)
	w.F32(1.5)
	w.F64(-2.25)
	w.VarInt(-7)
	w.VarLong(1 << 50)
	w.String("한글😀")
	w.String("stone")
	w.UUID([16]byte{1, 15: 9})
	w.BlockPos(-30000000, -2048, 29999999)
	w.Angle(90)
	w.Velocity(100.25, -78.4, 3.92)
	r := NewReader(w.B)
	check := func(name string, ok bool) {
		t.Helper()
		if !ok {
			t.Error(name)
		}
	}
	check("bool", r.Bool())
	check("i8", r.I8() == -2)
	check("i16", r.I16() == -300)
	check("i32", r.I32() == -70000)
	check("i64", r.I64() == -1<<40)
	check("f32", r.F32() == 1.5)
	check("f64", r.F64() == -2.25)
	check("varint", r.VarInt() == -7)
	check("varlong", r.VarLong() == 1<<50)
	check("string", r.String(4) == "한글😀")
	check("identifier", r.Identifier() == "minecraft:stone")
	check("uuid", r.UUID() == [16]byte{1, 15: 9})
	x, y, z := r.BlockPos()
	check("blockpos", x == -30000000 && y == -2048 && z == 29999999)
	check("angle", r.Angle() == 90)
	vx, vy, vz := r.Velocity()
	check("velocity", math.Abs(vx-100.25) < 0.01 && math.Abs(vy+78.4) < 0.01 && math.Abs(vz-3.92) < 0.01)
	if err := r.Close(); err != nil {
		t.Error(err)
	}
}

func TestLimits(t *testing.T) {
	for name, f := range map[string]func(*Reader){
		"varint":        func(r *Reader) { r.Reset([]byte{255, 255, 255, 255, 255, 1}); r.VarInt() },
		"string units":  func(r *Reader) { r.Reset([]byte(encodeString("abcd"))); r.String(3) },
		"surrogates":    func(r *Reader) { r.Reset([]byte(encodeString("😀😀"))); r.String(3) },
		"negative len":  func(r *Reader) { r.Reset(AppendVarInt(nil, -1)); r.Bytes(10) },
		"count":         func(r *Reader) { r.Reset(AppendVarInt(nil, 1000)); r.Count(1<<20, 1) },
		"trailing data": func(r *Reader) { r.Reset([]byte{1, 2}); r.U8(); r.Close() },
	} {
		var r Reader
		if f(&r); r.Err() == nil {
			t.Errorf("%s: no error", name)
		}
	}
	r := NewReader([]byte("\x03a\xffb"))
	if s := r.String(10); !strings.Contains(s, "\uFFFD") || r.Err() != nil {
		t.Errorf("invalid utf-8 gave %q, %v", s, r.Err())
	}
	for _, unit := range []string{"a", "\x80a", "\xE0\x80a", "\xF0\x9F\x98\x80\xFF", "\xED\xA0\x80"} {
		for n := range 40 {
			r.Reset([]byte(encodeString(strings.Repeat(unit, n))))
			if s := r.String(20); len(utf16.Encode([]rune(s))) > 20 {
				t.Errorf("%q x %d gave more than 20 units", unit, n)
			}
		}
	}
}

func encodeString(s string) string {
	var w Writer
	w.String(s)
	return string(w.B)
}

func TestBatch(t *testing.T) {
	collect := func(b []byte) (out []string) {
		for p := range Packets(b) {
			out = append(out, string(p))
		}
		return out
	}
	b := BeginBatch([]byte("before"))
	for _, p := range []string{"one", "", "three"} {
		var at int
		b, at = BeginPart(b)
		b = EndPart(append(b, p...), at)
	}
	if got := collect(b[len("before"):]); !slices.Equal(got, []string{"one", "three"}) {
		t.Errorf("got %q", got)
	}
	for in, want := range map[string][]string{
		"":                                      nil,
		"single":                                {"single"},
		batchMark:                               nil,
		batchMark + "\x00\x00":                  nil,
		batchMark + "\x00\x00\x00\x09short":     {"short"},
		batchMark + "\xff\xff\xff\xff" + "rest": {"rest"},
	} {
		if got := collect([]byte(in)); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	for range Packets(b[len("before"):]) {
		break
	}
}
