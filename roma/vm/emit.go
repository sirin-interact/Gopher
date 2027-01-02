package vm

import (
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/heap"
	op "github.com/sirin-interact/gopher/roma/opcode"
	w "github.com/sirin-interact/gopher/roma/wasm"
)

// A frame of compiled code: its method and size, where it is, and then the references that the collector has to see.
const (
	frameID   = 0 // u32 method ID, u32 size in one word
	framePC   = 8 // the word of the code
	frameRefs = 16
)

// host has the functions of the module "env". The order is that of hostFuncs in run.go.
const (
	hostCall       = iota // tp, method ID, address of the arguments: runs a method, its result takes the place of the first argument
	hostVirtual           // tp, class index, place in the vtable, address
	hostInterface         // tp, class index, method ID, address
	hostSlot              // tp, class index, method ID: the slot of the implementation in the function table, 0 if it is not compiled
	hostSafepoint         // tp
	hostNew               // tp, class index: 0 when it throws
	hostNewArray          // tp, class index, length
	hostMultiArray        // tp, class index, dimensions, address of the sizes
	hostThrow             // tp, what, a, b
	hostAthrow            // tp, exception
	hostMatch             // tp, method ID, context: which handler takes the exception, -1 if none. It is then in tpCaught
	hostBack              // tp, method ID, word, number of operands: the code of a loop ends, and the interpreter goes on
	hostResume            // tp, method ID, word, number of operands, address of the locals
	hostIs                // class index, class index
	hostPre               // reference that is overwritten
	hostLock              // tp, object
	hostUnlock            // tp, object
	hostMod               // f64, f64
	hostCopy              // tp, and the arguments of System.arraycopy
	hostCount
)

// What hostThrow throws.
const (
	throwNull = iota
	throwBounds
	throwDivide
	throwCast
	throwStore
)

var wasmTypes = map[byte]byte{kindInt: w.I32, kindLong: w.I64, kindFloat: w.F32, kindDouble: w.F64, kindRef: w.I32}

// shape is the type of a compiled method: the kinds of its arguments with the receiver, and of its result.
func (m *Method) shape() string {
	params, ret := classfile.Params(m.Desc)
	b := make([]byte, 0, len(params)+3)
	if !m.Static() {
		b = append(b, kindRef)
	}
	for _, p := range params {
		b = append(b, kindOf(p))
	}
	return string(append(b, '>', kindOf(ret)))
}

func splitShape(s string) (params []byte, ret byte) { return []byte(s[:len(s)-2]), s[len(s)-1] }

func shapeType(m *w.Module, s string) uint32 {
	params, ret := splitShape(s)
	p := []byte{w.I32}
	for _, k := range params {
		p = append(p, wasmTypes[k])
	}
	if ret == kindNone {
		return m.Type(p)
	}
	return m.Type(p, wasmTypes[ret])
}

// emitter writes the code of one method: a function, or a part of one.
type emitter struct {
	*function
	m      *Method
	f      *flow
	nodes  []*block
	ret    byte
	parent *emitter // whose function this is a part of
	site   site     // where

	vars     map[int]uint32   // local of the function by place and kind
	base     uint32           // from fp to the frame
	size     uint32           // of the frame
	fs       *facts           // what is known here
	incoming map[int32]*facts // what is known at the labels that the code goes to
	exit     *facts           // the same for the end of a method inside of another. The only value is the result
	gives    []given          // values that the instruction puts somewhere
	s        state
	live     [][]uint64
	now      int32           // the word that is being written
	low      int             // the first operand that the instruction takes, -1 when nobody has said
	dead     bool            // the rest of the block cannot be reached
	nodeNow  int32           // of nodes, which is being written
	compared func(how uint8) // pushes the answer of an If that comes behind a comparison, when that one has written nothing
	fuse     *fuse           // what comes behind the call, when that is an If that looks at the result
	locked   uint32          // a local with the object whose monitor the method has, 0 when there is none
}

type label struct {
	in   *emitter // nil for a label that nobody jumps to
	node int32    // who is behind it
	loop bool
}

const (
	leaveNode = -1 // the end of a method that is a part of another
	takenNode = -2 // where the If behind a call jumps to, see fuse.go
	otherNode = -3 // and where it goes otherwise
)

func frameSize(m *Method) uint32 {
	n := uint32(m.Locals) + uint32(m.Stack)
	if m.Synchronized() {
		n++
	}
	return (frameRefs + 4*n + 7) &^ 7
}

func (e *emitter) room(from *facts) {
	e.incoming = map[int32]*facts{}
	e.fs = e.newFacts(from)
}

const tpArg = 0 // the first parameter of every function

// compile adds the function of a method to a module and returns its index.
func (vm *VM) compile(mod *w.Module, m *Method, c *Code, osr int32) (uint32, error) {
	f, err := analyse(m, c, osr)
	if err != nil {
		return 0, err
	}
	nodes, err := f.structure()
	m.tune().know(f.contexts)
	if err != nil {
		return 0, err
	}
	shape := m.shape()
	params, ret := splitShape(shape)
	e := &emitter{function: &function{vm: vm, mod: mod, osr: osr >= 0, budget: inlineBudget, forms: inlineForms}, m: m, f: f, nodes: nodes, ret: ret, vars: map[int]uint32{}, size: frameSize(m)}
	e.root = e
	e.room(nil)
	if osr < 0 && !m.Static() {
		e.fs.of[e.fs.vals[0]] = fact{nonnull: true}
	}
	if osr < 0 {
		e.arguments()
	}
	typ := shapeType(mod, shape)
	n := len(params) + 1
	if e.osr {
		typ, n = mod.Type([]byte{w.I32, w.I32}), 2
	}
	e.c = w.NewCode(n)
	e.fp = e.c.Local(w.I32)
	for i := range e.t {
		e.t[i] = e.c.Local(w.I32)
	}
	e.tl = e.c.Local(w.I64)
	e.prologue(params)
	e.tree(f.entry)
	e.c.Op(w.Unreachable)
	return mod.Func(typ, e.c), nil
}

func (e *emitter) v(place int, k byte) uint32 {
	n := place*8 + map[byte]int{kindInt: 0, kindLong: 1, kindFloat: 2, kindDouble: 3, kindRef: 4}[k]
	v, ok := e.vars[n]
	if !ok {
		v = e.c.Local(wasmTypes[k])
		e.vars[n] = v
	}
	return v
}

func (e *emitter) local(i int, k byte) uint32   { return e.v(i, k) }
func (e *emitter) operand(d int, k byte) uint32 { return e.v(int(e.m.Locals)+d, k) }

func (e *emitter) prologue(params []byte) {
	c := e.c
	if e.osr {
		in := &e.f.blocks[e.f.entry].in
		for i, k := range in.locals {
			if t, ok := wasmTypes[k]; ok {
				c.Get(1)
				c.Mem(map[byte]byte{w.I32: w.I32Load, w.I64: w.I64Load, w.F32: w.F32Load, w.F64: w.F64Load}[t], uint32(i)*8)
				c.Set(e.local(i, k))
			}
		}
	} else {
		i := 0
		for j, k := range params {
			c.Get(uint32(j) + 1)
			c.Set(e.local(i, k))
			if i++; wide(k) {
				i++
			}
		}
	}
	// fp = tp.sp; tp.sp += size
	c.Get(tpArg)
	c.Get(tpArg)
	c.Mem(w.I32Load, tpSP)
	c.Tee(e.fp)
	c.Int(int32(e.size))
	c.Op(w.I32Add)
	c.Tee(e.t[0])
	c.Mem(w.I32Store, tpSP)
	c.Get(e.fp)
	c.Long(int64(e.m.ID) | int64(e.size)<<32)
	c.Mem(w.I64Store, frameID)
	c.Get(e.fp)
	c.Int(0)
	c.Mem(w.I32Store, framePC)
	c.Get(e.t[0])
	c.Get(tpArg)
	c.Mem(w.I32Load, tpLimit)
	c.Op(w.I32GtU)
	if e.calls() { // recursion may go on for long without a loop
		c.Wanted()
		c.Op(w.I32Or)
	}
	c.Begin(w.If, w.Void) // the stack is full, or somebody wants the thread to stop
	c.Seldom()
	i := 0
	if e.osr {
		for j, k := range e.f.blocks[e.f.entry].in.locals {
			if k == kindRef {
				e.spill(j, k)
			}
		}
		params = nil
	}
	for _, k := range params {
		if k == kindRef {
			e.spill(i, k)
		}
		if i++; wide(k) {
			i++
		}
	}
	c.Get(tpArg)
	c.With(w.Call, hostSafepoint)
	c.Get(tpArg)
	c.Mem(w.I32Load, tpExc)
	c.Begin(w.If, w.Void)
	c.Seldom()
	e.leave()
	c.Op(w.End, w.End)
	e.enterMonitor()
}

// calls reports whether the method calls others.
func (e *emitter) calls() bool {
	return slices.ContainsFunc(e.f.insts, func(i op.Inst) bool { return i.Op >= op.Invokevirtual && i.Op <= op.Invokedynamic })
}

// leave ends the frame and returns zero or nothing, when an exception is pending.
func (e *emitter) leave() {
	c := e.c
	e.leaveMonitor()
	if e.parent != nil {
		e.parent.caught(e.site.b)
		return
	}
	c.Get(tpArg)
	c.Get(e.fp)
	c.Mem(w.I32Store, tpSP)
	if !e.osr {
		switch e.ret {
		case kindInt, kindRef:
			c.Int(0)
		case kindLong:
			c.Long(0)
		case kindFloat:
			c.Float(0)
		case kindDouble:
			c.Double(0)
		}
	}
	c.Op(w.Return)
}

// throw calls hostThrow. a and b push values.
func (e *emitter) throw(what int32, a, b func()) {
	c := e.c
	c.Get(tpArg)
	c.Int(what)
	for _, f := range []func(){a, b} {
		if f == nil {
			c.Int(0)
		} else {
			f()
		}
	}
	c.With(w.Call, hostThrow)
}

// Structure: a node is followed by those that it dominates. Those with several predecessors stand behind blocks, so that all can jump there.

func (e *emitter) tree(n int32) {
	b := e.nodes[n]
	var merges []int32
	for _, k := range b.kids {
		if e.nodes[k].merge {
			merges = append(merges, k)
		}
	}
	slices.SortFunc(merges, func(x, y int32) int { return int(e.nodes[y].number - e.nodes[x].number) })
	if b.loop {
		e.c.Begin(w.Loop, w.Void)
		e.labels = append(e.labels, label{e, n, true})
		e.within(n, merges)
		e.labels = e.labels[:len(e.labels)-1]
		e.c.Op(w.End)
		return
	}
	e.within(n, merges)
}

func (e *emitter) within(n int32, merges []int32) {
	if len(merges) == 0 {
		e.node(n)
		return
	}
	e.c.Begin(w.Block, w.Void)
	e.labels = append(e.labels, label{e, merges[0], false})
	e.within(n, merges[1:])
	e.labels = e.labels[:len(e.labels)-1]
	e.c.Op(w.End)
	if e.incoming[merges[0]] == nil { // no way leads there
		e.c.Op(w.Unreachable)
		return
	}
	e.tree(merges[0])
}

// depth of the label of a node.
func (e *emitter) depth(n int32, loop bool) uint32 {
	for i := len(e.labels) - 1; i >= 0; i-- {
		if l := e.labels[i]; l.in == e && l.node == n && l.loop == loop {
			return uint32(len(e.labels) - 1 - i)
		}
	}
	panic("roma: a jump has no label in " + e.m.String())
}

// jump goes from one node to another, which may follow right here.
func (e *emitter) jump(from, to int32) {
	a, b := e.nodes[from], e.nodes[to]
	switch {
	case b.number <= a.number:
		e.safepoint(to)
		e.c.With(w.Br, e.depth(to, true))
	case b.merge:
		e.reach(to)
		e.c.With(w.Br, e.depth(to, false))
	default:
		e.incoming[to] = e.copied()
		e.tree(to)
	}
}

func (e *emitter) branchIf(f func()) { // the condition is on the stack
	e.c.Begin(w.If, w.Void)
	e.c.Seldom()
	e.labels = append(e.labels, label{nil, 0, false})
	f()
	e.labels = e.labels[:len(e.labels)-1]
	e.c.Op(w.End)
}

// safepoint lets the thread stop where a loop begins again, when the VM or Go wants that. Both set the guard of the goroutine.
func (e *emitter) safepoint(to int32) {
	c := e.c
	c.Wanted()
	c.Begin(w.If, w.Void)
	c.Seldom()
	live := e.nodes[to].live
	for i, k := range e.s.locals {
		if k == kindRef && live[i/64]>>(i%64)&1 != 0 {
			e.spill(i, k)
		}
	}
	old := slices.Clone(e.fs.slots)
	copy(e.fs.slots, e.fs.vals)
	e.before(e.nodes[to].start, 0)
	e.fs.slots = old
	c.Get(tpArg)
	c.With(w.Call, hostSafepoint)
	e.close()
	c.Op(w.End)
}

// spill writes a reference into the frame.
func (e *emitter) spill(place int, k byte) {
	e.c.Get(e.fp)
	e.c.Get(e.v(place, k))
	e.c.Mem(w.I32Store, e.base+frameRefs+4*uint32(place))
}

// caught goes to the handlers of the block, or leaves.
func (e *emitter) caught(b *block) {
	if b.context == 0 {
		e.leave()
		return
	}
	if e.f.given[b.context] {
		e.resume(e.now, true)
		e.dead = false
		return
	}
	n := int32(len(e.f.blocks)) + b.context
	e.reach(n)
	e.c.With(w.Br, e.depth(n, e.nodes[n].number <= b.number)) // a handler may cover itself
}

// check looks for an exception after a call.
func (e *emitter) check(b *block) {
	e.c.Get(tpArg)
	e.c.Mem(w.I32Load, tpExc)
	e.branchIf(func() { e.caught(b) })
}

// fail throws when the condition on the stack is true.
func (e *emitter) fail(b *block, i int32, what int32, x, y func()) {
	e.branchIf(func() {
		e.aside(i, 0)
		e.throw(what, x, y)
		e.close()
		e.caught(b)
	})
}

func (e *emitter) node(n int32) {
	b := e.nodes[n]
	if f := e.incoming[n]; f != nil {
		e.fs = f
	}
	if b.loop {
		e.forget(n)
	}
	if b.start < 0 { // a context: which handler takes the exception
		c := e.c
		if e.parent != nil { // what has thrown has written the frame
			e.setSP(e.end())
		}
		c.Get(tpArg)
		c.Int(int32(e.m.ID))
		c.Int(b.context)
		c.With(w.Call, hostMatch)
		c.Set(e.t[0])
		e.close()
		c.Get(tpArg)
		c.Mem(w.I32Load, tpCaught)
		c.Set(e.operand(0, kindRef))
		c.Begin(w.Block, w.Void)
		e.labels = append(e.labels, label{nil, 0, false})
		var l []uint32
		for _, h := range e.f.contexts[b.context] {
			k := e.f.at[e.f.code.Handlers[h].Target]
			if e.nodes[k].number > b.number {
				e.fs.vals[e.place(0)], e.fs.slots[e.place(0)] = e.fresh(), 0
				e.learn(0, func(f *fact) { f.nonnull = true })
				e.reach(k)
			}
			l = append(l, e.depth(k, e.nodes[k].number <= b.number))
		}
		c.Get(e.t[0])
		c.Table(l, 0)
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.End)
		e.leave()
		return
	}
	e.s = b.in.clone()
	e.live = e.f.liveAfter(b)
	e.dead = false
	for i := b.start; i < b.end; i++ {
		before := len(e.s.stack)
		e.low, e.gives = -1, nil
		e.instruction(n, b, i)
		if e.dead {
			return
		}
		if err := e.f.effect(i, &e.s); err != nil {
			panic("roma: " + err.Error() + " in " + e.m.String())
		}
		e.touched(i, before)
	}
	if last := &e.f.insts[b.end-1]; !last.IsBranch() && !last.IsSwitch() && !ends(last.Op) {
		e.jump(n, b.next[0])
	}
}

func (e *emitter) get(d int) { // the operand at a depth
	if k := e.s.stack[d]; k == kindInt || k == kindLong || k == kindRef {
		if f := e.about(d); f.known {
			e.push(k, f.bits)
			return
		}
	}
	e.c.Get(e.operand(d, e.s.stack[d]))
}

var loads = map[byte]byte{kindInt: w.I32Load, kindRef: w.I32Load, kindLong: w.I64Load, kindFloat: w.F32Load, kindDouble: w.F64Load}
var stores = map[byte]byte{kindInt: w.I32Store, kindRef: w.I32Store, kindLong: w.I64Store, kindFloat: w.F32Store, kindDouble: w.F64Store}

// put writes the operand or local v of kind k into a slot of the interpreter.
func (e *emitter) put(base, off uint32, v uint32, k byte) {
	c := e.c
	c.Get(base)
	c.Get(v)
	if k == kindRef { // the high half has to be zero
		c.Op(w.I64ExtendI32U)
		c.Mem(w.I64Store, off)
		return
	}
	c.Mem(stores[k], off)
}

// resume gives the rest of the method to the interpreter, or an exception that the instruction has thrown.
func (e *emitter) resume(i int32, thrown bool) {
	c := e.c
	if t := e.vm.Trace; t != nil && !thrown {
		t(fmt.Sprintf("exit %s in %s@%d: %#x %d", e.root.m, e.m, i, e.f.insts[i].Op, uint16(e.f.code.Words[i])))
	}
	if p := e.parent; p != nil {
		p.aside(e.site.i, e.site.base)
		e.setSP(e.base)
	}
	// A frame for the interpreter begins where this one does. A loop goes back to the frame that it has come from instead: otherwise each
	// round of it could leave one more.
	back := e.osr && e.parent == nil
	at := e.fp
	if back {
		at = 1
	}
	for k, x := range e.s.locals {
		if _, ok := wasmTypes[x]; ok {
			e.put(at, e.base+uint32(k)*8, e.local(k, x), x)
		}
	}
	depth := int32(len(e.s.stack))
	if thrown {
		depth = -1
	}
	for d, x := range e.s.stack[:max(0, depth)] {
		if _, ok := wasmTypes[x]; ok {
			e.put(at, e.base+uint32(int(e.m.Locals)+d)*8, e.operand(d, x), x)
		}
	}
	if e.parent == nil {
		e.setSP(0)
	}
	if back {
		c.Get(tpArg)
		c.Int(int32(e.m.ID))
		c.Int(i)
		c.Int(depth)
		c.With(w.Call, hostBack)
		c.Op(w.Return)
		e.dead = true
		return
	}
	c.Get(tpArg)
	c.Int(int32(e.m.ID))
	c.Int(i)
	c.Int(depth)
	c.Get(e.fp)
	c.Int(int32(e.base))
	c.Op(w.I32Add)
	c.Int(int32(e.root.m.ID))
	if e.locked != 0 {
		c.Get(e.locked)
	} else {
		c.Int(0)
	}
	c.With(w.Call, hostResume)
	e.dead = true
	if p := e.parent; p != nil {
		e.close()
		if e.ret != kindNone {
			c.Get(e.fp)
			c.Mem(loads[e.ret], e.base)
			c.Set(p.operand(e.site.base, e.ret))
		}
		p.check(e.site.b)
		e.fs.of = maps.Clone(p.fs.of) // what it does now is not known, but what was known before is still right
		e.fs.pairs = maps.Clone(p.fs.pairs)
		if e.fuse != nil {
			e.answer(func() { c.Get(p.operand(e.site.base, e.ret)) }, fact{})
			return
		}
		e.leaves(e.fresh())
		c.With(w.Br, e.depth(leaveNode, false))
		return
	}
	if e.ret != kindNone {
		c.Get(e.fp)
		c.Mem(loads[e.ret], 0)
	}
	c.Op(w.Return)
}

// done returns the operand at d.
func (e *emitter) done(d int, k byte) {
	c := e.c
	e.leaveMonitor()
	if p := e.parent; p != nil {
		if e.fuse != nil {
			e.answer(func() { e.get(d) }, e.about(d))
			e.dead = true
			return
		}
		if k != kindNone {
			e.get(d)
			c.Set(p.operand(e.site.base, k))
		}
		v := e.fresh()
		if k != kindNone {
			v = e.fs.vals[e.place(d)]
		}
		e.leaves(v)
		c.With(w.Br, e.depth(leaveNode, false))
		e.dead = true
		return
	}
	c.Get(tpArg)
	c.Get(e.fp)
	c.Mem(w.I32Store, tpSP)
	if k != kindNone {
		if e.osr {
			e.put(1, 0, e.operand(d, k), k)
		} else {
			e.get(d)
		}
	}
	c.Op(w.Return)
	e.dead = true
}

// unary and binary instructions of WebAssembly that do exactly what Java wants.
var simple = map[uint8]byte{
	op.Iadd: w.I32Add, op.Isub: w.I32Sub, op.Imul: w.I32Mul, op.Iand: w.I32And, op.Ior: w.I32Or, op.Ixor: w.I32Xor,
	op.Ishl: w.I32Shl, op.Ishr: w.I32ShrS, op.Iushr: w.I32ShrU,
	op.Ladd: w.I64Add, op.Lsub: w.I64Sub, op.Lmul: w.I64Mul, op.Land: w.I64And, op.Lor: w.I64Or, op.Lxor: w.I64Xor,
	op.Fadd: w.F32Add, op.Fsub: w.F32Sub, op.Fmul: w.F32Mul, op.Fdiv: w.F32Div,
	op.Dadd: w.F64Add, op.Dsub: w.F64Sub, op.Dmul: w.F64Mul, op.Ddiv: w.F64Div,
	op.Fneg: w.F32Neg, op.Dneg: w.F64Neg, op.I2l: w.I64ExtendI32S, op.L2i: w.I32WrapI64, op.I2f: w.F32ConvertI32S, op.I2d: w.F64ConvertI32S,
	op.L2f: w.F32ConvertI64S, op.L2d: w.F64ConvertI64S, op.F2d: w.F64PromoteF32, op.D2f: w.F32DemoteF64, op.I2b: w.I32Extend8S, op.I2s: w.I32Extend16S,
}

var conditions = map[uint8]byte{
	op.Ifeq: w.I32Eq, op.Ifne: w.I32Ne, op.Iflt: w.I32LtS, op.Ifge: w.I32GeS, op.Ifgt: w.I32GtS, op.Ifle: w.I32LeS,
	op.IfIcmpeq: w.I32Eq, op.IfIcmpne: w.I32Ne, op.IfIcmplt: w.I32LtS, op.IfIcmpge: w.I32GeS, op.IfIcmpgt: w.I32GtS, op.IfIcmple: w.I32LeS,
	op.IfAcmpeq: w.I32Eq, op.IfAcmpne: w.I32Ne, op.Ifnull: w.I32Eq, op.Ifnonnull: w.I32Ne,
}

func (e *emitter) instruction(n int32, b *block, i int32) {
	c, in, s := e.c, &e.f.insts[i], &e.s
	e.now, e.nodeNow = i, n
	word := e.f.code.Words[i]
	arg := int32(word >> 32)
	d := len(s.stack)
	set := func(d int, k byte) { c.Set(e.operand(d, k)) }
	if p, k, store, ok := loaded(in); ok {
		size := 1
		if wide(k) {
			size = 2
		}
		if store {
			c.Get(e.operand(d-size, k))
			c.Set(e.local(p, k))
			e.pass(p, e.fs.vals[e.place(d-size)])
		} else {
			c.Get(e.local(p, k))
			set(d, k)
			e.pass(e.place(d), e.fs.vals[p])
		}
		return
	}
	if k, v, at, ok := e.folded(in, d); ok {
		e.push(k, v)
		set(at, k)
		e.give(at, fact{known: true, bits: v})
		return
	}
	if x, ok := simple[in.Op]; ok {
		t := fixed[in.Op]
		i := 0
		for t[i] != '>' {
			i++
		}
		at := d
		for j := i - 1; j >= 0; j-- {
			if at--; wide(t[j]) {
				at--
			}
		}
		from := at
		for _, k := range []byte(t[:i]) {
			e.get(at)
			if at++; wide(k) {
				at++
			}
		}
		c.Op(x)
		set(from, t[i+1])
		return
	}
	if x, ok := dups[in.Op]; ok {
		// Values go through fresh variables, as places overlap.
		type value struct {
			v uint32
			k byte
		}
		var l []value
		for k := d - x.take; k < d; k++ {
			if kind := s.stack[k]; kind != kindRest {
				t := c.Local(wasmTypes[kind])
				e.get(k)
				c.Set(t)
				l = append(l, value{t, kind})
			} else {
				l = append(l, value{0, kindRest})
			}
		}
		for j, p := range x.put {
			if y := l[len(l)-p]; y.k != kindRest {
				c.Get(y.v)
				set(d-x.take+j, y.k)
				e.pass(e.place(d-x.take+j), e.fs.vals[e.place(d-p)])
			}
		}
		return
	}
	switch o := in.Op; o {
	case op.Nop:
	case op.AconstNull:
		c.Int(0)
		set(d, kindRef)
		e.give(d, fact{known: true})
	case op.IconstM1, op.Iconst0, op.Iconst1, op.Iconst2, op.Iconst3, op.Iconst4, op.Iconst5:
		c.Int(int32(o) - op.Iconst0)
		set(d, kindInt)
		e.give(d, fact{known: true, bits: uint64(uint32(int32(o) - op.Iconst0))})
	case op.Bipush, op.Sipush:
		c.Int(in.A)
		set(d, kindInt)
		e.give(d, fact{known: true, bits: uint64(uint32(in.A))})
	case op.Lconst0, op.Lconst1:
		c.Long(int64(o) - op.Lconst0)
		set(d, kindLong)
		e.give(d, fact{known: true, bits: uint64(o) - op.Lconst0})
	case op.Fconst0, op.Fconst1, op.Fconst2:
		c.Float(math.Float32bits(float32(o) - op.Fconst0))
		set(d, kindFloat)
	case op.Dconst0, op.Dconst1:
		c.Double(math.Float64bits(float64(o) - op.Dconst0))
		set(d, kindDouble)
	case op.Ldc, op.LdcW, op.Ldc2W:
		k := e.f.constantKind(uint16(in.A))
		bits := e.m.Class.File.Pool.At(uint16(in.A)).Bits
		switch k {
		case kindInt:
			c.Int(int32(bits))
		case kindFloat:
			c.Float(uint32(bits))
		case kindLong:
			c.Long(int64(bits))
		case kindDouble:
			c.Double(bits)
		default:
			if uint16(word) != qConstRef {
				e.resume(i, false)
				return
			}
			c.Int(arg)
			e.give(d, e.objectFact(Ref(arg)))
		}
		if e.m.Class.File.Pool.Tag(uint16(in.A)) == classfile.TagDynamic && k != kindRef {
			c.Op(w.Drop)
			e.resume(i, false)
			return
		}
		if k == kindInt {
			e.give(d, fact{known: true, bits: uint64(uint32(bits))})
		} else if k == kindLong {
			e.give(d, fact{known: true, bits: bits})
		}
		set(d, k)
	case op.Iinc:
		c.Get(e.local(int(in.A), kindInt))
		c.Int(in.B)
		c.Op(w.I32Add)
		c.Set(e.local(int(in.A), kindInt))
	case op.Ineg:
		c.Int(0)
		e.get(d - 1)
		c.Op(w.I32Sub)
		set(d-1, kindInt)
	case op.Lneg:
		c.Long(0)
		e.get(d - 2)
		c.Op(w.I64Sub)
		set(d-2, kindLong)
	case op.I2c:
		e.get(d - 1)
		c.Int(0xffff)
		c.Op(w.I32And)
		set(d-1, kindInt)
	case op.Lshl, op.Lshr, op.Lushr:
		e.get(d - 3)
		e.get(d - 1)
		c.Op(w.I64ExtendI32U, map[uint8]byte{op.Lshl: w.I64Shl, op.Lshr: w.I64ShrS, op.Lushr: w.I64ShrU}[o])
		set(d-3, kindLong)
	case op.F2i:
		e.get(d - 1)
		c.Trunc(w.I32FromF32S)
		set(d-1, kindInt)
	case op.F2l:
		e.get(d - 1)
		c.Trunc(w.I64FromF32S)
		set(d-1, kindLong)
	case op.D2i:
		e.get(d - 2)
		c.Trunc(w.I32FromF64S)
		set(d-2, kindInt)
	case op.D2l:
		e.get(d - 2)
		c.Trunc(w.I64FromF64S)
		set(d-2, kindLong)
	case op.Idiv, op.Irem:
		e.get(d - 1)
		c.Op(w.I32Eqz)
		e.fail(b, i, throwDivide, nil, nil)
		e.get(d - 1)
		c.Int(-1)
		c.Op(w.I32Eq) // the smallest number divided by it would trap
		c.Begin(w.If, w.I32)
		c.Int(0)
		if o == op.Idiv {
			e.get(d - 2)
			c.Op(w.I32Sub)
		}
		c.Op(w.Else)
		e.get(d - 2)
		e.get(d - 1)
		c.Op(map[bool]byte{true: w.I32DivS, false: w.I32RemS}[o == op.Idiv], w.End)
		set(d-2, kindInt)
	case op.Ldiv, op.Lrem:
		e.get(d - 2)
		c.Op(w.I64Eqz)
		e.fail(b, i, throwDivide, nil, nil)
		e.get(d - 2)
		c.Long(-1)
		c.Op(w.I64Eq)
		c.Begin(w.If, w.I64)
		c.Long(0)
		if o == op.Ldiv {
			e.get(d - 4)
			c.Op(w.I64Sub)
		}
		c.Op(w.Else)
		e.get(d - 4)
		e.get(d - 2)
		c.Op(map[bool]byte{true: w.I64DivS, false: w.I64RemS}[o == op.Ldiv], w.End)
		set(d-4, kindLong)
	case op.Frem:
		e.get(d - 2)
		c.Op(w.F64PromoteF32)
		e.get(d - 1)
		c.Op(w.F64PromoteF32)
		c.With(w.Call, hostMod)
		c.Op(w.F32DemoteF64)
		set(d-2, kindFloat)
	case op.Drem:
		e.get(d - 4)
		e.get(d - 2)
		c.With(w.Call, hostMod)
		set(d-4, kindDouble)
	case op.Lcmp:
		if e.compare(b, i, d-4, d-2, kindLong) {
			return
		}
		e.get(d - 4)
		e.get(d - 2)
		c.Op(w.I64GtS)
		e.get(d - 4)
		e.get(d - 2)
		c.Op(w.I64LtS, w.I32Sub)
		set(d-4, kindInt)
	case op.Fcmpl, op.Fcmpg, op.Dcmpl, op.Dcmpg: // NaN counts as smaller for the one and as greater for the other
		x, y, gt, ge, lt, le := d-2, d-1, w.F32Gt, w.F32Ge, w.F32Lt, w.F32Le
		if o == op.Dcmpl || o == op.Dcmpg {
			x, y, gt, ge, lt, le = d-4, d-2, w.F64Gt, w.F64Ge, w.F64Lt, w.F64Le
		}
		if k := s.stack[x]; e.compare(b, i, x, y, k) {
			return
		}
		pair := func(o byte) { e.get(x); e.get(y); c.Op(o) }
		if o == op.Fcmpl || o == op.Dcmpl { // greater + not less - 1
			pair(gt)
			pair(ge)
			c.Op(w.I32Add)
			c.Int(1)
			c.Op(w.I32Sub)
		} else { // 1 - less - not greater
			c.Int(1)
			pair(lt)
			c.Op(w.I32Sub)
			pair(le)
			c.Op(w.I32Sub)
		}
		set(x, kindInt)

	case op.Goto, op.GotoW:
		e.jump(n, b.next[0])
		e.dead = true
	case op.Ifeq, op.Ifne, op.Iflt, op.Ifge, op.Ifgt, op.Ifle, op.Ifnull, op.Ifnonnull,
		op.IfIcmpeq, op.IfIcmpne, op.IfIcmplt, op.IfIcmpge, op.IfIcmpgt, op.IfIcmple, op.IfAcmpeq, op.IfAcmpne:
		if taken, ok := e.decided(in, d); ok {
			e.f.effect(i, s)
			to := b.next[1]
			if taken {
				to = b.next[0]
			}
			e.jump(n, to)
			e.dead = true
			return
		}
		other := e.copied()
		if o == op.Ifnonnull {
			e.learn(d-1, func(f *fact) { f.nonnull = true })
		} else if o == op.Ifnull {
			v := other.vals[e.place(d-1)]
			f := other.of[v]
			f.nonnull = true
			other.of[v] = f
		}
		if e.compared != nil {
			e.compared(o - op.Ifeq)
			e.compared = nil
		} else {
			if fixed[o][1] == '>' {
				e.get(d - 1)
				c.Int(0)
			} else {
				e.get(d - 2)
				e.get(d - 1)
			}
			c.Op(conditions[o])
		}
		e.f.effect(i, s)
		after := s.clone()
		c.Begin(w.If, w.Void)
		e.labels = append(e.labels, label{nil, 0, false})
		e.jump(n, b.next[0])
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.End)
		e.s, e.fs = after, other
		e.jump(n, b.next[1])
		e.dead = true
	case op.Tableswitch, op.Lookupswitch:
		t := &e.f.code.Switches[arg]
		target := func(word int32) uint32 {
			k := e.f.at[word]
			if e.nodes[k].number > b.number {
				e.reach(k)
			}
			if e.nodes[k].number <= b.number {
				return e.depth(k, true) // without safepoint, which the next loop makes up for
			}
			return e.depth(k, false)
		}
		if t.Dense && len(t.Targets) < 2000 {
			e.get(d - 1)
			c.Int(t.Low)
			c.Op(w.I32Sub)
			l := make([]uint32, len(t.Targets))
			for k, x := range t.Targets {
				l[k] = target(x)
			}
			c.Table(l, target(t.Default))
		} else {
			keys := t.Keys
			for k, x := range t.Targets {
				e.get(d - 1)
				if t.Dense {
					c.Int(t.Low + int32(k))
				} else {
					c.Int(keys[k])
				}
				c.Op(w.I32Eq)
				c.With(w.BrIf, target(x))
			}
			c.With(w.Br, target(t.Default))
		}
		e.dead = true

	case op.Ireturn:
		e.done(d-1, kindInt)
	case op.Freturn:
		e.done(d-1, kindFloat)
	case op.Areturn:
		e.done(d-1, kindRef)
	case op.Lreturn:
		e.done(d-2, kindLong)
	case op.Dreturn:
		e.done(d-2, kindDouble)
	case op.Return:
		e.done(0, kindNone)
	case op.Athrow:
		e.before(i, 0)
		c.Get(tpArg)
		e.get(d - 1)
		c.With(w.Call, hostAthrow)
		e.close()
		e.caught(b)
		e.dead = true

	case op.Arraylength:
		if f := e.about(d - 1); f.known && f.bits != 0 {
			n := uint32(e.vm.Int(Ref(f.bits), 8))
			c.Int(int32(n))
			set(d-1, kindInt)
			e.give(d-1, fact{known: true, bits: uint64(n)})
			return
		}
		e.null(b, i, d-1)
		e.get(d - 1)
		c.Mem(w.I32Load, 8)
		set(d-1, kindInt)
	case op.Iaload, op.Faload, op.Aaload, op.Baload, op.Caload, op.Saload, op.Laload, op.Daload:
		x := map[uint8]struct {
			load, kind byte
			shift      int32
		}{op.Iaload: {w.I32Load, kindInt, 2}, op.Faload: {w.F32Load, kindFloat, 2}, op.Aaload: {w.I32Load, kindRef, 2}, op.Baload: {w.I32Load8S, kindInt, 0},
			op.Caload: {w.I32Load16U, kindInt, 1}, op.Saload: {w.I32Load16S, kindInt, 1}, op.Laload: {w.I64Load, kindLong, 3}, op.Daload: {w.F64Load, kindDouble, 3}}[o]
		if a, n := e.about(d-2), e.about(d-1); o == op.Aaload && a.stable && a.known && a.bits != 0 && n.known && uint32(n.bits) < uint32(e.vm.Int(Ref(a.bits), 8)) {
			if r := e.vm.Ref(Ref(a.bits), 12+uint32(n.bits)*4); r != 0 {
				e.vm.jit.keep(r)
				c.Int(int32(r))
				set(d-2, kindRef)
				e.give(d-2, e.objectFact(r))
				return
			}
		}
		e.element(b, i, d-2, x.shift)
		c.Mem(x.load, first(x.shift))
		set(d-2, x.kind)
	case op.Iastore, op.Fastore, op.Bastore, op.Castore, op.Sastore, op.Lastore, op.Dastore:
		x := map[uint8]struct {
			store byte
			shift int32
			size  int
		}{op.Iastore: {w.I32Store, 2, 1}, op.Fastore: {w.F32Store, 2, 1}, op.Bastore: {w.I32Store8, 0, 1}, op.Castore: {w.I32Store16, 1, 1}, op.Sastore: {w.I32Store16, 1, 1},
			op.Lastore: {w.I64Store, 3, 2}, op.Dastore: {w.F64Store, 3, 2}}[o]
		e.element(b, i, d-2-x.size, x.shift)
		e.get(d - x.size)
		switch bits := e.vm.Well.Arrays['Z']; {
		case o != op.Bastore || e.about(d-3).class != nil && e.about(d-3).class != bits:
		case e.about(d-3).class == bits: // only the lowest bit counts
			c.Int(1)
			c.Op(w.I32And)
		default:
			c.Int(1)
			c.Int(-1)
			e.get(d - 3)
			c.Mem(w.I32Load, 0)
			c.Int(int32(bits.Index))
			c.Op(w.I32Eq, w.Select, w.I32And)
		}
		c.Mem(x.store, first(x.shift))
	case op.Aastore:
		e.element(b, i, d-3, 2)
		c.Set(e.t[1])
		e.get(d - 1)
		e.branchIf(func() { // null fits everywhere
			e.subclass(func() { e.get(d - 1); c.Mem(w.I32Load, 0) }, func() { e.get(d - 3); c.Mem(w.I32Load, 0); c.Int(math.MinInt32); c.Op(w.I32Or) })
			c.Op(w.I32Eqz)
			e.fail(b, i, throwStore, func() { e.get(d - 1) }, nil)
		})
		e.barrier(func() { c.Get(e.t[1]); c.Mem(w.I32Load, 12) })
		c.Get(e.t[1])
		e.get(d - 1)
		e.storeRef(12)

	case op.Getfield:
		k := kindOf(e.desc(in))
		q := uint16(word)
		if q < 256 {
			e.resume(i, false)
			return
		}
		e.low = d - 1
		if o := e.object(d - 1); o != 0 {
			// On a way that is never taken it may be something else.
			if x := e.m.Class.Const(uint16(in.A)).Field(); x != nil && (trusted(x.Class) || x.Info.Stable) && e.vm.ClassOf(o).Is(x.Class) {
				if v, ok := e.constant(x, uint32(o)+uint32(arg)); ok {
					e.push(k, v)
					set(d-1, k)
					f := e.constantFact(k, v)
					f.stable = x.Info.Stable
					e.give(d-1, f)
					return
				}
			}
		}
		e.null(b, i, d-1)
		e.get(d - 1)
		e.load(q, qGet8, qGetV8, uint32(arg))
		set(d-1, k)
		if f := e.declared(e.desc(in)); f.class != nil {
			e.give(d-1, f)
		}
	case op.Putfield:
		k := kindOf(e.desc(in))
		size := 1
		if wide(k) {
			size = 2
		}
		q := uint16(word)
		if q < 256 {
			e.resume(i, false)
			return
		}
		e.null(b, i, d-1-size)
		if k == kindRef {
			e.barrier(func() { e.get(d - 2); c.Mem(w.I32Load, uint32(arg)) })
		}
		e.get(d - 1 - size)
		e.get(d - size)
		e.store(q, qPut8, qPutV8, uint32(arg))
	case op.Getstatic:
		if uint16(word) < 256 {
			e.resume(i, false)
			return
		}
		e.low = d
		k := kindOf(e.desc(in))
		if x := e.m.Class.Const(uint16(in.A)).Field(); x != nil && x.Class.state.Load() == Initialised && (x.Class.Name != "java/lang/System" || k != kindRef) {
			if v, ok := e.constant(x, uint32(arg)); ok {
				e.push(k, v)
				set(d, k)
				f := e.constantFact(k, v)
				f.stable = x.Info.Stable
				e.give(d, f)
				return
			}
		}
		c.Int(0)
		e.load(uint16(word), qGetStatic8, 0xffff, uint32(arg))
		set(d, k)
		if f := e.declared(e.desc(in)); f.class != nil {
			e.give(d, f)
		}
	case op.Putstatic:
		k := kindOf(e.desc(in))
		size := 1
		if wide(k) {
			size = 2
		}
		if uint16(word) < 256 {
			e.resume(i, false)
			return
		}
		if k == kindRef {
			e.barrier(func() { c.Int(0); c.Mem(w.I32Load, uint32(arg)) })
		}
		c.Int(0)
		e.get(d - size)
		volatile := uint16(qPutStatic8)
		if x := e.m.Class.Const(uint16(in.A)).Field(); x != nil && !x.Volatile() {
			volatile = 0xff00 // none of them
		}
		e.store(uint16(word), qPutStatic8, volatile, uint32(arg))

	case op.New:
		if uint16(word) != qNew {
			e.resume(i, false)
			return
		}
		e.allocate(e.vm.Class(uint32(arg)), i, d)
		set(d, kindRef)
		e.give(d, fact{nonnull: true, class: e.vm.Class(uint32(arg))})
		e.get2(d, kindRef)
		c.Op(w.I32Eqz)
		e.branchIf(func() { e.caught(b) })
	case op.Newarray, op.Anewarray:
		if uint16(word) != qNewArray {
			e.resume(i, false)
			return
		}
		e.array(e.vm.Class(uint32(arg)), i, d-1)
		set(d-1, kindRef)
		e.give(d-1, fact{nonnull: true, class: e.vm.Class(uint32(arg))})
		e.get2(d-1, kindRef)
		c.Op(w.I32Eqz)
		e.branchIf(func() { e.caught(b) })
	case op.Multianewarray:
		k := e.m.Class.Const(uint16(in.A)).Class()
		if !e.m.Class.Const(uint16(in.A)).Done.Load() {
			e.resume(i, false)
			return
		}
		e.before(i, d-int(in.B))
		for j := range int(in.B) {
			e.put(e.fp, e.end()+uint32(j)*8, e.operand(d-int(in.B)+j, kindInt), kindInt)
		}
		c.Get(tpArg)
		c.Int(int32(k.Index))
		c.Int(in.B)
		c.Get(e.fp)
		c.Int(int32(e.end()))
		c.Op(w.I32Add)
		c.With(w.Call, hostMultiArray)
		set(d-int(in.B), kindRef)
		e.low = d - int(in.B)
		e.close()
		e.check(b)
	case op.Checkcast:
		if uint16(word) != qCast {
			e.get(d - 1)
			e.branchIf(func() { e.resume(i, false) })
			e.dead = false
			return
		}
		e.pass(e.place(d-1), e.fs.vals[e.place(d-1)])
		if f := e.about(d - 1); f.known && f.bits == 0 || f.class != nil && f.class.Is(e.vm.Class(uint32(arg))) {
			return
		}
		fail := func() {
			c.Op(w.I32Eqz)
			e.fail(b, i, throwCast, func() { e.get(d - 1) }, func() { c.Int(arg) })
		}
		if k := e.vm.Class(uint32(arg)); k.shallow() {
			e.above(d-1, k)
			c.Op(w.I32Eqz)
			e.branchIf(func() {
				e.get(d - 1)
				c.Op(w.I32Eqz)
				fail()
			})
			return
		}
		e.get(d - 1)
		c.Begin(w.If, w.Void)
		e.labels = append(e.labels, label{nil, 0, false})
		e.subclass(func() { e.get(d - 1); c.Mem(w.I32Load, 0) }, func() { c.Int(arg) })
		fail()
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.End)
	case op.Instanceof:
		if uint16(word) != qInstance {
			e.get(d - 1)
			e.branchIf(func() { e.resume(i, false) })
			e.dead = false
			c.Int(0)
			set(d-1, kindInt)
			return
		}
		if f := e.about(d - 1); f.known && f.bits == 0 || f.class != nil {
			v := uint64(0)
			if f.class != nil && f.class.Is(e.vm.Class(uint32(arg))) {
				v = 1
			}
			c.Int(int32(v))
			set(d-1, kindInt)
			e.give(d-1, fact{known: true, bits: v})
			return
		}
		if k := e.vm.Class(uint32(arg)); k.shallow() {
			e.above(d-1, k)
			set(d-1, kindInt)
			return
		}
		e.get(d - 1)
		c.Begin(w.If, w.I32)
		e.labels = append(e.labels, label{nil, 0, false})
		e.subclass(func() { e.get(d - 1); c.Mem(w.I32Load, 0) }, func() { c.Int(arg) })
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.Else)
		c.Int(0)
		c.Op(w.End)
		set(d-1, kindInt)
	case op.Monitorenter, op.Monitorexit:
		e.null(b, i, d-1)
		f := e.lock
		if o == op.Monitorexit {
			f = e.unlock
		}
		f(e.operand(d-1, kindRef), func() { e.aside(i, d) }, func() { e.check(b) })
	case op.Invokestatic, op.Invokespecial, op.Invokevirtual, op.Invokeinterface, op.Invokedynamic:
		e.invoke(b, i, word)
	default:
		e.resume(i, false)
	}
}

func (e *emitter) get2(d int, k byte) { e.c.Get(e.operand(d, k)) }

func (e *emitter) desc(in *op.Inst) string {
	_, _, d := e.m.Class.File.Pool.Ref(uint16(in.A))
	return d
}

func first(shift int32) uint32 {
	if shift == 3 {
		return 16
	}
	return 12
}

// null throws when the operand at d is null.
func (e *emitter) null(b *block, i int32, d int) {
	if e.about(d).nonnull {
		return
	}
	e.get(d)
	e.c.Op(w.I32Eqz)
	e.fail(b, i, throwNull, nil, nil)
	e.learn(d, func(f *fact) { f.nonnull = true })
}

// element checks an access to the array at d with the index behind it, and pushes the address without the offset of the first element.
func (e *emitter) element(b *block, i int32, d int, shift int32) {
	c := e.c
	e.null(b, i, d)
	if p := [2]int32{e.fs.vals[e.place(d)], e.fs.vals[e.place(d+1)]}; !e.fs.pairs[p] {
		e.get(d + 1)
		e.get(d)
		c.Mem(w.I32Load, 8)
		c.Op(w.I32GeU)
		e.fail(b, i, throwBounds, func() { e.get(d + 1) }, func() { e.get(d); c.Mem(w.I32Load, 8) })
		e.fs.pairs[p] = true
	}
	e.get(d)
	e.get(d + 1)
	if shift > 0 {
		c.Int(shift)
		c.Op(w.I32Shl)
	}
	c.Op(w.I32Add)
}

// load and store are the quick forms of fields, in the order of their sizes. Behind volatile the forms are volatile ones.
func (e *emitter) load(q, plain, volatile uint16, off uint32) {
	c := e.c
	if q >= volatile && q < volatile+5 {
		switch q - volatile {
		case 0:
			c.Atomic(w.AtomicI32Load8, off)
			c.Op(w.I32Extend8S)
		case 1:
			c.Atomic(w.AtomicI32Load16, off)
		case 2:
			c.Atomic(w.AtomicI32Load16, off)
			c.Op(w.I32Extend16S)
		case 3:
			c.Atomic(w.AtomicI32Load, off)
			e.float(w.F32FromI32)
		case 4:
			c.Atomic(w.AtomicI64Load, off)
			e.float(w.F64FromI64)
		}
		return
	}
	c.Mem([]byte{w.I32Load8S, w.I32Load16U, w.I32Load16S, w.I32Load, w.I64Load}[q-plain], off)
	e.float([]byte{0, 0, 0, w.F32FromI32, w.F64FromI64}[q-plain])
}

// float turns bits into a number when the field that is accessed is one.
func (e *emitter) float(o byte) {
	if o == 0 {
		return
	}
	d := e.desc(&e.f.insts[e.now])
	if d == "F" && o == w.F32FromI32 || d == "D" && o == w.F64FromI64 {
		e.c.Op(o)
	}
}

func (e *emitter) store(q, plain, volatile uint16, off uint32) {
	c := e.c
	switch e.desc(&e.f.insts[e.now]) {
	case "F":
		c.Op(w.I32FromF32)
	case "D":
		c.Op(w.I64FromF64)
	}
	if q >= volatile && q < volatile+5 {
		c.Atomic([]byte{w.AtomicI32Store8, w.AtomicI32Store6, w.AtomicI32Store, w.AtomicI64Store, w.AtomicI32Store}[q-volatile], off)
		return
	}
	if q == plain+4 {
		e.storeRef(off)
		return
	}
	c.Mem([]byte{w.I32Store8, w.I32Store16, w.I32Store, w.I64Store}[q-plain], off)
}

// storeRef writes a reference. Who reads it has to see what was written to the object before, which is so for all stores of amd64. Others need
// an atomic one.
func (e *emitter) storeRef(off uint32) {
	if runtime.GOARCH == "amd64" {
		e.c.Mem(w.I32Store, off)
	} else {
		e.c.Atomic(w.AtomicI32Store, off)
	}
}

// barrier records what is overwritten while the collector marks.
func (e *emitter) barrier(old func()) {
	c := e.c
	c.Int(0)
	c.Mem(w.I32Load, markingAt)
	c.Begin(w.If, w.Void)
	c.Seldom()
	old()
	c.Begin(w.If, w.Void) // mostly it is null
	old()                 // when it is another one by now, whoever has written that has recorded the first
	c.With(w.Call, hostPre)
	c.Op(w.End, w.End)
}

// shallow reports whether the display tells which objects are of this class.
func (c *Class) shallow() bool {
	return !c.IsInterface() && c.Elem == nil && c.Prim == 0 && len(c.Supers) <= displaySize/4
}

// above pushes whether an operand is an object of a shallow class, which null is not.
func (e *emitter) above(d int, k *Class) {
	c := e.c
	e.get(d)
	c.Mem(w.I32Load, 0)
	c.Int(2)
	c.Op(w.I32Shl)
	c.Mem(w.I32Load, vtablesAt)
	c.Mem(w.I32Load, uint32(len(k.Supers)-1)*4)
	c.Int(int32(k.Index))
	c.Op(w.I32Eq)
}

// subclass pushes whether the class a is the class b or below it. With the highest bit set, b is an array class and a has to fit into it.
// A table has earlier answers.
func (e *emitter) subclass(a, b func()) {
	c := e.c
	a()
	c.Set(e.t[2])
	b()
	c.Set(e.t[3])
	c.Get(e.t[2])
	c.Get(e.t[3])
	c.Op(w.I32Eq)
	c.Begin(w.If, w.I32)
	c.Int(1)
	c.Op(w.Else)
	// key = a<<32 | b
	c.Get(e.t[2])
	c.Op(w.I64ExtendI32U)
	c.Long(32)
	c.Op(w.I64Shl)
	c.Get(e.t[3])
	c.Op(w.I64ExtendI32U, w.I64Or)
	c.Set(e.tl)
	c.Get(e.t[2])
	c.Int(31)
	c.Op(w.I32Mul)
	c.Get(e.t[3])
	c.Op(w.I32Xor)
	c.Int(subclassEntries - 1)
	c.Op(w.I32And)
	c.Int(3)
	c.Op(w.I32Shl)
	c.Mem(w.I64Load, subclassAt)
	c.Get(e.tl)
	c.Op(w.I64Xor)
	c.Tee(e.tl)
	c.Op(w.I64Eqz)
	c.Begin(w.If, w.I32)
	c.Int(1)
	c.Op(w.Else)
	c.Get(e.tl)
	c.Long(math.MinInt64)
	c.Op(w.I64Eq)
	c.Begin(w.If, w.I32)
	c.Int(0)
	c.Op(w.Else)
	c.Get(e.t[2])
	c.Get(e.t[3])
	c.With(w.Call, hostIs)
	c.Op(w.End)
	c.Op(w.End, w.End)
}

// allocate pushes a new object, 0 when an exception is pending.
func (e *emitter) allocate(k *Class, i int32, keep int) {
	c := e.c
	slow := func() {
		e.aside(i, keep)
		c.Get(tpArg)
		c.Int(int32(k.Index))
		c.With(w.Call, hostNew)
		e.close()
	}
	cell, next, end, ok := heap.CacheOffsets(k.Size)
	if !ok {
		slow()
		return
	}
	c.Get(tpArg)
	c.Mem(w.I32Load, tpCache+next)
	c.Tee(e.t[0])
	c.Int(int32(cell))
	c.Op(w.I32Add)
	c.Tee(e.t[1])
	c.Get(tpArg)
	c.Mem(w.I32Load, tpCache+end)
	c.Op(w.I32LeU)
	c.Begin(w.If, w.I32)
	c.Get(tpArg)
	c.Get(e.t[1])
	c.Mem(w.I32Store, tpCache+next)
	c.Get(e.t[0])
	c.Int(int32(k.Index))
	c.Mem(w.I32Store, 0)
	c.Get(e.t[0])
	c.Op(w.Else)
	c.Seldom()
	slow()
	c.Op(w.End)
}

// array pushes a new array whose length is the operand at d, 0 when an exception is pending.
func (e *emitter) array(k *Class, i int32, d int) {
	c := e.c
	// Short ones come from the runs as objects do. The table at sizesAt has the size of the cell and the place in the cache for each size.
	c.Get(e.operand(d, kindInt))
	c.Int(int32(heap.MaxSmall-k.First-8) >> k.Shift)
	c.Op(w.I32LtU)
	c.Begin(w.If, w.I32)
	c.Get(tpArg)
	c.Get(e.operand(d, kindInt))
	if k.Shift > 0 {
		c.Int(int32(k.Shift))
		c.Op(w.I32Shl)
	}
	c.Int(int32(k.First) + 7)
	c.Op(w.I32Add)
	c.Int(3)
	c.Op(w.I32ShrU)
	c.Int(2)
	c.Op(w.I32Shl)
	c.Mem(w.I32Load, sizesAt)
	c.Tee(e.t[2])
	c.Int(0xffff)
	c.Op(w.I32And, w.I32Add)
	c.Tee(e.t[3]) // the thread and the place of the run in its cache
	c.Mem(w.I32Load, tpCache)
	c.Tee(e.t[0])
	c.Get(e.t[2])
	c.Int(16)
	c.Op(w.I32ShrU, w.I32Add)
	c.Tee(e.t[1])
	c.Get(e.t[3])
	c.Mem(w.I32Load, tpCache+heap.CacheEnds)
	c.Op(w.I32LeU)
	c.Begin(w.If, w.I32)
	c.Get(e.t[3])
	c.Get(e.t[1])
	c.Mem(w.I32Store, tpCache)
	c.Get(e.t[0])
	c.Get(e.operand(d, kindInt))
	c.Mem(w.I32Store, 8)
	c.Get(e.t[0])
	c.Int(int32(k.Index))
	c.Mem(w.I32Store, 0)
	c.Get(e.t[0])
	c.Op(w.Else)
	c.Int(0)
	c.Op(w.End, w.Else)
	c.Int(0)
	c.Op(w.End)
	c.Tee(e.t[0])
	c.Op(w.I32Eqz)
	c.Begin(w.If, w.I32)
	c.Seldom()
	e.aside(i, d)
	c.Get(tpArg)
	c.Int(int32(k.Index))
	c.Get(e.operand(d, kindInt))
	c.With(w.Call, hostNewArray)
	e.close()
	c.Op(w.Else)
	c.Get(e.t[0])
	c.Op(w.End)
}
