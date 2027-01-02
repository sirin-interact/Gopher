package native

import (
	"io"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"sync"
	"syscall"

	"github.com/sirin-interact/gopher/roma/vm"
)

// What a program may do with a signal, as numbers that the library knows.
const (
	signalDefault = iota
	signalIgnored
	signalHandled
)

var (
	signalsMu sync.Mutex
	arrived   chan os.Signal // made with the first handler
	handling  = fromStart()
)

// fromStart has the signals for which a real JVM has a handler from the beginning.
func fromStart() map[int]uint64 {
	l := map[int]uint64{}
	for _, s := range atStart {
		l[int(s)] = signalHandled
	}
	return l
}

// handleSignal says what happens when a signal arrives, and returns what did happen before, or -1.
func handleSignal(t *vm.Thread, a vm.Args) uint64 {
	n, how := int(a.Int(0)), uint64(a.Long(1))
	if slices.Contains(reserved, syscall.Signal(n)) {
		return vm.Long(-1)
	}
	signalsMu.Lock()
	defer signalsMu.Unlock()
	s := syscall.Signal(n)
	before, ok := handling[n]
	if !ok && signal.Ignored(s) { // as with nohup, which the library respects
		before = signalIgnored
	}
	handling[n] = how
	switch how {
	case signalDefault:
		signal.Reset(s)
	case signalIgnored:
		signal.Ignore(s)
	case signalHandled:
		if arrived == nil {
			arrived = make(chan os.Signal, 16)
			go func() {
				for s := range arrived {
					dispatch(t.VM, int(s.(syscall.Signal)))
				}
			}()
		}
		signal.Notify(arrived, s)
	}
	return before
}

// dispatch tells the library about a signal, on a thread of its own.
func dispatch(m *vm.VM, n int) {
	c := m.Boot.Loaded("jdk/internal/misc/Signal")
	if c == nil {
		return
	}
	t, err := m.NewThread(256 << 10)
	if err != nil {
		return
	}
	t.Daemon = true
	m.Started(t)
	t.Enter()
	attach(t, "Signal Dispatcher")
	t.Call(c, "dispatch", "(I)V", uint64(n))
	t.Catch()
	m.Ended(t)
}

// attach gives a thread that Go has started its object, which is a daemon in the group of the system.
func attach(t *vm.Thread, name string) {
	m, w := t.VM, &t.VM.Well
	o, h := t.New(w.Thread), vm.Ref(0)
	if o != 0 {
		t.Hold(o)
		h = t.New(w.FieldHolder)
	}
	if h == 0 {
		t.Catch()
		return
	}
	m.SetInt(h, w.HolderPriority, 9)
	m.SetInt(h, w.HolderStatus, vm.StatusRunnable)
	m.SetByte(h, w.HolderDaemon, 1)
	group := m.Ref(m.Ref(m.Main().Object, w.ThreadHolder), w.HolderGroup)
	if f := w.ThreadGroup.FindField("parent", "Ljava/lang/ThreadGroup;"); f != nil && m.Ref(group, f.Offset) != 0 {
		group = m.Ref(group, f.Offset)
	}
	m.SetRef(h, w.HolderGroup, group)
	m.SetRef(o, w.ThreadHolder, h)
	m.SetLong(o, w.ThreadEetop, int64(t.Number))
	t.SetObject(o)
	if f := w.Thread.FindField("name", "Ljava/lang/String;"); f != nil {
		m.SetRef(o, f.Offset, t.NewString(name))
	}
	if f := w.Thread.FindField("interruptLock", "Ljava/lang/Object;"); f != nil {
		m.SetRef(o, f.Offset, t.New(w.Object))
	}
}

// DumpOnQuit writes what all threads do whenever the process gets SIGQUIT. On Windows there is no such signal.
func DumpOnQuit(m *vm.VM, out io.Writer) {
	if runtime.GOOS == "windows" {
		return
	}
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE) // a write to a pipe that nobody reads is an error, and no reason to end
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGQUIT)
	go func() {
		for range c {
			m.Dump(out)
		}
	}()
}
