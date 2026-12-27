package pluginhost

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// limitCPUs narrows this process and the children it starts to n of the CPUs it may use. Two threads of a core count as one CPU each.
func limitCPUs(t *testing.T, n int) (restore func()) {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	var own, system uintptr
	self := uintptr(windows.CurrentProcess())
	if ok, _, err := kernel.NewProc("GetProcessAffinityMask").Call(self, uintptr(unsafe.Pointer(&own)), uintptr(unsafe.Pointer(&system))); ok == 0 {
		t.Fatal(err)
	}
	var mask uintptr
	for bit, left := uintptr(1), n; left > 0 && bit != 0; bit <<= 1 {
		if own&bit != 0 {
			mask |= bit
			left--
		}
	}
	set := kernel.NewProc("SetProcessAffinityMask")
	if ok, _, err := set.Call(self, mask); ok == 0 {
		t.Fatal(err)
	}
	return func() { set.Call(self, own) }
}
