package pluginhost

import (
	"fmt"
	"io"
	"os"

	"github.com/sirin-interact/gopher/internal/platform/proc"
	"github.com/sirin-interact/gopher/roma/launch"
	"github.com/sirin-interact/gopher/roma/vm"
)

// child is what runs the plugins: a process with Java, or Roma inside of this one.
type child interface {
	Done() <-chan struct{}
	Exit() proc.Exit // waits for the end
	Write(b []byte) (int, error)
	CloseInput() error
	Kill() error
	Usage() (proc.Usage, error)
	Degraded() error
}

// inside is a virtual machine in this process. It ends whatever the plugins do, and gives back what they have left.
type inside struct {
	machine *launch.Machine
	input   *io.PipeWriter
	hand    *vm.Handover // the server thread of Java is a coroutine of the tick goroutine
}

const serverThread = "Server thread"

// startInside runs the same program as a process would, with its arguments and its environment.
func startInside(home, dir string, args, env []string, output io.Writer) (child, error) {
	if here, err := os.Getwd(); err != nil || !sameFolder(here, dir) {
		return nil, fmt.Errorf("plugins run in the process of the server, which has to be started in %s", dir)
	}
	r, w := io.Pipe()
	hand := vm.NewHandover(serverThread)
	m, err := launch.Start(launch.Config{Args: args, Home: home, Env: env, Stdin: r, Stdout: output, Stderr: output, Handover: hand, Natives: map[string]vm.Native{
		"gopher/link/Handover.used()Z": func(*vm.Thread, vm.Args) uint64 { return 1 },
		"gopher/link/Handover.give()V": func(t *vm.Thread, _ vm.Args) uint64 { t.Give(); return 0 },
	}})
	if err != nil {
		return nil, fmt.Errorf("start the virtual machine: %w", err)
	}
	return &inside{m, w, hand}, nil
}

func sameFolder(a, b string) bool {
	x, err := os.Stat(a)
	y, other := os.Stat(b)
	return err == nil && other == nil && os.SameFile(x, y)
}

func (c *inside) Done() <-chan struct{}       { return c.machine.Done() }
func (c *inside) Write(b []byte) (int, error) { return c.input.Write(b) }
func (c *inside) CloseInput() error           { return c.input.Close() }

func (c *inside) Exit() proc.Exit {
	<-c.machine.Done()
	code, err := c.machine.Exit()
	e := proc.Exit{Code: code, Killed: c.machine.Killed()}
	if err != nil && !e.Killed {
		e.Signal = err.Error()
	}
	return e
}

// Kill returns when nothing of the machine runs any more.
func (c *inside) Kill() error {
	c.machine.Kill()
	<-c.machine.Done()
	if n := c.machine.Left().Threads; n > 0 {
		return fmt.Errorf("%d threads of plugins do not end", n)
	}
	return nil
}

// Usage has the heap of Java alone, as the rest belongs to the whole process.
func (c *inside) Usage() (proc.Usage, error) {
	select {
	case <-c.machine.Done():
		return proc.Usage{}, os.ErrProcessDone
	default:
		return proc.Usage{Memory: c.machine.VM.Heap.Stats().Committed}, nil
	}
}

func (c *inside) Degraded() error { return nil }
