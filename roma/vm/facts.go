package vm

import (
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/roma/classfile"
	op "github.com/sirin-interact/gopher/roma/opcode"
)

// The compiler follows values: each gets a number where it is made, and copies of it have the same one. What is known about a value is found
// out on the way through the code: where several ways meet, what all of them know is left.

// fact is what is known about a value.
type fact struct {
	known   bool // that it is always bits, which for an object is its reference
	bits    uint64
	nonnull bool
	class   *Class // exactly this one, for an object that is not null
	stable  bool   // elements of the array never change once they are not null
}

// facts is what is known at a point of the code.
type facts struct {
	vals  []int32 // the number of the value in each local and then in each operand
	slots []int32 // the number of the value that the frame has for it
	of    map[int32]fact
	pairs map[[2]int32]bool // arrays and indices that fit
}

func (e *emitter) fresh() int32 {
	e.values++
	return e.values
}

// copied is a copy of what is known here.
func (e *emitter) copied() *facts {
	f := e.known(e.fs.vals)
	f.vals, f.slots = slices.Clone(e.fs.vals), slices.Clone(e.fs.slots)
	return f
}

// known copies what is known about values that are in use: these, and those of the methods around this one.
func (e *emitter) known(vals []int32) *facts {
	f := &facts{of: make(map[int32]fact, min(len(vals)*2, len(e.fs.of))), pairs: map[[2]int32]bool{}}
	use := func(v int32) bool {
		if slices.Contains(vals, v) {
			return true
		}
		for p := e.parent; p != nil; p = p.parent {
			if slices.Contains(p.fs.vals, v) {
				return true
			}
		}
		return false
	}
	add := func(l []int32) {
		for _, v := range l {
			if a, ok := e.fs.of[v]; ok {
				f.of[v] = a
			}
		}
	}
	add(vals)
	for p := e.parent; p != nil; p = p.parent {
		add(p.fs.vals)
	}
	for p := range e.fs.pairs {
		if use(p[0]) && use(p[1]) {
			f.pairs[p] = true
		}
	}
	return f
}

// newFacts makes the beginning of a method.
func (e *emitter) newFacts(from *facts) *facts {
	n := int(e.m.Locals) + int(e.m.Stack) + 2
	f := &facts{vals: make([]int32, n), slots: make([]int32, n), of: map[int32]fact{}, pairs: map[[2]int32]bool{}}
	if from != nil {
		f.of, f.pairs = maps.Clone(from.of), maps.Clone(from.pairs)
	}
	for i := range f.vals {
		f.vals[i] = e.fresh()
	}
	return f
}

func (a fact) both(b fact) fact {
	if a == b {
		return a
	}
	r := fact{nonnull: a.nonnull && b.nonnull}
	if a.class == b.class {
		r.class = a.class
	}
	return r
}

// meet keeps in f what o knows as well.
func (e *emitter) meet(f, o *facts) {
	made := map[[2]int32]int32{}
	old := f.of
	f.of = make(map[int32]fact, len(old))
	for k, a := range old {
		if b, ok := o.of[k]; ok {
			if c := a.both(b); c != (fact{}) {
				f.of[k] = c
			}
		}
	}
	maps.DeleteFunc(f.pairs, func(k [2]int32, _ bool) bool { return !o.pairs[k] })
	for i, x := range f.vals {
		y := o.vals[i]
		if x == y {
			if f.slots[i] != o.slots[i] {
				f.slots[i] = 0
			}
			continue
		}
		k := [2]int32{x, y}
		v, ok := made[k]
		if !ok {
			v = e.fresh()
			made[k] = v
			if c := old[x].both(o.of[y]); c != (fact{}) {
				f.of[v] = c
			}
		}
		if f.vals[i] = v; f.slots[i] == x && o.slots[i] == y {
			f.slots[i] = v
		} else {
			f.slots[i] = 0
		}
	}
}

// reach says that the code goes from here to a node with a label.
func (e *emitter) reach(n int32) {
	if f := e.incoming[n]; f == nil {
		e.incoming[n] = e.copied()
	} else {
		e.meet(f, e.fs)
	}
}

// loops forgets what changes while the loop of a node goes round.
func (e *emitter) forget(n int32) {
	var walk func(n int32)
	walk = func(n int32) {
		b := e.nodes[n]
		for i := b.start; i >= 0 && i < b.end; i++ {
			e.f.touches(i, func(k int, store bool) {
				if store {
					e.fs.vals[k], e.fs.slots[k] = e.fresh(), 0
				}
			})
		}
		for _, k := range b.kids {
			walk(k)
		}
	}
	walk(n)
	for k := int(e.m.Locals); k < len(e.fs.vals); k++ {
		e.fs.vals[k], e.fs.slots[k] = e.fresh(), 0
	}
}

func (e *emitter) place(d int) int { return int(e.m.Locals) + d }

// about returns what is known about an operand.
func (e *emitter) about(d int) fact { return e.fs.of[e.fs.vals[e.place(d)]] }

// object returns an operand that is always the same object, or 0.
func (e *emitter) object(d int) Ref {
	if f := e.about(d); f.known {
		return Ref(f.bits)
	}
	return 0
}

// learn adds to what is known about an operand, and so about all its copies.
func (e *emitter) learn(d int, f func(*fact)) {
	v := e.fs.vals[e.place(d)]
	k := e.fs.of[v]
	f(&k)
	e.fs.of[v] = k
}

// declared is what a descriptor says: an array of a primitive type is of exactly this class.
func (e *emitter) declared(desc string) fact {
	if len(desc) == 2 && desc[0] == '[' {
		return fact{class: e.vm.Well.Arrays[desc[1]]}
	}
	return fact{}
}

// arguments learns what the descriptor of the method says about its parameters.
func (e *emitter) arguments() {
	params, _ := classfile.Params(e.m.Desc)
	at := 0
	if !e.m.Static() {
		at = 1
	}
	for _, p := range params {
		if f := e.declared(p); f.class != nil {
			v := e.fs.vals[at]
			k := e.fs.of[v]
			k.class = f.class
			e.fs.of[v] = k
		}
		if at++; wide(kindOf(p)) {
			at++
		}
	}
}

// given is a value that the instruction puts somewhere.
type given struct {
	place int
	v     int32
}

// give says that an operand that the instruction pushes is a new value about which something is known.
func (e *emitter) give(d int, f fact) {
	v := e.fresh()
	if f != (fact{}) {
		e.fs.of[v] = f
	}
	e.gives = append(e.gives, given{e.place(d), v})
}

// pass says that an operand or local gets a value that there is already.
func (e *emitter) pass(place int, v int32) { e.gives = append(e.gives, given{place, v}) }

func (e *emitter) objectFact(r Ref) fact {
	if r == 0 {
		return fact{known: true}
	}
	return fact{known: true, bits: uint64(r), nonnull: true, class: e.vm.ClassOf(r)}
}

// constantFact is the same for a constant of any kind.
func (e *emitter) constantFact(k byte, v uint64) fact {
	if k == kindRef {
		return e.objectFact(Ref(v))
	}
	return fact{known: true, bits: v}
}

// touched notes what the instruction has written.
func (e *emitter) touched(i int32, before int) {
	wrote := func(k int) { e.fs.vals[k], e.fs.slots[k] = e.fresh(), 0 }
	e.f.touches(i, func(k int, store bool) {
		if store {
			wrote(k)
		}
	})
	low := e.low
	if low < 0 {
		low = e.lowest(&e.f.insts[i], before)
	}
	for p := int(e.m.Locals) + max(0, low); p < len(e.fs.vals); p++ {
		wrote(p)
	}
	for _, g := range e.gives {
		e.fs.vals[g.place] = g.v
	}
}

// lowest is the first operand that an instruction takes, or the place of its result when it takes none.
func (e *emitter) lowest(in *op.Inst, before int) int {
	if _, k, store, ok := loaded(in); ok {
		if store && wide(k) {
			return before - 2
		} else if store {
			return before - 1
		}
		return before
	}
	if t := fixed[in.Op]; t != "" {
		for k := 0; t[k] != '>'; k++ {
			if before--; wide(t[k]) {
				before--
			}
		}
		return before
	}
	if d, ok := dups[in.Op]; ok {
		return before - d.take
	}
	switch in.Op {
	case op.Ldc, op.LdcW, op.Ldc2W, op.Getstatic:
		return before
	case op.Getfield:
		return before - 1
	case op.Putfield, op.Putstatic:
		if wide(kindOf(e.desc(in))) {
			before--
		}
		if in.Op == op.Putfield {
			before--
		}
		return before - 1
	case op.Multianewarray:
		return before - int(in.B)
	}
	return 0
}

// folded computes what an instruction gives when all that it takes is known: the kind, the value and the operand where it goes.
func (e *emitter) folded(in *op.Inst, d int) (k byte, v uint64, at int, ok bool) {
	t := fixed[in.Op]
	if t == "" || t[0] == '>' || t[len(t)-1] == '>' {
		return 0, 0, 0, false
	}
	at = e.lowest(in, d)
	var a [2]uint64
	p := at
	for i := 0; t[i] != '>'; i++ {
		f := e.about(p)
		if i > 1 || !f.known || t[i] != kindInt && t[i] != kindLong {
			return 0, 0, 0, false
		}
		a[i] = f.bits
		if p++; wide(t[i]) {
			p++
		}
	}
	x, y := int32(a[0]), int32(a[1])
	i32 := func(v int32) (byte, uint64, int, bool) { return kindInt, uint64(uint32(v)), at, true }
	i64 := func(v uint64) (byte, uint64, int, bool) { return kindLong, v, at, true }
	switch in.Op {
	case op.Iadd:
		return i32(x + y)
	case op.Isub:
		return i32(x - y)
	case op.Imul:
		return i32(x * y)
	case op.Iand:
		return i32(x & y)
	case op.Ior:
		return i32(x | y)
	case op.Ixor:
		return i32(x ^ y)
	case op.Ishl:
		return i32(x << (y & 31))
	case op.Ishr:
		return i32(x >> (y & 31))
	case op.Iushr:
		return i32(int32(uint32(x) >> (y & 31)))
	case op.Ineg:
		return i32(-x)
	case op.I2b:
		return i32(int32(int8(x)))
	case op.I2c:
		return i32(int32(uint16(x)))
	case op.I2s:
		return i32(int32(int16(x)))
	case op.L2i:
		return i32(int32(a[0]))
	case op.I2l:
		return i64(uint64(int64(x)))
	case op.Ladd:
		return i64(a[0] + a[1])
	case op.Lsub:
		return i64(a[0] - a[1])
	case op.Lmul:
		return i64(a[0] * a[1])
	case op.Land:
		return i64(a[0] & a[1])
	case op.Lor:
		return i64(a[0] | a[1])
	case op.Lxor:
		return i64(a[0] ^ a[1])
	case op.Lneg:
		return i64(-a[0])
	case op.Lshl:
		return i64(a[0] << (a[1] & 63))
	case op.Lshr:
		return i64(uint64(int64(a[0]) >> (a[1] & 63)))
	case op.Lushr:
		return i64(a[0] >> (a[1] & 63))
	case op.Lcmp:
		switch p, q := int64(a[0]), int64(a[1]); {
		case p < q:
			return i32(-1)
		case p > q:
			return i32(1)
		}
		return i32(0)
	}
	return 0, 0, 0, false
}

// decided says whether a branch is surely taken or surely not.
func (e *emitter) decided(in *op.Inst, d int) (taken, ok bool) {
	a := e.about(d - 1)
	switch in.Op {
	case op.Ifnull, op.Ifnonnull:
		if a.nonnull || a.known {
			return (a.known && a.bits == 0) == (in.Op == op.Ifnull), true
		}
		return false, false
	case op.Ifeq, op.Ifne, op.Iflt, op.Ifge, op.Ifgt, op.Ifle:
		if !a.known {
			return false, false
		}
		return compare(in.Op-op.Ifeq, int32(a.bits), 0), true
	}
	b := a
	a = e.about(d - 2)
	switch in.Op {
	case op.IfAcmpeq, op.IfAcmpne:
		same := e.fs.vals[e.place(d-1)] == e.fs.vals[e.place(d-2)] || a.known && b.known && a.bits == b.bits
		other := a.known && b.known && a.bits != b.bits || a.nonnull && b.known && b.bits == 0 || b.nonnull && a.known && a.bits == 0
		if same || other {
			return same == (in.Op == op.IfAcmpeq), true
		}
	case op.IfIcmpeq, op.IfIcmpne, op.IfIcmplt, op.IfIcmpge, op.IfIcmpgt, op.IfIcmple:
		if a.known && b.known {
			return compare(in.Op-op.IfIcmpeq, int32(a.bits), int32(b.bits)), true
		}
	}
	return false, false
}

// compare has the conditions in the order of the instructions: eq, ne, lt, ge, gt, le.
func compare(how uint8, a, b int32) bool {
	switch how {
	case 0:
		return a == b
	case 1:
		return a != b
	case 2:
		return a < b
	case 3:
		return a >= b
	case 4:
		return a > b
	}
	return a <= b
}
