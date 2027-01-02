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
	qInvokeHandle  // B is the index in VM.sites: its appendix is pushed, then its method is called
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
	qGetV8 // the same for volatile fields, in the same order
	qGetVU16
	qGetVS16
	qGetV32
	qGetV64
	qPutV8
	qPutV16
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

		index, length int32 // of an access that is out of bounds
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

		case op.Isub:
			sp = unsafe.Add(sp, -8)
			{
				p := (*int32)(unsafe.Add(sp, -8))
				a, b := *p, *(*int32)(sp)
				*p = a - b
			}
		case op.Imul:
			sp = unsafe.Add(sp, -8)
			{
				p := (*int32)(unsafe.Add(sp, -8))
				a, b := *p, *(*int32)(sp)
				*p = a * b
			}
		case op.Iand:
			sp = unsafe.Add(sp, -8)
			{
				p := (*int32)(unsafe.Add(sp, -8))
				a, b := *p, *(*int32)(sp)
				*p = a & b
			}
		case op.Ior:
			sp = unsafe.Add(sp, -8)
			{
				p := (*int32)(unsafe.Add(sp, -8))
				a, b := *p, *(*int32)(sp)
				*p = a | b
			}
		case op.Ixor:
			sp = unsafe.Add(sp, -8)
			{
				p := (*int32)(unsafe.Add(sp, -8))
				a, b := *p, *(*int32)(sp)
				*p = a ^ b
			}
		case op.Lsub:
			sp = unsafe.Add(sp, -16)
			{
				p := (*int64)(unsafe.Add(sp, -16))
				a, b := *p, *(*int64)(sp)
				*p = a - b
			}
		case op.Lmul:
			sp = unsafe.Add(sp, -16)
			{
				p := (*int64)(unsafe.Add(sp, -16))
				a, b := *p, *(*int64)(sp)
				*p = a * b
			}
		case op.Land:
			sp = unsafe.Add(sp, -16)
			{
				p := (*int64)(unsafe.Add(sp, -16))
				a, b := *p, *(*int64)(sp)
				*p = a & b
			}
		case op.Lor:
			sp = unsafe.Add(sp, -16)
			{
				p := (*int64)(unsafe.Add(sp, -16))
				a, b := *p, *(*int64)(sp)
				*p = a | b
			}
		case op.Lxor:
			sp = unsafe.Add(sp, -16)
			{
				p := (*int64)(unsafe.Add(sp, -16))
				a, b := *p, *(*int64)(sp)
				*p = a ^ b
			}
		case op.Fsub:
			sp = unsafe.Add(sp, -8)
			{
				p := (*float32)(unsafe.Add(sp, -8))
				a, b := *p, *(*float32)(sp)
				*p = a - b
			}
		case op.Fmul:
			sp = unsafe.Add(sp, -8)
			{
				p := (*float32)(unsafe.Add(sp, -8))
				a, b := *p, *(*float32)(sp)
				*p = a * b
			}
		case op.Fdiv:
			sp = unsafe.Add(sp, -8)
			{
				p := (*float32)(unsafe.Add(sp, -8))
				a, b := *p, *(*float32)(sp)
				*p = a / b
			}
		case op.Dsub:
			sp = unsafe.Add(sp, -16)
			{
				p := (*float64)(unsafe.Add(sp, -16))
				a, b := *p, *(*float64)(sp)
				*p = a - b
			}
		case op.Dmul:
			sp = unsafe.Add(sp, -16)
			{
				p := (*float64)(unsafe.Add(sp, -16))
				a, b := *p, *(*float64)(sp)
				*p = a * b
			}
		case op.Ddiv:
			sp = unsafe.Add(sp, -16)
			{
				p := (*float64)(unsafe.Add(sp, -16))
				a, b := *p, *(*float64)(sp)
				*p = a / b
			}
		case op.Dadd:
			sp = unsafe.Add(sp, -16)
			{
				p := (*float64)(unsafe.Add(sp, -16))
				a, b := *p, *(*float64)(sp)
				*p = a + b
			}
		case op.Frem:
			sp = unsafe.Add(sp, -8)
			{
				p := (*float32)(unsafe.Add(sp, -8))
				a, b := *p, *(*float32)(sp)
				*p = float32(rem(float64(a), float64(b)))
			}
		case op.Drem:
			sp = unsafe.Add(sp, -16)
			{
				p := (*float64)(unsafe.Add(sp, -16))
				a, b := *p, *(*float64)(sp)
				*p = rem(a, b)
			}
		case op.Irem:
			if *(*int32)(unsafe.Add(sp, -8)) == 0 {
				goto divide
			}
			sp = unsafe.Add(sp, -8)
			*(*int32)(unsafe.Add(sp, -8)) %= *(*int32)(sp)
		case op.Ldiv:
			if *(*int64)(unsafe.Add(sp, -16)) == 0 {
				goto divide
			}
			sp = unsafe.Add(sp, -16)
			*(*int64)(unsafe.Add(sp, -16)) /= *(*int64)(sp)
		case op.Lrem:
			if *(*int64)(unsafe.Add(sp, -16)) == 0 {
				goto divide
			}
			sp = unsafe.Add(sp, -16)
			*(*int64)(unsafe.Add(sp, -16)) %= *(*int64)(sp)
		case op.Ineg:
			p := (*int32)(unsafe.Add(sp, -8))
			*p = -*p
		case op.Fneg:
			p := (*float32)(unsafe.Add(sp, -8))
			*p = -*p
		case op.Lneg:
			p := (*int64)(unsafe.Add(sp, -16))
			*p = -*p
		case op.Dneg:
			p := (*float64)(unsafe.Add(sp, -16))
			*p = -*p
		case op.Ishl:
			sp = unsafe.Add(sp, -8)
			*(*int32)(unsafe.Add(sp, -8)) <<= *(*uint32)(sp) & 31
		case op.Ishr:
			sp = unsafe.Add(sp, -8)
			*(*int32)(unsafe.Add(sp, -8)) >>= *(*uint32)(sp) & 31
		case op.Iushr:
			sp = unsafe.Add(sp, -8)
			*(*uint32)(unsafe.Add(sp, -8)) >>= *(*uint32)(sp) & 31
		case op.Lshl:
			sp = unsafe.Add(sp, -8)
			*(*int64)(unsafe.Add(sp, -16)) <<= *(*uint32)(sp) & 63
		case op.Lshr:
			sp = unsafe.Add(sp, -8)
			*(*int64)(unsafe.Add(sp, -16)) >>= *(*uint32)(sp) & 63
		case op.Lushr:
			sp = unsafe.Add(sp, -8)
			*(*uint64)(unsafe.Add(sp, -16)) >>= *(*uint32)(sp) & 63
		case op.Lcmp:
			sp = unsafe.Add(sp, -24)
			{
				p := unsafe.Add(sp, -8)
				a, b := *(*int64)(p), *(*int64)(unsafe.Add(p, 16))
				r := int32(0)
				switch {
				case a < b:
					r = -1
				case a > b:
					r = 1
				}
				*(*int32)(p) = r
			}
		case op.Fcmpl:
			sp = unsafe.Add(sp, -8)
			{
				p := unsafe.Add(sp, -8)
				a, b := *(*float32)(p), *(*float32)(unsafe.Add(p, 8))
				r := int32(-1)
				switch {
				case a < b:
					r = -1
				case a > b:
					r = 1
				case a == b:
					r = 0
				}
				*(*int32)(p) = r
			}
		case op.Fcmpg:
			sp = unsafe.Add(sp, -8)
			{
				p := unsafe.Add(sp, -8)
				a, b := *(*float32)(p), *(*float32)(unsafe.Add(p, 8))
				r := int32(1)
				switch {
				case a < b:
					r = -1
				case a > b:
					r = 1
				case a == b:
					r = 0
				}
				*(*int32)(p) = r
			}
		case op.Dcmpl:
			sp = unsafe.Add(sp, -24)
			{
				p := unsafe.Add(sp, -8)
				a, b := *(*float64)(p), *(*float64)(unsafe.Add(p, 16))
				r := int32(-1)
				switch {
				case a < b:
					r = -1
				case a > b:
					r = 1
				case a == b:
					r = 0
				}
				*(*int32)(p) = r
			}
		case op.Dcmpg:
			sp = unsafe.Add(sp, -24)
			{
				p := unsafe.Add(sp, -8)
				a, b := *(*float64)(p), *(*float64)(unsafe.Add(p, 16))
				r := int32(1)
				switch {
				case a < b:
					r = -1
				case a > b:
					r = 1
				case a == b:
					r = 0
				}
				*(*int32)(p) = r
			}
		case op.I2l:
			{
				p := unsafe.Add(sp, -8)
				v := *(*int32)(p)
				*(*int64)(p) = int64(v)
				sp = unsafe.Add(sp, 8)
			}
		case op.I2f:
			{
				p := unsafe.Add(sp, -8)
				v := *(*int32)(p)
				*(*float32)(p) = float32(v)
			}
		case op.I2d:
			{
				p := unsafe.Add(sp, -8)
				v := *(*int32)(p)
				*(*float64)(p) = float64(v)
				sp = unsafe.Add(sp, 8)
			}
		case op.L2i:
			{
				p := unsafe.Add(sp, -16)
				v := *(*int64)(p)
				*(*int32)(p) = int32(v)
				sp = unsafe.Add(sp, -8)
			}
		case op.L2f:
			{
				p := unsafe.Add(sp, -16)
				v := *(*int64)(p)
				*(*float32)(p) = float32(v)
				sp = unsafe.Add(sp, -8)
			}
		case op.L2d:
			{
				p := unsafe.Add(sp, -16)
				v := *(*int64)(p)
				*(*float64)(p) = float64(v)
			}
		case op.F2l:
			{
				p := unsafe.Add(sp, -8)
				v := *(*float32)(p)
				*(*int64)(p) = f2l(float64(v))
				sp = unsafe.Add(sp, 8)
			}
		case op.F2d:
			{
				p := unsafe.Add(sp, -8)
				v := *(*float32)(p)
				*(*float64)(p) = float64(v)
				sp = unsafe.Add(sp, 8)
			}
		case op.D2i:
			{
				p := unsafe.Add(sp, -16)
				v := *(*float64)(p)
				*(*int32)(p) = f2i(v)
				sp = unsafe.Add(sp, -8)
			}
		case op.D2l:
			{
				p := unsafe.Add(sp, -16)
				v := *(*float64)(p)
				*(*int64)(p) = f2l(v)
			}
		case op.D2f:
			{
				p := unsafe.Add(sp, -16)
				v := *(*float64)(p)
				*(*float32)(p) = float32(v)
				sp = unsafe.Add(sp, -8)
			}
		case op.I2b:
			{
				p := unsafe.Add(sp, -8)
				v := *(*int32)(p)
				*(*int32)(p) = int32(int8(v))
			}
		case op.I2c:
			{
				p := unsafe.Add(sp, -8)
				v := *(*int32)(p)
				*(*int32)(p) = int32(uint16(v))
			}
		case op.I2s:
			{
				p := unsafe.Add(sp, -8)
				v := *(*int32)(p)
				*(*int32)(p) = int32(int16(v))
			}
		case op.Pop:
			sp = unsafe.Add(sp, -8)
		case op.Pop2:
			sp = unsafe.Add(sp, -16)
		case op.Dup:
			*(*uint64)(sp) = *(*uint64)(unsafe.Add(sp, -8))
			sp = unsafe.Add(sp, 8)
		case op.DupX1:
			{
				v1 := *(*uint64)(unsafe.Add(sp, -8))
				v2 := *(*uint64)(unsafe.Add(sp, -16))
				*(*uint64)(unsafe.Add(sp, -16)) = v1
				*(*uint64)(unsafe.Add(sp, -8)) = v2
				*(*uint64)(unsafe.Add(sp, 0)) = v1
				sp = unsafe.Add(sp, 8)
			}
		case op.DupX2:
			{
				v1 := *(*uint64)(unsafe.Add(sp, -8))
				v2 := *(*uint64)(unsafe.Add(sp, -16))
				v3 := *(*uint64)(unsafe.Add(sp, -24))
				*(*uint64)(unsafe.Add(sp, -24)) = v1
				*(*uint64)(unsafe.Add(sp, -16)) = v3
				*(*uint64)(unsafe.Add(sp, -8)) = v2
				*(*uint64)(unsafe.Add(sp, 0)) = v1
				sp = unsafe.Add(sp, 8)
			}
		case op.Dup2:
			{
				v1 := *(*uint64)(unsafe.Add(sp, -8))
				v2 := *(*uint64)(unsafe.Add(sp, -16))
				*(*uint64)(unsafe.Add(sp, -16)) = v2
				*(*uint64)(unsafe.Add(sp, -8)) = v1
				*(*uint64)(unsafe.Add(sp, 0)) = v2
				*(*uint64)(unsafe.Add(sp, 8)) = v1
				sp = unsafe.Add(sp, 16)
			}
		case op.Dup2X1:
			{
				v1 := *(*uint64)(unsafe.Add(sp, -8))
				v2 := *(*uint64)(unsafe.Add(sp, -16))
				v3 := *(*uint64)(unsafe.Add(sp, -24))
				*(*uint64)(unsafe.Add(sp, -24)) = v2
				*(*uint64)(unsafe.Add(sp, -16)) = v1
				*(*uint64)(unsafe.Add(sp, -8)) = v3
				*(*uint64)(unsafe.Add(sp, 0)) = v2
				*(*uint64)(unsafe.Add(sp, 8)) = v1
				sp = unsafe.Add(sp, 16)
			}
		case op.Dup2X2:
			{
				v1 := *(*uint64)(unsafe.Add(sp, -8))
				v2 := *(*uint64)(unsafe.Add(sp, -16))
				v3 := *(*uint64)(unsafe.Add(sp, -24))
				v4 := *(*uint64)(unsafe.Add(sp, -32))
				*(*uint64)(unsafe.Add(sp, -32)) = v2
				*(*uint64)(unsafe.Add(sp, -24)) = v1
				*(*uint64)(unsafe.Add(sp, -16)) = v4
				*(*uint64)(unsafe.Add(sp, -8)) = v3
				*(*uint64)(unsafe.Add(sp, 0)) = v2
				*(*uint64)(unsafe.Add(sp, 8)) = v1
				sp = unsafe.Add(sp, 16)
			}
		case op.Swap:
			{
				v1 := *(*uint64)(unsafe.Add(sp, -8))
				v2 := *(*uint64)(unsafe.Add(sp, -16))
				*(*uint64)(unsafe.Add(sp, -16)) = v1
				*(*uint64)(unsafe.Add(sp, -8)) = v2
			}
		case op.Ifne:
			sp = unsafe.Add(sp, -8)
			if *(*int32)(sp) != 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.Iflt:
			sp = unsafe.Add(sp, -8)
			if *(*int32)(sp) < 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.Ifge:
			sp = unsafe.Add(sp, -8)
			if *(*int32)(sp) >= 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.Ifgt:
			sp = unsafe.Add(sp, -8)
			if *(*int32)(sp) > 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.Ifle:
			sp = unsafe.Add(sp, -8)
			if *(*int32)(sp) <= 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.Ifnull:
			sp = unsafe.Add(sp, -8)
			if *(*uint32)(sp) == 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.Ifnonnull:
			sp = unsafe.Add(sp, -8)
			if *(*uint32)(sp) != 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfIcmpeq:
			sp = unsafe.Add(sp, -16)
			if *(*int32)(sp) == *(*int32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfIcmpne:
			sp = unsafe.Add(sp, -16)
			if *(*int32)(sp) != *(*int32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfIcmplt:
			sp = unsafe.Add(sp, -16)
			if *(*int32)(sp) < *(*int32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfIcmpge:
			sp = unsafe.Add(sp, -16)
			if *(*int32)(sp) >= *(*int32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfIcmpgt:
			sp = unsafe.Add(sp, -16)
			if *(*int32)(sp) > *(*int32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfIcmple:
			sp = unsafe.Add(sp, -16)
			if *(*int32)(sp) <= *(*int32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfAcmpeq:
			sp = unsafe.Add(sp, -16)
			if *(*uint32)(sp) == *(*uint32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.IfAcmpne:
			sp = unsafe.Add(sp, -16)
			if *(*uint32)(sp) != *(*uint32)(unsafe.Add(sp, 8)) {
				if b := int(int32(w >> 32)); b < pc && t.again() {
					pc = b
					goto poll
				} else {
					pc = b
				}
			}
		case op.Iinc:
			*(*int32)(unsafe.Add(lp, uintptr(uint16(w>>16))*8)) += int32(w >> 32)
		case op.Iaload:
			sp = unsafe.Add(sp, -8)
			{
				o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				p := unsafe.Add(a, 12+uintptr(i)<<2)
				*(*int32)(unsafe.Add(sp, -8)) = *(*int32)(p)
			}
		case op.Faload:
			sp = unsafe.Add(sp, -8)
			{
				o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				p := unsafe.Add(a, 12+uintptr(i)<<2)
				*(*int32)(unsafe.Add(sp, -8)) = *(*int32)(p)
			}
		case op.Baload:
			sp = unsafe.Add(sp, -8)
			{
				o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				p := unsafe.Add(a, 12+uintptr(i)<<0)
				*(*int32)(unsafe.Add(sp, -8)) = int32(*(*int8)(p))
			}
		case op.Caload:
			sp = unsafe.Add(sp, -8)
			{
				o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				p := unsafe.Add(a, 12+uintptr(i)<<1)
				*(*int32)(unsafe.Add(sp, -8)) = int32(*(*uint16)(p))
			}
		case op.Saload:
			sp = unsafe.Add(sp, -8)
			{
				o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				p := unsafe.Add(a, 12+uintptr(i)<<1)
				*(*int32)(unsafe.Add(sp, -8)) = int32(*(*int16)(p))
			}
		case op.Laload:
			sp = unsafe.Add(sp, -8)
			{
				o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				p := unsafe.Add(a, 16+uintptr(i)<<3)
				*(*uint64)(unsafe.Add(sp, -8)) = *(*uint64)(p)
			}
			sp = unsafe.Add(sp, 8)
		case op.Daload:
			sp = unsafe.Add(sp, -8)
			{
				o, i := *(*uint32)(unsafe.Add(sp, -8)), *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				p := unsafe.Add(a, 16+uintptr(i)<<3)
				*(*uint64)(unsafe.Add(sp, -8)) = *(*uint64)(p)
			}
			sp = unsafe.Add(sp, 8)
		case op.Iastore:
			sp = unsafe.Add(sp, -24)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				*(*uint32)(unsafe.Add(a, 12+uintptr(i)<<2)) = *(*uint32)(unsafe.Add(sp, 16))
			}
		case op.Fastore:
			sp = unsafe.Add(sp, -24)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				*(*uint32)(unsafe.Add(a, 12+uintptr(i)<<2)) = *(*uint32)(unsafe.Add(sp, 16))
			}
		case op.Castore:
			sp = unsafe.Add(sp, -24)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				*(*uint16)(unsafe.Add(a, 12+uintptr(i)<<1)) = *(*uint16)(unsafe.Add(sp, 16))
			}
		case op.Sastore:
			sp = unsafe.Add(sp, -24)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				*(*uint16)(unsafe.Add(a, 12+uintptr(i)<<1)) = *(*uint16)(unsafe.Add(sp, 16))
			}
		case op.Lastore:
			sp = unsafe.Add(sp, -32)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				*(*uint64)(unsafe.Add(a, 16+uintptr(i)<<3)) = *(*uint64)(unsafe.Add(sp, 16))
			}
		case op.Dastore:
			sp = unsafe.Add(sp, -32)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				*(*uint64)(unsafe.Add(a, 16+uintptr(i)<<3)) = *(*uint64)(unsafe.Add(sp, 16))
			}
		case op.Bastore:
			sp = unsafe.Add(sp, -24)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				v := *(*uint8)(unsafe.Add(sp, 16))
				if *(*uint32)(a) == vm.Well.Arrays['Z'].Index {
					v &= 1
				}
				*(*uint8)(unsafe.Add(a, 12+uintptr(i))) = v
			}
		case op.Aastore:
			sp = unsafe.Add(sp, -24)
			{
				o, i := *(*uint32)(sp), *(*uint32)(unsafe.Add(sp, 8))
				if o == 0 {
					goto null
				}
				a := unsafe.Add(base, uintptr(o))
				if i >= *(*uint32)(unsafe.Add(a, 8)) {
					index, length = int32(i), *(*int32)(unsafe.Add(a, 8))
					goto bounds
				}
				v := *(*Ref)(unsafe.Add(sp, 16))
				if v != 0 {
					if e := vm.ClassOf(Ref(o)).Elem; e != vm.ClassOf(v) && !vm.ClassOf(v).Is(e) {
						f.PC, f.SP = int32(pc-1), addr(sp)
						t.sp = f.SP
						t.Throw("java/lang/ArrayStoreException", vm.ClassOf(v).External())
						goto throw
					}
				}
				vm.setRefAt(o+12+i<<2, v)
			}
		case op.Arraylength:
			{
				o := *(*uint32)(unsafe.Add(sp, -8))
				if o == 0 {
					goto null
				}
				*(*uint64)(unsafe.Add(sp, -8)) = uint64(*(*uint32)(unsafe.Add(base, uintptr(o)+8)))
			}
		case qGet8, qGetV8:
			{
				o := *(*uint32)(unsafe.Add(sp, -8))
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*int32)(unsafe.Add(sp, -8)) = int32(*(*int8)(p))
			}
		case qGetU16, qGetVU16:
			{
				o := *(*uint32)(unsafe.Add(sp, -8))
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*int32)(unsafe.Add(sp, -8)) = int32(*(*uint16)(p))
			}
		case qGetS16, qGetVS16:
			{
				o := *(*uint32)(unsafe.Add(sp, -8))
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*int32)(unsafe.Add(sp, -8)) = int32(*(*int16)(p))
			}
		case qGet64:
			{
				o := *(*uint32)(unsafe.Add(sp, -8))
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint64)(unsafe.Add(sp, -8)) = *(*uint64)(p)
			}
			sp = unsafe.Add(sp, 8)
		case qGetV32:
			{
				o := *(*uint32)(unsafe.Add(sp, -8))
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint64)(unsafe.Add(sp, -8)) = uint64(atomic.LoadUint32((*uint32)(p)))
			}
		case qGetV64:
			{
				o := *(*uint32)(unsafe.Add(sp, -8))
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint64)(unsafe.Add(sp, -8)) = atomic.LoadUint64((*uint64)(p))
			}
			sp = unsafe.Add(sp, 8)
		case qPut8:
			sp = unsafe.Add(sp, -16)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint8)(p) = *(*uint8)(unsafe.Add(sp, 8))
			}
		case qPut16:
			sp = unsafe.Add(sp, -16)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint16)(p) = *(*uint16)(unsafe.Add(sp, 8))
			}
		case qPut32:
			sp = unsafe.Add(sp, -16)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint32)(p) = *(*uint32)(unsafe.Add(sp, 8))
			}
		case qPut64:
			sp = unsafe.Add(sp, -24)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint64)(p) = *(*uint64)(unsafe.Add(sp, 8))
			}
		case qPutV8:
			sp = unsafe.Add(sp, -16)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint8)(p) = *(*uint8)(unsafe.Add(sp, 8))
				atomic.AddUint32(&t.fence, 1)
			}
		case qPutV16:
			sp = unsafe.Add(sp, -16)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				*(*uint16)(p) = *(*uint16)(unsafe.Add(sp, 8))
				atomic.AddUint32(&t.fence, 1)
			}
		case qPutV32:
			sp = unsafe.Add(sp, -16)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				atomic.StoreUint32((*uint32)(p), *(*uint32)(unsafe.Add(sp, 8)))
			}
		case qPutV64:
			sp = unsafe.Add(sp, -24)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				atomic.StoreUint64((*uint64)(p), *(*uint64)(unsafe.Add(sp, 8)))
			}
		case qPutVRef:
			sp = unsafe.Add(sp, -16)
			{
				o := *(*uint32)(sp)
				if o == 0 {
					goto null
				}
				p := unsafe.Add(base, uintptr(o)+uintptr(w>>32))
				vm.setRefAt(o+uint32(w>>32), *(*Ref)(unsafe.Add(sp, 8)))
				_ = p
			}
		case qGetStatic8:
			{
				p := unsafe.Add(base, uintptr(w>>32))
				*(*int32)(sp) = int32(*(*int8)(p))
			}
			sp = unsafe.Add(sp, 8)
		case qGetStaticU16:
			{
				p := unsafe.Add(base, uintptr(w>>32))
				*(*int32)(sp) = int32(*(*uint16)(p))
			}
			sp = unsafe.Add(sp, 8)
		case qGetStaticS16:
			{
				p := unsafe.Add(base, uintptr(w>>32))
				*(*int32)(sp) = int32(*(*int16)(p))
			}
			sp = unsafe.Add(sp, 8)
		case qGetStatic32:
			{
				p := unsafe.Add(base, uintptr(w>>32))
				*(*uint64)(sp) = uint64(atomic.LoadUint32((*uint32)(p)))
			}
			sp = unsafe.Add(sp, 8)
		case qGetStatic64:
			{
				p := unsafe.Add(base, uintptr(w>>32))
				*(*uint64)(sp) = atomic.LoadUint64((*uint64)(p))
			}
			sp = unsafe.Add(sp, 16)
		case qPutStatic8:
			sp = unsafe.Add(sp, -8)
			{
				p := unsafe.Add(base, uintptr(w>>32))
				*(*uint8)(p) = *(*uint8)(sp)
			}
		case qPutStatic16:
			sp = unsafe.Add(sp, -8)
			{
				p := unsafe.Add(base, uintptr(w>>32))
				*(*uint16)(p) = *(*uint16)(sp)
			}
		case qPutStatic32:
			sp = unsafe.Add(sp, -8)
			{
				p := unsafe.Add(base, uintptr(w>>32))
				atomic.StoreUint32((*uint32)(p), *(*uint32)(sp))
			}
		case qPutStatic64:
			sp = unsafe.Add(sp, -16)
			{
				p := unsafe.Add(base, uintptr(w>>32))
				atomic.StoreUint64((*uint64)(p), *(*uint64)(sp))
			}
		case qPutStaticRef:
			sp = unsafe.Add(sp, -8)
			vm.setRefAt(uint32(w>>32), *(*Ref)(sp))
		case qConst64:
			*(*uint64)(sp) = f.Code.Longs[w>>32]
			sp = unsafe.Add(sp, 16)
		case qNewArray:
			f.PC, f.SP = int32(pc-1), addr(sp)
			t.sp = f.SP
			{
				r := t.NewArray(vm.Class(uint32(w>>32)), int(*(*int32)(unsafe.Add(sp, -8))))
				if r == 0 {
					goto throw
				}
				*(*uint64)(unsafe.Add(sp, -8)) = uint64(r)
			}
		case qCast:
			if o := *(*Ref)(unsafe.Add(sp, -8)); o != 0 {
				if c, d := vm.ClassOf(o), vm.Class(uint32(w>>32)); c != d && !c.Is(d) {
					f.PC, f.SP = int32(pc-1), addr(sp)
					t.sp = f.SP
					t.castFailed(o, d)
					goto throw
				}
			}
		case qInstance:
			if o := *(*Ref)(unsafe.Add(sp, -8)); o != 0 {
				r := uint64(0)
				if c, d := vm.ClassOf(o), vm.Class(uint32(w>>32)); c == d || c.Is(d) {
					r = 1
				}
				*(*uint64)(unsafe.Add(sp, -8)) = r
			}
		case op.Monitorenter:
			f.PC, f.SP = int32(pc-1), addr(sp)
			t.sp = f.SP
			if !t.Lock(*(*Ref)(unsafe.Add(sp, -8))) {
				goto throw
			}
			sp = unsafe.Add(sp, -8)
		case op.Monitorexit:
			f.PC, f.SP = int32(pc-1), addr(sp)
			t.sp = f.SP
			if !t.Unlock(*(*Ref)(unsafe.Add(sp, -8))) {
				goto throw
			}
			sp = unsafe.Add(sp, -8)
		case op.Tableswitch, op.Lookupswitch:
			sp = unsafe.Add(sp, -8)
			{
				b := f.Code.Switches[w>>32].find(*(*int32)(sp))
				if b < pc && t.again() {
					pc = b
					goto poll
				}
				pc = b
			}
		case op.Jsr:
			*(*uint64)(sp) = uint64(pc)
			sp = unsafe.Add(sp, 8)
			pc = int(int32(w >> 32))
		case op.Ret:
			pc = int(*(*uint64)(unsafe.Add(lp, uintptr(uint16(w>>16))*8)))

		case op.Goto:
			if b := int(int32(w >> 32)); b < pc && t.again() {
				pc = b
				goto poll
			} else {
				pc = b
			}
		case op.Ifeq:
			sp = unsafe.Add(sp, -8)
			if *(*int32)(sp) == 0 {
				if b := int(int32(w >> 32)); b < pc && t.again() {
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
		case qInvokeHandle:
			s := &(*vm.sites.Load())[w>>32]
			if s.Appendix != 0 { // the verifier has not counted this slot, but every frame has room for some more
				*(*uint64)(sp) = uint64(s.Appendix)
				sp = unsafe.Add(sp, 8)
			}
			f.PC, f.SP = int32(pc-1), addr(sp)
			if !t.call(s.M) {
				goto called
			}
			goto load
		case qInvokeVirtual:
			o := *(*uint32)(unsafe.Add(sp, -int(uint16(w>>16))*8))
			if o == 0 {
				goto null
			}
			f.PC, f.SP = int32(pc-1), addr(sp)
			c := vm.ClassOf(Ref(o))
			if l := f.Code.Seen.Load(); l != nil {
				(*l)[pc-1] = c.Index
			}
			if !t.call(c.VTable[w>>32]) {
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
			if l := f.Code.Seen.Load(); l != nil {
				(*l)[pc-1] = c.Index
			}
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
			n := len(t.frames)
			if !t.slow(f, w) {
				goto throw
			}
			if len(t.frames) > n {
				goto load
			}
			f = &t.frames[n-1]                                    // Java code may have run and moved the frames
			pc, sp = int(f.PC)+1, unsafe.Add(base, uintptr(f.SP)) // slow takes one from PC when the word has to run again
		}
		continue

	poll:
		f.PC, f.SP = int32(pc-1), addr(sp)
		t.sp = f.SP
		if vm.stop.Load() {
			t.safepoint()
		}
		if t.spins < 0 { // this loop may be a hot one
			if t.spins = spins; t.hand != nil {
				t.serve()
			}
			c := f.Code
			c.turns++
			if f.SP == f.Locals+uint32(f.M.Locals)*8 && vm.jit.on {
				if c.watch(); c.turns*spins >= vm.jit.loops {
					ret := f.M.Ret
					if ran, ended := t.loop(f, int32(pc)); ran {
						if *t.exc != 0 {
							goto throw
						}
						if !ended {
							goto load
						}
						if len(t.frames) == n {
							return
						}
						size := uint32(8)
						switch ret {
						case 'V':
							size = 0
						case 'J', 'D':
							size = 16
						}
						t.frames[len(t.frames)-1].SP = addr(lp) + size
						goto load
					}
				}
			}
		}
		continue

	null:
		f.PC, f.SP = int32(pc-1), addr(sp)
		t.sp = f.SP
		t.nullPointer(f)
		goto throw

	divide:
		f.PC, f.SP = int32(pc-1), addr(sp)
		t.sp = f.SP
		t.Throw("java/lang/ArithmeticException", "/ by zero")
		goto throw

	bounds:
		f.PC, f.SP = int32(pc-1), addr(sp)
		t.sp = f.SP
		t.outOfBounds(index, length)
		goto throw

	called: // a native method has run, or the call has failed
		if *t.exc != 0 {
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

// spins is how often a thread jumps back before somebody looks where.
const spins = 1000

// again is called for each jump back.
func (t *Thread) again() bool {
	t.spins--
	return t.spins < 0 || t.VM.stop.Load()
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

func f2l(v float64) int64 {
	switch {
	case v != v:
		return 0
	case v >= math.MaxInt64:
		return math.MaxInt64
	case v <= math.MinInt64:
		return math.MinInt64
	}
	return int64(v)
}

// find returns the word where a switch goes on.
func (s *Switch) find(k int32) int {
	if s.Dense {
		if i := uint32(k) - uint32(s.Low); i < uint32(len(s.Targets)) {
			return int(s.Targets[i])
		}
		return int(s.Default)
	}
	lo, hi := 0, len(s.Keys)
	for lo < hi {
		if m := int(uint(lo+hi) >> 1); s.Keys[m] < k {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(s.Keys) && s.Keys[lo] == k {
		return int(s.Targets[lo])
	}
	return int(s.Default)
}

// rem is the operator %. NaN has the same bits as on a real machine, which nobody promises but some print.
func rem(a, b float64) float64 {
	if a != a || b != b {
		return math.Float64frombits(0x7ff8000000000000)
	}
	if math.IsInf(a, 0) || b == 0 {
		zero := b - b
		return zero / zero
	}
	return math.Mod(a, b)
}
