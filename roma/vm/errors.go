package vm

import (
	"fmt"
	"strings"
)

// Throw makes an exception of a class of the library pending; an empty message means null. It may run Java code. When that fails, the
// exception that it has met is pending instead.
func (t *Thread) Throw(class, message string) { t.throw(class, message, 0) }

// ThrowCause is Throw with a cause.
func (t *Thread) ThrowCause(class, message string, cause Ref) { t.throw(class, message, cause) }

func (t *Thread) throw(class, message string, cause Ref) {
	*t.exc = 0
	if t.VM.Trace != nil {
		t.VM.Trace("throw " + class + ": " + message + " at " + t.where())
	}
	if t.throwing >= 4 { // the library cannot even make errors
		if *t.exc = t.VM.lastResort; *t.exc == 0 {
			panic(class + ": " + message + " at " + t.where())
		}
		return
	}
	t.throwing++
	defer func() { t.throwing-- }()
	n := len(t.held)
	defer func() { t.held = t.held[:n] }()
	if cause != 0 {
		t.held = append(t.held, cause)
	}
	c := t.LoadClass(t.VM.Boot, class)
	if c == nil {
		return
	}
	var r Ref
	if message == "" {
		r = t.Construct(c, "()V")
	} else {
		s := t.NewString(message)
		if s == 0 {
			return
		}
		t.held = append(t.held, s)
		r = t.Construct(c, "(Ljava/lang/String;)V", uint64(s))
	}
	if r == 0 {
		return
	}
	if cause != 0 {
		t.VM.SetRef(r, t.VM.Well.ThrowableCause, cause)
	}
	*t.exc = r
}

// where names the method that runs, for traces.
func (t *Thread) where() string {
	var b strings.Builder
	n := 0
	t.Frames(func(m *Method, pc int32) bool {
		fmt.Fprintf(&b, "%s@%d:%d < ", m, m.Bytecode(pc), m.Line(pc))
		n++
		return n < 6
	})
	return b.String()
}

func (t *Thread) overflow() {
	if t.overflowing { // there is no room to make another one
		*t.exc = t.VM.lastResort
		return
	}
	t.overflowing = true
	t.spare(reserve / 2)
	t.Throw("java/lang/StackOverflowError", "")
	t.spare(0)
	t.overflowing = false
}

// spare moves the limits of the stack further away, for making the exception.
func (t *Thread) spare(n uint32) {
	t.limit = t.tp + t.stack - reserve + n
	*(*uint32)(t.VM.at(t.tp + tpLimit)) = t.limit
	if t.most = maxFrames; n > 0 {
		t.most += 256
	}
}

func (t *Thread) outOfMemory() {
	if t.VM.lastResort != 0 {
		*t.exc = t.VM.lastResort
		return
	}
	t.Throw("java/lang/OutOfMemoryError", "Java heap space")
}

// Ready prepares what is thrown when nothing can be allocated any more. The library has to be usable.
func (t *Thread) Ready() bool {
	t.Throw("java/lang/OutOfMemoryError", "Java heap space")
	e := t.Catch()
	t.VM.linking.Lock()
	t.VM.roots = append(t.VM.roots, e)
	t.VM.linking.Unlock()
	t.VM.lastResort = e
	return e != 0
}

func (t *Thread) outOfBounds(i, n int32) {
	t.Throw("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("Index %d out of bounds for length %d", i, n))
}

// nullPointer throws for the instruction at f.PC.
func (t *Thread) nullPointer(*Frame) { t.Throw("java/lang/NullPointerException", "") }

func (t *Thread) castFailed(o Ref, c *Class) {
	d := t.VM.ClassOf(o)
	t.Throw("java/lang/ClassCastException", fmt.Sprintf("class %s cannot be cast to class %s (%s)", d.External(), c.External(), homes(d, c)))
}

// homes says where two classes come from: a and b are in module java.base of loader 'bootstrap'.
func homes(a, b *Class) string {
	x, y := a.home(), b.home()
	if x == y {
		return a.External() + " and " + b.External() + " are in " + x
	}
	return a.External() + " is in " + x + "; " + b.External() + " is in " + y
}

func (c *Class) home() string {
	for c.Elem != nil {
		c = c.Elem
	}
	vm := c.VM
	l := "'bootstrap'"
	if c.Loader.Object != 0 {
		l = loaderName(vm, c.Loader.Object)
	}
	if m := vm.ModuleName(c); m != "" {
		return "module " + m + " of loader " + l
	}
	return "unnamed module of loader " + l
}

func loaderName(vm *VM, r Ref) string {
	c := vm.ClassOf(r)
	if f := c.FindField("name", "Ljava/lang/String;"); f != nil {
		if s := vm.Ref(r, f.Offset); s != 0 {
			if s := vm.Text(s); s == "app" || s == "platform" {
				return "'" + s + "'"
			} else {
				return fmt.Sprintf("'%s' @%x", s, vm.HashOf(r))
			}
		}
	}
	return fmt.Sprintf("%s @%x", c.External(), vm.HashOf(r))
}

// ModuleName is the name of the module of a class, "" for an unnamed one.
func (vm *VM) ModuleName(c *Class) string {
	m := vm.Ref(c.Mirror, vm.Well.ClassModule)
	if m == 0 {
		if c.Loader.Object == 0 {
			return "java.base"
		}
		return ""
	}
	if f := vm.Well.Module.FindField("name", "Ljava/lang/String;"); f != nil {
		if s := vm.Ref(m, f.Offset); s != 0 {
			return vm.Text(s)
		}
	}
	return ""
}

// HashOf is the identity hash code. Objects never move, so their address decides it.
func (vm *VM) HashOf(r Ref) int32 {
	h := uint32(r) >> 3
	h ^= h >> 15
	h *= 0x2c1b3c6d
	h ^= h >> 12
	h *= 0x297a2d39
	h ^= h >> 15
	if h &= 0x7fffffff; h == 0 {
		return 1
	}
	return int32(h)
}
