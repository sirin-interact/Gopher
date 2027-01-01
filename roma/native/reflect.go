package native

import (
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/vm"
)

func registerReflect(m *vm.VM) {
	const c = "java/lang/reflect/Array."
	m.Register(c+"getLength(Ljava/lang/Object;)I", func(t *vm.Thread, a vm.Args) uint64 {
		if isArray(t, a.Ref(0)) {
			return uint64(t.VM.Length(a.Ref(0)))
		}
		return 0
	})
	m.Register(c+"newArray(Ljava/lang/Class;I)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		k := t.Class(a.Ref(0))
		if k == nil {
			return 0
		}
		if k.Prim == 'V' {
			t.Throw("java/lang/IllegalArgumentException", "")
			return 0
		}
		return uint64(t.NewArray(t.VM.ArrayOf(k), int(a.Int(1))))
	})
	m.Register(c+"multiNewArray(Ljava/lang/Class;[I)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		k := t.Class(a.Ref(0))
		if k == nil || a.Ref(1) == 0 {
			if k != nil {
				t.Throw("java/lang/NullPointerException", "")
			}
			return 0
		}
		l := t.VM.Ints(a.Ref(1))
		if len(l) == 0 || k.Prim == 'V' {
			t.Throw("java/lang/IllegalArgumentException", map[bool]string{true: "Empty dimensions array"}[len(l) == 0])
			return 0
		}
		for _, n := range l {
			if n < 0 {
				t.Throw("java/lang/NegativeArraySizeException", fmt.Sprint(n))
				return 0
			}
			k = t.VM.ArrayOf(k)
		}
		return uint64(arrays(t, k, l))
	})
	m.Register(c+"get(Ljava/lang/Object;I)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		v, k, ok := element(t, a.Ref(0), a.Int(1))
		if !ok {
			return 0
		}
		if k == 'L' {
			return v
		}
		return uint64(t.Box(k, v))
	})
	m.Register(c+"set(Ljava/lang/Object;ILjava/lang/Object;)V", func(t *vm.Thread, a vm.Args) uint64 {
		if !isArray(t, a.Ref(0)) || !inside(t, a.Ref(0), a.Int(1)) {
			return 0
		}
		e := t.VM.ClassOf(a.Ref(0)).Elem
		if e.Prim == 0 {
			if v := a.Ref(2); v != 0 && !t.VM.ClassOf(v).Is(e) {
				t.Throw("java/lang/IllegalArgumentException", "array element type mismatch")
				return 0
			}
			t.VM.SetElem(a.Ref(0), int(a.Int(1)), a.Ref(2))
			return 0
		}
		v, k := t.Unbox(a.Ref(2))
		if v, ok := widen(v, k, e.Prim); ok {
			store(t.VM, a.Ref(0), int(a.Int(1)), e.Prim, v)
			return 0
		}
		t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
		return 0
	})

	m.Register(c+"getBoolean(Ljava/lang/Object;I)Z", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'Z') })
	m.Register(c+"setBoolean(Ljava/lang/Object;IZ)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'Z') })
	m.Register(c+"getByte(Ljava/lang/Object;I)B", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'B') })
	m.Register(c+"setByte(Ljava/lang/Object;IB)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'B') })
	m.Register(c+"getChar(Ljava/lang/Object;I)C", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'C') })
	m.Register(c+"setChar(Ljava/lang/Object;IC)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'C') })
	m.Register(c+"getShort(Ljava/lang/Object;I)S", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'S') })
	m.Register(c+"setShort(Ljava/lang/Object;IS)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'S') })
	m.Register(c+"getInt(Ljava/lang/Object;I)I", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'I') })
	m.Register(c+"setInt(Ljava/lang/Object;II)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'I') })
	m.Register(c+"getLong(Ljava/lang/Object;I)J", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'J') })
	m.Register(c+"setLong(Ljava/lang/Object;IJ)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'J') })
	m.Register(c+"getFloat(Ljava/lang/Object;I)F", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'F') })
	m.Register(c+"setFloat(Ljava/lang/Object;IF)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'F') })
	m.Register(c+"getDouble(Ljava/lang/Object;I)D", func(t *vm.Thread, a vm.Args) uint64 { return elementAs(t, a, 'D') })
	m.Register(c+"setDouble(Ljava/lang/Object;ID)V", func(t *vm.Thread, a vm.Args) uint64 { return setElementAs(t, a, 'D') })

	const p = "jdk/internal/reflect/ConstantPool."
	pool := func(f func(t *vm.Thread, k *vm.Class, i uint16) uint64) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			k := t.Class(a.Ref(1))
			if k == nil || k.File == nil || a.Int(2) < 1 || int(a.Int(2)) >= len(k.File.Pool) {
				if k != nil {
					t.Throw("java/lang/IllegalArgumentException", "Constant pool index out of bounds")
				}
				return 0
			}
			return f(t, k, uint16(a.Int(2)))
		}
	}
	number := func(tag uint8) vm.Native {
		return pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 {
			if k.File.Pool.Tag(i) != tag {
				t.Throw("java/lang/IllegalArgumentException", "Wrong type at constant pool index")
				return 0
			}
			return k.File.Pool[i].Bits
		})
	}
	class := pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 {
		if k.File.Pool.Tag(i) != classfile.TagClass {
			t.Throw("java/lang/IllegalArgumentException", "Wrong type at constant pool index")
			return 0
		}
		if d := t.ResolveClass(k, i); d != nil {
			return uint64(d.Mirror)
		}
		return 0
	})
	m.Register(p+"getSize0(Ljava/lang/Object;)I", func(t *vm.Thread, a vm.Args) uint64 {
		if k := t.Class(a.Ref(1)); k != nil && k.File != nil {
			return uint64(len(k.File.Pool))
		}
		return 0
	})
	m.Register(p+"getClassAt0(Ljava/lang/Object;I)Ljava/lang/Class;", class)
	m.Register(p+"getClassAtIfLoaded0(Ljava/lang/Object;I)Ljava/lang/Class;", class)
	m.Register(p+"getIntAt0(Ljava/lang/Object;I)I", number(classfile.TagInteger))
	m.Register(p+"getLongAt0(Ljava/lang/Object;I)J", number(classfile.TagLong))
	m.Register(p+"getFloatAt0(Ljava/lang/Object;I)F", number(classfile.TagFloat))
	m.Register(p+"getDoubleAt0(Ljava/lang/Object;I)D", number(classfile.TagDouble))
	m.Register(p+"getUTF8At0(Ljava/lang/Object;I)Ljava/lang/String;", pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 {
		if k.File.Pool.Tag(i) != classfile.TagUtf8 {
			t.Throw("java/lang/IllegalArgumentException", "Wrong type at constant pool index")
			return 0
		}
		return uint64(t.Intern(k.File.Pool.Utf8(i)))
	}))
	m.Register(p+"getStringAt0(Ljava/lang/Object;I)Ljava/lang/String;", pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 { return uint64(t.Intern(k.File.Pool.Name(i))) }))
	m.Register(p+"getTagAt0(Ljava/lang/Object;I)B", pool(func(_ *vm.Thread, k *vm.Class, i uint16) uint64 { return uint64(k.File.Pool.Tag(i)) }))
	m.Register(p+"getClassRefIndexAt0(Ljava/lang/Object;I)I", pool(func(_ *vm.Thread, k *vm.Class, i uint16) uint64 { return uint64(k.File.Pool[i].A) }))
	m.Register(p+"getNameAndTypeRefIndexAt0(Ljava/lang/Object;I)I", pool(func(_ *vm.Thread, k *vm.Class, i uint16) uint64 { return uint64(k.File.Pool[i].B) }))
	m.Register(p+"getMemberRefInfoAt0(Ljava/lang/Object;I)[Ljava/lang/String;", pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 {
		c, n, d := k.File.Pool.Ref(i)
		return uint64(newStrings(t, []string{c, n, d}))
	}))
	m.Register(p+"getNameAndTypeRefInfoAt0(Ljava/lang/Object;I)[Ljava/lang/String;", pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 {
		n, d := k.File.Pool.NameAndType(i)
		return uint64(newStrings(t, []string{n, d}))
	}))
	field := pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 {
		if f := t.ResolveField(k, i); f != nil {
			return uint64(newField(t, f))
		}
		return 0
	})
	method := pool(func(t *vm.Thread, k *vm.Class, i uint16) uint64 {
		if x := t.ResolveMethod(k, i); x != nil {
			return uint64(newMethod(t, x))
		}
		return 0
	})
	m.Register(p+"getFieldAt0(Ljava/lang/Object;I)Ljava/lang/reflect/Field;", field)
	m.Register(p+"getFieldAtIfLoaded0(Ljava/lang/Object;I)Ljava/lang/reflect/Field;", field)
	m.Register(p+"getMethodAt0(Ljava/lang/Object;I)Ljava/lang/reflect/Member;", method)
	m.Register(p+"getMethodAtIfLoaded0(Ljava/lang/Object;I)Ljava/lang/reflect/Member;", method)

	const r = "jdk/internal/reflect/"
	m.Register(r+"Reflection.getCallerClass()Ljava/lang/Class;", callerClass)
	m.Register(r+"Reflection.getClassAccessFlags(Ljava/lang/Class;)I", func(t *vm.Thread, a vm.Args) uint64 {
		if k := t.Class(a.Ref(0)); k != nil {
			return uint64(k.Access)
		}
		return 0
	})
	m.Register(r+"Reflection.areNestMates(Ljava/lang/Class;Ljava/lang/Class;)Z", func(t *vm.Thread, a vm.Args) uint64 {
		x, y := t.Class(a.Ref(0)), t.Class(a.Ref(1))
		return vm.Bool(x != nil && y != nil && x.Nest(t) == y.Nest(t))
	})
	m.Register(r+"DirectMethodHandleAccessor$NativeAccessor.invoke0(Ljava/lang/reflect/Method;Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		x := executable(t, a.Ref(0))
		if x == nil || !t.Init(x.Class) {
			return 0
		}
		o := a.Ref(1)
		if !x.Static() {
			if o == 0 {
				t.Throw("java/lang/NullPointerException", "")
				return 0
			}
			if !t.VM.ClassOf(o).Is(x.Class) {
				t.Throw("java/lang/IllegalArgumentException", "object is not an instance of declaring class")
				return 0
			}
			if x = t.Select(t.VM.ClassOf(o), x); x == nil {
				return 0
			}
		}
		return uint64(invoke(t, x, o, a.Ref(2)))
	})
	m.Register(r+"DirectConstructorHandleAccessor$NativeAccessor.newInstance0(Ljava/lang/reflect/Constructor;[Ljava/lang/Object;)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		x := executable(t, a.Ref(0))
		if x == nil {
			return 0
		}
		if x.Class.Access&vm.AccAbstract != 0 {
			t.Throw("java/lang/InstantiationException", x.Class.External())
			return 0
		}
		if !t.Init(x.Class) {
			return 0
		}
		o := t.New(x.Class)
		if o == 0 {
			return 0
		}
		invoke(t, x, o, a.Ref(1))
		if t.Exception() != 0 {
			return 0
		}
		return uint64(o)
	})
	m.Register("java/lang/reflect/Executable.getParameters0()[Ljava/lang/reflect/Parameter;", parameters)
	m.Register("java/lang/reflect/Executable.getTypeAnnotationBytes0()[B", func(t *vm.Thread, a vm.Args) uint64 {
		if x := executable(t, a.Ref(0)); x != nil {
			return uint64(newBytes(t, x.Info.TypeAnnotations))
		}
		return 0
	})
	m.Register("java/lang/reflect/Field.getTypeAnnotationBytes0()[B", func(t *vm.Thread, a vm.Args) uint64 {
		if f := reflected(t, a.Ref(0)); f != nil {
			return uint64(newBytes(t, f.Info.TypeAnnotations))
		}
		return 0
	})
}

func isArray(t *vm.Thread, r vm.Ref) bool {
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return false
	}
	if t.VM.ClassOf(r).Elem == nil {
		t.Throw("java/lang/IllegalArgumentException", "Argument is not an array")
		return false
	}
	return true
}

func inside(t *vm.Thread, r vm.Ref, i int32) bool {
	if n := t.VM.Length(r); i < 0 || int(i) >= n {
		t.Throw("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("Index %d out of bounds for length %d", i, n))
		return false
	}
	return true
}

func arrays(t *vm.Thread, k *vm.Class, l []int32) vm.Ref {
	r := t.NewArray(k, int(l[0]))
	if r == 0 || len(l) == 1 {
		return r
	}
	for i := range int(l[0]) {
		e := arrays(t, k.Elem, l[1:])
		if e == 0 {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return r
}

// element reads an element as the bits of a slot with the letter of its type, L for all references.
func element(t *vm.Thread, r vm.Ref, i int32) (v uint64, kind byte, ok bool) {
	if !isArray(t, r) || !inside(t, r, i) {
		return 0, 0, false
	}
	m := t.VM
	switch e := m.ClassOf(r).Elem; e.Prim {
	case 0:
		return uint64(m.Elem(r, int(i))), 'L', true
	case 'Z', 'B':
		return vm.Int(int32(int8(m.Bytes(r)[i]))), e.Prim, true
	case 'C':
		return uint64(m.Chars(r)[i]), 'C', true
	case 'S':
		return vm.Int(int32(int16(m.Chars(r)[i]))), 'S', true
	case 'J', 'D':
		return uint64(m.Longs(r)[i]), e.Prim, true
	default:
		return vm.Int(m.Ints(r)[i]), e.Prim, true
	}
}

func store(m *vm.VM, r vm.Ref, i int, kind byte, v uint64) {
	switch kind {
	case 'Z', 'B':
		m.Bytes(r)[i] = byte(v)
	case 'C', 'S':
		m.Chars(r)[i] = uint16(v)
	case 'J', 'D':
		m.Longs(r)[i] = int64(v)
	default:
		m.Ints(r)[i] = int32(v)
	}
}

func elementAs(t *vm.Thread, a vm.Args, want byte) uint64 {
	v, k, ok := element(t, a.Ref(0), a.Int(1))
	if !ok {
		return 0
	}
	if v, ok = widen(v, k, want); !ok {
		t.Throw("java/lang/IllegalArgumentException", "Argument is not an array of primitive type")
	}
	return v
}

func setElementAs(t *vm.Thread, a vm.Args, from byte) uint64 {
	if !isArray(t, a.Ref(0)) || !inside(t, a.Ref(0), a.Int(1)) {
		return 0
	}
	e := t.VM.ClassOf(a.Ref(0)).Elem
	v, ok := widen(a.Raw(2), from, e.Prim)
	if !ok {
		t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
		return 0
	}
	store(t.VM, a.Ref(0), int(a.Int(1)), e.Prim, v)
	return 0
}

// widen converts a primitive value as an assignment would, 5.1.2 of the language specification.
func widen(v uint64, from, to byte) (uint64, bool) {
	if from == to && from != 0 {
		return v, true
	}
	var i int64
	switch from {
	case 'B', 'S', 'C', 'I':
		i = int64(int32(v))
	case 'J':
		i = int64(v)
	case 'F':
		if to == 'D' {
			return math.Float64bits(float64(math.Float32frombits(uint32(v)))), true
		}
		return 0, false
	default:
		return 0, false
	}
	switch to {
	case 'S':
		return vm.Int(int32(i)), from == 'B'
	case 'I':
		return vm.Int(int32(i)), from != 'J'
	case 'J':
		return uint64(i), true
	case 'F':
		return uint64(math.Float32bits(float32(i))), true
	case 'D':
		return math.Float64bits(float64(i)), true
	}
	return 0, false
}

// executable returns the method behind a java.lang.reflect.Method or Constructor.
func executable(t *vm.Thread, r vm.Ref) *vm.Method {
	m := t.VM
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return nil
	}
	k := m.ClassOf(r)
	c := m.OfMirror(m.Ref(r, k.FindField("clazz", "Ljava/lang/Class;").Offset))
	return c.Methods[m.Int(r, k.FindField("slot", "I").Offset)]
}

// invoke calls a method with boxed arguments and boxes its result. What the method throws comes wrapped in an InvocationTargetException.
func invoke(t *vm.Thread, x *vm.Method, o, args vm.Ref) vm.Ref {
	m := t.VM
	params, ret := classfile.Params(x.Desc)
	n := 0
	if args != 0 {
		n = m.Length(args)
	}
	if n != len(params) {
		t.Throw("java/lang/IllegalArgumentException", fmt.Sprintf("wrong number of arguments: %d expected: %d", n, len(params)))
		return 0
	}
	l := make([]uint64, 0, x.Args)
	if !x.Static() {
		l = append(l, uint64(o))
	}
	for i, p := range params {
		e := m.Elem(args, i)
		if p[0] == 'L' || p[0] == '[' {
			c := t.TypeClass(x.Class.Loader, p)
			if c == nil {
				return 0
			}
			if e != 0 && !m.ClassOf(e).Is(c) {
				t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
				return 0
			}
			l = append(l, uint64(e))
			continue
		}
		v, k := t.Unbox(e)
		v, ok := widen(v, k, p[0])
		if !ok {
			t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
			return 0
		}
		if l = append(l, v); p[0] == 'J' || p[0] == 'D' {
			l = append(l, 0)
		}
	}
	v := t.Invoke(x, l...)
	if e := t.Catch(); e != 0 {
		t.Hold(e)
		c := t.LoadClass(m.Boot, "java/lang/reflect/InvocationTargetException")
		if c == nil {
			return 0
		}
		if w := t.Construct(c, "(Ljava/lang/Throwable;)V", uint64(e)); w != 0 {
			t.ThrowRef(w)
		}
		return 0
	}
	switch ret[0] {
	case 'V':
		return 0
	case 'L', '[':
		t.Hold(vm.Ref(v))
		return vm.Ref(v)
	}
	return t.Box(ret[0], v)
}

// callerClass is the class that has called the method that asks, 0 being Reflection itself, without frames of reflection.
func callerClass(t *vm.Thread, _ vm.Args) uint64 {
	n, r := 0, vm.Ref(0)
	t.Frames(func(x *vm.Method, _ int32) bool {
		n++
		if n <= 2 { // this native method and who asks
			return true
		}
		if x.IsHidden() || x.Class.Name == "java/lang/reflect/Method" && x.Name == "invoke" || x.Class.Package() == "jdk/internal/reflect" && x.Class.Loader.Object == 0 {
			return true
		}
		r = x.Class.Mirror
		return false
	})
	return uint64(r)
}

func parameters(t *vm.Thread, a vm.Args) uint64 {
	x := executable(t, a.Ref(0))
	if x == nil || x.Info.Parameters == nil {
		return 0
	}
	c := t.LoadClass(t.VM.Boot, "java/lang/reflect/Parameter")
	if c == nil {
		return 0
	}
	r := t.NewArray(t.VM.ArrayOf(c), len(x.Info.Parameters))
	if r == 0 {
		return 0
	}
	for i, p := range x.Info.Parameters {
		e := t.Construct(c, "(Ljava/lang/String;ILjava/lang/reflect/Executable;I)V", uint64(newText(t, p.Name)), uint64(p.Access), uint64(a.Ref(0)), uint64(i))
		if e == 0 {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return uint64(r)
}
