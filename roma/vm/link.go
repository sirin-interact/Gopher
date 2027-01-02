package vm

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/heap"
)

// Loader is a class loader. The boot loader has Object 0.
type Loader struct {
	VM      *VM
	Object  Ref
	classes map[string]*Class // what it has defined or was asked for first, guarded by VM.linking
	modules map[string]Ref    // java.lang.Module by package
	Unnamed Ref
}

// LoaderOf returns the loader behind a java.lang.ClassLoader, or the boot loader for null.
func (vm *VM) LoaderOf(r Ref) *Loader {
	if r == 0 {
		return vm.Boot
	}
	vm.linking.Lock()
	defer vm.linking.Unlock()
	l := vm.loaders[r]
	if l == nil {
		l = &Loader{VM: vm, Object: r, classes: map[string]*Class{}}
		if vm.loaders == nil {
			vm.loaders = map[Ref]*Loader{}
		}
		vm.loaders[r] = l
		vm.roots = append(vm.roots, r)
	}
	return l
}

// Loaded returns a class that the loader has given before, or nil.
func (l *Loader) Loaded(name string) *Class {
	l.VM.linking.Lock()
	defer l.VM.linking.Unlock()
	return l.classes[name]
}

// record notes that l gives c for its name. When another thread was faster, that one's class is returned.
func (l *Loader) record(name string, c *Class) *Class {
	l.VM.linking.Lock()
	defer l.VM.linking.Unlock()
	if old := l.classes[name]; old != nil {
		return old
	}
	l.classes[name] = c
	return c
}

// LoadClass returns the class with an internal name or a descriptor of an array, as seen by the loader l, without initialising it. Nil
// when an exception is pending.
func (t *Thread) LoadClass(l *Loader, name string) *Class {
	c := t.TryLoad(l, name)
	if c == nil && *t.exc == 0 {
		t.Throw("java/lang/NoClassDefFoundError", name)
	}
	return c
}

// TryLoad is LoadClass that returns nil without an exception when the boot loader does not have the class.
func (t *Thread) TryLoad(l *Loader, name string) *Class {
	if c := l.Loaded(name); c != nil {
		return c
	}
	if name != "" && name[0] == '[' {
		if classfile.TypeLen(name) != len(name) || len(name) > 255 && name[254] == '[' {
			return nil
		}
		e := t.typeClass(l, name[1:], false)
		if e == nil {
			return nil
		}
		return t.arrayOf(e)
	}
	if l.Object != 0 {
		return t.askLoader(l, name)
	}
	b, err := t.VM.bootFile(name)
	if err != nil {
		t.Throw("java/lang/NoClassDefFoundError", name+": "+err.Error())
		return nil
	}
	if b == nil {
		return nil
	}
	return t.Define(l, name, b, DefineOptions{race: true})
}

func (vm *VM) bootFile(name string) ([]byte, error) {
	i := strings.LastIndexByte(name, '/')
	if i < 0 {
		return nil, nil
	}
	m := vm.Image.Module(name[:i])
	if m == "" {
		return nil, nil
	}
	if m != "java.base" { // the library says which others belong to the boot loader
		vm.linking.Lock()
		has := vm.Boot.modules[name[:i]] != 0
		vm.linking.Unlock()
		if !has {
			return nil, nil
		}
	}
	b, _, err := vm.Image.Find(m, name+".class")
	return b, err
}

func (t *Thread) askLoader(l *Loader, name string) *Class {
	s := t.NewString(strings.ReplaceAll(name, "/", "."))
	if s == 0 {
		return nil
	}
	r := Ref(t.CallVirtual(l.Object, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;", uint64(s)))
	if *t.exc != 0 {
		return nil
	}
	if r == 0 {
		t.Throw("java/lang/NoClassDefFoundError", name)
		return nil
	}
	c := t.VM.OfMirror(r)
	if c.Name != name {
		t.Throw("java/lang/NoClassDefFoundError", name+" (wrong name: "+c.Name+")")
		return nil
	}
	return l.record(name, c)
}

// typeClass returns the class of the type at the beginning of a descriptor. Nothing may follow it.
func (t *Thread) typeClass(l *Loader, desc string, must bool) *Class {
	switch desc[0] {
	case 'L':
		desc = desc[1 : len(desc)-1]
	case '[':
	default:
		return t.VM.Well.Prims[desc[0]]
	}
	if must {
		return t.LoadClass(l, desc)
	}
	return t.TryLoad(l, desc)
}

// TypeClass returns the class of a type in a descriptor, such as I or Ljava/lang/String;.
func (t *Thread) TypeClass(l *Loader, desc string) *Class { return t.typeClass(l, desc, true) }

// ArrayOf returns the class of arrays with elements of class c. It is nil when there is no memory for its mirror.
func (vm *VM) ArrayOf(c *Class) *Class { return vm.main.arrayOf(c) }

func (t *Thread) arrayOf(e *Class) *Class {
	if a := e.arrayOf.Load(); a != nil {
		return a
	}
	vm := t.VM
	name := "[L" + e.Name + ";"
	switch {
	case e.Elem != nil:
		name = "[" + e.Name
	case e.Prim != 0:
		name = "[" + string(e.Prim)
	}
	w := &vm.Well
	a := &Class{VM: vm, Name: name, Elem: e, Super: w.Object, Loader: e.Loader, First: 12, Shift: 2,
		Access: e.Access&(AccPublic|AccPrivate|AccProtected) | AccFinal | AccAbstract, VTable: w.Object.VTable}
	a.Interfaces = []*Class{w.Cloneable, w.Serializable}
	a.AllIfaces = a.Interfaces
	a.Supers = []*Class{w.Object, a}
	layout := &heap.Layout{Array: true, RefElems: e.Prim == 0}
	if e.Prim != 0 {
		if a.Shift = e.Shift; a.Shift == 3 {
			a.First = 16
		}
	}
	layout.First, layout.Shift = uint8(a.First), a.Shift
	vm.addClass(a)
	vm.Heap.SetLayout(a.Index, layout)
	kind := uint8(32)
	if e.Prim != 0 {
		kind = 16
	}
	*(*uint8)(vm.at(arraysAt + a.Index)) = kind | a.Shift
	if !vm.mirrorVTable(a) {
		return nil
	}
	a.state.Store(Initialised)
	if w.ClassIndex != 0 && !t.mirror(a, 0) {
		return nil
	}
	if !e.arrayOf.CompareAndSwap(nil, a) {
		return e.arrayOf.Load()
	}
	return e.Loader.record(name, a)
}

// DefineOptions are for Lookup.defineHiddenClass and the like.
type DefineOptions struct {
	Hidden bool
	Host   *Class // nest host of a hidden class that is a nest mate
	Data   Ref
	Domain Ref
	race   bool // another thread may do the same, then its class counts
}

// Define makes a class from the bytes of a file, which it keeps. An empty name accepts any.
func (t *Thread) Define(l *Loader, name string, data []byte, o DefineOptions) *Class {
	vm := t.VM
	f, err := classfile.Parse(data)
	if err != nil {
		var v *classfile.ErrVersion
		asked := name
		if asked == "" {
			asked = "<Unknown>"
		}
		if errors.As(err, &v) && v.Major < 45 {
			t.Throw("java/lang/UnsupportedClassVersionError", fmt.Sprintf("%s (class file version %d.%d) was compiled with an invalid major version", asked, v.Major, v.Minor))
			return nil
		}
		if errors.As(err, &v) {
			t.Throw("java/lang/UnsupportedClassVersionError", fmt.Sprintf("%s has been compiled by a more recent version of the Java Runtime (class file version %d.%d), this version of the Java Runtime only recognizes class file versions up to %d.0", v.Name, v.Major, v.Minor, classfile.MaxMajor))
			return nil
		}
		t.Throw("java/lang/ClassFormatError", strings.ReplaceAll(err.Error(), "\x00", strings.ReplaceAll(asked, "/", ".")))
		return nil
	}
	if name != "" && f.Name != name {
		t.Throw("java/lang/NoClassDefFoundError", name+" (wrong name: "+f.Name+")")
		return nil
	}
	if d := l.Loaded(f.Name); !o.Hidden && d != nil {
		if o.race {
			return d
		}
		t.duplicate(l, f.Name)
		return nil
	}
	f.Pool.Move(vm.Lasting.Room)
	c := &Class{VM: vm, Name: f.Name, Access: f.Access, Loader: l, File: f, Hidden: o.Hidden, Host: o.Host, Data: o.Data, pool: make([]atomic.Pointer[constants], f.Pool.Len()/16+1)}
	if o.Hidden {
		c.Name += fmt.Sprintf("+0x%x", vm.hidden.Add(1))
	}
	if f.Super != "" {
		for _, p := range t.defining {
			if p.l == l && p.name == f.Name {
				t.Throw("java/lang/ClassCircularityError", f.Name)
				return nil
			}
		}
		t.defining = append(t.defining, defining{l, f.Name})
		ok := t.supers(c)
		t.defining = t.defining[:len(t.defining)-1]
		if !ok {
			return nil
		}
	}
	c.Supers = []*Class{c}
	if c.Super != nil {
		c.Supers = append(slices.Clip(c.Super.Supers), c)
		c.AllIfaces = slices.Clip(c.Super.AllIfaces)
	}
	for _, i := range c.Interfaces {
		for _, j := range append(slices.Clip(i.AllIfaces), i) {
			if !slices.Contains(c.AllIfaces, j) {
				c.AllIfaces = append(c.AllIfaces, j)
			}
		}
	}
	trusted := l.Object == 0
	c.Fields = make([]*Field, len(f.Fields))
	fields := make([]Field, len(f.Fields))
	for i := range f.Fields {
		m := &f.Fields[i]
		if !trusted {
			m.Stable = false
		}
		fields[i] = Field{Class: c, Name: m.Name(), Desc: m.Desc(), Access: m.Access, Slot: i, Info: m}
		c.Fields[i] = &fields[i]
	}
	c.Methods = make([]*Method, len(f.Methods))
	methods := make([]Method, len(f.Methods))
	for i := range f.Methods {
		m := &f.Methods[i]
		if !trusted {
			m.CallerSensitive, m.Hidden, m.ForceInline, m.Stable = false, false, false, false
		}
		desc := m.Desc()
		n := classfile.ArgSlots(desc)
		if m.Access&AccStatic == 0 {
			n++
		}
		if n > 255 {
			t.Throw("java/lang/ClassFormatError", "Too many arguments in method signature in class file "+f.Name)
			return nil
		}
		k := &methods[i]
		k.Class, k.Name, k.Desc, k.Access, k.Slot, k.Info, k.Args, k.Ret, k.VIndex = c, m.Name(), desc, m.Access, int32(i), m, uint16(n), classfile.ReturnKind(desc), -1
		if stack, locals, ok := m.Limits(); ok {
			if k.Locals, k.Stack = locals, stack; k.Locals < k.Args {
				t.Throw("java/lang/ClassFormatError", fmt.Sprintf("Arguments can't fit into locals in class file %s", f.Name))
				return nil
			}
		}
		k.Intrinsic = intrinsic(k)
		c.Methods[i] = k
	}
	if len(*vm.classes.Load()) >= maxClasses {
		t.Throw("java/lang/OutOfMemoryError", "too many classes")
		return nil
	}
	vm.addClass(c)
	vm.addMethods(c.Methods...)
	if vm.Well.ClassIndex != 0 && !t.mirror(c, o.Domain) {
		return nil
	}
	if !o.Hidden {
		if d := l.record(f.Name, c); d != c {
			if o.race {
				return d
			}
			t.duplicate(l, f.Name)
			return nil
		}
	}
	return c
}

type defining struct {
	l    *Loader
	name string
}

func (t *Thread) duplicate(l *Loader, name string) {
	who, where := "'bootstrap'", ""
	if l.Object != 0 {
		who = loaderName(t.VM, l.Object)
	}
	if c := l.Loaded(name); c != nil {
		parent := "'bootstrap'"
		if l.Object != 0 {
			if f := t.VM.ClassOf(l.Object).FindField("parent", "Ljava/lang/ClassLoader;"); f != nil {
				if r := t.VM.Ref(l.Object, f.Offset); r != 0 {
					parent = loaderName(t.VM, r)
				}
			}
		}
		where = ". (" + c.External() + " is in " + c.home() + ", parent loader " + parent + ")"
	}
	t.Throw("java/lang/LinkageError", "loader "+who+" attempted duplicate class definition for "+strings.ReplaceAll(name, "/", ".")+where)
}

// supers loads the super class and the interfaces.
func (t *Thread) supers(c *Class) bool {
	f := c.File
	bad := func(d *Class, what string) bool {
		t.Throw("java/lang/IncompatibleClassChangeError", "class "+c.External()+" "+what+" "+d.External())
		return false
	}
	s := t.LoadClass(c.Loader, f.Super)
	if s == nil {
		return false
	}
	switch {
	case s.IsInterface():
		return bad(s, "has interface "+s.External()+" as super class:")
	case s.Access&AccFinal != 0:
		return bad(s, "cannot inherit from final class")
	case !c.canSee(s):
		t.Throw("java/lang/IllegalAccessError", "class "+c.External()+" cannot access its superclass "+s.External())
		return false
	}
	c.Super = s
	for _, n := range f.Interfaces {
		i := t.LoadClass(c.Loader, n)
		if i == nil {
			return false
		}
		if !i.IsInterface() {
			return bad(i, "can not implement")
		}
		if !c.canSee(i) {
			t.Throw("java/lang/IllegalAccessError", "class "+c.External()+" cannot access its superinterface "+i.External())
			return false
		}
		c.Interfaces = append(c.Interfaces, i)
	}
	return true
}

// External is the name as Java prints it: java.lang.String, or pkg.Name/0x1 for a hidden class.
func (c *Class) External() string {
	s := strings.ReplaceAll(c.Name, "/", ".")
	if c.Hidden {
		if i := strings.LastIndexByte(s, '+'); i >= 0 {
			s = s[:i] + "/" + s[i+1:]
		}
	}
	return s
}

// Package is java/lang for java/lang/String and "" without one. An array has that of its elements.
func (c *Class) Package() string {
	for c.Elem != nil {
		c = c.Elem
	}
	return c.Name[:max(0, strings.LastIndexByte(c.Name, '/'))]
}

// SamePackage compares run-time packages.
func (c *Class) SamePackage(d *Class) bool { return c.Loader == d.Loader && c.Package() == d.Package() }

// canSee reports whether c has access to the class d, 5.4.4 without modules, which the library checks where it matters.
func (c *Class) canSee(d *Class) bool {
	for d.Elem != nil {
		d = d.Elem
	}
	return d.Access&AccPublic != 0 || d == c || c.SamePackage(d)
}

// mirror makes the java.lang.Class.
func (t *Thread) mirror(c *Class, domain Ref) bool {
	w := &t.VM.Well
	vm := t.VM
	r := t.New(w.Class)
	if r == 0 {
		return false
	}
	vm.SetInt(r, w.ClassIndex, int32(c.Index))
	vm.SetRef(r, w.ClassLoaderField, c.Loader.Object)
	vm.SetRef(r, w.ClassData, c.Data)
	vm.SetRef(r, w.ClassDomain, domain)
	vm.SetShort(r, w.ClassModifiers, int16(c.Modifiers()))
	if c.Prim != 0 {
		vm.SetByte(r, w.ClassPrimitive, 1)
	}
	if c.Elem != nil {
		vm.SetRef(r, w.ClassComponent, c.Elem.Mirror)
	}
	vm.linking.Lock()
	vm.roots = append(vm.roots, r)
	e := c
	for e.Elem != nil {
		e = e.Elem
	}
	m := e.Loader.modules[e.Package()]
	if m == 0 {
		if m = e.Loader.Unnamed; m == 0 && e.Loader.Object != 0 { // the library has made one with the loader
			if f := w.ClassLoader.FindField("unnamedModule", "Ljava/lang/Module;"); f != nil {
				m = vm.Ref(e.Loader.Object, f.Offset)
				e.Loader.Unnamed = m
			}
		}
	}
	if e.Prim != 0 {
		m = vm.Boot.modules["java/lang"]
	}
	c.Mirror = r
	*vm.mirrorOf(c) = r
	vm.linking.Unlock()
	vm.SetRef(r, w.ClassModule, m)
	return true
}

// OfMirror returns the class behind a java.lang.Class.
func (vm *VM) OfMirror(r Ref) *Class { return vm.Class(uint32(vm.Int(r, vm.Well.ClassIndex))) }

// Modifiers are the flags that reflection shows: those of InnerClasses for a nested class.
func (c *Class) Modifiers() uint16 {
	if c.File != nil {
		for _, i := range c.File.InnerClasses() {
			if i.Class == c.File.Name {
				return i.Access &^ AccSuper
			}
		}
		return c.Access &^ AccSuper
	}
	if c.Elem != nil {
		return c.Elem.Modifiers()&(AccPublic|AccPrivate|AccProtected) | AccFinal | AccAbstract
	}
	return c.Access
}

// Link prepares a class: layout, static fields with constants, vtable. False when an exception is pending.
func (t *Thread) Link(c *Class) bool {
	vm := t.VM
	if c.state.Load() >= Linked {
		return true
	}
	if c.Super != nil && !t.Link(c.Super) {
		return false
	}
	for _, i := range c.Interfaces {
		if !t.Link(i) {
			return false
		}
	}
	c.initLock.Lock()
	defer c.initLock.Unlock()
	if c.state.Load() >= Linked {
		return true
	}
	if !t.layout(c) {
		return false
	}
	if !c.IsInterface() && !t.vtable(c) {
		return false
	}
	if !vm.mirrorVTable(c) {
		t.Throw("java/lang/OutOfMemoryError", "no room for a class")
		return false
	}
	c.state.Store(Linked)
	return true
}

func typeSize(desc string) uint32 {
	switch desc[0] {
	case 'Z', 'B':
		return 1
	case 'C', 'S':
		return 2
	case 'J', 'D':
		return 8
	}
	return 4
}

func isRef(desc string) bool { return desc[0] == 'L' || desc[0] == '[' }

func (t *Thread) layout(c *Class) bool {
	vm, w := t.VM, &t.VM.Well
	pos, l := uint32(8), &heap.Layout{}
	if c.Super != nil {
		s := vm.Heap.Layout(c.Super.Index)
		pos, l.Kind = c.Super.Size, s.Kind
		l.Refs = slices.Clip(s.Refs)
	}
	switch c.Name {
	case "java/lang/ref/SoftReference":
		l.Kind = heap.Soft
	case "java/lang/ref/WeakReference":
		l.Kind = heap.Weak
	case "java/lang/ref/FinalReference":
		l.Kind = heap.Final
	case "java/lang/ref/PhantomReference":
		l.Kind = heap.Phantom
	}
	var bySize [4][]*Field // 8, 4, 2, 1 bytes
	statics := uint32(0)
	for pass := uint32(8); pass > 0; pass /= 2 { // large static fields first, so that nothing has to be skipped
		for _, f := range c.Fields {
			if typeSize(f.Desc) != pass {
				continue
			}
			if f.Static() {
				f.Offset = statics
				statics += pass
				continue
			}
			i := 3 - bits.TrailingZeros32(pass)
			bySize[i] = append(bySize[i], f)
		}
	}
	put := func(i int) {
		f := bySize[i][0]
		bySize[i] = bySize[i][1:]
		f.Offset = pos
		if isRef(f.Desc) && !(f.Name == "referent" && c.Name == "java/lang/ref/Reference") { // the collector treats that one apart
			l.Refs = append(l.Refs, pos)
		}
		pos += 8 >> i
	}
	for i := range bySize {
		size := uint32(8 >> i)
		for len(bySize[i]) > 0 {
			for end := (pos + size - 1) &^ (size - 1); pos < end; { // fill the hole with smaller ones
				filled := false
				for j := i + 1; j < 4 && !filled; j++ {
					if s := uint32(8 >> j); len(bySize[j]) > 0 && pos%s == 0 && pos+s <= end {
						put(j)
						filled = true
					}
				}
				if !filled {
					pos++
				}
			}
			put(i)
		}
	}
	// What the VM keeps in objects of the library: the index of a class, the ID of a method.
	if to := map[string]*uint32{"java/lang/Class": &w.ClassIndex, "java/lang/invoke/MemberName": &w.MemberTarget, "java/lang/invoke/ResolvedMethodName": &w.ResolvedTarget}[c.Name]; to != nil && c.Loader.Object == 0 {
		pos = (pos + 3) &^ 3
		*to = pos
		pos += 4
		if to == &w.MemberTarget {
			w.MemberVIndex = pos
			pos += 4
		}
	}
	c.Size, c.Refs, l.Size = pos, l.Refs, pos
	vm.Heap.SetLayout(c.Index, l)
	if statics == 0 {
		return true
	}
	if c.Statics = vm.staticRoom(statics); c.Statics == 0 {
		t.Throw("java/lang/OutOfMemoryError", "no room for static fields")
		return false
	}
	for _, f := range c.Fields {
		if !f.Static() {
			continue
		}
		a := c.Statics + f.Offset
		if isRef(f.Desc) {
			vm.linking.Lock()
			vm.staticRefs = append(vm.staticRefs, a)
			vm.linking.Unlock()
		}
		if f.Info.Constant == 0 {
			continue
		}
		switch v := c.File.Pool.At(uint16(f.Info.Constant)).Bits; f.Desc[0] {
		case 'Z', 'B':
			*(*uint8)(vm.at(a)) = uint8(v)
		case 'C', 'S':
			*(*uint16)(vm.at(a)) = uint16(v)
		case 'I', 'F':
			*(*uint32)(vm.at(a)) = uint32(v)
		case 'J', 'D':
			*(*uint64)(vm.at(a)) = v
		}
	}
	return true
}

// staticRoom takes n bytes of zeros for static fields, 0 when there is no room.
func (vm *VM) staticRoom(n uint32) uint32 {
	vm.linking.Lock()
	defer vm.linking.Unlock()
	a := (vm.statics + 7) &^ 7
	if n > stacksAt-a {
		return 0
	}
	for vm.staticsReady < a+n {
		if vm.staticsReady == 0 {
			vm.staticsReady = staticsAt
		}
		if vm.Space.Commit(vm.staticsReady, unit*4) != nil {
			return 0
		}
		vm.staticsReady += unit * 4
	}
	vm.statics = a + n
	return a
}

// vtable puts the virtual methods of a class into the table of its super class, 5.4.5, and adds what interfaces declare, 5.4.3.3.
func (t *Thread) vtable(c *Class) bool {
	var v []*Method
	inherited := 0
	if c.Super != nil {
		v = slices.Clone(c.Super.VTable)
		inherited = len(v)
	}
	for _, m := range c.Methods {
		if m.Static() || m.Access&AccPrivate != 0 || m.Name[0] == '<' {
			continue
		}
		for i, s := range v[:inherited] {
			if len(s.Name) != len(m.Name) || s.Name != m.Name || s.Desc != m.Desc {
				continue
			}
			if s.Access&(AccPublic|AccProtected) == 0 && !s.Class.SamePackage(c) {
				continue
			}
			if s.Access&AccFinal != 0 && !s.Class.IsInterface() {
				t.Throw("java/lang/IncompatibleClassChangeError", "class "+c.External()+" overrides final method "+s.Class.External()+"."+s.Name+s.Desc)
				return false
			}
			v[i] = m
			m.VIndex = int32(i)
		}
		if m.VIndex < 0 {
			m.VIndex = int32(len(v))
			v = append(v, m)
		}
	}
	// Interfaces that the super class has already were looked at there, but a new one may have a more specific default method.
	fresh := c.AllIfaces
	if c.Super != nil {
		fresh = fresh[len(c.Super.AllIfaces):]
	}
	for _, i := range fresh {
		for _, m := range i.Methods {
			if m.Static() || m.Access&AccPrivate != 0 || m.Name[0] == '<' {
				continue
			}
			at := -1
			for k, s := range v {
				if len(s.Name) == len(m.Name) && s.Name == m.Name && s.Desc == m.Desc && (s.Access&AccPublic != 0 || s.Class.IsInterface()) {
					at = k
					break
				}
			}
			if at >= 0 && !v[at].Class.IsInterface() && !v[at].Conflict {
				continue
			}
			best := c.specific(m.Name, m.Desc)
			if at < 0 {
				v = append(v, best)
			} else {
				v[at] = best
			}
		}
	}
	c.VTable = v
	return true
}

// specific finds the maximally specific method of the interfaces of c. Several with code make one that throws when it is called.
func (c *Class) specific(name, desc string) *Method {
	var found []*Method
	for _, i := range c.AllIfaces {
		if m := i.Declared(name, desc); m != nil && !m.Static() && m.Access&AccPrivate == 0 {
			found = append(found, m)
		}
	}
	most := slices.DeleteFunc(slices.Clone(found), func(m *Method) bool {
		return slices.ContainsFunc(found, func(o *Method) bool { return o != m && o.Class.Is(m.Class) })
	})
	var code []*Method
	for _, m := range most {
		if !m.Abstract() {
			code = append(code, m)
		}
	}
	switch {
	case len(code) == 1:
		return code[0]
	case len(code) > 1:
		m := code[0]
		k := &Method{Class: c, Name: name, Desc: desc, Access: AccPublic | AccAbstract, Info: m.Info, Args: m.Args, Ret: m.Ret, VIndex: -1, Conflict: true}
		c.VM.addMethods(k)
		return k
	}
	if len(most) == 0 {
		return nil
	}
	return most[0]
}
