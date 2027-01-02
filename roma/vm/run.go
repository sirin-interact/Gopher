package vm

import (
	"context"
	"fmt"
	"maps"
	"math"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/wazero"
	"github.com/sirin-interact/gopher/roma/wazero/api"
	"github.com/sirin-interact/gopher/roma/wazero/experimental"

	"github.com/sirin-interact/gopher/roma/heap"
	w "github.com/sirin-interact/gopher/roma/wasm"
)

// What compiled code reads, in the part of the space for it.
const (
	markingAt  = blocksAt
	subclassAt = blocksAt + 4<<10   // answers of subclass: no<<63 | class<<32 | class
	ifaceAt    = blocksAt + 64<<10  // class<<48 | method<<24 | slot
	vtablesAt  = blocksAt + 128<<10 // for each class the address of the slots of its vtable
	mirrorsAt  = blocksAt + 384<<10 // for each class its java.lang.Class
	sizesAt    = blocksAt + 48<<10  // heap.Sizes
	arraysAt   = blocksAt + 640<<10 // for each class a byte: the shift of an array, with 16 for primitive elements and 32 for references, 0 for others
	fenceAt    = blocksAt + 8       // written where only the order matters
	slotsAt    = blocksAt + 768<<10 // for each method its slot in the function table, 0 while it is not compiled

	subclassEntries = 4096
	ifaceEntries    = 8192

	tableSize = 1 << 17 // methods that can be compiled
	memPages  = 1<<16 - 1

	maxNest = 1500 // calls from Go into compiled code inside each other; beyond that everything is interpreted
)

// jit compiles methods that are used a lot and runs them.
type jit struct {
	vm      *VM
	on      bool
	warm    int32 // calls, see warmCalls
	hot     int32
	loops   int32
	ctx     context.Context
	runtime wazero.Runtime
	cache   wazero.CompilationCache

	mu      sync.Mutex
	changed *sync.Cond
	queue   []job
	closed  bool
	stop    chan struct{} // closed at the end
	workers sync.WaitGroup
	next    uint32            // free slot
	stubs   map[string]uint32 // slots of the code that calls methods of a shape from Go, guarded by making
	making  sync.Mutex
	door    api.Module
	calls   []api.GoModuleFunc // what Go does for code, by the constants in emit.go
	onloop  uint32             // the stub for code that begins at a loop
	modules atomic.Uint64
	sigs    []hostFunc
	counts  map[string]int
	kept    []Ref // objects that code names, for the collector

	first atomic.Pointer[api.Module] // the module of the first method, which the code of all others shares

	regular regular

	Compiled, Refused atomic.Int64
}

type job struct {
	m     *Method
	osr   int32
	again bool // the code that there is has to give up too often
}

// threads give compiled code only their address
func (vm *VM) threadAt(tp uint64) *Thread {
	return (*vm.running.Load())[*(*uint32)(vm.at(uint32(tp) + tpNumber))]
}

// nudge makes compiled code come to a safepoint: loops look at the flag, and methods at the limit of the stack.
// It does so for all threads that run, and reports whether there is one.
func (vm *VM) nudge() bool {
	h := &vm.threads
	h.Lock() // so that no stack goes away meanwhile
	defer h.Unlock()
	busy := false
	for _, t := range h.all {
		if t != nil && t.state.Load() == running {
			atomic.StoreUint32((*uint32)(vm.at(t.tp+tpFlag)), 1)
			atomic.StoreUint32((*uint32)(vm.at(t.tp+tpLimit)), 0)
			busy = true
		}
	}
	return busy
}

// tick nudges the threads that run from time to time. Go cannot interrupt compiled code, so others would wait for their turn, and the
// collector of Go as well.
func (j *jit) tick() {
	const often, rarely = 2 * time.Millisecond, 32 * time.Millisecond
	d := often
	w := time.NewTimer(d)
	defer w.Stop()
	compiled, last := int64(0), time.Now() // how many methods, and when that changed
	given := int64(0)                      // how many there were when memory was given back
	for {
		select {
		case <-j.stop:
			return
		case <-w.C:
		}
		if n := int64(j.Compiled.Load()); n != compiled {
			compiled, last = n, time.Now()
		} else if !last.IsZero() && time.Since(last) > 2*time.Second {
			experimental.DropSpares()
			if last = (time.Time{}); compiled > given+300 { // much was made meanwhile, and what is left of that only takes room
				given = compiled
				go debug.FreeOSMemory()
			}
		}
		if time.Since(j.regular.looked) > regularEvery {
			j.lookForRegular()
		}
		busy := j.vm.nudge()
		if d = min(2*d, rarely); busy {
			d = often
		}
		w.Reset(d)
	}
}

type space struct{ vm *VM }

func (s space) Reallocate(n uint64) []byte { return unsafe.Slice((*byte)(s.vm.Base), n) }
func (s space) Free()                      {}

func (j *jit) start(vm *VM) error {
	j.vm, j.changed, j.stubs, j.next, j.counts = vm, sync.NewCond(&j.mu), map[string]uint32{}, slotsTaken, map[string]int{}
	j.warm, j.hot, j.loops = warmCalls, hotCalls, hotLoops
	if vm.Options.Eager {
		j.warm, j.hot, j.loops = 1, 3, 1
	}
	j.ctx = experimental.WithMemoryAllocator(context.Background(), experimental.MemoryAllocatorFunc(func(_, _ uint64) experimental.LinearMemory { return space{vm} }))
	c := wazero.NewRuntimeConfigCompiler().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesThreads).WithMemoryLimitPages(1 << 16)
	if d := vm.Options.CodeCache; d != "" {
		if k, err := wazero.NewCompilationCacheWithDir(d); err == nil {
			j.cache = k
			c = c.WithCompilationCache(k)
		}
	}
	j.runtime = wazero.NewRuntimeWithConfig(j.ctx, c)
	h := j.runtime.NewHostModuleBuilder("env")
	for i, f := range j.hostFuncs() {
		if vm.Options.Count {
			g := f.f
			f.f = func(ctx context.Context, m api.Module, s []uint64) {
				key := f.name
				switch i {
				case hostCall, hostResume, hostBack:
					m := vm.Method(uint32(s[1]))
					key += " " + m.String()
					if k := m.Intrinsic; i == hostCall && k >= linkToStatic && k <= linkToInterface {
						name := Ref(*vm.slot(uint32(s[2]) + uint32(m.Args-1)*8))
						key += fmt.Sprintf(" to %s %d", vm.Method(uint32(vm.Int(name, vm.Well.MemberTarget))), vm.Int(name, vm.Well.MemberVIndex))
						if k != linkToStatic {
							key += " on " + vm.ClassOf(Ref(*vm.slot(uint32(s[2])))).Name
						}
					}
				case hostVirtual:
					key += " " + vm.Class(uint32(s[1])).VTable[uint32(s[2])].String()
				case hostInterface, hostSlot:
					key += " " + vm.Method(uint32(s[2])).String() + " on " + vm.Class(uint32(s[1])).Name
				case hostNewArray, hostNew:
					key += " " + vm.Class(uint32(s[1])).Name
				}
				j.mu.Lock()
				j.counts[key]++
				j.mu.Unlock()
				g(ctx, m, s)
			}
		}
		j.calls = append(j.calls, f.f)
		h.NewFunctionBuilder().WithGoModuleFunction(f.f, types(f.params), types(f.results)).Export(f.name)
	}
	if _, err := h.Instantiate(j.ctx); err != nil {
		return fmt.Errorf("start the compiler: %w", err)
	}
	m := &w.Module{}
	m.Memory("memory", memPages, memPages)
	m.Table("table", tableSize)
	if _, err := j.runtime.InstantiateWithConfig(j.ctx, m.Bytes(), wazero.NewModuleConfig().WithName("roma")); err != nil {
		return fmt.Errorf("start the compiler: %w", err)
	}
	for i, x := range heap.Sizes() {
		*(*uint32)(vm.at(sizesAt + uint32(i)*4)) = x
	}
	lib := &w.Module{}
	lib.ImportMemory("roma", "memory", memPages, memPages)
	lib.ImportTable("roma", "table", tableSize, tableSize)
	library(lib)
	if _, err := j.load(j.ctx, lib); err != nil {
		return fmt.Errorf("start the compiler: %w", err)
	}
	if err := j.gate(); err != nil {
		return fmt.Errorf("start the compiler: %w", err)
	}
	var err error
	if j.onloop, err = j.stub(osrShape); err != nil {
		return fmt.Errorf("start the compiler: %w", err)
	}
	j.on = true
	j.stop = make(chan struct{})
	j.workers.Go(j.tick)
	for range max(1, min(3, runtime.GOMAXPROCS(0)/4)) {
		j.workers.Go(j.work)
	}
	return nil
}

func types(s string) []api.ValueType {
	t := make([]api.ValueType, len(s))
	for i := range s {
		t[i] = wasmTypes[s[i]]
	}
	return t
}

func (j *jit) end() {
	if !j.on {
		return
	}
	j.mu.Lock()
	j.closed = true
	j.changed.Broadcast()
	j.mu.Unlock()
	close(j.stop)
	j.workers.Wait()
	j.runtime.Close(j.ctx)
	if j.cache != nil {
		j.cache.Close(j.ctx)
	}
}

type hostFunc struct {
	name, params, results string
	f                     api.GoModuleFunc
}

// hostFuncs are in the order of the constants in emit.go.
func (j *jit) hostFuncs() []hostFunc {
	vm := j.vm
	// enter gives the thread back to Go: its compiled frames end at the top of the stack.
	enter := func(tp uint64) *Thread {
		t := vm.threadAt(tp)
		t.sp = *t.top32()
		t.frames[len(t.frames)-1].SP = t.sp
		return t
	}
	call := func(t *Thread, m *Method, at uint32) {
		old := *t.top32()
		n := len(t.frames)
		if t.enter(m, at+uint32(m.Args)*8) && len(t.frames) > n {
			t.run(n)
		}
		*t.top32() = old
	}
	l := make([]hostFunc, hostCount)
	l[hostCall] = hostFunc{"call", "iii", "", func(_ context.Context, _ api.Module, s []uint64) {
		call(enter(s[0]), vm.Method(uint32(s[1])), uint32(s[2]))
	}}
	l[hostVirtual] = hostFunc{"virtual", "iiii", "", func(_ context.Context, _ api.Module, s []uint64) {
		call(enter(s[0]), vm.Class(uint32(s[1])).VTable[uint32(s[2])], uint32(s[3]))
	}}
	l[hostInterface] = hostFunc{"interface", "iiii", "", func(_ context.Context, _ api.Module, s []uint64) {
		t, c, id := enter(s[0]), vm.Class(uint32(s[1])), uint32(s[2])
		m := c.Interface(id)
		if m == nil {
			if m = t.SelectInterface(c, vm.Method(id)); m == nil {
				return
			}
		}
		call(t, m, uint32(s[3]))
	}}
	l[hostSlot] = hostFunc{"slot", "iii", "i", func(_ context.Context, _ api.Module, s []uint64) {
		c, id := vm.Class(uint32(s[1])), uint32(s[2])
		m := c.Interface(id)
		if m == nil {
			s[0] = 0
			return
		}
		slot := *vm.slotOf(m)
		if slot != 0 {
			k := (c.Index*31 ^ id) & (ifaceEntries - 1)
			atomic.StoreUint64(vm.slot(ifaceAt+k*8), uint64(c.Index)<<48|uint64(id)<<24|uint64(slot))
		}
		s[0] = uint64(slot)
	}}
	l[hostSafepoint] = hostFunc{"safepoint", "i", "", func(_ context.Context, _ api.Module, s []uint64) {
		t := enter(s[0])
		atomic.StoreUint32((*uint32)(vm.at(t.tp+tpFlag)), 0)
		atomic.StoreUint32((*uint32)(vm.at(t.tp+tpLimit)), t.limit)
		runtime.Gosched()
		t.Poll()
		if t.sp > t.limit {
			t.overflow()
		}
	}}
	l[hostNew] = hostFunc{"new", "ii", "i", func(_ context.Context, _ api.Module, s []uint64) {
		s[0] = uint64(enter(s[0]).New(vm.Class(uint32(s[1]))))
	}}
	l[hostNewArray] = hostFunc{"array", "iii", "i", func(_ context.Context, _ api.Module, s []uint64) {
		s[0] = uint64(enter(s[0]).NewArray(vm.Class(uint32(s[1])), int(int32(s[2]))))
	}}
	l[hostMultiArray] = hostFunc{"arrays", "iiii", "i", func(_ context.Context, _ api.Module, s []uint64) {
		t, n, at := enter(s[0]), uint32(s[2]), uint32(s[3])
		t.sp = at + n*8 // the sizes are needed until the end
		t.frames[len(t.frames)-1].SP = t.sp
		for k := range n {
			if x := int32(*vm.slot(at + k*8)); x < 0 {
				t.Throw("java/lang/NegativeArraySizeException", fmt.Sprint(x))
				s[0] = 0
				return
			}
		}
		s[0] = uint64(t.arrays(vm.Class(uint32(s[1])), at, n))
	}}
	l[hostThrow] = hostFunc{"throw", "iiii", "", func(_ context.Context, _ api.Module, s []uint64) {
		t := enter(s[0])
		switch a, b := uint32(s[2]), uint32(s[3]); uint32(s[1]) { // the upper half of an int may be anything
		case throwNull:
			t.nullPointer(nil)
		case throwBounds:
			t.outOfBounds(int32(a), int32(b))
		case throwDivide:
			t.Throw("java/lang/ArithmeticException", "/ by zero")
		case throwCast:
			t.castFailed(Ref(a), vm.Class(b))
		case throwStore:
			t.Throw("java/lang/ArrayStoreException", vm.ClassOf(Ref(a)).External())
		}
	}}
	l[hostAthrow] = hostFunc{"athrow", "ii", "", func(_ context.Context, _ api.Module, s []uint64) { enter(s[0]).ThrowRef(Ref(s[1])) }}
	l[hostMatch] = hostFunc{"match", "iii", "i", func(_ context.Context, _ api.Module, s []uint64) {
		s[0] = uint64(uint32(enter(s[0]).match(vm.Method(uint32(s[1])), int32(s[2]))))
	}}
	l[hostResume] = hostFunc{"resume", "iiiiiii", "", func(_ context.Context, _ api.Module, s []uint64) {
		t, m, word, depth, at := enter(s[0]), vm.Method(uint32(s[1])), int32(s[2]), int32(s[3]), uint32(s[4])
		n := len(t.frames)
		sp := at + uint32(m.Locals)*8
		f := Frame{M: m, Code: m.code.Load(), PC: word, Locals: at, SP: sp, Locked: Ref(s[6])}
		thrown := depth < 0
		if !thrown {
			vm.jit.back(vm.Method(uint32(s[5])))
			f.PC, f.SP = word-1, sp+uint32(depth)*8
		}
		t.frames = append(t.frames, f)
		old := *t.top32()
		if !thrown || t.unwind(n) {
			t.run(n)
		}
		*t.top32() = old
	}}
	l[hostBack] = hostFunc{"back", "iiii", "", func(_ context.Context, _ api.Module, s []uint64) {
		t, word, depth := enter(s[0]), int32(s[2]), int32(s[3])
		if depth >= 0 {
			vm.jit.back(vm.Method(uint32(s[1])))
			word--
		}
		t.left, t.backPC, t.backDepth = true, word, uint32(max(0, depth))
	}}
	l[hostIs] = hostFunc{"is", "ii", "i", func(_ context.Context, _ api.Module, s []uint64) {
		a, b := uint32(s[0]), uint32(s[1])
		d := vm.Class(b &^ (1 << 31))
		if b>>31 != 0 {
			d = d.Elem
		}
		yes := vm.Class(a).Is(d)
		v := uint64(a)<<32 | uint64(b)
		if !yes {
			v |= 1 << 63
		}
		k := (a*31 ^ b) & (subclassEntries - 1)
		atomic.StoreUint64(vm.slot(subclassAt+k*8), v)
		s[0] = Bool(yes)
	}}
	l[hostPre] = hostFunc{"pre", "i", "", func(_ context.Context, _ api.Module, s []uint64) { vm.Heap.Pre(Ref(s[0])) }}
	l[hostLock] = hostFunc{"lock", "ii", "", func(_ context.Context, _ api.Module, s []uint64) { enter(s[0]).Lock(Ref(s[1])) }}
	l[hostUnlock] = hostFunc{"unlock", "ii", "", func(_ context.Context, _ api.Module, s []uint64) { enter(s[0]).Unlock(Ref(s[1])) }}
	l[hostCopy] = hostFunc{"copy", "iiiiii", "", func(_ context.Context, _ api.Module, s []uint64) {
		t := enter(s[0])
		f := vm.copyArrays
		for i := range uint32(5) { // as a native method has its arguments
			*vm.slot(t.sp + i*8) = s[i+1]
		}
		f(t, Args{vm.at(t.sp)})
	}}
	l[hostMod] = hostFunc{"mod", "dd", "d", func(_ context.Context, _ api.Module, s []uint64) {
		s[0] = math.Float64bits(rem(math.Float64frombits(s[0]), math.Float64frombits(s[1])))
	}}
	for i := range l {
		switch i {
		case hostSlot, hostIs, hostPre, hostMod:
			continue
		}
		f := l[i].f
		l[i].f = func(c context.Context, m api.Module, s []uint64) { // objects are held for native methods, and compiled code has no frame that says it is none
			t := vm.threadAt(s[0])
			n := len(t.held)
			f(c, m, s)
			t.held = t.held[:n]
		}
	}
	return l
}

// top32 is the end of the compiled frames.
func (t *Thread) top32() *uint32 { return (*uint32)(t.VM.at(t.tp + tpSP)) }

func (vm *VM) slotOf(m *Method) *uint32 { return (*uint32)(vm.at(slotsAt + m.ID*4)) }

// match finds the handler of a compiled method for the pending exception, which it then takes.
func (t *Thread) match(m *Method, context int32) int32 {
	e := *t.exc
	c := m.code.Load()
	j := (*m.tune().contexts.Load())[context]
	for i, h := range j {
		k := c.Handlers[h].Type
		if k != 0 {
			*t.exc = 0
			t.held = append(t.held, e)
			d := t.ResolveClass(m.Class, k)
			t.held = t.held[:len(t.held)-1]
			if d == nil {
				e = *t.exc
				continue
			}
			*t.exc = e
			if !t.VM.ClassOf(e).Is(d) {
				continue
			}
		}
		*t.exc = 0
		*(*Ref)(t.VM.at(t.tp + tpCaught)) = e
		return int32(i)
	}
	*t.exc = e
	return -1
}

// want asks for a method to be compiled, from a loop or from its beginning.
func (j *jit) want(m *Method, osr int32) {
	if !j.on {
		return
	}
	u := m.tune()
	if u.refused.Load() {
		return
	}
	now := false
	defer func() {
		if now { // so that the next call runs it
			j.try(job{m, osr, false})
		}
	}()
	j.mu.Lock()
	defer j.mu.Unlock()
	if osr < 0 {
		if u.asked {
			return
		}
		u.asked = true
	} else {
		if u.osr == nil {
			u.osr = map[int32]uint32{}
		}
		if _, ok := u.osr[osr]; ok {
			return
		}
		u.osr[osr] = 0
	}
	if now = j.vm.Options.Eager; !now {
		j.queue = append(j.queue, job{m, osr, false})
		j.changed.Signal()
	}
}

func (j *jit) work() {
	for {
		j.mu.Lock()
		for len(j.queue) == 0 && !j.closed {
			j.changed.Wait()
		}
		if j.closed {
			j.mu.Unlock()
			return
		}
		k := j.pick()
		j.mu.Unlock()
		j.try(k)
	}
}

// pick takes the method out of the queue that was called most often while it waited.
func (j *jit) pick() job {
	best := 0
	for i, k := range j.queue[:min(len(j.queue), 2000)] {
		if k.again || k.osr >= 0 { // each call of the one costs time, and the other may not be called any more
			best = i
			break
		}
		if k.m.calls > j.queue[best].m.calls {
			best = i
		}
	}
	k := j.queue[best]
	j.queue[best] = j.queue[0]
	j.queue = j.queue[1:]
	return k
}

func (j *jit) try(k job) {
	if err := j.compile(k); err != nil {
		k.m.tune().refused.Store(true)
		j.Refused.Add(1)
		if j.vm.Trace != nil {
			j.vm.Trace(fmt.Sprintf("refuse %s: %v", k.m, err))
		}
	}
}

// compilable says which methods are left to the interpreter.
func compilable(m *Method) bool {
	switch {
	case m.Info == nil || m.Info.Bytecode() == nil || len(m.Info.Bytecode()) > 8000, m.Name == "<clinit>":
		return false
	case m.Name == "runWith" || m.Name == "runWithBindings":
		return false // the VM looks for their locals
	}
	return true
}

func (j *jit) compile(k job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	m := k.m
	c := m.code.Load()
	if !m.IsNative() && (c == nil || !compilable(m)) {
		return errShape
	}
	mod := &w.Module{}
	for _, f := range j.signatures() {
		mod.ImportFunc("env", f.name, mod.Type(types(f.params), types(f.results)...))
	}
	mod.ImportMemory("roma", "memory", memPages, memPages)
	mod.ImportTable("roma", "table", tableSize, tableSize)
	fn, err := uint32(0), error(nil)
	if m.IsNative() {
		fn, err = j.vm.wrap(mod, m)
	} else {
		fn, err = j.vm.compile(mod, m, c, k.osr)
	}
	if err != nil {
		return err
	}
	j.mu.Lock()
	slot := j.next
	j.next++
	j.mu.Unlock()
	if slot >= tableSize {
		return fmt.Errorf("too many compiled methods")
	}
	mod.Elem(slot, fn)
	ctx := j.ctx
	if out := j.vm.Options.CodeMap; out != nil {
		ctx = context.WithValue(ctx, experimental.CodeKey{}, func(code []byte) {
			out(fmt.Sprintf("%x %x %s %d %x\n", uintptr(unsafe.Pointer(&code[0])), len(code), m, k.osr, code))
		})
	}
	like := j.first.Load()
	if like == nil {
		if like, err = j.load(ctx, mod); err == nil {
			j.first.Store(like)
		}
	} else {
		err = wazero.Install(ctx, j.runtime, *like, mod.Bytes(), slot)
	}
	if err != nil {
		return err
	}
	j.Compiled.Add(1)
	if u := m.tune(); k.again {
		u.remade.Add(1)
		u.resumed.Store(0)
	}
	if j.vm.Trace != nil {
		j.vm.Trace(fmt.Sprintf("compile %s %d", m, k.osr))
	}
	if k.osr >= 0 {
		j.mu.Lock()
		u := m.tune()
		u.osr[k.osr] = slot
		o := maps.Clone(u.osr) // others read it without a lock
		j.mu.Unlock()
		u.loops.Store(&o)
		return nil
	}
	n, err := j.stub(m.shape())
	if err != nil {
		return err
	}
	m.stub = n // before the slot, which says that it can be used
	j.install(m, slot)
	return nil
}

func (j *jit) signatures() []hostFunc {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.sigs == nil {
		j.sigs = j.hostFuncs()
	}
	return j.sigs
}

func (j *jit) load(ctx context.Context, mod *w.Module) (*api.Module, error) {
	m, err := j.runtime.InstantiateWithConfig(ctx, mod.Bytes(), wazero.NewModuleConfig().WithName(fmt.Sprintf("m%d", j.modules.Add(1))).WithStartFunctions())
	return &m, err
}

// install lets everybody use the code of a method.
func (j *jit) install(m *Method, slot uint32) {
	vm := j.vm
	atomic.StoreUint32(vm.slotOf(m), slot)
	m.slot.Store(slot)
	if m.Static() || m.Name == "<init>" {
		return
	}
	for _, c := range *vm.classes.Load() {
		if c == nil {
			continue
		}
		t := atomic.LoadUint32((*uint32)(vm.at(vtablesAt + c.Index*4)))
		if t == 0 {
			continue
		}
		if m.VIndex >= 0 && !m.Class.IsInterface() {
			if int(m.VIndex) < len(c.VTable) && c.VTable[m.VIndex] == m {
				atomic.StoreUint32((*uint32)(vm.at(t+displaySize+uint32(m.VIndex)*4)), slot)
			}
			continue
		}
		for i, x := range c.VTable {
			if x == m {
				atomic.StoreUint32((*uint32)(vm.at(t+displaySize+uint32(i)*4)), slot)
			}
		}
	}
}

// displaySize is the room for the classes above a class, from Object on, in front of its vtable. Whether an object is of a class that is not too
// deep is seen from one of them. For null it is a part of the page 0, where nothing but 0 is.
const displaySize = 8 * 4

// mirrorVTable writes the slots of the vtable of a class to where compiled code looks. It runs when the class is linked.
func (vm *VM) mirrorVTable(c *Class) bool {
	t := vm.staticRoom(displaySize + uint32(len(c.VTable))*4 + 4)
	if t == 0 {
		return false
	}
	for i, k := range c.Supers[:min(len(c.Supers), displaySize/4)] {
		*(*uint32)(vm.at(t + uint32(i)*4)) = k.Index
	}
	atomic.StoreUint32((*uint32)(vm.at(vtablesAt+c.Index*4)), t)
	for i, m := range c.VTable { // after the table is known, so that whoever installs a method meanwhile writes as well
		if s := m.slot.Load(); s != 0 {
			atomic.StoreUint32((*uint32)(vm.at(t+displaySize+uint32(i)*4)), s)
		}
	}
	return true
}

// stub returns a slot with the code that calls methods of a shape from Go: (tp, address of the arguments, slot).
func (j *jit) stub(shape string) (uint32, error) {
	j.making.Lock() // one after the other, so that nobody makes the same
	defer j.making.Unlock()
	if n := j.stubs[shape]; n != 0 {
		return n, nil
	}
	mod := &w.Module{}
	mod.ImportMemory("roma", "memory", memPages, memPages)
	mod.ImportTable("roma", "table", tableSize, tableSize)
	typ := mod.Type([]byte{w.I32, w.I32, w.I32})
	c := w.NewCode(3)
	if shape == osrShape {
		c.Get(0)
		c.Get(1)
		c.Get(2)
		c.Indirect(mod.Type([]byte{w.I32, w.I32}))
	} else {
		params, ret := splitShape(shape)
		if ret != kindNone {
			c.Get(1)
		}
		c.Get(0)
		at := uint32(0)
		for _, k := range params {
			c.Get(1)
			c.Mem(loads[k], at)
			if at += 8; wide(k) {
				at += 8
			}
		}
		c.Get(2)
		c.Indirect(shapeType(mod, shape))
		switch ret {
		case kindNone:
		case kindRef:
			c.Op(w.I64ExtendI32U)
			c.Mem(w.I64Store, 0)
		default:
			c.Mem(stores[ret], 0)
		}
	}
	j.mu.Lock()
	n := j.next
	j.next++
	j.mu.Unlock()
	mod.Elem(n, mod.Func(typ, c))
	if _, err := j.load(j.ctx, mod); err != nil {
		return 0, err
	}
	j.stubs[shape] = n
	return n, nil
}

const osrShape = "osr"

// gate is the only way from Go into code: (tp, address of the arguments, slot, slot of the stub).
func (j *jit) gate() error {
	mod := &w.Module{}
	mod.ImportMemory("roma", "memory", memPages, memPages)
	mod.ImportTable("roma", "table", tableSize, tableSize)
	c := w.NewCode(4)
	for i := range uint32(4) {
		c.Get(i)
	}
	c.Indirect(mod.Type([]byte{w.I32, w.I32, w.I32}))
	mod.Export("enter", mod.Func(mod.Type([]byte{w.I32, w.I32, w.I32, w.I32}), c))
	m, err := j.runtime.InstantiateWithConfig(j.ctx, mod.Bytes(), wazero.NewModuleConfig().WithName("gate").WithStartFunctions())
	j.door = m
	return err
}

// compiled runs the code in a slot of the function table. Arguments are at locals and end at sp; the result takes the place of the first.
// locked is an object that has to live as long.
func (t *Thread) compiled(stub, slot, locals, sp uint32, locked Ref) {
	if t.nest == len(t.gates) { // one that runs cannot be used again
		f := t.VM.jit.door.ExportedFunction("enter")
		f.(interface {
			SetHost(f func(index int, stack []uint64))
		}).SetHost(t.VM.jit.host)
		t.gates = append(t.gates, f)
	}
	f := t.gates[t.nest]
	start := (sp + 7) &^ 7
	top := t.top32()
	old := *top
	*top = start
	first := (*uint32)(t.VM.at(t.tp + tpFirst))
	before := *first
	*first = start
	n := len(t.frames)
	t.frames = append(t.frames, Frame{Locals: start, SP: start, Locked: locked})
	t.nest++
	s := &t.passed[t.nest&7]
	*s = [4]uint64{uint64(t.tp), uint64(locals), uint64(slot), uint64(stub)}
	if err := f.CallWithStack(t.VM.jit.ctx, s[:]); err != nil {
		panic(fmt.Sprintf("roma: compiled code has failed: %v\n%s", err, t.where()))
	}
	t.nest--
	t.frames = t.frames[:n]
	*top, *first = old, before
}

// each calls f for the frames of compiled code in a part of the stack, the last one first.
func (vm *VM) each(from, to uint32, f func(m *Method, pc int32) bool) bool {
	return vm.eachFrame(from, to, func(a uint32) bool { return f(vm.Method(*(*uint32)(vm.at(a))), *(*int32)(vm.at(a + framePC))) })
}

// eachFrame does the same with their addresses.
func (vm *VM) eachFrame(from, to uint32, f func(a uint32) bool) bool {
	var l []uint32
	for a := from; a < to; {
		l = append(l, a)
		n := *(*uint32)(vm.at(a + frameID + 4))
		if n == 0 || n > 1<<20 {
			break // a frame that is not ready yet
		}
		a += n
	}
	for i := len(l) - 1; i >= 0; i-- {
		if !f(l[i]) {
			return false
		}
	}
	return true
}

// Counters of the interpreter: how often a method is called, and how often a loop goes round, before it is compiled.
const (
	warmCalls = 200 // from here on it is noted who receives calls
	hotCalls  = 500
	hotLoops  = 3000
)

// loop looks for compiled code that goes on at the loop that begins at a word. It reports whether it has run, and whether the method has ended
// there. Otherwise its frame is where the code could not go on.
func (t *Thread) loop(f *Frame, word int32) (ran, ended bool) {
	m := f.M
	if u := m.tuned.Load(); u != nil && u.loops.Load() != nil && t.nest < maxNest {
		o := u.loops.Load()
		if slot := (*o)[word]; slot != 0 {
			k := *f
			t.frames = t.frames[:len(t.frames)-1]
			t.compiled(t.VM.jit.onloop, slot, k.Locals, k.Locals+(uint32(m.Locals)+uint32(m.Stack))*8, k.Locked)
			if t.left {
				t.left = false
				k.PC, k.SP = t.backPC, k.Locals+(uint32(m.Locals)+t.backDepth)*8
				t.frames = append(t.frames, k)
				return true, false
			}
			if k.Locked != 0 {
				t.Unlock(k.Locked)
			}
			return true, true
		}
	}
	t.VM.jit.want(m, word)
	return false, false
}

// Counts says how often compiled code has asked Go for something, when Options.Count is set.
func (vm *VM) Counts() map[string]int {
	vm.jit.mu.Lock()
	defer vm.jit.mu.Unlock()
	return maps.Clone(vm.jit.counts)
}

// ResetCounts lets Counts begin again.
func (vm *VM) ResetCounts() {
	vm.jit.mu.Lock()
	defer vm.jit.mu.Unlock()
	clear(vm.jit.counts)
}

// Sample stops all threads for a moment and calls f for each that was running: with its name, its methods from the last one on, and whether
// the code of the last one was compiled.
func (vm *VM) Sample(f func(thread string, stack []*Method, compiled bool)) {
	var l []*Thread
	vm.Threads(func(t *Thread) {
		if t.state.Load() == running {
			l = append(l, t)
		}
	})
	if len(l) == 0 {
		return
	}
	vm.StopWorld(nil)
	defer vm.StartWorld()
	for _, t := range l {
		n := len(t.frames)
		if n == 0 {
			continue
		}
		var stack []*Method
		t.Frames(func(m *Method, _ int32) bool {
			stack = append(stack, m)
			return len(stack) < 60
		})
		if len(stack) > 0 {
			f(t.Name(), stack, t.frames[n-1].M == nil)
		}
	}
}

func (j *jit) host(i int, s []uint64) { j.calls[i](j.ctx, nil, s) }

// keep holds an object that code names for ever.
func (j *jit) keep(r Ref) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !slices.Contains(j.kept[max(0, len(j.kept)-8):], r) {
		j.kept = append(j.kept, r)
	}
}

func (j *jit) constants() []Ref {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.kept)
}

// back counts how often the code of a method could not go on. When that was often, parts of the method are resolved by now and the code is
// made again.
func (j *jit) back(m *Method) {
	u := m.tune()
	if u.resumed.Add(1) != 50<<min(2*u.remade.Load(), 20) { // since the code is made
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	var l []job
	if m.slot.Load() != 0 {
		l = append(l, job{m, -1, true})
	}
	for k, slot := range m.tune().osr {
		if slot != 0 {
			l = append(l, job{m, k, true})
		}
	}
	j.queue = append(l, j.queue...) // it costs time at each call, so the others wait
	j.changed.Broadcast()
}

// watch makes room for the receivers of calls.
func (c *Code) watch() {
	if c.Seen.Load() == nil {
		l := make([]uint32, len(c.Words))
		c.Seen.CompareAndSwap(nil, &l)
	}
}
