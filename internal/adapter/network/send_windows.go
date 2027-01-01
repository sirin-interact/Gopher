package network

import (
	"errors"
	"math"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	refused    = windows.WSAECONNREFUSED
	reset      = windows.WSAECONNRESET
	cutOff     = windows.WSAECONNABORTED
	fionbio    = 0x8004667E
	mostAtOnce = 128 << 10
	mostTries  = 100
	quickTries = 5
	tryPause   = 10 * time.Millisecond
)

func maxConnections() int64 { return math.MaxInt64 }

// patient returns a socket that reads again when Windows gives a read up. That happens now and then to healthy connections, and
// what Go ends itself has other errors.
func patient(s Socket) Socket { return &rereader{s} }

type rereader struct{ Socket }

func (r *rereader) Read(b []byte) (n int, err error) {
	for i := range mostTries {
		if i >= quickTries {
			time.Sleep(tryPause)
		}
		if n, err = r.Socket.Read(b); n > 0 || !errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
			break
		}
	}
	return n, err
}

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
