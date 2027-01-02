package vm

import (
	op "github.com/sirin-interact/gopher/roma/opcode"
	w "github.com/sirin-interact/gopher/roma/wasm"
)

// wrapped are native methods that are often called through a table or a method handle, where the compiler does not see them. They get a
// function of their own with what the compiler puts in the place of a direct call.
var wrapped = map[string]bool{
	"java/lang/Object.hashCode()I":                                                   true,
	"java/lang/Object.getClass()Ljava/lang/Class;":                                   true,
	"java/lang/Object.clone()Ljava/lang/Object;":                                     true,
	"java/lang/Class.isInstance(Ljava/lang/Object;)Z":                                true,
	"java/lang/Class.isAssignableFrom(Ljava/lang/Class;)Z":                           true,
	"java/lang/System.identityHashCode(Ljava/lang/Object;)I":                         true,
	"jdk/internal/misc/Unsafe.allocateInstance(Ljava/lang/Class;)Ljava/lang/Object;": true,
}

// wanted asks for the function of a native method that was called often.
func (j *jit) wanted(m *Method) {
	if m.Class.Loader.Object == 0 && wrapped[m.Class.Name+"."+m.Name+m.Desc] {
		j.want(m, -1)
	}
}

// wrap is compile for these.
func (vm *VM) wrap(mod *w.Module, m *Method) (uint32, error) {
	shape := m.shape()
	params, ret := splitShape(shape)
	n := int(m.Args) + 2
	b := &block{end: 1, in: state{locals: make([]byte, n)}, live: make([]uint64, n/64+1)}
	f := &flow{m: m, code: &Code{Words: make([]uint64, 1), PCs: make([]int32, 1)}, insts: []op.Inst{{Op: op.Nop, Len: 1}}, blocks: []*block{b}, at: []int32{0}, contexts: [][]int32{nil}, given: []bool{false}}
	m.tune().contexts.Store(&f.contexts)
	e := &emitter{function: &function{vm: vm, mod: mod}, m: m, f: f, nodes: f.blocks, ret: ret, vars: map[int]uint32{}, size: (frameRefs + 4*uint32(n) + 7) &^ 7}
	e.root = e
	e.incoming = map[int32]*facts{}
	e.fs = &facts{vals: make([]int32, n), slots: make([]int32, n), of: map[int32]fact{}, pairs: map[[2]int32]bool{}}
	for i := range e.fs.vals {
		e.fs.vals[i] = e.fresh()
	}
	if !m.Static() {
		e.fs.of[e.fs.vals[0]] = fact{nonnull: true}
	}
	e.c = w.NewCode(len(params) + 1)
	e.fp = e.c.Local(w.I32)
	for i := range e.t {
		e.t[i] = e.c.Local(w.I32)
	}
	e.tl = e.c.Local(w.I64)
	e.prologue(params)
	e.s, e.live = state{locals: b.in.locals, stack: params}, [][]uint64{b.live} // the arguments are the operands
	if !intrinsics[m.Class.Name+"."+m.Name+m.Desc](e, b, 0, 0) {
		return 0, errShape
	}
	e.c.Get(tpArg)
	e.c.Get(e.fp)
	e.c.Mem(w.I32Store, tpSP)
	e.c.Op(w.Return)
	return mod.Func(shapeType(mod, shape), e.c), nil
}
