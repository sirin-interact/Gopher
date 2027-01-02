package vm

import (
	"errors"
	"slices"

	"github.com/sirin-interact/gopher/roma/classfile"
	op "github.com/sirin-interact/gopher/roma/opcode"
)

// Kinds of values, as letters. The second slot of a long or double has kindRest, and kindNone is a slot that nobody may read.
const (
	kindNone   = 0
	kindInt    = 'i'
	kindLong   = 'l'
	kindFloat  = 'f'
	kindDouble = 'd'
	kindRef    = 'r'
	kindRest   = '-'
)

func kindOf(desc string) byte {
	switch desc[0] {
	case 'J':
		return kindLong
	case 'F':
		return kindFloat
	case 'D':
		return kindDouble
	case 'L', '[':
		return kindRef
	case 'V':
		return kindNone
	}
	return kindInt
}

func wide(k byte) bool { return k == kindLong || k == kindDouble }

// state has the kinds of all locals and of the operands at one point of a method.
type state struct {
	locals []byte
	stack  []byte
}

func (s *state) clone() state { return state{slices.Clone(s.locals), slices.Clone(s.stack)} }

func (s *state) push(k byte) {
	if k == kindNone {
		return
	}
	if s.stack = append(s.stack, k); wide(k) {
		s.stack = append(s.stack, kindRest)
	}
}

var errStack = errors.New("the stack does not fit")

func (s *state) pop(k byte) error {
	n := 1
	if wide(k) {
		n = 2
	}
	if len(s.stack) < n || s.stack[len(s.stack)-n] != k {
		return errStack
	}
	s.stack = s.stack[:len(s.stack)-n]
	return nil
}

func (s *state) store(i int, k byte) error {
	n := 1
	if wide(k) {
		n = 2
	}
	if i+n > len(s.locals) {
		return errStack
	}
	if i > 0 && wide(s.locals[i-1]) {
		s.locals[i-1] = kindNone
	}
	if s.locals[i+n-1] != kindNone && wide(s.locals[i+n-1]) && i+n < len(s.locals) {
		s.locals[i+n] = kindNone
	}
	s.locals[i] = k
	if n == 2 {
		s.locals[i+1] = kindRest
	}
	return nil
}

// merge keeps what both have. It reports whether s has changed.
func (s *state) merge(o *state) (bool, error) {
	if len(s.stack) != len(o.stack) {
		return false, errStack
	}
	changed := false
	for i, k := range o.stack {
		if s.stack[i] != k {
			return false, errStack
		}
	}
	for i, k := range o.locals {
		if s.locals[i] != k && s.locals[i] != kindNone {
			s.locals[i], changed = kindNone, true
		}
	}
	return changed, nil
}

// block is a run of instructions that is only entered at its beginning. It has one list of handlers.
type block struct {
	start, end int32 // words
	next       []int32
	context    int32 // in flow.contexts, 0 is none
	in         state
	reached    bool

	live []uint64 // locals that are read before they are written, from the beginning on

	// For the structure of WebAssembly. Numbers are places in flow.order.
	number int32
	idom   int32
	merge  bool // others come here from several places
	loop   bool // somebody behind it comes back
	kids   []int32
}

// flow is what the compiler knows about a method.
type flow struct {
	m        *Method
	code     *Code
	insts    []op.Inst
	blocks   []*block
	at       []int32   // block by word
	contexts [][]int32 // handlers that are in force, by index in Code.Handlers
	given    []bool    // contexts that are left to the interpreter: their handlers cover themselves, which makes loops with several entries
	order    []int32   // blocks that are reached, in reverse postorder. Contexts follow the blocks in numbering
	entry    int32
}

var errShape = errors.New("the method has a shape that is not compiled")

// analyse finds blocks, kinds and liveness. osr is the word of a loop where the code begins, or -1.
func analyse(m *Method, c *Code, osr int32) (*flow, error) {
	m.Class.VM.early(m, c)
	insts, err := op.Scan(m.Info.Bytecode())
	if err != nil {
		return nil, err
	}
	f := &flow{m: m, code: c, insts: insts}
	n := int32(len(insts))
	leader := make([]bool, n+1)
	leader[0], leader[n] = true, true
	word := func(pc int32) int32 { return int32(op.Find(insts, pc)) }
	for i := range insts {
		in := &insts[i]
		switch {
		case in.Op == op.Jsr || in.Op == op.JsrW || in.Op == op.Ret:
			return nil, errShape
		case in.IsBranch():
			leader[word(in.A)], leader[i+1] = true, true
		case in.IsSwitch():
			s := &c.Switches[c.Words[i]>>32]
			leader[s.Default], leader[i+1] = true, true
			for _, t := range s.Targets {
				leader[t] = true
			}
		case ends(in.Op):
			leader[i+1] = true
		}
	}
	for _, h := range c.Handlers {
		leader[h.Start], leader[h.End], leader[h.Target] = true, true, true
	}
	if osr >= 0 {
		leader[osr] = true
	}
	f.contexts, f.given = [][]int32{nil}, []bool{false}
	f.at = make([]int32, n)
	for i := int32(0); i < n; {
		j := i + 1
		for !leader[j] {
			j++
		}
		b := &block{start: i, end: j}
		var l []int32
		for k := range c.Handlers {
			if h := &c.Handlers[k]; h.Start <= i && i < h.End {
				l = append(l, int32(k))
			}
		}
		if l != nil {
			b.context = -1
			for k, o := range f.contexts {
				if slices.Equal(o, l) {
					b.context = int32(k)
				}
			}
			if b.context < 0 {
				b.context = int32(len(f.contexts))
				f.contexts = append(f.contexts, l)
				own := false
				for _, k := range l {
					h := &c.Handlers[k]
					own = own || h.Start <= h.Target && h.Target < h.End
				}
				f.given = append(f.given, own)
			}
		}
		for k := i; k < j; k++ {
			f.at[k] = int32(len(f.blocks))
		}
		f.blocks = append(f.blocks, b)
		i = j
	}
	for _, b := range f.blocks {
		last := b.end - 1
		in := &insts[last]
		switch {
		case in.IsBranch():
			b.next = append(b.next, f.at[word(in.A)])
			if in.Op != op.Goto && in.Op != op.GotoW {
				b.next = append(b.next, f.at[b.end])
			}
		case in.IsSwitch():
			s := &c.Switches[c.Words[last]>>32]
			for _, t := range append(slices.Clone(s.Targets), s.Default) {
				if !slices.Contains(b.next, f.at[t]) {
					b.next = append(b.next, f.at[t])
				}
			}
		case !ends(in.Op):
			if b.end == n {
				return nil, errShape
			}
			b.next = append(b.next, f.at[b.end])
		}
	}
	if err := f.kinds(); err != nil {
		return nil, err
	}
	if osr >= 0 {
		f.entry = f.at[osr]
		if b := f.blocks[f.entry]; !b.reached || len(b.in.stack) > 0 {
			return nil, errShape
		}
	}
	f.liveness()
	return f, nil
}

func (f *flow) kinds() error {
	first := state{locals: make([]byte, f.m.Locals)}
	i := 0
	put := func(k byte) {
		if first.store(i, k) == nil {
			if i++; wide(k) {
				i++
			}
		}
	}
	if !f.m.Static() {
		put(kindRef)
	}
	params, _ := classfile.Params(f.m.Desc)
	for _, p := range params {
		put(kindOf(p))
	}
	work := []int32{0}
	f.blocks[0].in, f.blocks[0].reached = first, true
	flowTo := func(b int32, s *state) error {
		t := f.blocks[b]
		if !t.reached {
			t.reached, t.in = true, s.clone()
			work = append(work, b)
			return nil
		}
		changed, err := t.in.merge(s)
		if changed {
			work = append(work, b)
		}
		return err
	}
	for len(work) > 0 {
		b := f.blocks[work[len(work)-1]]
		work = work[:len(work)-1]
		s := b.in.clone()
		throws := func() error {
			for _, h := range f.contexts[b.context] {
				t := state{s.locals, []byte{kindRef}}
				if err := flowTo(f.at[f.code.Handlers[h].Target], &t); err != nil {
					return err
				}
			}
			return nil
		}
		if err := throws(); err != nil {
			return err
		}
		for i := b.start; i < b.end; i++ {
			before := slices.Clone(s.locals)
			if err := f.effect(i, &s); err != nil {
				return err
			}
			if len(s.stack) > int(f.m.Stack) {
				return errStack
			}
			if !slices.Equal(before, s.locals) {
				if err := throws(); err != nil {
					return err
				}
			}
		}
		for _, n := range b.next {
			if err := flowTo(n, &s); err != nil {
				return err
			}
		}
	}
	return nil
}

// fixed has what instructions take and give that always do the same: kinds from the lowest slot to the highest.
var fixed = func() (t [256]string) {
	set := func(s string, l ...int) {
		for _, o := range l {
			t[o] = s
		}
	}
	set(">", op.Nop, op.Goto, op.GotoW, op.Iinc, op.Return)
	set(">r", op.AconstNull, op.New)
	for o := op.IconstM1; o <= op.Iconst5; o++ {
		t[o] = ">i"
	}
	set(">i", op.Bipush, op.Sipush)
	set(">l", op.Lconst0, op.Lconst1)
	set(">f", op.Fconst0, op.Fconst1, op.Fconst2)
	set(">d", op.Dconst0, op.Dconst1)
	set("ri>i", op.Iaload, op.Baload, op.Caload, op.Saload)
	set("ri>l", op.Laload)
	set("ri>f", op.Faload)
	set("ri>d", op.Daload)
	set("ri>r", op.Aaload)
	set("rii>", op.Iastore, op.Bastore, op.Castore, op.Sastore)
	set("ril>", op.Lastore)
	set("rif>", op.Fastore)
	set("rid>", op.Dastore)
	set("rir>", op.Aastore)
	set("ii>i", op.Iadd, op.Isub, op.Imul, op.Idiv, op.Irem, op.Iand, op.Ior, op.Ixor, op.Ishl, op.Ishr, op.Iushr)
	set("ll>l", op.Ladd, op.Lsub, op.Lmul, op.Ldiv, op.Lrem, op.Land, op.Lor, op.Lxor)
	set("li>l", op.Lshl, op.Lshr, op.Lushr)
	set("ff>f", op.Fadd, op.Fsub, op.Fmul, op.Fdiv, op.Frem)
	set("dd>d", op.Dadd, op.Dsub, op.Dmul, op.Ddiv, op.Drem)
	set("i>i", op.Ineg, op.I2b, op.I2c, op.I2s)
	set("l>l", op.Lneg)
	set("f>f", op.Fneg)
	set("d>d", op.Dneg)
	set("i>l", op.I2l)
	set("i>f", op.I2f)
	set("i>d", op.I2d)
	set("l>i", op.L2i)
	set("l>f", op.L2f)
	set("l>d", op.L2d)
	set("f>i", op.F2i)
	set("f>l", op.F2l)
	set("f>d", op.F2d)
	set("d>i", op.D2i)
	set("d>l", op.D2l)
	set("d>f", op.D2f)
	set("ll>i", op.Lcmp)
	set("ff>i", op.Fcmpl, op.Fcmpg)
	set("dd>i", op.Dcmpl, op.Dcmpg)
	set("i>", op.Ifeq, op.Ifne, op.Iflt, op.Ifge, op.Ifgt, op.Ifle, op.Tableswitch, op.Lookupswitch, op.Ireturn)
	set("ii>", op.IfIcmpeq, op.IfIcmpne, op.IfIcmplt, op.IfIcmpge, op.IfIcmpgt, op.IfIcmple)
	set("rr>", op.IfAcmpeq, op.IfAcmpne)
	set("r>", op.Ifnull, op.Ifnonnull, op.Areturn, op.Athrow, op.Monitorenter, op.Monitorexit)
	set("l>", op.Lreturn)
	set("f>", op.Freturn)
	set("d>", op.Dreturn)
	set("i>r", op.Newarray, op.Anewarray)
	set("r>i", op.Arraylength, op.Instanceof)
	set("r>r", op.Checkcast)
	return t
}()

// dups has the slots that stack instructions take away, and what they put there, counted from the top.
var dups = map[uint8]struct {
	take int
	put  []int
}{
	op.Pop: {1, nil}, op.Pop2: {2, nil}, op.Dup: {1, []int{1, 1}}, op.DupX1: {2, []int{1, 2, 1}}, op.DupX2: {3, []int{1, 3, 2, 1}},
	op.Dup2: {2, []int{2, 1, 2, 1}}, op.Dup2X1: {3, []int{2, 1, 3, 2, 1}}, op.Dup2X2: {4, []int{2, 1, 4, 3, 2, 1}}, op.Swap: {2, []int{1, 2}},
}

// loaded returns the local and the kind of a load or store, in any of their forms.
func loaded(in *op.Inst) (i int, k byte, store, ok bool) {
	const kinds = "ilfdr"
	o := int(in.Op)
	switch {
	case o >= op.Iload && o <= op.Aload:
		return int(in.A), kinds[o-op.Iload], false, true
	case o >= op.Iload0 && o <= op.Aload3:
		return (o - op.Iload0) % 4, kinds[(o-op.Iload0)/4], false, true
	case o >= op.Istore && o <= op.Astore:
		return int(in.A), kinds[o-op.Istore], true, true
	case o >= op.Istore0 && o <= op.Astore3:
		return (o - op.Istore0) % 4, kinds[(o-op.Istore0)/4], true, true
	}
	return 0, 0, false, false
}

// effect changes a state as the instruction at a word does.
func (f *flow) effect(w int32, s *state) error {
	in := &f.insts[w]
	if i, k, store, ok := loaded(in); ok {
		if store {
			if err := s.pop(k); err != nil {
				return err
			}
			return s.store(i, k)
		}
		if i >= len(s.locals) || s.locals[i] != k {
			return errStack
		}
		s.push(k)
		return nil
	}
	if d, ok := dups[in.Op]; ok {
		if len(s.stack) < d.take {
			return errStack
		}
		top := slices.Clone(s.stack[len(s.stack)-d.take:])
		s.stack = s.stack[:len(s.stack)-d.take]
		for _, p := range d.put {
			s.stack = append(s.stack, top[len(top)-p])
		}
		return nil
	}
	pool := f.m.Class.File.Pool
	switch in.Op {
	case op.Ldc, op.LdcW, op.Ldc2W:
		s.push(f.constantKind(uint16(in.A)))
		return nil
	case op.Getstatic, op.Putstatic, op.Getfield, op.Putfield:
		_, _, d := pool.Ref(uint16(in.A))
		if d == "" {
			return errStack
		}
		k := kindOf(d)
		if in.Op == op.Putstatic || in.Op == op.Putfield {
			if err := s.pop(k); err != nil {
				return err
			}
			k = kindNone
		}
		if in.Op == op.Getfield || in.Op == op.Putfield {
			if err := s.pop(kindRef); err != nil {
				return err
			}
		}
		s.push(k)
		return nil
	case op.Invokevirtual, op.Invokespecial, op.Invokestatic, op.Invokeinterface, op.Invokedynamic:
		_, _, d := pool.Ref(uint16(in.A))
		if classfile.ArgSlots(d) < 0 {
			return errStack
		}
		params, ret := classfile.Params(d)
		for i := len(params) - 1; i >= 0; i-- {
			if err := s.pop(kindOf(params[i])); err != nil {
				return err
			}
		}
		if in.Op != op.Invokestatic && in.Op != op.Invokedynamic {
			if err := s.pop(kindRef); err != nil {
				return err
			}
		}
		s.push(kindOf(ret))
		return nil
	case op.Multianewarray:
		for range in.B {
			if err := s.pop(kindInt); err != nil {
				return err
			}
		}
		s.push(kindRef)
		return nil
	}
	e := fixed[in.Op]
	if e == "" {
		return errShape
	}
	i := 0
	for e[i] != '>' {
		i++
	}
	for j := i - 1; j >= 0; j-- {
		if err := s.pop(e[j]); err != nil {
			return err
		}
	}
	for _, k := range []byte(e[i+1:]) {
		s.push(k)
	}
	return nil
}

func (f *flow) constantKind(i uint16) byte {
	pool := f.m.Class.File.Pool
	switch pool.Tag(i) {
	case classfile.TagInteger:
		return kindInt
	case classfile.TagFloat:
		return kindFloat
	case classfile.TagLong:
		return kindLong
	case classfile.TagDouble:
		return kindDouble
	case classfile.TagDynamic:
		_, _, d := pool.Ref(i)
		return kindOf(d)
	}
	return kindRef
}

// liveness finds which locals matter at the beginning of each block. What a handler reads is live in all of what it covers.
func (f *flow) liveness() {
	n := (int(f.m.Locals) + 63) / 64
	type sets struct{ use, def []uint64 }
	l := make([]sets, len(f.blocks))
	for i, b := range f.blocks {
		b.live = make([]uint64, n)
		l[i] = sets{make([]uint64, n), make([]uint64, n)}
		for w := b.start; w < b.end; w++ {
			f.touches(w, func(k int, store bool) {
				if store {
					l[i].def[k/64] |= 1 << (k % 64)
				} else if l[i].def[k/64]>>(k%64)&1 == 0 {
					l[i].use[k/64] |= 1 << (k % 64)
				}
			})
		}
	}
	for changed := true; changed; {
		changed = false
		for i := len(f.blocks) - 1; i >= 0; i-- {
			b := f.blocks[i]
			for k := range n {
				out := uint64(0)
				for _, s := range b.next {
					out |= f.blocks[s].live[k]
				}
				v := l[i].use[k] | out&^l[i].def[k]
				for _, h := range f.contexts[b.context] {
					v |= f.blocks[f.at[f.code.Handlers[h].Target]].live[k]
				}
				if v != b.live[k] {
					b.live[k], changed = v, true
				}
			}
		}
	}
}

// touches calls t for the locals that an instruction reads and then for those that it writes.
func (f *flow) touches(w int32, t func(local int, store bool)) {
	in := &f.insts[w]
	if i, _, store, ok := loaded(in); ok {
		t(i, store)
	} else if in.Op == op.Iinc {
		t(int(in.A), false)
		t(int(in.A), true)
	}
}

// liveAfter returns the locals that are live behind each instruction of a block.
func (f *flow) liveAfter(b *block) [][]uint64 {
	n := (int(f.m.Locals) + 63) / 64
	live := make([]uint64, n)
	for _, s := range b.next {
		for k := range live {
			live[k] |= f.blocks[s].live[k]
		}
	}
	always := make([]uint64, n)
	for _, h := range f.contexts[b.context] {
		for k := range always {
			always[k] |= f.blocks[f.at[f.code.Handlers[h].Target]].live[k]
		}
	}
	out := make([][]uint64, b.end-b.start)
	for w := b.end - 1; w >= b.start; w-- {
		for k := range live {
			live[k] |= always[k]
		}
		out[w-b.start] = slices.Clone(live)
		var reads []int
		f.touches(w, func(i int, store bool) {
			if store {
				live[i/64] &^= 1 << (i % 64)
			} else {
				reads = append(reads, i)
			}
		})
		for _, i := range reads {
			live[i/64] |= 1 << (i % 64)
		}
	}
	return out
}

// structure orders the blocks and finds who dominates whom. Nodes beyond the blocks are the contexts: what runs when an instruction that
// has handlers throws. It fails for loops with several entries.
func (f *flow) structure() ([]*block, error) {
	nodes := slices.Clone(f.blocks)
	for i, c := range f.contexts {
		d := &block{start: -1, context: int32(i)}
		for _, h := range c {
			if t := f.at[f.code.Handlers[h].Target]; !slices.Contains(d.next, t) {
				d.next = append(d.next, t)
			}
		}
		nodes = append(nodes, d)
	}
	next := func(i int32) []int32 {
		b := nodes[i]
		if int(i) < len(f.blocks) && b.context != 0 && !f.given[b.context] {
			return append(slices.Clone(b.next), int32(len(f.blocks))+b.context)
		}
		return b.next
	}
	for _, b := range nodes {
		b.number = -1
	}
	var post []int32
	seen := make([]bool, len(nodes))
	type step struct {
		n int32
		l []int32
	}
	stack := []step{{f.entry, next(f.entry)}}
	seen[f.entry] = true
	for len(stack) > 0 {
		s := &stack[len(stack)-1]
		if len(s.l) == 0 {
			post = append(post, s.n)
			stack = stack[:len(stack)-1]
			continue
		}
		n := s.l[len(s.l)-1]
		s.l = s.l[:len(s.l)-1]
		if !seen[n] {
			seen[n] = true
			stack = append(stack, step{n, next(n)})
		}
	}
	slices.Reverse(post)
	f.order = post
	for i, n := range post {
		nodes[n].number = int32(i)
		nodes[n].idom = -1
	}
	before := make([][]int32, len(post)) // by number
	for i, n := range post {
		for _, s := range next(n) {
			k := nodes[s].number
			before[k] = append(before[k], int32(i))
		}
	}
	idom := make([]int32, len(post))
	for i := range idom {
		idom[i] = -1
	}
	idom[0] = 0
	for changed := true; changed; {
		changed = false
		for i := 1; i < len(post); i++ {
			d := int32(-1)
			for _, p := range before[i] {
				if idom[p] < 0 {
					continue
				}
				if d < 0 {
					d = p
					continue
				}
				a := p
				for a != d {
					for a > d {
						a = idom[a]
					}
					for d > a {
						d = idom[d]
					}
				}
			}
			if d != idom[i] {
				idom[i], changed = d, true
			}
		}
	}
	dominates := func(a, b int32) bool {
		for b > a {
			b = idom[b]
		}
		return a == b
	}
	for i, n := range post {
		b := nodes[n]
		forward := 0
		for _, p := range before[i] {
			if p >= int32(i) {
				if !dominates(int32(i), p) {
					return nil, errShape
				}
				b.loop = true
			} else {
				forward++
			}
		}
		// Switches and throws need a label for where they go to.
		b.merge = forward > 1 || b.start < 0
		for _, p := range before[i] {
			q := nodes[post[p]]
			if q.start < 0 || f.insts[q.end-1].IsSwitch() {
				b.merge = true
			}
		}
		if i > 0 {
			b.idom = idom[i]
			nodes[post[idom[i]]].kids = append(nodes[post[idom[i]]].kids, n)
		}
	}
	return nodes, nil
}
