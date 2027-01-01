package native

import (
	"strings"

	"github.com/sirin-interact/gopher/roma/vm"
)

// Flags of a MemberName, from the constants of MethodHandleNatives.
const (
	memberMethod      = 1 << 16
	memberConstructor = 1 << 17
	memberField       = 1 << 18
	memberTrusted     = 1 << 21 // a final field that nobody can write
	memberKindShift   = 24

	refGetField   = 1
	refPutField   = 3
	refInvokeVirt = 5
	refStatic     = 6
	refSpecial    = 7
	refInterface  = 9
)

func registerHandles(m *vm.VM) {
	const c = "java/lang/invoke/MethodHandleNatives."
	m.Register(c+"init(Ljava/lang/invoke/MemberName;Ljava/lang/Object;)V", initMember)
	m.Register(c+"expand(Ljava/lang/invoke/MemberName;)V", expandMember)
	m.Register(c+"resolve(Ljava/lang/invoke/MemberName;Ljava/lang/Class;IZ)Ljava/lang/invoke/MemberName;", resolveMember)
	m.Register(c+"objectFieldOffset(Ljava/lang/invoke/MemberName;)J", func(t *vm.Thread, a vm.Args) uint64 {
		if f := fieldOf(t, a.Ref(0)); f != nil {
			return uint64(f.Offset)
		}
		return 0
	})
	m.Register(c+"staticFieldOffset(Ljava/lang/invoke/MemberName;)J", func(t *vm.Thread, a vm.Args) uint64 {
		if f := fieldOf(t, a.Ref(0)); f != nil {
			return vm.Long(t.VM.StaticOffset(f))
		}
		return 0
	})
	m.Register(c+"staticFieldBase(Ljava/lang/invoke/MemberName;)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		if f := fieldOf(t, a.Ref(0)); f != nil {
			return uint64(f.Class.Mirror)
		}
		return 0
	})
	m.Register(c+"getMemberVMInfo(Ljava/lang/invoke/MemberName;)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		r := t.NewArray(t.VM.ArrayOf(t.VM.Well.Object), 2)
		if r == 0 {
			return 0
		}
		n := int64(-1)
		x := a.Ref(0)
		if k := t.VM.Int(a.Ref(0), t.VM.Well.MemberTarget); k > 0 {
			n = int64(t.VM.Method(uint32(k)).VIndex)
		} else if f := fieldOf(t, a.Ref(0)); f != nil {
			n, x = int64(f.Offset), f.Class.Mirror
		} else {
			return 0
		}
		b := t.Box('J', uint64(n))
		t.VM.SetElem(r, 0, b)
		t.VM.SetElem(r, 1, x)
		return uint64(r)
	})
	target := func(t *vm.Thread, a vm.Args) uint64 {
		if a.Ref(0) == 0 {
			t.Throw("java/lang/NullPointerException", "")
			return 0
		}
		f := t.VM.ClassOf(a.Ref(0)).FindField("target", "Ljava/lang/invoke/MethodHandle;")
		t.VM.SetRef(a.Ref(0), f.Offset, a.Ref(1))
		return 0
	}
	m.Register(c+"setCallSiteTargetNormal(Ljava/lang/invoke/CallSite;Ljava/lang/invoke/MethodHandle;)V", target)
	m.Register(c+"setCallSiteTargetVolatile(Ljava/lang/invoke/CallSite;Ljava/lang/invoke/MethodHandle;)V", target)
	m.Register(c+"getNamedCon(I[Ljava/lang/Object;)I", func(*vm.Thread, vm.Args) uint64 { return 0 }) // nothing to compare
	m.Register(c+"copyOutBootstrapArguments(Ljava/lang/Class;[III[Ljava/lang/Object;IZLjava/lang/Object;)V", unsupported)
	// These are only reached through reflection, which the documentation forbids.
	for _, n := range []string{"invokeExact", "invoke", "invokeBasic", "linkToStatic", "linkToSpecial", "linkToVirtual", "linkToInterface", "linkToNative"} {
		m.Register("java/lang/invoke/MethodHandle."+n+"([Ljava/lang/Object;)Ljava/lang/Object;", unsupported)
	}
	for _, n := range strings.Fields("get set getVolatile setVolatile getOpaque setOpaque getAcquire setRelease compareAndSet compareAndExchange compareAndExchangeAcquire compareAndExchangeRelease weakCompareAndSetPlain weakCompareAndSet weakCompareAndSetAcquire weakCompareAndSetRelease getAndSet getAndSetAcquire getAndSetRelease getAndAdd getAndAddAcquire getAndAddRelease getAndBitwiseOr getAndBitwiseOrAcquire getAndBitwiseOrRelease getAndBitwiseAnd getAndBitwiseAndAcquire getAndBitwiseAndRelease getAndBitwiseXor getAndBitwiseXorAcquire getAndBitwiseXorRelease") {
		for _, r := range []string{"Ljava/lang/Object;", "V", "Z"} {
			m.Register("java/lang/invoke/VarHandle."+n+"([Ljava/lang/Object;)"+r, unsupported)
		}
	}
}

// fieldOf returns the field of a resolved MemberName. Its target is the place of the field in its class, counted down from -1.
func fieldOf(t *vm.Thread, n vm.Ref) *vm.Field {
	m, w := t.VM, &t.VM.Well
	k := m.Int(n, w.MemberTarget)
	if k >= 0 || m.Ref(n, w.MemberClass) == 0 {
		t.Throw("java/lang/InternalError", "the member name is no resolved field")
		return nil
	}
	return m.OfMirror(m.Ref(n, w.MemberClass)).Fields[-k-1]
}

func setField(t *vm.Thread, n vm.Ref, f *vm.Field, setter bool) {
	m, w := t.VM, &t.VM.Well
	kind := int32(refGetField)
	if f.Static() {
		kind++
	}
	if setter {
		kind += refPutField - refGetField
	}
	flags := int32(f.Access) | memberField | kind<<memberKindShift
	if f.Access&vm.AccFinal != 0 && (f.Static() || f.Class.Hidden || f.Class.File.IsRecord) {
		flags |= memberTrusted
	}
	m.SetInt(n, w.MemberFlags, flags)
	m.SetInt(n, w.MemberTarget, int32(-f.Slot-1))
	m.SetRef(n, w.MemberClass, f.Class.Mirror)
}

// initMember fills a MemberName from a Method, Constructor or Field of the reflection.
func initMember(t *vm.Thread, a vm.Args) uint64 {
	n, r := a.Ref(0), a.Ref(1)
	if n == 0 || r == 0 {
		t.Throw("java/lang/InternalError", "init of null")
		return 0
	}
	m := t.VM
	k := m.ClassOf(r)
	c := m.OfMirror(m.Ref(r, k.FindField("clazz", "Ljava/lang/Class;").Offset))
	slot := m.Int(r, k.FindField("slot", "I").Offset)
	switch k.Name {
	case "java/lang/reflect/Field":
		if !t.Link(c) {
			return 0
		}
		setField(t, n, c.Fields[slot], false)
	case "java/lang/reflect/Method", "java/lang/reflect/Constructor":
		if !t.Link(c) {
			return 0
		}
		x := c.Methods[slot]
		kind := int32(refInvokeVirt)
		switch {
		case x.Static():
			kind = refStatic
		case x.Name == "<init>":
			kind = refSpecial
		case c.IsInterface():
			kind = refInterface
		case x.Access&(vm.AccPrivate|vm.AccFinal) != 0 || c.Access&vm.AccFinal != 0:
			kind = refSpecial
		}
		t.Member(n, x, kind)
	default:
		t.Throw("java/lang/InternalError", "unrecognized type "+k.External())
	}
	return 0
}

func expandMember(t *vm.Thread, a vm.Args) uint64 {
	m, w, n := t.VM, &t.VM.Well, a.Ref(0)
	name, desc := "", ""
	if k := m.Int(n, w.MemberTarget); k > 0 {
		x := m.Method(uint32(k))
		name, desc = x.Name, x.Desc
		if m.Ref(n, w.MemberClass) == 0 {
			m.SetRef(n, w.MemberClass, x.Class.Mirror)
		}
	} else if f := fieldOf(t, n); f != nil {
		name, desc = f.Name, f.Desc
	} else {
		return 0
	}
	if m.Ref(n, w.MemberNameField) == 0 {
		m.SetRef(n, w.MemberNameField, t.Intern(name))
	}
	if m.Ref(n, w.MemberType) == 0 {
		if desc[0] == '(' {
			m.SetRef(n, w.MemberType, t.NewString(desc))
		} else if c := t.TypeClass(m.OfMirror(m.Ref(n, w.MemberClass)).Loader, desc); c != nil {
			m.SetRef(n, w.MemberType, c.Mirror)
		}
	}
	return 0
}

// descriptor of a MethodType, a Class or a String.
func descriptor(m *vm.VM, r vm.Ref) string {
	w := &m.Well
	switch m.ClassOf(r) {
	case w.MethodType:
		var b strings.Builder
		b.WriteByte('(')
		p := m.Ref(r, w.TypeParams)
		for i := range m.Length(p) {
			b.WriteString(m.OfMirror(m.Elem(p, i)).Descriptor())
		}
		b.WriteByte(')')
		b.WriteString(m.OfMirror(m.Ref(r, w.TypeReturn)).Descriptor())
		return b.String()
	case w.Class:
		return m.OfMirror(r).Descriptor()
	}
	return m.Text(r)
}

func resolveMember(t *vm.Thread, a vm.Args) uint64 {
	m, w, n := t.VM, &t.VM.Well, a.Ref(0)
	if n == 0 {
		t.Throw("java/lang/InternalError", "nothing to resolve")
		return 0
	}
	if m.Int(n, w.MemberTarget) != 0 {
		return uint64(n)
	}
	cr, nr, tr := m.Ref(n, w.MemberClass), m.Ref(n, w.MemberNameField), m.Ref(n, w.MemberType)
	if cr == 0 || nr == 0 || tr == 0 {
		t.Throw("java/lang/IllegalArgumentException", "nothing to resolve")
		return 0
	}
	flags := m.Int(n, w.MemberFlags)
	kind := flags >> memberKindShift & 15
	c, name, desc := m.OfMirror(cr), m.Text(nr), descriptor(m, tr)
	if c.Prim != 0 || !t.Link(c) {
		if t.Exception() == 0 {
			t.Throw("java/lang/InternalError", "a primitive type has no members")
		}
		return 0
	}
	speculative := a.Bool(3)
	if flags&memberField != 0 {
		f := c.FindField(name, desc)
		if f == nil {
			if !speculative {
				t.Throw("java/lang/NoSuchFieldError", name)
			}
			return 0
		}
		setField(t, n, f, kind >= refPutField)
		return uint64(n)
	}
	k := c.FindMethod(name, desc)
	if k != nil && k.Intrinsic != 0 {
		k = t.Polymorphic(k, desc)
	}
	if k == nil || k.Static() != (kind == refStatic) {
		if !speculative {
			if k == nil {
				t.Throw("java/lang/NoSuchMethodError", "'"+c.External()+"."+name+desc+"'")
			} else {
				t.Throw("java/lang/IncompatibleClassChangeError", "method "+k.String()+" is not of the expected kind")
			}
		}
		return 0
	}
	if !t.Member(n, k, kind) {
		return 0
	}
	return uint64(n)
}
