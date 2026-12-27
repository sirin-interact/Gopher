//go:build unix

package tick

import (
	"runtime"
	"syscall"
	"testing"
)

func TestMemoryFaultIsAPanic(t *testing.T) {
	page, err := syscall.Mmap(-1, 0, 4096, syscall.PROT_READ, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	freed := page[:]
	if err := syscall.Munmap(page); err != nil {
		t.Fatal(err)
	}
	e := newEngine(t, 1)
	e.AddSerial(serialFunc{"read freed memory", func(*Tick) {
		if freed[0] == 0 {
			t.Error("the page is still there")
		}
	}})
	defer func() {
		if _, ok := recover().(runtime.Error); !ok {
			t.Error("the fault was not turned into a panic")
		}
	}()
	e.step()
}
