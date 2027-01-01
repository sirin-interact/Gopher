package tick

import (
	"context"
	"errors"
	"math"
	"runtime/debug"
	"sync/atomic"
	"time"
)

// ReenterLimit is the number of waiting calls at which TryReenter refuses more.
const ReenterLimit = 65536

var (
	ErrStopped = errors.New("tick: the loop has ended")
	ErrOnTick  = errors.New("tick: Ask was called on the tick goroutine")
)

// Bind makes the calling goroutine the tick goroutine. Run does the same; start code needs it earlier.
func (e *Engine) Bind() {
	debug.SetPanicOnFault(true)
	e.owner.Store(goid())
}

// OnTick costs microseconds and is meant for checks, not for hot paths.
func (e *Engine) OnTick() bool { return e.owner.Load() == goid() }

func (e *Engine) Post(f func()) {
	e.posted.push(f, math.MaxInt32)
	e.signal()
}

// Reenter has no limit. Callers that plugins can multiply use TryReenter.
func (e *Engine) Reenter(f func()) {
	e.reentrant.push(f, math.MaxInt32)
	e.signal()
}

// TryReenter reports false, without queueing f, when ReenterLimit calls are waiting.
func (e *Engine) TryReenter(f func()) bool {
	if !e.reentrant.push(f, ReenterLimit) {
		return false
	}
	e.signal()
	return true
}

func (e *Engine) signal() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

const (
	askWaiting = iota
	askRunning
	askGivenUp
)

// Ask returns only when f has finished or will never run.
func (e *Engine) Ask(ctx context.Context, f func()) error {
	if e.OnTick() {
		return ErrOnTick
	}
	var state atomic.Uint32
	done := make(chan struct{})
	e.Post(func() {
		if state.CompareAndSwap(askWaiting, askRunning) {
			f()
			close(done)
		}
	})
	var err error
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		err = ctx.Err()
	case <-e.ended:
		err = ErrStopped
	}
	if state.CompareAndSwap(askWaiting, askGivenUp) {
		return err
	}
	select {
	case <-done:
		return nil
	case <-e.ended:
	}
	select {
	case <-done:
		return nil
	default:
		return ErrStopped
	}
}

// Wait returns nil when done is closed, even if ctx is over as well.
func (e *Engine) Wait(ctx context.Context, done <-chan struct{}) error {
	if e.InParallel() {
		panic("tick: Wait called while workers are running")
	}
	e.waits.Add(1)
	defer e.waits.Add(-1)
	for {
		e.Serve()
		select {
		case <-done:
			e.progress.Add(1) // many short waits in one command are no standstill
			return nil
		case <-ctx.Done():
			select {
			case <-done:
				return nil
			default:
				return ctx.Err()
			}
		case <-e.wake:
		}
	}
}

// WaitLong is Wait for work that takes longer the more an owner has on the disk. That work has to say how far it is.
func (e *Engine) WaitLong(ctx context.Context, done <-chan struct{}) error {
	e.long.Add(1)
	defer e.long.Add(-1)
	return e.Wait(ctx, done)
}

// WaitsLong reports whether a call of WaitLong is under way. Any goroutine may ask.
func (e *Engine) WaitsLong() bool { return e.long.Load() > 0 }

// Waiting reports whether the tick goroutine waits for work in the background. Any goroutine may ask.
func (e *Engine) Waiting() bool { return e.waits.Load() > 0 }

const (
	firstWord = 2 * time.Second
	nextWord  = 10 * time.Second
)

// WaitFor is Wait that says in the log what everybody waits for once it takes long.
func (e *Engine) WaitFor(ctx context.Context, done <-chan struct{}, what func() string) error {
	start, word := e.clock.Now(), firstWord
	for said := false; ; said = true {
		soon, cancel := context.WithTimeout(ctx, word)
		err := e.Wait(soon, done)
		cancel()
		passed := (e.clock.Now() - start).Seconds()
		switch {
		case err == nil:
			if said {
				e.log.Infof("The server goes on after %.0f seconds. It has waited for %s", passed, what())
			}
			return nil
		case ctx.Err() != nil:
			if said {
				e.log.Warnf("The server goes on without %s after %.0f seconds", what(), passed)
			}
			return ctx.Err()
		}
		e.log.Warnf("The server stands still and has waited for %s for %.0f seconds", what(), passed)
		word = nextWord
	}
}

// Serve runs the waiting Reenter calls. A plugin host that waits for the JVM calls it after every Signal.
func (e *Engine) Serve() {
	for n := e.reentrant.len(); n > 0; n-- {
		if f := e.reentrant.pop(); f != nil {
			f()
		}
	}
}

// Pending reports whether Serve has something to run. It costs one atomic load, so spin loops may use it.
func (e *Engine) Pending() bool { return e.reentrant.len() > 0 }

// Signal receives after every Post, Reenter and Stop. One value may stand for many of them.
func (e *Engine) Signal() <-chan struct{} { return e.wake }
