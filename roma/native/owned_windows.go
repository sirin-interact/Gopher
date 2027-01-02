package native

import "golang.org/x/sys/windows"

// Nothing calls owned.has on this system yet, so a VM that ends inside of another program leaves its handles open here.

func hangUp(h int) { windows.Shutdown(windows.Handle(h), windows.SHUT_RDWR) }

func endProcess(pid int) {
	if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid)); err == nil {
		windows.TerminateProcess(h, 1)
		windows.CloseHandle(h)
	}
}

func closeLeft(h int) { windows.CloseHandle(windows.Handle(h)) }
