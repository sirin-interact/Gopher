package network

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const fionbio = 0x8004667E

// prepareSocket makes sends without an overlapped structure return at once. Go's own calls are not affected.
func prepareSocket(raw syscall.RawConn) error {
	var failed error
	err := raw.Control(func(fd uintptr) {
		on, returned := uint32(1), uint32(0)
		failed = windows.WSAIoctl(windows.Handle(fd), fionbio, (*byte)(unsafe.Pointer(&on)), uint32(unsafe.Sizeof(on)), nil, 0, &returned, nil, 0)
	})
	if err != nil {
		return err
	}
	return failed
}

// sendNow returns how much the system took without waiting.
func sendNow(fd uintptr, b []byte) (int, error) {
	data := windows.WSABuf{Len: uint32(len(b)), Buf: unsafe.SliceData(b)}
	var sent uint32
	switch err := windows.WSASend(windows.Handle(fd), &data, 1, &sent, 0, nil, nil); err {
	case nil:
		return int(sent), nil
	case windows.WSAEWOULDBLOCK:
		return 0, nil
	default:
		return 0, err
	}
}
