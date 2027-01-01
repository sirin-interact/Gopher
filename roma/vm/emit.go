package vm

import (
	"math"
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
	throwOverflow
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

// emitter writes the function of one method.
type emitter struct {
	vm    *VM
	m     *Method
	f     *flow
	nodes []*block
	mod   *w.Module
	c     *w.Code
	osr   bool
	ret   byte

	vars   map[int]uint32 // local of the function by place and kind
	fp     uint32
	size   uint32 // of the frame
	labels []label
	dirty  []bool // references whose place in the frame is not up to date: locals, then operands
	s      state
	live   [][]uint64
	t      [5]uint32 // for passing values around
	tl     uint32
	now    int32 // the word that is being written
	dead   bool  // the rest of the block cannot be reached
}

type label struct {
	node int32 // who is behind it, -1 for one that nobody jumps to
	loop bool
}

const tpArg = 0 // the first parameter of every function

// compile adds the function of a method to a module and returns its index.
func (vm *VM) compile(mod *w.Module, m *Method, c *Code, osr int32) (uint32, error) {
	f, err := analyse(m, c, osr)
	if err != nil {
		return 0, err
	}
	nodes, err := f.structure()
	m.contexts = f.contexts // the same for each time
	if err != nil {
		return 0, err
	}
	shape := m.shape()
	params, ret := splitShape(shape)
	e := &emitter{vm: vm, m: m, f: f, nodes: nodes, mod: mod, osr: osr >= 0, ret: ret, vars: map[int]uint32{}}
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
	e.size = (frameRefs + 4*(uint32(m.Locals)+uint32(m.Stack)) + 7) &^ 7
	e.dirty = make([]bool, int(m.Locals)+int(m.Stack)+2)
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
	c.Begin(w.If, w.Void)
	e.throw(throwOverflow, nil, nil)
	e.leave()
	c.Op(w.End)
}

// leave ends the frame and returns zero or nothing, when an exception is pending.
func (e *emitter) leave() {
	c := e.c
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
		e.labels = append(e.labels, label{n, true})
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
	e.labels = append(e.labels, label{merges[0], false})
	e.within(n, merges[1:])
	e.labels = e.labels[:len(e.labels)-1]
	e.c.Op(w.End)
	e.tree(merges[0])
}

// depth of the label of a node.
func (e *emitter) depth(n int32, loop bool) uint32 {
	for i := len(e.labels) - 1; i >= 0; i-- {
		if l := e.labels[i]; l.node == n && l.loop == loop {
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
		e.c.With(w.Br, e.depth(to, false))
	default:
		e.tree(to)
	}
}

func (e *emitter) branchIf(f func()) { // the condition is on the stack
	e.c.Begin(w.If, w.Void)
	e.labels = append(e.labels, label{-1, false})
	f()
	e.labels = e.labels[:len(e.labels)-1]
	e.c.Op(w.End)
}

// safepoint lets the thread stop from time to time where a loop begins again.
func (e *emitter) safepoint(to int32) {
	c := e.c
	c.Get(tpArg)
	c.Get(tpArg)
	c.Mem(w.I32Load, tpQuantum)
	c.Int(1)
	c.Op(w.I32Sub)
	c.Tee(e.t[0])
	c.Mem(w.I32Store, tpQuantum)
	c.Get(e.t[0])
	c.Int(0)
	c.Op(w.I32LeS)
	c.Begin(w.If, w.Void)
	live := e.nodes[to].live
	for i, k := range e.s.locals {
		if k == kindRef && live[i/64]>>(i%64)&1 != 0 {
			e.spill(i, k)
		}
	}
	c.Get(tpArg)
	c.With(w.Call, hostSafepoint)
	c.Op(w.End)
}

// spill writes a reference into the frame.
func (e *emitter) spill(place int, k byte) {
	e.c.Get(e.fp)
	e.c.Get(e.v(place, k))
	e.c.Mem(w.I32Store, frameRefs+4*uint32(place))
}

// before prepares the frame for something that may collect garbage or throw: where we are, and the references that are needed behind it.
// keep is the number of operands below those that the instruction takes.
func (e *emitter) before(i int32, keep int) {
	c := e.c
	c.Get(e.fp)
	c.Int(i)
	c.Mem(w.I32Store, framePC)
	live := e.live[i-e.f.blocks[e.f.at[i]].start]
	for k, x := range e.s.locals {
		if x == kindRef && live[k/64]>>(k%64)&1 != 0 && e.dirty[k] {
			e.spill(k, x)
			e.dirty[k] = false
		}
	}
	for d, x := range e.s.stack[:keep] {
		if p := int(e.m.Locals) + d; x == kindRef && e.dirty[p] {
			e.spill(p, x)
			e.dirty[p] = false
		}
	}
}

func (e *emitter) at(i int32) { // only where we are, for what may throw but not collect
	e.c.Get(e.fp)
	e.c.Int(i)
	e.c.Mem(w.I32Store, framePC)
}

// caught goes to the handlers of the block, or leaves.
func (e *emitter) caught(b *block) {
	if b.context == 0 {
		e.leave()
		return
	}
	n := int32(len(e.f.blocks)) + b.context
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
		e.at(i)
		e.throw(what, x, y)
		e.caught(b)
	})
}

func (e *emitter) node(n int32) {
	b := e.nodes[n]
	if b.start < 0 { // a context: which handler takes the exception
		c := e.c
		c.Get(tpArg)
		c.Int(int32(e.m.ID))
		c.Int(b.context)
		c.With(w.Call, hostMatch)
		c.Set(e.t[0])
		c.Get(tpArg)
		c.Mem(w.I32Load, tpCaught)
		c.Set(e.operand(0, kindRef))
		c.Begin(w.Block, w.Void)
		e.labels = append(e.labels, label{-1, false})
		var l []uint32
		for _, h := range e.f.contexts[b.context] {
			k := e.f.at[e.f.code.Handlers[h].Target]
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
	for i := range e.dirty {
		e.dirty[i] = true
	}
	e.dead = false
	for i := b.start; i < b.end; i++ {
		before := len(e.s.stack)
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

// touched marks what the instruction has written.
func (e *emitter) touched(i int32, before int) {
	e.f.touches(i, func(k int, store bool) {
		if store {
			e.dirty[k] = true
		}
	})
	in := &e.f.insts[i]
	from := 0
	if t := fixed[in.Op]; t != "" {
		from = before - 4
	}
	for d := max(0, from); d < len(e.s.stack)+1 && int(e.m.Locals)+d < len(e.dirty); d++ {
		if d >= before-e.takes(in) {
			e.dirty[int(e.m.Locals)+d] = true
		}
	}
}

// takes is a number of slots that an instruction takes at most.
func (e *emitter) takes(in *op.Inst) int {
	if t := fixed[in.Op]; t != "" {
		return 4
	}
	if d, ok := dups[in.Op]; ok {
		return d.take
	}
	return 256
}

func (e *emitter) get(d int) { // the operand at a depth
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

// resume gives the rest of the method to the interpreter.
func (e *emitter) resume(i int32) {
	c := e.c
	for k, x := range e.s.locals {
		if _, ok := wasmTypes[x]; ok {
			e.put(e.fp, uint32(k)*8, e.local(k, x), x)
		}
	}
	for d, x := range e.s.stack {
		if _, ok := wasmTypes[x]; ok {
			e.put(e.fp, uint32(int(e.m.Locals)+d)*8, e.operand(d, x), x)
		}
	}
	c.Get(tpArg)
	c.Get(e.fp)
	c.Mem(w.I32Store, tpSP)
	c.Get(tpArg)
	c.Int(int32(e.m.ID))
	c.Int(i)
	c.Int(int32(len(e.s.stack)))
	c.Get(e.fp)
	c.With(w.Call, hostResume)
	if e.osr {
		c.Get(1)
		c.Get(e.fp)
		c.Mem(w.I64Load, 0)
		c.Mem(w.I64Store, 0)
	} else if e.ret != kindNone {
		c.Get(e.fp)
		c.Mem(loads[e.ret], 0)
	}
	c.Op(w.Return)
	e.dead = true
}

// done returns the operand at d.
func (e *emitter) done(d int, k byte) {
	c := e.c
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
	e.now = i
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
		} else {
			c.Get(e.local(p, k))
			set(d, k)
		}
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
			c.Get(e.operand(at, k))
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
			}
		}
		return
	}
	switch o := in.Op; o {
	case op.Nop:
	case op.AconstNull:
		c.Int(0)
		set(d, kindRef)
	case op.IconstM1, op.Iconst0, op.Iconst1, op.Iconst2, op.Iconst3, op.Iconst4, op.Iconst5:
		c.Int(int32(o) - op.Iconst0)
		set(d, kindInt)
	case op.Bipush, op.Sipush:
		c.Int(in.A)
		set(d, kindInt)
	case op.Lconst0, op.Lconst1:
		c.Long(int64(o) - op.Lconst0)
		set(d, kindLong)
	case op.Fconst0, op.Fconst1, op.Fconst2:
		c.Float(math.Float32bits(float32(o) - op.Fconst0))
		set(d, kindFloat)
	case op.Dconst0, op.Dconst1:
		c.Double(math.Float64bits(float64(o) - op.Dconst0))
		set(d, kindDouble)
	case op.Ldc, op.LdcW, op.Ldc2W:
		k := e.f.constantKind(uint16(in.A))
		bits := e.m.Class.File.Pool[in.A].Bits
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
				e.resume(i)
				return
			}
			c.Int(arg)
		}
		if e.m.Class.File.Pool.Tag(uint16(in.A)) == classfile.TagDynamic && k != kindRef {
			c.Op(w.Drop)
			e.resume(i)
			return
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
		if fixed[o][1] == '>' {
			e.get(d - 1)
			c.Int(0)
		} else {
			e.get(d - 2)
			e.get(d - 1)
		}
		c.Op(conditions[o])
		e.f.effect(i, s)
		after := s.clone()
		c.Begin(w.If, w.Void)
		e.labels = append(e.labels, label{-1, false})
		e.jump(n, b.next[0])
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.End)
		e.s = after
		e.jump(n, b.next[1])
		e.dead = true
	case op.Tableswitch, op.Lookupswitch:
		t := &e.f.code.Switches[arg]
		target := func(word int32) uint32 {
			k := e.f.at[word]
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
		e.caught(b)
		e.dead = true

	case op.Arraylength:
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
		if o == op.Bastore { // only the lowest bit counts in a boolean[]
			c.Int(1)
			c.Int(-1)
			e.get(d - 3)
			c.Mem(w.I32Load, 0)
			c.Int(int32(e.vm.Well.Arrays['Z'].Index))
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
		c.Atomic(w.AtomicI32Store, 12)

	case op.Getfield:
		k := kindOf(e.desc(in))
		q := uint16(word)
		if q < 256 {
			e.resume(i)
			return
		}
		e.null(b, i, d-1)
		e.get(d - 1)
		e.load(q, qGet8, qGetV8, uint32(arg))
		set(d-1, k)
	case op.Putfield:
		k := kindOf(e.desc(in))
		size := 1
		if wide(k) {
			size = 2
		}
		q := uint16(word)
		if q < 256 {
			e.resume(i)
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
			e.resume(i)
			return
		}
		c.Int(0)
		e.load(uint16(word), qGetStatic8, 0xffff, uint32(arg))
		set(d, kindOf(e.desc(in)))
	case op.Putstatic:
		k := kindOf(e.desc(in))
		size := 1
		if wide(k) {
			size = 2
		}
		if uint16(word) < 256 {
			e.resume(i)
			return
		}
		if k == kindRef {
			e.barrier(func() { c.Int(0); c.Mem(w.I32Load, uint32(arg)) })
		}
		c.Int(0)
		e.get(d - size)
		e.store(uint16(word), qPutStatic8, qPutStatic8, uint32(arg))

	case op.New:
		if uint16(word) != qNew {
			e.resume(i)
			return
		}
		e.before(i, d)
		e.allocate(e.vm.Class(uint32(arg)))
		set(d, kindRef)
		e.get2(d, kindRef)
		c.Op(w.I32Eqz)
		e.branchIf(func() { e.caught(b) })
	case op.Newarray, op.Anewarray:
		if uint16(word) != qNewArray {
			e.resume(i)
			return
		}
		e.before(i, d-1)
		c.Get(tpArg)
		c.Int(arg)
		e.get(d - 1)
		c.With(w.Call, hostNewArray)
		set(d-1, kindRef)
		e.get2(d-1, kindRef)
		c.Op(w.I32Eqz)
		e.branchIf(func() { e.caught(b) })
	case op.Multianewarray:
		k := e.m.Class.Pool[in.A].Class
		if !e.m.Class.Pool[in.A].Done.Load() {
			e.resume(i)
			return
		}
		e.before(i, d-int(in.B))
		for j := range int(in.B) {
			e.put(e.fp, e.size+uint32(j)*8, e.operand(d-int(in.B)+j, kindInt), kindInt)
		}
		c.Get(tpArg)
		c.Int(int32(k.Index))
		c.Int(in.B)
		c.Get(e.fp)
		c.Int(int32(e.size))
		c.Op(w.I32Add)
		c.With(w.Call, hostMultiArray)
		set(d-int(in.B), kindRef)
		e.check(b)
	case op.Checkcast:
		if uint16(word) != qCast {
			e.get(d - 1)
			e.branchIf(func() { e.resume(i) })
			e.dead = false
			return
		}
		e.get(d - 1)
		e.branchIf(func() {
			e.subclass(func() { e.get(d - 1); c.Mem(w.I32Load, 0) }, func() { c.Int(arg) })
			c.Op(w.I32Eqz)
			e.fail(b, i, throwCast, func() { e.get(d - 1) }, func() { c.Int(arg) })
		})
	case op.Instanceof:
		if uint16(word) != qInstance {
			e.get(d - 1)
			e.branchIf(func() { e.resume(i) })
			e.dead = false
			c.Int(0)
			set(d-1, kindInt)
			return
		}
		e.get(d - 1)
		c.Begin(w.If, w.I32)
		e.labels = append(e.labels, label{-1, false})
		e.subclass(func() { e.get(d - 1); c.Mem(w.I32Load, 0) }, func() { c.Int(arg) })
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.Else)
		c.Int(0)
		c.Op(w.End)
		set(d-1, kindInt)
	case op.Monitorenter, op.Monitorexit:
		e.before(i, d)
		c.Get(tpArg)
		e.get(d - 1)
		c.With(w.Call, map[bool]uint32{true: hostLock, false: hostUnlock}[o == op.Monitorenter])
		e.check(b)
	case op.Invokestatic, op.Invokespecial, op.Invokevirtual, op.Invokeinterface, op.Invokedynamic:
		e.invoke(b, i, word)
	default:
		e.resume(i)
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
	e.get(d)
	e.c.Op(w.I32Eqz)
	e.fail(b, i, throwNull, nil, nil)
}

// element checks an access to the array at d with the index behind it, and pushes the address without the offset of the first element.
func (e *emitter) element(b *block, i int32, d int, shift int32) {
	c := e.c
	e.null(b, i, d)
	e.get(d + 1)
	e.get(d)
	c.Mem(w.I32Load, 8)
	c.Op(w.I32GeU)
	e.fail(b, i, throwBounds, func() { e.get(d + 1) }, func() { e.get(d); c.Mem(w.I32Load, 8) })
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
		c.Atomic(w.AtomicI32Store, off)
		return
	}
	c.Mem([]byte{w.I32Store8, w.I32Store16, w.I32Store, w.I64Store}[q-plain], off)
}

// barrier records what is overwritten while the collector marks.
func (e *emitter) barrier(old func()) {
	c := e.c
	c.Int(0)
	c.Mem(w.I32Load, markingAt)
	c.Begin(w.If, w.Void)
	old()
	c.With(w.Call, hostPre)
	c.Op(w.End)
}

// subclass pushes whether the class a is the class b or below it. With the highest bit set, b is an array class and a has to fit into it.
// Answers that were yes are in a table.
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
	c.Atomic(w.AtomicI64Load, subclassAt)
	c.Get(e.tl)
	c.Op(w.I64Eq)
	c.Begin(w.If, w.I32)
	c.Int(1)
	c.Op(w.Else)
	c.Get(e.t[2])
	c.Get(e.t[3])
	c.With(w.Call, hostIs)
	c.Op(w.End, w.End)
}

// allocate pushes a new object, 0 when an exception is pending.
func (e *emitter) allocate(k *Class) {
	c := e.c
	cell, next, end, ok := heap.CacheOffsets(k.Size)
	if !ok {
		c.Get(tpArg)
		c.Int(int32(k.Index))
		c.With(w.Call, hostNew)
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
	c.Get(tpArg)
	c.Int(int32(k.Index))
	c.With(w.Call, hostNew)
	c.Op(w.End)
}

func (e *emitter) invoke(b *block, i int32, word uint64) {
	c, in := e.c, &e.f.insts[i]
	q, arg := uint16(word), uint32(word>>32)
	_, _, desc := e.m.Class.File.Pool.Ref(uint16(in.A))
	params, r := classfile.Params(desc)
	ret := kindOf(r)
	d := len(e.s.stack)
	n := classfile.ArgSlots(desc)
	if in.Op != op.Invokestatic && in.Op != op.Invokedynamic {
		n++
	}
	base := d - n
	var m *Method
	var appendix Ref
	switch q {
	case qInvokeDirect, qInvokeSpecial:
		m = e.vm.Method(arg)
	case qInvokeHandle:
		s := (*e.vm.sites.Load())[arg]
		m, appendix = s.M, s.Appendix
	case qInvokeVirtual, qInvokeIface:
	default:
		e.resume(i)
		return
	}
	kinds := make([]byte, 0, len(params)+2)
	if n > classfile.ArgSlots(desc) {
		kinds = append(kinds, kindRef)
	}
	for _, p := range params {
		kinds = append(kinds, kindOf(p))
	}
	if q != qInvokeDirect && q != qInvokeHandle || m != nil && m.Name == "invokeBasic" {
		e.null(b, i, base)
	}
	e.before(i, base)
	args := func() {
		c.Get(tpArg)
		at := base
		for _, k := range kinds {
			c.Get(e.operand(at, k))
			if at++; wide(k) {
				at++
			}
		}
		if appendix != 0 {
			c.Int(int32(appendix))
		}
	}
	spread := func() { // into the slots of the interpreter, behind our frame
		at := base
		for _, k := range kinds {
			e.put(e.fp, e.size+uint32(at-base)*8, e.operand(at, k), k)
			if at++; wide(k) {
				at++
			}
		}
		if appendix != 0 {
			c.Get(e.fp)
			c.Long(int64(appendix))
			c.Mem(w.I64Store, e.size+uint32(n)*8)
		}
	}
	addr := func() {
		c.Get(e.fp)
		c.Int(int32(e.size))
		c.Op(w.I32Add)
	}
	shape := string(append(slices.Clone(kinds), '>', ret))
	if appendix != 0 {
		shape = string(append(slices.Clone(kinds), kindRef, '>', ret))
	}
	typ := shapeType(e.mod, shape)
	result := w.Void
	if ret != kindNone {
		result = wasmTypes[ret]
	}
	slot := e.t[4]
	slow := func() {
		spread()
		switch {
		case m != nil:
			c.Get(tpArg)
			c.Int(int32(m.ID))
			addr()
			c.With(w.Call, hostCall)
		default:
			c.Get(tpArg)
			e.get2(base, kindRef)
			c.Mem(w.I32Load, 0)
			c.Int(int32(arg))
			addr()
			c.With(w.Call, map[bool]uint32{true: hostVirtual, false: hostInterface}[q == qInvokeVirtual])
		}
		if ret != kindNone {
			c.Get(e.fp)
			c.Mem(loads[ret], e.size)
		}
	}
	indirect := func() { // the slot is on the stack
		c.Tee(slot)
		c.Begin(w.If, result)
		args()
		c.Get(slot)
		c.Indirect(typ)
		c.Op(w.Else)
		slow()
		c.Op(w.End)
	}
	known := func(f func(*emitter, *block, int32, int) bool) bool {
		name := m.Class.Name + "." + m.Name + m.Desc
		if needsSpace(name) {
			e.foreign(base + 1)
			c.Begin(w.If, result)
			e.labels = append(e.labels, label{-1, false})
			slow()
			c.Op(w.Else)
			f(e, b, i, base)
			e.labels = e.labels[:len(e.labels)-1]
			c.Op(w.End)
			return true
		}
		return f(e, b, i, base)
	}
	safe := false // whether nothing can throw
	switch {
	case m != nil && m.Class.Loader.Object == 0 && appendix == 0 && intrinsics[m.Class.Name+"."+m.Name+m.Desc] != nil && known(intrinsics[m.Class.Name+"."+m.Name+m.Desc]):
		safe = true
	case m != nil && m.Intrinsic == invokeBasic: // through the code of the form of the handle
		e.get2(base, kindRef)
		c.Mem(w.I32Load, e.vm.Well.HandleForm)
		c.Mem(w.I32Load, e.vm.Well.FormEntry)
		c.Mem(w.I32Load, e.vm.Well.MemberTarget)
		c.Int(2)
		c.Op(w.I32Shl)
		c.Mem(w.I32Load, slotsAt)
		indirect()
	case m != nil && (m.Intrinsic == linkToStatic || m.Intrinsic == linkToSpecial || m.Intrinsic == linkToVirtual): // the last argument names the method
		member := e.operand(d-1, kindRef)
		if m.Intrinsic != linkToStatic {
			e.null(b, i, base)
		}
		// The place in the vtable, or below 0 when the method itself is meant.
		direct := func() {
			c.Get(member)
			c.Mem(w.I32Load, e.vm.Well.MemberTarget)
			c.Int(2)
			c.Op(w.I32Shl)
			c.Mem(w.I32Load, slotsAt)
		}
		if m.Intrinsic == linkToVirtual {
			c.Get(member)
			c.Mem(w.I32Load, e.vm.Well.MemberVIndex)
			c.Tee(e.t[0])
			c.Int(0)
			c.Op(w.I32GeS)
			c.Begin(w.If, w.I32)
			e.get2(base, kindRef)
			c.Mem(w.I32Load, 0)
			c.Int(2)
			c.Op(w.I32Shl)
			c.Mem(w.I32Load, vtablesAt)
			c.Get(e.t[0])
			c.Int(2)
			c.Op(w.I32Shl, w.I32Add)
			c.Mem(w.I32Load, 0)
			c.Op(w.Else)
			direct()
			c.Op(w.End)
		} else {
			direct()
		}
		all := kinds
		kinds = kinds[:len(kinds)-1]
		typ = shapeType(e.mod, string(append(slices.Clone(kinds), '>', ret)))
		c.Tee(slot)
		c.Begin(w.If, result)
		args()
		c.Get(slot)
		c.Indirect(typ)
		c.Op(w.Else)
		kinds = all
		slow()
		c.Op(w.End)
	case m != nil && (m.Access&(AccNative|AccAbstract) != 0 || m.Intrinsic != 0):
		slow()
	case m != nil:
		c.Int(0)
		c.Mem(w.I32Load, slotsAt+m.ID*4)
		indirect()
	case q == qInvokeVirtual:
		e.get2(base, kindRef)
		c.Mem(w.I32Load, 0)
		c.Int(2)
		c.Op(w.I32Shl)
		c.Mem(w.I32Load, vtablesAt)
		c.Mem(w.I32Load, arg*4)
		indirect()
	default: // a table of what was called on which class
		e.get2(base, kindRef)
		c.Mem(w.I32Load, 0)
		c.Tee(e.t[2])
		c.Int(31)
		c.Op(w.I32Mul)
		c.Int(int32(arg))
		c.Op(w.I32Xor)
		c.Int(ifaceEntries - 1)
		c.Op(w.I32And)
		c.Int(3)
		c.Op(w.I32Shl)
		c.Mem(w.I64Load, ifaceAt)
		c.Tee(e.tl)
		c.Long(24)
		c.Op(w.I64ShrU)
		// class<<24 | method
		c.Get(e.t[2])
		c.Op(w.I64ExtendI32U)
		c.Long(24)
		c.Op(w.I64Shl)
		c.Long(int64(arg))
		c.Op(w.I64Or, w.I64Eq)
		c.Begin(w.If, w.I32)
		c.Get(e.tl)
		c.Op(w.I32WrapI64)
		c.Int(0xffffff)
		c.Op(w.I32And, w.Else)
		c.Get(tpArg)
		c.Get(e.t[2])
		c.Int(int32(arg))
		c.With(w.Call, hostSlot)
		c.Op(w.End)
		indirect()
	}
	if ret != kindNone {
		c.Set(e.operand(base, ret))
	}
	if !safe {
		e.check(b)
	}
}
