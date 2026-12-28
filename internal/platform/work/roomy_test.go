package work

import (
	"runtime"
	"testing"
	"unsafe"
)

//go:noinline
func deep(n int) byte {
	var frame [1 << 10]byte
	frame[n] = byte(n)
	if n == 0 {
		return frame[0]
	}
	return deep(n-1) + frame[n]
}

func TestRoomStaysAfterCollections(t *testing.T) {
	moved := make(chan bool)
	go func() {
		onLargeStack(func() {
			var here byte
			before := uintptr(unsafe.Pointer(&here))
			for range 5 {
				runtime.GC()
			}
			deep(40)
			moved <- uintptr(unsafe.Pointer(&here)) != before
		})
	}()
	if <-moved {
		t.Error("the stack had to grow for 40 KiB")
	}
}

func TestFaultIsRecovered(t *testing.T) {
	caught := make(chan any)
	go Roomy(func() {
		defer func() { caught <- recover() }()
		var nothing *[4]int
		nothing[runtime.NumGoroutine()&3]++
	})
	if _, ok := (<-caught).(runtime.Error); !ok {
		t.Error("the fault was not recovered")
	}
}
