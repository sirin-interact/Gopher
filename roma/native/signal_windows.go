package native

import "syscall"

var reserved = []syscall.Signal{syscall.SIGFPE, sigBreak}

var atStart []syscall.Signal

const sigBreak = 21

// signalNumber knows what the C library of this system has.
func signalNumber(name string) int {
	return map[string]int{"INT": 2, "ILL": 4, "FPE": 8, "SEGV": 11, "TERM": 15, "BREAK": sigBreak, "ABRT": 22}[name]
}

// raise does what the arrival of the signal would: programs of this system cannot send them.
func raise(n int) {
	signalsMu.Lock()
	to := arrived
	if handling[n] != signalHandled {
		to = nil
	}
	signalsMu.Unlock()
	if to != nil {
		to <- syscall.Signal(n)
	}
}
