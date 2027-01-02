package opcode

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/jimage"
)

func TestWholeLibrary(t *testing.T) {
	home := os.Getenv("ROMA_JDK")
	if home == "" {
		t.Skip("ROMA_JDK names no Java runtime")
	}
	m, err := jimage.Open(home + "/lib/modules")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	methods, used := 0, [256]int{}
	m.Each("java.base", func(name string) bool {
		if !strings.HasSuffix(name, ".class") {
			return true
		}
		b, _, _ := m.Find("java.base", name)
		f, err := classfile.Parse(b)
		if err != nil {
			t.Fatal(name, err)
		}
		for _, k := range f.Methods {
			c := k.Code()
			if c == nil {
				continue
			}
			l, err := Scan(c.Bytes)
			if err != nil {
				t.Errorf("%s.%s: %v", name, k.Name(), err)
				continue
			}
			methods++
			for _, in := range l {
				used[in.Op]++
			}
			for _, h := range c.Handlers {
				if Find(l, int32(h.Target)) < 0 || Find(l, int32(h.Start)) < 0 {
					t.Errorf("%s.%s: handler inside of an instruction", name, k.Name())
				}
			}
		}
		return true
	})
	if methods < 50000 {
		t.Error("only", methods, "methods")
	}
	for i := range Count {
		if used[i] == 0 && !slices.Contains([]int{Nop, Jsr, Ret, JsrW, GotoW, Wide, Swap, Dup2X2, Pop2}, i) {
			t.Logf("the library has no %s", Table[i].Name)
		}
	}
}

func TestDecode(t *testing.T) {
	for _, c := range []struct {
		code string
		want Inst
		err  bool
	}{
		{"\x10\x80", Inst{Len: 2, A: -128, Op: Bipush}, false},
		{"\x11\x80\x00", Inst{Len: 3, A: -32768, Op: Sipush}, false},
		{"\x84\x05\xff", Inst{Len: 3, A: 5, B: -1, Op: Iinc}, false},
		{"\xc4\x84\x01\x00\xff\xfe", Inst{Len: 6, A: 256, B: -2, Op: Iinc, Wide: true}, false},
		{"\xc4\x15\x01\x00", Inst{Len: 4, A: 256, Op: Iload, Wide: true}, false},
		{"\xc4\x60\x01\x00", Inst{}, true},
		{"\xc8\x00\x00\x00\x05", Inst{Len: 5, A: 5, Op: GotoW}, false},
		{"\xb9\x00\x07\x02\x00", Inst{Len: 5, A: 7, B: 2, Op: Invokeinterface}, false},
		{"\xca", Inst{}, true}, {"\x10", Inst{}, true}, {"", Inst{}, true},
		{"\xab\x00\x00\x00\x00\x00\x00\x1c\x00\x00\x00\x02\x00\x00\x00\x01\x00\x00\x00\x1c\x00\x00\x00\x05\x00\x00\x00\x1d", Inst{Len: 28, A: 28, Op: Lookupswitch}, false},
		{"\xaa\x00\x00\x00\x00\x00\x00\x14\xff\xff\xff\xff\x00\x00\x00\x00\x00\x00\x00\x14\x00\x00\x00\x15", Inst{Len: 24, A: 20, Op: Tableswitch}, false},
		{"\xaa\x00\x00\x00\x00\x00\x00\x14\x00\x00\x00\x01\x00\x00\x00\x00", Inst{}, true},
	} {
		got, err := Decode([]byte(c.code), 0)
		if (err != nil) != c.err || err == nil && got != c.want {
			t.Errorf("%x gives %+v, %v", c.code, got, err)
		}
	}
	if _, err := Scan([]byte{Goto, 0, 1, Return}); err == nil {
		t.Error("a jump into an instruction is accepted")
	}
}

func FuzzScan(f *testing.F) {
	f.Add([]byte{Iconst0, Goto, 0, 3, Return})
	f.Fuzz(func(t *testing.T, b []byte) { Scan(b) })
}
