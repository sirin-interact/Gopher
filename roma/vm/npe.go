package vm

import (
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/opcode"
)

// srcNone marks a stack slot whose source is unknown or of no interest.
const srcNone = -1

// maxDepth is how deep the expressions of a message are nested; what is deeper is "...".
const maxDepth = 5

// NullMessage explains which null the instruction at pc (in the bytecode) of m has met. It is "" when the instruction cannot throw one.
func NullMessage(m *Method, pc int32) string {
	if m == nil || m.Class == nil || m.Class.File == nil || m.Info == nil || m.Info.Code == nil {
		return ""
	}
	insts, err := opcode.Scan(m.Info.Code.Bytes)
	if err != nil {
		return ""
	}
	k := opcode.Find(insts, pc)
	if k < 0 || !canThrow(insts[k].Op) {
		return ""
	}
	s := &nullSim{m: m, pool: m.Class.File.Pool, insts: insts, code: m.Info.Code.Bytes}
	s.run()
	what := s.attempted(k)
	if what == "" {
		return ""
	}
	st := s.inputs[k]
	if st == nil {
		st = []int32{}
	}
	slot, ok := nullSlot(m, &insts[k], int32(len(st)))
	if !ok {
		return what
	}
	src, ret := s.source(k, slot, 0)
	switch {
	case src == "":
		return what
	case ret:
		return what + ` because the return value of "` + src + `" is null`
	default:
		return what + ` because "` + src + `" is null`
	}
}

func canThrow(op uint8) bool {
	switch op {
	case opcode.Invokevirtual, opcode.Invokespecial, opcode.Invokeinterface, opcode.Getfield, opcode.Putfield,
		opcode.Arraylength, opcode.Athrow, opcode.Monitorenter, opcode.Monitorexit,
		opcode.Iaload, opcode.Laload, opcode.Faload, opcode.Daload, opcode.Aaload, opcode.Baload, opcode.Caload, opcode.Saload,
		opcode.Iastore, opcode.Lastore, opcode.Fastore, opcode.Dastore, opcode.Aastore, opcode.Bastore, opcode.Castore, opcode.Sastore:
		return true
	}
	return false
}

// nullSlot is the operand of an instruction that holds the null reference, counted from the top of the stack.
func nullSlot(m *Method, in *opcode.Inst, top int32) (int32, bool) {
	switch in.Op {
	case opcode.Getfield, opcode.Arraylength, opcode.Athrow, opcode.Monitorenter, opcode.Monitorexit:
		return top - 1, true
	case opcode.Putfield:
		return top - 2, true
	case opcode.Invokevirtual, opcode.Invokespecial, opcode.Invokeinterface:
		_, _, desc := m.Class.File.Pool.Ref(uint16(in.A))
		return top - 1 - int32(classfile.ArgSlots(desc)), true
	}
	if isArrayLoad(in.Op) {
		return top - 2, true
	}
	if isArrayStore(in.Op) {
		if in.Op == opcode.Lastore || in.Op == opcode.Dastore {
			return top - 4, true // the value takes two slots
		}
		return top - 3, true
	}
	return 0, false
}

func isArrayLoad(op uint8) bool {
	switch op {
	case opcode.Iaload, opcode.Laload, opcode.Faload, opcode.Daload, opcode.Aaload, opcode.Baload, opcode.Caload, opcode.Saload:
		return true
	}
	return false
}

func isArrayStore(op uint8) bool {
	switch op {
	case opcode.Iastore, opcode.Lastore, opcode.Fastore, opcode.Dastore, opcode.Aastore, opcode.Bastore, opcode.Castore, opcode.Sastore:
		return true
	}
	return false
}

// nullSim follows the operand stack of a method and keeps for every slot the instruction that pushed it.
type nullSim struct {
	m      *Method
	pool   classfile.Pool
	insts  []opcode.Inst
	code   []byte
	inputs [][]int32
	seen   []bool
	queue  []int
}

func (s *nullSim) run() {
	s.inputs = make([][]int32, len(s.insts))
	s.seen = make([]bool, len(s.insts))
	s.push(0)
	for len(s.queue) > 0 {
		k := s.queue[len(s.queue)-1]
		s.queue = s.queue[:len(s.queue)-1]
		s.queued(k)
		s.apply(k)
	}
}

func (s *nullSim) push(k int) {
	if !s.seen[k] {
		s.seen[k] = true
		s.queue = append(s.queue, k)
	}
}

func (s *nullSim) queued(k int) { s.seen[k] = false }

// merge joins a state that arrived at k with the one that is there; slots that disagree become unknown.
func (s *nullSim) merge(k int, st []int32) {
	old := s.inputs[k]
	if old == nil {
		s.inputs[k] = append([]int32{}, st...)
		s.push(k)
		return
	}
	n := max(len(old), len(st))
	for len(old) < n {
		old = append(old, srcNone)
	}
	s.inputs[k] = old
	changed := false
	for i, v := range st {
		if old[i] != v {
			old[i] = srcNone
			changed = true
		}
	}
	for i := len(st); i < len(old); i++ { // a shorter state, as the one of an exception handler, leaves every slot unknown
		if old[i] >= 0 {
			old[i] = srcNone
			changed = true
		}
	}
	if changed {
		s.push(k)
	}
}

type succ struct {
	k       int
	handler bool // the edge goes to an exception handler, which begins with one unknown slot
}

func (s *nullSim) apply(k int) {
	in := &s.insts[k]
	out := s.step(k, in)
	for _, to := range s.successors(k, in) {
		if to.handler {
			s.merge(to.k, nil)
		} else {
			s.merge(to.k, out)
		}
	}
}

// step returns the operand stack after an instruction, given the one before it.
func (s *nullSim) step(k int, in *opcode.Inst) []int32 {
	st := append([]int32{}, s.inputs[k]...) // the output must not write over the input
	pop := func(n int) []int32 {
		if n > len(st) {
			n = len(st)
		}
		return st[:len(st)-n]
	}
	push := func(base []int32, n int, v int32) []int32 {
		for i := 0; i < n; i++ {
			base = append(base, v)
		}
		return base
	}
	top := func(n int) int32 { // the value n below the top, for the instructions that move values
		if n >= len(st) {
			return srcNone
		}
		return st[len(st)-1-n]
	}
	self := int32(k)
	switch in.Op {
	case opcode.Nop, opcode.Ret, opcode.Iinc:
		return st
	case opcode.AconstNull, opcode.IconstM1, opcode.Iconst0, opcode.Iconst1, opcode.Iconst2, opcode.Iconst3, opcode.Iconst4, opcode.Iconst5,
		opcode.Fconst0, opcode.Fconst1, opcode.Fconst2,
		opcode.Bipush, opcode.Sipush, opcode.Ldc, opcode.LdcW,
		opcode.Aload, opcode.Aload0, opcode.Aload1, opcode.Aload2, opcode.Aload3,
		opcode.Iload, opcode.Iload0, opcode.Iload1, opcode.Iload2, opcode.Iload3,
		opcode.Lload, opcode.Lload0, opcode.Lload1, opcode.Lload2, opcode.Lload3,
		opcode.Fload, opcode.Fload0, opcode.Fload1, opcode.Fload2, opcode.Fload3,
		opcode.Dload, opcode.Dload0, opcode.Dload1, opcode.Dload2, opcode.Dload3,
		opcode.Getstatic:
		return push(pop(0), 1, self) // the constants keep their place so an array index can read their number
	case opcode.Lconst0, opcode.Lconst1, opcode.Dconst0, opcode.Dconst1, opcode.Ldc2W:
		return push(pop(0), 2, srcNone)
	case opcode.Iaload, opcode.Laload, opcode.Faload, opcode.Daload, opcode.Aaload, opcode.Baload, opcode.Caload, opcode.Saload:
		cat := 1
		if in.Op == opcode.Laload || in.Op == opcode.Daload {
			cat = 2
		}
		return push(pop(2), cat, self)
	case opcode.Astore, opcode.Astore0, opcode.Astore1, opcode.Astore2, opcode.Astore3,
		opcode.Istore, opcode.Istore0, opcode.Istore1, opcode.Istore2, opcode.Istore3,
		opcode.Fstore, opcode.Fstore0, opcode.Fstore1, opcode.Fstore2, opcode.Fstore3,
		opcode.Putstatic, opcode.Athrow, opcode.Monitorenter, opcode.Monitorexit:
		return pop(1)
	case opcode.Lstore, opcode.Lstore0, opcode.Lstore1, opcode.Lstore2, opcode.Lstore3,
		opcode.Dstore, opcode.Dstore0, opcode.Dstore1, opcode.Dstore2, opcode.Dstore3:
		return pop(2)
	case opcode.Putfield:
		return pop(2)
	case opcode.Iastore, opcode.Fastore, opcode.Aastore, opcode.Bastore, opcode.Castore, opcode.Sastore:
		return pop(3)
	case opcode.Lastore, opcode.Dastore:
		return pop(4)
	case opcode.Ireturn, opcode.Freturn, opcode.Areturn:
		return pop(1)
	case opcode.Lreturn, opcode.Dreturn:
		return pop(2)
	case opcode.Return:
		return pop(0)
	case opcode.Arraylength, opcode.Instanceof:
		return push(pop(1), 1, srcNone)
	case opcode.New, opcode.Newarray, opcode.Anewarray:
		n := 0
		if in.Op != opcode.New {
			n = 1
		}
		if in.Op == opcode.Anewarray {
			n = 2
		}
		return push(pop(n), 1, srcNone)
	case opcode.Multianewarray:
		return push(pop(int(in.B)), 1, srcNone)
	case opcode.Getfield:
		return push(pop(1), 1, self)
	case opcode.Invokevirtual, opcode.Invokespecial, opcode.Invokeinterface:
		n, cat := callShape(s.pool, uint16(in.A))
		return push(pop(n+1), cat, self)
	case opcode.Invokestatic, opcode.Invokedynamic:
		n, cat := callShape(s.pool, uint16(in.A))
		return push(pop(n), cat, self) // the result may be null like any other
	case opcode.Checkcast:
		return append(pop(1), top(0)) // the cast passes the operand through
	case opcode.Ifeq, opcode.Ifne, opcode.Iflt, opcode.Ifge, opcode.Ifgt, opcode.Ifle,
		opcode.Ifnull, opcode.Ifnonnull, opcode.Tableswitch, opcode.Lookupswitch:
		return pop(1)
	case opcode.IfIcmpeq, opcode.IfIcmpne, opcode.IfIcmplt, opcode.IfIcmpge, opcode.IfIcmple, opcode.IfAcmpeq, opcode.IfAcmpne:
		return pop(2)
	case opcode.Goto, opcode.GotoW:
		return st
	case opcode.Jsr, opcode.JsrW:
		return push(pop(0), 1, srcNone)
	case opcode.Pop, opcode.Pop2, opcode.Fcmpl, opcode.Fcmpg:
		return pop(2)
	case opcode.Lcmp, opcode.Dcmpl, opcode.Dcmpg:
		return pop(4)
	case opcode.Dup:
		return append(pop(0), top(0))
	case opcode.DupX1:
		a, b := top(1), top(0)
		return append(append(pop(0), b), a, b)
	case opcode.DupX2:
		a, b, c := top(2), top(1), top(0)
		return append(append(append(pop(0), c), a), b, c)
	case opcode.Dup2:
		a, b := top(1), top(0)
		return append(append(pop(2), a), b, a, b)
	case opcode.Dup2X1:
		a, b, c := top(2), top(1), top(0)
		return append(append(append(pop(3), b), c), a, b, c)
	case opcode.Dup2X2:
		a, b, c, d := top(3), top(2), top(1), top(0)
		return append(append(append(append(pop(4), c), d), a), b, c, d)
	case opcode.Swap:
		a, b := top(1), top(0)
		return append(append(pop(2), b), a)
	}
	// the arithmetic and the conversions leave numbers behind
	if n, m := arithShape(in.Op); m >= 0 {
		return push(pop(n), m, srcNone)
	}
	return st
}

// callShape returns the slots the arguments of a method take and the ones its result takes.
func callShape(pool classfile.Pool, i uint16) (int, int) {
	_, _, desc := pool.Ref(i)
	n := classfile.ArgSlots(desc)
	switch ret := desc[strings.LastIndexByte(desc, ')')+1:]; ret {
	case "V":
		return n, 0
	case "J", "D":
		return n, 2
	}
	return n, 1
}

// arithShape returns the slots an arithmetic instruction or a conversion pops and pushes, -1 when the instruction is neither.
func arithShape(op uint8) (int, int) {
	switch op {
	case opcode.Iadd, opcode.Isub, opcode.Imul, opcode.Idiv, opcode.Irem, opcode.Ishl, opcode.Ishr, opcode.Iushr,
		opcode.Fadd, opcode.Fsub, opcode.Fmul, opcode.Fdiv, opcode.Frem:
		return 2, 1
	case opcode.I2l, opcode.I2f, opcode.I2d, opcode.I2b, opcode.I2c, opcode.I2s, opcode.F2i, opcode.F2l, opcode.F2d:
		return 1, 1
	case opcode.Ladd, opcode.Lsub, opcode.Lmul, opcode.Ldiv, opcode.Lrem, opcode.Lshl, opcode.Lshr, opcode.Lushr,
		opcode.Dadd, opcode.Dsub, opcode.Dmul, opcode.Ddiv, opcode.Drem:
		return 4, 2
	case opcode.Lneg, opcode.Dneg:
		return 2, 2
	case opcode.Ineg, opcode.Fneg:
		return 1, 1
	case opcode.L2i, opcode.L2f, opcode.L2d, opcode.D2i, opcode.D2f, opcode.D2l:
		return 2, 1
	}
	return 0, -1
}

// successors are the instructions that can run after k, and the exception handlers that cover it.
func (s *nullSim) successors(k int, in *opcode.Inst) []succ {
	var out []succ
	add := func(pc int32) {
		if j := opcode.Find(s.insts, pc); j >= 0 {
			out = append(out, succ{k: j})
		}
	}
	switch {
	case in.IsSwitch():
		t, err := opcode.Switch(s.code, int(in.PC))
		if err == nil {
			add(t.Default)
			for _, to := range t.Targets {
				add(to)
			}
		}
	case in.IsBranch():
		add(in.A)
		if in.Op != opcode.Goto && in.Op != opcode.GotoW && in.Op != opcode.Jsr && in.Op != opcode.JsrW {
			add(in.PC + in.Len) // a conditional branch also falls through
		}
	default:
		if !isReturn(in.Op) {
			add(in.PC + in.Len)
		}
	}
	for _, h := range s.m.Info.Code.Handlers {
		if int32(h.Start) <= in.PC && in.PC < int32(h.End) {
			if j := opcode.Find(s.insts, int32(h.Target)); j >= 0 {
				out = append(out, succ{k: j, handler: true})
			}
		}
	}
	return out
}

func isReturn(op uint8) bool {
	return op >= opcode.Ireturn && op <= opcode.Return
}

// attempted is what the instruction at k tries to do, "" when nothing there can meet a null.
func (s *nullSim) attempted(k int) string {
	in := &s.insts[k]
	switch in.Op {
	case opcode.Invokevirtual, opcode.Invokespecial:
		cls, name, desc := s.pool.Ref(uint16(in.A))
		if name == "<init>" {
			return "" // the receiver of a constructor comes from new and is never null
		}
		return `Cannot invoke "` + callName(cls, name, desc) + `"`
	case opcode.Invokeinterface:
		cls, name, desc := s.pool.Ref(uint16(in.A))
		return `Cannot invoke "` + callName(cls, name, desc) + `"`
	case opcode.Getfield:
		_, name, _ := s.pool.Ref(uint16(in.A))
		return `Cannot read field "` + name + `"`
	case opcode.Putfield:
		_, name, _ := s.pool.Ref(uint16(in.A))
		return `Cannot assign field "` + name + `"`
	case opcode.Arraylength:
		return "Cannot read the array length"
	case opcode.Athrow:
		return "Cannot throw exception"
	case opcode.Monitorenter:
		return "Cannot enter synchronized block"
	case opcode.Monitorexit:
		return "Cannot exit synchronized block"
	}
	if isArrayLoad(in.Op) || isArrayStore(in.Op) {
		word := "object"
		if in.Op != opcode.Aaload && in.Op != opcode.Aastore {
			word = arrayWord(in.Op)
		}
		if isArrayLoad(in.Op) {
			return "Cannot load from " + word + " array"
		}
		return "Cannot store to " + word + " array"
	}
	return ""
}

// arrayWord is the element of an array as a message writes it. The bytecode does not say which of the two a baload
// reads, and the message does not care: it writes "byte/boolean".
func arrayWord(op uint8) string {
	switch op {
	case opcode.Iaload, opcode.Iastore:
		return "int"
	case opcode.Laload, opcode.Lastore:
		return "long"
	case opcode.Faload, opcode.Fastore:
		return "float"
	case opcode.Daload, opcode.Dastore:
		return "double"
	case opcode.Caload, opcode.Castore:
		return "char"
	case opcode.Saload, opcode.Sastore:
		return "short"
	}
	return "byte/boolean"
}

// source tells what is in a slot of the stack before instruction k, as an expression of the message. The second result
// says that the value is the return value of a call, which the message writes in another form.
func (s *nullSim) source(k int, slot int32, depth int) (string, bool) {
	if depth > maxDepth {
		return "...", false
	}
	st := s.inputs[k]
	if st == nil || int(slot) < 0 || int(slot) >= len(st) {
		return "", false
	}
	v := st[slot]
	if v < 0 {
		return "", false
	}
	at := int(v)
	in := &s.insts[at]
	stv := s.inputs[at]
	if stv == nil {
		stv = []int32{}
	}
	top := int32(len(stv))
	switch in.Op {
	case opcode.AconstNull:
		return "null", false
	case opcode.Iload, opcode.Iload0, opcode.Iload1, opcode.Iload2, opcode.Iload3,
		opcode.Lload, opcode.Lload0, opcode.Lload1, opcode.Lload2, opcode.Lload3,
		opcode.Fload, opcode.Fload0, opcode.Fload1, opcode.Fload2, opcode.Fload3,
		opcode.Dload, opcode.Dload0, opcode.Dload1, opcode.Dload2, opcode.Dload3,
		opcode.Aload, opcode.Aload0, opcode.Aload1, opcode.Aload2, opcode.Aload3:
		return s.localName(in, localSlotOf(in)), false
	case opcode.Getstatic:
		return s.fieldName(uint16(in.A)), false
	case opcode.Getfield:
		_, name, _ := s.pool.Ref(uint16(in.A))
		sub, ret := s.source(at, top-1, depth+1)
		switch {
		case ret: // the null is the value the call returned, and its name says so already
			return sub, true
		case sub == "":
			return name, false
		case sub == "...":
			return s.tailNames(at, top-1, name, depth+1), false
		default:
			full := sub + "." + name
			if strings.Count(full, ".")+1 > maxDepth {
				parts := strings.Split(full, ".")
				return strings.Join(parts[len(parts)-maxDepth:], "."), false
			}
			return full, false
		}
	case opcode.Invokevirtual, opcode.Invokespecial, opcode.Invokeinterface, opcode.Invokestatic, opcode.Invokedynamic:
		cls, name, desc := s.pool.Ref(uint16(in.A))
		return callName(cls, name, desc), true
	case opcode.Iaload, opcode.Laload, opcode.Faload, opcode.Daload, opcode.Aaload, opcode.Baload, opcode.Caload, opcode.Saload:
		arr, ret := s.source(at, top-2, depth+1)
		if ret {
			return arr, true
		}
		if arr == "" {
			return "...", false
		}
		if arr == "..." {
			return "...", false
		}
		return arr + "[" + s.indexSource(at, top-1, depth+1) + "]", false
	}
	return "", false
}

// tailNames builds the last names of a chain of fields that is too deep to tell in full, as the message keeps them.
func (s *nullSim) tailNames(k int, slot int32, name string, depth int) string {
	names := []string{name}
	for len(names) < maxDepth {
		st := s.inputs[k]
		if st == nil || int(slot) < 0 || int(slot) >= len(st) {
			break
		}
		v := st[slot]
		if v < 0 {
			break
		}
		at := int(v)
		in := &s.insts[at]
		stv := s.inputs[at]
		if stv == nil {
			stv = []int32{}
		}
		if in.Op == opcode.Getfield {
			_, n, _ := s.pool.Ref(uint16(in.A))
			names = append([]string{n}, names...)
			k, slot = at, int32(len(stv))-1
			continue
		}
		sub, _ := s.source(at, slot, depth+1)
		if sub == "" || sub == "..." {
			break
		}
		names = append([]string{sub}, names...)
		break
	}
	return strings.Join(names, ".")
}

// indexSource is the index of an array access: the number of a constant, the expression of anything else.
func (s *nullSim) indexSource(k int, slot int32, depth int) string {
	st := s.inputs[k]
	if st == nil || int(slot) < 0 || int(slot) >= len(st) {
		return "..."
	}
	v := st[slot]
	if v < 0 {
		return "..."
	}
	if n, ok := s.constNum(&s.insts[v]); ok {
		return strconv.Itoa(int(n))
	}
	text, ret := s.source(k, slot, depth+1)
	if text == "" || ret {
		return "..."
	}
	return text
}

func (s *nullSim) constNum(in *opcode.Inst) (int32, bool) {
	switch in.Op {
	case opcode.IconstM1:
		return -1, true
	case opcode.Iconst0, opcode.Iconst1, opcode.Iconst2, opcode.Iconst3, opcode.Iconst4, opcode.Iconst5:
		return int32(in.Op - opcode.Iconst0), true
	case opcode.Bipush, opcode.Sipush:
		return in.A, true
	case opcode.Ldc, opcode.LdcW:
		if int(in.A) < len(s.pool) && s.pool[in.A].Tag == classfile.TagInteger {
			return int32(s.pool[in.A].Bits), true
		}
	}
	return 0, false
}

// localName is how the language calls a local: its name from the LocalVariableTable when the class has one for the pc,
// and a place holder otherwise.
func (s *nullSim) localName(in *opcode.Inst, slot int32) string {
	if slot < 0 {
		return ""
	}
	found, best := -1, int32(-1) // a row of a long covers two slots, so take the one nearest the slot
	for i := range s.m.Info.Code.Locals {
		e := &s.m.Info.Code.Locals[i]
		if int32(e.Start) <= in.PC && in.PC < int32(e.Start+e.Length) && int32(e.Slot) <= slot && slot < int32(e.Slot)+2 {
			if int32(e.Slot) > best {
				found, best = i, int32(e.Slot)
			}
		}
	}
	if found >= 0 {
		return s.m.Info.Code.Locals[found].Name
	}
	if !s.m.Static() && slot == 0 {
		return "this"
	}
	if name, ok := paramFallback(s.m, slot); ok {
		return name
	}
	return "<local" + strconv.Itoa(int(slot)) + ">"
}

// paramFallback names a parameter of a method without a LocalVariableTable: <parameter1> for the first one.
func paramFallback(m *Method, slot int32) (string, bool) {
	d := m.Desc
	i := strings.IndexByte(d, ')')
	if i < 0 {
		return "", false
	}
	cursor := int32(0)
	if !m.Static() {
		cursor = 1
	}
	if slot < cursor {
		return "", false
	}
	for p, n := 1, 0; p < i; n++ {
		l := paramLen(d, p)
		size := int32(1)
		if d[p+l-1] == 'J' || d[p+l-1] == 'D' {
			size = 2
		}
		if slot >= cursor && slot < cursor+size {
			return "<parameter" + strconv.Itoa(n+1) + ">", true
		}
		cursor += size
		p += l
	}
	return "", false
}

func paramLen(d string, p int) int {
	l := p
	for d[l] == '[' {
		l++
	}
	if d[l] == 'L' {
		return strings.IndexByte(d[l:], ';') + 1
	}
	return 1
}

func localSlotOf(in *opcode.Inst) int32 {
	switch {
	case in.Op >= opcode.Iload && in.Op <= opcode.Aload:
		return in.A
	case in.Op >= opcode.Iload0 && in.Op <= opcode.Aload3:
		return int32((in.Op - opcode.Iload0) % 4)
	}
	return -1
}

func (s *nullSim) fieldName(i uint16) string {
	cls, name, _ := s.pool.Ref(i)
	return strings.ReplaceAll(cls, "/", ".") + "." + name
}

// callName is a method as a message writes it: a.B.c(Object), with the parameters in full.
func callName(cls, name, desc string) string {
	var b strings.Builder
	b.WriteString(shortClass(cls))
	b.WriteByte('.')
	b.WriteString(name)
	b.WriteByte('(')
	for p, n := 1, 0; p < len(desc) && desc[p] != ')'; n++ {
		if n > 0 {
			b.WriteString(", ")
		}
		l := paramLen(desc, p)
		b.WriteString(shortType(desc[p : p+l]))
		p += l
	}
	b.WriteByte(')')
	return b.String()
}

func shortClass(name string) string {
	s := strings.ReplaceAll(name, "/", ".")
	if s == "java.lang.Object" {
		return "Object"
	}
	if s == "java.lang.String" {
		return "String"
	}
	return s
}

func shortType(d string) string {
	n := 0
	for d[n] == '[' {
		n++
	}
	var base string
	if d[n] == 'L' {
		base = strings.ReplaceAll(d[n+1:len(d)-1], "/", ".")
		if base == "java.lang.Object" {
			base = "Object"
		} else if base == "java.lang.String" {
			base = "String"
		}
	} else {
		base = typeName(d[n : n+1])
	}
	return base + strings.Repeat("[]", n)
}
