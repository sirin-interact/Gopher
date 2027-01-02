package vm

import (
	"fmt"

	"github.com/sirin-interact/gopher/roma/heap"
	"github.com/sirin-interact/gopher/roma/jimage"
	"github.com/sirin-interact/gopher/roma/mem"
)

// The parts of the space, see ARCHITECTURE.md.
const (
	unit = 64 << 10

	blocksAt  = unit
	staticsAt = blocksAt + 16<<20
	stacksAt  = staticsAt + 64<<20
	nativeAt  = stacksAt + 768<<20
	heapAt    = nativeAt + 512<<20
	heapEnd   = 1<<32 - unit

	maxClasses = (staticsAt - blocksAt) / 256

	mainStack   = 16 << 20
	threadStack = 1 << 20
)

// New makes a VM with the classes that everything else needs. No Java code has run when it returns.
func New(o Options) (*VM, error) {
	image, err := jimage.Open(o.Modules)
	if err != nil {
		return nil, err
	}
	space, err := mem.Reserve()
	if err != nil {
		image.Close()
		return nil, fmt.Errorf("reserve the space of the VM: %w", err)
	}
	vm := &VM{Base: space.Base(), Space: space, Options: o, Image: image, natives: map[string]Native{}}
	vm.ending.signal = make(chan struct{})
	if o.Handover != nil {
		o.Handover.vm = vm
	}
	if err := vm.boot(); err != nil {
		vm.Close()
		return nil, err
	}
	return vm, nil
}

// Close gives the memory back. Nothing of the VM may run any more.
func (vm *VM) Close() error {
	vm.jit.end()
	vm.collecting.end()
	vm.Image.Close()
	vm.Heap.Close()
	vm.Lasting.Close()
	return vm.Space.Close()
}

// Main is the thread that New has made.
func (vm *VM) Main() *Thread { return vm.main }

func (vm *VM) boot() error {
	size := vm.Options.MaxHeap
	if size <= 0 {
		size = 1 << 30
	}
	size = min((size+unit-1)&^(unit-1), heapEnd-heapAt)
	vm.Heap = heap.New(vm.Space, heap.Options{From: heapAt, To: heapAt + uint32(size), Flag: markingAt})
	vm.statics = staticsAt
	if err := vm.Space.Commit(0, unit); err != nil { // code may look for the class of null, which is 0
		return err
	}
	if err := vm.Space.Commit(blocksAt, 2<<20); err != nil {
		return err
	}
	vm.slotsReady = blocksAt + 2<<20
	vm.classes.Store(&[]*Class{nil})
	vm.methods.Store(&[]*Method{nil})
	vm.sites.Store(&[]Site{})
	vm.Boot = &Loader{VM: vm, classes: map[string]*Class{}}
	var err error
	if vm.main, err = vm.NewThread(mainStack); err != nil {
		return err
	}
	t := vm.main
	t.Enter()

	w := &vm.Well
	// Classes of the library can only have mirrors when java/lang/Class is linked, and primitive ones come before because fields of their
	// arrays need them.
	for _, p := range []struct {
		letter byte
		name   string
		shift  uint8
	}{{'Z', "boolean", 0}, {'B', "byte", 0}, {'C', "char", 1}, {'S', "short", 1}, {'I', "int", 2}, {'F', "float", 2}, {'J', "long", 3}, {'D', "double", 3}, {'V', "void", 0}} {
		c := &Class{VM: vm, Name: p.name, Prim: p.letter, Shift: p.shift, Access: AccPublic | AccFinal | AccAbstract, Loader: vm.Boot}
		c.Supers = []*Class{c}
		vm.addClass(c)
		c.state.Store(Initialised)
		w.Prims[p.letter] = c
	}
	for _, l := range []struct {
		name string
		to   **Class
	}{
		{"java/lang/Object", &w.Object}, {"java/lang/Class", &w.Class}, {"java/lang/String", &w.String},
		{"java/lang/Cloneable", &w.Cloneable}, {"java/io/Serializable", &w.Serializable},
		{"java/lang/Thread", &w.Thread}, {"java/lang/Thread$FieldHolder", &w.FieldHolder}, {"java/lang/ThreadGroup", &w.ThreadGroup},
		{"java/lang/Throwable", &w.Throwable}, {"java/lang/StackTraceElement", &w.StackTraceElement},
		{"java/lang/ref/Reference", &w.Reference}, {"java/lang/ref/SoftReference", nil}, {"java/lang/ref/WeakReference", nil},
		{"java/lang/ref/FinalReference", nil}, {"java/lang/ref/PhantomReference", nil},
		{"java/lang/ClassLoader", &w.ClassLoader}, {"java/lang/Module", &w.Module}, {"java/lang/invoke/MethodHandle", &w.MethodHandle}, {"java/lang/invoke/VarHandle", &w.VarHandle},
		{"java/lang/invoke/MethodType", &w.MethodType}, {"java/lang/invoke/MemberName", &w.MemberName},
		{"java/lang/invoke/ResolvedMethodName", &w.ResolvedMethodName}, {"java/lang/invoke/LambdaForm", &w.LambdaForm},
	} {
		c := t.LoadClass(vm.Boot, l.name)
		if c == nil || !t.Link(c) {
			return fmt.Errorf("the class library has no usable %s", l.name)
		}
		if l.to != nil {
			*l.to = c
		}
		if c == w.Class { // from now on classes get a mirror when they are made
			for _, f := range []struct {
				name string
				to   *uint32
			}{{"classLoader", &w.ClassLoaderField}, {"componentType", &w.ClassComponent}, {"module", &w.ClassModule}, {"classData", &w.ClassData},
				{"modifiers", &w.ClassModifiers}, {"primitive", &w.ClassPrimitive}, {"protectionDomain", &w.ClassDomain}} {
				if *f.to = c.offset(f.name); *f.to == 0 {
					return fmt.Errorf("java/lang/Class has no field %s", f.name)
				}
			}
			for _, k := range (*vm.classes.Load())[1:] {
				if !t.mirror(k, 0) {
					return fmt.Errorf("no memory for the first classes")
				}
			}
		}
	}
	for _, f := range []struct {
		c    *Class
		name string
		to   *uint32
	}{
		{w.String, "value", &w.StringValue}, {w.String, "coder", &w.StringCoder}, {w.String, "hash", &w.StringHash},
		{w.Throwable, "backtrace", &w.ThrowableBacktrace}, {w.Throwable, "detailMessage", &w.ThrowableMessage}, {w.Throwable, "depth", &w.ThrowableDepth},
		{w.Throwable, "stackTrace", &w.ThrowableTrace}, {w.Throwable, "cause", &w.ThrowableCause},
		{w.Thread, "holder", &w.ThreadHolder}, {w.Thread, "eetop", &w.ThreadEetop}, {w.Thread, "interrupted", &w.ThreadInterrupted},
		{w.FieldHolder, "threadStatus", &w.HolderStatus}, {w.FieldHolder, "priority", &w.HolderPriority}, {w.FieldHolder, "daemon", &w.HolderDaemon},
		{w.FieldHolder, "group", &w.HolderGroup}, {w.FieldHolder, "stackSize", &w.HolderStackSize},
		{w.Reference, "referent", &w.ReferenceReferent}, {w.Reference, "queue", &w.ReferenceQueue}, {w.Reference, "next", &w.ReferenceNext},
		{w.Reference, "discovered", &w.ReferenceDiscovered},
		{w.MemberName, "clazz", &w.MemberClass}, {w.MemberName, "name", &w.MemberNameField}, {w.MemberName, "type", &w.MemberType},
		{w.MemberName, "flags", &w.MemberFlags}, {w.MemberName, "method", &w.MemberMethod},
		{w.ResolvedMethodName, "vmholder", &w.ResolvedHolder},
		{w.MethodHandle, "form", &w.HandleForm}, {w.MethodHandle, "type", &w.HandleType}, {w.LambdaForm, "vmentry", &w.FormEntry},
		{w.MethodType, "rtype", &w.TypeReturn}, {w.MethodType, "ptypes", &w.TypeParams},
	} {
		if *f.to = f.c.offset(f.name); *f.to == 0 {
			return fmt.Errorf("%s has no field %s", f.c.Name, f.name)
		}
	}
	vm.Heap.Referent = w.ReferenceReferent
	for _, l := range "ZBCSIFJD" {
		if w.Arrays[l] = vm.ArrayOf(w.Prims[l]); w.Arrays[l] == nil {
			return fmt.Errorf("no memory for the first classes")
		}
	}
	vm.collecting.start(vm)
	if !vm.Options.Interpret {
		return vm.jit.start(vm)
	}
	return nil
}

// offset of an instance field that is declared in c, 0 when there is none.
func (c *Class) offset(name string) uint32 {
	for _, f := range c.Fields {
		if f.Name == name && !f.Static() {
			return f.Offset
		}
	}
	return 0
}

// addClass gives the class its index.
func (vm *VM) addClass(c *Class) {
	vm.linking.Lock()
	defer vm.linking.Unlock()
	l := append(*vm.classes.Load(), c)
	c.Index = uint32(len(l) - 1)
	vm.classes.Store(&l)
}

// addMethods gives the methods their IDs.
func (vm *VM) addMethods(m ...*Method) {
	vm.linking.Lock()
	defer vm.linking.Unlock()
	l := *vm.methods.Load()
	for i, m := range m {
		m.ID = uint32(len(l) + i)
	}
	l = append(l, m...)
	for end := slotsAt + uint32(len(l))*4; vm.slotsReady < end; vm.slotsReady += unit * 4 {
		if end > staticsAt || vm.Space.Commit(vm.slotsReady, unit*4) != nil {
			panic("roma: too many methods")
		}
	}
	vm.methods.Store(&l)
}
