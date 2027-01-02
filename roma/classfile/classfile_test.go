package classfile

import (
	"bytes"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/roma/jimage"
)

func library(t testing.TB) *jimage.Image {
	home := os.Getenv("ROMA_JDK")
	if home == "" {
		t.Skip("ROMA_JDK names no Java runtime")
	}
	m, err := jimage.Open(home + "/lib/modules")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}

func class(t testing.TB, m *jimage.Image, name string) []byte {
	b, ok, err := m.Find("java.base", name+".class")
	if err != nil || !ok {
		t.Fatal(name, ok, err)
	}
	return b
}

func TestWholeLibrary(t *testing.T) {
	m := library(t)
	classes, natives := 0, 0
	m.Each("java.base", func(name string) bool {
		if len(name) < 6 || name[len(name)-6:] != ".class" {
			return true
		}
		b := class(t, m, name[:len(name)-6])
		f, err := Parse(b)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return true
		}
		classes++
		for _, m := range f.Methods {
			if m.Access&0x100 != 0 {
				natives++
			}
		}
		return true
	})
	if classes < 7000 || natives != 700 {
		t.Errorf("%d classes with %d native methods", classes, natives)
	}
	f, _ := Parse(class(t, m, "java/util/HashMap"))
	if f.Super != "java/util/AbstractMap" || !slices.Equal(f.Interfaces, []string{"java/util/Map", "java/lang/Cloneable", "java/io/Serializable"}) ||
		!slices.ContainsFunc(f.Methods, func(m Member) bool {
			return m.Name() == "resize" && m.Desc() == "()[Ljava/util/HashMap$Node;" && len(m.Lines()) > 10
		}) {
		t.Errorf("HashMap is %s %v", f.Super, f.Interfaces)
	}
}

func TestDamage(t *testing.T) {
	b := class(t, library(t), "java/lang/Object")
	for i := range b {
		if _, err := Parse(b[:i]); err == nil {
			t.Fatalf("a file of %d bytes is accepted", i)
		}
		c := bytes.Clone(b)
		c[i] = 0xff
		Parse(c)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("\xca\xfe\xba\xbe\x00\x00\x00\x34\x00\x05\x07\x00\x02\x01\x00\x01A\x07\x00\x04\x01\x00\x10java/lang/Object\x00\x21\x00\x01\x00\x03\x00\x00\x00\x00\x00\x00\x00\x00"))
	f.Fuzz(func(t *testing.T, b []byte) { Parse(b) })
}

func TestDescriptors(t *testing.T) {
	for desc, want := range map[string]int{"()V": 0, "(IJLjava/lang/String;[[D)I": 5, "(D)[J": 2, "": -1, "(": -1, "()": -1, "(V)V": -1, "(L;)V": -1, "(I)VV": -1, "([)V": -1, "(Lx)V": -1} {
		if got := ArgSlots(desc); got != want {
			t.Errorf("ArgSlots(%q) = %d, want %d", desc, got, want)
		}
	}
	p, r := Params("(IJLjava/lang/String;[[D)[I")
	if !slices.Equal(p, []string{"I", "J", "Ljava/lang/String;", "[[D"}) || r != "[I" {
		t.Error(p, r)
	}
}

func TestMUTF8(t *testing.T) {
	for _, c := range []struct {
		s string
		b string
	}{{"", ""}, {"abc", "abc"}, {"a\x00b", "a\xc0\x80b"}, {"é", "\xc3\xa9"}, {"한", "\xed\x95\x9c"}, {"😀", "\xed\xa0\xbd\xed\xb8\x80"}, {"x\xed\xa0\xbdy", "x\xed\xa0\xbdy"}} {
		if got := string(EncodeMUTF8(c.s)); got != c.b {
			t.Errorf("EncodeMUTF8(%q) = %q, want %q", c.s, got, c.b)
		}
		if got, ok := DecodeMUTF8([]byte(c.b)); !ok || got != c.s {
			t.Errorf("DecodeMUTF8(%q) = %q, %v", c.b, got, ok)
		}
		if got := FromUTF16(UTF16(c.s)); got != c.s {
			t.Errorf("UTF-16 makes %q of %q", got, c.s)
		}
	}
	if u := UTF16("x\xed\xa0\xbdy"); !slices.Equal(u, []uint16{'x', 0xd83d, 'y'}) {
		t.Errorf("a lone surrogate becomes %x", u)
	}
}

func TestLocalVariableTable(t *testing.T) {
	// A small class with one method whose Code has a LineNumberTable and a LocalVariableTable.
	var b []byte
	u1 := func(v int) { b = append(b, byte(v)) }
	u2 := func(v int) { b = append(b, byte(v>>8), byte(v)) }
	u4 := func(v int) { b = append(b, byte(v>>24), byte(v>>16), byte(v>>8), byte(v)) }
	u2(0xcafe)
	u2(0xbabe)
	u2(0)  // minor
	u2(52) // major
	u2(11) // pool count, entry 0 is unused
	u1(1)  // 1: Utf8 "T"
	u2(1)
	u1('T')
	u1(7) // 2: Class T
	u2(1)
	u1(1) // 3: Utf8 "java/lang/Object"
	u2(16)
	b = append(b, "java/lang/Object"...)
	u1(7) // 4: Class Object
	u2(3)
	u1(1) // 5: Utf8 "<init>"
	u2(6)
	b = append(b, "<init>"...)
	u1(1) // 6: Utf8 "()V"
	u2(3)
	b = append(b, "()V"...)
	u1(1) // 7: Utf8 "Code"
	u2(4)
	b = append(b, "Code"...)
	u1(1) // 8: Utf8 "LineNumberTable"
	u2(15)
	b = append(b, "LineNumberTable"...)
	u1(1) // 9: Utf8 "LocalVariableTable"
	u2(18)
	b = append(b, "LocalVariableTable"...)
	u1(1) // 10: Utf8 "s"
	u2(1)
	b = append(b, "s"...)
	u2(0x0021) // access
	u2(2)      // this
	u2(4)      // super
	u2(0)      // interfaces
	u2(0)      // fields
	u2(1)      // methods
	u2(1)      // access
	u2(5)      // name
	u2(6)      // descriptor
	u2(1)      // one attribute
	u2(7)      // Code
	code := []byte{}
	c2 := func(v int) { code = append(code, byte(v>>8), byte(v)) }
	c4 := func(v int) { code = append(code, byte(v>>24), byte(v>>16), byte(v>>8), byte(v)) }
	c2(1)                     // max stack
	c2(1)                     // max locals
	c4(1)                     // code length
	code = append(code, 0xb1) // return
	c2(0)                     // no handlers
	c2(2)                     // two attributes
	c2(8)                     // LineNumberTable
	c4(6)
	c2(1)
	c2(0)
	c2(1)
	c2(9) // LocalVariableTable
	c4(12)
	c2(1)
	c2(0) // start pc
	c2(1) // length
	c2(10)
	c2(6)
	c2(0) // slot
	u4(len(code))
	b = append(b, code...)
	u2(0) // class attributes

	f, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Methods) != 1 || f.Methods[0].Code() == nil {
		t.Fatal("no method")
	}
	m := &f.Methods[0]
	if a, b, d := m.Local(0, 0), m.Local(1, 0), m.Local(0, 1); a != "s" || b != "" || d != "" {
		t.Errorf("the local is %q, behind its range %q, and its neighbour %q", a, b, d)
	}
	if want := []Line{{PC: 0, Line: 1}}; !slices.Equal(f.Methods[0].Lines(), want) {
		t.Errorf("Lines = %v, want %v", f.Methods[0].Lines(), want)
	}
}

func BenchmarkParse(b *testing.B) {
	c := class(b, library(b), "java/util/HashMap")
	b.ReportAllocs()
	for b.Loop() {
		Parse(c)
	}
}

func TestStrip(t *testing.T) {
	m := library(t)
	var before, after int
	m.Each("java.base", func(name string) bool {
		if !strings.HasSuffix(name, ".class") {
			return true
		}
		b, _, err := m.Find("java.base", name)
		if err != nil {
			t.Fatal(err)
		}
		s := Strip(b)
		before, after = before+len(b), after+len(s)
		f, err := Parse(b)
		if err != nil {
			t.Fatal(name, err)
		}
		g, err := Parse(s)
		if err != nil {
			t.Error(name, err)
			return true
		}
		if f.Signature() != g.Signature() || f.SourceFile() != g.SourceFile() || !bytes.Equal(f.Annotations(), g.Annotations()) || len(f.Record()) != len(g.Record()) ||
			len(f.InnerClasses()) != len(g.InnerClasses()) || len(f.Fields) != len(g.Fields) || len(f.Methods) != len(g.Methods) {
			t.Error(name, "is another class")
			return true
		}
		for i := range f.Methods {
			x, y := &f.Methods[i], &g.Methods[i]
			if x.Name() != y.Name() || x.Desc() != y.Desc() || x.Signature() != y.Signature() || !reflect.DeepEqual(x.Code(), y.Code()) || !slices.Equal(x.Lines(), y.Lines()) ||
				!bytes.Equal(x.Annotations(), y.Annotations()) || !bytes.Equal(x.DefaultValue(), y.DefaultValue()) || x.Local(0, 0) != y.Local(0, 0) {
				t.Error(name, x.Name(), "is another method")
			}
		}
		for _, n := range []int{0, 9, len(b) / 3, len(b) - 1} { // damaged ones are for Parse
			if !bytes.Equal(Strip(b[:n]), b[:n]) {
				t.Error(name, n, "bytes are changed")
			}
		}
		return true
	})
	t.Logf("%d bytes instead of %d", after, before)
}
