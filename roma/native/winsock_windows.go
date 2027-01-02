package native

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sirin-interact/gopher/roma/vm"
)

// What the package for Windows lacks or does in another way.

var (
	ws2         = windows.NewLazySystemDLL("ws2_32.dll")
	acceptProc  = ws2.NewProc("accept")
	ioctlSocket = ws2.NewProc("ioctlsocket")
)

// newSocket makes one that no child process gets.
func newSocket(family, kind int32) (windows.Handle, error) {
	s, err := windows.WSASocket(family, kind, 0, nil, 0, windows.WSA_FLAG_OVERLAPPED)
	if err == nil {
		windows.SetHandleInformation(s, windows.HANDLE_FLAG_INHERIT, 0)
	}
	return s, err
}

// takeClient waits for a connection to a socket.
func takeClient(t *vm.Thread, s windows.Handle) (n windows.Handle, from windows.Sockaddr, err error) {
	for {
		raw, size := new(windows.RawSockaddrAny), int32(unsafe.Sizeof(windows.RawSockaddrAny{}))
		r, e := calls(t, acceptProc, uintptr(s), uintptr(unsafe.Pointer(raw)), uintptr(unsafe.Pointer(&size)))
		if n = windows.Handle(r); n == windows.InvalidHandle {
			if e == windows.WSAECONNABORTED {
				continue
			}
			return n, nil, e
		}
		windows.SetHandleInformation(n, windows.HANDLE_FLAG_INHERIT, 0) // no child gets it
		from, _ = raw.Sockaddr()
		return n, from, nil
	}
}

func buffers(l [][]byte) []windows.WSABuf {
	b := make([]windows.WSABuf, max(1, len(l)))
	for i, x := range l {
		b[i] = windows.WSABuf{Len: uint32(len(x)), Buf: unsafe.SliceData(x)}
	}
	return b
}

// send writes to a socket that is connected. It returns how much went out, which may be less when the socket does not block.
func send(t *vm.Thread, s windows.Handle, l [][]byte, flags uint32) (int, error) {
	var n uint32
	err := winCall(t, func() error {
		b := buffers(l)
		return windows.WSASend(s, &b[0], uint32(len(b)), &n, flags, nil, nil)
	})
	return int(n), err
}

// receive reads from a socket that is connected.
func receive(t *vm.Thread, s windows.Handle, l [][]byte) (int, error) {
	var n, flags uint32
	err := winCall(t, func() error {
		b := buffers(l)
		return windows.WSARecv(s, &b[0], uint32(len(b)), &n, &flags, nil, nil)
	})
	if err == windows.WSAEMSGSIZE { // the rest of a datagram is lost, as elsewhere
		err = nil
	}
	return int(n), err
}

// setBlocking says whether calls for a socket wait.
func setBlocking(s windows.Handle, on bool) error {
	mode := uint32(1)
	if on {
		mode = 0
	}
	return ioctl(s, fionbio, &mode)
}

func ioctl(s windows.Handle, what uint32, value *uint32) error {
	if r, _, e := ioctlSocket.Call(uintptr(s), uintptr(what), uintptr(unsafe.Pointer(value))); int32(r) != 0 {
		return e
	}
	return nil
}

// unknownHost is what the library says about a name without an address.
func unknownHost(name string, _ error) string {
	return reason(windows.WSAHOST_NOT_FOUND) + " (" + name + ")"
}
