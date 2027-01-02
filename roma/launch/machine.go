package launch

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/roma/native"
	"github.com/sirin-interact/gopher/roma/vm"
)

// Machine is a VM inside of a program that goes on when it ends. It leaves alone what belongs to the whole process: signals, the settings of
// Go's collector, the standard streams.
type Machine struct {
	VM *vm.VM

	done chan struct{}
	once sync.Once
	code int
	err  error
	left Left
}

// Left is what a VM could not give back at its end.
type Left struct {
	Threads int // that wait in calls of the system. The memory of the VM stays as long as the program runs
	Files   int // that were still open, and are closed now
}

var errExit = errors.New("the program has ended")

// patience is how long the threads of a VM may take to end.
const patience = 5 * time.Second

// Start begins to run what the program java would with these arguments.
func Start(args []string, stdout, stderr io.Writer) (*Machine, error) {
	c, err := Parse(args)
	if err != nil {
		return nil, err
	}
	if c.Main == "" {
		return nil, errors.New("no class to run")
	}
	if err := c.findLibrary(); err != nil {
		return nil, err
	}
	c.Stdout, c.Stderr = stdout, stderr
	x := &Machine{done: make(chan struct{})}
	c.Exit = func(code int) { x.end(code, errExit) }
	if x.VM, err = vm.New(c.Options); err != nil {
		return nil, err
	}
	native.Register(x.VM)
	go func() {
		code := 1
		if x.VM.Main().Run(func() { code = c.main(x.VM) }) {
			x.end(code, errExit)
		}
	}()
	go x.bury()
	return x, nil
}

func (x *Machine) end(code int, why error) {
	x.once.Do(func() {
		x.code = code
		x.VM.Kill(why)
	})
}

// Kill ends the VM whatever it does. Done tells when that is over.
func (x *Machine) Kill() { x.end(137, errors.New("killed on request")) }

// Done is closed when nothing of the VM runs any more.
func (x *Machine) Done() <-chan struct{} { return x.done }

// Exit returns the exit code of the program and why it has ended, after Done. The error is nil when the program has ended itself.
func (x *Machine) Exit() (code int, err error) { return x.code, x.err }

// Left says what has stayed, after Done.
func (x *Machine) Left() Left { return x.left }

// bury waits for the end of a VM and gives back what it had.
func (x *Machine) bury() {
	defer close(x.done)
	<-x.VM.Killing()
	native.Wake(x.VM)
	x.left.Threads = x.VM.Await(patience)
	if why := x.VM.Reason(); why != errExit {
		if x.err = why; x.code == 0 {
			x.code = 134
		}
	}
	if x.left.Threads > 0 {
		x.err = errors.Join(x.err, fmt.Errorf("%d threads of the VM do not end, its memory stays", x.left.Threads))
		return
	}
	x.left.Files = native.Release(x.VM)
	if err := x.VM.Close(); err != nil {
		x.err = errors.Join(x.err, err)
	}
}
