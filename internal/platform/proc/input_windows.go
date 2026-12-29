package proc

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var writeConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("WriteConsoleInputW")

// keyEvent is INPUT_RECORD with a KEY_EVENT_RECORD.
type keyEvent struct {
	kind         uint16
	_            uint16
	down         int32
	repeat       uint16
	key, scan    uint16
	char         uint16
	controlState uint32
}

// EndRead wakes whoever reads from the console or pipe in this process.
func EndRead(in *os.File) {
	handle := windows.Handle(in.Fd())
	if windows.CancelIoEx(handle, nil) == nil && windows.GetConsoleMode(handle, new(uint32)) != nil {
		return
	}
	// A read from a console cannot be cancelled, but it ends with a line.
	enter := keyEvent{kind: 1, down: 1, repeat: 1, key: 0x0d, char: '\r'}
	var written uint32
	_, _, _ = writeConsoleInput.Call(uintptr(handle), uintptr(unsafe.Pointer(&enter)), 1, uintptr(unsafe.Pointer(&written)))
}
