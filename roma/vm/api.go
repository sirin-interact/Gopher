package vm

import (
	"sync/atomic"
	"time"
	"unsafe"

	op "github.com/sirin-interact/gopher/roma/opcode"
)

// This file has what native methods need beyond the helpers of access.go.

// Frames calls f for each frame of the thread, the last call first, until it returns false. pc is for Method.Line.
func (t *Thread) Frames(f func(m *Method, pc int32) bool) {
	for i := len(t.frames) - 1; i >= 0; i-- {
		k := &t.frames[i]
		if k.M == nil {
			if !t.VM.each(k.Locals, k.SP, f) {
				return
			}
		} else if !f(k.M, k.PC) {
			return
		}
	}
}

// Caller returns the class of the nth Java method below the native one that runs, where 0 is who called it.
func (t *Thread) Caller(n int) *Class {
	var c *Class
	t.Frames(func(m *Method, _ int32) bool {
		n--
		c = m.Class
		return n >= -1
	})
	if n >= -1 {
		return nil
	}
	return c
}

// Class of a mirror, or nil with a NullPointerException for null.
func (t *Thread) Class(mirror Ref) *Class {
	if mirror == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return nil
	}
	return t.VM.OfMirror(mirror)
}

// Pointer is the address of something in the space, or of foreign memory when a is beyond 4 GiB. It may be wrong, as in every use of
// Unsafe.
func (vm *VM) Pointer(a int64) unsafe.Pointer {
	if uint64(a) < 1<<32 {
		return vm.at(uint32(a))
	}
	p := uintptr(a)
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// Address is what Unsafe means by an object and an offset. Without an object, the offset is the address.
func (vm *VM) Address(o Ref, off int64) unsafe.Pointer {
	if o == 0 {
		return vm.Pointer(off)
	}
	return vm.at(uint32(int64(o) + off))
}

// StoreRef writes a reference to an address in the space, in the order of sequential consistency.
func (vm *VM) StoreRef(p unsafe.Pointer, v Ref) {
	vm.setRefAt(uint32(uintptr(p)-uintptr(vm.Base)), v)
}

// SwapRef is compareAndSet for references.
func (vm *VM) SwapRef(p unsafe.Pointer, old, v Ref) bool {
	if vm.Heap.Marking() {
		vm.Heap.Pre(old)
	}
	return atomic.CompareAndSwapUint32((*uint32)(p), uint32(old), uint32(v))
}

// Hold keeps what was read from a field alive until the native method returns, when Java code could drop the field meanwhile.
func (t *Thread) Hold(r Ref) { t.held = append(t.held, r) }

// Bits of a result.
func Int(v int32) uint64  { return uint64(uint32(v)) }
func Long(v int64) uint64 { return uint64(v) }
func Bool(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}

// CopyNew copies a part of an object into one of the same kind that nobody else knows yet.
func (vm *VM) CopyNew(to, from Ref, off, n uint32) {
	copy(unsafe.Slice((*byte)(vm.at(uint32(to)+off)), n), unsafe.Slice((*byte)(vm.at(uint32(from)+off)), n))
}

// CopyBytes copies between arrays of numbers, which may be the same one.
func (vm *VM) CopyBytes(to Ref, j uint32, from Ref, i, n uint32) {
	copy(unsafe.Slice((*byte)(vm.at(uint32(to)+j)), n), unsafe.Slice((*byte)(vm.at(uint32(from)+i)), n))
}

// CopyRefs copies elements between arrays of references, which may be the same one. Nobody sees half of a reference.
func (vm *VM) CopyRefs(to Ref, j int, from Ref, i, n int) {
	d := unsafe.Slice((*uint32)(vm.at(uint32(to)+12+uint32(j)*4)), n)
	s := unsafe.Slice((*uint32)(vm.at(uint32(from)+12+uint32(i)*4)), n)
	if vm.Heap.Marking() {
		for k := range d {
			vm.Heap.Pre(Ref(atomic.LoadUint32(&d[k])))
		}
	}
	copy(d, s) // moves whole words, as both are aligned to 4 bytes
}

// Values of threadStatus in the library: bits that say what a thread does.
const (
	StatusRunnable   = 5
	StatusTerminated = 2
	statusBlocked    = 1025
	statusWaiting    = 401
	statusTimedWait  = 417
	statusParked     = 657
	statusTimedPark  = 673
	statusSleeping   = 225
)

// status tells the library what the thread does.
func (t *Thread) status(s int32) {
	if t.Object != 0 {
		if h := t.VM.Ref(t.Object, t.VM.Well.ThreadHolder); h != 0 {
			t.VM.SetInt(h, t.VM.Well.HolderStatus, s)
		}
	}
}

// WithThread calls f with the thread behind a java.lang.Thread, when it lives.
func (vm *VM) WithThread(o Ref, f func(*Thread)) {
	vm.threads.Lock()
	defer vm.threads.Unlock()
	n := vm.Long(o, vm.Well.ThreadEetop)
	if n > 0 && n < int64(len(vm.threads.all)) {
		if t := vm.threads.all[n]; t != nil && t.Object == o {
			f(t)
		}
	}
}

// Started counts a thread for WaitForThreads.
func (vm *VM) Started(t *Thread) {
	if !t.Daemon {
		vm.alive.Add(1)
	}
}

// Ended takes a thread out of the VM.
func (vm *VM) Ended(t *Thread) {
	daemon := t.Daemon
	t.End()
	if !daemon {
		vm.alive.Done()
	}
}

// WaitForThreads returns when all threads that are no daemons have ended. The main thread calls it.
func (vm *VM) WaitForThreads() { vm.main.Block(vm.alive.Wait) }

// ClearInterrupt forgets a call of Interrupt.
func (t *Thread) ClearInterrupt() {
	select {
	case <-t.interrupt:
	default:
	}
}

// ThreadIDs is the address of the counter from which the library takes the numbers of threads.
func (vm *VM) ThreadIDs() uint32 {
	if vm.threadIDs == 0 { // the library asks once, from its first thread
		vm.threadIDs = vm.staticRoom(8)
		*vm.slot(vm.threadIDs) = 4 // the main thread has 3
	}
	return vm.threadIDs
}

// Locals calls f for each frame in Java with a function that reads a local, which has to be a reference.
// For compiled code these are the references that it has written into its frame, which may be old ones.
func (t *Thread) Locals(f func(m *Method, local func(i int) Ref) bool) {
	for i := len(t.frames) - 1; i >= 0; i-- {
		k := &t.frames[i]
		if k.M == nil {
			if !t.VM.eachFrame(k.Locals, k.SP, func(a uint32) bool {
				m := t.VM.Method(*(*uint32)(t.VM.at(a)))
				return f(m, func(n int) Ref { return *(*Ref)(t.VM.at(a + frameRefs + uint32(n)*4)) })
			}) {
				return
			}
		} else if k.Code != nil && !f(k.M, func(n int) Ref { return Ref(*t.VM.slot(k.Locals + uint32(n)*8)) }) {
			return
		}
	}
}

// IsHidden reports whether stack traces leave a method out.
func (m *Method) IsHidden() bool {
	return m.Info != nil && m.Info.Hidden || m.Class.Hidden && m.Class.Loader.Object == 0 && m.Class.Package() == "java/lang/invoke"
}

// Between reports whether a method is no caller for Reflection.getCallerClass: frames of reflection and of method handles are left out.
func (m *Method) Between() bool {
	return m.IsHidden() || m.Class.Name == "java/lang/reflect/Method" && m.Name == "invoke" || m.Class.Package() == "jdk/internal/reflect" && m.Class.Loader.Object == 0
}

// NoTrace is the empty array with which a Throwable says that its trace is not ready.
func (vm *VM) NoTrace(t *Thread) Ref {
	f := vm.Well.Throwable.FindField("UNASSIGNED_STACK", "[Ljava/lang/StackTraceElement;")
	if f == nil {
		return 0
	}
	return vm.Ref(Ref(f.Class.Statics), f.Offset)
}

// ModuleVersion is the version of the module of a class, or "".
func (vm *VM) ModuleVersion(c *Class) string {
	m := vm.Ref(c.Mirror, vm.Well.ClassModule)
	if m == 0 {
		return ""
	}
	d := vm.Well.Module.FindField("descriptor", "Ljava/lang/module/ModuleDescriptor;")
	if d == nil {
		return ""
	}
	r := vm.Ref(m, d.Offset)
	if r == 0 {
		return ""
	}
	f := vm.ClassOf(r).FindField("rawVersionString", "Ljava/lang/String;")
	if f == nil || vm.Ref(r, f.Offset) == 0 {
		return ""
	}
	return vm.Text(vm.Ref(r, f.Offset))
}

// BeginWalk keeps the state of a stack walk until EndWalk, and returns the number under which Walk finds it.
func (t *Thread) BeginWalk(w any) int {
	t.walks = append(t.walks, w)
	return len(t.walks)
}

// EndWalk forgets the last walk.
func (t *Thread) EndWalk() { t.walks = t.walks[:len(t.walks)-1] }

// Walk returns a walk that has not ended, or nil.
func (t *Thread) Walk(n int) any {
	if n < 1 || n > len(t.walks) {
		return nil
	}
	return t.walks[n-1]
}

// Bytecode is the pc in the class file for a word of the code.
func (m *Method) Bytecode(word int32) int32 {
	if m.Info == nil {
		return 0
	}
	code, pc := m.Info.Bytecode(), 0
	for ; word > 0; word-- {
		in, err := op.Decode(code, pc)
		if err != nil {
			return 0
		}
		pc += int(in.Len)
	}
	return int32(pc)
}

// WordAt is the inverse of Bytecode.
func (m *Method) WordAt(pc int32) int32 {
	if m.Info == nil {
		return 0
	}
	code, word := m.Info.Bytecode(), int32(0)
	for at := int32(0); at < pc; word++ {
		in, err := op.Decode(code, int(at))
		if err != nil {
			return 0
		}
		at += in.Len
	}
	return word
}

// MemberFlags are the flags of a method in a MemberName without the kind of reference.
func (m *Method) MemberFlags() int32 {
	f := int32(m.Access) | 1<<16
	if m.Name == "<init>" {
		f = int32(m.Access) | 1<<17
	}
	if m.Info != nil && m.Info.CallerSensitive {
		f |= 1 << 20
	}
	if m.IsHidden() {
		f |= 1 << 22
	}
	return f
}

// Polymorphic returns the form of a signature polymorphic method for a descriptor, and other methods as they are.
func (t *Thread) Polymorphic(m *Method, desc string) *Method {
	if m.Intrinsic == 0 || m.Desc == desc {
		return m
	}
	return t.polymorphic(m, desc)
}

// StaticOffset is what has to be added to the address of the mirror to get to a static field.
func (vm *VM) StaticOffset(f *Field) int64 {
	return int64(f.Class.Statics+f.Offset) - int64(f.Class.Mirror)
}

// Descriptor of a class: I, [I or Ljava/lang/String;. A hidden class has none that could be resolved.
func (c *Class) Descriptor() string {
	switch {
	case c.Prim != 0:
		return string(c.Prim)
	case c.Elem != nil:
		return c.Name
	}
	return "L" + c.Name + ";"
}

// SetObject names the java.lang.Thread of a thread.
func (t *Thread) SetObject(r Ref) {
	t.Object = r
	*(*Ref)(t.VM.at(t.tp + tpObject)) = r
}

func (vm *VM) mirrorOf(c *Class) *Ref { return (*Ref)(vm.at(mirrorsAt + c.Index*4)) }

// Slot is the address of an argument.
func (a Args) Slot(i int) unsafe.Pointer { return a.at(i) }

var fence atomic.Uint32

// Fence keeps the order of everything before and behind it.
func (t *Thread) Fence() { atomic.AddUint32(&t.fence, 1) }

// The processor has atomic access to small fields, but Go offers it only for whole words. A fence of the whole machine gives the order.

func LoadSmall8(p unsafe.Pointer) uint8   { v := *(*uint8)(p); fence.Load(); return v }
func LoadSmall16(p unsafe.Pointer) uint16 { v := *(*uint16)(p); fence.Load(); return v }
func StoreSmall8(p unsafe.Pointer, v uint8) {
	*(*uint8)(p) = v
	fence.Or(0)
}
func StoreSmall16(p unsafe.Pointer, v uint16) {
	*(*uint16)(p) = v
	fence.Or(0)
}

// DefineModule says that packages of a loader belong to a java.lang.Module. Classes that are there already learn it, too.
func (l *Loader) DefineModule(m Ref, packages []string) {
	vm := l.VM
	vm.linking.Lock()
	if l.modules == nil {
		l.modules = map[string]Ref{}
	}
	in := make(map[string]bool, len(packages))
	for _, p := range packages {
		l.modules[p] = m
		in[p] = true
	}
	vm.roots = append(vm.roots, m)
	var late []*Class
	for _, c := range *vm.classes.Load() {
		if c == nil || c.Mirror == 0 || c.Loader != l {
			continue
		}
		if e := c.root(); e.Prim != 0 && in["java/lang"] && l.Object == 0 || in[e.Package()] && e.Prim == 0 {
			late = append(late, c)
		}
	}
	vm.linking.Unlock()
	for _, c := range late {
		vm.SetRef(c.Mirror, vm.Well.ClassModule, m)
	}
}

// root is the element type of an array of any depth, and the class itself for others.
func (c *Class) root() *Class {
	for c.Elem != nil {
		c = c.Elem
	}
	return c
}

// SetUnnamed names the module of the classes that belong to no other.
func (l *Loader) SetUnnamed(m Ref) {
	l.VM.linking.Lock()
	defer l.VM.linking.Unlock()
	l.Unnamed = m
	l.VM.roots = append(l.VM.roots, m)
}

// HasPackage reports whether a module of the loader has a package.
func (l *Loader) HasPackage(p string) bool {
	l.VM.linking.Lock()
	defer l.VM.linking.Unlock()
	return l.modules[p] != 0
}

// Packages of the modules of a loader.
func (l *Loader) Packages() (p []string) {
	l.VM.linking.Lock()
	defer l.VM.linking.Unlock()
	for n := range l.modules {
		p = append(p, n)
	}
	return p
}

// Select returns the method that runs when m is called on an object of class c. Nil when an exception is pending.
func (t *Thread) Select(c *Class, m *Method) *Method {
	switch {
	case m.Static() || m.Access&AccPrivate != 0 || m.Name == "<init>":
		return m
	case m.Class.IsInterface():
		if s := c.Interface(m.ID); s != nil {
			return s
		}
		return t.SelectInterface(c, m)
	case m.VIndex >= 0:
		return c.VTable[m.VIndex]
	}
	return m
}

// ClassCount is the number of classes that were loaded.
func (vm *VM) ClassCount() int { return len(*vm.classes.Load()) - 1 }

// AllClasses has all classes with a mirror.
func (vm *VM) AllClasses() []*Class {
	var l []*Class
	for _, c := range (*vm.classes.Load())[1:] {
		if c.Mirror != 0 {
			l = append(l, c)
		}
	}
	return l
}

// Classes that the loader has defined or was asked for first.
func (l *Loader) Classes() (c []*Class) {
	l.VM.linking.Lock()
	defer l.VM.linking.Unlock()
	for _, k := range l.classes {
		c = append(c, k)
	}
	return c
}

// KeepForever makes roots of objects.
func (vm *VM) KeepForever(l ...Ref) {
	vm.linking.Lock()
	defer vm.linking.Unlock()
	vm.roots = append(vm.roots, l...)
}

// Pauses is how long the collector has stopped the program so far.
func (vm *VM) Pauses() time.Duration {
	vm.collecting.mu.Lock()
	defer vm.collecting.mu.Unlock()
	return vm.collecting.Total
}

// Area is a part of the address space of the process.
type Area struct {
	Name     string
	From, To uintptr
}

// Areas are the parts of the space of the VM.
func (vm *VM) Areas() []Area {
	at := func(a uint64) uintptr { return uintptr(vm.Base) + uintptr(a) }
	return []Area{{"tables", at(0), at(staticsAt)}, {"statics", at(staticsAt), at(stacksAt)}, {"stacks", at(stacksAt), at(nativeAt)},
		{"malloc", at(nativeAt), at(heapAt)}, {"heap", at(heapAt), at(1 << 32)}}
}
