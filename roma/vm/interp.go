package vm

import (
	"math"
	"sync/atomic"
	"unsafe"

	op "github.com/sirin-interact/gopher/roma/opcode"
)

// Quick forms. They take the place of an instruction when its operands are resolved. A and B are as the comment says.
const (
	qConst    = 256 + iota // B is an int or the bits of a float, also bipush and sipush
	qConst64               // B is the index in Code.Longs
	qConstRef              // B is a reference that is a root
	qLoad                  // A is the local, for int, float and references
	qLoad64                // A is the local, for long and double
	qStore                 // A is the local
	qStore64
	qNew           // B is the class index
	qNewArray      // B is the index of the array class
	qCast          // B is the class index
	qInstance      // B is the class index
	qInvokeDirect  // B is a method ID: static methods of initialised classes
	qInvokeSpecial // A is the number of argument slots, B a method ID: the receiver must not be null
	qInvokeVirtual // A is the number of argument slots, B the place in the vtable
	qInvokeIface   // A is the number of argument slots, B the ID of the interface method
	qInvokeHandle  // B is the index in the pool of the class: the appendix is pushed, then the method is called
	qGet8          // B is the offset: byte and boolean
	qGetU16        // char
	qGetS16        // short
	qGet32         // int, float and references
	qGet64         // long and double
	qPut8          // B is the offset
	qPut16
	qPut32
	qPut64
	qPutRef
	qGetV32 // the same for volatile fields, in the order of sequential consistency
	qGetV64
	qPutV32
	qPutV64
	qPutVRef
	qGetStatic8 // B is the address
	qGetStaticU16
	qGetStaticS16
	qGetStatic32
	qGetStatic64
	qPutStatic8
	qPutStatic16
	qPutStatic32
	qPutStatic64
	qPutStaticRef // static volatile fields use atomic access in all of these
	qLast
)

// run executes the last frame and everything that it calls, until only n frames are left or an exception leaves frame n. The result is
// where the first argument of that frame was.
func (t *Thread) run(n int) {
	vm := t.VM
	base := vm.Base
	var (
		f     *Frame
		words unsafe.Pointer // of f.Code
		pc    int            // the next word
		lp    unsafe.Pointer // local 0
		sp    unsafe.Pointer // the next free operand
		w     uint64
	)
	addr := func(p unsafe.Pointer) uint32 { return uint32(uintptr(p) - uintptr(base)) }

load: // the last frame goes on, or begins
	f = &t.frames[len(t.frames)-1]
	words = unsafe.Pointer(unsafe.SliceData(f.Code.Words))
	pc = int(f.PC) + 1
	lp, sp = unsafe.Add(base, uintptr(f.Locals)), unsafe.Add(base, uintptr(f.SP))
	if vm.stop.Load() {
		t.sp = f.SP
		t.safepoint()
	}

	for {
		w = *(*uint64)(unsafe.Add(words, pc*8))
		pc++
		switch uint16(w) {
		case op.Nop:

		case qConst:
			*(*int32)(sp) = int32(w >> 32)
			sp = unsafe.Add(sp, 8)
		case qConstRef:
			*(*uint64)(sp) = w >> 32
			sp = unsafe.Add(sp, 8)
		case qLoad:
			*(*uint64)(sp) = *(*uint64)(unsafe.Add(lp, uintptr(uint16(w>>16))*8))
			sp = unsafe.Add(sp, 8)
		case qStore:
			sp = unsafe.Add(sp, -8)
			*(*uint64)(unsafe.Add(lp, uintptr(uint16(w>>16))*8)) = *(*uint64)(sp)
		case qLoad64:
			*(*uint64)(sp) = *(*uint64)(unsafe.Add(lp, uintptr(uint16(w>>16))*8))
			sp = unsafe.Add(sp, 16)
		case qStore64:
			sp = unsafe.Add(sp, -16)
			*(*uint64)(unsafe.Add(lp, uintptr(uint16(w>>16))*8)) = *(*uint64)(sp)

		case op.Iadd:
			sp = unsafe.Add(sp, -8)
			*(*int32)(unsafe.Add(sp, -8)) += *(*int32)(sp)
		case op.Ladd:
			sp = unsafe.Add(sp, -16)
			*(*int64)(unsafe.Add(sp, -16)) += *(*int64)(sp)
		case op.Fadd:
			sp = unsafe.Add(sp, -8)
			*(*float32)(unsafe.Add(sp, -8)) += *(*float32)(sp)
		case op.Idiv:
			sp = unsafe.Add(sp, -8)
			d := *(*int32)(sp)
			if d == 0 {
				f.PC, f.SP = int32(pc-1), addr(sp)
				t.sp = f.SP
				t.Throw("java/lang/ArithmeticException", "/ by zero")
				goto throw
			}
			*(*int32)(unsafe.Add(sp, -8)) /= d // Go gives the smallest number for it divided by -1, as Java does
		case op.F2i:
			*(*int32)(unsafe.Add(sp, -8)) = f2i(float64(*(*float32)(unsafe.Add(sp, -8))))

		// OPERATIONS: the simple instructions belong here.

		case op.Goto:
			pc = int(int32(w >> 32))
			if vm.stop.Load() {
				goto poll
			}
		case op.Ifeq:
			sp = unsafe.Add(sp, -8)
			if *(*int32)(sp) == 0 {
				if b := int(int32(w >> 32)); b < pc && vm.stop.Load() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}

		case qGet32:
			o := *(*uint32)(unsafe.Add(sp, -8))
			if o == 0 {
				goto null
			}
			*(*uint64)(unsafe.Add(sp, -8)) = uint64(*(*uint32)(unsafe.Add(base, uintptr(o)+uintptr(w>>32))))
		case qPutRef:
			sp = unsafe.Add(sp, -16)
			o := *(*uint32)(sp)
			if o == 0 {
				goto null
			}
			vm.setRefAt(o+uint32(w>>32), *(*Ref)(unsafe.Add(sp, 8)))
		case op.Aaload:
			sp = unsafe.Add(sp, -8)
			o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
			if o == 0 {
				goto null
			}
			if i >= *(*uint32)(unsafe.Add(base, uintptr(o)+8)) {
				f.PC, f.SP = int32(pc-1), addr(sp)
				t.sp = f.SP
				t.outOfBounds(int32(i), int32(*(*uint32)(unsafe.Add(base, uintptr(o)+8))))
				goto throw
			}
			*(*uint64)(unsafe.Add(sp, -8)) = uint64(atomic.LoadUint32((*uint32)(unsafe.Add(base, uintptr(o)+12+uintptr(i)*4))))

		case qNew:
			f.PC, f.SP = int32(pc-1), addr(sp)
			t.sp = f.SP
			r := t.New(vm.Class(uint32(w >> 32)))
			if r == 0 {
				goto throw
			}
			*(*uint64)(sp) = uint64(r)
			sp = unsafe.Add(sp, 8)

		case qInvokeDirect:
			f.PC, f.SP = int32(pc-1), addr(sp)
			if !t.call(vm.Method(uint32(w >> 32))) {
				goto called
			}
			goto load
		case qInvokeSpecial:
			if *(*uint32)(unsafe.Add(sp, -int(uint16(w>>16))*8)) == 0 {
				goto null
			}
			f.PC, f.SP = int32(pc-1), addr(sp)
			if !t.call(vm.Method(uint32(w >> 32))) {
				goto called
			}
			goto load
		case qInvokeVirtual:
			o := *(*uint32)(unsafe.Add(sp, -int(uint16(w>>16))*8))
			if o == 0 {
				goto null
			}
			f.PC, f.SP = int32(pc-1), addr(sp)
			if !t.call(vm.ClassOf(Ref(o)).VTable[w>>32]) {
				goto called
			}
			goto load
		case qInvokeIface:
			o := *(*uint32)(unsafe.Add(sp, -int(uint16(w>>16))*8))
			if o == 0 {
				goto null
			}
			f.PC, f.SP = int32(pc-1), addr(sp)
			c := vm.ClassOf(Ref(o))
			m := c.Interface(uint32(w >> 32))
			if m == nil {
				t.sp = f.SP
				if m = t.SelectInterface(c, vm.Method(uint32(w>>32))); m == nil {
					goto throw
				}
			}
			if !t.call(m) {
				goto called
			}
			goto load

		case op.Ireturn, op.Freturn, op.Areturn:
			r := *(*uint64)(unsafe.Add(sp, -8))
			if !t.leave(f, pc, addr(sp)) {
				goto throw
			}
			*(*uint64)(lp) = r
			if len(t.frames) == n {
				return
			}
			t.frames[len(t.frames)-1].SP = addr(lp) + 8
			goto load
		case op.Lreturn, op.Dreturn:
			r := *(*uint64)(unsafe.Add(sp, -16))
			if !t.leave(f, pc, addr(sp)) {
				goto throw
			}
			*(*uint64)(lp) = r
			if len(t.frames) == n {
				return
			}
			t.frames[len(t.frames)-1].SP = addr(lp) + 16
			goto load
		case op.Return:
			if !t.leave(f, pc, addr(sp)) {
				goto throw
			}
			if len(t.frames) == n {
				return
			}
			t.frames[len(t.frames)-1].SP = addr(lp)
			goto load

		case op.Athrow:
			f.PC, f.SP = int32(pc-1), addr(sp)
			t.sp = f.SP
			t.ThrowRef(*(*Ref)(unsafe.Add(sp, -8)))
			goto throw

		default: // an instruction that is not resolved yet, or a rare one
			f.PC, f.SP = int32(pc-1), addr(sp)
			t.sp = f.SP
			if !t.slow(f, w) {
				goto throw
			}
			pc, sp = int(f.PC)+1, unsafe.Add(base, uintptr(f.SP)) // slow takes one from PC when the word has to run again
		}
		continue

	poll:
		f.PC, f.SP = int32(pc-1), addr(sp)
		t.sp = f.SP
		t.safepoint()
		continue

	null:
		f.PC, f.SP = int32(pc-1), addr(sp)
		t.sp = f.SP
		t.nullPointer(f)
		goto throw

	called: // a native method has run, or the call has failed
		if t.exc != 0 {
			goto throw
		}
		goto load // the frames may have moved
	}

throw:
	if !t.unwind(n) {
		return
	}
	goto load
}

// call begins a call from the last frame, whose SP is behind the arguments. It reports whether there is a new frame. Otherwise a native
// method has run and SP is behind its result, or an exception is pending.
func (t *Thread) call(m *Method) bool {
	n := len(t.frames)
	sp := t.frames[n-1].SP
	if !t.enter(m, sp) {
		return false
	}
	if len(t.frames) > n {
		return true
	}
	sp -= uint32(m.Args) * 8
	switch m.Ret {
	case 'V':
	case 'J', 'D':
		sp += 16
	default:
		sp += 8
	}
	t.frames[n-1].SP = sp
	return false
}

// leave ends the last frame. It reports false when its monitor was not held any more.
func (t *Thread) leave(f *Frame, pc int, sp uint32) bool {
	if f.Locked != 0 {
		f.PC = int32(pc - 1)
		t.sp = sp
		l := f.Locked
		f.Locked = 0
		if !t.Unlock(l) {
			return false
		}
	}
	t.frames = t.frames[:len(t.frames)-1]
	return true
}

func f2i(v float64) int32 {
	switch {
	case v != v:
		return 0
	case v >= math.MaxInt32:
		return math.MaxInt32
	case v <= math.MinInt32:
		return math.MinInt32
	}
	return int32(v)
}
