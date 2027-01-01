package vm

import (
	"strings"

	"github.com/sirin-interact/gopher/roma/classfile"
)

// Kinds of Method.Intrinsic. Those from intrinsicLinked on are called through an adapter that the library makes for each call.
const (
	invokeBasic = iota + 1
	linkToStatic
	linkToSpecial
	linkToVirtual
	linkToInterface
	linkToNative
	intrinsicLinked
)

// intrinsic recognises the signature polymorphic methods of 2.9.3 and those that only the library uses.
func intrinsic(m *Method) uint8 {
	if m.Access&AccNative == 0 || m.Class.Loader.Object != 0 {
		return 0
	}
	switch m.Class.Name {
	case "java/lang/invoke/MethodHandle":
		switch m.Name {
		case "invokeBasic":
			return invokeBasic
		case "linkToStatic":
			return linkToStatic
		case "linkToSpecial":
			return linkToSpecial
		case "linkToVirtual":
			return linkToVirtual
		case "linkToInterface":
			return linkToInterface
		case "linkToNative":
			return linkToNative
		case "invoke", "invokeExact":
			return intrinsicLinked
		}
	case "java/lang/invoke/VarHandle":
		if strings.HasPrefix(m.Desc, "([Ljava/lang/Object;)") {
			return intrinsicLinked
		}
	}
	return 0
}

type polyKey struct {
	m    *Method
	desc string
}

// polymorphic returns the form of a signature polymorphic method that is called with desc.
func (t *Thread) polymorphic(m *Method, desc string) *Method {
	vm := t.VM
	vm.linking.Lock()
	k := vm.polymorphic[polyKey{m, desc}]
	vm.linking.Unlock()
	if k != nil {
		return k
	}
	k = &Method{Class: m.Class, Name: m.Name, Desc: desc, Access: m.Access, Slot: m.Slot, Info: m.Info, Ret: classfile.ReturnKind(desc), VIndex: -1, Intrinsic: m.Intrinsic}
	k.Args = uint16(classfile.ArgSlots(desc))
	if !m.Static() {
		k.Args++
	}
	vm.addMethods(k)
	vm.linking.Lock()
	defer vm.linking.Unlock()
	if old := vm.polymorphic[polyKey{m, desc}]; old != nil {
		return old
	}
	if vm.polymorphic == nil {
		vm.polymorphic = map[polyKey]*Method{}
	}
	vm.polymorphic[polyKey{m, desc}] = k
	return k
}

// redirect finds what a call of invokeBasic or linkTo runs, and where its arguments end. Nil when an exception is pending.
func (t *Thread) redirect(m *Method, sp uint32) (*Method, uint32) {
	vm, w := t.VM, &t.VM.Well
	first := sp - uint32(m.Args)*8
	t.sp = sp
	if m.Intrinsic == invokeBasic {
		h := Ref(*vm.slot(first))
		if h == 0 {
			t.Throw("java/lang/NullPointerException", "")
			return nil, 0
		}
		form := vm.Ref(h, w.HandleForm)
		if form != 0 {
			if e := vm.Ref(form, w.FormEntry); e != 0 {
				if id := vm.Int(e, w.MemberTarget); id != 0 {
					return vm.Method(uint32(id)), sp
				}
			}
		}
		t.Throw("java/lang/InternalError", "a method handle without code")
		return nil, 0
	}
	if m.Intrinsic > linkToInterface {
		t.Throw("java/lang/UnsupportedOperationException", m.Class.External()+"."+m.Name+" cannot be invoked reflectively")
		return nil, 0
	}
	sp -= 8
	n := Ref(*vm.slot(sp))
	if n == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return nil, 0
	}
	k := vm.Method(uint32(vm.Int(n, w.MemberTarget)))
	if k == nil {
		t.Throw("java/lang/InternalError", "a member name without method")
		return nil, 0
	}
	if m.Intrinsic == linkToStatic {
		if !k.Class.Ready() && !t.Init(k.Class) {
			return nil, 0
		}
		return k, sp
	}
	r := Ref(*vm.slot(first))
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return nil, 0
	}
	switch {
	case m.Intrinsic == linkToSpecial || k.Access&AccPrivate != 0:
	case k.Class.IsInterface():
		c := vm.ClassOf(r)
		s := c.Interface(k.ID)
		if s == nil {
			if s = t.SelectInterface(c, k); s == nil {
				return nil, 0
			}
		}
		k = s
	case k.VIndex >= 0:
		k = vm.ClassOf(r).VTable[k.VIndex]
	}
	return k, sp
}

// MethodType returns the java.lang.invoke.MethodType of a descriptor.
func (t *Thread) MethodType(l *Loader, desc string) Ref {
	n := len(t.held)
	defer func() { t.held = t.held[:n] }()
	params, ret := classfile.Params(desc)
	r := t.TypeClass(l, ret)
	if r == nil {
		return 0
	}
	a := t.NewArray(t.arrayOf(t.VM.Well.Class), len(params))
	if a == 0 {
		return 0
	}
	t.held = append(t.held, a)
	for i, p := range params {
		c := t.TypeClass(l, p)
		if c == nil {
			return 0
		}
		t.VM.SetElem(a, i, c.Mirror)
	}
	return Ref(t.natives("findMethodHandleType", "(Ljava/lang/Class;[Ljava/lang/Class;)Ljava/lang/invoke/MethodType;", uint64(r.Mirror), uint64(a)))
}

// natives calls a method of MethodHandleNatives.
func (t *Thread) natives(name, desc string, args ...uint64) uint64 {
	c := t.LoadClass(t.VM.Boot, "java/lang/invoke/MethodHandleNatives")
	if c == nil {
		return 0
	}
	return t.Call(c, name, desc, args...)
}

// methodHandle makes the handle of a constant, 5.4.3.5.
func (t *Thread) methodHandle(c *Class, e *classfile.Entry) Ref {
	p := &c.File.Pool[e.B]
	d := t.ResolveClass(c, p.A)
	if d == nil {
		return 0
	}
	n := len(t.held)
	defer func() { t.held = t.held[:n] }()
	name, desc := c.File.Pool.NameAndType(p.B)
	var typ Ref
	if e.A <= 4 {
		k := t.TypeClass(c.Loader, desc)
		if k == nil {
			return 0
		}
		typ = k.Mirror
	} else if typ = t.MethodType(c.Loader, desc); typ == 0 {
		return 0
	}
	t.held = append(t.held, typ)
	s := t.Intern(name)
	if s == 0 {
		return 0
	}
	return Ref(t.natives("linkMethodHandleConstant", "(Ljava/lang/Class;ILjava/lang/Class;Ljava/lang/String;Ljava/lang/Object;)Ljava/lang/invoke/MethodHandle;",
		uint64(c.Mirror), uint64(e.A), uint64(d.Mirror), uint64(s), uint64(typ)))
}

// bootstrap resolves the method and the arguments of a dynamic constant or call site. What it returns is in t.held.
func (t *Thread) bootstrap(c *Class, e *classfile.Entry) (method, name, args Ref) {
	b := &c.File.Bootstraps[e.A]
	v, _, ok := t.ResolveConstant(c, b.Method)
	if !ok {
		return 0, 0, 0
	}
	method = Ref(v)
	n, _ := c.File.Pool.NameAndType(e.B)
	if name = t.Intern(n); name == 0 {
		return 0, 0, 0
	}
	if len(b.Args) == 0 {
		return method, name, 0
	}
	a := t.NewArray(t.arrayOf(t.VM.Well.Object), len(b.Args))
	if a == 0 {
		return 0, 0, 0
	}
	t.held = append(t.held, a)
	for i, k := range b.Args {
		v, ref, ok := t.ResolveConstant(c, k)
		if !ok {
			return 0, 0, 0
		}
		r := Ref(v)
		if !ref {
			kind := map[uint8]byte{classfile.TagInteger: 'I', classfile.TagFloat: 'F', classfile.TagLong: 'J', classfile.TagDouble: 'D'}[c.File.Pool[k].Tag]
			if kind == 0 {
				kind = dynamicType(c, &c.File.Pool[k])[0]
			}
			if r = t.Box(kind, v); r == 0 {
				return 0, 0, 0
			}
		}
		if len(b.Args) == 1 {
			t.held = append(t.held, r)
			return method, name, r
		}
		t.VM.SetElem(a, i, r)
	}
	return method, name, a
}

var boxes = [256]struct{ class, method, desc string }{
	'Z': {"java/lang/Boolean", "booleanValue", "Z"}, 'B': {"java/lang/Byte", "byteValue", "B"}, 'C': {"java/lang/Character", "charValue", "C"},
	'S': {"java/lang/Short", "shortValue", "S"}, 'I': {"java/lang/Integer", "intValue", "I"}, 'J': {"java/lang/Long", "longValue", "J"},
	'F': {"java/lang/Float", "floatValue", "F"}, 'D': {"java/lang/Double", "doubleValue", "D"},
}

// Box makes the object for a primitive value, as valueOf of its class does. kind is the letter of its type.
func (t *Thread) Box(kind byte, v uint64) Ref {
	b := &boxes[kind]
	c := t.LoadClass(t.VM.Boot, b.class)
	if c == nil {
		return 0
	}
	d := "(" + b.desc + ")L" + b.class + ";"
	if kind == 'J' || kind == 'D' {
		return Ref(t.Call(c, "valueOf", d, v, 0))
	}
	return Ref(t.Call(c, "valueOf", d, v))
}

// Unbox returns the value of a box and the letter of its type, 0 when r is none.
func (t *Thread) Unbox(r Ref) (v uint64, kind byte) {
	if r == 0 {
		return 0, 0
	}
	c := t.VM.ClassOf(r)
	if !strings.HasPrefix(c.Name, "java/lang/") || c.Loader.Object != 0 {
		return 0, 0
	}
	for _, k := range "ZBCSIJFD" {
		if boxes[k].class != c.Name {
			continue
		}
		o := c.offset("value")
		switch k {
		case 'Z', 'B':
			return uint64(uint32(t.VM.Byte(r, o))), byte(k)
		case 'C':
			return uint64(uint16(t.VM.Short(r, o))), 'C'
		case 'S':
			return uint64(uint32(t.VM.Short(r, o))), 'S'
		case 'J', 'D':
			return uint64(t.VM.Long(r, o)), byte(k)
		}
		return uint64(uint32(t.VM.Int(r, o))), byte(k)
	}
	return 0, 0
}

// dynamic computes a dynamic constant, 5.4.3.6.
func (t *Thread) dynamic(c *Class, e *classfile.Entry) uint64 {
	n := len(t.held)
	defer func() { t.held = t.held[:n] }()
	method, name, args := t.bootstrap(c, e)
	if method == 0 {
		return 0
	}
	desc := dynamicType(c, e)
	k := t.TypeClass(c.Loader, desc)
	if k == nil {
		return 0
	}
	r := Ref(t.natives("linkDynamicConstant", "(Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;",
		uint64(c.Mirror), uint64(method), uint64(name), uint64(k.Mirror), uint64(args)))
	if t.exc != 0 {
		t.bootstrapFailed()
		return 0
	}
	if isRef(desc) {
		return uint64(r)
	}
	v, _ := t.Unbox(r)
	return v
}

// bootstrapFailed wraps what is no Error, 5.4.3.6.
func (t *Thread) bootstrapFailed() {
	e := t.Catch()
	n := len(t.held)
	t.held = append(t.held, e)
	if c := t.LoadClass(t.VM.Boot, "java/lang/Error"); c != nil && t.VM.ClassOf(e).Is(c) {
		t.exc = e
	} else {
		t.ThrowCause("java/lang/BootstrapMethodError", "bootstrap method initialization exception", e)
	}
	t.held = t.held[:n]
}

// adapter is what linkMethod and linkCallSite return: the method to run, and the object that it gets behind the arguments.
func (t *Thread) adapter(member, box Ref) (*Method, Ref) {
	if t.exc != 0 {
		return nil, 0
	}
	m := (*Method)(nil)
	if member != 0 {
		m = t.VM.Method(uint32(t.VM.Int(member, t.VM.Well.MemberTarget)))
	}
	if m == nil {
		t.Throw("java/lang/LinkageError", "no method is linked")
		return nil, 0
	}
	x := t.VM.Elem(box, 0)
	t.VM.linking.Lock()
	t.VM.roots = append(t.VM.roots, member, x)
	t.VM.linking.Unlock()
	return m, x
}

// linkAdapter prepares a call of invokeExact, invoke or a method of VarHandle.
func (t *Thread) linkAdapter(f *Frame, c *Class, i uint16, m *Method, again func(uint16, uint16, uint32) bool) bool {
	n := len(t.held)
	defer func() { t.held = t.held[:n] }()
	typ := t.MethodType(c.Loader, m.Desc)
	if typ == 0 {
		return false
	}
	t.held = append(t.held, typ)
	box := t.NewArray(t.arrayOf(t.VM.Well.Object), 1)
	name := t.Intern(m.Name)
	if box == 0 || name == 0 {
		return false
	}
	t.held = append(t.held, box)
	r := Ref(t.natives("linkMethod", "(Ljava/lang/Class;ILjava/lang/Class;Ljava/lang/String;Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/invoke/MemberName;",
		uint64(c.Mirror), 5, uint64(m.Class.Mirror), uint64(name), uint64(typ), uint64(box)))
	k, x := t.adapter(r, box)
	if k == nil {
		return false
	}
	return again(qInvokeHandle, m.Args, t.site(k, x))
}

// linkSite prepares an invokedynamic. Each instruction has a call site of its own.
func (t *Thread) linkSite(f *Frame, c *Class, i uint16, again func(uint16, uint16, uint32) bool) bool {
	code, pc := f.Code, f.PC
	t.VM.linking.Lock()
	e := code.failed[pc]
	t.VM.linking.Unlock()
	if e != 0 {
		t.exc = e
		return false
	}
	n := len(t.held)
	defer func() { t.held = t.held[:n] }()
	k, x := t.callSite(c, &c.File.Pool[i])
	if k == nil {
		t.VM.linking.Lock()
		if code.failed == nil {
			code.failed = map[int32]Ref{}
		}
		code.failed[pc] = t.exc
		t.VM.roots = append(t.VM.roots, t.exc)
		t.VM.linking.Unlock()
		return false
	}
	_, desc := c.File.Pool.NameAndType(c.File.Pool[i].B)
	return again(qInvokeHandle, uint16(classfile.ArgSlots(desc)), t.site(k, x))
}

func (t *Thread) callSite(c *Class, e *classfile.Entry) (*Method, Ref) {
	method, name, args := t.bootstrap(c, e)
	if method == 0 {
		return nil, 0
	}
	typ := t.MethodType(c.Loader, dynamicType(c, e))
	if typ == 0 {
		return nil, 0
	}
	t.held = append(t.held, typ)
	box := t.NewArray(t.arrayOf(t.VM.Well.Object), 1)
	if box == 0 {
		return nil, 0
	}
	t.held = append(t.held, box)
	r := Ref(t.natives("linkCallSite", "(Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/invoke/MemberName;",
		uint64(c.Mirror), uint64(method), uint64(name), uint64(typ), uint64(args), uint64(box)))
	if t.exc != 0 {
		t.bootstrapFailed()
		return nil, 0
	}
	return t.adapter(r, box)
}

// Site is a linked call: the adapter and what it gets behind the arguments, 0 for nothing.
type Site struct {
	M        *Method
	Appendix Ref
}

func (t *Thread) site(m *Method, x Ref) uint32 {
	t.VM.linking.Lock()
	defer t.VM.linking.Unlock()
	l := append(*t.VM.sites.Load(), Site{m, x})
	t.VM.sites.Store(&l)
	return uint32(len(l) - 1)
}

// Member makes a MemberName point to a method, and fills what the library reads. kind is the kind of reference.
func (t *Thread) Member(n Ref, m *Method, kind int32) bool {
	vm, w := t.VM, &t.VM.Well
	r := t.New(w.ResolvedMethodName)
	if r == 0 {
		return false
	}
	vm.SetRef(r, w.ResolvedHolder, m.Class.Mirror)
	vm.SetInt(r, w.ResolvedTarget, int32(m.ID))
	flags := int32(m.Access) | 1<<16
	if m.Name == "<init>" {
		flags = int32(m.Access) | 1<<17
	}
	if m.Info != nil && m.Info.CallerSensitive {
		flags |= 1 << 20
	}
	if m.Info != nil && m.Info.Hidden {
		flags |= 1 << 22
	}
	vm.SetInt(n, w.MemberFlags, flags|kind<<24)
	vm.SetRef(n, w.MemberMethod, r)
	vm.SetInt(n, w.MemberTarget, int32(m.ID))
	vm.SetRef(n, w.MemberClass, m.Class.Mirror)
	return true
}
