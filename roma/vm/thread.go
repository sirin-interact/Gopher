package vm

import (
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/wazero/api"

	"github.com/sirin-interact/gopher/roma/heap"
)

// Frame is a call of a method in Java or of a native one.
type Frame struct {
	M      *Method
	Code   *Code
	PC     int32  // word of the instruction that runs or that has called, -1 before the first. The frame goes on behind it
	Locals uint32 // address of local 0
	SP     uint32 // address of the next free operand, as it was at the last call
	Locked Ref    // what a synchronized method has locked
	Left   uint32 // where the frame of the interpreter begins that the code of a loop has come from. It has all of that itself. 0 for others
}

// Thread runs Java code on one goroutine.
type Thread struct {
	VM     *VM
	Number uint32      // from 1, in lock words
	Object Ref         // the java.lang.Thread
	Cache  *heap.Cache // also there
	Daemon bool

	ScopedCache Ref // what the library keeps about scoped values

	tp     uint32  // where the part of the state is that compiled code uses, see jit.go
	exc    *Ref    // the pending exception, in that part
	frames []Frame // one without method stands for frames of compiled code between Locals and SP
	sp     uint32  // where the arguments of a call from Go begin
	base   uint32
	limit  uint32 // frames that would end behind it overflow
	most   int    // as many frames
	held   []Ref  // what native methods on the stack have allocated

	walks       []any // of StackWalker
	throwing    int
	overflowing bool
	defining    []defining // classes whose super classes are being loaded

	stack       uint32 // its size
	state       atomic.Int32
	gate        chan struct{} // has an element when Park need not wait
	interrupt   chan struct{} // has an element when somebody has called Interrupt
	interrupted atomic.Bool   // only for threads without an object in Java
	timer       *time.Timer
	hand        *Handover     // when it runs on behalf of another goroutine
	locking     atomic.Bool   // it waits for a mutex
	wants       atomic.Uint32 // the object whose monitor or notification it waits for
	spins       int32         // until the next look at hot loops
	nest        int           // calls into compiled code that have not returned
	left        bool          // the code of a loop has ended at backPC with backDepth operands, and the method has not
	backPC      int32
	backDepth   uint32
	guard       atomic.Pointer[uintptr] // of its goroutine, when that has run compiled code
	gates       []api.Function          // the ways into it, by nest
	passed      [8][4]uint64            // their arguments
	fence       uint32                  // written with a locked instruction where the order of memory matters
}

// reserve is what a thread has left to throw and handle a StackOverflowError.
const reserve = 32 << 10

// Exception returns the pending exception, or 0.
func (t *Thread) Exception() Ref { return *t.exc }

// Catch returns the pending exception and clears it.
func (t *Thread) Catch() Ref {
	e := *t.exc
	*t.exc = 0
	return e
}

// ThrowRef makes e pending. Null becomes a NullPointerException.
func (t *Thread) ThrowRef(e Ref) {
	if e == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return
	}
	*t.exc = e
}

// Args are the arguments of a native method. Slots count as in the specification: the receiver is 0, long and double take two.
type Args struct{ p unsafe.Pointer }

func (a Args) at(i int) unsafe.Pointer { return unsafe.Add(a.p, i*8) }
func (a Args) Int(i int) int32         { return *(*int32)(a.at(i)) }
func (a Args) Bool(i int) bool         { return *(*int32)(a.at(i)) != 0 }
func (a Args) Long(i int) int64        { return *(*int64)(a.at(i)) }
func (a Args) Float(i int) float32     { return *(*float32)(a.at(i)) }
func (a Args) Double(i int) float64    { return *(*float64)(a.at(i)) }
func (a Args) Ref(i int) Ref           { return *(*Ref)(a.at(i)) }
func (a Args) Raw(i int) uint64        { return *(*uint64)(a.at(i)) }

// Invoke calls m with the slots of its arguments, where long and double are followed by an unused one, and returns the slot of its
// result. The caller checks for an exception. Virtual methods have to be selected before.
func (t *Thread) Invoke(m *Method, args ...uint64) uint64 {
	top := t.sp
	if top+uint32(len(args))*8 > t.limit {
		t.overflow()
		return 0
	}
	for i, a := range args {
		*t.VM.slot(top + uint32(i)*8) = a
	}
	n := len(t.frames)
	if !t.enter(m, top+uint32(len(args))*8) {
		t.sp = top
		return 0
	}
	if len(t.frames) > n { // a native method has run already
		t.run(n)
	}
	t.sp = top
	if *t.exc != 0 {
		return 0
	}
	return *t.VM.slot(top)
}

// enter begins a call whose arguments end at sp. A native method has been run when it returns, with its result in place of the first
// argument; for others there is a new frame. It reports false when an exception is pending.
func (t *Thread) enter(m *Method, sp uint32) bool {
	for m.Intrinsic != 0 {
		if m, sp = t.redirect(m, sp); m == nil {
			return false
		}
	}
	locals := sp - uint32(m.Args)*8
	if m.Access&(AccNative|AccAbstract) != 0 {
		if m.calls++; m.calls == t.VM.jit.hot {
			t.VM.jit.wanted(m)
		}
		return t.native(m, locals, sp)
	}
	c := m.code.Load()
	if c == nil {
		t.sp = sp
		if c = t.prepare(m); c == nil {
			return false
		}
	}
	if slot := m.slot.Load(); slot != 0 && t.nest < maxNest {
		t.sp = sp
		t.compiled(m.stub, slot, locals, sp, 0)
		return *t.exc == 0
	}
	m.calls++
	if j := &t.VM.jit; m.calls >= j.warm && (m.calls == j.warm || m.calls == j.hot) {
		if m.calls == j.hot {
			j.want(m, -1)
		} else if j.on {
			c.watch()
		}
	}
	if locals+(uint32(m.Locals)+uint32(m.Stack))*8 > t.limit || len(t.frames) >= t.most {
		t.sp = sp
		t.overflow()
		return false
	}
	var locked Ref
	if m.Access&AccSynchronized != 0 {
		t.sp = sp
		if locked = t.receiver(m, locals); !t.Lock(locked) {
			return false
		}
	}
	t.frames = append(t.frames, Frame{M: m, Code: c, PC: -1, Locals: locals, SP: locals + uint32(m.Locals)*8, Locked: locked})
	return true
}

const maxFrames = 1 << 16

func (t *Thread) receiver(m *Method, locals uint32) Ref {
	if m.Static() {
		return m.Class.Mirror
	}
	return Ref(*t.VM.slot(locals))
}

func (t *Thread) native(m *Method, locals, sp uint32) bool {
	f := m.native.Load()
	if f == nil {
		t.sp = sp
		if f = t.bind(m); f == nil {
			return false
		}
	}
	if sp > t.limit || len(t.frames) >= t.most {
		t.sp = sp
		t.overflow()
		return false
	}
	t.frames = append(t.frames, Frame{M: m, Locals: locals, SP: sp})
	t.sp = sp
	held := len(t.held)
	var locked Ref
	if m.Synchronized() {
		locked = t.receiver(m, locals)
		if !t.Lock(locked) {
			t.frames = t.frames[:len(t.frames)-1]
			return false
		}
	}
	r := (*f)(t, Args{t.VM.at(locals)})
	if locked != 0 {
		t.Unlock(locked)
	}
	t.held = t.held[:held]
	t.frames = t.frames[:len(t.frames)-1]
	if *t.exc != 0 {
		return false
	}
	*t.VM.slot(locals) = r
	return true
}

// unwind looks for a handler of the pending exception in the frames above n. It reports whether there is one, whose frame is then the
// last, with the exception as its only operand.
func (t *Thread) unwind(n int) bool {
	for len(t.frames) > n {
		f := &t.frames[len(t.frames)-1]
		e := *t.exc
		for i := range f.Code.Handlers {
			h := &f.Code.Handlers[i]
			if f.PC < h.Start || f.PC >= h.End {
				continue
			}
			if h.Type != 0 {
				*t.exc = 0
				t.held = append(t.held, e)
				t.sp = f.Locals + (uint32(f.M.Locals)+uint32(f.M.Stack))*8
				c := t.ResolveClass(f.M.Class, h.Type)
				t.held = t.held[:len(t.held)-1]
				if c == nil { // the exception about the missing class takes its place, as in the specification
					e = *t.exc
					continue
				}
				*t.exc = e
				if !t.VM.ClassOf(e).Is(c) {
					continue
				}
			}
			*t.exc = 0
			f.SP = f.Locals + uint32(f.M.Locals)*8
			*t.VM.slot(f.SP) = uint64(e)
			f.SP += 8
			f.PC = h.Target - 1
			return true
		}
		if f.Locked != 0 {
			*t.exc = 0
			t.held = append(t.held, e)
			t.Unlock(f.Locked)
			t.held = t.held[:len(t.held)-1]
			*t.exc = e
		}
		t.frames = t.frames[:len(t.frames)-1]
	}
	return false
}
