package console

import (
	"os"

	"github.com/sirin-interact/gopher/internal/platform/proc"
	"golang.org/x/sys/windows"
)

func enableEscapes(out *os.File) (restore func(), ok bool) {
	handle := windows.Handle(out.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return func() {}, false
	}
	wanted := mode | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if err := windows.SetConsoleMode(handle, wanted); err != nil {
		return func() {}, false
	}
	return func() { _ = windows.SetConsoleMode(handle, mode) }, true
}

func foreground(*os.File) bool { return true }

const readsOn = true

func interruptRead(in *os.File) { proc.EndRead(in) }
