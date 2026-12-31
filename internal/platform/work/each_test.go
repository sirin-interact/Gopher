package work

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

func TestEachCallsEveryNumberOnce(t *testing.T) {
	for _, workers := range []int{1, 2, 7, 100} {
		for _, n := range []int{0, 1, 5, 1000} {
			calls := make([]atomic.Int32, n)
			var now, most atomic.Int32
			err := Each(t.Context(), workers, n, func(i int) error {
				at := now.Add(1)
				defer now.Add(-1)
				for old := most.Load(); at > old && !most.CompareAndSwap(old, at); old = most.Load() {
				}
				calls[i].Add(1)
				return nil
			})
			if err != nil || int(most.Load()) > min(workers, n) {
				t.Errorf("%d workers for %d: %d at once, %v", workers, n, most.Load(), err)
			}
			for i := range calls {
				if got := calls[i].Load(); got != 1 {
					t.Errorf("%d workers for %d: %d calls for %d", workers, n, got, i)
				}
			}
		}
	}
}

// TestEachNeedsNoOrder has a first call that waits for the last one.
func TestEachNeedsNoOrder(t *testing.T) {
	last := make(chan struct{})
	err := Each(t.Context(), 2, 50, func(i int) error {
		switch i {
		case 0:
			<-last
		case 49:
			close(last)
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}

func TestEachStopsAtTheFirstError(t *testing.T) {
	first, later := errors.New("first"), errors.New("later")
	failed := make(chan struct{})
	var calls, running atomic.Int32
	err := Each(t.Context(), 4, 1000, func(i int) error {
		calls.Add(1)
		running.Add(1)
		defer running.Add(-1)
		switch i {
		case 0, 1, 2: // these still run when the error comes, and fail after it
			<-failed
			return later
		case 3:
			defer close(failed)
			return first
		}
		return nil
	})
	if (err != first && err != later) || running.Load() != 0 {
		t.Errorf("error is %v with %d calls running", err, running.Load())
	}
	if n := calls.Load(); n != 4 {
		t.Errorf("%d calls although the first four failed", n)
	}
	if err := Each(t.Context(), 1, 9, func(i int) error { return []error{nil, first, later}[i%3] }); err != first {
		t.Errorf("error is %v", err)
	}
}

func TestEachEndsWithItsContext(t *testing.T) {
	stopped := errors.New("stopped")
	ctx, cancel := context.WithCancelCause(t.Context())
	var calls atomic.Int32
	err := Each(ctx, 3, 1000, func(i int) error {
		calls.Add(1)
		cancel(stopped)
		return nil
	})
	if n := calls.Load(); err != stopped || n > 3 {
		t.Errorf("%d calls, %v", n, err)
	}
	if err := Each(ctx, 3, 5, func(int) error { t.Error("called after the end"); return nil }); err != stopped {
		t.Errorf("error is %v", err)
	}
}
