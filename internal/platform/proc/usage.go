package proc

import "time"

// Usage is what a process has taken from the machine.
type Usage struct {
	CPU    time.Duration // since it began, on all processors together
	Memory int64         // bytes that nobody else can have at the moment
}

// Usage of a child that has ended is an error.
func (p *Process) Usage() (Usage, error) { return UsageOf(p.PID()) }
