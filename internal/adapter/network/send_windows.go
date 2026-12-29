package network

import (
	"math"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	refused    = windows.WSAECONNREFUSED
	fionbio    = 0x8004667E
	mostAtOnce = 128 << 10
)

func maxConnections() int64 { return math.MaxInt64 }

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

// sendNow returns how much the system took without waiting. In one piece it would take any amount and hide it.
func sendNow(fd uintptr, b []byte) (total int, err error) {
	for total < len(b) {
		piece := b[total:min(total+mostAtOnce, len(b))]
		data := windows.WSABuf{Len: uint32(len(piece)), Buf: unsafe.SliceData(piece)}
		var sent uint32
		switch err := windows.WSASend(windows.Handle(fd), &data, 1, &sent, 0, nil, nil); err {
		case nil:
			total += int(sent)
		case windows.WSAEWOULDBLOCK:
			return total, nil
		default:
			return total, err
		}
	}
	return total, nil
}
