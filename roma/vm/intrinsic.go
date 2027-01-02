package vm

import (
	"runtime"
	"strings"

	"github.com/sirin-interact/gopher/roma/heap"
	w "github.com/sirin-interact/gopher/roma/wasm"
)

// intrinsics are methods that the compiler writes itself. Arguments begin at the operand base; the function pushes the result. It reports
// false when it does not want this call after all, before it has written anything.
var intrinsics = map[string]func(e *emitter, b *block, i int32, base int) bool{}

// unary makes an intrinsic of one argument of a kind.
func unary(k byte, ops ...byte) func(*emitter, *block, int32, int) bool {
	return func(e *emitter, _ *block, _ int32, base int) bool {
		e.c.Get(e.operand(base, k))
		e.c.Op(ops...)
		return true
	}
}

func init() {
	i := intrinsics
	for _, c := range []string{"java/lang/Math.", "java/lang/StrictMath."} {
		i[c+"sqrt(D)D"] = unary(kindDouble, w.F64Sqrt)
		i[c+"abs(D)D"] = unary(kindDouble, w.F64Abs)
		i[c+"abs(F)F"] = unary(kindFloat, w.F32Abs)
		i[c+"floor(D)D"] = unary(kindDouble, w.F64Floor)
		i[c+"ceil(D)D"] = unary(kindDouble, w.F64Ceil)
		i[c+"rint(D)D"] = unary(kindDouble, w.F64Near)
		i[c+"min(II)I"] = choose(w.I32LtS)
		i[c+"max(II)I"] = choose(w.I32GtS)
	}
	i["java/lang/Double.doubleToRawLongBits(D)J"] = unary(kindDouble, w.I64FromF64)
	i["java/lang/Double.longBitsToDouble(J)D"] = unary(kindLong, w.F64FromI64)
	i["java/lang/Float.floatToRawIntBits(F)I"] = unary(kindFloat, w.I32FromF32)
	i["java/lang/Float.intBitsToFloat(I)F"] = unary(kindInt, w.F32FromI32)
	i["java/lang/Thread.onSpinWait()V"] = func(e *emitter, _ *block, _ int32, _ int) bool {
		e.c.Pause()
		return true
	}
	i["java/lang/Integer.numberOfLeadingZeros(I)I"] = unary(kindInt, w.I32Clz)
	i["java/lang/Integer.numberOfTrailingZeros(I)I"] = unary(kindInt, w.I32Ctz)
	i["java/lang/Integer.bitCount(I)I"] = unary(kindInt, w.I32Pop)
	i["java/lang/Long.numberOfLeadingZeros(J)I"] = unary(kindLong, w.I64Clz, w.I32WrapI64)
	i["java/lang/Long.numberOfTrailingZeros(J)I"] = unary(kindLong, w.I64Ctz, w.I32WrapI64)
	i["java/lang/Long.bitCount(J)I"] = unary(kindLong, w.I64Pop, w.I32WrapI64)
	i["java/lang/Thread.currentThread()Ljava/lang/Thread;"] = func(e *emitter, _ *block, _ int32, _ int) bool {
		e.c.Get(tpArg)
		e.c.Mem(w.I32Load, tpObject)
		return true
	}
	i["java/lang/Object.getClass()Ljava/lang/Class;"] = func(e *emitter, b *block, n int32, base int) bool {
		c := e.c
		c.Get(e.operand(base, kindRef))
		c.Op(w.I32Eqz)
		e.fail(b, n, throwNull, nil, nil)
		c.Get(e.operand(base, kindRef))
		c.Mem(w.I32Load, 0)
		c.Int(2)
		c.Op(w.I32Shl)
		c.Mem(w.I32Load, mirrorsAt)
		return true
	}
	i["java/lang/Class.isInstance(Ljava/lang/Object;)Z"] = func(e *emitter, b *block, n int32, base int) bool {
		c := e.c
		class, o := e.operand(base, kindRef), e.operand(base+1, kindRef)
		c.Get(class)
		c.Op(w.I32Eqz)
		e.fail(b, n, throwNull, nil, nil)
		c.Get(o)
		c.Begin(w.If, w.I32)
		e.subclass(func() { c.Get(o); c.Mem(w.I32Load, 0) }, func() { c.Get(class); c.Mem(w.I32Load, e.vm.Well.ClassIndex) })
		c.Op(w.Else)
		c.Int(0)
		c.Op(w.End)
		return true
	}
	i["java/lang/ref/Reference.get0()Ljava/lang/Object;"] = func(e *emitter, _ *block, _ int32, base int) bool {
		c := e.c
		c.Get(e.operand(base, kindRef))
		c.Mem(w.I32Load, e.vm.Well.ReferenceReferent)
		c.Set(e.t[1])
		e.barrier(func() { c.Get(e.t[1]) }) // somebody has it from now on
		c.Get(e.t[1])
		return true
	}
	hash := func(e *emitter, o uint32) { // as HashOf does
		c, h := e.c, e.t[0]
		mix := func(shift, factor int32) {
			c.Get(h)
			c.Get(h)
			c.Int(shift)
			c.Op(w.I32ShrU, w.I32Xor)
			if factor != 0 {
				c.Int(factor)
				c.Op(w.I32Mul)
			}
			c.Set(h)
		}
		c.Get(o)
		c.Int(3)
		c.Op(w.I32ShrU)
		c.Set(h)
		mix(15, 0x2c1b3c6d)
		mix(12, 0x297a2d39)
		mix(15, 0)
		c.Get(h)
		c.Int(0x7fffffff)
		c.Op(w.I32And)
		c.Tee(h)
		c.Int(1)
		c.Get(h)
		c.Op(w.Select)
	}
	i["java/lang/Object.hashCode()I"] = func(e *emitter, b *block, n int32, base int) bool {
		e.null(b, n, base)
		hash(e, e.operand(base, kindRef))
		return true
	}
	i["java/lang/System.identityHashCode(Ljava/lang/Object;)I"] = func(e *emitter, _ *block, _ int32, base int) bool {
		c, o := e.c, e.operand(base, kindRef)
		c.Get(o)
		c.Begin(w.If, w.I32)
		hash(e, o)
		c.Op(w.Else)
		c.Int(0)
		c.Op(w.End)
		return true
	}
	i["java/lang/StringLatin1.equals([B[B)Z"] = func(e *emitter, b *block, n int32, base int) bool {
		e.null(b, n, base)
		e.null(b, n, base+1)
		c, x, y := e.c, e.operand(base, kindRef), e.operand(base+1, kindRef)
		c.Get(x)
		c.Mem(w.I32Load, 8)
		c.Tee(e.t[0])
		c.Get(y)
		c.Mem(w.I32Load, 8)
		c.Op(w.I32Eq)
		c.Begin(w.If, w.I32)
		c.Get(x)
		c.Int(12)
		c.Op(w.I32Add)
		c.Get(y)
		c.Int(12)
		c.Op(w.I32Add)
		c.Get(e.t[0])
		c.Int(slotEqual)
		c.Indirect(e.mod.Type([]byte{w.I32, w.I32, w.I32}, w.I32))
		c.Op(w.Else)
		c.Int(0)
		c.Op(w.End)
		return true
	}
	i["java/lang/Object.clone()Ljava/lang/Object;"] = func(e *emitter, b *block, n int32, base int) bool {
		c := e.c
		o := e.operand(base, kindRef)
		class, shift, place, cell, size := e.t[0], e.t[2], e.t[3], e.t[1], c.Local(w.I32)
		r := c.Local(w.I32)
		// A short array comes from the run for its size, as in array. Everything else is left to Go.
		c.Int(0)
		c.Set(r)
		c.Get(o)
		c.Mem(w.I32Load, 0)
		c.Tee(class)
		c.Mem(w.I32Load8U, arraysAt)
		c.Tee(shift)
		c.Begin(w.If, w.Void)
		c.Get(o)
		c.Mem(w.I32Load, 8)
		c.Int(1000)
		c.Op(w.I32LtU)
		c.Begin(w.If, w.Void)
		c.Get(o)
		c.Mem(w.I32Load, 8)
		c.Get(shift)
		c.Int(15)
		c.Op(w.I32And)
		c.Tee(shift)
		c.Op(w.I32Shl)
		c.Int(16)
		c.Int(12)
		c.Get(shift)
		c.Int(3)
		c.Op(w.I32Eq, w.Select, w.I32Add)
		c.Tee(size)
		c.Int(7)
		c.Op(w.I32Add)
		c.Int(3)
		c.Op(w.I32ShrU)
		c.Int(2)
		c.Op(w.I32Shl)
		c.Mem(w.I32Load, sizesAt)
		c.Tee(cell)
		c.Int(0xffff)
		c.Op(w.I32And)
		c.Get(tpArg)
		c.Op(w.I32Add)
		c.Tee(place)
		c.Mem(w.I32Load, tpCache)
		c.Tee(r)
		c.Get(cell)
		c.Int(16)
		c.Op(w.I32ShrU, w.I32Add)
		c.Tee(cell)
		c.Get(place)
		c.Mem(w.I32Load, tpCache+heap.CacheEnds)
		c.Op(w.I32LeU)
		c.Begin(w.If, w.Void)
		c.Get(place)
		c.Get(cell)
		c.Mem(w.I32Store, tpCache)
		c.Get(r)
		c.Int(8)
		c.Op(w.I32Add)
		c.Get(o)
		c.Int(8)
		c.Op(w.I32Add)
		c.Get(size)
		c.Int(8)
		c.Op(w.I32Sub)
		c.Copy()
		c.Get(r)
		c.Get(class)
		c.Mem(w.I32Store, 0)
		c.Op(w.Else)
		c.Int(0)
		c.Set(r)
		c.Op(w.End, w.End, w.End)
		c.Get(r)
		c.Op(w.I32Eqz)
		e.branchIf(func() {
			e.aside(n, base)
			e.put(e.fp, e.end(), o, kindRef)
			c.Get(tpArg)
			c.Int(int32(e.vm.Well.Object.FindMethod("clone", "()Ljava/lang/Object;").ID))
			c.Get(e.fp)
			c.Int(int32(e.end()))
			c.Op(w.I32Add)
			c.With(w.Call, hostCall)
			c.Get(e.fp)
			c.Mem(w.I32Load, e.end())
			c.Set(r)
			e.close()
			e.check(b)
		})
		c.Get(r)
		return true
	}
	i["jdk/internal/reflect/Reflection.getCallerClass()Ljava/lang/Class;"] = func(e *emitter, _ *block, _ int32, _ int) bool {
		for p := e.parent; p != nil; p = p.parent {
			if !p.m.Between() {
				e.c.Int(int32(p.m.Class.Mirror))
				return true
			}
		}
		return false // only the stack tells
	}
	i["java/lang/Class.isAssignableFrom(Ljava/lang/Class;)Z"] = func(e *emitter, b *block, n int32, base int) bool {
		c := e.c
		to, from := e.operand(base, kindRef), e.operand(base+1, kindRef)
		for _, v := range []uint32{to, from} {
			c.Get(v)
			c.Op(w.I32Eqz)
			e.fail(b, n, throwNull, nil, nil)
		}
		e.subclass(func() { c.Get(from); c.Mem(w.I32Load, e.vm.Well.ClassIndex) }, func() { c.Get(to); c.Mem(w.I32Load, e.vm.Well.ClassIndex) })
		return true
	}
	for _, r := range []string{"Reference", "PhantomReference"} {
		i["java/lang/ref/"+r+".refersTo0(Ljava/lang/Object;)Z"] = func(e *emitter, _ *block, _ int32, base int) bool {
			e.c.Get(e.operand(base, kindRef))
			e.c.Mem(w.I32Load, e.vm.Well.ReferenceReferent)
			e.c.Get(e.operand(base+1, kindRef))
			e.c.Op(w.I32Eq)
			return true
		}
	}
	i["jdk/internal/misc/Unsafe.allocateInstance(Ljava/lang/Class;)Ljava/lang/Object;"] = func(e *emitter, b *block, n int32, base int) bool {
		f := e.about(base + 1)
		if !f.known || f.bits == 0 {
			return false
		}
		k := e.vm.OfMirror(Ref(f.bits))
		if k == nil || k.state.Load() != Initialised || k.Access&(AccAbstract|AccInterface) != 0 || k.Elem != nil || k.Prim != 0 || k.Name == "java/lang/Class" {
			return false
		}
		e.allocate(k, n, base)
		e.c.Set(e.operand(base, kindRef))
		e.c.Get(e.operand(base, kindRef))
		e.c.Op(w.I32Eqz)
		e.branchIf(func() { e.caught(b) })
		e.c.Get(e.operand(base, kindRef))
		return true
	}
	i["java/lang/System.arraycopy(Ljava/lang/Object;ILjava/lang/Object;II)V"] = func(e *emitter, b *block, n int32, base int) bool {
		c := e.c
		from, i, to, j, count := e.operand(base, kindRef), e.operand(base+1, kindInt), e.operand(base+2, kindRef), e.operand(base+3, kindInt), e.operand(base+4, kindInt)
		shift := e.t[2]
		// Two arrays of the same class with everything inside of them, and references only while the collector does not mark.
		c.Get(from)
		c.Mem(w.I32Load, 0) // which is 0 for null
		c.Tee(e.t[0])
		c.Get(to)
		c.Mem(w.I32Load, 0)
		c.Op(w.I32Eq)
		c.Get(e.t[0])
		c.Mem(w.I32Load8U, arraysAt)
		c.Tee(shift)
		c.Int(48)
		c.Int(16)
		c.Int(0)
		c.Mem(w.I32Load, markingAt)
		c.Op(w.I32Eqz, w.Select, w.I32And)
		c.Int(0)
		c.Op(w.I32Ne, w.I32And)
		for _, x := range [][2]uint32{{from, i}, {to, j}} { // place and count are below 2^31, so that the sum does not overflow
			c.Get(x[1])
			c.Get(count)
			c.Op(w.I32Or)
			c.Int(-1)
			c.Op(w.I32GtS, w.I32And)
			c.Get(x[1])
			c.Get(count)
			c.Op(w.I32Add)
			c.Get(x[0])
			c.Mem(w.I32Load, 8)
			c.Op(w.I32LeU, w.I32And)
		}
		c.Begin(w.If, w.Void)
		e.labels = append(e.labels, label{nil, 0, false})
		c.Get(shift)
		c.Int(15)
		c.Op(w.I32And)
		c.Set(shift)
		c.Int(16) // the first element
		c.Int(12)
		c.Get(shift)
		c.Int(3)
		c.Op(w.I32Eq, w.Select)
		c.Set(e.t[0])
		for _, x := range [][2]uint32{{to, j}, {from, i}} {
			c.Get(x[0])
			c.Get(e.t[0])
			c.Op(w.I32Add)
			c.Get(x[1])
			c.Get(shift)
			c.Op(w.I32Shl, w.I32Add)
		}
		c.Get(count)
		c.Get(shift)
		c.Op(w.I32Shl)
		c.Copy()
		c.Op(w.Else)
		c.Seldom()
		e.aside(n, base)
		c.Get(tpArg)
		for k, x := range []byte{kindRef, kindInt, kindRef, kindInt, kindInt} {
			c.Get(e.operand(base+k, x))
		}
		c.With(w.Call, hostCopy)
		e.close()
		e.check(b)
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.End)
		return true
	}

	i["java/lang/reflect/Array.getLength(Ljava/lang/Object;)I"] = func(e *emitter, b *block, n int32, base int) bool {
		c := e.c
		e.null(b, n, base)
		c.Get(e.operand(base, kindRef))
		c.Mem(w.I32Load, 0)
		c.Mem(w.I32Load8U, arraysAt)
		c.Op(w.I32Eqz)
		e.branchIf(func() { e.resume(n, false); e.dead = false }) // it throws
		c.Get(e.operand(base, kindRef))
		c.Mem(w.I32Load, 8)
		return true
	}

	const u = "jdk/internal/misc/Unsafe."
	i[u+"copyMemory0(Ljava/lang/Object;JLjava/lang/Object;JJ)V"] = func(e *emitter, b *block, n int32, base int) bool {
		c := e.c
		self := e.vm.Boot.Loaded("jdk/internal/misc/Unsafe").Declared("copyMemory0", "(Ljava/lang/Object;JLjava/lang/Object;JJ)V")
		from, to, size := c.Local(w.I64), c.Local(w.I64), e.operand(base+7, kindLong)
		e.absolute(base + 1)
		c.Set(from)
		e.absolute(base + 4)
		c.Set(to)
		c.Get(size)
		c.Long(4096)
		c.Op(w.I64LeU)
		c.Get(to)
		c.Get(from)
		c.Op(w.I64Sub)
		c.Get(size)
		c.Op(w.I64GeU, w.I32And) // otherwise the end of the source would be overwritten before it is read
		c.Begin(w.If, w.Void)
		e.labels = append(e.labels, label{nil, 0, false})
		c.Get(from)
		c.Get(to)
		c.Get(size)
		c.Op(w.I32WrapI64)
		c.Int(slotCopy)
		c.Indirect(e.mod.Type([]byte{w.I64, w.I64, w.I32}))
		c.Op(w.Else)
		c.Seldom()
		e.aside(n, base)
		for k, x := range []byte{kindRef, kindRef, kindLong, 0, kindRef, kindLong, 0, kindLong} {
			if x != 0 {
				e.put(e.fp, e.end()+uint32(k)*8, e.operand(base+k, x), x)
			}
		}
		c.Get(tpArg)
		c.Int(int32(self.ID))
		c.Get(e.fp)
		c.Int(int32(e.end()))
		c.Op(w.I32Add)
		c.With(w.Call, hostCall)
		e.close()
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.End)
		return true
	}
	for _, t := range []struct {
		name, desc  string
		kind        byte
		load, store byte
		aload       byte
		astore      byte
		extend      byte
	}{
		{"Int", "I", kindInt, w.I32Load, w.I32Store, w.AtomicI32Load, w.AtomicI32Store, 0},
		{"Long", "J", kindLong, w.I64Load, w.I64Store, w.AtomicI64Load, w.AtomicI64Store, 0},
		{"Byte", "B", kindInt, w.I32Load8S, w.I32Store8, w.AtomicI32Load8, w.AtomicI32Store8, w.I32Extend8S},
		{"Boolean", "Z", kindInt, w.I32Load8S, w.I32Store8, w.AtomicI32Load8, w.AtomicI32Store8, w.I32Extend8S},
		{"Short", "S", kindInt, w.I32Load16S, w.I32Store16, w.AtomicI32Load16, w.AtomicI32Store6, w.I32Extend16S},
		{"Char", "C", kindInt, w.I32Load16U, w.I32Store16, w.AtomicI32Load16, w.AtomicI32Store6, 0},
		{"Float", "F", kindFloat, w.F32Load, w.F32Store, 0, 0, 0},
		{"Double", "D", kindDouble, w.F64Load, w.F64Store, 0, 0, 0},
		{"Reference", "Ljava/lang/Object;", kindRef, w.I32Load, w.I32Store, w.AtomicI32Load, w.AtomicI32Store, 0},
	} {
		at := (*emitter).absolute
		if t.kind == kindRef { // they are only in objects
			at = (*emitter).address
		}
		i[u+"get"+t.name+"(Ljava/lang/Object;J)"+t.desc] = func(e *emitter, _ *block, _ int32, base int) bool {
			at(e, base+1)
			e.c.Mem(t.load, 0)
			return true
		}
		put := func(volatile bool) func(e *emitter, _ *block, _ int32, base int) bool {
			return func(e *emitter, _ *block, _ int32, base int) bool {
				c := e.c
				at(e, base+1)
				if t.kind == kindRef {
					c.Set(e.t[1])
					e.barrier(func() { c.Get(e.t[1]); c.Mem(w.I32Load, 0) })
					c.Get(e.t[1])
				}
				c.Get(e.operand(base+4, t.kind))
				if volatile {
					c.Atomic(t.astore, 0)
				} else if t.kind == kindRef {
					e.storeRef(0)
				} else {
					c.Mem(t.store, 0)
				}
				return true
			}
		}
		i[u+"put"+t.name+"(Ljava/lang/Object;J"+t.desc+")V"] = put(false)
		if n := t.name; n == "Int" || n == "Long" || n == "Short" || n == "Char" {
			i[u+"get"+n+"Unaligned(Ljava/lang/Object;J)"+t.desc] = i[u+"get"+n+"(Ljava/lang/Object;J)"+t.desc]
			i[u+"put"+n+"Unaligned(Ljava/lang/Object;J"+t.desc+")V"] = put(false)
		}
		if t.aload == 0 {
			continue
		}
		i[u+"get"+t.name+"Volatile(Ljava/lang/Object;J)"+t.desc] = func(e *emitter, _ *block, _ int32, base int) bool {
			at(e, base+1)
			e.c.Atomic(t.aload, 0)
			if t.extend != 0 {
				e.c.Op(t.extend)
			}
			return true
		}
		i[u+"put"+t.name+"Volatile(Ljava/lang/Object;J"+t.desc+")V"] = put(true)
		for _, n := range []string{"Release", "Opaque"} { // all stores of amd64 are in order
			i[u+"put"+t.name+n+"(Ljava/lang/Object;J"+t.desc+")V"] = put(runtime.GOARCH != "amd64")
		}
		if t.name != "Int" && t.name != "Long" && t.name != "Reference" {
			continue
		}
		size, swap, add, set := 1, w.AtomicI32CAS, w.AtomicI32Add, w.AtomicI32Swap
		if t.kind == kindLong {
			size, swap, add, set = 2, w.AtomicI64CAS, w.AtomicI64Add, w.AtomicI64Swap
		}
		for name, o := range map[string]byte{"Add": add, "Set": set} {
			if t.kind == kindRef && name == "Add" {
				continue
			}
			i[u+"getAnd"+name+t.name+"(Ljava/lang/Object;J"+t.desc+")"+t.desc] = func(e *emitter, _ *block, _ int32, base int) bool {
				c := e.c
				at(e, base+1)
				if t.kind != kindRef {
					c.Get(e.operand(base+4, t.kind))
					c.Atomic(o, 0)
					return true
				}
				c.Set(e.t[1])
				c.Get(e.t[1])
				c.Get(e.operand(base+4, kindRef))
				c.Atomic(o, 0)
				c.Set(e.t[1])
				e.barrier(func() { c.Get(e.t[1]) })
				c.Get(e.t[1])
				return true
			}
		}
		exchange := func(e *emitter, base int) {
			c := e.c
			at(e, base+1)
			if t.kind == kindRef { // what may go away is recorded before
				c.Set(e.t[1])
				e.barrier(func() { c.Get(e.operand(base+4, kindRef)) })
				c.Get(e.t[1])
			}
			c.Get(e.operand(base+4, t.kind))
			c.Get(e.operand(base+4+size, t.kind))
			c.Atomic(swap, 0)
		}
		i[u+"compareAndSet"+t.name+"(Ljava/lang/Object;J"+t.desc+t.desc+")Z"] = func(e *emitter, _ *block, _ int32, base int) bool {
			exchange(e, base)
			e.c.Get(e.operand(base+4, t.kind))
			e.c.Op(map[bool]byte{true: w.I64Eq, false: w.I32Eq}[t.kind == kindLong])
			return true
		}
		i[u+"compareAndExchange"+t.name+"(Ljava/lang/Object;J"+t.desc+t.desc+")"+t.desc] = func(e *emitter, _ *block, _ int32, base int) bool {
			exchange(e, base)
			return true
		}
	}
	for _, n := range []string{"fullFence()V", "loadFence()V", "storeFence()V"} {
		i[u+n] = func(e *emitter, _ *block, _ int32, _ int) bool {
			if !strings.HasPrefix(n, "load") {
				e.c.Int(0)
				e.c.Int(0)
				e.c.Atomic(w.AtomicI32Add, fenceAt)
				e.c.Op(w.Drop)
			}
			return true
		}
	}
}

func choose(o byte) func(*emitter, *block, int32, int) bool {
	return func(e *emitter, _ *block, _ int32, base int) bool {
		x, y := e.operand(base, kindInt), e.operand(base+1, kindInt)
		e.c.Get(x)
		e.c.Get(y)
		e.c.Get(x)
		e.c.Get(y)
		e.c.Op(o, w.Select)
		return true
	}
}

// address pushes the sum of an object and an offset.
func (e *emitter) address(d int) {
	c := e.c
	c.Get(e.operand(d, kindRef))
	c.Get(e.operand(d+1, kindLong))
	c.Op(w.I32WrapI64, w.I32Add)
}

// absolute pushes an address of the process for an object and an offset. Without an object, offsets beyond 4 GiB are such addresses already:
// those of files that are mapped, for example. All others count from the beginning of the space.
func (e *emitter) absolute(d int) {
	c := e.c
	c.Get(e.operand(d, kindRef))
	c.Op(w.I64ExtendI32U)
	c.Get(e.operand(d+1, kindLong))
	c.Op(w.I64Add)
	c.Tee(e.tl)
	c.Long(0)
	c.Long(int64(uintptr(e.vm.Base)))
	c.Get(e.tl)
	c.Long(32)
	c.Op(w.I64ShrU, w.I32WrapI64, w.Select, w.I64Add)
}

// Slots of functions that all code may use.
const (
	slotEqual  = iota + 1 // (address, address, number of bytes): 1 when they are equal
	slotCopy              // (process address, process address, number of bytes)
	slotsTaken            // of the table
)

// library writes these functions.
func library(mod *w.Module) {
	c := w.NewCode(3)
	const a, b, n = 0, 1, 2
	// Eight at a time, and at the end eight that may overlap, or one at a time when there are fewer.
	c.Begin(w.Block, w.Void)
	c.Get(n)
	c.Int(8)
	c.Op(w.I32LtU)
	c.With(w.BrIf, 0)
	c.Begin(w.Loop, w.Void)
	c.Get(a)
	c.Mem(w.I64Load, 0)
	c.Get(b)
	c.Mem(w.I64Load, 0)
	c.Op(w.I64Ne)
	c.Begin(w.If, w.Void)
	c.Int(0)
	c.Op(w.Return, w.End)
	for _, v := range []uint32{a, b} {
		c.Get(v)
		c.Int(8)
		c.Op(w.I32Add)
		c.Set(v)
	}
	c.Get(n)
	c.Int(8)
	c.Op(w.I32Sub)
	c.Tee(n)
	c.Int(8)
	c.Op(w.I32GeU)
	c.With(w.BrIf, 0)
	c.Op(w.End)
	c.Get(a) // the bytes before are equal, so looking at them again does no harm
	c.Get(n)
	c.Op(w.I32Add)
	c.Int(8)
	c.Op(w.I32Sub)
	c.Mem(w.I64Load, 0)
	c.Get(b)
	c.Get(n)
	c.Op(w.I32Add)
	c.Int(8)
	c.Op(w.I32Sub)
	c.Mem(w.I64Load, 0)
	c.Op(w.I64Eq, w.Return, w.End)
	c.Begin(w.Loop, w.Void)
	c.Get(n)
	c.Op(w.I32Eqz)
	c.Begin(w.If, w.Void)
	c.Int(1)
	c.Op(w.Return, w.End)
	c.Get(n)
	c.Int(1)
	c.Op(w.I32Sub)
	c.Set(n)
	c.Get(a)
	c.Get(n)
	c.Op(w.I32Add)
	c.Mem(w.I32Load8U, 0)
	c.Get(b)
	c.Get(n)
	c.Op(w.I32Add)
	c.Mem(w.I32Load8U, 0)
	c.Op(w.I32Eq)
	c.With(w.BrIf, 0)
	c.Op(w.End)
	c.Int(0)
	mod.Elem(slotEqual, mod.Func(mod.Type([]byte{w.I32, w.I32, w.I32}, w.I32), c))

	c = w.NewCode(3)
	c.Begin(w.Block, w.Void)
	c.Get(n)
	c.Int(8)
	c.Op(w.I32LtU)
	c.With(w.BrIf, 0)
	c.Begin(w.Loop, w.Void)
	c.Get(b)
	c.Get(a)
	c.Mem(w.I64Load, 0)
	c.Mem(w.I64Store, 0)
	for _, v := range []uint32{a, b} {
		c.Get(v)
		c.Long(8)
		c.Op(w.I64Add)
		c.Set(v)
	}
	c.Get(n)
	c.Int(8)
	c.Op(w.I32Sub)
	c.Tee(n)
	c.Int(8)
	c.Op(w.I32GeU)
	c.With(w.BrIf, 0)
	c.Op(w.End, w.End)
	for _, x := range []struct {
		size        int32
		load, store byte
	}{{4, w.I32Load, w.I32Store}, {2, w.I32Load16U, w.I32Store16}, {1, w.I32Load8U, w.I32Store8}} {
		c.Get(n)
		c.Int(x.size)
		c.Op(w.I32And)
		c.Begin(w.If, w.Void)
		c.Get(b)
		c.Get(a)
		c.Mem(x.load, 0)
		c.Mem(x.store, 0)
		for _, v := range []uint32{a, b} {
			c.Get(v)
			c.Long(int64(x.size))
			c.Op(w.I64Add)
			c.Set(v)
		}
		c.Op(w.End)
	}
	mod.Elem(slotCopy, mod.Func(mod.Type([]byte{w.I64, w.I64, w.I32}), c))
}
