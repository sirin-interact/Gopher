package vm

import (
	"slices"

	op "github.com/sirin-interact/gopher/roma/opcode"
	w "github.com/sirin-interact/gopher/roma/wasm"
)

// An instruction that makes a number only for the If behind it writes nothing: the If gets what it wants to know directly.

// compare leaves a comparison to the If that comes next. It reports false when something else does.
func (e *emitter) compare(b *block, i int32, x, y int, k byte) bool {
	if i+1 >= b.end {
		return false
	}
	if o := e.f.insts[i+1].Op; o < op.Ifeq || o > op.Ifle {
		return false
	}
	c := e.c
	value := func(d int) func() { // as it is now
		if f := e.about(d); f.known && k == kindLong {
			return func() { c.Long(int64(f.bits)) }
		}
		v := e.operand(d, k)
		return func() { c.Get(v) }
	}
	a, z := value(x), value(y)
	less := e.f.insts[i].Op == op.Fcmpl || e.f.insts[i].Op == op.Dcmpl // NaN counts as smaller
	e.compared = func(how uint8) {                                     // eq, ne, lt, ge, gt, le
		a()
		z()
		not := false
		switch {
		case k == kindLong:
			c.Op([]byte{w.I64Eq, w.I64Ne, w.I64LtS, w.I64GeS, w.I64GtS, w.I64LeS}[how])
			return
		case less && how == 2, !less && how == 3: // smaller is what is not greater or equal, and the same the other way round
			how, not = how^1, true
		case less && how == 5, !less && how == 4:
			how, not = how^1, true
		}
		if k == kindFloat {
			c.Op([]byte{w.F32Eq, w.F32Ne, w.F32Lt, w.F32Ge, w.F32Gt, w.F32Le}[how])
		} else {
			c.Op([]byte{w.F64Eq, w.F64Ne, w.F64Lt, w.F64Ge, w.F64Gt, w.F64Le}[how])
		}
		if not {
			c.Op(w.I32Eqz)
		}
	}
	return true
}

// fuse is an If that looks at the result of a method inside of another. Each return of the method goes where the If would go.
type fuse struct {
	how          uint8  // the condition, as compare has them
	taken, other *facts // what is known there
}

// fusable reports whether the next instruction is such an If.
func (e *emitter) fusable(b *block, i int32, k *call) bool {
	return k.ret == kindInt && i+1 < b.end && (e.f.insts[i+1].Op == op.Ifeq || e.f.insts[i+1].Op == op.Ifne)
}

// fused writes a call and the If behind it. body writes the call, and all its ways end in answer or add.
func (e *emitter) fused(b *block, i int32, body func(f *fuse)) {
	c, n := e.c, e.nodeNow
	s := e.s.clone()
	for k := i; k <= i+1; k++ {
		if err := e.f.effect(k, &s); err != nil {
			panic("roma: " + err.Error() + " in " + e.m.String())
		}
	}
	f := &fuse{how: e.f.insts[i+1].Op - op.Ifeq}
	c.Begin(w.Block, w.Void)
	e.labels = append(e.labels, label{e, otherNode, false})
	c.Begin(w.Block, w.Void)
	e.labels = append(e.labels, label{e, takenNode, false})
	body(f)
	c.Op(w.Unreachable)
	for k, fs := range []*facts{f.taken, f.other} {
		e.labels = e.labels[:len(e.labels)-1]
		c.Op(w.End)
		if fs == nil {
			c.Op(w.Unreachable)
			continue
		}
		e.s, e.fs = s.clone(), fs
		e.jump(n, b.next[k])
	}
	e.dead = true
}

// answer ends a method whose result the If of its caller looks at.
func (e *emitter) answer(push func(), f fact) { e.fuse.add(e, e.parent, push, f) }

// add goes to one of the two places. The value is that of in, and p has the If.
func (f *fuse) add(in, p *emitter, push func(), value fact) {
	c := in.c
	know := func(to **facts) {
		k := in.known(p.fs.vals)
		k.vals, k.slots = slices.Clone(p.fs.vals), slices.Clone(p.fs.slots)
		if *to == nil {
			*to = k
		} else {
			p.meet(*to, k)
		}
	}
	if value.known {
		if compare(f.how, int32(value.bits), 0) {
			know(&f.taken)
			c.With(w.Br, p.depth(takenNode, false))
		} else {
			know(&f.other)
			c.With(w.Br, p.depth(otherNode, false))
		}
		return
	}
	push()
	if f.how == 0 {
		c.Op(w.I32Eqz)
	}
	know(&f.taken)
	know(&f.other)
	c.With(w.BrIf, p.depth(takenNode, false))
	c.With(w.Br, p.depth(otherNode, false))
}
