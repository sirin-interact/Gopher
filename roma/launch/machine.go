package launch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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
	in   io.Closer
	once sync.Once
	code int
	err  error

	killed bool
	left   Left
}

// Left is what a VM could not give back at its end.
type Left struct {
	Threads int // that wait in calls of the system. The memory of the VM stays as long as the program runs
	Files   int // that were still open, and are closed now
}

var (
	errExit   = errors.New("the program has ended")
	errKilled = errors.New("killed on request")
)

// patience is how long the threads of a VM may take to end.
const patience = 5 * time.Second

// Config says what the program sees instead of what belongs to the process.
type Config struct {
	Args           []string // of the program java
	Home           string   // the JDK whose class library it uses. Empty looks for one
	Env            []string
	Stdin          io.ReadCloser // closed at the end, so that nobody waits in it
	Stdout, Stderr io.Writer
	Handover       *vm.Handover         // for a thread that runs on behalf of a goroutine of the caller, or nil
	Natives        map[string]vm.Native // of the program itself, by class.name and descriptor
}

// Start begins to run what the program java would.
func Start(o Config) (*Machine, error) {
	c, err := Parse(o.Args)
	if err != nil {
		return nil, err
	}
	if c.Main == "" {
		return nil, errors.New("no class to run")
	}
	if o.Home != "" {
		if b, err := os.ReadFile(filepath.Join(o.Home, "lib", "jdk")); err == nil { // the name of another home
			o.Home = strings.TrimSpace(string(b))
		}
		c.Modules = filepath.Join(o.Home, "lib", "modules")
	}
	if err := c.findLibrary(); err != nil {
		return nil, err
	}
	c.Handover = o.Handover
	c.Inside, c.Env, c.Stdout, c.Stderr = true, o.Env, o.Stdout, o.Stderr
	x := &Machine{done: make(chan struct{})}
	if o.Stdin != nil {
		c.Stdin, x.in = o.Stdin, o.Stdin
	}
	c.Exit = func(code int) { x.end(code, errExit) }
	if x.VM, err = vm.New(c.Options); err != nil {
		return nil, err
	}
	native.Register(x.VM)
	for n, f := range o.Natives {
		x.VM.Register(n, f)
	}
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
func (x *Machine) Kill() { x.end(137, errKilled) }

// Killed reports after Done whether Kill has ended the VM, and not the program itself.
func (x *Machine) Killed() bool { return x.killed }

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
	if x.in != nil {
		x.in.Close()
	}
	x.left.Threads = x.VM.Await(patience)
	why := x.VM.Reason()
	x.killed = why == errKilled
	if why != errExit {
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
