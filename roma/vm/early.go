package vm

import (
	"sync/atomic"

	"github.com/sirin-interact/gopher/roma/classfile"
	op "github.com/sirin-interact/gopher/roma/opcode"
)

// early resolves what the instructions of a method name, as slow does, as far as it needs no Java code, no exception and no thread: the classes
// are loaded, and those with statics initialised. Code that is compiled before a part of the method has run is then complete.
func (vm *VM) early(m *Method, c *Code) {
	for i := range c.Words {
		w := atomic.LoadUint64(&c.Words[i])
		if o := uint16(w); o < qConst { // the rest is quick
			if q := vm.quick(m, o, uint16(w>>32)); q != 0 {
				atomic.CompareAndSwapUint64(&c.Words[i], w, q)
				c.early[i/64].Or(1 << (i % 64))
			}
		}
	}
}

// cold reports whether an instruction that names something was not reached while the method was interpreted.
func (c *Code) cold(i int32) bool { return c.early != nil && c.early[i/64].Load()>>(i%64)&1 != 0 }

// quick returns the quick form of an instruction, or 0.
func (vm *VM) quick(m *Method, o, i uint16) uint64 {
	c := m.Class
	switch o {
	case op.Getstatic, op.Putstatic, op.Getfield, op.Putfield:
		f := c.peekField(i)
		put, static := o == op.Putstatic || o == op.Putfield, o == op.Getstatic || o == op.Putstatic
		switch {
		case f == nil || f.Static() != static || f.Class.state.Load() < Linked || static && !f.Class.Ready():
		case put && f.Access&AccFinal != 0 && (f.Class != c || m.Name != map[bool]string{true: "<clinit>", false: "<init>"}[static]):
		case static:
			return Word(quickField(f, put, true), 0, int32(f.Class.Statics+f.Offset))
		default:
			return Word(quickField(f, put, false), 0, int32(f.Offset))
		}
	case op.New:
		if d := c.peekClass(i); d != nil && d.Access&(AccAbstract|AccInterface) == 0 && d.Elem == nil && d.Ready() {
			return Word(qNew, 0, int32(d.Index))
		}
	case op.Checkcast, op.Instanceof:
		if d := c.peekClass(i); d != nil && o == op.Checkcast {
			return Word(qCast, 0, int32(d.Index))
		} else if d != nil {
			return Word(qInstance, 0, int32(d.Index))
		}
	case op.Anewarray:
		if d := c.peekClass(i); d != nil {
			if a := d.arrayOf.Load(); a != nil {
				return Word(qNewArray, 0, int32(a.Index))
			}
		}
	case op.Newarray:
		return Word(qNewArray, 0, int32(vm.Well.Arrays["....ZCFDBSIJ"[i]].Index))
	case op.Invokestatic, op.Invokespecial, op.Invokevirtual, op.Invokeinterface:
		x := c.peekMethod(i)
		if x == nil || x.Intrinsic != 0 || x.Static() != (o == op.Invokestatic) || x.Class.state.Load() < Linked {
			return 0
		}
		direct := Word(qInvokeSpecial, x.Args, int32(x.ID))
		switch {
		case o == op.Invokestatic:
			if x.Class.Ready() {
				return Word(qInvokeDirect, 0, int32(x.ID))
			}
		case o == op.Invokespecial:
			if !x.Abstract() && (x.Name == "<init>" || c == x.Class || x.Class.IsInterface()) { // otherwise slow looks for the one above c
				return direct
			}
		case x.Access&AccPrivate != 0 || x.VIndex < 0 && !x.Class.IsInterface():
			return direct
		case x.Class.IsInterface():
			if o == op.Invokeinterface {
				return Word(qInvokeIface, x.Args, int32(x.ID))
			}
		case x.Access&AccFinal != 0 || x.Class.Access&AccFinal != 0:
			return direct
		default:
			return Word(qInvokeVirtual, x.Args, x.VIndex)
		}
	}
	return 0
}

// peekClass is ResolveClass for who can neither load a class nor throw: nil says that it has to be tried with a thread.
func (c *Class) peekClass(i uint16) *Class {
	if k := c.Const(i); k.Done.Load() {
		return k.Class()
	}
	n := c.File.Pool.Name(i)
	if n == c.File.Name {
		return c
	}
	if d := c.Loader.Loaded(n); d != nil && c.canSee(d) {
		return d
	}
	return nil
}

func (c *Class) peekField(i uint16) *Field {
	if k := c.Const(i); k.Done.Load() {
		return k.Field()
	}
	e := c.File.Pool.At(i)
	d := c.peekClass(e.A)
	if d == nil {
		return nil
	}
	f := d.FindField(c.File.Pool.NameAndType(e.B))
	if f == nil || !c.mayUse(f.Class, d, f.Access) {
		return nil
	}
	return f
}

func (c *Class) peekMethod(i uint16) *Method {
	if k := c.Const(i); k.Done.Load() {
		return k.Method()
	}
	e := c.File.Pool.At(i)
	d := c.peekClass(e.A)
	if d == nil || d.IsInterface() != (e.Tag == classfile.TagInterfaceMethodref) || d.Elem != nil {
		return nil
	}
	m := d.FindMethod(c.File.Pool.NameAndType(e.B))
	if m == nil || !c.mayUse(m.Class, d, m.Access) {
		return nil
	}
	return m
}

// mayUse is canUse without the cases that need more than a look.
func (c *Class) mayUse(d, via *Class, access uint16) bool {
	return access&AccPublic != 0 || c == d || access&AccPrivate == 0 && c.SamePackage(d) || access&AccProtected != 0 && c.Is(d) && c.Is(via)
}
