package vm

import (
	"fmt"
	"sync/atomic"

	op "github.com/sirin-interact/gopher/roma/opcode"
)

// slow runs or resolves the instruction w at f.PC; operands end at f.SP. It may replace the word and take one from f.PC, so that it runs
// again as a quick form. False when an exception is pending.
func (t *Thread) slow(f *Frame, w uint64) bool {
	vm, c, i := t.VM, f.M.Class, uint16(w>>32)
	at := int(f.PC)
	// again puts the quick form in place and lets the loop run it.
	again := func(q uint16, a uint16, b uint32) bool {
		f = &t.frames[len(t.frames)-1] // Java code may have run
		atomic.StoreUint64(&f.Code.Words[at], Word(q, a, int32(b)))
		f.PC = int32(at) - 1
		return true
	}
	// once runs a quick form without leaving it in place: other threads still have to wait for the class.
	once := func(d *Class, q uint16, a uint16, b uint32) bool {
		if d.Ready() {
			return again(q, a, b)
		}
		return t.once(Word(q, a, int32(b)))
	}
	switch o := uint16(w); o {
	case op.Ldc, op.LdcW, op.Ldc2W:
		v, ref, ok := t.ResolveConstant(c, i)
		if !ok {
			return false
		}
		if ref {
			return again(qConstRef, 0, uint32(v))
		}
		if o != op.Ldc2W {
			return again(qConst, 0, uint32(v))
		}
		f = &t.frames[len(t.frames)-1]
		n := uint16(w >> 16)
		atomic.StoreUint64(&f.Code.Longs[n], v)
		return again(qConst64, 0, uint32(n))

	case op.Getstatic, op.Putstatic:
		d := t.ResolveField(c, i)
		if d == nil {
			return false
		}
		if !d.Static() {
			t.Throw("java/lang/IncompatibleClassChangeError", "Expected static field "+d.Class.External()+"."+d.Name)
			return false
		}
		if o == op.Putstatic && !t.mayWrite(f.M, d, "<clinit>") || !t.Init(d.Class) {
			return false
		}
		return once(d.Class, quickField(d, o == op.Putstatic, true), 0, d.Class.Statics+d.Offset)

	case op.Getfield, op.Putfield:
		d := t.ResolveField(c, i)
		if d == nil {
			return false
		}
		if d.Static() {
			t.Throw("java/lang/IncompatibleClassChangeError", "Expected non-static field "+d.Class.External()+"."+d.Name)
			return false
		}
		if o == op.Putfield && !t.mayWrite(f.M, d, "<init>") || !t.Link(d.Class) { // where it is, is known after that, and the object may be null
			return false
		}
		return again(quickField(d, o == op.Putfield, false), 0, d.Offset)

	case op.New:
		d := t.ResolveClass(c, i)
		if d == nil {
			return false
		}
		if d.Access&(AccAbstract|AccInterface) != 0 || d.Elem != nil {
			t.Throw("java/lang/InstantiationError", d.External())
			return false
		}
		if !t.Init(d) {
			return false
		}
		return once(d, qNew, 0, d.Index)

	case op.Newarray:
		l := "....ZCFDBSIJ"[i]
		return again(qNewArray, 0, vm.Well.Arrays[l].Index)
	case op.Anewarray:
		d := t.ResolveClass(c, i)
		if d == nil {
			return false
		}
		if d = t.arrayOf(d); d == nil {
			return false
		}
		return again(qNewArray, 0, d.Index)
	case op.Multianewarray:
		d := t.ResolveClass(c, i)
		if d == nil {
			return false
		}
		n := uint32(uint16(w >> 16))
		first := f.SP - n*8
		for k := range n {
			if s := int32(*vm.slot(first + k*8)); s < 0 {
				t.Throw("java/lang/NegativeArraySizeException", fmt.Sprint(s))
				return false
			}
		}
		r := t.arrays(d, first, n)
		if r == 0 {
			return false
		}
		f = &t.frames[len(t.frames)-1]
		*vm.slot(first) = uint64(r)
		f.SP = first + 8
		return true

	case op.Checkcast, op.Instanceof:
		if *vm.slot(f.SP - 8) == 0 { // null needs no class
			if o == op.Instanceof {
				*vm.slot(f.SP - 8) = 0
			}
			return true
		}
		d := t.ResolveClass(c, i)
		if d == nil {
			return false
		}
		if o == op.Checkcast {
			return again(qCast, 0, d.Index)
		}
		return again(qInstance, 0, d.Index)

	case op.Invokestatic, op.Invokespecial, op.Invokevirtual, op.Invokeinterface:
		return t.link(f, c, i, o, again, once)

	case op.Invokedynamic:
		return t.linkSite(f, c, i, again)
	}
	t.Throw("java/lang/VerifyError", fmt.Sprintf("instruction %#x in %s", uint16(w), f.M))
	return false
}

// link resolves the method of a call.
func (t *Thread) link(f *Frame, c *Class, i uint16, o uint16, again func(uint16, uint16, uint32) bool, once func(*Class, uint16, uint16, uint32) bool) bool {
	m := t.ResolveMethod(c, i)
	if m == nil {
		return false
	}
	if m.Static() != (o == op.Invokestatic) {
		want := "non-static"
		if !m.Static() {
			want = "static"
		}
		t.Throw("java/lang/IncompatibleClassChangeError", "Expected "+want+" method '"+m.signature(true)+"'")
		return false
	}
	if !t.Link(m.Class) { // its place in the table is known after that
		return false
	}
	switch {
	case o == op.Invokestatic:
		if !t.Init(m.Class) {
			return false
		}
		return once(m.Class, qInvokeDirect, 0, m.ID)
	case m.Intrinsic >= intrinsicLinked: // invokeExact and its like go through an adapter of the library
		return t.linkAdapter(f, c, i, m, again)
	case m.Intrinsic != 0:
		return again(qInvokeSpecial, m.Args, m.ID)
	case o == op.Invokespecial:
		if m.Name != "<init>" && c.Access&AccSuper != 0 && !m.Class.IsInterface() && c != m.Class && c.Is(m.Class) {
			if s := c.Super.FindMethod(m.Name, m.Desc); s != nil {
				m = s
			}
		}
		if m.Abstract() {
			t.bind(m)
			return false
		}
		return again(qInvokeSpecial, m.Args, m.ID)
	case m.Access&AccPrivate != 0 || m.VIndex < 0 && !m.Class.IsInterface():
		return again(qInvokeSpecial, m.Args, m.ID)
	case m.Class.IsInterface() && o == op.Invokeinterface:
		return again(qInvokeIface, m.Args, m.ID)
	case m.Class.IsInterface(): // a class that inherits it from an interface: its table has a place for it
		e := c.File.Pool.At(uint16(i))
		d := c.Const(uint16(e.A)).Class()
		if !t.Link(d) {
			return false
		}
		for k, s := range d.VTable {
			if s.Name == m.Name && s.Desc == m.Desc {
				return again(qInvokeVirtual, m.Args, uint32(k))
			}
		}
		return again(qInvokeIface, m.Args, m.ID)
	}
	if m.Access&AccFinal != 0 || m.Class.Access&AccFinal != 0 {
		return again(qInvokeSpecial, m.Args, m.ID)
	}
	return again(qInvokeVirtual, m.Args, uint32(m.VIndex))
}

// mayWrite checks that a final field is only written by its own class.
func (t *Thread) mayWrite(m *Method, f *Field, in string) bool {
	if f.Access&AccFinal == 0 || f.Class == m.Class && (m.Name == in || m.Class.File.Major < 53) {
		return true
	}
	t.Throw("java/lang/IllegalAccessError", "Update to "+map[bool]string{true: "static ", false: "non-static "}[f.Static()]+"final field "+f.Class.External()+"."+f.Name+" attempted from a different class ("+m.Class.External()+") than the field's declaring class")
	return false
}

func quickField(f *Field, put, static bool) uint16 {
	k := 0
	switch f.Desc[0] {
	case 'C':
		k = 1
	case 'S':
		k = 2
	case 'I', 'F', 'L', '[':
		k = 3
	case 'J', 'D':
		k = 4
	}
	p := [5]int{0, 1, 1, 2, 3}[k]
	if isRef(f.Desc) {
		p = 4
	}
	switch {
	case static && put:
		return uint16(qPutStatic8 + p)
	case static:
		return uint16(qGetStatic8 + k)
	case f.Volatile() && put:
		return uint16(qPutV8 + p)
	case f.Volatile():
		return uint16(qGetV8 + k)
	case put:
		return uint16(qPut8 + p)
	}
	return uint16(qGet8 + k)
}

// arrays makes an array of arrays. Sizes are in n slots from first on.
func (t *Thread) arrays(c *Class, first, n uint32) Ref {
	size := int(int32(*t.VM.slot(first)))
	r := t.NewArray(c, size)
	if r == 0 || n == 1 {
		return r
	}
	t.held = append(t.held, r)
	defer func(h int) { t.held = t.held[:h] }(len(t.held) - 1)
	for i := range size {
		e := t.arrays(c.Elem, first+8, n-1)
		if e == 0 {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return r
}

// once runs one quick instruction from a private copy.
func (t *Thread) once(w uint64) bool {
	f := &t.frames[len(t.frames)-1]
	vm := t.VM
	a := uint32(w >> 32)
	switch q := uint16(w); q {
	case qInvokeDirect:
		if t.call(vm.Method(a)) { // the loop goes on in the new frame
			return true
		}
		return *t.exc == 0
	case qNew:
		r := t.New(vm.Class(a))
		if r == 0 {
			return false
		}
		*vm.slot(f.SP) = uint64(r)
		f.SP += 8
	case qGetStatic8, qGetStaticU16, qGetStaticS16, qGetStatic32, qGetStatic64:
		var v uint64
		n := uint32(8)
		switch q {
		case qGetStatic8:
			v = uint64(uint32(*(*int8)(vm.at(a))))
		case qGetStaticU16:
			v = uint64(*(*uint16)(vm.at(a)))
		case qGetStaticS16:
			v = uint64(uint32(*(*int16)(vm.at(a))))
		case qGetStatic32:
			v = uint64(atomic.LoadUint32((*uint32)(vm.at(a))))
		default:
			v, n = atomic.LoadUint64(vm.slot(a)), 16
		}
		*vm.slot(f.SP) = v
		f.SP += n
	case qPutStatic64:
		f.SP -= 16
		atomic.StoreUint64(vm.slot(a), *vm.slot(f.SP))
	default:
		f.SP -= 8
		v := *vm.slot(f.SP)
		switch q {
		case qPutStatic8:
			*(*uint8)(vm.at(a)) = uint8(v)
		case qPutStatic16:
			*(*uint16)(vm.at(a)) = uint16(v)
		case qPutStatic32:
			atomic.StoreUint32((*uint32)(vm.at(a)), uint32(v))
		case qPutStaticRef:
			vm.setRefAt(a, Ref(v))
		}
	}
	return true
}
