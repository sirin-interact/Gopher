package vm

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/roma/classfile"
	op "github.com/sirin-interact/gopher/roma/opcode"
	w "github.com/sirin-interact/gopher/roma/wasm"
)

// A method that is called can become part of its caller. Its emitter has a parent then, and writes into the same function. Its frame lies
// behind that of the parent, at a fixed distance from fp, but only gets its header when somebody may look: before calls, and when something
// throws. Everywhere else tpSP is the end of the frame of the outermost method.

const (
	inlineForm   = 400  // for the code of method handles, most of which goes away
	inlineBudget = 500  // for everything in one function
	inlineForms  = 3000 // the same for the code of method handles
	inlineDepth  = 9    // without that code
	inlineAgain  = 12   // times that the same code of method handles may be inside of itself
	tiny         = 12   // bytes of code that are never more than a call
	inlineFrame  = 8192 // bytes of frames in one function. Less than reserve, as only the outermost method looks at the limit
)

// inlineBytes is how much bytecode a method may have to be put into others, by the number of methods around it.
var inlineBytes = [...]int{160, 120, 90, 60}

// function is what the emitters of one function of WebAssembly share.
type function struct {
	vm     *VM
	mod    *w.Module
	c      *w.Code
	osr    bool
	root   *emitter
	fp     uint32
	labels []label
	t      [5]uint32 // for passing values around
	tl     uint32
	values int32 // numbers of values that were given away
	budget int   // bytecode that may still be put in
	forms  int   // the same for the code of method handles
}

// site is the call that an emitter stands for.
type site struct {
	b    *block
	i    int32
	base int // the first argument in the operands of the parent
}

// depthOf counts the methods around this one.
func (e *emitter) depthOf() int {
	n := 0
	for p := e; p.parent != nil; p = p.parent {
		if !p.m.form() {
			n++
		}
	}
	return n
}

// form reports whether a method is code that the library has made for method handles, or helps such code.
func (m *Method) form() bool { return strings.HasPrefix(m.Class.Name, "java/lang/invoke/") }

// end is the distance from fp to the end of the frame.
func (e *emitter) end() uint32 { return e.base + e.size }

// setSP writes the end of the frames.
func (e *emitter) setSP(off uint32) {
	e.c.Get(tpArg)
	e.c.Get(e.fp)
	if off != 0 {
		e.c.Int(int32(off))
		e.c.Op(w.I32Add)
	}
	e.c.Mem(w.I32Store, tpSP)
}

// record writes what the frame has to say about the word i, and the frames of the parents. keep is the number of operands that are needed later.
func (e *emitter) record(i int32, keep int) {
	if e.parent != nil {
		old := slices.Clone(e.parent.fs.slots)
		e.parent.record(e.site.i, e.site.base)
		e.parent.fs.slots = old // it is only written on this way
	}
	c := e.c
	c.Get(e.fp)
	c.Int(i)
	c.Mem(w.I32Store, e.base+framePC)
	if e.parent != nil {
		c.Get(e.fp)
		c.Long(int64(e.m.ID) | int64(e.size)<<32)
		c.Mem(w.I64Store, e.base+frameID)
	}
	live := e.live[i-e.f.blocks[e.f.at[i]].start]
	for k, x := range e.s.locals {
		if x == kindRef && live[k/64]>>(k%64)&1 != 0 && e.fs.slots[k] != e.fs.vals[k] {
			e.spill(k, x)
			e.fs.slots[k] = e.fs.vals[k]
		}
	}
	for d, x := range e.s.stack[:min(keep, len(e.s.stack))] {
		if p := int(e.m.Locals) + d; x == kindRef && e.fs.slots[p] != e.fs.vals[p] {
			e.spill(p, x)
			e.fs.slots[p] = e.fs.vals[p]
		}
	}
}

// before prepares for something that may collect garbage, throw, or look at the frames. close has to follow.
func (e *emitter) before(i int32, keep int) {
	e.record(i, keep)
	if e.parent != nil {
		e.setSP(e.end())
	}
}

// aside is before for code that is not always reached.
func (e *emitter) aside(i int32, keep int) {
	old := slices.Clone(e.fs.slots)
	e.before(i, keep)
	e.fs.slots = old
}

// close takes the frames of methods inside of this function away again.
func (e *emitter) close() {
	if e.parent != nil {
		e.setSP(e.root.size)
	}
}

// plan looks at a method that could become a part of this one. Nil means that it is called.
func (e *emitter) plan(m *Method, k *call) (p *emitter) {
	why := "it has no code yet"
	if t := e.vm.Trace; t != nil {
		defer func() {
			if p == nil {
				t(fmt.Sprintf("call %s in %s in %s: %s", m, e.m, e.root.m, why))
			}
		}()
	}
	c := m.code.Load()
	if c == nil || !compilable(m) {
		return nil
	}
	n, most, budget := len(m.Info.Bytecode()), 50, e.budget
	if j := &e.vm.jit; n > tiny && !e.vm.Options.Eager && (k.cold || !m.form() && m.slot.Load() == 0 && m.calls < j.warm/4) {
		why = "it seldom runs"
		return nil
	}
	if d := e.depthOf(); d < len(inlineBytes) {
		most = inlineBytes[d]
	}
	if m.form() {
		budget = e.forms
		handle := k.appendix != 0
		for d := k.base; d < k.base+k.slots; d++ {
			handle = handle || e.object(d) != 0
		}
		if handle {
			most = inlineForm // a handle that is known makes most of the code go away
		}
	}
	if m.Info.ForceInline {
		most, budget = inlineForm, e.forms
	}
	why = fmt.Sprintf("size %d of %d, budget %d, depth %d", n, most, budget, e.depthOf())
	if n > most || budget < n || e.depthOf() >= inlineDepth {
		return nil
	}
	why = "recursion, frames or shape"
	again := 0
	if m.form() && most == inlineForm { // with another handle it is other code
		again = inlineAgain
	}
	for p := e; p != nil; p = p.parent {
		if p.m == m {
			if again--; again < 0 {
				return nil
			}
		}
	}
	size := frameSize(m)
	if e.end()+size > inlineFrame {
		return nil
	}
	f, err := analyse(m, c, -1)
	if err != nil {
		return nil
	}
	nodes, err := f.structure()
	if err != nil {
		return nil
	}
	m.tune().know(f.contexts)
	_, ret := splitShape(m.shape())
	p = &emitter{function: e.function, m: m, f: f, nodes: nodes, ret: ret, vars: map[int]uint32{}, base: e.end(), size: size, parent: e}
	p.room(e.fs)
	return p
}

// embed writes the code of a method in place of a call, with its result. It reports whether the method ever returns.
func (e *emitter) embed(k *emitter, b *block, i int32, base int, appendix Ref) bool {
	c := e.c
	if n := len(k.m.Info.Bytecode()); k.m.form() || k.m.Info.ForceInline {
		e.forms -= n
	} else {
		e.budget -= n
	}
	k.site = site{b, i, base}
	params, _ := splitShape(k.m.shape())
	at, to := base, 0
	for j, p := range params {
		if j == len(params)-1 && appendix != 0 {
			c.Int(int32(appendix))
			k.fs.of[k.fs.vals[to]] = e.objectFact(appendix)
		} else {
			e.get(at)
			k.fs.vals[to] = e.fs.vals[e.place(at)]
		}
		c.Set(k.local(to, p))
		n := 1
		if wide(p) {
			n = 2
		}
		at, to = at+n, to+n
	}
	k.arguments()
	k.enterMonitor()
	if k.ret != kindNone {
		e.operand(base, k.ret)
	}
	c.Begin(w.Block, w.Void)
	e.labels = append(e.labels, label{k, leaveNode, false})
	k.tree(k.f.entry)
	e.labels = e.labels[:len(e.labels)-1]
	c.Op(w.Unreachable, w.End)
	if k.fuse != nil { // each way has gone on already
		return false
	}
	if k.exit == nil { // it always throws
		c.Op(w.Unreachable)
		return false
	}
	e.fs.of, e.fs.pairs = k.exit.of, k.exit.pairs
	e.pass(e.place(base), k.exit.vals[0])
	return true
}

// leaves notes what is known when a method inside of another returns a value.
func (e *emitter) leaves(v int32) {
	f := e.known([]int32{v})
	f.vals, f.slots = []int32{v}, []int32{0}
	if e.exit == nil {
		e.exit = f
	} else {
		e.meet(e.exit, f)
	}
}

// constant returns the value of a field when it cannot change any more, and remembers it for the collector.
func (e *emitter) constant(f *Field, at uint32) (uint64, bool) {
	vm := e.vm
	if f.Access&AccFinal == 0 && !f.Info.Stable {
		return 0, false
	}
	var v uint64
	switch kindOf(f.Desc) {
	case kindRef:
		if v = uint64(*(*uint32)(vm.at(at))); v == 0 { // it may just not be written yet
			return 0, false
		}
		vm.jit.keep(Ref(v))
	case kindLong, kindDouble:
		v = *(*uint64)(vm.at(at))
	case kindFloat:
		v = uint64(*(*uint32)(vm.at(at)))
	default:
		switch f.Desc {
		case "Z", "B":
			v = uint64(uint32(int32(*(*int8)(vm.at(at)))))
		case "S":
			v = uint64(uint32(int32(*(*int16)(vm.at(at)))))
		case "C":
			v = uint64(*(*uint16)(vm.at(at)))
		default:
			v = uint64(*(*uint32)(vm.at(at)))
		}
	}
	if v == 0 && !(f.Static() && !f.Info.Stable) && !(f.Access&AccFinal != 0 && strings.HasPrefix(f.Class.Name, "java/lang/invoke/")) {
		return 0, false
	}
	return v, true
}

// trusted says whether nobody writes the final fields of the objects of a class, not even by reflection.
func trusted(c *Class) bool {
	return strings.HasPrefix(c.Name, "java/lang/invoke/") || c.Hidden || c.Super != nil && c.Super.Name == "java/lang/Record"
}

// push writes a constant of a kind.
func (e *emitter) push(k byte, v uint64) {
	switch k {
	case kindLong:
		e.c.Long(int64(v))
	case kindFloat:
		e.c.Float(uint32(v))
	case kindDouble:
		e.c.Double(v)
	default:
		e.c.Int(int32(v))
	}
}

// How a call finds the method.
const (
	callMethod  = iota // call.m
	callVirtual        // the place call.index in the vtable of the receiver
	callIface          // the interface method with the ID call.index
	callForm           // the code of the method handle that is the receiver
	callMember         // what the last argument, a MemberName, says
	callSlow           // Go decides
)

type call struct {
	how      int
	m        *Method // for callMethod the target, for callSlow what Go is asked for
	index    uint32
	guess    *Method // what it probably is
	class    *Class  // for this class of the receiver
	kinds    []byte
	ret      byte
	base     int
	slots    int
	appendix Ref
	null     bool // whether the receiver has to be looked at
	cold     bool // it has not run while the method was interpreted
}

func (e *emitter) invoke(b *block, i int32, word uint64) {
	in := &e.f.insts[i]
	arg := uint32(word >> 32)
	_, _, desc := e.m.Class.File.Pool.Ref(uint16(in.A))
	params, r := classfile.Params(desc)
	k := &call{ret: kindOf(r), slots: classfile.ArgSlots(desc)}
	if in.Op != op.Invokestatic && in.Op != op.Invokedynamic {
		k.slots++
		k.kinds = append(k.kinds, kindRef)
	}
	for _, p := range params {
		k.kinds = append(k.kinds, kindOf(p))
	}
	k.base = len(e.s.stack) - k.slots
	k.cold = e.f.code.cold(i)
	e.low = k.base
	seen := func() *Class {
		if p := e.f.code.Seen.Load(); p != nil && (*p)[i] != 0 {
			return e.vm.Class((*p)[i])
		}
		return nil
	}
	switch uint16(word) {
	case qInvokeDirect:
		k.m = e.vm.Method(arg)
	case qInvokeSpecial:
		k.m, k.null = e.vm.Method(arg), true
	case qInvokeHandle:
		s := (*e.vm.sites.Load())[arg]
		k.m, k.appendix = s.M, s.Appendix
	case qInvokeVirtual:
		k.how, k.index, k.null = callVirtual, arg, true
		if c := seen(); c != nil && int(arg) < len(c.VTable) {
			k.class, k.guess = c, c.VTable[arg]
		}
	case qInvokeIface:
		k.how, k.index, k.null = callIface, arg, true
		if c := seen(); c != nil {
			k.class, k.guess = c, c.Interface(arg)
		}
	default:
		e.resume(i, false)
		return
	}
	e.call(b, i, k)
}

// resolve turns calls through method handles that are known into calls of what they stand for.
func (e *emitter) resolve(k *call) {
	vm := e.vm
	w := &vm.Well
	known := func(slot int, class string) Ref {
		r := e.object(k.base + slot)
		if r != 0 { // on a way that is never taken it may be something else
			for c := vm.ClassOf(r); c != nil; c = c.Super {
				if c.Name == class && c.Loader.Object == 0 {
					return r
				}
			}
		}
		return 0
	}
	target := func(name Ref) *Method {
		id := uint32(vm.Int(name, w.MemberTarget))
		if id == 0 {
			return nil
		}
		m := vm.Method(id)
		if m.Static() && m.Class.state.Load() != Initialised {
			return nil
		}
		return m
	}
	if f := e.about(k.base); f.class != nil { // the class of the receiver is known
		switch k.how {
		case callVirtual:
			if int(k.index) < len(f.class.VTable) {
				k.how, k.m = callMethod, f.class.VTable[k.index]
			}
		case callIface:
			if m := f.class.Interface(k.index); m != nil {
				k.how, k.m = callMethod, m
			}
		}
	}
	for k.how == callMethod && k.m.Intrinsic != 0 {
		switch k.m.Intrinsic {
		case invokeBasic:
			k.null = true
			h := known(0, "java/lang/invoke/MethodHandle")
			if h == 0 {
				k.how = callForm
				return
			}
			form := vm.Ref(h, w.HandleForm)
			if form == 0 {
				k.how = callForm
				return
			}
			entry := vm.Ref(form, w.FormEntry)
			var m *Method
			if entry != 0 {
				m = target(entry)
			}
			if m == nil {
				k.how = callForm
				return
			}
			k.m, k.null = m, false
		case linkToStatic, linkToSpecial, linkToVirtual, linkToInterface:
			k.null = k.m.Intrinsic != linkToStatic
			name := known(k.slots-1, "java/lang/invoke/MemberName")
			if name == 0 {
				if k.how = callMember; k.m.Intrinsic == linkToInterface {
					k.how = callSlow
				}
				return
			}
			m := target(name)
			if m == nil {
				k.how = callSlow
				return
			}
			virtual := k.m.Intrinsic == linkToVirtual && vm.Int(name, w.MemberVIndex) >= 0 && (m.Access|m.Class.Access)&AccFinal == 0
			iface := k.m.Intrinsic == linkToInterface && m.Class.IsInterface() && m.Access&AccPrivate == 0
			if k.m.Intrinsic == linkToInterface && !iface {
				k.how = callSlow
				return
			}
			k.kinds, k.slots = k.kinds[:len(k.kinds)-1], k.slots-1
			k.m = m
			if virtual {
				k.how, k.index = callVirtual, uint32(vm.Int(name, w.MemberVIndex))
				if !m.Abstract() {
					k.guess = m
				}
			} else if iface {
				k.how, k.index = callIface, m.ID
			}
		default:
			k.how = callSlow
			return
		}
	}
}

// call writes a call with everything behind it.
func (e *emitter) call(b *block, i int32, k *call) {
	c := e.c
	e.resolve(k)
	if k.null {
		e.null(b, i, k.base)
	}
	if k.how == callMethod {
		if k.m.Class.Loader.Object == 0 && k.appendix == 0 {
			name := k.m.Class.Name + "." + k.m.Name + k.m.Desc
			if f := intrinsics[name]; f != nil {
				if e.expand(f, b, i, k) {
					return
				}
			}
		}
		if p := e.plan(k.m, k); p != nil {
			if e.fusable(b, i, k) {
				e.fused(b, i, func(f *fuse) {
					p.fuse = f
					e.embed(p, b, i, k.base, k.appendix)
				})
				return
			}
			e.dead = !e.embed(p, b, i, k.base, k.appendix)
			return
		}
		e.real(b, i, k, false)
		return
	}
	if g := k.guess; g != nil && g.Access&AccNative != 0 && k.class != nil && g.Class.Loader.Object == 0 {
		if f := intrinsics["java/lang/Object.hashCode()I"]; g.Name == "hashCode" && g.Class.Name == "java/lang/Object" {
			c.Get(e.operand(k.base, kindRef))
			c.Mem(w.I32Load, 0)
			c.Int(int32(k.class.Index))
			c.Op(w.I32Eq)
			c.Begin(w.If, w.Void)
			e.labels = append(e.labels, label{nil, 0, false})
			e.expand(f, b, i, k)
			c.Op(w.Else)
			e.real(b, i, k, true)
			e.labels = e.labels[:len(e.labels)-1]
			c.Op(w.End)
			return
		}
	}
	if k.guess != nil && k.guess.Access&(AccAbstract|AccNative) == 0 {
		if p := e.plan(k.guess, k); p != nil {
			// Who inherits the method runs it as well: then its code is compared, otherwise the class.
			slot, slotless := k.guess.slot.Load(), true
			if k.how == callVirtual && slot != 0 && (k.class == nil || k.class != k.guess.Class) {
				if k.class != nil { // most often it is this one, which is less to look at
					c.Get(e.operand(k.base, kindRef))
					c.Mem(w.I32Load, 0)
					c.Int(int32(k.class.Index))
					c.Op(w.I32Eq)
					c.Begin(w.If, w.I32)
					c.Int(1)
					c.Op(w.Else)
				}
				e.vslot(k)
				c.Int(int32(slot))
				c.Op(w.I32Eq)
				if k.class != nil {
					c.Op(w.End)
				}
				slotless = false
			} else if k.class != nil {
				c.Get(e.operand(k.base, kindRef))
				c.Mem(w.I32Load, 0)
				c.Int(int32(k.class.Index))
				c.Op(w.I32Eq)
			} else {
				e.real(b, i, k, false)
				return
			}
			if e.fusable(b, i, k) {
				guard := c.Local(w.I32)
				c.Set(guard)
				e.fused(b, i, func(f *fuse) {
					c.Get(guard)
					c.Begin(w.If, w.Void)
					e.labels = append(e.labels, label{nil, 0, false})
					other := e.copied()
					if k.class != nil && slotless {
						e.learn(k.base, func(f *fact) { f.class = k.class })
						p.fs.of = maps.Clone(e.fs.of)
					}
					p.fuse = f
					e.embed(p, b, i, k.base, k.appendix)
					c.Op(w.Else)
					e.fs, e.gives = other, nil
					e.real(b, i, k, true)
					at := e.place(k.base)
					e.fs.vals[at], e.fs.slots[at] = e.fresh(), 0
					f.add(e, e, func() { c.Get(e.operand(k.base, kindInt)) }, fact{})
					e.labels = e.labels[:len(e.labels)-1]
					c.Op(w.End)
				})
				return
			}
			c.Begin(w.If, w.Void)
			e.labels = append(e.labels, label{nil, 0, false})
			other := e.copied()
			at := e.place(k.base)
			var guessed *facts
			if k.class != nil && slotless {
				e.learn(k.base, func(f *fact) { f.class = k.class })
				p.fs.of = maps.Clone(e.fs.of)
			}
			if e.embed(p, b, i, k.base, k.appendix) {
				guessed = e.fs
				guessed.vals[at], guessed.slots[at] = e.gives[len(e.gives)-1].v, 0
			}
			c.Op(w.Else)
			e.fs, e.gives = other, nil
			e.real(b, i, k, true)
			if e.fs.vals[at], e.fs.slots[at] = e.fresh(), 0; guessed != nil {
				e.meet(e.fs, guessed)
			}
			e.pass(at, e.fs.vals[at])
			e.labels = e.labels[:len(e.labels)-1]
			c.Op(w.End)
			return
		}
	}
	e.real(b, i, k, false)
}

func (e *emitter) expand(f func(*emitter, *block, int32, int) bool, b *block, i int32, k *call) bool {
	if !f(e, b, i, k.base) {
		return false
	}
	if k.ret != kindNone {
		e.c.Set(e.operand(k.base, k.ret))
	}
	return true
}

// vslot pushes the slot of the method at a place in the vtable of the receiver.
func (e *emitter) vslot(k *call) {
	c := e.c
	c.Get(e.operand(k.base, kindRef))
	c.Mem(w.I32Load, 0)
	c.Int(2)
	c.Op(w.I32Shl)
	c.Mem(w.I32Load, vtablesAt)
	c.Mem(w.I32Load, displaySize+k.index*4)
}

// real calls a function of WebAssembly, or Go when there is none. aside says that this code is not always reached.
func (e *emitter) real(b *block, i int32, k *call, aside bool) {
	c := e.c
	old := slices.Clone(e.fs.slots)
	e.before(i, k.base)
	if aside {
		defer func() { e.fs.slots = old }()
	}
	if k.ret != kindNone {
		e.operand(k.base, k.ret)
	}
	set := func() {
		if k.ret != kindNone {
			c.Set(e.operand(k.base, k.ret))
		}
	}
	args := func(kinds []byte) {
		c.Get(tpArg)
		at := k.base
		for _, x := range kinds {
			e.get(at)
			if at++; wide(x) {
				at++
			}
		}
		if k.appendix != 0 {
			c.Int(int32(k.appendix))
		}
	}
	addr := func() {
		c.Get(e.fp)
		c.Int(int32(e.end()))
		c.Op(w.I32Add)
	}
	slow := func() {
		at := k.base
		for _, x := range k.kinds { // into the slots of the interpreter, behind our frame
			e.put(e.fp, e.end()+uint32(at-k.base)*8, e.operand(at, x), x)
			if at++; wide(x) {
				at++
			}
		}
		if k.appendix != 0 {
			c.Get(e.fp)
			c.Long(int64(k.appendix))
			c.Mem(w.I64Store, e.end()+uint32(k.slots)*8)
		}
		c.Get(tpArg)
		switch k.how {
		case callVirtual, callIface:
			c.Get(e.operand(k.base, kindRef))
			c.Mem(w.I32Load, 0)
			c.Int(int32(k.index))
			addr()
			c.With(w.Call, map[bool]uint32{true: hostVirtual, false: hostInterface}[k.how == callVirtual])
		default:
			c.Int(int32(k.m.ID))
			addr()
			c.With(w.Call, hostCall)
		}
		if k.ret != kindNone {
			c.Get(e.fp)
			c.Mem(loads[k.ret], e.end())
		}
		set()
	}
	all := k.kinds
	if k.appendix != 0 {
		all = append(slices.Clone(all), kindRef)
	}
	typed := func(kinds []byte) uint32 { return shapeType(e.mod, string(append(slices.Clone(kinds), '>', k.ret))) }
	indirect := func(typ uint32, kinds []byte) { // the slot is on the stack
		slot := e.t[4]
		c.Tee(slot)
		c.Begin(w.If, w.Void)
		args(kinds)
		c.Get(slot)
		c.Indirect(typ)
		set()
		c.Op(w.Else)
		c.Seldom()
		slow()
		c.Op(w.End)
	}
	slotOf := func(name func()) { // of the method that a MemberName stands for
		name()
		c.Mem(w.I32Load, e.vm.Well.MemberTarget)
		c.Int(2)
		c.Op(w.I32Shl)
		c.Mem(w.I32Load, slotsAt)
	}
	switch k.how {
	case callSlow:
		slow()
	case callMethod:
		switch {
		case k.m.Access&(AccNative|AccAbstract) != 0:
			slow()
		case k.m == e.root.m && !e.osr: // itself
			args(k.kinds)
			c.With(w.Call, hostCount)
			set()
		case k.m.slot.Load() != 0:
			args(k.kinds)
			c.Int(int32(k.m.slot.Load()))
			c.Indirect(typed(all))
			set()
		default:
			c.Int(0)
			c.Mem(w.I32Load, slotsAt+k.m.ID*4)
			indirect(typed(all), k.kinds)
		}
	case callForm: // through the code of the form of the handle
		slotOf(func() {
			c.Get(e.operand(k.base, kindRef))
			c.Mem(w.I32Load, e.vm.Well.HandleForm)
			c.Mem(w.I32Load, e.vm.Well.FormEntry)
		})
		indirect(typed(all), k.kinds)
	case callMember: // the last argument names the method
		member := e.operand(k.base+k.slots-1, kindRef)
		if k.m.Intrinsic == linkToVirtual { // the place in the vtable, or below 0 when the method itself is meant
			c.Get(member)
			c.Mem(w.I32Load, e.vm.Well.MemberVIndex)
			c.Tee(e.t[0])
			c.Int(0)
			c.Op(w.I32GeS)
			c.Begin(w.If, w.I32)
			c.Get(e.operand(k.base, kindRef))
			c.Mem(w.I32Load, 0)
			c.Int(2)
			c.Op(w.I32Shl)
			c.Mem(w.I32Load, vtablesAt)
			c.Get(e.t[0])
			c.Int(2)
			c.Op(w.I32Shl, w.I32Add)
			c.Mem(w.I32Load, displaySize)
			c.Op(w.Else)
			slotOf(func() { c.Get(member) })
			c.Op(w.End)
		} else {
			slotOf(func() { c.Get(member) })
		}
		n := len(k.kinds) - 1
		indirect(typed(k.kinds[:n]), k.kinds[:n])
	case callVirtual:
		e.vslot(k)
		indirect(typed(all), k.kinds)
	case callIface: // a table of what was called on which class
		c.Get(e.operand(k.base, kindRef))
		c.Mem(w.I32Load, 0)
		c.Tee(e.t[2])
		c.Int(31)
		c.Op(w.I32Mul)
		c.Int(int32(k.index))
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
		c.Long(int64(k.index))
		c.Op(w.I64Or, w.I64Eq)
		c.Begin(w.If, w.I32)
		c.Get(e.tl)
		c.Op(w.I32WrapI64)
		c.Int(0xffffff)
		c.Op(w.I32And, w.Else)
		c.Get(tpArg)
		c.Get(e.t[2])
		c.Int(int32(k.index))
		c.With(w.Call, hostSlot)
		c.Op(w.End)
		indirect(typed(all), k.kinds)
	}
	e.close()
	e.check(b)
}

// enterMonitor locks what a synchronized method locks. Its object stays in the frame behind the operands, so that it is not collected even
// when the method does not need it any more.
func (e *emitter) enterMonitor() {
	if !e.m.Synchronized() || e.parent == nil && e.osr { // who calls the code of a loop unlocks
		return
	}
	c := e.c
	e.locked = c.Local(w.I32)
	if e.m.Static() {
		c.Int(int32(e.m.Class.Mirror))
	} else {
		c.Get(e.local(0, kindRef))
	}
	c.Set(e.locked)
	c.Get(e.fp)
	c.Get(e.locked)
	c.Mem(w.I32Store, e.base+frameRefs+4*(uint32(e.m.Locals)+uint32(e.m.Stack)))
	e.lock(e.locked, func() {
		e.s, e.live = e.f.blocks[e.f.entry].in, [][]uint64{e.f.blocks[e.f.entry].live}
		e.aside(0, 0)
	}, nil)
}

// leaveMonitor is its opposite. An exception may be pending.
func (e *emitter) leaveMonitor() {
	if e.locked == 0 {
		return
	}
	e.unlock(e.locked, func() {
		if e.parent != nil {
			e.setSP(e.end())
		}
	}, nil)
}

// lock enters the monitor of the object in a local of the function. ready and after are for the way through Go.
func (e *emitter) lock(o uint32, ready, after func()) {
	c := e.c
	c.Get(o)
	c.Int(0)
	c.Get(tpArg)
	c.Mem(w.I32Load, tpNumber)
	c.Int(wordThread)
	c.Op(w.I32Shl)
	c.Atomic(w.AtomicI32CAS, 4)
	e.branchIf(func() {
		ready()
		c.Get(tpArg)
		c.Get(o)
		c.With(w.Call, hostLock)
		e.close()
		if after != nil {
			after()
		}
	})
}

func (e *emitter) unlock(o uint32, ready, after func()) {
	c := e.c
	c.Get(o)
	c.Get(tpArg)
	c.Mem(w.I32Load, tpNumber)
	c.Int(wordThread)
	c.Op(w.I32Shl)
	c.Tee(e.t[0])
	c.Int(0)
	c.Atomic(w.AtomicI32CAS, 4)
	c.Get(e.t[0])
	c.Op(w.I32Ne)
	e.branchIf(func() {
		ready()
		c.Get(tpArg)
		c.Get(o)
		c.With(w.Call, hostUnlock)
		e.close()
		if after != nil {
			after()
		}
	})
}
