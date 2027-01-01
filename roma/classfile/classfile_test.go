package classfile

import (
	"bytes"
	"os"
	"slices"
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
			return m.Name == "resize" && m.Desc == "()[Ljava/util/HashMap$Node;" && len(m.Code.Lines) > 10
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

func BenchmarkParse(b *testing.B) {
	c := class(b, library(b), "java/util/HashMap")
	b.ReportAllocs()
	for b.Loop() {
		Parse(c)
	}
}
