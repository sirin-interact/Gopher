// Package vm has the classes, threads and the interpreter of Roma. ARCHITECTURE.md describes how the parts fit together.
package vm

import (
	"io"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/heap"
	"github.com/sirin-interact/gopher/roma/mem"
)

// Options of a VM.
type Options struct {
	Modules    string // the file lib/modules of a JDK
	JavaHome   string
	ClassPath  string
	Properties [][2]string // -D, in order
	MaxHeap    int64
	Stdout     io.Writer
	Stderr     io.Writer
	Stress     bool // collect at every slow allocation
}

// VM is one Java virtual machine.
type VM struct {
	Base    unsafe.Pointer
	Space   *mem.Space
	Heap    *heap.Heap
	Options Options
	Boot    *Loader

	classes atomic.Pointer[[]*Class]  // by Class.Index, 0 is nil
	methods atomic.Pointer[[]*Method] // by Method.ID, 0 is nil
	linking sync.Mutex                // guards the two tables, loaders and itabs, never held while Java code runs

	Well    WellKnown
	natives map[string]Native // "java/lang/Object.hashCode()I"

	stop    atomic.Bool // threads have to stop at the next safepoint
	threads threads

	strings interned
	roots   []Ref // constants in code, guarded by linking; append only
}

// WellKnown are the classes, fields and methods of the library that the VM itself uses. They are filled while it boots.
type WellKnown struct {
	Object, Class, String, Thread, ThreadGroup, Throwable, Cloneable, Serializable *Class
	Reference, ClassLoader, MethodHandle, MethodType, MemberName, StackTraceElement *Class

	Prims  [256]*Class // by the letter in descriptors
	Arrays [256]*Class // arrays of primitive types, by the letter of the element

	StringValue, StringCoder, StringHash                                         uint32
	ThrowableBacktrace, ThrowableMessage, ThrowableDepth, ThrowableTrace         uint32
	ClassLoaderField, ClassComponent, ClassModule, ClassData                     uint32
	ThreadHolder, ThreadEetop, ThreadInterrupted, HolderStatus, HolderPriority   uint32
	HolderDaemon, HolderGroup, ReferenceReferent, ReferenceQueue, ReferenceNext  uint32
	ReferenceDiscovered                                                          uint32
}
