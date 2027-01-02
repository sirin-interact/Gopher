package native

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

func registerThread(m *vm.VM) {
	const c = "java/lang/Thread."
	self := func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.Object) }
	none := func(*vm.Thread, vm.Args) uint64 { return 0 }
	m.Register(c+"currentThread()Ljava/lang/Thread;", self)
	m.Register(c+"currentCarrierThread()Ljava/lang/Thread;", self)
	m.Register(c+"setCurrentThread(Ljava/lang/Thread;)V", none) // only carriers of virtual threads change theirs
	m.Register(c+"scopedValueCache()[Ljava/lang/Object;", func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.ScopedCache) })
	m.Register(c+"setScopedValueCache([Ljava/lang/Object;)V", func(t *vm.Thread, a vm.Args) uint64 { t.ScopedCache = a.Ref(0); return 0 })
	m.Register(c+"ensureMaterializedForStackWalk(Ljava/lang/Object;)V", none)
	m.Register(c+"findScopedValueBindings()Ljava/lang/Object;", findBindings)
	m.Register(c+"yield0()V", func(t *vm.Thread, _ vm.Args) uint64 { t.Block(runtime.Gosched); return 0 })
	m.Register(c+"sleepNanos0(J)V", func(t *vm.Thread, a vm.Args) uint64 { t.Sleep(time.Duration(a.Long(0))); return 0 })
	m.Register(c+"start0()V", startThread)
	m.Register(c+"holdsLock(Ljava/lang/Object;)Z", func(t *vm.Thread, a vm.Args) uint64 {
		if a.Ref(0) == 0 {
			t.Throw("java/lang/NullPointerException", "")
			return 0
		}
		return vm.Bool(t.Holds(a.Ref(0)))
	})
	m.Register(c+"setPriority0(I)V", none)
	m.Register(c+"setNativeName(Ljava/lang/String;)V", none)
	m.Register(c+"interrupt0()V", func(t *vm.Thread, a vm.Args) uint64 {
		t.VM.WithThread(a.Ref(0), (*vm.Thread).Interrupt)
		return 0
	})
	m.Register(c+"clearInterruptEvent()V", func(t *vm.Thread, _ vm.Args) uint64 { t.ClearInterrupt(); return 0 })
	m.Register(c+"getNextThreadIdOffset()J", func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.ThreadIDs()) })
	m.Register(c+"getThreads()[Ljava/lang/Thread;", func(t *vm.Thread, _ vm.Args) uint64 {
		var l []vm.Ref
		t.VM.Threads(func(o *vm.Thread) {
			if o.Object != 0 {
				l = append(l, o.Object)
			}
		})
		r := t.NewArray(t.VM.ArrayOf(t.VM.Well.Thread), len(l))
		if r == 0 {
			return 0
		}
		for i, o := range l {
			t.VM.SetElem(r, i, o)
		}
		return uint64(r)
	})
	m.Register(c+"getStackTrace0()Ljava/lang/Object;", func(t *vm.Thread, a vm.Args) uint64 { return uint64(elements(t, traceOf(t, a.Ref(0)))) })
	m.Register(c+"dumpThreads([Ljava/lang/Thread;)[[Ljava/lang/StackTraceElement;", func(t *vm.Thread, a vm.Args) uint64 {
		n := t.VM.Length(a.Ref(0))
		r := t.NewArray(t.VM.ArrayOf(t.VM.ArrayOf(t.VM.Well.StackTraceElement)), n)
		if r == 0 {
			return 0
		}
		for i := range n {
			e := elements(t, traceOf(t, t.VM.Elem(a.Ref(0), i)))
			if t.Exception() != 0 {
				return 0
			}
			t.VM.SetElem(r, i, e)
		}
		return uint64(r)
	})
}

// AttachMain gives the first thread its object and its groups, before the library initialises itself.
func AttachMain(t *vm.Thread) error {
	m := t.VM
	failed := func(what string) error {
		if t.Catch() != 0 {
			return errors.New("cannot make the " + what)
		}
		return nil
	}
	// The constructor of Thread asks for the current thread, so there has to be one that knows its group.
	w := &m.Well
	if !t.Init(w.ThreadGroup) {
		return failed("class ThreadGroup")
	}
	system := t.Construct(w.ThreadGroup, "()V")
	if err := failed("system thread group"); err != nil {
		return err
	}
	t.Hold(system)
	o := t.New(w.Thread)
	t.Hold(o)
	h := t.New(w.FieldHolder)
	if o == 0 || h == 0 {
		return failed("main thread")
	}
	m.SetInt(h, w.HolderPriority, 5)
	m.SetInt(h, w.HolderStatus, vm.StatusRunnable)
	m.SetRef(o, w.ThreadHolder, h)
	m.SetLong(o, w.ThreadEetop, int64(t.Number))
	t.SetObject(o)
	name := t.NewString("main")
	t.Hold(name)
	group := t.Construct(w.ThreadGroup, "(Ljava/lang/ThreadGroup;Ljava/lang/String;)V", uint64(system), uint64(name))
	if err := failed("main thread group"); err != nil {
		return err
	}
	m.SetRef(h, w.HolderGroup, group)
	k := w.Thread.Declared("<init>", "(Ljava/lang/ThreadGroup;Ljava/lang/String;)V")
	if !t.Init(w.Thread) {
		return failed("class Thread")
	}
	t.Invoke(k, uint64(o), uint64(group), uint64(name))
	if err := failed("main thread"); err != nil {
		return err
	}
	m.SetInt(m.Ref(o, w.ThreadHolder), w.HolderStatus, vm.StatusRunnable)
	return nil
}

// SetConstants tells the library about the machine, in fields that look constant to it.
func SetConstants(t *vm.Thread) error {
	c := t.LoadClass(t.VM.Boot, "jdk/internal/misc/UnsafeConstants")
	if c == nil || !t.Init(c) {
		t.Catch()
		return errors.New("cannot tell the library about the machine")
	}
	for n, v := range map[string]int32{"ADDRESS_SIZE0": 8, "PAGE_SIZE": int32(os.Getpagesize()), "DATA_CACHE_LINE_FLUSH_SIZE": 0} {
		if f := c.FindField(n, "I"); f != nil {
			t.VM.SetInt(vm.Ref(c.Statics), f.Offset, v)
		}
	}
	if f := c.FindField("UNALIGNED_ACCESS", "Z"); f != nil {
		t.VM.SetByte(vm.Ref(c.Statics), f.Offset, 1)
	}
	return nil
}

func startThread(t *vm.Thread, a vm.Args) uint64 {
	m, w, o := t.VM, &t.VM.Well, a.Ref(0)
	h := m.Ref(o, w.ThreadHolder)
	if m.Long(o, w.ThreadEetop) != 0 || m.Int(h, w.HolderStatus) != 0 {
		t.Throw("java/lang/IllegalThreadStateException", "")
		return 0
	}
	stack := m.Long(h, w.HolderStackSize)
	if stack <= 0 {
		stack = 1 << 20
	}
	least := int64(256 << 10)
	if strings.HasPrefix(m.ClassOf(o).Name, "java/lang/ThreadBuilders$BoundVirtualThread") {
		stack, least = 128<<10, 128<<10 // virtual threads come in thousands
	}
	n, err := m.NewThread(uint32(min(max(stack, least), 64<<20)))
	if err != nil {
		t.Throw("java/lang/OutOfMemoryError", "unable to create native thread: possibly out of memory or process/resource limits reached")
		return 0
	}
	n.SetObject(o)
	m.SetLong(o, w.ThreadEetop, int64(n.Number))
	m.SetInt(h, w.HolderStatus, vm.StatusRunnable)
	n.Daemon = m.Byte(h, w.HolderDaemon) != 0
	m.Started(n)
	body := func() {
		n.Enter()
		run := m.ClassOf(o).FindMethod("run", "()V")
		n.Invoke(run, uint64(o))
		if e := n.Catch(); e != 0 {
			n.Hold(e)
			n.CallVirtual(o, "dispatchUncaughtException", "(Ljava/lang/Throwable;)V", uint64(e))
			n.Catch()
		}
		n.Invoke(w.Thread.Declared("exit", "()V"), uint64(o))
		n.Catch()
		// Who waits in join looks at the state behind the lock of the thread.
		n.Lock(o)
		m.SetInt(h, w.HolderStatus, vm.StatusTerminated)
		m.SetLong(o, w.ThreadEetop, 0)
		n.Notify(o, true)
		n.Unlock(o)
		n.Catch()
		m.Ended(n)
	}
	if !n.Adopt(func() { n.Run(body) }) {
		go n.Run(body)
	}
	return 0
}

// findBindings looks for the frame that has bound scoped values last.
func findBindings(t *vm.Thread, _ vm.Args) uint64 {
	r := vm.Ref(0)
	t.Locals(func(m *vm.Method, local func(i int) vm.Ref) bool {
		if (m.Name == "runWith" || m.Name == "runWithBindings") && (m.Class.Name == "java/lang/Thread" || m.Class.Name == "java/lang/VirtualThread" || m.Class.Name == "java/lang/ScopedValue$Carrier") {
			i := 1
			if m.Static() {
				i = 0
			}
			r = local(i)
			return r == 0
		}
		return true
	})
	return uint64(r)
}

// SetHandles switches off what the library does to help another compiler: a class of its own for each method handle that is called often, and
// counters for the branches of handles. Here it only takes time, in the middle of whatever the program does. Options of the program go first.
func SetHandles(t *vm.Thread) {
	c := t.LoadClass(t.VM.Boot, "java/lang/invoke/MethodHandleStatics")
	if c == nil || !t.Init(c) {
		t.Catch()
		return
	}
	given := func(name string) bool {
		return slices.ContainsFunc(t.VM.Options.Properties, func(p [2]string) bool { return p[0] == "java.lang.invoke.MethodHandle."+name })
	}
	if f := c.FindField("CUSTOMIZE_THRESHOLD", "I"); f != nil && !given(f.Name) {
		t.VM.SetInt(vm.Ref(c.Statics), f.Offset, -1)
	}
	if f := c.FindField("PROFILE_GWT", "Z"); f != nil && !given(f.Name) {
		t.VM.SetByte(vm.Ref(c.Statics), f.Offset, 0)
	}
}
