package native

import (
	"fmt"
	"math"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

func registerObject(m *vm.VM) {
	m.Register("java/lang/Object.getClass()Ljava/lang/Class;", func(t *vm.Thread, a vm.Args) uint64 {
		return uint64(t.VM.ClassOf(a.Ref(0)).Mirror)
	})
	m.Register("java/lang/Object.hashCode()I", func(t *vm.Thread, a vm.Args) uint64 { return vm.Int(t.VM.HashOf(a.Ref(0))) })
	m.Register("java/lang/System.identityHashCode(Ljava/lang/Object;)I", func(t *vm.Thread, a vm.Args) uint64 {
		if a.Ref(0) == 0 {
			return 0
		}
		return vm.Int(t.VM.HashOf(a.Ref(0)))
	})
	m.Register("java/lang/Object.clone()Ljava/lang/Object;", clone)
	m.Register("java/lang/Object.notify()V", func(t *vm.Thread, a vm.Args) uint64 { t.Notify(a.Ref(0), false); return 0 })
	m.Register("java/lang/Object.notifyAll()V", func(t *vm.Thread, a vm.Args) uint64 { t.Notify(a.Ref(0), true); return 0 })
	m.Register("java/lang/Object.wait0(J)V", func(t *vm.Thread, a vm.Args) uint64 {
		t.Wait(a.Ref(0), millis(a.Long(1)))
		return 0
	})
	m.Register("java/lang/System.arraycopy(Ljava/lang/Object;ILjava/lang/Object;II)V", arraycopy)
	m.Register("java/lang/System.nanoTime()J", func(*vm.Thread, vm.Args) uint64 { return uint64(time.Since(start)) })
	m.Register("java/lang/System.currentTimeMillis()J", func(*vm.Thread, vm.Args) uint64 { return uint64(time.Now().UnixMilli()) })
}

var start = time.Now()

// millis turns a time of the library into a duration without overflow. 0 stays 0.
func millis(n int64) time.Duration {
	if n > int64(1<<62/time.Millisecond) {
		return 1 << 62
	}
	return time.Duration(n) * time.Millisecond
}

func clone(t *vm.Thread, a vm.Args) uint64 {
	r := a.Ref(0)
	m := t.VM
	c := m.ClassOf(r)
	if c.Elem != nil {
		n := t.NewArray(c, m.Length(r))
		if n == 0 {
			return 0
		}
		m.CopyNew(n, r, c.First, uint32(m.Length(r))<<c.Shift)
		return uint64(n)
	}
	if !c.Is(m.Well.Cloneable) {
		t.Throw("java/lang/CloneNotSupportedException", c.External())
		return 0
	}
	n := t.New(c)
	if n == 0 {
		return 0
	}
	m.CopyNew(n, r, 8, c.Size-8)
	return uint64(n)
}

func arraycopy(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	from, to := a.Ref(0), a.Ref(2)
	if from == 0 || to == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	i, j, n := a.Int(1), a.Int(3), a.Int(4)
	c, d := m.ClassOf(from), m.ClassOf(to)
	switch {
	case c.Elem == nil:
		t.Throw("java/lang/ArrayStoreException", "arraycopy: source type "+c.External()+" is not an array")
		return 0
	case d.Elem == nil:
		t.Throw("java/lang/ArrayStoreException", "arraycopy: destination type "+d.External()+" is not an array")
		return 0
	case c != d && (c.Elem.Prim != 0 || d.Elem.Prim != 0):
		switch {
		case c.Elem.Prim != 0 && d.Elem.Prim != 0:
			t.Throw("java/lang/ArrayStoreException", "arraycopy: type mismatch: can not copy "+c.Elem.Name+"[] into "+d.Elem.Name+"[]")
		case c.Elem.Prim != 0:
			t.Throw("java/lang/ArrayStoreException", "arraycopy: type mismatch: can not copy "+c.Elem.Name+"[] into object array[]")
		default:
			t.Throw("java/lang/ArrayStoreException", "arraycopy: type mismatch: can not copy object array[] into "+d.Elem.Name+"[]")
		}
		return 0
	}
	if x, y := int32(m.Length(from)), int32(m.Length(to)); i < 0 || j < 0 || n < 0 || uint32(i)+uint32(n) > uint32(x) || uint32(j)+uint32(n) > uint32(y) {
		kind := "object array"
		if c.Elem.Prim != 0 {
			kind = c.Elem.Name
		}
		text := ""
		switch {
		case i < 0:
			text = fmt.Sprintf("arraycopy: source index %d out of bounds for %s[%d]", i, kind, x)
		case j < 0:
			text = fmt.Sprintf("arraycopy: destination index %d out of bounds for %s[%d]", j, kind, y)
		case n < 0:
			text = fmt.Sprintf("arraycopy: length %d is negative", n)
		case uint32(i)+uint32(n) > uint32(x):
			text = fmt.Sprintf("arraycopy: last source index %d out of bounds for %s[%d]", uint32(i)+uint32(n), kind, x)
		default:
			text = fmt.Sprintf("arraycopy: last destination index %d out of bounds for %s[%d]", uint32(j)+uint32(n), kind, y)
		}
		t.Throw("java/lang/ArrayIndexOutOfBoundsException", text)
		return 0
	}
	if c.Elem.Prim != 0 {
		m.CopyBytes(to, c.First+uint32(j)<<c.Shift, from, c.First+uint32(i)<<c.Shift, uint32(n)<<c.Shift)
		return 0
	}
	if c == d || c.Elem.Is(d.Elem) {
		m.CopyRefs(to, int(j), from, int(i), int(n))
		return 0
	}
	for k := range n {
		e := m.Elem(from, int(i+k))
		if e != 0 && !m.ClassOf(e).Is(d.Elem) {
			t.Throw("java/lang/ArrayStoreException", fmt.Sprintf("arraycopy: element type mismatch: can not cast one of the elements of %s[] to the type of the destination array, %s", c.Elem.External(), d.Elem.External()))
			return 0
		}
		m.SetElem(to, int(j+k), e)
	}
	return 0
}

func floatBits(v float64) uint64 { return math.Float64bits(v) }
