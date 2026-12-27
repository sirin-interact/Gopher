package log

import (
	"fmt"
	"sync"
	"time"
)

const (
	maxPending  = 4 << 20
	keptPending = 64 << 10
)

// sink collects lines and writes them on its own goroutine, all waiting lines at once.
type sink struct {
	format  func([]byte, *entry) []byte
	write   func([]byte)
	stopped func()
	wake    chan struct{}
	done    chan struct{}

	mu      sync.Mutex
	pending []byte
	lost    int
	waiting []chan struct{}
	closed  bool
}

func newSink(format func([]byte, *entry) []byte, write func([]byte)) *sink {
	s := &sink{format: format, write: write, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go s.run()
	return s
}

func (s *sink) add(e *entry) {
	s.mu.Lock()
	if s.closed || len(s.pending) >= maxPending {
		s.lost++
		s.mu.Unlock()
		return
	}
	s.pending = s.format(s.pending, e)
	s.mu.Unlock()
	s.signal()
}

func (s *sink) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *sink) run() {
	defer close(s.done)
	var batch []byte
	for range s.wake {
		s.mu.Lock()
		batch, s.pending = s.pending, batch[:0]
		lost, waiting, closed := s.lost, s.waiting, s.closed
		s.lost, s.waiting = 0, nil
		s.mu.Unlock()

		if lost > 0 && !closed {
			batch = s.format(batch, &entry{
				time: time.Now(), level: Warn, thread: "Log",
				text: fmt.Appendf(nil, "%d log messages are missing here because they came faster than they could be written", lost),
			})
		}
		if len(batch) > 0 {
			s.write(batch)
		}
		if cap(batch) > keptPending {
			batch = nil
		}
		for _, w := range waiting {
			close(w)
		}
		if closed {
			if s.stopped != nil {
				s.stopped()
			}
			return
		}
	}
}

func (s *sink) flush() <-chan struct{} {
	written := make(chan struct{})
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.done
	}
	s.waiting = append(s.waiting, written)
	s.signal()
	return written
}

func (s *sink) close() <-chan struct{} {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.signal()
	return s.done
}
