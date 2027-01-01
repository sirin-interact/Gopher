package vm

// The state of a thread that compiled code uses, at the beginning of its stack. Offsets from Thread.tp.
const (
	tpExc     = 0  // the pending exception
	tpSP      = 4  // where the next compiled frame begins
	tpLimit   = 8  // no frame may end behind it
	tpQuantum = 12 // calls and loops until the next safepoint
	tpNumber  = 16
	tpCaught  = 20 // the exception for a handler that begins
	tpObject  = 24 // the java.lang.Thread
	tpFirst   = 28 // where the latest run of compiled frames begins, 0 while none runs
	tpCache   = 64 // heap.Cache

	tpSize = 1024
)
