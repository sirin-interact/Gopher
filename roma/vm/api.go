package vm

import (
	"sync/atomic"
	"unsafe"
)

// This file has what native methods need beyond the helpers of access.go.

// Frames calls f for each frame of the thread, the last call first, until it returns false. pc is for Method.Line.
func (t *Thread) Frames(f func(m *Method, pc int32) bool) {
	for i := len(t.frames) - 1; i >= 0; i-- {
		if k := &t.frames[i]; !f(k.M, k.PC) {
			return
		}
	}
}

// Caller returns the class of the nth Java method below the native one that runs, where 0 is who called it.
func (t *Thread) Caller(n int) *Class {
	if i := len(t.frames) - 2 - n; i >= 0 {
		return t.frames[i].M.Class
	}
	return nil
}

// Class of a mirror, or nil with a NullPointerException for null.
func (t *Thread) Class(mirror Ref) *Class {
	if mirror == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return nil
	}
	return t.VM.OfMirror(mirror)
}

// Pointer is the address of something in the space, or of foreign memory when a is beyond 4 GiB. It may be wrong, as in every use of
// Unsafe.
func (vm *VM) Pointer(a int64) unsafe.Pointer {
	if uint64(a) < 1<<32 {
		return vm.at(uint32(a))
	}
	p := uintptr(a)
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// Address is what Unsafe means by an object and an offset. Without an object, the offset is the address.
func (vm *VM) Address(o Ref, off int64) unsafe.Pointer {
	if o == 0 {
		return vm.Pointer(off)
	}
	return vm.at(uint32(int64(o) + off))
}

// StoreRef writes a reference to an address in the space, in the order of sequential consistency.
func (vm *VM) StoreRef(p unsafe.Pointer, v Ref) {
	vm.setRefAt(uint32(uintptr(p)-uintptr(vm.Base)), v)
}

// SwapRef is compareAndSet for references.
func (vm *VM) SwapRef(p unsafe.Pointer, old, v Ref) bool {
	if vm.Heap.Marking() {
		vm.Heap.Pre(old)
	}
	return atomic.CompareAndSwapUint32((*uint32)(p), uint32(old), uint32(v))
}

// Hold keeps what was read from a field alive until the native method returns, when Java code could drop the field meanwhile.
func (t *Thread) Hold(r Ref) { t.held = append(t.held, r) }

// Bits of a result.
func Int(v int32) uint64  { return uint64(uint32(v)) }
func Long(v int64) uint64 { return uint64(v) }
func Bool(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}

// CopyNew copies a part of an object into one of the same kind that nobody else knows yet.
func (vm *VM) CopyNew(to, from Ref, off, n uint32) {
	copy(unsafe.Slice((*byte)(vm.at(uint32(to)+off)), n), unsafe.Slice((*byte)(vm.at(uint32(from)+off)), n))
}

// CopyBytes copies between arrays of numbers, which may be the same one.
func (vm *VM) CopyBytes(to Ref, j uint32, from Ref, i, n uint32) {
	copy(unsafe.Slice((*byte)(vm.at(uint32(to)+j)), n), unsafe.Slice((*byte)(vm.at(uint32(from)+i)), n))
}

// CopyRefs copies elements between arrays of references, which may be the same one. Nobody sees half of a reference.
func (vm *VM) CopyRefs(to Ref, j int, from Ref, i, n int) {
	d := unsafe.Slice((*uint32)(vm.at(uint32(to)+12+uint32(j)*4)), n)
	s := unsafe.Slice((*uint32)(vm.at(uint32(from)+12+uint32(i)*4)), n)
	if vm.Heap.Marking() {
		for k := range d {
			vm.Heap.Pre(Ref(atomic.LoadUint32(&d[k])))
		}
	}
	copy(d, s) // moves whole words, as both are aligned to 4 bytes
}
