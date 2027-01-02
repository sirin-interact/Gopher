// Package proc starts child processes that never outlive this one.
package proc

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
	"time"
)

const killGrace = 5 * time.Second

// Command describes a child process.
type Command struct {
	Path           string
	Args           []string // without the program name
	Env            []string // nil inherits
	Dir            string
	Stdout, Stderr io.Writer
	Files          []*os.File
	OOMScore       int // Linux: 1 to 1000 makes the kernel prefer this child when memory runs out
}

// Process is a started child. Its standard input stays open until CloseInput.
type Process struct {
	cmd      *exec.Cmd
	input    io.WriteCloser
	done     chan struct{}
	exit     Exit
	killed   atomic.Bool
	degraded error
}

// Exit tells how a child ended.
type Exit struct {
	Code   int // 128 plus the signal number after a signal
	Signal string
	Killed bool // by Kill
}

func (e Exit) String() string {
	switch {
	case e.Killed:
		return "killed"
	case e.OutOfMemory():
		return "killed by the system, probably out of memory"
	case e.Signal != "":
		return "signal: " + e.Signal
	}
	return fmt.Sprintf("exit code %d", e.Code)
}

// OutOfMemory reports an exit that looks like the work of the kernel's memory killer.
func (e Exit) OutOfMemory() bool { return !e.Killed && e.Code == 137 }

// Asked reports an exit that somebody has asked for with a signal, such as a machine that shuts down. Java ends with these codes then.
func (e Exit) Asked() bool {
	const signalled, hangup, interrupt, terminate = 128, 1, 2, 15
	return !e.Killed && (e.Code == signalled+hangup || e.Code == signalled+interrupt || e.Code == signalled+terminate)
}

// Start runs c in a process group of its own, so that Ctrl+C reaches only this process.
func Start(c Command) (*Process, error) {
	p := &Process{done: make(chan struct{})}
	started := make(chan error, 1)
	go p.run(c, started)
	if err := <-started; err != nil {
		return nil, fmt.Errorf("start %s: %w", c.Path, err)
	}
	return p, nil
}

func (p *Process) run(c Command, started chan<- error) {
	// The parent-death signal of Linux follows the thread that forks, so this one lives as long as the child.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	contained := contain()
	p.cmd = exec.Command(c.Path, c.Args...)
	p.cmd.Env, p.cmd.Dir, p.cmd.ExtraFiles = c.Env, c.Dir, c.Files
	p.cmd.Stdout, p.cmd.Stderr = c.Stdout, c.Stderr
	p.cmd.SysProcAttr = attributes()
	p.cmd.WaitDelay = time.Second
	var err error
	if p.input, err = p.cmd.StdinPipe(); err != nil {
		started <- err
		return
	}
	if err := launch(p.cmd); err != nil {
		started <- err
		return
	}
	unwatch, watched := watch(p.cmd.Process.Pid)
	p.degraded = errors.Join(contained, watched, adjust(p.cmd.Process.Pid, c.OOMScore))
	started <- nil
	err = p.cmd.Wait()
	forget(p.cmd.Process.Pid)
	unwatch()
	p.exit = Exit{Code: -1}
	if state := p.cmd.ProcessState; state != nil {
		p.exit = exitOf(state)
	} else if err != nil {
		p.exit.Signal = err.Error()
	}
	p.exit.Killed = p.killed.Load() && p.exit.Code == killedCode // it may have ended by itself just before
	close(p.done)
}

func (p *Process) PID() int { return p.cmd.Process.Pid }

// Done is closed when the child has ended.
func (p *Process) Done() <-chan struct{} { return p.done }

// Exit waits for the child to end.
func (p *Process) Exit() Exit {
	<-p.done
	return p.exit
}

// Degraded lists protections the system refused. The child runs without them.
func (p *Process) Degraded() error { return p.degraded }

// Write gives the child something to read on its standard input. It waits until the child has room for it.
func (p *Process) Write(b []byte) (int, error) { return p.input.Write(b) }

// CloseInput ends the standard input of the child, which asks a plugin host to exit.
func (p *Process) CloseInput() error {
	if err := p.input.Close(); !errors.Is(err, os.ErrClosed) {
		return err
	}
	return nil
}

// Kill ends the child at once. Killing an ended child does nothing.
func (p *Process) Kill() error {
	select {
	case <-p.done:
		return nil
	default:
	}
	first := p.killed.CompareAndSwap(false, true)
	err := p.cmd.Process.Kill()
	if err == nil {
		return nil
	}
	if first {
		p.killed.Store(false) // it ended by itself
	}
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	// Windows refuses to kill a process that is already ending.
	select {
	case <-p.done:
		return nil
	case <-time.After(killGrace):
		return fmt.Errorf("kill process %d: %w", p.PID(), err)
	}
}
