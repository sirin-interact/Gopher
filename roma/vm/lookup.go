package vm

import (
	"hash/maphash"
	"math"
	"strings"
)

// names finds methods of a list by name and descriptor: places in the list plus one, by hash. There are as many of these as classes, so they
// are small.
type names []uint16

var namesSeed = maphash.MakeSeed()

func hashOf(name, desc string) uint64 {
	return maphash.String(namesSeed, name) + 31*maphash.String(namesSeed, desc)
}

// nameAll makes the table of a list. Of two methods with the same name the later one counts, unless better says otherwise.
func nameAll(l []*Method, better func(old *Method) bool) *names {
	n := 4
	for n < len(l)+len(l)/2 {
		n *= 2
	}
	t := make(names, n)
	for i, m := range l[:min(len(l), math.MaxUint16)] {
		h := hashOf(m.Name, m.Desc) & uint64(n-1)
		for ; t[h] != 0; h = (h + 1) & uint64(n-1) {
			if o := l[t[h]-1]; o.Name == m.Name && o.Desc == m.Desc {
				break
			}
		}
		if t[h] == 0 || better(l[t[h]-1]) {
			t[h] = uint16(i + 1)
		}
	}
	return &t
}

func (t names) find(l []*Method, name, desc string) *Method {
	mask := uint64(len(t) - 1)
	for h := hashOf(name, desc) & mask; t[h] != 0; h = (h + 1) & mask {
		if m := l[t[h]-1]; m.Name == name && m.Desc == desc {
			return m
		}
	}
	for _, m := range l[min(len(l), math.MaxUint16):] {
		if m.Name == name && m.Desc == desc {
			return m
		}
	}
	return nil
}

// Declared returns the method of this class alone.
func (c *Class) Declared(name, desc string) *Method {
	if len(c.Methods) < 8 {
		for _, m := range c.Methods {
			if m.Name == name && m.Desc == desc {
				return m
			}
		}
		return nil
	}
	l := c.byName.Load()
	if l == nil {
		l = nameAll(c.Methods, func(*Method) bool { return true })
		c.byName.Store(l)
	}
	return l.find(c.Methods, name, desc)
}

// FindMethod looks a method up as 5.4.3.3 says: in the class and above it, then in its interfaces. For an interface it does what 5.4.3.4
// says.
func (c *Class) FindMethod(name, desc string) *Method {
	if c.IsInterface() {
		if m := c.Declared(name, desc); m != nil {
			return m
		}
		if m := c.Super.Declared(name, desc); m != nil && m.Access&AccPublic != 0 && !m.Static() {
			return m
		}
	} else {
		for k := c; k != nil; k = k.Super {
			if m := k.Declared(name, desc); m != nil {
				return m
			}
			if k.Name == "java/lang/invoke/MethodHandle" || k.Name == "java/lang/invoke/VarHandle" {
				if m := k.Declared(name, "([Ljava/lang/Object;)Ljava/lang/Object;"); m != nil && m.Intrinsic != 0 {
					return m
				}
				for _, m := range k.Methods { // some of VarHandle return void or boolean
					if m.Name == name && m.Intrinsic != 0 {
						return m
					}
				}
			}
		}
	}
	if m := c.specific(name, desc); m != nil && !m.Conflict {
		return m
	}
	for _, i := range c.AllIfaces {
		if m := i.Declared(name, desc); m != nil && !m.Static() && m.Access&AccPrivate == 0 {
			return m
		}
	}
	return nil
}

// FindField looks in the class, its interfaces and above it, 5.4.3.2.
func (c *Class) FindField(name, desc string) *Field {
	for ; c != nil; c = c.Super {
		for _, f := range c.Fields {
			if f.Name == name && f.Desc == desc {
				return f
			}
		}
		for _, i := range c.Interfaces {
			if f := i.FindField(name, desc); f != nil {
				return f
			}
		}
	}
	return nil
}

// slot finds a virtual method by name.
func (c *Class) slot(name, desc string) *Method {
	l := c.slots.Load()
	if l == nil {
		l = nameAll(c.VTable, func(old *Method) bool { return old.Access&AccPublic == 0 })
		c.slots.Store(l)
	}
	return l.find(c.VTable, name, desc)
}

// SelectInterface finds the method that runs for the interface method m on an object of class c, 5.4.6, and remembers it in the itab.
func (t *Thread) SelectInterface(c *Class, m *Method) *Method {
	if m.Access&AccPrivate != 0 {
		return m
	}
	if !c.Is(m.Class) {
		t.Throw("java/lang/IncompatibleClassChangeError", "Class "+c.External()+" does not implement the requested interface "+m.Class.External())
		return nil
	}
	s := c.slot(m.Name, m.Desc)
	switch {
	case s == nil || s.Abstract() && !s.Conflict:
		t.Throw("java/lang/AbstractMethodError", "Receiver class "+c.External()+" does not define or inherit an implementation of the resolved method "+m.describe()+" of interface "+m.Class.External()+".")
		return nil
	case s.Access&AccPublic == 0:
		t.Throw("java/lang/IllegalAccessError", "class "+c.External()+" cannot implement "+m.Class.External()+"."+m.Name+" with a method that is not public")
		return nil
	}
	c.remember(m.ID, s)
	return s
}

// describe is the method as Java prints it in errors: 'abstract int a.B.c(int, java.lang.String)'.
func (m *Method) describe() string {
	var b strings.Builder
	b.WriteByte('\'')
	if m.Abstract() {
		b.WriteString("abstract ")
	}
	b.WriteString(m.signature(true))
	b.WriteByte('\'')
	return b.String()
}

func (m *Method) signature(class bool) string {
	d := m.Desc
	i := strings.IndexByte(d, ')')
	var b strings.Builder
	b.WriteString(typeName(d[i+1:]))
	b.WriteByte(' ')
	if class {
		b.WriteString(m.Class.External())
		b.WriteByte('.')
	}
	b.WriteString(m.Name)
	b.WriteByte('(')
	for p, n := d[1:i], 0; p != ""; n++ {
		l := 1
		for p[l-1] == '[' {
			l++
		}
		if p[l-1] == 'L' {
			l = strings.IndexByte(p, ';') + 1
		}
		if n > 0 {
			b.WriteString(", ")
		}
		b.WriteString(typeName(p[:l]))
		p = p[l:]
	}
	b.WriteByte(')')
	return b.String()
}

// typeName is a type of a descriptor in the language: int[], java.lang.String.
func typeName(d string) string {
	n := 0
	for d[n] == '[' {
		n++
	}
	s := ""
	switch d[n] {
	case 'L':
		s = strings.ReplaceAll(d[n+1:len(d)-1], "/", ".")
	case 'Z':
		s = "boolean"
	case 'B':
		s = "byte"
	case 'C':
		s = "char"
	case 'S':
		s = "short"
	case 'I':
		s = "int"
	case 'J':
		s = "long"
	case 'F':
		s = "float"
	case 'D':
		s = "double"
	case 'V':
		s = "void"
	}
	return s + strings.Repeat("[]", n)
}

// typeNameOf is the name of a class as the language writes it, int[] for [I.
func (c *Class) typeNameOf() string {
	if c.Elem != nil {
		return c.Elem.typeNameOf() + "[]"
	}
	return c.External()
}

// holdAll holds the objects among arguments.
func (t *Thread) holdAll(args []uint64) {
	for _, a := range args {
		if r := t.VM.Heap.Find(a); r != 0 {
			t.held = append(t.held, r)
		}
	}
}

// initWith initialises a class and keeps the objects among arguments that are in no frame yet meanwhile.
func (t *Thread) initWith(c *Class, args []uint64) bool {
	if c.state.Load() == Initialised {
		return true
	}
	n := len(t.held)
	t.holdAll(args)
	ok := t.Init(c)
	t.held = t.held[:n]
	return ok
}

// Call runs a static method of a class, which is initialised first. The caller checks for an exception.
func (t *Thread) Call(c *Class, name, desc string, args ...uint64) uint64 {
	m := c.FindMethod(name, desc)
	if m == nil || !m.Static() {
		t.Throw("java/lang/NoSuchMethodError", c.External()+"."+name+desc)
		return 0
	}
	if !t.initWith(m.Class, args) {
		return 0
	}
	return t.Invoke(m, args...)
}

// CallVirtual runs the method that an object has for a name.
func (t *Thread) CallVirtual(r Ref, name, desc string, args ...uint64) uint64 {
	m := t.VM.ClassOf(r).slot(name, desc)
	if m == nil {
		t.Throw("java/lang/NoSuchMethodError", t.VM.ClassOf(r).External()+"."+name+desc)
		return 0
	}
	var a [8]uint64
	return t.Invoke(m, append(append(a[:0], uint64(r)), args...)...)
}

// Construct makes an object and calls a constructor.
func (t *Thread) Construct(c *Class, desc string, args ...uint64) Ref {
	if !t.initWith(c, args) {
		return 0
	}
	m := c.Declared("<init>", desc)
	if m == nil {
		t.Throw("java/lang/NoSuchMethodError", c.External()+".<init>"+desc)
		return 0
	}
	n := len(t.held)
	t.holdAll(args)
	r := t.New(c)
	t.held = t.held[:n]
	if r == 0 {
		return 0
	}
	t.held = append(t.held, r)
	var a [8]uint64
	t.Invoke(m, append(append(a[:0], uint64(r)), args...)...)
	t.held = t.held[:n]
	if *t.exc != 0 {
		return 0
	}
	if t.inNative() {
		t.held = append(t.held, r)
	}
	return r
}
