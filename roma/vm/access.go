package vm

import (
	"sync/atomic"
	"unsafe"
)

// The helpers below are the only way in which code outside of the interpreter and the heap touches objects. They do not check for null.

func (vm *VM) at(a uint32) unsafe.Pointer { return unsafe.Add(vm.Base, uintptr(a)) }
func (vm *VM) slot(a uint32) *uint64      { return (*uint64)(unsafe.Add(vm.Base, uintptr(a))) }

// ClassOf returns the class of an object.
func (vm *VM) ClassOf(r Ref) *Class { return vm.Class(*(*uint32)(vm.at(uint32(r)))) }

// Class returns the class with an index.
func (vm *VM) Class(i uint32) *Class { return (*vm.classes.Load())[i] }

// Method returns the method with an ID.
func (vm *VM) Method(id uint32) *Method { return (*vm.methods.Load())[id] }

func (vm *VM) Int(r Ref, off uint32) int32       { return *(*int32)(vm.at(uint32(r) + off)) }
func (vm *VM) SetInt(r Ref, off uint32, v int32) { *(*int32)(vm.at(uint32(r) + off)) = v }
func (vm *VM) Byte(r Ref, off uint32) int8       { return *(*int8)(vm.at(uint32(r) + off)) }
func (vm *VM) SetByte(r Ref, off uint32, v int8) { *(*int8)(vm.at(uint32(r) + off)) = v }
func (vm *VM) Short(r Ref, off uint32) int16     { return *(*int16)(vm.at(uint32(r) + off)) }
func (vm *VM) SetShort(r Ref, off uint32, v int16) {
	*(*int16)(vm.at(uint32(r) + off)) = v
}
func (vm *VM) Long(r Ref, off uint32) int64 { return *(*int64)(vm.at(uint32(r) + off)) }
func (vm *VM) SetLong(r Ref, off uint32, v int64) {
	*(*int64)(vm.at(uint32(r) + off)) = v
}
func (vm *VM) Ref(r Ref, off uint32) Ref {
	return Ref(atomic.LoadUint32((*uint32)(vm.at(uint32(r) + off))))
}

// SetRef writes a reference into an object, with the barrier of the collector.
func (vm *VM) SetRef(r Ref, off uint32, v Ref) { vm.setRefAt(uint32(r)+off, v) }

func (vm *VM) setRefAt(a uint32, v Ref) {
	p := (*uint32)(vm.at(a))
	if vm.Heap.Marking() {
		vm.Heap.Pre(Ref(atomic.LoadUint32(p)))
	}
	atomic.StoreUint32(p, uint32(v))
}

// Length of an array.
func (vm *VM) Length(r Ref) int { return int(*(*int32)(vm.at(uint32(r) + 8))) }

// Bytes is the content of a byte[] or boolean[], valid while the array is reachable.
func (vm *VM) Bytes(r Ref) []byte { return unsafe.Slice((*byte)(vm.at(uint32(r)+12)), vm.Length(r)) }

// Chars is the content of a char[] or short[].
func (vm *VM) Chars(r Ref) []uint16 {
	return unsafe.Slice((*uint16)(vm.at(uint32(r)+12)), vm.Length(r))
}

// Ints is the content of an int[] or float[].
func (vm *VM) Ints(r Ref) []int32 { return unsafe.Slice((*int32)(vm.at(uint32(r)+12)), vm.Length(r)) }

// Longs is the content of a long[] or double[].
func (vm *VM) Longs(r Ref) []int64 { return unsafe.Slice((*int64)(vm.at(uint32(r)+16)), vm.Length(r)) }

// Elem reads an element of an array of references.
func (vm *VM) Elem(r Ref, i int) Ref { return vm.Ref(r, 12+uint32(i)*4) }

// SetElem writes an element of an array of references without checking its type.
func (vm *VM) SetElem(r Ref, i int, v Ref) { vm.SetRef(r, 12+uint32(i)*4, v) }
