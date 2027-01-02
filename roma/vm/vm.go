// Package vm has the classes, threads and the interpreter of Roma. ARCHITECTURE.md describes how the parts fit together.
package vm

import (
	"io"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/heap"
	"github.com/sirin-interact/gopher/roma/jimage"
	"github.com/sirin-interact/gopher/roma/mem"
)

// Options of a VM.
type Options struct {
	Modules    string // the file lib/modules of a JDK
	JavaHome   string
	ClassPath  string
	Properties [][2]string // -D, in order
	Arguments  []string    // options of the command line, as management beans show them
	MaxHeap    int64
	Processors int       // what the program is told, 0 for what there is
	Inside     bool      // the VM runs in a program that goes on without it, so nothing of the process may change
	Handover   *Handover // a thread that runs on behalf of somebody else, or nil
	Env        []string  // the environment that the program sees, nil for that of the process
	Stdin      io.Reader // nil for that of the process
	Stdout     io.Writer
	Stderr     io.Writer
	Stress     bool              // collect all the time
	Exit       func(code int)    // what System.exit does at the end
	Interpret  bool              // never compile
	Eager      bool              // compile nearly everything, for tests
	CodeMap    func(line string) // gets the address, the size, the name and the bytes of everything that is compiled
	Count      bool              // what compiled code asks Go for, see Counts
	Collected  func(line string) // gets what each collection has done
	CodeCache  string            // a folder for machine code, "" for none
}

// VM is one Java virtual machine.
type VM struct {
	Base    unsafe.Pointer
	Space   *mem.Space
	Heap    *heap.Heap
	Options Options
	Boot    *Loader
	Image   *jimage.Image
	main    *Thread

	classes atomic.Pointer[[]*Class]  // by Class.Index, 0 is nil
	methods atomic.Pointer[[]*Method] // by Method.ID, 0 is nil
	linking sync.Mutex                // guards the two tables, loaders and itabs, never held while Java code runs

	Well    WellKnown
	natives map[string]Native // "java/lang/Object.hashCode()I"

	stop       atomic.Bool // threads have to stop at the next safepoint
	killed     atomic.Bool // and never go on
	ending     ending
	Natives    any // what the package with the native methods keeps about this VM
	threads    threads
	pins       pins
	preparing  [64]sync.Mutex // for translate, by method ID
	Lasting    mem.Arena      // class files and code for the interpreter
	copyArrays Native         // System.arraycopy
	alive      sync.WaitGroup // threads that are no daemons, without the main one
	threadIDs  uint32

	monitors monitors
	native   nativeMemory

	collecting collector
	jit        jit
	running    atomic.Pointer[[]*Thread] // by Number, for compiled code

	strings interned

	// Guarded by linking.
	roots        []Ref    // objects that live for ever: mirrors, loaders, constants in code
	staticRefs   []uint32 // addresses of static fields with references
	statics      uint32   // the end of what static fields use
	staticsReady uint32
	slotsReady   uint32
	loaders      map[Ref]*Loader
	polymorphic  map[polyKey]*Method

	sites atomic.Pointer[[]Site] // linked calls, B of qInvokeHandle

	hidden     atomic.Uint64
	lastResort Ref          // an OutOfMemoryError for when no other can be made
	Trace      func(string) // for finding faults
}

// WellKnown are the classes, fields and methods of the library that the VM itself uses. They are filled while it boots.
type WellKnown struct {
	Object, Class, String, Cloneable, Serializable                                          *Class
	Thread, FieldHolder, ThreadGroup, Throwable, StackTraceElement, Reference, ClassLoader  *Class
	Module, MethodHandle, VarHandle, MethodType, MemberName, ResolvedMethodName, LambdaForm *Class

	Prims  [256]*Class // by the letter in descriptors
	Arrays [256]*Class // arrays of primitive types, by the letter of the element

	// Offsets of instance fields.
	StringValue, StringCoder, StringHash                                                 uint32
	ThrowableBacktrace, ThrowableMessage, ThrowableDepth, ThrowableTrace, ThrowableCause uint32
	ClassLoaderField, ClassComponent, ClassModule, ClassData, ClassDomain                uint32
	ClassModifiers, ClassPrimitive                                                       uint32
	ThreadHolder, ThreadEetop, ThreadInterrupted                                         uint32
	HolderStatus, HolderPriority, HolderDaemon, HolderGroup, HolderStackSize             uint32
	ReferenceReferent, ReferenceQueue, ReferenceNext, ReferenceDiscovered                uint32
	MemberClass, MemberNameField, MemberType, MemberFlags, MemberMethod, ResolvedHolder  uint32
	HandleForm, HandleType, FormEntry, TypeReturn, TypeParams                            uint32

	// Fields that the VM adds: the index of a class, the ID of a method.
	ClassIndex, MemberTarget, ResolvedTarget uint32
	MemberVIndex                             uint32 // the place in the vtable when the call is virtual, otherwise -1
}
