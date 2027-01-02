package native

import (
	"sync"

	"github.com/sirin-interact/gopher/roma/vm"
)

// owned is what a VM has taken from the system. When a process ends, the system takes all of it back. A VM inside of another program has to do
// that itself.
type owned struct {
	mu       sync.Mutex
	files    map[int]kind // descriptors, or handles on Windows
	children map[int]bool // processes that it has started and that have not ended
	ended    bool
}

// kind says how a thread that waits for a file is woken.
type kind uint8

const (
	isFile   kind = iota // nobody waits for long
	isSocket             // by shutting it down
	isPipe               // not at all, so nobody may wait in a read
)

func ofVM(m *vm.VM) *owned {
	o, ok := m.Natives.(*owned)
	if !ok { // Register is the only one that gets here
		o = &owned{files: map[int]kind{}, children: map[int]bool{}}
		m.Natives = o
	}
	return o
}

// has notes a file that was just opened. When the VM is at its end already, it is closed again later with the others.
func (o *owned) has(fd int, k kind) {
	o.mu.Lock()
	o.files[fd] = k
	o.mu.Unlock()
}

// loses forgets a file that is about to be closed. That has to come first, as another one may get the same number at once.
func (o *owned) loses(fd int) {
	o.mu.Lock()
	delete(o.files, fd)
	o.mu.Unlock()
}

// starts notes a process. False means that the VM ends and the process has to as well.
func (o *owned) starts(pid int) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.children[pid] = true
	return !o.ended
}

func (o *owned) buries(pid int) {
	o.mu.Lock()
	delete(o.children, pid)
	o.mu.Unlock()
}

// Wake lets calls of the system return in which threads of a killed VM wait: sockets are shut down, and processes that it has started end.
// Files stay open, so that no number is used again while somebody may still have it.
func Wake(m *vm.VM) {
	o := ofVM(m)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ended = true
	for fd, k := range o.files {
		if k == isSocket {
			hangUp(fd)
		}
	}
	for pid := range o.children {
		endProcess(pid)
	}
}

// Release closes all files that are left. No thread of the VM may run any more. It returns how many there were.
func Release(m *vm.VM) int {
	o := ofVM(m)
	o.mu.Lock()
	defer o.mu.Unlock()
	n := len(o.files)
	for fd := range o.files {
		closeLeft(fd)
	}
	clear(o.files)
	return n
}
