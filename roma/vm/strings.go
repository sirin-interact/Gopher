package vm

import (
	"bytes"
	"encoding/binary"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/classfile"
)

// Values of String.coder.
const (
	latin1 = 0
	utf16  = 1
)

// NewString makes a java.lang.String from text in UTF-8 (WTF-8 for lone surrogates). 0 when an exception is pending.
func (t *Thread) NewString(s string) Ref {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return t.newString(unsafe.Slice(unsafe.StringData(s), len(s)), latin1)
	}
	return t.NewStringUTF16(classfile.UTF16(s))
}

// NewStringUTF16 makes a java.lang.String from its chars.
func (t *Thread) NewStringUTF16(u []uint16) Ref {
	wide := false
	for _, c := range u {
		if c > 0xff {
			wide = true
			break
		}
	}
	var b []byte
	if wide {
		b = make([]byte, 2*len(u))
		for i, c := range u {
			binary.LittleEndian.PutUint16(b[2*i:], c)
		}
		return t.newString(b, utf16)
	}
	b = make([]byte, len(u))
	for i, c := range u {
		b[i] = byte(c)
	}
	return t.newString(b, latin1)
}

func (t *Thread) newString(b []byte, coder int8) Ref {
	vm, w := t.VM, &t.VM.Well
	v := t.NewArray(w.Arrays['B'], len(b))
	if v == 0 {
		return 0
	}
	copy(vm.Bytes(v), b)
	n := len(t.held)
	t.held = append(t.held, v)
	s := t.New(w.String)
	t.held = t.held[:n]
	if s == 0 {
		return 0
	}
	vm.SetRef(s, w.StringValue, v)
	vm.SetByte(s, w.StringCoder, coder)
	if t.inNative() {
		t.held = append(t.held, s)
	}
	return s
}

// inNative reports whether a native method runs, which wants its objects to be held until it returns.
func (t *Thread) inNative() bool {
	n := len(t.frames)
	return n > 0 && t.frames[n-1].Code == nil && t.frames[n-1].M != nil
}

// Text returns the content of a java.lang.String.
func (vm *VM) Text(r Ref) string {
	b, coder := vm.stringBytes(r)
	if coder == latin1 {
		for i, c := range b {
			if c >= utf8.RuneSelf {
				o := append(make([]byte, 0, len(b)+8), b[:i]...)
				for _, c := range b[i:] {
					o = utf8.AppendRune(o, rune(c))
				}
				return string(o)
			}
		}
		return string(b)
	}
	return classfile.FromUTF16(units(b))
}

func units(b []byte) []uint16 {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return u
}

// UTF16 returns the chars of a java.lang.String.
func (vm *VM) UTF16(r Ref) []uint16 {
	b, coder := vm.stringBytes(r)
	if coder == utf16 {
		return units(b)
	}
	u := make([]uint16, len(b))
	for i, c := range b {
		u[i] = uint16(c)
	}
	return u
}

func (vm *VM) stringBytes(r Ref) ([]byte, int8) {
	v := vm.Ref(r, vm.Well.StringValue)
	if v == 0 { // somebody looks at a string that is not ready
		return nil, latin1
	}
	return vm.Bytes(v), vm.Byte(r, vm.Well.StringCoder)
}

// EqualStrings compares two java.lang.Strings.
func (vm *VM) EqualStrings(a, b Ref) bool {
	x, c := vm.stringBytes(a)
	y, d := vm.stringBytes(b)
	return c == d && bytes.Equal(x, y)
}

// interned is the table of the strings that are equal only when they are the same object. Its entries live for ever.
type interned struct {
	sync.Mutex
	table []Ref // open addressing, a power of two
	used  int
}

// InternRef is String.intern.
func (t *Thread) InternRef(s Ref) Ref {
	vm := t.VM
	h := &vm.strings
	b, coder := vm.stringBytes(s)
	h.Lock()
	defer h.Unlock()
	if 2*h.used >= len(h.table) {
		old := h.table
		h.table = make([]Ref, max(4096, 2*len(old)))
		for _, r := range old {
			if r != 0 {
				x, c := vm.stringBytes(r)
				h.table[h.find(vm, x, c)] = r
			}
		}
	}
	i := h.find(vm, b, coder)
	if h.table[i] == 0 {
		h.table[i] = s
		h.used++
	}
	return h.table[i]
}

// find returns the place of a content, or the free one where it belongs.
func (h *interned) find(vm *VM, b []byte, coder int8) int {
	k := uint64(coder) + 0x9e3779b97f4a7c15
	r := b
	for ; len(r) >= 8; r = r[8:] {
		k = (k ^ binary.LittleEndian.Uint64(r)) * 0xff51afd7ed558ccd
		k ^= k >> 32
	}
	for _, c := range r {
		k = (k ^ uint64(c)) * 0x100000001b3
	}
	k ^= k >> 29
	for i := int(k) & (len(h.table) - 1); ; i = (i + 1) & (len(h.table) - 1) {
		if h.table[i] == 0 {
			return i
		}
		if x, c := vm.stringBytes(h.table[i]); c == coder && bytes.Equal(x, b) {
			return i
		}
	}
}

// Intern returns the string of this content that all constants share.
func (t *Thread) Intern(s string) Ref {
	n := len(t.held)
	r := t.NewString(s)
	if r != 0 {
		r = t.InternRef(r)
	}
	t.held = t.held[:n]
	return r
}
