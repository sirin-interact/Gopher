package native

import (
	"math/bits"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/vm"
)

// An address is an object and an offset from its beginning, or null and an address. Static fields are not in the mirror that stands for them,
// but the offset says how far they are from it.
func registerUnsafe(m *vm.VM) {
	const c = "jdk/internal/misc/Unsafe."
	put := m.Register

	put(c+"getInt(Ljava/lang/Object;J)I", func(t *vm.Thread, a vm.Args) uint64 { return uint64(*(*uint32)(t.VM.Address(a.Ref(1), a.Long(2)))) })
	put(c+"putInt(Ljava/lang/Object;JI)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint32)(t.VM.Address(a.Ref(1), a.Long(2))) = *(*uint32)(a.Slot(4))
		return 0
	})
	put(c+"getIntVolatile(Ljava/lang/Object;J)I", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(atomic.LoadUint32((*uint32)(t.VM.Address(a.Ref(1), a.Long(2)))))
	})
	put(c+"putIntVolatile(Ljava/lang/Object;JI)V", func(t *vm.Thread, a vm.Args) uint64 {
		atomic.StoreUint32((*uint32)(t.VM.Address(a.Ref(1), a.Long(2))), *(*uint32)(a.Slot(4)))
		return 0
	})
	put(c+"getLong(Ljava/lang/Object;J)J", func(t *vm.Thread, a vm.Args) uint64 { return uint64(*(*uint64)(t.VM.Address(a.Ref(1), a.Long(2)))) })
	put(c+"putLong(Ljava/lang/Object;JJ)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint64)(t.VM.Address(a.Ref(1), a.Long(2))) = a.Raw(4)
		return 0
	})
	put(c+"getLongVolatile(Ljava/lang/Object;J)J", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(atomic.LoadUint64((*uint64)(t.VM.Address(a.Ref(1), a.Long(2)))))
	})
	put(c+"putLongVolatile(Ljava/lang/Object;JJ)V", func(t *vm.Thread, a vm.Args) uint64 {
		atomic.StoreUint64((*uint64)(t.VM.Address(a.Ref(1), a.Long(2))), a.Raw(4))
		return 0
	})
	put(c+"getByte(Ljava/lang/Object;J)B", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(int8(*(*uint8)(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putByte(Ljava/lang/Object;JB)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint8)(t.VM.Address(a.Ref(1), a.Long(2))) = uint8(a.Int(4))
		return 0
	})
	put(c+"getByteVolatile(Ljava/lang/Object;J)B", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(int8(vm.LoadSmall8(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putByteVolatile(Ljava/lang/Object;JB)V", func(t *vm.Thread, a vm.Args) uint64 {
		vm.StoreSmall8(t.VM.Address(a.Ref(1), a.Long(2)), uint8(a.Int(4)))
		return 0
	})
	put(c+"getShort(Ljava/lang/Object;J)S", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(int16(*(*uint16)(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putShort(Ljava/lang/Object;JS)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint16)(t.VM.Address(a.Ref(1), a.Long(2))) = uint16(a.Int(4))
		return 0
	})
	put(c+"getShortVolatile(Ljava/lang/Object;J)S", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(int16(vm.LoadSmall16(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putShortVolatile(Ljava/lang/Object;JS)V", func(t *vm.Thread, a vm.Args) uint64 {
		vm.StoreSmall16(t.VM.Address(a.Ref(1), a.Long(2)), uint16(a.Int(4)))
		return 0
	})
	put(c+"getChar(Ljava/lang/Object;J)C", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(uint16(*(*uint16)(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putChar(Ljava/lang/Object;JC)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint16)(t.VM.Address(a.Ref(1), a.Long(2))) = uint16(a.Int(4))
		return 0
	})
	put(c+"getCharVolatile(Ljava/lang/Object;J)C", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(uint16(vm.LoadSmall16(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putCharVolatile(Ljava/lang/Object;JC)V", func(t *vm.Thread, a vm.Args) uint64 {
		vm.StoreSmall16(t.VM.Address(a.Ref(1), a.Long(2)), uint16(a.Int(4)))
		return 0
	})
	put(c+"getBoolean(Ljava/lang/Object;J)Z", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(int8(*(*uint8)(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putBoolean(Ljava/lang/Object;JZ)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint8)(t.VM.Address(a.Ref(1), a.Long(2))) = uint8(a.Int(4))
		return 0
	})
	put(c+"getBooleanVolatile(Ljava/lang/Object;J)Z", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(uint32(int8(vm.LoadSmall8(t.VM.Address(a.Ref(1), a.Long(2))))))
	})
	put(c+"putBooleanVolatile(Ljava/lang/Object;JZ)V", func(t *vm.Thread, a vm.Args) uint64 {
		vm.StoreSmall8(t.VM.Address(a.Ref(1), a.Long(2)), uint8(a.Int(4)))
		return 0
	})
	put(c+"getFloat(Ljava/lang/Object;J)F", func(t *vm.Thread, a vm.Args) uint64 { return uint64(*(*uint32)(t.VM.Address(a.Ref(1), a.Long(2)))) })
	put(c+"putFloat(Ljava/lang/Object;JF)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint32)(t.VM.Address(a.Ref(1), a.Long(2))) = *(*uint32)(a.Slot(4))
		return 0
	})
	put(c+"getFloatVolatile(Ljava/lang/Object;J)F", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(atomic.LoadUint32((*uint32)(t.VM.Address(a.Ref(1), a.Long(2)))))
	})
	put(c+"putFloatVolatile(Ljava/lang/Object;JF)V", func(t *vm.Thread, a vm.Args) uint64 {
		atomic.StoreUint32((*uint32)(t.VM.Address(a.Ref(1), a.Long(2))), *(*uint32)(a.Slot(4)))
		return 0
	})
	put(c+"getDouble(Ljava/lang/Object;J)D", func(t *vm.Thread, a vm.Args) uint64 { return uint64(*(*uint64)(t.VM.Address(a.Ref(1), a.Long(2)))) })
	put(c+"putDouble(Ljava/lang/Object;JD)V", func(t *vm.Thread, a vm.Args) uint64 {
		*(*uint64)(t.VM.Address(a.Ref(1), a.Long(2))) = a.Raw(4)
		return 0
	})
	put(c+"getDoubleVolatile(Ljava/lang/Object;J)D", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(atomic.LoadUint64((*uint64)(t.VM.Address(a.Ref(1), a.Long(2)))))
	})
	put(c+"putDoubleVolatile(Ljava/lang/Object;JD)V", func(t *vm.Thread, a vm.Args) uint64 {
		atomic.StoreUint64((*uint64)(t.VM.Address(a.Ref(1), a.Long(2))), a.Raw(4))
		return 0
	})
	put(c+"compareAndSetInt(Ljava/lang/Object;JII)Z", func(t *vm.Thread, a vm.Args) uint64 {
		return vm.Bool(atomic.CompareAndSwapUint32((*uint32)(t.VM.Address(a.Ref(1), a.Long(2))), *(*uint32)(a.Slot(4)), *(*uint32)(a.Slot(5))))
	})
	put(c+"compareAndExchangeInt(Ljava/lang/Object;JII)I", func(t *vm.Thread, a vm.Args) uint64 {
		p, old := (*uint32)(t.VM.Address(a.Ref(1), a.Long(2))), *(*uint32)(a.Slot(4))
		for {
			if atomic.CompareAndSwapUint32(p, old, *(*uint32)(a.Slot(5))) {
				return uint64(old)
			}
			if v := atomic.LoadUint32(p); v != old {
				return uint64(v)
			}
		}
	})
	put(c+"compareAndSetLong(Ljava/lang/Object;JJJ)Z", func(t *vm.Thread, a vm.Args) uint64 {
		return vm.Bool(atomic.CompareAndSwapUint64((*uint64)(t.VM.Address(a.Ref(1), a.Long(2))), a.Raw(4), a.Raw(6)))
	})
	put(c+"compareAndExchangeLong(Ljava/lang/Object;JJJ)J", func(t *vm.Thread, a vm.Args) uint64 {
		p, old := (*uint64)(t.VM.Address(a.Ref(1), a.Long(2))), a.Raw(4)
		for {
			if atomic.CompareAndSwapUint64(p, old, a.Raw(6)) {
				return uint64(old)
			}
			if v := atomic.LoadUint64(p); v != old {
				return uint64(v)
			}
		}
	})

	get := func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(atomic.LoadUint32((*uint32)(t.VM.Address(a.Ref(1), a.Long(2)))))
	}
	set := func(t *vm.Thread, a vm.Args) uint64 {
		t.VM.StoreRef(t.VM.Address(a.Ref(1), a.Long(2)), a.Ref(4))
		return 0
	}
	put(c+"getReference(Ljava/lang/Object;J)Ljava/lang/Object;", get)
	put(c+"getReferenceVolatile(Ljava/lang/Object;J)Ljava/lang/Object;", get)
	put(c+"putReference(Ljava/lang/Object;JLjava/lang/Object;)V", set)
	put(c+"putReferenceVolatile(Ljava/lang/Object;JLjava/lang/Object;)V", set)
	put(c+"compareAndSetReference(Ljava/lang/Object;JLjava/lang/Object;Ljava/lang/Object;)Z", func(t *vm.Thread, a vm.Args) uint64 {
		return vm.Bool(t.VM.SwapRef(t.VM.Address(a.Ref(1), a.Long(2)), a.Ref(4), a.Ref(5)))
	})
	put(c+"compareAndExchangeReference(Ljava/lang/Object;JLjava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		p := t.VM.Address(a.Ref(1), a.Long(2))
		for {
			if t.VM.SwapRef(p, a.Ref(4), a.Ref(5)) {
				return uint64(a.Ref(4))
			}
			if v := vm.Ref(atomic.LoadUint32((*uint32)(p))); v != a.Ref(4) {
				return uint64(v)
			}
		}
	})
	put(c+"getUncompressedObject(J)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 { return uint64(*(*uint32)(t.VM.Pointer(a.Long(1)))) })

	fence := func(t *vm.Thread, _ vm.Args) uint64 { t.Fence(); return 0 }
	put(c+"fullFence()V", fence)
	put(c+"loadFence()V", fence)
	put(c+"storeFence()V", fence)

	put(c+"arrayBaseOffset0(Ljava/lang/Class;)I", func(t *vm.Thread, a vm.Args) uint64 {
		if k := t.Class(a.Ref(1)); k != nil && k.Elem != nil {
			return uint64(k.First)
		}
		t.Throw("java/lang/InvalidClassException", "")
		return 0
	})
	put(c+"arrayIndexScale0(Ljava/lang/Class;)I", func(t *vm.Thread, a vm.Args) uint64 {
		if k := t.Class(a.Ref(1)); k != nil && k.Elem != nil {
			return 1 << k.Shift
		}
		t.Throw("java/lang/InvalidClassException", "")
		return 0
	})
	put(c+"objectFieldOffset0(Ljava/lang/reflect/Field;)J", func(t *vm.Thread, a vm.Args) uint64 {
		if f := reflected(t, a.Ref(1)); f != nil {
			return uint64(f.Offset)
		}
		return 0
	})
	put(c+"objectFieldOffset1(Ljava/lang/Class;Ljava/lang/String;)J", func(t *vm.Thread, a vm.Args) uint64 { return namedOffset(t, a, true) })
	put(c+"knownObjectFieldOffset0(Ljava/lang/Class;Ljava/lang/String;)J", func(t *vm.Thread, a vm.Args) uint64 { return namedOffset(t, a, false) })
	put(c+"staticFieldOffset0(Ljava/lang/reflect/Field;)J", func(t *vm.Thread, a vm.Args) uint64 {
		if f := reflected(t, a.Ref(1)); f != nil {
			return vm.Long(t.VM.StaticOffset(f))
		}
		return 0
	})
	put(c+"staticFieldBase0(Ljava/lang/reflect/Field;)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		if f := reflected(t, a.Ref(1)); f != nil {
			return uint64(f.Class.Mirror)
		}
		return 0
	})
	put(c+"allocateInstance(Ljava/lang/Class;)Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 {
		k := t.Class(a.Ref(1))
		if k == nil {
			return 0
		}
		if k.Access&(vm.AccAbstract|vm.AccInterface) != 0 || k.Elem != nil || k.Prim != 0 || k == t.VM.Well.Class {
			t.Throw("java/lang/InstantiationException", k.External())
			return 0
		}
		if !t.Init(k) {
			return 0
		}
		return uint64(t.New(k))
	})
	put(c+"ensureClassInitialized0(Ljava/lang/Class;)V", func(t *vm.Thread, a vm.Args) uint64 {
		if k := t.Class(a.Ref(1)); k != nil {
			t.Init(k)
		}
		return 0
	})
	put(c+"shouldBeInitialized0(Ljava/lang/Class;)Z", func(t *vm.Thread, a vm.Args) uint64 {
		k := t.Class(a.Ref(1))
		return vm.Bool(k != nil && !k.Ready())
	})
	put(c+"notifyStrictStaticAccess0(Ljava/lang/Class;JZ)V", func(*vm.Thread, vm.Args) uint64 { return 0 })
	put(c+"defineClass0(Ljava/lang/String;[BIILjava/lang/ClassLoader;Ljava/security/ProtectionDomain;)Ljava/lang/Class;", func(t *vm.Thread, a vm.Args) uint64 {
		return define(t, t.VM.LoaderOf(a.Ref(5)), a.Ref(1), a.Ref(2), a.Int(3), a.Int(4), vm.DefineOptions{Domain: a.Ref(6)})
	})
	put(c+"throwException(Ljava/lang/Throwable;)V", func(t *vm.Thread, a vm.Args) uint64 { t.ThrowRef(a.Ref(1)); return 0 })
	put(c+"park(ZJ)V", func(t *vm.Thread, a vm.Args) uint64 {
		d := time.Duration(a.Long(2))
		switch {
		case a.Bool(1): // until a moment in milliseconds
			d = max(0, millis(a.Long(2)-time.Now().UnixMilli()))
		case d == 0:
			d = -1
		case d < 0:
			return 0
		}
		t.Park(d)
		return 0
	})
	put(c+"unpark(Ljava/lang/Object;)V", func(t *vm.Thread, a vm.Args) uint64 {
		if a.Ref(1) != 0 {
			t.VM.WithThread(a.Ref(1), (*vm.Thread).Unpark)
		}
		return 0
	})

	put(c+"allocateMemory0(J)J", func(t *vm.Thread, a vm.Args) uint64 { return uint64(t.VM.Malloc(a.Long(1))) })
	put(c+"freeMemory0(J)V", func(t *vm.Thread, a vm.Args) uint64 { t.VM.Free(uint32(a.Long(1))); return 0 })
	put(c+"reallocateMemory0(JJ)J", func(t *vm.Thread, a vm.Args) uint64 {
		old, n := uint32(a.Long(1)), a.Long(3)
		p := t.VM.Malloc(n)
		if p != 0 && old != 0 {
			k := min(int64(t.VM.MallocSize(old)), n)
			copy(memory(t, 0, int64(p), k), memory(t, 0, int64(old), k))
			t.VM.Free(old)
		}
		return uint64(p)
	})
	put(c+"setMemory0(Ljava/lang/Object;JJB)V", func(t *vm.Thread, a vm.Args) uint64 {
		b, v := memory(t, a.Ref(1), a.Long(2), a.Long(4)), byte(a.Int(6))
		if v == 0 {
			clear(b)
			return 0
		}
		for i := range b {
			b[i] = v
		}
		return 0
	})
	put(c+"copyMemory0(Ljava/lang/Object;JLjava/lang/Object;JJ)V", func(t *vm.Thread, a vm.Args) uint64 {
		copy(memory(t, a.Ref(4), a.Long(5), a.Long(7)), memory(t, a.Ref(1), a.Long(2), a.Long(7)))
		return 0
	})
	put(c+"copySwapMemory0(Ljava/lang/Object;JLjava/lang/Object;JJJ)V", func(t *vm.Thread, a vm.Args) uint64 {
		to, from, size := memory(t, a.Ref(4), a.Long(5), a.Long(7)), memory(t, a.Ref(1), a.Long(2), a.Long(7)), int(a.Long(9))
		copy(to, from)
		for ; len(to) >= size; to = to[size:] {
			switch p := unsafe.Pointer(unsafe.SliceData(to)); size {
			case 2:
				*(*uint16)(p) = bits.ReverseBytes16(*(*uint16)(p))
			case 4:
				*(*uint32)(p) = bits.ReverseBytes32(*(*uint32)(p))
			case 8:
				*(*uint64)(p) = bits.ReverseBytes64(*(*uint64)(p))
			default:
				return 0
			}
		}
		return 0
	})
	nothing := func(*vm.Thread, vm.Args) uint64 { return 0 }
	put(c+"writebackMemory0(J)V", nothing)
	put(c+"writebackPreSync0()V", nothing)
	put(c+"writebackPostSync0()V", nothing)
	put(c+"getLoadAverage0([DI)I", func(t *vm.Thread, a vm.Args) uint64 {
		b, err := os.ReadFile("/proc/loadavg")
		if err != nil {
			return vm.Int(-1)
		}
		l, n := strings.Fields(string(b)), int32(0)
		for ; n < a.Int(2) && n < 3 && int(n) < len(l); n++ {
			v, _ := strconv.ParseFloat(l[n], 64)
			*(*float64)(t.VM.Address(a.Ref(1), 16+int64(n)*8)) = v
		}
		return vm.Int(n)
	})

	m.Register("jdk/internal/misc/ScopedMemoryAccess.closeScope0(Ljdk/internal/foreign/MemorySessionImpl;Ljdk/internal/misc/ScopedMemoryAccess$ScopedAccessError;)V", closeScope)
	const mapped = "java/nio/MappedMemoryUtils."
	m.Register(mapped+"load0(JJ)V", nothing)
	m.Register(mapped+"unload0(JJ)V", nothing)
	m.Register(mapped+"isLoaded0(JJJ)Z", nothing)
	m.Register(mapped+"force0(Ljava/io/FileDescriptor;JJ)V", nothing) // mapped files are shared, the system writes them
	m.Register("jdk/internal/vm/vector/VectorSupport.registerNatives()I", nothing)
	m.Register("jdk/internal/vm/vector/VectorSupport.getMaxLaneCount(Ljava/lang/Class;)I", func(*vm.Thread, vm.Args) uint64 { return vm.Int(-1) })
	m.Register("jdk/internal/vm/vector/VectorSupport.getCPUFeatures()Ljava/lang/String;", func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.NewString("")) })
}

func memory(t *vm.Thread, o vm.Ref, off, n int64) []byte {
	if n <= 0 {
		return nil
	}
	return unsafe.Slice((*byte)(t.VM.Address(o, off)), n)
}

// reflected returns the field behind a java.lang.reflect.Field.
func reflected(t *vm.Thread, r vm.Ref) *vm.Field {
	m := t.VM
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return nil
	}
	k := m.ClassOf(r)
	c := m.OfMirror(m.Ref(r, k.FindField("clazz", "Ljava/lang/Class;").Offset))
	if !t.Link(c) {
		return nil
	}
	return c.Fields[m.Int(r, k.FindField("slot", "I").Offset)]
}

func namedOffset(t *vm.Thread, a vm.Args, must bool) uint64 {
	c := t.Class(a.Ref(1))
	if c == nil || a.Ref(2) == 0 || !t.Link(c) {
		return 0
	}
	n := t.VM.Text(a.Ref(2))
	for _, f := range c.Fields {
		if f.Name == n && !f.Static() {
			return uint64(f.Offset)
		}
	}
	if must {
		t.Throw("java/lang/InternalError", n)
		return 0
	}
	return vm.Long(-1)
}

// closeScope throws when a thread is just using the memory of a scope. Ours finish an access before they can be stopped, so nobody is in one
// when the world stands still, unless Java code is between its check and the access. Then it is nearly always done a moment later.
func closeScope(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	session := a.Ref(1)
	for try := range 20 {
		busy := false
		m.StopWorld(t)
		m.Threads(func(o *vm.Thread) {
			if o == t {
				return
			}
			n := 0
			o.Locals(func(k *vm.Method, local func(int) vm.Ref) bool {
				if n++; k.Class.Name == "jdk/internal/misc/ScopedMemoryAccess" && k.Info != nil && k.Info.Bytecode() != nil {
					for i := range int(k.Locals) {
						busy = busy || local(i) == session
					}
				}
				return n < 20 && !busy
			})
		})
		m.StartWorld()
		if !busy {
			return 0
		}
		t.Block(func() { time.Sleep(time.Duration(try*50) * time.Microsecond) })
	}
	t.Throw("java/lang/IllegalStateException", "Session is acquired by 1 clients")
	return 0
}
