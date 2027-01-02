package vm

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/heap"
)

// Ref is a reference as Java code sees it, 0 is null.
type Ref = heap.Ref

// Access flags that the VM looks at.
const (
	AccPublic       = 0x0001
	AccPrivate      = 0x0002
	AccProtected    = 0x0004
	AccStatic       = 0x0008
	AccFinal        = 0x0010
	AccSynchronized = 0x0020
	AccSuper        = 0x0020
	AccVolatile     = 0x0040
	AccVarargs      = 0x0080
	AccNative       = 0x0100
	AccInterface    = 0x0200
	AccAbstract     = 0x0400
)

// States of a class, in the order in which it passes them.
const (
	Loaded int32 = iota
	Linked
	Initialising
	Initialised
	Failed
)

// Class is the VM's side of a java.lang.Class. Everything but the state is fixed once the class is linked.
type Class struct {
	VM         *VM
	Index      uint32 // what objects carry in their header, never 0
	Name       string // java/lang/String, [I, [Ljava/lang/String;, or int for a primitive type
	Access     uint16
	Super      *Class
	Interfaces []*Class // the direct ones
	Supers     []*Class // from Object down to the class itself
	AllIfaces  []*Class // every interface, direct or inherited
	Loader     *Loader
	File       *classfile.File // nil for arrays and primitive types
	Hidden     bool
	Host       *Class // nest host, resolved when first asked for
	Mirror     Ref    // the java.lang.Class
	Data       Ref    // class data of a hidden class

	Elem  *Class // of an array
	Prim  byte   // the letter in descriptors of a primitive type, 0 otherwise
	Shift uint8  // log2 of the size of an element of an array
	First uint32 // offset of the first element of an array

	Fields  []*Field  // declared here, in the order of the file
	Methods []*Method // declared here, in the order of the file
	VTable  []*Method
	Size    uint32   // of an instance, with the header
	Refs    []uint32 // offsets of all references of an instance, also inherited ones
	Statics uint32   // address of the static fields

	pool []atomic.Pointer[constants] // for each 16 entries of the pool of the file, see Const

	itab    atomic.Pointer[itab]
	byName  atomic.Pointer[names] // declared methods, made when first asked for
	slots   atomic.Pointer[names] // the vtable by name
	arrayOf atomic.Pointer[Class] // the array class with this one as element

	state     atomic.Int32
	initLock  sync.Mutex
	initDone  chan struct{} // closed at the end of the initialisation
	initBy    *Thread
	initError Ref // the cause that later attempts show
}

func (c *Class) State() int32      { return c.state.Load() }
func (c *Class) Ready() bool       { return c.state.Load() == Initialised }
func (c *Class) IsInterface() bool { return c.Access&AccInterface != 0 }
func (c *Class) IsArray() bool     { return c.Elem != nil }

// Constant is the resolved form of an entry of the constant pool. Done is set last, so whoever sees it sees the rest. There are hundreds of
// thousands.
type Constant struct {
	Done   atomic.Bool
	Failed Ref            // the exception with which the resolution has ended, guarded by VM.linking
	Value  uint64         // numbers, and references of strings, method types, method handles and dynamic constants
	what   unsafe.Pointer // what an entry of a class, field or method names, each of its own type
}

func (k *Constant) Class() *Class   { return (*Class)(k.what) }
func (k *Constant) Field() *Field   { return (*Field)(k.what) }
func (k *Constant) Method() *Method { return (*Method)(k.what) }

type constants [16]atomic.Pointer[Constant]

// Const returns what is known about an entry of the constant pool. Most entries of most classes are never looked at.
func (c *Class) Const(i uint16) *Constant {
	l := c.pool[i/16].Load()
	if l == nil {
		c.pool[i/16].CompareAndSwap(nil, &constants{})
		l = c.pool[i/16].Load()
	}
	p := &l[i%16]
	if k := p.Load(); k != nil {
		return k
	}
	k := &Constant{}
	if !p.CompareAndSwap(nil, k) {
		return p.Load()
	}
	return k
}

// Field of a class.
type Field struct {
	Class  *Class
	Name   string
	Desc   string
	Access uint16
	Slot   int    // place in Class.Fields
	Offset uint32 // in the instance, or from Class.Statics
	Info   *classfile.Member
}

func (f *Field) Static() bool   { return f.Access&AccStatic != 0 }
func (f *Field) Volatile() bool { return f.Access&AccVolatile != 0 }

// Native is a method in Go. It returns what the Java method returns, as the bits of a slot, and 0 after throwing.
type Native func(t *Thread, a Args) uint64

// Method of a class.
type Method struct {
	Class  *Class
	ID     uint32 // place in VM.methods
	Name   string
	Desc   string
	Access uint16
	Ret    byte  // first letter of the return type
	Slot   int32 // place in Class.Methods
	Info   *classfile.Member

	Args   uint16 // slots of the arguments, with the receiver
	VIndex int32  // place in the vtable, -1 when it is not called through it
	Locals uint16
	Stack  uint16

	Conflict  bool  // stands for several default methods of a class, calling it is an error
	Intrinsic uint8 // one of the signature polymorphic methods, see handles.go

	code   atomic.Pointer[Code]
	native atomic.Pointer[Native]

	// For the compiler. The counter may lose some when several threads call at once.
	calls int32
	slot  atomic.Uint32 // in the function table, 0 while there is no code
	stub  uint32        // the slot of the code that calls it from Go
	tuned atomic.Pointer[tuned]
}

// tuned is what the compiler keeps about the few methods that it has looked at.
type tuned struct {
	contexts atomic.Pointer[[][]int32] // handlers by context, as the code knows them
	refused  atomic.Bool
	resumed  atomic.Int32                     // how often the code had to go back to the interpreter since it is made
	remade   atomic.Int32                     // how often it was made again for that
	asked    bool                             // guarded by jit.mu
	osr      map[int32]uint32                 // the same: slots of code that begins at a loop, by word, 0 while it is made
	loops    atomic.Pointer[map[int32]uint32] // the last complete copy of osr
}

// know keeps the contexts of a method, which are the same each time. Most have only the one without handlers.
func (u *tuned) know(l [][]int32) {
	if len(l) > 1 {
		u.contexts.Store(&l)
	}
}

func (m *Method) tune() *tuned {
	if t := m.tuned.Load(); t != nil {
		return t
	}
	m.tuned.CompareAndSwap(nil, &tuned{})
	return m.tuned.Load()
}

func (m *Method) Static() bool       { return m.Access&AccStatic != 0 }
func (m *Method) Abstract() bool     { return m.Access&AccAbstract != 0 }
func (m *Method) IsNative() bool     { return m.Access&AccNative != 0 }
func (m *Method) Synchronized() bool { return m.Access&AccSynchronized != 0 }
func (m *Method) String() string     { return m.Class.Name + "." + m.Name + m.Desc }

// Code is the bytecode of a method as the interpreter runs it.
type Code struct {
	Words    []uint64 // op | A<<16 | B<<32
	Handlers []Handler
	Longs    []uint64 // constants that do not fit into B
	Switches []Switch

	Seen   atomic.Pointer[[]uint32] // for each word that is a call the class of the last receiver, when the method is used often
	early  []atomic.Uint64          // a bit for each word that was not reached before the method was compiled
	turns  int32                    // how often loops were looked at, in units of spins
	failed map[int32]Ref            // exceptions of call sites that cannot be linked, by word, guarded by VM.linking
}

// Handler of exceptions. Start, End and Target are indices of words.
type Handler struct {
	Start, End, Target int32
	Type               uint16 // in the constant pool, 0 catches everything
}

// Switch has sorted keys. Dense means that Keys[i] is Low+i.
type Switch struct {
	Low, Default int32
	Dense        bool
	Keys         []int32
	Targets      []int32
}

// Word packs an instruction.
func Word(op uint16, a uint16, b int32) uint64 {
	return uint64(op) | uint64(a)<<16 | uint64(uint32(b))<<32
}

// itab finds the implementation of an interface method in a class. It is replaced as a whole when it grows.
type itab struct {
	mask    uint32
	entries []itabEntry
}

type itabEntry struct {
	id uint32 // Method.ID of the interface method, 0 is empty
	m  *Method
}

// Interface returns the method that runs when id, a method of an interface, is called on an object of c. It is nil when it was not asked
// for before; then SelectInterface finds and remembers it.
func (c *Class) Interface(id uint32) *Method {
	t := c.itab.Load()
	if t == nil {
		return nil
	}
	for i := id & t.mask; ; i = (i + 1) & t.mask {
		e := &t.entries[i]
		if e.id == id {
			return e.m
		}
		if e.id == 0 {
			return nil
		}
	}
}

func (c *Class) remember(id uint32, m *Method) {
	c.VM.linking.Lock()
	defer c.VM.linking.Unlock()
	old, used := c.itab.Load(), 0
	if old != nil {
		for _, e := range old.entries {
			if e.id == id {
				return
			}
			if e.id != 0 {
				used++
			}
		}
	}
	size := uint32(8)
	for size < uint32(used+1)*2 {
		size *= 2
	}
	t := &itab{size - 1, make([]itabEntry, size)}
	add := func(e itabEntry) {
		i := e.id & t.mask
		for t.entries[i].id != 0 {
			i = (i + 1) & t.mask
		}
		t.entries[i] = e
	}
	if old != nil {
		for _, e := range old.entries {
			if e.id != 0 {
				add(e)
			}
		}
	}
	add(itabEntry{id, m})
	c.itab.Store(t)
}

// Is reports whether an object of class c can be used as d.
func (c *Class) Is(d *Class) bool {
	if c == d {
		return true
	}
	if d.Elem != nil {
		if c.Elem == nil {
			return false
		}
		if c.Elem.Prim != 0 || d.Elem.Prim != 0 {
			return c.Elem == d.Elem
		}
		return c.Elem.Is(d.Elem)
	}
	if d.IsInterface() {
		for _, i := range c.AllIfaces {
			if i == d {
				return true
			}
		}
		return false
	}
	n := len(d.Supers) - 1
	return n >= 0 && n < len(c.Supers) && c.Supers[n] == d
}
