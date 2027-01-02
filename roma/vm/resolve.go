package vm

import (
	"strings"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/classfile"
)

// fail keeps the exception that a resolution has ended with, because the next one has to end in the same way, 5.4.3.
func (t *Thread) fail(c *Class, i uint16) {
	e := *t.exc
	if e == 0 || e == t.VM.lastResort || t.VM.ClassOf(e).Name == "java/lang/StackOverflowError" {
		return
	}
	vm := t.VM
	vm.linking.Lock()
	defer vm.linking.Unlock()
	if k := c.Const(i); !k.Done.Load() && k.Failed == 0 {
		vm.roots = append(vm.roots, e)
		k.Failed = e
	}
}

// failed throws what an earlier resolution has thrown.
func (t *Thread) failed(k *Constant) bool {
	t.VM.linking.Lock()
	defer t.VM.linking.Unlock()
	if k.Failed != 0 {
		*t.exc = k.Failed
		return true
	}
	return false
}

// ResolveClass returns the class that a constant of c names. Nil when an exception is pending.
func (t *Thread) ResolveClass(c *Class, i uint16) *Class {
	k := c.Const(i)
	if k.Done.Load() {
		return k.Class()
	}
	if t.failed(k) {
		return nil
	}
	n := c.File.Pool.Name(i)
	if n == c.File.Name { // a hidden class has another name than its constant says
		k.what = unsafe.Pointer(c)
		k.Done.Store(true)
		return c
	}
	d := t.LoadClass(c.Loader, n)
	if d == nil {
		if x := t.VM.ClassOf(*t.exc); x.Name == "java/lang/ClassNotFoundException" {
			e := t.Catch()
			n := len(t.held)
			t.held = append(t.held, e)
			t.ThrowCause("java/lang/NoClassDefFoundError", c.File.Pool.Name(i), e)
			t.held = t.held[:n]
		}
		t.fail(c, i)
		return nil
	}
	if !c.canSee(d) && !c.nestMates(t, d) {
		t.Throw("java/lang/IllegalAccessError", "failed to access class "+d.External()+" from class "+c.External()+" ("+homes(d, c)+")")
		t.fail(c, i)
		return nil
	}
	k.what = unsafe.Pointer(d)
	k.Done.Store(true)
	return d
}

// Nest returns the host of the nest of a class, 5.4.4. A host that cannot be had leaves the class alone.
func (c *Class) Nest(t *Thread) *Class {
	if c.Host != nil {
		return c.Host
	}
	h := c
	if c.File != nil && c.File.NestHost() != "" {
		if d := t.LoadClass(c.Loader, c.File.NestHost()); d == nil {
			*t.exc = 0
		} else if d.File != nil && d.SamePackage(c) {
			for _, n := range d.File.NestMembers() {
				if n == c.File.Name {
					h = d
				}
			}
		}
	}
	c.Host = h
	return h
}

func (c *Class) nestMates(t *Thread, d *Class) bool {
	return c == d || c.File != nil && d.File != nil && c.Nest(t) == d.Nest(t)
}

// canUse reports whether code of c may use a member of class d with these flags, where the reference names the class via.
func (c *Class) canUse(t *Thread, d, via *Class, access uint16) bool {
	switch {
	case access&AccPublic != 0 || c == d:
		return true
	case access&AccPrivate != 0:
		return c.nestMates(t, d)
	case c.SamePackage(d):
		return true
	case access&AccProtected == 0:
		return false
	}
	return c.Is(d) && (access&AccStatic != 0 || via.Is(c) || c.Is(via)) || via.Elem != nil // clone of an array
}

// ResolveField returns the field that a constant of c names.
func (t *Thread) ResolveField(c *Class, i uint16) *Field {
	k := c.Const(i)
	if k.Done.Load() {
		return k.Field()
	}
	if t.failed(k) {
		return nil
	}
	e := c.File.Pool.At(uint16(i))
	d := t.ResolveClass(c, e.A)
	if d == nil {
		return nil
	}
	name, desc := c.File.Pool.NameAndType(e.B)
	f := d.FindField(name, desc)
	switch {
	case f == nil:
		t.Throw("java/lang/NoSuchFieldError", "Class "+d.External()+" does not have member field '"+typeName(desc)+" "+name+"'")
	case !c.canUse(t, f.Class, d, f.Access):
		t.Throw("java/lang/IllegalAccessError", "class "+c.External()+" tried to access "+access(f.Access)+"field "+f.Class.External()+"."+name+" ("+homes(c, f.Class)+")")
	default:
		k.what = unsafe.Pointer(f)
		k.Done.Store(true)
		return f
	}
	t.fail(c, i)
	return nil
}

func access(a uint16) string {
	switch {
	case a&AccPrivate != 0:
		return "private "
	case a&AccProtected != 0:
		return "protected "
	}
	return ""
}

// ResolveMethod returns the method that a constant of c names. For signature polymorphic methods see handles.go.
func (t *Thread) ResolveMethod(c *Class, i uint16) *Method {
	k := c.Const(i)
	if k.Done.Load() {
		return k.Method()
	}
	if t.failed(k) {
		return nil
	}
	e := c.File.Pool.At(uint16(i))
	d := t.ResolveClass(c, e.A)
	if d == nil {
		return nil
	}
	name, desc := c.File.Pool.NameAndType(e.B)
	m := (*Method)(nil)
	iface := e.Tag == classfile.TagInterfaceMethodref
	if d.IsInterface() == iface {
		m = d.FindMethod(name, desc)
	}
	switch {
	case d.IsInterface() != iface:
		if iface {
			t.Throw("java/lang/IncompatibleClassChangeError", "Found class "+d.External()+", but interface was expected")
		} else {
			t.Throw("java/lang/IncompatibleClassChangeError", "Found interface "+d.External()+", but class was expected")
		}
	case m == nil:
		l := &Method{Class: d, Name: name, Desc: desc}
		t.Throw("java/lang/NoSuchMethodError", "'"+l.signature(true)+"'")
	case !c.canUse(t, m.Class, d, m.Access):
		t.Throw("java/lang/IllegalAccessError", "class "+c.External()+" tried to access "+access(m.Access)+"method '"+m.signature(true)+"' ("+homes(c, m.Class)+")")
	default:
		if m.Intrinsic != 0 && m.Desc != desc {
			if m = t.polymorphic(m, desc); m == nil {
				break
			}
		}
		k.what = unsafe.Pointer(m)
		k.Done.Store(true)
		return m
	}
	t.fail(c, i)
	return nil
}

// ResolveConstant returns what ldc pushes, as the bits of a slot. ref says that it is a reference. False when an exception is pending.
func (t *Thread) ResolveConstant(c *Class, i uint16) (v uint64, ref, ok bool) {
	k := c.Const(i)
	e := c.File.Pool.At(uint16(i))
	switch e.Tag {
	case classfile.TagInteger, classfile.TagFloat, classfile.TagLong, classfile.TagDouble:
		return e.Bits, false, true
	case classfile.TagClass:
		d := t.ResolveClass(c, i)
		if d == nil {
			return 0, false, false
		}
		return uint64(d.Mirror), true, true
	}
	if k.Done.Load() {
		return k.Value, e.Tag != classfile.TagDynamic || isRef(dynamicType(c, e)), true
	}
	if t.failed(k) {
		return 0, false, false
	}
	ref = true
	switch e.Tag {
	case classfile.TagString:
		v = uint64(t.Intern(c.File.Pool.Name(i)))
	case classfile.TagMethodType:
		v = uint64(t.MethodType(c.Loader, c.File.Pool.Name(i)))
	case classfile.TagMethodHandle:
		v = uint64(t.methodHandle(c, e))
	case classfile.TagDynamic:
		v = t.dynamic(c, e)
		ref = isRef(dynamicType(c, e))
	default:
		t.Throw("java/lang/ClassFormatError", "constant that cannot be loaded in "+c.External())
	}
	if *t.exc != 0 {
		t.fail(c, i)
		return 0, false, false
	}
	t.VM.linking.Lock()
	defer t.VM.linking.Unlock()
	if k.Done.Load() { // all threads have to see the same object
		return k.Value, ref, true
	}
	if ref && v != 0 {
		t.VM.roots = append(t.VM.roots, Ref(v))
	}
	k.Value = v
	k.Done.Store(true)
	return v, ref, true
}

func dynamicType(c *Class, e classfile.Entry) string {
	_, d := c.File.Pool.NameAndType(e.B)
	return d
}

// Init initialises a class and what is above it, 5.5. False when an exception is pending.
func (t *Thread) Init(c *Class) bool {
	if c.state.Load() == Initialised {
		return true
	}
	if !t.Link(c) {
		return false
	}
	c.initLock.Lock()
	for {
		s := c.state.Load()
		if s == Initialised || s == Initialising && c.initBy == t {
			c.initLock.Unlock()
			return true
		}
		if s == Failed {
			e := c.initError
			c.initLock.Unlock()
			t.ThrowCause("java/lang/NoClassDefFoundError", "Could not initialize class "+c.External(), e)
			return false
		}
		if s == Linked {
			break
		}
		done := c.initDone
		c.initLock.Unlock()
		t.Block(func() {
			select {
			case <-done:
			case <-t.VM.ending.signal:
			}
		})
		c.initLock.Lock()
	}
	c.initBy, c.initDone = t, make(chan struct{})
	c.state.Store(Initialising)
	c.initLock.Unlock()
	end := func(state int32, e Ref) {
		c.initLock.Lock()
		c.initError, c.initBy = e, nil
		c.state.Store(state)
		close(c.initDone)
		c.initLock.Unlock()
	}
	ok := true
	if !c.IsInterface() {
		ok = c.Super == nil || t.Init(c.Super)
		for _, i := range c.AllIfaces {
			if ok && i.state.Load() != Initialised && i.hasDefaults() {
				ok = t.Init(i)
			}
		}
	}
	if !ok {
		end(Failed, 0)
		return false
	}
	if t.VM.Trace != nil {
		t.VM.Trace("init " + c.Name)
	}
	for _, f := range c.Fields {
		if f.Static() && f.Info.Constant != 0 && c.File.Pool.Tag(f.Info.Constant) == classfile.TagString {
			s := t.Intern(c.File.Pool.Name(f.Info.Constant))
			if s == 0 {
				end(Failed, 0)
				return false
			}
			t.VM.setRefAt(c.Statics+f.Offset, s)
		}
	}
	if m := c.Declared("<clinit>", "()V"); m != nil {
		t.Invoke(m)
		m.code.Store(nil) // it never runs again
	}
	if *t.exc == 0 {
		end(Initialised, 0)
		return true
	}
	e := t.Catch()
	n := len(t.held)
	t.held = append(t.held, e)
	k := t.VM.ClassOf(e)
	first := e // what later attempts show as the cause
	if err := t.LoadClass(t.VM.Boot, "java/lang/Error"); err != nil && !k.Is(err) {
		t.throw("java/lang/ExceptionInInitializerError", "", 0)
		x := t.Catch()
		t.held = append(t.held, x)
		t.VM.SetRef(x, t.VM.Well.ThrowableCause, e)
		e = x
	}
	text := "Exception " + k.External()
	if s := t.VM.Ref(first, t.VM.Well.ThrowableMessage); s != 0 {
		text += ": " + t.VM.Text(s)
	}
	t.Throw("java/lang/ExceptionInInitializerError", text+" [in thread \""+t.Name()+"\"]")
	later := t.Catch()
	t.VM.SetRef(later, t.VM.Well.ThrowableTrace, t.VM.Ref(first, t.VM.Well.ThrowableTrace))
	t.VM.SetRef(later, t.VM.Well.ThrowableBacktrace, t.VM.Ref(first, t.VM.Well.ThrowableBacktrace))
	t.VM.SetInt(later, t.VM.Well.ThrowableDepth, t.VM.Int(first, t.VM.Well.ThrowableDepth))
	t.VM.linking.Lock()
	t.VM.roots = append(t.VM.roots, later)
	t.VM.linking.Unlock()
	end(Failed, later)
	t.held = t.held[:n]
	*t.exc = e
	return false
}

func (c *Class) hasDefaults() bool {
	for _, m := range c.Methods {
		if !m.Static() && !m.Abstract() {
			return true
		}
	}
	return false
}

// Name of the thread as Java code has set it.
func (t *Thread) Name() string {
	if t.Object != 0 {
		if f := t.VM.Well.Thread.FindField("name", "Ljava/lang/String;"); f != nil {
			if s := t.VM.Ref(t.Object, f.Offset); s != 0 {
				return t.VM.Text(s)
			}
		}
	}
	return "main"
}

// Internal turns java.lang.String into java/lang/String.
func Internal(name string) string { return strings.ReplaceAll(name, ".", "/") }
