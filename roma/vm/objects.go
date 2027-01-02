package vm

import (
	"fmt"
	"math"
)

// New allocates an instance. 0 when an exception is pending.
func (t *Thread) New(c *Class) Ref {
	if c.Size == 0 && !t.Link(c) { // native code may be the first that wants one
		return 0
	}
	r := t.VM.Heap.Alloc(t.Cache, c.Index, c.Size)
	if r == 0 {
		r = t.allocSlow(c, c.Size)
	}
	if t.inNative() {
		t.held = append(t.held, r)
	}
	return r
}

// NewArray allocates an array of class c (an array class) with n elements; n below 0 throws NegativeArraySizeException.
func (t *Thread) NewArray(c *Class, n int) Ref {
	if n < 0 {
		t.Throw("java/lang/NegativeArraySizeException", fmt.Sprint(n))
		return 0
	}
	size := uint64(c.First) + uint64(n)<<c.Shift
	if n >= math.MaxInt32-1 {
		t.Throw("java/lang/OutOfMemoryError", "Requested array size exceeds VM limit")
		return 0
	}
	if size > 1<<31 { // more than any heap has
		t.VM.Collect(t, true)
		t.Throw("java/lang/OutOfMemoryError", "Java heap space")
		return 0
	}
	r := t.VM.Heap.Alloc(t.Cache, c.Index, uint32(size))
	if r == 0 {
		if r = t.allocSlow(c, uint32(size)); r == 0 {
			return 0
		}
	}
	t.VM.SetInt(r, 8, int32(n))
	if t.inNative() {
		t.held = append(t.held, r)
	}
	return r
}

// allocSlow lets the collector make room.
func (t *Thread) allocSlow(c *Class, size uint32) Ref {
	for try := range 3 {
		t.VM.Collect(t, try > 0)
		if r := t.VM.Heap.Alloc(t.Cache, c.Index, size); r != 0 {
			return r
		}
	}
	t.outOfMemory()
	return 0
}

// Keep holds r until the native method that runs returns. It is for references that are read from objects which may lose them.
func (t *Thread) Keep(r Ref) Ref {
	t.held = append(t.held, r)
	return r
}
