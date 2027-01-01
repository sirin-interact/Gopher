package vm

// What is still to be written. Each part takes its functions out of this file and puts them where the comment says.

// link.go: loading and linking, chapter 5 of the specification.

// Loader is a class loader. The boot loader has Object 0.
type Loader struct {
	VM      *VM
	Object  Ref
	classes map[string]*Class // by name, those that it has defined or for which it was asked first
}

// LoadClass returns the class with an internal name or a descriptor of an array, as seen by the loader l, without initialising it. Nil
// when an exception is pending (NoClassDefFoundError or ClassNotFoundException as the library throws them).
func (t *Thread) LoadClass(l *Loader, name string) *Class { panic("not written") }

// Define makes a class from the bytes of a file.
func (t *Thread) Define(l *Loader, name string, data []byte, o DefineOptions) *Class {
	panic("not written")
}

// DefineOptions are for Lookup.defineHiddenClass and the like.
type DefineOptions struct {
	Hidden, Strong bool
	Host           *Class
	Data           Ref
	Domain         Ref
	Suffix         string
}

// Link prepares a class: layout, vtable, static fields with constants. False when an exception is pending.
func (t *Thread) Link(c *Class) bool { panic("not written") }

// Init initialises a class and its super classes, section 5.5. False when an exception is pending.
func (t *Thread) Init(c *Class) bool { panic("not written") }

// ArrayOf returns the class of arrays with elements of class c.
func (vm *VM) ArrayOf(c *Class) *Class { panic("not written") }

// resolve.go: the constant pool. All return nil or false when an exception is pending.

func (t *Thread) ResolveClass(c *Class, i uint16) *Class { panic("not written") }

func (t *Thread) ResolveField(c *Class, i uint16, static bool) *Field { panic("not written") }

func (t *Thread) ResolveMethod(c *Class, i uint16) *Method { panic("not written") }

// SelectInterface finds the method that runs for the interface method m on an object of class c, and remembers it in the itab.
func (t *Thread) SelectInterface(c *Class, m *Method) *Method { panic("not written") }

// FindMethod looks in the class and above it, also in interfaces.
func (c *Class) FindMethod(name, desc string) *Method { panic("not written") }

// FindField looks in the class, its interfaces and above it.
func (c *Class) FindField(name, desc string) *Field { panic("not written") }

// translate.go

// prepare makes the words of a method from its bytecode. Nil when an exception is pending.
func (t *Thread) prepare(m *Method) *Code { panic("not written") }

// slow.go

// slow runs or resolves the instruction w at f.PC; operands end at f.SP. It may replace the word and take one from f.PC, so that it runs
// again as a quick form. False when an exception is pending.
func (t *Thread) slow(f *Frame, w uint64) bool { panic("not written") }

// native.go

// bind finds the function of a native method, or throws UnsatisfiedLinkError. An abstract method throws AbstractMethodError.
func (t *Thread) bind(m *Method) *Native { panic("not written") }

// objects.go

// New allocates an instance. The class is initialised. 0 with an OutOfMemoryError when there is no room.
func (t *Thread) New(c *Class) Ref { panic("not written") }

// NewArray allocates an array of class c (an array class) with n elements; n below 0 throws NegativeArraySizeException.
func (t *Thread) NewArray(c *Class, n int) Ref { panic("not written") }

// strings.go

type interned struct{}

// NewString makes a java.lang.String from text in UTF-8 (WTF-8 for lone surrogates).
func (t *Thread) NewString(s string) Ref { panic("not written") }

// Intern returns the string of this content that all constants share.
func (t *Thread) Intern(s string) Ref { panic("not written") }

// Text returns the content of a java.lang.String.
func (vm *VM) Text(r Ref) string { panic("not written") }

// errors.go

// Throw makes an exception of a class of the library pending; an empty message means null. It may run Java code.
func (t *Thread) Throw(class, message string) { panic("not written") }

func (t *Thread) overflow() { panic("not written") }

func (t *Thread) outOfBounds(i, n int32) { panic("not written") }

// nullPointer throws for the instruction at f.PC. Later it gets the helpful message of the language tools.
func (t *Thread) nullPointer(f *Frame) { panic("not written") }

// monitors.go

// Lock enters the monitor of r. False when r is null, with an exception pending.
func (t *Thread) Lock(r Ref) bool { panic("not written") }

// Unlock leaves it. False with IllegalMonitorStateException when the thread does not own it.
func (t *Thread) Unlock(r Ref) bool { panic("not written") }

// threads.go

type threads struct{}

type parker struct{}

// safepoint stops this thread as long as the VM wants all threads to stand still. t.sp is behind everything on the stack.
func (t *Thread) safepoint() { panic("not written") }

// Block runs f, which may wait and must not touch objects, while the collector does not wait for this thread.
func (t *Thread) Block(f func()) { panic("not written") }
