package vm

import (
	"fmt"
	"sync/atomic"
	"unsafe"

	op "github.com/sirin-interact/gopher/roma/opcode"
)

// prepare makes the words of a method from its bytecode. Nil when an exception is pending.
func (t *Thread) prepare(m *Method) *Code {
	p := &m.Class.VM.preparing[m.ID%uint32(len(m.Class.VM.preparing))]
	p.Lock()
	defer p.Unlock()
	if c := m.code.Load(); c != nil {
		return c
	}
	c, err := translate(m)
	if err != nil {
		t.Throw("java/lang/VerifyError", fmt.Sprintf("%s: %v", m, err))
		return nil
	}
	m.code.Store(c)
	return c
}

// words makes room for the instructions of a method. Those of <clinit> go away after they have run.
func words(m *Method, n int) []uint64 {
	if m.Name == "<clinit>" {
		return make([]uint64, n)
	}
	return unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(m.Class.VM.Lasting.Room(8*n)))), n)
}

// translate gives each instruction one word. Operands from the constant pool stay indices; slow resolves them.
func translate(m *Method) (*Code, error) {
	info := m.Info.Code()
	list, err := op.Scan(info.Bytes)
	if err != nil {
		return nil, err
	}
	c := &Code{Words: words(m, len(list)), early: make([]atomic.Uint64, len(list)/64+1)}
	word := make([]int32, len(info.Bytes)+1) // by pc, one more than the index so that 0 is none
	for i, in := range list {
		word[in.PC] = int32(i) + 1
	}
	word[len(info.Bytes)] = int32(len(list)) + 1
	at := func(pc int32) int32 { return word[pc] - 1 }
	local := func(i int32, size int32) uint16 {
		if i < 0 || i+size > int32(m.Locals) {
			err = fmt.Errorf("local %d of %d", i, m.Locals)
		}
		return uint16(i)
	}
	long := func(v uint64) uint64 {
		c.Longs = append(c.Longs, v)
		return Word(qConst64, 0, int32(len(c.Longs)-1))
	}
	for i, in := range list {
		o := uint16(in.Op)
		var w uint64
		switch {
		case o == op.AconstNull:
			w = Word(qConstRef, 0, 0)
		case o >= op.IconstM1 && o <= op.Iconst5:
			w = Word(qConst, 0, int32(o)-op.Iconst0)
		case o == op.Lconst0:
			w = long(0)
		case o == op.Lconst1:
			w = long(1)
		case o >= op.Fconst0 && o <= op.Fconst2:
			w = Word(qConst, 0, [3]int32{0, 0x3f800000, 0x40000000}[o-op.Fconst0])
		case o == op.Dconst0:
			w = long(0)
		case o == op.Dconst1:
			w = long(0x3ff0000000000000)
		case o == op.Bipush || o == op.Sipush:
			w = Word(qConst, 0, in.A)
		case o == op.Iload || o == op.Fload || o == op.Aload:
			w = Word(qLoad, local(in.A, 1), 0)
		case o == op.Lload || o == op.Dload:
			w = Word(qLoad64, local(in.A, 2), 0)
		case o >= op.Iload0 && o <= op.Aload3:
			k := int32(o - op.Iload0) // int, long, float, double, reference, four of each
			if g := k / 4; g == 1 || g == 3 {
				w = Word(qLoad64, local(k%4, 2), 0)
			} else {
				w = Word(qLoad, local(k%4, 1), 0)
			}
		case o == op.Istore || o == op.Fstore || o == op.Astore:
			w = Word(qStore, local(in.A, 1), 0)
		case o == op.Lstore || o == op.Dstore:
			w = Word(qStore64, local(in.A, 2), 0)
		case o >= op.Istore0 && o <= op.Astore3:
			k := int32(o - op.Istore0)
			if g := k / 4; g == 1 || g == 3 {
				w = Word(qStore64, local(k%4, 2), 0)
			} else {
				w = Word(qStore, local(k%4, 1), 0)
			}
		case o == op.Iinc:
			w = Word(o, local(in.A, 1), in.B)
		case o == op.Ret:
			w = Word(o, local(in.A, 1), 0)
		case o >= op.Ifeq && o <= op.Jsr || o == op.Ifnull || o == op.Ifnonnull:
			w = Word(o, 0, at(in.A))
		case o == op.GotoW:
			w = Word(op.Goto, 0, at(in.A))
		case o == op.JsrW:
			w = Word(op.Jsr, 0, at(in.A))
		case o == op.Tableswitch || o == op.Lookupswitch:
			s, e := op.Switch(info.Bytes, int(in.PC))
			if e != nil {
				return nil, e
			}
			k := Switch{Default: at(s.Default), Dense: o == op.Tableswitch, Keys: s.Keys, Targets: make([]int32, len(s.Targets))}
			for j, x := range s.Targets {
				k.Targets[j] = at(x)
			}
			if k.Dense {
				k.Low, k.Keys = s.Keys[0], nil
			}
			c.Switches = append(c.Switches, k)
			w = Word(o, 0, int32(len(c.Switches)-1))
		case o == op.Multianewarray:
			w = Word(o, uint16(in.B), in.A)
		case o == op.Ldc2W:
			if in.A <= 0 || int(in.A) >= m.Class.File.Pool.Len() || len(c.Longs) > 1<<16-1 {
				return nil, fmt.Errorf("constant %d", in.A)
			}
			w = Word(o, uint16(len(c.Longs)), in.A) // with a place for the value
			c.Longs = append(c.Longs, 0)
		case o == op.Ldc || o == op.LdcW || o >= op.Getstatic && o <= op.Invokedynamic || o == op.New || o == op.Anewarray || o == op.Checkcast || o == op.Instanceof:
			if in.A <= 0 || int(in.A) >= m.Class.File.Pool.Len() {
				return nil, fmt.Errorf("constant %d", in.A)
			}
			w = Word(o, 0, in.A)
		case o == op.Newarray:
			if in.A < 4 || in.A > 11 {
				return nil, fmt.Errorf("array of type %d", in.A)
			}
			w = Word(o, 0, in.A)
		default:
			w = Word(o, 0, 0)
		}
		if err != nil {
			return nil, err
		}
		c.Words[i] = w
	}
	if last := list[len(list)-1].Op; !ends(last) {
		return nil, fmt.Errorf("the code does not end with a jump or return")
	}
	for _, h := range info.Handlers {
		k := Handler{at(int32(h.Start)), at(int32(h.End)), at(int32(h.Target)), h.Type}
		if k.Start < 0 || k.End < 0 || k.Target < 0 {
			return nil, fmt.Errorf("an exception handler inside of an instruction")
		}
		c.Handlers = append(c.Handlers, k)
	}
	return c, nil
}

func ends(o uint8) bool {
	switch o {
	case op.Goto, op.GotoW, op.Tableswitch, op.Lookupswitch, op.Ireturn, op.Lreturn, op.Freturn, op.Dreturn, op.Areturn, op.Return, op.Athrow, op.Ret, op.Jsr, op.JsrW:
		return true
	}
	return false
}

// Line of the source for a word of the code, 0 when the file does not say.
func (m *Method) Line(pc int32) int {
	if m.Info == nil {
		return 0
	}
	return m.Info.Line(int(m.Bytecode(pc)))
}
