package network

import (
	"errors"
	"net"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// moody gives up some reads as Windows does.
type moody struct {
	Socket
	fails int
}

func (m *moody) Read(b []byte) (int, error) {
	if m.fails > 0 {
		m.fails--
		return 0, &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("wsarecv", windows.ERROR_OPERATION_ABORTED)}
	}
	return copy(b, "hello"), nil
}

func TestReadsThatWindowsGivesUp(t *testing.T) {
	b := make([]byte, 9)
	for _, fails := range []int{2, 20} {
		if n, err := patient(&moody{fails: fails}).Read(b); err != nil || string(b[:n]) != "hello" {
			t.Errorf("read %q, %v after %d failures", b[:n], err, fails)
		}
	}
	if _, err := patient(&moody{fails: 1 << 30}).Read(b); !errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
		t.Errorf("a socket that never works again gives %v", err)
	}
}
