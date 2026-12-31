package work

import (
	"errors"
	"fmt"
	"runtime/debug"
)

// Panic carries a panic from a worker to the goroutine that has to handle it.
type Panic struct {
	Value any
	Stack []byte
}

var errExited = errors.New("work: the function ended its goroutine")

func newPanic(value any) *Panic {
	if value == nil {
		value = errExited
	}
	return &Panic{Value: value, Stack: debug.Stack()}
}

func (p *Panic) Error() string { return fmt.Sprintf("%v\n\n%s", p.Value, p.Stack) }

func (p *Panic) Unwrap() error {
	err, _ := p.Value.(error)
	return err
}

// Protected turns a panic of f into an error.
func Protected(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v\n%s", v, debug.Stack())
		}
	}()
	return f()
}
